#pragma once
#include "model.h"
#include "raster.h"
#include <memory>

namespace pkv {

/// Maps clip coordinates, with the origin at the canvas centre, to canvas pixels.
struct Affine {
  double a = 1, b = 0, c = 0, d = 1, e = 0, f = 0; // x' = ax + cy + e, y' = bx + dy + f
};

class TextRenderer {
public:
  virtual ~TextRenderer() = default;
  /// Draws the text onto a cleared canvas-sized layer and returns the area touched.
  /// alpha receives the opacity of the text's own animation.
  virtual Rect draw(Image &layer, const Text &text, const Affine &m, int64_t local, int64_t duration, double &alpha) = 0;
  /// Frees what is kept for a text that will not be drawn again.
  virtual void forget(const Text &text) = 0;
  /// Grows whenever draw made a new picture instead of reusing the last one of a text.
  virtual uint64_t revision() const = 0;
};

std::unique_ptr<TextRenderer> make_text_renderer(int width, int height);

} // namespace pkv
