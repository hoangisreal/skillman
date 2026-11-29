#!/bin/sh
# get.sh - download a prebuilt skillman release, verify it against SHA256SUMS and install it. No Go needed.
#   curl -fsSL https://raw.githubusercontent.com/hoangisreal/skillman/main/get.sh | sh
#   SKILLMAN_VERSION=v0.4.0 BIN_DIR=~/bin sh get.sh
#   SKILLMAN_DOWNLOAD_URL=<dir with the archives and SHA256SUMS> sh get.sh   # mirror or local build
# Installs skillman (+ skill-add, skill-search) into $BIN_DIR (default ~/.local/bin). Never overwrites a real
# file that is not skillman: it is renamed *.bak-<timestamp>. Does not create a library; run `skillman init`.
set -eu

REPO=hoangisreal/skillman
BIN="${BIN_DIR:-$HOME/.local/bin}"
VERSION="${SKILLMAN_VERSION:-}"
TS="$(date +%Y%m%d-%H%M%S)"

case "${1:-}" in
  -h|--help)
    cat <<'EOF'
Download a prebuilt skillman release, verify it against SHA256SUMS and install it.
  SKILLMAN_VERSION        release tag to install (default: the latest release)
  BIN_DIR                 install directory (default: ~/.local/bin)
  SKILLMAN_DOWNLOAD_URL   directory URL holding the archives and SHA256SUMS (default: the GitHub release)
EOF
    exit 0 ;;
  "") ;;
  *) echo "unknown option: $1 (settings are environment variables; see --help)" >&2; exit 2 ;;
esac

die() { echo "skillman install: $*" >&2; exit 1; }

if command -v curl >/dev/null 2>&1; then
  fetch() { curl -fsSL --proto '=https,file' --retry 2 -o "$2" "$1"; }
elif command -v wget >/dev/null 2>&1; then
  fetch() { wget -q -O "$2" "$1"; }
else
  die "needs curl or wget"
fi

case "$(uname -s)" in
  Linux) os=linux ;;
  Darwin) os=darwin ;;
  *) die "unsupported OS $(uname -s); on Windows use get.ps1" ;;
esac
case "$(uname -m)" in
  x86_64|amd64) arch=amd64 ;;
  aarch64|arm64) arch=arm64 ;;
  *) die "unsupported CPU $(uname -m); build from source with Go: see README" ;;
esac

if command -v sha256sum >/dev/null 2>&1; then
  sha256() { sha256sum "$1" | cut -d' ' -f1; }
elif command -v shasum >/dev/null 2>&1; then
  sha256() { shasum -a 256 "$1" | cut -d' ' -f1; }
else
  die "needs sha256sum or shasum to verify the download"
fi

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT INT TERM

if [ -z "$VERSION" ]; then
  fetch "https://api.github.com/repos/$REPO/releases/latest" "$work/latest.json" ||
    die "cannot look up the latest release; set SKILLMAN_VERSION=vX.Y.Z"
  VERSION="$(sed -n 's/.*"tag_name"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' "$work/latest.json" | head -n 1)"
  [ -n "$VERSION" ] || die "no published release found; set SKILLMAN_VERSION=vX.Y.Z"
fi
base="${SKILLMAN_DOWNLOAD_URL:-https://github.com/$REPO/releases/download/$VERSION}"
asset="skillman-$VERSION-$os-$arch.tar.gz"

echo "downloading $asset"
fetch "$base/$asset" "$work/$asset" || die "download failed: $base/$asset"
fetch "$base/SHA256SUMS" "$work/SHA256SUMS" || die "download failed: $base/SHA256SUMS"
want="$(awk -v f="$asset" '$2 == f { print $1 }' "$work/SHA256SUMS")"
[ -n "$want" ] || die "$asset is not listed in SHA256SUMS"
got="$(sha256 "$work/$asset")"
[ "$got" = "$want" ] || die "checksum mismatch for $asset (expected $want, got $got)"
echo "verified sha256 $got"

mkdir -p "$work/x"
tar -xzf "$work/$asset" -C "$work/x" skillman
"$work/x/skillman" --version >/dev/null 2>&1 || die "the downloaded binary does not run on this machine"

mkdir -p "$BIN"
backup() { if [ -e "$1" ] && [ ! -L "$1" ]; then mv "$1" "$1.bak-$TS"; echo "backed up $1 -> $1.bak-$TS"; fi; }
ours() { [ -x "$1" ] && "$1" --version 2>/dev/null | grep -q '^skillman '; }
ours "$BIN/skillman" || backup "$BIN/skillman"   # a previous skillman is simply replaced
cp "$work/x/skillman" "$BIN/skillman.new"
chmod 755 "$BIN/skillman.new"
mv -f "$BIN/skillman.new" "$BIN/skillman"
for f in skill-add skill-search; do
  backup "$BIN/$f"
  ln -sfn skillman "$BIN/$f"
done
echo "installed $BIN/skillman (+ skill-add, skill-search) - $("$BIN/skillman" --version)"

case ":$PATH:" in *":$BIN:"*) ;; *) echo "add $BIN to PATH" ;; esac
command -v git >/dev/null 2>&1 || echo "note: install Git; skillman uses it for imports and library history"
cat <<'EOF'

Create the library and preview the core starter skills.
  skillman init
  skillman bootstrap --pack core --dry-run

From your project directory:
  skillman recommend --brief
  skillman                                            # open the terminal UI
EOF
