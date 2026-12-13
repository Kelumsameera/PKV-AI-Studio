# PKV AI Studio development checkpoint

- **Branch:** `develop`. Core `4471f41`, interface `880b25d`, looks `9cd6066`, engine `d63e1b8`, then "Speed up CPU rendering with AVX2".
- **Last verified (2026-12-13):** `go vet`, `go test ./...` (includes a real export), frontend typecheck, `scripts/build.ps1`. Real 1080p exports were checked with FFprobe, by eye and against the interface preview.

## Done

- **Go core:** schema v2 with v1 migration, rational frame rates, frame snapping, atomic operation batches, revision checks, dry run, on-disk undo and redo, file locks. `internal/edit` is the single operation registry; CLI flags, MCP tools and the API derive from it.
- **Operations:** settings, media import/relink/remove, tracks, clip add/move/trim/split/slip/speed/delete with ripple, plus `clip.insert`, `clip.update`, `text.add`, `effect.*`, `transition.*` and `keyframe.*`.
- **Looks:** `internal/project/looks.go` defines the effects, transitions, numeric properties, masks, easing and text styles a project can hold. Text, caption and adjustment tracks are stored too.
- **`pkv-video`, `pkv-mcp` (stdio), `pkv-server`** (loopback, bearer token, Host/Origin checks).
- **Hardware detection:** real test encodes through the FFmpeg executable. `h264_qsv` and `hevc_qsv` pass on this PC; AV1 QSV, NVENC and AMF are unavailable.
- **Render engine (`native-engine/`, C++20):** linked to the FFmpeg 9.1 libraries. `pkv_engine.dll` has a versioned C ABI; Go uses it through the isolated worker `pkv-render.exe` (one job as JSON on stdin, progress on stdout). CPU drawing of all layers, keyframes, masks, 12 effects and 11 transitions; DirectWrite text, checked with Sinhala; audio mix with fades, pitch-preserving speed and limiter; H.264 and HEVC through Quick Sync or software, AAC.
- **Exports (`internal/render`):** planning, encoder fallback, cancel, verification, safe file names, one-at-a-time queue. Available in the CLI, API, MCP and the Export dialog.
- **Interface (`frontend/`):** toolbar and menus, 11 library sections, browser preview, inspector, Canvas timeline, assistant panel, PKV command terminal, 12 dialogs, templates, shortcuts, themes. A demo can be saved as a project file, slider drags become one saved edit, and edits made by the CLI or an agent appear within about three seconds.

## Not done

- Direct3D 11 drawing, hardware decoding, zero-copy, proxies, caches, smart and incremental rendering. Only encoding uses the GPU.
- WebM, AV1 and audio-only export. NVENC and AMF are tried but could not be tested here. HDR sources are untested.
- Preview playback still uses the browser; only still frames come from the engine.
- AI providers, speech recognition, media analysis. The assistant uses fixed keyword rules (`frontend/src/dev/planner.ts`) and says so.
- SDKs, OpenAPI file, Wails shell, installer, CI, SQLite.
- Playback frame rate of the interface is unmeasured: the test pane throttled all pages to about 1 fps.

## Decisions

- `native-engine/src/kernels.cpp` holds the row operations, each in portable and AVX2 form chosen at run time (`PKV_NO_SIMD=1` forces portable). Both must give identical bytes: build and run the CMake target `kernels-test` after changing one.
- `frontend/src/preview/compositor.ts` and `frontend/src/dev/` are the development adapter. They are never used for export. `compositor.ts` and `native-engine/src/compositor.cpp` must draw the same looks: change both together.
- `frontend/src/model/ops.ts` mirrors core operations for demo projects, `frontend/src/backend/terminal.ts` mirrors their flags, and `frontend/src/model/catalog.ts` mirrors `internal/project/looks.go`. Keep them in step with the Go code.
- Large files live in `%LOCALAPPDATA%\PKV-AI-Studio`; `frontend/node_modules` is a junction to it.
- Stay under the disk budget: about 8 GB was free on C:.
- llvm-mingw stands in for MSVC and the Windows SDK named in the specification because disk space is short. FFmpeg is the LGPL shared build.

## Measured on this PC (i5-1135G7, 1080p30, QSV)

The 34 s demo exports in 17 to 20 s including verification (50 s before vector code, measured alternately). The engine alone: demo 75 to 79 fps (was 22), a 24 s test with every effect and transition 38 fps (was 14 to 16), demo without AVX2 45 fps, about 320 to 340 MB peak. Timings on this laptop vary by a third or more with heat and other programs, so compare builds alternately.

Drawing is still the limit, mainly in clips with blur, rotation or masks; rotated, masked and pixelated pictures are still drawn by scalar code.

## Next task

Direct3D 11 drawing with HLSL and hardware decoding behind the same `Compositor` contract, keeping the CPU path as fallback. Then subtitle files (SRT, VTT), the OpenAPI file and the SDKs.

Commands are in [README.md](README.md).
