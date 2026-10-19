package contracts

import "errors"

var (
	ErrInvalid   = errors.New("invalid document command")
	ErrForbidden = errors.New("document access denied")
	ErrNotFound  = errors.New("document not found")
	ErrConflict  = errors.New("document version changed")
)
