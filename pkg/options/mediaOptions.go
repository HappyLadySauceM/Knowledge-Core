package options

import (
	"github.com/spf13/pflag"
	"github.com/spf13/viper"
	"time"
)

type MediaOptions struct {
	Driver        string        `mapstructure:"driver"`
	LocalRoot     string        `mapstructure:"local-root"`
	MaxFileBytes  int64         `mapstructure:"max-file-bytes"`
	QuotaBytes    int64         `mapstructure:"quota-bytes"`
	UploadTimeout time.Duration `mapstructure:"upload-timeout"`
	S3Endpoint    string        `mapstructure:"s3-endpoint"`
	S3Bucket      string        `mapstructure:"s3-bucket"`
	S3Region      string        `mapstructure:"s3-region"`
	S3Secure      bool          `mapstructure:"s3-secure"`
	S3AccessKey   string        `mapstructure:"s3-access-key" json:"-"`
	S3SecretKey   string        `mapstructure:"s3-secret-key" json:"-"`
}

func NewMediaOptions() MediaOptions {
	return MediaOptions{Driver: "local", LocalRoot: "data/media", MaxFileBytes: 20 << 20, QuotaBytes: 100 << 20, UploadTimeout: 2 * time.Minute, S3Secure: true}
}
func (o *MediaOptions) bindings() []optionBinding {
	return []optionBinding{
		{key: "media.driver", env: "KNOWLEDGE_CORE_MEDIA_DRIVER", value: o.Driver},
		{key: "media.local-root", env: "KNOWLEDGE_CORE_MEDIA_LOCAL_ROOT", value: o.LocalRoot},
		{key: "media.max-file-bytes", env: "KNOWLEDGE_CORE_MEDIA_MAX_FILE_BYTES", value: o.MaxFileBytes},
		{key: "media.quota-bytes", env: "KNOWLEDGE_CORE_MEDIA_QUOTA_BYTES", value: o.QuotaBytes},
		{key: "media.upload-timeout", env: "KNOWLEDGE_CORE_MEDIA_UPLOAD_TIMEOUT", value: o.UploadTimeout},
		{key: "media.s3-endpoint", env: "KNOWLEDGE_CORE_MEDIA_S3_ENDPOINT", value: o.S3Endpoint},
		{key: "media.s3-bucket", env: "KNOWLEDGE_CORE_MEDIA_S3_BUCKET", value: o.S3Bucket},
		{key: "media.s3-region", env: "KNOWLEDGE_CORE_MEDIA_S3_REGION", value: o.S3Region},
		{key: "media.s3-secure", env: "KNOWLEDGE_CORE_MEDIA_S3_SECURE", value: o.S3Secure},
		{key: "media.s3-access-key", env: "KNOWLEDGE_CORE_MEDIA_S3_ACCESS_KEY", value: o.S3AccessKey},
		{key: "media.s3-secret-key", env: "KNOWLEDGE_CORE_MEDIA_S3_SECRET_KEY", value: o.S3SecretKey},
	}
}
func (o *MediaOptions) AddFlags(fs *pflag.FlagSet)     { addFlags(fs, o.bindings()) }
func (o *MediaOptions) BindViper(v *viper.Viper) error { return bindDefaultsAndEnv(v, o.bindings()) }
func (o *MediaOptions) BindFlags(v *viper.Viper, fs *pflag.FlagSet) error {
	return bindFlags(v, fs, o.bindings())
}
