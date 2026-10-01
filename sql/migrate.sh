#!/usr/bin/env bash
# Apply pending SQL migrations using the current runtime environment and config.
# 使用当前运行环境与配置应用待执行的 SQL 迁移。
set -euo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "${SCRIPT_DIR}/.." && pwd)"
cd "${REPO_ROOT}"
exec go run ./sql/migrate "$@"
