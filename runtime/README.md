# runtime（Go）

**Piper Agent Runtime**：稳定、长运行的执行环境，负责模版校验、Token 调度、代理与采集 Agent 池、结果持久化。

## 子目录

| 路径 | 模块 |
|------|------|
| [pkg/embed/](pkg/embed/) | 供 `piper` 进程内启动，不监听 gRPC 端口 |
| [internal/piper/](internal/piper/) | 模版校验、Run 生命周期和执行事件 |
| [internal/mock/](internal/mock/) | 不接入外部存储的运行测试替身 |
| [internal/executor/](internal/executor/) | 调用 `piper_go`：`tpl.*`、`distributor.Engine`、meta Store |
| [internal/config/](internal/config/) | 解析 `deploy/config/local.yaml`（含 `engine:` 段） |
| [pkg/pb/](pkg/pb/) | `protoc` 生成的 Go stub（勿手改） |

## 依赖

- 模块路径建议：`piper_agent/runtime`（go.mod 在本目录）
- 通过 `go.mod` 的 `replace piper_go => ../engine` 引用同仓库采集内核
