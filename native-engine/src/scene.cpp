#include "scene.h"
#include <array>
#include <cmath>
#include <numbers>
#include <random>

namespace pkv {
namespace {

constexpr double pi = std::numbers::pi;
double ease(double t) { return t * t * (3 - 2 * t); }
uint8_t byte(double v) { return uint8_t(std::lround(std::clamp(v, 0.0, 255.0))); }

/// Tone curve, saturation, black and white, sepia. Returns false if nothing changes.
bool make_tone(const Clip &c, int64_t local, Tone &out) {
  const double ex = c.at(Exposure, local) / 100, br = c.at(Brightness, local) / 100, co = c.at(Contrast, local) / 100;
  const double te = c.at(Temperature, local) / 100, hi = c.at(Highlights, local) / 100, sh = c.at(Shadows, local) / 100;
  const double ti = c.at(Tint, local) / 100, wh = c.at(Whites, local) / 100, bl = c.at(Blacks, local) / 100;
  const double sat = c.at(Saturation, local) / 100, hue = c.at(Hue, local) * pi / 180;
  const double mono = unit(c.fx("mono", FxMono, local)), sepia = unit(c.fx("sepia", FxSepia, local) * 0.85);
  const bool tone = ex || br || co || te || hi || sh || ti || wh || bl;
  if (!tone && !sat && !hue && !mono && !sepia) return false;

  const double gains[3] = {1 - te * 0.28 + ti * 0.08, 1 + te * 0.03 - ti * 0.16, 1 + te * 0.22 + ti * 0.08};
  for (int k = 0; k < 3; k++)
    for (int i = 0; i < 256; i++) {
      double v = i / 255.0 * std::exp2(ex * 2) * gains[k] + br * 0.4;
      v = (v - 0.5) * (co < 0 ? 1 + co * 0.8 : 1 + co * 1.5) + 0.5;
      double p = unit(v);
      v += sh * 0.35 * p * (1 - p) * (1 - p) * 4 + hi * 0.35 * p * p * (1 - p) * 4;
      v += wh * 0.3 * p * p * p + bl * 0.3 * (1 - p) * (1 - p) * (1 - p);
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
  if (hue) { // the matrix of the SVG hueRotate filter
    const double s = std::sin(hue), k = std::cos(hue);
    m = times({0.213 + k * 0.787 - s * 0.213, 0.715 - k * 0.715 - s * 0.715, 0.072 - k * 0.072 + s * 0.928,
               0.213 - k * 0.213 + s * 0.143, 0.715 + k * 0.285 + s * 0.140, 0.072 - k * 0.072 - s * 0.283,
               0.213 - k * 0.213 - s * 0.787, 0.715 - k * 0.715 + s * 0.715, 0.072 + k * 0.928 + s * 0.072}, m);
  }
  if (mono) saturate(1 - mono);
  if (sepia) {
    Matrix n{0.393, 0.769, 0.189, 0.349, 0.686, 0.168, 0.272, 0.534, 0.131};
    for (size_t i = 0; i < 9; i++) n[i] = n[i] * sepia + (i % 4 == 0 ? 1 - sepia : 0);
    m = times(n, m);
  }
  out.mix = sat || hue || mono || sepia;
  for (size_t i = 0; i < 9; i++) out.matrix[i] = int(std::lround(m[i] * 4096));
  return true;
}

} // namespace

const std::vector<uint8_t> &grain_noise() {
  static const std::vector<uint8_t> noise = [] {
    std::minstd_rand random(1); // fixed seed: equal projects render equal frames
    std::vector<uint8_t> n(256 * 256);
    for (auto &g : n) g = uint8_t(random() >> 8);
    return n;
  }();
  return noise;
}

VideoSource &Scene::source(const Clip &c) {
  auto &s = sources_[&c];
  if (!s) s = std::make_unique<VideoSource>(c.asset->path, c.asset->kind == "image", c.reverse ? nullptr : decoding_device(), c.reverse);
  return *s;
}

TextRenderer &Scene::text_renderer() {
  if (!text_) text_ = make_text_renderer(w_, h_);
  return *text_;
}

void Scene::forget(const Clip &c) {
  sources_.erase(&c);
  if (c.text && text_) text_->forget(*c.text);
}

void Scene::draw(int64_t now) {
  begin();
  for (auto &track : job_.tracks) {
    if (track.kind == "audio" || track.hidden) continue;
    for (size_t i = 0; i < track.clips.size(); i++) {
      const Clip &c = track.clips[i];
      // The outgoing side of a transition is still needed after its clip ends.
      const int64_t tail = i + 1 < track.clips.size() ? track.clips[i + 1].transition_us : 0;
      if (now >= c.end() + tail) {
        forget(c);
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

void Scene::layer(const Clip &c, int64_t local, Draw d) {
  Tone tone;
  if (!c.asset && !c.text) {
    const bool toned = make_tone(c, local, tone);
    const double sigma = c.fx("blur", FxBlur, local) * 0.012 * h_, opacity = unit(c.at(Opacity, local) / 100);
    if ((toned || sigma > 0) && opacity > 0) grade(toned ? &tone : nullptr, sigma, opacity);
    overlays(c, local);
    return;
  }
  double opacity = unit(c.at(Opacity, local) / 100) * d.alpha;
  if (opacity <= 0) return;
  double x = c.at(X, local) / 100 * w_ + d.dx * w_, y = c.at(Y, local) / 100 * h_;
  const double t = double(local) / 1e6;
  if (const double k = c.fx("shake", FxShake, local)) {
    x += (std::sin(t * 31) + std::sin(t * 47 + 1)) * w_ * 0.004 * k;
    y += (std::sin(t * 37 + 2) + std::sin(t * 53)) * h_ * 0.005 * k;
  }
  double grow = d.zoom, turn = d.turn;
  if (const double k = c.fx("handheld", FxHandheld, local)) {
    x += (std::sin(t * 1.7) + 0.6 * std::sin(t * 2.9 + 1)) * w_ * 0.006 * k;
    y += (std::sin(t * 1.3 + 2) + 0.6 * std::sin(t * 2.3)) * h_ * 0.008 * k;
    turn += std::sin(t * 1.1 + 0.5) * 0.5 * k;
    grow *= 1 + 0.05 * k; // keeps the edges outside the frame
  }
  const double ax = (c.at(AnchorX, local) / 100 - 0.5) * w_, ay = (c.at(AnchorY, local) / 100 - 0.5) * h_;
  const double scale = c.at(Scale, local) / 100 * grow, angle = (c.at(Rotation, local) + turn) * pi / 180;
  if (scale > 1e-4) {
    const double sx = c.has("mirror") ? -scale : scale;
    Affine m{std::cos(angle) * sx, std::sin(angle) * sx, -std::sin(angle) * scale, std::cos(angle) * scale, 0, 0};
    m.e = w_ / 2.0 + x + ax - m.a * ax - m.c * ay;
    m.f = h_ / 2.0 + y + ay - m.b * ax - m.d * ay;
    if (c.text) text(c, m, local, d.blur * h_, opacity);
    else {
      const double sigma = (d.blur + c.fx("blur", FxBlur, local) * 0.012) * h_, strength = unit(c.fx("glow", FxGlow, local) * 0.55);
      const double blocks = c.fx("pixelate", FxPixelate, local);
      double glow = 0;
      if (strength > 0) {
        VideoSource &src = source(c);
        glow = src.height() * std::min(w_ / src.width(), h_ / src.height()) * 0.035;
      }
      picture({c, local, m, scale, opacity, make_tone(c, local, tone) ? &tone : nullptr, sigma, glow, strength, blocks > 0.02 ? std::max(2, int(std::lround(36 / blocks))) : 0});
    }
  }
  if (c.asset) overlays(c, local);
}

Placement Scene::place(const Layer &l, double src_w, double src_h, int pad) const {
  const Clip &c = l.clip;
  const Affine &m = l.m;
  const double fit = std::min(w_ / src_w, h_ / src_h);
  Placement p{src_w * fit, src_h * fit, 0, 0, 0, 0, {}};
  const double left = unit(c.at(CropL, l.local) / 100), top = unit(c.at(CropT, l.local) / 100);
  const double right = unit(c.at(CropR, l.local) / 100), bottom = unit(c.at(CropB, l.local) / 100);
  if (left + right >= 1 || top + bottom >= 1) return p;
  p.x0 = -p.w / 2 + left * p.w, p.x1 = p.w / 2 - right * p.w, p.y0 = -p.h / 2 + top * p.h, p.y1 = p.h / 2 - bottom * p.h;
  double cx0 = 1e9, cy0 = 1e9, cx1 = -1e9, cy1 = -1e9;
  for (double x : {p.x0, p.x1})
    for (double y : {p.y0, p.y1}) {
      double cx = m.a * x + m.c * y + m.e, cy = m.b * x + m.d * y + m.f;
      cx0 = std::min(cx0, cx), cx1 = std::max(cx1, cx), cy0 = std::min(cy0, cy), cy1 = std::max(cy1, cy);
    }
  auto bound = [](double v, int hi) { return int(std::clamp(v, 0.0, double(hi))); };
  const int full_w = w_ + 2 * pad, full_h = h_ + 2 * pad;
  p.area = {bound(std::floor(cx0 + 1e-6), full_w), bound(std::floor(cy0 + 1e-6), full_h), bound(std::ceil(cx1 - 1e-6), full_w), bound(std::ceil(cy1 - 1e-6), full_h)};
  return p;
}

void Scene::overlays(const Clip &c, int64_t local) {
  const double t = double(local) / 1e6;
  for (auto &e : c.effects) {
    if (e == "vignette") vignette(unit(c.fx(e, FxVignette, local) * 0.6));
    else if (e == "letterbox") letterbox(std::min(h_ / 2, int(std::lround((h_ - w_ / 2.39) / 2 * c.fx(e, FxLetterbox, local)))));
    else if (e == "grain") {
      const unsigned frame = unsigned(std::floor(t * 24));
      grain(frame * 97 % 256, frame * 61 % 256, std::min(256, int(std::lround(72 * c.fx(e, FxGrain, local)))));
    } else if (e == "leak") leak((0.5 + 0.35 * std::sin(t * 1.3)) * c.fx(e, FxLeak, local), w_ * (0.5 + 0.5 * std::sin(t * 0.6)));
    else if (e == "flicker") cover(0, (0.1 + 0.1 * std::sin(t * 43) * std::sin(t * 29)) * c.fx(e, FxFlicker, local));
    else if (e == "rgb") split(int(std::lround(0.004 * w_ * c.fx(e, FxRgb, local))));
    else if (e == "sharpen") sharpen(0.6 * c.fx(e, FxSharpen, local), std::max(1, int(std::lround(h_ / 1080.0))));
    else if (e == "flare") {
      const double k = unit(c.fx(e, FxFlare, local)), x = w_ * (0.28 + 0.08 * std::sin(t * 0.5)), y = h_ * 0.24;
      if (k <= 0) continue;
      const double cx = w_ / 2.0 - x, cy = h_ / 2.0 - y; // reflections lie on the line through the centre
      lights({{x, y, 0.42 * w_, 0.9 * k, 0.72 * k, 0.45 * k}, {x, y, 0.07 * w_, k, k, 0.95 * k},
              {x + cx * 0.7, y + cy * 0.7, 0.05 * w_, 0.1 * k, 0.28 * k, 0.4 * k},
              {x + cx * 1.5, y + cy * 1.5, 0.09 * w_, 0.3 * k, 0.16 * k, 0.36 * k},
              {x + cx * 1.9, y + cy * 1.9, 0.14 * w_, 0.1 * k, 0.26 * k, 0.2 * k}});
    }
  }
}

void Scene::transition(const Clip &next, int64_t now, double t, const Clip *prev) {
  const double e = ease(t);
  auto old = [&](Draw d = {}) {
    if (prev) layer(*prev, now - prev->start, d);
  };
  auto fresh = [&](Draw d = {}) { layer(next, now - next.start, d); };
  const std::string &kind = next.transition;
  if (kind == "fade-black" || kind == "fade-white") {
    t < 0.5 ? old() : fresh();
    cover(kind == "fade-black" ? 0 : 255, 1 - std::abs(t - 0.5) * 2);
  } else if (kind == "flash") {
    t < 0.35 ? old() : fresh();
    cover(255, t < 0.35 ? t / 0.35 : std::pow((1 - t) / 0.65, 1.6));
  } else if (kind == "burn") {
    old();
    fresh({e});
    leak(std::sin(pi * t), w_ * t);
    leak(std::sin(pi * t) * 0.8, w_ * (1 - t * 0.6));
  } else if (kind == "wipe" || kind == "iris" || kind == "shutter") {
    old();
    remember();
    fresh();
    reveal(kind, e);
  } else if (kind == "slide") {
    old();
    fresh({1, 1 - e});
  } else if (kind == "push" || kind == "whip") {
    const double blur = kind == "whip" ? std::sin(pi * t) * 0.03 : 0;
    old({1, -e, 1, blur});
    fresh({1, 1 - e, 1, blur});
  } else if (kind == "zoom") {
    old({1, 0, 1 + e * 0.6});
    fresh({e, 0, 0.8 + e * 0.2});
  } else if (kind == "zoom-out") {
    old();
    fresh({e, 0, 1.6 - e * 0.6});
  } else if (kind == "spin") {
    // Both clips turn the same way and are cut at the fastest moment.
    const double blur = std::sin(pi * t) * 0.012;
    t < 0.5 ? old({1, 0, 1 + e * 1.6, blur, e * 90}) : fresh({1, 0, 1 + (1 - e) * 1.6, blur, (e - 1) * 90});
  } else if (kind == "blur") {
    const double blur = std::sin(pi * t) * 0.035;
    old({1, 0, 1, blur});
    fresh({e, 0, 1, blur});
  } else if (kind == "dissolve") {
    old();
    fresh({e});
  } else throw std::runtime_error("the engine does not support transition " + kind);
}

} // namespace pkv
