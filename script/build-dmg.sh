#!/usr/bin/env bash
set -euo pipefail

# DiskForge macOS .app and .dmg build script
# Builds version-stamped Go Core sidecar(s), compiles Tauri v2 .app bundle with --no-sign,
# signs inside-out (ad-hoc or Developer ID + Hardened Runtime), packages a deterministic
# UDZO .dmg with /Applications symlink, optionally notarizes + staples, and writes .sha256.

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
CORE_DIR="$ROOT_DIR/core"
TAURI_DIR="$ROOT_DIR/src-tauri"
BINARIES_DIR="$TAURI_DIR/binaries"

UNIVERSAL=false
SKIP_TESTS=false
NOTARIZE=false
OUT_DIR=""
SIGN_IDENTITY=""

usage() {
  cat <<EOF
Usage: $(basename "$0") [options]

Options:
  --universal        Build universal macOS binaries (arm64 + x86_64)
  --skip-tests       Skip Go unit tests and svelte-check before bundling
  --sign <identity>  Sign with Developer ID identity (overrides APPLE_SIGNING_IDENTITY)
  --notarize         Notarize and staple the DMG (requires --sign or APPLE_SIGNING_IDENTITY)
  --out-dir <path>   Output directory for .dmg and .sha256 (default: release/)
  -h, --help         Show this help message

Optional signing & notarization environment variables:
  APPLE_SIGNING_IDENTITY   Developer ID Application identity (e.g. "Developer ID Application: ...")

  App Store Connect API key (preferred):
    APPLE_API_KEY_P8_PATH  Path to AuthKey_*.p8 file
    APPLE_API_KEY_ID       App Store Connect Key ID
    APPLE_API_ISSUER       App Store Connect Issuer UUID

  Legacy Apple ID credentials:
    APPLE_ID               Apple ID email for xcrun notarytool
    APPLE_TEAM_ID          Apple Developer Team ID
    APPLE_APP_PASSWORD     App-specific password for xcrun notarytool
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --universal)
      UNIVERSAL=true
      shift
      ;;
    --skip-tests)
      SKIP_TESTS=true
      shift
      ;;
    --sign)
      SIGN_IDENTITY="${2:-}"
      if [[ -z "$SIGN_IDENTITY" ]]; then
        echo "Error: --sign requires a signing identity argument" >&2
        exit 1
      fi
      shift 2
      ;;
    --notarize)
      NOTARIZE=true
      shift
      ;;
    --out-dir)
      OUT_DIR="${2:-}"
      if [[ -z "$OUT_DIR" ]]; then
        echo "Error: --out-dir requires a directory argument" >&2
        exit 1
      fi
      shift 2
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      echo "Unknown option: $1" >&2
      usage
      exit 1
      ;;
  esac
done

OUT_DIR="${OUT_DIR:-$ROOT_DIR/release}"

log() {
  printf "\033[1;32m[diskforge-build]\033[0m %s\n" "$*"
}

warn() {
  printf "\033[1;33m[diskforge-build]\033[0m %s\n" "$*"
}

require_cmd() {
  if ! command -v "$1" >/dev/null 2>&1; then
    echo "Missing required command: $1" >&2
    exit 1
  fi
}

require_cmd go
require_cmd node
require_cmd pnpm
require_cmd cargo
require_cmd rustc
require_cmd codesign
require_cmd ditto
require_cmd hdiutil
require_cmd shasum

PRODUCT_NAME="$(node -p "require('$TAURI_DIR/tauri.conf.json').productName")"
VERSION="$(node -p "require('$TAURI_DIR/tauri.conf.json').version")"
if [[ -z "$PRODUCT_NAME" || -z "$VERSION" ]]; then
  echo "Error: failed to read productName/version from $TAURI_DIR/tauri.conf.json" >&2
  exit 1
fi

mkdir -p "$BINARIES_DIR"

if [[ "$SKIP_TESTS" == "false" ]]; then
  log "Running Go APFS/IPC/Scanner test suite..."
  (cd "$CORE_DIR" && CGO_ENABLED=1 go test ./...)

  log "Running Svelte/TypeScript type check..."
  (cd "$ROOT_DIR" && pnpm check)
fi

build_sidecar() {
  local goarch="$1"
  local triple="$2"
  local out_bin="$BINARIES_DIR/diskforge-core-$triple"

  log "Building Go Core sidecar ($goarch -> $triple, version=$VERSION)..."
  (cd "$CORE_DIR" && CGO_ENABLED=1 GOOS=darwin GOARCH="$goarch" go build -ldflags="-s -w -X main.version=$VERSION" -o "$out_bin" ./cmd/diskforge-core)
  chmod +x "$out_bin"
}

HOST_ARCH="$(uname -m)"
if [[ "$UNIVERSAL" == "true" ]]; then
  build_sidecar "arm64" "aarch64-apple-darwin"
  build_sidecar "amd64" "x86_64-apple-darwin"
  TAURI_TARGET="universal-apple-darwin"
  DMG_ARCH="universal"
else
  if [[ "$HOST_ARCH" == "arm64" ]]; then
    build_sidecar "arm64" "aarch64-apple-darwin"
    TAURI_TARGET="aarch64-apple-darwin"
    DMG_ARCH="aarch64"
  else
    build_sidecar "amd64" "x86_64-apple-darwin"
    TAURI_TARGET="x86_64-apple-darwin"
    DMG_ARCH="x86_64"
  fi
fi

log "Ensuring frontend dependencies are installed..."
(cd "$ROOT_DIR" && pnpm install --frozen-lockfile || pnpm install)

