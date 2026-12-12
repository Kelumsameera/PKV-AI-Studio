// A small strict JSON reader for job descriptions.
#pragma once
#include <cstdint>
#include <map>
#include <string>
#include <string_view>
#include <vector>

namespace pkv {

struct Json {
  enum Type { Null, Bool, Number, String, Array, Object } type = Null;
  bool boolean = false;
  double number = 0;
  std::string string;
  std::vector<Json> array;
  std::map<std::string, Json, std::less<>> object;

  // Missing members read as null, and null reads as the fallback.
  const Json &operator[](std::string_view key) const;
  bool has(std::string_view key) const { return object.find(key) != object.end(); }
  double num(double fallback = 0) const { return type == Number ? number : fallback; }
  int64_t integer(int64_t fallback = 0) const;
  bool flag() const { return type == Bool && boolean; }
  const std::string &str() const { return string; }
};

Json parse_json(std::string_view text); // throws std::runtime_error

} // namespace pkv
