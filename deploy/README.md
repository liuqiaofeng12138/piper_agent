# 本地配置

已有 `config/local.yaml` 可直接使用。首次使用时，从 `config/local.yaml.example` 复制一份；`llm` 只供 `piper chat` 使用，`engine` 和 `harness` 供采集工具使用。不要提交含密钥的本地配置。

`piper mcp -f <绝对配置路径>` 由 MCP 客户端按需拉起，不需要部署 HTTP 服务。实际采集仍依赖配置中的 ES/S3，Chrome 采集需要可用的 Chrome 和浏览器配置。`mock: true` 可用于验证模版校验与运行流程，不产生真实采集结果。
