#Requires -Version 5.1
<#
.SYNOPSIS
  Regenerate the versioned Swagger specification.

.DESCRIPTION
  This script resolves the repository root and pins Swaggo to go.mod's version.
  脚本自动定位仓库根目录，并固定使用 go.mod 声明的 Swaggo 版本。

.EXAMPLE
  .\scripts\api\swag.ps1
#>

$ErrorActionPreference = 'Stop'
$RepoRoot = (Resolve-Path (Join-Path $PSScriptRoot '..\..')).Path
Push-Location -LiteralPath $RepoRoot
try {
    & go run 'github.com/swaggo/swag/cmd/swag@v1.16.6' init `
        -g main.go `
        -d './cmd,./pkg/version,./internal/content/application,./internal/agent/application,./internal/identity/application,./internal/notification/contracts' `
        -o 'api/swagger/docs' `
        --parseInternal
    if ($LASTEXITCODE -ne 0) {
        exit $LASTEXITCODE
    }
}
finally {
    Pop-Location
}
