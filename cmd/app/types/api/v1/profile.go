package v1

import "time"

type ProfileLink struct {
	Platform   string `json:"platform"`
	Label      string `json:"label"`
	URL        string `json:"url"`
	Visibility string `json:"visibility"`
}

type ProfileFields struct {
	Bio               string        `json:"bio"`
	BioVisibility     string        `json:"bio_visibility"`
	Website           string        `json:"website"`
	WebsiteName       string        `json:"website_name"`
	WebsiteVisibility string        `json:"website_visibility"`
	Links             []ProfileLink `json:"links"`
}

type ProfileUpdateRequest struct {
	DisplayName *string       `json:"display_name"`
	Version     int64         `json:"version"`
	Info        ProfileFields `json:"info"`
}

type ReaderEditRequest struct {
	Username      string `json:"username"`
	Email         string `json:"email"`
	DisplayName   string `json:"display_name"`
	Version       int64  `json:"version"`
	RemoveAvatar  bool   `json:"remove_avatar"`
	RemoveBio     bool   `json:"remove_bio"`
	RemoveWebsite bool   `json:"remove_website"`
	RemoveLinks   []int  `json:"remove_links"`
}

type ReaderResponse struct {
	ID          string        `json:"id"`
	Username    string        `json:"username"`
	Email       string        `json:"email"`
	DisplayName string        `json:"display_name"`
	Status      string        `json:"status"`
	CreatedAt   time.Time     `json:"created_at"`
	LastLogin   *time.Time    `json:"last_login"`
	Avatar      string        `json:"avatar"`
	Version     int64         `json:"version"`
	Info        ProfileFields `json:"info"`
}

type ReadersResponse struct {
	Rows       []ReaderResponse `json:"rows"`
	Total      int64            `json:"total"`
	Registered int64            `json:"registered"`
	Disabled   int64            `json:"disabled"`
}

type PublicProfileResponse struct {
	Username    string        `json:"username"`
	DisplayName string        `json:"display_name"`
	Avatar      string        `json:"avatar"`
	Bio         string        `json:"bio"`
	Website     string        `json:"website"`
	WebsiteName string        `json:"website_name"`
	Links       []ProfileLink `json:"links"`
}

type AvatarRequest struct {
	Version int64  `json:"version"`
	Image   string `json:"image"`
}

type ReaderActionResponse struct {
	Link string `json:"link"`
}
