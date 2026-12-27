ifneq (,$(wildcard ./.env))
    include .env
    export
endif

.DEFAULT_GOAL := check

.PHONY: help all clean build \
	check go.check web.check fmt.check \
	go.vet go.lint go.commentlint.test go.test go.fmt.check \
	web.typecheck web.lint web.test web.test.coverage web.fmt.check \
	fix go.lint.fix go.fmt.fix web.lint.fix web.fmt.fix \
	setup deps go.deps web.deps tools tools.go tools.rumdl tools.check hooks.install doctor \
	api.gen.ts api.gen.go api.lint api.check api.check.go api.check.ts \
	md.lint md.lint.fix \
	go.dev go.build web.dev web.build docs.dev

# tools live in ./bin, so each keeps its own version
# and nothing leaks into go.mod or the global GOPATH
BIN_DIR := $(CURDIR)/bin

golangci_lint_version ?= v2.16.0
lefthook_version ?= v2.3.3
oapi_codegen_version ?= v2.8.2
vacuum_version ?= v0.27.0
rumdl_version ?= 0.4.4

GOLANGCI_LINT ?= $(BIN_DIR)/golangci-lint
LEFTHOOK ?= $(BIN_DIR)/lefthook
OAPI_CODEGEN ?= $(BIN_DIR)/oapi-codegen
VACUUM ?= $(BIN_DIR)/vacuum
RUMDL ?= $(BIN_DIR)/rumdl

