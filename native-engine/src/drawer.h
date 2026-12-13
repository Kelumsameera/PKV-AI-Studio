// A finished timeline picture on its way to the encoder, and what produces it.
#pragma once
#include "ffmpeg.h"
#include "model.h"
#include "raster.h"

namespace pkv {

struct Picture {
  Image image;                  // drawn by the CPU, or read back for a still picture
  FramePtr surface;             // a Direct3D surface shared with the encoder
  std::shared_ptr<void> staged; // NV12 on its way from the GPU to memory
};

class Drawer {
public:
  virtual ~Drawer() = default;
  virtual void render(int64_t now, Picture &out) = 0;
  /// A GPU device for decoding and encoding, or null.
  virtual AVBufferRef *device() { return nullptr; }
  /// Chooses what render makes: surfaces from the given pool, or NV12 for memory if it
  /// is null. Without this call it makes images.
  virtual void deliver_to(AVBufferRef *) {}
  /// Passes staged pictures to use as an NV12 frame. Called by the encoding thread.
  virtual void read(Picture &, const std::function<void(const AVFrame &)> &) {}
};

/// Throws if this computer has no suitable graphics processor.
std::unique_ptr<Drawer> make_gpu_drawer(const Job &job);

} // namespace pkv
