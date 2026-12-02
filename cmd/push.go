package cmd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"time"

	"github.com/fatih/color"
	"github.com/pachimsh/cli/internal/api"
	"github.com/pachimsh/cli/internal/archive"
	"github.com/pachimsh/cli/internal/git"
	"github.com/pachimsh/cli/internal/ui"
	"github.com/spf13/cobra"
)

var pushSiteFlag string
var pushBranchFlag string
var pushSaveBranchFlag bool
var pushYesFlag bool
var pushDryRunFlag bool
var pushForceFlag bool
var pushListFilesFlag bool
var pushTimeoutFlag time.Duration
var pushNoWaitFlag bool
var pushIncludeFlag []string

// largePackageBytes triggers a warning: usually build output or dependencies slipped in.
const largePackageBytes = 100 * 1024 * 1024

var pushCmd = &cobra.Command{
	Use:   "push",
	Short: "Deploy the current project to your Pachim site",
	Long: `Packages the project, uploads it, and triggers a deployment on the selected site.

What is packaged:
  • Git projects: files git tracks or would track (.gitignore applies),
    plus .git when the site uses git merge.
  • Other projects: all files, filtered by .gitignore files.
  • Always excluded: .env and .env.* (except .env.example); the server keeps its own.
  • .pachimignore (gitignore syntax) is applied last; use "!pattern" to re-include.

When multiple sites are configured, pachim push selects the target from your
current git branch using deploy_branch in .pachim.json.

Exit codes: 0 deployed, 1 error, 2 needs --yes/--force or bad flags,
3 not logged in / no access, 4 deployment failed, 5 timed out.

Run 'pachim link sync' first to configure branch mappings.
Run 'pachim push --dry-run --list-files' to see exactly what would be uploaded.`,
	RunE: runPush,
}

func init() {
	pushCmd.Flags().StringVar(&pushSiteFlag, "site", "", "Target site alias (from .pachim.json)")
	pushCmd.Flags().StringVar(&pushBranchFlag, "branch", "", "Git branch to deploy (defaults to current checkout)")
	pushCmd.Flags().BoolVar(&pushSaveBranchFlag, "save-branch", false, "Save deploy branch as site default on Pachim")
	pushCmd.Flags().BoolVarP(&pushYesFlag, "yes", "y", false, "Skip deploy confirmation prompts")
	pushCmd.Flags().BoolVar(&pushDryRunFlag, "dry-run", false, "Show deploy plan without uploading")
	pushCmd.Flags().BoolVar(&pushListFilesFlag, "list-files", false, "With --dry-run: list every file that would be uploaded")
	pushCmd.Flags().BoolVar(&pushForceFlag, "force", false, "Deploy even with production branch + uncommitted changes")
	pushCmd.Flags().DurationVar(&pushTimeoutFlag, "timeout", 30*time.Minute, "How long to wait for the deployment to finish")
	pushCmd.Flags().BoolVar(&pushNoWaitFlag, "no-wait", false, "Start the deployment and exit without waiting for it")
	pushCmd.Flags().StringArrayVar(&pushIncludeFlag, "include", nil, "Also upload this file or directory even if .gitignore hides it (repeatable), e.g. a CI build output")
}

