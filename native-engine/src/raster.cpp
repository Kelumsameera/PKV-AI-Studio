#include "raster.h"
#include <atomic>
#include <cmath>
#include <condition_variable>
#include <cstring>
#include <memory>
#include <mutex>
#include <thread>

namespace pkv {
namespace {

class Pool {
public:
  Pool() {
    unsigned n = std::clamp(std::thread::hardware_concurrency(), 1u, 16u) - 1;
    for (unsigned i = 0; i < n; i++) threads_.emplace_back([this] { work(); });
  }
  void run(int from, int to, const std::function<void(int, int)> &f) {
    std::lock_guard one(callers_); // one job at a time; jobs never nest
    int parts = int(threads_.size()) + 1;
    chunk_ = std::max(8, (to - from + parts * 2 - 1) / (parts * 2));
    {
      std::lock_guard lock(m_);
      f_ = &f;
      next_ = from;
      to_ = to;
      busy_ = int(threads_.size());
      generation_++;
    }
    wake_.notify_all();
    drain(f);
    std::unique_lock lock(m_);
    done_.wait(lock, [&] { return busy_ == 0; });
  }

private:
  void drain(const std::function<void(int, int)> &f) {
    for (int at; (at = next_.fetch_add(chunk_)) < to_;) f(at, std::min(to_, at + chunk_));
  }
  void work() {
    uint64_t seen = 0;
    for (;;) {
      const std::function<void(int, int)> *f;
      {
        std::unique_lock lock(m_);
        wake_.wait(lock, [&] { return generation_ != seen; });
        seen = generation_;
        f = f_;
      }
      drain(*f);
      std::lock_guard lock(m_);
      if (--busy_ == 0) done_.notify_one();
    }
  }
  std::vector<std::thread> threads_;
  std::mutex callers_, m_;
  std::condition_variable wake_, done_;
  const std::function<void(int, int)> *f_ = nullptr;
  std::atomic<int> next_{0};
  int to_ = 0, chunk_ = 8, busy_ = 0;
  uint64_t generation_ = 0;
};

void blur_full(Image &img, double sigma) {
  // Three box passes whose combined variance matches the Gaussian.
  int radius[3];
  double left = sigma * sigma * 12;
  for (int i = 0; i < 3; i++) {
    int r = std::max(0, int(std::lround((std::sqrt(left / (3 - i) + 1) - 1) / 2)));
    radius[i] = r;
    left = std::max(0.0, left - ((2.0 * r + 1) * (2 * r + 1) - 1));
  }
  const ptrdiff_t stride = ptrdiff_t(img.w) * 4;
  parallel(0, img.h, [&](int a, int b) {
    std::vector<uint8_t> tmp(static_cast<size_t>(stride));
    for (int y = a; y < b; y++)
      for (int r : radius)
        if (r) {
          std::memcpy(tmp.data(), img.row(y), size_t(stride));
          box_row(tmp.data(), img.row(y), img.w, r);
        }
  });
  // Columns are copied out in groups to stay in the CPU cache.
  parallel(0, (img.w + 15) / 16, [&](int a, int b) {
    std::vector<uint8_t> one(size_t(img.h) * 64), two(one.size());
    for (int g = a; g < b; g++) {
      int x = g * 16, n = std::min(16, img.w - x);
      for (int y = 0; y < img.h; y++) std::memcpy(&one[size_t(y) * 64], img.row(y) + x * 4, size_t(n) * 4);
      for (int r : radius)
        if (r) {
          box_block(one.data(), two.data(), img.h, r);
          one.swap(two);
        }
      for (int y = 0; y < img.h; y++) std::memcpy(img.row(y) + x * 4, &one[size_t(y) * 64], size_t(n) * 4);
    }
  });
}

} // namespace

void parallel(int from, int to, const std::function<void(int, int)> &f) {
  if (to <= from) return;
  if (to - from <= 8) return f(from, to);
  // Never destroyed: joining threads while a DLL unloads can deadlock.
  static Pool *pool = new Pool;
  pool->run(from, to, f);
}

void clear(Image &img, Rect r) {
  if (r.empty()) return;
  parallel(r.y0, r.y1, [&](int a, int b) {
    for (int y = a; y < b; y++) std::memset(img.row(y) + r.x0 * 4, 0, size_t(r.w()) * 4);
  });
}

void blur(Image &img, Rect r, double sigma) {
  if (r.empty() || sigma < 0.3) return;
  // A wide blur has no fine detail, so it is computed at reduced size.
  int f = 1;
  while (f < 64 && sigma / (f * 2) >= 3) f *= 2;
  Image small;
  small.resize((r.w() + f - 1) / f, (r.h() + f - 1) / f);
  parallel(0, small.h, [&](int a, int b) {
    std::vector<uint16_t> sums(f == 1 ? 0 : size_t(small.w) * size_t(f) * 4);
    for (int y = a; y < b; y++) {
      if (f == 1) {
        std::memcpy(small.row(y), img.row(r.y0 + y) + r.x0 * 4, size_t(r.w()) * 4);
        continue;
      }
      std::fill(sums.begin(), sums.end(), uint16_t(0));
      for (int j = y * f; j < std::min(r.h(), y * f + f); j++) {
        const uint8_t *s = img.row(r.y0 + j) + r.x0 * 4;
        uint16_t *to = sums.data();
        for (int i = 0, n = r.w() * 4; i < n; i++) to[i] = uint16_t(to[i] + s[i]);
      }
      const uint16_t *s = sums.data();
      for (int x = 0; x < small.w; x++) {
        uint32_t sum[4] = {};
        for (int i = 0; i < f; i++, s += 4)
          for (int c = 0; c < 4; c++) sum[c] += s[c];
        for (int c = 0; c < 4; c++) small.row(y)[x * 4 + c] = uint8_t((sum[c] + uint32_t(f * f / 2)) / uint32_t(f * f));
      }
    }
  });
  blur_full(small, sigma / f);
  if (f == 1) {
    parallel(0, r.h(), [&](int a, int b) {
      for (int y = a; y < b; y++) std::memcpy(img.row(r.y0 + y) + r.x0 * 4, small.row(y), size_t(r.w()) * 4);
    });
    return;
  }
  // Positions in 1/(2f) of a small pixel keep the upscale exact and centred.
  const int unit = 128 / f;
  std::vector<int32_t> at(size_t(r.w()));
  std::vector<uint32_t> weight(at.size());
  for (int x = 0; x < r.w(); x++) {
    const int sx = std::max(0, 2 * x + 1 - f), xa = std::min(sx / (2 * f), std::max(0, small.w - 2));
    const uint32_t w = sx / (2 * f) > xa ? 256 : uint32_t(sx % (2 * f) * unit);
    at[size_t(x)] = xa, weight[size_t(x)] = (256 - w) | w << 16;
  }
  parallel(0, r.h(), [&](int a, int b) {
    std::vector<uint16_t> top(at.size() * 4), bottom(top.size());
    int top_y = -1, bottom_y = -1;
    auto stretch = [&](std::vector<uint16_t> &to, int y) {
      uint8_t pair[8]; // a single column is its own neighbour
      const uint8_t *s = small.row(y);
      if (small.w == 1) std::memcpy(pair, s, 4), std::memcpy(pair + 4, s, 4), s = pair;
      row_stretch(to.data(), s, at.data(), weight.data(), r.w());
    };
    for (int y = a; y < b; y++) {
      const int sy = std::max(0, 2 * y + 1 - f), ya = sy / (2 * f), yb = std::min(ya + 1, small.h - 1);
      if (bottom_y == ya) top.swap(bottom), std::swap(top_y, bottom_y);
      if (top_y != ya) stretch(top, ya), top_y = ya;
      if (bottom_y != yb) stretch(bottom, yb), bottom_y = yb;
      row_mix(img.row(r.y0 + y) + r.x0 * 4, top.data(), bottom.data(), sy % (2 * f) * unit, r.w());
    }
  });
}

void over(Image &dst, const Image &src, Rect r, double opacity) {
  const int o = int(std::lround(std::clamp(opacity, 0.0, 1.0) * 255));
  if (r.empty() || !o) return;
  parallel(r.y0, r.y1, [&](int a, int b) {
    for (int y = a; y < b; y++) row_over(dst.row(y) + r.x0 * 4, src.row(y) + r.x0 * 4, r.w(), o);
  });
}

void screen(Image &dst, const Image &src, Rect r, double opacity) {
  const int o = int(std::lround(std::clamp(opacity, 0.0, 1.0) * 255));
  if (r.empty() || !o) return;
  parallel(r.y0, r.y1, [&](int a, int b) {
    for (int y = a; y < b; y++) row_screen(dst.row(y) + r.x0 * 4, src.row(y) + r.x0 * 4, r.w(), o);
  });
}

} // namespace pkv
