#include "encoder.h"
#include "audio.h"
#include <filesystem>

namespace pkv {
namespace {

/// Wraps an image without copying it. The frame must not outlive the image.
FramePtr wrap(const Image &img) {
  FramePtr f(need(av_frame_alloc()));
  f->format = AV_PIX_FMT_BGR0;
  f->width = img.w;
  f->height = img.h;
  f->data[0] = const_cast<uint8_t *>(img.row(0));
  f->linesize[0] = img.w * 4;
  f->colorspace = AVCOL_SPC_RGB;
  f->color_range = AVCOL_RANGE_JPEG;
  f->color_primaries = AVCOL_PRI_BT709;
  f->color_trc = AVCOL_TRC_BT709;
  return f;
}

} // namespace

Encoder::Encoder(const Job &job) : job_(job), packet_(need(av_packet_alloc())), sws_(need(sws_alloc_context())) {
  std::string tried;
  for (auto &name : job.encoders) {
    try {
      open_video(name);
      name_ = name;
      break;
    } catch (const std::exception &e) {
      tried += (tried.empty() ? "" : "; ") + std::string(e.what());
    }
  }
  if (name_.empty()) throw std::runtime_error("no video encoder works here (" + tried + ")");
  open_audio();

  const char *format = job.output.ends_with(".mov") ? "mov" : "mp4";
  // The muxer reopens the file by this name to move its index to the front.
  const std::string url = "file:" + job.output;
  check(avformat_alloc_output_context2(&out_, nullptr, format, url.c_str()), "cannot create the output");
  auto add = [&](AVCodecContext *c) {
    AVStream *s = need(avformat_new_stream(out_, nullptr));
    s->time_base = c->time_base;
    check(avcodec_parameters_from_context(s->codecpar, c), "cannot describe the output");
    return s;
  };
  video_stream_ = add(video_.get());
  video_stream_->avg_frame_rate = video_->framerate;
  if (video_->codec_id == AV_CODEC_ID_HEVC) video_stream_->codecpar->codec_tag = MKTAG('h', 'v', 'c', '1');
  audio_stream_ = add(audio_.get());
  check(avio_open(&out_->pb, url.c_str(), AVIO_FLAG_WRITE), "cannot write " + job.output);
  AVDictionary *options = nullptr;
  av_dict_set(&options, "movflags", "+faststart", 0);
  int err = avformat_write_header(out_, &options);
  av_dict_free(&options);
  check(err, "cannot write " + job.output);
}

Encoder::~Encoder() {
  if (!out_) return;
  const bool unfinished = out_->pb;
  if (out_->pb) avio_closep(&out_->pb);
  avformat_free_context(out_);
  std::error_code ignored;
  if (unfinished) std::filesystem::remove(std::u8string(job_.output.begin(), job_.output.end()), ignored);
}

void Encoder::open_video(const std::string &name) {
  const AVCodec *codec = avcodec_find_encoder_by_name(name.c_str());
  if (!codec) throw std::runtime_error(name + ": not in this build");
  const bool planar = name == "libopenh264" || name == "libkvazaar";
  CodecPtr c(need(avcodec_alloc_context3(codec)));
  c->width = job_.width;
  c->height = job_.height;
  c->pix_fmt = planar ? AV_PIX_FMT_YUV420P : AV_PIX_FMT_NV12;
  c->framerate = {int(job_.fps.num), int(job_.fps.den)};
  c->time_base = av_inv_q(c->framerate);
  c->sample_aspect_ratio = {1, 1};
  c->bit_rate = job_.video_bitrate;
  c->rc_max_rate = job_.video_bitrate * 3 / 2;
  c->rc_buffer_size = int(std::min<int64_t>(job_.video_bitrate * 2, INT32_MAX));
  c->gop_size = std::max(1, int(job_.fps.value() * 2 + 0.5));
  c->colorspace = AVCOL_SPC_BT709;
  c->color_primaries = AVCOL_PRI_BT709;
  c->color_trc = AVCOL_TRC_BT709;
  c->color_range = AVCOL_RANGE_MPEG;
  c->flags |= AV_CODEC_FLAG_GLOBAL_HEADER;
  if (name == "libopenh264") {
    c->rc_max_rate = 0;
    c->thread_count = 0;
    av_opt_set(c->priv_data, "allow_skip_frames", "0", 0);
  }
  if (name.ends_with("_mf")) av_opt_set(c->priv_data, "hw_encoding", "0", 0);
  check(avcodec_open2(c.get(), codec, nullptr), name);
  video_ = std::move(c);
  picture_.reset(need(av_frame_alloc()));
  picture_->format = video_->pix_fmt;
  picture_->width = job_.width;
  picture_->height = job_.height;
  check(av_frame_get_buffer(picture_.get(), 0), "cannot allocate a frame");
  sws_->flags = SWS_BILINEAR | SWS_ACCURATE_RND;
  sws_->threads = 0;
}

void Encoder::open_audio() {
  const AVCodec *codec = avcodec_find_encoder(AV_CODEC_ID_AAC);
  audio_.reset(need(avcodec_alloc_context3(codec)));
  audio_->sample_rate = sample_rate;
  audio_->sample_fmt = AV_SAMPLE_FMT_FLTP;
  av_channel_layout_default(&audio_->ch_layout, 2);
  audio_->time_base = {1, sample_rate};
  audio_->bit_rate = job_.audio_bitrate;
  audio_->flags |= AV_CODEC_FLAG_GLOBAL_HEADER;
  check(avcodec_open2(audio_.get(), codec, nullptr), "AAC");
}

void Encoder::video(const Image &img, int64_t frame) {
  check(av_frame_make_writable(picture_.get()), "cannot reuse a frame");
  picture_->colorspace = AVCOL_SPC_BT709;
  picture_->color_range = AVCOL_RANGE_MPEG;
  picture_->color_primaries = AVCOL_PRI_BT709;
  picture_->color_trc = AVCOL_TRC_BT709;
  if (picture_->format == AV_PIX_FMT_NV12 && img.w % 2 == 0 && img.h % 2 == 0) {
    auto row = [&](int plane, int y) { return picture_->data[plane] + ptrdiff_t(y) * picture_->linesize[plane]; };
    parallel(0, img.h / 2, [&](int a, int b) {
      for (int y = a; y < b; y++) rows_nv12(img.row(y * 2), img.row(y * 2 + 1), row(0, y * 2), row(0, y * 2 + 1), row(1, y), img.w);
    });
  } else {
    FramePtr in = wrap(img);
    check(sws_scale_frame(sws_.get(), picture_.get(), in.get()), "cannot convert a frame");
  }
  picture_->pts = frame;
  picture_->duration = 1;
  send(video_.get(), video_stream_, picture_.get());
}

void Encoder::audio(const std::vector<float> &pairs) {
  samples_.insert(samples_.end(), pairs.begin(), pairs.end());
  while (samples_.size() >= size_t(audio_->frame_size) * 2) send_audio(size_t(audio_->frame_size));
}

void Encoder::send_audio(size_t pairs) {
  FramePtr f(need(av_frame_alloc()));
  f->format = audio_->sample_fmt;
  f->sample_rate = sample_rate;
  f->nb_samples = int(pairs);
  av_channel_layout_default(&f->ch_layout, 2);
  check(av_frame_get_buffer(f.get(), 0), "cannot allocate audio");
  for (size_t i = 0; i < pairs; i++)
    for (size_t k = 0; k < 2; k++) reinterpret_cast<float *>(f->data[k])[i] = samples_[i * 2 + k];
  samples_.erase(samples_.begin(), samples_.begin() + ptrdiff_t(pairs) * 2);
  f->pts = sample_at_;
  sample_at_ += int64_t(pairs);
  send(audio_.get(), audio_stream_, f.get());
}

void Encoder::send(AVCodecContext *codec, AVStream *stream, const AVFrame *f) {
  check(avcodec_send_frame(codec, f), "encoding failed");
  for (;;) {
    int got = avcodec_receive_packet(codec, packet_.get());
    if (got == AVERROR(EAGAIN) || got == AVERROR_EOF) return;
    check(got, "encoding failed");
    if (stream == video_stream_ && !packet_->duration) packet_->duration = 1;
    packet_->stream_index = stream->index;
    av_packet_rescale_ts(packet_.get(), codec->time_base, stream->time_base);
    check(av_interleaved_write_frame(out_, packet_.get()), "cannot write the output");
  }
}

void Encoder::finish() {
  if (!samples_.empty()) send_audio(samples_.size() / 2);
  send(video_.get(), video_stream_, nullptr);
  send(audio_.get(), audio_stream_, nullptr);
  check(av_write_trailer(out_), "cannot finish the output");
  check(avio_closep(&out_->pb), "cannot finish the output");
}

void write_png(const std::string &path, const Image &img) {
  const AVCodec *codec = avcodec_find_encoder(AV_CODEC_ID_PNG);
  if (!codec) throw std::runtime_error("this FFmpeg build has no PNG encoder");
  CodecPtr c(need(avcodec_alloc_context3(codec)));
  c->width = img.w;
  c->height = img.h;
  c->pix_fmt = AV_PIX_FMT_RGB24;
  c->time_base = {1, 1};
  check(avcodec_open2(c.get(), codec, nullptr), "PNG");
  FramePtr in = wrap(img), rgb(need(av_frame_alloc()));
  rgb->format = AV_PIX_FMT_RGB24;
  rgb->width = img.w;
  rgb->height = img.h;
  rgb->colorspace = AVCOL_SPC_RGB;
  rgb->color_range = AVCOL_RANGE_JPEG;
  rgb->color_primaries = in->color_primaries;
  rgb->color_trc = in->color_trc;
  SwsPtr sws(need(sws_alloc_context()));
  check(av_frame_get_buffer(rgb.get(), 0), "PNG");
  check(sws_scale_frame(sws.get(), rgb.get(), in.get()), "PNG");
  // Viewers would darken a picture tagged BT.709; a PNG is read as sRGB.
  rgb->color_trc = AVCOL_TRC_IEC61966_2_1;
  PacketPtr packet(need(av_packet_alloc()));
  check(avcodec_send_frame(c.get(), rgb.get()), "PNG");
  check(avcodec_receive_packet(c.get(), packet.get()), "PNG");
  AVIOContext *io = nullptr;
  check(avio_open(&io, ("file:" + path).c_str(), AVIO_FLAG_WRITE), "cannot write " + path);
  avio_write(io, packet->data, packet->size);
  check(avio_closep(&io), "cannot write " + path);
}

} // namespace pkv
