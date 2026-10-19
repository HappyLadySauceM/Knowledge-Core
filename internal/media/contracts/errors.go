package contracts

import "errors"

var (
	ErrInvalid    = errors.New("invalid attachment command")
	ErrForbidden  = errors.New("attachment access denied")
	ErrNotFound   = errors.New("attachment not found")
	ErrConflict   = errors.New("attachment generation changed")
	ErrQuota      = errors.New("attachment quota exceeded")
	ErrReferenced = errors.New("attachment is referenced")
	ErrTooLarge   = errors.New("attachment exceeds the allowed size")
)
