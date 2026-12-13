# Changelog

## 0.1.0-alpha.1 (2026-12-13)

First test release of PKV AI Studio by PKV TECHNOLOGIES. It is an alpha: use copies of important projects, and expect missing features and rough edges.

### What it does

- Multi-track editing of video, audio, image, text, caption and adjustment tracks, with trim, split, move, ripple delete, slip, grouping, linked audio, markers, snapping and undo history.
- Effects, colour grading, ready-made looks, transitions, keyframes with easing, speed changes, speed ramps, reverse and freeze frames.
- Titles in English and Sinhala, captions from SRT and VTT files, audio mixing with volume, pan, fades, ducking and loudness normalisation.
- Export to H.264 or HEVC with AAC in MP4 or MOV, from 720p to 4K, landscape or portrait. Intel Quick Sync encoding with Direct3D 11 drawing, and software encoding with CPU or Direct3D 11 drawing. Every export is decoded and checked before it gets its final name.
- Proxies for smooth playback of large media.
- AI assistant with three modes: Quick Edit (fixed rules, no model), AI Smart Edit and AI Cinematic Director. Providers: Ollama on this computer, Claude, or OpenAI-compatible services. Plans are shown before anything changes, and one undo removes them.
- The same editing operations through the desktop app, the `pkv-video` command line, the `pkv-mcp` MCP server and a local REST API.
- Damaged projects can be restored from their last good save; the damaged file is kept.
- Exports stop before starting when the disk is too full for them.

### System requirements

- Windows 10 or 11, 64-bit, with the WebView2 runtime (included in Windows 11).
- 8 GB of RAM; 16 GB recommended for 4K.
- A graphics card with Direct3D 11. Hardware encoding was tested only on Intel Iris Xe (Quick Sync); NVIDIA and AMD encoders are tried but untested. Without them, exports use software encoders.
- About 250 MB for the program, plus room for projects, proxies and exports.
- For the AI assistant: either Ollama with a model such as `qwen3.5:4b`, or an account with Anthropic or an OpenAI-compatible service. Ordinary editing needs neither.

### Known limitations

- The installer and programs are not code-signed. Windows SmartScreen shows "Windows protected your PC"; choose More info, then Run anyway, only if the file's SHA-256 matches `SHA256SUMS.txt`.
- Local AI on a CPU is slow: about 2 minutes for a short plan with `qwen3.5:4b` on an i5-1135G7. Small models can leave out part of a request; check the plan before applying it.
- Claude and OpenAI-compatible providers were tested against stand-in servers only. The MCP server was tested end to end with Codex CLI; Claude Code connected but has not run a full task.
- Software HEVC encoding is slow (about 4 frames per second at 1080p) because the fast code of its encoder crashes in this FFmpeg build and is turned off.
- Landscape footage in a portrait project is letterboxed; there is no automatic reframing.
- Not yet available: speech recognition, roll and slide edits, noise reduction, optical-flow slow motion, nested sequences, WebM, AV1, audio-only export, render caching and incremental rendering, the Python and TypeScript SDKs.
- Playback in the preview approximates the export; pause to see the exact frame.
- Strong film grain loses detail in H.264 at the default bit rates.
- At 150% display scaling on a 1280x720 or 1366x768 screen the window is crowded: panels need scrolling.

### Privacy

Projects, media and settings stay on this computer. With a cloud AI provider, your request and a short outline of the project are sent to that provider: file names without folders, clip times, sizes and effects, and in AI Cinematic Director mode also measured brightness, motion and loudness. No media and no folder paths are sent. AI provider keys are stored encrypted for your Windows account.

### Third-party software

FFmpeg (built under the LGPL version 3, without GPL or non-free parts), kvazaar, OpenH264 and the other components are listed with their licences in the `licenses` folder of the installed program.
