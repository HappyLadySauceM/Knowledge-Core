package agent

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"log/slog"
	"regexp"
	"sort"
	"strings"
	"time"

	content "github.com/HappyLadySauceM/Knowledge-Core/internal/content/application"
	identity "github.com/HappyLadySauceM/Knowledge-Core/internal/identity/application"
	media "github.com/HappyLadySauceM/Knowledge-Core/internal/media/application"
	"github.com/gin-gonic/gin"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Keep audit-only snapshots separate from the response authorized for the tool.
// 审计快照与工具获准返回的响应分离。
type toolResult struct{ response, snapshot any }

type batchItem struct{ target, failure string }

type auditInput struct {
	ID, Slug, AssetID, Title, Name, Status, Reply string
	ExpectedRevision, Revision                    int64
	Revisions                                     []int64
}
type callAudit struct {
	started time.Time
	log     identity.MCPLog
	input   auditInput
	before  any
	changes []identity.MCPChange
}

func articleOp(op string) bool {
	switch op {
	case "save_draft", "article", "revisions", "delete_revisions", "publish", "unpublish", "delete_article":
		return true
	}
	return false
}
func pageOp(op string) bool {
	switch op {
	case "create_page", "get_page", "page_revisions", "preview_page", "update_page", "restore_page", "reset_page", "publish_page", "unpublish_page", "delete_page":
		return true
	}
	return false
}

// Resolve missing names in one batch and distinguish them from historical snapshots.
// 批量补齐缺失的名称，明确区分当前标题与历史快照。
func (s Services) resolveTitles(c *gin.Context, rows []identity.MCPLog) error {
	var articles, pages []string
	for _, r := range rows {
		if r.TargetName != "" || r.Target == "" {
			continue
		}
		if articleOp(r.Operation) {
			articles = append(articles, r.Target)
		}
		if pageOp(r.Operation) {
			pages = append(pages, r.Target)
		}
	}
	if len(articles)+len(pages) == 0 {
		return nil
	}
	titles, err := s.Content.Titles(c.Request.Context(), content.PageOwner{Org: c.GetString("site"), Actor: actor(c)}, articles, pages)
	if err != nil {
		return err
	}
	for i, r := range rows {
		var title string
		if articleOp(r.Operation) {
			title = titles.Articles[r.Target]
		} else if pageOp(r.Operation) {
			title = titles.Pages[r.Target]
		}
		if title != "" && r.TargetName == "" {
			rows[i].TargetName = redact(title) + "（当前标题）"
		}
	}
	return nil
}

func (a *access) beginAudit(ctx context.Context, op string, in auditInput) *callAudit {
	d := &callAudit{started: time.Now(), log: identity.MCPLog{Operation: op, Target: in.ID}, input: in}
	if d.log.Target == "" {
		d.log.Target = in.AssetID
	}
	if d.log.Target == "" {
		d.log.Target = in.Slug
	}
	if op == "save_draft" || op == "create_page" || op == "update_page" || op == "summarize" {
		d.log.TargetName = in.Title
	}
	if op == "upload" {
		d.log.TargetName = in.Name
	}
	if op == "save_site" || op == "update_site" {
		if v, e := a.Content.Site(ctx); e == nil {
			d.before = v
			d.log.TargetName = v.Title
		}
	}
	if in.ID == "" {
		return d
	}
	switch {
	case articleOp(op) && op != "article":
		if v, e := a.Content.Get(ctx, content.ArticleQuery{ActorID: a.t.Actor, OrganizationID: a.site, ID: in.ID}); e == nil {
			d.before = v
			d.log.TargetName = v.Title
		}
	case pageOp(op) && op != "get_page" && op != "preview_page":
		if v, e := a.Content.Page(ctx, content.PageOwner{Org: a.site, Actor: a.t.Actor}, in.ID, 0); e == nil {
			d.before = v
			d.log.TargetName = v.Title
		}
	case op == "rename_file" || op == "file_visibility" || op == "delete_file":
		if v, e := a.Media.Get(ctx, a.t.Actor, a.site, in.ID); e == nil {
			d.before = v
			d.log.TargetName = v.Name
		}
	}
	return d
}

var confidential = regexp.MustCompile("(?i)kc_[a-z0-9_-]+|sk-[a-z0-9_-]{8,}|bearer[[:space:]]+[^[:space:]]+|(?:password|api[_-]?key|token|secret|proof)[`\x22']*\\s*[:=]\\s*[`\x22']?[^\\s,;]+")

