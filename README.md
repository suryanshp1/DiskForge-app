<div align="center">

<img src="src-tauri/icons/icon.png" width="112" height="112" alt="DiskForge logo" />

# DiskForge

**APFS-honest, Trash-first, offline-first macOS storage intelligence and developer reclamation.**

Replace opaque *"System Data"* and *"Purgeable Space"* guesswork with syscall-level APFS accounting, multi-runtime container & toolchain cleanup, local AI weight management, and a native macOS Menu Bar HUD.

<p>
  <a href="https://github.com/suryanshp1/DiskForge-app/releases/latest">
    <img src="https://img.shields.io/badge/release-v1.0.0-34d399?style=flat-square&labelColor=111318" alt="Release v1.0.0" />
  </a>
  <a href="https://github.com/suryanshp1/DiskForge-app/actions/workflows/ci.yml">
    <img src="https://github.com/suryanshp1/DiskForge-app/actions/workflows/ci.yml/badge.svg?style=flat-square" alt="CI status" />
  </a>
  <img src="https://img.shields.io/badge/macOS-14.0%2B%20(Apple%20Silicon)-1b1f27?style=flat-square&labelColor=111318" alt="macOS 14.0+ Apple Silicon" />
  <a href="LICENSE">
    <img src="https://img.shields.io/badge/license-MIT-60a5fa?style=flat-square&labelColor=111318" alt="MIT License" />
  </a>
</p>

<p>
  <img src="https://img.shields.io/badge/Go-1.25-00ADD8?style=flat-square&logo=go&logoColor=white&labelColor=111318" alt="Go 1.25" />
  <img src="https://img.shields.io/badge/Tauri-v2-24C8DB?style=flat-square&logo=tauri&logoColor=white&labelColor=111318" alt="Tauri v2" />
  <img src="https://img.shields.io/badge/Svelte-5-FF3E00?style=flat-square&logo=svelte&logoColor=white&labelColor=111318" alt="Svelte 5" />
  <img src="https://img.shields.io/badge/TypeScript-5.9-3178C6?style=flat-square&logo=typescript&logoColor=white&labelColor=111318" alt="TypeScript 5.9" />
</p>

<p>
  <a href="#install">Install</a> ·
  <a href="#features">Features</a> ·
  <a href="#safety-model">Safety Model</a> ·
  <a href="#architecture">Architecture</a> ·
  <a href="#development">Development</a> ·
  <a href="#packaging--releases">Packaging</a> ·
  <a href="https://diskforge-web.pages.dev/">Website</a>
</p>

</div>

---

## Why DiskForge?

Most macOS cleaners treat APFS like a flat folder tree, bundle telemetry, and offer one-click `rm -rf` buttons. DiskForge is engineered around macOS filesystem reality and reversible developer workflows.

| Problem with Generic Cleaners | DiskForge Approach |
| :--- | :--- |
| Conflates apparent, purgeable, and free space | Separates **Physically Free**, **Purgeable**, and **Available** bytes with `GB` / `GiB` toggle |
| Double-counts firmlinks, clones, and hardlinks | Deduplicates APFS firmlinks, clones, and shared stores (`pnpm` / `Bun`) via `getattrlistbulk()` |
| Accidentally downloads evicted iCloud files | Skips dataless FileProvider placeholders (`SF_DATALESS`) and disables materialization |
| Permanently deletes files with `rm -rf` | **Trash-first** removals (preserving Finder *Put Back*) + pre-flight CLI command previews |
| Wipes active IDE/container caches mid-run | **Process Guard** blocks mutation when owning IDEs, package managers, or daemons are live |
| Risks credentials and AI agent history | Hard-blocked **Protected Deny-List** for `.ssh`, `.aws`, keychains, `.git`, and coding-agent transcripts |
| Sends file trees or usage analytics home | **100% offline** with zero telemetry and a local SQLite ledger |

---

## Features

### Six Purpose-Built Views

