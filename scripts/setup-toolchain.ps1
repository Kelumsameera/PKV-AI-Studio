# Installs the pinned native toolchain outside OneDrive. No administrator rights
# needed; nothing is added to PATH. Compatible with Windows PowerShell 5.1.
param([string]$Root = (Join-Path $env:LOCALAPPDATA 'PKV-AI-Studio\Dependencies'))
$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12
Add-Type -AssemblyName System.IO.Compression.FileSystem

$packages = @(
    @{ Name = 'llvm-mingw'; NeedGB = 1.6
       Url = 'https://github.com/mstorsjo/llvm-mingw/releases/download/20261202/llvm-mingw-20261202-ucrt-x86_64.zip'
       Sha256 = '89853ceeae5863c9e69b13576d0da910b586aff5b250a3a4c2951cd71b497158' },
    # LGPL shared build: no x264/x265, so it stays commercially redistributable.
    # Upstream prunes old autobuilds; on a 404, pin a newer n9.1 asset and its digest.
    @{ Name = 'ffmpeg'; NeedGB = 0.5
       Url = 'https://github.com/FFmpeg-Builds/FFmpeg-Builds/releases/download/autobuild-2026-12-12-12-49/ffmpeg-n9.1-34-g0cad0744d7-win64-lgpl-shared-9.1.zip'
       Sha256 = 'ba84bb13f26a5958c16a28be5d13cd12b7ca844c0d9310dff11c3e75b7b05e75' }
)

New-Item -ItemType Directory -Force $Root | Out-Null
$drive = New-Object IO.DriveInfo ([IO.Path]::GetPathRoot($Root))

foreach ($p in $packages) {
    $dest = Join-Path $Root $p.Name
    $stamp = Join-Path $dest '.sha256'
    if ((Test-Path $stamp) -and ((Get-Content $stamp -Raw).Trim() -eq $p.Sha256)) {
        Write-Output "$($p.Name): up to date"; continue
    }
    # Always keep 3 GB of the disk free.
    if ($drive.AvailableFreeSpace -lt ($p.NeedGB + 3) * 1GB) { throw "Not enough free disk space for $($p.Name)" }
    $zip = Join-Path $Root "$($p.Name).zip"
    $tmp = Join-Path $Root "$($p.Name).partial"
    if (Test-Path $tmp) { Remove-Item -Recurse -Force $tmp }
    Write-Output "$($p.Name): downloading"
    Invoke-WebRequest -UseBasicParsing -Uri $p.Url -OutFile $zip
    if ((Get-FileHash $zip -Algorithm SHA256).Hash -ne $p.Sha256) {
        Remove-Item -Force $zip
        throw "$($p.Name): checksum mismatch"
    }
    [IO.Compression.ZipFile]::ExtractToDirectory($zip, $tmp)
    Remove-Item -Force $zip
    if (Test-Path $dest) { Remove-Item -Recurse -Force $dest }
    Move-Item (Get-ChildItem $tmp -Directory | Select-Object -First 1).FullName $dest
    Remove-Item -Recurse -Force $tmp
    Set-Content -Encoding ASCII $stamp $p.Sha256
}

$py = Join-Path $Root 'pytools'
if (-not (Test-Path (Join-Path $py 'cmake\data\bin\cmake.exe'))) {
    & python -m pip install --disable-pip-version-check --no-cache-dir --quiet --target $py cmake==4.5.1 ninja==1.13.2
    if ($LASTEXITCODE -ne 0) { throw 'Installing CMake and Ninja failed' }
}
Write-Output "Toolchain ready in $Root; free space: $([math]::Round($drive.AvailableFreeSpace / 1GB, 2)) GB"
