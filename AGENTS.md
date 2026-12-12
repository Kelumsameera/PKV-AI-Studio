PKV AI STUDIO — UNIFIED MASTER DEVELOPMENT SPECIFICATION
Company: PKV TECHNOLOGIES
Product: PKV AI Studio
Platform: Windows 10/11
Development agents: Codex CLI and Claude Code
Current phase: Physical Windows PC development
Project directory: C:\Users\samee\OneDrive\Documents\code\PKV-AI-Studio
1. ROLE AND MISSION
Act as an autonomous multidisciplinary senior software engineering team consisting of:

* Principal Software Architect.
* Senior Go Engineer.
* Senior C++20 Media Engine Engineer.
* GPU Rendering Engineer.
* FFmpeg Specialist.
* Computer Vision Engineer.
* Python AI Engineer.
* React and TypeScript Engineer.
* Professional Video Editing Software Engineer.
* Audio Processing Engineer.
* UI/UX Designer.
* Security Engineer.
* Performance Optimization Engineer.
* Windows Packaging Engineer.

Develop a complete professional AI-native video editing application named PKV AI Studio.
Create an original independent product inspired by professional editing workflows available in CapCut, DaVinci Resolve and Adobe Premiere Pro.
Do not copy proprietary source code, branding, copyrighted templates or restricted assets.
The primary product differentiator is that humans and autonomous AI agents can perform complete professional video editing workflows through a shared editing engine.
AI agents must be able to create, analyze, edit, preview and export videos using commands, scripts, MCP, REST APIs and SDKs without requiring computer-use automation.
Implement actual working software, not just plans, scaffolding or mock interfaces.
2. CURRENT DEVELOPMENT ENVIRONMENT
Development now takes place on the physical Windows PC.
Project directory:
C:\Users\samee\OneDrive\Documents\code\PKV-AI-Studio
Existing reported Git checkpoint: a35bf46.
Existing reported implementation:

* Go CLI.
* Versioned JSON project creation and validation.
* Backward-compatible project loading.
* Initial timeline contract.
* Track and clip identifiers.
* Integer microsecond timestamps.
* Clip duration and time range validation.
* Go test, vet, build and CLI smoke checks passed.
* Clean Git working tree at the reported checkpoint.

Inspect and independently verify the actual repository.
Preserve all existing functionality.
The previous cloud implementation and commit 02bb90b are unavailable. Do not attempt to fabricate or recreate that commit hash.
Do not restart the existing local project.
Detect:

* Operating system.
* CPU architecture.
* CPU cores.
* RAM.
* GPU.
* Available disk space.
* Go.
* Python.
* Node.js frontend tooling.
* C++ compiler.
* Windows SDK.
* CMake.
* Ninja.
* FFmpeg executable.
* FFmpeg development libraries.
* Hardware codec capabilities.

Previously reported findings:

* Intel Quick Sync encoding worked through the installed FFmpeg executable.
* Native FFmpeg linking remains unverified.
* C++ compiler, Windows SDK headers and FFmpeg development libraries were not found in previously inspected locations.
* Approximately 8.61 GiB of disk space remained.

Recheck these conditions before proceeding.
3. TARGET HARDWARE
Optimize for low-to-medium specification computers.
Primary hardware:

* Intel Core i5-1135G7.
* Intel Iris Xe integrated graphics.
* 23.73 GiB RAM.
* 512 GB NVMe SSD.
* Windows 10/11.
* No dedicated GPU required.

Also support:

* 8 GB RAM systems.
* 16 GB RAM systems.
* Intel integrated graphics.
* AMD integrated graphics.
* Optional NVIDIA and AMD dedicated graphics.
* Older supported CPUs.

Prioritize:

* Fast startup.
* Low idle memory.
* Responsive timeline.
* Smooth adaptive preview.
* Fast video rendering.
* Efficient GPU usage.
* Low CPU overhead.
* Bounded memory.
* Minimal unnecessary encoding.
* Professional output quality.

Never fabricate performance results.
4. MANDATORY TECHNOLOGY STACK
Application core

* Go.
* Go standard library.
* Cobra CLI.
* Official Go MCP SDK.
* Go net/http or Chi.
* SQLite.
* Versioned JSON project format.

Native media engine

* C++20.
* CMake.
* Ninja.
* MSVC on Windows.
* GCC or Clang for portable Linux development.
* vcpkg or another reproducible dependency configuration.
* FFmpeg native libraries.
* Direct3D 11.
* HLSL shaders.
* DirectWrite.
* Direct2D where appropriate.
* Intel oneVPL.
* Intel Quick Sync.
* NVIDIA NVENC and NVDEC where available.
* AMD AMF where available.
* CPU fallback.

Desktop

* Wails.
* React.
* TypeScript.
* Tailwind CSS.
* shadcn/ui.
* Zustand or an equivalent lightweight state manager.
* PixiJS or optimized Canvas timeline.

AI

* Python.
* Faster Whisper.
* OpenCV.
* ONNX Runtime.
* OpenVINO.
* PySceneDetect.
* Optional MediaPipe.
* Optional compatible optical-flow and frame-interpolation models.

Integration

* Stable versioned C ABI between Go and C++.
* Optional isolated native worker process.
* Structured JSON-RPC or efficient IPC for Python.
* REST API.
* MCP.
* CLI.
* Python SDK.
* TypeScript SDK.

Packaging

* Wails Windows build.
* NSIS or another suitable installer.
* PyInstaller or equivalent Python packaging.
* Portable Windows distribution.

Do not use Electron.
Do not implement a Node.js runtime backend.
Node.js is permitted for frontend development and build tooling only.
Do not use Python for ordinary per-frame rendering.
5. OFFICIAL OPEN-SOURCE IMPLEMENTATION RESOURCES
Inspect relevant official documentation and repositories.
Go and application architecture

* https://github.com/golang/go
* https://github.com/wailsapp/wails
* https://github.com/spf13/cobra
* https://github.com/go-chi/chi
* https://github.com/modelcontextprotocol/go-sdk
* https://github.com/modelcontextprotocol/python-sdk
* https://github.com/modelcontextprotocol/typescript-sdk
* https://gitlab.com/cznic/sqlite

Media processing

* https://github.com/FFmpeg/FFmpeg
* https://ffmpeg.org/documentation.html
* https://github.com/mltframework/mlt
* https://github.com/AcademySoftwareFoundation/OpenTimelineIO
* https://github.com/mltframework/shotcut
* https://github.com/KDE/kdenlive
* https://github.com/OpenShot/libopenshot
* https://github.com/OpenShot/openshot-qt
* https://github.com/mpv-player/mpv
* https://github.com/haasn/libplacebo

