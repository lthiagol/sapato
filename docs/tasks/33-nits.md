# 33 — Open nits

Spec: §9.4 (confirm box wrap).

## Deliver
1. **Confirm box wrap** (`internal/tui/dialogs_view.go`): when a question or detail line is wider than the box (at most terminal − 4), it wraps at word boundaries to at most 2 lines. If the second line is still cut, it ends in `…`. Short lines render exactly as before.
2. **"has local edits"**: today the phrase is written in `internal/ops` (`install.go`, `uninstall.go`, `doctor.go`) and `internal/tui/model.go`. Keep it in one exported constant in `ops` and use that everywhere. Wording stays the same.
3. **Empty-vault message** on the main screen: at narrow widths it is hard-clipped. Truncate it with `…` (the shared truncate helper) instead.
4. `TODO.md`: remove item 33. `CHANGELOG.md`: add an entry. `docs/status.md`: empty its "Open nits" list.

## Done when
- Tests: at 60×20 a confirm whose question is longer than the box shows it on 2 lines and no line exceeds the box. A 3-line-long question ends in `…` on line 2. A short question is unchanged (an existing golden or width test still passes). The empty-vault message at 30 columns ends in `…` and fits.
- `grep -rn "has local edits" internal --include=*.go | grep -v _test` shows only the constant's definition. Gate passes.
