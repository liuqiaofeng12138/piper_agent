# Generate Go stubs from piper_agent/proto
$ErrorActionPreference = "Stop"
$Root = Split-Path -Parent $PSScriptRoot
$ProtoRoot = Join-Path $Root "proto"
$RuntimeOut = Join-Path $Root "runtime"
$GatewayOut = Join-Path $Root "gateway"
New-Item -ItemType Directory -Force -Path (Join-Path $RuntimeOut "pkg\pb") | Out-Null
$protos = @(
    "common/v1/types.proto",
    "common/v1/errors.proto",
    "runtime/v1/template.proto",
    "runtime/v1/execute.proto",
    "runtime/v1/meta.proto",
    "runtime/v1/data.proto"
)

$protoFiles = $protos | ForEach-Object { Join-Path $ProtoRoot $_ }

protoc `
  -I $ProtoRoot `
  --go_out=$RuntimeOut --go_opt=module=piper_agent/runtime `
  --go-grpc_out=$RuntimeOut --go-grpc_opt=module=piper_agent/runtime `
  $protoFiles

$agentProtos = @("agent/v1/execute.proto")
$agentFiles = $agentProtos | ForEach-Object { Join-Path $ProtoRoot $_ }

protoc `
  -I $ProtoRoot `
  --go_out=$GatewayOut --go_opt=module=piper_agent/gateway `
  --go-grpc_out=$GatewayOut --go-grpc_opt=module=piper_agent/gateway `
  $agentFiles

Write-Host "Go stubs -> $RuntimeOut\pkg\pb"
Write-Host "Go agent stubs -> $GatewayOut\pkg\pb"
