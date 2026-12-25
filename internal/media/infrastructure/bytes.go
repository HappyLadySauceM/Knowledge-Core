package infrastructure

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"os"
	"path"
	"regexp"
	"strings"

	"github.com/HappyLadySauceM/Knowledge-Core/internal/media/application"
	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

var objectKeyPattern = regexp.MustCompile(`^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$`)
var errBytes = errors.New("attachment byte storage unavailable")

// observedReader enforces context and records a bounded signature while hashing the actual stream.
// observedReader 检查 context、记录有界签名，并对实际字节流计算哈希。
type observedReader struct {
	ctx    context.Context
	source io.Reader
	prefix []byte
	count  int64
	hash   interface {
		Write([]byte) (int, error)
		Sum([]byte) []byte
	}
}

func observe(ctx context.Context, r io.Reader, size int64) *observedReader {
	return &observedReader{ctx: ctx, source: io.LimitReader(r, size+1), prefix: make([]byte, 0, 512), hash: sha256.New()}
}
func (r *observedReader) Read(p []byte) (int, error) {
	if e := r.ctx.Err(); e != nil {
		return 0, e
	}
	n, e := r.source.Read(p)
	r.count += int64(n)
	_, _ = r.hash.Write(p[:n])
	if len(r.prefix) < 512 {
		r.prefix = append(r.prefix, p[:min(n, 512-len(r.prefix))]...)
	}
	return n, e
}
func (r *observedReader) info(name string) application.ObjectInfo {
	mime := http.DetectContentType(r.prefix)
	kind := "other"
	switch mime {
	case "image/png", "image/jpeg", "image/gif", "image/webp":
		kind = "image"
	case "application/pdf":
		kind = "document"
	case "application/zip", "application/x-gzip", "application/x-rar-compressed":
		kind = "archive"
	}
	ext := strings.ToLower(path.Ext(name))
	switch ext {
	case ".doc", ".dot", ".xls", ".xlt", ".ppt", ".pps", ".pot", ".wps", ".et", ".dps", ".rtf", ".pdf", ".txt", ".md", ".markdown", ".mdx", ".csv", ".tsv", ".tex", ".log", ".rst", ".org":
		if kind == "other" {
			kind = "document"
		}
	case ".docx", ".docm", ".dotx", ".dotm", ".xlsx", ".xlsm", ".xlsb", ".xltx", ".xltm", ".pptx", ".pptm", ".ppsx", ".ppsm", ".potx", ".potm", ".odt", ".ods", ".odp", ".odg", ".ott", ".ots", ".otp", ".epub", ".pages", ".numbers", ".key":
		if kind == "other" || mime == "application/zip" {
			kind = "document"
		}
	case ".zip", ".zipx", ".rar", ".7z", ".tar", ".gz", ".gzip", ".tgz", ".bz", ".bz2", ".tbz", ".tbz2", ".xz", ".txz", ".zst", ".tzst", ".lz", ".lzma", ".lz4", ".cab", ".arj", ".tarball":
		if kind == "other" {
			kind = "archive"
		}
	}
	if mime == "application/zip" {
		switch ext {
		case ".docx":
			mime = "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
		case ".xlsx":
			mime = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
		case ".pptx":
			mime = "application/vnd.openxmlformats-officedocument.presentationml.presentation"
		}
	}
	return application.ObjectInfo{Size: r.count, Digest: hex.EncodeToString(r.hash.Sum(nil)), MIME: mime, Kind: kind}
}

type LocalBytes struct{ root *os.Root }

func NewLocalBytes(directory string) (*LocalBytes, error) {
	if e := os.MkdirAll(directory, 0700); e != nil {
		return nil, errBytes
	}
	root, e := os.OpenRoot(directory)
	if e != nil {
		return nil, errBytes
	}
	return &LocalBytes{root}, nil
}
func (s *LocalBytes) Put(ctx context.Context, key, name string, size int64, body io.Reader) (info application.ObjectInfo, err error) {
	if !objectKeyPattern.MatchString(key) {
		return info, application.ErrInvalid
	}
	file, e := s.root.OpenFile(key, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return info, errBytes
	}
	ok := false
	defer func() {
		_ = file.Close()
		if !ok {
			_ = s.root.Remove(key)
		}
	}()
	r := observe(ctx, body, size)
	if _, e = io.Copy(file, r); e != nil {
		var over *http.MaxBytesError
		if errors.As(e, &over) {
			return info, application.ErrTooLarge
		}
		return info, errBytes
	}
	if r.count != size {
		return info, application.ErrInvalid
	}
	if e = ctx.Err(); e != nil {
		return info, e
	}
	if e = file.Sync(); e != nil {
		return info, errBytes
	}
	if e = file.Close(); e != nil {
		return info, errBytes
	}
	directory, e := s.root.Open(".")
	if e != nil {
		return info, errBytes
	}
	syncErr := directory.Sync()
	closeErr := directory.Close()
	if syncErr != nil || closeErr != nil {
		return info, errBytes
	}
	ok = true
	return r.info(name), nil
}
func (s *LocalBytes) Open(ctx context.Context, key string) (io.ReadSeekCloser, error) {
	if e := ctx.Err(); e != nil {
		return nil, e
	}
	if !objectKeyPattern.MatchString(key) {
		return nil, application.ErrInvalid
	}
	stat, e := s.root.Lstat(key)
	if e != nil || !stat.Mode().IsRegular() {
		return nil, errBytes
	}
	file, e := s.root.Open(key)
	if e != nil {
		return nil, errBytes
	}
	return file, nil
}
func (s *LocalBytes) Delete(ctx context.Context, key string) error {
	if e := ctx.Err(); e != nil {
		return e
	}
	if !objectKeyPattern.MatchString(key) {
		return application.ErrInvalid
	}
	for _, edge := range displaySizes {
		if err := s.root.Remove(displayName(key, edge)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return errBytes
		}
	}
	e := s.root.Remove(key)
	if e != nil && !errors.Is(e, os.ErrNotExist) {
		return errBytes
	}
	return nil
}

