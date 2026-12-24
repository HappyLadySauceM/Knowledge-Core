package user

import (
	"bytes"
	"encoding/base64"
	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/middleware"
	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/types/common"
	identity "github.com/HappyLadySauceM/Knowledge-Core/internal/identity/application"
	organization "github.com/HappyLadySauceM/Knowledge-Core/internal/organization/application"
	"github.com/gin-gonic/gin"
	"image/jpeg"
	"strconv"
	"strings"
	"time"
)

type avatarRequest struct {
	Version int64  `json:"version"`
	Image   string `json:"image"`
}

// cleanAvatar bounds decoding and strips embedded metadata.
// cleanAvatar 限制解码尺寸，重新编码以移除附带元数据。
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
	reply := func(c *gin.Context, v any, e error) {
		if e != nil {
			fail(c, e)
			return
		}
		common.Success(c, v)
	}
	invalid := func(c *gin.Context) { common.Fail(c, common.NewBadRequest("invalid profile", nil)) }
	auth.GET("/users/me/profile", func(c *gin.Context) {
		p, _ := middleware.CurrentPrincipal(c)
		r, e := s.Reader(c.Request.Context(), p.UserID, false)
		reply(c, r, e)
	})
	auth.PUT("/users/me/profile", limit.RateLimit("profile-write", 30, time.Minute, nil), func(c *gin.Context) {
		p, _ := middleware.CurrentPrincipal(c)
		var in identity.ProfileUpdate
		if !common.DecodeJSON(c, &in) {
			return
		}
		if !in.Info.Validate() {
			invalid(c)
			return
		}
		reply(c, nil, s.SaveProfile(c.Request.Context(), p.UserID, in.Version, &in.Info, nil, in.DisplayName))
	})
	auth.POST("/users/me/avatar", limit.RateLimit("avatar-write", 10, time.Minute, nil), func(c *gin.Context) {
		p, _ := middleware.CurrentPrincipal(c)
		var in avatarRequest
		if !common.DecodeJSON(c, &in) {
			return
		}
		avatar, ok := cleanAvatar(in.Image)
		if !ok {
			invalid(c)
			return
		}
		reply(c, nil, s.SaveProfile(c.Request.Context(), p.UserID, in.Version, nil, &avatar, nil))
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
		reply(c, r, e)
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
		reply(c, result, e)
	})
	admin.GET("/:id", func(c *gin.Context) { r, e := s.Reader(c.Request.Context(), c.Param("id"), true); reply(c, r, e) })
	for _, action := range []string{"edit", "disable", "enable", "logout-all", "reset-password"} {
		method, path := "POST", "/:id/"+action
		if action == "edit" {
			method, path = "PATCH", "/:id"
		}
		admin.Handle(method, path, limit.RateLimit("admin-reader-"+action, 30, time.Minute, nil), func(c *gin.Context) {
			p, _ := middleware.CurrentPrincipal(c)
			var in identity.ReaderEdit
			if action == "edit" && !common.DecodeJSON(c, &in) {
				return
			}
			link, e := s.ManageReader(c.Request.Context(), p.UserID, c.Param("id"), action, in)
			reply(c, gin.H{"link": link}, e)
		})
	}
}
