#pragma once
#include "ffmpeg.h"
#include "raster.h"
#include <optional>

namespace pkv {

/// Frames of one video or image, scaled for drawing.
class VideoSource {
public:
  VideoSource(const std::string &path, bool still);
  /// The frame shown at a source time, at least as large as a scale of its fitted
  /// size inside the canvas when the media has that much detail.
  const Image &at(int64_t us, int canvas_w, int canvas_h, double scale);
  /// Display size after rotation and pixel aspect ratio.
  double width() const { return quarter_ % 2 ? h_ : w_; }
  double height() const { return quarter_ % 2 ? w_ : h_; }

private:
  void convert(int canvas_w, int canvas_h, double scale);

  Decoder decoder_;
  bool still_, ended_ = false, has_alpha_ = false;
  double w_, h_;
  int quarter_ = 0; // clockwise quarter turns
  FramePtr current_, next_;
  SwsPtr sws_;
  Image image_, turned_;
  bool stale_ = true;
  int64_t earliest_ = INT64_MIN; // time of the first picture, once known
  int image_w_ = 0, image_h_ = 0;
};

} // namespace pkv
