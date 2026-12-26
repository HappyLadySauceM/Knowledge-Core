package v1

import "time"

type InstallRequest struct {
	Version        string `json:"version"`
	ManifestSHA256 string `json:"manifest_sha256"`
}

type UpdateJobResponse struct {
	InstallRequest
	ID       string     `json:"id"`
	Actor    string     `json:"actor"`
	From     string     `json:"from"`
	Phase    string     `json:"phase"`
	FailedAt string     `json:"failed_at,omitempty"`
	Backup   string     `json:"backup,omitempty"`
	Started  time.Time  `json:"started"`
	Finished *time.Time `json:"finished,omitempty"`
}

type SQLiteMigration struct {
	Name   string `json:"name"`
	SHA256 string `json:"sha256"`
}

type ReleaseMigrations struct {
	SQLite []SQLiteMigration `json:"sqlite"`
}

type ReleaseResponse struct {
	ManifestSHA256     string            `json:"manifest_sha256"`
	RollbackCompatible bool              `json:"rollback_compatible"`
	Migrations         ReleaseMigrations `json:"migrations"`
	SourceBranch       string            `json:"source_branch"`
	Version            string            `json:"version"`
	Commit             string            `json:"commit"`
	PublishedAt        time.Time         `json:"published_at"`
	Notes              string            `json:"notes"`
	Platform           string            `json:"platform"`
	Runtime            string            `json:"runtime"`
	MinLauncher        int               `json:"min_launcher"`
	MinVersion         string            `json:"min_version"`
	Archive            string            `json:"archive"`
	Size               int64             `json:"size"`
	SHA256             string            `json:"sha256"`
}

type UpdateStatusResponse struct {
	Current    VersionResponse     `json:"current"`
	State      string              `json:"state"`
	Checking   bool                `json:"checking"`
	CheckedAt  *time.Time          `json:"checked_at,omitempty"`
	VerifiedAt *time.Time          `json:"verified_at,omitempty"`
	Latest     *ReleaseResponse    `json:"latest,omitempty"`
	Managed    bool                `json:"managed"`
	Jobs       []UpdateJobResponse `json:"jobs,omitempty"`
	Combined   bool                `json:"combined"`
}