func runPush(cmd *cobra.Command, args []string) error {
	ctx, err := loadProjectContext(true)
	if err != nil {
		return err
	}

	if err := syncProjectConfigWithServer(ctx.projCfg, ctx.creds); err != nil {
		return err
	}

	if err := syncBranchesFromServerOnly(ctx.projCfg, ctx.creds); err != nil {
		return err
	}

	target, err := resolvePushTarget(ctx.projCfg, ctx.creds, ctx.cwd)
	if err != nil {
		return err
	}

	siteClient, err := newAPIClientForSite(ctx.creds, target.Site)
	if err != nil {
		return failAPI("Could not resolve workspace", err)
	}

	siteInfo, err := siteClient.GetSiteInfo(target.Site.ID)
	if err != nil {
		return failAPI("Failed to fetch site info", err)
	}

	plan := buildDeployPlan(target, siteInfo, ctx.cwd)
	decision, gitMergeEnabledNow, err := resolveDeployPlan(siteClient, plan, pushYesFlag, pushForceFlag, pushDryRunFlag)
	if err != nil {
		return err
	}

	switch decision {
	case planCancelled:
		if pushDryRunFlag {
			return dryRunFiles(ctx.cwd, plan, siteInfo.GitMerge)
		}
		return errCancelled
	case planWatch:
		fmt.Println()
		return pollDeployment(siteClient, target.Site.ID, siteInfo.ActiveDeployment.ID, plan.FirstDeploy)
	case planDeploy:
		// continue below
	}

	deployOpts := resolveDeployUploadOptions(ctx.cwd, target, siteInfo)

	files, err := archive.CollectFiles(ctx.cwd, archive.Options{IncludeGitDir: siteInfo.GitMerge || gitMergeEnabledNow, Include: pushIncludeFlag})
	if err != nil {
		return failf(ExitError, "Failed to list project files: %s", err)
	}
	if len(files.Files) == 0 {
		return failf(ExitError, "Nothing to upload: every file is excluded. Check .gitignore and %s.", archive.IgnoreFileName)
	}
	warnPackageContents(files)

	zipPath := filepath.Join(os.TempDir(), fmt.Sprintf("pachim-deploy-%d.zip", time.Now().UnixNano()))
	defer os.Remove(zipPath)

	if err := ui.RunWithProgress("Packaging project...", "Project packaged", func(setProgress func(int)) error {
		return archive.CreateZip(ctx.cwd, zipPath, files.Files, archive.ProgressFunc(setProgress))
	}); err != nil {
		return failf(ExitError, "Failed to package project: %s", err)
	}

	if info, err := os.Stat(zipPath); err == nil && !quietFlag {
		fmt.Printf("  Package size: %.2f MB (%d files)\n", float64(info.Size())/(1024*1024), len(files.Files))
		fmt.Println()
	}

	var deployResp *api.DeployResponse
	if err := ui.RunWithProgress("Uploading and starting deployment...", "Upload complete", func(setProgress func(int)) error {
		var deployErr error
		deployResp, deployErr = siteClient.DeployWithProgress(target.Site.ID, zipPath, deployOpts, setProgress)
		return deployErr
	}); err != nil {
		return failAPI("Deployment failed to start", err)
	}

	if !quietFlag {
		color.Green("✓ Deployment started (ID: %s)", deployResp.DeploymentID)
		fmt.Println()
	}

	if pushNoWaitFlag {
		if jsonFlag {
			return printJSON(deployResult(target.Site.ID, deployResp.DeploymentID, deployResp.Status, ""))
		}
		fmt.Printf("Deployment %s is %s. Check progress with: pachim deployments\n", deployResp.DeploymentID, valueOr(deployResp.Status, "queued"))
		return nil
	}

	return pollDeployment(siteClient, target.Site.ID, deployResp.DeploymentID, plan.FirstDeploy)
}

func warnPackageContents(files *archive.FileList) {
	if len(files.Excluded) > 0 {
		var secrets []string
		for _, rel := range files.Excluded {
			if isEnvFile(rel) {
				secrets = append(secrets, rel)
			}
		}
		if len(secrets) > 0 {
			color.Yellow("  Not uploading %s (tracked in git, excluded by default; the server keeps its own).", strings.Join(secrets, ", "))
			fmt.Printf("  To ship it anyway, add \"!%s\" to %s.\n", secrets[0], archive.IgnoreFileName)
		}
		logVerbose("  Excluded %d file(s) by built-in rules or %s", len(files.Excluded), archive.IgnoreFileName)
	}

	if files.TotalBytes > largePackageBytes {
		color.Yellow("  Package is large (%.0f MB). Run 'pachim push --dry-run --list-files' to check for build output or dependencies; exclude them in %s.",
			float64(files.TotalBytes)/(1024*1024), archive.IgnoreFileName)
	}
}

func isEnvFile(rel string) bool {
	base := rel
	if i := strings.LastIndex(rel, "/"); i >= 0 {
		base = rel[i+1:]
	}
	return base == ".env" || strings.HasPrefix(base, ".env.")
}

