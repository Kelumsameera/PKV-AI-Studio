#include "audio.h"
#include <algorithm>
#include <cmath>
#include <utility>

namespace pkv {
namespace {
constexpr int lookahead = 240;       // 5 ms
constexpr float ceiling = 0.966f;    // -0.3 dBFS
constexpr float release = 0.0002f;   // about 100 ms
constexpr int64_t declick = 3000;    // microseconds faded at every clip edge

int64_t to_sample(int64_t us) { return mul_div(us, sample_rate, 1'000'000, true); }
int64_t to_us(int64_t sample) { return mul_div(sample, 1'000'000, sample_rate); }
} // namespace

/// One clip's audio from a source time onwards, with pitch-preserving speed.
class Mixer::Source {
public:
  Source(const Clip &c, int64_t source_us) : decoder_(c.asset->path, AVMEDIA_TYPE_AUDIO), start_(source_us) {
    if (source_us > 0) decoder_.seek(source_us);
    if (c.speed.num != c.speed.den) build_tempo(c.speed.value());
  }

  /// Adds up to n pairs into out, scaled by gain(i).
  template <class Gain> void add(float *out, int n, Gain gain) {
    while (ready_.size() - used_ < size_t(n) * 2 && !ended_) pull();
    const int have = int(std::min<size_t>(size_t(n), (ready_.size() - used_) / 2));
    for (int i = 0; i < have; i++) {
      const float g = gain(i);
      out[i * 2] += ready_[used_ + size_t(i) * 2] * g;
      out[i * 2 + 1] += ready_[used_ + size_t(i) * 2 + 1] * g;
    }
    used_ += size_t(have) * 2;
    if (used_ > 1 << 17) {
      ready_.erase(ready_.begin(), ready_.begin() + ptrdiff_t(used_));
      used_ = 0;
    }
  }

private:
  void pull() {
    if (silence_ > 0) {
      const int64_t part = std::min<int64_t>(silence_, 8192);
      silence_ -= part;
      push(std::vector<float>(size_t(part) * 2));
      return;
    }
    if (waiting_) {
      convert(std::exchange(waiting_, nullptr));
      return;
    }
    AVFrame *f = decoder_.next();
    if (!f) {
      flush_resampler();
      if (graph_) {
        check(av_buffersrc_add_frame(in_, nullptr), "audio speed");
        drain_tempo();
      }
      ended_ = true;
      return;
    }
    if (!swr_ || rate_ != f->sample_rate || format_ != f->format || channels_ != f->ch_layout.nb_channels) {
      flush_resampler();
      AVChannelLayout from{}, to = AV_CHANNEL_LAYOUT_STEREO;
      if (f->ch_layout.order == AV_CHANNEL_ORDER_UNSPEC) av_channel_layout_default(&from, f->ch_layout.nb_channels);
      else check(av_channel_layout_copy(&from, &f->ch_layout), "audio layout");
      SwrContext *raw = nullptr;
      int err = swr_alloc_set_opts2(&raw, &to, AV_SAMPLE_FMT_FLT, sample_rate, &from, AVSampleFormat(f->format), f->sample_rate, 0, nullptr);
      av_channel_layout_uninit(&from);
      swr_.reset(raw);
      check(err, "audio conversion");
      check(swr_init(raw), "audio conversion");
      rate_ = f->sample_rate;
      format_ = f->format;
      channels_ = f->ch_layout.nb_channels;
    }
    // Positions are counted in samples from an anchor, so rounding never adds up.
    const int64_t time = decoder_.time_of(f);
    const int64_t expected = anchor_rate_ ? anchor_ + av_rescale(samples_, 1'000'000, anchor_rate_) : 0;
    if (!anchor_rate_) {
      // Align the first decoded sample with the requested source time.
      const int64_t offset = to_sample(time - start_);
      if (offset >= 0) silence_ = offset;
      else skip_ = -offset;
      anchor_ = time;
    } else if (time > expected + 50'000) {
      silence_ = to_sample(time - expected); // a hole in the recording
      anchor_ = time;
    } else if (anchor_rate_ != f->sample_rate) {
      anchor_ = expected;
    } else {
      samples_ += f->nb_samples;
      convert(f);
      return;
    }
    anchor_rate_ = f->sample_rate;
    samples_ = f->nb_samples;
    waiting_ = f; // stays valid until the next one is decoded
  }

  void convert(const AVFrame *f) {
    std::vector<float> out(size_t(swr_get_out_samples(swr_.get(), f->nb_samples)) * 2);
    auto *data = reinterpret_cast<uint8_t *>(out.data());
    int n = check(swr_convert(swr_.get(), &data, int(out.size() / 2), const_cast<const uint8_t **>(f->extended_data), f->nb_samples), "audio conversion");
    out.resize(size_t(n) * 2);
    push(std::move(out));
  }

