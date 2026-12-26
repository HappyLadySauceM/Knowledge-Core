package application

import (
	"slices"
	"unicode/utf8"

	"github.com/HappyLadySauceM/Knowledge-Core/internal/content/domain"
)

func sidebarImages(items []SidebarItem) ([]string, error) {
	if len(items) > 24 {
		return nil, ErrInvalid
	}
	seen := map[string]bool{}
	var images []string
	for _, w := range items {
		if w.ID == "" || len(w.ID) > 64 || seen[w.ID] || w.MobileOnly && w.DesktopOnly ||
			!slices.Contains([]string{"profile", "tags", "recent", "archives", "stats", "markdown", "image", "links"}, w.Type) ||
			!slices.Contains([]string{"", "default", "gradient", "solid", "image"}, w.Background) ||
			!slices.Contains([]string{"", "count", "name"}, w.Sort) ||
			!slices.Contains([]string{"", "tags", "clock", "calendar", "star", "link", "book", "user", "chart", "image", "none"}, w.Icon) ||
			w.Limit < 0 || w.Limit > 100 || len(w.Links) > 24 || len(w.Tags) > 100 || len(w.Hide) > 20 || len(w.Exclude) > 4 ||
			utf8.RuneCountInString(w.Title) > 60 || utf8.RuneCountInString(w.Alt) > 240 || utf8.RuneCountInString(w.Button) > 60 ||
			utf8.RuneCountInString(w.Markdown) > 10000 || !domain.ValidTermStyle(w.Color, "", 0) || !domain.ValidTermStyle(w.EndColor, "", 0) ||
			domain.ValidateProfile(w.Avatar, w.Nickname, w.Bio, "", "", "", w.Github, w.Website) != nil ||
			w.URL != "" && !domain.ValidFooterLink("", "link", w.URL) {
			return nil, ErrInvalid
		}
		seen[w.ID] = true
		for _, page := range w.Exclude {
			if !slices.Contains([]string{"home", "categories", "tags", "archives"}, page) {
				return nil, ErrInvalid
			}
		}
		for _, values := range [][]string{w.Hide, w.Tags, {w.Category}} {
			for _, v := range values {
				if len(v) > 256 {
					return nil, ErrInvalid
				}
			}
		}
		for _, l := range w.Links {
			if !domain.ValidFooterLink("", l.Label, l.URL) {
				return nil, ErrInvalid
			}
		}
		for _, id := range []string{w.Avatar, w.Image} {
			if id == "" {
				continue
			}
			if !domain.ValidArticleID(id) {
				return nil, ErrInvalid
			}
			if !slices.Contains(images, id) {
				images = append(images, id)
			}
		}
	}
	return images, nil
}
