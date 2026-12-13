#include "compositor.h"
#include <array>
#include <cmath>
#include <cstring>
#include <numbers>

namespace pkv {
namespace {

uint8_t byte(double v) { return uint8_t(std::lround(std::clamp(v, 0.0, 255.0))); }

/// Signed distance to a mask outline in clip coordinates, positive inside.
double mask_distance(const std::string &kind, double x, double y, double w, double h, double size) {
  if (kind == "split") return (size - 0.5) * h - y;
  const double a = std::max(1e-3, w / 2 * size), b = std::max(1e-3, h / 2 * size);
  if (kind == "ellipse") {
    double k = std::hypot(x / a, y / b), g = std::hypot(x / (a * a), y / (b * b));
    return g < 1e-9 ? std::min(a, b) : k * (1 - k) / g;
  }
  const double r = std::min({h * 0.03, a, b});
  const double qx = std::abs(x) - a + r, qy = std::abs(y) - b + r;
  return r - std::hypot(std::max(qx, 0.0), std::max(qy, 0.0)) - std::min(std::max(qx, qy), 0.0);
}

void tone_area(Image &img, Rect r, const Tone &tone) {
  if (r.empty()) return;
  parallel(r.y0, r.y1, [&](int a, int b) {
    for (int y = a; y < b; y++) row_tone(img.row(y) + r.x0 * 4, r.w(), tone);
  });
}

void copy_area(Image &to, const Image &from, Rect r) {
  if (r.empty()) return;
  parallel(r.y0, r.y1, [&](int a, int b) {
    for (int y = a; y < b; y++) std::memcpy(to.row(y) + r.x0 * 4, from.row(y) + r.x0 * 4, size_t(r.w()) * 4);
  });
}

} // namespace

Compositor::Compositor(const Job &job) : Scene(job) {
  canvas_.resize(w_, h_);
  layer_.resize(w_, h_);
}

void Compositor::begin() {
  canvas_.resize(w_, h_);
  parallel(0, h_, [&](int a, int b) {
    auto *px = reinterpret_cast<uint32_t *>(canvas_.row(a));
    std::fill(px, px + size_t(b - a) * size_t(w_), 0xff000000u);
  });
}

void Compositor::text(const Clip &c, const Affine &m, int64_t local, double sigma, double opacity) {
  double alpha = 1;
  Rect r = text_renderer().draw(layer_, *c.text, m, local, c.duration, alpha);
  soften(layer_, r, sigma);
  over(canvas_, layer_, r, opacity * alpha);
}

void Compositor::picture(const Layer &l) {
  const int pad = int(std::ceil(std::max(l.sigma, l.glow) * 3));
  if (!pad) {
    // Each row goes through every step at once, while it is in the CPU cache.
    const int o = int(std::lround(l.opacity * 255));
    if (o)
      media(nullptr, 0, l, [&](int y, int x0, uint8_t *row, int n) {
        if (l.tone) row_tone(row, n, *l.tone);
        row_over(canvas_.row(y) + x0 * 4, row, n, o);
      });
    return;
  }
  // A blur also gathers what lies just outside the canvas, so draw with a margin.
  wide_.resize(w_ + 2 * pad, h_ + 2 * pad);
  auto inside = [&](const Image &from, Rect r) {
    const Rect in{std::max(r.x0 - pad, 0), std::max(r.y0 - pad, 0), std::min(r.x1 - pad, w_), std::min(r.y1 - pad, h_)};
    if (in.empty()) return Rect{};
    parallel(in.y0, in.y1, [&](int a, int b) {
      for (int row = a; row < b; row++) std::memcpy(layer_.row(row) + in.x0 * 4, from.row(row + pad) + (in.x0 + pad) * 4, size_t(in.w()) * 4);
    });
    return in;
  };
  const Rect drawn = media(&wide_, pad, l);
  if (l.glow) {
    scratch_.resize(wide_.w, wide_.h);
    copy_area(scratch_, wide_, drawn);
  }
  Rect r = drawn;
  if (l.tone) tone_area(wide_, r, *l.tone);
  soften(wide_, r, l.sigma);
  r = inside(wide_, r);
  over(canvas_, layer_, r, l.opacity);
  if (!l.glow) return;
  r = drawn;
  soften(scratch_, r, l.glow);
  r = inside(scratch_, r);
  parallel(r.y0, r.y1, [&](int a, int b) {
    for (int y = a; y < b; y++) {
      uint8_t *p = layer_.row(y) + r.x0 * 4;
      for (int n = 0; n < r.w(); n++, p += 4)
        for (int k = 0; k < 3; k++) p[k] = uint8_t(std::clamp(p[k] * 1.35 - p[3] * 0.25, 0.0, double(p[3])));
    }
  });
  screen(canvas_, layer_, r, l.opacity * l.glow_strength);
}

/// Blurs a drawn area and grows it by what the blur spreads into.
void Compositor::soften(Image &img, Rect &r, double sigma) {
  if (sigma <= 0 || r.empty()) return;
  const Rect grown = r.grow(int(std::ceil(sigma * 3)), img.w, img.h);
  // Only the drawn area has been written so far.
  clear(img, {grown.x0, grown.y0, grown.x1, r.y0});
  clear(img, {grown.x0, r.y1, grown.x1, grown.y1});
  clear(img, {grown.x0, r.y0, r.x0, r.y1});
  clear(img, {r.x1, r.y0, grown.x1, r.y1});
  r = grown;
  blur(img, r, sigma);
}

/// Draws a clip's picture into target, which has a margin of pad around the canvas,
/// or row by row into sink.
Rect Compositor::media(Image *target, int pad, const Layer &l, const Sink &sink) {
  const Clip &c = l.clip;
  Affine m = l.m;
  m.e += pad, m.f += pad;
  const double scale = l.scale;
  VideoSource &src = source(c);
  const Image *img = &src.at(c.source_time(l.local), w_, h_, scale);
  const Placement spot = place({c, l.local, m, scale, 1, nullptr, 0, 0}, src.width(), src.height(), pad);
  const double w = spot.w, h = spot.h, x0 = spot.x0, x1 = spot.x1, y0 = spot.y0, y1 = spot.y1;
  const Rect r = spot.area;
  if (r.empty()) return r;

  const bool pixelate = l.cells > 0, masked = !c.mask.empty();
  const bool plain = !pixelate && !masked && m.b == 0 && m.c == 0 && m.a > 0;
  // Nearly all footage is unscaled on whole pixels: copy rows directly.
  const double ox = m.e - m.a * w / 2, oy = m.f - m.d * h / 2;
  if (plain && std::abs(img->w - w * m.a) < 0.51 && std::abs(img->h - h * m.d) < 0.51 && std::abs(ox - std::round(ox)) < 1e-3 &&
      std::abs(oy - std::round(oy)) < 1e-3 && x1 - x0 == w && y1 - y0 == h) {
    const int ix = int(std::lround(ox)), iy = int(std::lround(oy));
    parallel(r.y0, r.y1, [&](int a, int b) {
      std::vector<uint8_t> line(sink ? size_t(r.w()) * 4 : 0);
      for (int y = a; y < b; y++) {
        const int sy = std::clamp(y - iy, 0, img->h - 1), from = std::max(r.x0, ix), to = std::min(r.x1, ix + img->w);
        uint8_t *d = sink ? line.data() : target->row(y) + r.x0 * 4;
        if (to - from < r.w()) std::memset(d, 0, size_t(r.w()) * 4);
        if (to > from) std::memcpy(d + (from - r.x0) * 4, img->row(sy) + (from - ix) * 4, size_t(to - from) * 4);
        if (sink) sink(y, r.x0, d, r.w());
      }
    });
    return r;
  }

  if (pixelate) {
    const int th = std::min(l.cells, img->h), tw = std::max(1, int(std::lround(double(th) * img->w / img->h)));
    pixels_.resize(tw, th);
    parallel(0, th, [&](int a, int b) {
      for (int y = a; y < b; y++)
        for (int x = 0; x < tw; x++) {
          int64_t sum[4] = {}, n = 0;
          const int sy0 = y * img->h / th, sx0 = x * img->w / tw;
          for (int sy = sy0; sy < std::max(sy0 + 1, (y + 1) * img->h / th); sy++)
            for (int sx = sx0; sx < std::max(sx0 + 1, (x + 1) * img->w / tw); sx++, n++)
              for (int k = 0; k < 4; k++) sum[k] += img->row(std::min(sy, img->h - 1))[std::min(sx, img->w - 1) * 4 + k];
          for (int k = 0; k < 4; k++) pixels_.row(y)[x * 4 + k] = uint8_t((sum[k] + n / 2) / n);
        }
    });
    img = &pixels_;
  }

  const double det = m.a * m.d - m.b * m.c;
  const double ia = m.d / det, ib = -m.b / det, ic = -m.c / det, id = m.a / det;
  const double size = unit(c.at(MaskSize, l.local) / 100), feather = c.at(MaskFeather, l.local) / 100 * h * 0.25;
  const double step_x = img->w / w, step_y = img->h / h;
  auto pixel = [&](uint8_t *d, double lx, double ly) {
    double cover = std::min({lx - x0, x1 - lx, ly - y0, y1 - ly}) * scale + 0.5;
    if (cover > 0 && masked) {
      double sd = mask_distance(c.mask, lx, ly, w, h, size);
      cover = unit(cover) * (feather > 0.5 ? 0.5 * std::erfc(-sd / (feather * std::numbers::sqrt2)) : unit(sd * scale + 0.5));
    }
    const int k = int(std::min(1.0, cover) * 256);
    if (k <= 0) return void(std::memset(d, 0, 4));
    double u = (lx + w / 2) * step_x, v = (ly + h / 2) * step_y;
    if (pixelate) {
      const uint8_t *s = img->row(std::clamp(int(v), 0, img->h - 1)) + std::clamp(int(u), 0, img->w - 1) * 4;
      for (int i = 0; i < 4; i++) d[i] = uint8_t((s[i] * k) >> 8);
      return;
    }
    u = std::clamp(u - 0.5, 0.0, img->w - 1.0);
    v = std::clamp(v - 0.5, 0.0, img->h - 1.0);
    const int ux = int(u), vy = int(v), fu = int((u - ux) * 256), fv = int((v - vy) * 256);
    const uint8_t *p = img->row(vy) + ux * 4, *q = img->row(std::min(vy + 1, img->h - 1)) + ux * 4;
    const int next = ux + 1 < img->w ? 4 : 0;
    for (int i = 0; i < 4; i++) {
      int t = p[i] * (256 - fu) + p[i + next] * fu, e = q[i] * (256 - fu) + q[i + next] * fu;
      int value = (t * (256 - fv) + e * fv + 32768) >> 16;
      d[i] = uint8_t((value * k) >> 8);
    }
  };

  // Without rotation every row reads the same columns, so these are worked out once.
  const bool upright = !pixelate && !masked && m.b == 0 && m.c == 0 && img->w > 1;
  std::vector<int32_t> at;
  std::vector<uint32_t> weight;
  int in0 = r.w(), in1 = 0; // columns fully inside the picture
  if (upright) {
    at.resize(size_t(r.w())), weight.resize(size_t(r.w()));
    double lx = ia * (r.x0 + 0.5 - m.e);
    for (int i = 0; i < r.w(); i++, lx += ia) {
      const double u = std::clamp((lx + w / 2) * step_x - 0.5, 0.0, img->w - 1.0);
      const int ux = std::min(int(u), img->w - 2);
      const uint32_t fu = uint32_t((u - ux) * 256);
      at[size_t(i)] = ux, weight[size_t(i)] = (256 - fu) | fu << 16;
      if (std::min(lx - x0, x1 - lx) * scale + 0.5 >= 1) in0 = std::min(in0, i), in1 = i + 1;
    }
  }
  parallel(r.y0, r.y1, [&](int a, int b) {
    std::vector<uint8_t> line(sink ? size_t(r.w()) * 4 : 0);
    std::vector<uint16_t> top, bottom;
    int top_y = -1, bottom_y = -1;
    auto stretch = [&](std::vector<uint16_t> &to, int sy) {
      to.resize(size_t(in1 - in0) * 4);
      row_stretch(to.data(), img->row(sy), &at[size_t(in0)], &weight[size_t(in0)], in1 - in0);
    };
    for (int y = a; y < b; y++) {
      uint8_t *d = sink ? line.data() : target->row(y) + r.x0 * 4;
      double px = r.x0 + 0.5 - m.e, py = y + 0.5 - m.f;
      double lx = ia * px + ic * py, ly = ib * px + id * py;
      const bool fast = upright && in1 > in0 && std::min(ly - y0, y1 - ly) * scale + 0.5 >= 1;
      for (int i = 0; i < r.w(); i++, lx += ia, ly += ib)
        if (!fast || i < in0 || i >= in1) pixel(d + i * 4, lx, ly);
      if (fast) {
        const double v = std::clamp((ly + h / 2) * step_y - 0.5, 0.0, img->h - 1.0);
        const int vy = int(v), below = std::min(vy + 1, img->h - 1);
        if (bottom_y == vy) top.swap(bottom), std::swap(top_y, bottom_y);
        if (top_y != vy) stretch(top, vy), top_y = vy;
        if (bottom_y != below) stretch(bottom, below), bottom_y = below;
        row_mix(d + in0 * 4, top.data(), bottom.data(), int((v - vy) * 256), in1 - in0);
      }
      if (sink) sink(y, r.x0, d, r.w());
    }
  });
  return r;
}

void Compositor::grade(const Tone *tone, double sigma, double opacity) {
  const int o = int(std::lround(opacity * 255));
  const Rect all{0, 0, w_, h_};
  if (!o) return;
  if (sigma > 0) {
    scratch_.resize(w_, h_);
    copy_area(scratch_, canvas_, all);
    if (tone) tone_area(scratch_, all, *tone);
    blur(scratch_, all, sigma);
    over(canvas_, scratch_, all, opacity);
  } else if (o == 255) {
    tone_area(canvas_, all, *tone); // the canvas is opaque, so this replaces it
  } else {
    parallel(0, h_, [&](int a, int b) {
      std::vector<uint8_t> line(size_t(w_) * 4);
      for (int y = a; y < b; y++) {
        std::memcpy(line.data(), canvas_.row(y), line.size());
        row_tone(line.data(), w_, *tone);
        row_over(canvas_.row(y), line.data(), w_, o);
      }
    });
  }
}

void Compositor::vignette(double strength) {
  if (falloff_.empty()) {
    falloff_.resize(size_t(w_) * size_t(h_));
    const double r0 = std::min(w_, h_) * 0.35, r1 = std::hypot(w_, h_) / 2;
    for (int y = 0; y < h_; y++)
      for (int x = 0; x < w_; x++)
        falloff_[size_t(y) * size_t(w_) + size_t(x)] = float(255 * unit((std::hypot(x + 0.5 - w_ / 2.0, y + 0.5 - h_ / 2.0) - r0) / (r1 - r0)));
  }
  parallel(0, h_, [&](int a, int b) {
    std::vector<uint8_t> line(static_cast<size_t>(w_));
    for (int y = a; y < b; y++) {
      const float *f = &falloff_[size_t(y) * size_t(w_)], k = float(strength);
      for (int x = 0; x < w_; x++) line[size_t(x)] = uint8_t(255.5f - f[x] * k);
      row_multiply(canvas_.row(y), line.data(), w_);
    }
  });
}

void Compositor::split(int shift) {
  if (shift <= 0) return;
  parallel(0, h_, [&](int a, int b) {
    std::vector<uint8_t> line(size_t(w_) * 4);
    for (int y = a; y < b; y++) {
      uint8_t *p = canvas_.row(y);
      std::memcpy(line.data(), p, line.size());
      for (int x = 0; x < w_; x++) {
        p[x * 4] = line[size_t(std::max(x - shift, 0)) * 4];
        p[x * 4 + 2] = line[size_t(std::min(x + shift, w_ - 1)) * 4 + 2];
      }
    }
  });
}

void Compositor::sharpen(double amount, int distance) {
  const int k = int(std::lround(amount * 64)); // each neighbour counts a quarter
  if (k <= 0) return;
  scratch_.resize(w_, h_);
  copy_area(scratch_, canvas_, {0, 0, w_, h_});
  parallel(0, h_, [&](int a, int b) {
    for (int y = a; y < b; y++) {
      const uint8_t *s = scratch_.row(y), *up = scratch_.row(std::max(y - distance, 0)), *down = scratch_.row(std::min(y + distance, h_ - 1));
      uint8_t *d = canvas_.row(y);
      auto pixel = [&](int x, int left, int right) {
        for (int c = 0; c < 3; c++) {
          const int v = s[x * 4 + c], around = s[left * 4 + c] + s[right * 4 + c] + up[x * 4 + c] + down[x * 4 + c];
          d[x * 4 + c] = uint8_t(std::clamp(v + (((v * 4 - around) * k + 128) >> 8), 0, 255));
        }
      };
      for (int x = 0; x < w_; x++) pixel(x, std::max(x - distance, 0), std::min(x + distance, w_ - 1));
    }
  });
}

void Compositor::lights(const std::vector<Light> &all) {
  parallel(0, h_, [&](int a, int b) {
    std::vector<float> sum(size_t(w_) * 3);
    for (int y = a; y < b; y++) {
      std::fill(sum.begin(), sum.end(), 0.0f);
      for (auto &l : all) {
        const double dy = y + 0.5 - l.y, reach = l.radius * l.radius - dy * dy;
        if (reach <= 0) continue;
        const int from = std::clamp(int(l.x - std::sqrt(reach)) - 1, 0, w_), to = std::clamp(int(l.x + std::sqrt(reach)) + 2, 0, w_);
        const float bgr[3] = {float(l.b), float(l.g), float(l.r)}, scale = float(1 / (l.radius * l.radius));
        for (int x = from; x < to; x++) {
          const float dx = float(x + 0.5 - l.x), f = 1 - (dx * dx + float(dy * dy)) * scale;
          if (f > 0)
            for (int c = 0; c < 3; c++) sum[size_t(x * 3 + c)] += bgr[c] * f * f * f;
        }
      }
      uint8_t *p = canvas_.row(y);
      for (int x = 0; x < w_; x++)
        for (int c = 0; c < 3; c++)
          if (const float v = std::min(sum[size_t(x * 3 + c)], 1.0f); v > 0) p[x * 4 + c] = uint8_t(p[x * 4 + c] + float(255 - p[x * 4 + c]) * v + 0.5f);
    }
  });
}

void Compositor::letterbox(int bar) {
  for (int y = 0; y < h_; y++)
    if (y < bar || y >= h_ - bar)
      for (int x = 0; x < w_; x++) std::memset(canvas_.row(y) + x * 4, 0, 3);
}

void Compositor::grain(unsigned gx, unsigned gy, int weight) {
  const auto &noise = grain_noise();
  parallel(0, h_, [&](int a, int b) {
    for (int y = a; y < b; y++) {
      const uint8_t *g = &noise[((unsigned(y) + gy) & 255) * 256];
      for (int x = 0, n; x < w_; x += n) {
        const int from = int((unsigned(x) + gx) & 255);
        n = std::min(256 - from, w_ - x);
        row_grain(canvas_.row(y) + x * 4, g + from, n, weight);
      }
    }
  });
}

void Compositor::cover(int value, double alpha) {
  const int a = int(std::lround(unit(alpha) * 255));
  if (!a) return;
  parallel(0, h_, [&](int from, int to) {
    for (int y = from; y < to; y++) row_cover(canvas_.row(y), w_, value, a);
  });
}

void Compositor::leak(double strength, double x) {
  const double r = w_ * 0.6;
  strength = unit(strength);
  // Colour stops, premultiplied, in BGR order at the centre, middle and rim.
  const double mid = strength * 0.45;
  std::array<std::array<uint8_t, 3>, 513> ramp;
  for (size_t i = 0; i <= 512; i++) {
    const double t = double(i) / 512, u = t < 0.5 ? t * 2 : t * 2 - 1;
    const double alpha = t < 0.5 ? strength + (mid - strength) * u : mid * (1 - u);
    const double g = t < 0.5 ? 170 - 90 * u : 80 - 20 * u, b = t < 0.5 ? 70 - 30 * u : 40 - 10 * u;
    ramp[i] = {byte(b * alpha), byte(g * alpha), byte(255 * alpha)};
  }
  parallel(0, std::min(h_, int(std::ceil(r))), [&](int a, int b) {
    for (int y = a; y < b; y++) {
      const double dy = (y + 0.5) * (y + 0.5), reach = std::sqrt(std::max(0.0, r * r - dy));
      const int from = std::clamp(int(x - reach) - 1, 0, w_), to = std::clamp(int(x + reach) + 2, 0, w_);
      uint8_t *p = canvas_.row(y) + from * 4;
      for (int i = from; i < to; i++, p += 4) {
        const double dx = i + 0.5 - x, d = std::sqrt(dx * dx + dy) / r;
        if (d >= 1) continue;
        auto &s = ramp[size_t(d * 512)];
        for (size_t k = 0; k < 3; k++) p[k] = uint8_t(p[k] + div255(s[k] * (255 - p[k])));
      }
    }
  });
}

void Compositor::remember() {
  before_.resize(w_, h_);
  copy_area(before_, canvas_, {0, 0, w_, h_});
}

void Compositor::reveal(const std::string &kind, double e) {
  auto outside = [&](auto inside) {
    parallel(0, h_, [&](int a, int b) {
      for (int y = a; y < b; y++)
        for (int x = 0; x < w_; x++) {
          const int k = int(unit(inside(x + 0.5, y + 0.5) + 0.5) * 256);
          if (k == 256) continue;
          uint8_t *p = canvas_.row(y) + x * 4;
          const uint8_t *q = before_.row(y) + x * 4;
          for (int i = 0; i < 3; i++) p[i] = uint8_t((p[i] * k + q[i] * (256 - k)) >> 8);
        }
    });
  };
  if (kind == "wipe") outside([&](double x, double) { return w_ * e - x; });
  else if (kind == "iris") outside([&](double x, double y) { return std::hypot(w_, h_) / 2 * e - std::hypot(x - w_ / 2.0, y - h_ / 2.0); });
  else outside([&](double, double y) { return h_ / 8.0 * e - std::fmod(y, h_ / 8.0); });
}

} // namespace pkv
