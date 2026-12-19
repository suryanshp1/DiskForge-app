# DiskForge Release Plan (macOS)

**App Repository:** `https://github.com/suryanshp1/DiskForge-app` *(to be created)*
**Web & Docs Repository:** `https://github.com/suryanshp1/DiskForge-web` *(to be created)*
**Homebrew Tap:** `https://github.com/suryanshp1/homebrew-tap` *(existing — add `Casks/diskforge.rb`)*
**Website:** `https://diskforge-web.pages.dev` (Cloudflare Pages)
**Bundle ID:** `com.diskforge.mac`
**Target Platform:** macOS 14.0+ (Sonoma) on Apple Silicon (`aarch64-apple-darwin`) for `v1.0.0`; Universal (`arm64` + `x86_64`) in a later release
**First Release:** `v1.0.0`

This plan copies the three-repo release setup already used by **Slipstream** (`SlipStream-app` → GitHub Release → `homebrew-tap` → `SlipStream-web`). It also covers what differs for DiskForge: a **Go CGO sidecar**, **pnpm**, **macOS 14 minimum**, **Full Disk Access**, and **Apple Events**.

> **Assumptions:** repo names `DiskForge-app` / `DiskForge-web`, cask token `diskforge`, and an ad-hoc signed first release (no paid Apple Developer ID yet). If any of these is wrong, change them in §3–§6 before running Phase 0.

---

## 1. Release Topology

```mermaid
flowchart LR
    dev["Maintainer: bump version + push tag vX.Y.Z"] --> gha["DiskForge-app: release-macos.yml on macos-15"]
    gha --> test["Go tests + svelte-check"]
    test --> build["build-dmg.sh: Go sidecar, Tauri .app, inside-out codesign, DMG, sha256"]
    build --> rel["GitHub Release vX.Y.Z: DiskForge_X.Y.Z_aarch64.dmg + .sha256"]
    rel --> tap["homebrew-tap: Casks/diskforge.rb (version + sha256)"]
    rel --> disp["repository_dispatch: release_published"]
    disp --> web["DiskForge-web: Astro build + wrangler pages deploy"]
    web --> site["diskforge-web.pages.dev shows vX.Y.Z"]
    tap --> users["brew install --cask suryanshp1/tap/diskforge"]
```

| Repo | Owns | Updated by |
| :--- | :--- | :--- |
| `DiskForge-app` | Source, `script/build-dmg.sh`, `packaging/homebrew/diskforge.rb` (template), release workflow | Maintainer |
| `homebrew-tap` | `Casks/slipstream.rb`, **`Casks/diskforge.rb`**, tap CI (`brew audit --strict`) | `DiskForge-app` CI via `HOMEBREW_TAP_TOKEN` |
| `DiskForge-web` | Astro 5 static site, docs, download page that reads the latest release when the site is built | `repository_dispatch` → Wrangler deploy (or `npm run deploy` by hand) |

---

## 2. Gap Analysis: DiskForge vs the Slipstream Release Setup

Problems found by reading the current repo. **Blockers (B) must be fixed before `v1.0.0`.**

| # | Sev | Finding | Evidence | Fix (section) |
| :-- | :-- | :--- | :--- | :--- |
| G1 | B | Folder is **not a git repo** and has no remote | `git status` → *not a git repository* | §3.1 |
| G2 | B | CI will fail: `pnpm/action-setup@v4` needs a pnpm version, but `package.json` has no `packageManager` field | `.github/workflows/ci.yml`, `package.json` | §4.1 |
| G3 | B | The script never seals the `.app` with a signature unless a Developer ID is set → `codesign --verify` fails and Gatekeeper says the app is **"damaged"** | `script/build-dmg.sh` (signing only runs if `APPLE_SIGNING_IDENTITY` is set) | §4.2 |
| G4 | B | Tauri is allowed to sign on its own, then the script re-signs with `--deep` (Apple no longer recommends this) and no entitlements file | `pnpm tauri build` without `--no-sign`; `codesign --deep` | §4.2, §4.3 |
| G5 | B | `osascript "tell application … to quit"` runs under `hardenedRuntime: true`, but there is no `com.apple.security.automation.apple-events` entitlement and no `NSAppleEventsUsageDescription` → Apple Events are refused (`-1743`) once the app is notarized | `src-tauri/src/macos.rs:72`, `tauri.conf.json` | §4.3 |
| G6 | B | No `.sha256` file is written, and the DMG ends up under `src-tauri/target/.../bundle/dmg` instead of a fixed `release/` folder → the cask and website have no stable inputs | `script/build-dmg.sh` | §4.2 |
| G7 | B | `SECURITY.md` still has the placeholder `[INSERT SECURITY EMAIL]` | `SECURITY.md` | §8 |
| G8 | M | Notarization uses an Apple ID and app-specific password; Slipstream uses an App Store Connect API key (`.p8`) → two different sets of secrets across your apps | `script/build-dmg.sh` | §4.2 |
| G9 | M | The DMG name is read from `package.json`, not from `tauri.conf.json` → a version mismatch would not be caught | `VERSION=$(node -p "require('package.json')...")` | §4.2 |
| G10 | M | The Go sidecar has no version stamp → you can't tell which build is running in a bug report | `core/cmd/diskforge-core/main.go` | §4.4 |
| G11 | M | README says Intel `x86_64` is supported, but v1.0.0 ships arm64 only | `README.md` → *Prerequisites* | §9 (decision D1) |
| G12 | L | `setup-go` cache points at `core/go.mod`, but there is no `go.sum` (zero deps) → a cache warning on every run | `ci.yml` | §4.5 |
| G13 | L | `PRD.md` (51 KB, includes market and strategy notes) would become public | repo root | §8 |

