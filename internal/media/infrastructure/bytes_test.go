package infrastructure

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/HappyLadySauceM/Knowledge-Core/internal/media/application"
)

const localKey = "0f0e0d0c-0b0a-4908-a706-050403020100"

// TestLocalBytesRejectPathKeys proves the object key contract blocks traversal and nested paths.
// TestLocalBytesRejectPathKeys 证明对象键契约阻止路径遍历与嵌套路径。
func TestLocalBytesRejectPathKeys(t *testing.T) {
	store, e := NewLocalBytes(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	for _, key := range []string{"../../escape", localKey + "/nested", "UPPER-case", ""} {
		if _, e = store.Put(context.Background(), key, "a.png", 1, strings.NewReader("x")); !errors.Is(e, application.ErrInvalid) {
			t.Fatal("invalid object key accepted", key, e)
		}
	}
}

// TestLocalBytesSniffKindDigestAndSize verifies content sniffing, hashing and short-stream
// rejection for the local byte store.
// TestLocalBytesSniffKindDigestAndSize 验证本地字节存储的内容嗅探、哈希与短流拒绝。
func TestLocalBytesSniffKindDigestAndSize(t *testing.T) {
	ctx := context.Background()
	store, e := NewLocalBytes(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	png := append([]byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}, make([]byte, 16)...)
	info, e := store.Put(ctx, localKey, "picture.png", int64(len(png)), strings.NewReader(string(png)))
	if e != nil {
		t.Fatal(e)
	}
	if info.MIME != "image/png" || info.Kind != "image" || info.Size != int64(len(png)) || len(info.Digest) != 64 {
		t.Fatal("png sniffing", info)
	}
	body, e := store.Open(ctx, localKey)
	if e != nil {
		t.Fatal(e)
	}
	defer body.Close()
	back := make([]byte, len(png))
	if _, e = io.ReadFull(body, back); e != nil {
		t.Fatal(e)
	}
	if string(back) != string(png) {
		t.Fatal("stored bytes changed")
	}
	if _, e = store.Put(ctx, localKey, "again.md", int64(len(png)), strings.NewReader(string(png))); e == nil {
		t.Fatal("immutable key was overwritten")
	}
	shortKey := "1f0e0d0c-0b0a-4908-a706-050403020100"
	if _, e = store.Put(ctx, shortKey, "short.md", 999, strings.NewReader("tiny")); !errors.Is(e, application.ErrInvalid) {
		t.Fatal("short stream accepted", e)
	}
	text, e := store.Put(ctx, "2f0e0d0c-0b0a-4908-a706-050403020100", "notes.md", 5, strings.NewReader("hello"))
	if e != nil {
		t.Fatal(e)
	}
	if text.MIME != "text/plain; charset=utf-8" || text.Kind != "document" {
		t.Fatal("markdown sniffing", text)
	}
}

// TestOfficeCategories checks library filters without granting inline image access.
// TestOfficeCategories 验证文档归类不会改变图片识别及二进制文件的实际类型。
func TestOfficeCategories(t *testing.T) {
	for _, tc := range []struct{ name, prefix, kind string }{
		{"接收函.DOC", "\xd0\xcf\x11\xe0\xa1\xb1\x1a\xe1", "document"},
		{"表格.xls", "\xd0\xcf\x11\xe0", "document"},
		{"演示.pptx", "PK\x03\x04", "document"},
		{"统计.csv", "a,b", "document"},
		{"电子书.epub", "PK\x03\x04", "document"},
		{"工作簿.XLSM", "PK\x03\x04", "document"},
		{"笔记.markdown", "hello", "document"},
		{"归档.7Z", "7z\xbc\xaf\x27\x1c", "archive"},
		{"备份.tar.xz", "\xfd7zXZ", "archive"},
		{"备份.tar.zst", "\x28\xb5\x2f\xfd", "archive"},
		{"图像.rar", "\x89PNG\r\n\x1a\n", "image"},
		{"普通.zip", "PK\x03\x04", "archive"},
		{"图片.doc", "\x89PNG\r\n\x1a\n", "image"},
		{"未知.bin", "\xd0\xcf\x11\xe0", "other"},
	} {
		r := observe(context.Background(), strings.NewReader(tc.prefix), int64(len(tc.prefix)))
		if _, err := io.Copy(io.Discard, r); err != nil {
			t.Fatal(err)
		}
		if got := r.info(tc.name).Kind; got != tc.kind {
			t.Errorf("%s: got %s, want %s", tc.name, got, tc.kind)
		}
	}
}
