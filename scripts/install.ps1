# Installs the Tangerine desktop app (apps/wails-desktop) from the latest GitHub release.
# Usage: irm https://raw.githubusercontent.com/tigawanna/tangerine/main/scripts/install.ps1 | iex
# Optional: pin a version with `& ([scriptblock]::Create((irm <url>))) desktop-v0.1.0`
$ErrorActionPreference = 'Stop'

$repo = 'tigawanna/tangerine'
$version = if ($args.Count -gt 0) { $args[0] } else { 'latest' }
$asset = 'tangerine-windows-amd64.exe'

if ([Environment]::Is64BitOperatingSystem -eq $false) {
  throw 'Only 64-bit Windows builds are published.'
}

if ($version -eq 'latest') {
  $base = "https://github.com/$repo/releases/latest/download"
} else {
  $base = "https://github.com/$repo/releases/download/$version"
}

$tmp = Join-Path ([IO.Path]::GetTempPath()) ("tangerine-install-" + [guid]::NewGuid())
New-Item -ItemType Directory -Path $tmp | Out-Null
try {
  Write-Host "Downloading $asset ($version)..."
  Invoke-WebRequest -Uri "$base/$asset" -OutFile (Join-Path $tmp $asset) -UseBasicParsing
  Invoke-WebRequest -Uri "$base/SHA256SUMS" -OutFile (Join-Path $tmp 'SHA256SUMS') -UseBasicParsing

  $expected = (Get-Content (Join-Path $tmp 'SHA256SUMS') |
    Where-Object { $_ -match '\s' + [regex]::Escape($asset) + '$' } |
    ForEach-Object { ($_ -split '\s+')[0] } | Select-Object -First 1)
  if (-not $expected) { throw "No checksum found for $asset" }

  $actual = (Get-FileHash (Join-Path $tmp $asset) -Algorithm SHA256).Hash.ToLowerInvariant()
  if ($actual -ne $expected.ToLowerInvariant()) {
    throw "Checksum mismatch: expected $expected, got $actual"
  }
  Write-Host 'Checksum verified.'

  $installDir = Join-Path $env:LOCALAPPDATA 'Tangerine'
  New-Item -ItemType Directory -Path $installDir -Force | Out-Null
  $target = Join-Path $installDir 'tangerine.exe'
  Move-Item (Join-Path $tmp $asset) $target -Force

  # Sign-in returns through a 127.0.0.1 loopback, so no URL scheme is registered.
  $shell = New-Object -ComObject WScript.Shell
  $startMenu = Join-Path ([Environment]::GetFolderPath('Programs')) 'Tangerine.lnk'
  $link = $shell.CreateShortcut($startMenu)
  $link.TargetPath = $target
  $link.Save()
  $desktop = [Environment]::GetFolderPath('Desktop')
  if ($desktop -and (Test-Path $desktop)) {
    $link = $shell.CreateShortcut((Join-Path $desktop 'Tangerine.lnk'))
    $link.TargetPath = $target
    $link.Save()
  }

  Write-Host "Installed $target"
  Write-Host 'If SmartScreen warns, verify the checksum and choose More info -> Run anyway.'
} finally {
  Remove-Item -Recurse -Force $tmp -ErrorAction SilentlyContinue
}
