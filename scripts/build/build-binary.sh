#!/usr/bin/env bash
# Build the Linux/amd64 API executable for the Docker image.
# 为 Docker 镜像构建 Linux/amd64 API 二进制文件。
set -euo pipefail

VERSION="${1:-}"
if [[ ! "${VERSION}" =~ ^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-rc\.[1-9][0-9]*)?$ ]]; then
  echo "invalid image version: ${VERSION}" >&2
  exit 1
fi

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "${SCRIPT_DIR}/../.." && pwd)"
cd "${REPO_ROOT}"

mkdir -p bin
COMMIT="$(git rev-parse --short=7 HEAD)"
BUILD_DATE="$(git log -1 --format=%cI)"
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -buildvcs=false \
  -ldflags="-s -w -X github.com/HappyLadySauceM/Knowledge-Core/pkg/version.Version=${VERSION} -X github.com/HappyLadySauceM/Knowledge-Core/pkg/version.Commit=${COMMIT} -X github.com/HappyLadySauceM/Knowledge-Core/pkg/version.BuildDate=${BUILD_DATE}" \
  -o bin/knowledge-core ./cmd
