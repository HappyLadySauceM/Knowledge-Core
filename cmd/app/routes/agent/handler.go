// Package agent exposes owner settings, public answers and scoped MCP tools.
// Package agent 提供站主设置、公开问答与按权限开放的 MCP 工具。
package agent

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/middleware"
	v1 "github.com/HappyLadySauceM/Knowledge-Core/cmd/app/types/api/v1"
	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/types/common"
	ai "github.com/HappyLadySauceM/Knowledge-Core/internal/agent/application"
	content "github.com/HappyLadySauceM/Knowledge-Core/internal/content/application"
	identity "github.com/HappyLadySauceM/Knowledge-Core/internal/identity/application"
	media "github.com/HappyLadySauceM/Knowledge-Core/internal/media/application"
	org "github.com/HappyLadySauceM/Knowledge-Core/internal/organization/application"
	"github.com/gin-gonic/gin"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type Services struct {
	AI      *ai.Service
	MCP     identity.MCPAccess
	Content *content.Service
	Media   *media.Service
}

func fail(c *gin.Context, e error) {
	switch {
	case errors.Is(e, ai.Invalid), errors.Is(e, identity.ErrMCP):
		common.Fail(c, common.NewBadRequest("请检查参数、模型地址和密钥配置", nil))
	case errors.Is(e, ai.Conflict):
		common.Fail(c, common.NewConflict("设置已更新，请重新打开", nil))
	case errors.Is(e, ai.Limited):
		common.Fail(c, common.NewTooManyRequests("调用已达上限，请稍后重试", nil))
	default:
		common.Fail(c, common.NewUnavailable("服务暂不可用，请检查配置或稍后重试", nil))
	}
}

func actor(c *gin.Context) string { p, _ := middleware.CurrentPrincipal(c); return p.UserID }

func callWindow(c *gin.Context) (int64, int, bool) {
	var q v1.CallWindow
	if c.ShouldBindQuery(&q) != nil {
		common.Fail(c, common.NewBadRequest("请检查统计周期和页码", nil))
		return 0, 0, false
	}
	return time.Now().UTC().Truncate(24*time.Hour).AddDate(0, 0, 1-q.Days).Unix(), (q.Page - 1) * 20, true
}