func redact(s string) string {
	return confidential.ReplaceAllString(strings.ReplaceAll(s, "\x00", ""), "【已隐藏】")
}

func excerpt(v []rune, start int) string {
	end := min(len(v), start+600)
	text := string(v[start:end])
	if start > 0 {
		text = "…" + text
	}
	if end < len(v) {
		text += "…"
	}
	return text
}

func (d *callAudit) change(field, old, next string) {
	if old == next {
		return
	}
	// A complete pair keeps distant edits comparable after later revisions or deletion.
	// 保存完整文本对，后续修订或删除后仍可比较相距较远的改动。
	old, next = redact(old), redact(next)
	if field == "正文" || field == "页面源码" {
		d.changes = append(d.changes, identity.MCPChange{Field: field, Before: old, After: next, FullText: true})
		return
	}
	a, b := []rune(old), []rune(next)
	start := 0
	for start < len(a) && start < len(b) && a[start] == b[start] {
		start++
	}
	start = max(0, start-80)
	if max(len(a), len(b)) <= 600 {
		start = 0
	}
	d.changes = append(d.changes, identity.MCPChange{Field: field, Before: excerpt(a, start), After: excerpt(b, start)})
}

type fields map[string]any

func display(x any) string {
	switch v := x.(type) {
	case nil:
		return ""
	case string:
		return v
	case bool:
		if v {
			return "是"
		}
		return "否"
	}
	b, _ := json.Marshal(x)
	return string(b)
}

func (d *callAudit) compare(old, next fields) {
	keys := make([]string, 0, len(next))
	for k := range next {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		before, after := display(old[k]), display(next[k])
		if old == nil && k != "正文" && k != "页面源码" && (after == "" || after == "否" || after == "0" || after == "[]") {
			continue
		}
		d.change(k, before, after)
	}
}

func articleFields(v content.ArticleView) fields {
	return fields{"标题": v.Title, "别名": v.Slug, "正文": v.Body, "摘要": v.Summary, "分类": v.Category, "标签": v.Tags, "封面": v.Cover, "封面位置": v.CoverPosition, "精选顺序": v.Featured, "关闭评论": v.Closed, "SEO 标题": v.SEOTitle, "SEO 描述": v.SEODescription, "禁止索引": v.NoIndex, "修订号": v.Revision}
}
func pageFields(v content.PageView) fields {
	return fields{"标题": v.Title, "别名": v.Slug, "页面源码": v.Source, "布局": v.Layout, "格式": v.Format, "SEO 标题": v.SEOTitle, "SEO 描述": v.SEODescription, "禁止索引": v.NoIndex != nil && *v.NoIndex, "修订号": v.Revision}
}
func siteFields(v content.Site) fields {
	f := fields{"站点名称": v.Title, "描述": v.Description, "站点图标": v.Icon, "标志": v.LogoAssetID, "主题": v.Theme, "品牌色": v.BrandColor, "SEO 标题": v.SEOTitle, "SEO 描述": v.SEODescription, "分享图": v.ShareImageAssetID, "关闭评论": v.Closed, "禁止注册": v.RegistrationClosed, "头像": v.Avatar, "昵称": v.Nickname, "简介": v.Bio, "标语": v.Slogan, "副标题": v.Subtitle, "公告": v.Announcement, "GitHub": v.Github, "网站": v.Website, "导航": v.Navigation, "页脚链接": v.FooterLinks, "底部链接": v.BottomLinks, "社交链接": v.SocialLinks, "建站日期": v.FoundedOn, "备案号": v.IcpNumber, "公安备案": v.PoliceNumber, "版权": v.Copyright}
	if x := v.Discovery; x != nil {
		f["禁止索引"] = x.NoIndex
		f["标题模板"] = x.TitleTemplate
		f["限制 AI 抓取"] = x.BlockAI
		f["启用 llms.txt"] = x.LLMsEnabled
		f["启用 GA4"] = x.GAEnabled
		f["衡量 ID"] = x.MeasurementID
		f["启用 GEO"] = x.GeoEnabled
		f["实体"] = x.Entity
		f["作者"] = x.Author
		f["专业领域"] = x.Expertise
		f["介绍"] = x.Introduction
		f["关联链接"] = x.SameAs
	}
	return f
}
func publication(n int64) string {
	if n == 0 {
		return "未发布"
	}
	return fmt.Sprintf("已发布第 %d 版", n)
}