log "Building Tauri v2 .app bundle for target $TAURI_TARGET (--no-sign)..."
(cd "$ROOT_DIR" && env \
  -u APPLE_SIGNING_IDENTITY -u APPLE_CERTIFICATE -u APPLE_CERTIFICATE_PASSWORD \
  -u APPLE_API_KEY -u APPLE_API_KEY_PATH -u APPLE_API_ISSUER -u APPLE_API_KEY_ID \
  -u APPLE_ID -u APPLE_PASSWORD -u APPLE_TEAM_ID \
  pnpm tauri build --target "$TAURI_TARGET" --bundles app --no-sign)

BUNDLE_BASE="$TAURI_DIR/target/$TAURI_TARGET/release/bundle"
if [[ ! -d "$BUNDLE_BASE/macos" ]]; then
  BUNDLE_BASE="$TAURI_DIR/target/release/bundle"
fi

APP_PATH="$(find "$BUNDLE_BASE/macos" -maxdepth 1 -name "*.app" | head -n 1 || true)"
if [[ -z "$APP_PATH" || ! -d "$APP_PATH" ]]; then
  echo "Error: .app bundle not found under $BUNDLE_BASE/macos" >&2
  exit 1
fi

ENTITLEMENTS="$TAURI_DIR/Entitlements.plist"
if [[ ! -f "$ENTITLEMENTS" ]]; then
  echo "Error: entitlements file not found at $ENTITLEMENTS" >&2
  exit 1
fi

SIGN_IDENTITY="${SIGN_IDENTITY:-${APPLE_SIGNING_IDENTITY:-}}"   # --sign flag wins over env
[[ -z "${SIGN_IDENTITY//[[:space:]]/}" ]] && SIGN_IDENTITY=""      # whitespace-only secret => ad-hoc

sign_inside_out() {
  local id="$1"; shift
  # Nested executables first (diskforge-core sidecar + main binary), then the bundle seal. No --deep.
  for bin in "$APP_PATH/Contents/MacOS/"*; do
    [[ -f "$bin" ]] || continue
    codesign --force "$@" --entitlements "$ENTITLEMENTS" --sign "$id" "$bin"
  done
  codesign --force "$@" --entitlements "$ENTITLEMENTS" --sign "$id" "$APP_PATH"
  codesign --verify --strict --verbose=2 "$APP_PATH"
}

if [[ -n "$SIGN_IDENTITY" ]]; then
  log "Signing $PRODUCT_NAME.app inside-out (Developer ID + Hardened Runtime)..."
  sign_inside_out "$SIGN_IDENTITY" --options runtime --timestamp
else
  warn "No Developer ID; ad-hoc signing $PRODUCT_NAME.app (users must run: xattr -cr /Applications/$PRODUCT_NAME.app)"
  sign_inside_out "-"
fi

STAGE_DIR="$(mktemp -d "${TMPDIR:-/tmp}/diskforge-dmg.XXXXXX")"
trap 'rm -rf "$STAGE_DIR"' EXIT
log "Staging .dmg payload with ditto and /Applications symlink..."
ditto "$APP_PATH" "$STAGE_DIR/$PRODUCT_NAME.app"
ln -s /Applications "$STAGE_DIR/Applications"

mkdir -p "$OUT_DIR"
DMG_NAME="${PRODUCT_NAME}_${VERSION}_${DMG_ARCH}.dmg"
DMG_PATH="$OUT_DIR/$DMG_NAME"
rm -f "$DMG_PATH" "$DMG_PATH.sha256"
log "Creating compressed DMG at $DMG_PATH..."
hdiutil create -volname "$PRODUCT_NAME" -srcfolder "$STAGE_DIR" -ov \
  -format UDZO -imagekey zlib-level=9 "$DMG_PATH"

if [[ -n "$SIGN_IDENTITY" ]]; then
  log "Signing DMG with Developer ID..."
  codesign --force --timestamp --sign "$SIGN_IDENTITY" "$DMG_PATH"
fi

if [[ "$NOTARIZE" == "true" ]]; then
  [[ -n "$SIGN_IDENTITY" ]] || { echo "Error: --notarize requires --sign" >&2; exit 1; }
  log "Submitting DMG to Apple notarization service..."
  if [[ -n "${APPLE_API_KEY_P8_PATH:-}" && -n "${APPLE_API_KEY_ID:-}" && -n "${APPLE_API_ISSUER:-}" ]]; then
    xcrun notarytool submit "$DMG_PATH" --key "$APPLE_API_KEY_P8_PATH" \
      --key-id "$APPLE_API_KEY_ID" --issuer "$APPLE_API_ISSUER" --wait
  elif [[ -n "${APPLE_ID:-}" && -n "${APPLE_TEAM_ID:-}" && -n "${APPLE_APP_PASSWORD:-}" ]]; then
    xcrun notarytool submit "$DMG_PATH" --apple-id "$APPLE_ID" \
      --team-id "$APPLE_TEAM_ID" --password "$APPLE_APP_PASSWORD" --wait
  else
    echo "Error: --notarize needs APPLE_API_KEY_P8_PATH/ID/ISSUER or APPLE_ID/TEAM_ID/APP_PASSWORD" >&2
    exit 1
  fi
  log "Stapling notarization ticket to DMG..."
  xcrun stapler staple "$DMG_PATH"
  spctl -a -t open --context context:primary-signature -vv "$DMG_PATH"
fi

( cd "$OUT_DIR" && shasum -a 256 "$DMG_NAME" > "$DMG_NAME.sha256" )
log "DMG:    $DMG_PATH ($(du -sh "$DMG_PATH" | awk '{print $1}'))"
log "SHA256: $(cat "$DMG_PATH.sha256")"
