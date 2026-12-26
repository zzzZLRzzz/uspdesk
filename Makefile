# uspdesk developer tasks (run from the repository root).

VERSION ?= 0.1.0
LDFLAGS := -s -w -X main.version=$(VERSION)

WEB_SRC := web/index.html web/package.json web/package-lock.json web/tsconfig.json web/vite.config.ts $(shell find web/src -type f 2>/dev/null)

.PHONY: all web test vet build linux windows smoke run clean

all: build

web:
	cd web && npm run build

web/node_modules/.package-lock.json: web/package-lock.json web/package.json
	cd web && npm ci --no-audit --no-fund

web/dist/index.html: web/node_modules/.package-lock.json $(WEB_SRC)
	cd web && npm run build
	touch web/dist/index.html

test: web/dist/index.html
	go test ./...

vet:
	go vet ./...

linux: web/dist/index.html
	mkdir -p dist
	go build -trimpath -ldflags "$(LDFLAGS)" -o dist/uspdesk-linux ./cmd/uspdesk

windows: web/dist/index.html
	mkdir -p dist
	GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o dist/uspdesk.exe ./cmd/uspdesk

build: test linux windows

smoke: linux
	USPDESK_BIN="$(CURDIR)/dist/uspdesk-linux" go test -tags smoke ./internal/app -run TestSmoke -v -count=1

run: web/dist/index.html
	go run ./cmd/uspdesk

clean:
	rm -rf dist web/dist web/tsconfig.tsbuildinfo
