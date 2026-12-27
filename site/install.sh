#!/bin/sh
# Install builderwrapped from its GitHub release.
#
#   curl -fsSL https://builderwrapped.com/install.sh | sh
#
# It downloads the archive for your OS and CPU, checks it against the release's
# checksums.txt, and puts the binary in ~/.local/bin ($PREFIX/bin on Termux).
#
# Settings (all optional):
#   BUILDERWRAPPED_VERSION=0.1.0       a version instead of the latest
#   BUILDERWRAPPED_INSTALL_DIR=~/bin   where the binary goes
#   BUILDERWRAPPED_BASE_URL=...        where the archives are (for testing a build)
set -eu

repo="thecloudranger/builderwrapped"

say() { printf '%s\n' "$*" >&2; }
die() { say "builderwrapped install: $*"; exit 1; }

if command -v curl >/dev/null 2>&1; then
  fetch() { curl -fsSL --retry 2 -o "$2" "$1"; }
  final_url() { curl -fsSL -o /dev/null -w '%{url_effective}' "$1"; }
elif command -v wget >/dev/null 2>&1; then
  fetch() { wget -q -O "$2" "$1"; }
  final_url() { wget -q -S --spider "$1" 2>&1 | sed -n 's/^ *[Ll]ocation: *//p' | tail -n 1 | tr -d '\r'; }
else
  die "needs curl or wget"
fi

case "$(uname -s)" in
  Darwin) os=darwin ;;
  Linux) os=linux ;; # Termux reports Linux too; the static Linux binary runs there
  MINGW* | MSYS* | CYGWIN*) die "on Windows, use PowerShell: irm https://builderwrapped.com/install.ps1 | iex" ;;
  *) die "no build for $(uname -s) yet (macOS and Linux, including Termux, are supported)" ;;
esac
case "$(uname -m)" in
  x86_64 | amd64) arch=amd64 ;;
  arm64 | aarch64 | armv8*) arch=arm64 ;;
  *) die "no build for $(uname -m) yet (amd64 and arm64 are supported)" ;;
esac

version="${BUILDERWRAPPED_VERSION:-}"
if [ -z "$version" ]; then
  latest="$(final_url "https://github.com/$repo/releases/latest")" || die "could not reach GitHub"
  version="${latest##*/}"
fi
version="${version#v}"
case "$version" in
  "" | latest) die "could not work out the latest version; set BUILDERWRAPPED_VERSION" ;;
esac

base="${BUILDERWRAPPED_BASE_URL:-https://github.com/$repo/releases/download/v$version}"
archive="builderwrapped_${version}_${os}_${arch}.tar.gz"

if [ -n "${BUILDERWRAPPED_INSTALL_DIR:-}" ]; then
  dir="$BUILDERWRAPPED_INSTALL_DIR"
elif [ -n "${PREFIX:-}" ] && [ -d "$PREFIX/bin" ] && case "$PREFIX" in *com.termux*) true ;; *) false ;; esac; then
  dir="$PREFIX/bin"
else
  dir="$HOME/.local/bin"
fi

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT INT TERM

say "Downloading builderwrapped $version for $os/$arch"
fetch "$base/$archive" "$tmp/$archive" || die "download failed: $base/$archive"
fetch "$base/checksums.txt" "$tmp/checksums.txt" || die "download failed: $base/checksums.txt"

want="$(awk -v f="$archive" '$2 == f || $2 == "*" f { print $1 }' "$tmp/checksums.txt")"
[ -n "$want" ] || die "checksums.txt has no entry for $archive"
if command -v sha256sum >/dev/null 2>&1; then
  got="$(sha256sum "$tmp/$archive" | awk '{ print $1 }')"
elif command -v shasum >/dev/null 2>&1; then
  got="$(shasum -a 256 "$tmp/$archive" | awk '{ print $1 }')"
else
  die "needs sha256sum or shasum to check the download"
fi
[ "$got" = "$want" ] || die "checksum mismatch for $archive (expected $want, got $got); nothing was installed"

tar -xzf "$tmp/$archive" -C "$tmp" builderwrapped || die "could not unpack $archive"
mkdir -p "$dir"
# Write next to the target, then rename: replaces a running copy safely.
cp "$tmp/builderwrapped" "$dir/.builderwrapped.new"
chmod 755 "$dir/.builderwrapped.new"
mv -f "$dir/.builderwrapped.new" "$dir/builderwrapped"

say "Installed $("$dir/builderwrapped" version) to $dir/builderwrapped"
case ":$PATH:" in
  *":$dir:"*) say "Run: builderwrapped" ;;
  *) say "$dir is not on your PATH, so the short command won't work yet. Start it with:"
     say "  $dir/builderwrapped" ;;
esac
