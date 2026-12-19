## Summary

<!-- Describe what this PR changes and why. -->

## Related Issue

<!-- Fixes #<issue-number> -->

## Safety & Architecture Checklist

- [ ] Respects the Protected Deny-List (`~/.ssh`, `~/.aws`, keychains, `.git`, AI transcripts)
- [ ] Direct filesystem deletions route through macOS Trash APIs (Trash-first)
- [ ] Risky items (`Review` / `Danger`) are never pre-selected by default
- [ ] Respects Process Guard and `SF_DATALESS` cloud file protection

## Verification

- [ ] `(cd core && CGO_ENABLED=1 go test ./...)` passes
- [ ] `pnpm check` passes
- [ ] `pnpm build` succeeds
- [ ] `(cd src-tauri && cargo check)` passes
