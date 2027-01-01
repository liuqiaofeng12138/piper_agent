# deploy

本地与容器部署。

## 配置

| 文件 | 说明 |
|------|------|
| `config/local.yaml` | **统一配置**：`gateway` 会话与鉴权、`engine` 采集依赖（ES/S3/Chrome）、`llm` 和 `harness` |
| `config/local.yaml.example` | 模板（复制为 `local.yaml` 后填写 `llm.api_key`） |

`local.yaml` 已加入 `.gitignore`，避免误提交密钥。

## 拓扑

```
浏览器 → piper-serve（Go 网关 → 网页采集 Worker → 内嵌 Runtime → engine）→ ES/S3
```

`docker compose -f deploy/docker-compose.web.yaml up` 启动前后端。若 ES/S3 运行在宿主机，请在容器使用的配置中将其地址设为 `host.docker.internal`，或使用容器网络内可达的地址。
