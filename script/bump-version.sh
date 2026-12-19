#!/usr/bin/env bash
set -euo pipefail

V="${1:?usage: script/bump-version.sh X.Y.Z}"
[[ "$V" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || { echo "Error: '$V' is not semver X.Y.Z" >&2; exit 1; }
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

# Replace only the first "version" key so other formatting is untouched
perl -0pi -e "s/\"version\":\s*\"[^\"]+\"/\"version\": \"$V\"/" "$ROOT/package.json" "$ROOT/src-tauri/tauri.conf.json"
perl -0pi -e "s/(\[package\][^\[]*?\nversion\s*=\s*\")[^\"]+/\${1}$V/" "$ROOT/src-tauri/Cargo.toml"
(cd "$ROOT/src-tauri" && cargo check --quiet)   # refreshes Cargo.lock

for f in package.json src-tauri/tauri.conf.json; do
  [[ "$(node -p "require('$ROOT/$f').version")" == "$V" ]] || { echo "Error: $f not bumped" >&2; exit 1; }
done
grep -qE "^version = \"$V\"" "$ROOT/src-tauri/Cargo.toml" || { echo "Error: Cargo.toml not bumped" >&2; exit 1; }
echo "Bumped to v$V"
