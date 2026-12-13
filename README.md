# PKV AI Studio

AI-native Windows video editor by PKV TECHNOLOGIES, in development. People and AI agents edit the same projects through one Go core. Exports are drawn and encoded by a native C++ engine. See [PROJECT_STATE.md](PROJECT_STATE.md) for what works.

## Install

Run `PKV-AI-Studio-Setup.exe`, or unpack the portable ZIP and start `PKV-AI-Studio.exe`. Neither needs Node.js, Go or FFmpeg. The installer is not signed, so Windows may warn. Windows 11 already has the WebView2 runtime the window needs. Projects are kept in `%LOCALAPPDATA%\PKV-AI-Studio\Projects` and stay there when the program is uninstalled. Uninstall from Windows Settings, Apps; it asks whether to also delete settings, AI keys, caches and proxies, and never deletes projects. Running a newer installer upgrades in place; if a file cannot be replaced, the earlier version is kept unchanged. Compare the files with `SHA256SUMS.txt` before running them. Requirements and known limitations are in [CHANGELOG.md](CHANGELOG.md).

If a project no longer opens, choose Restore next to it in the Welcome screen, or run `pkv-video project recover <project>`. Every save keeps a copy in the project's `.history` folder, and the damaged file is kept beside the restored one.

## Build

Needs Go 1.26 or later and Node.js 22 or later. Output goes to `%LOCALAPPDATA%\PKV-AI-Studio`, outside OneDrive.

```powershell
powershell -File scripts\setup-frontend.ps1
powershell -File scripts\setup-toolchain.ps1
powershell -File scripts\build.ps1
```

`setup-toolchain.ps1` downloads the C++ compiler, CMake, Ninja and the LGPL FFmpeg libraries with checked hashes; run it once. `build.ps1` builds the render engine and the Go programs.

Start the desktop app:

```powershell
& "$env:LOCALAPPDATA\PKV-AI-Studio\Build\PKV-AI-Studio.exe"
```

Make the installer and the portable ZIP in `%LOCALAPPDATA%\PKV-AI-Studio\Release`:

```powershell
powershell -File scripts\package.ps1
```

For work on the interface, run the server and Vite in two terminals and open http://127.0.0.1:5173:

```powershell
& "$env:LOCALAPPDATA\PKV-AI-Studio\Build\pkv-server.exe"
```

```powershell
cd frontend; npm.cmd run dev
```

Remake the demo footage with `python scripts/make-demo-assets.py` (NumPy, Pillow, FFmpeg). Build and export the one-minute demo film with `python scripts/make-demo-project.py`; it goes to `%LOCALAPPDATA%\PKV-AI-Studio\Demo`.

## AI assistant

Press Ctrl+K and choose a provider under Tools, AI providers: Ollama on this computer, Claude, or any OpenAI-compatible service. The model proposes a plan; nothing changes until you approve it, and one undo takes it back. With a cloud provider, the timeline and your request are sent to that service; media files are not.

The panel has three modes:

- **Quick Edit** needs no model. Fixed rules turn requests such as "add a vignette to the first clip" or "slow motion on all clips" into edits at once, and list the parts of the request they could not do.
- **AI Smart Edit** sends the model a short outline of the project and only the operations the request seems to need.
- **AI Cinematic Director** first measures cuts, motion, brightness and loudness in the footage, then offers the model every operation.

Each provider can set its own context size, answer length and time limit under Limits. With Ollama the model is loaded when the panel opens, and the plan shows load, reading and writing times.

## Command line

`pkv-video` edits project files directly. Add `--json` for machine-readable output and `--help` to any command for its flags. Times are integer microseconds.

```powershell
pkv-video project create demo.json --name "Demo"
pkv-video script operations
pkv-video script execute demo.json edits.json
pkv-video track add demo.json --id titles --kind text
pkv-video text add demo.json --track-id titles --content "ආයුබෝවන්" --animation rise
pkv-video effect list
pkv-video keyframe properties
pkv-video look list
pkv-video captions import demo.json subtitles.srt
pkv-video preview frame demo.json --at-us 1000000 --output frame.png
pkv-video render demo.json --output demo.mp4 --resolution 1080p --encoder auto
pkv-video export verify demo.mp4
pkv-video hardware detect
```

`render` writes H.264 or HEVC with AAC audio to MP4 or MOV. Automatic mode uses the first hardware encoder that works, then software. `--renderer auto` draws with Direct3D 11 if it works, otherwise with the CPU; `cpu` and `d3d11` force one. Every export is decoded and checked before it gets its final name, and existing files are kept unless `--overwrite` is given.

## MCP

`pkv-mcp` is a stdio server that exposes every core operation. It opens only projects and media inside its workspace, plus folders given with `--media-dir`. Agents can look at a frame with `frame_render`, and export with `render_start` and `render_status` into the workspace's `exports` folder.

```powershell
claude mcp add pkv-ai-studio -- "$env:LOCALAPPDATA\PKV-AI-Studio\Build\pkv-mcp.exe" --workspace "$env:LOCALAPPDATA\PKV-AI-Studio\Projects"
codex mcp add pkv-ai-studio -- "$env:LOCALAPPDATA\PKV-AI-Studio\Build\pkv-mcp.exe" --workspace "$env:LOCALAPPDATA\PKV-AI-Studio\Projects"
```

Codex CLI completed an edit and export through this server. Claude Code connects and finds the tools, but has not run a full task yet.

## Local API

`pkv-server` listens on 127.0.0.1:7823 and needs the bearer token in `%LOCALAPPDATA%\PKV-AI-Studio\api-token`. The Vite proxy adds it, so the token never reaches browser code.

## Checks

```powershell
go vet ./...; go test ./...
cd frontend; npm.cmd run typecheck; npm.cmd run build
```
