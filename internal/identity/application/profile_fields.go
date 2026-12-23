package application

import (
	"net/mail"
	"net/url"
	"strings"
	"unicode/utf8"
)

type Social struct {
	Platform   string `json:"platform"`
	Label      string `json:"label"`
	URL        string `json:"url"`
	Visibility string `json:"visibility"`
}
type Profile struct {
	Bio               string   `json:"bio"`
	BioVisibility     string   `json:"bio_visibility"`
	Website           string   `json:"website"`
	WebsiteName       string   `json:"website_name"`
	WebsiteVisibility string   `json:"website_visibility"`
	Links             []Social `json:"links"`
}

func validVisibility(v string) bool { return v == "private" || v == "members" || v == "public" }
func validWebsite(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && len(raw) <= 2048 && u.Scheme == "https" && u.Hostname() != "" && u.User == nil && !strings.ContainsAny(raw, "\\ \n\r\t")
}
func (p Profile) Validate() bool {
	if !validVisibility(p.BioVisibility) || !validVisibility(p.WebsiteVisibility) || utf8.RuneCountInString(p.Bio) > 500 || utf8.RuneCountInString(p.WebsiteName) > 60 || p.Website != "" && !validWebsite(p.Website) || len(p.Links) > 20 {
		return false
	}
	for _, l := range p.Links {
		if !validVisibility(l.Visibility) || strings.TrimSpace(l.Label) == "" || utf8.RuneCountInString(l.Label) > 60 {
			return false
		}
		switch l.Platform {
		case "email":
			addr, e := mail.ParseAddress(l.URL)
			if e != nil || addr.Address != l.URL || len(l.URL) > 254 || strings.ContainsAny(l.URL, "?#%&") {
				return false
			}
		case "website", "custom", "weibo", "facebook", "rss", "github", "bilibili", "douyin", "cc":
			if !validWebsite(l.URL) {
				return false
			}
		default:
			return false
		}
	}
	return true
}

// VisibleTo filters private fields before they leave identity.
// VisibleTo 在资料离开身份模块前过滤不可见字段。
func (p Profile) VisibleTo(self, member bool) Profile {
	visible := func(v string) bool { return self || v == "public" || member && v == "members" }
	if !visible(p.BioVisibility) {
		p.Bio = ""
	}
	if !visible(p.WebsiteVisibility) {
		p.Website = ""
		p.WebsiteName = ""
	}
	links := []Social{}
	for _, l := range p.Links {
		if visible(l.Visibility) {
			links = append(links, l)
		}
	}
	p.Links = links
	return p
}
