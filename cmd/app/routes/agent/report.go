package agent

import (
	v1 "github.com/HappyLadySauceM/Knowledge-Core/cmd/app/types/api/v1"
	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/types/common"
	ai "github.com/HappyLadySauceM/Knowledge-Core/internal/agent/application"
	content "github.com/HappyLadySauceM/Knowledge-Core/internal/content/application"
	identity "github.com/HappyLadySauceM/Knowledge-Core/internal/identity/application"
	"github.com/gin-gonic/gin"
)

func reportResponse(v ai.Report) v1.CallReportResponse {
	return v1.CallReportResponse{
		Volume:     common.MapSlice(v.Volume, func(b ai.CallBucket) v1.CallBucket { return v1.CallBucket(b) }),
		Comparable: v.Comparable, Current: v1.Totals(v.Current), Previous: v1.Totals(v.Previous),
		Days: reportMap(v.Days, func(d ai.Daily) v1.Daily {
			return v1.Daily{Totals: v1.Totals(d.Totals), Input: d.Input, Output: d.Output, Split: d.Split}
		}),
		Hours: v.Hours, Keys: reportMap(v.Keys, func(k ai.KeyStats) v1.KeyStats { return v1.KeyStats(k) }),
		Groups: v.Groups, Tools: v.Tools, Kinds: v.Kinds, Failures: v.Failures, Latency: v.Latency, Impact: v.Impact,
		Articles: reportMap(v.Articles, func(a ai.ArticleStats) v1.ArticleStats { return v1.ArticleStats(a) }),
		Added:    v.Added, Removed: v.Removed, Compared: v.Compared, Legacy: v.Legacy, Unclassified: v.Unclassified,
		P95: v.P95, P99: v.P99, Rows: common.MapSlice(v.Rows, func(e ai.Event) v1.Event { return v1.Event(e) }), Next: v.Next,
	}
}
func reportMap[A, B any](src map[string]*A, convert func(A) B) map[string]*B {
	if src == nil {
		return nil
	}
	out := make(map[string]*B, len(src))
	for k, v := range src {
		if v == nil {
			out[k] = nil
			continue
		}
		item := convert(*v)
		out[k] = &item
	}
	return out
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
