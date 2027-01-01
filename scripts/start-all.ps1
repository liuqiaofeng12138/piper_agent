<#
.SYNOPSIS
    Piper Agent 一键启动：后端（piper-serve：内嵌 Runtime + Go web_crawler + 全部 Python Worker + HTTP 网关）+ Web 前端。

.DESCRIPTION
    按顺序执行：
      1. 环境自检（go / node / npm / 配置文件 / 各 Agent 的 .venv）
      2. 按需启动 NL2SQL 依赖容器（PostgreSQL，可用 -SkipDocker 跳过）
      3. 增量构建并启动 piper-serve 后端（:8080 网关 + :50051 Runtime）
      4. 等待网关 /api/v1/health 就绪
      5. 按需 npm install 并启动 Vite 前端（:5173）
      6. 打开浏览器
    前台模式下按 Ctrl+C 即可停止本次启动的全部进程。

.PARAMETER Config
    统一配置文件，默认 deploy/config/local.yaml（不存在时自动从 .example 复制）。

.PARAMETER SkipDocker
    不启动 NL2SQL 的 PostgreSQL 容器。

.PARAMETER SkipBackend
    不启动后端（仅前端，适合后端已在别处运行）。

.PARAMETER SkipWeb
    不启动前端（仅后端）。

.PARAMETER SkipVenvSetup
    缺少 .venv 时直接报错，不自动执行 setup-python-venvs.ps1。

.PARAMETER Rebuild
    强制重新编译 piper-serve（默认按源码时间戳增量构建）。

.PARAMETER NoBrowser
    启动完成后不自动打开浏览器。

.PARAMETER Detach
    启动后脚本退出，进程留在后台（用 scripts/stop-all.ps1 停止）。

.PARAMETER TimeoutSeconds
    等待网关 / 前端就绪的超时秒数，默认 240。

.EXAMPLE
    powershell -ExecutionPolicy Bypass -File scripts\start-all.ps1

.EXAMPLE
    powershell -ExecutionPolicy Bypass -File scripts\start-all.ps1 -SkipDocker -NoBrowser

.EXAMPLE
    powershell -ExecutionPolicy Bypass -File scripts\start-all.ps1 -Detach
#>
[CmdletBinding()]
param(
    [string]$Config = "",
    [switch]$SkipDocker,
    [switch]$SkipBackend,
    [switch]$SkipWeb,
    [switch]$SkipVenvSetup,
    [switch]$Rebuild,
    [switch]$NoBrowser,
    [switch]$Detach,
    [int]$TimeoutSeconds = 240
)

$ErrorActionPreference = "Stop"

# ---------------------------------------------------------------- 基础路径
$Root = Split-Path -Parent $PSScriptRoot
$RunDir = Join-Path $Root ".run"
$BinDir = Join-Path $RunDir "bin"
$LogDir = Join-Path $RunDir "logs"
$PidFile = Join-Path $RunDir "pids.json"

$BackendBin = Join-Path $BinDir "piper-serve.exe"
$BackendLog = Join-Path $LogDir "backend.log"
$BackendErrLog = Join-Path $LogDir "backend.err.log"
$WebLog = Join-Path $LogDir "web.log"
$WebErrLog = Join-Path $LogDir "web.err.log"

$GatewayPort = 8080
$WebPort = 5173

$script:StartedProcesses = @()
# -Detach 模式下脚本退出不应结束已启动的进程
$script:KeepRunningOnExit = $false

# ---------------------------------------------------------------- 输出辅助
function Write-Step([string]$Text) {
    Write-Host ""
    Write-Host "==> $Text" -ForegroundColor Cyan
}

function Write-Ok([string]$Text) {
    Write-Host "    [OK] $Text" -ForegroundColor Green
}

function Write-Warn([string]$Text) {
    Write-Host "    [!]  $Text" -ForegroundColor Yellow
}

