// Package organization exposes HTTP endpoints for organizations, membership, and departments.
// Package organization 为组织、成员关系和部门提供 HTTP 端点。
package organization

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/middleware"
	v1 "github.com/HappyLadySauceM/Knowledge-Core/cmd/app/types/api/v1"
	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/types/common"
	idapp "github.com/HappyLadySauceM/Knowledge-Core/internal/identity/application"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/organization/application"

	"github.com/HappyLadySauceM/Knowledge-Core/pkg/config"
	"github.com/gin-gonic/gin"
)

// Register installs authenticated organization routes with tenant-scoped use cases.
// Register 使用组织范围内的用例注册已认证的组织路由。
func Register(engine *gin.Engine, service *application.Service, identity *idapp.Service, limiter *middleware.IdentityLimiter, cfg config.IdentityConfig) {
	if engine == nil || service == nil || identity == nil {
		return
	}
	api := engine.Group("/api/v1")
	auth := api.Group("")
	auth.Use(middleware.NoStore(), middleware.IdentityAuth(identity), middleware.SameOriginCSRF(cfg.WebBaseURL))
	auth.GET("/organizations", func(c *gin.Context) {
		p, _ := middleware.CurrentPrincipal(c)
		items, err := service.List(c.Request.Context(), p.UserID)
		if err != nil {
			fail(c, err)
			return
		}
		out := make([]v1.OrganizationResponse, 0, len(items))
		for _, v := range items {
			out = append(out, organizationResponse(v))
		}
		common.Success(c, out)
	})
	auth.POST("/organizations", func(c *gin.Context) {
		p, _ := middleware.CurrentPrincipal(c)
		var in v1.OrganizationRequest
		if !decode(c, &in) {
			return
		}
		v, err := service.Create(c.Request.Context(), application.CreateCommand{UserID: p.UserID, Name: in.Name})
		if err != nil {
			fail(c, err)
			return
		}
		common.Response(c, http.StatusCreated, "organization created", organizationResponse(v))
	})
	auth.POST("/organization-invitations/accept", func(c *gin.Context) {
		p, _ := middleware.CurrentPrincipal(c)
		var in v1.AcceptInvitationRequest
		if !decode(c, &in) {
			return
		}
		if err := service.Accept(c.Request.Context(), application.AcceptCommand{UserID: p.UserID, Token: in.Token}); err != nil {
			fail(c, err)
			return
		}
		common.Success(c, gin.H{"status": "invitation accepted"})
	})

	org := auth.Group("/organizations/:organization_id")
	org.GET("", func(c *gin.Context) {
		p, _ := middleware.CurrentPrincipal(c)
		v, err := service.Get(c.Request.Context(), application.OrganizationQuery{UserID: p.UserID, OrganizationID: c.Param("organization_id")})
		if err != nil {
			fail(c, err)
			return
		}
		common.Success(c, organizationResponse(v))
	})
	org.PATCH("", func(c *gin.Context) {
		p, _ := middleware.CurrentPrincipal(c)
		var in v1.OrganizationRequest
		if !decode(c, &in) {
			return
		}
		if err := service.Rename(c.Request.Context(), application.RenameCommand{ActorID: p.UserID, OrganizationID: c.Param("organization_id"), Name: in.Name}); err != nil {
			fail(c, err)
			return
		}
		common.Success(c, gin.H{"status": "organization updated"})
	})
	org.POST("/ownership/transfer", func(c *gin.Context) {
		p, _ := middleware.CurrentPrincipal(c)
		var in v1.OwnershipRequest
		if !decode(c, &in) {
			return
		}
		if err := service.Transfer(c.Request.Context(), application.TransferCommand{ActorID: p.UserID, OrganizationID: c.Param("organization_id"), MembershipID: in.MembershipID, AuthTime: p.AuthTime}); err != nil {
			fail(c, err)
			return
		}
		common.Success(c, gin.H{"status": "ownership transferred"})
	})
	org.GET("/members", func(c *gin.Context) {
		p, _ := middleware.CurrentPrincipal(c)
		offset, _ := strconv.Atoi(c.Query("offset"))
		limit, _ := strconv.Atoi(c.Query("limit"))
		items, total, err := service.Members(c.Request.Context(), application.MembersQuery{UserID: p.UserID, OrganizationID: c.Param("organization_id"), Offset: offset, Limit: limit})
		if err != nil {
			fail(c, err)
			return
		}
		out := make([]v1.MemberResponse, 0, len(items))
		for _, v := range items {
			out = append(out, memberResponse(v))
		}
		if limit < 1 || limit > 100 {
			limit = 50
		}
		if offset < 0 {
			offset = 0
		}
		common.Success(c, v1.Page[v1.MemberResponse]{Items: out, Total: total, Offset: offset, Limit: limit})
	})
	org.PATCH("/members/:membership_id", func(c *gin.Context) {
		p, _ := middleware.CurrentPrincipal(c)
		var in v1.MemberRequest
		if !decode(c, &in) {
			return
		}
		if err := service.UpdateMember(c.Request.Context(), application.MemberCommand{ActorID: p.UserID, OrganizationID: c.Param("organization_id"), MembershipID: c.Param("membership_id"), Role: in.Role, Status: in.Status}); err != nil {
			fail(c, err)
			return
		}
		common.Success(c, gin.H{"status": "membership updated"})
	})
	org.DELETE("/members/:membership_id", func(c *gin.Context) {
		p, _ := middleware.CurrentPrincipal(c)
		if err := service.RemoveMember(c.Request.Context(), application.RemoveMemberCommand{ActorID: p.UserID, OrganizationID: c.Param("organization_id"), MembershipID: c.Param("membership_id")}); err != nil {
			fail(c, err)
			return
		}
		common.Success(c, gin.H{"status": "membership removed"})
	})
	org.PUT("/members/:membership_id/departments", func(c *gin.Context) {
		p, _ := middleware.CurrentPrincipal(c)
		var in v1.MembershipDepartmentsRequest
		if !decode(c, &in) {
			return
		}
		if err := service.SetMemberDepartments(c.Request.Context(), application.AssignDepartmentsCommand{ActorID: p.UserID, OrganizationID: c.Param("organization_id"), MembershipID: c.Param("membership_id"), DepartmentIDs: in.DepartmentIDs, PrimaryDepartmentID: in.PrimaryDepartmentID}); err != nil {
			fail(c, err)
			return
		}
		common.Success(c, gin.H{"status": "departments updated"})
	})
	org.GET("/departments", func(c *gin.Context) {
		p, _ := middleware.CurrentPrincipal(c)
		items, err := service.Departments(c.Request.Context(), application.OrganizationQuery{UserID: p.UserID, OrganizationID: c.Param("organization_id")})
		if err != nil {
			fail(c, err)
			return
		}
		out := make([]v1.DepartmentResponse, 0, len(items))
		for _, v := range items {
			out = append(out, departmentResponse(v))
		}
		common.Success(c, out)
	})
	org.POST("/departments", func(c *gin.Context) {
		p, _ := middleware.CurrentPrincipal(c)
		var in v1.DepartmentRequest
		if !decode(c, &in) {
			return
		}
		v := application.DepartmentCommand{ActorID: p.UserID, OrganizationID: c.Param("organization_id"), ParentID: in.ParentID, Name: in.Name, SortOrder: in.SortOrder}
		if err := service.CreateDepartment(c.Request.Context(), v); err != nil {
			fail(c, err)
			return
		}
		common.Response(c, http.StatusCreated, "department created", gin.H{"status": "department created"})
	})
	org.PATCH("/departments/:department_id", func(c *gin.Context) {
		p, _ := middleware.CurrentPrincipal(c)
		var in v1.DepartmentRequest
		if !decode(c, &in) {
			return
		}
		v := application.DepartmentCommand{ActorID: p.UserID, DepartmentID: c.Param("department_id"), OrganizationID: c.Param("organization_id"), ParentID: in.ParentID, Name: in.Name, SortOrder: in.SortOrder}
		if err := service.UpdateDepartment(c.Request.Context(), v); err != nil {
			fail(c, err)
			return
		}
		common.Success(c, gin.H{"status": "department updated"})
	})
	org.DELETE("/departments/:department_id", func(c *gin.Context) {
		p, _ := middleware.CurrentPrincipal(c)
		if err := service.DeleteDepartment(c.Request.Context(), application.DeleteDepartmentCommand{ActorID: p.UserID, OrganizationID: c.Param("organization_id"), DepartmentID: c.Param("department_id")}); err != nil {
			fail(c, err)
			return
		}
		common.Success(c, gin.H{"status": "department deleted"})
	})
	org.GET("/invitations", func(c *gin.Context) {
		p, _ := middleware.CurrentPrincipal(c)
		items, err := service.Invitations(c.Request.Context(), application.OrganizationQuery{UserID: p.UserID, OrganizationID: c.Param("organization_id")})
		if err != nil {
			fail(c, err)
			return
		}
		out := make([]v1.InvitationResponse, 0, len(items))
		for _, v := range items {
			out = append(out, v1.InvitationResponse{ID: v.ID, Email: v.Email, Role: v.Role, ExpiresAt: v.ExpiresAt})
		}
		common.Success(c, out)
	})
	org.POST("/invitations",
		limiter.RateLimit("organization-invitations", 20, time.Hour, nil),
		limiter.RateLimit("organization-invitations-org", 20, time.Hour, func(c *gin.Context) string {
			return c.Param("organization_id")
		}),
		func(c *gin.Context) {
			p, _ := middleware.CurrentPrincipal(c)
			var in v1.InvitationRequest
			if !decode(c, &in) {
				return
			}
			if err := service.Invite(c.Request.Context(), application.InviteCommand{ActorID: p.UserID, OrganizationID: c.Param("organization_id"), Email: in.Email, Role: in.Role}); err != nil {
				fail(c, err)
				return
			}
			common.Response(c, http.StatusAccepted, "invitation queued", gin.H{"status": "invitation queued"})
		},
	)
	org.DELETE("/invitations/:invitation_id", func(c *gin.Context) {
		p, _ := middleware.CurrentPrincipal(c)
		if err := service.RevokeInvitation(c.Request.Context(), application.RevokeInvitationCommand{ActorID: p.UserID, OrganizationID: c.Param("organization_id"), InvitationID: c.Param("invitation_id")}); err != nil {
			fail(c, err)
			return
		}
		common.Success(c, gin.H{"status": "invitation revoked"})
	})
}

