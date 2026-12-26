package user

import (
	"bytes"
	"encoding/base64"
	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/middleware"
	v1 "github.com/HappyLadySauceM/Knowledge-Core/cmd/app/types/api/v1"
	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/types/common"
	identity "github.com/HappyLadySauceM/Knowledge-Core/internal/identity/application"
	organization "github.com/HappyLadySauceM/Knowledge-Core/internal/organization/application"
	"github.com/gin-gonic/gin"
	"image/jpeg"
	"strconv"
	"strings"
	"time"
)

func cleanAvatar(raw string) (string, bool) {
	if raw == "" {
		return "", true
	}
	encoded, ok := strings.CutPrefix(raw, "data:image/jpeg;base64,")
	if !ok || len(encoded) > 131072 {
		return "", false
	}
	data, e := base64.StdEncoding.DecodeString(encoded)
	if e != nil {
		return "", false
	}
	cfg, e := jpeg.DecodeConfig(bytes.NewReader(data))
	if e != nil || cfg.Width != cfg.Height || cfg.Width < 1 || cfg.Width > 192 {
		return "", false
	}
	img, e := jpeg.Decode(bytes.NewReader(data))
	if e != nil {
		return "", false
	}
	var b bytes.Buffer
	if jpeg.Encode(&b, img, &jpeg.Options{Quality: 86}) != nil {
		return "", false
	}
	return "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(b.Bytes()), true
}

func profiles(api, auth *gin.RouterGroup, s *identity.Service, owners *organization.Service, limit *middleware.IdentityLimiter) {
	invalid := func(c *gin.Context) { common.Fail(c, common.NewBadRequest("invalid profile", nil)) }
	auth.GET("/users/me/profile", func(c *gin.Context) {
		p, _ := middleware.CurrentPrincipal(c)
		r, e := s.Reader(c.Request.Context(), p.UserID, false)
		common.Result(c, fail, readerResponse(r), e)
	})
	auth.PUT("/users/me/profile", limit.RateLimit("profile-write", 30, time.Minute, nil), func(c *gin.Context) {
		p, _ := middleware.CurrentPrincipal(c)
		var in v1.ProfileUpdateRequest
		if !common.DecodeJSON(c, &in) {
			return
		}
		info := identity.Profile{Bio: in.Info.Bio, BioVisibility: in.Info.BioVisibility, Website: in.Info.Website, WebsiteName: in.Info.WebsiteName, WebsiteVisibility: in.Info.WebsiteVisibility,
			Links: common.MapSlice(in.Info.Links, func(v v1.ProfileLink) identity.Social { return identity.Social(v) })}
		if !info.Validate() {
			invalid(c)
			return
		}
		common.Result(c, fail, nil, s.SaveProfile(c.Request.Context(), p.UserID, in.Version, &info, nil, in.DisplayName))
	})
	auth.POST("/users/me/avatar", limit.RateLimit("avatar-write", 10, time.Minute, nil), func(c *gin.Context) {
		p, _ := middleware.CurrentPrincipal(c)
		var in v1.AvatarRequest
		if !common.DecodeJSON(c, &in) {
			return
		}
		avatar, ok := cleanAvatar(in.Image)
		if !ok {
			invalid(c)
			return
		}
		common.Result(c, fail, nil, s.SaveProfile(c.Request.Context(), p.UserID, in.Version, nil, &avatar, nil))
	})
	pub := api.Group("/blog/users", middleware.NoStore())
	pub.GET("/:name", func(c *gin.Context) {
		viewer := ""
		if raw, e := c.Cookie(middleware.SessionCookie); e == nil && c.Query("view") != "public" {
			if u, _, e := s.InspectSession(c.Request.Context(), raw); e == nil && !u.MustChangePassword {
				viewer = u.ID
			}
		}
		r, e := s.PublicProfile(c.Request.Context(), c.Param("name"), viewer)
		common.Result(c, fail, v1.PublicProfileResponse{Username: r.Username, DisplayName: r.DisplayName, Avatar: r.Avatar, Bio: r.Bio, Website: r.Website, WebsiteName: r.WebsiteName, Links: common.MapSlice(r.Links, profileLink)}, e)
	})
	pub.GET("/:name/avatar", func(c *gin.Context) {
		r, e := s.PublicProfile(c.Request.Context(), c.Param("name"), "")
		if e != nil || r.Avatar == "" {
			c.AbortWithStatus(404)
			return
		}
		data, e := base64.StdEncoding.DecodeString(strings.TrimPrefix(r.Avatar, "data:image/jpeg;base64,"))
		if e != nil {
			c.AbortWithStatus(404)
			return
		}
		c.Data(200, "image/jpeg", data)
	})
	admin := auth.Group("/admin/users", middleware.SiteOwner(owners))
	admin.GET("", func(c *gin.Context) {
		offset, e := strconv.Atoi(c.DefaultQuery("offset", "0"))
		status := c.Query("status")
		if e != nil || offset < 0 || len(c.Query("q")) > 256 || (status != "" && status != "active" && status != "disabled") {
			invalid(c)
			return
		}
		result, e := s.Readers(c.Request.Context(), c.Query("q"), status, c.Query("sort") == "oldest", offset)
		common.Result(c, fail, v1.ReadersResponse{Rows: common.MapSlice(result.Rows, readerResponse), Total: result.Total, Registered: result.Registered, Disabled: result.Disabled}, e)
	})
	admin.GET("/:id", func(c *gin.Context) {
		r, e := s.Reader(c.Request.Context(), c.Param("id"), true)
		common.Result(c, fail, readerResponse(r), e)
	})
	for _, action := range []string{"edit", "disable", "enable", "logout-all", "reset-password"} {
		method, path := "POST", "/:id/"+action
		if action == "edit" {
			method, path = "PATCH", "/:id"
		}
		admin.Handle(method, path, limit.RateLimit("admin-reader-"+action, 30, time.Minute, nil), func(c *gin.Context) {
			p, _ := middleware.CurrentPrincipal(c)
			var in v1.ReaderEditRequest
			if action == "edit" && !common.DecodeJSON(c, &in) {
				return
			}
			link, e := s.ManageReader(c.Request.Context(), p.UserID, c.Param("id"), action, identity.ReaderEdit(in))
			common.Result(c, fail, v1.ReaderActionResponse{Link: link}, e)
		})
	}
}

func profileLink(v identity.Social) v1.ProfileLink { return v1.ProfileLink(v) }

func readerResponse(r identity.Reader) v1.ReaderResponse {
	p := r.Info
	return v1.ReaderResponse{ID: r.ID, Username: r.Username, Email: r.Email, DisplayName: r.DisplayName, Status: r.Status, CreatedAt: r.CreatedAt, LastLogin: r.LastLogin, Avatar: r.Avatar, Version: r.Version,
		Info: v1.ProfileFields{Bio: p.Bio, BioVisibility: p.BioVisibility, Website: p.Website, WebsiteName: p.WebsiteName, WebsiteVisibility: p.WebsiteVisibility, Links: common.MapSlice(p.Links, profileLink)}}
}
