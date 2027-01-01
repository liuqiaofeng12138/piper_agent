# Piper Agent

Piper Agent 只提供网页采集（`web_crawler`）。Go 网关、采集 Worker 和 Runtime 运行在同一进程，Vue 前端通过 SSE 接收进度和结果。

## 文档

- [网关与 API](gateway/README.md)
- [本地与容器配置](deploy/README.md)
- [前端开发](web/README.md)

## 目录结构（Monorepo）

| 路径 | 语言 | 职责 |
|------|------|------|
| [proto/](proto/) | IDL | gRPC / protobuf 契约 |
| [engine/](engine/) | Go | Piper 采集内核（Go 模块名 `piper_go`：模版、分发、ES/S3） |
| [runtime/](runtime/) | Go | Agent Runtime gRPC Server，内嵌调用 `engine` |
| [gateway/internal/crawlerharness/](gateway/internal/crawlerharness/) | Go | Web 采集 Harness（内嵌于 `piper-serve`，直连 Runtime） |
| [gateway/internal/crawlerworker/](gateway/internal/crawlerworker/) | Go | 网页采集 Agent 入口 |
| [gateway/](gateway/) | Go | Web API 网关（SSE 对话、会话，Phase W1+） |
| [web/](web/) | Vue + TS | 对话前端 |
| [shared/](shared/) | 中性 | JSON Schema、示例模版、Prompt 片段 |
| [deploy/](deploy/) | Ops | 本地/容器编排 |
| [scripts/](scripts/) | PowerShell | Go stub 生成、联调启动 |

根目录 [go.work](go.work) 管理 `gateway`、`runtime`、`engine` 三个 Go 模块。

## 快速概念

- **Harness（Go）**：维护采集会话，通过 LLM 和工具把自然语言变成结构化采集请求。
- **Runtime（Go）**：校验模版、调度 Token、管理 Proxy/Chrome Agent、写 ES/S3。

## 一键启动（推荐）

```powershell
powershell -ExecutionPolicy Bypass -File scripts\start-all.ps1
```

脚本编译并启动 `piper-serve`，等待健康检查通过后启动 Vite 并打开浏览器。不需要 Python 虚拟环境或 PostgreSQL。前台运行时按 `Ctrl+C` 停止；加 `-Detach` 可后台运行。

停止：`powershell -ExecutionPolicy Bypass -File scripts\stop-all.ps1`

其余参数见 [scripts/README.md](scripts/README.md)。

## 手动启动

启动网页采集后端：

```powershell
cd gateway
go run ./cmd/piper-serve -f ../deploy/config/local.yaml
```

或：`powershell -File scripts/start-web.ps1`

再开前端：`cd web && npm run dev`

`go run ./cmd/piper-gateway` 也会启动同一个内嵌采集 Worker。

## 本地联调（采集与依赖）

1. 如没有 `local.yaml`，复制 [deploy/config/local.yaml.example](deploy/config/local.yaml.example) 并填写 `llm.api_key`。已有 `local.yaml` 可直接使用，旧 `agents` 和 `gateway.classifier` 配置不会被读取。
2. 采集执行依赖 `engine` 段配置的外部服务（ES/S3 等，见 [Phase B](docs/PHASE_B.md)），由 `piper-serve` **内嵌** Piper Runtime 使用，无需单独启动 `piper-runtime`。

启动后打开 `http://localhost:5173`，输入网页地址和需要提取的字段。
