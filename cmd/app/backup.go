package app

import (
	"errors"
	"fmt"
	appoptions "github.com/HappyLadySauceM/Knowledge-Core/cmd/app/options"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/database"
	sqlitemigrations "github.com/HappyLadySauceM/Knowledge-Core/sql/sqlite"
	"github.com/spf13/cobra"
	"os"
)

func newBackupCommand() *cobra.Command {
	options := appoptions.NewOptions()
	var destination string
	var sqlOnly bool
	command := &cobra.Command{Use: "backup", Short: "Create an offline SQLite and actual-object recovery archive", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) (resultErr error) {
		cfg, _, err := options.Load(cmd)
		if err != nil {
			return err
		}
		if cfg.Database.Driver != "sqlite" {
			return errors.New("this command requires the SQLite storage driver")
		}
		info, err := os.Stat(cfg.Database.Path)
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() || info.Size() == 0 {
			return errors.New("backup source must be an existing nonempty SQLite database")
		}
		lease, err := database.AcquireSQLiteMaintenance(cfg.Database.Path, true)
		if err != nil {
			return err
		}
		defer func() { resultErr = errors.Join(resultErr, lease.Close()) }()
		db, pool, err := database.Open(cmd.Context(), cfg.Database)
		if err != nil {
			return err
		}
		defer func() { resultErr = errors.Join(resultErr, pool.Close()) }()
		if sqlOnly {
			if err = sqlitemigrations.Backup(cmd.Context(), pool, destination); err != nil {
				return err
			}
			fmt.Fprintln(cmd.OutOrStdout(), "SQLite snapshot created (SQL only; attachment bytes and encryption keys are NOT included; not a complete recovery backup)")
			return nil
		}
		bytes, err := openBackupBytes(cmd.Context(), cfg.Media)
		if err != nil {
			return err
		}
		defer func() { resultErr = errors.Join(resultErr, bytes.Close()) }()
		if err = createSQLiteArchive(cmd.Context(), db, pool, bytes, destination); err != nil {
			return err
		}
		fmt.Fprintln(cmd.OutOrStdout(), "SQLite and actual-object archive created and SHA-256 checked. Encryption keys are NOT included: protect and restore them through a separate secured channel.")
		return nil
	}}
	options.AddFlags(command)
	command.Flags().StringVar(&destination, "destination", "", "New recovery archive directory (or new file with --sql-only)")
	command.Flags().BoolVar(&sqlOnly, "sql-only", false, "Export database only: NOT a complete recovery backup")
	if err := command.MarkFlagRequired("destination"); err != nil {
		panic(err)
	}
	return command
}
