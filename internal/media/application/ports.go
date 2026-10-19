// Package application coordinates attachment bytes with short metadata transactions.
// Package application 通过短元数据事务协调附件字节。
package application

import (
	"context"
	collaboration "github.com/HappyLadySauceM/Knowledge-Core/internal/collaboration/contracts"
	content "github.com/HappyLadySauceM/Knowledge-Core/internal/content/contracts"
	knowledge "github.com/HappyLadySauceM/Knowledge-Core/internal/knowledge/contracts"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/media/domain"
	org "github.com/HappyLadySauceM/Knowledge-Core/internal/organization/contracts"
	"io"
	"time"
)

var (
	ErrInvalid    = domain.ErrInvalid
	ErrConflict   = domain.ErrConflict
	ErrForbidden  = domain.ErrForbidden
	ErrNotFound   = domain.ErrNotFound
	ErrReferenced = domain.ErrReferenced
	ErrQuota      = domain.ErrQuota
	ErrTooLarge   = domain.ErrTooLarge
)

type AssetView struct {
	SourceGroups                                                      []string
	ID, OrganizationID, OwnerID, Name, MIME, Kind, Visibility, Digest string
	Size, Generation                                                  int64
}
type Query struct {
	ActorID, OrganizationID, Search, Kind, Visibility string
	Offset, Limit                                     int
	IncludeAll                                        bool
	ReadableGroups                                    []string
}
type UploadCommand struct {
	SourceGroups                           []string
	ActorID, OrganizationID, AssetID, Name string
	Size, ExpectedGeneration               int64
	ConfirmPublicReplacement               bool
	TextEdit                               bool
}

// Upload is a server-owned reservation. A single claim permits one bounded byte transfer.
// Upload 是服务端拥有的预留；单次认领只允许一次有界字节传输。
type Upload struct {
	SourceGroups                                                 []string
	ID, ActorID, OrganizationID, AssetID, Name, ObjectKey, State string
	Size, Delta, StagingSize, ExpectedGeneration                 int64
	ConfirmPublicReplacement                                     bool
	TextEdit                                                     bool
	ExpiresAt                                                    time.Time
	ObjectInfo                                                   ObjectInfo
}
type UploadView struct {
	ID, AssetID string
	ExpiresAt   time.Time
}
type ObjectInfo struct {
	Size               int64
	Digest, MIME, Kind string
}
type Mutation struct {
	SourceGroups                                  []string
	ActorID, OrganizationID, ID, Name, Visibility string
	ExpectedGeneration                            int64
}
type ReferenceView struct {
	Title                  string
	Kind, ConsumerID, Slot string
	Public                 bool
}

// BlobStore writes immutable keys, never overwrites a visible attachment, and honors cancellation.
// BlobStore 写入不可变键，不覆盖可见附件，并遵守取消。
type BlobStore interface {
	Put(context.Context, string, string, int64, io.Reader) (ObjectInfo, error)
	Open(context.Context, string) (io.ReadSeekCloser, error)
	Delete(context.Context, string) error
	Close() error
}
type Repository interface {
	SourceGroups(context.Context, string, string) ([]string, error)
	AddSources(context.Context, string, string, []string) error
	LockPool(context.Context, string) error
	Load(context.Context, string, string) (domain.Asset, error)
	List(context.Context, Query) ([]domain.Asset, error)
	Insert(context.Context, domain.Asset) error
	Save(context.Context, domain.Asset, int64) error
	Delete(context.Context, string, string, int64) error
	Reserve(context.Context, Upload, int64, int64) error
	Claim(context.Context, string, string, string, time.Time) (Upload, error)
	Upload(context.Context, string, string, string) (Upload, error)
	Stage(context.Context, Upload, ObjectInfo) error
	Finish(context.Context, Upload, domain.Asset, int64) error
	Abandon(context.Context, Upload, time.Time) error
	ReferenceCount(context.Context, string, bool) (int64, error)
	References(context.Context, string) ([]ReferenceView, error)
	ReplaceReferences(context.Context, string, string, string, string, []string, bool) error
	RemoveReferences(context.Context, string, string, string) error
	Expired(context.Context, time.Time, int) ([]Upload, error)
	Garbage(context.Context, time.Time, int) ([]string, error)
	RemoveGarbage(context.Context, string) error
}
type AuditWriter interface {
	Record(context.Context, string, string, string, string) error
}
type Transaction struct {
	Knowledge   knowledge.ReferenceReader
	Store       Repository
	Memberships org.MembershipReader
	Audit       AuditWriter
	Content     content.ReferenceReader
	Groups      collaboration.ReferenceReader
	Sources     collaboration.SourceAccess
}
type UnitOfWork interface {
	Within(context.Context, func(Transaction) error) error
}
type Limits struct {
	MaxFileBytes, QuotaBytes int64
	UploadTimeout            time.Duration
}
