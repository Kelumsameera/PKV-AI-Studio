// Draws timeline frames with Direct3D 11. Frames stay on the GPU from the hardware
// decoder to Quick Sync; other encoders get NV12 in memory.
#include "com.h"
#include "drawer.h"
#include "scene.h"
#include "shaders.h"
#include <array>
#include <chrono>
#include <cmath>
#include <cstring>
#include <initializer_list>
#include <thread>
#include <d3d11_4.h>
extern "C" {
#include <libavutil/hwcontext_d3d11va.h>
}

namespace pkv {
namespace {

constexpr DXGI_FORMAT bgra = DXGI_FORMAT_B8G8R8A8_UNORM, fine = DXGI_FORMAT_R16G16B16A16_UNORM;

/// Matches the constant buffer in shaders/pkv.hlsl.
struct Constants {
  float area[4], target[4], inv[4], place[4], crop[4], look[4], mask[4], m[3][4], a[4], b[4];
};

struct Texture {
  Com<ID3D11Texture2D> tex;
  Com<ID3D11ShaderResourceView> srv;
  Com<ID3D11RenderTargetView> rtv;
  int w = 0, h = 0;
  DXGI_FORMAT format = DXGI_FORMAT_UNKNOWN;
  int idle = 0; // frames since it was last in use
};
using Tex = std::shared_ptr<Texture>;

struct Staged {
  Com<ID3D11Texture2D> nv12;
};

enum class Blend { None, Over, Screen, Add, Multiply, Count };

class GpuDrawer final : public Scene, public Drawer {
public:
  explicit GpuDrawer(const Job &job) : Scene(job) {
    const D3D_FEATURE_LEVEL level = D3D_FEATURE_LEVEL_11_0;
    must(D3D11CreateDevice(nullptr, D3D_DRIVER_TYPE_HARDWARE, nullptr, D3D11_CREATE_DEVICE_BGRA_SUPPORT | D3D11_CREATE_DEVICE_VIDEO_SUPPORT, &level, 1,
                           D3D11_SDK_VERSION, dev_.out(), nullptr, ctx_.out()),
         "Direct3D 11");
    // The decoder, this class and the encoder share the device from different threads.
    Com<ID3D11Multithread> threads;
    must(ctx_->QueryInterface(__uuidof(ID3D11Multithread), reinterpret_cast<void **>(threads.out())), "Direct3D 11 threads");
    threads->SetMultithreadProtected(TRUE);

    must(dev_->CreateVertexShader(vs_area, sizeof vs_area, nullptr, vs_.out()), "vertex shader");
#define PKV_SHADER(name) must(dev_->CreatePixelShader(ps_##name, sizeof ps_##name, nullptr, name##_.out()), "pixel shader")
    PKV_SHADER(picture), PKV_SHADER(cells), PKV_SHADER(yuv), PKV_SHADER(resize), PKV_SHADER(shrink), PKV_SHADER(gauss), PKV_SHADER(layer), PKV_SHADER(grade);
    PKV_SHADER(colour), PKV_SHADER(vignette), PKV_SHADER(grain), PKV_SHADER(leak), PKV_SHADER(reveal), PKV_SHADER(luma), PKV_SHADER(chroma);
    PKV_SHADER(split), PKV_SHADER(sharpen), PKV_SHADER(light);
#undef PKV_SHADER

    const D3D11_BUFFER_DESC buffer{sizeof(Constants), D3D11_USAGE_DYNAMIC, D3D11_BIND_CONSTANT_BUFFER, D3D11_CPU_ACCESS_WRITE, 0, 0};
    must(dev_->CreateBuffer(&buffer, nullptr, constants_.out()), "constant buffer");
    D3D11_SAMPLER_DESC sampler{};
    sampler.Filter = D3D11_FILTER_MIN_MAG_MIP_LINEAR;
    sampler.AddressU = sampler.AddressV = sampler.AddressW = D3D11_TEXTURE_ADDRESS_CLAMP;
    sampler.ComparisonFunc = D3D11_COMPARISON_NEVER;
    sampler.MaxLOD = D3D11_FLOAT32_MAX;
    must(dev_->CreateSamplerState(&sampler, edge_.out()), "sampler");
    sampler.AddressU = sampler.AddressV = sampler.AddressW = D3D11_TEXTURE_ADDRESS_BORDER;
    must(dev_->CreateSamplerState(&sampler, nothing_.out()), "sampler");
    auto blend = [&](Blend kind, D3D11_BLEND source, D3D11_BLEND dest) {
      D3D11_BLEND_DESC d{};
      auto &t = d.RenderTarget[0];
      t.BlendEnable = kind != Blend::None;
      t.SrcBlend = source, t.DestBlend = dest, t.BlendOp = D3D11_BLEND_OP_ADD;
      // Over an opaque canvas this keeps the canvas opaque.
      t.SrcBlendAlpha = D3D11_BLEND_ONE, t.DestBlendAlpha = D3D11_BLEND_INV_SRC_ALPHA, t.BlendOpAlpha = D3D11_BLEND_OP_ADD;
      t.RenderTargetWriteMask = D3D11_COLOR_WRITE_ENABLE_ALL;
      must(dev_->CreateBlendState(&d, blends_[size_t(kind)].out()), "blend state");
    };
    blend(Blend::None, D3D11_BLEND_ONE, D3D11_BLEND_ZERO);
    blend(Blend::Over, D3D11_BLEND_ONE, D3D11_BLEND_INV_SRC_ALPHA);
    blend(Blend::Screen, D3D11_BLEND_ONE, D3D11_BLEND_INV_SRC_COLOR);
    blend(Blend::Add, D3D11_BLEND_ONE, D3D11_BLEND_ONE);
    blend(Blend::Multiply, D3D11_BLEND_ZERO, D3D11_BLEND_SRC_COLOR);
    D3D11_RASTERIZER_DESC raster{};
    raster.FillMode = D3D11_FILL_SOLID;
    raster.CullMode = D3D11_CULL_NONE;
    raster.DepthClipEnable = TRUE;
    must(dev_->CreateRasterizerState(&raster, raster_.out()), "rasterizer state");
    lut_ = upload_texture(256, 1, DXGI_FORMAT_R8G8B8A8_UNORM);

    hw_.reset(need(av_hwdevice_ctx_alloc(AV_HWDEVICE_TYPE_D3D11VA)));
    auto *d3d = static_cast<AVD3D11VADeviceContext *>(reinterpret_cast<AVHWDeviceContext *>(hw_->data)->hwctx);
    d3d->device = dev_.get();
    dev_->AddRef(); // FFmpeg releases it
    check(av_hwdevice_ctx_init(hw_.get()), "cannot share the Direct3D device");
  }

