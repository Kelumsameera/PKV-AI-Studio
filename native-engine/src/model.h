// The render job: a validated timeline plus output settings. All times are
// integer microseconds, as in the Go project schema.
#pragma once
#include <cstdint>
#include <optional>
#include <string>
#include <string_view>
#include <vector>

namespace pkv {

struct Rational {
  int64_t num = 1, den = 1;
  double value() const { return double(num) / double(den); }
};

enum Prop {
  X, Y, Scale, Rotation, Opacity, AnchorX, AnchorY, CropL, CropT, CropR, CropB, Exposure, Brightness, Contrast, Saturation,
  Temperature, Highlights, Shadows, Volume, FadeIn, FadeOut, MaskSize, MaskFeather, Tint, Whites, Blacks, Hue,
  // One strength per adjustable effect, in percent of its normal look.
  FxBlur, FxVignette, FxGlow, FxLeak, FxFlicker, FxGrain, FxLetterbox, FxMono, FxSepia, FxShake, FxPixelate,
  FxHandheld, FxRgb, FxSharpen, FxFlare, PropCount
};

struct Key {
  int64_t at;
  double value;
  std::string ease;
  double bezier[4] = {}; // control points of a cubic-bezier ease
};

/// A relative speed at a place from 0 to 1 in a clip.
struct RampPoint {
  double at, speed;
};

struct Asset {
  std::string id, kind, path;
  bool has_audio = false;
};

struct Text {
  std::string content, color, align, animation;
  double size = 9, spacing = 0;
  int weight = 600;
  bool background = false;
};

struct Clip {
  std::string id, mask, transition;
  const Asset *asset = nullptr;
  int64_t start = 0, source_start = 0, duration = 0, transition_us = 0;
  Rational speed; // the average, if there is a ramp
  std::vector<RampPoint> ramp;
  bool reverse = false, freeze = false;
  std::vector<std::string> effects;
  std::optional<Text> text;
  double props[PropCount];
  std::vector<Key> keys[PropCount];

  int64_t end() const { return start + duration; }
  bool has(std::string_view effect) const;
  /// The property at a time relative to the clip start.
  double at(Prop p, int64_t local) const;
  int64_t source_time(int64_t local) const;
  /// The speed at a moment relative to the average.
  double ramp_speed(double u) const;
  /// How strongly an effect shows: 1 is its normal look, 0 means it is off or not applied.
  double fx(std::string_view effect, Prop amount, int64_t local) const { return has(effect) ? at(amount, local) / 100 : 0; }
};

/// Sound settings of a whole track, in dB except where noted.
struct TrackAudio {
  double gain = 0, low = 0, mid = 0, high = 0;
  double compress = 0; // 0 to 100
  std::string duck_under; // the track that lowers this one
  double duck = 0;
  bool any() const { return gain != 0 || low != 0 || mid != 0 || high != 0 || compress != 0 || ducked(); }
  bool ducked() const { return !duck_under.empty() && duck > 0; }
};

struct Track {
  std::string kind;
  bool hidden = false, audible = true;
  std::vector<Clip> clips; // in time order
  std::string id;
  TrackAudio audio;
};

struct Job {
  std::string output, mode;
  std::string renderer; // auto, cpu or d3d11
  int width = 0, height = 0;
  Rational fps{30, 1};
  int64_t start = 0, frames = 0;
  std::vector<std::string> encoders; // tried in order
  int64_t video_bitrate = 0, audio_bitrate = 0;
  std::vector<Asset> assets;
  std::vector<Track> tracks;

  /// Frame n starts at n / fps after the range start, rounded to a microsecond.
  int64_t frame_time(int64_t n) const;
};

Job parse_job(std::string_view json); // throws std::runtime_error

int64_t mul_div(int64_t v, int64_t num, int64_t den, bool round = false);

} // namespace pkv
