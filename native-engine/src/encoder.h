#pragma once
#include "ffmpeg.h"
#include "model.h"
#include "raster.h"
#include <vector>

namespace pkv {

/// Encodes H.264 or HEVC with AAC into an MP4 or MOV file.
class Encoder {
public:
  /// Opens the first encoder of the job that works on this computer.
  explicit Encoder(const Job &job);
  ~Encoder();
  const std::string &name() const { return name_; }
  void video(const Image &img, int64_t frame);
  void audio(const std::vector<float> &pairs);
  void finish();

private:
  void open_video(const std::string &name);
  void open_audio();
  void send(AVCodecContext *codec, AVStream *stream, const AVFrame *f);
  void send_audio(size_t pairs);

  const Job &job_;
  std::string name_;
  AVFormatContext *out_ = nullptr;
  CodecPtr video_, audio_;
  AVStream *video_stream_ = nullptr, *audio_stream_ = nullptr;
  FramePtr picture_;
  PacketPtr packet_;
  SwsPtr sws_;
  std::vector<float> samples_;
  int64_t sample_at_ = 0;
};

void write_png(const std::string &path, const Image &img);

} // namespace pkv