// dryRunFiles reports the plan (JSON) and, with --list-files, what would be uploaded.
func dryRunFiles(cwd string, plan *deployPlan, gitMerge bool) error {
	if !pushListFilesFlag && !jsonFlag {
		return nil
	}

	files, err := archive.CollectFiles(cwd, archive.Options{IncludeGitDir: gitMerge, Include: pushIncludeFlag})
	if err != nil {
		return failf(ExitError, "Failed to list project files: %s", err)
	}

	if jsonFlag {
		out := plan.summary()
		out["dry_run"] = true
		out["file_count"] = len(files.Files)
		out["total_bytes"] = files.TotalBytes
		out["excluded"] = files.Excluded
		if pushListFilesFlag {
			out["files"] = files.Files
		}
		return printJSON(out)
	}

	fmt.Println()
	fmt.Printf("Files to upload (%d, %.2f MB before compression):\n", len(files.Files), float64(files.TotalBytes)/(1024*1024))
	for _, rel := range files.Files {
		fmt.Printf("  %s\n", rel)
	}
	if len(files.Excluded) > 0 {
		fmt.Println()
		fmt.Printf("Excluded by built-in rules or %s (%d):\n", archive.IgnoreFileName, len(files.Excluded))
		for _, rel := range files.Excluded {
			fmt.Printf("  %s\n", rel)
		}
	}
	fmt.Println()

	return nil
}

func resolveDeployUploadOptions(cwd string, target *pushTarget, siteInfo *api.SiteInfo) *api.DeployUploadOptions {
	opts := &api.DeployUploadOptions{}

	branch := resolveDeployBranch(target, siteInfo, cwd)

	if target.Head != nil && target.Head.Commit != "" {
		opts.CommitHash = target.Head.Commit
	} else if head, ok := git.CurrentHead(cwd); ok && head.Commit != "" {
		opts.CommitHash = head.Commit
	}

	opts.Branch = branch
	opts.SaveBranchAsDefault = pushSaveBranchFlag

	if verboseFlag && (branch != "" || opts.CommitHash != "") {
		label := branch
		if label == "" {
			label = "(detached)"
		}
		if opts.CommitHash != "" {
			short := opts.CommitHash
			if len(short) > 7 {
				short = short[:7]
			}
			fmt.Printf("  Deploy branch: %s @ %s\n", label, short)
		} else {
			fmt.Printf("  Deploy branch: %s\n", label)
		}
	}

	return opts
}

func deployResult(siteID, deploymentID, status, finishedAt string) map[string]any {
	return map[string]any{
		"ok":            status != "failed",
		"site_id":       siteID,
		"deployment_id": deploymentID,
		"status":        status,
		"finished_at":   finishedAt,
	}
}

// Variables (not constants) so tests can shorten them.
var (
	pollInterval           = 2 * time.Second
	pollMaxInterval        = 15 * time.Second
	pollMaxConsecutiveErrs = 20 // ~4-5 minutes of failures with backoff
)

func pollDeployment(client *api.Client, siteID, deploymentID string, wasFirstDeploy bool) error {
	timeout := pushTimeoutFlag
	if timeout <= 0 {
		timeout = 30 * time.Minute
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	if !quietFlag {
		color.Yellow("⟳ Waiting for deployment to complete...")
		fmt.Println()
	}

	streamer := newDeployOutputStreamer()
	onStatusLine := false
	endStatusLine := func() {
		if onStatusLine {
			fmt.Println()
			onStatusLine = false
		}
	}

	interval := pollInterval
	consecutiveErrs := 0

	for {
		select {
		case <-ctx.Done():
			endStatusLine()
			streamer.Write("", true)
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				return failf(ExitTimeout, "Stopped waiting after %s. Deployment %s may still be running; check: pachim deployments", timeout, deploymentID)
			}
			return &exitError{Code: ExitInterrupted, Msg: fmt.Sprintf("Stopped watching. Deployment %s keeps running on the server; check: pachim deployments", deploymentID)}
		case <-time.After(interval):
		}

		status, err := client.GetDeploymentStatus(siteID, deploymentID)
		if err != nil {
			endStatusLine()
			if apiErr, ok := api.AsAPIError(err); ok && apiErr.StatusCode >= 400 && apiErr.StatusCode < 500 && apiErr.StatusCode != 429 {
				// 401/403/404 will not fix themselves by retrying.
				return failAPI("Could not read deployment status", err)
			}

			consecutiveErrs++
			if consecutiveErrs >= pollMaxConsecutiveErrs {
				return failf(ExitTimeout, "Lost contact with Pachim (%s). Deployment %s may still be running; check: pachim deployments", err, deploymentID)
			}
			if !quietFlag {
				color.Yellow("  Checking status... (retrying: %s)", shortErr(err))
			}
			interval = min(interval*2, pollMaxInterval)
			continue
		}

		consecutiveErrs = 0
		interval = pollInterval

		switch status.Status {
		case "deploying":
			endStatusLine()
			streamer.Write(status.Output, false)
		case "finished":
			endStatusLine()
			streamer.Write(status.Output, true)
			if jsonFlag {
				return printJSON(deployResult(siteID, deploymentID, status.Status, status.FinishedAt))
			}
			fmt.Println()
			color.Green("✓ Deployment completed successfully!")
			if status.FinishedAt != "" && !quietFlag {
				fmt.Printf("  Finished at: %s\n", status.FinishedAt)
			}
			if isInteractive() {
				offerGitMergeAfterFirstDeploy(client, siteID, wasFirstDeploy)
				offerGitPush()
			}
			return nil
		case "failed":
			endStatusLine()
			streamer.Write(status.Output, true)
			if jsonFlag {
				_ = printJSON(deployResult(siteID, deploymentID, status.Status, status.FinishedAt))
				return failSilent(ExitDeployFailed)
			}
			fmt.Println()
			return failf(ExitDeployFailed, "✗ Deployment failed.")
		case "queued":
			if !quietFlag {
				fmt.Printf("\r  Status: queued...      ")
				onStatusLine = true
			}
		default:
			if !quietFlag {
				fmt.Printf("\r  Status: %s   ", status.Status)
				onStatusLine = true
			}
		}
	}
}

