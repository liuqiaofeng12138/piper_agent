# Piper Agent Web

Vue 3 + TypeScript 网页采集对话界面。

## 开发

1. 一键后端（Runtime + Worker + 网关）：

   ```powershell
   cd gateway
   go run ./cmd/piper-serve -f ../deploy/config/local.yaml
   ```

2. 安装依赖并启动前端：

   ```powershell
   cd web
   npm install
   npm run dev
   ```

3. 浏览器打开 Vite 提示的地址（默认 `http://127.0.0.1:5173`）。`/api` 由 Vite 代理到 `http://127.0.0.1:8080`。

## 环境变量

- `VITE_API_BASE`：默认 `/api/v1`
- `VITE_PROXY_TARGET`：Vite 开发代理的后端地址，默认 `http://127.0.0.1:8080`。
