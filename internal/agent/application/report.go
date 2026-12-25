package application

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"
)

// Event is the owner-only read model shared by model and tool calls.
// Event 是仅站主可见的模型与工具调用查询模型。
type Event struct {
	ID           string `json:"ID"`
	Source       string `json:"Source"`
	Operation    string `json:"Operation"`
	TokenID      string `json:"TokenID"`
	Name         string `json:"Name"`
	Target       string `json:"Target"`
	TargetName   string `json:"TargetName"`
	Failure      string `json:"Failure"`
	Impact       string `json:"Impact"`
	Created      int64  `json:"Created"`
	Success      bool   `json:"Success"`
	DurationMS   *int64 `json:"DurationMS"`
	Tokens       int    `json:"Tokens"`
	InputTokens  *int   `json:"InputTokens"`
	OutputTokens *int   `json:"OutputTokens"`
	Added        *int   `json:"Added"`
	Removed      *int   `json:"Removed"`
}

type Filter struct {
	Source    string `form:"source" binding:"omitempty,oneof=AI MCP"`
	Status    string `form:"status" binding:"omitempty,oneof=ok failed"`
	Token     string `form:"token" binding:"max=100"`
	Operation string `form:"operation" binding:"max=100"`
	Group     string `form:"group" binding:"max=40"`
	Impact    string `form:"impact" binding:"max=40"`
	Target    string `form:"target" binding:"max=100"`
	Failure   string `form:"failure" binding:"max=200"`
	Hour      *int   `form:"hour" binding:"omitempty,min=0,max=23"`
	Latency   string `form:"latency" binding:"max=40"`
	Search    string `form:"q" binding:"max=120"`
	Cursor    string `form:"cursor" binding:"max=150"`
}

type Totals struct {
	Reported int   `json:"Reported"`
	AI       int   `json:"AI"`
	MCP      int   `json:"MCP"`
	Failures int   `json:"Failures"`
	Tokens   int   `json:"Tokens"`
	Measured int   `json:"Measured"`
	Active   int   `json:"Active"`
	TimeMS   int64 `json:"TimeMS"`
}
type Daily struct {
	Totals
	Input  int `json:"Input"`
	Output int `json:"Output"`
	Split  int `json:"Split"`
}
type KeyStats struct {
	Name     string `json:"Name"`
	Calls    int    `json:"Calls"`
	Failures int    `json:"Failures"`
	Last     int64  `json:"Last"`
}
type ArticleStats struct {
	Name  string `json:"Name"`
	Edits int    `json:"Edits"`
}
type CallBucket struct {
	Start   int64 `json:"Start"`
	Success int   `json:"Success"`
	Failed  int   `json:"Failed"`
}

type Report struct {
	Volume       []CallBucket             `json:"Volume,omitempty"`
	Comparable   bool                     `json:"Comparable"`
	Current      Totals                   `json:"Current"`
	Previous     Totals                   `json:"Previous"`
	Days         map[string]*Daily        `json:"Days"`
	Hours        [24]int                  `json:"Hours"`
	Keys         map[string]*KeyStats     `json:"Keys"`
	Groups       map[string]int           `json:"Groups"`
	Tools        map[string]int           `json:"Tools"`
	Kinds        map[string]int           `json:"Kinds"`
	Failures     map[string]int           `json:"Failures"`
	Latency      map[string]int           `json:"Latency"`
	Impact       map[string]int           `json:"Impact"`
	Articles     map[string]*ArticleStats `json:"Articles"`
	Added        int                      `json:"Added"`
	Removed      int                      `json:"Removed"`
	Compared     int                      `json:"Compared"`
	Legacy       int                      `json:"Legacy"`
	Unclassified int                      `json:"Unclassified"`
	P95          int64                    `json:"P95"`
	P99          int64                    `json:"P99"`
	Rows         []Event                  `json:"Rows"`
	Next         string                   `json:"Next"`
}

func category(op string) string {
	switch strings.TrimPrefix(op, "batch_") {
	case "publish", "publish_page":
		return "发布"
	case "unpublish", "unpublish_page":
		return "撤回"
	case "upload", "upload_bytes", "cancel_upload":
		return "上传"
	case "save_draft", "update_page", "restore_page", "reset_page", "save_site", "update_site", "update_term", "update_friend_link", "rename_file", "file_visibility", "moderate":
		return "修改"
	case "summarize":
		return "摘要"
	case "create_page", "create_term", "create_friend_link":
		return "创建"
	case "dashboard", "articles", "article", "revisions", "terms", "comments", "friend_links", "site", "files", "file", "references", "download", "list_builtin_pages", "list_pages", "get_page", "page_revisions", "preview_page":
		return "查询"
	}
	if strings.HasPrefix(strings.TrimPrefix(op, "batch_"), "delete_") {
		return "删除"
	}
	return "其他"
}

func latency(ms *int64) string {
	switch {
	case ms == nil:
		return ""
	case *ms < 100:
		return "<100 ms"
	case *ms < 500:
		return "100–499 ms"
	case *ms < 1000:
		return "500–999 ms"
	case *ms < 3000:
		return "1–3 s"
	default:
		return "≥3 s"
	}
}

