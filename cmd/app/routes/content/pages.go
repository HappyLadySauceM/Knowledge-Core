package content

import (
	"bytes"
	"html/template"
	"strconv"

	"github.com/HappyLadySauceM/Knowledge-Core/internal/content/application"
	"github.com/HappyLadySauceM/Knowledge-Core/ui"
	"github.com/gin-gonic/gin"
	"github.com/yuin/goldmark"
)

type blogPage struct {
	Site                       application.Site
	Post                       *application.ArticleView
	Posts                      []application.ArticleView
	HTML                       template.HTML
	Search                     string
	Previous, Next             bool
	PreviousOffset, NextOffset int
}

// RegisterPages serves embedded assets and published Markdown with raw HTML and dangerous URLs disabled.
// RegisterPages 提供内嵌界面及已发布 Markdown，禁用原始 HTML 与危险 URL。
func RegisterPages(engine *gin.Engine, service *application.Service) error {
	if service == nil {
		return nil
	}
	templates, err := template.ParseFS(ui.Files, "templates/blog.html")
	if err != nil {
		return err
	}
	markdown := goldmark.New()
	engine.GET("/static/:name", func(c *gin.Context) {
		name := c.Param("name")
		contentType := ""
		switch name {
		case "style.css":
			contentType = "text/css; charset=utf-8"
		case "app.js":
			contentType = "text/javascript; charset=utf-8"
		default:
			c.Status(404)
			return
		}
		body, err := ui.Files.ReadFile("static/" + name)
		if err != nil {
			c.Status(404)
			return
		}
		c.Header("Cache-Control", "no-cache")
		c.Data(200, contentType, body)
	})
	engine.GET("/workspace", func(c *gin.Context) {
		body, err := ui.Files.ReadFile("static/workspace.html")
		if err != nil {
			c.Status(500)
			return
		}
		c.Header("Cache-Control", "no-store")
		pageSecurity(c)
		c.Data(200, "text/html; charset=utf-8", body)
	})
	render := func(c *gin.Context, page blogPage) {
		var body bytes.Buffer
		if err := templates.ExecuteTemplate(&body, "blog.html", page); err != nil {
			c.Status(500)
			return
		}
		pageSecurity(c)
		c.Header("Cache-Control", "no-cache")
		c.Data(200, "text/html; charset=utf-8", body.Bytes())
	}
	engine.GET("/", func(c *gin.Context) {
		offset := 0
		var err error
		if c.Query("offset") != "" {
			offset, err = strconv.Atoi(c.Query("offset"))
			if err != nil || offset < 0 || offset > int(^uint(0)>>1)-20 {
				c.Status(400)
				return
			}
		}
		site, err := service.Site(c.Request.Context())
		if err != nil {
			fail(c, err)
			return
		}
		posts, err := service.Published(c.Request.Context(), c.Query("q"), offset, 21)
		if err != nil {
			fail(c, err)
			return
		}
		previous := offset - 20
		if previous < 0 {
			previous = 0
		}
		next := len(posts) > 20
		if next {
			posts = posts[:20]
		}
		render(c, blogPage{Site: site, Posts: posts, Search: c.Query("q"), Previous: offset > 0, PreviousOffset: previous, Next: next, NextOffset: offset + 20})
	})
	engine.GET("/posts/:slug", func(c *gin.Context) {
		post, err := service.PublishedBySlug(c.Request.Context(), c.Param("slug"))
		if err != nil {
			fail(c, err)
			return
		}
		site, err := service.Site(c.Request.Context())
		if err != nil {
			fail(c, err)
			return
		}
		var rendered bytes.Buffer
		if err = markdown.Convert([]byte(post.Body), &rendered); err != nil {
			c.Status(500)
			return
		}
		// Only Goldmark's safe renderer output crosses the HTML trust boundary.
		// 只有 Goldmark 安全渲染器的输出能够跨越 HTML 信任边界。
		render(c, blogPage{Site: site, Post: &post, HTML: template.HTML(rendered.String())})
	})
	return nil
}
func pageSecurity(c *gin.Context) {
	c.Header("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' https: data:; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'")
}
