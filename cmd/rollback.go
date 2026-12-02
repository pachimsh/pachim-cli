package cmd

import (
	"fmt"

	"github.com/fatih/color"
	"github.com/pachimsh/cli/internal/api"
	"github.com/spf13/cobra"
)

var (
	rollbackSiteFlag string
	rollbackYesFlag  bool
	rollbackNoWait   bool
)

var rollbackCmd = &cobra.Command{
	Use:   "rollback [deployment-id]",
	Short: "Go back to an earlier deployment",
	Long: `Re-deploys the code of an earlier deployment.

Without an id it goes back to the deployment before the current one
(the latest finished deployment that is not the newest). Find ids with 'pachim deployments'.`,
	Args: cobra.MaximumNArgs(1),
	RunE: runRollback,
}

func init() {
	rollbackCmd.Flags().StringVar(&rollbackSiteFlag, "site", "", "Target site alias (from .pachim.json)")
	rollbackCmd.Flags().BoolVarP(&rollbackYesFlag, "yes", "y", false, "Skip the confirmation prompt")
	rollbackCmd.Flags().BoolVar(&rollbackNoWait, "no-wait", false, "Start the rollback and exit without waiting")
}

func runRollback(cmd *cobra.Command, args []string) error {
	target, err := resolveSiteTarget(rollbackSiteFlag, true)
	if err != nil {
		return err
	}

	list, err := target.Client.ListDeployments(target.Site.ID, 20)
	if err != nil {
		return failAPI("Failed to fetch deployments", err)
	}

	var chosen *api.DeploymentListItem

	if len(args) == 1 {
		for i := range list.Deployments {
			if list.Deployments[i].ID == args[0] {
				chosen = &list.Deployments[i]
				break
			}
		}

		if chosen == nil {
			return failf(ExitUsage, "Deployment %s was not found among the latest 20 of %s. See: pachim deployments", args[0], list.Domain)
		}
	} else {
		chosen = previousFinishedDeployment(list.Deployments)
		if chosen == nil {
			return failf(ExitError, "There is no earlier finished deployment of %s to go back to.", list.Domain)
		}
	}

	if chosen.Status != "finished" {
		return failf(ExitUsage, "Deployment %s did not finish (status: %s); pick a finished one.", chosen.ID, chosen.Status)
	}

	if err := confirm(fmt.Sprintf("Roll %s back to deployment %s (%s)?", list.Domain, chosen.ID, formatDeploymentTime(chosen.StartedAt)), rollbackYesFlag); err != nil {
		return err
	}

	if err := target.Client.RollbackDeployment(target.Site.ID, chosen.ID, true); err != nil {
		return failAPI("Rollback failed to start", err)
	}

	color.Green("✓ Rollback started for %s", list.Domain)

	if jsonFlag {
		return printJSON(map[string]any{"ok": true, "site_id": target.Site.ID, "deployment_id": chosen.ID})
	}

	if rollbackNoWait {
		return nil
	}

	fmt.Println("Follow it with: pachim deployments")

	return nil
}

// previousFinishedDeployment returns the second finished deployment (newest first), i.e. the one
// the site would have been running before the latest.
func previousFinishedDeployment(items []api.DeploymentListItem) *api.DeploymentListItem {
	seen := 0

	for i := range items {
		if items[i].Status != "finished" {
			continue
		}

		seen++
		if seen == 2 {
			return &items[i]
		}
	}

	return nil
}