  AVBufferRef *device() override { return hw_.get(); }
  void deliver_to(AVBufferRef *pool) override {
    nv12_ = true;
    pool_.reset(pool ? need(av_buffer_ref(pool)) : nullptr);
  }

  void render(int64_t now, Picture &out) override {
    draw(now);
    if (!nv12_) read_canvas(out.image);
    else if (pool_) to_surface(out);
    else to_staging(out);
    ctx_->Flush();
    // A removed device ignores drawing calls silently, so ask.
    must(dev_->GetDeviceRemovedReason(), "the graphics processor");
    std::erase_if(textures_, [](const Tex &t) {
      if (t.use_count() > 1) t->idle = 0;
      return ++t->idle > 60;
    });
  }

  void read(Picture &p, const std::function<void(const AVFrame &)> &use) override {
    auto *tex = static_cast<Staged *>(p.staged.get())->nv12.get();
    D3D11_MAPPED_SUBRESOURCE map;
    for (;;) {
      // A blocking Map would hold the device lock and stop the drawing thread.
      const HRESULT hr = ctx_->Map(tex, 0, D3D11_MAP_READ, D3D11_MAP_FLAG_DO_NOT_WAIT, &map);
      if (hr != DXGI_ERROR_WAS_STILL_DRAWING) {
        must(hr, "reading from the GPU");
        break;
      }
      std::this_thread::sleep_for(std::chrono::microseconds(500));
    }
    struct Unmap {
      ID3D11DeviceContext *ctx;
      ID3D11Texture2D *tex;
      ~Unmap() { ctx->Unmap(tex, 0); }
    } unmap{ctx_.get(), tex};
    FramePtr f(need(av_frame_alloc()));
    f->format = AV_PIX_FMT_NV12;
    f->width = w_;
    f->height = h_;
    f->data[0] = static_cast<uint8_t *>(map.pData);
    f->data[1] = f->data[0] + size_t(map.RowPitch) * size_t(h_);
    f->linesize[0] = f->linesize[1] = int(map.RowPitch);
    use(*f);
  }

private:
  /// What the GPU keeps for one clip's media.
  struct Media {
    uint64_t shown = 0;
    Tex planes[3], uploaded, rgb, fitted;
    const Texture *now = nullptr; // one of the above
  };
  struct Title {
    Tex picture;
    Rect area;
  };

  // --- resources

