package v1

type MCPGrantRequest struct {
	Name   string   `json:"Name"`
	Scopes []string `json:"Scopes"`
	// Unix seconds. Use 253402300799 for no expiration.
	// Unix 秒，253402300799 表示无期限。
	Expires int64 `json:"Expires"`
	Rotate  bool  `json:"Rotate"`
}

type MCPLog struct {
	DurationMS *int64 `json:"DurationMS"`
	Impact     string `json:"Impact"`
	Added      *int   `json:"Added"`
	Removed    *int   `json:"Removed"`
	TargetName string `json:"TargetName"`
	Failure    string `json:"Failure"`
	ID         string `json:"ID"`
	TokenID    string `json:"TokenID"`
	Name       string `json:"Name"`
	Operation  string `json:"Operation"`
	Target     string `json:"Target"`
	Success    bool   `json:"Success"`
	Created    int64  `json:"Created"`
}

type MCPTokenResponse struct {
	ID       string `json:"ID"`
	Name     string `json:"Name"`
	Scopes   string `json:"Scopes"`
	Expires  int64  `json:"Expires"`
	LastUsed int64  `json:"LastUsed"`
}

type MCPUsage struct {
	Day      string `json:"Day"`
	Calls    int64  `json:"Calls"`
	Failures int64  `json:"Failures"`
}

type MCPChange struct {
	FullText bool   `json:"FullText,omitempty"`
	Field    string `json:"Field"`
	Before   string `json:"Before"`
	After    string `json:"After"`
}

type MCPSwitchRequest struct {
	Enabled bool `json:"Enabled"`
}

type MCPTokensResponse struct {
	Enabled bool               `json:"enabled"`
	Tokens  []MCPTokenResponse `json:"tokens"`
	Scopes  []string           `json:"scopes"`
}

type MCPCallsResponse struct {
	Rows []MCPLog `json:"Rows"`
	More bool     `json:"More"`
}

type MCPAssetResponse struct {
	SourceGroups   []string `json:"SourceGroups"`
	ID             string   `json:"ID"`
	OrganizationID string   `json:"OrganizationID"`
	OwnerID        string   `json:"OwnerID"`
	Name           string   `json:"Name"`
	MIME           string   `json:"MIME"`
	Kind           string   `json:"Kind"`
	Visibility     string   `json:"Visibility"`
	Digest         string   `json:"Digest"`
	Size           int64    `json:"Size"`
	Generation     int64    `json:"Generation"`
}
