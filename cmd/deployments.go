package cmd

import (
	"fmt"
	"strings"

	"github.com/fatih/color"
	"github.com/spf13/cobra"
)

var (
	deploymentsSiteFlag  string
	deploymentsLimitFlag int
)

var deploymentsCmd = &cobra.Command{
	Use:   "deployments",
	Short: "List deployments for a site",
	Long:  `Show recent deployments with their status and details.`,
	RunE:  runDeployments,
}

func init() {
	deploymentsCmd.Flags().StringVar(&deploymentsSiteFlag, "site", "", "Target site alias (from .pachim.json)")
	deploymentsCmd.Flags().IntVar(&deploymentsLimitFlag, "limit", 16, "Maximum number of deployments to show")
}

func runDeployments(cmd *cobra.Command, args []string) error {
	creds, err := requireCredentials()
	if err != nil {
		return err
	}

	projCfg, err := requireProjectConfig()
	if err != nil {
		return err
	}

	site, err := projectSite(projCfg, deploymentsSiteFlag)
	if err != nil {
		return err
	}

	client, err := newAPIClientForSite(creds, site)
	if err != nil {
		return failAPI("Could not resolve workspace", err)
	}

	result, err := client.ListDeployments(site.ID, deploymentsLimitFlag)
	if err != nil {
		return failAPI("Failed to fetch deployments", err)
	}

	if jsonFlag {
		return printJSON(result)
	}

	if len(result.Deployments) == 0 {
		color.Yellow("No deployments found for %s.", result.Domain)
		return nil
	}

	fmt.Println()
	color.Cyan("Deployments for: %s", result.Domain)
	fmt.Println(strings.Repeat("─", 120))
	fmt.Printf("  %-28s %-12s %-10s %-16s %-20s %-20s\n",
		"ID", "STATUS", "TYPE", "INITIATED BY", "STARTED", "FINISHED")
	fmt.Println(strings.Repeat("─", 120))

	for _, deployment := range result.Deployments {
		fmt.Printf("  %-28s %-12s %-10s %-16s %-20s %-20s\n",
			truncateDeploymentID(deployment.ID),
			colorizeDeploymentStatus(deployment.Status),
			deployment.Type,
			truncateText(deployment.InitiatedBy, 16),
			formatDeploymentTime(deployment.StartedAt),
			formatDeploymentTime(deployment.FinishedAt),
		)
	}

	fmt.Println(strings.Repeat("─", 120))
	fmt.Printf("  Showing %d deployment(s)\n", len(result.Deployments))
	fmt.Println()

	return nil
}

func truncateDeploymentID(id string) string {
	if len(id) <= 26 {
		return id
	}

	return id[:23] + "..."
}

func truncateText(value string, maxLen int) string {
	if value == "" {
		return "-"
	}

	if len(value) <= maxLen {
		return value
	}

	return value[:maxLen-3] + "..."
}

func formatDeploymentTime(value string) string {
	if value == "" {
		return "-"
	}

	if len(value) >= 19 {
		return value[:19]
	}

	return value
}

func colorizeDeploymentStatus(status string) string {
	switch status {
	case "finished":
		return color.GreenString(status)
	case "failed":
		return color.RedString(status)
	case "deploying":
		return color.YellowString(status)
	case "queued":
		return color.CyanString(status)
	default:
		return status
	}
}
