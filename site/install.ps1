# Install builderwrapped on Windows from its GitHub release.
#
#   irm https://builderwrapped.pages.dev/install.ps1 | iex
#
# It downloads the zip for your CPU, checks it against the release's checksums.txt,
# puts builderwrapped.exe in %LOCALAPPDATA%\Programs\builderwrapped and adds that
# folder to your user PATH.
#
# Settings (all optional, as environment variables):
#   BUILDERWRAPPED_VERSION=0.1.0       a version instead of the latest
#   BUILDERWRAPPED_INSTALL_DIR=C:\bin  where the binary goes
#   BUILDERWRAPPED_BASE_URL=...        where the archives are (for testing a build)
$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue' # the progress bar makes downloads slow in Windows PowerShell
[Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12

$repo = 'thecloudranger/builderwrapped'
function Fail($msg) { Write-Host "builderwrapped install: $msg" -ForegroundColor Red; throw $msg }

$cpu = if ($env:PROCESSOR_ARCHITEW6432) { $env:PROCESSOR_ARCHITEW6432 } else { $env:PROCESSOR_ARCHITECTURE }
switch ($cpu) {
  'AMD64' { $arch = 'amd64' }
  'ARM64' { $arch = 'arm64' }
  default { Fail "no build for $cpu yet (amd64 and arm64 are supported)" }
}

$version = $env:BUILDERWRAPPED_VERSION
if (-not $version) {
  try {
    $latest = Invoke-RestMethod -UseBasicParsing "https://api.github.com/repos/$repo/releases/latest"
    $version = $latest.tag_name
  } catch { Fail "could not reach GitHub; set BUILDERWRAPPED_VERSION" }
}
$version = $version.TrimStart('v')

$base = if ($env:BUILDERWRAPPED_BASE_URL) { $env:BUILDERWRAPPED_BASE_URL } else { "https://github.com/$repo/releases/download/v$version" }
$zip = "builderwrapped_${version}_windows_$arch.zip"
$dir = if ($env:BUILDERWRAPPED_INSTALL_DIR) { $env:BUILDERWRAPPED_INSTALL_DIR } else { Join-Path $env:LOCALAPPDATA 'Programs\builderwrapped' }

$tmp = Join-Path ([IO.Path]::GetTempPath()) ("bw-" + [guid]::NewGuid())
New-Item -ItemType Directory -Path $tmp | Out-Null
try {
  Write-Host "Downloading builderwrapped $version for windows/$arch"
  try { Invoke-WebRequest -UseBasicParsing "$base/$zip" -OutFile (Join-Path $tmp $zip) } catch { Fail "download failed: $base/$zip" }
  try { Invoke-WebRequest -UseBasicParsing "$base/checksums.txt" -OutFile (Join-Path $tmp 'checksums.txt') } catch { Fail "download failed: $base/checksums.txt" }

  $want = $null
  foreach ($line in Get-Content (Join-Path $tmp 'checksums.txt')) {
    $parts = $line -split '\s+'
    if ($parts.Count -ge 2 -and $parts[1].TrimStart('*') -eq $zip) { $want = $parts[0].ToLower() }
  }
  if (-not $want) { Fail "checksums.txt has no entry for $zip" }
  $got = (Get-FileHash -Algorithm SHA256 (Join-Path $tmp $zip)).Hash.ToLower()
  if ($got -ne $want) { Fail "checksum mismatch for $zip (expected $want, got $got); nothing was installed" }

  Expand-Archive -Path (Join-Path $tmp $zip) -DestinationPath (Join-Path $tmp 'x') -Force
  New-Item -ItemType Directory -Force -Path $dir | Out-Null
  $exe = Join-Path $dir 'builderwrapped.exe'
  # A running copy can't be overwritten on Windows, but it can be renamed out of the way.
  if (Test-Path $exe) { Move-Item -Force $exe "$exe.old" -ErrorAction SilentlyContinue }
  Copy-Item (Join-Path $tmp 'x\builderwrapped.exe') $exe
  Remove-Item "$exe.old" -Force -ErrorAction SilentlyContinue
} finally {
  Remove-Item -Recurse -Force $tmp -ErrorAction SilentlyContinue
}

Write-Host "Installed $(& $exe version) to $exe"
$userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
if (-not (($userPath -split ';') -contains $dir)) {
  [Environment]::SetEnvironmentVariable('Path', ($(if ($userPath) { "$userPath;" } else { '' }) + $dir), 'User')
  $env:Path = "$env:Path;$dir"
  Write-Host "Added $dir to your PATH. Open a new terminal, then run: builderwrapped"
} else {
  Write-Host 'Run: builderwrapped'
}
