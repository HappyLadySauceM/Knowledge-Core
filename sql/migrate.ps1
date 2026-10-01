#Requires -Version 5.1
<#
.SYNOPSIS
  Apply pending Knowledge-Core SQL migrations.

.DESCRIPTION
  Runs the migration CLI from the repository root and forwards every supplied argument.
  在仓库根目录运行迁移 CLI，并转发所有调用者提供的参数。

.EXAMPLE
  .\sql\migrate.ps1 -config configs/config.yaml
#>

$ErrorActionPreference = 'Stop'
$RepoRoot = (Resolve-Path (Join-Path $PSScriptRoot '..')).Path
Push-Location -LiteralPath $RepoRoot
try {
    $GoArgs = @('run', './sql/migrate') + $args
    & go @GoArgs
    $ExitCode = $LASTEXITCODE
    Pop-Location
    exit $ExitCode
}
catch {
    Pop-Location
    throw
}
