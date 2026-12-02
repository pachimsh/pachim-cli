package cmd

import (
	"fmt"

	"github.com/fatih/color"
	"github.com/spf13/cobra"
)

var whoamiCmd = &cobra.Command{
	Use:   "whoami",
	Short: "Show the currently authenticated user",
	RunE:  runWhoami,
}

func runWhoami(cmd *cobra.Command, args []string) error {
	profile := resolveProfile()

	creds, err := requireCredentials()
	if err != nil {
		return err
	}

	if jsonFlag {
		return printJSON(map[string]any{
			"name":           creds.Name,
			"email":          creds.Email,
			"profile":        profile,
			"workspace_id":   creds.WorkspaceID,
			"workspace_name": activeWorkspaceLabel(creds),
		})
	}

	fmt.Println()
	color.Cyan("Logged in as:")
	fmt.Printf("  Name:      %s\n", creds.Name)
	fmt.Printf("  Email:     %s\n", creds.Email)
	fmt.Printf("  Profile:   %s\n", profile)
	fmt.Printf("  Workspace: %s\n", activeWorkspaceLabel(creds))
	fmt.Println()

	return nil
}
