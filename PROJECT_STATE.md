# PKV AI Studio development checkpoint

- **Branch:** `develop`, not pushed. Version 0.1.0-alpha.1 (see [CHANGELOG.md](CHANGELOG.md)). Latest work: render matrix, project recovery, installer rollback, release package.
- **Last verified (2026-12-13):** `go vet`; `go test -count=1 ./...`, 53 top-level tests in 11 packages, all pass (includes real exports); `kernels-test`; frontend typecheck and build; `scripts/build.ps1` and `scripts/package.ps1`; install, upgrade, failed upgrade with a locked file, and uninstall of the packaged setup in an isolated folder; the portable ZIP unpacked and used for an export; the desktop app at 9 window sizes in both themes.

## Done

- **Go core:** schema v2 with v1 migration, rational frame rates, frame snapping, atomic operation batches, revision checks, dry run, on-disk undo and redo, file locks. `internal/edit` is the single operation registry; CLI flags, MCP tools and the API derive from it.
- **Operations:** settings, media import/relink/remove, tracks, clip add/move/trim/split/slip/speed/delete with ripple, `clip.ramp`, `clip.reverse`, `clip.freeze`, `clip.group`, `clip.shift`, `clip.detach`, `clip.normalize`, `clip.insert`, `clip.update`, `text.add`, `effect.*`, `look.apply`, `transition.*`, `keyframe.*`, `captions.import` (SRT or VTT, as a file or text), `track.audio` and `marker.*` with beat detection.
- **Looks:** `internal/project/looks.go` defines the effects, transitions, numeric properties, masks, easing and text styles a project can hold. Text, caption and adjustment tracks are stored too.
- **`pkv-video`, `pkv-mcp` (stdio), `pkv-server`** (loopback, bearer token, Host/Origin checks).
- **Hardware detection:** real test encodes through the FFmpeg executable. `h264_qsv` and `hevc_qsv` pass on this PC; AV1 QSV, NVENC and AMF are unavailable.
- **Render engine (`native-engine/`, C++20):** linked to the FFmpeg 9.1 libraries. `pkv_engine.dll` has a versioned C ABI; Go uses it through the isolated worker `pkv-render.exe` (one job as JSON on stdin, progress on stdout). Drawing with Direct3D 11 or the CPU: all layers, keyframes, masks, effects with adjustable strength, transitions, speed ramps, reverse and freeze; DirectWrite text, checked with Sinhala; audio mix with per-track EQ, compressor, ducking and gain, fades, pitch-preserving speed and limiter; H.264 and HEVC through Quick Sync or software, AAC.
- **GPU path:** 8-bit 4:2:0 video is decoded by D3D11VA into textures, drawn by HLSL shaders and handed to Quick Sync as shared surfaces, with no copy through CPU memory. There is one copy inside the GPU, because the driver refuses a render target array for the encoder's pool. Titles, stills, HDR, 10-bit and alpha media are prepared by the CPU and uploaded. Other encoders read the drawn NV12 back. Any GPU failure repeats the job on the CPU (checked with injected failures); `--renderer d3d11` shows the error instead. Exports report `cpu`, `d3d11` or `d3d11-shared`.
- **Exports (`internal/render`):** planning, encoder fallback, cancel, verification, safe file names, one-at-a-time queue. Available in the CLI, API, MCP and the Export dialog.
- **Interface (`frontend/`):** toolbar and menus, library sections, inspector with colour, masks, keyframe curve and speed ramp editors, audio mixer with meters, Canvas timeline (multi-select, groups, snapping, ripple, markers, waveforms, thumbnails), command terminal, dialogs, shortcuts, two themes. Drags change only the screen and commit one operation at the end. Paused frames come from the engine; playback is drawn in the browser.
- **Looks:** 45 ready-made looks in `internal/project/presets.json`, used by the core and the interface. Their 84 thumbnails were drawn by the engine (`scripts/make-thumbnails.mjs`).
- **AI assistant (`internal/assistant`):** Ollama, OpenAI-compatible services and Claude. The model answers with a JSON plan; the core checks it by dry run, gives up to three attempts, and changes nothing until the person approves. A plan is one revision, so one undo removes it. Keys are encrypted with DPAPI. Claude requests allow a server-side fallback model.
- **Proxies (`internal/proxy`):** 540p copies of videos above 720p for playback only, one at a time, 2 GB limit.
- **Desktop app (`cmd/pkv-studio`):** WebView2 window with the core and the built interface inside. go-webview2 is used in place of Wails, whose asset server buffers whole responses and so cannot stream long video. Loopback only, port 47823.
- **Package:** `scripts/package.ps1` makes `PKV-AI-Studio-Setup.exe` (per user, no administrator rights, with uninstaller), a portable ZIP, `SHA256SUMS.txt`, license notices, README and changelog. Version resources on the app and the setup. Upgrades move the earlier files aside and restore them if any new file fails (tested with a locked DLL). Uninstall removes files, shortcuts, the registry entry and its temporary copy; after a second question it also deletes settings, AI keys, caches and proxies (`-remove-data` when silent), never projects.
- **Recovery:** every save also writes `<project>.history/latest.json`. `store.Recover` restores a project that no longer reads from that copy, else from the newest readable undo step, and keeps the damaged file as `<project>.damaged-<time>`. Available as `pkv-video project recover`, MCP `project_recover`, `POST /api/projects/{name}/recover`, and a Restore button in the Welcome screen, where damaged projects are listed. Leftover temporary files of killed saves and exports older than an hour are removed. Exports stop at once when the disk lacks room for the estimated file plus 256 MB.

