/* PKV render engine: stable C interface.
 *
 * Strings are UTF-8. The engine owns every pointer it returns; pkv_job_error stays
 * valid until the job is destroyed. No C++ exception crosses this boundary. Calls on
 * one job may come from any thread, except pkv_job_destroy, which must be the last.
 */
#ifndef PKV_ENGINE_H
#define PKV_ENGINE_H

#include <stdint.h>

#if defined(_WIN32) && defined(PKV_ENGINE_BUILD)
#define PKV_API __declspec(dllexport)
#elif defined(_WIN32)
#define PKV_API __declspec(dllimport)
#else
#define PKV_API __attribute__((visibility("default")))
#endif

#ifdef __cplusplus
extern "C" {
#endif

#define PKV_ABI_VERSION 2

typedef struct pkv_job pkv_job;

typedef enum {
  PKV_QUEUED = 0,
  PKV_RUNNING = 1,
  PKV_DONE = 2,
  PKV_FAILED = 3,
  PKV_CANCELLED = 4
} pkv_state;

typedef enum {
  PKV_CPU = 1,
  PKV_GPU = 2,       /* drawn with Direct3D 11, read back for the encoder */
  PKV_GPU_SHARED = 3 /* drawn with Direct3D 11 into surfaces the encoder reads */
} pkv_renderer;

typedef struct {
  int32_t state; /* pkv_state */
  int32_t renderer; /* pkv_renderer, or 0 until the encoder has opened */
  int64_t frames_done;
  int64_t frames_total;
  char encoder[32]; /* the encoder really in use; empty until it has opened */
} pkv_progress;

PKV_API int32_t pkv_abi_version(void);
PKV_API const char *pkv_engine_version(void);

/* Parses a job description (JSON, see internal/render/plan.go). Always sets *out
 * unless memory runs out; returns 0 on success, otherwise pkv_job_error explains. */
PKV_API int32_t pkv_job_create(const char *json, pkv_job **out);
PKV_API int32_t pkv_job_start(pkv_job *job);
PKV_API void pkv_job_poll(pkv_job *job, pkv_progress *out);
/* Waits up to timeout_ms, or without limit if negative. Returns 1 once finished. */
PKV_API int32_t pkv_job_wait(pkv_job *job, int32_t timeout_ms);
PKV_API void pkv_job_cancel(pkv_job *job);
PKV_API const char *pkv_job_error(pkv_job *job);
PKV_API void pkv_job_destroy(pkv_job *job); /* cancels and waits if still running */

#ifdef __cplusplus
}
#endif
#endif
