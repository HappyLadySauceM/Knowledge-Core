package agent

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"

	ai "github.com/HappyLadySauceM/Knowledge-Core/internal/agent/application"
	content "github.com/HappyLadySauceM/Knowledge-Core/internal/content/application"
	identity "github.com/HappyLadySauceM/Knowledge-Core/internal/identity/application"
	media "github.com/HappyLadySauceM/Knowledge-Core/internal/media/application"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type access struct {
	Services
	t    identity.MCPToken
	site string
}

func safe(e error) string {
	switch {
	case errors.Is(e, content.ErrInvalid), errors.Is(e, media.ErrInvalid), errors.Is(e, ai.Invalid):
		return "参数无效，请检查输入"
	case errors.Is(e, context.Canceled):
		return "请求已取消"
	case errors.Is(e, context.DeadlineExceeded):
		return "请求超时"
	case errors.Is(e, ai.Limited):
		return "AI 调用次数或并发数已达上限"
	case errors.Is(e, ai.Unavailable):
		return "模型服务暂不可用"
	case errors.Is(e, media.ErrQuota):
		return "媒体存储额度不足"
	case errors.Is(e, media.ErrTooLarge):
		return "文件超过大小限制"
	case errors.Is(e, media.ErrReferenced):
		return "附件仍被引用，无法执行操作"
	case errors.Is(e, content.ErrConflict), errors.Is(e, media.ErrConflict):
		return "版本冲突或存在引用，请重新读取资源"
	case errors.Is(e, content.ErrNotFound), errors.Is(e, media.ErrNotFound):
		return "资源不存在"
	case errors.Is(e, identity.ErrMCP), errors.Is(e, media.ErrForbidden), errors.Is(e, content.ErrForbidden):
		return "操作未获授权"
	default:
		return "操作失败，请检查服务配置及额度"
	}
}

func add[I any](s *mcp.Server, a *access, scope, name, desc string, fn func(context.Context, I) (any, error)) {
	if !a.t.Allows(scope) {
		return
	}
	mcp.AddTool(s, &mcp.Tool{Name: name, Description: desc}, func(ctx context.Context, r *mcp.CallToolRequest, in I) (*mcp.CallToolResult, any, error) {
		var input auditInput
		_ = json.Unmarshal(r.Params.Arguments, &input)
		d := a.beginAudit(ctx, name, input)
		v, e := fn(ctx, in)
		snapshot := v
		if result, ok := v.(toolResult); ok {
			v, snapshot = result.response, result.snapshot
		}
		if e != nil {
			a.audit(ctx, d, nil, e)
			return nil, nil, recordedFailure(safe(e))
		}
		if v == nil {
			v = map[string]bool{"success": true}
		}
		b, e := json.Marshal(v)
		if e != nil {
			d.log.Failure = "结果无法序列化"
			a.audit(ctx, d, nil, nil)
			return nil, nil, recordedFailure(d.log.Failure)
		}
		a.audit(ctx, d, snapshot, nil)
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(b)}}}, nil, nil
	})
}

// Page bounds pagination for MCP list tools.
// Page 限制 MCP 列表工具的分页范围。
type Page struct {
	Offset int `json:"offset,omitempty"`
	Limit  int `json:"limit,omitempty"`
}

func (p Page) valid() bool { return p.Offset >= 0 && p.Limit >= 0 && p.Limit <= 100 }

func (p Page) limit() int {
	if p.Limit == 0 {
		return 20
	}
	return p.Limit
}

type resource struct{ ID string }
type draft struct {
	SEOTitle       *string `json:"seo_title,omitempty"`
	SEODescription *string `json:"seo_description,omitempty"`
	NoIndex        *bool   `json:"no_index,omitempty"`

	ID                string `json:"ID,omitempty"`
	Title, Slug, Body string
	ExpectedRevision  int64    `json:"ExpectedRevision,omitempty"`
	Category          string   `json:"Category,omitempty"`
	Tags              []string `json:"Tags,omitempty"`
	Summary           string   `json:"Summary,omitempty"`
	Cover             string   `json:"Cover,omitempty"`
	CoverPosition     string   `json:"CoverPosition,omitempty"`
	Properties        string   `json:"Properties,omitempty"`
	Featured          int      `json:"Featured,omitempty"`
	Closed            bool     `json:"Closed,omitempty"`
}
type change struct {
	ID               string
	ExpectedRevision int64 `json:"ExpectedRevision,omitempty"`
	ExpectedVersion  int64 `json:"ExpectedVersion,omitempty"`
}

