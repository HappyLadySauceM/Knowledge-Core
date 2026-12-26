package v1

type CallFilter struct {
	Source    string `form:"source" binding:"omitempty,oneof=AI MCP"`
	Status    string `form:"status" binding:"omitempty,oneof=ok failed"`
	Token     string `form:"token" binding:"max=100"`
	Operation string `form:"operation" binding:"max=100"`
	Group     string `form:"group" binding:"max=40"`
	Impact    string `form:"impact" binding:"max=40"`
	Target    string `form:"target" binding:"max=100"`
	Failure   string `form:"failure" binding:"max=200"`
	Hour      *int   `form:"hour" binding:"omitempty,min=0,max=23"`
	Latency   string `form:"latency" binding:"max=40"`
	Search    string `form:"q" binding:"max=120"`
	Cursor    string `form:"cursor" binding:"max=150"`
}

type Event struct {
	ID           string `json:"ID"`
	Source       string `json:"Source"`
	Operation    string `json:"Operation"`
	TokenID      string `json:"TokenID"`
	Name         string `json:"Name"`
	Target       string `json:"Target"`
	TargetName   string `json:"TargetName"`
	Failure      string `json:"Failure"`
	Impact       string `json:"Impact"`
	Created      int64  `json:"Created"`
	Success      bool   `json:"Success"`
	DurationMS   *int64 `json:"DurationMS"`
	Tokens       int    `json:"Tokens"`
	InputTokens  *int   `json:"InputTokens"`
	OutputTokens *int   `json:"OutputTokens"`
	Added        *int   `json:"Added"`
	Removed      *int   `json:"Removed"`
}

type Totals struct {
	Reported int   `json:"Reported"`
	AI       int   `json:"AI"`
	MCP      int   `json:"MCP"`
	Failures int   `json:"Failures"`
	Tokens   int   `json:"Tokens"`
	Measured int   `json:"Measured"`
	Active   int   `json:"Active"`
	TimeMS   int64 `json:"TimeMS"`
}

type Daily struct {
	Totals
	Input  int `json:"Input"`
	Output int `json:"Output"`
	Split  int `json:"Split"`
}

type KeyStats struct {
	Name     string `json:"Name"`
	Calls    int    `json:"Calls"`
	Failures int    `json:"Failures"`
	Last     int64  `json:"Last"`
}

type ArticleStats struct {
	Name  string `json:"Name"`
	Edits int    `json:"Edits"`
}

type CallBucket struct {
	Start   int64 `json:"Start"`
	Success int   `json:"Success"`
	Failed  int   `json:"Failed"`
}

type CallReportResponse struct {
	Volume       []CallBucket             `json:"Volume,omitempty"`
	Comparable   bool                     `json:"Comparable"`
	Current      Totals                   `json:"Current"`
	Previous     Totals                   `json:"Previous"`
	Days         map[string]*Daily        `json:"Days"`
	Hours        [24]int                  `json:"Hours"`
	Keys         map[string]*KeyStats     `json:"Keys"`
	Groups       map[string]int           `json:"Groups"`
	Tools        map[string]int           `json:"Tools"`
	Kinds        map[string]int           `json:"Kinds"`
	Failures     map[string]int           `json:"Failures"`
	Latency      map[string]int           `json:"Latency"`
	Impact       map[string]int           `json:"Impact"`
	Articles     map[string]*ArticleStats `json:"Articles"`
	Added        int                      `json:"Added"`
	Removed      int                      `json:"Removed"`
	Compared     int                      `json:"Compared"`
	Legacy       int                      `json:"Legacy"`
	Unclassified int                      `json:"Unclassified"`
	P95          int64                    `json:"P95"`
	P99          int64                    `json:"P99"`
	Rows         []Event                  `json:"Rows"`
	Next         string                   `json:"Next"`
}

type CallWindow struct {
	Days int `form:"days,default=365" binding:"min=1,max=365"`
	Page int `form:"page,default=1" binding:"min=1,max=10000000"`
}