## Not done

- **Assistant:** it does not use the providers' own tool calling. Only the local `qwen3.5:4b` was tested: it needs minutes per plan on this PC and can leave out part of a request. Claude and OpenAI-compatible services are tested only against stand-in servers, for want of keys.
- **MCP with Claude Code:** it connected and listed all 53 tools, but ran no task: its sign-in on this PC has expired. Run `claude`, sign in, and repeat the task.
- Speech recognition, media analysis, noise reduction, optical flow, a general motion blur effect (only the whip transition blurs with movement), nested sequences.
- Playback in the preview is an approximation of the export; pause to see the engine's frame.
- Strong film grain loses detail in H.264 at the present bit rates (25 dB PSNR against the drawn frame, 37 dB for ordinary frames).
- Sound of sped-up and ramped clips is on average 12 to 21 ms early; at normal speed the error is below 1 ms and in slow motion below 8 ms on average.
- Smart and incremental rendering, render cache. Intel Iris Xe is the only GPU tested; a real device loss was not tested.
- Software HEVC is slow (about 4 fps at 1080p, 1 fps at 4K): the AVX code of kvazaar crashes in this FFmpeg build, so it is turned off.
- WebM, AV1 and audio-only export. NVENC and AMF are tried but could not be tested here. HDR sources are untested.
- SDKs, OpenAPI file, CI, SQLite. The installer is not signed, so Windows SmartScreen will warn.
- Dropping files was tested with the browser's drag events, not with a hand-made drag from Explorer.
- At 150% scaling on 1280x720 and 1366x768 screens (853x480 and 911x512 points) the panels are crowded: the left rail and the track list need scrolling, the project panel's labels wrap, and the preview is small. No control is unreachable and the page itself never scrolls. 1920x1080 at every scaling and all sizes at 100% fit.
- Roll and slide edits.

## Decisions

- `native-engine/src/kernels.cpp` holds the row operations, each in portable and AVX2 form chosen at run time (`PKV_NO_SIMD=1` forces portable). Both must give identical bytes: build and run the CMake target `kernels-test` after changing one.
- `frontend/src/preview/compositor.ts` draws playback only and is never used for export. `compositor.ts`, `native-engine/src/compositor.cpp` and `native-engine/src/gpu.cpp` with `shaders/pkv.hlsl` must draw the same looks: change them together. `scene.cpp` holds what both engine backends share.
- Single frames are drawn by the CPU unless `renderer` is `d3d11`: starting the GPU is not worth it for one picture.
- `frontend/src/model/ops.ts` mirrors core operations for demo projects, `frontend/src/backend/terminal.ts` mirrors their flags, and `frontend/src/model/catalog.ts` and `propLimits` in `types.ts` mirror `internal/project/looks.go`. Keep them in step with the Go code.
- Large files live in `%LOCALAPPDATA%\PKV-AI-Studio`; `frontend/node_modules` is a junction to it.
- Stay under the disk budget: about 3 GB was free on C:.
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

