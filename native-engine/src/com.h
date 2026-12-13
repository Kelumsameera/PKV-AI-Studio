// Windows COM references and errors.
#pragma once
#include <cstdint>
#include <stdexcept>
#include <string>
#include <utility>
#include <windows.h>

namespace pkv {

inline void must(HRESULT hr, const char *what) {
  if (FAILED(hr)) throw std::runtime_error(std::string(what) + " failed (" + std::to_string(uint32_t(hr)) + ")");
}

template <class T> class Com {
public:
  Com() = default;
  Com(Com &&o) noexcept : p_(std::exchange(o.p_, nullptr)) {}
  Com &operator=(Com &&o) noexcept {
    std::swap(p_, o.p_);
    return *this;
  }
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
  explicit operator bool() const { return p_; }

private:
  T *p_ = nullptr;
};

} // namespace pkv
