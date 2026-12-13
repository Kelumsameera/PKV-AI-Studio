#include "drawer.h"

namespace pkv {
std::unique_ptr<Drawer> make_gpu_drawer(const Job &) { throw std::runtime_error("this build of the engine draws with the CPU only"); }
} // namespace pkv