  void flush_resampler() {
    if (!swr_) return;
    std::vector<float> out(4096);
    auto *data = reinterpret_cast<uint8_t *>(out.data());
    int n = swr_convert(swr_.get(), &data, int(out.size() / 2), nullptr, 0);
    out.resize(size_t(std::max(0, n)) * 2);
    push(std::move(out));
    swr_.reset();
  }

  void push(std::vector<float> s) {
    const size_t drop = size_t(std::min<int64_t>(skip_, int64_t(s.size() / 2)));
    skip_ -= int64_t(drop);
    const float *data = s.data() + drop * 2;
    int n = int(s.size() / 2 - drop);
    if (!graph_) {
      ready_.insert(ready_.end(), data, data + size_t(n) * 2);
      return;
    }
    while (n > 0) {
      const int part = std::min(n, 8192);
      FramePtr f(need(av_frame_alloc()));
      f->format = AV_SAMPLE_FMT_FLT;
      f->sample_rate = sample_rate;
      f->nb_samples = part;
      f->pts = fed_;
      av_channel_layout_default(&f->ch_layout, 2);
      check(av_frame_get_buffer(f.get(), 0), "audio speed");
      std::copy_n(data, size_t(part) * 2, reinterpret_cast<float *>(f->data[0]));
      check(av_buffersrc_add_frame(in_, f.get()), "audio speed");
      drain_tempo();
      data += size_t(part) * 2;
      n -= part;
      fed_ += part;
    }
  }

  void build_tempo(double speed) {
    std::string chain;
    auto stage = [&](double v) { chain += (chain.empty() ? "atempo=" : ",atempo=") + std::to_string(v); };
    for (; speed > 2; speed /= 2) stage(2);
    for (; speed < 0.5; speed *= 2) stage(0.5);
    stage(speed);
    chain += ",aformat=sample_fmts=flt:sample_rates=48000:channel_layouts=stereo";
    graph_.reset(need(avfilter_graph_alloc()));
    check(avfilter_graph_create_filter(&in_, avfilter_get_by_name("abuffer"), "in", "sample_rate=48000:sample_fmt=flt:channel_layout=stereo:time_base=1/48000", nullptr, graph_.get()), "audio speed");
    check(avfilter_graph_create_filter(&out_, avfilter_get_by_name("abuffersink"), "out", nullptr, nullptr, graph_.get()), "audio speed");
    AVFilterInOut *sources = need(avfilter_inout_alloc()), *sinks = need(avfilter_inout_alloc());
    *sources = {av_strdup("in"), in_, 0, nullptr};
    *sinks = {av_strdup("out"), out_, 0, nullptr};
    int err = avfilter_graph_parse_ptr(graph_.get(), chain.c_str(), &sinks, &sources, nullptr);
    avfilter_inout_free(&sources);
    avfilter_inout_free(&sinks);
    check(err, "audio speed");
    check(avfilter_graph_config(graph_.get(), nullptr), "audio speed");
  }

  void drain_tempo() {
    FramePtr f(need(av_frame_alloc()));
    for (;;) {
      int got = av_buffersink_get_frame(out_, f.get());
      if (got == AVERROR(EAGAIN) || got == AVERROR_EOF) return;
      check(got, "audio speed");
      auto *s = reinterpret_cast<const float *>(f->data[0]);
      ready_.insert(ready_.end(), s, s + size_t(f->nb_samples) * 2);
      av_frame_unref(f.get());
    }
  }

  Decoder decoder_;
  SwrPtr swr_;
  GraphPtr graph_;
  AVFilterContext *in_ = nullptr, *out_ = nullptr;
  int rate_ = 0, format_ = -1, channels_ = 0;
  int64_t start_, anchor_ = 0, samples_ = 0, silence_ = 0, skip_ = 0, fed_ = 0;
  int anchor_rate_ = 0;
  const AVFrame *waiting_ = nullptr;
  std::vector<float> ready_;
  size_t used_ = 0;
  bool ended_ = false;
};

/// A clip whose speed changes or that plays backwards. Like tape, its pitch follows
/// the speed.
class Mixer::Tape {
public:
  explicit Tape(const Clip &c) : clip_(c) {}

  template <class Gain> void add(float *out, int n, int64_t first, Gain gain) {
    for (int done = 0; done < n;) {
      // Positions are exact at every step and change evenly between steps.
      const int part = std::min(n - done, 256);
      const double a = position(first + done), b = position(first + done + part), step = (b - a) / part;
      const int wide = std::clamp(int(std::lround(std::abs(step))), 1, 64); // averaging softens aliasing
      for (int i = 0; i < part; i++) {
        const double at = a + step * i;
        const int64_t whole = int64_t(std::floor(at));
        const float f = float(at - double(whole)), g = gain(done + i) / float(wide);
        for (int k = 0; k < wide; k++) {
          const float *x = sample(whole + k), l = x[0], r = x[1], *y = sample(whole + k + 1);
          out[(done + i) * 2] += (l + (y[0] - l) * f) * g;
          out[(done + i) * 2 + 1] += (r + (y[1] - r) * f) * g;
        }
      }
      done += part;
    }
  }

private:
  static constexpr int64_t block = sample_rate; // one second

