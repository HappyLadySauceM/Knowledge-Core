package domain

import "unicode/utf8"

// ValidateAppearance accepts only stable raster asset IDs and bounded plain metadata.
// ValidateAppearance 仅接受稳定位图素材 ID 和有界纯文本元数据。
func ValidateAppearance(logo, color, theme, seoTitle, seoDescription, share string) error {
	if (logo != "" && !ValidArticleID(logo)) || (share != "" && !ValidArticleID(share)) || !colorPattern.MatchString(color) || (theme != "light" && theme != "dark" && theme != "system") || !utf8.ValidString(seoTitle) || !utf8.ValidString(seoDescription) || len(seoTitle) > 200 || len(seoDescription) > 2000 {
		return ErrInvalid
	}
	return nil
}
