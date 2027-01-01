# scripts

| 脚本 | 作用 |
|------|------|
| `start-all.ps1` | **一键启动**：环境自检 → 按需建 `.venv` → 按需启动 NL2SQL 的 PostgreSQL 容器 → 增量编译并启动 `piper-serve`（内嵌 Runtime + Go web_crawler + 全部 Python Worker + 网关）→ 等待 `/api/v1/health` 就绪 → 按需 `npm install` 并启动 Vite 前端 → 打开浏览器。前台模式 Ctrl+C 停止全部进程 |
| `stop-all.ps1` | 停止 `start-all.ps1` 启动的进程（含 Python Worker 子进程），默认一并停掉 NL2SQL 的 PostgreSQL 容器 |
| `setup-python-venvs.ps1` / `setup-python-venvs.sh` | 为仓库内每个含 `pyproject.toml` 的 Python 子项目创建 **独立** `.venv` 并安装依赖（默认 **清华 PyPI 镜像**；`PIPER_PIP_INDEX` / `PIP_INDEX_URL` 可换源，`PIPER_PIP_NO_MIRROR=1` 用官方源） |
| `start-web.ps1` | 仅启动 `piper-serve` 后端（不含前端、不自动建 venv） |
| `gen_proto.ps1` | 生成 Go stub（`runtime/pkg/pb`、`gateway/pkg/pb`）与 Python `agent/v1` stub（各 Python 子 Agent），并运行 `fix_pb_imports.py` |
| `fix_pb_imports.py` | 修正 protoc 生成的 Python 导入为 `piper_agent.pb.*` / `rag_agent.pb.*` 等 |

## 一键启动

```powershell
# 全部（后端 + 前端 + NL2SQL 数据库），前台运行，Ctrl+C 停止
powershell -ExecutionPolicy Bypass -File scripts\start-all.ps1

# 后台运行，脚本立即退出
powershell -ExecutionPolicy Bypass -File scripts\start-all.ps1 -Detach

# 只起后端 / 只起前端 / 跳过 Docker / 不自动开浏览器
powershell -ExecutionPolicy Bypass -File scripts\start-all.ps1 -SkipWeb
powershell -ExecutionPolicy Bypass -File scripts\start-all.ps1 -SkipBackend
powershell -ExecutionPolicy Bypass -File scripts\start-all.ps1 -SkipDocker -NoBrowser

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

Windows 开发环境优先提供 `.ps1`；CI 使用 `.sh`。
