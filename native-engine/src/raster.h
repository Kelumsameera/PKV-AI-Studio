// CPU pixel operations on premultiplied BGRA images.
#pragma once
#include <algorithm>
#include <cstdint>
#include <functional>
#include <vector>

namespace pkv {

struct Image {
  int w = 0, h = 0;
  std::vector<uint8_t> px;
  void resize(int width, int height) {
    w = width;
    h = height;
    px.resize(size_t(w) * size_t(h) * 4);
  }
  uint8_t *row(int y) { return px.data() + size_t(y) * size_t(w) * 4; }
  const uint8_t *row(int y) const { return px.data() + size_t(y) * size_t(w) * 4; }
};

struct Rect {
  int x0 = 0, y0 = 0, x1 = 0, y1 = 0;
  bool empty() const { return x0 >= x1 || y0 >= y1; }
  int w() const { return x1 - x0; }
  int h() const { return y1 - y0; }
  Rect grow(int by, int w, int h) const {
    return {std::max(0, x0 - by), std::max(0, y0 - by), std::min(w, x1 + by), std::min(h, y1 + by)};
  }
};

inline int div255(int v) { return (v + 128 + ((v + 128) >> 8)) >> 8; }

/// Runs f(begin, end) over [from, to) on a fixed pool of threads.
void parallel(int from, int to, const std::function<void(int, int)> &f);

void clear(Image &img, Rect r);
/// Gaussian blur; everything outside the image counts as transparent.
void blur(Image &img, Rect r, double sigma);
/// dst = src * opacity over dst.
void over(Image &dst, const Image &src, Rect r, double opacity);
void screen(Image &dst, const Image &src, Rect r, double opacity);

} // namespace pkv
