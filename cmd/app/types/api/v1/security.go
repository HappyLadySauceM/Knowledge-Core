package v1

type SecurityPolicy struct {
	Version       int64            `json:"Version"`
	Pair          int              `json:"Pair"`
	PairMinutes   int              `json:"PairMinutes"`
	LockMinutes   int              `json:"LockMinutes"`
	Repeat        int              `json:"Repeat"`
	RepeatMinutes int              `json:"RepeatMinutes"`
	Account       int              `json:"Account"`
	IPs           int              `json:"IPs"`
	Source        int              `json:"Source"`
	Accounts      int              `json:"Accounts"`
	SourceMinutes int              `json:"SourceMinutes"`
	SourceLock    int              `json:"SourceLock"`
	SourceRepeat  int              `json:"SourceRepeat"`
	Days          int              `json:"Days"`
	Rates         map[string]int64 `json:"Rates"`
}

type SecurityEventResponse struct {
	ID      string `json:"ID"`
	UserID  string `json:"UserID"`
	IP      string `json:"IP"`
	Device  string `json:"Device"`
	Kind    string `json:"Kind"`
	Level   string `json:"Level"`
	Detail  string `json:"Detail"`
	Actor   string `json:"Actor"`
	Created int64  `json:"Created"`
	UntilAt int64  `json:"UntilAt"`
}

type RestrictionRequest struct {
	IP      string `json:"IP"`
	Reason  string `json:"Reason"`
	Minutes int    `json:"Minutes"`
}

type SecurityOverviewResponse struct {
	Counts map[string]int64 `json:"counts"`
	Memory bool             `json:"memory"`
	Proxy  bool             `json:"proxy"`
	IP     string           `json:"ip"`
}
