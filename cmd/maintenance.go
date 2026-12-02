package cmd

import (
	"fmt"

	"github.com/fatih/color"
	"github.com/pachimsh/cli/internal/api"
	"github.com/spf13/cobra"
)

var (
	downSiteFlag    string
	downYesFlag     bool
	downModeFlag    string
	downMessageFlag string
	downTitleFlag   string
	downUntilFlag   string
	upSiteFlag      string
)

var downCmd = &cobra.Command{
	Use:   "down",
	Short: "Put the site behind a maintenance page",
	Long: `Switches on the site's maintenance page; visitors see it instead of the site.
Bring the site back with 'pachim up'. Modes: maintenance (default), suspended, coming_soon.`,
	Example: `  pachim down --message "Back in 10 minutes"
  pachim down --until 2026-12-03T08:00:00+03:30`,
	Args: cobra.NoArgs,
	RunE: runDown,
}

var upCmd = &cobra.Command{
	Use:   "up",
	Short: "Take the site out of maintenance",
	Args:  cobra.NoArgs,
	RunE:  runUp,
}

func init() {
	downCmd.Flags().StringVar(&downSiteFlag, "site", "", "Target site alias (from .pachim.json)")
	downCmd.Flags().BoolVarP(&downYesFlag, "yes", "y", false, "Skip the confirmation prompt")
	downCmd.Flags().StringVar(&downModeFlag, "mode", "", "maintenance, suspended or coming_soon")
	downCmd.Flags().StringVar(&downMessageFlag, "message", "", "Text shown to visitors")
	downCmd.Flags().StringVar(&downTitleFlag, "title", "", "Title shown to visitors")
	downCmd.Flags().StringVar(&downUntilFlag, "until", "", "Come back automatically at this time (RFC 3339)")
	upCmd.Flags().StringVar(&upSiteFlag, "site", "", "Target site alias (from .pachim.json)")
}

func runDown(cmd *cobra.Command, args []string) error {
	switch downModeFlag {
	case "", "maintenance", "suspended", "coming_soon":
	default:
		return failf(ExitUsage, "--mode must be maintenance, suspended or coming_soon.")
	}

	target, err := resolveSiteTarget(downSiteFlag, true)
	if err != nil {
		return err
	}

	if err := confirm(fmt.Sprintf("Show the maintenance page on %s? Visitors will not see the site.", target.Site.Domain), downYesFlag); err != nil {
		return err
	}

	opts := api.SuspensionOptions{Mode: downModeFlag, ResumeAt: downUntilFlag, Title: downTitleFlag, Message: downMessageFlag}
	if err := target.Client.SetSiteSuspension(target.Site.ID, true, opts); err != nil {
		return failAPI("Could not switch on the maintenance page", err)
	}

	if jsonFlag {
		return printJSON(map[string]any{"ok": true, "site_id": target.Site.ID, "maintenance": true})
	}

	color.Yellow("✓ %s is now showing the maintenance page. Bring it back with: pachim up", target.Site.Domain)

	return nil
}

func runUp(cmd *cobra.Command, args []string) error {
	target, err := resolveSiteTarget(upSiteFlag, true)
	if err != nil {
		return err
	}

	if err := target.Client.SetSiteSuspension(target.Site.ID, false, api.SuspensionOptions{}); err != nil {
		return failAPI("Could not switch off the maintenance page", err)
	}

	if jsonFlag {
		return printJSON(map[string]any{"ok": true, "site_id": target.Site.ID, "maintenance": false})
	}

	color.Green("✓ %s is back online.", target.Site.Domain)

	return nil
}
