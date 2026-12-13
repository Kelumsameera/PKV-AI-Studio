#pragma once
#include <cstdint>
#include <memory>
#include <stdexcept>
#include <string>
extern "C" {
#include <libavcodec/avcodec.h>
#include <libavfilter/avfilter.h>
#include <libavfilter/buffersink.h>
#include <libavfilter/buffersrc.h>
#include <libavformat/avformat.h>
#include <libavutil/channel_layout.h>
#include <libavutil/display.h>
#include <libavutil/hwcontext.h>
#include <libavutil/imgutils.h>
#include <libavutil/mathematics.h>
#include <libavutil/opt.h>
#include <libavutil/pixdesc.h>
#include <libswresample/swresample.h>
#include <libswscale/swscale.h>
}

namespace pkv {

template <auto Free> struct Deleter {
  template <class T> void operator()(T *p) const { Free(&p); }
};
using InputPtr = std::unique_ptr<AVFormatContext, Deleter<avformat_close_input>>;
using CodecPtr = std::unique_ptr<AVCodecContext, Deleter<avcodec_free_context>>;
using BufferPtr = std::unique_ptr<AVBufferRef, Deleter<av_buffer_unref>>;
using FramePtr = std::unique_ptr<AVFrame, Deleter<av_frame_free>>;
using PacketPtr = std::unique_ptr<AVPacket, Deleter<av_packet_free>>;
using SwsPtr = std::unique_ptr<SwsContext, Deleter<sws_free_context>>;
using SwrPtr = std::unique_ptr<SwrContext, Deleter<swr_free>>;
using GraphPtr = std::unique_ptr<AVFilterGraph, Deleter<avfilter_graph_free>>;

inline std::string av_text(int code) {
  char buf[AV_ERROR_MAX_STRING_SIZE] = {};
  av_strerror(code, buf, sizeof buf);
  return buf;
}
inline int check(int code, const std::string &what) {
  if (code < 0) throw std::runtime_error(what + ": " + av_text(code));
  return code;
}
template <class T> T *need(T *p) {
  if (!p) throw std::bad_alloc();
  return p;
}

/// One stream of a local media file with its persistent decoder.
class Decoder {
public:
  /// device, if set, decodes on the GPU when the format allows it.
  Decoder(const std::string &path, AVMediaType type, AVBufferRef *device = nullptr);
  /// Moves to a keyframe at or before the time.
  void seek(int64_t us);
  /// The next decoded frame, or null at the end. Valid until the next call.
  AVFrame *next();
  /// Start time of a frame, relative to the start of the file.
  int64_t time_of(const AVFrame *f) const;
  AVStream *stream() const { return stream_; }
  bool on_device() const { return codec_->hw_device_ctx; }
  AVCodecContext *codec() const { return codec_.get(); }

private:
  InputPtr input_;
  CodecPtr codec_;
  PacketPtr packet_;
  FramePtr frame_;
  AVStream *stream_ = nullptr;
  std::string name_;
  bool draining_ = false;
};

} // namespace pkv
