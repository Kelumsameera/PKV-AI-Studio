// Text through DirectWrite, which shapes whole lines, so Sinhala conjuncts and other
// complex scripts come out correctly and missing glyphs fall back to system fonts.
#include "text.h"
#include <array>
#include <cmath>
#include <cstdlib>
#include <map>
#include <stdexcept>
#include <windows.h>
#include <d2d1.h>
#include <dwrite_1.h>
#include <wincodec.h>

namespace pkv {
namespace {

void check(HRESULT hr, const char *what) {
  if (FAILED(hr)) throw std::runtime_error(std::string(what) + " failed (" + std::to_string(uint32_t(hr)) + ")");
}

template <class T> class Com {
public:
  Com() = default;
  Com(const Com &) = delete;
  Com &operator=(const Com &) = delete;
  ~Com() { reset(); }
  void reset() {
    if (p_) p_->Release();
    p_ = nullptr;
  }
  T **out() {
    reset();
    return &p_;
  }
  T *get() const { return p_; }
  T *operator->() const { return p_; }

private:
  T *p_ = nullptr;
};

std::wstring wide(const std::string &s) {
  int n = MultiByteToWideChar(CP_UTF8, 0, s.data(), int(s.size()), nullptr, 0);
  std::wstring w(size_t(n), 0);
  MultiByteToWideChar(CP_UTF8, 0, s.data(), int(s.size()), w.data(), n);
  return w;
}

double ease(double t) {
  t = std::clamp(t, 0.0, 1.0);
  return t * t * (3 - 2 * t);
}

class DWriteText final : public TextRenderer {
public:
  DWriteText(int w, int h) : w_(w), h_(h) {
    HRESULT hr = CoInitializeEx(nullptr, COINIT_MULTITHREADED);
    com_ = SUCCEEDED(hr);
    check(CoCreateInstance(CLSID_WICImagingFactory, nullptr, CLSCTX_INPROC_SERVER, IID_PPV_ARGS(wic_.out())), "WIC");
    check(wic_->CreateBitmap(UINT(w), UINT(h), GUID_WICPixelFormat32bppPBGRA, WICBitmapCacheOnLoad, bitmap_.out()), "text bitmap");
    check(D2D1CreateFactory(D2D1_FACTORY_TYPE_SINGLE_THREADED, __uuidof(ID2D1Factory), nullptr, reinterpret_cast<void **>(d2d_.out())), "Direct2D");
    auto props = D2D1::RenderTargetProperties(D2D1_RENDER_TARGET_TYPE_SOFTWARE, D2D1::PixelFormat(DXGI_FORMAT_B8G8R8A8_UNORM, D2D1_ALPHA_MODE_PREMULTIPLIED), 96, 96);
    check(d2d_->CreateWicBitmapRenderTarget(bitmap_.get(), props, target_.out()), "Direct2D target");
    target_->SetTextAntialiasMode(D2D1_TEXT_ANTIALIAS_MODE_GRAYSCALE);
    check(target_->CreateSolidColorBrush(D2D1::ColorF(0, 0.0f), brush_.out()), "brush");
    check(DWriteCreateFactory(DWRITE_FACTORY_TYPE_SHARED, __uuidof(IDWriteFactory), reinterpret_cast<IUnknown **>(dwrite_.out())), "DirectWrite");
    Com<IDWriteFontCollection> fonts;
    check(dwrite_->GetSystemFontCollection(fonts.out()), "system fonts");
    for (const wchar_t *name : {L"Segoe UI Variable Display", L"Segoe UI", L"Arial"}) {
      UINT32 index;
      BOOL exists = FALSE;
      if (SUCCEEDED(fonts->FindFamilyName(name, &index, &exists)) && exists) {
        family_ = name;
        break;
      }
    }
  }

  ~DWriteText() override {
    brush_.reset();
    target_.reset();
    d2d_.reset();
    dwrite_.reset();
    bitmap_.reset();
    wic_.reset();
    if (com_) CoUninitialize();
  }

