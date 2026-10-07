package app

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	appoptions "github.com/HappyLadySauceM/Knowledge-Core/cmd/app/options"
	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/svc"
	identity "github.com/HappyLadySauceM/Knowledge-Core/internal/identity/application"
	"github.com/spf13/cobra"
	"golang.org/x/term"
)

// newInitializeCommand provisions only an empty deployment; passwords never enter flags or logs.
// newInitializeCommand 只初始化空部署；密码不进入命令行参数或日志。
func newInitializeCommand() *cobra.Command {
	options := appoptions.NewOptions()
	var email, name, organization string
	var stdin bool
	command := &cobra.Command{Use: "init", Short: "Initialize the local owner and organization", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		cfg, _, err := options.Load(cmd)
		if err != nil {
			return err
		}
		if !cfg.Identity.Enabled {
			return errors.New("identity must be enabled for initialization")
		}
		var password []byte
		if stdin {
			password, err = io.ReadAll(io.LimitReader(cmd.InOrStdin(), 514))
			if err != nil {
				return err
			}
			password = []byte(strings.TrimRight(string(password), "\r\n"))
		} else {
			if !term.IsTerminal(int(os.Stdin.Fd())) {
				return errors.New("use --password-stdin when no interactive terminal is available")
			}
			fmt.Fprint(cmd.ErrOrStderr(), "Owner password: ")
			password, err = term.ReadPassword(int(os.Stdin.Fd()))
			fmt.Fprintln(cmd.ErrOrStderr())
			if err != nil {
				return err
			}
		}
		defer clear(password)
		service, err := svc.NewServiceContext(cmd.Context(), cfg)
		if err != nil {
			return err
		}
		defer service.Close()
		result, err := service.Identity.InitializeOwner(cmd.Context(), identity.InitializeCommand{Email: email, Password: string(password), DisplayName: name, OrganizationName: organization})
		if err != nil {
			return err
		}
		fmt.Fprintf(cmd.OutOrStdout(), "Initialized owner %s and organization %s\n", result.UserID, result.OrganizationID)
		return nil
	}}
	options.AddFlags(command)
	command.Flags().StringVar(&email, "email", "", "Owner email")
	command.Flags().StringVar(&name, "name", "", "Owner display name")
	command.Flags().StringVar(&organization, "organization", "", "Organization name")
	command.Flags().BoolVar(&stdin, "password-stdin", false, "Read the owner password from standard input")
	for _, flag := range []string{"email", "name", "organization"} {
		if err := command.MarkFlagRequired(flag); err != nil {
			panic(err)
		}
	}
	return command
}
