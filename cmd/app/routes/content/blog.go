package content

import (
	"context"
	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/middleware"
	v1 "github.com/HappyLadySauceM/Knowledge-Core/cmd/app/types/api/v1"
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
	public.GET("/terms", func(c *gin.Context) {
		v, e := s.Terms(c.Request.Context())
		common.Result(c, fail, common.MapSlice(v, func(t application.Term) v1.TermResponse { return v1.TermResponse(t) }), e)
	})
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
			common.Result(c, fail, v1.CommentPageResponse{Rows: rows, Total: total}, err)
			return
		}
		common.Result(c, fail, rows, err)
	}
	public.GET("/articles/:slug/comments", list)
	if admin == nil {
		return
	}
	term := func(action application.TermAction) gin.HandlerFunc {
		return func(c *gin.Context) {
			var v v1.TermRequest
			if action != application.DeleteTerm && c.ShouldBindJSON(&v) != nil {
				fail(c, application.ErrInvalid)
				return
			}
			term := application.Term{Kind: c.Param("kind"), Slug: c.Param("slug"), Name: v.Name, Icon: v.Icon, Color: v.Color, Priority: v.Priority}
			common.Result(c, fail, nil, s.SaveTerm(c.Request.Context(), term, action))
		}
	}
	const termsPath = "/terms/:kind/:slug"
	admin.POST(termsPath, term(application.CreateTerm))
	admin.PATCH(termsPath, term(application.UpdateTerm))
	admin.DELETE(termsPath, term(application.DeleteTerm))
	public.POST("/articles/:slug/comments", func(c *gin.Context) {
		if _, err := c.Cookie(middleware.SessionCookie); err == nil {
			middleware.IdentityAuth(auth)(c)
		}
	}, middleware.SameOriginCSRF(origin), limiter.RateLimit("blog-comment", 15, time.Minute, nil), func(c *gin.Context) {
		var v v1.CommentRequest
		if c.ShouldBindJSON(&v) != nil {
			fail(c, application.ErrInvalid)
			return
		}
		p, signed := middleware.CurrentPrincipal(c)
		if signed {
			v.Nickname = p.DisplayName
		}
		common.Result(c, fail, nil, s.SubmitComment(c.Request.Context(), c.Param("slug"), p.UserID, v.Nickname, v.Body))
	})
	admin.GET("/comments", list)
	admin.PATCH("/comments/:id", func(c *gin.Context) {
		var v v1.ModerateCommentRequest
		if c.ShouldBindJSON(&v) != nil {
			fail(c, application.ErrInvalid)
			return
		}
		common.Result(c, fail, nil, s.Moderate(c.Request.Context(), c.Param("id"), v.Status, v.Reply))
	})
	admin.DELETE("/comments/:id", func(c *gin.Context) {
		common.Result(c, fail, nil, s.Moderate(c.Request.Context(), c.Param("id"), "delete", ""))
	})
}

func commentsWithAuthors(ctx context.Context, auth *identity.Service, comments []application.Comment) ([]v1.CommentResponse, error) {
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
	rows := make([]v1.CommentResponse, 0, len(comments))
	for _, c := range comments {
		a := authors[c.AuthorID]
		rows = append(rows, v1.CommentResponse{ID: c.ID, ArticleID: c.ArticleID, Title: c.Title, Nickname: c.Nickname, Body: c.Body, Status: c.Status, Reply: c.Reply, CreatedAt: c.CreatedAt,
			Username: a.Username, HasAvatar: a.HasAvatar, Website: a.Website, WebsiteName: a.WebsiteName})
	}
	return rows, nil
}
