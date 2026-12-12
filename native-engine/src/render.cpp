#include "render.h"
#include "audio.h"
#include "compositor.h"
#include "encoder.h"
#include <condition_variable>
#include <deque>
#include <exception>
#include <mutex>
#include <thread>

namespace pkv {
namespace {

struct Item {
  Image picture;
  std::vector<float> sound;
};

/// A short queue between drawing and encoding. Pictures are recycled, so memory
/// stays bounded and drawing waits when encoding is slower.
class Exchange {
public:
  std::unique_ptr<Item> free_item() {
    std::unique_lock lock(m_);
    changed_.wait(lock, [&] { return closed_ || !free_.empty() || made_ < 4; });
    if (closed_) return nullptr;
    if (free_.empty()) return made_++, std::make_unique<Item>();
    auto item = std::move(free_.back());
    free_.pop_back();
    return item;
  }
  void push(std::unique_ptr<Item> item) { put(ready_, std::move(item)); }
  void recycle(std::unique_ptr<Item> item) { put(free_, std::move(item)); }
  /// Null once closed, after the remaining items unless the close was abrupt.
  std::unique_ptr<Item> pop() {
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
  void put(std::deque<std::unique_ptr<Item>> &to, std::unique_ptr<Item> item) {
    std::lock_guard lock(m_);
    to.push_back(std::move(item));
    changed_.notify_all();
  }
  std::mutex m_;
  std::condition_variable changed_;
  std::deque<std::unique_ptr<Item>> ready_, free_;
  int made_ = 0;
  bool closed_ = false, abort_ = false;
};

} // namespace

bool run_job(const Job &job, const std::atomic<bool> &cancelled, const Progress &progress) {
  if (job.mode == "frame") {
    Compositor compositor(job);
    write_png(job.output, compositor.render(job.frame_time(0)));
    progress.frames(1);
    return true;
  }
  Exchange exchange;
  std::exception_ptr error;
  bool complete = false;
  // The encoder lives on one thread: some hardware encoders require that.
  std::thread encoding([&] {
    try {
      Encoder encoder(job);
      progress.encoder(encoder.name());
      int64_t n = 0;
      while (auto item = exchange.pop()) {
        encoder.video(item->picture, n);
        encoder.audio(item->sound);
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
    }
  });
  std::exception_ptr drawing;
  try {
    Compositor compositor(job);
    Mixer mixer(job);
    auto sample = [&](int64_t frame) { return mul_div(frame, job.fps.den * sample_rate, job.fps.num, true); };
    for (int64_t n = 0; n < job.frames && !cancelled; n++) {
      auto item = exchange.free_item();
      if (!item) break;
      item->picture = compositor.render(job.frame_time(n));
      item->sound = mixer.read(int(sample(n + 1) - sample(n)));
      exchange.push(std::move(item));
    }
  } catch (...) {
    drawing = std::current_exception();
  }
  exchange.close(cancelled || drawing);
  encoding.join();
  if (drawing) std::rethrow_exception(drawing);
  if (error) std::rethrow_exception(error);
  return complete;
}

} // namespace pkv