function Write-Fail([string]$Text) {
    Write-Host "    [x]  $Text" -ForegroundColor Red
}

function Show-LogTail([string]$Path, [int]$Lines = 30) {
    if (-not (Test-Path -LiteralPath $Path)) { return }
    Write-Host "    ---- $Path（末尾 $Lines 行）----" -ForegroundColor DarkGray
    try {
        Get-Content -LiteralPath $Path -Tail $Lines -ErrorAction Stop |
            ForEach-Object { Write-Host "    $_" -ForegroundColor DarkGray }
    } catch {
        Write-Host "    （读取日志失败：$($_.Exception.Message)）" -ForegroundColor DarkGray
    }
    Write-Host "    ------------------------------------" -ForegroundColor DarkGray
}

# ---------------------------------------------------------------- 进程工具
function Stop-ProcessTree([int]$ProcessId) {
    if (-not $ProcessId) { return }
    try {
        $p = Get-Process -Id $ProcessId -ErrorAction SilentlyContinue
        if (-not $p) { return }
        # /T 连同 Python Worker 子进程一起结束
        & taskkill.exe /PID $ProcessId /T /F 1>$null 2>$null
    } catch {
        # 忽略：进程可能已退出
    }
}

function Stop-StartedProcesses {
    if (-not $script:StartedProcesses -or $script:StartedProcesses.Count -eq 0) { return }
    Write-Host ""
    Write-Host "正在停止本次启动的进程 ..." -ForegroundColor Yellow
    foreach ($procId in $script:StartedProcesses) {
        Stop-ProcessTree $procId
    }
    $script:StartedProcesses = @()
    if (Test-Path -LiteralPath $PidFile) {
        Remove-Item -LiteralPath $PidFile -Force -ErrorAction SilentlyContinue
    }
    Write-Host "已停止。" -ForegroundColor Yellow
}

function Test-PortListening([int]$Port) {
    $conn = Get-NetTCPConnection -State Listen -LocalPort $Port -ErrorAction SilentlyContinue
    return [bool]$conn
}

function Wait-PortListening([int]$Port, [int]$TimeoutSec) {
    $deadline = (Get-Date).AddSeconds($TimeoutSec)
    while ((Get-Date) -lt $deadline) {
        if (Test-PortListening $Port) { return $true }
        Start-Sleep -Milliseconds 500
    }
    return $false
}