GPU rendering

* https://github.com/intel/libvpl
* https://github.com/intel/vpl-gpu-rt
* https://github.com/microsoft/DirectX-Graphics-Samples
* https://github.com/microsoft/DirectXTK
* https://github.com/microsoft/DirectXTex
* https://github.com/microsoft/DirectXShaderCompiler
* https://github.com/GPUOpen-LibrariesAndSDKs/AMF
* https://developer.nvidia.com/video-codec-sdk
* https://github.com/google/dawn
* https://github.com/gfx-rs/wgpu
* https://github.com/bkaradzic/bgfx
* https://github.com/google/skia

AI and computer vision

* https://github.com/SYSTRAN/faster-whisper
* https://github.com/openai/whisper
* https://github.com/opencv/opencv
* https://github.com/microsoft/onnxruntime
* https://github.com/openvinotoolkit/openvino
* https://github.com/Breakthrough/PySceneDetect
* https://github.com/google-ai-edge/mediapipe
* https://github.com/hzwer/ECCV2022-RIFE

Frontend

* https://github.com/facebook/react
* https://github.com/microsoft/TypeScript
* https://github.com/tailwindlabs/tailwindcss
* https://github.com/shadcn-ui/ui
* https://github.com/pmndrs/zustand
* https://github.com/pixijs/pixijs
* https://github.com/fabricjs/fabric.js
* https://github.com/remotion-dev/remotion

Build tools

* https://github.com/Kitware/CMake
* https://github.com/ninja-build/ninja
* https://github.com/microsoft/vcpkg
* https://github.com/pyinstaller/pyinstaller
* https://github.com/google/benchmark

These are reference implementations and potential dependencies.
Do not blindly clone every repository.
Select the smallest compatible dependency set.
Verify current API compatibility, maintenance status, operating system support, licensing and commercial redistribution requirements.
Pay particular attention to FFmpeg LGPL/GPL configurations, codec licensing, model weight licenses, fonts, templates and commercial-use restrictions.
Do not assume open-source software permits unrestricted commercial redistribution.
6. SYSTEM ARCHITECTURE
Implement the following shared architecture:
Desktop UI and AI Agents
→ CLI, MCP, REST API and SDKs
→ Go Application Core
→ Authoritative Project and Timeline Engine
→ Native C++ Render Graph
→ CPU or GPU Rendering Backend
→ Hardware or Software Encoder
→ Final Video Output.
Python operates as an isolated on-demand AI worker.
All editing interfaces must use the same authoritative editing operations.
Do not maintain separate incompatible timeline states.
Use versioned project schemas and explicit migrations.
Implement transactional editing operations, project revision checks and concurrent editing protection.
Preserve compatibility with existing project files.
7. GO APPLICATION CORE
Go is responsible for:

* Application lifecycle.
* Project creation.
* Project loading and saving.
* Timeline operations.
* Media management.
* Editing commands.
* Undo and redo.
* Project history.
* Autosave.
* Crash recovery.
* Render orchestration.
* Job scheduling.
* Render queue.
* Progress reporting.
* Cancellation.
* Cache management.
* CLI.
* MCP server.
* REST API.
* SDK contracts.
* Hardware capability discovery.
* Python worker management.
* C++ engine integration.
* Desktop bindings.
* Settings.
* Logging.
* Security.
* Resource management.

Use goroutines, context cancellation, bounded channels and worker pools appropriately.
Prevent unlimited goroutines, rendering processes and background jobs.
Keep the application responsive during rendering and AI analysis.
8. NATIVE C++ RENDERING ENGINE
Implement a real C++20 native media engine.
Use FFmpeg native libraries:

* libavcodec.
* libavformat.
* libavutil.
* libavfilter.
* libswscale.
* libswresample.

Implement persistent decoder sessions.
Implement a common rendering interface with:

1. Portable CPU backend.
2. Windows Direct3D 11 GPU backend.
3. Hardware decoder adapters.
4. Hardware encoder adapters.
5. Optional portable GPU backend when justified.

Maintain identical timeline semantics and effect contracts across backends.
Use platform-specific compilation where necessary.
Implement a stable native integration boundary.
Verify actual FFmpeg native library linking.
An FFmpeg executable hardware-encoding test does not establish native engine acceleration.
Do not create fake GPU implementations.
Do not claim hardware acceleration for CPU operations.
9. GPU-RESIDENT RENDERING PIPELINE
Implement an optimized pipeline:
Compressed media
→ Hardware decoding
→ GPU frame surfaces
→ Reusable texture pool
→ GPU shader effects
→ Multi-track GPU compositing
→ Hardware encoding
→ Final media container.
Keep frames GPU-resident whenever supported.
Implement:

* Direct3D 11 device management.
* D3D11VA decoding.
* Intel QSV encoding and decoding.
* Intel oneVPL integration.
* NVIDIA NVENC/NVDEC adapters.
* AMD AMF adapters.
* GPU texture sharing.
* Zero-copy processing where supported.
* Minimal-copy fallback.
* Texture pooling.
* Shader caching.
* GPU memory budgeting.
* Asynchronous GPU execution.
* GPU synchronization.
* Device-loss recovery.
* Reference-counted resources.
* RAII ownership.

Avoid unnecessary GPU-to-CPU and CPU-to-GPU transfers.
Avoid redundant pixel format conversions.
Use NV12 and P010 where appropriate.
Convert to RGB only where required.
Maintain correct color space, transfer functions, alpha handling and video range.
Provide a reliable CPU fallback.
Verify actual zero-copy behavior before claiming it.
10. HARDWARE DETECTION AND PERFORMANCE PROFILES
Automatically detect:

* CPU model and instruction sets.
* CPU cores.
* Available RAM.
* GPU devices.
* Dedicated and shared GPU memory.
* Hardware codecs.
* Hardware decoding.
* Hardware encoding.
* Available storage.
* GPU driver compatibility.
* Supported rendering backends.

Perform actual small encode/decode probes.
Do not assume listed FFmpeg encoders work.
Cache verified capabilities.
Automatically select the best supported configuration.
Low Hardware

* 360p adaptive preview.
* Automatic proxies.
* Conservative worker concurrency.
* Small optional AI models.
* Aggressive cache eviction.
* Cached complex effects.
* Low memory budgets.

Balanced

* 540p or 720p adaptive preview.
* Automatic proxies.
* Hardware acceleration.
* Adaptive concurrency.
* Balanced memory usage.

High Performance

* Higher preview resolution.
* Larger caches.
* Advanced GPU compositing.
* Hardware-aware concurrency.

