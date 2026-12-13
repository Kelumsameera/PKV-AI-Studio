// Build step: compiles every ps_ and vs_ function of an HLSL file into a C++ header,
// so the engine ships bytecode and needs no shader compiler.
#include <windows.h>
#include <d3dcompiler.h>
#include <cstdio>
#include <fstream>
#include <iterator>
#include <regex>
#include <set>
#include <string>

int main(int argc, char **argv) {
  if (argc != 3) return 2;
  std::ifstream in(argv[1], std::ios::binary);
  const std::string source{std::istreambuf_iterator<char>(in), {}};
  if (source.empty()) return std::fprintf(stderr, "cannot read %s\n", argv[1]), 1;
  std::string out = "// Generated from pkv.hlsl.\n#pragma once\n";
  std::set<std::string> names;
  const std::regex entry(R"(\b([vp]s_\w+)\s*\()");
  for (std::sregex_iterator i(source.begin(), source.end(), entry), end; i != end; ++i) names.insert((*i)[1]);
  for (auto &name : names) {
    ID3DBlob *code = nullptr, *errors = nullptr;
    const HRESULT hr = D3DCompile(source.data(), source.size(), argv[1], nullptr, nullptr, name.c_str(), name[0] == 'v' ? "vs_5_0" : "ps_5_0",
                                  D3DCOMPILE_OPTIMIZATION_LEVEL3 | D3DCOMPILE_ENABLE_STRICTNESS | D3DCOMPILE_WARNINGS_ARE_ERRORS, 0, &code, &errors);
    if (FAILED(hr)) return std::fprintf(stderr, "%s: %s\n", name.c_str(), errors ? static_cast<char *>(errors->GetBufferPointer()) : "failed"), 1;
    out += "static const unsigned char " + name + "[] = {";
    auto *bytes = static_cast<const unsigned char *>(code->GetBufferPointer());
    for (size_t k = 0; k < code->GetBufferSize(); k++) out += std::to_string(bytes[k]) + ",";
    out += "};\n";
  }
  std::ofstream(argv[2], std::ios::binary) << out;
  return 0;
}