func (d *callAudit) result(v any) {
	op := d.log.Operation
	switch x := v.(type) {
	case content.ArticleView:
		d.log.Target = x.ID
		d.log.TargetName = x.Title
		if op == "save_draft" {
			if old, ok := d.before.(content.ArticleView); ok && old.Revision == d.input.ExpectedRevision {
				d.compare(articleFields(old), articleFields(x))
				if old.Properties != x.Properties {
					d.change("自定义属性", "", "已修改（内容隐藏）")
				}
			} else if d.input.ID == "" {
				d.compare(nil, articleFields(x))
			} else {
				d.change("修订号", display(d.input.ExpectedRevision), display(x.Revision))
			}
		}
	case content.PageView:
		if x.Title != "" {
			d.log.TargetName = x.Title
		}
		d.log.Target = x.ID
		old, ok := d.before.(content.PageView)
		switch op {
		case "create_page":
			d.compare(nil, pageFields(x))
		case "update_page", "restore_page", "reset_page":
			if ok && old.Version+1 == x.Version {
				d.compare(pageFields(old), pageFields(x))
			} else {
				d.change("修订号", "", display(x.Revision))
			}
			if op == "restore_page" {
				d.change("恢复来源", "", fmt.Sprintf("第 %d 版", d.input.Revision))
			}
		case "publish_page", "unpublish_page":
			d.change("公开状态", publication(old.PublishedRevision), publication(x.PublishedRevision))
		}
	case content.Site:
		d.log.TargetName = x.Title
		if old, ok := d.before.(content.Site); ok && old.Version == x.Version {
			if x.Discovery == nil {
				x.Discovery = old.Discovery
			}
			if x.Theme == "" {
				x.Theme = "system"
			}
			if x.BrandColor == "" {
				x.BrandColor = "#2563eb"
			}
			d.compare(siteFields(old), siteFields(x))
			if old.Discovery != nil && x.Discovery != nil && (old.Discovery.GoogleVerification != x.Discovery.GoogleVerification || old.Discovery.BingVerification != x.Discovery.BingVerification || old.Discovery.BaiduVerification != x.Discovery.BaiduVerification) {
				d.change("站点验证", "", "已修改（内容隐藏）")
			}
		}
	case media.AssetView:
		old, _ := d.before.(media.AssetView)
		d.log.Target = x.ID
		d.log.TargetName = x.Name
		if op == "rename_file" {
			d.change("文件名", old.Name, x.Name)
		}
		if op == "file_visibility" {
			d.change("可见性", old.Visibility, x.Visibility)
		}
		if op == "upload" || op == "upload_bytes" {
			d.change("写入文件", "", fmt.Sprintf("%s · %d 字节", x.Name, x.Size))
		}
	case content.FriendLink:
		d.log.Target = x.ID
		d.log.TargetName = x.Name
		d.compare(nil, fields{"名称": x.Name, "链接": x.URL, "分类": x.Category, "状态": x.Status, "说明": x.Description, "头像": x.Avatar, "优先级": x.Priority})
	case content.Term:
		d.log.TargetName = x.Name
		if op != "delete_term" {
			d.compare(nil, fields{"名称": x.Name, "类型": x.Kind, "颜色": x.Color, "图标": x.Icon, "优先级": x.Priority})
		}
	case []batchItem:
		d.log.TargetName = fmt.Sprintf("%d 篇文章", len(x))
		for _, r := range x {
			status := "成功"
			if reason := r.failure; reason != "" {
				status = reason
				d.log.Failure = "批量操作中有项目失败，详见逐项结果"
			}
			d.change(excerpt([]rune(redact(r.target)), 0), "", status)
		}
	}
	old, _ := d.before.(content.ArticleView)
	switch op {
	case "publish":
		d.change("公开状态", publication(old.PublishedRevision), publication(d.input.ExpectedRevision))
	case "unpublish":
		d.change("公开状态", publication(old.PublishedRevision), "未发布")
	case "delete_revisions":
		d.change("已删除修订", "", display(d.input.Revisions))
	case "delete_page", "delete_article", "delete_comment", "delete_file", "delete_term", "delete_friend_link":
		d.change("资源状态", "存在", "已删除")
	case "moderate":
		d.change("审核状态", "", d.input.Status)
		d.change("回复", "", d.input.Reply)
	case "cancel_upload":
		d.change("上传状态", "", "已取消")
	}
}

