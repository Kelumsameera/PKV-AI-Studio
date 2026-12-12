// Draws one timeline frame. The look definitions match the interface's preview
// (frontend/src/preview/compositor.ts); change both together.
#pragma once
#include "model.h"
#include "raster.h"
#include "text.h"
#include "video.h"
#include <map>

namespace pkv {

class Compositor {
public:
  explicit Compositor(const Job &job);
  /// The canvas for a timeline position, valid until the next call.
  const Image &render(int64_t now);

private:
  struct Draw {
    double alpha = 1, dx = 0, zoom = 1, blur = 0;
  };
  void layer(const Clip &c, int64_t local, Draw d);
  Rect media(Image &target, int pad, const Clip &c, int64_t local, const Affine &m, double scale);
  void soften(Image &img, Rect &r, double sigma);
  void grade(const Clip &c, int64_t local);
  bool colour(Image &img, Rect r, const Clip &c, int64_t local);
  void overlays(const Clip &c, int64_t local);
  void transition(const Clip &next, int64_t now, double t, const Clip *prev);
  void cover(int value, double alpha);
  void leak(double strength, double x);
  VideoSource &source(const Clip &c);

  const Job &job_;
  int w_, h_;
  Image canvas_, layer_, wide_, scratch_, pixels_;
  std::vector<uint8_t> vignette_, grain_;
  std::map<const Clip *, std::unique_ptr<VideoSource>> sources_;
  std::unique_ptr<TextRenderer> text_;
};

} // namespace pkv
