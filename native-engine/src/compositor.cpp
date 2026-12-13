#include "compositor.h"
#include <array>
#include <cmath>
#include <cstring>
#include <numbers>
#include <random>

namespace pkv {
namespace {

constexpr double pi = std::numbers::pi;
double unit(double v) { return std::clamp(v, 0.0, 1.0); }
double ease(double t) { return t * t * (3 - 2 * t); }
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

/// Tone curve, saturation, black and white, sepia. Returns false if nothing changes.
bool make_tone(const Clip &c, int64_t local, Tone &out) {
  const double ex = c.at(Exposure, local) / 100, br = c.at(Brightness, local) / 100, co = c.at(Contrast, local) / 100;
  const double te = c.at(Temperature, local) / 100, hi = c.at(Highlights, local) / 100, sh = c.at(Shadows, local) / 100;
  const double sat = c.at(Saturation, local) / 100;
  const bool tone = ex || br || co || te || hi || sh, mono = c.has("mono"), sepia = c.has("sepia");
  if (!tone && !sat && !mono && !sepia) return false;

  const double gains[3] = {1 - te * 0.28, 1 + te * 0.03, 1 + te * 0.22};
  for (int k = 0; k < 3; k++)
    for (int i = 0; i < 256; i++) {
      double v = i / 255.0 * std::exp2(ex * 2) * gains[k] + br * 0.4;
      v = (v - 0.5) * (co < 0 ? 1 + co * 0.8 : 1 + co * 1.5) + 0.5;
      double p = unit(v);
      v += sh * 0.35 * p * (1 - p) * (1 - p) * 4 + hi * 0.35 * p * p * (1 - p) * 4;
      out.lut[k][i] = byte(v * 255);
    }

  using Matrix = std::array<double, 9>; // RGB rows
  auto times = [](const Matrix &a, const Matrix &b) {
    Matrix m{};
    for (size_t i = 0; i < 3; i++)
      for (size_t j = 0; j < 3; j++)
        for (size_t k = 0; k < 3; k++) m[i * 3 + j] += a[i * 3 + k] * b[k * 3 + j];
    return m;
  };
  Matrix m{1, 0, 0, 0, 1, 0, 0, 0, 1};
  auto saturate = [&](double s) {
    const double g[3] = {0.2126, 0.7152, 0.0722};
    Matrix n;
    for (size_t i = 0; i < 9; i++) n[i] = g[i % 3] * (1 - s) + (i % 4 == 0 ? s : 0);
    m = times(n, m);
  };
  if (sat) saturate(1 + sat);
  if (mono) saturate(0);
  if (sepia) {
    Matrix n{0.393, 0.769, 0.189, 0.349, 0.686, 0.168, 0.272, 0.534, 0.131};
    for (size_t i = 0; i < 9; i++) n[i] = n[i] * 0.85 + (i % 4 == 0 ? 0.15 : 0);
    m = times(n, m);
  }
  out.mix = sat || mono || sepia;
  for (size_t i = 0; i < 9; i++) out.matrix[i] = int(std::lround(m[i] * 4096));
  return true;
}

} // namespace

Compositor::Compositor(const Job &job) : job_(job), w_(job.width), h_(job.height) {
  canvas_.resize(w_, h_);
  layer_.resize(w_, h_);
}

VideoSource &Compositor::source(const Clip &c) {
  auto &s = sources_[&c];
  if (!s) s = std::make_unique<VideoSource>(c.asset->path, c.asset->kind == "image");
  return *s;
}

void Compositor::draw(int64_t now) {
  canvas_.resize(w_, h_);
  parallel(0, h_, [&](int a, int b) {
    auto *px = reinterpret_cast<uint32_t *>(canvas_.row(a));
    std::fill(px, px + size_t(b - a) * size_t(w_), 0xff000000u);
  });
  for (auto &track : job_.tracks) {
    if (track.kind == "audio" || track.hidden) continue;
    for (size_t i = 0; i < track.clips.size(); i++) {
      const Clip &c = track.clips[i];
      // The outgoing side of a transition is still needed after its clip ends.
      const int64_t tail = i + 1 < track.clips.size() ? track.clips[i + 1].transition_us : 0;
      if (now >= c.end() + tail) {
        sources_.erase(&c);
        if (c.text && text_) text_->forget(*c.text);
      }
      if (now < c.start || now >= c.end()) continue;
      const double t = c.transition_us > 0 ? double(now - c.start) / double(c.transition_us) : 1;
      if (t < 1) {
        const Clip *prev = i && track.clips[i - 1].end() == c.start ? &track.clips[i - 1] : nullptr;
        transition(c, now, t, prev);
      } else layer(c, now - c.start, {});
    }
  }
}

void Compositor::layer(const Clip &c, int64_t local, Draw d) {
  if (!c.asset && !c.text) {
    grade(c, local);
    overlays(c, local);
    return;
  }
  double opacity = unit(c.at(Opacity, local) / 100) * d.alpha;
  if (opacity <= 0) return;
  double x = c.at(X, local) / 100 * w_ + d.dx * w_, y = c.at(Y, local) / 100 * h_;
  if (c.has("shake")) {
    double t = double(local) / 1e6;
    x += (std::sin(t * 31) + std::sin(t * 47 + 1)) * w_ * 0.004;
    y += (std::sin(t * 37 + 2) + std::sin(t * 53)) * h_ * 0.005;
  }
  const double ax = (c.at(AnchorX, local) / 100 - 0.5) * w_, ay = (c.at(AnchorY, local) / 100 - 0.5) * h_;
  const double scale = c.at(Scale, local) / 100 * d.zoom, angle = c.at(Rotation, local) * pi / 180;
  if (scale > 1e-4) {
    const double sx = c.has("mirror") ? -scale : scale;
    Affine m{std::cos(angle) * sx, std::sin(angle) * sx, -std::sin(angle) * scale, std::cos(angle) * scale, 0, 0};
    m.e = w_ / 2.0 + x + ax - m.a * ax - m.c * ay;
    m.f = h_ / 2.0 + y + ay - m.b * ax - m.d * ay;
    if (c.text) {
      if (!text_) text_ = make_text_renderer(w_, h_);
      double alpha = 1;
      Rect r = text_->draw(layer_, *c.text, m, local, c.duration, alpha);
      soften(layer_, r, d.blur * h_);
      over(canvas_, layer_, r, opacity * alpha);
    } else {
      VideoSource &src = source(c);
      const double sigma = (d.blur + (c.has("blur") ? 0.012 : 0)) * h_;
      const double glow = c.has("glow") ? src.height() * std::min(w_ / src.width(), h_ / src.height()) * 0.035 : 0;
      const int pad = int(std::ceil(std::max(sigma, glow) * 3));
      if (!pad) {
        // Each row goes through every step at once, while it is in the CPU cache.
        Tone tone;
        const bool toned = make_tone(c, local, tone);
        const int o = int(std::lround(opacity * 255));
        if (o)
          media(nullptr, 0, c, local, m, scale, [&](int y, int x0, uint8_t *row, int n) {
            if (toned) row_tone(row, n, tone);
            row_over(canvas_.row(y) + x0 * 4, row, n, o);
          });
      } else {
        // A blur also gathers what lies just outside the canvas, so draw with a margin.
        m.e += pad, m.f += pad;
        wide_.resize(w_ + 2 * pad, h_ + 2 * pad);
        auto inside = [&](const Image &from, Rect r) {
          const Rect in{std::max(r.x0 - pad, 0), std::max(r.y0 - pad, 0), std::min(r.x1 - pad, w_), std::min(r.y1 - pad, h_)};
          if (in.empty()) return Rect{};
          parallel(in.y0, in.y1, [&](int a, int b) {
            for (int row = a; row < b; row++) std::memcpy(layer_.row(row) + in.x0 * 4, from.row(row + pad) + (in.x0 + pad) * 4, size_t(in.w()) * 4);
          });
          return in;
        };
        const Rect drawn = media(&wide_, pad, c, local, m, scale);
        if (glow) {
          scratch_.resize(wide_.w, wide_.h);
          parallel(drawn.y0, drawn.y1, [&](int a, int b) {
            for (int row = a; row < b; row++) std::memcpy(scratch_.row(row) + drawn.x0 * 4, wide_.row(row) + drawn.x0 * 4, size_t(drawn.w()) * 4);
          });
        }
        Rect r = drawn;
        colour(wide_, r, c, local);
        soften(wide_, r, sigma);
        r = inside(wide_, r);
        over(canvas_, layer_, r, opacity);
        if (glow) {
          r = drawn;
          soften(scratch_, r, glow);
          r = inside(scratch_, r);
          parallel(r.y0, r.y1, [&](int a, int b) {
            for (int yy = a; yy < b; yy++) {
              uint8_t *p = layer_.row(yy) + r.x0 * 4;
              for (int n = 0; n < r.w(); n++, p += 4)
                for (int k = 0; k < 3; k++) p[k] = uint8_t(std::clamp(p[k] * 1.35 - p[3] * 0.25, 0.0, double(p[3])));
            }
          });
          screen(canvas_, layer_, r, opacity * 0.55);
        }
      }
    }
  }
  if (c.asset) overlays(c, local);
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
Rect Compositor::media(Image *target, int pad, const Clip &c, int64_t local, const Affine &m, double scale, const Sink &sink) {
  VideoSource &src = source(c);
  const Image *img = &src.at(c.source_time(local), w_, h_, scale);
  const double fit = std::min(w_ / src.width(), h_ / src.height());
  const double w = src.width() * fit, h = src.height() * fit;
  const double left = unit(c.at(CropL, local) / 100), top = unit(c.at(CropT, local) / 100);
  const double right = unit(c.at(CropR, local) / 100), bottom = unit(c.at(CropB, local) / 100);
  if (left + right >= 1 || top + bottom >= 1) return {};
  const double x0 = -w / 2 + left * w, x1 = w / 2 - right * w, y0 = -h / 2 + top * h, y1 = h / 2 - bottom * h;

  double cx0 = 1e9, cy0 = 1e9, cx1 = -1e9, cy1 = -1e9;
  for (double x : {x0, x1})
    for (double y : {y0, y1}) {
      double cx = m.a * x + m.c * y + m.e, cy = m.b * x + m.d * y + m.f;
      cx0 = std::min(cx0, cx), cx1 = std::max(cx1, cx), cy0 = std::min(cy0, cy), cy1 = std::max(cy1, cy);
    }
  auto bound = [](double v, int hi) { return int(std::clamp(v, 0.0, double(hi))); };
  const int full_w = w_ + 2 * pad, full_h = h_ + 2 * pad;
  const Rect r{bound(std::floor(cx0 + 1e-6), full_w), bound(std::floor(cy0 + 1e-6), full_h), bound(std::ceil(cx1 - 1e-6), full_w), bound(std::ceil(cy1 - 1e-6), full_h)};
  if (r.empty()) return r;

  const bool pixelate = c.has("pixelate"), masked = !c.mask.empty();
  const bool plain = !pixelate && !masked && m.b == 0 && m.c == 0 && m.a > 0;
  // Nearly all footage is unscaled on whole pixels: copy rows directly.
  const double ox = m.e - m.a * w / 2, oy = m.f - m.d * h / 2;
  if (plain && std::abs(img->w - w * m.a) < 0.51 && std::abs(img->h - h * m.d) < 0.51 && std::abs(ox - std::round(ox)) < 1e-3 &&
      std::abs(oy - std::round(oy)) < 1e-3 && left + right + top + bottom == 0) {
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
    const int th = 36, tw = std::max(1, int(std::lround(36.0 * img->w / img->h)));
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
  const double size = unit(c.at(MaskSize, local) / 100), feather = c.at(MaskFeather, local) / 100 * h * 0.25;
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

void Compositor::colour(Image &img, Rect r, const Clip &c, int64_t local) {
  Tone tone;
  if (r.empty() || !make_tone(c, local, tone)) return;
  parallel(r.y0, r.y1, [&](int a, int b) {
    for (int y = a; y < b; y++) row_tone(img.row(y) + r.x0 * 4, r.w(), tone);
  });
}

/// Applies an adjustment layer to everything drawn so far.
void Compositor::grade(const Clip &c, int64_t local) {
  Tone tone;
  const bool toned = make_tone(c, local, tone), soft = c.has("blur");
  const int o = int(std::lround(unit(c.at(Opacity, local) / 100) * 255));
  if ((!toned && !soft) || !o) return;
  if (!soft) {
    parallel(0, h_, [&](int a, int b) {
      std::vector<uint8_t> line(size_t(w_) * 4);
      for (int y = a; y < b; y++) {
        uint8_t *p = canvas_.row(y);
        if (o == 255) {
          row_tone(p, w_, tone); // the canvas is opaque, so this replaces it
          continue;
        }
        std::memcpy(line.data(), p, line.size());
        row_tone(line.data(), w_, tone);
        row_over(p, line.data(), w_, o);
      }
    });
    return;
  }
  const Rect all{0, 0, w_, h_};
  scratch_.resize(w_, h_);
  parallel(0, h_, [&](int a, int b) { std::memcpy(scratch_.row(a), canvas_.row(a), size_t(b - a) * size_t(w_) * 4); });
  colour(scratch_, all, c, local);
  blur(scratch_, all, 0.012 * h_);
  over(canvas_, scratch_, all, o / 255.0);
}

void Compositor::overlays(const Clip &c, int64_t local) {
  const double t = double(local) / 1e6;
  for (auto &e : c.effects) {
    if (e == "vignette") {
      if (vignette_.empty()) {
        vignette_.resize(size_t(w_) * size_t(h_));
        const double r0 = std::min(w_, h_) * 0.35, r1 = std::hypot(w_, h_) / 2;
        for (int y = 0; y < h_; y++)
          for (int x = 0; x < w_; x++)
            vignette_[size_t(y) * size_t(w_) + size_t(x)] = byte(255 * (1 - 0.6 * unit((std::hypot(x + 0.5 - w_ / 2.0, y + 0.5 - h_ / 2.0) - r0) / (r1 - r0))));
      }
      parallel(0, h_, [&](int a, int b) {
        for (int y = a; y < b; y++) {
          row_multiply(canvas_.row(y), &vignette_[size_t(y) * size_t(w_)], w_);
        }
      });
    } else if (e == "letterbox") {
      const int bar = int(std::lround((h_ - w_ / 2.39) / 2));
      for (int y = 0; y < h_; y++)
        if (y < bar || y >= h_ - bar)
          for (int x = 0; x < w_; x++) std::memset(canvas_.row(y) + x * 4, 0, 3);
    } else if (e == "grain") {
      if (grain_.empty()) {
        std::minstd_rand random(1); // fixed seed: equal projects render equal frames
        grain_.resize(256 * 256);
        for (auto &g : grain_) g = uint8_t(random() >> 8);
      }
      const unsigned frame = unsigned(std::floor(t * 24)), gx = frame * 97 % 256, gy = frame * 61 % 256;
      parallel(0, h_, [&](int a, int b) {
        for (int y = a; y < b; y++) {
          const uint8_t *g = &grain_[((unsigned(y) + gy) & 255) * 256];
          for (int x = 0, n; x < w_; x += n) {
            const int from = int((unsigned(x) + gx) & 255);
            n = std::min(256 - from, w_ - x);
            row_grain(canvas_.row(y) + x * 4, g + from, n);
          }
        }
      });
    } else if (e == "leak") leak(0.5 + 0.35 * std::sin(t * 1.3), w_ * (0.5 + 0.5 * std::sin(t * 0.6)));
    else if (e == "flicker") cover(0, 0.1 + 0.1 * std::sin(t * 43) * std::sin(t * 29));
  }
}

/// Blends the whole canvas towards black (0) or white (255).
void Compositor::cover(int value, double alpha) {
  const int a = int(std::lround(unit(alpha) * 255));
  if (!a) return;
  parallel(0, h_, [&](int from, int to) {
    for (int y = from; y < to; y++) row_cover(canvas_.row(y), w_, value, a);
  });
}

/// A warm radial light from the top edge, screened over the canvas.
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

void Compositor::transition(const Clip &next, int64_t now, double t, const Clip *prev) {
  const double e = ease(t);
  auto old = [&](Draw d = {}) {
    if (prev) layer(*prev, now - prev->start, d);
  };
  auto fresh = [&](Draw d = {}) { layer(next, now - next.start, d); };
  // Draws the new clip only where inside(x, y) > 0, anti-aliased.
  auto clipped = [&](auto inside) {
    old();
    before_.resize(w_, h_);
    parallel(0, h_, [&](int a, int b) { std::memcpy(before_.row(a), canvas_.row(a), size_t(b - a) * size_t(w_) * 4); });
    fresh();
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
  const std::string &kind = next.transition;
  if (kind == "fade-black") {
    t < 0.5 ? old() : fresh();
    cover(0, 1 - std::abs(t - 0.5) * 2);
  } else if (kind == "flash") {
    t < 0.35 ? old() : fresh();
    cover(255, t < 0.35 ? t / 0.35 : std::pow((1 - t) / 0.65, 1.6));
  } else if (kind == "burn") {
    old();
    fresh({e});
    leak(std::sin(pi * t), w_ * t);
    leak(std::sin(pi * t) * 0.8, w_ * (1 - t * 0.6));
  } else if (kind == "wipe") clipped([&](double x, double) { return w_ * e - x; });
  else if (kind == "iris") clipped([&](double x, double y) { return std::hypot(w_, h_) / 2 * e - std::hypot(x - w_ / 2.0, y - h_ / 2.0); });
  else if (kind == "shutter") clipped([&](double, double y) { return h_ / 8.0 * e - std::fmod(y, h_ / 8.0); });
  else if (kind == "slide") {
    old();
    fresh({1, 1 - e});
  } else if (kind == "push" || kind == "whip") {
    const double blur = kind == "whip" ? std::sin(pi * t) * 0.03 : 0;
    old({1, -e, 1, blur});
    fresh({1, 1 - e, 1, blur});
  } else if (kind == "zoom") {
    old({1, 0, 1 + e * 0.6});
    fresh({e, 0, 0.8 + e * 0.2});
  } else if (kind == "dissolve") {
    old();
    fresh({e});
  } else throw std::runtime_error("the engine does not support transition " + kind);
}

} // namespace pkv
