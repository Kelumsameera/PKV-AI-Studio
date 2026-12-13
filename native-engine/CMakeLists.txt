cmake_minimum_required(VERSION 3.25)
project(pkv_engine LANGUAGES CXX)

set(CMAKE_CXX_STANDARD 20)
set(CMAKE_CXX_STANDARD_REQUIRED ON)
set(CMAKE_CXX_EXTENSIONS OFF)
set(CMAKE_CXX_VISIBILITY_PRESET hidden)
set(CMAKE_POSITION_INDEPENDENT_CODE ON)

set(FFMPEG_ROOT "" CACHE PATH "FFmpeg development directory with include, lib and bin")

add_library(pkv_engine SHARED
  src/api.cpp src/audio.cpp src/compositor.cpp src/encoder.cpp src/json.cpp src/kernels.cpp
  src/model.cpp src/raster.cpp src/render.cpp src/scene.cpp src/video.cpp
  $<IF:$<BOOL:${WIN32}>,src/text_windows.cpp,src/text_none.cpp>
  $<IF:$<BOOL:${WIN32}>,src/gpu.cpp,src/gpu_none.cpp>)
target_include_directories(pkv_engine PUBLIC include PRIVATE src "${FFMPEG_ROOT}/include")
target_link_directories(pkv_engine PRIVATE "${FFMPEG_ROOT}/lib")
target_link_libraries(pkv_engine PRIVATE avformat avcodec avfilter swscale swresample avutil)
target_compile_definitions(pkv_engine PRIVATE PKV_ENGINE_BUILD)
target_compile_options(pkv_engine PRIVATE -Wall -Wextra)
set_target_properties(pkv_engine PROPERTIES PREFIX "")

add_executable(pkv-render worker/main.cpp)
target_link_libraries(pkv-render PRIVATE pkv_engine)
target_compile_options(pkv-render PRIVATE -Wall -Wextra)

add_executable(kernels-test EXCLUDE_FROM_ALL tests/kernels_test.cpp src/kernels.cpp)

if(WIN32)
  add_executable(compile-shaders tools/compile_shaders.cpp)
  target_link_libraries(compile-shaders PRIVATE d3dcompiler)
  add_custom_command(OUTPUT "${CMAKE_CURRENT_BINARY_DIR}/shaders.h"
    COMMAND compile-shaders "${CMAKE_CURRENT_SOURCE_DIR}/shaders/pkv.hlsl" "${CMAKE_CURRENT_BINARY_DIR}/shaders.h"
    DEPENDS shaders/pkv.hlsl compile-shaders VERBATIM)
  target_sources(pkv_engine PRIVATE "${CMAKE_CURRENT_BINARY_DIR}/shaders.h")
  target_include_directories(pkv_engine PRIVATE "${CMAKE_CURRENT_BINARY_DIR}")
  target_compile_definitions(pkv_engine PRIVATE UNICODE NOMINMAX WIN32_LEAN_AND_MEAN _WIN32_WINNT=0x0A00)
  target_link_libraries(pkv_engine PRIVATE d3d11 d2d1 dwrite windowscodecs ole32 uuid)
  if(MINGW)
    # No separate C++ runtime DLLs to ship.
    target_link_options(pkv_engine PRIVATE -static)
    target_link_options(pkv-render PRIVATE -static)
    target_link_options(kernels-test PRIVATE -static)
    target_link_options(compile-shaders PRIVATE -static)
  endif()
else()
  find_package(Threads REQUIRED)
  target_link_libraries(pkv_engine PRIVATE Threads::Threads)
endif()
