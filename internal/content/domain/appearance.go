package domain

import (
	"net/url"
	"strings"
	"time"
	"unicode/utf8"
)

// ValidateAppearance accepts only stable raster asset IDs and bounded plain metadata.
// ValidateAppearance 仅接受稳定位图素材 ID 和有界纯文本元数据。
func ValidateAppearance(logo, color, theme, seoTitle, seoDescription, share string) error {
	if (logo != "" && !ValidArticleID(logo)) || (share != "" && !ValidArticleID(share)) || !colorPattern.MatchString(color) || (theme != "light" && theme != "dark" && theme != "system") || !utf8.ValidString(seoTitle) || !utf8.ValidString(seoDescription) || len(seoTitle) > 200 || len(seoDescription) > 2000 {
		return ErrInvalid
	}
	return nil
}

func ValidateProfile(avatar, nickname, bio, slogan, subtitle, announcement, github, website string) error {
	if avatar != "" && !ValidArticleID(avatar) {
		return ErrInvalid
	}
	for _, s := range []string{nickname, bio, slogan, subtitle, announcement} {
		if utf8.RuneCountInString(s) > 240 {
			return ErrInvalid
		}
	}
	for _, s := range []string{github, website} {
		if s != "" {
			u, err := url.Parse(s)
			if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || len(s) > 500 {
				return ErrInvalid
			}
		}
	}
	return nil
}
func ValidTermStyle(color, icon string, priority int) bool {
	return (color == "" || colorPattern.MatchString(color)) && len(icon) <= 28 && priority >= 0 && priority <= 3
}

// ValidSitePages bounds public text and rejects future launch dates.
// ValidSitePages 限制公开内容长度，建站日期不能晚于今天。
func ValidSitePages(founded, icp, police, copyright, title, body string) bool {
	if founded != "" {
		day, err := time.Parse(time.DateOnly, founded)
		if err != nil || day.Year() < 1 || day.After(time.Now().UTC()) {
			return false
		}
	}
	return utf8.RuneCountInString(icp) <= 80 && utf8.RuneCountInString(police) <= 80 && utf8.RuneCountInString(copyright) <= 240 && utf8.RuneCountInString(title) <= 100 && utf8.RuneCountInString(body) <= 20000
}

// ValidFooterLink accepts site paths and HTTPS destinations without credentials.
// ValidFooterLink 允许站内绝对路径和不含凭据的 HTTPS 地址。
func ValidFooterLink(group, label, href string) bool {
	if strings.TrimSpace(label) == "" || utf8.RuneCountInString(label) > 60 || utf8.RuneCountInString(group) > 30 || len(href) > 1000 || strings.ContainsAny(href, " \\") {
		return false
	}
	u, err := url.Parse(href)
	if err != nil || u.User != nil {
		return false
	}
	if strings.HasPrefix(href, "/") {
		return !strings.HasPrefix(href, "//")
	}
	return u.Scheme == "https" && u.Hostname() != ""
}
