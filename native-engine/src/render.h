#pragma once
#include "model.h"
#include <atomic>
#include <functional>

namespace pkv {

struct Progress {
  std::function<void(const std::string &)> encoder;
  std::function<void(int64_t)> frames;
};

/// Runs a job to completion. Returns false if it was cancelled; throws on failure.
bool run_job(const Job &job, const std::atomic<bool> &cancelled, const Progress &progress);

} // namespace pkv