func shortErr(err error) string {
	msg := err.Error()
	if i := strings.IndexByte(msg, '\n'); i >= 0 {
		msg = msg[:i]
	}
	if len(msg) > 80 {
		msg = msg[:77] + "..."
	}
	return msg
}

type deployOutputStreamer struct {
	printedBytes int
	lineBuffer   strings.Builder
}

func newDeployOutputStreamer() *deployOutputStreamer {
	return &deployOutputStreamer{}
}

func (s *deployOutputStreamer) Write(output string, final bool) {
	if len(output) < s.printedBytes {
		s.printedBytes = 0
		s.lineBuffer.Reset()
	}

	if len(output) <= s.printedBytes && !final {
		return
	}

	chunk := output[s.printedBytes:]
	s.printedBytes = len(output)

	content := s.lineBuffer.String() + chunk
	s.lineBuffer.Reset()

	if content == "" {
		return
	}

	lines := strings.Split(content, "\n")

	if !final && !strings.HasSuffix(content, "\n") && len(lines) > 0 {
		s.lineBuffer.WriteString(lines[len(lines)-1])
		lines = lines[:len(lines)-1]
	}

	for _, line := range lines {
		line = strings.TrimRight(line, "\r")
		fmt.Println(line)
	}

	if final && s.lineBuffer.Len() > 0 {
		fmt.Println(s.lineBuffer.String())
		s.lineBuffer.Reset()
	}
}

func offerGitMergeAfterFirstDeploy(client *api.Client, siteID string, wasFirstDeploy bool) {
	if !wasFirstDeploy || !isGitRepo() || quietFlag {
		return
	}

	siteInfo, err := client.GetSiteInfo(siteID)
	if err != nil || siteInfo.GitMerge {
		return
	}

	fmt.Println()
	color.Cyan("First deploy completed successfully.")
	fmt.Println("  Enable git merge so future uploads merge with the server (like git push).")
	fmt.Println()

	if !readYesNo("Enable git merge for future pushes? [Y/n]: ", true) {
		return
	}

	if err := enableGitMergeOnServer(client, siteID); err != nil {
		reportError(err)
	}
}

func offerGitPush() {
	if !isGitRepo() || quietFlag {
		return
	}

	if !hasUnpushedCommits() {
		return
	}

	fmt.Println()
	if !readYesNo("You have unpushed commits. Push to remote? [y/N]: ", false) {
		return
	}

	cmd := exec.Command("git", "push")
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	if err := cmd.Run(); err != nil {
		color.Red("git push failed: %s", err)
		return
	}

	color.Green("✓ Pushed to remote.")
}

func isGitRepo() bool {
	cmd := exec.Command("git", "rev-parse", "--is-inside-work-tree")
	return cmd.Run() == nil
}

func hasUnpushedCommits() bool {
	cmd := exec.Command("git", "status", "--porcelain", "-b")
	output, err := cmd.Output()
	if err != nil {
		return false
	}

	return strings.Contains(string(output), "ahead")
}
