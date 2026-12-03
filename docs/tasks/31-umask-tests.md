# 31 — Tests that pass under any umask

`go test ./...` fails under umask 002. Git checks the fixtures out as 0775/0664, and `TestCopyTree` (`internal/testfixtures/testfixtures_test.go`) hard-codes 0755/0644.

## Deliver
- `TestCopyTree` checks that the copy keeps the **source's** permission bits (compare with `os.Stat` of the fixture file). It also checks that exec files have an exec bit and non-exec files have none.
- Find any other test that assumes umask 022 and fix it the same way. A test that sets modes itself (writes a file with 0644 and then checks it) is fine; spec §11 export modes (0755/0644 normalised) stay as they are.
- `TODO.md`: remove item 31. `CHANGELOG.md`: add a `## 31 — umask-proof tests` entry with one line.

## Done when
- `go test -count=1 ./...` passes under `umask 002` and under `umask 022` (run both: `(umask 002; go test -count=1 ./...)`). Gate passes.
