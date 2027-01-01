# runtime（Go）

**Piper Agent Runtime**：稳定、长运行的执行环境，负责模版校验、Token 调度、代理与采集 Agent 池、结果持久化。

- `embed.go`：在 `piper` 进程内启动 Runtime，不监听 gRPC 端口。
- `runtime.go`：模版校验、Run 生命周期与执行事件。
- [`client/`](client/)：给 MCP 工具使用的进程内调用接口。
- [`executor/`](executor/)：调用 [`engine/`](../../engine/) 的模版、调度及存储能力。
- [`mock/`](mock/)：不接入外部存储的运行测试替身。
- [`pb/`](pb/)：由 [`scripts/gen_proto.ps1`](../../scripts/gen_proto.ps1) 生成的 Go 代码。

配置加载位于 [`internal/config/`](../config/)。所有包均属于根目录的 `piper_agent` Go 模块。
