# PKV AI Studio development checkpoint

- **Branch:** `develop`. Core `4471f41`, interface `880b25d`, looks `9cd6066`, engine `d63e1b8`, then "Speed up CPU rendering with AVX2".
- **Last verified (2026-12-13):** `go vet`, `go test ./...` (includes a real export), frontend typecheck, `scripts/build.ps1`. Real 1080p exports were checked with FFprobe, by eye and against the interface preview.

## Done

- **Go core:** schema v2 with v1 migration, rational frame rates, frame snapping, atomic operation batches, revision checks, dry run, on-disk undo and redo, file locks. `internal/edit` is the single operation registry; CLI flags, MCP tools and the API derive from it.
- **Operations:** settings, media import/relink/remove, tracks, clip add/move/trim/split/slip/speed/delete with ripple, plus `clip.insert`, `clip.update`, `text.add`, `effect.*`, `transition.*` and `keyframe.*`.
- **Looks:** `internal/project/looks.go` defines the effects, transitions, numeric properties, masks, easing and text styles a project can hold. Text, caption and adjustment tracks are stored too.
- **`pkv-video`, `pkv-mcp` (stdio), `pkv-server`** (loopback, bearer token, Host/Origin checks).
- **Hardware detection:** real test encodes through the FFmpeg executable. `h264_qsv` and `hevc_qsv` pass on this PC; AV1 QSV, NVENC and AMF are unavailable.
- **Render engine (`native-engine/`, C++20):** linked to the FFmpeg 9.1 libraries. `pkv_engine.dll` has a versioned C ABI; Go uses it through the isolated worker `pkv-render.exe` (one job as JSON on stdin, progress on stdout). Drawing with Direct3D 11 or the CPU: all layers, keyframes, masks, 12 effects and 11 transitions; DirectWrite text, checked with Sinhala; audio mix with fades, pitch-preserving speed and limiter; H.264 and HEVC through Quick Sync or software, AAC.
- **GPU path:** 8-bit 4:2:0 video is decoded by D3D11VA into textures, drawn by HLSL shaders and handed to Quick Sync as shared surfaces, with no copy through CPU memory. There is one copy inside the GPU, because the driver refuses a render target array for the encoder's pool. Titles, stills, HDR, 10-bit and alpha media are prepared by the CPU and uploaded. Other encoders read the drawn NV12 back. Any GPU failure repeats the job on the CPU (checked with injected failures); `--renderer d3d11` shows the error instead. Exports report `cpu`, `d3d11` or `d3d11-shared`.
- **Exports (`internal/render`):** planning, encoder fallback, cancel, verification, safe file names, one-at-a-time queue. Available in the CLI, API, MCP and the Export dialog.
- **Interface (`frontend/`):** toolbar and menus, 11 library sections, browser preview, inspector, Canvas timeline, assistant panel, PKV command terminal, 12 dialogs, templates, shortcuts, themes. A demo can be saved as a project file, slider drags become one saved edit, and edits made by the CLI or an agent appear within about three seconds.

## Not done

- Proxies, caches, smart and incremental rendering. Intel Iris Xe is the only GPU tested; a real device loss was not tested.
- Software HEVC is slow (about 5 fps at 1080p): the AVX code of kvazaar crashes in this FFmpeg build, also in `ffmpeg.exe`, so it is turned off.
- WebM, AV1 and audio-only export. NVENC and AMF are tried but could not be tested here. HDR sources are untested.
- Preview playback still uses the browser; only still frames come from the engine.
- AI providers, speech recognition, media analysis. The assistant uses fixed keyword rules (`frontend/src/dev/planner.ts`) and says so.
- SDKs, OpenAPI file, Wails shell, installer, CI, SQLite.
- Playback frame rate of the interface is unmeasured: the test pane throttled all pages to about 1 fps.

## Decisions

- `native-engine/src/kernels.cpp` holds the row operations, each in portable and AVX2 form chosen at run time (`PKV_NO_SIMD=1` forces portable). Both must give identical bytes: build and run the CMake target `kernels-test` after changing one.
- `frontend/src/preview/compositor.ts` and `frontend/src/dev/` are the development adapter. They are never used for export. `compositor.ts`, `native-engine/src/compositor.cpp` and `native-engine/src/gpu.cpp` with `shaders/pkv.hlsl` must draw the same looks: change them together. `scene.cpp` holds what both engine backends share.
- Single frames are drawn by the CPU unless `renderer` is `d3d11`: starting the GPU is not worth it for one picture.
- `frontend/src/model/ops.ts` mirrors core operations for demo projects, `frontend/src/backend/terminal.ts` mirrors their flags, and `frontend/src/model/catalog.ts` mirrors `internal/project/looks.go`. Keep them in step with the Go code.
- Large files live in `%LOCALAPPDATA%\PKV-AI-Studio`; `frontend/node_modules` is a junction to it.
- Stay under the disk budget: about 6 GB was free on C:.
- llvm-mingw stands in for MSVC and the Windows SDK named in the specification because disk space is short. FFmpeg is the LGPL shared build.

## Measured on this PC (i5-1135G7, 1080p30, QSV)

Alternate runs of the 34 s demo, including verification: 14.3 to 14.5 s drawn by the GPU, 18.7 s by the CPU. Engine alone, two runs each:

| Job | GPU fps | CPU fps | CPU time, GPU / CPU path |
| --- | --- | --- | --- |
| Demo, 34 s | 85 to 88 | 62 to 63 | 12 / 93 s |
| Every effect and transition, 24 s | 62 to 64 | 31 to 33 | 13 / 128 s |
| Two layers of 1080p HEVC, 10 s | 77 to 81 | 38 | 2 / 48 s |
| Two layers of 4K H.264, 10 s | 29 | 19 | 5 / 100 s |

Peak memory is 285 to 365 MB, about 500 MB for 4K (714 MB on the CPU). The limit is now the Quick Sync encoder, not drawing. `low_power=1` was about 15% faster there at slightly different quality and is not used. Timings on this laptop vary with heat and other programs, so compare builds alternately.

GPU and CPU frames differ by 0.1 to 0.6 levels on average, without a colour bias; single pixels at sharp colour edges differ more.

## Next task

Subtitle files (SRT, VTT), then the OpenAPI file and the SDKs.

Commands are in [README.md](README.md).
