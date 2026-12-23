package domain

import (
	"net/mail"
	"net/url"
	"strings"
	"unicode/utf8"
)

// FriendURL normalizes the host and root path for duplicate detection.
// FriendURL 统一主机名和根路径，避免同一站点重复申请。
func FriendURL(raw string) string {
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || len(raw) > 1000 || strings.ContainsAny(raw, " \\") {
		return ""
	}
	u.Host = strings.TrimSuffix(strings.ToLower(u.Host), ":443")
	if u.Path == "/" {
		u.Path = ""
	}
	u.Fragment = ""
	return u.String()
}

// ValidSocial restricts email destinations to a single mailbox.
// ValidSocial 限定邮箱入口只能填写单一邮箱地址。
func ValidSocial(platform, label, href string) bool {
	if utf8.RuneCountInString(label) > 60 || strings.TrimSpace(label) == "" {
		return false
	}
	switch platform {
	case "email":
		a, err := mail.ParseAddress(href)
		return err == nil && a.Address == href && !strings.ContainsAny(href, "?&#%") && len(href) <= 254
	case "rss", "custom", "website", "weibo", "facebook", "github", "bilibili", "douyin", "cc":
		return ValidFooterLink("", label, href)
	}
	return false
}

// CanModerateLink allows pausing public links and rejecting pending applications.
// CanModerateLink 限制暂停操作只能用于已发布的友链。
func CanModerateLink(from, to string) bool {
	return from == to || to == "approved" || (to == "paused" && from == "approved") || (to == "rejected" && from == "pending")
}
