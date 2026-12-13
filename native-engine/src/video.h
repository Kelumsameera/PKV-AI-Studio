#pragma once
#include "ffmpeg.h"
#include "raster.h"
#include <deque>
#include <optional>

namespace pkv {

/// Frames of one video or image, scaled for drawing.
class VideoSource {
public:
  /// device, if set, is tried for hardware decoding.
  /// backwards keeps a stretch of decoded frames, for playing towards the start.
  VideoSource(const std::string &path, bool still, AVBufferRef *device = nullptr, bool backwards = false);
  /// The frame shown at a source time, at least as large as a scale of its fitted
  /// size inside the canvas when the media has that much detail.
  const Image &at(int64_t us, int canvas_w, int canvas_h, double scale);
  /// The decoded frame shown at a source time, valid until the next call.
  AVFrame &frame_at(int64_t us);
  /// The size, before rotation, that at() scales a frame to.
  void fitted(int canvas_w, int canvas_h, double scale, int &w, int &h) const;
  /// Grows with every new frame.
  uint64_t shown() const { return shown_; }
  bool still() const { return still_; }
  int quarter() const { return quarter_; }
  /// Display size after rotation and pixel aspect ratio.
  double width() const { return quarter_ % 2 ? h_ : w_; }
  double height() const { return quarter_ % 2 ? w_ : h_; }

private:
  void recall(int64_t us);
  void convert(int canvas_w, int canvas_h, double scale);

  std::unique_ptr<Decoder> decoder_;
  FramePtr first_; // decoded while testing the GPU decoder
  bool still_, backwards_, ended_ = false, has_alpha_ = false;
  double w_, h_;
  int quarter_ = 0; // clockwise quarter turns
  FramePtr current_, next_;
  SwsPtr sws_;
  Image image_, turned_;
  uint64_t shown_ = 1, converted_ = 0;
  int64_t earliest_ = INT64_MIN; // time of the first picture, once known
  int image_w_ = 0, image_h_ = 0;
  std::deque<FramePtr> kept_; // consecutive frames in time order
  int64_t kept_until_ = 0;    // when the frame after the last kept one starts
};

} // namespace pkv
