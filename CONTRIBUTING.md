# Contributing to DiskForge

Thank you for helping improve DiskForge! Because DiskForge interacts directly with macOS filesystems, APFS snapshots, container runtimes, and developer toolchains, safety and accuracy come first.

---

## Development Setup

1. Ensure you are on **macOS 14.0+** with Xcode Command Line Tools, **Go 1.25+**, **Rust** (stable), **Node.js 20+**, and **pnpm**.
2. Install JS dependencies:
   ```bash
   pnpm install
   ```
3. Build the Go sidecar into `src-tauri/binaries/` for your host architecture (see [README.md](README.md#2-build-the-go-core-sidecar)).
4. Start the app in development mode:
   ```bash
   pnpm tauri dev
   ```

---

## Non-Negotiable Safety Guidelines

All changes touching scanning, rules, or cleanup execution must preserve DiskForge's core safety invariants:

1. **Never bypass the Protected Deny-List**: Credentials (`~/.ssh`, `~/.aws`, keychains), `.git` directories, active workspaces, and AI agent transcripts/configs must remain hard-blocked.
2. **Trash-first for filesystem deletes**: Direct file/directory removals must route through macOS Trash APIs rather than `rm -rf` / `os.RemoveAll`, unless explicitly scoped to a runtime's own CLI prune command with a pre-flight preview manifest.
3. **Zero silent risky selections**: Never pre-select `Review` or `Danger` tier items (e.g., Docker named volumes, Xcode `.xcarchive`s, `node_modules`, local LLM weights).
4. **Dataless cloud file protection**: Never materialize evicted iCloud/FileProvider placeholders (`SF_DATALESS`) during traversal or hashing.
5. **Respect Process Guards**: Do not mutate caches, build artifacts, or container disks belonging to running IDEs, package managers, or daemons.

---

## Verification Checklist

Before submitting a pull request, run:

```bash
# 1. Go core tests
(cd core && CGO_ENABLED=1 go test ./...)

# 2. TypeScript & Svelte diagnostics
pnpm check

# 3. Frontend build
pnpm build

# 4. Rust host check
(cd src-tauri && cargo check)
```

---

## Pull Request Process

- Keep PRs focused on a single feature, bugfix, or cleanup rule module.
- Add or update unit tests for new rules, APFS math, IPC contracts, or scanner changes.
- Update documentation if you add new CLI flags, Tauri commands, or configuration requirements.
- Use clear, imperative commit messages and fill out the PR template checklist.
