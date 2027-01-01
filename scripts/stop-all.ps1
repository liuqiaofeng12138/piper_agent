<#
.SYNOPSIS
    停止由 scripts/start-all.ps1 启动的 Piper Agent 进程（含其 Python Worker 子进程）。

.DESCRIPTION
    优先按 .run/pids.json 记录的 PID 精确结束进程树；
    若 PID 文件缺失，则回退到按端口（:8080 网关、:5173 Vite、:50051 Runtime、:1506x Worker）查找并结束。

.PARAMETER All
    同时结束占用上述端口的其他进程（默认仅处理 PID 文件记录的进程与残留的子进程）。

.PARAMETER KeepDocker
    不停止 NL2SQL 的 PostgreSQL 容器（默认会一并停止）。

.EXAMPLE
    powershell -ExecutionPolicy Bypass -File scripts\stop-all.ps1

.EXAMPLE
    powershell -ExecutionPolicy Bypass -File scripts\stop-all.ps1 -All -KeepDocker
#>
[CmdletBinding()]
param(
    [switch]$All,
    [switch]$KeepDocker
)

$ErrorActionPreference = "Continue"

$Root = Split-Path -Parent $PSScriptRoot
$PidFile = Join-Path $Root ".run\pids.json"

$Ports = @(8080, 5173, 50051, 15061, 15062, 15063, 15064, 15065, 15066, 15067)

function Write-Step([string]$Text) {
    Write-Host ""
    Write-Host "==> $Text" -ForegroundColor Cyan
}

function Stop-ProcessTree([int]$ProcessId) {
    if (-not $ProcessId) { return $false }
    $p = Get-Process -Id $ProcessId -ErrorAction SilentlyContinue
    if (-not $p) { return $false }
    & taskkill.exe /PID $ProcessId /T /F 1>$null 2>$null
    return ($LASTEXITCODE -eq 0)
}

$stopped = @()

# ---------------------------------------------------------------- 1. PID 文件
Write-Step "读取 .run\pids.json"
if (Test-Path -LiteralPath $PidFile) {
    try {
        $data = Get-Content -LiteralPath $PidFile -Raw | ConvertFrom-Json
        foreach ($name in @("backend", "web")) {
            $procId = $data.$name
            if (-not $procId) { continue }
            if (Stop-ProcessTree ([int]$procId)) {
                Write-Host "    已停止 $name (PID $procId)" -ForegroundColor Green
                $stopped += $procId
            } else {
                Write-Host "    $name (PID $procId) 已不在运行" -ForegroundColor DarkGray
            }
        }
    } catch {
        Write-Host "    pids.json 解析失败：$($_.Exception.Message)" -ForegroundColor Yellow
    }
    Remove-Item -LiteralPath $PidFile -Force -ErrorAction SilentlyContinue
} else {
    Write-Host "    未找到 pids.json（可能未用 start-all.ps1 启动）" -ForegroundColor DarkGray
}

# ---------------------------------------------------------------- 2. 端口兜底
Write-Step "检查监听端口"
$leftovers = @()
foreach ($port in $Ports) {
    $conns = Get-NetTCPConnection -State Listen -LocalPort $port -ErrorAction SilentlyContinue
    foreach ($c in $conns) {
        $procId = $c.OwningProcess
        if (-not $procId -or $procId -eq 0) { continue }
        if ($stopped -contains $procId) { continue }
        $proc = Get-Process -Id $procId -ErrorAction SilentlyContinue
        $name = if ($proc) { $proc.ProcessName } else { "unknown" }
        $leftovers += [pscustomobject]@{ Port = $port; PID = $procId; Name = $name }
    }
}

if ($leftovers.Count -eq 0) {
    Write-Host "    无需处理，相关端口均未监听" -ForegroundColor Green
} else {
    foreach ($item in ($leftovers | Sort-Object PID -Unique)) {
        $portsOfProc = ($leftovers | Where-Object { $_.PID -eq $item.PID } | Select-Object -ExpandProperty Port) -join ","
        if ($All) {
            if (Stop-ProcessTree $item.PID) {
                Write-Host "    已停止 $($item.Name) (PID $($item.PID)，端口 $portsOfProc)" -ForegroundColor Green
            } else {
                Write-Host "    停止失败 $($item.Name) (PID $($item.PID))" -ForegroundColor Red
            }
        } else {
            Write-Host "    端口 $portsOfProc 仍被 $($item.Name) (PID $($item.PID)) 占用" -ForegroundColor Yellow
            Write-Host "      如确认需要结束，请加 -All 参数重新执行" -ForegroundColor DarkGray
        }
    }
}

# ---------------------------------------------------------------- 3. Docker
if (-not $KeepDocker) {
    Write-Step "停止 NL2SQL PostgreSQL 容器"
    if (Get-Command docker -ErrorAction SilentlyContinue) {
        Push-Location (Join-Path $Root "nl2sql_agent\docker")
        try {
            & docker compose down 1>$null 2>$null
            if ($LASTEXITCODE -eq 0) {
                Write-Host "    已停止 piper-semi-nl2sql-db" -ForegroundColor Green
            } else {
                Write-Host "    容器未运行或停止失败（可忽略）" -ForegroundColor DarkGray
            }
        } finally {
            Pop-Location
        }
    } else {
        Write-Host "    未找到 docker，跳过" -ForegroundColor DarkGray
    }
} else {
    Write-Step "保留 PostgreSQL 容器（-KeepDocker）"
}

Write-Host ""
Write-Host "完成。" -ForegroundColor Green