| View | Capabilities |
| :--- | :--- |
| **Spatial Map** | Interactive canvas **Sunburst** & **Treemap** visualizer colored by risk tier, category, or file age, paired with a virtualized file table and inspector drawer. |
| **System Data** | Breaks down opaque macOS *System Data* into inspectable `Application Support` heavyweights, `Library/Group Containers`, orphaned installers, iOS backups, and local Time Machine APFS snapshots (with copyable prune commands). |
| **Dev & Containers** | Queries container engines over native Unix sockets (**Docker Desktop**, **OrbStack**, **Colima**, **Podman Machine**, **Lima VMs**) with sparse vs. physical disk stats. Detects caches and artifacts for **npm / npx / pnpm / yarn / Bun**, **Xcode** (`DerivedData`, `Archives`, `DeviceSupport`, `CoreSimulator`, SwiftPM, CocoaPods), **Go**, **Rust / Cargo**, **Python** (`uv`, `pip`, `Poetry`), **Gradle**, **Android AVD**, **Homebrew**, plus workspace `node_modules`, `.next`, `.nuxt`, `.parcel-cache`, and `target/` directories. |
| **Local AI & Agents** | Enumerates **Ollama** (including shared GGUF blob detection), **Hugging Face Hub**, **LM Studio** models, and regenerable agent caches — while hard-blocking `~/.claude`, `~/.codex`, and Cursor workspace/global storage. |
| **Duplicates & Apps** | Three integrated modes: **Downloads & Clutter** (stale `.dmg`/`.pkg`/`.iso` installers skipping mounted DMGs, old screenshots, forgotten large downloads with download provenance), **APFS Clone-Aware Duplicates** (zero-deletion `clonefile` deduplication), and **Smart App Uninstaller & Trash Sentinel** (monitors Finder app deletions and surfaces leftovers). |
| **Velocity & Health** | Tracks daily volume snapshots in local SQLite, projects days-until-full, reports NVMe S.M.A.R.T. wear/temperature telemetry, and maintains a full cleanup audit history. |

### Native macOS Ergonomics

- **Menu Bar HUD (`⌘⇧D`)** — Vibrancy popover anchored to the tray icon with live free-space badge and one-click access to the main dashboard.
- **Command Palette (`⌘K`)** — Instant navigation and structured file filtering: `>500mb`, `tier:safe`, `ext:dmg`, `from:github`, `older:30d`, `big old`.
- **GUI `PATH` Discovery** — Resolves Homebrew, `nvm`, `fnm`, `mise`, `asdf`, `pyenv`, `cargo`, `go`, `bun`, `pnpm`, and `conda` even when launched from Finder/`launchd`.
- **Quick Actions** — Reveal in Finder, Quick Look preview, quit blocking app processes, and live unit switching (`GB` / `GiB`).

---

## Safety Model

Every cleanable artifact is classified into one of four explicit risk tiers. **Review** and **Danger** items are never pre-selected.

| Tier | Intent | Examples |
| :--- | :--- | :--- |
| **Safe** | Pure regenerable caches & stale unmounted installers | Xcode `DerivedData`, SwiftPM, CocoaPods, `npm _cacache` / `_npx`, Yarn, Bun, Go build cache, Cargo registry cache, `uv` / `pip` / Poetry, Gradle build caches, Homebrew downloads, stale `.dmg`/`.pkg`/`.iso` |
| **Review** | Rebuildable or multi-GB assets requiring user intent | `node_modules`, `.next`, `.nuxt`, Rust `target/`, `pnpm` store, `GOMODCACHE`, `CoreSimulator` devices, older `DeviceSupport`, local LLM weights, screenshots >30d, large downloads >30d |
| **Danger** | Irreversible or state-bearing data | iOS device backups (`MobileSync/Backup`), Xcode `Archives` (`.xcarchive` / dSYMs), Android AVDs, Messages attachments, raw container VM disks (`Docker.raw`, `orbstack.img`, `.qcow2`) |
| **Protected** | Hard-blocked by the Deny-List | SIP paths (`/System`, `/bin`, `/sbin`, `/usr`, `/Library/Apple`, `/private/var/db`, `/private/var/vm`), home/user roots, `.git`, `.env`, `.ssh`, `.aws`, `.gnupg`, `.kube`, `Keychains`, `~/.claude`, `~/.codex`, Cursor/Claude storage |

**Core Execution Guardrails:**
1. Direct removals go to **macOS Trash** (Finder *Put Back* stays intact).
2. CLI-delegated cleanups (e.g., `pnpm store prune`, `go clean -modcache`, `xcrun simctl delete unavailable`, `brew cleanup -s`, `ollama rm`) show a **pre-flight command preview manifest** before execution.
3. **Process Guard** prevents mutating caches or VM images while the owning process is running.
4. Dataless cloud files (`SF_DATALESS`) are never materialized during scanning or hashing.

---

## Architecture

