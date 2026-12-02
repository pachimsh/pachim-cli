package cmd

import (
	"fmt"
	"strings"
	"time"

	"github.com/pachimsh/cli/internal/api"
	"github.com/spf13/cobra"
)

var (
	runSiteFlag    string
	runTimeoutFlag time.Duration
	runDirFlag     string
)

var runCmd = &cobra.Command{
	Use:   "run <command>",
	Short: "Run one command in the site directory on the server",
	Long: `Runs a single command (for example "php artisan migrate --force") as the site's user,
inside the site directory, and prints its output.

One command only: no pipes, no &&, no sudo. This is a sensitive action: the first time,
Pachim asks you to approve it once in the panel. Everything you run here is recorded on the site.`,
	Example: `  pachim run php artisan about
  pachim run --site staging php artisan migrate --force`,
	Args: cobra.MinimumNArgs(1),
	RunE: runRun,
}

func init() {
	runCmd.Flags().StringVar(&runSiteFlag, "site", "", "Target site alias (from .pachim.json)")
	runCmd.Flags().DurationVar(&runTimeoutFlag, "timeout", 2*time.Minute, "How long to wait for the command to finish")
	runCmd.Flags().StringVar(&runDirFlag, "dir", "", "Sub-directory of the site to run in (default: the site root)")
	runCmd.Flags().SetInterspersed(false)
}

func runRun(cmd *cobra.Command, args []string) error {
	target, err := resolveSiteTarget(runSiteFlag, true)
	if err != nil {
		return err
	}

	command := strings.Join(args, " ")

	dir, err := siteCommandDir(target, runDirFlag)
	if err != nil {
		return err
	}

	var id string
	err = withApproval(target.Client, "Running commands", func() error {
		var runErr error
		id, runErr = target.Client.RunSiteCommand(target.Site.ID, command, dir)

		return runErr
	})
	if err != nil {
		return failAPI("Could not start the command", err)
	}

	deadline := time.Now().Add(runTimeoutFlag)
	interval := 1500 * time.Millisecond

	for {
		time.Sleep(interval)

		var commands []api.SiteCommand
		err := withApproval(target.Client, "Reading command output", func() error {
			var listErr error
			commands, listErr = target.Client.ListSiteCommands(target.Site.ID)

			return listErr
		})
		if err != nil {
			return failAPI("Could not read the command output", err)
		}

		for _, c := range commands {
			if c.ID != id {
				continue
			}

			switch c.Status {
			case "finished", "failed", "timeout":
				return finishRun(target, command, c)
			}
		}

		if time.Now().After(deadline) {
			return failf(ExitTimeout, "The command is still running after %s. Its output will be on the site's command history (id %s).", runTimeoutFlag, id)
		}

		if interval < 4*time.Second {
			interval += 500 * time.Millisecond
		}
	}
}

func finishRun(target *siteTarget, command string, c api.SiteCommand) error {
	output := strings.TrimRight(strings.ReplaceAll(c.Output, "\r\n", "\n"), "\n")

	if jsonFlag {
		_ = printJSON(map[string]any{"ok": c.Status == "finished", "site_id": target.Site.ID, "command": command, "status": c.Status, "output": output})
	} else if output != "" {
		fmt.Println(output)
	}

	if c.Status != "finished" {
		return &exitError{Code: ExitError, Msg: fmt.Sprintf("The command ended with status: %s", c.Status), Quiet: jsonFlag}
	}

	return nil
}

// siteCommandDir is where the command runs: the site directory, or a sub-directory of it.
func siteCommandDir(target *siteTarget, sub string) (string, error) {
	root, err := target.Client.GetSiteDirectory(target.Site.ID)
	if err != nil {
		return "", failAPI("Could not find the site directory", err)
	}

	sub = strings.Trim(strings.ReplaceAll(sub, "\\", "/"), "/")
	if sub == "" {
		return root, nil
	}

	for _, part := range strings.Split(sub, "/") {
		if part == ".." || part == "." || part == "" {
			return "", failf(ExitUsage, "--dir must be a plain sub-directory of the site (no .. or .).")
		}
	}

	return root + "/" + sub, nil
}
