package cmd

import (
	"fmt"
	"os"
	"strings"

	"github.com/pachimsh/cli/internal/api"
	"github.com/spf13/cobra"
)

var (
	logsSiteFlag  string
	logsTypeFlag  string
	logsLinesFlag int
)

// Log types tried in order when --type is not given; the server answers 404 for
// a type the site does not have, so the first match is the site's main application log.
var autoLogTypes = []string{"laravel_log", "nodejs_process_log", "python_supervisor_log", "golang_supervisor_log", "aspnet_supervisor_log", "nginx_error"}

var logsCmd = &cobra.Command{
	Use:   "logs",
	Short: "Show the latest lines of a site's log",
	Long: `Prints the tail of a log file from the server.

Without --type the application log is chosen for you (Laravel, Node.js, Python, ...),
falling back to the nginx error log. Other types: nginx_access, nginx_error,
laravel_log, nodejs_process_log, nodejs_process_error_log, python_supervisor_log, ...`,
	Args: cobra.NoArgs,
	RunE: runLogs,
}

func init() {
	logsCmd.Flags().StringVar(&logsSiteFlag, "site", "", "Target site alias (from .pachim.json)")
	logsCmd.Flags().StringVar(&logsTypeFlag, "type", "", "Log type (default: the site's application log)")
	logsCmd.Flags().IntVarP(&logsLinesFlag, "lines", "n", 200, "How many lines to show (100-4000)")
}

func runLogs(cmd *cobra.Command, args []string) error {
	if logsLinesFlag < 100 || logsLinesFlag > 4000 {
		return failf(ExitUsage, "--lines must be between 100 and 4000 (the server's limits).")
	}

	target, err := resolveSiteTarget(logsSiteFlag, false)
	if err != nil {
		return err
	}

	types := autoLogTypes
	if logsTypeFlag != "" {
		types = []string{logsTypeFlag}
	}

	var lastErr error
	for _, logType := range types {
		log, err := target.Client.GetSiteLog(target.Site.ID, logType, logsLinesFlag)
		if err != nil {
			if apiErr, ok := api.AsAPIError(err); ok && apiErr.StatusCode == 404 && logsTypeFlag == "" {
				lastErr = err
				continue
			}

			return failAPI("Failed to fetch the log", err)
		}

		if jsonFlag {
			return printJSON(map[string]any{"ok": true, "site_id": target.Site.ID, "type": logType, "content": log.Content})
		}

		fmt.Fprintf(os.Stderr, "# %s · %s\n", target.Site.Domain, logType)
		fmt.Print(strings.TrimRight(log.Content, "\r\n"))
		fmt.Println()

		return nil
	}

	return failAPI("No log found for this site", lastErr)
}
