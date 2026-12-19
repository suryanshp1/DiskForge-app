# Homy-Inspired UX, Provenance & Clutter Triage Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Bring Homy's highest-ROI daily-utility ergonomics—Download Provenance (`Downloaded From`), Everyday Clutter (`.dmg`/`.pkg`/`.iso` installers, stale screenshots, forgotten downloads), native Quick Look (`Space`), keyboard-first table navigation, a `⌘K` natural/chip filter palette, and an actionable Menu Bar HUD—into DiskForge without sacrificing APFS mathematical honesty or zero-background-drag performance.

**Architecture:** Read macOS `com.apple.quarantine` and `com.apple.metadata:kMDItemWhereFroms` extended attributes lazily in Go CGO (`core/internal/apfs/xattr.go`) via `<sys/xattr.h>` + `NSPropertyListSerialization` (zero external Go deps, `XATTR_NOFOLLOW`, `SF_DATALESS`-safe). Expose `get_clutter_candidates` and `get_node_metadata` over the existing private UDS IPC and Tauri Rust host (`src-tauri/src/commands.rs`), plus native `qlmanage -p` Quick Look preview in `src-tauri/src/macos.rs`. Surface provenance, clutter triage, `⌘K` command search, keyboard shortcuts, and HUD clutter summaries in Svelte 5.

**Tech Stack:** Go 1.25 (CGO + Darwin Foundation), Rust (Tauri v2), Svelte 5 + TypeScript + Tailwind CSS v4.

## Global Constraints

- Platform: macOS 14.0+ (Sonoma or newer), `arm64` / `x86_64`.
- Zero external Go module dependencies (`core/go.mod` remains stdlib + Darwin CGO).
- Never materialize `SF_DATALESS` cloud placeholders; never auto-delete files (Trash-first only); never touch `IsHardProtected` paths.
- Keep `internal/scanner` full-disk traversal syscall-only; read xattrs lazily on selected nodes or bounded `~/Downloads` + `~/Desktop` clutter scans.
- Large UI collections must use `$state.raw()` in `src/lib/state.svelte.ts`.

---

### Task 1: Go Core — Download Provenance (`xattr.go`) & Everyday Clutter Scanner (`clutter.go`)

**Files:**
- Create: `core/internal/apfs/xattr.go`
- Create: `core/internal/apfs/xattr_test.go`
- Create: `core/internal/devtools/clutter.go`
- Create: `core/internal/devtools/clutter_test.go`
- Modify: `core/internal/types/types.go`
- Modify: `core/internal/ipc/server.go`
- Modify: `core/internal/ipc/server_test.go`

**Interfaces:**
- Produces in `types`: `DownloadProvenance`, `NodeMetadata`
- Produces in `apfs`: `ReadDownloadProvenance(path string) DownloadProvenance`, `FriendlySourceLabel(host, agent string) string`, `ParseQuarantineAgent(raw string) string`
- Produces in `devtools`: `InspectEverydayClutter(minInstallerAgeDays int) []types.CleanCandidate`, `InspectEverydayClutterInRoots(roots []string, minInstallerAgeDays int, mountedVolumes []string) []types.CleanCandidate`
- Produces in `ipc`: `"get_clutter_candidates"`, `"get_node_metadata"`

- [ ] **Step 1: Write failing tests for provenance parsing and clutter filtering** (`xattr_test.go` and `clutter_test.go`).
- [ ] **Step 2: Run Go tests to confirm failure** (`cd core && CGO_ENABLED=1 go test ./internal/apfs ./internal/devtools`).
- [ ] **Step 3: Implement `types.go` additions, `apfs/xattr.go`, `devtools/clutter.go`, and `ipc/server.go` handlers.**
- [ ] **Step 4: Run Go test suite (`cd core && CGO_ENABLED=1 go test ./...`) and confirm all pass.**

---

### Task 2: Tauri Rust Host — Native Quick Look & IPC Commands

**Files:**
- Modify: `src-tauri/src/macos.rs`
- Modify: `src-tauri/src/commands.rs`
- Modify: `src-tauri/src/lib.rs`

**Interfaces:**
- Produces in `macos`: `pub fn quick_look_preview(path: &str) -> Result<(), String>`
- Produces Tauri commands: `get_clutter_candidates`, `get_node_metadata`, `quick_look_preview`

- [ ] **Step 1: Add `quick_look_preview` to `src-tauri/src/macos.rs` with path validation.**
- [ ] **Step 2: Expose `get_clutter_candidates`, `get_node_metadata`, and `quick_look_preview` in `commands.rs` and `lib.rs`.**
- [ ] **Step 3: Run `(cd src-tauri && cargo check)` and confirm zero errors.**

---

### Task 3: Svelte 5 State, Provenance Inspector & Downloads/Clutter View

**Files:**
- Modify: `src/lib/types.ts`
- Modify: `src/lib/api.ts`
- Modify: `src/lib/state.svelte.ts`
- Modify: `src/lib/components/InspectorDrawer.svelte`
- Modify: `src/lib/components/DuplicatesAppsView.svelte`

- [ ] **Step 1: Extend `types.ts`, `api.ts`, and `state.svelte.ts` with `DownloadProvenance`, `NodeMetadata`, `clutterCandidates`, `selectedNodeMeta`, `loadClutterCandidates()`, and `loadNodeMetadata()`.**
- [ ] **Step 2: Add "Downloaded From" provenance badge + `Quick Look (Space)` button in `InspectorDrawer.svelte`.**
- [ ] **Step 3: Add `"Downloads & Clutter"` sub-tab in `DuplicatesAppsView.svelte` with source-origin filter chips and one-click staging.**
- [ ] **Step 4: Run `pnpm check` and verify 0 TypeScript/Svelte errors.**

---

### Task 4: Keyboard Ergonomics, `⌘K` Command Filter Palette & Actionable Menu Bar HUD

**Files:**
- Modify: `src/lib/components/VirtualFileTable.svelte`
- Create: `src/lib/components/CommandPaletteModal.svelte`
- Modify: `src/lib/components/StorageTruthHeader.svelte`
- Modify: `src/App.svelte`
- Modify: `src/lib/components/MenuBarHud.svelte`

- [ ] **Step 1: Add keyboard navigation (`ArrowUp`/`ArrowDown`, `Space` Quick Look, `⌘Return` Finder, `⌘Backspace` Stage) and `⌘F` filter bar to `VirtualFileTable.svelte`.**
- [ ] **Step 2: Build `CommandPaletteModal.svelte` (`⌘K` / header search trigger) supporting token/natural filters (`>100mb`, `tier:safe`, `ext:dmg`, `from:github`, `older:30d`) across scan tree, dev candidates, clutter, and AI models.**
- [ ] **Step 3: Enhance `MenuBarHud.svelte` with stale installer / clutter summary and quick-stage/open actions.**
- [ ] **Step 4: Run full verification: `(cd core && CGO_ENABLED=1 go test ./...) && pnpm check && pnpm build && (cd src-tauri && cargo check)`.**