  Rect draw(Image &layer, const Text &t, const Affine &m, int64_t local, int64_t duration, double &alpha) override {
    const double size = t.size / 100 * h_;
    const double enter = ease(double(local) / 0.7e6);
    const double leave = t.animation == "none" ? 1 : ease(double(duration - local) / 0.5e6);
    alpha = (t.animation == "none" || t.animation == "typewriter" ? 1 : enter) * leave;
    double spacing = t.spacing, rise = 0;
    if (t.animation == "rise") rise = (1 - enter) * size * 0.8;
    if (t.animation == "tracking") spacing += ease(double(local) / double(duration)) * 0.12;

    std::wstring content = wide(t.content);
    Com<IDWriteTextLayout> layout;
    if (t.animation == "typewriter") {
      make(layout, content, t, size, spacing);
      // Whole clusters, so conjuncts are never split while typing.
      UINT32 n = 0;
      layout->GetClusterMetrics(nullptr, 0, &n);
      std::vector<DWRITE_CLUSTER_METRICS> clusters(n);
      if (n) check(layout->GetClusterMetrics(clusters.data(), n, &n), "text clusters");
      double part = std::clamp(double(local) / std::min(2e6, double(duration) * 0.6), 0.0, 1.0);
      size_t shown = size_t(std::ceil(n * part)), length = 0;
      for (size_t i = 0; i < shown; i++) length += clusters[i].length;
      content.resize(length);
    }
    if (content.find_first_not_of(L" \n\r\t") == std::wstring::npos) return {};
    // Most titles stand still once they have entered, so the last picture is reused.
    const State state{content, t.color + t.align, {t.size, double(t.weight), double(t.background), spacing, rise, m.a, m.b, m.c, m.d, m.e, m.f}};
    Cached &cached = cache_[&t];
    if (cached.state == state) {
      for (int y = 0; y < cached.area.h(); y++) std::copy_n(cached.picture.row(y), size_t(cached.area.w()) * 4, layer.row(cached.area.y0 + y) + cached.area.x0 * 4);
      return cached.area;
    }
    make(layout, content, t, size, spacing);
    DWRITE_TEXT_METRICS metrics;
    check(layout->GetMetrics(&metrics), "text metrics");
    // The spacing after the last letter of a line is not part of what is seen.
    const double block = std::max(0.0, metrics.width - spacing * size), height = metrics.lineCount * size * 1.3, top = -height / 2 + rise;
    check(layout->SetMaxWidth(metrics.width + 1), "text width");
    layout->SetTextAlignment(t.align == "left" ? DWRITE_TEXT_ALIGNMENT_LEADING : t.align == "right" ? DWRITE_TEXT_ALIGNMENT_TRAILING : DWRITE_TEXT_ALIGNMENT_CENTER);

    target_->BeginDraw();
    target_->Clear(D2D1::ColorF(0, 0.0f));
    target_->SetTransform(D2D1::Matrix3x2F(float(m.a), float(m.b), float(m.c), float(m.d), float(m.e), float(m.f)));
    if (t.background) {
      brush_->SetColor(D2D1::ColorF(8 / 255.f, 14 / 255.f, 26 / 255.f, 0.72f));
      float r = float(size * 0.2);
      target_->FillRoundedRectangle({D2D1::RectF(float(-block / 2 - size * 0.5), float(top - size * 0.2), float(block / 2 + size * 0.5), float(top + height + size * 0.2)), r, r}, brush_.get());
    }
    brush_->SetColor(D2D1::ColorF(UINT32(std::strtoul(t.color.c_str() + (t.color.empty() ? 0 : 1), nullptr, 16))));
    target_->DrawTextLayout(D2D1::Point2F(float(-block / 2), float(top)), layout.get(), brush_.get(), D2D1_DRAW_TEXT_OPTIONS_ENABLE_COLOR_FONT);
    check(target_->EndDraw(), "drawing text");

    // Tall marks and italics can leave the layout box, so the area is generous.
    const double px = block / 2 + size, py0 = top - size * 0.6, py1 = top + height + size * 0.6;
    double x0 = 1e9, y0 = 1e9, x1 = -1e9, y1 = -1e9;
    for (double x : {-px, px})
      for (double y : {py0, py1}) {
        double cx = m.a * x + m.c * y + m.e, cy = m.b * x + m.d * y + m.f;
        x0 = std::min(x0, cx), x1 = std::max(x1, cx), y0 = std::min(y0, cy), y1 = std::max(y1, cy);
      }
    auto bound = [](double v, int hi) { return int(std::clamp(v, 0.0, double(hi))); };
    Rect r{bound(std::floor(x0), w_), bound(std::floor(y0), h_), bound(std::ceil(x1), w_), bound(std::ceil(y1), h_)};
    if (r.empty()) return r;
    const double zoom = std::sqrt(std::abs(m.a * m.d - m.b * m.c));
    copy(layer, r);
    if (!t.background) shadow(layer, r, size * zoom);
    cached = {state, r, {}};
    cached.picture.resize(r.w(), r.h());
    for (int y = 0; y < r.h(); y++) std::copy_n(layer.row(r.y0 + y) + r.x0 * 4, size_t(r.w()) * 4, cached.picture.row(y));
    return r;
  }

