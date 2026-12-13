#pragma once
#include "ffmpeg.h"
#include "model.h"
#include <map>
#include <vector>

namespace pkv {

constexpr int sample_rate = 48000; // interleaved stereo float throughout

/// Mixes every audible clip and limits the result so it cannot clip.
class Mixer {
public:
  explicit Mixer(const Job &job);
  ~Mixer();
  /// The next n stereo sample pairs, starting at the job's range start.
  std::vector<float> read(int n);

private:
  class Source;
  class Tape;
  void mix(int n);

  const Job &job_;
  std::map<const Clip *, std::unique_ptr<Source>> sources_;
  std::map<const Clip *, std::unique_ptr<Tape>> tapes_;
  int64_t at_ = 0;             // next timeline sample to mix
  std::vector<float> mixed_;   // mixed but not yet limited
  std::vector<float> need_;    // gain each pair in mixed_ must not exceed
  std::vector<float> window_;  // recent held gains, averaged into the final gain
  size_t window_at_ = 0;
  double window_sum_ = 0;
  float held_ = 1;
};

} // namespace pkv