func (a *access) server() *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{Name: "knowledge-core", Version: "1.0.0"}, nil)
	s.AddReceivingMiddleware(a.auditRejected)
	c := a.Content
	actor, org := a.t.Actor, a.site
	query := func(id string) content.ArticleQuery {
		return content.ArticleQuery{ActorID: actor, OrganizationID: org, ID: id}
	}
	add(s, a, "read", "dashboard", "查看文章统计、趋势、评论和媒体数量", func(ctx context.Context, _ struct{}) (any, error) {
		v, e := c.Dashboard(ctx, org)
		if e == nil {
			v.Media, e = a.Media.Count(ctx, media.Query{ActorID: actor, OrganizationID: org})
		}
		return v, e
	})
	add(s, a, "read", "articles", "分页搜索文章，按分类、标签或发布状态过滤", func(ctx context.Context, p struct {
		Page
		Search   string `json:",omitempty"`
		Category string `json:",omitempty"`
		Tag      string `json:",omitempty"`
		Status   string `json:",omitempty"`
	}) (any, error) {
		if !p.valid() {
			return nil, content.ErrInvalid
		}
		q := query("")
		q.Limit = p.limit()
		q.Offset = p.Offset
		q.Search = p.Search
		q.Category = p.Category
		q.Tag = p.Tag
		q.Status = p.Status
		rows, n, e := c.ArticlePage(ctx, q)
		for i := range rows {
			rows[i].Body = ""
			rows[i].Properties = ""
		}
		return map[string]any{"items": rows, "total": n}, e
	})
	add(s, a, "read", "article", "读取完整草稿和版本号", func(ctx context.Context, p resource) (any, error) { return c.Get(ctx, query(p.ID)) })
	add(s, a, "read", "revisions", "分页查看历史版本，指定 Revision 读取单一版本", func(ctx context.Context, p struct {
		Page
		ID       string
		Revision int64 `json:",omitempty"`
	}) (any, error) {
		if !p.valid() {
			return nil, content.ErrInvalid
		}
		q := query(p.ID)
		q.Limit = p.limit()
		q.Offset = p.Offset
		if p.Revision == 0 {
			rows, err := c.Revisions(ctx, q)
			for i := range rows {
				rows[i].Body = ""
				rows[i].Properties = ""
			}
			return rows, err
		}
		q.Revision = p.Revision
		q.Offset = 0
		q.Limit = 1
		rows, e := c.Revisions(ctx, q)
		if e != nil {
			return nil, e
		}
		if len(rows) == 0 {
			return nil, content.ErrNotFound
		}
		return rows[0], nil
	})
	add(s, a, "delete", "delete_revisions", "清理指定历史版本，不能删除当前或发布版本", func(ctx context.Context, p struct {
		ID        string
		Revisions []int64
	}) (any, error) {
		return nil, c.DeleteRevisions(ctx, query(p.ID), p.Revisions)
	})
	add(s, a, "write", "save_draft", "创建 Markdown 草稿，或传入 ID 和 ExpectedRevision 完整替换已有草稿。更新前先读取并保留属性和标签。seo_title、seo_description、no_index 省略则保留，发布后生效。", func(ctx context.Context, p draft) (any, error) {
		in := content.ArticleCommand{ActorID: actor, OrganizationID: org, Visibility: "private", ID: p.ID, ExpectedRevision: p.ExpectedRevision, Title: p.Title, Slug: p.Slug, Body: p.Body, Category: p.Category, Tags: p.Tags, Cover: p.Cover, Summary: p.Summary, Properties: p.Properties, SEOTitle: p.SEOTitle, SEODescription: p.SEODescription, NoIndex: p.NoIndex, CoverPosition: p.CoverPosition, Featured: p.Featured, Closed: p.Closed}
		if p.ID == "" && p.ExpectedRevision == 0 {
			return c.Create(ctx, in)
		}
		if p.ID == "" || p.ExpectedRevision < 1 {
			return nil, content.ErrInvalid
		}
		return c.Revise(ctx, in)
	})
	for _, op := range []struct {
		scope, name, desc string
		do                func(context.Context, content.PublishCommand) error
	}{
		{"publish", "publish", "发布，需 ExpectedRevision", c.Publish}, {"withdraw", "unpublish", "撤回，需 ExpectedVersion", c.Unpublish}, {"delete", "delete_article", "永久删除文章，需 ExpectedVersion", c.Delete}} {
		run := func(ctx context.Context, p change) error {
			return op.do(ctx, content.PublishCommand{ID: p.ID, ActorID: actor, OrganizationID: org, ExpectedRevision: p.ExpectedRevision, ExpectedVersion: p.ExpectedVersion})
		}
		add(s, a, op.scope, op.name, op.desc, func(ctx context.Context, p change) (any, error) { return nil, run(ctx, p) })
		add(s, a, op.scope, "batch_"+op.name, "批量"+op.desc+"，每批最多 50 项，逐条返回结果", func(ctx context.Context, p struct{ Items []change }) (any, error) {
			if len(p.Items) < 1 || len(p.Items) > 50 {
				return nil, content.ErrInvalid
			}
			out := []map[string]any{}
			var items []batchItem
			for _, v := range p.Items {
				d := a.beginAudit(ctx, op.name, auditInput{ID: v.ID, ExpectedRevision: v.ExpectedRevision})
				e := run(ctx, v)
				a.audit(ctx, d, nil, e)
				r := map[string]any{"id": v.ID, "success": e == nil}
				if e != nil {
					r["error"] = safe(e)
				}
				item := batchItem{target: v.ID}
				if d.log.TargetName != "" {
					item.target = d.log.TargetName + " · " + v.ID
				}
				if e != nil {
					item.failure = safe(e)
				}
				items = append(items, item)
				out = append(out, r)
			}
			return toolResult{out, items}, nil
		})
	}
	add(s, a, "read", "terms", "查询标签和分类", func(ctx context.Context, _ struct{}) (any, error) { return c.Terms(ctx) })
	for _, op := range []struct {
		scope, name, desc string
		action            content.TermAction
	}{
		{"write", "create_term", "创建", content.CreateTerm},
		{"write", "update_term", "修改", content.UpdateTerm},
		{"delete", "delete_term", "删除", content.DeleteTerm},
	} {
		add(s, a, op.scope, op.name, op.desc+"分类 categories 或标签 tags，保留已有 slug", func(ctx context.Context, p content.Term) (any, error) {
			return toolResult{nil, p}, c.SaveTerm(ctx, p, op.action)
		})
	}
	add(s, a, "read", "comments", "分页查询评论和审核状态", func(ctx context.Context, p struct {
		Page
		Status string `json:",omitempty"`
	}) (any, error) {
		if !p.valid() {
			return nil, content.ErrInvalid
		}
		rows, n, e := c.CommentPage(ctx, org, p.Status, p.Offset, p.limit())
		return map[string]any{"items": rows, "total": n}, e
	})
	add(s, a, "comments", "moderate", "审核评论 approved 或 rejected，可填写回复", func(ctx context.Context, p struct {
		ID, Status string
		Reply      string `json:",omitempty"`
	}) (any, error) {
		if p.Status == "delete" {
			return nil, identity.ErrMCP
		}
		return nil, c.Moderate(ctx, p.ID, p.Status, p.Reply)
	})
	add(s, a, "delete", "delete_comment", "永久删除评论", func(ctx context.Context, p resource) (any, error) { return nil, c.Moderate(ctx, p.ID, "delete", "") })
	add(s, a, "read", "friend_links", "查询友链，可按 pending、approved、rejected、paused 筛选", func(ctx context.Context, p struct {
		Status string `json:"status,omitempty"`
	}) (any, error) {
		return c.FriendLinks(ctx, p.Status)
	})
	add(s, a, "site", "create_friend_link", "直接添加并公开友链", func(ctx context.Context, p struct {
		Link     content.FriendInput `json:"link"`
		Category string              `json:"category,omitempty"`
		Priority int                 `json:"priority,omitempty"`
	}) (any, error) {
		return c.AddFriend(ctx, p.Link, p.Category, p.Priority, false)
	})
	add(s, a, "site", "update_friend_link", "更新或审核友链，传回 version", func(ctx context.Context, p struct {
		ID    string              `json:"id"`
		Patch content.FriendPatch `json:"patch"`
	}) (any, error) {
		return c.EditFriend(ctx, p.ID, p.Patch)
	})
	add(s, a, "delete", "delete_friend_link", "永久删除友链", func(ctx context.Context, p struct {
		ID      string `json:"id"`
		Version int64  `json:"version"`
	}) (any, error) {
		return nil, c.DeleteFriend(ctx, p.ID, p.Version)
	})
	add(s, a, "read", "site", "读取站点展示配置", func(ctx context.Context, _ struct{}) (any, error) { return c.Site(ctx) })
	add(s, a, "site", "save_site", "完整更新站点展示配置，先读取并传回 Version", func(ctx context.Context, p content.Site) (any, error) {
		return toolResult{nil, p}, c.SaveSite(ctx, actor, org, p)
	})
	add(s, a, "summary", "summarize", "生成文章摘要建议，不写入文章", func(ctx context.Context, p ai.Draft) (any, error) { return a.AI.Summarize(ctx, p) })
	a.pageTools(s)
	a.mediaTools(s)
	return s
}