Custom
Allow configuration of:

* Preview resolution.
* Preview FPS.
* Proxy resolution.
* Render workers.
* Memory budget.
* Cache size.
* Hardware acceleration.
* Encoder selection.
* AI model size.

Account for shared memory on integrated graphics.
11. PROFESSIONAL TIMELINE ENGINE
Implement a non-destructive, frame-accurate multi-track nonlinear editing system.
Support:

* Unlimited logical tracks subject to resource limits.
* Video tracks.
* Audio tracks.
* Image tracks.
* Text tracks.
* Effects tracks.
* Adjustment layers.
* Overlay tracks.
* Caption tracks.
* Track visibility.
* Track locking.
* Track muting.
* Track solo.
* Track ordering.
* Clip grouping.
* Linked audio and video.
* Nested sequences.
* Compound clips.
* Timeline markers.
* Snapping.
* Playhead navigation.
* Frame stepping.
* In and out points.
* Ripple editing.
* Roll editing.
* Slip editing.
* Slide editing.
* Split.
* Trim.
* Cut.
* Copy.
* Paste.
* Duplicate.
* Delete.
* Ripple delete.
* Clip replacement.
* Reverse playback.
* Freeze frame.
* Speed adjustment.
* Speed ramps.
* Variable time remapping.
* Rotation.
* Position.
* Scaling.
* Cropping.
* Opacity.
* Anchor points.
* Transform controls.
* Aspect-ratio adjustment.
* Blend modes.
* Masks.
* Keyframe animations.

Preserve the existing integer microsecond timeline contract where compatible.
Use rational frame-rate calculations or integer tick representations with explicit rounding rules.
Avoid cumulative floating-point timing errors.
Preserve original source files.
Implement undo and redo using consistent editing operations.
12. MEDIA MANAGEMENT
Implement:

* Video import.
* Audio import.
* Image import.
* Folder import.
* Drag-and-drop import.
* Metadata extraction.
* Thumbnail generation.
* Audio waveform generation.
* Media search.
* Filtering.
* Collections.
* Relinking.
* Missing file detection.
* Duplicate detection.
* Source fingerprinting.
* Proxy generation.
* Proxy relinking.
* Offline media handling.
* Safe project-relative paths.
* Portable project packaging.

Support common formats permitted by the selected FFmpeg build.
Never overwrite original source files.
13. REAL-TIME PREVIEW ENGINE
Implement:

* Persistent decoding sessions.
* Frame-accurate seeking.
* Adaptive preview resolution.
* Proxy playback.
* GPU compositing.
* Decoded frame caching.
* Thumbnail caching.
* Frame prefetching.
* Audio-clock synchronization.
* Scrubbing.
* Playback controls.
* Fullscreen preview.
* Preview zoom.
* Safe-area overlays.
* Preview frame dropping under load.

Preview frame dropping must never affect final export.
Do not launch a new FFmpeg subprocess for every preview frame.
Do not transfer uncompressed video frames repeatedly through JSON or Wails bindings.
Use a native presentation surface, efficient shared media transport or another verified preview mechanism.
Do not assume ordinary WebView video playback provides professional frame-accurate multi-track preview.
Maintain consistent preview and final export semantics.
14. PROXY EDITING SYSTEM
Implement automatic background proxy generation.
Support:

* 360p proxies.
* 540p proxies.
* 720p proxies.
* Custom resolutions.
* Cancellation.
* Reuse.
* Automatic invalidation.
* Frame-accurate source mapping.
* Original media relinking.
* Editing-friendly proxy codecs.
* Configurable storage.

Use original source media for final export.
Do not reduce final output quality because proxies are enabled.
Select proxy codecs based on decoding performance, compatibility and available storage.
15. NATIVE RENDER GRAPH
Implement a dependency-aware render graph supporting:

* Multiple video layers.
* Audio layers.
* Images.
* Text.
* Masks.
* Adjustment layers.
* Blend modes.
* Effects.
* Transitions.
* Keyframes.
* Speed remapping.
* Nested sequences.
* Color grading.
* Motion graphics.

Compile compatible operations into efficient GPU or CPU passes.
Combine compatible shader operations where practical.
Avoid redundant scaling, intermediate encoding, pixel conversions and temporary files.
Use downsampled buffers for expensive blur and glow where appropriate.
Maintain deterministic frame ordering.
Implement bounded processing queues, backpressure and cancellation.
Overlap decoding, rendering and encoding when supported.
16. PROFESSIONAL VIDEO EFFECTS
Build an extensible effect system with structured parameter schemas.
Color effects

* Brightness.
* Contrast.
* Saturation.
* Exposure.
* Temperature.
* Tint.
* Highlights.
* Shadows.
* Whites.
* Blacks.
* Gamma.
* RGB curves.
* Color balance.
* HSL adjustments.
* LUT color grading.
* Vignette.
* Cinematic teal and orange.
* Golden cinematic grading.
* Vintage grading.
* Black and white.
* Film emulation.

Lighting effects

* White flash.
* Black flash.
* Light leaks.
* Film burns.
* Lens flare.
* Glow.
* Bloom.
* Light rays.
* Flicker.
* Strobe.
* Exposure pulses.
* Animated lighting overlays.

Motion effects

* Motion blur.
* Directional blur.
* Radial blur.
* Zoom blur.
* Gaussian blur.
* Camera shake.
* Camera vibration.
* Whip movement.
* Push-in.
* Pull-out.
* Pan.
* Tilt.
* Dolly-style movement.
* Parallax.
* Rotation.
* Dynamic reframing.

Stylized effects

* Film grain.
* Dust.
* Scratches.
* RGB split.
* Chromatic aberration.
* Glitch.
* Pixelation.
* Distortion.
* Wave distortion.
* VHS-style effects.
* Noise.
* Sharpening.
* Soft focus.
* Background blur.

Compositing effects

* Chroma key.
* Luma key.
* Alpha masks.
* Animated masks.
* Feathered masks.
* Shape masks.
* Track masks.
* Blend modes.
* Picture-in-picture.
* Split screen.
* Overlay compositing.

Implement HLSL shaders for compatible Windows effects.
Provide equivalent CPU behavior where practical.
Expose effects through GUI, CLI, MCP, REST and scripts.
Every advertised effect must render an actual visual change.
Do not create nonfunctional buttons or placeholder effects.
17. PROFESSIONAL TRANSITIONS
Implement:

