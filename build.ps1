# 跨平台构建脚本（Windows）
# 用法: .\build.ps1 -Version 1.3.0

param(
    [string]$Version = "1.3.0",
    [string]$OutDir = "release"
)

$ErrorActionPreference = 'Stop'
Set-Location $PSScriptRoot

$targets = @(
    @{ os = 'windows'; arch = 'amd64'; name = 'vm-mcp-go-windows-amd64.exe' },
    @{ os = 'windows'; arch = 'arm64'; name = 'vm-mcp-go-windows-arm64.exe' },
    @{ os = 'linux';   arch = 'amd64'; name = 'vm-mcp-go-linux-amd64' },
    @{ os = 'linux';   arch = 'arm64'; name = 'vm-mcp-go-linux-arm64' },
    @{ os = 'darwin';  arch = 'amd64'; name = 'vm-mcp-go-darwin-amd64' },
    @{ os = 'darwin';  arch = 'arm64'; name = 'vm-mcp-go-darwin-arm64' }
)

New-Item -ItemType Directory -Force -Path $OutDir | Out-Null

Write-Host "构建 vm-mcp-go v$Version" -ForegroundColor Cyan
Write-Host ""

foreach ($t in $targets) {
    $env:GOOS = $t.os
    $env:GOARCH = $t.arch
    $env:CGO_ENABLED = '0'
    $out = Join-Path $OutDir $t.name
    & go build -trimpath -ldflags "-s -w -X main.version=$Version" -o $out .
    if ($LASTEXITCODE -ne 0) {
        throw "构建失败: $($t.name)"
    }
    $mb = [math]::Round((Get-Item $out).Length / 1MB, 2)
    Write-Host ("  {0,-34} {1,6} MB" -f $t.name, $mb)
}

Remove-Item Env:GOOS, Env:GOARCH, Env:CGO_ENABLED -ErrorAction SilentlyContinue

Copy-Item 'README.md' -Destination $OutDir -Force
Copy-Item 'config.example.json' -Destination $OutDir -Force
New-Item -ItemType Directory -Force -Path (Join-Path $OutDir 'scripts') | Out-Null
Copy-Item 'scripts/password.ps1' -Destination (Join-Path $OutDir 'scripts') -Force

Write-Host ""
Write-Host "完成，输出目录: $OutDir" -ForegroundColor Green