  Tex create(int w, int h, DXGI_FORMAT format, D3D11_USAGE usage, UINT bind) {
    auto t = std::make_shared<Texture>();
    t->w = w, t->h = h, t->format = format;
    const D3D11_TEXTURE2D_DESC d{UINT(w), UINT(h), 1, 1, format, {1, 0}, usage, bind, usage == D3D11_USAGE_DYNAMIC ? UINT(D3D11_CPU_ACCESS_WRITE) : 0u, 0};
    must(dev_->CreateTexture2D(&d, nullptr, t->tex.out()), "GPU memory");
    must(dev_->CreateShaderResourceView(t->tex.get(), nullptr, t->srv.out()), "GPU texture");
    if (bind & D3D11_BIND_RENDER_TARGET) must(dev_->CreateRenderTargetView(t->tex.get(), nullptr, t->rtv.out()), "GPU target");
    return t;
  }
  Tex upload_texture(int w, int h, DXGI_FORMAT format) { return create(w, h, format, D3D11_USAGE_DYNAMIC, D3D11_BIND_SHADER_RESOURCE); }
  /// A drawing target with undefined contents, reused once nobody holds it.
  Tex target(int w, int h, DXGI_FORMAT format) {
    for (auto &t : textures_)
      if (t.use_count() == 1 && t->w == w && t->h == h && t->format == format) return t;
    return textures_.emplace_back(create(w, h, format, D3D11_USAGE_DEFAULT, D3D11_BIND_SHADER_RESOURCE | D3D11_BIND_RENDER_TARGET));
  }
  void upload(const Texture &t, const uint8_t *from, ptrdiff_t stride, size_t row, int rows) {
    D3D11_MAPPED_SUBRESOURCE map;
    must(ctx_->Map(t.tex.get(), 0, D3D11_MAP_WRITE_DISCARD, 0, &map), "sending to the GPU");
    for (int y = 0; y < rows; y++) std::memcpy(static_cast<uint8_t *>(map.pData) + size_t(y) * map.RowPitch, from + y * stride, row);
    ctx_->Unmap(t.tex.get(), 0);
  }
  Com<ID3D11ShaderResourceView> plane_view(ID3D11Texture2D *tex, DXGI_FORMAT format, UINT slice) {
    D3D11_SHADER_RESOURCE_VIEW_DESC d{};
    d.Format = format;
    d.ViewDimension = D3D11_SRV_DIMENSION_TEXTURE2DARRAY;
    d.Texture2DArray = {0, 1, slice, 1};
    Com<ID3D11ShaderResourceView> v;
    must(dev_->CreateShaderResourceView(tex, &d, v.out()), "video texture");
    return v;
  }

  // --- drawing

  Constants fresh(int w, int h) const {
    Constants c{};
    c.target[0] = float(w), c.target[1] = float(h);
    c.area[2] = float(w), c.area[3] = float(h);
    c.look[0] = c.look[1] = 1;
    return c;
  }
  static void set_area(Constants &c, Rect r) { c.area[0] = float(r.x0), c.area[1] = float(r.y0), c.area[2] = float(r.x1), c.area[3] = float(r.y1); }

  /// Slot 0 is the picture, 1 a lookup table, 2 to 4 video planes.
  void pass(const Com<ID3D11PixelShader> &shader, Blend blend, ID3D11RenderTargetView *to, const Constants &c, std::initializer_list<ID3D11ShaderResourceView *> views) {
    D3D11_MAPPED_SUBRESOURCE map;
    must(ctx_->Map(constants_.get(), 0, D3D11_MAP_WRITE_DISCARD, 0, &map), "sending to the GPU");
    std::memcpy(map.pData, &c, sizeof c);
    ctx_->Unmap(constants_.get(), 0);
    ID3D11Buffer *buffers[] = {constants_.get()};
    ID3D11SamplerState *samplers[] = {edge_.get(), nothing_.get()};
    const D3D11_VIEWPORT view{0, 0, c.target[0], c.target[1], 0, 1};
    ctx_->IASetPrimitiveTopology(D3D11_PRIMITIVE_TOPOLOGY_TRIANGLESTRIP);
    ctx_->VSSetShader(vs_.get(), nullptr, 0);
    ctx_->VSSetConstantBuffers(0, 1, buffers);
    ctx_->PSSetShader(shader.get(), nullptr, 0);
    ctx_->PSSetConstantBuffers(0, 1, buffers);
    ctx_->PSSetSamplers(0, 2, samplers);
    if (views.size()) ctx_->PSSetShaderResources(0, UINT(views.size()), views.begin());
    ctx_->RSSetState(raster_.get());
    ctx_->RSSetViewports(1, &view);
    ctx_->OMSetBlendState(blends_[size_t(blend)].get(), nullptr, 0xffffffff);
    ctx_->OMSetRenderTargets(1, &to, nullptr);
    ctx_->Draw(4, 0);
    // A texture cannot be read while it is still bound as a target, or the reverse.
    ID3D11ShaderResourceView *none[5] = {};
    ctx_->PSSetShaderResources(0, 5, none);
    ID3D11RenderTargetView *off = nullptr;
    ctx_->OMSetRenderTargets(1, &off, nullptr);
  }
  void clear(const Texture &t, float alpha = 0) {
    const float c[4] = {0, 0, 0, alpha};
    ctx_->ClearRenderTargetView(t.rtv.get(), c);
  }
  void set_tone(Constants &c, const Tone &t) {
    std::array<uint8_t, 1024> px;
    for (size_t i = 0; i < 256; i++) px[i * 4] = t.lut[2][i], px[i * 4 + 1] = t.lut[1][i], px[i * 4 + 2] = t.lut[0][i], px[i * 4 + 3] = 255;
    upload(*lut_, px.data(), 1024, 1024, 1);
    c.look[2] = 1, c.look[3] = t.mix;
    for (int i = 0; i < 9; i++) c.m[i / 3][i % 3] = float(t.matrix[i]) / 4096;
  }

