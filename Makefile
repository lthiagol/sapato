BIN  := bin/sapato
MOCK := $(CURDIR)/.work/mock
# Printed by `sapato --version`; falls back to dev outside git.
VERSION := $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -X github.com/lthiagol/sapato/internal/cli.version=$(VERSION)

# Extra CLI args for `make run`, e.g. make run ARGS="status --json"
ARGS ?=

.PHONY: build run test check mock mock-reset clean

build:
	go build -ldflags '$(LDFLAGS)' -o $(BIN) ./cmd/sapato

test:
	go test -count=1 ./...

# The gate: run before finishing a task. CI runs the same target.
check:
	@out=$$(gofmt -l .); if [ -n "$$out" ]; then echo "gofmt needed:"; echo "$$out"; exit 1; fi
	go vet ./...
	go test -count=1 ./...

# Disposable copy of testdata: a vault, every agent's dir and a fake HOME,
# so a run never touches testdata/ or the real agent dirs.
mock: $(MOCK)/config.toml

$(MOCK)/config.toml:
	mkdir -p $(MOCK)/home $(MOCK)/targets/pi $(MOCK)/targets/opencode
	cp -a testdata/skill-db $(MOCK)/skill-db
	cp -a testdata/targets/. $(MOCK)/targets/
	printf '%s\n' \
		'vault = "$(MOCK)/skill-db"' \
		'[agents]' \
		'claude   = "$(MOCK)/targets/claude"' \
		'cursor   = "$(MOCK)/targets/cursor"' \
		'pi       = "$(MOCK)/targets/pi"' \
		'opencode = "$(MOCK)/targets/opencode"' \
		'agents   = "$(MOCK)/targets/agents"' \
		> $@

mock-reset:
	rm -rf $(MOCK)
	$(MAKE) mock

run: build mock
	HOME=$(MOCK)/home ./$(BIN) --config $(MOCK)/config.toml $(ARGS)

clean:
	rm -rf bin $(MOCK)
