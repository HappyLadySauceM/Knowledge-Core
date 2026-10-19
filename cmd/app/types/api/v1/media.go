package v1

// AssetResponse intentionally excludes internal storage paths and object keys.
// AssetResponse 有意排除内部存储路径和对象键。
type AssetResponse struct {
	ID         string `json:"id"`
	OwnerID    string `json:"owner_id"`
	Name       string `json:"name"`
	MIME       string `json:"mime"`
	Kind       string `json:"kind"`
	Visibility string `json:"visibility"`
	Size       int64  `json:"size"`
	Generation int64  `json:"generation"`
	Digest     string `json:"digest"`
}
type UploadRequest struct {
	AssetID                  string `json:"asset_id"`
	Name                     string `json:"name" binding:"required"`
	Size                     int64  `json:"size" binding:"gte=0"`
	ExpectedGeneration       int64  `json:"expected_generation"`
	ConfirmPublicReplacement bool   `json:"confirm_public_replacement"`
	TextEdit                 bool   `json:"text_edit"`
}
type UploadResponse struct {
	ID        string `json:"id"`
	AssetID   string `json:"asset_id"`
	ExpiresAt int64  `json:"expires_at"`
}
type UploadBatchRequest struct {
	Files []UploadRequest `json:"files" binding:"required,min=1,max=30,dive"`
}
type UploadItemResponse struct {
	Index  int             `json:"index"`
	Upload *UploadResponse `json:"upload,omitempty"`
	Error  string          `json:"error,omitempty"`
}
type AssetMutationRequest struct {
	Name               string `json:"name"`
	Visibility         string `json:"visibility"`
	ExpectedGeneration int64  `json:"expected_generation" binding:"required,gt=0"`
}
type AssetBatchRequest struct {
	Action string           `json:"action" binding:"required,oneof=public private delete"`
	Items  []AssetBatchItem `json:"items" binding:"required,min=1,max=30,dive"`
}
type AssetBatchItem struct {
	ID                 string `json:"id" binding:"required"`
	ExpectedGeneration int64  `json:"expected_generation" binding:"required,gt=0"`
}
type AssetBatchResult struct {
	ID    string         `json:"id"`
	Asset *AssetResponse `json:"asset,omitempty"`
	Error string         `json:"error,omitempty"`
}
type AssetReferenceResponse struct {
	Kind   string `json:"kind"`
	ID     string `json:"id"`
	Slot   string `json:"slot"`
	Title  string `json:"title"`
	Public bool   `json:"public"`
}
