#!/bin/sh
# Print one version's section of CHANGELOG.md, for the GitHub release notes.
#   sh tools/release-notes.sh 0.1.0
# Fails if the section is missing or empty, so a release can't go out without notes.
set -eu
v="${1:?usage: release-notes.sh <version>}"
here="$(cd "$(dirname "$0")/.." && pwd)"
notes="$(awk -v v="$v" '
  index($0, "## [" v "]") == 1 { on = 1; next }
  on && /^## \[/ { exit }
  on && /^\[[^]]+\]: / { exit }
  on { print }
' "$here/CHANGELOG.md" | sed -e '/./,$!d')"
if [ -z "$(printf '%s' "$notes" | tr -d '[:space:]')" ]; then
  echo "CHANGELOG.md has no notes under ## [$v]" >&2
  exit 1
fi
printf '%s\n' "$notes"
