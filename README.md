# Piper Agent

Piper 是一个 Go 网页采集 CLI。`piper chat` 调用大模型规划，所有采集操作通过 MCP 工具完成；外部 MCP 客户端也可以直接启动 `piper mcp`。不需要 Vue、HTTP 网关、Node.js 或 Python。

## 1. 配置并编译

在仓库根目录用 PowerShell 执行。编译需要 Go 1.26+：

```powershell
# 已有 local.yaml 时保留原配置。
if (-not (Test-Path deploy/config/local.yaml)) {
    Copy-Item deploy/config/local.yaml.example deploy/config/local.yaml
}
New-Item -ItemType Directory -Force .run | Out-Null
go build -o .run/piper.exe ./cmd/piper
```

编辑 `deploy/config/local.yaml`：

- 使用 `chat` 时填写 `llm.api_key`。使用 OpenAI 兼容模型服务时，同时按服务商要求设置 `llm.model` 和 `llm.base_url`。不要提交实际密钥。
- 做真实采集时保持 `mock: false`，确认 `engine.ES` 和 `engine.S3` 配置的 Elasticsearch 与 S3 兼容存储（如 MinIO）已启动、地址可达。Piper 不会替你启动这些外部服务。
- HTTP 采集无需打开浏览器。如果要执行 Chrome 模版，再确认 Chrome 可用并启用 `engine.Chrome`。

## 2. 启动终端对话

```powershell
.\.run\piper.exe chat
```

交互终端会打开全屏聊天界面：上方是可滚动的对话和 MCP 进度，底部是输入框和模型状态。第一次可输入「列出内置采集模版」：这会测试模型连接和 MCP 调用，不需要启动采集 Runtime。

- `Enter` 提交；`Alt+Enter` 或 `Ctrl+J` 换行；`↑` / `↓` 在单行输入中浏览历史指令。
- `PgUp` / `PgDn` 或鼠标滚轮浏览对话；`Esc` 停止当前对话。已经提交的采集任务可能仍会运行。
- `/help` 查看快捷键；`/log` 显示本次运行日志路径；`/exit` 或 `/quit` 退出。

若希望使用原来的行式界面，可运行 `.\.run\piper.exe chat --plain`。输入或输出被重定向时也会自动使用行式界面。

也可以直接执行一条指令。`-f` 要写在提示词前面；不指定时使用 `PIPER_CONFIG` 环境变量，或默认的 `deploy/config/local.yaml`：

```powershell
.\.run\piper.exe chat -f deploy/config/local.yaml "列出内置采集模版"
```

## 3. 操作示例：采集真实地震数据

在聊天输入框粘贴这句，按回车：

```text
用 HTTP 采集 https://earthquake.usgs.gov/earthquakes/feed/v1.0/summary/2.5_day.geojson 。参考内置 http_jsonpath 模版，从 features 数组提取地震 ID、地点、震级、发生时间和详情链接。请校验并实际执行采集，等待结束后读取结果，按发生时间降序展示 5 条，时间转换为北京时间。分别报告接口总记录数和实际采集条数；如果只采集了部分记录，不要把结果称为全量最新 5 条。
```

这个 USGS 接口返回过去 24 小时内 2.5 级及以上的真实地震记录，数据会变化。

终端中的 `[MCP]` 是工具调用记录。查看任务是否成功时，重点看这些步骤：

1. `site_probe` 探测接口，随后查找或读取示例模版。
2. `template_author_validate` 校验模版；如果启用了自动保存，新模版校验通过后会保存。关闭自动保存时，可用 `template_author_save` 显式保存。
3. `runner_execute` 返回 `run_id` 和 `token_id`。`runner_wait_for_complete` 返回 `RUN_PHASE_SUCCEEDED` 表示运行成功，但不保证有结果。
4. `runner_get_data` 用 `token_id` 读取实际提取的记录。以返回的记录内容和条数为准，而不是接口的 `metadata.count`。

Piper 会话内可继续追问，例如「把刚才采到的记录按震级排序」。已保存的模版可以用 `list_templates` 查询；读历史结果时请保留 `token_id`。更多工具和调用顺序见 [MCP 工具文档](internal/crawlermcp/README.md)。

## 4. 接入外部 MCP 客户端

把下面的条目加入支持 stdio 的 MCP 客户端配置（路径换成实际绝对路径）：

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

MCP 客户端会自行启动 `piper mcp`。它通过标准输入输出通信，不监听 HTTP 端口，也不需要 Piper 配置模型密钥。工具发现和读取内置示例不会启动采集 Runtime；访问已保存模版或执行采集时才会按需启动。

## 常见问题

- **找不到配置**：首次使用先复制示例文件；也可以用 `-f` 指向已有配置。
- **内置模版能列出，但真实采集失败**：前者不依赖外部存储。检查 `mock` 模式及 ES/S3 的地址和凭据，再看 `runner_wait_for_complete` 的终态和 `runner_get_data` 的输出。
- **接口有几十条，但只采到少量记录**：检查模版是否固定选取了少数数组下标。运行成功不等于覆盖了整个数组。
- **日志提示缺少 `piper-dashboard.json`**：这是 Grafana 仪表板提示；只要 Runtime 已就绪，它不会阻止采集。

## 代码结构

整个项目使用根目录的 `go.mod`，在根目录运行 `go test ./...` 即可测试全部组件。

- `cmd/piper/`：CLI 命令入口和组件装配。
- `internal/terminalui/`：全屏终端界面；`internal/agent/`：大模型对话与工具调用。
- `internal/crawlermcp/`：MCP 工具注册、参数定义和采集模版示例。
- `internal/config/`：本地 YAML 的路径解析和配置加载。
- `internal/runtime/`：进程内运行管理、测试替身和 Protobuf 生成代码。
- `engine/`：HTTP、Chrome、采集调度和数据持久化。旧 `engine/etc/db/` 数据路径不迁移。
- `deploy/config/`：配置示例；`proto/` 和 `scripts/`：协议定义与生成脚本。
