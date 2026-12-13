// Walks the timeline and turns it into drawing operations. The look definitions match
// the interface's preview (frontend/src/preview/compositor.ts); change both together.
// Compositor draws with the CPU, GpuCompositor with Direct3D 11.
#pragma once
#include "model.h"
#include "raster.h"
#include "text.h"
#include "video.h"
#include <map>

namespace pkv {

/// A picture clip ready to draw.
struct Layer {
  const Clip &clip;
  int64_t local;
  Affine m;
  double scale, opacity;
  const Tone *tone; // null when the colours stay as they are
  double sigma;     // blur, in canvas pixels
  double glow;      // radius of the glow, or 0
  double glow_strength = 0;
  int cells = 0; // rows of the pixelate effect, or 0
};

/// Where a picture lands on a target.
struct Placement {
  double w, h;           // size after fitting into the canvas, before m
  double x0, x1, y0, y1; // what cropping leaves, from the centre
  Rect area;             // the target pixels touched
};

class Scene {
public:
  explicit Scene(const Job &job) : job_(job), w_(job.width), h_(job.height) {}
  virtual ~Scene() = default;

protected:
  void draw(int64_t now);

  virtual void begin() = 0; // an opaque black canvas
  virtual void picture(const Layer &l) = 0;
  virtual void text(const Clip &c, const Affine &m, int64_t local, double sigma, double opacity) = 0;
  /// An adjustment layer: colour and blur applied to everything drawn so far.
  virtual void grade(const Tone *tone, double sigma, double opacity) = 0;
  virtual void vignette(double strength) = 0; // darkening in the corners, 0 to 1
  virtual void letterbox(int bar) = 0;
  virtual void grain(unsigned x, unsigned y, int weight) = 0; // offset into the noise, share of 256
  /// Moves red to the left and blue to the right.
  virtual void split(int shift) = 0;
  /// Adds the difference from the four neighbours at a distance.
  virtual void sharpen(double amount, int distance) = 0;
  /// Screens soft round lights over the canvas.
  struct Light {
    double x, y, radius, r, g, b; // colour at the centre, 0 to 1
  };
  virtual void lights(const std::vector<Light> &lights) = 0;
  /// A warm radial light from the top edge, screened over the canvas.
  virtual void leak(double strength, double x) = 0;
  /// Blends the whole canvas towards black (0) or white (255).
  virtual void cover(int value, double alpha) = 0;
  virtual void remember() = 0; // keeps a copy of the canvas
  /// Brings the kept canvas back outside the shape of a wipe, iris or shutter.
  virtual void reveal(const std::string &kind, double e) = 0;
  virtual void forget(const Clip &c);
  virtual AVBufferRef *decoding_device() { return nullptr; }

  VideoSource &source(const Clip &c);
  TextRenderer &text_renderer();
  Placement place(const Layer &l, double src_w, double src_h, int pad) const;

  const Job &job_;
  const int w_, h_;

private:
  struct Draw {
    double alpha = 1, dx = 0, zoom = 1, blur = 0, turn = 0; // turn in degrees
  };
  void layer(const Clip &c, int64_t local, Draw d);
  void overlays(const Clip &c, int64_t local);
  void transition(const Clip &next, int64_t now, double t, const Clip *prev);

  std::map<const Clip *, std::unique_ptr<VideoSource>> sources_;
  std::unique_ptr<TextRenderer> text_;
};

/// 256 by 256 grey noise, the same on every computer.
const std::vector<uint8_t> &grain_noise();

inline double unit(double v) { return std::clamp(v, 0.0, 1.0); }

} // namespace pkv
