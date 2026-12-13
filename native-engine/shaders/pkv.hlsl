// Direct3D 11 drawing. Every pass matches its CPU version in src/compositor.cpp and
// src/raster.cpp; colours are premultiplied. tools/compile_shaders.cpp builds this.

cbuffer Constants : register(b0) {
  float4 area;   // target pixels covered: x0, y0, x1, y1
  float4 target; // target size
  float4 inv;    // inverse of the clip transform: ia, ib, ic, id
  float4 place;  // clip origin on the target, fitted width and height
  float4 crop;   // x0, x1, y0, y1 from the clip centre
  float4 look;   // scale, opacity, toned, mixed
  float4 mask;   // kind, size, feather, pixelated
  float4 m[3];   // a colour matrix, offset in w
  float4 a, b;   // meaning depends on the pass
};
Texture2D tex0 : register(t0);
Texture2D lut : register(t1);
Texture2DArray planes[3] : register(t2);
SamplerState edge : register(s0);   // linear, repeats the border
SamplerState nothing : register(s1); // linear, transparent outside

float4 vs_area(uint id : SV_VertexID) : SV_Position {
  float2 p = float2(id & 1 ? area.z : area.x, id & 2 ? area.w : area.y);
  return float4(p.x / target.x * 2 - 1, 1 - p.y / target.y * 2, 0, 1);
}

float4 tone(float4 c) {
  if (look.z == 0 || c.a <= 0) return c;
  int3 i = int3(saturate(c.rgb / c.a) * 255 + 0.5);
  float3 v = float3(lut.Load(int3(i.r, 0, 0)).r, lut.Load(int3(i.g, 0, 0)).g, lut.Load(int3(i.b, 0, 0)).b);
  if (look.w != 0) v = saturate(float3(dot(m[0].rgb, v), dot(m[1].rgb, v), dot(m[2].rgb, v)));
  return float4(v * c.a, c.a);
}

// Share of a normal distribution below x.
float below(float x) {
  float t = 1 / (1 + 0.2316419 * abs(x));
  float tail = 0.39894228 * exp(-x * x / 2) * t * (0.31938153 + t * (-0.356563782 + t * (1.781477937 + t * (-1.821255978 + t * 1.330274429))));
  return x > 0 ? 1 - tail : tail;
}

float mask_distance(float2 p, float2 size) {
  if (mask.x == 1) return (mask.y - 0.5) * size.y - p.y; // split
  float2 r = max(1e-3, size / 2 * mask.y);
  if (mask.x == 2) { // ellipse
    float k = length(p / r), g = length(p / (r * r));
    return g < 1e-9 ? min(r.x, r.y) : k * (1 - k) / g;
  }
  float corner = min(size.y * 0.03, min(r.x, r.y));
  float2 q = abs(p) - r + corner;
  return corner - length(max(q, 0)) - min(max(q.x, q.y), 0);
}

// A clip's picture, with crop, mask, tone and opacity.
float4 ps_picture(float4 at : SV_Position) : SV_Target {
  float2 d = at.xy - place.xy, size = place.zw;
  float2 l = float2(inv.x * d.x + inv.z * d.y, inv.y * d.x + inv.w * d.y);
  float cover = saturate(min(min(l.x - crop.x, crop.y - l.x), min(l.y - crop.z, crop.w - l.y)) * look.x + 0.5);
  if (mask.x != 0) {
    float s = mask_distance(l, size);
    cover *= mask.z > 0.5 ? below(s / mask.z) : saturate(s * look.x + 0.5);
  }
  float2 uv = l / size + 0.5;
  if (mask.w != 0) {
    float2 cells;
    tex0.GetDimensions(cells.x, cells.y);
    uv = (clamp(floor(uv * cells), 0, cells - 1) + 0.5) / cells;
  }
  return tone(tex0.SampleLevel(edge, uv, 0) * cover) * look.y;
}

// Averages the picture into the cells of the pixelate effect.
float4 ps_cells(float4 at : SV_Position) : SV_Target {
  float2 size;
  tex0.GetDimensions(size.x, size.y);
  int2 cell = int2(at.xy), from = int2(cell * size / target.xy), to = max(from + 1, int2((cell + 1) * size / target.xy));
  float4 sum = 0;
  for (int y = from.y; y < to.y; y++)
    for (int x = from.x; x < to.x; x++) sum += tex0.Load(int3(min(int2(x, y), int2(size) - 1), 0));
  return sum / ((to.x - from.x) * (to.y - from.y));
}

