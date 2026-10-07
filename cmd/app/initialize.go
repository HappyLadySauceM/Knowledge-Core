package app

import (
	"errors"
	"fmt"
	"io"
	"os"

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
	command := &cobra.Command{Use: "init", Short: "Initialize the local owner and organization", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) (resultErr error) {
		cfg, _, err := options.Load(cmd)
		if err != nil {
			return err
		}
		if !cfg.Identity.Enabled {
			return errors.New("identity must be enabled for initialization")
		}
		var password []byte
		defer func() { clear(password) }()
		if stdin {
			password, err = readOwnerPassword(cmd.InOrStdin())
			if err != nil {
				return err
			}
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
		service, err := svc.NewServiceContext(cmd.Context(), cfg)
		if err != nil {
			return err
		}
		defer func() { resultErr = errors.Join(resultErr, service.Close()) }()
		result, err := service.Identity.InitializeOwner(cmd.Context(), identity.InitializeCommand{Email: email, Password: string(password), DisplayName: name, OrganizationName: organization})
		if err != nil {
			return err
		}
		_, err = fmt.Fprintf(cmd.OutOrStdout(), "Initialized owner %s and organization %s\n", result.UserID, result.OrganizationID)
		return err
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

// readOwnerPassword reads a bounded password with one optional LF or CRLF terminator, preserving all other bytes.
// readOwnerPassword 有界读取密码，移除一个可选 LF 或 CRLF 结束符，保留其他所有字节。
// The caller must clear the returned buffer; rejected input is cleared here and never truncated into a password.
// 调用方必须清理返回的缓冲区；拒绝的输入在此清理，绝不截断为可接受的密码。
func readOwnerPassword(reader io.Reader) ([]byte, error) {
	password, err := io.ReadAll(io.LimitReader(reader, identity.MaxPasswordBytes+3))
	if err != nil || len(password) > identity.MaxPasswordBytes+2 {
		clear(password)
		if err != nil {
			return nil, err
		}
		return nil, identity.ErrInvalidPassword
	}
	if len(password) > 0 && password[len(password)-1] == '\n' {
		password = password[:len(password)-1]
		if len(password) > 0 && password[len(password)-1] == '\r' {
			password = password[:len(password)-1]
		}
	}
	if len(password) > identity.MaxPasswordBytes {
		clear(password)
		return nil, identity.ErrInvalidPassword
	}
	return password, nil
}
