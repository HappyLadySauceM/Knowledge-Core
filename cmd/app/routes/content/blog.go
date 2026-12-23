package content

import (
	"context"
	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/middleware"
	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/types/common"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/content/application"
	identity "github.com/HappyLadySauceM/Knowledge-Core/internal/identity/application"
	"github.com/gin-gonic/gin"
	"strconv"
	"time"
)

func blogRoutes(public, admin *gin.RouterGroup, s *application.Service, limiter *middleware.IdentityLimiter, origin string, auth *identity.Service) {
	linkRoutes(public, admin, s, limiter, origin)
	pageRoutes(public, admin, s)
	respond := func(c *gin.Context, v any, e error) {
		if e != nil {
			fail(c, e)
			return
		}
		common.Success(c, v)
	}
	public.GET("/terms", func(c *gin.Context) { v, e := s.Terms(c.Request.Context()); respond(c, v, e) })
	list := func(c *gin.Context) {
		offset, e := strconv.Atoi(c.DefaultQuery("offset", "0"))
		if e != nil {
			fail(c, application.ErrInvalid)
			return
		}
		paged := c.GetString("site") != "" && c.Query("page") == "1"
		var v []application.Comment
		var total int64
		if paged {
			o, l, ok := paging(c)
			if !ok {
				fail(c, application.ErrInvalid)
				return
			}
			v, total, e = s.CommentPage(c.Request.Context(), c.GetString("site"), c.Query("status"), o, l)
		} else {
			v, e = s.Comments(c.Request.Context(), c.Param("slug"), offset)
		}
		if e != nil {
			fail(c, e)
			return
		}
		rows, err := commentsWithAuthors(c.Request.Context(), auth, v)
		if paged {
			respond(c, gin.H{"rows": rows, "total": total}, err)
			return
		}
		respond(c, rows, err)
	}
	public.GET("/articles/:slug/comments", list)
	if admin == nil {
		return
	}
	term := func(c *gin.Context) {
		var v application.Term
		if c.Request.Method != "DELETE" && c.ShouldBindJSON(&v) != nil {
			fail(c, application.ErrInvalid)
			return
		}
		v.Kind = c.Param("kind")
		v.Slug = c.Param("slug")
		respond(c, nil, s.SaveTerm(c.Request.Context(), v, c.Request.Method))
	}
	for _, method := range []string{"POST", "PATCH", "DELETE"} {
		admin.Handle(method, "/terms/:kind/:slug", term)
	}
	public.POST("/articles/:slug/comments", func(c *gin.Context) {
		if _, err := c.Cookie(middleware.SessionCookie); err == nil {
			middleware.IdentityAuth(auth)(c)
		}
	}, middleware.SameOriginCSRF(origin), limiter.RateLimit("blog-comment", 15, time.Minute, nil), func(c *gin.Context) {
		var v struct{ Nickname, Body string }
		if c.ShouldBindJSON(&v) != nil {
			fail(c, application.ErrInvalid)
			return
		}
		p, signed := middleware.CurrentPrincipal(c)
		if signed {
			v.Nickname = p.DisplayName
		}
		respond(c, nil, s.SubmitComment(c.Request.Context(), c.Param("slug"), p.UserID, v.Nickname, v.Body))
	})
	admin.GET("/comments", list)
	admin.PATCH("/comments/:id", func(c *gin.Context) {
		var v struct{ Status, Reply string }
		if c.ShouldBindJSON(&v) != nil {
			fail(c, application.ErrInvalid)
			return
		}
		respond(c, nil, s.Moderate(c.Request.Context(), c.Param("id"), v.Status, v.Reply))
	})
	admin.DELETE("/comments/:id", func(c *gin.Context) { respond(c, nil, s.Moderate(c.Request.Context(), c.Param("id"), "delete", "")) })
}

type publicComment struct {
	application.Comment
	Username    string `json:"username,omitempty"`
	HasAvatar   bool   `json:"has_avatar,omitempty"`
	Website     string `json:"website,omitempty"`
	WebsiteName string `json:"website_name,omitempty"`
}

func commentsWithAuthors(ctx context.Context, auth *identity.Service, comments []application.Comment) ([]publicComment, error) {
	var authors map[string]identity.CommentAuthor
	if auth != nil {
		ids := make([]string, 0, len(comments))
		for _, c := range comments {
			if c.AuthorID != "" {
				ids = append(ids, c.AuthorID)
			}
		}
		var err error
		authors, err = auth.CommentAuthors(ctx, ids)
		if err != nil {
			return nil, err
		}
	}
	rows := make([]publicComment, 0, len(comments))
	for _, c := range comments {
		a := authors[c.AuthorID]
		rows = append(rows, publicComment{Comment: c, Username: a.Username, HasAvatar: a.HasAvatar, Website: a.Website, WebsiteName: a.WebsiteName})
	}
	return rows, nil
}