// YUV 4:2:0 with left-sited chroma to RGB. a: visible size, offset of the visible part.
// b: quarter turns, planes.
float4 ps_yuv(float4 at : SV_Position) : SV_Target {
  float2 p = at.xy;
  if (b.x == 1) p = float2(p.y, a.y - p.x);
  else if (b.x == 2) p = a.xy - p;
  else if (b.x == 3) p = float2(a.x - p.y, p.x);
  float3 size;
  planes[1].GetDimensions(size.x, size.y, size.z);
  float y = planes[0].Load(int4(int2(p + a.zw), 0, 0)).r;
  float2 c = clamp(float2(p.x / 2 + 0.25, p.y / 2), 0.5, max(0.5, ceil(a.xy / 2) - 0.5)) + a.zw / 2;
  float3 uv = float3(c / size.xy, 0);
  float2 chroma = b.y == 2 ? planes[1].SampleLevel(edge, uv, 0).rg
                           : float2(planes[1].SampleLevel(edge, uv, 0).r, planes[2].SampleLevel(edge, uv, 0).r);
  float3 v = float3(y, chroma);
  return float4(saturate(float3(dot(m[0].rgb, v) + m[0].w, dot(m[1].rgb, v) + m[1].w, dot(m[2].rgb, v) + m[2].w)), 1);
}

float cubic(float x) {
  x = abs(x);
  if (x < 1) return (1.4 * x - 2.4) * x * x + 1;
  return x < 2 ? ((-0.6 * x + 3) * x - 4.8) * x + 2.4 : 0;
}
// One direction of a bicubic resize. a: direction, source size in that direction, source / target.
float4 ps_resize(float4 at : SV_Position) : SV_Target {
  float ratio = a.w, wide = max(ratio, 1), centre = (a.x != 0 ? at.x : at.y) * ratio;
  int from = int(floor(centre - 2 * wide)), to = int(ceil(centre + 2 * wide));
  float4 sum = 0;
  float total = 0;
  for (int i = from; i < to; i++) {
    float w = cubic((i + 0.5 - centre) / wide);
    int k = clamp(i, 0, int(a.z) - 1);
    sum += w * tex0.Load(int3(a.x != 0 ? int2(k, at.y) : int2(at.x, k), 0));
    total += w;
  }
  sum /= total;
  return float4(min(saturate(sum.rgb), saturate(sum.a)), saturate(sum.a));
}

// Averages a.x by a.x pixels.
float4 ps_shrink(float4 at : SV_Position) : SV_Target {
  float2 size;
  tex0.GetDimensions(size.x, size.y);
  float2 corner = floor(at.xy) * a.x;
  float4 sum = 0;
  for (int y = 1; y < a.x; y += 2)
    for (int x = 1; x < a.x; x += 2) sum += tex0.SampleLevel(nothing, (corner + float2(x, y)) / size, 0);
  return sum * 4 / (a.x * a.x);
}
// One direction of a Gaussian blur. a: direction, sigma.
float4 ps_gauss(float4 at : SV_Position) : SV_Target {
  float2 size;
  tex0.GetDimensions(size.x, size.y);
  float k = -0.5 / (a.z * a.z), total = 1;
  float4 sum = tex0.SampleLevel(nothing, at.xy / size, 0);
  int radius = int(ceil(a.z * 3));
  for (int i = 1; i <= radius; i += 2) { // pairs share one filtered sample
    float u = exp(k * i * i), v = exp(k * (i + 1) * (i + 1)), w = u + v;
    float2 off = a.xy * (i + v / w);
    sum += w * (tex0.SampleLevel(nothing, (at.xy + off) / size, 0) + tex0.SampleLevel(nothing, (at.xy - off) / size, 0));
    total += 2 * w;
  }
  return sum / total;
}

// Draws a layer. a: its position of the target's origin, its pixels per target pixel,
// and whether only the bright parts count (glow).
float4 ps_layer(float4 at : SV_Position) : SV_Target {
  float2 size;
  tex0.GetDimensions(size.x, size.y);
  float4 c = tex0.SampleLevel(edge, (at.xy + a.xy) * a.z / size, 0);
  if (a.w != 0) c.rgb = clamp(c.rgb * 1.35 - c.a * 0.25, 0, c.a);
  return tone(c) * look.y;
}

// An adjustment layer without blur: the graded canvas mixed with the canvas.
float4 ps_grade(float4 at : SV_Position) : SV_Target {
  float4 c = tex0.Load(int3(at.xy, 0));
  return lerp(c, tone(c), look.y);
}

