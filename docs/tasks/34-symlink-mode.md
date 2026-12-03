# 34 — Symlink install mode

Spec: §1, §2 (`install` key), §2.1 (default text), §4 (hashing a symlinked root), §5 (`mode` in lock), §6, §7 (`config` output), **§8.1 (all of it)**, §9.3 (details line 2). Read those sections first; they are the contract.

Decisions made by the user: mode is a global `install` key with a per-agent override. Changing it means `sync` (and the TUI `A`) converts existing installs. `doctor` warns on mismatches.

## Deliver
- `config`: top-level `install`, per-agent inline `install`, validation, `Agent.Install` resolved. The default text (§2.1) gets the `install` block. It must still load to exactly the defaults, and the existing default-text test is updated. `sapato config` prints the mode.
- `target`: `LockEntry.Mode` (`json:"mode,omitempty"`, empty = copy). `Scan` includes symlinks that resolve to directories.
- `hashdir`: hashing a root that is a symlink to a directory hashes the resolved dir.
- `ops`: install, uninstall, update, diff, adopt, sync, status and doctor per §8.1. **Data safety is the core of this task**:
  - Uninstall and re-install of a link must never delete or change the vault folder.
  - Replacing a link with a copy (or the reverse) must never follow the link when removing.
  - Add tests for exactly these: after uninstalling or converting a symlinked install, the vault skill's hash is unchanged.
- `status --json` includes `mode` for managed pairs.
- TUI: details line 2 shows ` → <link value>` for symlinked installs. `A` follows the install rules, so it converts mismatches. Nothing else in the TUI changes.
- README: document `install` and what symlink mode means (edits in the agent folder edit the vault).
- `TODO.md`: remove item 34. `CHANGELOG.md`: add an entry. `docs/status.md`: drop "Not started: symlink" and describe the feature under Done.

## Done when
Table-driven tests cover every case in §8.1:
- install as a link, and the status of a link: synced, missing, dangling (orphaned), pointing elsewhere (modified), replaced by a folder (modified)
- a copy entry that finds a link
- uninstall keeps the vault
- update skips links
- diff message
- adopt refusing a link
- conversion both ways through install and sync, with a modified copy skipped unless `--force`
- the doctor mismatch warning
- config parsing, including bad values

Fixtures are not edited. Tests build their links in `t.TempDir()` copies. Gate passes.
