// Package common provides safe, consistent HTTP responses for API handlers.
// Package common 为 API 处理器提供统一且安全的 HTTP 响应。
package common

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"

	"github.com/gin-gonic/gin"
)

// BaseResponse is the JSON envelope returned by every application endpoint.
// BaseResponse 是应用端点统一返回的 JSON 外层结构。
type BaseResponse struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data"`
}

// AppError pairs a safe public message with an optional private diagnostic cause.
// AppError 将安全的对外信息与可选的内部诊断原因关联起来。
//
// HTTPStatus and Message define the public response; Err is private and is never included in Error().
// HTTPStatus 和 Message 定义对外响应；Err 仅供内部使用，Error() 不会返回该内容。
type AppError struct {
	HTTPStatus int
	Message    string
	Err        error
}

// Error returns only the public message and never includes a wrapped diagnostic cause.
// Error 只返回对外信息，绝不包含内部诊断原因。
//
// Returns the client-facing message without changing the error.
// 返回面向客户端的信息，不会修改错误值。
func (appErr *AppError) Error() string { return appErr.Message }

// Unwrap returns the private cause for internal error inspection.
// Unwrap 返回仅供内部检查的错误原因。
//
// Returns Err so errors.Is and errors.As can inspect private diagnostics.
// 返回 Err，供 errors.Is 和 errors.As 在内部检查诊断原因。
func (appErr *AppError) Unwrap() error {
	if appErr == nil {
		return nil
	}
	return appErr.Err
}

// NewBadRequest returns a safe 400 error from a public message and optional private cause.
// NewBadRequest 根据对外信息和可选的内部原因返回安全的 400 错误。
func NewBadRequest(message string, err error) *AppError {
	return newError(http.StatusBadRequest, message, err)
}

// NewUnauthorized returns a safe 401 error from a public message and optional private cause.
// NewUnauthorized 根据对外信息和可选的内部原因返回安全的 401 错误。
func NewUnauthorized(message string, err error) *AppError {
	return newError(http.StatusUnauthorized, message, err)
}

// NewForbidden returns a safe 403 error from a public message and optional private cause.
// NewForbidden 根据对外信息和可选的内部原因返回安全的 403 错误。
func NewForbidden(message string, err error) *AppError {
	return newError(http.StatusForbidden, message, err)
}

// NewNotFound returns a safe 404 error from a public message and optional private cause.
// NewNotFound 根据对外信息和可选的内部原因返回安全的 404 错误。
func NewNotFound(message string, err error) *AppError {
	return newError(http.StatusNotFound, message, err)
}

// NewMethodNotAllowed returns a safe 405 error from a public message and optional private cause.
// NewMethodNotAllowed 根据对外信息和可选的内部原因返回安全的 405 错误。
func NewMethodNotAllowed(message string, err error) *AppError {
	return newError(http.StatusMethodNotAllowed, message, err)
}

// NewTooLarge returns a safe 413 error from a public message and optional private cause.
// NewTooLarge 根据对外信息和可选的内部原因返回安全的 413 错误。
func NewTooLarge(message string, err error) *AppError {
	return newError(http.StatusRequestEntityTooLarge, message, err)
}

// NewConflict returns a safe 409 error from a public message and optional private cause.
// NewConflict 根据对外信息和可选的内部原因返回安全的 409 错误。
func NewConflict(message string, err error) *AppError {
	return newError(http.StatusConflict, message, err)
}

// NewUnavailable returns a safe 503 error from a public message and optional private cause.
// NewUnavailable 根据对外信息和可选的内部原因返回安全的 503 错误。
func NewUnavailable(message string, err error) *AppError {
	return newError(http.StatusServiceUnavailable, message, err)
}

// NewTooManyRequests returns a safe 429 error for bounded request admission.
// NewTooManyRequests 返回用于限制请求频率的安全 429 错误。
func NewTooManyRequests(message string, err error) *AppError {
	return newError(http.StatusTooManyRequests, message, err)
}

// NewInternal returns a safe 500 error with an optional private diagnostic cause.
// NewInternal 返回带有可选内部诊断原因的安全 500 错误。
//
// Parameters contain the public message and internal cause. An empty message becomes "internal server error".
// 参数为对外信息和内部原因；空信息会替换为“internal server error”。
func NewInternal(message string, err error) *AppError {
	if message == "" {
		message = "internal server error"
	}
	return newError(http.StatusInternalServerError, message, err)
}

// Success writes a successful response using the same envelope as failures.
// Success 使用与错误相同的外层结构写入成功响应。
//
// Parameters contain the Gin context and response data. The response uses HTTP 200 and the common JSON envelope.
// 参数为 Gin 上下文和响应数据；返回 HTTP 200 以及统一的 JSON 外层结构。
func Success(c *gin.Context, data any) { Response(c, http.StatusOK, "success", data) }

// Fail logs an internal-only cause through Gin middleware and returns a safe error envelope.
// Fail 通过 Gin 中间件记录仅供内部使用的原因并返回安全的错误外层结构。
//
// Parameters contain the Gin context and an application or unexpected internal error. Wrapped causes are never serialized.
// 参数为 Gin 上下文和应用错误或未知内部错误；附带原因绝不会序列化到响应中。
func Fail(c *gin.Context, err error) {
	status, message := publicError(err)
	if err != nil {
		// Error returns the registered Gin error object, not a failure to record it.
		// Error 返回已登记的 Gin 错误对象，并非登记失败。
		c.Error(err)
	}
	Response(c, status, message, nil)
}

