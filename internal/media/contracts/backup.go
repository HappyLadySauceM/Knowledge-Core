package contracts

import "context"

// BackupReader enumerates required generations without exposing persistence implementation.
// BackupReader 枚举所需代次，不暴露存储实现；调用方必须持有离线维护屏障。
type BackupReader interface {
	BackupObjects(context.Context, string, int) ([]BackupObject, error)
}

// BackupObject identifies a required immutable byte generation, never a public download address.
// BackupObject 标识恢复需要的不可变字节代次，不是公开下载地址；仅供维护模式运维契约使用。
type BackupObject struct {
	Key        string `json:"key"`
	Digest     string `json:"sha256"`
	Size       int64  `json:"size"`
	AssetID    string `json:"asset_id"`
	Generation int64  `json:"generation"`
	UploadID   string `json:"upload_id,omitempty"`
}
