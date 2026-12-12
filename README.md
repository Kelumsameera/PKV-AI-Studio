# PKV AI Studio

AI-native Windows video editor by PKV TECHNOLOGIES, in development. People and AI agents edit the same projects through one Go core. Rendering and export do not exist yet. See [PROJECT_STATE.md](PROJECT_STATE.md) for what works.

## Run the interface

Needs Go 1.26 or later, Node.js 22 or later and FFmpeg (`ffprobe`) on PATH. Build output and packages go to `%LOCALAPPDATA%\PKV-AI-Studio`, outside OneDrive.

```powershell
powershell -File scripts\setup-frontend.ps1
go build -o "$env:LOCALAPPDATA\PKV-AI-Studio\Build\" ./cmd/...
```

Then, in two terminals:

```powershell
& "$env:LOCALAPPDATA\PKV-AI-Studio\Build\pkv-server.exe"
```

```powershell
cd frontend; npm.cmd run dev
```

Open http://127.0.0.1:5173. The demo project also works without `pkv-server`; saved projects and hardware checks need it. Node.js is used only to build and serve the interface during development.

Regenerate the demo footage and sound with `python scripts/make-demo-assets.py` (NumPy, Pillow and FFmpeg).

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
pkv-video hardware detect
```

## MCP

`pkv-mcp` is a stdio server that exposes every core operation. It opens only projects and media inside its workspace, plus folders given with `--media-dir`.

```powershell
claude mcp add pkv-ai-studio -- "$env:LOCALAPPDATA\PKV-AI-Studio\Build\pkv-mcp.exe" --workspace "$env:LOCALAPPDATA\PKV-AI-Studio\Projects"
codex mcp add pkv-ai-studio -- "$env:LOCALAPPDATA\PKV-AI-Studio\Build\pkv-mcp.exe" --workspace "$env:LOCALAPPDATA\PKV-AI-Studio\Projects"
```

These registrations have not been tested with either client yet; the server is tested with an in-process MCP client.

## Local API

`pkv-server` listens on 127.0.0.1:7823 and needs the bearer token in `%LOCALAPPDATA%\PKV-AI-Studio\api-token`. The Vite proxy adds it, so the token never reaches browser code.

## Checks

```powershell
go vet ./...; go test ./...
cd frontend; npm.cmd run typecheck; npm.cmd run build
```
