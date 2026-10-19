package application

import (
	"errors"
	contracts "github.com/HappyLadySauceM/Knowledge-Core/internal/content/contracts"
)

func documentError(err error) error {
	switch {
	case errors.Is(err, ErrInvalid):
		return contracts.ErrInvalid
	case errors.Is(err, ErrForbidden):
		return contracts.ErrForbidden
	case errors.Is(err, ErrNotFound):
		return contracts.ErrNotFound
	case errors.Is(err, ErrConflict):
		return contracts.ErrConflict
	}
	return err
}