  /// Gaussian blur, at reduced size when it is wide. shrunk is the reduction.
  Tex blurred(Tex from, double sigma, int &shrunk) {
    int f = 1;
    while (f < 64 && sigma / (f * 2) >= 3) f *= 2;
    shrunk = f;
    const int w = (from->w + f - 1) / f, h = (from->h + f - 1) / f;
    Constants c = fresh(w, h);
    if (f > 1) {
      Tex small = target(w, h, fine);
      c.a[0] = float(f);
      pass(shrink_, Blend::None, small->rtv.get(), c, {from->srv.get()});
      from = small;
    }
    for (int axis = 0; axis < 2; axis++) {
      Tex to = target(w, h, fine);
      c.a[0] = axis == 0, c.a[1] = axis == 1, c.a[2] = float(sigma / f);
      pass(gauss_, Blend::None, to->rtv.get(), c, {from->srv.get()});
      from = to;
    }
    return from;
  }
  /// Draws a layer whose origin is pad pixels outside the canvas.
  void put(const Texture &t, int pad, int shrunk, double opacity, Blend blend, bool glow = false) {
    Constants c = fresh(w_, h_);
    c.a[0] = c.a[1] = float(pad), c.a[2] = 1.0f / float(shrunk), c.a[3] = glow;
    c.look[1] = float(opacity);
    pass(layer_, blend, canvas_->rtv.get(), c, {t.srv.get()});
  }

  // --- media

  /// The clip's frame at its fitted size, as VideoSource::at gives the CPU.
  const Texture &media(const Layer &l) {
    VideoSource &src = source(l.clip);
    Media &m = media_[&l.clip];
    const int64_t us = l.clip.source_time(l.local);
    AVFrame &f = src.frame_at(us);
    if (!planar(src, f)) {
      // Stills, alpha, HDR and unusual formats are converted by the CPU when they change.
      const Image &img = src.at(us, w_, h_, l.scale);
      const bool fits = m.uploaded && m.uploaded->w == img.w && m.uploaded->h == img.h;
      if (!fits) m.uploaded = upload_texture(img.w, img.h, bgra);
      if (!fits || m.shown != src.shown()) upload(*m.uploaded, img.row(0), ptrdiff_t(img.w) * 4, size_t(img.w) * 4, img.h);
      m.shown = src.shown();
      return *(m.now = m.uploaded.get());
    }
    int w, h;
    src.fitted(w_, h_, l.scale, w, h);
    const bool turned = src.quarter() % 2;
    if (turned) std::swap(w, h);
    const int full_w = turned ? f.height : f.width, full_h = turned ? f.width : f.height;
    if (m.shown == src.shown() && m.now && m.now->w == w && m.now->h == h) return *m.now;
    if (m.shown != src.shown() || !m.rgb) to_rgb(m, src, f, full_w, full_h);
    m.shown = src.shown();
    m.now = m.rgb.get();
    if (w != full_w || h != full_h) {
      Tex across = target(w, full_h, fine);
      m.fitted.reset();
      m.fitted = target(w, h, bgra);
      Constants c = fresh(w, full_h);
      c.a[0] = 1, c.a[2] = float(full_w), c.a[3] = float(double(full_w) / w);
      pass(resize_, Blend::None, across->rtv.get(), c, {m.rgb->srv.get()});
      c = fresh(w, h);
      c.a[1] = 1, c.a[2] = float(full_h), c.a[3] = float(double(full_h) / h);
      pass(resize_, Blend::None, m.fitted->rtv.get(), c, {across->srv.get()});
      m.now = m.fitted.get();
    }
    return *m.now;
  }

