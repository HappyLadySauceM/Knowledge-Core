package assembly

import (
	"context"
	media "github.com/HappyLadySauceM/Knowledge-Core/internal/media/application"
	contracts "github.com/HappyLadySauceM/Knowledge-Core/internal/media/contracts"
	infrastructure "github.com/HappyLadySauceM/Knowledge-Core/internal/media/infrastructure"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/config"
	"gorm.io/gorm"
)

// RecoveryBytes binds a configured byte adapter with an empty-target check, without starting workers.
// RecoveryBytes 为离线维护绑定字节适配器和空目标检查，不启动后台 worker。
type RecoveryBytes interface {
	media.BlobStore
	Empty(context.Context) (bool, error)
}

func OpenMediaRecoveryBytes(ctx context.Context, cfg config.MediaConfig) (RecoveryBytes, error) {
	if cfg.Driver == "local" {
		return infrastructure.NewLocalBytes(cfg.LocalRoot)
	}
	return infrastructure.NewS3Bytes(ctx, infrastructure.S3Options{Endpoint: cfg.S3Endpoint, Bucket: cfg.S3Bucket, Region: cfg.S3Region, AccessKey: cfg.S3AccessKey, SecretKey: cfg.S3SecretKey, Secure: cfg.S3Secure})
}

func MediaBackupReader(db *gorm.DB) contracts.BackupReader { return infrastructure.NewStore(db) }