GPU and CPU frames of the film agree at 53 to 54 dB PSNR, largest difference 15 of 255. Projects made before this work draw bit-identically to commit `be105f8` on both backends.

The 60 s film (12 video clips, 3 video layers, grade, titles, 25 sounds and captions) exports in 29 to 33 s with the GPU and 45 s with the CPU, both encoded by Quick Sync.

Playback of a 4K HEVC proxy: 121 frames in 4 s, none dropped. Making that proxy took 9.9 s for 20 s of video.

- AI plan, "Add a vignette effect to the first video clip.", Ollama qwen3.5:4b on CPU, same project:
  before 290 s and 7970 tokens (whole project JSON and every operation);
  after 122 s, 3164 tokens in, 51 out, 8 operations offered, 1 attempt (reading the prompt 100 s, 5.0 tokens/s).
  Applied as one revision; undo restored the timeline (same clip counts and JSON length, 8211). Quick Edit makes the same plan in milliseconds, no model.

### Render matrix (2026-12-13)

"Island Journey", 0 to 4 s (120 frames: 3 video layers, adjustment layer, English title and captions, 3 audio tracks), and a 1080x1920 copy. Every file checked by the export check and FFprobe: right size, 30/1, 120 frames, yuv420p, AAC 48 kHz stereo, 4.000 s. PSNR: frame 60 against the PNG the engine draws for 2 s, before encoding.

| Size | H.264 QSV | H.264 OpenH264 | HEVC QSV | HEVC kvazaar |
| --- | --- | --- | --- | --- |
| 1280x720 | 2.3 s, 40.0 dB | 2.5 s, 39.3 dB | 2.6 s, 39.9 dB | 14.9 s, 39.3 dB |
| 1920x1080 | 3.6 s, 41.1 dB | 4.1 s, 40.5 dB | 4.2 s, 41.1 dB | 32.5 s, 40.6 dB |
| 2560x1440 | 4.7 s, 41.8 dB | 6.5 s, 41.2 dB | 5.2 s, 41.7 dB | 58.6 s, 41.2 dB |
| 3840x2160 | 8.6 s, 42.7 dB | 12.2 s, 42.2 dB | 10.2 s, 42.6 dB | 123.8 s, 42.2 dB |
| 1080x1920 | 3.7 s, 45.4 dB | 3.8 s, 43.1 dB | 3.7 s, 45.3 dB | 18.8 s, 44.3 dB |

QSV runs draw with shared D3D11 surfaces, software encoders with D3D11 and a copy. HEVC files are 30 to 60% smaller than H.264 at the same setting. Found and fixed: kvazaar wrote open GOPs, so a seek just before its second keyframe (2.13 s) skipped to the keyframe; it now writes closed GOPs. The Sinhala title (ශ්‍රී ලංකාව) shapes correctly in portrait. Landscape footage in a portrait project is letterboxed; there is no automatic reframing.

## MCP clients

| Client | Result |
| --- | --- |
| In-process test client | Passes in `go test ./internal/mcpserver` |
| Codex CLI 0.172.0 | Full task through tools only: project, media, tracks, title, effect, transition, keyframes, ramp, SRT file, frame, export. The 9 s MP4 was checked separately with FFprobe: 270 frames, 1280x720, H.264 and AAC |
| Claude Code 2.1.340 | Connected, 53 tools found. No task run: sign-in expired |

## Release 0.1.0-alpha.1

Files in `%LOCALAPPDATA%\PKV-AI-Studio\Release`: `PKV-AI-Studio-Setup.exe` (98.2 MB), `PKV-AI-Studio-Portable.zip` (94.9 MB), `SHA256SUMS.txt`. The ZIP's hash changes on every packaging because it stores file times. Demo project and its 60 s export: `%LOCALAPPDATA%\PKV-AI-Studio\Demo`. Not production ready: unsigned, AI providers other than Ollama untested with real services, Claude Code MCP task not run.

## Next task

Repeat the MCP task with Claude Code, then the OpenAPI file and the SDKs, then speech recognition.

Commands are in [README.md](README.md).
