package application

import (
	"errors"
	contracts "github.com/HappyLadySauceM/Knowledge-Core/internal/media/contracts"
)

func assetError(err error) error {
	switch {
	case errors.Is(err, ErrInvalid):
		return contracts.ErrInvalid
	case errors.Is(err, ErrForbidden):
		return contracts.ErrForbidden
	case errors.Is(err, ErrNotFound):
		return contracts.ErrNotFound
	case errors.Is(err, ErrConflict):
		return contracts.ErrConflict
	case errors.Is(err, ErrTooLarge):
		return contracts.ErrTooLarge
	case errors.Is(err, ErrQuota):
		return contracts.ErrQuota
	case errors.Is(err, ErrReferenced):
		return contracts.ErrReferenced
	}
	return err
}
