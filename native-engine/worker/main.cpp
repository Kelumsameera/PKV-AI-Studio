// pkv-render: runs one job in its own process, so a crash in a codec or driver
// cannot take the editor down.
//
// The first line on stdin is the job. A later line, or the end of input (the parent
// has gone away), cancels it. Progress is written to stdout as one JSON object per line.
#include "pkv_engine.h"
#include <cstdio>
#include <iostream>
#include <string>
#include <thread>

static std::string quoted(const char *s) {
  std::string out = "\"";
  for (; *s; s++) {
    if (*s == '"' || *s == '\\') out += '\\';
    out += static_cast<unsigned char>(*s) < 0x20 ? ' ' : *s;
  }
  return out + "\"";
}

int main(int argc, char **argv) {
  if (argc > 1 && std::string(argv[1]) == "--version") {
    std::printf("{\"engine\":%s,\"abi\":%d}\n", quoted(pkv_engine_version()).c_str(), int(pkv_abi_version()));
    return 0;
  }
  if (pkv_abi_version() != PKV_ABI_VERSION) {
    std::puts("{\"state\":\"failed\",\"error\":\"pkv_engine.dll does not match this program\"}");
    return 1;
  }
  std::string line;
  if (!std::getline(std::cin, line)) return 2;

  static const char *names[] = {"queued", "running", "done", "failed", "cancelled"};
  static const char *drawn[] = {"", "cpu", "d3d11", "d3d11-shared"};
  static pkv_job *job;
  auto report = [] {
    pkv_progress p;
    pkv_job_poll(job, &p);
    std::printf("{\"state\":\"%s\",\"framesDone\":%lld,\"framesTotal\":%lld,\"encoder\":%s,\"renderer\":\"%s\",\"error\":%s}\n", names[p.state],
                static_cast<long long>(p.frames_done), static_cast<long long>(p.frames_total), quoted(p.encoder).c_str(), drawn[p.renderer], quoted(pkv_job_error(job)).c_str());
    std::fflush(stdout);
    return p.state;
  };
  if (pkv_job_create(line.c_str(), &job) == 0) {
    pkv_job_start(job);
    std::thread([] {
      std::string ignored;
      std::getline(std::cin, ignored);
      pkv_job_cancel(job);
    }).detach();
    while (!pkv_job_wait(job, 250)) report();
  }
  int state = report();
  // The input thread may still be reading: leave without waiting for it.
  std::fflush(nullptr);
  std::_Exit(state == PKV_DONE ? 0 : state == PKV_CANCELLED ? 3 : 1);
}
