package domain

import (
	"strings"
	"testing"
)

func TestProfileAndTermStyle(t *testing.T) {
	if err := ValidateProfile("", "作者", "简介", "标题", "", "公告", "https://github.com/example", "https://example.org"); err != nil {
		t.Fatal(err)
	}
	for _, link := range []string{"//host", "javascript:alert(1)", "http://host", "https://user@host", "https:///path"} {
		if ValidateProfile("", "", "", "", "", "", link, "") == nil {
			t.Errorf("unexpected link %q", link)
		}
	}
	if ValidateProfile("", strings.Repeat("名", 241), "", "", "", "", "", "") == nil {
		t.Error("accepted long nickname")
	}
	if !ValidTermStyle("#45ccaa", "Coffee", 3) || ValidTermStyle("red", "", 1) || ValidTermStyle("", "", 4) {
		t.Error("invalid term style boundary")
	}
}

func TestCoverPosition(t *testing.T) {
	a := testArticle(t)
	for _, position := range []string{"top", "", "bottom"} {
		if err := a.Presentation("", position, "", 0, false); err != nil || a.Snapshot().CoverPosition != position {
			t.Fatalf("position %q: %v", position, err)
		}
	}
	if a.Presentation("", "unknown", "", 0, false) == nil || a.Snapshot().CoverPosition != "bottom" {
		t.Error("invalid crop changed draft")
	}
}

func TestPrivateNoteProperties(t *testing.T) {
	a := testArticle(t)
	const raw = `{"aliases":["中文"],"date":"2025-04-11"}`
	if a.SetProperties(raw) != nil {
		t.Fatal("valid properties")
	}
	for _, s := range []string{"null", "[]", "bad", strings.Repeat(" ", 65536) + "{}"} {
		if a.SetProperties(s) == nil || a.Snapshot().Properties != raw {
			t.Fatal("invalid properties accepted")
		}
	}
}
