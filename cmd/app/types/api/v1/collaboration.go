package v1

type GroupParticipant struct {
	ID   string `json:"id"`
	Kind string `json:"kind"`
}
type GroupRequest struct {
	Name            string             `json:"name"`
	Avatar          string             `json:"avatar"`
	Announcement    string             `json:"announcement"`
	Participants    []GroupParticipant `json:"participants"`
	ExpectedVersion int64              `json:"expected_version"`
}
type GroupResponse struct {
	ID             string             `json:"id"`
	OrganizationID string             `json:"organization_id"`
	OwnerID        string             `json:"owner_id"`
	Name           string             `json:"name"`
	Avatar         string             `json:"avatar"`
	Announcement   string             `json:"announcement"`
	Participants   []GroupParticipant `json:"participants"`
	Version        int64              `json:"version"`
	LastSequence   int64              `json:"last_sequence"`
	ReadSequence   int64              `json:"read_sequence"`
	References     []MessageReference `json:"references"`
}
type GroupReferencesRequest struct {
	References      []MessageReference `json:"references"`
	ExpectedVersion int64              `json:"expected_version"`
}
type GroupOwnershipRequest struct {
	UserID          string `json:"user_id"`
	ExpectedVersion int64  `json:"expected_version"`
}
type MessageReference struct {
	Kind     string `json:"kind"`
	ID       string `json:"id"`
	Revision int64  `json:"revision"`
}
type MessageRequest struct {
	Body       string             `json:"body"`
	ReplyToID  string             `json:"reply_to_id"`
	ClientKey  string             `json:"client_key"`
	References []MessageReference `json:"references"`
	Mentions   []GroupParticipant `json:"mentions"`
}
type GroupMessageResponse struct {
	ID          string             `json:"id"`
	GroupID     string             `json:"group_id"`
	AuthorID    string             `json:"author_id"`
	AuthorKind  string             `json:"author_kind"`
	Body        string             `json:"body"`
	ReplyToID   string             `json:"reply_to_id"`
	RunID       string             `json:"run_id"`
	ReplyRunIDs []string           `json:"reply_run_ids,omitempty"`
	Sequence    int64              `json:"sequence"`
	CreatedAt   int64              `json:"created_at"`
	References  []MessageReference `json:"references"`
	Mentions    []GroupParticipant `json:"mentions"`
}
type ReadCursorRequest struct {
	Sequence int64 `json:"sequence"`
}
