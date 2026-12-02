package cmd

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/fatih/color"
	"github.com/spf13/cobra"
)

var (
	envSiteFlag   string
	envOutFlag    string
	envForceFlag  bool
	envStdoutFlag bool
)

var envCmd = &cobra.Command{
	Use:   "env",
	Short: "Work with a site's .env file",
}

var envPullCmd = &cobra.Command{
	Use:   "pull",
	Short: "Download the site's .env from the server",
	Long: `Writes the server's .env to a local file (default: .env), readable only by you.

It never overwrites an existing file unless you pass --force. This is a sensitive action:
the first time, Pachim asks you to approve it once in the panel.`,
	Args: cobra.NoArgs,
	RunE: runEnvPull,
}

func init() {
	envPullCmd.Flags().StringVar(&envSiteFlag, "site", "", "Target site alias (from .pachim.json)")
	envPullCmd.Flags().StringVarP(&envOutFlag, "out", "o", ".env", "File to write")
	envPullCmd.Flags().BoolVar(&envForceFlag, "force", false, "Overwrite the file if it exists")
	envPullCmd.Flags().BoolVar(&envStdoutFlag, "stdout", false, "Print to stdout instead of writing a file")
	envCmd.AddCommand(envPullCmd)
}

func runEnvPull(cmd *cobra.Command, args []string) error {
	target, err := resolveSiteTarget(envSiteFlag, true)
	if err != nil {
		return err
	}

	if !envStdoutFlag && !envForceFlag {
		if _, statErr := os.Stat(envOutFlag); statErr == nil {
			return failf(ExitUsage, "%s already exists. Use --force to overwrite it, or --out <file>.", envOutFlag)
		}
	}

	var content string
	err = withApproval(target.Client, "Reading the .env", func() error {
		var getErr error
		content, getErr = target.Client.GetSiteEnvironment(target.Site.ID)

		return getErr
	})
	if err != nil {
		return failAPI("Could not read the .env", err)
	}

	if envStdoutFlag {
		if jsonFlag {
			return printJSON(map[string]any{"ok": true, "site_id": target.Site.ID, "content": content})
		}

		_, werr := fmt.Fprint(jsonOut, content)

		return werr
	}

	if err := writeSecretFile(envOutFlag, content); err != nil {
		return failf(ExitError, "Could not write %s: %v", envOutFlag, err)
	}

	if jsonFlag {
		return printJSON(map[string]any{"ok": true, "site_id": target.Site.ID, "file": envOutFlag, "bytes": len(content)})
	}

	color.Green("✓ Wrote %s (%d bytes) from %s", envOutFlag, len(content), target.Site.Domain)
	fmt.Println("Keep it out of git: make sure it is listed in .gitignore.")

	return nil
}

// writeSecretFile writes content readable by the owner only (0600).
func writeSecretFile(path, content string) error {
	if dir := filepath.Dir(path); dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}

	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		return err
	}

	// WriteFile keeps the mode of an existing file; make sure it is private either way.
	if err := os.Chmod(path, 0o600); err != nil && !errors.Is(err, os.ErrPermission) {
		return err
	}

	return nil
}