func (a *access) proof(id string) string {
	m := hmac.New(sha256.New, []byte(a.t.Digest))
	m.Write([]byte(id + ":" + a.t.Scopes))
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

func (a *access) validUpload(id, v string) bool { return hmac.Equal([]byte(a.proof(id)), []byte(v)) }

type upload struct {
	Name                     string
	Size                     int64  `json:",omitempty"`
	AssetID                  string `json:",omitempty"`
	ExpectedGeneration       int64  `json:",omitempty"`
	ConfirmPublicReplacement bool   `json:",omitempty"`
	Base64                   string `json:",omitempty"`
}

func (a *access) mediaTools(s *mcp.Server) {
	m := a.Media
	actor, org := a.t.Actor, a.site
	add(s, a, "read", "files", "分页搜索媒体库", func(ctx context.Context, p struct {
		Page
		Search     string `json:",omitempty"`
		Kind       string `json:",omitempty"`
		Visibility string `json:",omitempty"`
	}) (any, error) {
		if !p.valid() {
			return nil, content.ErrInvalid
		}
		return m.List(ctx, media.Query{ActorID: actor, OrganizationID: org, Search: p.Search, Kind: p.Kind, Visibility: p.Visibility, Limit: p.limit(), Offset: p.Offset})
	})
	add(s, a, "read", "file", "读取附件属性及 Generation", func(ctx context.Context, p resource) (any, error) { return m.Get(ctx, actor, org, p.ID) })
	add(s, a, "read", "references", "查看附件引用位置", func(ctx context.Context, p resource) (any, error) { return m.References(ctx, actor, org, p.ID) })
	add(s, a, "read", "download", "从 Offset 开始下载 64 KiB 的 Base64 文件片段", func(ctx context.Context, p struct {
		ID     string
		Offset int64 `json:",omitempty"`
	}) (any, error) {
		v, r, e := m.Open(ctx, actor, org, p.ID, false)
		if e != nil {
			return nil, e
		}
		defer r.Close()
		if p.Offset < 0 || p.Offset > v.Size {
			return nil, media.ErrInvalid
		}
		if _, e = r.Seek(p.Offset, io.SeekStart); e != nil {
			return nil, e
		}
		b, e := io.ReadAll(io.LimitReader(r, 65536))
		return map[string]any{"size": v.Size, "offset": p.Offset, "base64": b}, e
	})
	add(s, a, "media", "upload", "上传或替换文件。小文件传 Base64，大文件传 Size，随后用同一 Bearer 和 X-Upload-Proof 请求返回的 PUT 地址", func(ctx context.Context, p upload) (any, error) {
		if p.AssetID != "" && !a.t.Allows("visibility") {
			return nil, identity.ErrMCP
		}
		var data []byte
		var e error
		if p.Base64 != "" {
			data, e = base64.StdEncoding.DecodeString(p.Base64)
			if e != nil {
				return nil, media.ErrInvalid
			}
			p.Size = int64(len(data))
		}
		u, e := m.Begin(ctx, media.UploadCommand{ActorID: actor, OrganizationID: org, Name: p.Name, Size: p.Size, AssetID: p.AssetID, ExpectedGeneration: p.ExpectedGeneration, ConfirmPublicReplacement: p.ConfirmPublicReplacement})
		if e != nil {
			return nil, e
		}
		if data != nil {
			return m.UploadBytes(ctx, actor, org, u.ID, bytes.NewReader(data))
		}
		return map[string]string{"id": u.ID, "put": "/api/v1/mcp/uploads/" + u.ID + "/bytes", "proof": a.proof(u.ID)}, nil
	})
	add(s, a, "media", "cancel_upload", "取消未完成的上传，传入上传会话 id 和 proof", func(ctx context.Context, p struct{ ID, Proof string }) (any, error) {
		if !a.validUpload(p.ID, p.Proof) {
			return nil, identity.ErrMCP
		}
		return nil, m.CancelUpload(ctx, actor, org, p.ID)
	})
	add(s, a, "media", "rename_file", "重命名媒体", func(ctx context.Context, p struct {
		ID, Name           string
		ExpectedGeneration int64
	}) (any, error) {
		return m.Update(ctx, media.Mutation{ActorID: actor, OrganizationID: org, ID: p.ID, Name: p.Name, ExpectedGeneration: p.ExpectedGeneration})
	})
	add(s, a, "visibility", "file_visibility", "切换附件 public 或 private", func(ctx context.Context, p struct {
		ID, Visibility     string
		ExpectedGeneration int64
	}) (any, error) {
		return m.Update(ctx, media.Mutation{ActorID: actor, OrganizationID: org, ID: p.ID, Visibility: p.Visibility, ExpectedGeneration: p.ExpectedGeneration})
	})
	add(s, a, "delete", "delete_file", "删除无引用的附件", func(ctx context.Context, p struct {
		ID                 string
		ExpectedGeneration int64
	}) (any, error) {
		return nil, m.Delete(ctx, media.Mutation{ActorID: actor, OrganizationID: org, ID: p.ID, ExpectedGeneration: p.ExpectedGeneration})
	})
}
