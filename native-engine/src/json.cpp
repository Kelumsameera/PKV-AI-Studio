#include "json.h"
#include <charconv>
#include <cmath>
#include <stdexcept>

namespace pkv {
namespace {

struct Parser {
  std::string_view s;
  size_t i = 0;

  [[noreturn]] void fail() const { throw std::runtime_error("invalid job JSON at byte " + std::to_string(i)); }
  void space() {
    while (i < s.size() && (s[i] == ' ' || s[i] == '\t' || s[i] == '\n' || s[i] == '\r')) i++;
  }
  bool take(char c) {
    space();
    if (i < s.size() && s[i] == c) return i++, true;
    return false;
  }
  void expect(char c) {
    if (!take(c)) fail();
  }
  void word(std::string_view w) {
    if (s.substr(i, w.size()) != w) fail();
    i += w.size();
  }
  unsigned hex4() {
    unsigned v = 0;
    if (i + 4 > s.size()) fail();
    auto [end, ec] = std::from_chars(s.data() + i, s.data() + i + 4, v, 16);
    if (ec != std::errc() || end != s.data() + i + 4) fail();
    i += 4;
    return v;
  }
  std::string text() {
    expect('"');
    std::string out;
    for (;;) {
      if (i >= s.size()) fail();
      char c = s[i++];
      if (c == '"') return out;
      if (static_cast<unsigned char>(c) < 0x20) fail();
      if (c != '\\') {
        out += c;
        continue;
      }
      if (i >= s.size()) fail();
      switch (c = s[i++]) {
      case 'n': out += '\n'; break;
      case 't': out += '\t'; break;
      case 'r': out += '\r'; break;
      case 'b': out += '\b'; break;
      case 'f': out += '\f'; break;
      case '"': case '\\': case '/': out += c; break;
      case 'u': {
        unsigned v = hex4();
        if (v >= 0xD800 && v < 0xDC00) {
          word("\\u");
          unsigned low = hex4();
          if (low < 0xDC00 || low > 0xDFFF) fail();
          v = 0x10000 + ((v - 0xD800) << 10) + (low - 0xDC00);
        } else if (v >= 0xDC00 && v <= 0xDFFF) fail();
        if (v < 0x80) out += char(v);
        else if (v < 0x800) out += {char(0xC0 | v >> 6), char(0x80 | (v & 63))};
        else if (v < 0x10000) out += {char(0xE0 | v >> 12), char(0x80 | (v >> 6 & 63)), char(0x80 | (v & 63))};
        else out += {char(0xF0 | v >> 18), char(0x80 | (v >> 12 & 63)), char(0x80 | (v >> 6 & 63)), char(0x80 | (v & 63))};
        break;
      }
      default: fail();
      }
    }
  }
  Json value(int depth) {
    if (depth > 64) fail();
    Json v;
    space();
    if (i >= s.size()) fail();
    switch (s[i]) {
    case '{':
      v.type = Json::Object;
      i++;
      if (take('}')) return v;
      do {
        space();
        std::string key = text();
        expect(':');
        v.object[std::move(key)] = value(depth + 1);
      } while (take(','));
      expect('}');
      return v;
    case '[':
      v.type = Json::Array;
      i++;
      if (take(']')) return v;
      do v.array.push_back(value(depth + 1));
      while (take(','));
      expect(']');
      return v;
    case '"':
      v.type = Json::String;
      v.string = text();
      return v;
    case 't': word("true"); v.type = Json::Bool; v.boolean = true; return v;
    case 'f': word("false"); v.type = Json::Bool; return v;
    case 'n': word("null"); return v;
    }
    v.type = Json::Number;
    auto [end, ec] = std::from_chars(s.data() + i, s.data() + s.size(), v.number);
    if (ec != std::errc() || !std::isfinite(v.number)) fail();
    i = size_t(end - s.data());
    return v;
  }
};

} // namespace

const Json &Json::operator[](std::string_view key) const {
  static const Json null;
  auto it = object.find(key);
  return it == object.end() ? null : it->second;
}

int64_t Json::integer(int64_t fallback) const {
  if (type != Number) return fallback;
  if (std::abs(number) > 9007199254740992.0) throw std::runtime_error("number out of range in job JSON");
  return std::llround(number);
}

Json parse_json(std::string_view text) {
  Parser p{text};
  Json v = p.value(0);
  p.space();
  if (p.i != text.size()) p.fail();
  return v;
}

} // namespace pkv
