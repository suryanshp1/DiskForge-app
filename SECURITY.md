# Security Policy

## Supported Versions

Security updates are applied to the latest release line on the default branch.

| Version | Supported |
| --- | --- |
| `1.0.x` / `main` | Yes |

---

## Security Architecture Overview

DiskForge is designed as an **offline-first, local-only** macOS utility:

- **Privilege & Capability Isolation**: The Svelte/WKWebView frontend has no arbitrary shell or raw filesystem write permissions; mutations pass through typed Tauri v2 commands defined in `src-tauri/capabilities/`.
- **Authenticated Local IPC**: Communication between the Tauri Rust host and the `diskforge-core` Go sidecar uses a private per-user Unix domain socket (`0600` permissions) authenticated with a 256-bit per-session token.
- **Data Safety Guardrails**: Deletions default to macOS Trash, sensitive directories (SSH/AWS keys, keychains, `.git`, AI session transcripts) sit on a hard-blocked Protected Deny-List, and live IDEs/containers are protected by Process Guard.
- **Zero Telemetry**: DiskForge does not transmit file paths, scan telemetry, or analytics externally.

---

## Reporting a Vulnerability

**Please do not report security vulnerabilities through public GitHub issues.**

If you discover a security issue (such as a deny-list bypass, unsafe path traversal/symlink handling, IPC token exposure, or command injection in a cleanup manifest):

1. Open a private **Security Advisory** in the repository's **Security** tab on GitHub (GitHub Security Advisories only — no public email alias is monitored).
2. Include steps to reproduce, affected macOS version and architecture, and potential impact.

Maintainers will acknowledge reports promptly and coordinate a fix before public disclosure.
