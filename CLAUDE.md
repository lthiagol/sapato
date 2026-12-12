# Sapato

Go CLI + Bubble Tea TUI for a skill vault. Contract: `docs/spec.md` (exact texts there are test-checked). Process: `docs/status.md`. Resume: `TODO.md`, task file in `docs/tasks/`.

- Gate: `make check`. It also enforces layering, no `$HOME` below cli/tui, `%w` wrapping, no TODOs, tested exports, spec/themes drift.
- Run the binary only via `make run` (fake HOME); never point sapato at real agent dirs or `~/.config/sapato`.
- Tests: table-driven, on `internal/testfixtures` fixtures; `CopyTree` before mutating.
- Do only the current task. Shipping a task: drop its `TODO.md` item, add a `CHANGELOG.md` entry.
- Keep `internal/cli` to parse → ops → print. Add context when wrapping errors. Comment only non-obvious intent.
