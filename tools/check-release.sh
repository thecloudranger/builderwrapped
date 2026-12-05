#!/usr/bin/env bash
# Build a snapshot release with GoReleaser and test every artifact before a real tag:
#
#   bash tools/check-release.sh
#
# Checks: tests and vet; the GoReleaser config; checksums; archive contents; each binary's
# arch, static linking, version stamp and build flags, and that no local paths leaked in.
# Then runs every binary against a fixture home (version, scan --json, drawing a story):
# macOS natively (amd64 under Rosetta when it's installed), Linux in Docker on Alpine
# (musl), Debian (glibc) and Termux (Android userland) for both CPUs. Then installs with
# site/install.sh and `npx builderwrapped` from the snapshot, including a corrupted
# checksum that must be refused. Needs Docker (colima) for the Linux checks.
set -uo pipefail

cd "$(dirname "$0")/.."
ROOT="$PWD"
mkdir -p "$HOME/.cache"
# Under $HOME, not /tmp: colima only shares the home folder with containers.
WORK="$(mktemp -d "$HOME/.cache/bw-check.XXXXXX")"
NET="bw-check-$$"
trap 'docker rm -f bwsrv-$$ bwbad-$$ >/dev/null 2>&1; docker network rm $NET >/dev/null 2>&1; rm -rf "$WORK"' EXIT

pass=0 fail=0 skip=0
results=()
ok()   { pass=$((pass + 1)); results+=("PASS  $1"); printf '  \033[32mPASS\033[0m %s\n' "$1"; }
bad()  { fail=$((fail + 1)); results+=("FAIL  $1${2:+: $2}"); printf '  \033[31mFAIL\033[0m %s%s\n' "$1" "${2:+: $2}"; }
skp()  { skip=$((skip + 1)); results+=("SKIP  $1${2:+: $2}"); printf '  \033[33mSKIP\033[0m %s%s\n' "$1" "${2:+: $2}"; }
check() { local name="$1"; shift; local out; if out="$("$@" 2>&1)"; then ok "$name"; else bad "$name" "$(printf '%s' "$out" | tail -n 3 | tr '\n' ' ')"; fi; }
step() { printf '\n\033[1m%s\033[0m\n' "$1"; }

step "Tests and config"
check "go vet" go vet ./...
check "go test" go test ./...
check "release notes script fails on a missing version" sh -c '! sh tools/release-notes.sh 0.0.0-none 2>/dev/null'
check "goreleaser check" goreleaser check

step "Snapshot build"
if ! goreleaser release --snapshot --clean >"$WORK/goreleaser.log" 2>&1; then
  bad "goreleaser snapshot" "$(tail -n 5 "$WORK/goreleaser.log" | tr '\n' ' ')"
  printf '\n%s\n' "${results[@]}"; exit 1
fi
ok "goreleaser snapshot"
DIST="$ROOT/dist"
VERSION="$(python3 -c 'import json;print(json.load(open("dist/metadata.json"))["version"])')"
echo "  version $VERSION"
check "checksums.txt matches every archive" sh -c "cd '$DIST' && shasum -a 256 -c checksums.txt"
TARGETS="darwin_amd64 darwin_arm64 linux_amd64 linux_arm64"
for t in $TARGETS; do
  a="$DIST/builderwrapped_${VERSION}_${t}.tar.gz"
  [ -f "$a" ] || { bad "$t archive exists"; continue; }
  check "$t archive holds the binary, LICENSE, README and CHANGELOG" \
    sh -c "[ \"\$(tar -tzf '$a' | LC_ALL=C sort | tr '\n' ' ')\" = 'CHANGELOG.md LICENSE README.md builderwrapped ' ]"
  mkdir -p "$WORK/bin/$t" && tar -xzf "$a" -C "$WORK/bin/$t" builderwrapped
done