  /// Whether the shaders can read this frame directly: 8-bit 4:2:0 in standard range.
  static bool planar(const VideoSource &src, const AVFrame &f) {
    if (src.still() || f.color_trc == AVCOL_TRC_SMPTE2084 || f.color_trc == AVCOL_TRC_ARIB_STD_B67 || f.color_primaries == AVCOL_PRI_BT2020) return false;
    const auto cs = f.colorspace;
    if (cs != AVCOL_SPC_UNSPECIFIED && cs != AVCOL_SPC_BT709 && cs != AVCOL_SPC_BT470BG && cs != AVCOL_SPC_SMPTE170M) return false;
    if (f.format == AV_PIX_FMT_D3D11) return reinterpret_cast<AVHWFramesContext *>(f.hw_frames_ctx->data)->sw_format == AV_PIX_FMT_NV12;
    return f.format == AV_PIX_FMT_YUV420P || f.format == AV_PIX_FMT_YUVJ420P || f.format == AV_PIX_FMT_NV12;
  }

  void to_rgb(Media &m, const VideoSource &src, const AVFrame &f, int w, int h) {
    Com<ID3D11ShaderResourceView> views[3];
    const bool surface = f.format == AV_PIX_FMT_D3D11, two = surface || f.format == AV_PIX_FMT_NV12;
    Constants c = fresh(w, h);
    if (surface) {
      auto *tex = reinterpret_cast<ID3D11Texture2D *>(f.data[0]);
      const UINT slice = UINT(reinterpret_cast<intptr_t>(f.data[1]));
      views[0] = plane_view(tex, DXGI_FORMAT_R8_UNORM, slice);
      views[1] = plane_view(tex, DXGI_FORMAT_R8G8_UNORM, slice);
      c.a[2] = float(f.crop_left), c.a[3] = float(f.crop_top);
    } else {
      for (int i = 0; i < (two ? 2 : 3); i++) {
        const int pw = i ? (f.width + 1) / 2 : f.width, ph = i ? (f.height + 1) / 2 : f.height;
        const DXGI_FORMAT format = two && i ? DXGI_FORMAT_R8G8_UNORM : DXGI_FORMAT_R8_UNORM;
        Tex &t = m.planes[i];
        if (!t || t->w != pw || t->h != ph || t->format != format) t = upload_texture(pw, ph, format);
        upload(*t, f.data[i], f.linesize[i], size_t(pw) * (two && i ? 2 : 1), ph);
        views[i] = plane_view(t->tex.get(), format, 0);
      }
    }
    // Pictures without a tag follow the same rule as VideoSource::convert.
    const bool hd = f.colorspace == AVCOL_SPC_BT709 || (f.colorspace == AVCOL_SPC_UNSPECIFIED && f.height >= 720);
    const bool full = f.color_range == AVCOL_RANGE_JPEG || f.format == AV_PIX_FMT_YUVJ420P;
    const double kr = hd ? 0.2126 : 0.299, kb = hd ? 0.0722 : 0.114, kg = 1 - kr - kb;
    const double ys = full ? 1 : 255.0 / 219, cs = full ? 1 : 255.0 / 224, y0 = full ? 0 : 16 / 255.0, c0 = 128 / 255.0;
    const double rows[3][3] = {{ys, 0, 2 * (1 - kr) * cs}, {ys, -2 * (1 - kb) * kb / kg * cs, -2 * (1 - kr) * kr / kg * cs}, {ys, 2 * (1 - kb) * cs, 0}};
    for (int i = 0; i < 3; i++) {
      for (int k = 0; k < 3; k++) c.m[i][k] = float(rows[i][k]);
      c.m[i][3] = float(-(rows[i][0] * y0 + (rows[i][1] + rows[i][2]) * c0));
    }
    c.a[0] = float(f.width), c.a[1] = float(f.height);
    c.b[0] = float(src.quarter()), c.b[1] = two ? 2 : 3;
    m.rgb.reset();
    m.rgb = target(w, h, bgra);
    pass(yuv_, Blend::None, m.rgb->rtv.get(), c, {nullptr, nullptr, views[0].get(), views[1].get(), views[2].get()});
  }

  // --- Scene

  AVBufferRef *decoding_device() override { return hw_.get(); }
  void forget(const Clip &c) override {
    media_.erase(&c);
    if (c.text) titles_.erase(&*c.text);
    Scene::forget(c);
  }

  void begin() override {
    if (!canvas_) canvas_ = target(w_, h_, bgra);
    clear(*canvas_, 1);
  }

