# DiskForge

An APFS-honest, Trash-first, offline-first macOS storage intelligence and developer reclamation platform built with **Go**, **Tauri v2 (Rust)**, **Svelte 5**, and **TypeScript**.

DiskForge replaces opaque "System Data" and "Purgeable Space" guesswork with syscall-level APFS accounting, multi-runtime container and developer toolchain cleanup, local AI model management, and an optional native macOS Menu Bar HUD.

---

## Core Design Principles

- **APFS Mathematical Honesty**: Separates Physically Free, Purgeable, and Available bytes; deduplicates firmlinks, APFS clones, and hard-linked stores (e.g., pnpm/Bun); avoids materializing dataless iCloud/FileProvider placeholders (`SF_DATALESS`).
- **Four-Tier Risk Framing**: Classifies cleanable artifacts into **Safe**, **Review**, **Danger**, and **Protected Deny-List** (hard-blocked credentials, `.git`, and AI session transcripts).
- **Trash-First & Reversible**: Routes direct filesystem removals to macOS Trash (preserving Finder "Put Back") and displays a pre-flight command-preview manifest before executing CLI-delegated cleanups.
- **Process-Aware Protection**: Guards caches and VM disks belonging to currently running IDEs, package managers, or container engines.
- **Offline-First & Zero Telemetry**: Runs 100% locally with an embedded SQLite history ledger (`~/Library/Application Support/DiskForge/history.db`).

---

## Architecture

```text
┌──────────────────────────────────────────────────────────┐
│  Svelte 5 + TypeScript + Tailwind CSS v4 (WKWebView)     │
│  Main Dashboard (index.html) & Menu Bar HUD (hud.html)   │
└──────────────────────────▲───────────────────────────────┘
                           │ Tauri v2 IPC + Channels
┌──────────────────────────▼───────────────────────────────┐
│  Tauri v2 Rust Host (src-tauri/)                         │
│  Windowing, Tray/HUD, Notifications, Capabilities Gate   │
└──────────────────────────▲───────────────────────────────┘
                           │ Private Unix Domain Socket (0600)
                           │ + 256-bit per-session token
┌──────────────────────────▼───────────────────────────────┐
│  Go 1.25 Core Sidecar (core/, CGO_ENABLED=1)             │
│  Darwin getattrlistbulk() APFS scanner, Docker/OrbStack/ │
│  Colima/Podman UDS telemetry, Rules, FSEvents, SQLite    │
└──────────────────────────────────────────────────────────┘
```

---

## Prerequisites

- **macOS 14.0+** (Sonoma or newer) — prebuilt releases for `v1.0.0` target Apple Silicon (`arm64`); Intel (`x86_64`) Macs must build from source
- **Xcode Command Line Tools** (`xcode-select --install`, required for CGO + Darwin syscalls + `sqlite3`)
- **Go 1.25+**
- **Rust** (`rustup` stable toolchain)
- **Node.js 20+** and **pnpm**

---

## Install (Homebrew)

Prebuilt `v1.0.0` releases target **Apple Silicon (`arm64`)** on macOS 14.0+ (Sonoma). Intel (`x86_64`) users should build from source below.

```bash
brew install --cask suryanshp1/tap/diskforge
```

Because `v1.0.0` is ad-hoc signed (not notarized with an Apple Developer ID), remove quarantine after install if Gatekeeper blocks first launch:

```bash
xattr -cr /Applications/DiskForge.app
```

---

## Quick Start (Development)

### 1. Install frontend dependencies

```bash
pnpm install
```

### 2. Build the Go Core sidecar

Tauri bundles the Go sidecar from `src-tauri/binaries/diskforge-core-<target-triple>`. Build it for your Mac architecture before launching Tauri:

```bash
mkdir -p src-tauri/binaries

# Apple Silicon (arm64)
(cd core && CGO_ENABLED=1 GOOS=darwin GOARCH=arm64 go build -o ../src-tauri/binaries/diskforge-core-aarch64-apple-darwin ./cmd/diskforge-core)

# Or Intel (x86_64)
(cd core && CGO_ENABLED=1 GOOS=darwin GOARCH=amd64 go build -o ../src-tauri/binaries/diskforge-core-x86_64-apple-darwin ./cmd/diskforge-core)
```

### 3. Run the desktop app in dev mode

```bash
pnpm tauri dev
```

### Headless CLI Audit (Optional)

You can run the Go core directly in headless JSON audit mode without launching the GUI:

```bash
(cd core && CGO_ENABLED=1 go run ./cmd/diskforge-core --audit-json --scan-path "$HOME")
```

---

## Testing & Verification

```bash
# Go core unit tests (APFS, DevTools, IPC, Scanner)
(cd core && CGO_ENABLED=1 go test ./...)

# Svelte & TypeScript static check
pnpm check

# Frontend production bundle
pnpm build

# Rust host check
(cd src-tauri && cargo check)
```

---

## Building `.app` and `.dmg` Bundles

Use [script/build-dmg.sh](script/build-dmg.sh) to run tests, compile the version-stamped sidecar(s), build the Tauri `.app` with `--no-sign`, sign inside-out (ad-hoc by default, or Developer ID when `--sign` / `APPLE_SIGNING_IDENTITY` is set), and write a compressed `UDZO` `.dmg` plus `.sha256` into `release/`:

```bash
# Native architecture build (outputs release/DiskForge_<version>_aarch64.dmg + .sha256)
./script/build-dmg.sh

# Universal macOS build (arm64 + x86_64) — experimental; not shipped in v1.0.0
./script/build-dmg.sh --universal

# Developer ID signed + notarized (App Store Connect API key preferred)
./script/build-dmg.sh --sign "Developer ID Application: Name (TEAMID)" --notarize
```

Supported notarization environment variables: `APPLE_API_KEY_P8_PATH`, `APPLE_API_KEY_ID`, `APPLE_API_ISSUER` (preferred), or legacy `APPLE_ID`, `APPLE_TEAM_ID`, `APPLE_APP_PASSWORD`. Run `./script/build-dmg.sh --help` for all options.

To bump `package.json`, `src-tauri/tauri.conf.json`, `src-tauri/Cargo.toml`, and `src-tauri/Cargo.lock` together:

```bash
./script/bump-version.sh 1.0.1
```

---

## Project Layout

```text
.
├── core/                   # Go 1.25 CGO core sidecar (APFS, scanner, devtools, rules, store, IPC)
├── src/                    # Svelte 5 + TypeScript UI (Dashboard & Menu Bar HUD)
├── src-tauri/              # Tauri v2 Rust host, capabilities, icons, macOS integration
├── packaging/homebrew/     # Homebrew cask template (diskforge.rb)
├── script/                 # Packaging & version bump scripts (build-dmg.sh, bump-version.sh)
├── PRD.md                  # Product Requirements Document & market/architecture spec
├── index.html              # Main dashboard entry
└── hud.html                # Menu bar HUD entry
```

---

## Permissions & Privacy

DiskForge operates **offline with zero telemetry**. Scanning protected user folders (such as `~/Library/Mail` or system snapshot metadata) requires **Full Disk Access** in `System Settings > Privacy & Security > Full Disk Access`. If declined, DiskForge continues operating in FDA-optional mode across accessible home and developer directories.

---

## Contributing & License

- Contributions are welcome! Read [CONTRIBUTING.md](CONTRIBUTING.md) and our [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md) before opening a pull request.
- Security issues should be reported privately as described in [SECURITY.md](SECURITY.md).
- Licensed under the [MIT License](LICENSE).
