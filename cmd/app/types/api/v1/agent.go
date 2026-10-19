package v1

// ModelConnectionResponse never contains plaintext or encrypted credentials.
// ModelConnectionResponse 不包含明文或密文凭据。
type ModelConnectionResponse struct {
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	Protocol      string   `json:"protocol"`
	BaseURL       string   `json:"base_url"`
	Models        []string `json:"models"`
	KeyConfigured bool     `json:"key_configured"`
	Version       int64    `json:"version"`
}
type ModelConnectionRequest struct {
	Name            string   `json:"name" binding:"required,max=200"`
	Protocol        string   `json:"protocol" binding:"required,oneof=openai anthropic gemini"`
	BaseURL         string   `json:"base_url" binding:"required,max=2048"`
	Models          []string `json:"models" binding:"required,min=1,max=50"`
	APIKey          string   `json:"api_key" binding:"max=8192"`
	ExpectedVersion int64    `json:"expected_version" binding:"min=0"`
}
type AgentResponse struct {
	SkillIDs     []string `json:"skill_ids"`
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Duty         string   `json:"duty"`
	Prompt       string   `json:"prompt"`
	ConnectionID string   `json:"connection_id"`
	Model        string   `json:"model"`
	Enabled      bool     `json:"enabled"`
	Version      int64    `json:"version"`
}
type AgentRequest struct {
	SkillIDs        []string `json:"skill_ids" binding:"max=10,dive,max=80"`
	Name            string   `json:"name" binding:"required,max=100"`
	Duty            string   `json:"duty" binding:"max=1000"`
	Prompt          string   `json:"prompt" binding:"required,max=16000"`
	ConnectionID    string   `json:"connection_id" binding:"required,uuid"`
	Model           string   `json:"model" binding:"required,max=200"`
	Enabled         bool     `json:"enabled"`
	ExpectedVersion int64    `json:"expected_version" binding:"min=0"`
}
type ModelProbeRequest struct {
	Model string `json:"model" binding:"required,max=200"`
}
type ModelProbeResponse struct {
	Message string `json:"message"`
}
