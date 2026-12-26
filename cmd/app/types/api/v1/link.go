package v1

import "time"

type FriendRequest struct {
	Name        string `json:"name"`
	URL         string `json:"url"`
	Avatar      string `json:"avatar,omitempty"`
	Description string `json:"description,omitempty"`
}

type FriendResponse struct {
	ID string `json:"id"`
	FriendRequest
	Category  string    `json:"category"`
	Priority  int       `json:"priority"`
	Status    string    `json:"status"`
	Version   int64     `json:"version"`
	CreatedAt time.Time `json:"created_at"`
}

type FriendPatchRequest struct {
	Version     int64   `json:"version"`
	Name        *string `json:"name,omitempty"`
	URL         *string `json:"url,omitempty"`
	Avatar      *string `json:"avatar,omitempty"`
	Description *string `json:"description,omitempty"`
	Category    *string `json:"category,omitempty"`
	Priority    *int    `json:"priority,omitempty"`
	Status      *string `json:"status,omitempty"`
}

type FriendCreateRequest struct {
	FriendRequest
	Category string `json:"category"`
	Priority int    `json:"priority"`
}

type FriendDeleteRequest struct {
	Version int64 `json:"version"`
}
