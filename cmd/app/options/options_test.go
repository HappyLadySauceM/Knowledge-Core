package options

import (
	"testing"

	"github.com/spf13/cobra"

	"github.com/HappyLadySauceM/Knowledge-Core/pkg/options"
)

// TestApplyOverridesOnlyFlagsThatWereExplicitlySet preserves environment and file precedence.
// TestApplyOverridesOnlyFlagsThatWereExplicitlySet 验证仅覆盖命令行明确指定的配置项。
func TestApplyOverridesOnlyFlagsThatWereExplicitlySet(t *testing.T) {
	command := &cobra.Command{Use: "test"}
	overrides := AddFlags(command)
	if err := command.Flags().Set("http-port", "8282"); err != nil {
		t.Fatalf("set HTTP port flag: %v", err)
	}
	if err := command.Flags().Set("log-level", "debug"); err != nil {
		t.Fatalf("set log level flag: %v", err)
	}
	overrides.HTTPPort = 8282
	overrides.LogLevel = "debug"
	cfg := options.DefaultConfig()
	overrides.Apply(command, &cfg)
	if cfg.Server.Port != 8282 || cfg.Logging.Level != "debug" || cfg.Database.Port != 5433 {
		t.Fatalf("explicit CLI overrides were applied incorrectly: %+v", cfg)
	}
}
