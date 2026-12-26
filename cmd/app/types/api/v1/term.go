package v1

type TermRequest struct {
	Color    string `json:"color"`
	Icon     string `json:"icon"`
	Priority int    `json:"priority"`
	Name     string `json:"name"`
}

type TermResponse struct {
	Color    string `json:"color"`
	Icon     string `json:"icon"`
	Priority int    `json:"priority"`
	Kind     string `json:"kind"`
	Slug     string `json:"slug"`
	Name     string `json:"name"`
}
