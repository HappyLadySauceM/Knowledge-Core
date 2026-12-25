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

func TestPublicSitePages(t *testing.T) {
	for _, date := range []string{"2025-02-29", "9999-01-01", "0000-01-01"} {
		if ValidSitePages(date, "", "", "", "", "") {
			t.Errorf("accepted %s", date)
		}
	}
	if !ValidSitePages("2024-02-29", "", "", "", "", "简介") || ValidSitePages("", "", "", "", "", strings.Repeat("文", 20001)) {
		t.Error("site page bounds")
	}
	for _, href := range []string{"javascript:alert(1)", "//example.org", "/\\example.org", "https://user@example.org", "http://example.org"} {
		if ValidFooterLink("导航", "链接", href) {
			t.Errorf("accepted %s", href)
		}
	}
	for _, href := range []string{"/archives#2026-01", "https://example.org/info"} {
		if !ValidFooterLink("导航", "链接", href) {
			t.Errorf("rejected %s", href)
		}
	}
}

func TestProjectPageSources(t *testing.T) {
	const id = "11111111-1111-4111-8111-111111111111"
	for _, tc := range []struct {
		format, slug, source string
		valid                bool
	}{
		{"bundle", "demo", "asset:" + id, true},
		{"bundle", "demo", id, false},
		{"bundle", "demo", "asset:" + id + "/other", false},
		{"hero-link", "home-hero", id, true},
		{"hero-link", "demo", id, false},
		{"hero-link", "home-hero", "https://example.com", false},
	} {
		v := PageRevisionState{Title: "Demo", Layout: "site", Format: tc.format, Slug: tc.slug, Source: tc.source}
		if (v.Validate() == nil) != tc.valid {
			t.Errorf("unexpected validation for %+v", tc)
		}
	}
}
