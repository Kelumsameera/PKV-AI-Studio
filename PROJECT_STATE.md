# PKV AI Studio development checkpoint

- **Branch:** `develop`. Core: `4471f41`. The interface is the commit after it ("Add desktop editing interface").
- **Last verified (2026-12-12):** `go vet`, `go test ./...`, frontend typecheck and build. The interface was checked in Chromium at 1440x900 and 1100x700, dark and light.

## Done

- **Go core:** schema v2 with v1 migration, rational frame rates, frame snapping, atomic operation batches, revision checks, dry run, on-disk undo and redo, file locks. `internal/edit` is the single operation registry; CLI flags, MCP tools and the API derive from it.
- **Operations:** settings, media import/relink/remove, tracks, and clip add/move/trim/split/slip/speed/delete with ripple.
- **`pkv-video`, `pkv-mcp` (stdio), `pkv-server`** (loopback, bearer token, Host/Origin checks).
- **Hardware detection:** real test encodes through the FFmpeg executable. `h264_qsv` and `hevc_qsv` pass on this PC; AV1 QSV, NVENC and AMF are unavailable.
- **Interface (`frontend/`):** toolbar and menus, 11 library sections, browser preview, inspector, Canvas timeline, assistant panel, PKV command terminal, 12 dialogs, templates, shortcuts, themes.

## Not done

- Native C++ engine, rendering, export, GPU work, proxies and caches. Export only queues settings.
- Core storage for titles, looks, effects, transitions, keyframes, masks, volume and captions. They work only in browser demo projects; saved projects refuse them.
- AI providers, speech recognition, media analysis. The assistant uses fixed keyword rules (`frontend/src/dev/planner.ts`) and says so.
- SDKs, OpenAPI file, Wails shell, installer, CI, SQLite.
- Playback frame rate of the interface is unmeasured: the test pane throttled all pages to about 1 fps.

## Decisions

- `frontend/src/preview/compositor.ts` and `frontend/src/dev/` are the development adapter. The native engine replaces them; they are never used for export.
- `frontend/src/model/ops.ts` mirrors core operations for demo projects, and `frontend/src/backend/terminal.ts` mirrors their flags. Keep both in step with `internal/edit`.
- Large files live in `%LOCALAPPDATA%\PKV-AI-Studio`; `frontend/node_modules` is a junction to it.
- Stay under the disk budget: about 9.5 GB was free on C:.

## Blocker

No C++ compiler, CMake, Ninja or FFmpeg development libraries are installed. Proposed small set: llvm-mingw, an LGPL shared FFmpeg 9.1 build, and CMake and Ninja from pip, about 260 MiB of downloads into `%LOCALAPPDATA%\PKV-AI-Studio\Dependencies`. The specification names MSVC and the Windows SDK; llvm-mingw is the smaller substitute while disk space is short.

## Next task

Set up the toolchain, compile and link a minimal FFmpeg probe, then build the CPU render backend and C ABI. Without a toolchain: add effects, transitions, keyframes, text and audio properties to the core schema and `internal/edit`.

Commands are in [README.md](README.md).