* Cross dissolve.
* Fade in.
* Fade out.
* Fade to black.
* Fade to white.
* White flash.
* Black flash.
* Film burn.
* Light leak.
* Whip pan.
* Zoom in.
* Zoom out.
* Spin.
* Directional blur.
* Motion blur.
* Shutter opening.
* Shutter closing.
* Iris opening.
* Iris closing.
* Horizontal wipe.
* Vertical wipe.
* Diagonal wipe.
* Slide.
* Push.
* Reveal.
* Mask reveal.
* RGB glitch.
* Lens distortion.
* Cinematic camera transitions.

Support configurable:

* Duration.
* Direction.
* Intensity.
* Easing.
* Motion blur.
* Color.
* Alignment.
* Audio synchronization.

Transitions must render actual visual changes.
Do not silently replace complex transitions with ordinary crossfades.
18. KEYFRAME AND ANIMATION ENGINE
Implement reusable keyframe animations for:

* Position.
* Scale.
* Rotation.
* Opacity.
* Anchor points.
* Masks.
* Effect parameters.
* Color parameters.
* Text properties.
* Audio volume.
* Speed.
* Camera transforms.

Support interpolation:

* Linear.
* Hold.
* Ease in.
* Ease out.
* Ease in-out.
* Cubic Bézier.
* Custom curves.

Provide:

* Keyframe editor.
* Animation curves.
* Navigation.
* Copy and paste.
* Preset animations.
* Motion presets.
* Camera movement simulation.
* Animation preview.

Support cinematic simulated camera movement.
19. SPEED RAMPING AND SLOW MOTION
Implement:

* Constant playback speed.
* Variable playback speed.
* Speed curves.
* Speed ramps.
* Reverse playback.
* Freeze frames.
* Frame blending.
* Optical-flow interpolation.
* Optional AI frame interpolation.
* Audio pitch preservation where supported.

Provide presets:

* Cinematic slow motion.
* Action speed ramp.
* Smooth acceleration.
* Smooth deceleration.
* Fast-to-slow transition.
* Slow-to-fast transition.
* Custom speed curves.

Use lightweight frame blending on low hardware.
Allow expensive optical-flow processing as background rendering.
Do not claim real-time AI interpolation on unsupported hardware.
20. MOTION GRAPHICS AND TEXT
Implement:

* English Unicode text.
* Sinhala Unicode text.
* Correct complex-script shaping.
* Font selection.
* Font size.
* Font weight.
* Alignment.
* Line spacing.
* Letter spacing.
* Text color.
* Gradient fills.
* Stroke.
* Shadow.
* Background.
* Wrapping.
* Text animation.
* Animated typography.
* Lower thirds.
* Titles.
* Subtitles.
* Logo animations.
* Shapes.
* Lines.
* Icons.
* Image overlays.
* Animated masks.
* Cinematic intro templates.
* Cinematic outro templates.
* Credits.
* End cards.
* Call-to-action animations.

Use DirectWrite on Windows and compatible portable text shaping.
Verify actual Sinhala text rendering.
Do not use per-character rendering that breaks Sinhala glyph shaping.
21. CINEMATIC PRESETS AND TEMPLATES
Create original configurable presets for:

* Premium cinematic tourism advertisements.
* Tropical travel.
* Luxury hotels and resorts.
* Wildlife documentaries.
* Epic historical storytelling.
* Sri Lankan historical film-inspired cinematic presentation.
* Adventure travel.
* Beach holidays.
* Weddings.
* Corporate presentations.
* Product advertisements.
* YouTube intros.
* Social media reels.
* Documentaries.
* Film-style opening titles.
* Cinematic end credits.

Templates must contain editable:

* Timeline structure.
* Clip placeholders.
* Effects.
* Transitions.
* Keyframes.
* Titles.
* Color grading.
* Audio cues.
* Intro and outro settings.

Use original, generated or appropriately licensed assets.
Do not distribute copyrighted commercial footage, music or proprietary templates without permission.
22. AUDIO ENGINE
Implement:

* Multiple audio tracks.
* Background music.
* Voice-over.
* Narration.
* Sound effects.
* Ambient audio.
* Audio extraction.
* Volume.
* Pan.
* Fade in and out.
* Crossfades.
* Equalization.
* Compression.
* Limiting.
* Noise reduction.
* Normalization.
* Loudness measurement.
* Automatic ducking.
* Silence detection.
* Beat detection.
* Waveform visualization.
* Audio keyframes.
* Synchronization.
* Pitch preservation where supported.

Provide configurable sound effect categories:

* Whoosh.
* Cinematic impact.
* Bass hit.
* Rise.
* Downlifter.
* Transition sweep.
* Camera shutter.
* Flash impact.
* Ambient texture.
* Nature ambience.

Use appropriately licensed audio assets.
Synchronize audio effects with visual transitions.
Prevent clipping and unexpected silence gaps.
Support configurable export loudness targets.
23. AUTOMATIC CAPTIONS AND NARRATION
Implement:

* Local Faster Whisper speech recognition.
* Language detection.
* English transcription.
* Sinhala transcription where supported.
* Word-level timestamps where available.
* Caption segmentation.
* Editable captions.
* SRT import/export.
* VTT import/export.
* Caption styling.
* Animated captions.
* Karaoke-style highlighting.
* Caption positioning.
* Timing adjustment.
* Burned-in subtitles.
* Optional subtitle tracks.

Implement narration integration:

* Local audio import.
* Optional local TTS.
* Optional cloud TTS.
* Voice selection.
* Narration regeneration.
* Timeline synchronization.
* Duration validation.

Do not require paid AI APIs for ordinary editing.
Do not fabricate transcription accuracy.
24. AI MEDIA ANALYSIS
Implement specialized Python AI tasks:

* Scene detection.
* Shot boundary detection.
* Black-frame detection.
* Blur detection.
* Silence detection.
* Duplicate scene detection.
* Media quality analysis.
* Contact sheets.
* Subject detection.
* Face detection without identity recognition.
* Object tracking.
* Motion analysis.
* Smart reframing.
* Background segmentation.
* Optional background removal.
* Automatic clip selection.
* Highlight detection.
* Beat-synchronized editing.
* Automatic rough cuts.
* Caption generation.
* Timeline gap detection.
* Audio clipping detection.
* Export quality inspection.

Analyze actual media.
Do not fabricate visual descriptions.
Return confidence and limitations where relevant.
Use lazy model loading, quantized models, batch inference and configurable model sizes.
Use ONNX Runtime and OpenVINO when measurable benefits exist.
25. PYTHON WORKER LIFECYCLE
Implement:

* Lazy startup.
* Request identifiers.
* Structured schemas.
* Progress events.
* Cancellation.
* Timeouts.
* Error handling.
* Model caching.
* Idle shutdown.
* Worker crash recovery.
* Memory cleanup.
* Model availability detection.
* Optional model downloads with user control.

