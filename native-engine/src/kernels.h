// Row operations on premultiplied BGRA pixels. Each has a portable version and, on
// x86, an AVX2 version picked at run time. Both give exactly the same bytes.
#pragma once
#include <cstdint>

namespace pkv {

inline int div255(int v) { return (v + 128 + ((v + 128) >> 8)) >> 8; }

/// Whether the AVX2 versions are in use; tests and PKV_NO_SIMD turn them off.
extern bool simd;

/// A tone curve per channel (BGR order), then an optional RGB matrix in 1/4096.
struct Tone {
  uint8_t lut[3][256];
  int matrix[9];
  bool mix = false;
};

/// d = s * opacity over d, opacity 0 to 255.
void row_over(uint8_t *d, const uint8_t *s, int n, int opacity);
void row_screen(uint8_t *d, const uint8_t *s, int n, int opacity);
void row_tone(uint8_t *p, int n, const Tone &t);
/// Multiplies the colour of each pixel by one byte of v.
void row_multiply(uint8_t *p, const uint8_t *v, int n);
/// Blends the colour towards value by a/255.
void row_cover(uint8_t *p, int n, int value, int a);
/// Soft overlay blend with one grey byte of g per pixel.
void row_grain(uint8_t *p, const uint8_t *g, int n, int weight); // weight: 0 to 256
/// out[i] = s[at[i]] * w0 + s[at[i] + 1] * w1 per channel; weight holds w0 | w1 << 16, sum 256.
void row_stretch(uint16_t *out, const uint8_t *s, const int32_t *at, const uint32_t *weight, int n);
/// Mixes two stretched rows, f/256 of the second, down to bytes.
void row_mix(uint8_t *d, const uint16_t *top, const uint16_t *bottom, int f, int n);
/// One box blur pass of radius r over n pixels; outside counts as transparent.
void box_row(const uint8_t *s, uint8_t *d, int n, int r);
/// The same down a block 16 pixels wide and n rows high.
void box_block(const uint8_t *s, uint8_t *d, int n, int r);
/// Two rows of BGRA to BT.709 limited-range NV12. n is even.
void rows_nv12(const uint8_t *a, const uint8_t *b, uint8_t *ya, uint8_t *yb, uint8_t *uv, int n);

} // namespace pkv
