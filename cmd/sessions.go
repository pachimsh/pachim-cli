package cmd

import (
	"fmt"
	"strings"

	"github.com/fatih/color"
	"github.com/spf13/cobra"
)

var sessionsCmd = &cobra.Command{
	Use:   "sessions",
	Short: "List and revoke the devices logged in with 'pachim login'",
	Args:  cobra.NoArgs,
	RunE:  runSessionsList,
}

var sessionsRevokeCmd = &cobra.Command{
	Use:   "revoke <id>",
	Short: "Log a device out (by its session id)",
	Args:  cobra.ExactArgs(1),
	RunE:  runSessionsRevoke,
}

func init() {
	sessionsCmd.AddCommand(sessionsRevokeCmd)
}

func runSessionsList(cmd *cobra.Command, args []string) error {
	creds, err := requireCredentials()
	if err != nil {
		return err
	}

	sessions, err := newBaseAPIClient(creds).ListCLISessions()
	if err != nil {
		return failAPI("Failed to fetch sessions", err)
	}

	if jsonFlag {
		return printJSON(sessions)
	}

	fmt.Println()
	fmt.Println(strings.Repeat("─", 110))
	fmt.Printf("  %-28s %-22s %-16s %-20s %-20s\n", "ID", "DEVICE", "IP", "LAST USED", "EXPIRES")
	fmt.Println(strings.Repeat("─", 110))

	for _, s := range sessions {
		mark := "  "
		if s.Current {
			mark = color.GreenString("* ")
		}

		last := "never"
		if s.LastUsedAt != "" {
			last = formatDeploymentTime(s.LastUsedAt)
		}

		fmt.Printf("%s%-28s %-22s %-16s %-20s %-20s\n", mark, s.ID, truncateText(s.DeviceName, 22), truncateText(s.IP, 16), last, formatDeploymentTime(s.ExpiresAt))
	}

	fmt.Println(strings.Repeat("─", 110))
	fmt.Println("  * = this device. Revoke one with: pachim sessions revoke <id>")
	fmt.Println()

	return nil
}

func runSessionsRevoke(cmd *cobra.Command, args []string) error {
	creds, err := requireCredentials()
	if err != nil {
		return err
	}

	if err := newBaseAPIClient(creds).RevokeCLISession(args[0]); err != nil {
		return failAPI("Could not revoke the session", err)
	}

	if jsonFlag {
		return printJSON(map[string]any{"ok": true, "id": args[0]})
	}

	color.Green("✓ Session %s was logged out.", args[0])

	return nil
}
