# 32 — Module path, `--version`, CI checks

Spec: §7 global flags (`--version`).

## Deliver
- Rename the module from `sapato` to `github.com/lthiagol/sapato`: update `go.mod` and every import. Update the module line in `CLAUDE.md` too. `go install github.com/lthiagol/sapato/cmd/sapato@latest` must then be a valid path.
- `sapato --version` per §7: a package-level `version` variable set with `-X` ldflags. Otherwise use `debug.ReadBuildInfo().Main.Version` when it isn't `(devel)` or empty, else `dev`. Use cobra's `Version` field, with the template set so the output is exactly `sapato <version>\n`. `make build` passes `-X …=$(git describe --tags --always --dirty)`, falling back to `dev` when git fails.
- `.github/workflows/ci.yml`: on push and pull_request to `main`, one ubuntu job: checkout, `actions/setup-go` with `go-version-file: go.mod`, then `test -z "$(gofmt -l .)"`, `go vet ./...` and `go test -count=1 ./...`. No build artifacts and no release jobs.
- README: an Install section with `go install github.com/lthiagol/sapato/cmd/sapato@latest`, or `make build` from a clone. Mention `sapato --version`.
- `TODO.md`: remove item 32. `CHANGELOG.md`: add a `## 32 — …` entry above 31.

## Done when
- `go build ./...` and the gate pass with the new module path, and `grep -rn '"sapato/' --include=*.go .` finds nothing.
- Tests pin the version logic: an ldflags value wins, then a build-info version, then `dev`. Factor it into a small function taking both inputs so it can be tested. `sapato --version` prints `sapato <v>`.
- The CI YAML parses (`python3 -c 'import yaml,sys; yaml.safe_load(open(".github/workflows/ci.yml"))'`, or by eye if PyYAML is absent).
