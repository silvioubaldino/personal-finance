export GO111MODULE ?= on
PACKAGES = $(shell go list ./...)
PACKAGES_PATH = $(shell go list -f '{{ .Dir }}' ./...)

.PHONY: all
all: check_tools ensure-deps gofumpt imports linter test

.PHONY: check_tools
check_tools:
	@type "golangci-lint" > /dev/null 2>&1 || echo 'Please install golangci-lint: https://golangci-lint.run/usage/install/#local-installation'
	@type "goimports" > /dev/null 2>&1 || echo 'Please install goimports: go get golang.org/x/tools/cmd/goimports'
	@type "gofumpt" > /dev/null 2>&1 || echo 'Please install gofumpt: go install mvdan.cc/gofumpt@latest'

.PHONY: ensure-deps
ensure-deps:
	@echo "=> Syncing dependencies with go mod tidy"
	@go mod tidy

.PHONY: gofumpt
gofumpt:
	@echo "=> Executing gofumpt"
	@gofumpt -l -w .

.PHONY: imports
imports:
	@echo "=> Executing goimports"
	@goimports -w $(PACKAGES_PATH)

# Runs golangci-lint with arguments if provided.
.PHONY: linter
linter:
	@echo "=> Executing golangci-lint$(if $(FLAGS), with flags: $(FLAGS))"
	@golangci-lint run ./... $(FLAGS)

.PHONY: vulncheck
vulncheck:
	@echo "=> Executing govulncheck"
	@govulncheck ./...

.PHONY: test
test:
	@echo "=> Running tests"
	@go test ./... -covermode=atomic -coverpkg=./... -count=1 -race

.PHONY: test-acceptance
test-acceptance:
	@echo "=> Running acceptance tests"
	@go test -tags acceptance -count=1 ./test/acceptance/...

.PHONY: test-acceptance-wip
test-acceptance-wip:
	@echo "=> Running @wip acceptance scenarios"
	@GODOG_TAGS='@wip' go test -tags acceptance -count=1 -v ./test/acceptance/...

.PHONY: test-acceptance-known-bugs
test-acceptance-known-bugs:
	@echo "=> Running @known-bug acceptance scenarios"
	@GODOG_TAGS='@known-bug' go test -tags acceptance -count=1 ./test/acceptance/...
