#include "video.h"
#include <cmath>
#include <thread>
#ifdef _WIN32
#include <d3d11.h>
extern "C" {
#include <libavutil/hwcontext_d3d11va.h>
}
#endif

namespace pkv {
namespace {
// Playlists and other formats that open further files are refused: media is untrusted.
constexpr const char *formats =
    "mov,mp4,m4a,3gp,3g2,mj2,matroska,webm,avi,mpegts,mpeg,mpegvideo,flv,ogg,asf,mxf,mp3,wav,w64,flac,aac,ac3,eac3,aiff,caf,amr,"
    "ape,wv,gif,apng,image2,png_pipe,jpeg_pipe,webp_pipe,bmp_pipe,tiff_pipe,h264,hevc,ivf,dv,nut";
constexpr int64_t tolerance = 1000; // container timestamps are often rounded to milliseconds
constexpr int64_t seek_ahead = 3'000'000;

#ifdef _WIN32
/// Puts decoded frames into textures that shaders can read.
AVPixelFormat pick_format(AVCodecContext *c, const AVPixelFormat *formats) {
  for (auto *f = formats; *f != AV_PIX_FMT_NONE; f++) {
    if (*f != AV_PIX_FMT_D3D11) continue;
    AVBufferRef *raw = nullptr;
    if (avcodec_get_hw_frames_parameters(c, c->hw_device_ctx, AV_PIX_FMT_D3D11, &raw) < 0) break;
    BufferPtr frames(raw);
    static_cast<AVD3D11VAFramesContext *>(reinterpret_cast<AVHWFramesContext *>(raw->data)->hwctx)->BindFlags |= D3D11_BIND_DECODER | D3D11_BIND_SHADER_RESOURCE;
    if (av_hwframe_ctx_init(raw) < 0) break;
    av_buffer_unref(&c->hw_frames_ctx);
    c->hw_frames_ctx = frames.release();
    return AV_PIX_FMT_D3D11;
  }
  for (; *formats != AV_PIX_FMT_NONE; formats++)
    if (!(av_pix_fmt_desc_get(*formats)->flags & AV_PIX_FMT_FLAG_HWACCEL)) return *formats;
  return AV_PIX_FMT_NONE;
}

/// 8-bit 4:2:0 pictures of a codec with a Direct3D decoder.
bool suits_device(const AVCodec *codec, const AVCodecParameters *p) {
  if (p->format != AV_PIX_FMT_YUV420P && p->format != AV_PIX_FMT_YUVJ420P) return false;
  for (int i = 0; auto *config = avcodec_get_hw_config(codec, i); i++)
    if (config->pix_fmt == AV_PIX_FMT_D3D11 && config->methods & AV_CODEC_HW_CONFIG_METHOD_HW_FRAMES_CTX) return true;
  return false;
}
#else
AVPixelFormat pick_format(AVCodecContext *, const AVPixelFormat *formats) { return *formats; }
bool suits_device(const AVCodec *, const AVCodecParameters *) { return false; }
#endif
} // namespace

Decoder::Decoder(const std::string &path, AVMediaType type, AVBufferRef *device) : packet_(need(av_packet_alloc())), frame_(need(av_frame_alloc())), name_(path) {
  AVDictionary *options = nullptr;
  av_dict_set(&options, "protocol_whitelist", "file", 0);
  av_dict_set(&options, "format_whitelist", formats, 0);
  AVFormatContext *raw = nullptr;
  int err = avformat_open_input(&raw, ("file:" + path).c_str(), nullptr, &options);
  av_dict_free(&options);
  check(err, "cannot open " + path);
  input_.reset(raw);
  check(avformat_find_stream_info(raw, nullptr), "cannot read " + path);
  const AVCodec *codec = nullptr;
  int index = check(av_find_best_stream(raw, type, -1, -1, &codec, 0), "no usable stream in " + path);
  stream_ = raw->streams[index];
  for (unsigned i = 0; i < raw->nb_streams; i++)
    if (int(i) != index) raw->streams[i]->discard = AVDISCARD_ALL;
  codec_.reset(need(avcodec_alloc_context3(codec)));
  check(avcodec_parameters_to_context(codec_.get(), stream_->codecpar), "cannot decode " + path);
  codec_->pkt_timebase = stream_->time_base;
  codec_->thread_count = type == AVMEDIA_TYPE_VIDEO ? int(std::min(8u, std::max(1u, std::thread::hardware_concurrency()))) : 1;
  if (device && suits_device(codec, stream_->codecpar)) {
    codec_->hw_device_ctx = need(av_buffer_ref(device));
    codec_->get_format = pick_format;
    codec_->extra_hw_frames = 4; // the source holds two, and drawing may lag behind
    codec_->thread_count = 1;
  }
  check(avcodec_open2(codec_.get(), codec, nullptr), "cannot decode " + path);
}

void Decoder::seek(int64_t us) {
  int64_t origin = input_->start_time == AV_NOPTS_VALUE ? 0 : input_->start_time;
  int64_t target = av_rescale_q(us + origin, AV_TIME_BASE_Q, stream_->time_base);
  if (av_seek_frame(input_.get(), stream_->index, target, AVSEEK_FLAG_BACKWARD) < 0)
    check(av_seek_frame(input_.get(), stream_->index, 0, AVSEEK_FLAG_BACKWARD | AVSEEK_FLAG_ANY), "cannot seek in " + name_);
  avcodec_flush_buffers(codec_.get());
  draining_ = false;
}

AVFrame *Decoder::next() {
  // Like every player, skip damaged parts and keep going. Threaded decoders report
  // them late, from any of these calls.
  for (int damaged = 0;;) {
    av_frame_unref(frame_.get());
    int got = avcodec_receive_frame(codec_.get(), frame_.get());
    if (got == 0) return frame_.get();
    if (got == AVERROR_EOF) return nullptr;
    if (got == AVERROR_INVALIDDATA && ++damaged < 10000) continue;
    if (got != AVERROR(EAGAIN)) check(got, "cannot decode " + name_);
    av_packet_unref(packet_.get());
    int read = av_read_frame(input_.get(), packet_.get());
    if (read == AVERROR_EOF || read == AVERROR_INVALIDDATA) {
      if (draining_) return nullptr;
      draining_ = true;
      int sent = avcodec_send_packet(codec_.get(), nullptr);
      if (sent != AVERROR_INVALIDDATA) check(sent, "cannot decode " + name_);
      continue;
    }
    check(read, "cannot read " + name_);
    if (packet_->stream_index != stream_->index) continue;
    int sent = avcodec_send_packet(codec_.get(), packet_.get());
    if (sent < 0 && sent != AVERROR_INVALIDDATA) check(sent, "cannot decode " + name_);
  }
}

int64_t Decoder::time_of(const AVFrame *f) const {
  int64_t pts = f->best_effort_timestamp;
  if (pts == AV_NOPTS_VALUE) return 0;
  int64_t origin = input_->start_time == AV_NOPTS_VALUE ? 0 : input_->start_time;
  return av_rescale_q(pts, stream_->time_base, AV_TIME_BASE_Q) - origin;
}

VideoSource::VideoSource(const std::string &path, bool still, AVBufferRef *device, bool backwards)
    : decoder_(std::make_unique<Decoder>(path, AVMEDIA_TYPE_VIDEO, still ? nullptr : device)), still_(still), backwards_(backwards && !still), current_(need(av_frame_alloc())), next_(need(av_frame_alloc())), sws_(need(sws_alloc_context())) {
  if (decoder_->on_device()) {
    // Only the first frame shows whether the GPU supports this profile and size.
    AVFrame *f = nullptr;
    try {
      f = decoder_->next();
    } catch (const std::exception &) {
    }
    if (f && f->format == AV_PIX_FMT_D3D11) {
      first_.reset(need(av_frame_alloc()));
      av_frame_move_ref(first_.get(), f);
    } else decoder_ = std::make_unique<Decoder>(path, AVMEDIA_TYPE_VIDEO);
  }
  auto *p = decoder_->stream()->codecpar;
  AVRational aspect = p->sample_aspect_ratio;
  w_ = p->width * (aspect.num > 0 && aspect.den > 0 ? av_q2d(aspect) : 1);
  h_ = p->height;
  if (auto *side = av_packet_side_data_get(p->coded_side_data, p->nb_coded_side_data, AV_PKT_DATA_DISPLAYMATRIX); side && side->size >= 36) {
    double degrees = av_display_rotation_get(reinterpret_cast<const int32_t *>(side->data));
    if (std::isfinite(degrees)) quarter_ = ((int(std::lround(-degrees / 90)) % 4) + 4) % 4;
  }
  sws_->flags = SWS_BICUBIC | SWS_ACCURATE_RND | SWS_FULL_CHR_H_INT; // without the last, green comes out up to 2 levels low
  sws_->threads = 0;
}

void VideoSource::recall(int64_t us) {
  constexpr int64_t budget = 192 << 20; // of decoded pictures
  auto time = [&](const FramePtr &f) { return decoder_->time_of(f.get()); };
  if (kept_.empty() || us + tolerance < time(kept_.front()) || us + tolerance >= kept_until_) {
    if (!kept_.empty() && time(kept_.front()) <= earliest_ && us + tolerance < time(kept_.front())) {
      us = time(kept_.front()); // before the first picture
    } else {
      // Decode from the keyframe before us and keep the pictures closest to it.
      for (int64_t margin : {int64_t(0), int64_t(1'000'000), int64_t(5'000'000), us}) {
        const int64_t from = std::max<int64_t>(0, us - margin);
        decoder_->seek(from);
        kept_.clear();
        kept_until_ = INT64_MAX;
        int64_t bytes = 0;
        while (AVFrame *f = decoder_->next()) {
          if (!from && kept_.empty()) earliest_ = decoder_->time_of(f);
          if (!kept_.empty() && decoder_->time_of(f) > us + tolerance) {
            kept_until_ = decoder_->time_of(f);
            break;
          }
          FramePtr keep(need(av_frame_alloc()));
          av_frame_move_ref(keep.get(), f);
          const int64_t size = std::max(1, av_image_get_buffer_size(AVPixelFormat(keep->format), keep->width, keep->height, 1));
          kept_.push_back(std::move(keep));
          for (bytes += size; bytes > budget && kept_.size() > 2; bytes -= size) kept_.pop_front();
        }
        if (!from || (!kept_.empty() && time(kept_.front()) <= us + tolerance)) break;
      }
      if (kept_.empty()) throw std::runtime_error("the media contains no readable picture");
    }
  }
  auto found = kept_.begin();
  while (std::next(found) != kept_.end() && time(*std::next(found)) <= us + tolerance) ++found;
  if (current_->data[0] && current_->data[0] == (*found)->data[0] && decoder_->time_of(current_.get()) == time(*found)) return;
  av_frame_unref(current_.get());
  check(av_frame_ref(current_.get(), found->get()), "cannot keep a frame");
  shown_++;
}

AVFrame &VideoSource::frame_at(int64_t us) {
  if (backwards_) return recall(us), *current_;
  auto take = [&] {
    AVFrame *f = first_ ? first_.get() : decoder_->next();
    if (!f) return ended_ = true, false;
    av_frame_unref(next_.get());
    av_frame_move_ref(next_.get(), f);
    first_.reset();
    return true;
  };
  bool first = !current_->data[0];
  if (still_) {
    if (first && take()) std::swap(current_, next_);
  } else {
    int64_t now = first ? 0 : decoder_->time_of(current_.get());
    const bool back = us + tolerance < now && now > earliest_;
    if (first ? us > seek_ahead : back || (!ended_ && us > now + seek_ahead)) {
      av_frame_unref(current_.get());
      // Some files seek to a place from which decoding starts too late; go further back.
      for (int64_t margin : {int64_t(0), int64_t(1'000'000), int64_t(5'000'000), us}) {
        const int64_t from = std::max<int64_t>(0, us - margin);
        decoder_->seek(from);
        first_.reset();
        ended_ = false;
        av_frame_unref(next_.get());
        const bool found = take();
        if (!from && found) earliest_ = decoder_->time_of(next_.get());
        if (!from || (found && decoder_->time_of(next_.get()) <= us + tolerance)) break;
      }
    } else if (first && take()) {
      earliest_ = decoder_->time_of(next_.get());
    }
    // Keep the last frame that starts by us; next_ holds the one after it.
    while (!ended_ || next_->data[0]) {
      if (!next_->data[0] && !take()) break;
      if (current_->data[0] && decoder_->time_of(next_.get()) > us + tolerance) break;
      std::swap(current_, next_);
      av_frame_unref(next_.get());
      shown_++;
    }
  }
  if (!current_->data[0]) throw std::runtime_error("the media contains no readable picture");
  return *current_;
}

const Image &VideoSource::at(int64_t us, int canvas_w, int canvas_h, double scale) {
  frame_at(us);
  convert(canvas_w, canvas_h, scale);
  return quarter_ ? turned_ : image_;
}

void VideoSource::fitted(int canvas_w, int canvas_h, double scale, int &w, int &h) const {
  double fit = std::min(canvas_w / width(), canvas_h / height());
  // Powers of two keep the size stable while a scale animation runs.
  double level = std::exp2(std::ceil(std::log2(std::clamp(scale, 0.03, 16.0)) - 1e-6));
  double size = fit * level;
  if (level > 1) size = std::max(fit, std::min(size, 1.0)); // enlarging past the original adds nothing
  w = std::clamp(int(std::lround(w_ * size)), 1, 16384), h = std::clamp(int(std::lround(h_ * size)), 1, 16384);
}

void VideoSource::convert(int canvas_w, int canvas_h, double scale) {
  int w, h;
  fitted(canvas_w, canvas_h, scale, w, h);
  if (converted_ == shown_ && w == image_w_ && h == image_h_) return;
  image_.resize(w, h);
  AVFrame *f = current_.get();
  FramePtr copy;
  if (f->format == AV_PIX_FMT_D3D11) {
    copy.reset(need(av_frame_alloc()));
    check(av_hwframe_transfer_data(copy.get(), f, 0), "cannot read a decoded frame");
    check(av_frame_copy_props(copy.get(), f), "cannot read a decoded frame");
    f = copy.get();
  }

  if (f->colorspace == AVCOL_SPC_UNSPECIFIED) {
    bool rgb = av_pix_fmt_desc_get(AVPixelFormat(f->format))->flags & AV_PIX_FMT_FLAG_RGB;
    f->colorspace = rgb ? AVCOL_SPC_RGB : f->height >= 720 ? AVCOL_SPC_BT709 : AVCOL_SPC_SMPTE170M;
  }
  FramePtr out(need(av_frame_alloc()));
  out->format = AV_PIX_FMT_BGRA;
  out->width = w;
  out->height = h;
  out->colorspace = AVCOL_SPC_RGB;
  out->color_range = AVCOL_RANGE_JPEG;
  // HDR and wide-gamut sources are mapped to the Rec. 709 output.
  bool wide = f->color_trc == AVCOL_TRC_SMPTE2084 || f->color_trc == AVCOL_TRC_ARIB_STD_B67 || f->color_primaries == AVCOL_PRI_BT2020;
  out->color_primaries = wide ? AVCOL_PRI_BT709 : f->color_primaries;
  out->color_trc = wide ? AVCOL_TRC_BT709 : f->color_trc;
  // sws may write past short rows; only whole vectors go straight into the image.
  const bool direct = w % 16 == 0;
  if (direct) out->data[0] = image_.row(0), out->linesize[0] = w * 4;
  else check(av_frame_get_buffer(out.get(), 0), "cannot scale a frame");
  check(sws_scale_frame(sws_.get(), out.get(), f), "cannot scale a frame");
  has_alpha_ = av_pix_fmt_desc_get(AVPixelFormat(f->format))->flags & (AV_PIX_FMT_FLAG_ALPHA | AV_PIX_FMT_FLAG_PAL);
  if (!direct || has_alpha_) parallel(0, h, [&](int a, int b) {
    for (int y = a; y < b; y++) {
      const uint8_t *s = out->data[0] + ptrdiff_t(y) * out->linesize[0];
      uint8_t *d = image_.row(y);
      for (int x = 0; x < w; x++, s += 4, d += 4) {
        int alpha = has_alpha_ ? s[3] : 255;
        for (int c = 0; c < 3; c++) d[c] = uint8_t(alpha == 255 ? s[c] : div255(s[c] * alpha));
        d[3] = uint8_t(alpha);
      }
    }
  });
  if (quarter_) {
    turned_.resize(quarter_ % 2 ? h : w, quarter_ % 2 ? w : h);
    parallel(0, turned_.h, [&](int a, int b) {
      for (int y = a; y < b; y++)
        for (int x = 0; x < turned_.w; x++) {
          int sx = quarter_ == 1 ? y : quarter_ == 2 ? w - 1 - x : w - 1 - y;
          int sy = quarter_ == 1 ? h - 1 - x : quarter_ == 2 ? h - 1 - y : x;
          std::copy_n(image_.row(sy) + sx * 4, 4, turned_.row(y) + x * 4);
        }
    });
  }
  image_w_ = w;
  image_h_ = h;
  converted_ = shown_;
}

} // namespace pkv
