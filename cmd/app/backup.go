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
	command := &cobra.Command{Use: "backup", Short: "Create a consistent SQLite database snapshot", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) (resultErr error) {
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
		_, pool, err := database.Open(cmd.Context(), cfg.Database)
		if err != nil {
			return err
		}
		defer func() { resultErr = errors.Join(resultErr, pool.Close()) }()
		if err = sqlitemigrations.Backup(cmd.Context(), pool, destination); err != nil {
			return err
		}
		fmt.Fprintln(cmd.OutOrStdout(), "SQLite snapshot created")
		return nil
	}}
	options.AddFlags(command)
	command.Flags().StringVar(&destination, "destination", "", "New snapshot file path")
	if err := command.MarkFlagRequired("destination"); err != nil {
		panic(err)
	}
	return command
}