  void forget(const Text &t) override { cache_.erase(&t); }

private:
  struct State {
    std::wstring content;
    std::string style;
    std::array<double, 11> numbers{};
    bool operator==(const State &) const = default;
  };
  struct Cached {
    State state;
    Rect area;
    Image picture;
  };

  void make(Com<IDWriteTextLayout> &layout, const std::wstring &s, const Text &t, double size, double spacing) {
    Com<IDWriteTextFormat> format;
    check(dwrite_->CreateTextFormat(family_.c_str(), nullptr, DWRITE_FONT_WEIGHT(t.weight), DWRITE_FONT_STYLE_NORMAL, DWRITE_FONT_STRETCH_NORMAL, float(size), L"", format.out()), "font");
    // Same line grid as the preview: 1.3 em per line with the em box centred in it.
    format->SetLineSpacing(DWRITE_LINE_SPACING_METHOD_UNIFORM, float(size * 1.3), float(size * 0.96));
    check(dwrite_->CreateTextLayout(s.c_str(), UINT32(s.size()), format.get(), float(w_ * 0.88), float(h_ * 10), layout.out()), "text layout");
    Com<IDWriteTextLayout1> spaced;
    if (spacing != 0 && SUCCEEDED(layout->QueryInterface(IID_PPV_ARGS(spaced.out()))))
      spaced->SetCharacterSpacing(0, float(spacing * size), 0, {0, UINT32(s.size())});
  }

  void copy(Image &layer, Rect r) {
    WICRect area{r.x0, r.y0, r.w(), r.h()};
    check(bitmap_->CopyPixels(&area, UINT(layer.w) * 4, UINT((r.h() - 1) * layer.w * 4 + r.w() * 4), layer.row(r.y0) + r.x0 * 4), "reading text");
  }

  void shadow(Image &layer, Rect r, double size) {
    soft_.resize(r.w(), r.h());
    const int dy = int(std::lround(size * 0.04));
    parallel(0, r.h(), [&](int a, int b) {
      for (int y = a; y < b; y++)
        for (int x = 0; x < r.w(); x++) {
          uint8_t *d = soft_.row(y) + x * 4;
          d[0] = d[1] = d[2] = 0;
          d[3] = y >= dy ? uint8_t(layer.row(r.y0 + y - dy)[(r.x0 + x) * 4 + 3] / 2) : 0;
        }
    });
    blur(soft_, {0, 0, r.w(), r.h()}, size * 0.08);
    parallel(0, r.h(), [&](int a, int b) {
      for (int y = a; y < b; y++)
        for (int x = 0; x < r.w(); x++) {
          uint8_t *d = layer.row(r.y0 + y) + (r.x0 + x) * 4;
          d[3] = uint8_t(d[3] + div255(soft_.row(y)[x * 4 + 3] * (255 - d[3])));
        }
    });
  }

  int w_, h_;
  bool com_ = false;
  std::wstring family_ = L"Segoe UI";
  Image soft_;
  std::map<const Text *, Cached> cache_;
  Com<IWICImagingFactory> wic_;
  Com<IWICBitmap> bitmap_;
  Com<ID2D1Factory> d2d_;
  Com<ID2D1RenderTarget> target_;
  Com<ID2D1SolidColorBrush> brush_;
  Com<IDWriteFactory> dwrite_;
};

} // namespace

std::unique_ptr<TextRenderer> make_text_renderer(int width, int height) { return std::make_unique<DWriteText>(width, height); }

} // namespace pkv
