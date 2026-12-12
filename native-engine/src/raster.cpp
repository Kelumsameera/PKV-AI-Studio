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

// One box pass of radius r along a line of n pixels, stride bytes apart.
void box(const uint8_t *src, uint8_t *dst, int n, ptrdiff_t stride, int r) {
  const uint32_t scale = (1u << 24) / uint32_t(2 * r + 1);
  uint32_t sum[4] = {};
  for (int i = 0; i < std::min(r, n); i++)
    for (int c = 0; c < 4; c++) sum[c] += src[i * stride + c];
  for (int i = 0; i < n; i++) {
    if (i + r < n)
      for (int c = 0; c < 4; c++) sum[c] += src[(i + r) * stride + c];
    for (int c = 0; c < 4; c++) dst[i * stride + c] = uint8_t((sum[c] * scale + (1u << 23)) >> 24);
    if (i - r >= 0)
      for (int c = 0; c < 4; c++) sum[c] -= src[(i - r) * stride + c];
  }
}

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
          box(tmp.data(), img.row(y), img.w, 4, r);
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
          for (int i = 0; i < n; i++) box(&one[size_t(i) * 4], &two[size_t(i) * 4], img.h, 64, r);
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
  while (sigma / (f * 2) >= 3) f *= 2;
  Image small;
  small.resize((r.w() + f - 1) / f, (r.h() + f - 1) / f);
  parallel(0, small.h, [&](int a, int b) {
    for (int y = a; y < b; y++)
      for (int x = 0; x < small.w; x++) {
        int sum[4] = {};
        for (int j = y * f; j < std::min(r.h(), y * f + f); j++) {
          const uint8_t *s = img.row(r.y0 + j) + (r.x0 + x * f) * 4;
          for (int i = 0, n = std::min(f, r.w() - x * f); i < n * 4; i++) sum[i & 3] += s[i];
        }
        for (int c = 0; c < 4; c++) small.row(y)[x * 4 + c] = uint8_t((sum[c] + f * f / 2) / (f * f));
      }
  });
  blur_full(small, sigma / f);
  parallel(0, r.h(), [&](int a, int b) {
    for (int y = a; y < b; y++) {
      uint8_t *d = img.row(r.y0 + y) + r.x0 * 4;
      if (f == 1) {
        std::memcpy(d, small.row(y), size_t(r.w()) * 4);
        continue;
      }
      // Positions in 1/(2f) of a small pixel keep the upscale exact and centred.
      int sy = 2 * y + 1 - f, ya = sy < 0 ? 0 : sy / (2 * f), fy = sy < 0 ? 0 : sy % (2 * f);
      const uint8_t *p = small.row(ya), *q = small.row(std::min(ya + 1, small.h - 1));
      for (int x = 0; x < r.w(); x++) {
        int sx = 2 * x + 1 - f, xa = sx < 0 ? 0 : sx / (2 * f), fx = sx < 0 ? 0 : sx % (2 * f);
        int xb = std::min(xa + 1, small.w - 1);
        for (int c = 0; c < 4; c++) {
          int top = p[xa * 4 + c] * (2 * f - fx) + p[xb * 4 + c] * fx;
          int bottom = q[xa * 4 + c] * (2 * f - fx) + q[xb * 4 + c] * fx;
          d[x * 4 + c] = uint8_t((top * (2 * f - fy) + bottom * fy + 2 * f * f) / (4 * f * f));
        }
      }
    }
  });
}

void over(Image &dst, const Image &src, Rect r, double opacity) {
  const int o = int(std::lround(std::clamp(opacity, 0.0, 1.0) * 255));
  if (r.empty() || !o) return;
  parallel(r.y0, r.y1, [&](int a, int b) {
    for (int y = a; y < b; y++) {
      const uint8_t *s = src.row(y) + r.x0 * 4;
      uint8_t *d = dst.row(y) + r.x0 * 4;
      for (int x = 0; x < r.w(); x++, s += 4, d += 4) {
        const int keep = 255 - div255(s[3] * o);
        for (int c = 0; c < 4; c++) d[c] = uint8_t(std::min(255, div255(s[c] * o) + div255(d[c] * keep)));
      }
    }
  });
}

void screen(Image &dst, const Image &src, Rect r, double opacity) {
  const int o = int(std::lround(std::clamp(opacity, 0.0, 1.0) * 255));
  if (r.empty() || !o) return;
  parallel(r.y0, r.y1, [&](int a, int b) {
    for (int y = a; y < b; y++) {
      const uint8_t *s = src.row(y) + r.x0 * 4;
      uint8_t *d = dst.row(y) + r.x0 * 4;
      for (int x = 0; x < r.w() * 4; x++) d[x] = uint8_t(d[x] + div255(div255(s[x] * o) * (255 - d[x])));
    }
  });
}

} // namespace pkv
