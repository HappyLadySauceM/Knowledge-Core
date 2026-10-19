package contracts

import "errors"

var ErrForbidden = errors.New("Agent execution authority revoked")
