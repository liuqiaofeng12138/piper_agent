# scripts

| 脚本 | 作用 |
|------|------|
| `start-all.ps1` | 编译并启动 `piper-serve`（网关 + 网页采集 Worker + 内嵌 Runtime），等待健康检查，再启动 Vite |
| `stop-all.ps1` | 停止 `start-all.ps1` 启动的后端和前端，不停止外部依赖服务 |
| `start-web.ps1` | 仅启动 `piper-serve` 后端 |
| `gen_proto.ps1` | 生成 Go stub（`runtime/pkg/pb`、`gateway/pkg/pb`） |

## 一键启动

```powershell
# 后端 + 前端，前台运行，Ctrl+C 停止
powershell -ExecutionPolicy Bypass -File scripts\start-all.ps1

# 后台运行，脚本立即退出
powershell -ExecutionPolicy Bypass -File scripts\start-all.ps1 -Detach

# 只起后端 / 只起前端 / 不自动开浏览器
powershell -ExecutionPolicy Bypass -File scripts\start-all.ps1 -SkipWeb
powershell -ExecutionPolicy Bypass -File scripts\start-all.ps1 -SkipBackend
powershell -ExecutionPolicy Bypass -File scripts\start-all.ps1 -NoBrowser

# 强制重新编译后端
powershell -ExecutionPolicy Bypass -File scripts\start-all.ps1 -Rebuild

# 停止
powershell -ExecutionPolicy Bypass -File scripts\stop-all.ps1
```

启动产物统一放在 `.run/`（已 gitignore）：

| 路径 | 说明 |
|------|------|
| `.run/bin/piper-serve.exe` | 编译产物（Go 源码无变更时复用） |
| `.run/logs/backend.log` / `backend.err.log` | 后端 stdout / stderr |
| `.run/logs/web.log` / `web.err.log` | Vite stdout / stderr |
| `.run/pids.json` | 本次启动的 PID，供 `stop-all.ps1` 精确停止 |

脚本对已占用端口（`:8080`、`:5173`）会跳过对应服务的启动，可直接用于「后端已在跑、只想开前端」等场景。
