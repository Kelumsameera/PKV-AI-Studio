#include "render.h"
#include "audio.h"
#include "compositor.h"
#include "drawer.h"
#include "encoder.h"
#include <condition_variable>
#include <deque>
#include <exception>
#include <future>
#include <mutex>
#include <thread>

namespace pkv {
namespace {

/// A short queue between drawing and encoding. Pictures are recycled, so memory
/// stays bounded and drawing waits when encoding is slower.
class Exchange {
public:
  std::unique_ptr<Picture> free_item() {
    std::unique_lock lock(m_);
    changed_.wait(lock, [&] { return closed_ || !free_.empty() || made_ < 4; });
    if (closed_) return nullptr;
    if (free_.empty()) return made_++, std::make_unique<Picture>();
    auto item = std::move(free_.back());
    free_.pop_back();
    return item;
  }
  void push(std::unique_ptr<Picture> item) { put(ready_, std::move(item)); }
  void recycle(std::unique_ptr<Picture> item) { put(free_, std::move(item)); }
  /// Null once closed, after the remaining items unless the close was abrupt.
  std::unique_ptr<Picture> pop() {
    std::unique_lock lock(m_);
    changed_.wait(lock, [&] { return closed_ || !ready_.empty(); });
    if (ready_.empty() || abort_) return nullptr;
    auto item = std::move(ready_.front());
    ready_.pop_front();
    return item;
  }
  void close(bool abort) {
    std::lock_guard lock(m_);
    closed_ = true;
    abort_ |= abort;
    changed_.notify_all();
  }

private:
  void put(std::deque<std::unique_ptr<Picture>> &to, std::unique_ptr<Picture> item) {
    std::lock_guard lock(m_);
    to.push_back(std::move(item));
    changed_.notify_all();
  }
  std::mutex m_;
  std::condition_variable changed_;
  std::deque<std::unique_ptr<Picture>> ready_, free_;
  int made_ = 0;
  bool closed_ = false, abort_ = false;
};

} // namespace

namespace {

class CpuDrawer final : public Drawer {
public:
  explicit CpuDrawer(const Job &job) : compositor_(job) {}
  void render(int64_t now, Picture &out) override { compositor_.render(now, out.image); }

private:
  Compositor compositor_;
};

/// Draws and encodes the whole job. Returns false if it was cancelled.
bool export_video(const Job &job, Drawer &drawer, const std::atomic<bool> &cancelled, const Progress &progress) {
  Exchange exchange;
  std::exception_ptr error;
  bool complete = false;
  std::promise<void> opened; // the encoder decides what the drawer delivers
  // The encoder lives on one thread: some hardware encoders require that.
  std::thread encoding([&] {
    bool waiting = true;
    try {
      Encoder encoder(job, drawer.device());
      if (drawer.device()) drawer.deliver_to(encoder.surfaces());
      progress.encoder(encoder.name(), drawer.device() != nullptr, encoder.surfaces() != nullptr);
      opened.set_value();
      waiting = false;
      // Sound is mixed here: this thread mostly waits for pictures.
      Mixer mixer(job);
      auto sample = [&](int64_t frame) { return mul_div(frame, job.fps.den * sample_rate, job.fps.num, true); };
      int64_t n = 0;
      while (auto item = exchange.pop()) {
        if (item->surface) encoder.video(*item->surface, n), item->surface.reset();
        else if (item->staged) drawer.read(*item, [&](const AVFrame &f) { encoder.video(f, n); });
        else encoder.video(item->image, n);
        encoder.audio(mixer.read(int(sample(n + 1) - sample(n))));
        exchange.recycle(std::move(item));
        progress.frames(++n);
      }
      if (n == job.frames && !cancelled) {
        encoder.finish();
        complete = true;
      }
    } catch (...) {
      error = std::current_exception();
      exchange.close(true);
      if (waiting) opened.set_value();
    }
  });
  std::exception_ptr drawing;
  try {
    opened.get_future().wait();
    for (int64_t n = 0; n < job.frames && !cancelled; n++) {
      auto item = exchange.free_item();
      if (!item) break;
      drawer.render(job.frame_time(n), *item);
      exchange.push(std::move(item));
    }
  } catch (...) {
    drawing = std::current_exception();
  }
  exchange.close(cancelled || drawing);
  encoding.join();
  // A failed encoder closes the exchange, so its error is the cause of any other.
  if (error) std::rethrow_exception(error);
  if (drawing) std::rethrow_exception(drawing);
  return complete;
}

bool run_with(const Job &job, Drawer &drawer, const std::atomic<bool> &cancelled, const Progress &progress) {
  if (job.mode != "frame") return export_video(job, drawer, cancelled, progress);
  Picture picture;
  drawer.render(job.frame_time(0), picture);
  write_png(job.output, picture.image);
  progress.frames(1);
  return true;
}

} // namespace

bool run_job(const Job &job, const std::atomic<bool> &cancelled, const Progress &progress) {
  // One still picture is not worth starting the GPU for.
  if (job.renderer == "d3d11" || (job.renderer == "auto" && job.mode != "frame")) {
    try {
      return run_with(job, *make_gpu_drawer(job), cancelled, progress);
    } catch (...) {
      // Drivers fail in many ways. The CPU repeats the job, and if the cause was
      // something else it reports the same error.
      if (job.renderer == "d3d11") throw;
      if (cancelled) return false;
      progress.frames(0);
    }
  }
  CpuDrawer drawer(job);
  return run_with(job, drawer, cancelled, progress);
}

} // namespace pkv
