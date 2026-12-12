#include "text.h"
#include <stdexcept>

namespace pkv {
std::unique_ptr<TextRenderer> make_text_renderer(int, int) {
  throw std::runtime_error("this build of the engine cannot draw text");
}
} // namespace pkv
