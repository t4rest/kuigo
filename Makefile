export PATH := $(shell go env GOPATH)/bin:$(PATH)
WAILS ?= wails3
WAILS_VERSION := v3.1.0
WAILS_VITE_PORT ?= 9255

.PHONY: plugin setup dev build package installers dmg pkg run demo test test-go test-frontend bindings

setup:
	@if [ "$$($(WAILS) version 2>&1)" != "$(WAILS_VERSION)" ]; then \
		go install github.com/wailsapp/wails/v3/cmd/wails3@$(WAILS_VERSION); \
	fi
	npm ci --prefix frontend

dev:
	$(WAILS) dev -config ./build/config.yml -port $(WAILS_VITE_PORT)

build:
	$(WAILS) build

plugin:
	go build -buildvcs=false -trimpath -o bin/kubectl-kuigo ./cmd/kubectl-kuigo

package: plugin
	$(WAILS) package

installers: dmg pkg

dmg pkg: package
	WAILS="$(WAILS)" /bin/bash build/darwin/installer.sh $@

run: package
	open bin/kuigo.app

test: test-go test-frontend

test-go:
	go test ./...

test-frontend:
	npm test --prefix frontend

bindings:
	$(WAILS) generate bindings -f '' -clean=true -ts -i

# Keep demo preferences and credentials isolated from the normal app.
demo: package
	@set -e; dir=$$(mktemp -d); \
	PATH="$(CURDIR)/internal/infrastructure/kubectl/testdata:/usr/bin:/bin" \
	KUIGO_DEMO=1 KUBECONFIG="$$dir/config" KUIGO_DATA_DIR="$$dir" KUIGO_DB_PATH="$$dir/demo.db" \
	KUIGO_LOG_DIR="$$dir" bin/kuigo.app/Contents/MacOS/kuigo
