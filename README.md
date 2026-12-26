# uspdesk [![Go Version](https://img.shields.io/badge/Go-1.26%2B-00ADD8?logo=go&logoColor=white)](https://go.dev/) [![License](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

[English](README.md) | [简体中文](README-CN.md)

## Overview

uspdesk is a lightweight desktop USP Controller (TR-369) debugging tool written in Go. It starts a local Web console and opens it automatically in the default browser, and controls devices connected over WebSocket or MQTT 5 (built-in broker).

Use cases:

- Debugging TR-369 Agents and verifying standard operations such as Get, Set and Operate.
- Viewing every inbound and outbound USP Record and decoded message during protocol integration.

![Web console](image.png)

## Features

- Implements a TR-369 USP 1.5 Controller.
- Connects to USP Agents over WebSocket at `ws://<host>:8090/usp` with the `v1.usp` subprotocol.
- Runs an embedded MQTT v5 broker at `mqtt://<host>:1883` for USP Agents, using `usp/<endpointID>/endpoint` as the Agent topic and `usp/controller` as the Controller topic.
- Provides an embedded Web console for device debugging, supporting `Get`, `GetSupportedDM`, `GetInstances`, `GetSupportedProtocol`, `Set`, `Add`, `Delete` and `Operate`.
- Includes a built-in Mock Agent for trying requests without real hardware.

## Quick Start

Run the built binary:

```bash
# Windows
dist\uspdesk.exe

# Linux
./dist/uspdesk-linux
```

On startup uspdesk starts the local web UI, opens it in the browser, and launches the built-in Mock Agent when enabled. Real Agents should connect to:

```text
ws://<controller-host>:8090/usp
mqtt://<controller-host>:1883
```

MQTT agents subscribe to `usp/<endpointID>/endpoint` and publish USP Records to `usp/controller`.

Supported flags:

| Flag | Description |
|------|-------------|
| `-data-dir <dir>` | Data directory (default: `%LOCALAPPDATA%\uspdesk` on Windows, user config directory on other platforms) |
| `-no-browser` | Do not open the browser automatically |
| `-no-mock` | Disable the built-in Mock Agent |
| `-version` | Print the version and exit |

## Build

### Prerequisites

- Go 1.26 or newer
- Node.js and npm (for building the embedded frontend)
- `make` (optional; commands can also be run manually)

Protobuf bindings are already generated and committed under `internal/usp/pb`. `protoc` is only needed when regenerating them from `proto/*.proto`.

### Build with Make

```bash
make build
```

`make build` installs frontend dependencies, builds the frontend into `web/dist`, runs `go test ./...`, and produces:

- `dist/uspdesk-linux`
- `dist/uspdesk.exe`

Other Make targets:

| Target | Description |
|--------|-------------|
| `make web` | Build the embedded frontend only |
| `make test` | Build the frontend and run Go tests |
| `make vet` | Run `go vet ./...` |
| `make linux` | Build the Linux binary |
| `make windows` | Cross-compile the Windows binary |
| `make smoke` | Build the Linux binary and run the end-to-end smoke test |
| `make run` | Build the frontend and run from source |
| `make clean` | Remove build outputs |

### Manual build

```bash
# Build the frontend (must exist before go build because it is embedded)
cd web
npm ci
npm run build
cd ..

# Linux binary
go build -trimpath -o dist/uspdesk-linux ./cmd/uspdesk

# Windows binary (cross-compile)
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -o dist/uspdesk.exe ./cmd/uspdesk
```