**Slipstream lessons applied here:** (a) one canonical homepage URL (Slipstream mixes `github.io` and `pages.dev`); (b) give the web repo a real `repository_dispatch` receiver (Slipstream sends the dispatch but nothing on the web side listens); (c) retry tap pushes, because two apps now write to the same tap.

---

## 3. Phase 0 — One-Time Setup (~1 h)

### 3.1 Repositories

```bash
cd ~/Documents/personal/cleaner
git init -b main
git add .
git commit -m "chore: initial import of DiskForge"
gh repo create suryanshp1/DiskForge-app --public --source . --push \
  --description "APFS-honest, Trash-first macOS storage intelligence and developer disk reclamation."

gh repo create suryanshp1/DiskForge-web --public \
  --description "Docs and download site for DiskForge"
```

Check `.gitignore` before the first push: `src-tauri/binaries/diskforge-core-*`, `src-tauri/target/`, `dist/`, `*.dmg`, `*.p12`, `*.db`, `*.sock` must all be ignored (they already are). Also add `release/` and `*.p8`.

### 3.2 Secrets

**`DiskForge-app` → Settings → Secrets → Actions**

| Secret | Purpose | Required for v1.0.0 |
| :--- | :--- | :--- |
| `HOMEBREW_TAP_TOKEN` | Fine-grained PAT, `Contents: Read and write` on `suryanshp1/homebrew-tap` (you can reuse Slipstream's token if it is scoped to the tap only) | Yes |
| `WEB_DISPATCH_TOKEN` | Fine-grained PAT, `Contents: Read and write` on `suryanshp1/DiskForge-web` (the `/dispatches` endpoint needs write access to contents) | Yes |
| `APPLE_CERTIFICATE_P12_BASE64` | Developer ID Application `.p12`, base64-encoded | Optional |
| `APPLE_CERTIFICATE_PASSWORD` | Password for the `.p12` | Optional |
| `APPLE_SIGNING_IDENTITY` | `Developer ID Application: Name (TEAMID)` | Optional |
| `APPLE_API_KEY_P8_BASE64` | App Store Connect API key `.p8`, base64-encoded | Optional |
| `APPLE_API_KEY_ID` | App Store Connect key ID | Optional |
| `APPLE_API_ISSUER` | App Store Connect issuer UUID | Optional |

**`DiskForge-web` → Settings → Secrets → Actions**

| Secret | Purpose |
| :--- | :--- |
| `CLOUDFLARE_API_TOKEN` | API token with `Account → Cloudflare Pages → Edit` |
| `CLOUDFLARE_ACCOUNT_ID` | Cloudflare account ID |

### 3.3 Cloudflare Pages

```bash
cd DiskForge-web
npx wrangler login
npx wrangler pages project create diskforge-web --production-branch=main
```

---

## 4. Phase 1 — `DiskForge-app` Release Engineering (~0.5–1 day)

### 4.1 `package.json` — pin pnpm (fixes G2)

```json
{
  "name": "diskforge",
  "version": "1.0.0",
  "packageManager": "pnpm@10.33.0",
  "...": "..."
}
```

### 4.2 `script/build-dmg.sh` — match Slipstream's signing and output (fixes G3, G4, G6, G8, G9)

Keep the current flags (`--universal`, `--skip-tests`, `--out-dir`). Add `--sign <identity>` and `--notarize`. Required changes:

1. **Default output folder:** `OUT_DIR="${OUT_DIR:-$ROOT_DIR/release}"`. Read `PRODUCT_NAME` and `VERSION` from `src-tauri/tauri.conf.json`, not `package.json`.
2. **Stamp the sidecar version** (see §4.4): `go build -ldflags="-s -w -X main.version=$VERSION"`.
3. **Remove** the step that signs the sidecar before bundling. Signing now happens once, inside-out, after the bundle is built.
4. **Stop Tauri from signing:**
   ```bash
   env -u APPLE_SIGNING_IDENTITY -u APPLE_CERTIFICATE -u APPLE_CERTIFICATE_PASSWORD \
       -u APPLE_API_KEY -u APPLE_API_KEY_PATH -u APPLE_API_ISSUER -u APPLE_API_KEY_ID \
       -u APPLE_ID -u APPLE_PASSWORD -u APPLE_TEAM_ID \
     pnpm tauri build --target "$TAURI_TARGET" --bundles app --no-sign
   ```
5. **Replace** the whole signing / DMG / notarization block with:

```bash
ENTITLEMENTS="$TAURI_DIR/Entitlements.plist"
SIGN_IDENTITY="${SIGN_IDENTITY:-${APPLE_SIGNING_IDENTITY:-}}"   # --sign flag wins over env
[[ -z "${SIGN_IDENTITY//[[:space:]]/}" ]] && SIGN_IDENTITY=""      # whitespace-only secret => ad-hoc

sign_inside_out() {
  local id="$1"; shift
  # Nested executables first (diskforge-core sidecar + main binary), then the bundle seal. No --deep.
  for bin in "$APP_PATH/Contents/MacOS/"*; do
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
ditto "$APP_PATH" "$STAGE_DIR/$PRODUCT_NAME.app"
ln -s /Applications "$STAGE_DIR/Applications"

mkdir -p "$OUT_DIR"
DMG_NAME="${PRODUCT_NAME}_${VERSION}_${DMG_ARCH}.dmg"
DMG_PATH="$OUT_DIR/$DMG_NAME"
rm -f "$DMG_PATH" "$DMG_PATH.sha256"
hdiutil create -volname "$PRODUCT_NAME" -srcfolder "$STAGE_DIR" -ov \
  -format UDZO -imagekey zlib-level=9 "$DMG_PATH"

if [[ -n "$SIGN_IDENTITY" ]]; then
  codesign --force --timestamp --sign "$SIGN_IDENTITY" "$DMG_PATH"
fi

if [[ "$NOTARIZE" == "true" ]]; then
  [[ -n "$SIGN_IDENTITY" ]] || { echo "Error: --notarize requires --sign" >&2; exit 1; }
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
  xcrun stapler staple "$DMG_PATH"
  spctl -a -t open --context context:primary-signature -vv "$DMG_PATH"
fi

( cd "$OUT_DIR" && shasum -a 256 "$DMG_NAME" > "$DMG_NAME.sha256" )
log "DMG:    $DMG_PATH ($(du -sh "$DMG_PATH" | awk '{print $1}'))"
log "SHA256: $(cat "$DMG_PATH.sha256")"
```

### 4.3 Entitlements and Info.plist (fixes G4, G5)

`src-tauri/Entitlements.plist` — DiskForge runs offline and outside the App Sandbox, so the only entitlement it needs is Apple Events (used by `quit_app_process`):

```xml
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
    <key>com.apple.security.automation.apple-events</key>
    <true/>
</dict>
</plist>
```

`src-tauri/Info.plist` — Tauri v2 merges this file into the bundle automatically:

```xml
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
    <key>NSAppleEventsUsageDescription</key>
    <string>DiskForge asks running developer apps to quit cleanly before reclaiming their caches.</string>
</dict>
</plist>
```

Also add `"entitlements": "Entitlements.plist"` under `bundle.macOS` in `tauri.conf.json`, so `pnpm tauri build` and the script use the same file.

### 4.4 Sidecar version stamp (fixes G10)

```go
// core/cmd/diskforge-core/main.go
var version = "dev" // overridden by -ldflags "-X main.version=X.Y.Z"

// in main(), with the other flags:
showVersion := flag.Bool("version", false, "Print version and exit")
// after flag.Parse():
if *showVersion { fmt.Println(version); return }
```

The smoke test then runs `DiskForge.app/Contents/MacOS/diskforge-core --version`.

### 4.5 `ci.yml` small fixes (G12)

- `actions/setup-go@v5`: replace `cache-dependency-path: core/go.mod` with `cache: false` (there is no `go.sum`).
- Add a step after `cargo check --locked`: `cd src-tauri && cargo test --locked` (keeps the Rust host tests running on every PR).

### 4.6 `script/bump-version.sh` (new — keeps the three manifests in sync)

```bash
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
```

### 4.7 `packaging/homebrew/diskforge.rb` (cask template — CI fills in `version` and `sha256`)

```ruby
cask "diskforge" do
  version "1.0.0"
  sha256 "0000000000000000000000000000000000000000000000000000000000000000"

  url "https://github.com/suryanshp1/DiskForge-app/releases/download/v#{version}/DiskForge_#{version}_aarch64.dmg"
  name "DiskForge"
  desc "APFS-aware storage analyser and developer cache reclaimer"
  homepage "https://diskforge-web.pages.dev/"

  livecheck do
    url :url
    strategy :github_latest
  end

  depends_on arch: :arm64
  depends_on macos: ">= :sonoma"

  app "DiskForge.app"

  uninstall quit: "com.diskforge.mac"

  zap trash: [
    "~/Library/Application Support/com.diskforge.mac",
    "~/Library/Application Support/DiskForge",
    "~/Library/Caches/com.diskforge.mac",
    "~/Library/Preferences/com.diskforge.mac.plist",
    "~/Library/Saved Application State/com.diskforge.mac.savedState",
    "~/Library/WebKit/com.diskforge.mac",
  ]

  caveats <<~EOS
    DiskForge is ad-hoc signed (not notarized with an Apple Developer ID).
    If macOS Gatekeeper blocks #{token} on first launch, run:
      xattr -cr #{appdir}/DiskForge.app

    DiskForge works best with Full Disk Access:
      System Settings -> Privacy & Security -> Full Disk Access -> DiskForge
    Ad-hoc signed builds lose that permission on every upgrade; turn it on again after each `brew upgrade`.
  EOS
end
```

- `uninstall quit:` closes the host app. The Go sidecar then exits by itself when its stdin closes (`--watch-stdin=true`), so it does not need its own `uninstall` entry.
- `zap` removes `history.db` (in `~/Library/Application Support/DiskForge`) and the Tauri/WebKit state. `brew style` checks the order of this list, and tap CI (§5) enforces it.
- **No `binary` stanza in v1.0.0.** `diskforge-core` is an internal IPC sidecar, not a supported CLI. Exposing `--audit-json` as a `diskforge` command is decision D3.

### 4.8 `.github/workflows/release-macos.yml` (new)

```yaml
name: DiskForge macOS Release

on:
  push:
    tags: ["v*"]
  workflow_dispatch:

permissions:
  contents: write

concurrency:
  group: release-${{ github.ref }}
  cancel-in-progress: false

jobs:
  build-sign-release:
    runs-on: macos-15 # Apple Silicon
    timeout-minutes: 60
    env:
      CGO_ENABLED: "1"
      MACOSX_DEPLOYMENT_TARGET: "14.0"
    steps:
      - uses: actions/checkout@v4

      - name: Verify tag matches manifests
        if: startsWith(github.ref, 'refs/tags/v')
        run: |
          set -euo pipefail
          TAG="${GITHUB_REF_NAME#v}"
          CONF=$(node -p "require('./src-tauri/tauri.conf.json').version")
          PKG=$(node -p "require('./package.json').version")
          CARGO=$(awk -F'"' '/^\[package\]/{p=1;next} /^\[/{p=0} p&&/^version *=/{print $2; exit}' src-tauri/Cargo.toml)
          if [[ "$TAG" != "$CONF" || "$TAG" != "$PKG" || "$TAG" != "$CARGO" ]]; then
            echo "::error::v$TAG mismatches tauri.conf.json=$CONF package.json=$PKG Cargo.toml=$CARGO"
            exit 1
          fi
          echo "VERSION=$TAG" >> "$GITHUB_ENV"

      - name: Resolve version (manual dry-run)
        if: "!startsWith(github.ref, 'refs/tags/v')"
        run: echo "VERSION=$(node -p "require('./src-tauri/tauri.conf.json').version")" >> "$GITHUB_ENV"

      - uses: pnpm/action-setup@v4
      - uses: actions/setup-node@v4
        with:
          node-version: "22"
          cache: pnpm
      - uses: actions/setup-go@v5
        with:
          go-version: "1.25.x"
          cache: false
      - uses: dtolnay/rust-toolchain@stable
        with:
          targets: aarch64-apple-darwin
      - uses: Swatinem/rust-cache@v2
        with:
          workspaces: src-tauri

      - name: Install frontend dependencies
        run: pnpm install --frozen-lockfile

      - name: Test (Go core + Svelte/TS + Rust host)
        run: |
          (cd core && go test ./...)
          pnpm check
          (cd src-tauri && mkdir -p binaries && cargo test --locked)

      - name: Import Developer ID certificate & API key (optional)
        env:
          APPLE_CERTIFICATE_P12_BASE64: ${{ secrets.APPLE_CERTIFICATE_P12_BASE64 }}
          APPLE_CERTIFICATE_PASSWORD: ${{ secrets.APPLE_CERTIFICATE_PASSWORD }}
          APPLE_API_KEY_P8_BASE64: ${{ secrets.APPLE_API_KEY_P8_BASE64 }}
        run: |
          set -euo pipefail
          if [[ -z "${APPLE_CERTIFICATE_P12_BASE64:-}" ]]; then
            echo "::notice::No Developer ID certificate; build will be ad-hoc signed."
            exit 0
          fi
          KEYCHAIN_PATH="$RUNNER_TEMP/build.keychain-db"
          KEYCHAIN_PASSWORD="$(openssl rand -hex 16)"
          echo "$APPLE_CERTIFICATE_P12_BASE64" | base64 --decode > "$RUNNER_TEMP/cert.p12"
          security create-keychain -p "$KEYCHAIN_PASSWORD" "$KEYCHAIN_PATH"
          security set-keychain-settings -lut 21600 "$KEYCHAIN_PATH"
          security unlock-keychain -p "$KEYCHAIN_PASSWORD" "$KEYCHAIN_PATH"
          security import "$RUNNER_TEMP/cert.p12" -P "$APPLE_CERTIFICATE_PASSWORD" -A -t cert -f pkcs12 -k "$KEYCHAIN_PATH"
          security set-key-partition-list -S apple-tool:,apple:,codesign: -s -k "$KEYCHAIN_PASSWORD" "$KEYCHAIN_PATH"
          security list-keychains -d user -s "$KEYCHAIN_PATH" login.keychain-db
          rm -f "$RUNNER_TEMP/cert.p12"
          echo "KEYCHAIN_PATH=$KEYCHAIN_PATH" >> "$GITHUB_ENV"
          if [[ -n "${APPLE_API_KEY_P8_BASE64:-}" ]]; then
            echo "$APPLE_API_KEY_P8_BASE64" | base64 --decode > "$RUNNER_TEMP/AuthKey.p8"
            chmod 600 "$RUNNER_TEMP/AuthKey.p8"
            echo "APPLE_API_KEY_P8_PATH=$RUNNER_TEMP/AuthKey.p8" >> "$GITHUB_ENV"
          fi

      - name: Build, sign & package DMG
        env:
          APPLE_SIGNING_IDENTITY: ${{ secrets.APPLE_SIGNING_IDENTITY }}
          APPLE_API_KEY_ID: ${{ secrets.APPLE_API_KEY_ID }}
          APPLE_API_ISSUER: ${{ secrets.APPLE_API_ISSUER }}
        run: |
          set -euo pipefail
          for v in APPLE_SIGNING_IDENTITY APPLE_API_KEY_ID APPLE_API_ISSUER; do
            [[ -z "${!v//[[:space:]]/}" ]] && unset "$v"
          done
          ARGS=(--skip-tests --out-dir release)
          if [[ -n "${APPLE_SIGNING_IDENTITY:-}" ]]; then
            ARGS+=(--sign "$APPLE_SIGNING_IDENTITY")
            [[ -n "${APPLE_API_KEY_P8_PATH:-}" ]] && ARGS+=(--notarize)
          fi
          chmod +x ./script/build-dmg.sh
          ./script/build-dmg.sh "${ARGS[@]}"
          test -f "release/DiskForge_${VERSION}_aarch64.dmg"
          test -f "release/DiskForge_${VERSION}_aarch64.dmg.sha256"

      - name: Clean up keychain & API key
        if: always()
        run: |
          [[ -n "${KEYCHAIN_PATH:-}" && -f "$KEYCHAIN_PATH" ]] && security delete-keychain "$KEYCHAIN_PATH" || true
          rm -f "$RUNNER_TEMP/cert.p12" "$RUNNER_TEMP/AuthKey.p8"

      - name: Upload dry-run artifact
        if: "!startsWith(github.ref, 'refs/tags/v')"
        uses: actions/upload-artifact@v4
        with:
          name: DiskForge_${{ env.VERSION }}_aarch64
          path: release/DiskForge_*

      - name: Publish GitHub Release
        if: startsWith(github.ref, 'refs/tags/v')
        uses: softprops/action-gh-release@v2
        with:
          generate_release_notes: true
          files: |
            release/DiskForge_*.dmg
            release/DiskForge_*.dmg.sha256

      - name: Update Homebrew tap (Casks/diskforge.rb)
        if: startsWith(github.ref, 'refs/tags/v')
        env:
          HOMEBREW_TAP_TOKEN: ${{ secrets.HOMEBREW_TAP_TOKEN }}
        run: |
          set -euo pipefail
          if [[ -z "${HOMEBREW_TAP_TOKEN:-}" ]]; then
            echo "::notice::HOMEBREW_TAP_TOKEN not set; skipping tap update."; exit 0
          fi
          SHA256=$(awk '{print $1}' "release/DiskForge_${VERSION}_aarch64.dmg.sha256")
          [[ "$SHA256" =~ ^[0-9a-f]{64}$ ]] || { echo "::error::invalid sha256 '$SHA256'"; exit 1; }

          TAP_DIR="$RUNNER_TEMP/homebrew-tap"
          GIT_TERMINAL_PROMPT=0 git clone "https://x-access-token:${HOMEBREW_TAP_TOKEN}@github.com/suryanshp1/homebrew-tap.git" "$TAP_DIR"
          CASK="$TAP_DIR/Casks/diskforge.rb"
          mkdir -p "$TAP_DIR/Casks"
          cp packaging/homebrew/diskforge.rb "$CASK"
          sed -i '' -E "s/^([[:space:]]*version \")[^\"]+(\")/\1${VERSION}\2/" "$CASK"
          sed -i '' -E "s/^([[:space:]]*sha256 \")[^\"]+(\")/\1${SHA256}\2/" "$CASK"
          grep -qE "^[[:space:]]*version \"${VERSION}\"$" "$CASK"
          grep -qE "^[[:space:]]*sha256 \"${SHA256}\"$" "$CASK"
          ruby -c "$CASK"

          cd "$TAP_DIR"
          git config user.name "github-actions[bot]"
          git config user.email "41898282+github-actions[bot]@users.noreply.github.com"
          git add Casks/diskforge.rb
          git diff --cached --quiet && { echo "Cask unchanged"; exit 0; }
          git commit -m "chore(cask): bump diskforge to v${VERSION}"
          # Slipstream's release workflow also pushes to this tap; rebase and retry if it raced us
          for i in 1 2 3; do
            git push origin HEAD:main && exit 0
            git pull --rebase origin main
            sleep $((i * 5))
          done
          echo "::error::Failed to push tap after 3 attempts"; exit 1

      - name: Trigger DiskForge-web rebuild
        if: startsWith(github.ref, 'refs/tags/v')
        env:
          WEB_DISPATCH_TOKEN: ${{ secrets.WEB_DISPATCH_TOKEN }}
        run: |
          if [[ -z "${WEB_DISPATCH_TOKEN:-}" ]]; then
            echo "::notice::WEB_DISPATCH_TOKEN not set; run 'npm run deploy' in DiskForge-web manually."; exit 0
          fi
          curl -fsSL -X POST \
            -H "Accept: application/vnd.github+json" \
            -H "Authorization: Bearer ${WEB_DISPATCH_TOKEN}" \
            -H "X-GitHub-Api-Version: 2022-11-28" \
            "https://api.github.com/repos/suryanshp1/DiskForge-web/dispatches" \
            -d "{\"event_type\":\"release_published\",\"client_payload\":{\"version\":\"${VERSION}\"}}"
```

> [!IMPORTANT]
> `cargo test` in `src-tauri` needs `binaries/diskforge-core-aarch64-apple-darwin` to exist, because `tauri-build` checks every `externalBin` path. If the test step fails for that reason, build the sidecar before `cargo test` (as `ci.yml` already does), or move `cargo test` to after the build step.

---

## 5. Phase 2 — `homebrew-tap` Changes (~1 h)

1. **No CI change needed.** `.github/workflows/ci.yml` already loops over `Casks/*.rb` and runs `brew style` and `brew audit --cask --strict`.
2. **Bootstrap commit:** copy `packaging/homebrew/diskforge.rb` into `Casks/diskforge.rb` with the real `version` and `sha256` from the `v1.0.0` release. After that, release CI keeps it up to date.
3. **Update the README** so it covers more than one app:
   - Title: `# suryanshp1 Homebrew Tap`, with a table of casks (`slipstream`, `diskforge`) showing description, minimum macOS, and architecture.
   - A DiskForge section with install, Gatekeeper, **Full Disk Access re-grant after upgrade**, upgrade, and `--zap` uninstall steps.
   - A "Release Automation" section listing both source workflows.
4. Change the GitHub repo description from "SlipStream Homebrew Cask" to "Homebrew casks for Slipstream and DiskForge".

---

## 6. Phase 3 — `DiskForge-web` (~1–2 days)

Build it from the **SlipStream-web** setup (Astro 5 `output: 'static'`, MDX docs, Wrangler deploy to Cloudflare Pages), but give it **its own visual identity**. The app already uses a dark `#0d0f12` canvas. Lean into a "forensic instrument" look: monospaced byte counts, a palette built from the risk tiers (Safe / Review / Danger / Protected), and an APFS block-map motif. Do not copy Slipstream's styling.

### 6.1 What to change from the Slipstream setup

| File | Change |
| :--- | :--- |
| `package.json` | `name: diskforge-web`; `deploy`: `npm run build && npx wrangler pages deploy dist --project-name diskforge-web` |
| `wrangler.toml` | `name = "diskforge-web"` |
| `astro.config.mjs` | `site` default: `https://diskforge-web.pages.dev` |
| `src/lib/github.ts` | `REPO_SLUG = 'suryanshp1/DiskForge-app'`; cask `Casks/diskforge.rb`; `HOMEBREW_ONELINE_CMD = 'brew install --cask suryanshp1/tap/diskforge'`; `GATEKEEPER_CMD = 'xattr -cr /Applications/DiskForge.app'`; DMG pattern `DiskForge_${v}_aarch64.dmg`; set the `FALLBACK_*` constants from the `v1.0.0` release |
| `public/_headers` | Keep it, and add `Content-Security-Policy: default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'` |

### 6.2 Pages and docs

- `index.astro`: hero with download button and copyable brew command; an "APFS honesty" section (Physical Free vs Purgeable vs Available); four-tier risk model; developer reclamation (Docker/OrbStack/Colima/Podman, toolchains, local AI models); Menu Bar HUD; privacy (zero telemetry).
- `download.astro`: version, size, SHA-256, minimum macOS 14, Apple Silicon only, and a Gatekeeper walkthrough.
- `src/content/docs/`: `getting-started`, `installation`, `full-disk-access`, `risk-tiers`, `developer-cleanup`, `trash-and-restore`, `security-privacy`, `release-guide` (copy of §7 for maintainers).
- `404.astro`, `robots.txt`, `og-image.png`, favicon taken from `src-tauri/icons/`.

### 6.3 Auto-deploy on release (`.github/workflows/deploy.yml`)

```yaml
name: Deploy to Cloudflare Pages
on:
  repository_dispatch:
    types: [release_published]
  push:
    branches: [main]
  workflow_dispatch:

concurrency:
  group: pages-deploy
  cancel-in-progress: true

jobs:
  deploy:
    runs-on: ubuntu-latest
    permissions:
      contents: read
    steps:
      - uses: actions/checkout@v4
      - uses: actions/setup-node@v4
        with: { node-version: "22", cache: npm }
      - run: npm ci
      - run: npm run build
        env:
          GITHUB_TOKEN: ${{ secrets.GITHUB_TOKEN }} # raises the GitHub API rate limit for github.ts
      - run: npx wrangler pages deploy dist --project-name diskforge-web --branch main
        env:
          CLOUDFLARE_API_TOKEN: ${{ secrets.CLOUDFLARE_API_TOKEN }}
          CLOUDFLARE_ACCOUNT_ID: ${{ secrets.CLOUDFLARE_ACCOUNT_ID }}
```

`npm run deploy` from a laptop still works as a manual fallback.

---

## 7. Recurring Release Runbook (each `vX.Y.Z`)

### 7.1 Pre-release verification (local, Apple Silicon)

```bash
git checkout main && git pull origin main
pnpm install --frozen-lockfile

(cd core && CGO_ENABLED=1 go test ./...)
pnpm check
pnpm build
(cd src-tauri && cargo check --locked)

# Dry-run packaging (ad-hoc signed)
./script/build-dmg.sh --out-dir release
```

### 7.2 Bump version

```bash
./script/bump-version.sh X.Y.Z
git add package.json src-tauri/tauri.conf.json src-tauri/Cargo.toml src-tauri/Cargo.lock
git commit -m "chore(release): bump version to vX.Y.Z"
git push origin main
```

Also update `SECURITY.md` → *Supported Versions* when the minor or major version changes.

### 7.3 Tag and release

```bash
git tag -a "vX.Y.Z" -m "Release vX.Y.Z"
git push origin "vX.Y.Z"
```

`release-macos.yml` then:
1. Checks the tag against `tauri.conf.json`, `package.json`, and `Cargo.toml`.
2. Runs the Go, Svelte/TS, and Rust tests.
3. Imports the Developer ID certificate if it is configured.
4. Builds the sidecar (version-stamped), builds the Tauri `.app` with `--no-sign`, and signs inside-out (ad-hoc, or Hardened Runtime + notarize + staple).
5. Writes `release/DiskForge_X.Y.Z_aarch64.dmg` and its `.sha256`.
6. Publishes GitHub Release `vX.Y.Z`.
7. Updates `homebrew-tap/Casks/diskforge.rb`, retrying if another push got there first.
8. Sends `release_published` to `DiskForge-web`, which rebuilds and redeploys.

### 7.4 Post-release smoke test

```bash
V=X.Y.Z
gh release download "v$V" -R suryanshp1/DiskForge-app -p "DiskForge_${V}_aarch64.dmg*"
shasum -a 256 -c "DiskForge_${V}_aarch64.dmg.sha256"

hdiutil attach "DiskForge_${V}_aarch64.dmg" -nobrowse -readonly
APP=/Volumes/DiskForge/DiskForge.app
codesign --verify --deep --strict --verbose=2 "$APP"
codesign -d --entitlements - "$APP" | grep -q apple-events
lipo -archs "$APP/Contents/MacOS/diskforge-core"        # expect: arm64
"$APP/Contents/MacOS/diskforge-core" --version          # expect: X.Y.Z
plutil -extract CFBundleShortVersionString raw "$APP/Contents/Info.plist"
hdiutil detach /Volumes/DiskForge
# Developer ID builds only:
# spctl -a -vvv -t open --context context:primary-signature "DiskForge_${V}_aarch64.dmg"

brew update
brew install --cask suryanshp1/tap/diskforge     # or: brew upgrade --cask diskforge
xattr -cr /Applications/DiskForge.app            # ad-hoc builds only
open -a DiskForge
pgrep -fl diskforge-core                         # sidecar is running
stat -f '%Lp' "$(getconf DARWIN_USER_TEMP_DIR)diskforge-$(id -u).sock"   # expect: 600
osascript -e 'quit app "DiskForge"'; sleep 2; pgrep -fl diskforge-core || echo "sidecar exited cleanly"
```

Manual checks:
- [ ] First scan completes. Physically Free, Purgeable, and Available numbers match `diskutil apfs list` to within rounding.
- [ ] Full Disk Access: grant it, restart the app, confirm `~/Library/Mail` is scanned. Revoke it, confirm the app keeps working in FDA-optional mode.
- [ ] Trash flow: delete a Safe item → it appears in the Trash → Finder **Put Back** restores it.
- [ ] Protected Deny-List: `~/.ssh` and `.git` cannot be selected.
- [ ] Menu Bar HUD opens from the tray and with the global shortcut.
- [ ] "Quit app" for a running dev tool triggers the Apple Events consent prompt once and then works.
- [ ] `https://diskforge-web.pages.dev/download` shows `vX.Y.Z`, the SHA matches, and the download link works.
- [ ] `brew uninstall --cask --zap diskforge` removes `~/Library/Application Support/DiskForge`.

### 7.5 Hotfix and rollback

- **CI fails before publishing:** fix on `main`, delete the tag (`git tag -d vX.Y.Z && git push origin :refs/tags/vX.Y.Z`), tag again, push.
- **A broken release is already public:** never reuse a published tag. Mark the GitHub Release as *Pre-release* (this drops it from `releases/latest`, so `livecheck` and the website fall back to the previous release), revert the tap commit (`git revert <sha>` in `homebrew-tap`), fix the bug, and ship `vX.Y.(Z+1)`.
- **A data-safety bug** (deny-list bypass, or files removed without going to the Trash): treat it as P0. Yank the release as above immediately, publish a GitHub Security Advisory, and put a warning banner on the website.

---

## 8. `v1.0.0` Launch Checklist

- [ ] G1: git repo initialized; `DiskForge-app` and `DiskForge-web` created
- [ ] G2: `packageManager` pinned; `ci.yml` green on `main`
- [ ] G3/G4/G6/G8/G9: `build-dmg.sh` refactor merged; local dry run gives `release/DiskForge_1.0.0_aarch64.dmg` + `.sha256`, and `codesign --verify --strict` passes
- [ ] G5: `Entitlements.plist` and `Info.plist` added; `quit_app_process` works from the DMG build
- [ ] G7: real security contact in `SECURITY.md` (or "GitHub Security Advisories only")
- [ ] G10: `diskforge-core --version` prints `1.0.0`
- [ ] G11: README says "Apple Silicon builds published; Intel: build from source" (until D1 is done)
- [ ] G13: decide whether to publish `PRD.md`, move it to `docs/`, or keep it out of the public repo
- [ ] `HOMEBREW_TAP_TOKEN` and `WEB_DISPATCH_TOKEN` set on `DiskForge-app`; Cloudflare secrets set on `DiskForge-web`
- [ ] `workflow_dispatch` dry run of `release-macos.yml` passes; artifact downloaded and smoke-tested
- [ ] Tag `v1.0.0` → release → tap CI green → site live
- [ ] Tap README updated for more than one app

---

## 9. Open Decisions

| ID | Decision | Recommendation |
| :-- | :--- | :--- |
| D1 | Ship Universal (`arm64` + `x86_64`) or arm64 only | **arm64 only for 1.0.0**, matching Slipstream and keeping risk low. Add `--universal` in 1.1 after cross-compiling the CGO sidecar with `GOARCH=amd64` on `macos-15` and smoke-testing on an Intel Mac. The cask then needs `arch arm: "aarch64", intel: "x86_64"` or a single universal DMG. |
| D2 | Apple Developer ID ($99/yr) | **Strongly recommended for DiskForge** — more so than for Slipstream. An ad-hoc signature changes with every build, so macOS **revokes Full Disk Access on every upgrade**, which hurts DiskForge's core value. A Developer ID keeps the signing identity stable across releases, so FDA survives upgrades, and it removes the `xattr -cr` step. |
| D3 | Expose a `diskforge` CLI (headless `--audit-json`) through a cask `binary` stanza | **Defer.** First split it from the IPC sidecar (`--watch-stdin` defaults to true, which surprises shell users) and document a stable JSON output format. |
| D4 | Auto-update inside the app (Tauri updater) | **Defer.** Homebrew and the website cover distribution. The updater needs its own signing keys and a manifest server. |

---

## 10. Effort & Cost

| Phase | Effort | Cost |
| :--- | :--- | :--- |
| 0 — Repos, secrets, Cloudflare | ~1 h | \$0 |
| 1 — App release engineering | 0.5–1 day | \$0 (macOS runner minutes are free for public repos) |
| 2 — Tap | ~1 h | \$0 |
| 3 — Website | 1–2 days | \$0 (Cloudflare Pages free tier) |
| Optional — Developer ID | ~2 h setup | \$99/year |

---

## 11. Risks

| Type | Risk | Mitigation |
| :--- | :--- | :--- |
| UX | Ad-hoc signing → Gatekeeper says "damaged" and FDA is revoked on every upgrade | Cask `caveats`, website walkthrough, re-grant prompt in the app; Developer ID (D2) fixes it |
| Security | Hardened Runtime without the Apple Events entitlement → quitting apps silently fails after notarization | Entitlement + `NSAppleEventsUsageDescription` (§4.3); smoke test checks the entitlement |
| Build | `--deep` and Tauri signing on their own leave the sidecar and bundle signatures out of step | `--no-sign`, then a single inside-out signing pass (§4.2) |
| Release | Tag and manifest versions drift apart | `bump-version.sh` + tag check in CI |
| Supply chain | A tap token leak lets someone push a malicious cask | Fine-grained PAT scoped to `homebrew-tap` only, 90-day expiry, `sha256` format check before commit |
| Concurrency | Slipstream and DiskForge releases push to the tap at the same time | Rebase-and-retry loop (§4.8) |
| Data safety | A regression in the deny-list or Trash-first behaviour reaches users | Go tests block the release; manual checks in §7.4; P0 yank procedure in §7.5 |
| Website | GitHub API rate limit at build time → site shows the fallback version | `GITHUB_TOKEN` in the deploy workflow; `FALLBACK_*` constants updated each release |
| Scope | README promises Intel builds that are not published | README note now; D1 in 1.1 |

---

**Confidence: 88%.** The structure follows the proven Slipstream setup. Not yet verified: (1) whether `cargo test` in `src-tauri` needs the sidecar built first; (2) the exact zap-list order `brew style` expects; (3) whether TCC enforces the Apple Events entitlement on an `osascript` child process of an ad-hoc signed, Hardened Runtime parent before notarization. The Phase 1 dry run (`workflow_dispatch`) checks all three.

> If anything here is wrong, the release can fail — check these assumptions before running it.