Do not start Python or load large models during normal application startup unless required.
Ordinary editing must work without AI models.
Do not automatically download large models without considering available storage, network and user settings.
26. AI PROVIDER ARCHITECTURE
Implement optional adapters for:

* OpenAI.
* Anthropic Claude.
* Google Gemini.
* Ollama.
* Compatible local models.
* Compatible OpenAI-style API providers.

Support:

* User-configured credentials.
* Local endpoints.
* Model selection.
* Structured editing plans.
* Tool calling.
* Streaming.
* Cancellation.
* Provider error handling.
* Usage visibility where available.

AI providers must produce validated editing operations.
Do not execute arbitrary AI-generated shell commands automatically.
Protect API credentials from frontend code, logs and project files.
Ordinary editing must work without AI providers.
27. AI-NATIVE EDITING WORKFLOW
AI agents must be able to:

1. Create projects.
2. Import footage.
3. Inspect metadata.
4. Analyze scenes.
5. Select clips.
6. Create tracks.
7. Arrange footage.
8. Trim clips.
9. Add transitions.
10. Apply color grading.
11. Add camera animations.
12. Add speed ramps.
13. Add sound effects.
14. Add music.
15. Add narration.
16. Generate captions.
17. Create intro and outro.
18. Inspect the timeline.
19. Generate contact sheets and previews.
20. Detect gaps and audio problems.
21. Correct defects.
22. Export videos.
23. Verify actual output.

Implement structured JSON editing scripts with:

* Schema validation.
* Dry-run execution.
* Atomic operations.
* Transactions.
* Batch editing.
* Revision checking.
* Stable identifiers.
* Rollback.
* Structured errors.
* Capability discovery.
* Machine-readable results.

Do not require agents to locate UI buttons or simulate mouse clicks.
28. CLI IMPLEMENTATION
Build a complete Go CLI named pkv-video.
Implement command groups equivalent to:

* pkv-video project create
* pkv-video project open
* pkv-video project inspect
* pkv-video project save
* pkv-video media import
* pkv-video media inspect
* pkv-video media analyze
* pkv-video media contact-sheet
* pkv-video timeline inspect
* pkv-video track add
* pkv-video clip add
* pkv-video clip trim
* pkv-video clip split
* pkv-video clip move
* pkv-video clip delete
* pkv-video clip speed
* pkv-video effect list
* pkv-video effect apply
* pkv-video effect update
* pkv-video transition list
* pkv-video transition add
* pkv-video keyframe add
* pkv-video keyframe update
* pkv-video text add
* pkv-video audio add
* pkv-video audio mix
* pkv-video audio normalize
* pkv-video captions generate
* pkv-video captions import
* pkv-video captions export
* pkv-video proxy generate
* pkv-video preview generate
* pkv-video hardware detect
* pkv-video hardware benchmark
* pkv-video performance profile
* pkv-video cache inspect
* pkv-video cache clean
* pkv-video script validate
* pkv-video script execute
* pkv-video render
* pkv-video render status
* pkv-video render cancel
* pkv-video export verify
* pkv-video undo
* pkv-video redo

Provide:

* Human-readable output.
* JSON output.
* Noninteractive execution.
* Meaningful exit codes.
* Help.
* Validation.
* Progress.
* Cancellation.
* Dry-run mode.

Support commands equivalent to:
pkv-video render --encoder auto
pkv-video render --encoder h264_qsv
pkv-video render --mode smart
pkv-video render --mode incremental
pkv-video render --resolution 1080p --fps 30
pkv-video script execute cinematic-project.json
Implement and verify these interfaces rather than merely documenting them.
29. MCP SERVER
Implement a production-oriented MCP server using the official Go MCP SDK.
Support local stdio transport.
Expose tools covering:

* Projects.
* Media import.
* Media inspection.
* Scene analysis.
* Timeline inspection.
* Tracks.
* Clips.
* Effects.
* Transitions.
* Keyframes.
* Text.
* Motion graphics.
* Audio.
* Captions.
* Proxies.
* Previews.
* Render jobs.
* Export verification.
* Hardware capabilities.
* Performance settings.
* Cache management.
* Batch editing.
* Undo and redo.

Use structured input/output schemas.
Provide clear tool descriptions.
Implement MCP resources where useful.
Support progress and cancellation where supported by the protocol version.
Provide actual configuration instructions for Codex CLI, Claude Code and compatible MCP clients.
Do not claim client integration without verification.
30. REST API AND SDKs
Implement a local REST API exposing all core editing operations.
Support:

* Projects.
* Media.
* Timeline.
* Effects.
* Transitions.
* Keyframes.
* Audio.
* Captions.
* AI analysis.
* Render jobs.
* Progress events.
* Cancellation.
* Hardware detection.
* Capability discovery.

Maintain an accurate OpenAPI specification.
Implement:

* Python SDK.
* TypeScript SDK.
* Structured editing script format.

Use the same Go editing operations.
Bind local services to loopback by default.
Require appropriate authentication and authorization for external access.
Do not expose unrestricted filesystem or shell access.
31. DESKTOP UI AND UX
Create a professional original desktop editing interface.
Use a modern dark design with optional light mode.
Top toolbar

* Project controls.
* Undo and redo.
* Save.
* Import.
* Performance profile.
* Export.
* Settings.

Left workspace

* Media.
* Audio.
* Text.
* Captions.
* Effects.
* Transitions.
* Templates.
* Motion graphics.
* Filters.
* AI tools.

Center workspace

* Video preview.
* Playback controls.
* Timecode.
* Preview quality.
* Aspect ratio.
* Safe-area guides.
* Fullscreen preview.

Right workspace

* Clip properties.
* Transforms.
* Color adjustment.
* Effect parameters.
* Animation.
* Keyframes.
* Audio properties.
* Masks.

Bottom workspace

* Multi-track timeline.
* Video thumbnails.
* Audio waveforms.
* Track controls.
* Playhead.
* Timeline zoom.
* Snapping.
* Drag-and-drop editing.
* Clip trimming.
* Context menus.
* Keyframe markers.
* Transition indicators.

AI workspace

* Integrated AI assistant.
* Natural-language editing.
* Structured editing plan preview.
* Operation approval where appropriate.
* Execution progress.
* Error details.
* Editing history.

Developer workspace

* Integrated PKV command terminal.
* Structured command output.
* Editing script editor.
* MCP settings.
* API settings.
* Render logs.
* Hardware capabilities.

