# engine（Piper 采集内核）

本目录是 `piper` 的采集内核，属于根目录的 `piper_agent` Go 模块。内嵌 [Runtime](../internal/runtime/) 从本地配置的 `engine:` 段加载 ES、S3、SQLite 和 Chrome 设置，通过 [`agentruntime/`](agentruntime/) 完成采集。配置格式见 [local.yaml.example](../deploy/config/local.yaml.example)。

## 目录

| 路径 | 说明 |
|------|------|
| [agentruntime/](agentruntime/) | 对外嵌入 API（Bootstrap / Validate / Run / GetTokenData） |
| [tpl/](tpl/) | 模版解析、HTTP/Chrome 构建与执行 |
| [distributor/](distributor/) | Token 队列与 Agent 调度 |
| [persistence/](persistence/) | ES/S3 写入与查询 |
| [chrome/](chrome/) | Chrome Agent 池 |
| [db/](db/) | meta SQLite、ES 客户端 |
| [internal/bootstrap/](internal/bootstrap/) | 启动编排 |
| [etc/](etc/) | 本地 SQLite 与 `agents_info.json` 的路径说明 |

## 本地验证

```powershell
# 在仓库根目录执行
go test ./engine/...
```

CLI 和 MCP 联调见 [项目 README](../README.md)。
