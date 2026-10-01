// Package v1 contains stable versioned response types for the public API.
// Package v1 保存稳定且带版本号的公开 API 响应类型。
package v1

// VersionResponse returns public build metadata without deployment secrets.
// VersionResponse 返回公开构建信息，不包含部署密钥。
type VersionResponse struct {
	Name      string `json:"name"`
	Version   string `json:"version"`
	Commit    string `json:"commit"`
	BuildDate string `json:"build_date"`
	GoVersion string `json:"go_version"`
}

// HealthResponse reports the public status of one server health probe.
// HealthResponse 返回服务器健康探针的公开状态。
type HealthResponse struct {
	Status string `json:"status" enums:"alive,ready" example:"ready"`
}
