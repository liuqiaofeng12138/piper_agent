# Piper Agent

Piper 是一个 Go 网页采集 CLI。`piper chat` 调用大模型规划，所有采集操作通过 MCP 工具完成；外部 MCP 客户端也可以直接启动 `piper mcp`。不需要 Vue、HTTP 网关、Node.js 或 Python。

## 开始使用

在仓库根目录执行（Go 1.26+）：

```powershell
# 已有 local.yaml 时保留原配置。
if (-not (Test-Path deploy/config/local.yaml)) {
    Copy-Item deploy/config/local.yaml.example deploy/config/local.yaml
}
New-Item -ItemType Directory -Force .run | Out-Null
go build -o .run/piper.exe ./agent/cmd/piper
.\.run\piper.exe chat
.\.run\piper.exe chat "列出内置采集模版"
```

`chat` 需要在 `deploy/config/local.yaml` 填写 `llm.api_key`；也可设 `llm.model` 和 `llm.base_url`。交互模式输入 `/exit` 退出。可用 `-f` 或 `PIPER_CONFIG` 指定其他配置路径。

## 接入 MCP 客户端

把下面的条目加入客户端的 MCP 配置（路径换成实际绝对路径）：

```json
{
  "mcpServers": {
    "piper-crawler": {
      "command": "E:/path/to/piper_agent/.run/piper.exe",
      "args": ["mcp", "-f", "E:/path/to/piper_agent/deploy/config/local.yaml"]
    }
  }
}
```

MCP 服务走 stdio，不监听端口，且不需要 Piper 配置模型密钥。发现工具、读取内置示例不启动采集 Runtime；访问已保存模版或执行采集时会按需启动。实际采集仍使用配置好的 ES/S3，Chrome 任务使用 `engine.Chrome` 配置。

工具分为站点探测、模版检索与校验/保存、代理选择、执行/等待/取消和结果获取。实现及调用顺序见 [Agent 文档](agent/README.md)。
