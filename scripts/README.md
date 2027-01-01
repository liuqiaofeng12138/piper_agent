# scripts

`gen_proto.ps1` 从 `proto/` 重新生成 `internal/runtime/pb/` 的内部 Runtime Go 接口。需确保 `protoc`、`protoc-gen-go` 和 `protoc-gen-go-grpc` 在 `PATH` 中。MCP 工具不使用这些生成文件作为协议入口。

CLI 的构建与启动见 [根目录 README](../README.md)。
