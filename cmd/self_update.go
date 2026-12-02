package cmd

import (
	"github.com/pachimsh/cli/internal/update"
	"github.com/spf13/cobra"
)

var selfUpdateCmd = &cobra.Command{
	Use:   "self-update",
	Short: "Update the pachim CLI to the latest release",
	Long: `Checks mirrors.pachim.app for the latest release and updates this binary.

Example:
  pachim self-update`,
	RunE: runSelfUpdate,
}

func runSelfUpdate(cmd *cobra.Command, args []string) error {
	if err := update.SelfUpdate(CurrentVersion()); err != nil {
		return failf(ExitError, "%s", err)
	}

	return nil
}
