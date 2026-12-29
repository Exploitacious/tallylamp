SHELL := /bin/bash
.DEFAULT_GOAL := help
export CGO_ENABLED ?= 0

VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
IMAGE ?= ghcr.io/exploitacious/tallylamp

# Targets work before every part of the tree exists: the server and the web app
# are built when they are there.
HAS_SERVER := $(wildcard cmd/tallylamp/*.go)
HAS_WEB := $(wildcard web/package.json)
# npm writes this file on every install, so it dates the dependencies.
WEB_DEPS := $(if $(HAS_WEB),web/node_modules/.package-lock.json)
E2E_DEPS := web/e2e/node_modules/.package-lock.json

# True when web/package.json has the script.
web-script = node -e 'process.exit(require("./web/package.json").scripts?.["$(1)"] ? 0 : 1)'

.PHONY: help
help: ## list the targets
	@grep -hE '^[a-z0-9-]+:.*## ' $(MAKEFILE_LIST) | awk -F':.*## ' '{printf "  %-12s %s\n", $$1, $$2}'

web/node_modules/.package-lock.json: web/package.json $(wildcard web/package-lock.json)
	cd web && npm ci --no-audit --no-fund
	@touch $@

web/e2e/node_modules/.package-lock.json: web/e2e/package.json web/e2e/package-lock.json
	cd web/e2e && npm ci --no-audit --no-fund
	@touch $@

.PHONY: types
types: ## regenerate the TypeScript and Kotlin types from the Go contract
	scripts/types.sh

.PHONY: types-check
types-check: ## fail when the generated types are not what the Go contract says
	scripts/types.sh --check

.PHONY: fmt-check
fmt-check:
	@set -o pipefail; \
	out="$$(git ls-files --cached --others --exclude-standard '*.go' | xargs -r gofmt -l)" || exit 1; \
	if [ -n "$$out" ]; then echo "gofmt needed:"; echo "$$out"; exit 1; fi

.PHONY: check
check: quick ## the gate: format, vet, tests, web types and tests, size budgets
	go test -timeout 20m ./...

.PHONY: quick
quick: fmt-check types-check $(WEB_DEPS) $(E2E_DEPS) ## everything in check but the Go tests
	go vet ./...
	cd web/e2e && npm run check
ifdef HAS_WEB
	@if $(call web-script,check); then npm --prefix web run check; \
	else echo "web has no check script yet"; fi
endif

.PHONY: test
test: $(WEB_DEPS) ## Go tests and web unit tests
	go test -timeout 20m ./...
ifdef HAS_WEB
	@if $(call web-script,test); then npm --prefix web test; fi
endif

.PHONY: bench
bench: ## Go benchmarks; the ones with a budget fail when they miss it
	go test -run '^$$' -bench . -benchmem ./...

.PHONY: size
size: $(WEB_DEPS) ## build the web app and hold it to the size budgets
ifdef HAS_WEB
	@if $(call web-script,size); then npm --prefix web run build && npm --prefix web run size; \
	else echo "web has no size script yet"; fi
	@touch web/dist/.keep 2>/dev/null || true
else
	@echo "no web app yet"
endif

.PHONY: web
web: $(WEB_DEPS)
ifdef HAS_WEB
	npm --prefix web run build
	@touch web/dist/.keep
endif

.PHONY: build
build: web ## build the server (with the web app inside) and fakepanel into bin/
	go build -trimpath -o bin/fakepanel ./cmd/fakepanel
ifdef HAS_SERVER
	go build -trimpath -ldflags "-s -w -X main.version=$(VERSION)" -o bin/tallylamp ./cmd/tallylamp
else
	@echo "cmd/tallylamp is not in this tree yet; built fakepanel only"
endif

.PHONY: image
image: ## build the container image
	docker build --build-arg VERSION=$(VERSION) -t $(IMAGE):$(VERSION) .

.PHONY: dev
dev: $(WEB_DEPS) ## fakepanel :9900, server :9292 and web dev server :5173
	scripts/dev.sh

.PHONY: e2e
e2e: $(E2E_DEPS) ## play real video in Chrome against fakepanel
	cd web/e2e && npx playwright test

.PHONY: screenshots
screenshots: build ## remake the README pictures from the demo, in Chrome
	bin/fakepanel -make-media # the films, which takes minutes the first time
	npm --prefix web run screenshots

.PHONY: notices
notices: $(WEB_DEPS) ## regenerate THIRD_PARTY_NOTICES.md from the dependency trees
	node scripts/notices.mjs

.PHONY: origins
origins: ## ask Wikidata again for the languages of films and shows and the lengths of films (about 45 minutes)
	go run ./cmd/origins
	go run ./cmd/origins -lengths

.PHONY: ear
ear: ## listen and look with the real recognizers in a built image (needs Docker): make ear IMAGE_TAG=tallylamp:ear
	scripts/ear-e2e.sh $(IMAGE_TAG)

.PHONY: lab
lab: ## run a real Dispatcharr against fakepanel and check it (needs Docker)
	python3 -I deploy/dispatcharr-lab/lab.py check
