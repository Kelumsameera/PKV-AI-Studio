#include "kernels.h"
#include <algorithm>
#include <cstdlib>
#include <cstring>
#if defined(__x86_64__)
#include <immintrin.h>
#define PKV_AVX2 __attribute__((target("avx2")))
#endif

namespace pkv {
namespace {

bool detect() {
#if defined(__x86_64__)
  return __builtin_cpu_supports("avx2") && !std::getenv("PKV_NO_SIMD");
#else
  return false;
#endif
}

// BT.709 limited range in 1/32768 for full-range BGR input.
constexpr int yb = 2032, yg = 20127, yr = 5983, y_round = (16 << 15) + (1 << 14);
constexpr int ub = 14392, ug = -11094, ur = -3298, vb = -1320, vg = -13072, vr = 14392;
constexpr int uv_round = (128 << 17) + (1 << 16); // four pixels are summed first

void tone_pixel(uint8_t *p, const Tone &t) {
  const int alpha = p[3];
  if (!alpha) return;
  int v[3] = {p[0], p[1], p[2]};
  if (alpha != 255)
    for (int &k : v) k = std::min(255, (k * 255 + alpha / 2) / alpha);
  for (int k = 0; k < 3; k++) v[k] = t.lut[k][v[k]];
  if (t.mix) {
    const int R = v[2], G = v[1], B = v[0], *f = t.matrix;
    v[2] = std::clamp((f[0] * R + f[1] * G + f[2] * B + 2048) >> 12, 0, 255);
    v[1] = std::clamp((f[3] * R + f[4] * G + f[5] * B + 2048) >> 12, 0, 255);
    v[0] = std::clamp((f[6] * R + f[7] * G + f[8] * B + 2048) >> 12, 0, 255);
  }
  for (int k = 0; k < 3; k++) p[k] = uint8_t(alpha == 255 ? v[k] : div255(v[k] * alpha));
}

// One pass along a line of n pixels, stride bytes apart.
void box_line(const uint8_t *src, uint8_t *dst, int n, ptrdiff_t stride, int r) {
  const uint32_t scale = (1u << 24) / uint32_t(2 * r + 1);
  uint32_t sum[4] = {};
  for (int i = 0; i < std::min(r, n); i++)
    for (int c = 0; c < 4; c++) sum[c] += src[i * stride + c];
  for (int i = 0; i < n; i++) {
    if (i + r < n)
      for (int c = 0; c < 4; c++) sum[c] += src[(i + r) * stride + c];
    for (int c = 0; c < 4; c++) dst[i * stride + c] = uint8_t((sum[c] * scale + (1u << 23)) >> 24);
    if (i - r >= 0)
      for (int c = 0; c < 4; c++) sum[c] -= src[(i - r) * stride + c];
  }
}

#if defined(PKV_AVX2)
// The functions below return how many pixels they handled; portable code does the rest.

PKV_AVX2 inline __m256i div255x(__m256i v) {
  v = _mm256_add_epi16(v, _mm256_set1_epi16(128));
  return _mm256_srli_epi16(_mm256_add_epi16(v, _mm256_srli_epi16(v, 8)), 8);
}
PKV_AVX2 inline __m256i load(const void *p) { return _mm256_loadu_si256(static_cast<const __m256i *>(p)); }
PKV_AVX2 inline void store(void *p, __m256i v) { _mm256_storeu_si256(static_cast<__m256i *>(p), v); }
PKV_AVX2 inline __m256i low(__m256i v) { return _mm256_unpacklo_epi8(v, _mm256_setzero_si256()); }
PKV_AVX2 inline __m256i high(__m256i v) { return _mm256_unpackhi_epi8(v, _mm256_setzero_si256()); }
/// Takes the colour from v and the alpha from p.
PKV_AVX2 inline __m256i keep_alpha(__m256i v, __m256i p) { return _mm256_blendv_epi8(v, p, _mm256_set1_epi32(int(0xff000000))); }

PKV_AVX2 inline __m256i over16(__m256i d, __m256i s, __m256i o) {
  s = div255x(_mm256_mullo_epi16(s, o));
  const __m256i a = _mm256_shufflehi_epi16(_mm256_shufflelo_epi16(s, 0xff), 0xff);
  return _mm256_add_epi16(s, div255x(_mm256_mullo_epi16(d, _mm256_sub_epi16(_mm256_set1_epi16(255), a))));
}
PKV_AVX2 int over_avx2(uint8_t *d, const uint8_t *s, int n, int opacity) {
  const __m256i o = _mm256_set1_epi16(short(opacity)), alpha = _mm256_set1_epi32(int(0xff000000));
  int i = 0;
  for (; i + 8 <= n; i += 8) {
    const __m256i a = load(s + i * 4);
    if (_mm256_testz_si256(a, a)) continue;
    if (opacity == 255 && _mm256_testc_si256(a, alpha)) {
      store(d + i * 4, a);
      continue;
    }
    const __m256i b = load(d + i * 4);
    store(d + i * 4, _mm256_packus_epi16(over16(low(b), low(a), o), over16(high(b), high(a), o)));
  }
  return i;
}

PKV_AVX2 inline __m256i screen16(__m256i d, __m256i s, __m256i o) {
  s = div255x(_mm256_mullo_epi16(s, o));
  return _mm256_add_epi16(d, div255x(_mm256_mullo_epi16(s, _mm256_sub_epi16(_mm256_set1_epi16(255), d))));
}
PKV_AVX2 int screen_avx2(uint8_t *d, const uint8_t *s, int n, int opacity) {
  const __m256i o = _mm256_set1_epi16(short(opacity));
  int i = 0;
  for (; i + 8 <= n; i += 8) {
    const __m256i a = load(s + i * 4), b = load(d + i * 4);
    store(d + i * 4, _mm256_packus_epi16(screen16(low(b), low(a), o), screen16(high(b), high(a), o)));
  }
  return i;
}

PKV_AVX2 inline __m256i mix_channel(__m256i rg, __m256i b1, const int *f) {
  const __m256i c0 = _mm256_set1_epi32(int(uint32_t(f[0] & 0xffff) | uint32_t(f[1]) << 16));
  const __m256i c1 = _mm256_set1_epi32(int(uint32_t(f[2] & 0xffff) | 2048u << 16));
  const __m256i v = _mm256_srai_epi32(_mm256_add_epi32(_mm256_madd_epi16(rg, c0), _mm256_madd_epi16(b1, c1)), 12);
  return _mm256_min_epi32(_mm256_max_epi32(v, _mm256_setzero_si256()), _mm256_set1_epi32(255));
}
/// The matrix for opaque pixels, after the tone curve.
PKV_AVX2 void matrix_avx2(uint8_t *p, int n, const int *f) {
  const __m256i byte = _mm256_set1_epi32(255);
  for (int i = 0; i + 8 <= n; i += 8) {
    const __m256i v = load(p + i * 4);
    const __m256i r = _mm256_and_si256(_mm256_srli_epi32(v, 16), byte), g = _mm256_and_si256(_mm256_srli_epi32(v, 8), byte);
    const __m256i rg = _mm256_or_si256(r, _mm256_slli_epi32(g, 16));
    const __m256i b1 = _mm256_or_si256(_mm256_and_si256(v, byte), _mm256_set1_epi32(1 << 16));
    const __m256i out = _mm256_or_si256(_mm256_or_si256(mix_channel(rg, b1, f + 6), _mm256_slli_epi32(mix_channel(rg, b1, f + 3), 8)),
                                        _mm256_or_si256(_mm256_slli_epi32(mix_channel(rg, b1, f), 16), _mm256_set1_epi32(int(0xff000000))));
    store(p + i * 4, out);
  }
}

PKV_AVX2 int multiply_avx2(uint8_t *p, const uint8_t *v, int n) {
  int i = 0;
  for (; i + 8 <= n; i += 8) {
    const __m256i d = load(p + i * 4);
    const __m256i m = _mm256_mullo_epi32(_mm256_cvtepu8_epi32(_mm_loadl_epi64(reinterpret_cast<const __m128i *>(v + i))), _mm256_set1_epi32(0x010101));
    const __m256i lo = div255x(_mm256_mullo_epi16(low(d), low(m))), hi = div255x(_mm256_mullo_epi16(high(d), high(m)));
    store(p + i * 4, keep_alpha(_mm256_packus_epi16(lo, hi), d));
  }
  return i;
}

PKV_AVX2 int cover_avx2(uint8_t *p, int n, int value, int a) {
  const __m256i keep = _mm256_set1_epi16(short(255 - a)), add = _mm256_set1_epi16(short(value * a));
  int i = 0;
  for (; i + 8 <= n; i += 8) {
    const __m256i d = load(p + i * 4);
    const __m256i lo = div255x(_mm256_add_epi16(_mm256_mullo_epi16(low(d), keep), add));
    const __m256i hi = div255x(_mm256_add_epi16(_mm256_mullo_epi16(high(d), keep), add));
    store(p + i * 4, keep_alpha(_mm256_packus_epi16(lo, hi), d));
  }
  return i;
}

PKV_AVX2 inline __m256i grain16(__m256i d, __m256i s, __m256i weight) {
  const __m256i full = _mm256_set1_epi16(255);
  const __m256i dark = div255x(_mm256_slli_epi16(_mm256_mullo_epi16(d, s), 1));
  const __m256i light = _mm256_sub_epi16(full, div255x(_mm256_slli_epi16(_mm256_mullo_epi16(_mm256_sub_epi16(full, d), _mm256_sub_epi16(full, s)), 1)));
  const __m256i o = _mm256_blendv_epi8(dark, light, _mm256_cmpgt_epi16(d, _mm256_set1_epi16(127)));
  const __m256i sum = _mm256_add_epi16(_mm256_mullo_epi16(d, _mm256_sub_epi16(_mm256_set1_epi16(256), weight)), _mm256_mullo_epi16(o, weight));
  return _mm256_srli_epi16(_mm256_add_epi16(sum, _mm256_set1_epi16(128)), 8);
}
PKV_AVX2 int grain_avx2(uint8_t *p, const uint8_t *g, int n, int weight) {
  const __m256i w = _mm256_set1_epi16(short(weight));
  int i = 0;
  for (; i + 8 <= n; i += 8) {
    const __m256i d = load(p + i * 4);
    const __m256i s = _mm256_mullo_epi32(_mm256_cvtepu8_epi32(_mm_loadl_epi64(reinterpret_cast<const __m128i *>(g + i))), _mm256_set1_epi32(0x010101));
    store(p + i * 4, keep_alpha(_mm256_packus_epi16(grain16(low(d), low(s), w), grain16(high(d), high(s), w)), d));
  }
  return i;
}

PKV_AVX2 inline __m256i stretch_two(const uint8_t *s, const int32_t *at, const uint32_t *w) {
  const __m128i px = _mm_unpacklo_epi64(_mm_loadl_epi64(reinterpret_cast<const __m128i *>(s + ptrdiff_t(at[0]) * 4)),
                                        _mm_loadl_epi64(reinterpret_cast<const __m128i *>(s + ptrdiff_t(at[1]) * 4)));
  const __m256i pairs = _mm256_cvtepu8_epi16(_mm_shuffle_epi8(px, _mm_setr_epi8(0, 4, 1, 5, 2, 6, 3, 7, 8, 12, 9, 13, 10, 14, 11, 15)));
  return _mm256_madd_epi16(pairs, _mm256_setr_m128i(_mm_set1_epi32(int(w[0])), _mm_set1_epi32(int(w[1]))));
}
PKV_AVX2 int stretch_avx2(uint16_t *out, const uint8_t *s, const int32_t *at, const uint32_t *w, int n) {
  int i = 0;
  for (; i + 4 <= n; i += 4)
    store(out + i * 4, _mm256_permute4x64_epi64(_mm256_packus_epi32(stretch_two(s, at + i, w + i), stretch_two(s, at + i + 2, w + i + 2)), 0xd8));
  return i;
}

PKV_AVX2 inline __m256i mix16(__m256i t, __m256i e, __m256i w) {
  // Offsetting by 32768 makes the unsigned rows fit a signed multiply.
  const __m256i sign = _mm256_set1_epi16(short(0x8000)), back = _mm256_set1_epi32((32768 << 8) + 32768);
  t = _mm256_xor_si256(t, sign), e = _mm256_xor_si256(e, sign);
  const __m256i lo = _mm256_srli_epi32(_mm256_add_epi32(_mm256_madd_epi16(_mm256_unpacklo_epi16(t, e), w), back), 16);
  const __m256i hi = _mm256_srli_epi32(_mm256_add_epi32(_mm256_madd_epi16(_mm256_unpackhi_epi16(t, e), w), back), 16);
  return _mm256_packus_epi32(lo, hi);
}
PKV_AVX2 int mix_avx2(uint8_t *d, const uint16_t *t, const uint16_t *e, int f, int n) {
  const __m256i w = _mm256_set1_epi32((256 - f) | f << 16);
  int i = 0;
  for (; i + 8 <= n; i += 8) {
    const __m256i a = mix16(load(t + i * 4), load(e + i * 4), w), b = mix16(load(t + i * 4 + 16), load(e + i * 4 + 16), w);
    store(d + i * 4, _mm256_permute4x64_epi64(_mm256_packus_epi16(a, b), 0xd8));
  }
  return i;
}

PKV_AVX2 inline __m128i pixel32(const uint8_t *p) {
  int v;
  std::memcpy(&v, p, 4);
  return _mm_cvtepu8_epi32(_mm_cvtsi32_si128(v));
}
PKV_AVX2 void box_row_avx2(const uint8_t *s, uint8_t *d, int n, int r) {
  const __m128i scale = _mm_set1_epi32(int((1u << 24) / uint32_t(2 * r + 1))), half = _mm_set1_epi32(1 << 23);
  const __m128i pick = _mm_setr_epi8(3, 7, 11, 15, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1);
  __m128i sum = _mm_setzero_si128();
  for (int i = 0; i < std::min(r, n); i++) sum = _mm_add_epi32(sum, pixel32(s + i * 4));
  for (int i = 0; i < n; i++) {
    if (i + r < n) sum = _mm_add_epi32(sum, pixel32(s + (i + r) * 4));
    const int v = _mm_cvtsi128_si32(_mm_shuffle_epi8(_mm_add_epi32(_mm_mullo_epi32(sum, scale), half), pick));
    std::memcpy(d + i * 4, &v, 4);
    if (i - r >= 0) sum = _mm_sub_epi32(sum, pixel32(s + (i - r) * 4));
  }
}
PKV_AVX2 void box_block_avx2(const uint8_t *s, uint8_t *d, int n, int r) {
  const __m256i scale = _mm256_set1_epi32(int((1u << 24) / uint32_t(2 * r + 1))), half = _mm256_set1_epi32(1 << 23);
  const __m256i order = _mm256_setr_epi32(0, 4, 1, 5, 2, 6, 3, 7);
  for (int x = 0; x < 64; x += 32) {
    __m256i sum[4] = {_mm256_setzero_si256(), _mm256_setzero_si256(), _mm256_setzero_si256(), _mm256_setzero_si256()};
    const uint8_t *from = s + x;
    uint8_t *to = d + x;
    for (int i = 0; i < std::min(r, n); i++)
      for (int k = 0; k < 4; k++) sum[k] = _mm256_add_epi32(sum[k], _mm256_cvtepu8_epi32(_mm_loadl_epi64(reinterpret_cast<const __m128i *>(from + i * 64 + k * 8))));
    for (int i = 0; i < n; i++) {
      if (i + r < n)
        for (int k = 0; k < 4; k++) sum[k] = _mm256_add_epi32(sum[k], _mm256_cvtepu8_epi32(_mm_loadl_epi64(reinterpret_cast<const __m128i *>(from + (i + r) * 64 + k * 8))));
      __m256i v[4];
      for (int k = 0; k < 4; k++) v[k] = _mm256_srli_epi32(_mm256_add_epi32(_mm256_mullo_epi32(sum[k], scale), half), 24);
      store(to + i * 64, _mm256_permutevar8x32_epi32(_mm256_packus_epi16(_mm256_packus_epi32(v[0], v[1]), _mm256_packus_epi32(v[2], v[3])), order));
      if (i - r >= 0)
        for (int k = 0; k < 4; k++) sum[k] = _mm256_sub_epi32(sum[k], _mm256_cvtepu8_epi32(_mm_loadl_epi64(reinterpret_cast<const __m128i *>(from + (i - r) * 64 + k * 8))));
    }
  }
}

PKV_AVX2 inline __m256i pair(int a, int b) { return _mm256_set1_epi32(int(uint32_t(a & 0xffff) | uint32_t(b) << 16)); }
/// Eight pixels to eight luma values in 32 bits.
PKV_AVX2 inline __m256i luma(__m256i v) {
  const __m256i br = _mm256_and_si256(v, _mm256_set1_epi32(0x00ff00ff)), g = _mm256_and_si256(_mm256_srli_epi32(v, 8), _mm256_set1_epi32(255));
  const __m256i sum = _mm256_add_epi32(_mm256_madd_epi16(br, pair(yb, yr)), _mm256_madd_epi16(g, pair(yg, 0)));
  return _mm256_srli_epi32(_mm256_add_epi32(sum, _mm256_set1_epi32(y_round)), 15);
}
PKV_AVX2 inline __m128i bytes(__m256i a, __m256i b) {
  const __m256i v = _mm256_permute4x64_epi64(_mm256_packus_epi32(a, b), 0xd8);
  return _mm_packus_epi16(_mm256_castsi256_si128(v), _mm256_extracti128_si256(v, 1));
}
PKV_AVX2 int nv12_avx2(const uint8_t *a, const uint8_t *b, uint8_t *y0, uint8_t *y1, uint8_t *uv, int n) {
  const __m256i mask = _mm256_set1_epi32(0x00ff00ff), round = _mm256_set1_epi32(uv_round);
  int i = 0;
  for (; i + 16 <= n; i += 16) {
    const __m256i a0 = load(a + i * 4), a1 = load(a + i * 4 + 32), b0 = load(b + i * 4), b1 = load(b + i * 4 + 32);
    _mm_storeu_si128(reinterpret_cast<__m128i *>(y0 + i), bytes(luma(a0), luma(a1)));
    _mm_storeu_si128(reinterpret_cast<__m128i *>(y1 + i), bytes(luma(b0), luma(b1)));
    // Sums of two rows, then of neighbouring pixels: blue and red, green and alpha.
    const __m256i br0 = _mm256_add_epi16(_mm256_and_si256(a0, mask), _mm256_and_si256(b0, mask));
    const __m256i br1 = _mm256_add_epi16(_mm256_and_si256(a1, mask), _mm256_and_si256(b1, mask));
    const __m256i g0 = _mm256_add_epi16(_mm256_and_si256(_mm256_srli_epi16(a0, 8), mask), _mm256_and_si256(_mm256_srli_epi16(b0, 8), mask));
    const __m256i g1 = _mm256_add_epi16(_mm256_and_si256(_mm256_srli_epi16(a1, 8), mask), _mm256_and_si256(_mm256_srli_epi16(b1, 8), mask));
    const __m256 fb0 = _mm256_castsi256_ps(br0), fb1 = _mm256_castsi256_ps(br1), fg0 = _mm256_castsi256_ps(g0), fg1 = _mm256_castsi256_ps(g1);
    const __m256i br = _mm256_add_epi16(_mm256_castps_si256(_mm256_shuffle_ps(fb0, fb1, 0x88)), _mm256_castps_si256(_mm256_shuffle_ps(fb0, fb1, 0xdd)));
    const __m256i g = _mm256_add_epi16(_mm256_castps_si256(_mm256_shuffle_ps(fg0, fg1, 0x88)), _mm256_castps_si256(_mm256_shuffle_ps(fg0, fg1, 0xdd)));
    const __m256i u = _mm256_srai_epi32(_mm256_add_epi32(_mm256_add_epi32(_mm256_madd_epi16(br, pair(ub, ur)), _mm256_madd_epi16(g, pair(ug, 0))), round), 17);
    const __m256i v = _mm256_srai_epi32(_mm256_add_epi32(_mm256_add_epi32(_mm256_madd_epi16(br, pair(vb, vr)), _mm256_madd_epi16(g, pair(vg, 0))), round), 17);
    const __m256i both = _mm256_permute4x64_epi64(_mm256_or_si256(u, _mm256_slli_epi32(v, 16)), 0xd8);
    _mm_storeu_si128(reinterpret_cast<__m128i *>(uv + i), _mm_packus_epi16(_mm256_castsi256_si128(both), _mm256_extracti128_si256(both, 1)));
  }
  return i;
}
#endif

} // namespace

bool simd = detect();

#if defined(PKV_AVX2)
#define PKV_FAST(call) (simd ? (call) : 0)
#else
#define PKV_FAST(call) 0
#endif

void row_over(uint8_t *d, const uint8_t *s, int n, int o) {
  for (int i = PKV_FAST(over_avx2(d, s, n, o)); i < n; i++) {
    const uint8_t *a = s + i * 4;
    uint8_t *b = d + i * 4;
    const int keep = 255 - div255(a[3] * o);
    for (int c = 0; c < 4; c++) b[c] = uint8_t(std::min(255, div255(a[c] * o) + div255(b[c] * keep)));
  }
}

void row_screen(uint8_t *d, const uint8_t *s, int n, int o) {
  for (int i = PKV_FAST(screen_avx2(d, s, n, o)) * 4; i < n * 4; i++) d[i] = uint8_t(d[i] + div255(div255(s[i] * o) * (255 - d[i])));
}

void row_tone(uint8_t *p, int n, const Tone &t) {
#if defined(PKV_AVX2)
  bool fits = true;
  for (int f : t.matrix) fits &= f >= -32768 && f <= 32767;
  if (simd && fits) {
    for (int i = 0; i < n;) {
      int end = i;
      while (end < n && p[end * 4 + 3] == 255) end++;
      if (end - i < 8) {
        end = std::max(end, i + 1);
        for (; i < end; i++) tone_pixel(p + i * 4, t);
        continue;
      }
      if (t.mix) end = i + (end - i) / 8 * 8; // whole vectors; the rest comes round again
      for (int x = i; x < end; x++) {
        uint8_t *q = p + x * 4;
        const uint32_t v = t.lut[0][q[0]] | uint32_t(t.lut[1][q[1]]) << 8 | uint32_t(t.lut[2][q[2]]) << 16 | 0xff000000u;
        std::memcpy(q, &v, 4);
      }
      if (t.mix) matrix_avx2(p + i * 4, end - i, t.matrix);
      i = end;
    }
    return;
  }
#endif
  for (int i = 0; i < n; i++) tone_pixel(p + i * 4, t);
}

void row_multiply(uint8_t *p, const uint8_t *v, int n) {
  for (int i = PKV_FAST(multiply_avx2(p, v, n)); i < n; i++)
    for (int k = 0; k < 3; k++) p[i * 4 + k] = uint8_t(div255(p[i * 4 + k] * v[i]));
}

void row_cover(uint8_t *p, int n, int value, int a) {
  for (int i = PKV_FAST(cover_avx2(p, n, value, a)); i < n; i++)
    for (int k = 0; k < 3; k++) p[i * 4 + k] = uint8_t(div255(p[i * 4 + k] * (255 - a) + value * a));
}

void row_grain(uint8_t *p, const uint8_t *g, int n, int weight) {
  for (int i = PKV_FAST(grain_avx2(p, g, n, weight)); i < n; i++)
    for (int k = 0; k < 3; k++) {
      const int d = p[i * 4 + k], s = g[i], o = d < 128 ? div255(2 * d * s) : 255 - div255(2 * (255 - d) * (255 - s));
      p[i * 4 + k] = uint8_t((d * (256 - weight) + o * weight + 128) >> 8);
    }
}

void row_stretch(uint16_t *out, const uint8_t *s, const int32_t *at, const uint32_t *w, int n) {
  for (int i = PKV_FAST(stretch_avx2(out, s, at, w, n)); i < n; i++) {
    const uint8_t *p = s + ptrdiff_t(at[i]) * 4;
    for (int c = 0; c < 4; c++) out[i * 4 + c] = uint16_t(p[c] * (w[i] & 0xffff) + p[c + 4] * (w[i] >> 16));
  }
}

void row_mix(uint8_t *d, const uint16_t *t, const uint16_t *e, int f, int n) {
  for (int i = PKV_FAST(mix_avx2(d, t, e, f, n)) * 4; i < n * 4; i++) d[i] = uint8_t((t[i] * (256 - f) + e[i] * f + 32768) >> 16);
}

void box_row(const uint8_t *s, uint8_t *d, int n, int r) {
#if defined(PKV_AVX2)
  if (simd) return box_row_avx2(s, d, n, r);
#endif
  box_line(s, d, n, 4, r);
}

void box_block(const uint8_t *s, uint8_t *d, int n, int r) {
#if defined(PKV_AVX2)
  if (simd) return box_block_avx2(s, d, n, r);
#endif
  for (int i = 0; i < 16; i++) box_line(s + i * 4, d + i * 4, n, 64, r);
}

void rows_nv12(const uint8_t *a, const uint8_t *b, uint8_t *y0, uint8_t *y1, uint8_t *uv, int n) {
  auto luma_of = [](const uint8_t *p) { return uint8_t((p[0] * yb + p[1] * yg + p[2] * yr + y_round) >> 15); };
  for (int i = PKV_FAST(nv12_avx2(a, b, y0, y1, uv, n)); i + 1 < n; i += 2) {
    const uint8_t *p = a + i * 4, *q = b + i * 4;
    y0[i] = luma_of(p), y0[i + 1] = luma_of(p + 4), y1[i] = luma_of(q), y1[i + 1] = luma_of(q + 4);
    const int B = p[0] + p[4] + q[0] + q[4], G = p[1] + p[5] + q[1] + q[5], R = p[2] + p[6] + q[2] + q[6];
    uv[i] = uint8_t((B * ub + G * ug + R * ur + uv_round) >> 17);
    uv[i + 1] = uint8_t((B * vb + G * vg + R * vr + uv_round) >> 17);
  }
}

} // namespace pkv