  void picture(const Layer &l) override {
    VideoSource &src = source(l.clip);
    const Texture *img = &media(l);
    const bool masked = !l.clip.mask.empty(), pixelate = l.cells > 0;
    Tex cells;
    if (pixelate) {
      const int rows = std::min(l.cells, img->h);
      cells = target(std::max(1, int(std::lround(double(rows) * img->w / img->h))), rows, bgra);
      pass(cells_, Blend::None, cells->rtv.get(), fresh(cells->w, cells->h), {img->srv.get()});
      img = cells.get();
    }
    auto show = [&](const Texture &to, int pad, const Tone *tone, double opacity, Blend blend) {
      Layer moved = l;
      moved.m.e += pad, moved.m.f += pad;
      const Placement p = place(moved, src.width(), src.height(), pad);
      if (p.area.empty()) return;
      const Affine &m = moved.m;
      const double det = m.a * m.d - m.b * m.c;
      Constants c = fresh(to.w, to.h);
      set_area(c, p.area);
      c.inv[0] = float(m.d / det), c.inv[1] = float(-m.b / det), c.inv[2] = float(-m.c / det), c.inv[3] = float(m.a / det);
      c.place[0] = float(m.e), c.place[1] = float(m.f), c.place[2] = float(p.w), c.place[3] = float(p.h);
      c.crop[0] = float(p.x0), c.crop[1] = float(p.x1), c.crop[2] = float(p.y0), c.crop[3] = float(p.y1);
      if (masked) {
        c.mask[0] = l.clip.mask == "split" ? 1.0f : l.clip.mask == "ellipse" ? 2.0f : 3.0f;
        c.mask[1] = float(unit(l.clip.at(MaskSize, l.local) / 100));
        c.mask[2] = float(l.clip.at(MaskFeather, l.local) / 100 * p.h * 0.25);
      }
      c.mask[3] = pixelate;
      c.look[0] = float(l.scale), c.look[1] = float(opacity);
      if (tone) set_tone(c, *tone);
      pass(picture_, blend, to.rtv.get(), c, {img->srv.get(), lut_->srv.get()});
    };
    auto soft = [&](double sigma, const Tone *tone, double opacity, Blend blend, bool glow) {
      // The margin grows in steps, so an animated blur reuses its textures.
      const int pad = (int(std::ceil(sigma * 3)) + 63) / 64 * 64;
      Tex wide = target(w_ + 2 * pad, h_ + 2 * pad, bgra);
      clear(*wide);
      show(*wide, pad, tone, 1, Blend::None);
      int shrunk;
      Tex b = blurred(wide, sigma, shrunk);
      put(*b, pad, shrunk, opacity, blend, glow);
    };
    if (l.sigma >= 0.3) soft(l.sigma, l.tone, l.opacity, Blend::Over, false);
    else show(*canvas_, 0, l.tone, l.opacity, Blend::Over);
    if (l.glow > 0) soft(l.glow, nullptr, l.opacity * l.glow_strength, Blend::Screen, true);
  }

  void text(const Clip &c, const Affine &m, int64_t local, double sigma, double opacity) override {
    if (!text_layer_.w) text_layer_.resize(w_, h_);
    TextRenderer &renderer = text_renderer();
    double alpha = 1;
    const uint64_t before = renderer.revision();
    const Rect r = renderer.draw(text_layer_, *c.text, m, local, c.duration, alpha);
    if (r.empty()) return;
    Title &t = titles_[&*c.text];
    if (!t.picture || renderer.revision() != before) {
      // Sizes are rounded up, so an animated title keeps its texture.
      const int w = (r.w() + 63) / 64 * 64, h = (r.h() + 63) / 64 * 64;
      if (!t.picture || t.picture->w != w || t.picture->h != h) t.picture = upload_texture(w, h, bgra);
      upload(*t.picture, text_layer_.row(r.y0) + r.x0 * 4, ptrdiff_t(w_) * 4, size_t(r.w()) * 4, r.h());
      t.area = r;
    }
    auto show = [&](const Texture &to, double o, Blend blend) {
      Constants k = fresh(w_, h_);
      set_area(k, t.area);
      k.a[0] = float(-t.area.x0), k.a[1] = float(-t.area.y0), k.a[2] = 1;
      k.look[1] = float(o);
      pass(layer_, blend, to.rtv.get(), k, {t.picture->srv.get()});
    };
    if (sigma < 0.3) return show(*canvas_, opacity * alpha, Blend::Over);
    Tex whole = target(w_, h_, bgra);
    clear(*whole);
    show(*whole, 1, Blend::None);
    int shrunk;
    Tex b = blurred(whole, sigma, shrunk);
    put(*b, 0, shrunk, opacity * alpha, Blend::Over);
  }

