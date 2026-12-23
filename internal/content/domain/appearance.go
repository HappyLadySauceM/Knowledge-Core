package domain

import (
	"net/url"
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
