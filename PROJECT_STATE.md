# PKV AI Studio development checkpoint

- **Branch:** `develop`. Core `4471f41`, interface `880b25d`, then "Store titles, looks and keyframes in the core".
- **Last verified (2026-12-12):** `go vet`, `go test ./...`, frontend typecheck and build. The interface was checked in Chromium at 1440x900 and 1100x700, dark and light.

## Done

- **Go core:** schema v2 with v1 migration, rational frame rates, frame snapping, atomic operation batches, revision checks, dry run, on-disk undo and redo, file locks. `internal/edit` is the single operation registry; CLI flags, MCP tools and the API derive from it.
- **Operations:** settings, media import/relink/remove, tracks, clip add/move/trim/split/slip/speed/delete with ripple, plus `clip.insert`, `clip.update`, `text.add`, `effect.*`, `transition.*` and `keyframe.*`.
- **Looks:** `internal/project/looks.go` defines the effects, transitions, numeric properties, masks, easing and text styles a project can hold. Text, caption and adjustment tracks are stored too.
- **`pkv-video`, `pkv-mcp` (stdio), `pkv-server`** (loopback, bearer token, Host/Origin checks).
- **Hardware detection:** real test encodes through the FFmpeg executable. `h264_qsv` and `hevc_qsv` pass on this PC; AV1 QSV, NVENC and AMF are unavailable.
- **Interface (`frontend/`):** toolbar and menus, 11 library sections, browser preview, inspector, Canvas timeline, assistant panel, PKV command terminal, 12 dialogs, templates, shortcuts, themes. A demo can be saved as a project file, slider drags become one saved edit, and edits made by the CLI or an agent appear within about three seconds.

## Not done

- Native C++ engine, rendering, export, GPU work, proxies and caches. Export only queues settings.
- AI providers, speech recognition, media analysis. The assistant uses fixed keyword rules (`frontend/src/dev/planner.ts`) and says so.
- SDKs, OpenAPI file, Wails shell, installer, CI, SQLite.
- Playback frame rate of the interface is unmeasured: the test pane throttled all pages to about 1 fps.

## Decisions

- `frontend/src/preview/compositor.ts` and `frontend/src/dev/` are the development adapter. The native engine replaces them; they are never used for export.
- `frontend/src/model/ops.ts` mirrors core operations for demo projects, `frontend/src/backend/terminal.ts` mirrors their flags, and `frontend/src/model/catalog.ts` mirrors `internal/project/looks.go`. Keep them in step with the Go code.
- Large files live in `%LOCALAPPDATA%\PKV-AI-Studio`; `frontend/node_modules` is a junction to it.
- Stay under the disk budget: about 9.5 GB was free on C:.

## Blocker

No C++ compiler, CMake, Ninja or FFmpeg development libraries are installed. Proposed small set: llvm-mingw, an LGPL shared FFmpeg 9.1 build, and CMake and Ninja from pip, about 260 MiB of downloads into `%LOCALAPPDATA%\PKV-AI-Studio\Dependencies`. The specification names MSVC and the Windows SDK; llvm-mingw is the smaller substitute while disk space is short.

## Next task

Set up the toolchain, compile and link a minimal FFmpeg probe, then build the CPU render backend and C ABI. Without a toolchain: subtitle import and export (SRT, VTT), track markers, the OpenAPI file and the SDKs.

Commands are in [README.md](README.md).