step "Binaries"
for t in $TARGETS; do
  b="$WORK/bin/$t/builderwrapped"
  [ -f "$b" ] || continue
  f="$(file -b "$b")"
  case "$t" in
    darwin_amd64) want="Mach-O 64-bit executable x86_64" ;;
    darwin_arm64) want="Mach-O 64-bit executable arm64" ;;
    linux_amd64)  want="ELF 64-bit LSB executable, x86-64" ;;
    linux_arm64)  want="ELF 64-bit LSB executable, ARM aarch64" ;;
  esac
  case "$f" in *"$want"*) ok "$t is $want" ;; *) bad "$t architecture" "$f" ;; esac
  case "$t" in linux_*) case "$f" in *"statically linked"*) ok "$t is statically linked" ;; *) bad "$t static" "$f" ;; esac ;; esac
  m="$(go version -m "$b")"
  grep -q 'CGO_ENABLED=0' <<<"$m" && grep -q -- '-trimpath=true' <<<"$m" && ok "$t built with CGO off and -trimpath" || bad "$t build flags" "$m"
  # -trimpath leaves -ldflags out of the build info, so look for the stamped string itself.
  LC_ALL=C grep -a -q "$VERSION" "$b" && ok "$t stamped $VERSION" || bad "$t version stamp"
  if LC_ALL=C grep -a -q -e "$HOME" -e "$ROOT" "$b"; then bad "$t has no local paths in it" "found $HOME or the repo path"; else ok "$t has no local paths in it"; fi
  printf '  %s  %s\n' "$t" "$(du -h "$b" | cut -f1)"
done

# A home with 3 prompts in 2026 (and one in 2025 that must not count), a zsh history and a
# git repo. Containers without git must still draw a story from the rest.
FIX="$WORK/fixture"
mkdir -p "$FIX/.claude" "$FIX/code/demo" "$WORK/out"
printf '%s\n' '{"display":"x","timestamp":1775590000000}' '{"display":"x","timestamp":1775593600000}' \
  '{"display":"x","timestamp":1775680000000}' '{"display":"x","timestamp":1735700000000}' >"$FIX/.claude/history.jsonl"
printf '%s\n' ': 1775590000:0;claude' ': 1778000000:0;codex exec "fix it"' >"$FIX/.zsh_history"
( cd "$FIX/code/demo" && git init -q && GIT_AUTHOR_DATE=2026-04-07T10:00:00Z GIT_COMMITTER_DATE=2026-04-07T10:00:00Z \
  git -c user.email=me@example.com -c user.name=me commit -q --allow-empty -m one )
chmod -R a+rwX "$WORK"

# The same smoke test everywhere: $1 = how to run the binary, $2 = fixture path, $3 = out path.
SMOKE='set -e
bw="$1"; fix="$2"; out="$3"
v="$($bw version)"; [ "$v" = "builderwrapped '"$VERSION"'" ] || { echo "version said: $v"; exit 1; }
[ "$($bw --version)" = "$v" ] || { echo "--version differs"; exit 1; }
j="$($bw scan --json --year 2026 --home "$fix")"
echo "$j" | grep -q "\"prompts\": *3[,}]" || { echo "scan: expected 3 prompts"; echo "$j" | head -c 300; exit 1; }
$bw --no-open --plain --year 2026 --home "$fix" --out "$out" >/dev/null
grep -q "<svg" "$out/builderwrapped-2026.html" || { echo "no story written"; ls -la "$out"; exit 1; }
set +e; $bw nosuchcommand >/dev/null 2>&1; [ $? -eq 2 ] || { echo "unknown command should exit 2"; exit 1; }
echo ok'

step "Run on macOS"
check "darwin_arm64 runs: version, scan, story" bash -c "$SMOKE" _ "$WORK/bin/darwin_arm64/builderwrapped" "$FIX" "$WORK/out/mac-arm64"
if arch -x86_64 "$WORK/bin/darwin_amd64/builderwrapped" version >/dev/null 2>&1; then
  check "darwin_amd64 runs under Rosetta" bash -c "$SMOKE" _ "arch -x86_64 $WORK/bin/darwin_amd64/builderwrapped" "$FIX" "$WORK/out/mac-amd64"