func (s Services) Register(engine *gin.Engine, origin string, owners *org.Service, limiter *middleware.IdentityLimiter) {
	if s.AI == nil || s.MCP.Auth == nil {
		return
	}
	admin := engine.Group("/api/v1/admin", middleware.NoStore(), middleware.IdentityAuth(s.MCP.Auth), middleware.SiteOwner(owners), middleware.SameOriginCSRF(origin))
	admin.GET("/calls", s.callReport)
	admin.GET("/ai/settings", func(c *gin.Context) {
		v, e := s.AI.Config(c.Request.Context())
		common.Result(c, fail, v1.AISettingsResponse{AISettings: v1.AISettings(v.Settings), HasKey: v.HasKey, Ready: v.Ready}, e)
	})
	admin.GET("/ai/usage", func(c *gin.Context) {
		rows, e := s.AI.Usage(c.Request.Context())
		common.Result(c, fail, common.MapSlice(rows, func(v ai.Usage) v1.AIUsageResponse { return v1.AIUsageResponse(v) }), e)
	})
	admin.PUT("/ai/settings", func(c *gin.Context) {
		var in v1.AISettingsRequest
		if common.DecodeJSON(c, &in) {
			common.Result(c, fail, nil, s.AI.Save(c.Request.Context(), modelInput(in)))
		}
	})
	admin.POST("/ai/test", func(c *gin.Context) {
		var in v1.AISettingsRequest
		if !common.DecodeJSON(c, &in) {
			return
		}
		now := time.Now()
		e := s.AI.Test(c.Request.Context(), modelInput(in))
		common.Result(c, fail, time.Since(now).Milliseconds(), e)
	})
	admin.POST("/ai/summary", func(c *gin.Context) {
		var in v1.SummaryRequest
		if !common.DecodeJSON(c, &in) {
			return
		}
		summary, e := s.AI.Summarize(c.Request.Context(), ai.Draft(in))
		common.Result(c, fail, summary, e)
	})
	st := s.MCP.Store
	admin.GET("/mcp/tokens", func(c *gin.Context) {
		ctx := c.Request.Context()
		v, e := st.Enabled(ctx)
		if e != nil {
			fail(c, e)
			return
		}
		rows, e := st.Tokens(ctx, actor(c))
		common.Result(c, fail, v1.MCPTokensResponse{Enabled: v, Tokens: common.MapSlice(rows, tokenResponse), Scopes: identity.MCPScopeNames}, e)
	})
	admin.PUT("/mcp", func(c *gin.Context) {
		var in v1.MCPSwitchRequest
		if common.DecodeJSON(c, &in) {
			common.Result(c, fail, nil, st.Switch(c.Request.Context(), in.Enabled))
		}
	})
	grant := func(c *gin.Context) {
		var in v1.MCPGrantRequest
		if common.DecodeJSON(c, &in) {
			v, e := s.MCP.Issue(c.Request.Context(), actor(c), c.Param("id"), identity.Grant(in))
			common.Result(c, fail, v, e)
		}
	}
	admin.POST("/mcp/tokens", grant)
	admin.PUT("/mcp/tokens/:id", grant)
	admin.DELETE("/mcp/tokens/:id", func(c *gin.Context) {
		common.Result(c, fail, nil, st.Revoke(c.Request.Context(), actor(c), c.Param("id")))
	})
	admin.GET("/mcp/logs", func(c *gin.Context) {
		rows, e := st.Logs(c.Request.Context(), time.Now().UTC().Truncate(24*time.Hour).AddDate(0, 0, -364).Unix(), "", 0, 100)
		if e == nil {
			e = s.resolveTitles(c, rows)
		}
		common.Result(c, fail, common.MapSlice(rows, logResponse), e)
	})
	admin.GET("/mcp/calls/:id/changes", func(c *gin.Context) {
		v, e := st.Changes(c.Request.Context(), c.Param("id"))
		common.Result(c, fail, common.MapSlice(v, func(x identity.MCPChange) v1.MCPChange { return v1.MCPChange(x) }), e)
	})
	admin.GET("/mcp/usage", func(c *gin.Context) {
		rows, e := st.Usage(c.Request.Context(), c.Query("token_id"))
		common.Result(c, fail, common.MapSlice(rows, func(x identity.MCPUsage) v1.MCPUsage { return v1.MCPUsage(x) }), e)
	})
	admin.GET("/mcp/calls", func(c *gin.Context) {
		if since, offset, ok := callWindow(c); ok {
			rows, e := st.Logs(c.Request.Context(), since, c.Query("token_id"), offset, 21)
			if e == nil {
				e = s.resolveTitles(c, rows)
			}
			common.Result(c, fail, v1.MCPCallsResponse{Rows: common.MapSlice(rows[:min(20, len(rows))], logResponse), More: len(rows) > 20}, e)
		}
	})
	admin.GET("/ai/calls", func(c *gin.Context) {
		if since, offset, ok := callWindow(c); ok {
			rows, e := s.AI.Calls(c.Request.Context(), since, offset)
			common.Result(c, fail, v1.AICallsResponse{Rows: common.MapSlice(rows[:min(20, len(rows))], func(x ai.Call) v1.AICallResponse { return v1.AICallResponse(x) }), More: len(rows) > 20}, e)
		}
	})
	engine.GET("/api/v1/blog/ai/config", middleware.NoStore(), func(c *gin.Context) {
		v, e := s.AI.Config(c.Request.Context())
		common.Success(c, v1.ChatConfigResponse{Enabled: e == nil && v.Ready && v.Chat && v.HasKey})
	})
	engine.POST("/api/v1/blog/ai/chat", middleware.NoStore(), middleware.SameOriginCSRF(origin), limiter.RateLimit("chat-source", 120, time.Minute, nil), s.chat)
	group := engine.Group("/api/v1/mcp", middleware.NoStore(), limiter.RateLimit("mcp-source", 300, time.Minute, nil), func(c *gin.Context) {
		if o := c.GetHeader("Origin"); o != "" && o != strings.TrimRight(origin, "/") {
			c.AbortWithStatus(403)
			return
		}
		raw, ok := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer ")
		if !ok {
			c.AbortWithStatus(401)
			return
		}
		t, e := s.MCP.Verify(c.Request.Context(), raw)
		if e != nil {
			c.AbortWithStatus(401)
			return
		}
		c.Set(middleware.PrincipalKey, middleware.Principal{UserID: t.Actor})
		c.Set("grant", t)
	}, middleware.SiteOwner(owners))
	serve := func(c *gin.Context) {
		access := &access{Services: s, t: c.MustGet("grant").(identity.MCPToken), site: c.GetString("site")}
		handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return access.server() }, &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true})
		handler.ServeHTTP(c.Writer, c.Request)
	}
	group.POST("", serve)
	group.GET("", serve)
	group.PUT("/uploads/:id/bytes", func(c *gin.Context) {
		a := access{Services: s, t: c.MustGet("grant").(identity.MCPToken), site: c.GetString("site")}
		if !a.t.Allows("media") || !a.validUpload(c.Param("id"), c.GetHeader("X-Upload-Proof")) {
			c.AbortWithStatus(403)
			return
		}
		d := a.beginAudit(c.Request.Context(), "upload_bytes", auditInput{ID: c.Param("id")})
		v, e := s.Media.UploadBytes(c.Request.Context(), a.t.Actor, a.site, c.Param("id"), c.Request.Body)
		a.audit(c.Request.Context(), d, v, e)
		common.Result(c, fail, v1.MCPAssetResponse(v), e)
	})
}