func decode(c *gin.Context, target any) bool {
	if !strings.HasPrefix(strings.ToLower(c.GetHeader("Content-Type")), "application/json") {
		common.Fail(c, common.NewBadRequest("JSON content type is required", nil))
		return false
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 64<<10)
	d := json.NewDecoder(c.Request.Body)
	d.DisallowUnknownFields()
	if err := d.Decode(target); err != nil {
		common.Fail(c, common.NewBadRequest("invalid request body", err))
		return false
	}
	if err := d.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		common.Fail(c, common.NewBadRequest("request must contain one JSON value", err))
		return false
	}
	return true
}
func organizationResponse(v application.Organization) v1.OrganizationResponse {
	return v1.OrganizationResponse{ID: v.ID, Name: v.Name, Role: v.Role}
}
func memberResponse(v application.Member) v1.MemberResponse {
	return v1.MemberResponse{ID: v.ID, UserID: v.UserID, Email: v.Email, DisplayName: v.DisplayName, Role: v.Role, Status: v.Status, DepartmentIDs: v.DepartmentIDs, PrimaryDepartmentID: v.PrimaryDepartmentID}
}
func departmentResponse(v application.Department) v1.DepartmentResponse {
	return v1.DepartmentResponse{ID: v.ID, ParentID: v.ParentID, Name: v.Name, SortOrder: v.SortOrder}
}
func fail(c *gin.Context, err error) {
	switch {
	case errors.Is(err, context.Canceled):
		common.Fail(c, &common.AppError{HTTPStatus: http.StatusRequestTimeout, Message: "request was canceled", Err: err})
	case errors.Is(err, context.DeadlineExceeded):
		common.Fail(c, &common.AppError{HTTPStatus: http.StatusGatewayTimeout, Message: "request deadline exceeded", Err: err})
	case errors.Is(err, application.ErrUnavailable):
		common.Fail(c, common.NewUnavailable("organization service is temporarily unavailable", err))
	case errors.Is(err, application.ErrInvalid):
		common.Fail(c, common.NewBadRequest("invalid organization input", err))
	case errors.Is(err, application.ErrForbidden):
		common.Fail(c, common.NewForbidden("organization permission denied", err))
	case errors.Is(err, application.ErrReauthenticationRequired):
		common.Fail(c, common.NewForbidden("recent authentication is required", err))
	case errors.Is(err, application.ErrNotFound):
		common.Fail(c, common.NewNotFound("organization resource not found", err))
	case errors.Is(err, application.ErrConflict):
		common.Fail(c, common.NewConflict("organization operation conflicts with current state", err))
	default:
		common.Fail(c, common.NewInternal("organization operation failed", err))
	}
}
