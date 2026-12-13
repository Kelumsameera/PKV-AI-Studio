// Checks that the AVX2 and portable row operations give identical bytes.
#include "../src/kernels.h"
#include <cstdio>
#include <cstring>
#include <functional>
#include <random>
#include <vector>

using namespace pkv;
static std::minstd_rand rnd(7);
static int failures = 0;

static void same(const char *name, const std::function<void(std::vector<uint8_t> &)> &run) {
  std::vector<uint8_t> fast, plain;
  const auto state = rnd;
  simd = true;
  run(fast);
  rnd = state;
  simd = false;
  run(plain);
  if (fast != plain) failures++, std::printf("FAILED %s\n", name);
}

// Premultiplied pixels with runs of opaque, transparent and partly covered ones.
static std::vector<uint8_t> pixels(int n) {
  std::vector<uint8_t> px(size_t(n) * 4);
  for (int i = 0, kind = 0; i < n; i++) {
    if (rnd() % 16 == 0) kind = int(rnd() % 3);
    const int a = kind == 0 ? 255 : kind == 1 ? 0 : int(rnd() % 256);
    for (int c = 0; c < 3; c++) px[size_t(i) * 4 + size_t(c)] = uint8_t(rnd() % unsigned(a + 1));
    px[size_t(i) * 4 + 3] = uint8_t(a);
  }
  return px;
}
static std::vector<uint8_t> noise(int n) {
  std::vector<uint8_t> v(static_cast<size_t>(n));
  for (auto &b : v) b = uint8_t(rnd() >> 5);
  return v;
}

int main() {
  if (!simd) return std::puts("no AVX2 here: nothing to compare"), 0;
  for (int round = 0; round < 3000; round++) {
    const int n = 1 + int(rnd() % 200), o = round % 3 ? int(rnd() % 256) : 255;
    same("over", [&](auto &d) { d = pixels(n); auto s = pixels(n); row_over(d.data(), s.data(), n, o); });
    same("screen", [&](auto &d) { d = pixels(n); auto s = pixels(n); row_screen(d.data(), s.data(), n, o); });
    same("multiply", [&](auto &d) { d = pixels(n); auto v = noise(n); row_multiply(d.data(), v.data(), n); });
    same("cover", [&](auto &d) { d = pixels(n); row_cover(d.data(), n, round % 2 * 255, o); });
    same("grain", [&](auto &d) { d = pixels(n); auto g = noise(n); row_grain(d.data(), g.data(), n, n * 37 % 257); });
    same("tone", [&](auto &d) {
      d = pixels(n);
      Tone t;
      for (auto &l : t.lut)
        for (auto &v : l) v = uint8_t(rnd() >> 4);
      for (int &f : t.matrix) f = int(rnd() % 24000) - 12000;
      t.mix = round % 4;
      row_tone(d.data(), n, t);
    });
    same("stretch and mix", [&](auto &d) {
      auto a = noise(n * 4 + 4), b = noise(n * 4 + 4);
      std::vector<int32_t> at;
      std::vector<uint32_t> w;
      for (int i = 0; i < n; i++) {
        const uint32_t f = rnd() % 257;
        at.push_back(int(rnd() % unsigned(n))), w.push_back((256 - f) | f << 16);
      }
      std::vector<uint16_t> t(size_t(n) * 4), e(t);
      row_stretch(t.data(), a.data(), at.data(), w.data(), n);
      row_stretch(e.data(), b.data(), at.data(), w.data(), n);
      d.resize(size_t(n) * 4);
      row_mix(d.data(), t.data(), e.data(), int(rnd() % 256), n);
    });
    const int r = 1 + int(rnd() % 40);
    same("box row", [&](auto &d) { auto s = noise(n * 4); d.resize(s.size()); box_row(s.data(), d.data(), n, r); });
    same("box block", [&](auto &d) { auto s = noise(n * 64); d.resize(s.size()); box_block(s.data(), d.data(), n, r); });
    same("nv12", [&](auto &d) {
      const int m = n * 2;
      auto a = noise(m * 4), b = noise(m * 4);
      d.resize(size_t(m) * 3);
      rows_nv12(a.data(), b.data(), d.data(), d.data() + m, d.data() + m * 2, m);
    });
  }
  std::puts(failures ? "row operations differ" : "row operations match");
  return failures != 0;
}
