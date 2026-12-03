# TODO

What is left to do. When an item ships, delete it here and add a line to `CHANGELOG.md` in the same commit. Keep this file short: only work we mean to do.

- [ ] **31 — umask-proof tests.** `TestCopyTree` expects fixture modes 0755/0644 and fails when git checks out under umask 002. See `docs/tasks/31-umask-tests.md`.
- [ ] **32 — Module path, version, CI.** Module `github.com/lthiagol/sapato`, `sapato --version`, a GitHub Actions check job (no build or release), install steps in the README. See `docs/tasks/32-module-version-ci.md`.
- [ ] **33 — Open nits.** The confirm box wraps long questions, "has local edits" lives in one place, and the empty-vault message ends in `…` when clipped. See `docs/tasks/33-nits.md`.
- [ ] **34 — Symlink install mode.** A global and per-agent `install = "copy" | "symlink"`. `sync` converts. See `docs/tasks/34-symlink-mode.md`.