func (s Services) chat(c *gin.Context) {
	var q v1.ChatRequest
	if !common.DecodeJSON(c, &q) {
		return
	}
	cookie, _ := c.Cookie("__Host-kc_visitor")
	if len(cookie) != 26 {
		cookie = rand.Text()
		http.SetCookie(c.Writer, &http.Cookie{Name: "__Host-kc_visitor", Value: cookie, Secure: true, HttpOnly: true, Path: "/", SameSite: http.SameSiteLaxMode, MaxAge: 86400})
	}
	visitor := fmt.Sprintf("%x", sha256.Sum256([]byte(cookie)))
	send := func(v v1.ChatEvent) error {
		b, e := json.Marshal(v)
		if e != nil {
			return e
		}
		c.Header("Content-Type", "text/event-stream")
		c.Header("X-Accel-Buffering", "no")
		_, e = fmt.Fprintf(c.Writer, "data: %s\n\n", b)
		c.Writer.Flush()
		return e
	}
	question := ai.Question{Question: q.Question, Slug: q.Slug, History: common.MapSlice(q.History, func(m v1.ChatMessage) ai.Message { return ai.Message(m) })}
	refs, e := s.AI.Chat(c.Request.Context(), question, visitor, func(t string) error { return send(v1.ChatEvent{Text: &t}) })
	if e != nil {
		switch {
		case c.Writer.Written():
			_ = send(v1.ChatEvent{Error: "回答中断，请重试"})
		case errors.Is(e, ai.Invalid):
			common.Fail(c, common.NewBadRequest("请缩短问题或新建对话后重试。", nil))
		case errors.Is(e, ai.Limited):
			fail(c, e)
		default:
			common.Fail(c, common.NewUnavailable("站内问答暂时不可用，请稍后重试。", nil))
		}
		return
	}
	sources := common.MapSlice(refs, func(s ai.Source) v1.ChatSource { return v1.ChatSource(s) })
	_ = send(v1.ChatEvent{Sources: &sources})
}

func modelInput(v v1.AISettingsRequest) ai.Input {
	return ai.Input{Settings: ai.Settings(v.AISettings), Key: v.Key, Clear: v.Clear}
}
func tokenResponse(t identity.MCPToken) v1.MCPTokenResponse {
	return v1.MCPTokenResponse{ID: t.ID, Name: t.Name, Scopes: t.Scopes, Expires: t.Expires, LastUsed: t.LastUsed}
}
func logResponse(v identity.MCPLog) v1.MCPLog { return v1.MCPLog(v) }

// @Summary 读取脱敏模型配置
// @Tags agent
// @Security SessionCookie
// @Success 200 {object} common.BaseResponse{data=v1.AISettingsResponse}
// @Router /api/v1/admin/ai/settings [get]
func getAdminAiSettingsContract() {}

// @Summary 更新模型配置
// @Tags agent
// @Security SessionCookie
// @Param X-CSRF-Token header string true "CSRF token"
// @Accept json
// @Param body body v1.AISettingsRequest true "请求参数"
// @Success 200 {object} common.BaseResponse
// @Router /api/v1/admin/ai/settings [put]
func putAdminAiSettingsContract() {}

// @Summary 测试模型连接并返回毫秒数
// @Tags agent
// @Security SessionCookie
// @Param X-CSRF-Token header string true "CSRF token"
// @Accept json
// @Param body body v1.AISettingsRequest true "请求参数"
// @Success 200 {object} common.BaseResponse{data=int}
// @Router /api/v1/admin/ai/test [post]
func postAdminAiTestContract() {}