func (f Filter) matches(v Event, group string, sensitive bool) bool {
	if f.Source != "" && f.Source != v.Source || f.Status != "" && (f.Status == "ok") != v.Success ||
		f.Token != "" && f.Token != v.TokenID || f.Operation != "" && f.Operation != v.Operation ||
		f.Target != "" && f.Target != v.Target || f.Failure != "" && f.Failure != v.Failure ||
		f.Group != "" && f.Group != group || f.Hour != nil && *f.Hour != int(v.Created/3600%24) {
		return false
	}
	switch f.Impact {
	case "sensitive":
		if !sensitive {
			return false
		}
	case "lines":
		if v.Added == nil {
			return false
		}
	case "":
	default:
		if v.Impact != f.Impact {
			return false
		}
	}
	if f.Latency == "measured" {
		if v.DurationMS == nil {
			return false
		}
	} else if f.Latency != "" && f.Latency != latency(v.DurationMS) {
		return false
	}
	return f.Search == "" || strings.Contains(strings.ToLower(strings.Join([]string{v.Name, v.TokenID, v.Operation, v.TargetName, v.Target, v.Failure, v.ID}, " ")), f.Search)
}

func (t *Totals) add(v Event) {
	if v.Source == "AI" {
		t.AI++
		t.Tokens += v.Tokens
		if v.Tokens > 0 || v.InputTokens != nil || v.OutputTokens != nil {
			t.Reported++
		}
	} else {
		t.MCP++
	}
	if !v.Success {
		t.Failures++
	}
	if v.DurationMS != nil {
		t.Measured++
		t.TimeMS += *v.DurationMS
	}
}

func cursor(v Event) string {
	return fmt.Sprintf("%012d:%s:%s", 999999999999-v.Created, v.Source, v.ID)
}

