package v1

type AISettings struct {
	Version      int64  `json:"Version"`
	URL          string `json:"URL"`
	SummaryModel string `json:"SummaryModel"`
	ChatModel    string `json:"ChatModel"`
	Prompt       string `json:"Prompt"`
	Summary      bool   `json:"Summary"`
	Chat         bool   `json:"Chat"`
	Minute       int    `json:"Minute"`
	Daily        int    `json:"Daily"`
	Total        int    `json:"Total"`
	Output       int    `json:"Output"`
}

type AISettingsRequest struct {
	AISettings
	Key   string `json:"Key"`
	Clear bool   `json:"Clear"`
}

type AISettingsResponse struct {
	AISettings
	HasKey bool `json:"HasKey"`
	Ready  bool `json:"Ready"`
}

type SummaryRequest struct {
	Title string `json:"Title"`
	Body  string `json:"Body"`
}

type AIUsageResponse struct {
	Day      string `json:"Day"`
	Kind     string `json:"Kind"`
	Calls    int64  `json:"Calls"`
	Failures int64  `json:"Failures"`
	Tokens   int64  `json:"Tokens"`
}

type AICallResponse struct {
	InputTokens  *int   `json:"InputTokens"`
	OutputTokens *int   `json:"OutputTokens"`
	Failure      string `json:"Failure"`
	ID           string `json:"ID"`
	Created      int64  `json:"Created"`
	Kind         string `json:"Kind"`
	Model        string `json:"Model"`
	Tokens       int    `json:"Tokens"`
	Success      bool   `json:"Success"`
	DurationMS   int64  `json:"DurationMS"`
}

type ChatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type ChatRequest struct {
	Question string        `json:"Question"`
	Slug     string        `json:"Slug"`
	History  []ChatMessage `json:"History"`
}

type ChatSource struct {
	Title string `json:"Title"`
	Slug  string `json:"Slug"`
}

type ChatConfigResponse struct {
	Enabled bool `json:"enabled"`
}

type ChatEvent struct {
	Text    *string       `json:"text,omitempty"`
	Error   string        `json:"error,omitempty"`
	Sources *[]ChatSource `json:"sources,omitempty"`
}

type AICallsResponse struct {
	Rows []AICallResponse `json:"Rows"`
	More bool             `json:"More"`
}