func (a *access) audit(ctx context.Context, d *callAudit, v any, e error) {
	if e != nil {
		d.log.Failure = safe(e)
	} else if d.log.Failure == "" {
		d.result(v)
	}
	l := d.log
	duration := time.Since(d.started).Milliseconds()
	l.DurationMS = &duration
	if l.Failure == "" {
		switch l.Operation {
		case "save_draft":
			l.Impact = "edit"
			if d.input.ID == "" {
				l.Impact = "create"
			}
		case "upload", "upload_bytes":
			if _, ok := v.(media.AssetView); ok {
				l.Impact = "upload"
			}
		case "publish", "unpublish", "delete_article":
			l.Impact = l.Operation
		case "create_page", "update_page", "restore_page", "reset_page":
			l.Impact = "page"
		}
		for _, change := range d.changes {
			if change.FullText {
				l.Added, l.Removed = lineDelta(change.Before, change.After)
			}
		}
	}
	if len(l.Target) > 100 || strings.Contains(l.Target, "kc_") || redact(l.Target) != l.Target {
		l.Target = ""
	}
	l.TargetName = excerpt([]rune(redact(l.TargetName)), 0)
	l.ID = rand.Text()
	l.TokenID = a.t.ID
	l.Name = redact(a.t.Name)
	l.Success = l.Failure == ""
	l.Created = time.Now().Unix()
	clean, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	if err := a.MCP.Store.Log(clean, l, d.changes); err != nil {
		slog.Error("MCP audit write failed", "operation", l.Operation)
	}
}

// The SDK can reject a call before the typed handler runs. Never persist raw validation errors.
// SDK 可能在进入工具处理器前拒绝调用，禁止保存原始校验错误。
type recordedFailure string

func (e recordedFailure) Error() string { return string(e) }

var toolNamePattern = regexp.MustCompile("^[a-z_]{1,64}$")

func (a *access) auditRejected(next mcp.MethodHandler) mcp.MethodHandler {
	return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
		start := time.Now()
		result, err := next(ctx, method, req)
		call, ok := req.(*mcp.CallToolRequest)
		if !ok || call.Params == nil {
			return result, err
		}
		res, _ := result.(*mcp.CallToolResult)
		if err == nil && (res == nil || !res.IsError) {
			return result, err
		}
		if res != nil {
			if _, recorded := res.GetError().(recordedFailure); recorded {
				return result, err
			}
		}
		name := call.Params.Name
		if !toolNamePattern.MatchString(name) || strings.HasPrefix(name, "kc_") {
			name = "unknown"
		}
		var in auditInput
		_ = json.Unmarshal(call.Params.Arguments, &in)
		d := &callAudit{started: start, log: identity.MCPLog{Operation: name, Target: in.ID, Failure: "参数格式不符合工具要求"}}
		if err != nil {
			d.log.Failure = "工具不存在或密钥未获授权"
		}
		a.audit(ctx, d, nil, nil)
		return result, err
	}
}

// lineDelta counts line edits with a bounded Myers search. Unknown counts stay null.
// lineDelta 用有界 Myers 搜索统计行增删，超出计算预算时保留空值。
func lineDelta(before, after string) (*int, *int) {
	a := strings.SplitAfter(before, "\n")
	b := strings.SplitAfter(after, "\n")
	if a[len(a)-1] == "" {
		a = a[:len(a)-1]
	}
	if b[len(b)-1] == "" {
		b = b[:len(b)-1]
	}
	n, m := len(a), len(b)
	if n == 0 || m == 0 {
		return &m, &n
	}
	const limit = 2000
	v := make([]int, limit*2+3)
	for d := 0; d <= min(n+m, limit); d++ {
		for k := -d; k <= d; k += 2 {
			i := k + limit + 1
			x := v[i-1] + 1
			if k == -d || (k != d && v[i-1] < v[i+1]) {
				x = v[i+1]
			}
			y := x - k
			for x < n && y < m && a[x] == b[y] {
				x++
				y++
			}
			v[i] = x
			if x >= n && y >= m {
				added, removed := (d+m-n)/2, (d+n-m)/2
				return &added, &removed
			}
		}
	}
	return nil, nil
}