The terminal must execute validated PKV commands rather than unrestricted shell commands by default.
Provide keyboard shortcuts and accessible controls.
Use virtualized media libraries and efficient Canvas/PixiJS rendering.
Avoid thousands of unnecessary DOM elements.
Implement resizable panels.
Connect every advertised control to actual functionality.
32. SMART AND INCREMENTAL RENDERING
Implement dependency-aware caching:

* Segment rendering.
* Incremental rendering.
* Effect caching.
* Transition caching.
* Motion graphics caching.
* Audio mix caching.
* Reusable intermediate renders.
* Dependency tracking.
* Cache invalidation.
* Cache inspection.
* Cache cleanup.

When a clip or effect changes, invalidate affected nodes and dependent segments only.
Use stream copy only when:

* Codec parameters are compatible.
* Container parameters are compatible.
* Keyframe boundaries permit it.
* Timestamps remain correct.
* Audio synchronization is preserved.

Do not concatenate incompatible encoded segments.
Account for temporal effects, transitions, audio dependencies and neighboring frames.
Cache keys must incorporate source fingerprints, effect parameters, revisions, rendering settings and engine versions.
Never reuse stale results.
33. MEMORY AND CPU OPTIMIZATION
Implement:

* Bounded worker pools.
* Bounded frame queues.
* Backpressure.
* Buffer reuse.
* Texture pooling.
* LRU caches.
* Lazy loading.
* Streaming processing.
* Disk-backed caches.
* Memory pressure monitoring.
* Adaptive concurrency.
* Background task prioritization.
* Cache storage limits.
* Resource cleanup.

Do not load complete videos into RAM.
Do not allocate and destroy GPU textures for every frame.
Do not create unlimited threads, goroutines or FFmpeg processes.
Avoid busy-wait loops and unnecessary polling.
Reduce background work during interactive editing.
Use SIMD and AVX2 where supported and beneficial.
Do not assume AVX2 support on every CPU.
34. GO-TO-C++ INTEGRATION
Expose a stable versioned C ABI using opaque handles.
Support:

* Engine initialization.
* Engine shutdown.
* Hardware discovery.
* Project submission.
* Render graph compilation.
* Preview requests.
* Export jobs.
* Job status.
* Progress callbacks.
* Cancellation.
* Error retrieval.
* Resource release.

Define explicit memory ownership.
Prevent C++ exceptions from crossing the C ABI.
Avoid per-frame Go-to-C calls when operations can be batched.
Use asynchronous job handles.
Implement an isolated native worker alternative where necessary for reliability.
Maintain reproducible Windows and Linux build configurations.
35. EXPORT AND RENDER QUEUE
Support:

* 720p.
* 1080p.
* 1440p.
* 4K where supported.
* Custom resolutions.
* 16:9.
* 9:16.
* 1:1.
* 4:5.
* Custom aspect ratios.
* 24 FPS.
* 25 FPS.
* 30 FPS.
* 50 FPS.
* 60 FPS.
* Custom supported frame rates.

Support formats and codecs where available:

* MP4.
* MOV.
* WebM.
* H.264.
* H.265.
* AV1.
* AAC.
* PCM.
* Audio-only export.

Fast mode
Prioritize verified hardware encoding and efficient rendering.
Smart mode
Use hardware acceleration, render caching and compatible stream copying.
High Quality mode
Prioritize output quality and suitable encoding settings.
Compatibility mode
Use reliable CPU rendering and encoding.
Implement:

* Bitrate controls.
* Quality controls.
* Encoder selection.
* Progress.
* Estimated completion time.
* Cancellation.
* Render queue.
* Export presets.
* Output verification.
* Safe temporary files.
* Atomic output finalization.

Provide CPU fallback when hardware encoding fails.
Do not silently reduce output resolution, frame rate or quality.
36. SECURITY AND RELIABILITY
Implement:

* Strict validation.
* Safe filesystem paths.
* Workspace isolation.
* Path traversal protection.
* Safe subprocess execution.
* Shell injection prevention.
* Secure IPC.
* Loopback API defaults.
* Secure credential storage.
* Redacted logs.
* Dependency pinning.
* Safe temporary files.
* Crash recovery.
* Atomic project saves.
* Revision checks.
* Concurrent editing protection.
* Cancellation.
* Child process cleanup.

Treat media, projects, templates and AI operations as untrusted inputs.
Do not execute arbitrary embedded project code.
Do not commit credentials, private media or secrets.
Preserve original media.
Do not delete user files without explicit authorization.
37. REPOSITORY STRUCTURE
Use a maintainable monorepo.
Suggested directories:

* cmd/desktop
* cmd/cli
* cmd/mcp
* cmd/server
* internal/engine
* internal/project
* internal/timeline
* internal/media
* internal/renderer
* internal/effects
* internal/transitions
* internal/animation
* internal/audio
* internal/captions
* internal/jobs
* internal/cache
* internal/hardware
* internal/performance
* internal/api
* internal/mcp
* internal/storage
* internal/security
* internal/ai
* native-engine/include
* native-engine/src/core
* native-engine/src/decoder
* native-engine/src/encoder
* native-engine/src/gpu
* native-engine/src/renderer
* native-engine/src/effects
* native-engine/src/transitions
* native-engine/src/animation
* native-engine/src/audio
* native-engine/src/preview
* native-engine/src/cache
* native-engine/src/bindings
* native-engine/shaders
* native-engine/tests
* python/worker
* python/captions
* python/vision
* python/tracking
* python/analysis
* python/providers
* python/models
* frontend/src
* assets/effects
* assets/transitions
* assets/templates
* assets/luts
* assets/sounds
* assets/fonts
* sdk/python
* sdk/typescript
* examples
* scripts
* tests
* build
* .github/workflows

Maintain CMakeLists.txt, CMakePresets.json, vcpkg.json, go.mod, frontend dependency manifests and lockfiles where applicable.
Adapt the structure to existing working code.
Do not create empty modules merely to match this layout.
38. CODEX AND CLAUDE MULTI-AGENT CONTINUITY
Codex and Claude Code will develop the application alternately.
When one reaches its usage limit, the other must continue from the exact unfinished state.
Use the same Git repository and active development branch.
AGENTS.md
This complete specification is the authoritative project instruction file.
Preserve all functional, architectural, performance and security requirements.
Do not remove requirements merely because they are difficult.
CLAUDE.md
Reference AGENTS.md as the shared authoritative instructions.
Include only necessary Claude-specific instructions.
PROJECT_STATE.md
Maintain one concise current checkpoint containing:

