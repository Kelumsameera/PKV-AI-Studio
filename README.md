# PKV AI Studio

Windows video editing application in development. See [PROJECT_STATE.md](PROJECT_STATE.md) for the current checkpoint.

## Local CLI

Run from the repository with PowerShell. These commands put the Go build cache and sample project outside OneDrive.

```powershell
$pkvData = Join-Path $env:LOCALAPPDATA 'PKV-AI-Studio'
New-Item -ItemType Directory -Force $pkvData | Out-Null
$env:GOCACHE = Join-Path $pkvData 'go-cache'
$sample = Join-Path $pkvData 'example.json'
go run ./cmd/pkv project new 'Example' | Set-Content -Encoding ASCII $sample
go run ./cmd/pkv project validate $sample
go test ./...
```

Version 1 project files can include an optional timeline with ordered tracks and clips. Clip positions use integer microseconds. The timeline contract is provisional pending the original master specification.
