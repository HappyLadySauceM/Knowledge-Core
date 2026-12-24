# Build the Linux/amd64 API executable for the Docker image.
# 为 Docker 镜像构建 Linux/amd64 API 二进制文件。
param(
    [Parameter(Mandatory = $true)]
    [string]$Version
)

$ErrorActionPreference = 'Stop'
if ($Version -notmatch '^v(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)(-rc\.[1-9]\d*)?$') {
    throw "Invalid image version: $Version"
}

$RepoRoot = (Resolve-Path (Join-Path $PSScriptRoot '..\..')).Path
Push-Location -LiteralPath $RepoRoot
try {
    New-Item -ItemType Directory -Force -Path 'bin' | Out-Null
    $Commit = (& git rev-parse --short=7 HEAD).Trim()
    if ($LASTEXITCODE -ne 0) {
        throw 'Could not resolve the current Git commit.'
    }

    $env:CGO_ENABLED = '0'
    $env:GOOS = 'linux'
    $env:GOARCH = 'amd64'
    $BuildDate = (& git log -1 --format=%cI).Trim()
    $LdFlags = "-s -w -X github.com/HappyLadySauceM/Knowledge-Core/pkg/version.Version=$Version -X github.com/HappyLadySauceM/Knowledge-Core/pkg/version.Commit=$Commit -X github.com/HappyLadySauceM/Knowledge-Core/pkg/version.BuildDate=$BuildDate"
    & go build -trimpath -buildvcs=false "-ldflags=$LdFlags" -o 'bin/knowledge-core' './cmd'
    if ($LASTEXITCODE -ne 0) {
        throw 'Go build failed.'
    }
}
finally {
    Pop-Location
}
