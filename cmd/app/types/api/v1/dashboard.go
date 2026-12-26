package v1

type ArticleBatchItem struct {
	ID       string `json:"id" binding:"required"`
	Revision int64  `json:"revision" binding:"gt=0"`
	Version  int64  `json:"version" binding:"gt=0"`
}

type ArticleBatchRequest struct {
	Action string             `json:"action" binding:"oneof=publish unpublish delete"`
	Items  []ArticleBatchItem `json:"items" binding:"min=1,max=50,dive"`
}

type ArticleBatchResult struct {
	ID      string `json:"id"`
	Success bool   `json:"success"`
}

type DashboardResponse struct {
	PendingLinks int64          `json:"pending_links"`
	Published    int64          `json:"published"`
	Drafts       int64          `json:"drafts"`
	Pending      int64          `json:"pending"`
	Media        int64          `json:"media"`
	Trend        map[string]int `json:"trend"`
	Categories   map[string]int `json:"categories"`
	Tags         map[string]int `json:"tags"`
}

type ArticlePageResponse struct {
	Rows  []ArticleResponse `json:"rows"`
	Total int64             `json:"total"`
}
