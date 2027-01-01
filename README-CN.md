# uspdesk [![Go Version](https://img.shields.io/badge/Go-1.26%2B-00ADD8?logo=go&logoColor=white)](https://go.dev/) [![License](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

[English](README.md) | [简体中文](README-CN.md)

## 概览

uspdesk 是一款使用 Go 编写的轻量级桌面 USP Controller（TR-369）调试工具，可启动本地 Web 控制台并自动在默认浏览器中打开，支持设备通过 WebSocket 或 MQTT 5（内置 Broker）连接进行控制。

适用场景：

- 调试 TR-369 Agent，验证 Get、Set、Operate 等标准操作。
- 在协议联调中查看收发双方的每条 USP Record 与解码后的消息内容。

![Web 控制台](demo.png)

https://github.com/user-attachments/assets/47ed375c-b290-4dfe-ad74-e112a1fd04b6


## 功能

- 实现了 TR-369 USP 1.5 版本的 USP Controller。
- 支持通过 WebSocket 连接 USP Agent 进行调试：默认同时开启 `ws://<host>:8080/usp`（要求 `v1.usp` 子协议）与 `wss://<host>:8443/usp`。
- 内置 MQTT v5 Broker，默认同时开启 `mqtt://<host>:1883` 与 `mqtts://<host>:8883`，Agent 主题为 `usp/<endpointID>/endpoint`，Controller 主题为 `usp/controller`。
- 提供内嵌 Web 控制台进行调试，支持 `Get`、`GetSupportedDM`、`GetInstances`、`GetSupportedProtocol`、`Set`、`Add`、`Delete`、`Operate` 操作。
- 内置 4 个 Mock Agent（ws、wss、mqtt、mqtts 各一个），无需真实设备即可发起调试请求。

## 快速开始

运行编译产物：

```bash
# Windows
dist\uspdesk.exe

# Linux
./dist/uspdesk-linux
```

启动后 uspdesk 会启动本地 Web UI 并自动打开浏览器；四种传输默认全部开启，配置启用时同时拉起 4 个内置 Mock Agent（每种传输各一个）。真实 Agent 应连接到：

```text
ws://<controller-host>:8080/usp
wss://<controller-host>:8443/usp
mqtt://<controller-host>:1883
mqtts://<controller-host>:8883
```

WSS/MQTTS 默认使用数据目录下的 `certs/server.crt` 与 `certs/server.key`；首次启动时若文件不存在会自动生成自签名证书，真实设备联调建议替换为受信任证书。

MQTT/MQTTS Agent 订阅 `usp/<endpointID>/endpoint`，并将 USP Record 发布到 `usp/controller`。

默认监听 8080/8443 与 1883/8883，均为非特权端口，普通用户可直接运行，无需 sudo。

在 WSL 中如果没有 `xdg-open` / `wslview`，会自动改用 Windows 的 `explorer.exe` 打开默认浏览器。

支持的启动参数：

| 参数 | 说明 |
|------|------|
| `-data-dir <dir>` | 数据目录（Windows 默认 `%LOCALAPPDATA%\uspdesk`，其他平台为用户配置目录） |
| `-no-browser` | 启动时不自动打开浏览器 |
| `-no-mock` | 关闭内置 Mock Agent |
| `-version` | 打印版本号后退出 |

## 编译

### 环境准备

- Go 1.26 或更高版本
- Node.js 与 npm（用于构建内嵌前端）
- `make`（可选，也可以手动执行命令）

Protobuf 生成代码已提交在 `internal/usp/pb` 中；仅在需要根据 `proto/*.proto` 重新生成时才需要 `protoc`。

### 使用 Make 编译

```bash
make build
```

`make build` 会安装前端依赖、构建前端到 `web/dist`、运行 `go test ./...`，并产出：

- `dist/uspdesk-linux`
- `dist/uspdesk.exe`

其他 Make 目标：

| 目标 | 说明 |
|------|------|
| `make web` | 仅构建内嵌前端 |
| `make test` | 构建前端并运行 Go 测试 |
| `make vet` | 运行 `go vet ./...` |
| `make linux` | 构建 Linux 可执行文件 |
| `make windows` | 交叉编译 Windows 可执行文件 |
| `make smoke` | 构建 Linux 可执行文件并运行端到端冒烟测试 |
| `make run` | 构建前端后从源码运行 |
| `make clean` | 清理构建产物 |

### 手动编译

```bash
# 先构建前端（由于前端会被内嵌，必须先于 go build 生成 web/dist）
cd web
npm ci
npm run build
cd ..

# Linux 可执行文件
go build -trimpath -o dist/uspdesk-linux ./cmd/uspdesk

# Windows 可执行文件（交叉编译）
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -o dist/uspdesk.exe ./cmd/uspdesk
```
