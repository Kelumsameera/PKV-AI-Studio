#include "pkv_engine.h"
#include "render.h"
#include <condition_variable>
#include <cstring>
#include <exception>
#include <mutex>
#include <new>
#include <thread>
extern "C" {
#include <libavutil/log.h>
}

struct pkv_job {
  pkv::Job job;
  std::mutex m;
  std::condition_variable finished;
  std::thread thread;
  std::atomic<bool> cancelled{false};
  std::atomic<int64_t> frames{0};
  pkv_state state = PKV_QUEUED;
  std::string encoder, error;
  int32_t renderer = 0;

  void finish(pkv_state to, std::string why = {}) {
    std::lock_guard lock(m);
    state = to;
    error = std::move(why);
    finished.notify_all();
  }
  bool over() const { return state >= PKV_DONE; }
};

namespace {
// Runs f, keeping every C++ exception on this side of the interface.
template <class F> void guarded(pkv_job *job, F f) {
  try {
    f();
  } catch (const std::exception &e) {
    job->finish(PKV_FAILED, e.what());
  } catch (...) {
    job->finish(PKV_FAILED, "unknown engine failure");
  }
}
} // namespace

int32_t pkv_abi_version(void) { return PKV_ABI_VERSION; }
const char *pkv_engine_version(void) { return "0.1.0"; }

int32_t pkv_job_create(const char *json, pkv_job **out) {
  if (!json || !out) return -1;
  *out = new (std::nothrow) pkv_job;
  if (!*out) return -1;
  av_log_set_level(AV_LOG_FATAL);
  guarded(*out, [&] { (*out)->job = pkv::parse_job(json); });
  return (*out)->state == PKV_FAILED ? -1 : 0;
}

int32_t pkv_job_start(pkv_job *job) {
  if (!job) return -1;
  {
    std::lock_guard lock(job->m);
    if (job->state != PKV_QUEUED) return -1;
    job->state = PKV_RUNNING;
  }
  guarded(job, [&] {
    job->thread = std::thread([job] {
      guarded(job, [&] {
        pkv::Progress progress{[job](const std::string &name, bool gpu, bool shared) {
                                 std::lock_guard lock(job->m);
                                 job->encoder = name;
                                 job->renderer = shared ? PKV_GPU_SHARED : gpu ? PKV_GPU : PKV_CPU;
                               },
                               [job](int64_t n) { job->frames = n; }};
        bool complete = pkv::run_job(job->job, job->cancelled, progress);
        job->finish(complete ? PKV_DONE : PKV_CANCELLED);
      });
    });
  });
  return 0;
}

void pkv_job_poll(pkv_job *job, pkv_progress *out) {
  if (!out) return;
  std::memset(out, 0, sizeof *out);
  if (!job) return;
  std::lock_guard lock(job->m);
  out->state = job->state;
  out->renderer = job->renderer;
  out->frames_done = job->frames;
  out->frames_total = job->job.frames;
  std::strncpy(out->encoder, job->encoder.c_str(), sizeof out->encoder - 1);
}

int32_t pkv_job_wait(pkv_job *job, int32_t timeout_ms) {
  if (!job) return 1;
  std::unique_lock lock(job->m);
  auto over = [&] { return job->over(); };
  if (timeout_ms < 0) job->finished.wait(lock, over);
  else job->finished.wait_for(lock, std::chrono::milliseconds(timeout_ms), over);
  return job->over();
}

void pkv_job_cancel(pkv_job *job) {
  if (job) job->cancelled = true;
}

const char *pkv_job_error(pkv_job *job) {
  if (!job) return "";
  std::lock_guard lock(job->m);
  return job->over() ? job->error.c_str() : "";
}

void pkv_job_destroy(pkv_job *job) {
  if (!job) return;
  job->cancelled = true;
  if (job->thread.joinable()) job->thread.join();
  delete job;
}
