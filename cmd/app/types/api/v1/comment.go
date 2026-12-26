package v1

import "time"

type CommentRequest struct {
	Nickname string `json:"nickname"`
	Body     string `json:"body" binding:"required"`
}

type ModerateCommentRequest struct {
	Status string `json:"status" binding:"required" enums:"approved,rejected,delete"`
	Reply  string `json:"reply"`
}

type CommentResponse struct {
	Title       string    `json:"title,omitempty"`
	ID          string    `json:"id"`
	ArticleID   string    `json:"article_id"`
	Nickname    string    `json:"nickname"`
	Body        string    `json:"body"`
	Status      string    `json:"status"`
	Reply       string    `json:"reply"`
	CreatedAt   time.Time `json:"created_at"`
	Username    string    `json:"username,omitempty"`
	HasAvatar   bool      `json:"has_avatar,omitempty"`
	Website     string    `json:"website,omitempty"`
	WebsiteName string    `json:"website_name,omitempty"`
}

type CommentPageResponse struct {
	Rows  []CommentResponse `json:"rows"`
	Total int64             `json:"total"`
}