  void grade(const Tone *tone, double sigma, double opacity) override {
    Tex to = target(w_, h_, bgra);
    Constants c = fresh(w_, h_);
    if (tone) set_tone(c, *tone);
    const bool soft = sigma >= 0.3;
    if (!soft) c.look[1] = float(opacity);
    pass(grade_, Blend::None, to->rtv.get(), c, {canvas_->srv.get(), lut_->srv.get()});
    if (!soft) {
      canvas_ = to;
      return;
    }
    int shrunk;
    Tex b = blurred(to, sigma, shrunk);
    put(*b, 0, shrunk, opacity, Blend::Over);
  }

  void vignette(double strength) override {
    Constants c = fresh(w_, h_);
    c.a[0] = float(strength);
    pass(vignette_, Blend::Multiply, canvas_->rtv.get(), c, {});
  }
  /// Replaces the canvas with a version of itself.
  void redraw(const Com<ID3D11PixelShader> &shader, const Constants &c) {
    Tex to = target(w_, h_, bgra);
    pass(shader, Blend::None, to->rtv.get(), c, {canvas_->srv.get()});
    canvas_ = to;
  }
  void split(int shift) override {
    if (shift <= 0) return;
    Constants c = fresh(w_, h_);
    c.a[0] = float(shift);
    redraw(split_, c);
  }
  void sharpen(double amount, int distance) override {
    if (amount <= 0) return;
    Constants c = fresh(w_, h_);
    c.a[0] = float(amount / 4), c.a[1] = float(distance);
    redraw(sharpen_, c);
  }
  void lights(const std::vector<Light> &all) override {
    // The lights are added up first, so that overlapping ones match the CPU.
    Tex sum = target(w_, h_, fine);
    clear(*sum);
    for (auto &l : all) {
      Constants c = fresh(w_, h_);
      c.a[0] = float(l.x), c.a[1] = float(l.y), c.a[2] = float(l.radius);
      c.b[0] = float(l.r), c.b[1] = float(l.g), c.b[2] = float(l.b);
      pass(light_, Blend::Add, sum->rtv.get(), c, {});
    }
    Constants c = fresh(w_, h_);
    c.a[2] = 1;
    pass(layer_, Blend::Screen, canvas_->rtv.get(), c, {sum->srv.get()});
  }
  void fill(Rect r, float value, float alpha) {
    Constants c = fresh(w_, h_);
    set_area(c, r);
    c.a[0] = c.a[1] = c.a[2] = value * alpha, c.a[3] = alpha;
    pass(colour_, Blend::Over, canvas_->rtv.get(), c, {});
  }
  void letterbox(int bar) override {
    if (bar <= 0) return;
    fill({0, 0, w_, bar}, 0, 1);
    fill({0, h_ - bar, w_, h_}, 0, 1);
  }
  void cover(int value, double alpha) override { fill({0, 0, w_, h_}, float(value) / 255, float(unit(alpha))); }
  void grain(unsigned x, unsigned y, int weight) override {
    if (!noise_) {
      noise_ = upload_texture(256, 256, DXGI_FORMAT_R8_UNORM);
      upload(*noise_, grain_noise().data(), 256, 256, 256);
    }
    Tex to = target(w_, h_, bgra);
    Constants c = fresh(w_, h_);
    c.a[0] = float(x), c.a[1] = float(y), c.a[2] = float(weight);
    pass(grain_, Blend::None, to->rtv.get(), c, {canvas_->srv.get(), noise_->srv.get()});
    canvas_ = to;
  }
  void leak(double strength, double x) override {
    Constants c = fresh(w_, h_);
    c.a[0] = float(unit(strength)), c.a[1] = float(x), c.a[2] = float(w_ * 0.6);
    pass(leak_, Blend::Screen, canvas_->rtv.get(), c, {});
  }
  void remember() override {
    before_.reset();
    before_ = target(w_, h_, bgra);
    ctx_->CopyResource(before_->tex.get(), canvas_->tex.get());
  }
  void reveal(const std::string &kind, double e) override {
    Constants c = fresh(w_, h_);
    c.a[0] = kind == "wipe" ? 0.0f : kind == "iris" ? 1.0f : 2.0f, c.a[1] = float(e);
    pass(reveal_, Blend::Over, canvas_->rtv.get(), c, {before_->srv.get()});
  }

  // --- output

