package common

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

// TestAppErrorHidesPrivateCause verifies internal database details never appear in public errors.
// TestAppErrorHidesPrivateCause 验证内部数据库错误不会出现在公开错误信息中。
func TestAppErrorHidesPrivateCause(t *testing.T) {
	secret := "db-password-must-stay-private"
	appErr := NewInternal("internal server error", errors.New(secret))
	if strings.Contains(appErr.Error(), secret) || !errors.Is(appErr, appErr.Err) {
		t.Fatal("public error disclosed its internal cause or lost error unwrapping")
	}
	status, message := StatusAndMessage(appErr)
	if status != http.StatusInternalServerError || message != "internal server error" {
		t.Fatalf("public error = %d %q", status, message)
	}
}

// TestFailWritesTheRealHTTPStatusAndSharedEnvelope keeps the public contract consistent.
// TestFailWritesTheRealHTTPStatusAndSharedEnvelope 验证错误状态码和统一响应外层结构一致。
func TestFailWritesTheRealHTTPStatusAndSharedEnvelope(t *testing.T) {
	engine := gin.New()
	engine.GET("/missing", func(c *gin.Context) {
		Fail(c, NewNotFound("route not found", nil))
	})
	recorder := httptest.NewRecorder()
	engine.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/missing", nil))
	if recorder.Code != http.StatusNotFound || !strings.Contains(recorder.Body.String(), `"code":404`) ||
		!strings.Contains(recorder.Body.String(), `"message":"route not found"`) {
		t.Fatalf("unexpected error response: status=%d body=%s", recorder.Code, recorder.Body.String())
	}
}

// TestUnknownErrorsUseGenericPublicMessages prevents accidental internal-error serialization.
// TestUnknownErrorsUseGenericPublicMessages 防止意外序列化未知内部错误。
func TestUnknownErrorsUseGenericPublicMessages(t *testing.T) {
	secret := errors.New("connection string contains a password")
	var nilAppError *AppError
	for name, err := range map[string]error{
		"unknown":     secret,
		"typed-nil":   nilAppError,
		"wrapped-nil": errors.Join(secret, nilAppError),
	} {
		t.Run(name, func(t *testing.T) {
			status, message := StatusAndMessage(err)
			if status != http.StatusInternalServerError || message != "internal server error" {
				t.Fatalf("unexpected unknown error response: %d %q", status, message)
			}
			recorder := httptest.NewRecorder()
			ctx, _ := gin.CreateTestContext(recorder)
			Fail(ctx, err)
			if recorder.Code != http.StatusInternalServerError || strings.Contains(recorder.Body.String(), secret.Error()) {
				t.Fatalf("unsafe error response: status=%d body=%s", recorder.Code, recorder.Body.String())
			}
		})
	}
}

func TestDecodeJSONBoundaries(t *testing.T) {
	for _, test := range []struct {
		name, body, content string
		want                int
	}{{"valid", `{"name":"value"}`, "application/json; charset=utf-8", 200}, {"unknown", `{"secret":true}`, "application/json", 400}, {"multiple", `{} {}`, "application/json", 400}, {"malformed", `{`, "application/json", 400}, {"wrong type", `{}`, "application/json-invalid", 400}, {"large", `{"name":"` + strings.Repeat("x", int(IdentityBodyLimit)) + `"}`, "application/json", 413}} {
		t.Run(test.name, func(t *testing.T) {
			engine := gin.New()
			engine.POST("/", func(c *gin.Context) {
				var command struct {
					Name string `json:"name"`
				}
				if DecodeJSON(c, &command) {
					Success(c, command)
				}
			})
			request := httptest.NewRequest("POST", "/", strings.NewReader(test.body))
			request.Header.Set("Content-Type", test.content)
			response := httptest.NewRecorder()
			engine.ServeHTTP(response, request)
			if response.Code != test.want {
				t.Fatalf("status %d: %s", response.Code, response.Body.String())
			}
		})
	}
}
