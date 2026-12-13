# Builds the render engine and the Go programs into %LOCALAPPDATA%\PKV-AI-Studio\Build.
# Run setup-toolchain.ps1 once first. Compatible with Windows PowerShell 5.1.
param([switch]$EngineOnly)
$ErrorActionPreference = 'Stop'
$repo = Split-Path $PSScriptRoot
$data = Join-Path $env:LOCALAPPDATA 'PKV-AI-Studio'
$deps = Join-Path $data 'Dependencies'
$out = Join-Path $data 'Build'
$obj = Join-Path $out 'obj\engine'
$ffmpeg = Join-Path $deps 'ffmpeg'
$cmake = Join-Path $deps 'pytools\cmake\data\bin\cmake.exe'
if (-not (Test-Path $cmake)) { throw 'The toolchain is missing; run scripts\setup-toolchain.ps1 first' }

& $cmake -S (Join-Path $repo 'native-engine') -B $obj -G Ninja '-DCMAKE_BUILD_TYPE=Release' `
    "-DCMAKE_MAKE_PROGRAM=$(Join-Path $deps 'pytools\bin\ninja.exe')" `
    "-DCMAKE_CXX_COMPILER=$(Join-Path $deps 'llvm-mingw\bin\clang++.exe')" "-DFFMPEG_ROOT=$ffmpeg"
if ($LASTEXITCODE -ne 0) { throw 'Configuring the engine failed' }
& $cmake --build $obj
if ($LASTEXITCODE -ne 0) { throw 'Building the engine failed' }

Copy-Item (Join-Path $obj 'pkv_engine.dll'), (Join-Path $obj 'pkv-render.exe') $out -Force
foreach ($pattern in 'avcodec-*', 'avfilter-*', 'avformat-*', 'avutil-*', 'swresample-*', 'swscale-*') {
    foreach ($dll in Get-ChildItem (Join-Path $ffmpeg 'bin') -Filter "$pattern.dll") {
        $to = Join-Path $out $dll.Name
        if (-not (Test-Path $to) -or (Get-Item $to).Length -ne $dll.Length -or (Get-Item $to).LastWriteTime -ne $dll.LastWriteTime) { Copy-Item $dll.FullName $to -Force }
    }
}
if (-not $EngineOnly) {
    Push-Location $repo
    try {
        & go build -o "$out\" ./cmd/pkv ./cmd/pkv-video ./cmd/pkv-mcp ./cmd/pkv-server
        if ($LASTEXITCODE -ne 0) { throw 'Building the Go programs failed' }

        # The desktop program: icon and manifest, then the built interface beside it.
        & (Join-Path $deps 'llvm-mingw\bin\x86_64-w64-mingw32-windres.exe') -O coff -I cmd\pkv-studio cmd\pkv-studio\app.rc cmd\pkv-studio\rsrc_windows_amd64.syso
        if ($LASTEXITCODE -ne 0) { throw 'Compiling the program icon failed' }
        & go build -trimpath -ldflags '-s -w -H windowsgui' -o "$out\PKV-AI-Studio.exe" ./cmd/pkv-studio
        if ($LASTEXITCODE -ne 0) { throw 'Building the desktop program failed' }
        Push-Location frontend
        try {
            & npm.cmd run build
            if ($LASTEXITCODE -ne 0) { throw 'Building the interface failed' }
        } finally { Pop-Location }
        $ui = Join-Path $out 'ui'
        if (Test-Path $ui) { Remove-Item $ui -Recurse -Force }
        Copy-Item frontend\dist $ui -Recurse
    } finally { Pop-Location }
}
Write-Output "Built into $out"
