package application

import (
	"context"
	"fmt"
	"testing"
)

type callFixture struct{ Store }

func (callFixture) VisitCalls(_ context.Context, _, _ int64, visit func(Call)) error {
	for i := range 12 {
		visit(Call{ID: fmt.Sprintf("a%02d", i), Kind: "chat", Success: true, Created: 86400, DurationMS: int64(i), Tokens: 2})
	}
	return nil
}
func (callFixture) Usage(context.Context) ([]Usage, error) {
	return []Usage{{Day: "1970-01-02", Kind: "chat", Calls: 12, Tokens: 24}, {Day: "1970-01-01", Kind: "summary", Calls: 2, Tokens: 5}}, nil
}

func TestReportTimeline(t *testing.T) {
	service := Service{store: callFixture{}}
	read := func(f Filter) Report {
		report, err := service.ReportCalls(t.Context(), 0, 86400, 172800, f, func(visit func(Event)) error {
			for i := range 15 {
				visit(Event{ID: fmt.Sprintf("b%02d", i), Source: "MCP", Operation: "publish", Created: 86400, TokenID: "k", Success: i != 3})
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		return report
	}
	first := read(Filter{})
	if len(first.Rows) != 20 || first.Next == "" || first.Current.AI != 12 || first.Current.Tokens != 24 || first.Current.MCP != 15 || first.Previous.Tokens != 5 || first.Current.Measured != 12 || first.P95 != 11 || first.P99 != 11 {
		t.Fatalf("unexpected totals %+v", first)
	}
	second := read(Filter{Cursor: first.Next})
	if len(second.Rows) != 7 || second.Next != "" || second.Current != first.Current {
		t.Fatal("incorrect page or summary")
	}
	ids := map[string]bool{}
	for _, v := range append(first.Rows, second.Rows...) {
		if ids[v.ID] {
			t.Fatal("overlapping pages")
		}
		ids[v.ID] = true
	}
	hour := 0
	failed := read(Filter{Hour: &hour, Token: "k", Status: "failed", Group: "发布"})
	if len(failed.Rows) != 1 || failed.Rows[0].ID != "b03" || failed.Keys["k"].Failures != 1 || failed.Groups["发布"] != 1 || failed.Current.AI != 0 {
		t.Fatalf("incorrect filtered results %+v", failed)
	}
}

func TestMCPVolumeAcrossPages(t *testing.T) {
	s := Service{}
	read := func(cursor string) Report {
		r, err := s.ReportCalls(t.Context(), 100, 100, 103, Filter{Source: "MCP", Operation: "publish", Cursor: cursor}, func(visit func(Event)) error {
			visit(Event{Source: "MCP", Operation: "publish", Created: 102})
			visit(Event{Source: "MCP", Operation: "site", Created: 101})
			for i := range 21 {
				visit(Event{ID: fmt.Sprintf("%02d", i), Source: "MCP", Operation: "publish", Created: 100, Success: true})
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	first := read("")
	if first.Next == "" {
		t.Fatal("expected second page")
	}
	for _, r := range []Report{first, read(first.Next)} {
		if len(r.Volume) != 3 || r.Volume[0].Success != 21 || r.Volume[1].Failed != 0 || r.Volume[2] != (CallBucket{Start: 102, Failed: 1}) {
			t.Fatalf("unexpected volume %+v", r.Volume)
		}
	}
}
