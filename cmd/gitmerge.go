package cmd

import (
	"fmt"

	"github.com/fatih/color"
	"github.com/spf13/cobra"
)

var gitMergeEnableFlag bool
var gitMergeDisableFlag bool
var gitMergeSiteFlag string

var gitMergeCmd = &cobra.Command{
	Use:   "git-merge",
	Short: "Manage git merge mode for uploads",
	Long: `When git merge is enabled, uploaded code is merged with the existing
code on the server (like a git push). When disabled, the uploaded code
completely replaces the existing code.`,
	RunE: runGitMerge,
}

func init() {
	gitMergeCmd.Flags().BoolVar(&gitMergeEnableFlag, "enable", false, "Enable git merge for uploads")
	gitMergeCmd.Flags().BoolVar(&gitMergeDisableFlag, "disable", false, "Disable git merge for uploads")
	gitMergeCmd.Flags().StringVar(&gitMergeSiteFlag, "site", "", "Target site alias (defaults to the default site)")
}

func runGitMerge(cmd *cobra.Command, args []string) error {
	if gitMergeEnableFlag && gitMergeDisableFlag {
		return failf(ExitUsage, "Cannot use --enable and --disable together.")
	}

	creds, err := requireCredentials()
	if err != nil {
		return err
	}

	projCfg, err := requireProjectConfig()
	if err != nil {
		return err
	}

	site, err := projectSite(projCfg, gitMergeSiteFlag)
	if err != nil {
		return err
	}

	client, err := newAPIClientForSite(creds, site)
	if err != nil {
		return failAPI("Could not resolve workspace", err)
	}

	if !gitMergeEnableFlag && !gitMergeDisableFlag {
		info, err := client.GetSiteInfo(site.ID)
		if err != nil {
			return failAPI("Failed to get site info", err)
		}

		if jsonFlag {
			return printJSON(map[string]any{"site_id": site.ID, "domain": info.Domain, "git_merge": info.GitMerge})
		}

		fmt.Printf("Site: %s\n", info.Domain)
		if info.GitMerge {
			color.Green("Git merge: enabled")
			fmt.Println("  Uploaded code is merged with existing code (like git push).")
		} else {
			color.Yellow("Git merge: disabled")
			fmt.Println("  Uploaded code completely replaces existing code.")
		}
		fmt.Println()
		fmt.Println("Use --enable or --disable to change.")
		return nil
	}

	info, err := client.GetSiteInfo(site.ID)
	if err != nil {
		return failAPI("Failed to get site info", err)
	}

	needsToggle := (gitMergeEnableFlag && !info.GitMerge) || (gitMergeDisableFlag && info.GitMerge)

	if !needsToggle {
		if gitMergeEnableFlag {
			color.Green("Git merge is already enabled.")
		} else {
			color.Yellow("Git merge is already disabled.")
		}
		return nil
	}

	newState, err := client.ToggleGitMerge(site.ID)
	if err != nil {
		return failAPI("Failed to toggle git merge", err)
	}

	if newState {
		color.Green("✓ Git merge enabled for %s", site.Domain)
		fmt.Println("  Uploaded code will be merged with existing code.")
	} else {
		color.Yellow("✓ Git merge disabled for %s", site.Domain)
		fmt.Println("  Uploaded code will completely replace existing code.")
	}

	return nil
}
