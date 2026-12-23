package domain

import "testing"

func TestFriendDestinations(t *testing.T) {
	for _, href := range []string{"//example.org", "javascript:alert(0)", "http://example.org", "https://admin@example.org", "https://example.org/a b"} {
		if FriendURL(href) != "" {
			t.Errorf("accepted %q", href)
		}
	}
	if FriendURL("https://Example.org:443/#top") != "https://example.org" {
		t.Fatal("duplicate root URL")
	}
	if !ValidSocial("email", "邮箱", "friend@example.org") || ValidSocial("email", "邮箱", "friend@example.org?subject=x") || ValidSocial("custom", "链接", "//evil.example") || ValidSocial("unknown", "未知", "/") {
		t.Fatal("invalid social destination handling")
	}
}