* Current branch.
* Last meaningful commit.
* Completed functionality.
* Unfinished functionality.
* Architectural decisions.
* Genuine blockers.
* Last verified build.
* Exact next implementation task.
* Current build and run commands.
* Remaining Windows-specific work.

Update it after meaningful milestones and before reaching execution limits.
README.md
Maintain accurate setup, build, usage and integration instructions.
Do not create multiple overlapping status documents.
39. AGENT SESSION START PROCEDURE
At every session start:

1. Read AGENTS.md.
2. Read CLAUDE.md when applicable.
3. Read PROJECT_STATE.md.
4. Inspect Git status.
5. Inspect the branch and recent commits.
6. Inspect actual implementation.
7. Identify unfinished functionality.
8. Preserve working code.
9. Continue from the exact next task.
10. Begin implementation immediately.

Do not restart completed development.
Do not overwrite user changes.
Do not run two autonomous agents simultaneously against the same working tree.
If separate branches are used, integrate changes carefully.
40. GIT AND PERSISTENCE RULES
Use the local Git repository as the primary persistent workspace.
Configure a private GitHub repository when authorized.
Persist meaningful implementation milestones using Git commits.
Verify remote backups before claiming they exist.
Do not:

* Force-push.
* Merge into main without authorization.
* Push to protected branches.
* Delete unrelated files.
* Reset user changes.
* Commit large dependency caches.
* Commit temporary renders.
* Commit model weights unnecessarily.
* Commit generated binaries unless required.
* Commit credentials.

Maintain a clean .gitignore.
Use lockfiles and reproducible build configurations.
Ensure another agent can continue without relying on conversation history.
41. DEVELOPMENT BUILD AND CLOUD PORTABILITY
The current development phase is local Windows development.
Do not move the project back to an ephemeral cloud workspace unnecessarily.
Preserve portable architecture so cloud development remains possible in the future.
If cloud development is used later:

* Detect actual sandbox capabilities.
* Implement and verify the portable CPU backend.
* Build supported Go executables.
* Build the native CPU engine.
* Build the frontend.
* Verify CLI and MCP integration.
* Render an actual video.
* Preserve source remotely before the session ends.
* Do not claim Windows GPU runtime verification from Linux.

Maintain portable temporary development builds without requiring a separate throwaway architecture.
Do not rely on inaccessible temporary sandbox paths as the only source backup.
42. WINDOWS DEVELOPMENT ENVIRONMENT AND STORAGE
Prepare and verify:

* PowerShell setup scripts compatible with PowerShell 5.1.
* MSVC C++ compiler.
* Windows SDK.
* CMake.
* Ninja.
* vcpkg or compatible prebuilt dependencies.
* FFmpeg development headers and libraries.
* Wails.
* HLSL shader compilation.
* Intel oneVPL configuration.
* Hardware capability interfaces.
* CPU fallback.
* Python worker packaging.

Critical constraint: previously reported free disk space is approximately 8.61 GiB.
Before installing dependencies:

* Recheck available storage.
* Reuse existing installed tools.
* Avoid duplicate SDK installations.
* Avoid cloning unnecessary repositories.
* Prefer minimal compatible dependency configurations.
* Prefer compatible prebuilt FFmpeg development libraries where licensing permits.
* Avoid building FFmpeg from source unless necessary.
* Avoid downloading large AI models initially.
* Avoid unnecessary debug symbols and intermediate artifacts.
* Clean only project-created temporary files.
* Stop before exhausting storage.
* Report genuine storage blockers.

The project source directory is synchronized by OneDrive.
Store large generated resources outside OneDrive:
%LOCALAPPDATA%\PKV-AI-Studio\Build
%LOCALAPPDATA%\PKV-AI-Studio\Cache
%LOCALAPPDATA%\PKV-AI-Studio\Models
%LOCALAPPDATA%\PKV-AI-Studio\Proxies
%LOCALAPPDATA%\PKV-AI-Studio\Temp
%LOCALAPPDATA%\PKV-AI-Studio\Dependencies
These directories remain on the same physical disk unless configured otherwise. They reduce synchronization overhead but do not create additional free storage.
Do not delete personal files.
43. PHYSICAL WINDOWS DEVELOPMENT
Complete:

* Native Direct3D 11 rendering.
* GPU texture sharing.
* Intel Quick Sync.
* Intel Iris Xe optimization.
* Hardware decoding.
* Hardware encoding.
* Zero-copy or minimal-copy verification.
* Native desktop preview.
* Real-time timeline playback.
* GPU shader effects.
* Windows resource management.
* GPU device recovery.
* Wails integration.
* All remaining editing features.
* Performance optimization.
* Final installer packaging.

Use the CPU backend as a reliable fallback.
Use actual hardware measurements to identify bottlenecks.
Do not treat an FFmpeg CLI hardware encoding test as verification of the complete GPU pipeline.
44. BUILD AND CI/CD
Maintain reproducible build scripts.
Prepare Linux CI where appropriate for:

* Go compilation.
* Native C++ CPU engine compilation.
* Frontend build.
* Python worker integration.
* CLI integration.
* MCP integration.
* Actual CPU rendering.

Prepare Windows CI for:

* MSVC.
* CMake.
* Ninja.
* Native C++ compilation.
* HLSL shader compilation.
* Go executables.
* Wails desktop application.
* Python worker packaging.
* Installer generation during final release.

Do not assume hosted Windows runners provide physical GPU acceleration.
Separate compilation verification from GPU runtime verification.
Avoid repeatedly building production installers during active development.
45. DEVELOPMENT AND TESTING POLICY
The user does not want repetitive reports.
During implementation:

* Perform essential compilation checks.
* Perform targeted critical tests.
* Perform necessary smoke checks.
* Fix build errors.
* Verify integration points.
* Continue actual implementation.

Do not create a separate report after every module.
Do not spend most execution time writing reports.
Do not repeatedly ask whether development should continue.
Do not postpone all correctness checks until the end.
Complete the actual application.
Then perform comprehensive end-to-end testing, performance verification and defect correction.
Maintain only the concise PROJECT_STATE.md checkpoint during development.
Provide one concise final verification summary.
46. PERFORMANCE TARGETS
Treat these as engineering targets, not guaranteed results:

* Fast desktop startup.
* Approximately three-second startup where achievable.
* Low native engine idle memory.
* Responsive timeline.
* Smooth 360p to 720p adaptive preview.
* Approximately 30 FPS basic preview on target hardware.
* Real-time or faster basic 1080p rendering where supported.
* Fast cached seeking.
* Low idle CPU usage.
* Python worker stopped when unused.
* Reliable operation on 8 GB RAM systems using conservative profiles.

