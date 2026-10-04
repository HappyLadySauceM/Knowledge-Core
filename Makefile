.DEFAULT_GOAL := help

CONFIG ?= configs/config.yaml
IMAGE ?= knowledge-core
IMAGE_VERSION = $(shell go run ./tools/imageversion)

ifeq ($(OS),Windows_NT)
API_DOCS_COMMAND = powershell -NoProfile -ExecutionPolicy Bypass -File ./scripts/api/swag.ps1
BINARY_BUILD_COMMAND = powershell -NoProfile -ExecutionPolicy Bypass -File ./scripts/build/build-binary.ps1 -Version "$(IMAGE_VERSION)"
else
API_DOCS_COMMAND = bash ./scripts/api/swag.sh
BINARY_BUILD_COMMAND = bash ./scripts/build/build-binary.sh "$(IMAGE_VERSION)"
endif

.PHONY: api binary build fmt help image run test tidy verify vet

# Generate API documentation.
# 生成 API 文档。
api:
	$(API_DOCS_COMMAND)

# Build the Linux/amd64 executable used by the runtime image.
# 构建运行镜像使用的 Linux/amd64 二进制文件。
binary:
	$(BINARY_BUILD_COMMAND)

# Build the local Docker image after compiling its executable.
# 先编译二进制文件，再构建本地 Docker 镜像。
build: image

# Package the prebuilt executable into a versioned local Docker image.
# 将预编译二进制打包为带版本号的本地 Docker 镜像。
image: binary
	docker build --platform=linux/amd64 --build-arg APP_VERSION="$(IMAGE_VERSION)" -t "$(IMAGE):$(IMAGE_VERSION)" .

# Format Go source files with gofmt.
# 使用 gofmt 格式化 Go 源文件。
fmt:
	go fmt ./...

# Show common development commands.
# 显示常用开发命令。
help:
	@echo api      Generate API documentation / 生成 API 文档
	@echo binary   Build Linux/amd64 executable / 构建 Linux/amd64 二进制
	@echo build    Build binary and Docker image / 构建二进制和 Docker 镜像
	@echo fmt      Format Go source files / 格式化 Go 源文件
	@echo image    Package a versioned Docker image / 打包带版本号的 Docker 镜像
	@echo run      Run the API server / 运行 API 服务
	@echo test     Run Go tests / 运行 Go 测试
	@echo tidy     Tidy Go modules / 整理 Go 模块依赖
	@echo verify   Generate API docs and run quality checks / 生成 API 文档并执行质量检查
	@echo vet      Run go vet / 执行 go vet

# Run the API server with the selected configuration file.
# 使用指定配置文件运行 API 服务。
run:
	go run ./cmd --config "$(CONFIG)"

# Run all Go tests.
# 运行全部 Go 测试。
test:
	go test ./...

# Tidy Go module dependencies.
# 整理 Go 模块依赖。
tidy:
	go mod tidy

# Generate API docs first, then run quality checks in order.
# 先生成 API 文档，再依次执行质量检查。
verify: api
	go mod tidy
	go vet ./...
	go test ./...
	go fmt ./...

# Run go vet on all Go packages.
# 对全部 Go 包执行 go vet。
vet:
	go vet ./...
