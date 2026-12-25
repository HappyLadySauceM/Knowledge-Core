package infrastructure

import (
	"bytes"
	"context"
	"crypto/rand"
	"hash/maphash"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"slices"
	"strconv"

	"github.com/HappyLadySauceM/Knowledge-Core/internal/media/application"
	"github.com/disintegration/imaging"
	"github.com/minio/minio-go/v7"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

var displaySizes = application.DisplaySizes()

const maxDisplayBytes = 4 << 20

// Immutable source keys change on replacement. The same-size empty marker means the original wins.
// 替换原件会更换不可变对象键。对应尺寸的空文件表示直接使用原图更合适。
func displayName(key string, edge int) string {
	return key + ".view1-" + strconv.Itoa(edge)
}

type displayStore interface {
	Open(context.Context, string) (io.ReadSeekCloser, error)
	readView(context.Context, string) ([]byte, error)
	saveView(context.Context, string, []byte) error
}

func (s *LocalBytes) readView(_ context.Context, name string) ([]byte, error) {
	f, err := s.root.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, maxDisplayBytes+1))
}

func (s *LocalBytes) saveView(ctx context.Context, name string, data []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	temp := name + "-" + rand.Text()
	defer s.root.Remove(temp)
	if err := s.root.WriteFile(temp, data, 0600); err != nil {
		return err
	}
	return s.root.Rename(temp, name)
}

func (s *S3Bytes) readView(ctx context.Context, name string) ([]byte, error) {
	f, err := s.client.GetObject(ctx, s.bucket, name, minio.GetObjectOptions{})
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, maxDisplayBytes+1))
}

func (s *S3Bytes) saveView(ctx context.Context, name string, data []byte) error {
	_, err := s.client.PutObject(ctx, s.bucket, name, bytes.NewReader(data), int64(len(data)), minio.PutObjectOptions{DisableMultipart: true, ContentType: "application/octet-stream"})
	return err
}

func (s *LocalBytes) OpenDisplay(ctx context.Context, key string, edge int, info application.ObjectInfo) (io.ReadSeekCloser, string, error) {
	return openDisplay(ctx, s, key, edge, info)
}

func (s *S3Bytes) OpenDisplay(ctx context.Context, key string, edge int, info application.ObjectInfo) (io.ReadSeekCloser, string, error) {
	return openDisplay(ctx, s, key, edge, info)
}

// Serialize cold reads for one key and cap total concurrent image decodes.
// 同一对象的首次生成串行执行，同时限制图片解码总并发。
var displaySeed = maphash.MakeSeed()
var displayWorkers = [2]chan struct{}{make(chan struct{}, 1), make(chan struct{}, 1)}

type viewReader struct{ *bytes.Reader }

func (viewReader) Close() error { return nil }

func openDisplay(ctx context.Context, store displayStore, key string, edge int, info application.ObjectInfo) (io.ReadSeekCloser, string, error) {
	if !objectKeyPattern.MatchString(key) || !slices.Contains(displaySizes, edge) {
		return nil, "", application.ErrInvalid
	}
	name := displayName(key, edge)
	data, err := store.readView(ctx, name)
	if err != nil {
		worker := displayWorkers[maphash.String(displaySeed, name)%uint64(len(displayWorkers))]
		select {
		case worker <- struct{}{}:
		default:
			select {
			case worker <- struct{}{}:
				data, err = store.readView(ctx, name)
			case <-ctx.Done():
				return nil, "", ctx.Err()
			}
		}
		defer func() { <-worker }()
		if err != nil {
			original, e := store.Open(ctx, key)
			if e != nil {
				return nil, "", e
			}
			data = renderDisplay(original, edge, info)
			if ctx.Err() != nil {
				original.Close()
				return nil, "", ctx.Err()
			}
			// A full disk must not prevent serving an authorized image.
			// 缓存写入失败时仍提供已经授权的图片。
			_ = store.saveView(ctx, name, data)
			if len(data) == 0 {
				if _, e = original.Seek(0, io.SeekStart); e != nil {
					original.Close()
					return nil, "", e
				}
				return original, info.MIME, nil
			}
			original.Close()
		}
	}
	if len(data) > 0 && len(data) <= maxDisplayBytes {
		mime := http.DetectContentType(data)
		if mime == "image/jpeg" || mime == "image/png" {
			return viewReader{bytes.NewReader(data)}, mime, nil
		}
	}
	original, err := store.Open(ctx, key)
	return original, info.MIME, err
}

func renderDisplay(body io.ReadSeeker, edge int, info application.ObjectInfo) []byte {
	if info.Size > 32<<20 || (edge == 1600 && info.MIME == "image/gif") {
		return nil
	}
	cfg, _, err := image.DecodeConfig(body)
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 16_000_000/cfg.Height {
		return nil
	}
	side := max(cfg.Width, cfg.Height)
	if side <= edge && (info.Size < 64<<10 || info.MIME == "image/webp") {
		return nil
	}
	if _, err = body.Seek(0, io.SeekStart); err != nil {
		return nil
	}
	src, err := imaging.Decode(body, imaging.AutoOrientation(info.MIME == "image/jpeg"))
	if err != nil {
		return nil
	}
	edge = min(side, edge)
	dst := image.NewRGBA(image.Rect(0, 0, max(1, src.Bounds().Dx()*edge/side), max(1, src.Bounds().Dy()*edge/side)))
	draw.ApproxBiLinear.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Src, nil)
	var buf bytes.Buffer
	if dst.Opaque() {
		err = jpeg.Encode(&buf, dst, &jpeg.Options{Quality: 84})
	} else {
		err = png.Encode(&buf, dst)
	}
	if err != nil || int64(buf.Len()) >= info.Size || buf.Len() > maxDisplayBytes {
		return nil
	}
	return buf.Bytes()
}
