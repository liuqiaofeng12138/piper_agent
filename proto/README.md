# proto

Runtime gRPC 和 Go 网页采集 Worker 复用的 protobuf 消息定义。网关与内嵌采集 Worker 在进程内调用，不需要启动 Agent gRPC 服务。

## 建议布局

```
proto/
├── buf.yaml                 # 可选：buf  lint/breaking
├── runtime/v1/
│   ├── meta.proto           # ListTemplates, ListProxies, ListIndices
│   ├── template.proto       # ValidateTemplate, UpsertTemplate, BuildToken
│   ├── execute.proto        # RunTemplate, CancelRun, SubscribeRun (stream)
│   ├── data.proto           # GetTokenData, SearchDocs
│   └── session.proto        # CreateSession, AppendMessage（可选）
└── common/v1/
    ├── types.proto          # TemplateDoc, Vars, RunStatus, Diagnostic
    └── errors.proto         # ErrorCode enum
```

## 生成代码

- Go：`scripts/gen_proto.ps1` → `runtime/pkg/pb/` 和 `gateway/pkg/pb/`

## 约定

- 所有 RPC 请求携带 `request_id`；Run 类携带 `session_id`（Harness 生成）。
- 大 payload（完整模版 JSON）走 `bytes json_payload` 或 `google.protobuf.Struct`，与 Piper meta 表形态一致。