```mermaid
flowchart TB
    UI["Svelte 5 + TypeScript + Tailwind CSS v4\nWKWebView · Dashboard (index.html) & Menu Bar HUD (hud.html)"]
    HOST["Tauri v2 Rust Host (src-tauri/)\nWindowing · Tray/HUD · Global Shortcut · Notifications · Capabilities Gate"]
    CORE["Go 1.25 Core Sidecar (core/, CGO_ENABLED=1)\ngetattrlistbulk() APFS Scanner · Container UDS Telemetry\nRules Engine · Trash FSEvents Watcher · SQLite Ledger"]
    OS["macOS 14+ Kernel & Local Runtimes\nAPFS · Trash · NVMe S.M.A.R.T. · Docker / OrbStack / Colima / Podman / Lima"]

    UI <-->|"Typed Tauri v2 IPC + Channels"| HOST
    HOST <-->|"Unix Domain Socket (0600)\n+ 256-bit per-session token"| CORE
    CORE <-->|"Darwin Syscalls · Local Sockets · Read-only CLI"| OS
```

| Layer | Directory | Responsibility |
| :--- | :--- | :--- |
| **Frontend** | `src/` | Svelte 5 reactive UI, canvas sunburst/treemap visualizer, virtualized table, staging manifest & command palette modals, HUD popover |
| **Desktop Host** | `src-tauri/` | Tauri v2 lifecycle, capability-gated commands, `window-vibrancy` popover, tray icon, `⌘⇧D` shortcut, sidecar supervision & parent-death pipe |
| **Core Engine** | `core/` | Go 1.25 CGO sidecar for APFS traversal, `SF_DATALESS` guard, `clonefile` dedupe, rule classification, container socket queries, FSEvents watcher, and SQLite persistence |

---

## Install