// @Summary 预览文章摘要
// @Tags agent
// @Security SessionCookie
// @Param X-CSRF-Token header string true "CSRF token"
// @Accept json
// @Param body body v1.SummaryRequest true "请求参数"
// @Success 200 {object} common.BaseResponse{data=string}
// @Router /api/v1/admin/ai/summary [post]
func postAdminAiSummaryContract() {}

// @Summary 查询模型用量
// @Tags agent
// @Security SessionCookie
// @Success 200 {object} common.BaseResponse{data=[]v1.AIUsageResponse}
// @Router /api/v1/admin/ai/usage [get]
func getAdminAiUsageContract() {}

// @Summary 公开问答开关
// @Tags agent
// @Success 200 {object} common.BaseResponse{data=v1.ChatConfigResponse}
// @Router /api/v1/blog/ai/config [get]
func getBlogAiConfigContract() {}

// @Summary 流式站内问答，返回文本片段和文章出处
// @Tags agent
// @Param X-CSRF-Token header string true "CSRF token"
// @Accept json
// @Param body body v1.ChatRequest true "请求参数"
// @Produce text/event-stream
// @Success 200 {object} v1.ChatEvent "SSE 每条 data 的 JSON 内容，依次为文本片段、最终来源或中断错误"
// @Router /api/v1/blog/ai/chat [post]
func postBlogAiChatContract() {}

// @Summary 启用或关闭 MCP 服务
// @Tags agent
// @Security SessionCookie
// @Param X-CSRF-Token header string true "CSRF token"
// @Accept json
// @Param body body v1.MCPSwitchRequest true "请求参数"
// @Success 200 {object} common.BaseResponse
// @Router /api/v1/admin/mcp [put]
func putAdminMcpContract() {}

// @Summary 列出访问令牌和权限
// @Tags agent
// @Security SessionCookie
// @Success 200 {object} common.BaseResponse{data=v1.MCPTokensResponse}
// @Router /api/v1/admin/mcp/tokens [get]
func getAdminMcpTokensContract() {}

// @Summary 签发访问令牌，仅返回一次
// @Tags agent
// @Security SessionCookie
// @Param X-CSRF-Token header string true "CSRF token"
// @Accept json
// @Param body body v1.MCPGrantRequest true "请求参数"
// @Success 200 {object} common.BaseResponse{data=string}
// @Router /api/v1/admin/mcp/tokens [post]
func postAdminMcpTokensContract() {}

// @Summary 修改权限或轮换令牌
// @Tags agent
// @Security SessionCookie
// @Param X-CSRF-Token header string true "CSRF token"
// @Param id path string true "资源标识"
// @Accept json
// @Param body body v1.MCPGrantRequest true "请求参数"
// @Success 200 {object} common.BaseResponse{data=string}
// @Router /api/v1/admin/mcp/tokens/{id} [put]
func putAdminMcpTokensContract() {}

// @Summary 撤销令牌
// @Tags agent
// @Security SessionCookie
// @Param X-CSRF-Token header string true "CSRF token"
// @Param id path string true "资源标识"
// @Success 200 {object} common.BaseResponse
// @Router /api/v1/admin/mcp/tokens/{id} [delete]
func deleteAdminMcpTokensContract() {}

// @Summary 查询 AI 调用明细
// @Tags agent
// @Security SessionCookie
// @Param days query int false "最近 UTC 自然日数（1-365）"
// @Param page query int false "页码，每页 20 条"
// @Success 200 {object} common.BaseResponse{data=v1.AICallsResponse}
// @Router /api/v1/admin/ai/calls [get]
func getAdminAiCallsContract() {}

// @Summary 查询 MCP 调用变更
// @Tags agent
// @Security SessionCookie
// @Param id path string true "调用 ID"
// @Success 200 {object} common.BaseResponse{data=[]v1.MCPChange}
// @Router /api/v1/admin/mcp/calls/{id}/changes [get]
func getAdminMcpChangesContract() {}

// @Summary 查询 MCP 调用明细
// @Tags agent
// @Security SessionCookie
// @Param days query int false "最近 UTC 自然日数（1-365）"
// @Param page query int false "页码，每页 20 条"
// @Param token_id query string false "密钥 ID"
// @Success 200 {object} common.BaseResponse{data=v1.MCPCallsResponse}
// @Router /api/v1/admin/mcp/calls [get]
func getAdminMcpCallsContract() {}

// @Summary 查询最近一年 MCP 每日用量
// @Tags agent
// @Security SessionCookie
// @Param token_id query string false "密钥 ID"
// @Success 200 {object} common.BaseResponse{data=[]v1.MCPUsage}
// @Router /api/v1/admin/mcp/usage [get]
func getAdminMcpUsageContract() {}

