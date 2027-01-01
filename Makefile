VERSION ?= $(shell git describe --tags --dirty 2>/dev/null || echo "0.0.0-dev")
COMMIT ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo "none")
LDFLAGS = -X "github.com/gosusnp/whackamole/internal.Version=$(VERSION)" -X "github.com/gosusnp/whackamole/internal.Commit=$(COMMIT)"

build: ui-build
	go build -ldflags '$(LDFLAGS)' -o whack ./cmd/whack

check: lint test

ci: fmt-check license-check lint test

clean:
	rm -f whack

deps: ui-deps
	go mod download

fix: fmt license-fix

fmt:
	gofmt -w .

fmt-check:
	@if [ -n "$$(gofmt -l .)" ]; then \
		echo "Files need formatting (run 'make fmt'):"; \
		gofmt -l .; \
		exit 1; \
	fi

install: ui-build
	go install -ldflags '$(LDFLAGS)' ./cmd/whack

# Skip dependencies and the gitignored UI build output.
LICENSE_IGNORE = -ignore "frontend/node_modules/**" -ignore "internal/cli/static/**"

license-check:
	go tool addlicense -check -l mit -c "Jimmy Ma" -s=only $(LICENSE_IGNORE) .

license-fix:
	go tool addlicense -l mit -c "Jimmy Ma" -s=only $(LICENSE_IGNORE) .

lint:
	go vet $$(go list ./... | grep -v '/frontend')
	go tool golangci-lint run ./...

pre-commit: fix check

pre-commit-all: pre-commit ui-pre-commit

test:
	go tool gotestsum --format pkgname-and-test-fails -- -cover $$(go list ./... | grep -v '/frontend')

# Dependabot does not update this pin: bump it by hand.
SHELLCHECK = github.com/wasilibs/go-shellcheck/cmd/shellcheck@v0.12.0

# go-shellcheck cannot see files outside the current directory.
# A new script also goes in the paths of .github/workflows/shellcheck.yml.
shellcheck:
	go run $(SHELLCHECK) install.sh whack-dev

# Releases ship all three, and the reachable standard library differs between them.
# Dependabot does not update this pin: bump it by hand.
GOVULNCHECK = golang.org/x/vuln/cmd/govulncheck@v1.11.0

# -exec sets GOOS for the scan only, not for building the scanner.
vulncheck:
	@for os in linux darwin windows; do \
		echo "GOOS=$$os"; \
		go run -exec "env GOOS=$$os CGO_ENABLED=0" $(GOVULNCHECK) $$(go list ./... | grep -v '/frontend') || exit 1; \
	done

ui-build:
	make -C frontend build

ui-deps:
	make -C frontend deps

ui-run:
	make -C frontend run

ui-pre-commit:
	make -C frontend pre-commit

ui-test:
	make -C frontend test