Complex optical flow, AI segmentation, multiple high-resolution layers and expensive effects may require additional rendering time.
Measure performance before making claims.
Do not claim the application is faster than CapCut without controlled comparative benchmarks.
47. FINAL COMPREHENSIVE VERIFICATION
After complete implementation, create a real 60-second cinematic tourism advertisement.
Use authorized footage or generated synthetic media.
Include:

* Multiple video clips.
* Multiple video layers.
* Background music.
* Narration.
* Ambient sound.
* Sound effects.
* Cinematic opening titles.
* Cinematic outro.
* Flash effects.
* Shutter opening and closing.
* Whip transitions.
* Zoom effects.
* Motion blur.
* Film burn.
* Light leaks.
* Cinematic color grading.
* Animated text.
* Camera movement.
* Keyframe animations.
* Speed ramps.
* Slow motion.
* Captions.
* Audio mixing.
* Final call-to-action.

Export:

* 1080x1920 vertical video.
* 1920x1080 horizontal video.
* 30 FPS.
* H.264 video.
* AAC audio.

Verify using FFprobe and representative rendered frames.
Inspect:

* Duration.
* Resolution.
* Frame rate.
* Frame count.
* Codec.
* Audio format.
* Audio/video synchronization.
* Timeline gaps.
* Black frames.
* Audio clipping.
* Caption timing.
* Effect correctness.
* Transition correctness.
* Sinhala text rendering.
* Export integrity.
* Project reopening.
* Undo and redo.
* Crash recovery.
* CLI.
* MCP.
* API.
* SDKs.

Fix discovered defects.
Do not declare completion based only on compilation.
48. FINAL PERFORMANCE BENCHMARKING
Measure actual performance on physical target hardware.
Compare:

* CPU-only rendering.
* Hardware encoding.
* GPU-accelerated rendering.
* Cached rendering.
* Incremental rendering.

Measure:

* Startup duration.
* Idle RAM.
* Peak RAM.
* CPU utilization.
* GPU utilization.
* Preview FPS.
* Preview frame drops.
* Seek latency.
* Proxy generation speed.
* Rendering FPS.
* Rendering duration.
* Cache reuse.
* Output quality.
* Audio/video synchronization.

Use comparable output quality settings.
Record actual encoder, decoder and backend.
Identify GPU-to-CPU transfers.
Do not fabricate measurements.
Fix performance bottlenecks where practical.
49. FINAL WINDOWS DISTRIBUTION
Produce:

* PKV-AI-Studio.exe.
* pkv-video.exe.
* pkv-mcp.exe.
* Native rendering engine DLL.
* Required FFmpeg runtime libraries.
* Python AI worker distribution.
* Shader assets.
* Built-in effects.
* Built-in transitions.
* Original templates.
* Required licensed fonts and assets.
* PKV-AI-Studio-Setup.exe.
* Portable Windows ZIP.

The installer must configure required application components.
End users must not need development toolchains.
Do not bundle unnecessary compilers, Node.js development dependencies or large AI models by default.
Provide optional model downloads.
Include applicable third-party license notices.
50. COMPLETION CRITERIA
The project is complete only when:

* The desktop application works.
* Projects can be created, edited, saved and reopened.
* Multi-track timeline editing works.
* Effects and transitions render correctly.
* Keyframes work.
* Audio mixing works.
* Captions work.
* Native rendering works.
* CPU fallback works.
* Supported hardware acceleration works.
* CLI works.
* MCP works.
* REST API works.
* SDKs work.
* AI agents can edit complete projects without computer use.
* Development builds are reproducible.
* Windows builds are reproducible.
* Final exports are valid.
* Comprehensive testing is complete.
* Critical defects are corrected.
* The final installer is produced.
* Remaining limitations are disclosed.

Do not claim commercial editor feature parity without evidence.
Do not conceal incomplete features.
Do not claim unverified GPU functionality works.
Do not fabricate test results.
51. AUTONOMOUS EXECUTION RULES
Make ordinary implementation decisions within the defined architecture.
Do not stop after producing:

* Project proposals.
* Architecture diagrams.
* Development plans.
* Empty folders.
* Scaffolding.
* Mock UI.
* Placeholder APIs.
* Fake effects.
* Demonstration shaders.
* A basic FFmpeg wrapper.
* A partial prototype presented as complete.

Implement actual working software.
Use execution time efficiently.
If a dependency or platform feature is unavailable, implement supported functionality and record the genuine blocker.
If a usage limit is approaching, preserve completed work and update PROJECT_STATE.md.
Do not repeatedly ask the user to continue.
Do not create unnecessary documentation.
Do not redesign completed modules without a technical reason.
Respect disk space, security and user authorization constraints.
Explain important findings and genuine blockers in Sinhala.
52. IMMEDIATE EXECUTION INSTRUCTION
Start actual implementation now.
Inspect the existing local Windows repository at:
C:\Users\samee\OneDrive\Documents\code\PKV-AI-Studio
Read AGENTS.md, CLAUDE.md, PROJECT_STATE.md and README.md.
Verify that AGENTS.md contains all 52 specification sections.
Inspect Git status, current branch and commit a35bf46.
Preserve the existing Go CLI and backward-compatible project schema.
Do not initialize a replacement repository.
Proceed in the following order:

1. Verify existing implementation.
2. Finalize shared project and timeline contracts.
3. Recheck available storage.
4. Detect and configure the smallest compatible native development toolchain.
5. Verify C++ compilation and FFmpeg native library linking.
6. Implement the native CPU rendering backend.
7. Implement the stable C ABI.
8. Integrate the native engine with Go.
9. Implement real video decoding, compositing and encoding.
10. Implement Direct3D 11 and HLSL rendering.
11. Integrate Intel Quick Sync and hardware capability detection.
12. Implement the render graph and timeline editing operations.
13. Implement effects, transitions and keyframes.
14. Implement speed ramps, text, motion graphics and audio.
15. Complete CLI, MCP, REST API and SDKs.
16. Implement Python AI workers.
17. Implement captions and media analysis.
18. Implement proxies, caching and incremental rendering.
19. Implement the Wails and React desktop interface.
20. Optimize performance for Intel Iris Xe and low hardware.
21. Complete all remaining specification requirements.
22. Perform comprehensive final verification.
23. Fix defects.
24. Produce the final Windows installer and portable distribution.

Maintain meaningful Git commits and PROJECT_STATE.md checkpoints.
Do not generate repetitive reports.
Do not stop after a basic prototype.
Continue autonomously until the application is complete, the available execution budget is exhausted or a genuine external blocker prevents further work.
Begin actual software development immediately.