// @Summary 查询最近 MCP 调用记录
// @Tags agent
// @Security SessionCookie
// @Success 200 {object} common.BaseResponse{data=[]v1.MCPLog}
// @Router /api/v1/admin/mcp/logs [get]
func getAdminMcpLogsContract() {}

// @Summary MCP Streamable HTTP 无状态 JSON-RPC 调用
// @Tags agent
// @Security MCPBearer
// @Accept json
// @Param body body object true "请求参数"
// @Success 200 {object} object "JSON-RPC"
// @Router /api/v1/mcp [post]
func postMcpContract() {}

// @Summary 无状态 MCP 不提供独立事件流
// @Tags agent
// @Security MCPBearer
// @Failure 405 {string} string "Method Not Allowed"
// @Router /api/v1/mcp [get]
func getMcpContract() {}

// @Summary 上传 MCP 文件原始字节
// @Tags agent
// @Security MCPBearer
// @Param id path string true "资源标识"
// @Param X-Upload-Proof header string true "上传凭证"
// @Accept application/octet-stream
// @Param body body string true "原始文件字节"
// @Success 200 {object} common.BaseResponse{data=v1.MCPAssetResponse}
// @Router /api/v1/mcp/uploads/{id}/bytes [put]
func putMcpUploadsBytesContract() {}

// callReport returns the filtered audit timeline and its statistics.
// callReport 返回筛选后的审计时间线和统计。
// @Summary 查询调用监控与审计
// @Tags agent
// @Security SessionCookie
// @Param start query string true "UTC 起始日期，MCP 可传 YYYY-MM-DDTHH:mm:ssZ"
// @Param end query string true "UTC 结束日期（含），格式同 start"
// @Param filter query v1.CallFilter false "联动筛选"
// @Success 200 {object} common.BaseResponse{data=v1.CallReportResponse}
// @Router /api/v1/admin/calls [get]
func (s Services) callReport(c *gin.Context) {
	var filter v1.CallFilter
	layout, step := time.DateOnly, 24*time.Hour
	precise := len(c.Query("start")) > len(time.DateOnly)
	if precise {
		layout, step = "2006-01-02T15:04:05Z", time.Second
	}
	start, e1 := time.Parse(layout, c.Query("start"))
	last, e2 := time.Parse(layout, c.Query("end"))
	today := time.Now().UTC().Truncate(24 * time.Hour)
	oldest := today.AddDate(0, 0, -364)
	end := last.Add(step)
	if e1 != nil || e2 != nil || start.Nanosecond() != 0 || last.Nanosecond() != 0 ||
		start.Before(oldest) || end.After(today.AddDate(0, 0, 1)) || last.Before(start) ||
		c.ShouldBindQuery(&filter) != nil || (precise && filter.Source != "MCP") {
		common.Fail(c, common.NewBadRequest("请检查日期和筛选条件", nil))
		return
	}
	from := start.Add(-end.Sub(start))
	if precise || from.Before(oldest) {
		from = start
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 20*time.Second)
	defer cancel()
	report, err := s.AI.ReportCalls(ctx, from.Unix(), start.Unix(), end.Unix(), ai.Filter(filter), func(visit func(ai.Event)) error {
		return s.MCP.Store.VisitLogs(ctx, from.Unix(), end.Unix(), func(l identity.MCPLog) {
			visit(ai.Event{ID: l.ID, Source: "MCP", Name: l.Name, TokenID: l.TokenID, Created: l.Created, Success: l.Success, Operation: l.Operation, Target: l.Target, TargetName: l.TargetName, Failure: l.Failure, DurationMS: l.DurationMS, Impact: l.Impact, Added: l.Added, Removed: l.Removed})
		})
	})
	if err != nil {
		fail(c, err)
		return
	}
	var missing []identity.MCPLog
	for _, v := range report.Rows {
		if v.Source == "MCP" && v.TargetName == "" && v.Target != "" {
			missing = append(missing, identity.MCPLog{ID: v.ID, Operation: v.Operation, Target: v.Target})
		}
	}
	if err = s.resolveTitles(c, missing); err != nil {
		fail(c, err)
		return
	}
	for _, l := range missing {
		for i, v := range report.Rows {
			if v.ID == l.ID {
				report.Rows[i].TargetName = l.TargetName
			}
		}
	}
	common.Result(c, fail, reportResponse(report), nil)
}
