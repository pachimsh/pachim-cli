package cmd

import (
	"fmt"
	"os"

	"github.com/pachimsh/cli/internal/api"
	"github.com/pachimsh/cli/internal/config"
	"github.com/pachimsh/cli/internal/update"
	"github.com/spf13/cobra"
)

var version = "dev"

var apiURLFlag string
var profileFlag string

var rootCmd = &cobra.Command{
	Use:   "pachim",
	Short: "Pachim CLI - Deploy your projects with ease",
	Long: `Pachim CLI allows you to deploy your projects directly to your servers
managed by Pachim. Authenticate, select your site, and push changes seamlessly.

Use "pachim self-update" to upgrade the CLI to the latest release.`,
	Version: version,
}

func Execute() {
	err := rootCmd.Execute()
	if err == nil {
		return
	}

	reportError(err)
	os.Exit(exitCodeFor(err))
}

func init() {
	rootCmd.SilenceErrors = true
	rootCmd.SilenceUsage = true
	rootCmd.SetFlagErrorFunc(func(cmd *cobra.Command, err error) error {
		return &exitError{Code: ExitUsage, Msg: fmt.Sprintf("%s\nRun '%s --help' for usage.", err, cmd.CommandPath())}
	})

	rootCmd.PersistentFlags().StringVar(&apiURLFlag, "api-url", "", "Override API base URL (default: https://api.pachim.sh)")
	_ = rootCmd.PersistentFlags().MarkHidden("api-url")
	rootCmd.PersistentFlags().StringVar(&profileFlag, "profile", "", "Use a specific profile (default: \"default\")")

	rootCmd.PersistentPreRun = func(cmd *cobra.Command, args []string) {
		enterJSONMode()

		if shouldSkipUpdateCheck(cmd) {
			return
		}
		_ = update.MaybePromptAndUpdate(version, os.Args)
	}
}

func shouldSkipUpdateCheck(cmd *cobra.Command) bool {
	if cmd.Name() == "__set-api-url" || cmd.Name() == "self-update" {
		return true
	}

	// Never prompt (or spend time on the network) in CI, pipes or --json runs.
	if !isInteractive() {
		return true
	}

	switch cmd.Name() {
	case "completion", cobra.ShellCompRequestCmd, cobra.ShellCompNoDescRequestCmd:
		return true
	}

	for _, arg := range os.Args[1:] {
		switch arg {
		case "--version", "-v", "--help", "-h":
			return true
		}
	}

	return false
}

// CurrentVersion returns the CLI build version.
func CurrentVersion() string {
	return version
}

func resolveBaseURL() string {
	if apiURLFlag != "" {
		return apiURLFlag
	}

	if cfg, err := config.LoadGlobalConfig(); err == nil && cfg.APIURL != "" {
		return cfg.APIURL
	}

	return api.DefaultBaseURL
}

func resolveProfile() string {
	if profileFlag != "" {
		return profileFlag
	}

	if envProfile := os.Getenv("PACHIM_PROFILE"); envProfile != "" {
		return envProfile
	}

	return "default"
}