// Response writes the application's documented JSON envelope with code equal to the HTTP status.
// Response 写入应用约定的 JSON 外层结构，并将 code 设置为实际 HTTP 状态码。
//
// Parameters contain the Gin context, an HTTP status, a safe public message, and serializable data.
// 参数为 Gin 上下文、HTTP 状态码、安全的对外信息与可序列化数据。
func Response(c *gin.Context, status int, message string, data any) {
	c.JSON(status, BaseResponse{Code: status, Message: message, Data: data})
}

// StatusAndMessage extracts a safe client-facing status and message from an error.
// StatusAndMessage 从错误中提取安全的 HTTP 状态码和对外信息。
//
// Returns the status/message from an AppError or a generic 500 for unknown errors.
// 对已知 AppError 返回指定状态与信息；未知错误返回通用 500 信息。
func StatusAndMessage(err error) (int, string) { return publicError(err) }

// ErrorMessage returns the public message for structured logs.
// ErrorMessage 返回适用于结构化日志的安全对外信息。
//
// Parameters contain an error; returns only its safe public message.
// 参数为错误值；返回值仅包含安全的对外信息。
func ErrorMessage(err error) string {
	_, message := publicError(err)
	return message
}

// newError attaches a private cause without exposing it in the public message.
// newError 关联仅供内部使用的原因，不向外暴露该原因。
func newError(status int, message string, err error) *AppError {
	return &AppError{HTTPStatus: status, Message: message, Err: err}
}

// publicError hides all unexpected internal errors behind a generic 500 response.
// publicError 将所有未知内部错误隐藏在通用的 500 响应之后。
func publicError(err error) (int, string) {
	var appErr *AppError
	if errors.As(err, &appErr) && appErr != nil && appErr.HTTPStatus >= 400 && appErr.HTTPStatus <= 599 && appErr.Message != "" {
		return appErr.HTTPStatus, appErr.Message
	}
	return http.StatusInternalServerError, "internal server error"
}

// IdentityBodyLimit bounds identity and organization JSON commands in bytes.
// IdentityBodyLimit 以字节为单位限制身份和组织 JSON 命令的大小。
const IdentityBodyLimit int64 = 64 << 10

// DecodeJSON reads exactly one JSON command, rejecting unknown fields and oversized bodies.
// DecodeJSON 读取且只读取一个 JSON 命令，拒绝未知字段和超大正文。
func DecodeJSON(c *gin.Context, target any) bool {
	return DecodeBoundedJSON(c, target, IdentityBodyLimit)
}

// DecodeBoundedJSON applies the same strict decoder with an endpoint-specific limit.
// DecodeBoundedJSON 为独立大小限制的接口复用严格解码规则。
func DecodeBoundedJSON(c *gin.Context, target any, limit int64) bool {
	mediaType, _, err := mime.ParseMediaType(c.GetHeader("Content-Type"))
	if err != nil || mediaType != "application/json" {
		Fail(c, NewBadRequest("JSON content type is required", err))
		return false
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, limit)
	decoder := json.NewDecoder(c.Request.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		decodeFailure(c, err)
		return false
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		if err == nil {
			err = errors.New("multiple JSON values")
		}
		decodeFailure(c, err)
		return false
	}
	return true
}
func decodeFailure(c *gin.Context, err error) {
	if FailCommon(c, err) {
		return
	}
	var sizeError *http.MaxBytesError
	if errors.As(err, &sizeError) {
		Fail(c, NewTooLarge("request body exceeds the allowed limit", err))
		return
	}
	Fail(c, NewBadRequest("invalid request body", err))
}

// FailCommon handles transport errors and existing public errors without business dependencies.
// FailCommon 处理传输错误及已有公开错误，不依赖业务上下文。
func FailCommon(c *gin.Context, err error) bool {
	var appError *AppError
	switch {
	case errors.Is(err, context.Canceled):
		Fail(c, &AppError{HTTPStatus: http.StatusRequestTimeout, Message: "request was canceled", Err: err})
	case errors.Is(err, context.DeadlineExceeded):
		Fail(c, &AppError{HTTPStatus: http.StatusGatewayTimeout, Message: "request deadline exceeded", Err: err})
	case errors.As(err, &appError) && appError != nil:
		Fail(c, err)
	default:
		return false
	}
	return true
}

// Result sends the mapped data or delegates error translation to the route.
// Result 返回已转换的数据，或由路由处理错误映射。
func Result(c *gin.Context, fail func(*gin.Context, error), data any, err error) {
	if err != nil {
		fail(c, err)
		return
	}
	Success(c, data)
}

// MapSlice converts elements without changing null to an empty JSON array.
// MapSlice 转换元素，并保留 JSON 中 null 与空数组的区别。
func MapSlice[A, B any](rows []A, convert func(A) B) []B {
	if rows == nil {
		return nil
	}
	out := make([]B, len(rows))
	for i, v := range rows {
		out[i] = convert(v)
	}
	return out
}