  Com<ID3D11Texture2D> nv12(int w, int h, D3D11_USAGE usage, UINT bind, UINT access) {
    const D3D11_TEXTURE2D_DESC d{UINT(w), UINT(h), 1, 1, DXGI_FORMAT_NV12, {1, 0}, usage, bind, access, 0};
    Com<ID3D11Texture2D> t;
    must(dev_->CreateTexture2D(&d, nullptr, t.out()), "GPU memory");
    return t;
  }
  /// Converts the canvas into video_, which may be larger than the canvas.
  void to_nv12(int w, int h) {
    if (!video_) {
      video_ = nv12(w, h, D3D11_USAGE_DEFAULT, D3D11_BIND_RENDER_TARGET, 0);
      for (int plane = 0; plane < 2; plane++) {
        D3D11_RENDER_TARGET_VIEW_DESC v{};
        v.Format = plane ? DXGI_FORMAT_R8G8_UNORM : DXGI_FORMAT_R8_UNORM;
        v.ViewDimension = D3D11_RTV_DIMENSION_TEXTURE2D;
        must(dev_->CreateRenderTargetView(video_.get(), &v, video_planes_[plane].out()), "video target");
      }
    }
    for (int plane = 0; plane < 2; plane++) {
      pass(plane ? chroma_ : luma_, Blend::None, video_planes_[plane].get(), fresh(w >> plane, h >> plane), {canvas_->srv.get()});
    }
  }
  void to_surface(Picture &out) {
    FramePtr f(need(av_frame_alloc()));
    // The encoder keeps some surfaces; one becomes free whenever it finishes a frame.
    const auto limit = std::chrono::steady_clock::now() + std::chrono::seconds(10);
    for (int err; (err = av_hwframe_get_buffer(pool_.get(), f.get(), 0)) < 0;) {
      if (err != AVERROR(ENOMEM) || std::chrono::steady_clock::now() > limit) check(err, "no free video surface");
      std::this_thread::sleep_for(std::chrono::milliseconds(1));
    }
    to_nv12(f->width, f->height);
    ctx_->CopySubresourceRegion(reinterpret_cast<ID3D11Texture2D *>(f->data[0]), UINT(reinterpret_cast<intptr_t>(f->data[1])), 0, 0, 0, video_.get(), 0, nullptr);
    f->width = w_;
    f->height = h_;
    out.surface = std::move(f);
  }
  void to_staging(Picture &out) {
    if (!out.staged) {
      auto s = std::make_shared<Staged>();
      s->nv12 = nv12(w_, h_, D3D11_USAGE_STAGING, 0, D3D11_CPU_ACCESS_READ);
      out.staged = s;
    }
    to_nv12(w_, h_);
    ctx_->CopyResource(static_cast<Staged *>(out.staged.get())->nv12.get(), video_.get());
  }
  void read_canvas(Image &to) {
    Com<ID3D11Texture2D> copy;
    const D3D11_TEXTURE2D_DESC d{UINT(w_), UINT(h_), 1, 1, bgra, {1, 0}, D3D11_USAGE_STAGING, 0, D3D11_CPU_ACCESS_READ, 0};
    must(dev_->CreateTexture2D(&d, nullptr, copy.out()), "GPU memory");
    ctx_->CopyResource(copy.get(), canvas_->tex.get());
    D3D11_MAPPED_SUBRESOURCE map;
    must(ctx_->Map(copy.get(), 0, D3D11_MAP_READ, 0, &map), "reading from the GPU");
    to.resize(w_, h_);
    for (int y = 0; y < h_; y++) std::memcpy(to.row(y), static_cast<uint8_t *>(map.pData) + size_t(y) * map.RowPitch, size_t(w_) * 4);
    ctx_->Unmap(copy.get(), 0);
  }

  Com<ID3D11Device> dev_;
  Com<ID3D11DeviceContext> ctx_;
  BufferPtr hw_, pool_;
  bool nv12_ = false;
  Com<ID3D11VertexShader> vs_;
  Com<ID3D11PixelShader> picture_, cells_, yuv_, resize_, shrink_, gauss_, layer_, grade_, colour_, vignette_, grain_, leak_, reveal_, luma_, chroma_, split_, sharpen_, light_;
  Com<ID3D11Buffer> constants_;
  Com<ID3D11SamplerState> edge_, nothing_;
  Com<ID3D11BlendState> blends_[size_t(Blend::Count)];
  Com<ID3D11RasterizerState> raster_;
  Com<ID3D11Texture2D> video_;
  Com<ID3D11RenderTargetView> video_planes_[2];
  std::vector<Tex> textures_;
  Tex canvas_, before_, lut_, noise_;
  Image text_layer_;
  std::map<const Clip *, Media> media_;
  std::map<const Text *, Title> titles_;
};

} // namespace

std::unique_ptr<Drawer> make_gpu_drawer(const Job &job) { return std::make_unique<GpuDrawer>(job); }

} // namespace pkv
