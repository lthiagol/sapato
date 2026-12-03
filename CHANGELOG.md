# Changelog

What shipped, newest first. One entry per task. When an item ships, remove it from `TODO.md` in the same commit.

## 33 — Open nits

- Confirm boxes wrap a long question or detail line to two lines, the second ending in `…` when it is still cut.
- The "has local edits" phrase is one constant, `ops.LocalEdits`.
- The empty-vault message ends in `…` when the terminal is too narrow for it.

## 32 — Module path, version, CI

- Module is `github.com/lthiagol/sapato`, so `go install github.com/lthiagol/sapato/cmd/sapato@latest` works.
- `sapato --version` prints `sapato <version>`: the `make build` ldflags value (from `git describe`), else the module version, else `dev`.
- GitHub Actions CI on push and pull request to `main`: gofmt, `go vet` and `go test`. No build or release jobs.
- README has an Install section.

## 31 — umask-proof tests

- `TestCopyTree` compares copied modes with the fixture's own, and `TestAdoptLockFailureKeepsLocks` no longer depends on the checkout umask, so `go test` passes under umask 002 and 022.

## Before the changelog (tasks 01–30)

- Vault with content hashing and per-agent `.sapato-lock.json`.
- CLI: `install`, `uninstall`, `update`, `diff`, `adopt`, `import`, `new`, `export`, `remove`, `sync`, `doctor`, `compat`, `guide`, `config default` / `config init`, and `init`.
- Imports take a folder, a `SKILL.md` file or URL, a git URL or a tarball. They support `--subdir`, `--all` and `--fix`.
- Config treats agents as data (`name = path` or `{ path, reads }`). Per-skill compatibility lives in the vault's `sapato.toml`.
- Bubble Tea TUI:
  - Main grid and skill screen (agent sidebar, details, FILES tree).
  - ADD, IMPORT, NEW, ADOPT, EXPORT and THEME screens.
  - Modal confirms, toast notifications and an `L` log.
  - 8 themes and 3 icon sets.
  - First-launch config and vault prompts.
