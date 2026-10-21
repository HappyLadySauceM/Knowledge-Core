package app

import (
	"bytes"
	"context"
	"errors"
	appoptions "github.com/HappyLadySauceM/Knowledge-Core/cmd/app/options"
	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/svc"
	identity "github.com/HappyLadySauceM/Knowledge-Core/internal/identity/application"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInitializeRejectsTruncatedPasswordBeforeCreatingStorage(t *testing.T) {
	path := filepath.Join(t.TempDir(), "core.db")
	command := newInitializeCommand()
	var output bytes.Buffer
	command.SetOut(&output)
	command.SetErr(&output)
	command.SetIn(strings.NewReader(strings.Repeat("🙂", 128) + "\r\nignored-suffix"))
	command.SetArgs([]string{"--sqlite-path", path, "--email", "owner@example.com", "--name", "Owner", "--organization", "Blog", "--password-stdin"})
	if err := command.Execute(); err == nil {
		t.Fatal("oversized input initialized a truncated password")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("invalid input created storage", err)
	}
	if strings.Contains(output.String(), "🙂") || strings.Contains(output.String(), "ignored-suffix") {
		t.Fatal("password appeared in command output")
	}
}

func TestReadOwnerPasswordPreservesInputAndBoundary(t *testing.T) {
	for _, test := range []struct{ input, expected string }{
		{" leading secure passphrase \r\n", " leading secure passphrase "},
		{"literal secure passphrase\n\n", "literal secure passphrase\n"},
		{strings.Repeat("🙂", 128) + "\r\n", strings.Repeat("🙂", 128)},
		{"literal secure passphrase", "literal secure passphrase"},
	} {
		password, err := readOwnerPassword(strings.NewReader(test.input))
		if err != nil || string(password) != test.expected {
			t.Fatal("input changed or boundary rejected", err)
		}
		clear(password)
	}
	for _, input := range []string{strings.Repeat("x", identity.MaxPasswordBytes+1), strings.Repeat("🙂", 128) + "\r\nextra"} {
		password, err := readOwnerPassword(strings.NewReader(input))
		if !errors.Is(err, identity.ErrInvalidPassword) || password != nil {
			t.Fatal("oversized input returned a secret", err)
		}
	}
	if password, err := readOwnerPassword(passwordReadFailure{}); !errors.Is(err, io.ErrUnexpectedEOF) || password != nil {
		t.Fatal("reader failure returned partial password", err)
	}
}

type passwordReadFailure struct{}

func (passwordReadFailure) Read(p []byte) (int, error) {
	return copy(p, "private-partial-password"), io.ErrUnexpectedEOF
}

// TestInitializeDefaultCredentialCannotRepeat protects the default site initialization contract.
// TestInitializeDefaultCredentialCannotRepeat 保护默认站点初始化契约。
func TestInitializeDefaultCredentialCannotRepeat(t *testing.T) {
	path := filepath.Join(t.TempDir(), "core.db")
	command := newInitializeCommand()
	var output bytes.Buffer
	command.SetOut(&output)
	command.SetErr(&output)
	command.SetArgs([]string{"--sqlite-path", path, "--organization", "Blog"})
	command.SetIn(strings.NewReader(""))
	if err := command.Execute(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), "KnowledgeCore/KnowledgeCore") {
		t.Fatal("default credential notice missing", output.String())
	}
	repeat := newInitializeCommand()
	repeat.SetArgs([]string{"--sqlite-path", path, "--organization", "Blog"})
	repeat.SetIn(strings.NewReader(""))
	if err := repeat.Execute(); !errors.Is(err, identity.ErrConflict) {
		t.Fatal("default initialization repeated", err)
	}
	cfg := appoptions.NewOptions().RuntimeConfig()
	cfg.Database.Path = path
	service, err := svc.NewServiceContext(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer service.Close()
	if _, err := service.Identity.Login(context.Background(), identity.LoginCommand{Identifier: "knowledgecore@knowledge-core.local", Password: "KnowledgeCore"}); err != nil {
		t.Fatal("default credential did not authenticate", err)
	}
	if _, err := service.Identity.Login(context.Background(), identity.LoginCommand{Identifier: "KnowledgeCore", Password: "KnowledgeCore"}); err != nil {
		t.Fatal("default username did not authenticate", err)
	}
}

func TestInitializeCommandUsesExactPasswordAndCannotRepeat(t *testing.T) {
	path := filepath.Join(t.TempDir(), "core.db")
	password := " leading secure passphrase "
	args := []string{"--sqlite-path", path, "--email", "owner@example.com", "--name", "Owner", "--organization", "Blog", "--password-stdin"}
	for attempt := 0; attempt < 2; attempt++ {
		command := newInitializeCommand()
		var output bytes.Buffer
		command.SetOut(&output)
		command.SetErr(&output)
		command.SetArgs(args)
		command.SetIn(strings.NewReader(password + "\r\n"))
		err := command.Execute()
		if attempt == 0 && err != nil {
			t.Fatal(err)
		}
		if attempt == 1 && !errors.Is(err, identity.ErrConflict) {
			t.Fatal("initialization repeated", err)
		}
		if strings.Contains(output.String(), password) {
			t.Fatal("password appeared in output")
		}
	}
	cfg := appoptions.NewOptions().RuntimeConfig()
	cfg.Database.Path = path
	service, err := svc.NewServiceContext(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer service.Close()
	if _, err := service.Identity.Login(context.Background(), identity.LoginCommand{Identifier: "owner@example.com", Password: password}); err != nil {
		t.Fatal("exact password did not authenticate", err)
	}
	if _, err := service.Identity.Login(context.Background(), identity.LoginCommand{Identifier: "owner@example.com", Password: strings.TrimSpace(password)}); !errors.Is(err, identity.ErrInvalidCredentials) {
		t.Fatal("trimmed password authenticated", err)
	}
}