float4 ps_colour(float4 at : SV_Position) : SV_Target { return a; }

// a: strength
float4 ps_vignette(float4 at : SV_Position) : SV_Target {
  float r0 = min(target.x, target.y) * 0.35, r1 = length(target.xy) / 2;
  return float4((1 - a.x * saturate((length(at.xy - target.xy / 2) - r0) / (r1 - r0))).xxx, 1);
}

// a: offset into the noise, share of 256
float4 ps_grain(float4 at : SV_Position) : SV_Target {
  float4 c = tex0.Load(int3(at.xy, 0));
  float s = lut.Load(int3((uint2(at.xy) + uint2(a.xy)) & 255, 0)).r;
  float3 o = c.rgb < 0.5 ? 2 * c.rgb * s : 1 - 2 * (1 - c.rgb) * (1 - s);
  return float4(lerp(c.rgb, o, a.z / 256), 1);
}

// Red from the right, blue from the left. a: shift
float4 ps_split(float4 at : SV_Position) : SV_Target {
  int2 p = int2(at.xy);
  return float4(tex0.Load(int3(min(p.x + int(a.x), int(target.x) - 1), p.y, 0)).r, tex0.Load(int3(p, 0)).g, tex0.Load(int3(max(p.x - int(a.x), 0), p.y, 0)).b, 1);
}

// a: weight of one neighbour, distance
float4 ps_sharpen(float4 at : SV_Position) : SV_Target {
  int2 p = int2(at.xy), last = int2(target.xy) - 1;
  int n = int(a.y);
  float3 c = tex0.Load(int3(p, 0)).rgb;
  float3 around = tex0.Load(int3(max(p.x - n, 0), p.y, 0)).rgb + tex0.Load(int3(min(p.x + n, last.x), p.y, 0)).rgb +
                  tex0.Load(int3(p.x, max(p.y - n, 0), 0)).rgb + tex0.Load(int3(p.x, min(p.y + n, last.y), 0)).rgb;
  return float4(saturate(c + (c * 4 - around) * a.x), 1);
}

// One soft round light. a: centre, radius. b: colour
float4 ps_light(float4 at : SV_Position) : SV_Target {
  float2 d = at.xy - a.xy;
  float f = saturate(1 - dot(d, d) / (a.z * a.z));
  return float4(b.rgb * f * f * f, 0);
}

// a: strength, centre, radius
float4 ps_leak(float4 at : SV_Position) : SV_Target {
  float t = length(float2(at.x - a.y, at.y)) / a.z;
  if (t >= 1) return 0;
  float u = frac(t * 2), mid = a.x * 0.45;
  float alpha = t < 0.5 ? lerp(a.x, mid, u) : mid * (1 - u);
  float3 c = t < 0.5 ? float3(255, 170 - 90 * u, 70 - 30 * u) : float3(255, 80 - 20 * u, 40 - 10 * u);
  return float4(c / 255 * alpha, 0);
}

// The canvas kept before a transition, outside its shape. a: kind, progress
float4 ps_reveal(float4 at : SV_Position) : SV_Target {
  float inside;
  if (a.x == 0) inside = target.x * a.y - at.x;
  else if (a.x == 1) inside = length(target.xy) / 2 * a.y - length(at.xy - target.xy / 2);
  else inside = target.y / 8 * a.y - fmod(at.y, target.y / 8);
  return float4(tex0.Load(int3(at.xy, 0)).rgb, 1) * (1 - saturate(inside + 0.5));
}

// BT.709 limited-range NV12. The target may be larger than the canvas.
float3 canvas(int2 p) {
  float2 size;
  tex0.GetDimensions(size.x, size.y);
  return tex0.Load(int3(min(p, int2(size) - 1), 0)).rgb;
}
float ps_luma(float4 at : SV_Position) : SV_Target {
  return (16 + 219 * dot(canvas(at.xy), float3(0.2126, 0.7152, 0.0722))) / 255;
}
float2 ps_chroma(float4 at : SV_Position) : SV_Target {
  int2 p = int2(at.xy) * 2;
  float3 c = (canvas(p) + canvas(p + int2(1, 0)) + canvas(p + int2(0, 1)) + canvas(p + int2(1, 1))) / 4;
  float y = dot(c, float3(0.2126, 0.7152, 0.0722));
  return (128 + 224 * float2((c.b - y) / 1.8556, (c.r - y) / 1.5748)) / 255;
}