> Prebuilt `v1.0.0` releases target **Apple Silicon (`arm64`)** on **macOS 14.0+ (Sonoma)**. Intel (`x86_64`) users should [build from source](#development).

### Homebrew (Recommended)

```bash
brew install --cask suryanshp1/tap/diskforge
```

Or download the `.dmg` installer and `.sha256` checksum directly from [GitHub Releases](https://github.com/suryanshp1/DiskForge-app/releases/latest).

### First-Launch Notes (`v1.0.0`)

Because `v1.0.0` is **ad-hoc signed** (not notarized with an Apple Developer ID):

- If Gatekeeper blocks launch, strip the quarantine attribute:
  ```bash
  xattr -cr /Applications/DiskForge.app
  ```
- macOS resets **Full Disk Access** on every upgrade of an ad-hoc signed build. Re-enable it in **System Settings → Privacy & Security → Full Disk Access → DiskForge** after upgrading.

---

## Development

### Prerequisites

| Tool | Version / Requirement |
| :--- | :--- |
| **macOS** | `14.0+` (Sonoma or newer) |
| **Xcode Command Line Tools** | `xcode-select --install` (required for CGO, Darwin syscalls & `sqlite3`) |
| **Go** | `1.25+` |
| **Rust** | Stable via `rustup` |
| **Node.js & pnpm** | Node `20+` (CI uses `22`) and `pnpm` (`10.33.0`) |

### Setup & Run

**1. Install frontend dependencies**

```bash
pnpm install
```

**2. Build the Go Core sidecar**

Tauri bundles the sidecar from `src-tauri/binaries/diskforge-core-<target-triple>`.

```bash
mkdir -p src-tauri/binaries

# Apple Silicon (arm64)
(cd core && CGO_ENABLED=1 GOOS=darwin GOARCH=arm64 \
  go build -ldflags="-s -w" -o ../src-tauri/binaries/diskforge-core-aarch64-apple-darwin ./cmd/diskforge-core)

# Or Intel (x86_64)
(cd core && CGO_ENABLED=1 GOOS=darwin GOARCH=amd64 \
  go build -ldflags="-s -w" -o ../src-tauri/binaries/diskforge-core-x86_64-apple-darwin ./cmd/diskforge-core)
```

**3. Launch in dev mode**

```bash
pnpm tauri dev
```

### Headless CLI Audit

Run the Go core directly without launching the GUI to inspect JSON telemetry:

```bash
# Audit home directory (outputs volume metrics, scan stats, containers & dev toolchains)
(cd core && CGO_ENABLED=1 go run ./cmd/diskforge-core --audit-json --scan-path "$HOME")

# Print sidecar version
(cd core && CGO_ENABLED=1 go run ./cmd/diskforge-core --version)
```

### Testing & Verification

These commands match the repository's macOS CI workflow (`.github/workflows/ci.yml`):

```bash
# 1. Go core unit tests (APFS, DevTools, IPC, Scanner)
(cd core && CGO_ENABLED=1 go test -v ./...)

# 2. Svelte & TypeScript static check
pnpm check

# 3. Frontend production bundle
pnpm build

# 4. Rust host check & tests (requires sidecar binary from step 2)
(cd src-tauri && cargo check --locked && cargo test --locked)
```

---

## Packaging & Releases

[`script/build-dmg.sh`](script/build-dmg.sh) runs checks, compiles the version-stamped sidecar(s), builds the `.app` with `--no-sign`, signs inside-out (ad-hoc by default, or Developer ID with Hardened Runtime), and writes a compressed `UDZO` `.dmg` plus `.sha256` to `release/`.

```bash
# Native architecture build (outputs release/DiskForge_<version>_aarch64.dmg + .sha256)
./script/build-dmg.sh

# Developer ID signed + notarized
./script/build-dmg.sh --sign "Developer ID Application: Name (TEAMID)" --notarize

# Experimental universal build (arm64 + x86_64; not shipped in v1.0.0)
./script/build-dmg.sh --universal
```

Bump `package.json`, `src-tauri/tauri.conf.json`, `src-tauri/Cargo.toml`, and `src-tauri/Cargo.lock` together:

```bash
./script/bump-version.sh 1.0.1
```

<details>
<summary><strong>Build script flags & notarization environment variables</strong></summary>

| Flag / Variable | Purpose |
| :--- | :--- |
| `--universal` | Build universal macOS binaries (`arm64` + `x86_64`) |
| `--skip-tests` | Skip Go unit tests and `svelte-check` before bundling |
| `--sign <identity>` | Sign with Developer ID identity (overrides `APPLE_SIGNING_IDENTITY`) |
| `--notarize` | Notarize and staple the DMG (requires `--sign` or `APPLE_SIGNING_IDENTITY`) |
| `--out-dir <path>` | Output directory for `.dmg` and `.sha256` (default: `release/`) |
| `APPLE_API_KEY_P8_PATH`, `APPLE_API_KEY_ID`, `APPLE_API_ISSUER` | App Store Connect API key notarization (preferred) |
| `APPLE_ID`, `APPLE_TEAM_ID`, `APPLE_APP_PASSWORD` | Legacy Apple ID notarization credentials |

</details>

---

## Project Layout

```text
.
├── core/                      # Go 1.25 CGO core sidecar
│   ├── cmd/diskforge-core/    # Entry point (--socket, --audit-json, --scan-path, --version)
│   └── internal/
│       ├── apfs/              # getattrlistbulk, SF_DATALESS, clonefile, xattr provenance, Trash
│       ├── devtools/          # Containers, toolchains, local AI, system data, clutter
│       ├── ipc/               # Authenticated Unix domain socket server
│       ├── rules/             # 4-tier classifier, Protected Deny-List, Process Guard
│       ├── scanner/           # Recursive APFS tree scanner
│       ├── store/             # Embedded SQLite history & velocity ledger
│       ├── types/             # Shared Go telemetry types
│       └── watcher/           # Finder Trash sentinel for app leftovers
├── src/                       # Svelte 5 + TypeScript + Tailwind v4 UI
│   ├── App.svelte             # Main dashboard shell
│   └── lib/components/        # Spatial Map, System Data, Dev, AI, Duplicates, Velocity, HUD
├── src-tauri/                 # Tauri v2 Rust host, capabilities, Entitlements, icons, macOS glue
├── packaging/homebrew/        # Homebrew cask template (diskforge.rb)
├── script/                    # build-dmg.sh & bump-version.sh
├── .github/workflows/         # macOS CI & tagged release/notarization/tap pipeline
├── index.html                 # Main dashboard entry
└── hud.html                   # Menu bar HUD entry
```

---

## Permissions & Privacy

- **Zero Telemetry & Offline-First**: No file paths, scan results, or usage metrics ever leave your Mac.
- **Local Data Store**: History and daily volume snapshots live locally at `~/Library/Application Support/DiskForge/history.db`.
- **Capability-Gated IPC**: The WebView cannot spawn arbitrary shells or write arbitrary files. Commands pass through typed Tauri handlers (`src-tauri/capabilities/`) to the Go sidecar over a private `0600` Unix domain socket authenticated with a 256-bit per-session token.
- **FDA-Optional Mode**: Scanning protected folders (e.g., `~/Library/Mail` or snapshot metadata) requires **Full Disk Access**. If declined, DiskForge continues operating across accessible home and developer directories.

---

## Contributing & License

- Contributions are welcome — read [CONTRIBUTING.md](CONTRIBUTING.md) and [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md) before opening a pull request.
- Report vulnerabilities privately via GitHub Security Advisories as described in [SECURITY.md](SECURITY.md).
- Released under the [MIT License](LICENSE).
