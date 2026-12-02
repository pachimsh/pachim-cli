package cmd

import (
	"os"
	"strings"

	"github.com/fatih/color"
	"github.com/pachimsh/cli/internal/config"
	"github.com/spf13/cobra"
)

var logoutCmd = &cobra.Command{
	Use:   "logout",
	Short: "Log out of your Pachim account",
	RunE:  runLogout,
}

func runLogout(cmd *cobra.Command, args []string) error {
	profile := resolveProfile()

	if strings.TrimSpace(os.Getenv(config.TokenEnvVar)) != "" {
		return failf(ExitUsage, "%s is set, so there is no saved login to remove. Unset it to stop using that key.", config.TokenEnvVar)
	}

	creds, err := config.LoadCredentials(profile)
	if err != nil {
		color.Yellow("You are not logged in.")
		return nil
	}

	// Revoke on the server when we can; always remove the local copy.
	_ = newBaseAPIClient(creds).Logout()

	if err := config.DeleteCredentials(profile); err != nil {
		return failf(ExitError, "Failed to remove local credentials: %s", err)
	}

	color.Green("✓ Logged out successfully.")
	return nil
}
