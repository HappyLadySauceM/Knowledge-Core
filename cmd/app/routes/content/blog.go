package content

import (
	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/middleware"
	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/types/common"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/content/application"
	"github.com/gin-gonic/gin"
	"strconv"
	"time"
)

func blogRoutes(public, admin *gin.RouterGroup, s *application.Service, limiter *middleware.IdentityLimiter, origin string) {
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
		if c.GetString("site") != "" && c.Query("page") == "1" {
			o, l, ok := paging(c)
			if !ok {
				fail(c, application.ErrInvalid)
				return
			}
			rows, total, err := s.CommentPage(c.Request.Context(), c.GetString("site"), c.Query("status"), o, l)
			respond(c, gin.H{"rows": rows, "total": total}, err)
			return
		}
		v, e := s.Comments(c.Request.Context(), c.Param("slug"), offset)
		respond(c, v, e)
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
	public.POST("/articles/:slug/comments", middleware.SameOriginCSRF(origin), limiter.RateLimit("blog-comment", 15, time.Minute, nil), func(c *gin.Context) {
		var v struct{ Nickname, Body string }
		if c.ShouldBindJSON(&v) != nil {
			fail(c, application.ErrInvalid)
			return
		}
		respond(c, nil, s.Submit(c.Request.Context(), c.Param("slug"), v.Nickname, v.Body))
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
