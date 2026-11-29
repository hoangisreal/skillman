# get.ps1 - download a prebuilt skillman release for Windows, verify it against SHA256SUMS and install it.
#   irm https://raw.githubusercontent.com/hoangisreal/skillman/main/get.ps1 | iex
#   $env:SKILLMAN_VERSION = "v0.3.0"; $env:BIN_DIR = "$HOME\bin"; .\get.ps1
#   $env:SKILLMAN_DOWNLOAD_URL = "<URL or folder with the archives and SHA256SUMS>"   # mirror or local build
# Installs skillman.exe into $env:BIN_DIR (default %LOCALAPPDATA%\Programs\skillman). A skillman.exe that is not
# ours is renamed *.bak-<timestamp>. Does not create a library; run `skillman init`.
$ErrorActionPreference = "Stop"
$ProgressPreference = "SilentlyContinue"
[Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12

$repo = "hoangisreal/skillman"
$bin = if ($env:BIN_DIR) { $env:BIN_DIR } else { Join-Path $env:LOCALAPPDATA "Programs\skillman" }
$version = $env:SKILLMAN_VERSION
$ts = Get-Date -Format "yyyyMMdd-HHmmss"

function Fail($msg) { throw "skillman install: $msg" }   # throw, not exit: exit would close an `irm | iex` session

$cpu = if ($env:PROCESSOR_ARCHITEW6432) { $env:PROCESSOR_ARCHITEW6432 } else { $env:PROCESSOR_ARCHITECTURE }
switch ($cpu) {
    "AMD64" { $arch = "amd64" }
    "ARM64" { $arch = "arm64" }
    default { Fail "unsupported CPU $cpu; build from source with Go: see README" }
}

if (-not $version) {
    try { $version = (Invoke-RestMethod -UseBasicParsing "https://api.github.com/repos/$repo/releases/latest").tag_name }
    catch { Fail "cannot look up the latest release; set `$env:SKILLMAN_VERSION = 'vX.Y.Z'" }
    if (-not $version) { Fail "no published release found; set `$env:SKILLMAN_VERSION = 'vX.Y.Z'" }
}
$base = if ($env:SKILLMAN_DOWNLOAD_URL) { $env:SKILLMAN_DOWNLOAD_URL.TrimEnd("/", "\") } else { "https://github.com/$repo/releases/download/$version" }
$asset = "skillman-$version-windows-$arch.zip"

$work = Join-Path ([IO.Path]::GetTempPath()) ("skillman-" + [Guid]::NewGuid())
New-Item -ItemType Directory -Path $work | Out-Null
try {
    function Fetch($name) {
        $out = Join-Path $work $name
        try {
            if ($base -match '^https?://') { Invoke-WebRequest -UseBasicParsing -Uri "$base/$name" -OutFile $out }
            else { Copy-Item -LiteralPath (Join-Path $base $name) -Destination $out }
        } catch { Fail "download failed: $base/$name" }
        return $out
    }
    Write-Host "downloading $asset"
    $zip = Fetch $asset
    $sums = Fetch "SHA256SUMS"
    $want = $null
    foreach ($line in Get-Content -LiteralPath $sums) {
        $f = $line -split '\s+', 2
        if ($f.Count -eq 2 -and $f[1] -eq $asset) { $want = $f[0].ToLower() }
    }
    if (-not $want) { Fail "$asset is not listed in SHA256SUMS" }
    $got = (Get-FileHash -LiteralPath $zip -Algorithm SHA256).Hash.ToLower()
    if ($got -ne $want) { Fail "checksum mismatch for $asset (expected $want, got $got)" }
    Write-Host "verified sha256 $got"

    $x = Join-Path $work "x"
    Expand-Archive -LiteralPath $zip -DestinationPath $x
    $new = Join-Path $x "skillman.exe"
    & $new --version *> $null
    if ($LASTEXITCODE -ne 0) { Fail "the downloaded binary does not run on this machine" }

    New-Item -ItemType Directory -Force -Path $bin | Out-Null
    $dest = Join-Path $bin "skillman.exe"
    if (Test-Path -LiteralPath $dest) {
        $ours = $false
        try { $ours = ((& $dest --version 2>$null) -match '^skillman ') } catch {}
        if (-not $ours) {
            Move-Item -LiteralPath $dest -Destination "$dest.bak-$ts"
            Write-Host "backed up $dest -> $dest.bak-$ts"
        }
    }
    Copy-Item -LiteralPath $new -Destination $dest -Force
    Write-Host "installed $dest - $(& $dest --version)"
} finally {
    Remove-Item -Recurse -Force -LiteralPath $work -ErrorAction SilentlyContinue
}

$userPath = [Environment]::GetEnvironmentVariable("Path", "User")
if (-not (($env:Path + ";" + $userPath) -split ';' | Where-Object { $_.TrimEnd("\") -eq $bin.TrimEnd("\") })) {
    Write-Host "add $bin to PATH, for example:"
    Write-Host "  [Environment]::SetEnvironmentVariable('Path', `"$bin;`" + [Environment]::GetEnvironmentVariable('Path', 'User'), 'User')"
}
if (-not (Get-Command git -ErrorAction SilentlyContinue)) { Write-Host "note: install Git; skillman uses it for imports and library history" }
Write-Host @"

Create the library and preview the core starter skills.
  skillman init
  skillman bootstrap --pack core --dry-run

From your project directory:
  skillman recommend --brief
  skillman                                            # open the terminal UI
"@
