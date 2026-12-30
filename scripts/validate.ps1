<#
.SYNOPSIS
  Windows 开发机一键全量发布前门禁入口（免安装 go-task CLI）。
.DESCRIPTION
  若本机已安装 `task` CLI 且未指定 `-Only` 分段过滤，则直接调用 `task validate`；
  否则自动委托跨平台 `node scripts/validate.mjs` 执行与 `Taskfile.yml` 1:1 等效的全套门禁（后端静态门禁 + -race 测试 + 双端前端格式/Lint/类型/契约/隔离/单测/构建 + 文档/日志/性能校验）。
.EXAMPLE
  powershell -ExecutionPolicy Bypass -File scripts/validate.ps1
  powershell -ExecutionPolicy Bypass -File scripts/validate.ps1 -Only docs,server,wire
#>
param(
  [string]$Only = ""
)

$ErrorActionPreference = "Stop"
$RepoRoot = Split-Path -Parent $PSScriptRoot
Push-Location $RepoRoot
try {
  if ([string]::IsNullOrWhiteSpace($Only) -and (Get-Command task -ErrorAction SilentlyContinue)) {
    & task validate
    exit $LASTEXITCODE
  }

  $nodeArgs = @("scripts/validate.mjs")
  if (-not [string]::IsNullOrWhiteSpace($Only)) {
    $nodeArgs += "--only=$Only"
  }
  & node @nodeArgs
  exit $LASTEXITCODE
}
finally {
  Pop-Location
}
