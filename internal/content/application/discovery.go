package application

import (
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"
)

var verificationCode = regexp.MustCompile(`^[A-Za-z0-9_=.-]{0,256}$`)
var measurementID = regexp.MustCompile(`^G-[A-Z0-9]{4,24}$`)

func (d Discovery) valid() bool {
	if (d.GAEnabled || d.MeasurementID != "") && !measurementID.MatchString(d.MeasurementID) {
		return false
	}
	for _, code := range []string{d.GoogleVerification, d.BingVerification, d.BaiduVerification} {
		if !verificationCode.MatchString(code) {
			return false
		}
	}
	if d.TitleTemplate != "" && (!strings.Contains(d.TitleTemplate, "{title}") || strings.ContainsAny(strings.NewReplacer("{title}", "", "{site}", "").Replace(d.TitleTemplate), "{}<>\r\n")) {
		return false
	}
	if len(d.SameAs) > 20 || utf8.RuneCountInString(d.Introduction) > 2000 {
		return false
	}
	for _, s := range []string{d.TitleTemplate, d.Entity, d.Author, d.Expertise} {
		if utf8.RuneCountInString(s) > 200 {
			return false
		}
	}
	for _, link := range d.SameAs {
		u, err := url.Parse(link)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || len(link) > 2048 || strings.ContainsAny(link, " \\") {
			return false
		}
	}
	return true
}
