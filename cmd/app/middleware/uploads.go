package middleware

import (
	"github.com/gin-gonic/gin"
	"net/http"
	"time"
)

// UploadPolicy overrides only the registered raw-byte upload route, never JSON requests or caller-selected paths.
// UploadPolicy 仅覆盖已注册的原始字节上传路由，不扩大 JSON 请求或调用方自选路径的限制。
type UploadPolicy struct {
	MaxBytes int64
	Timeout  time.Duration
}

func isUpload(c *gin.Context) bool {
	return c.Request.Method == http.MethodPut && (c.FullPath() == "/api/v1/organizations/:organization_id/uploads/:upload_id/bytes" || c.FullPath() == "/api/v1/mcp/uploads/:id/bytes" || c.FullPath() == "/api/v1/admin/uploads/:upload_id/bytes")
}