else
  skp "darwin_amd64 run" "Rosetta isn't installed here (softwareupdate --install-rosetta); architecture and flags are checked above"
fi

step "Run on Linux and Termux (Docker)"
if ! docker info >/dev/null 2>&1; then
  skp "Linux and Termux runs" "Docker isn't running (colima start)"
else
  run_in() { # platform image arch label
    local plat="$1" img="$2" t="$3" label="$4" shell=sh
    case "$img" in termux/*) shell="bash -l" ;; esac
    check "$label runs: version, scan, story" docker run --rm --platform "$plat" -v "$WORK:/w" "$img" \
      $shell -c "$SMOKE" _ "/w/bin/$t/builderwrapped" /w/fixture "/w/out/$label"
  }
  run_in linux/arm64 alpine:3 linux_arm64 "linux_arm64 on Alpine (musl)"
  run_in linux/amd64 alpine:3 linux_amd64 "linux_amd64 on Alpine (musl)"
  run_in linux/arm64 debian:stable-slim linux_arm64 "linux_arm64 on Debian (glibc)"
  run_in linux/amd64 debian:stable-slim linux_amd64 "linux_amd64 on Debian (glibc)"
  run_in linux/arm64 termux/termux-docker:aarch64 linux_arm64 "linux_arm64 on Termux (aarch64)"
  run_in linux/amd64 termux/termux-docker:x86_64 linux_amd64 "linux_amd64 on Termux (x86_64)"

  step "Install from the snapshot (install.sh and npx)"
  docker network create "$NET" >/dev/null
  docker run -d --name "bwsrv-$$" --network "$NET" -v "$DIST:/www:ro" busybox httpd -f -p 8080 -h /www >/dev/null
  # A copy of the release whose checksums don't match: every installer must refuse it.
  mkdir -p "$WORK/baddist" && cp "$DIST"/*.tar.gz "$WORK/baddist/" && awk '{ print "0000000000000000000000000000000000000000000000000000000000000000", $2 }' "$DIST/checksums.txt" >"$WORK/baddist/checksums.txt"
  chmod -R a+rX "$WORK/baddist"
  docker run -d --name "bwbad-$$" --network "$NET" -v "$WORK/baddist:/www:ro" busybox httpd -f -p 8080 -h /www >/dev/null
  SRV="http://bwsrv-$$:8080" BADSRV="http://bwbad-$$:8080"
  INST="BUILDERWRAPPED_VERSION=$VERSION BUILDERWRAPPED_BASE_URL=$SRV"
  inst() { # label platform image shell expected-binary-path [extra env]
    check "install.sh: $1" docker run --rm --network "$NET" --platform "$2" -v "$ROOT/site/install.sh:/install.sh:ro" "$3" \
      $4 -c "$INST ${6:-} sh /install.sh && \"$5\" version | grep -q '$VERSION'"
  }
  inst "Alpine arm64 with busybox wget, into ~/.local/bin" linux/arm64 alpine:3 sh '$HOME/.local/bin/builderwrapped'
  inst "Alpine amd64 with busybox wget" linux/amd64 alpine:3 sh '$HOME/.local/bin/builderwrapped'
  inst "Termux aarch64 with curl, into \$PREFIX/bin" linux/arm64 termux/termux-docker:aarch64 "bash -l" '$PREFIX/bin/builderwrapped'
  check "install.sh: Debian without curl or wget says so" docker run --rm --network "$NET" -v "$ROOT/site/install.sh:/install.sh:ro" debian:stable-slim \
    sh -c "out=\$($INST sh /install.sh 2>&1); echo \"\$out\" | grep -q 'needs curl or wget'"
  check "install.sh: a bad checksum is refused and nothing is installed" docker run --rm --network "$NET" -v "$ROOT/site/install.sh:/install.sh:ro" alpine:3 \
    sh -c "out=\$(BUILDERWRAPPED_VERSION=$VERSION BUILDERWRAPPED_BASE_URL=$BADSRV sh /install.sh 2>&1); echo \"\$out\" | grep -q 'checksum mismatch' && [ ! -e \$HOME/.local/bin/builderwrapped ]"
  check "install.sh on this Mac (curl, file://)" bash -c "BUILDERWRAPPED_VERSION=$VERSION BUILDERWRAPPED_BASE_URL=file://$DIST BUILDERWRAPPED_INSTALL_DIR=$WORK/macbin sh site/install.sh && $WORK/macbin/builderwrapped version | grep -q '$VERSION'"

  # The npm package, packed exactly as it would be published, with the snapshot's version.
  cp -R npm "$WORK/npm" && cp LICENSE "$WORK/npm/" && (cd "$WORK/npm" && npm version --no-git-tag-version "$VERSION" >/dev/null && npm pack --silent >/dev/null)
  TGZ="$(ls "$WORK"/npm/builderwrapped-*.tgz 2>/dev/null | head -n 1)"
  if [ -z "$TGZ" ]; then bad "npm pack"; else
    ok "npm pack ($(tar -tzf "$TGZ" | tr '\n' ' '))"
    chmod -R a+rX "$WORK/npm"
    check "npx on this Mac downloads, checks and runs it" bash -c \
      "cd $WORK && BUILDERWRAPPED_BASE_URL=file://$DIST BUILDERWRAPPED_CACHE=$WORK/npmcache npx --yes --package=$TGZ builderwrapped version | grep -q '$VERSION' && BUILDERWRAPPED_BASE_URL=file://$DIST BUILDERWRAPPED_CACHE=$WORK/npmcache npx --yes --package=$TGZ builderwrapped scan --json --year 2026 --home $FIX | grep -q '\"prompts\": *3'"
    for plat in linux/arm64 linux/amd64; do
      check "npx in node:24-alpine $plat" docker run --rm --network "$NET" --platform "$plat" -v "$WORK:/w" node:24-alpine \
        sh -c "cd /tmp && BUILDERWRAPPED_BASE_URL=$SRV npx --yes --package=/w/npm/$(basename "$TGZ") builderwrapped version | grep -q '$VERSION'"
    done
    check "npx refuses a bad checksum" docker run --rm --network "$NET" -v "$WORK:/w" node:24-alpine \
      sh -c "cd /tmp && out=\$(BUILDERWRAPPED_BASE_URL=$BADSRV npx --yes --package=/w/npm/$(basename "$TGZ") builderwrapped version 2>&1); echo \"\$out\" | grep -q 'checksum mismatch'"
  fi
fi

step "Homebrew cask"
CASK="$DIST/homebrew/Casks/builderwrapped.rb"
if [ -f "$CASK" ]; then
  check "cask is valid Ruby" ruby -c "$CASK"
  check "cask points at all four archives with their checksums" python3 - "$CASK" "$DIST/checksums.txt" "$VERSION" <<'PY'
import re, sys
cask, sums, v = open(sys.argv[1]).read(), open(sys.argv[2]).read(), sys.argv[3]
table = {f: h for h, f in (l.split() for l in sums.splitlines() if l.strip())}
pairs = re.findall(r'sha256 "([0-9a-f]{64})"\s+url "[^"]*/(builderwrapped_#\{version\}_[a-z0-9_]+\.tar\.gz)"', cask)
assert len(pairs) == 4, f"expected 4 url/sha256 pairs, found {len(pairs)}"
for h, f in pairs:
    name = f.replace("#{version}", v)
    assert table.get(name) == h, f"{name}: cask {h} != checksums {table.get(name)}"
assert re.search(r'version "%s"' % re.escape(v), cask), "cask version"
print("ok")
PY
else
  bad "cask written to dist/homebrew" "not found"
fi

printf '\n\033[1m%d passed, %d failed, %d skipped\033[0m\n' "$pass" "$fail" "$skip"
[ "$fail" -eq 0 ]
