package cmd

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/fatih/color"
	"github.com/pachimsh/cli/internal/api"
	"github.com/pachimsh/cli/internal/browser"
	"github.com/pachimsh/cli/internal/config"
	"github.com/spf13/cobra"
)

// siteTarget is the site a day-to-day command (logs, rollback, run, ...) acts on.
type siteTarget struct {
	Client *api.Client
	Site   config.SiteConfig
}

// resolveSiteTarget picks the site from --site or .pachim.json and builds a client for its workspace.
//
// When several sites are linked and --site is missing, read-only commands use the default
// site; commands that change or execute things (strict) refuse to guess.
func resolveSiteTarget(siteFlag string, strict bool) (*siteTarget, error) {
	creds, err := requireCredentials()
	if err != nil {
		return nil, err
	}

	projCfg, err := requireProjectConfig()
	if err != nil {
		return nil, err
	}

	if strict && siteFlag == "" && len(projCfg.Sites) > 1 {
		return nil, failf(ExitUsage, "Several sites are linked to this project. Choose one with --site <alias>.\nAvailable sites: %s",
			strings.Join(config.SortedSiteAliases(projCfg), ", "))
	}

	site, err := projectSite(projCfg, siteFlag)
	if err != nil {
		return nil, err
	}

	client, err := newAPIClientForSite(creds, site)
	if err != nil {
		return nil, failAPI("Could not resolve workspace", err)
	}

	return &siteTarget{Client: client, Site: site}, nil
}

// withApproval runs fn and, when the API says this login needs the one-time panel approval
// for a sensitive action, walks the user through it once and retries.
func withApproval(client *api.Client, what string, fn func() error) error {
	err := fn()
	if !api.IsElevationRequired(err) {
		return err
	}

	if !isInteractive() {
		return failf(ExitAuth, "%s needs a one-time approval in the Pachim panel. Run `pachim approve` in a terminal once, or use a workspace API key that has this permission.", what)
	}

	fmt.Printf("%s needs a one-time approval in the Pachim panel.\n", what)

	if err := requestApproval(client, false); err != nil {
		return err
	}

	return fn()
}

// requestApproval asks the panel to let this login use sensitive abilities and waits for the click.
func requestApproval(client *api.Client, noBrowser bool) error {
	device, err := client.RequestElevation(CurrentVersion())
	if err != nil {
		return failAPI("Could not request approval", err)
	}

	url := device.VerificationURIComplete
	if url == "" {
		url = device.VerificationURI
	}

	fmt.Printf("\nYour approval code: %s\n", color.CyanString(device.UserCode))
	fmt.Println("Check that the same code is shown in the browser before you approve.")

	if noBrowser {
		fmt.Printf("Open this link:\n  %s\n\n", url)
	} else if err := browser.Open(url); err != nil {
		fmt.Printf("Open this link:\n  %s\n\n", url)
	} else {
		fmt.Printf("Opening your browser...\nIf it does not open, visit:\n  %s\n\n", url)
	}

	color.Yellow("Waiting for approval in the browser (Ctrl+C to cancel)...")

	interval := time.Duration(device.Interval) * time.Second
	deadline := time.Now().Add(time.Duration(device.ExpiresIn) * time.Second)
	if device.ExpiresIn <= 0 {
		deadline = time.Now().Add(10 * time.Minute)
	}

	for time.Now().Before(deadline) {
		time.Sleep(interval)

		err := client.PollElevation(device.DeviceCode)
		if err == nil {
			color.Green("✓ Approved. This login keeps the access while you use it.")
			return nil
		}

		var deviceErr *api.DeviceError
		if !errors.As(err, &deviceErr) {
			return failAPI("Approval failed", err)
		}

		switch deviceErr.Code {
		case "authorization_pending":
			continue
		case "slow_down":
			interval += 5 * time.Second
		case "access_denied":
			return failf(ExitAuth, "The approval was denied in the browser.")
		default:
			return failf(ExitAuth, "%s", deviceErr.Error())
		}
	}

	return failf(ExitTimeout, "The approval request expired. Run the command again.")
}

// confirm asks a yes/no question. Without a terminal it refuses unless yes was passed.
func confirm(what string, yes bool) error {
	if yes {
		return nil
	}

	if !isInteractive() {
		return errNeedsConfirmation(what)
	}

	fmt.Printf("%s [y/N]: ", what)

	answer, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	switch strings.ToLower(strings.TrimSpace(answer)) {
	case "y", "yes":
		return nil
	}

	return errCancelled
}

var approveNoBrowserFlag bool

var approveCmd = &cobra.Command{
	Use:   "approve",
	Short: "Approve sensitive actions (env pull, run) for this login, once",
	Long: `Some actions are sensitive: reading a site's .env and running commands on the server.
Approve them once in the Pachim panel; this login keeps the access while you use it
(7 days without use, 30 days at most). You can revoke it any time with 'pachim sessions'.

Workspace API keys (CI) do not need this; they use the permissions chosen when the key was created.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		creds, err := requireCredentials()
		if err != nil {
			return err
		}

		if !isInteractive() {
			return failf(ExitUsage, "pachim approve needs a terminal; approve once on your machine instead.")
		}

		return requestApproval(newBaseAPIClient(creds), approveNoBrowserFlag)
	},
}

func init() {
	approveCmd.Flags().BoolVar(&approveNoBrowserFlag, "no-browser", false, "Do not try to open a browser; only print the link")
}