CUSTOM_GCL_SOURCES := .custom-gcl.yml tools/commentlint/go.mod tools/commentlint/go.sum $(filter-out %_test.go,$(wildcard tools/commentlint/*.go))
CUSTOM_GCL_HASH := $(shell cat $(CUSTOM_GCL_SOURCES) 2>/dev/null | cksum | cut -d' ' -f1)

# oapi-codegen embeds a deflate-compressed spec; the compressed bytes differ
# between Go toolchains, so build it with the module's Go version for stable
# `make api.check.go` output across local and CI environments.
GO_TOOLCHAIN := go$(shell awk '$$1 == "go" {print $$2; exit}' go.mod)

GO_PKG ?= ./...
GO_RUN ?=
GO_TEST_FLAGS ?= -timeout 60s

# pnpm workspace packages, referenced by name so the directory can move
PNPM ?= pnpm
NPM ?= npm
WEB ?= @koito/web
DOCS ?= @koito/docs
WEB_DIR := apps/web
WEB_BUILD := $(WEB_DIR)/build/client
DOCS_DIST := apps/docs/dist

# ---------------------------------------------------------------------------
### general
# ---------------------------------------------------------------------------
help: ## show this help
	@printf 'Usage: make <target>\n\nChecks are read-only, fixes rewrite sources.\n'
	@awk 'BEGIN {FS = ":.*## "; section = 1} \
		/^### / {printf "\n\033[1m%s\033[0m\n", substr($$0, 5); next} \
		/^[a-zA-Z0-9_.-]+:.*## / {printf "  \033[36m%-22s\033[0m %s\n", $$1, $$2}' \
		$(MAKEFILE_LIST)

all: check build ## check, then build everything

# ---------------------------------------------------------------------------
### setup
# ---------------------------------------------------------------------------
doctor: ## check the local environment before working
	@scripts/doctor.sh

setup: deps tools hooks.install ## go modules, web packages, tools and git hooks
deps: go.deps web.deps ## install go modules and web packages
tools: tools.go tools.rumdl ## install golangci-lint (custom, with commentlint plugin), lefthook, oapi-codegen, vacuum and rumdl into ./bin

go.deps: ## download go modules
	@go mod download

web.deps: ## pnpm install (whole workspace: web + docs)
	$(PNPM) install

# `go install pkg@version` ignores this module, so the tools cannot fight over
# shared dependency versions and the go directive stays untouched
tools.go:
	@mkdir -p $(BIN_DIR)
	@want='$(golangci_lint_version)-$(CUSTOM_GCL_HASH)'; \
	if [ ! -x '$(GOLANGCI_LINT)' ] || [ "$$(cat '$(BIN_DIR)/.golangci-lint.hash' 2>/dev/null)" != "$$want" ]; then \
		tmp=$$(mktemp -d); \
		trap 'rm -rf "$$tmp"' EXIT; \
		GOBIN="$$tmp" go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(golangci_lint_version) && \
		"$$tmp/golangci-lint" custom --version $(golangci_lint_version) --destination '$(BIN_DIR)' && \
		printf '%s' "$$want" > '$(BIN_DIR)/.golangci-lint.hash'; \
	else \
		echo "golangci-lint $(golangci_lint_version) custom build up to date"; \
	fi
	@want='$(lefthook_version)-$(GO_TOOLCHAIN)'; \
	if [ ! -x '$(LEFTHOOK)' ] || [ "$$(cat '$(BIN_DIR)/.lefthook.version' 2>/dev/null)" != "$$want" ]; then \
		GOBIN='$(BIN_DIR)' go install github.com/evilmartians/lefthook/v2@$(lefthook_version) && \
		printf '%s' "$$want" > '$(BIN_DIR)/.lefthook.version'; \
	else \
		echo "lefthook $(lefthook_version) up to date"; \
	fi
	@want='$(oapi_codegen_version)-$(GO_TOOLCHAIN)'; \
	if [ ! -x '$(OAPI_CODEGEN)' ] || [ "$$(cat '$(BIN_DIR)/.oapi-codegen.version' 2>/dev/null)" != "$$want" ]; then \
		GOTOOLCHAIN=$(GO_TOOLCHAIN) GOBIN='$(BIN_DIR)' go install github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@$(oapi_codegen_version) && \
		printf '%s' "$$want" > '$(BIN_DIR)/.oapi-codegen.version'; \
	else \
		echo "oapi-codegen $(oapi_codegen_version) up to date"; \
	fi
	@want='$(vacuum_version)-$(GO_TOOLCHAIN)'; \
	if [ ! -x '$(VACUUM)' ] || [ "$$(cat '$(BIN_DIR)/.vacuum.version' 2>/dev/null)" != "$$want" ]; then \
		GOBIN='$(BIN_DIR)' go install github.com/daveshanley/vacuum@$(vacuum_version) && \
		printf '%s' "$$want" > '$(BIN_DIR)/.vacuum.version'; \
	else \
		echo "vacuum $(vacuum_version) up to date"; \
	fi

tools.rumdl:
	@mkdir -p $(BIN_DIR)
	@$(NPM) install --prefix '$(BIN_DIR)/.rumdl' --no-package-lock --no-save --no-audit --no-fund --silent 'rumdl@$(rumdl_version)'
	@ln -sf .rumdl/node_modules/.bin/rumdl '$(RUMDL)'

tools.check:
	@command -v $(GOLANGCI_LINT) >/dev/null || { \
		echo "golangci-lint not found: run 'make tools'"; exit 1; }
	@$(GOLANGCI_LINT) --version 2>/dev/null | grep -q 'custom-gcl' || { \
		echo "golangci-lint is not the custom build with commentlint plugin: run 'make tools'"; exit 1; }

hooks.install: ## install lefthook git hooks
	@test -x $(LEFTHOOK) || { echo "lefthook not found: run 'make tools'"; exit 1; }
	$(LEFTHOOK) install

# ---------------------------------------------------------------------------
### checks: read-only, mirrors the CI jobs
# ---------------------------------------------------------------------------
check: go.check web.check fmt.check api.check api.lint md.lint ## run every check
go.check: go.vet go.lint go.commentlint.test go.test ## go: vet, lint (incl. comments), plugin tests, tests
web.check: web.typecheck web.lint web.test.coverage ## web: typecheck, lint (incl. JS/TS comments), tests with coverage thresholds
fmt.check: go.fmt.check web.fmt.check ## go + web: formatting only

go.vet: ## go vet
	go vet $(GO_PKG)

go.lint: tools.check ## golangci-lint run
	$(GOLANGCI_LINT) run

go.commentlint.test: ## test commentlint golangci-lint plugin
	cd tools/commentlint && go test $(GO_TEST_FLAGS) ./...

go.test: ## go test (GO_PKG=./pkg, GO_RUN=TestName)
	go test $(GO_TEST_FLAGS) $(if $(strip $(GO_RUN)),-run '$(GO_RUN)') $(GO_PKG)

go.fmt.check: tools.check ## gofmt + goimports check
	$(GOLANGCI_LINT) fmt --diff

web.typecheck: ## react-router typegen + tsc
	$(PNPM) --filter $(WEB) typecheck

web.lint: ## oxlint
	$(PNPM) --filter $(WEB) lint

web.test: ## vitest run (without coverage)
	$(PNPM) --filter $(WEB) test

web.test.coverage: ## vitest run with coverage thresholds (ratchet check)
	$(PNPM) --filter $(WEB) test:coverage

web.fmt.check: ## oxfmt check
	$(PNPM) --filter $(WEB) fmt:check

# ---------------------------------------------------------------------------
### fixes: rewrite sources, run on purpose
# ---------------------------------------------------------------------------
fix: go.lint.fix web.lint.fix md.lint.fix fmt.fix ## apply every available fix
fmt.fix: go.fmt.fix web.fmt.fix ## apply go + web formatting

go.lint.fix: tools.check ## golangci-lint run --fix
	$(GOLANGCI_LINT) run --fix

go.fmt.fix: tools.check ## gofmt + goimports
	$(GOLANGCI_LINT) fmt

web.lint.fix: ## oxlint --fix
	$(PNPM) --filter $(WEB) lint:fix

web.fmt.fix: ## oxfmt
	$(PNPM) --filter $(WEB) fmt

# ---------------------------------------------------------------------------
### api generation
# ---------------------------------------------------------------------------
api.gen.ts: ## generate OpenAPI TypeScript types (writes schema.d.ts)
	$(PNPM) --filter $(WEB) api:gen

api.gen.go: ## generate Go OpenAPI models and embedded spec (writes openapi.gen.go)
	@test -x $(OAPI_CODEGEN) || { echo "oapi-codegen not found: run 'make tools'"; exit 1; }
	$(OAPI_CODEGEN) -config api/oapi-codegen.yaml api/openapi.yaml

api.lint: ## vacuum lint OpenAPI spec (project ruleset in api/vacuum.yaml)
	@test -x $(VACUUM) || { echo "vacuum not found: run 'make tools'"; exit 1; }
	$(VACUUM) lint api/openapi.yaml

api.check: api.check.go api.check.ts ## check generated API files match spec (read-only)
api.check.go: ## check Go OpenAPI generated files for drift (read-only)
	@test -x $(OAPI_CODEGEN) || { echo "oapi-codegen not found: run 'make tools'"; exit 1; }
	@set -eu; \
		tmp=$$(mktemp -d "$${TMPDIR:-/tmp}/koito-api-check.XXXXXX"); \
		trap 'rm -rf "$$tmp"' EXIT; \
		sed 's|^output: .*|output: '"$$tmp"'/openapi.gen.go|' api/oapi-codegen.yaml > "$$tmp/oapi-codegen.yaml"; \
		grep -q "^output: $$tmp/openapi.gen.go$$" "$$tmp/oapi-codegen.yaml"; \
		$(OAPI_CODEGEN) -config "$$tmp/oapi-codegen.yaml" api/openapi.yaml; \
		diff -u internal/api/openapi/openapi.gen.go "$$tmp/openapi.gen.go"

api.check.ts: ## check TypeScript OpenAPI generated types for drift (read-only)
	$(PNPM) --filter $(WEB) exec openapi-typescript ../../api/openapi.yaml -o app/shared/api/generated/schema.d.ts --check

# ---------------------------------------------------------------------------
### markdown
# ---------------------------------------------------------------------------
md.lint: ## rumdl lint Markdown (vendored skills from skills-lock.json excluded)
	RUMDL=$(RUMDL) scripts/md-lint.sh

md.lint.fix: ## rumdl auto-fix Markdown (vendored skills from skills-lock.json excluded)
	RUMDL=$(RUMDL) scripts/md-lint.sh --fix

# ---------------------------------------------------------------------------
### dev
# ---------------------------------------------------------------------------
go.dev: ## run the api
	go run cmd/api/main.go

go.build: ## build the koito binary
	go build -tags netgo,osusergo -ldflags='-s -w' -o koito ./cmd/api/main.go

web.dev: ## run the client dev server
	$(PNPM) --filter $(WEB) dev

web.build: web.deps ## build client assets (gzipped)
	$(PNPM) --filter $(WEB) build
	find $(WEB_BUILD) -type f \( -name "*.js" -o -name "*.css" -o -name "*.html" -o -name "*.svg" \) -exec gzip -k -9 {} \;

docs.dev: ## run the docs dev server
	$(PNPM) --filter $(DOCS) dev

build: go.build web.build ## koito binary + web assets

clean: ## remove build artifacts
	rm -f koito
	rm -rf $(WEB_DIR)/build $(DOCS_DIST)
