// Package domain owns stable attachment identities and generation checks.
// Package domain 管理稳定附件身份和写入代次检查。
package domain

import (
	"errors"
	"path"
	"strings"
	"unicode"
	"unicode/utf8"
)

var (
	ErrInvalid    = errors.New("invalid attachment request")
	ErrForbidden  = errors.New("attachment access denied")
	ErrNotFound   = errors.New("attachment not found")
	ErrConflict   = errors.New("attachment generation conflict")
	ErrReferenced = errors.New("attachment is referenced")
	ErrQuota      = errors.New("attachment quota exceeded")
	ErrTooLarge   = errors.New("attachment exceeds the allowed size")
)

// AssetState is a detached snapshot; storage keys never enter public responses.
// AssetState 是独立快照；存储键不进入公开响应。
type AssetState struct {
	ID, OrganizationID, OwnerID, Name, MIME, Kind, Visibility, ObjectKey, Digest string
	Size, Generation                                                             int64
}
type Asset struct{ state AssetState }

func ValidName(name string) bool {
	if !utf8.ValidString(name) || strings.TrimSpace(name) != name || name == "" || len(name) > 240 || name == "." || name == ".." || strings.ContainsAny(name, "/\\") {
		return false
	}
	return !strings.ContainsFunc(name, func(r rune) bool { return unicode.IsControl(r) })
}
func New(s AssetState) (Asset, error) {
	if s.ID == "" || s.OrganizationID == "" || s.OwnerID == "" || !ValidName(s.Name) || s.Size < 0 || s.Generation < 1 || (s.Visibility != "private" && s.Visibility != "public") || s.ObjectKey == "" {
		return Asset{}, ErrInvalid
	}
	return Asset{state: s}, nil
}
func (a Asset) Snapshot() AssetState { return a.state }
func (a Asset) CanRead(actor, role string) bool {
	return actor != "" && (a.state.Visibility == "public" || a.state.OwnerID == actor || role == "owner" || role == "admin")
}
func (a Asset) CanManage(actor, role string) bool {
	return actor != "" && (a.state.OwnerID == actor || role == "owner" || role == "admin")
}

func (a *Asset) Rename(expected int64, name string) error {
	if expected != a.state.Generation {
		return ErrConflict
	}
	if !ValidName(name) {
		return ErrInvalid
	}
	a.state.Name = name
	a.state.Generation++
	return nil
}
func (a *Asset) SetVisibility(expected int64, visibility string, publicReferences bool) error {
	if expected != a.state.Generation {
		return ErrConflict
	}
	if visibility != "public" && visibility != "private" {
		return ErrInvalid
	}
	if visibility == "private" && publicReferences {
		return ErrReferenced
	}
	a.state.Visibility = visibility
	a.state.Generation++
	return nil
}
func (a Asset) CheckReplacement(expected int64, confirmed bool) error {
	if expected != a.state.Generation {
		return ErrConflict
	}
	if a.state.Visibility == "public" && !confirmed {
		return ErrInvalid
	}
	return nil
}
func TextName(name string) bool {
	e := strings.ToLower(path.Ext(name))
	return e == ".txt" || e == ".md"
}
