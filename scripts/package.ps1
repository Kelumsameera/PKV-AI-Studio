# Makes the installer and the portable ZIP from a finished build (scripts\build.ps1).
# Compatible with Windows PowerShell 5.1.
param([string]$Out = (Join-Path $env:LOCALAPPDATA 'PKV-AI-Studio\Release'), [string]$Version = '0.1.0-alpha.1')
$ErrorActionPreference = 'Stop'
$repo = Split-Path $PSScriptRoot
$root = Join-Path $env:LOCALAPPDATA 'PKV-AI-Studio'
$build = Join-Path $root 'Build'
$deps = Join-Path $root 'Dependencies'
$stage = Join-Path $Out 'PKV-AI-Studio'

if (Test-Path $stage) { Remove-Item $stage -Recurse -Force }
New-Item -ItemType Directory -Force $stage, (Join-Path $stage 'licenses') | Out-Null
foreach ($name in 'PKV-AI-Studio.exe', 'pkv-video.exe', 'pkv-mcp.exe', 'pkv-server.exe', 'pkv-render.exe', 'pkv_engine.dll') {
    Copy-Item (Join-Path $build $name) $stage
}
Copy-Item (Join-Path $build 'ui') $stage -Recurse
foreach ($name in 'ffmpeg.exe', 'ffprobe.exe') { Copy-Item (Join-Path $deps "ffmpeg\bin\$name") $stage }
Copy-Item (Join-Path $deps 'ffmpeg\bin\*.dll') $stage
Copy-Item (Join-Path $deps 'ffmpeg\LICENSE.txt') (Join-Path $stage 'licenses\FFmpeg.txt')
foreach ($name in 'README.md', 'CHANGELOG.md') { Copy-Item (Join-Path $repo $name) $stage }

# Notices of everything that is compiled in.
$notices = New-Object System.Text.StringBuilder
function Add-Notice([string]$Name, [string]$Dir) {
    $files = @(Get-ChildItem $Dir -File -ErrorAction SilentlyContinue | Where-Object { $_.Name -match '^(LICEN[SC]E|NOTICE|COPYING|PATENTS)' })
    [void]$notices.AppendLine("==== $Name").AppendLine()
    if (-not $files) { [void]$notices.AppendLine('No license file is included with this package.').AppendLine(); Write-Warning "$Name has no license file" }
    foreach ($f in $files) { [void]$notices.AppendLine([IO.File]::ReadAllText($f.FullName)).AppendLine() }
}
Push-Location $repo
try {
    $env:GOCACHE = Join-Path $root 'go-cache'
    $modules = & go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}}|{{.Dir}}{{end}}{{end}}' ./cmd/... | Sort-Object -Unique
    if ($LASTEXITCODE -ne 0) { throw 'Listing the Go modules failed' }
    Add-Notice 'Go' (& go env GOROOT)
    foreach ($m in $modules) { if ($m) { $name, $dir = $m -split '\|', 2; Add-Notice $name $dir } }
    # npm complains about leftovers on stderr and still lists the packages.
    $ErrorActionPreference = 'Continue'
    $packages = & cmd.exe /c 'npm.cmd ls --prefix frontend --omit=dev --all --parseable 2>nul' | Where-Object { $_ -match 'node_modules' } | Sort-Object -Unique
    $ErrorActionPreference = 'Stop'
    if (-not $packages) { throw 'Listing the interface packages failed' }
    foreach ($p in $packages) { Add-Notice ($p -replace '^.*node_modules\\', '') $p }
    Add-Notice 'LLVM runtime libraries' (Join-Path $deps 'llvm-mingw')

    [IO.File]::WriteAllText((Join-Path $stage 'licenses\third-party.txt'), $notices.ToString(), (New-Object Text.UTF8Encoding $false))
    $setup = Join-Path $Out 'PKV-AI-Studio-Setup.exe'
    $syso = 'cmd\pkv-setup\rsrc_windows_amd64.syso'
    & (Join-Path $deps 'llvm-mingw\bin\x86_64-w64-mingw32-windres.exe') -O coff -I cmd\pkv-setup cmd\pkv-setup\setup.rc $syso
    if ($LASTEXITCODE -ne 0) { throw 'Compiling the installer resources failed' }
    # Go skips writing an unchanged program, which would keep the archive appended last time.
    if (Test-Path $setup) { Remove-Item $setup }
    & go build -trimpath -ldflags "-s -w -H windowsgui -X main.version=$Version" -o $setup ./cmd/pkv-setup
    if ($LASTEXITCODE -ne 0) { throw 'Building the installer failed' }
} finally { Pop-Location }

Add-Type -AssemblyName System.IO.Compression.FileSystem
$zip = Join-Path $Out 'PKV-AI-Studio-Portable.zip'
if (Test-Path $zip) { Remove-Item $zip }
# .NET Framework writes backslashes into ZIP names; the format requires '/'.
$archive = [IO.Compression.ZipFile]::Open($zip, 'Create')
try {
    Get-ChildItem $stage -Recurse -File | ForEach-Object {
        $name = $_.FullName.Substring($stage.Length + 1).Replace('\', '/')
        [void][IO.Compression.ZipFileExtensions]::CreateEntryFromFile($archive, $_.FullName, $name, 'Optimal')
    }
} finally { $archive.Dispose() }
# The installer reads the same archive from its own end.
$to = [IO.File]::Open($setup, 'Append')
$from = [IO.File]::OpenRead($zip)
try { $from.CopyTo($to) } finally { $from.Dispose(); $to.Dispose() }
Remove-Item $stage -Recurse -Force
$sums = Get-ChildItem $Out -File | Where-Object { $_.Extension -in '.exe', '.zip' } | ForEach-Object { '{0}  {1}' -f (Get-FileHash $_.FullName -Algorithm SHA256).Hash.ToLower(), $_.Name }
[IO.File]::WriteAllLines((Join-Path $Out 'SHA256SUMS.txt'), [string[]]$sums)
Get-ChildItem $Out -File | ForEach-Object { '{0}  {1:N1} MB' -f $_.FullName, ($_.Length / 1MB) }
