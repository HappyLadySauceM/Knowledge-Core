// Package version exposes build metadata embedded in the API binary.
// Package version 提供注入到 API 二进制文件中的构建信息。
package version

import "runtime"

// Build metadata may be supplied through Go linker flags when building an image.
// 构建镜像时可以通过 Go 链接器参数设置构建信息。
var (
	Version   = "v0.1.0"
	Commit    = "unknown"
	BuildDate = "unknown"
)

// Info describes the running server without exposing deployment configuration.
// Info 描述当前服务版本，且不暴露部署配置。
type Info struct {
	Name      string `json:"name"`
	Version   string `json:"version"`
	Commit    string `json:"commit"`
	BuildDate string `json:"build_date"`
	GoVersion string `json:"go_version"`
}

// Current returns public, non-secret build information for the API response.
// Current 返回可供 API 使用的非敏感构建信息。
//
// It takes no arguments and returns the binary's linker-injected version, commit, date, and Go runtime.
// 无需参数；返回二进制版本、提交号、构建日期和 Go 运行时版本。
func Current() Info {
	return Info{Name: "Knowledge-Core", Version: Version, Commit: Commit, BuildDate: BuildDate, GoVersion: runtime.Version()}
}