// Empty is restricted to offline restoration into an unused byte backend.
// Empty 仅用于离线恢复时确认字节后端未使用，不跳过未知文件或子目录。
func (s *LocalBytes) Empty(ctx context.Context) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	directory, err := s.root.Open(".")
	if err != nil {
		return false, err
	}
	defer directory.Close()
	entries, err := directory.ReadDir(1)
	if errors.Is(err, io.EOF) {
		return len(entries) == 0, nil
	}
	return false, err
}

func (s *LocalBytes) Close() error { return s.root.Close() }

type S3Options struct {
	Endpoint, Bucket, Region, AccessKey, SecretKey string
	Secure                                         bool
}
type S3Bytes struct {
	client    *minio.Client
	bucket    string
	transport *http.Transport
}

func NewS3Bytes(ctx context.Context, o S3Options) (*S3Bytes, error) {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	transport.MaxConnsPerHost = 4
	transport.ResponseHeaderTimeout = 30e9
	client, e := minio.New(o.Endpoint, &minio.Options{Creds: credentials.NewStaticV4(o.AccessKey, o.SecretKey, ""), Secure: o.Secure, Region: o.Region, Transport: transport})
	if e != nil {
		return nil, errBytes
	}
	s := &S3Bytes{client: client, bucket: o.Bucket, transport: transport}
	exists, e := client.BucketExists(ctx, o.Bucket)
	if e != nil || !exists {
		transport.CloseIdleConnections()
		return nil, errBytes
	}
	// Refuse a bucket with any anonymous policy; private reads must remain revocable.
	// 拒绝配置任何匿名策略的桶；私有读取必须始终可撤销。
	policy, e := client.GetBucketPolicy(ctx, o.Bucket)
	if e != nil && minio.ToErrorResponse(e).Code != "NoSuchBucketPolicy" {
		transport.CloseIdleConnections()
		return nil, errBytes
	}
	if strings.TrimSpace(policy) != "" {
		transport.CloseIdleConnections()
		return nil, errors.New("attachment S3 bucket must have no anonymous policy")
	}
	return s, nil
}
func (s *S3Bytes) Put(ctx context.Context, key, name string, size int64, body io.Reader) (info application.ObjectInfo, err error) {
	if !objectKeyPattern.MatchString(key) {
		return info, application.ErrInvalid
	}
	r := observe(ctx, body, size)
	// A fixed-size single PUT leaves no untracked multipart parts after a process crash.
	// 固定大小的单次 PUT 避免进程崩溃后遗留未记账的分段对象。
	_, e := s.client.PutObject(ctx, s.bucket, key, r, size, minio.PutObjectOptions{ContentType: "application/octet-stream", DisableMultipart: true})
	if e != nil {
		if ctx.Err() != nil {
			return info, ctx.Err()
		}
		var over *http.MaxBytesError
		if errors.As(e, &over) {
			return info, application.ErrTooLarge
		}
		return info, errBytes
	}
	var extra [1]byte
	if _, e = r.Read(extra[:]); e != nil && !errors.Is(e, io.EOF) {
		return info, errBytes
	}
	if r.count != size {
		return info, application.ErrInvalid
	}
	if e = ctx.Err(); e != nil {
		return info, e
	}
	return r.info(name), nil
}
func (s *S3Bytes) Open(ctx context.Context, key string) (io.ReadSeekCloser, error) {
	if !objectKeyPattern.MatchString(key) {
		return nil, application.ErrInvalid
	}
	object, e := s.client.GetObject(ctx, s.bucket, key, minio.GetObjectOptions{})
	if e != nil {
		return nil, errBytes
	}
	if _, e = object.Stat(); e != nil {
		_ = object.Close()
		return nil, errBytes
	}
	return object, nil
}
func (s *S3Bytes) Delete(ctx context.Context, key string) error {
	if !objectKeyPattern.MatchString(key) {
		return application.ErrInvalid
	}
	for _, edge := range displaySizes {
		if err := s.client.RemoveObject(ctx, s.bucket, displayName(key, edge), minio.RemoveObjectOptions{}); err != nil {
			return errBytes
		}
	}
	if e := s.client.RemoveObject(ctx, s.bucket, key, minio.RemoveObjectOptions{}); e != nil {
		return errBytes
	}
	return nil
}

// Empty requires bucket listing permission and never assumes an address denotes an empty bucket.
// Empty 要求真实列桶权限，绝不将桶地址或未知版本策略当作空环境证明。
func (s *S3Bytes) Empty(ctx context.Context) (bool, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	for object := range s.client.ListObjects(ctx, s.bucket, minio.ListObjectsOptions{Recursive: true}) {
		if object.Err != nil {
			return false, errBytes
		}
		return false, nil
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	return true, nil
}

func (s *S3Bytes) Close() error { s.transport.CloseIdleConnections(); return nil }