  double position(int64_t sample) const {
    // Finer than microseconds: the position between two whole ones.
    const int64_t us = mul_div(sample, 1'000'000, sample_rate);
    const double rest = double(sample) * 1e6 / sample_rate - double(us);
    const double a = double(clip_.source_time(us)), b = double(clip_.source_time(us + 1000));
    return (a + (b - a) / 1000 * rest) * sample_rate / 1e6;
  }

  const float *sample(int64_t at) {
    static constexpr float silence[2] = {};
    if (at < 0) return silence;
    const int64_t index = at / block;
    for (auto &b : blocks_)
      if (b.index == index) return &b.data[size_t(at % block) * 2];
    if (!source_ || next_ != index) {
      Clip plain = clip_; // the source itself plays at its own speed
      plain.speed = {1, 1};
      source_ = std::make_unique<Source>(plain, index * 1'000'000);
    }
    next_ = index + 1;
    Block b{index, std::vector<float>(size_t(block) * 2)};
    source_->add(b.data.data(), int(block), [](int) { return 1.f; });
    if (blocks_.size() >= 3) blocks_.erase(blocks_.begin());
    blocks_.push_back(std::move(b));
    return &blocks_.back().data[size_t(at % block) * 2];
  }

  struct Block {
    int64_t index;
    std::vector<float> data;
  };
  const Clip &clip_;
  std::unique_ptr<Source> source_;
  std::vector<Block> blocks_;
  int64_t next_ = -1;
};

Mixer::Mixer(const Job &job) : job_(job), at_(to_sample(job.start)), window_(size_t(lookahead) + 1, 1.f), window_sum_(lookahead + 1) {}
Mixer::~Mixer() = default;

void Mixer::mix(int n) {
  std::vector<float> out(size_t(n) * 2);
  for (auto &track : job_.tracks) {
    if (!track.audible) continue;
    for (auto &c : track.clips) {
      if (!c.asset || !c.asset->has_audio || c.freeze) continue;
      const int64_t from = to_sample(c.start), to = to_sample(c.end());
      if (at_ >= to) {
        sources_.erase(&c), tapes_.erase(&c);
        continue;
      }
      if (at_ + n <= from) continue;
      const int64_t begin = std::max(at_, from), end = std::min(at_ + n, to);
      const bool tape = c.reverse || !c.ramp.empty();
      auto &source = sources_[&c];
      if (!source && !tape) source = std::make_unique<Source>(c, c.source_time(to_us(begin - from)));
      const double in = std::max(c.props[FadeIn], double(declick)), fade_out = std::max(c.props[FadeOut], double(declick));
      auto gain = [&](int i) {
        const double us = double(begin - from + i) * 1e6 / sample_rate;
        const double fade = std::min(1.0, us / in) * std::clamp((double(c.duration) - us) / fade_out, 0.0, 1.0);
        return float(c.at(Volume, int64_t(us)) / 100 * fade);
      };
      float *const to_here = out.data() + (begin - at_) * 2;
      if (tape) {
        auto &player = tapes_[&c];
        if (!player) player = std::make_unique<Tape>(c);
        player->add(to_here, int(end - begin), begin - from, gain);
      } else source->add(to_here, int(end - begin), gain);
    }
  }
  at_ += n;
  for (int i = 0; i < n; i++) {
    const float peak = std::max(std::abs(out[size_t(i) * 2]), std::abs(out[size_t(i) * 2 + 1]));
    need_.push_back(peak > ceiling ? ceiling / peak : 1.f);
  }
  mixed_.insert(mixed_.end(), out.begin(), out.end());
}

std::vector<float> Mixer::read(int n) {
  while (need_.size() < size_t(n + lookahead)) mix(2048);
  std::vector<float> out(size_t(n) * 2);
  for (size_t i = 0; i < size_t(n); i++) {
    // Hold the lowest gain needed within the lookahead, then smooth it: the average
    // of held gains is never above what the current sample needs.
    float low = *std::min_element(need_.begin() + ptrdiff_t(i), need_.begin() + ptrdiff_t(i) + lookahead + 1);
    held_ = std::min(low, held_ + (1 - held_) * release);
    window_sum_ += held_ - window_[window_at_];
    window_[window_at_] = held_;
    window_at_ = (window_at_ + 1) % window_.size();
    const float g = std::min(need_[i], float(window_sum_ / double(window_.size())));
    out[i * 2] = mixed_[i * 2] * g;
    out[i * 2 + 1] = mixed_[i * 2 + 1] * g;
  }
  need_.erase(need_.begin(), need_.begin() + n);
  mixed_.erase(mixed_.begin(), mixed_.begin() + ptrdiff_t(n) * 2);
  return out;
}

} // namespace pkv
