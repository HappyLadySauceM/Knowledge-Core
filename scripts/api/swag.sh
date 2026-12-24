#!/usr/bin/env bash
# Regenerate Swagger / OpenAPI artifacts for the Gin API.
# 重新生成 Gin API 的 Swagger / OpenAPI 文档。
#
# Safe to run from any working directory; resolve the repository root from this script.
# 可从任意目录运行；根据本脚本位置定位仓库根目录。
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "${SCRIPT_DIR}/../.." && pwd)"
cd "${REPO_ROOT}"

go run github.com/swaggo/swag/cmd/swag@v1.16.6 init \
  -g main.go \
  -d ./cmd,./pkg/version,./internal/content/application,./internal/agent/application,./internal/identity/application,./internal/notification/contracts \
  -o api/swagger/docs \
  --parseInternal
