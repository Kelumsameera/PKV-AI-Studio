#pragma once
#include "model.h"
#include <atomic>
#include <functional>

namespace pkv {

struct Progress {
  /// The encoder in use, and whether the GPU draws and shares its pictures with it.
  std::function<void(const std::string &, bool gpu, bool shared)> encoder;
  std::function<void(int64_t)> frames;
};

/// Runs a job to completion. Returns false if it was cancelled; throws on failure.
bool run_job(const Job &job, const std::atomic<bool> &cancelled, const Progress &progress);

} // namespace pkv