# 启动后台进程：Detach 模式经 WMI 创建（不继承当前控制台句柄，脚本退出后服务继续运行），
# 否则与当前终端同窗口，由脚本在 finally 中负责停止。
function Start-BackgroundProcess([string]$FilePath, [string[]]$ArgumentList, [string]$WorkingDirectory, [string]$OutLog, [string]$ErrLog) {
    if ($Detach) {
        $quoted = $ArgumentList | ForEach-Object {
            if ($_ -match '[\s"]') { '"' + ($_ -replace '"', '\"') + '"' } else { $_ }
        }
        $argLine = $quoted -join ' '
        $cmdLine = 'cmd.exe /c ""{0}" {1} > "{2}" 2> "{3}""' -f $FilePath, $argLine, $OutLog, $ErrLog
        $res = Invoke-CimMethod -ClassName Win32_Process -MethodName Create -Arguments @{
            CommandLine      = $cmdLine
            CurrentDirectory = $WorkingDirectory
        }
        if ($res.ReturnValue -ne 0) {
            throw "创建后台进程失败（WMI Win32_Process.Create 返回 $($res.ReturnValue)）"
        }
        return [pscustomobject]@{ Id = [int]$res.ProcessId; HasExited = $false }
    }
    return Start-Process -FilePath $FilePath `
        -ArgumentList $ArgumentList `
        -WorkingDirectory $WorkingDirectory `
        -RedirectStandardOutput $OutLog `
        -RedirectStandardError $ErrLog `
        -NoNewWindow -PassThru
}

# ---------------------------------------------------------------- 配置读取
function Resolve-ConfigPath([string]$Path) {
    if (-not $Path) {
        return (Join-Path $Root "deploy\config\local.yaml")
    }
    if ([System.IO.Path]::IsPathRooted($Path)) { return $Path }
    return (Join-Path $Root $Path)
}

# 从 local.yaml 的 agents[].module 推断各 Agent 独占的 Python 项目目录
# （与 gateway/internal/config/python_project.go 的默认推断规则一致）
function Get-AgentPythonProjects([string]$ConfigPath) {
    $projects = @()
    if (-not (Test-Path -LiteralPath $ConfigPath)) { return $projects }
    $text = Get-Content -LiteralPath $ConfigPath -Raw
    $moduleMatches = [regex]::Matches($text, '(?m)^\s*module:\s*["'']?([A-Za-z0-9_.]+)')
    foreach ($m in $moduleMatches) {
        $module = $m.Groups[1].Value
        $top = ($module -split '\.')[0]
        if ($top -eq "piper_agent") { $top = "general_agent" }
        if ($top -eq "paper_agent" -and
            -not (Test-Path -LiteralPath (Join-Path $Root "paper_agent\pyproject.toml")) -and
            (Test-Path -LiteralPath (Join-Path $Root "web_crawler_agent\pyproject.toml"))) {
            $top = "web_crawler_agent"
        }
        if ($projects -notcontains $top) { $projects += $top }
    }
    return $projects
}

function Get-NewestSourceTime([string[]]$Dirs) {
    $newest = [datetime]::MinValue
    foreach ($dir in $Dirs) {
        if (-not (Test-Path -LiteralPath $dir)) { continue }
        $files = Get-ChildItem -LiteralPath $dir -Recurse -File -Filter *.go -ErrorAction SilentlyContinue
        foreach ($name in @("go.mod", "go.sum")) {
            $rootFile = Join-Path $dir $name
            if (Test-Path -LiteralPath $rootFile) {
                $files += Get-Item -LiteralPath $rootFile
            }
        }
        foreach ($f in $files) {
            if ($f.LastWriteTimeUtc -gt $newest) { $newest = $f.LastWriteTimeUtc }
        }
    }
    return $newest
}

# ================================================================ 主流程
Write-Host ""
Write-Host "Piper Agent 一键启动" -ForegroundColor White
Write-Host "仓库根目录: $Root" -ForegroundColor DarkGray

New-Item -ItemType Directory -Force -Path $BinDir, $LogDir | Out-Null
New-Item -ItemType Directory -Force -Path (Join-Path $Root "logs"), (Join-Path $Root "data\artifacts") | Out-Null

try {
    # ------------------------------------------------------------ 1. 自检
    Write-Step "环境自检"

    if (-not $SkipBackend) {
        if (-not (Get-Command go -ErrorAction SilentlyContinue)) {
            throw "未找到 go，请先安装 Go 1.26+（go.work 要求 go 1.26.0）"
        }
        $goVer = (& go version) -replace '^go version go([0-9.]+).*$', '$1'
        Write-Ok "go $goVer"
    }

    if (-not $SkipWeb) {
        if (-not (Get-Command node -ErrorAction SilentlyContinue)) {
            throw "未找到 node，请先安装 Node.js 20+"
        }
        Write-Ok "node $(& node -v)"
        $npmCmd = (Get-Command npm.cmd -ErrorAction SilentlyContinue)
        if (-not $npmCmd) {
            $npmCmd = (Get-Command npm -ErrorAction SilentlyContinue)
        }
        if (-not $npmCmd) { throw "未找到 npm，请先安装 Node.js 20+" }
        Write-Ok "npm $(& $npmCmd.Source -v)"
    }

    $Config = Resolve-ConfigPath $Config
    if (-not (Test-Path -LiteralPath $Config)) {
        $example = "$Config.example"
        if (Test-Path -LiteralPath $example) {
            Copy-Item -LiteralPath $example -Destination $Config
            Write-Warn "未找到 $Config，已从 local.yaml.example 复制；请填写 llm.api_key 后再使用对话功能"
        } else {
            throw "配置文件不存在：$Config"
        }
    }
    Write-Ok "配置 $Config"

    if (-not $SkipBackend) {
        $projects = Get-AgentPythonProjects $Config
        $missing = @()
        foreach ($proj in $projects) {
            $projDir = Join-Path $Root $proj
            if (-not (Test-Path -LiteralPath (Join-Path $projDir "pyproject.toml"))) {
                Write-Warn "$proj 目录不存在或缺少 pyproject.toml，跳过（对应 Agent 将启动失败）"
                continue
            }
            $venvPy = Join-Path $projDir ".venv\Scripts\python.exe"
            if (-not (Test-Path -LiteralPath $venvPy)) {
                $venvPy = Join-Path $projDir ".venv\bin\python"
            }
            if (-not (Test-Path -LiteralPath $venvPy)) { $missing += $proj }
        }

        if ($missing.Count -gt 0) {
            if ($SkipVenvSetup) {
                throw "以下项目缺少 .venv：$($missing -join ', ')。请先执行 scripts\setup-python-venvs.ps1"
            }
            Write-Warn "以下项目缺少 .venv：$($missing -join ', ')"
            Write-Host "    正在执行 scripts\setup-python-venvs.ps1（首次可能需要数分钟）..." -ForegroundColor Yellow
            & (Join-Path $PSScriptRoot "setup-python-venvs.ps1")
            if ($LASTEXITCODE -ne 0) { throw "setup-python-venvs.ps1 执行失败（exit $LASTEXITCODE）" }
            Write-Ok "Python 虚拟环境就绪"
        } else {
            Write-Ok "Python 虚拟环境就绪（$($projects -join ', ')）"
        }
    }

    # ------------------------------------------------------------ 2. 依赖容器
    if (-not $SkipDocker) {
        Write-Step "检查 NL2SQL 依赖容器（PostgreSQL :5433）"
        if (-not (Get-Command docker -ErrorAction SilentlyContinue)) {
            Write-Warn "未找到 docker，跳过（半导体 NL2SQL Agent 将无法查数）"
        } else {
            $running = (& docker ps --filter "name=piper-semi-nl2sql-db" --format "{{.Names}}" 2>$null)
            if ($running -match "piper-semi-nl2sql-db") {
                Write-Ok "piper-semi-nl2sql-db 已在运行"
            } else {
                Write-Host "    正在启动 nl2sql_agent/docker/docker-compose.yml ..." -ForegroundColor DarkGray
                Push-Location (Join-Path $Root "nl2sql_agent\docker")
                try {
                    & docker compose up -d
                    if ($LASTEXITCODE -ne 0) { throw "docker compose up -d 失败（exit $LASTEXITCODE）" }
                } finally {
                    Pop-Location
                }
                Write-Ok "PostgreSQL 容器已启动"
            }
        }
    }

    # ------------------------------------------------------------ 3. 后端
    $backendProc = $null
    if ($SkipBackend) {
        Write-Step "跳过后端启动（-SkipBackend）"
        if (-not (Test-PortListening $GatewayPort)) {
            Write-Warn "网关 :$GatewayPort 当前未监听，前端请求会失败"
        }
    } elseif (Test-PortListening $GatewayPort) {
        Write-Step "后端"
        Write-Warn "端口 :$GatewayPort 已被占用，视为后端已在运行，跳过启动"
    } else {
        Write-Step "构建并启动后端（piper-serve）"

        $needBuild = $Rebuild -or (-not (Test-Path -LiteralPath $BackendBin))
        if (-not $needBuild) {
            $binTime = (Get-Item -LiteralPath $BackendBin).LastWriteTimeUtc
            $newest = Get-NewestSourceTime @(
                (Join-Path $Root "gateway"),
                (Join-Path $Root "runtime"),
                (Join-Path $Root "engine")
            )
            if ($newest -gt $binTime) {
                $needBuild = $true
                Write-Host "    检测到 Go 源码更新，需要重新编译" -ForegroundColor DarkGray
            }
        }

        if ($needBuild) {
            Write-Host "    go build ./cmd/piper-serve ..." -ForegroundColor DarkGray
            Push-Location (Join-Path $Root "gateway")
            try {
                & go build -o $BackendBin ./cmd/piper-serve
                if ($LASTEXITCODE -ne 0) { throw "后端编译失败（exit $LASTEXITCODE）" }
            } finally {
                Pop-Location
            }
            Write-Ok "编译完成：$BackendBin"
        } else {
            Write-Ok "复用已编译产物：$BackendBin"
        }

        Remove-Item -LiteralPath $BackendLog, $BackendErrLog -Force -ErrorAction SilentlyContinue
        Write-Host "    启动 piper-serve -f $Config ..." -ForegroundColor DarkGray
        $backendProc = Start-BackgroundProcess -FilePath $BackendBin `
            -ArgumentList @("-f", $Config) `
            -WorkingDirectory $Root `
            -OutLog $BackendLog `
            -ErrLog $BackendErrLog
        $script:StartedProcesses += $backendProc.Id
        Write-Ok "后端 PID $($backendProc.Id)，日志 $BackendLog"

        Write-Host "    等待网关 http://127.0.0.1:$GatewayPort/api/v1/health 就绪（各 Python Worker 逐个拉起，最长 $TimeoutSeconds 秒）..." -ForegroundColor DarkGray
        $ok = $false
        $deadline = (Get-Date).AddSeconds($TimeoutSeconds)
        while ((Get-Date) -lt $deadline) {
            if ($backendProc.HasExited) {
                Write-Fail "后端进程已退出（exit $($backendProc.ExitCode)）"
                Show-LogTail $BackendErrLog 40
                Show-LogTail $BackendLog 60
                throw "后端启动失败，请检查上面的日志"
            }
            try {
                $resp = Invoke-WebRequest -Uri "http://127.0.0.1:$GatewayPort/api/v1/health" -UseBasicParsing -TimeoutSec 3 -ErrorAction Stop
                if ($resp.StatusCode -ge 200 -and $resp.StatusCode -lt 500) { $ok = $true; break }
            } catch {
                # 未就绪
            }
            Start-Sleep -Milliseconds 800
        }

        if (-not $ok) {
            Write-Fail "等待网关超时（${TimeoutSeconds}s）"
            Show-LogTail $BackendErrLog 40
            Show-LogTail $BackendLog 60
            throw "后端未在预期时间内就绪"
        }
        Write-Ok "网关就绪 http://127.0.0.1:$GatewayPort"

        try {
            $health = (Invoke-WebRequest -Uri "http://127.0.0.1:$GatewayPort/api/v1/health" -UseBasicParsing -TimeoutSec 5).Content
            $healthObj = $health | ConvertFrom-Json
            if ($healthObj.status -and $healthObj.status -ne "ok") {
                Write-Warn "网关健康状态：$($healthObj.status)（部分 Agent Worker 未就绪，详见日志）"
            } else {
                Write-Ok "全部 Agent Worker 就绪"
            }
        } catch {
            # 健康详情不影响启动
        }
    }

    # ------------------------------------------------------------ 4. 前端
    $webProc = $null
    if ($SkipWeb) {
        Write-Step "跳过前端启动（-SkipWeb）"
    } elseif (Test-PortListening $WebPort) {
        Write-Step "前端"
        Write-Warn "端口 :$WebPort 已被占用，视为前端已在运行，跳过启动"
    } else {
        Write-Step "启动 Web 前端（Vite）"
        $webDir = Join-Path $Root "web"
        if (-not (Test-Path -LiteralPath (Join-Path $webDir "node_modules"))) {
            Write-Host "    npm install（首次可能需 1-3 分钟）..." -ForegroundColor DarkGray
            Push-Location $webDir
            try {
                & $npmCmd.Source install
                if ($LASTEXITCODE -ne 0) { throw "npm install 失败（exit $LASTEXITCODE）" }
            } finally {
                Pop-Location
            }
            Write-Ok "前端依赖安装完成"
        } else {
            Write-Ok "前端依赖已存在（web/node_modules）"
        }

        Remove-Item -LiteralPath $WebLog, $WebErrLog -Force -ErrorAction SilentlyContinue
        $webProc = Start-BackgroundProcess -FilePath $npmCmd.Source `
            -ArgumentList @("run", "dev") `
            -WorkingDirectory $webDir `
            -OutLog $WebLog `
            -ErrLog $WebErrLog
        $script:StartedProcesses += $webProc.Id
        Write-Ok "前端 PID $($webProc.Id)，日志 $WebLog"

        if (-not (Wait-PortListening $WebPort 60)) {
            Write-Fail "等待 Vite 就绪超时"
            Show-LogTail $WebErrLog 30
            Show-LogTail $WebLog 30
            throw "前端启动失败"
        }
        Write-Ok "前端就绪 http://localhost:$WebPort"
    }

    # ------------------------------------------------------------ 5. 记录 PID
    $pidData = @{
        started_at = (Get-Date).ToString("s")
        root       = $Root
        config     = $Config
        backend    = if ($backendProc) { $backendProc.Id } else { $null }
        web        = if ($webProc) { $webProc.Id } else { $null }
    }
    $pidData | ConvertTo-Json | Set-Content -LiteralPath $PidFile -Encoding UTF8

    # ------------------------------------------------------------ 6. 汇总
    Write-Host ""
    Write-Host "----------------------------------------------------------------" -ForegroundColor Green
    Write-Host " Piper Agent 已启动" -ForegroundColor Green
    Write-Host "----------------------------------------------------------------" -ForegroundColor Green
    if (-not $SkipWeb) {
        Write-Host "  对话界面 : http://localhost:$WebPort" -ForegroundColor White
    }
    if (-not $SkipBackend) {
        Write-Host "  网关 API : http://127.0.0.1:$GatewayPort/api/v1" -ForegroundColor White
        Write-Host "  Runtime  : 127.0.0.1:50051" -ForegroundColor White
    }
    Write-Host "  日志目录 : $LogDir" -ForegroundColor DarkGray
    Write-Host "  停止服务 : powershell -File scripts\stop-all.ps1" -ForegroundColor DarkGray
    Write-Host "----------------------------------------------------------------" -ForegroundColor Green

    if (-not $NoBrowser -and -not $SkipWeb) {
        try { Start-Process "http://localhost:$WebPort" | Out-Null } catch { }
    }

    if ($Detach) {
        Write-Host ""
        Write-Host "已后台运行（-Detach），本脚本退出。" -ForegroundColor Yellow
        $script:KeepRunningOnExit = $true
        return
    }

    Write-Host ""
    Write-Host "前台监视中，按 Ctrl+C 停止全部进程 ..." -ForegroundColor Yellow
    while ($true) {
        Start-Sleep -Seconds 2
        if ($backendProc -and $backendProc.HasExited) {
            Write-Fail "后端进程已退出（exit $($backendProc.ExitCode)）"
            Show-LogTail $BackendErrLog 40
            Show-LogTail $BackendLog 60
            break
        }
        if ($webProc -and $webProc.HasExited) {
            Write-Fail "前端进程已退出（exit $($webProc.ExitCode)）"
            Show-LogTail $WebErrLog 30
            Show-LogTail $WebLog 30
            break
        }
    }
} finally {
    if (-not $script:KeepRunningOnExit) {
        Stop-StartedProcesses
    }
}
