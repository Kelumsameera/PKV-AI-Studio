# Installs frontend packages outside OneDrive and links them into frontend/.
# Use -Update after changing package.json to refresh package-lock.json.
param([switch]$Update)
$ErrorActionPreference = 'Stop'
$source = (Resolve-Path (Join-Path $PSScriptRoot '..\frontend')).Path
$target = Join-Path $env:LOCALAPPDATA 'PKV-AI-Studio\Dependencies\frontend'
New-Item -ItemType Directory -Force $target | Out-Null
Copy-Item (Join-Path $source 'package.json') $target -Force
$lock = Join-Path $source 'package-lock.json'
if (Test-Path $lock) { Copy-Item $lock $target -Force }
Push-Location $target
try {
    if ($Update -or -not (Test-Path $lock)) { & npm.cmd install --no-audit --no-fund } else { & npm.cmd ci --no-audit --no-fund }
    if ($LASTEXITCODE -ne 0) { throw 'npm failed' }
} finally { Pop-Location }
Copy-Item (Join-Path $target 'package-lock.json') $lock -Force
$link = Join-Path $source 'node_modules'
if (-not (Test-Path $link)) {
    New-Item -ItemType Junction -Path $link -Target (Join-Path $target 'node_modules') | Out-Null
}
