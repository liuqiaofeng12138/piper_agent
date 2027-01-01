# Piper Gateway

HTTP API 网关负责 SQLite 会话持久化和 SSE。所有对话都交给进程内的 Go 网页采集 Worker（`web_crawler`），再调用同进程的 Piper Runtime。

## 启动

### 推荐：`piper-serve`（Runtime + 网页采集 + 网关）

```powershell
cd gateway
go run ./cmd/piper-serve -f ../deploy/config/local.yaml
```

调试时也可使用 `piper-gateway`，它同样内嵌 Runtime 和网页采集 Worker：

```powershell
go run ./cmd/piper-gateway -f ../deploy/config/local.yaml
```

旧配置中的 `agents` 和 `gateway.classifier` 会被忽略；不再启动其他 Worker。

## API

- `GET /api/v1/health`（网页采集 Worker 和内嵌 Runtime 状态）
- `GET /api/v1/agents`（仅返回 `web_crawler`）
- `POST /api/v1/conversations`
- `GET /api/v1/conversations`
- `GET /api/v1/conversations/{id}/messages`
- `DELETE /api/v1/conversations/{id}`（删除会话及消息）
- `POST /api/v1/chat/completions`（JSON 文本请求；默认 SSE，可指定 `stream: false`；不接受文件上传）
- `POST /api/v1/runs/{id}/cancel`

## 请求限制

- `gateway.max_request_body_bytes`：请求体上限（默认 1MB）
- `gateway.rate_limit_per_minute`：按 IP 每分钟请求数（默认 60）