// ReportCalls merges two ordered streams, retaining only one page from each.
// ReportCalls 合并两个有序流，每个来源只保留一页明细。
func (s *Service) ReportCalls(ctx context.Context, from, start, end int64, f Filter, tools func(func(Event)) error) (Report, error) {
	f.Search = strings.ToLower(strings.TrimSpace(f.Search))
	r := Report{Days: map[string]*Daily{}, Keys: map[string]*KeyStats{}, Groups: map[string]int{}, Tools: map[string]int{}, Kinds: map[string]int{}, Failures: map[string]int{}, Latency: map[string]int{}, Impact: map[string]int{}, Articles: map[string]*ArticleStats{}, Rows: []Event{}}
	r.Comparable = from < start
	// Count the entire matching interval before cursor pagination.
	// 在游标分页前统计整个匹配区间。
	width := (end - start + 59) / 60
	if f.Source == "MCP" && width > 0 {
		for t := start; t < end; t += width {
			r.Volume = append(r.Volume, CallBucket{Start: t})
		}
	}
	dailyKeys := map[string]bool{}
	var keyDay int64 = -1
	prevKeys := map[string]bool{}
	histogram := map[int64]int{}
	seen := map[string]int{}
	dayStats := func(day string) *Daily {
		if r.Days[day] == nil {
			r.Days[day] = &Daily{}
		}
		return r.Days[day]
	}
	visit := func(v Event) {
		group := ""
		if v.Source == "MCP" {
			group = category(v.Operation)
			if v.Impact == "create" {
				group = "创建"
			}
			if v.Success && v.Impact == "" {
				switch v.Operation {
				case "publish", "unpublish", "delete_article":
					v.Impact = v.Operation
				case "create_page", "update_page", "reset_page", "restore_page":
					v.Impact = "page"
				case "upload_bytes":
					v.Impact = "upload"
				}
			}
		}
		sensitive := group == "删除" || group == "撤回" || v.Operation == "update_site" || v.Operation == "save_site" || v.Operation == "file_visibility"
		if !v.Success && v.Failure == "" {
			v.Failure = "未记录失败原因"
		}
		if !f.matches(v, group, sensitive) {
			return
		}
		if v.Created < start {
			r.Previous.add(v)
			if v.TokenID != "" {
				prevKeys[v.TokenID] = true
			}
			return
		}
		if len(r.Volume) > 0 && v.Created < end {
			bucket := &r.Volume[(v.Created-start)/width]
			if v.Success {
				bucket.Success++
			} else {
				bucket.Failed++
			}
		}
		r.Current.add(v)
		day := dayStats(time.Unix(v.Created, 0).UTC().Format(time.DateOnly))
		day.add(v)
		r.Hours[v.Created/3600%24]++
		if !v.Success {
			r.Failures[v.Failure]++
		}
		if v.DurationMS != nil {
			histogram[*v.DurationMS]++
			r.Latency[latency(v.DurationMS)]++
		}
		if v.Source == "AI" {
			r.Kinds[v.Operation]++
			if v.InputTokens != nil && v.OutputTokens != nil {
				day.Input += *v.InputTokens
				day.Output += *v.OutputTokens
				day.Split++
			}
		} else {
			r.Groups[group]++
			r.Tools[v.Operation]++
			if v.Success && v.DurationMS == nil && (v.Operation == "save_draft" || v.Operation == "upload") {
				r.Unclassified++
			}
			if v.TokenID != "" {
				k := r.Keys[v.TokenID]
				if k == nil {
					k = &KeyStats{Name: v.Name, Last: v.Created}
					r.Keys[v.TokenID] = k
				}
				if v.Created/86400 != keyDay {
					keyDay = v.Created / 86400
					clear(dailyKeys)
				}
				if !dailyKeys[v.TokenID] {
					dailyKeys[v.TokenID] = true
					day.Active++
				}
				k.Calls++
				if !v.Success {
					k.Failures++
				}
			}
			if sensitive {
				r.Impact["sensitive"]++
			}
			if v.Success && v.Impact != "" {
				r.Impact[v.Impact]++
			}
			if v.Added != nil && v.Removed != nil {
				r.Added += *v.Added
				r.Removed += *v.Removed
				r.Compared++
			}
			if v.Impact == "edit" && v.Target != "" {
				if r.Articles[v.Target] == nil {
					r.Articles[v.Target] = &ArticleStats{Name: v.TargetName}
				}
				r.Articles[v.Target].Edits++
			}
		}
		if seen[v.Source] < 21 && (f.Cursor == "" || cursor(v) > f.Cursor) {
			r.Rows = append(r.Rows, v)
			seen[v.Source]++
		}
	}
	if f.Source != "MCP" {
		// Older daily totals have no individual records. Only include them for compatible filters.
		// 旧版每日汇总没有逐次明细，仅在筛选维度可还原时补入。
		var legacy []Usage
		detail := map[string]Totals{}
		if f.Token == "" && f.Group == "" && f.Impact == "" && f.Target == "" && f.Hour == nil && f.Search == "" && f.Failure == "" && f.Status == "" && f.Latency == "" {
			var err error
			legacy, err = s.store.Usage(ctx)
			if err != nil {
				return Report{}, err
			}
		}
		err := s.store.VisitCalls(ctx, from, end, func(c Call) {
			if len(legacy) > 0 {
				k := time.Unix(c.Created, 0).UTC().Format(time.DateOnly) + c.Kind
				d := detail[k]
				d.AI++
				d.Tokens += c.Tokens
				if !c.Success {
					d.Failures++
				}
				detail[k] = d
			}
			visit(Event{ID: c.ID, Source: "AI", Operation: c.Kind, Name: c.Model, Created: c.Created, Tokens: c.Tokens, InputTokens: c.InputTokens, OutputTokens: c.OutputTokens, DurationMS: &c.DurationMS, Success: c.Success, Failure: c.Failure})
		})
		if err != nil {
			return Report{}, err
		}
		for _, u := range legacy {
			date, err := time.Parse(time.DateOnly, u.Day)
			if err != nil || date.Unix() < from || date.Unix() >= end || (f.Operation != "" && f.Operation != u.Kind) {
				continue
			}
			d := detail[u.Day+u.Kind]
			missing := int(u.Calls) - d.AI
			if missing <= 0 {
				continue
			}
			add := func(t *Totals) {
				t.AI += missing
				t.Tokens += max(0, int(u.Tokens)-d.Tokens)
				t.Failures += max(0, int(u.Failures)-d.Failures)
				if int(u.Tokens) > d.Tokens {
					t.Reported += missing
				}
			}
			if date.Unix() < start {
				add(&r.Previous)
				continue
			}
			add(&r.Current)
			add(&dayStats(u.Day).Totals)
			r.Legacy += missing
			r.Kinds[u.Kind] += missing
		}
	}
	if f.Source != "AI" {
		if err := tools(visit); err != nil {
			return Report{}, err
		}
	}
	if len(r.Articles) > 5 {
		ids := make([]string, 0, len(r.Articles))
		for id := range r.Articles {
			ids = append(ids, id)
		}
		sort.Slice(ids, func(i, j int) bool {
			a, b := r.Articles[ids[i]], r.Articles[ids[j]]
			if a.Edits == b.Edits {
				return ids[i] < ids[j]
			}
			return a.Edits > b.Edits
		})
		for _, id := range ids[5:] {
			delete(r.Articles, id)
		}
	}
	r.Current.Active = len(r.Keys)
	r.Previous.Active = len(prevKeys)
	sort.Slice(r.Rows, func(i, j int) bool { return cursor(r.Rows[i]) < cursor(r.Rows[j]) })
	if len(r.Rows) > 20 {
		r.Rows = r.Rows[:20]
		r.Next = cursor(r.Rows[19])
	}
	var times []int64
	for ms := range histogram {
		times = append(times, ms)
	}
	sort.Slice(times, func(i, j int) bool { return times[i] < times[j] })
	percentile := func(p int) int64 {
		count := 0
		for _, ms := range times {
			count += histogram[ms]
			if count*100 >= p*r.Current.Measured {
				return ms
			}
		}
		return 0
	}
	r.P95 = percentile(95)
	r.P99 = percentile(99)
	return r, nil
}
