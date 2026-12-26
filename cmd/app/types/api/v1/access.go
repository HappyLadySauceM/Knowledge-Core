package v1

type AuthChannel struct {
	Enabled   bool   `json:"Enabled"`
	HasSecret bool   `json:"HasSecret"`
	ClientID  string `json:"ClientID"`
	Secret    string `json:"Secret"`
	Callback  string `json:"Callback"`
}

type AuthSettings struct {
	Version  int64                  `json:"Version"`
	Ready    bool                   `json:"Ready"`
	Force    bool                   `json:"Force"`
	Channels map[string]AuthChannel `json:"Channels"`
}

type AuthOptionsResponse struct {
	Providers []string `json:"providers"`
	Mail      bool     `json:"mail"`
	Recovery  bool     `json:"recovery"`
	Verify    bool     `json:"verify"`
}

type IdentitiesResponse struct {
	Bound    map[string]bool `json:"bound"`
	Password bool            `json:"password"`
	Verified bool            `json:"verified"`
}

type OAuthStartResponse struct {
	URL string `json:"url"`
}

type AffectedResponse struct {
	Affected int64 `json:"affected"`
}

type SessionTokenResponse struct {
	CSRFToken string `json:"csrf_token"`
}

type LoginResponse struct {
	User      UserResponse `json:"user"`
	CSRFToken string       `json:"csrf_token"`
}
