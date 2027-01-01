# CLI 与网页采集 MCP

- `cmd/piper/` 提供 `chat` 和 `mcp`。`chat` 通过进程内 MCP 连接发现并调用工具；`mcp` 通过 stdio 提供同一套工具。
- `internal/crawlerharness/` 实现模型循环、工具注册、参数校验及工具处理。提示词和模版示例编译进二进制。
- `internal/crawlerrt/` 调用内嵌 `runtime`，由原有 `engine` 执行 HTTP 或 Chrome 采集。MCP 客户端不会直接调用采集内核。

## 工具调用顺序

1. 新目标：`site_probe` 查看响应；用 `search_similar_templates` / `load_shared_example_template` 读取内置示例，或用 `list_templates` / `get_template` 查找已保存模版。
2. `param_filler_suggest` 可提取 URL 参数。`template_author_validate` 校验模版；如果禁用了自动保存，用 `template_author_save` 显式校验并保存。
3. 如需代理，使用 `list_proxies` / `select_proxy`。调用 `runner_execute` 得到 `run_id` 和 `token_id`。
4. `runner_wait_for_complete` 等待结束，`runner_get_data` 读取结果。`runner_cancel` 按运行 ID 请求取消；已提交给采集引擎的任务可能仍会执行完。

最后选中的代理、模版和运行 ID 按 MCP 进程会话维护。重新连接后可以显式传入持久化的模版或结果 ID；运行状态和已验证 ID 不跨进程保留。
