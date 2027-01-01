# proto

Runtime 的 protobuf 消息定义。CLI 的 MCP 工具在进程内调用 Runtime，不需要启动 gRPC 服务。

## 目录

```
proto/
├── runtime/v1/
│   ├── meta.proto           # 模版和代理查询
│   ├── template.proto       # 模版校验与保存
│   ├── execute.proto        # RunTemplate, CancelRun, SubscribeRun (stream)
│   └── data.proto           # 采集数据查询
└── common/v1/
    ├── types.proto          # TemplateDoc, Vars, RunStatus, Diagnostic
    └── errors.proto         # ErrorCode enum
```

## 生成代码

- Go：`scripts/gen_proto.ps1` → `internal/runtime/pb/`

## 约定

- 所有 RPC 请求携带 `request_id`；Run 类携带 `session_id`（Harness 生成）。
- 大 payload（完整模版 JSON）走 `bytes json_payload` 或 `google.protobuf.Struct`，与 Piper meta 表形态一致。
