// Draws timeline frames with the CPU. This is the reference for other backends.
#pragma once
#include "scene.h"

namespace pkv {

class Compositor final : public Scene {
public:
  explicit Compositor(const Job &job);
  /// The canvas for a timeline position, valid until the next call.
  const Image &render(int64_t now) { return draw(now), canvas_; }
  /// Draws into out, whose old buffer is reused for the next frame.
  void render(int64_t now, Image &out) { draw(now), std::swap(canvas_, out); }

private:
  void begin() override;
  void picture(const Layer &l) override;
  void text(const Clip &c, const Affine &m, int64_t local, double sigma, double opacity) override;
  void grade(const Tone *tone, double sigma, double opacity) override;
  void vignette(double strength) override;
  void letterbox(int bar) override;
  void grain(unsigned x, unsigned y, int weight) override;
  void split(int shift) override;
  void sharpen(double amount, int distance) override;
  void lights(const std::vector<Light> &lights) override;
  void leak(double strength, double x) override;
  void cover(int value, double alpha) override;
  void remember() override;
  void reveal(const std::string &kind, double e) override;

  /// Receives the drawn part of one row, from column r.x0 on.
  using Sink = std::function<void(int y, int x0, uint8_t *row, int n)>;
  Rect media(Image *target, int pad, const Layer &l, const Sink &sink = {});
  void soften(Image &img, Rect &r, double sigma);

  Image canvas_, layer_, wide_, scratch_, pixels_, before_;
  std::vector<float> falloff_; // of the vignette
};

} // namespace pkv
