//go:build !linux

package app

import (
	"context"
	"database/sql"
	"errors"
	"io"
)

func runManaged(context.Context, string, bool) error {
	return errors.New("managed upgrades require Linux")
}
func printUpdateStatus(io.Writer) error { return errors.New("managed upgrades require Linux") }

func checkSchema(context.Context, *sql.DB, string) bool { return false }
