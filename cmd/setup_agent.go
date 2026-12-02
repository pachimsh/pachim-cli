package cmd

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/fatih/color"
	"github.com/spf13/cobra"
)

// The Pachim MCP server accepts a workspace API key as a bearer token. The key is never written to
// a config file: agents are pointed at an environment variable (default PACHIM_API_KEY) instead.

var (
	setupAgentFlag   string
	setupScopeFlag   string
	setupEnvVarFlag  string
	setupNameFlag    string
	setupDryRunFlag  bool
	setupForceFlag   bool
	setupAgentOrder  = []string{"claude-code", "cursor", "codex", "copilot", "opencode", "grok", "pi", "antigravity", "devin", "print"}
	agentDescription = map[string]string{
		"claude-code": "Claude Code (runs `claude mcp add`)",
		"cursor":      "Cursor (.cursor/mcp.json)",
		"codex":       "OpenAI Codex CLI (~/.codex/config.toml)",
		"copilot":     "GitHub Copilot CLI (~/.copilot/mcp-config.json)",
		"opencode":    "OpenCode (opencode.json)",
		"grok":        "Grok Build (~/.grok/config.toml)",
		"pi":          "pi (~/.pi/agent/mcp.json)",
		"antigravity": "Google Antigravity (~/.gemini/config/mcp_config.json)",
		"devin":       "Devin for Terminal (prints the entry; file format not verified)",
		"print":       "Only print the endpoint and a generic config",
	}
)

var setupCmd = &cobra.Command{
	Use:   "setup",
	Short: "Set up Pachim for your tools",
}

var setupAgentCmd = &cobra.Command{
	Use:   "agent",
	Short: "Register the Pachim MCP server in an AI coding agent",
	Long: `Adds the Pachim MCP server to an AI coding agent so it can list servers, read logs,
deploy and more, with the same permissions as a workspace API key.

The API key is NOT written to any file. The agent is told to read it from the environment
variable PACHIM_API_KEY (change it with --env-var). Create a key in the panel under
workspace settings > API keys, then set the variable once:

  PowerShell:  [Environment]::SetEnvironmentVariable("PACHIM_API_KEY", "<key>", "User")
  bash/zsh:    export PACHIM_API_KEY=<key>   (put it in your shell profile)

Agents: ` + strings.Join(setupAgentOrder, ", ") + `.
Without --agent, agents found on this machine are listed and you choose.`,
	Example: `  pachim setup agent --agent claude-code
  pachim setup agent --agent cursor --scope project
  pachim setup agent --agent print`,
	Args: cobra.NoArgs,
	RunE: runSetupAgent,
}

func init() {
	setupAgentCmd.Flags().StringVar(&setupAgentFlag, "agent", "", "Agent to configure ("+strings.Join(setupAgentOrder, "|")+")")
	setupAgentCmd.Flags().StringVar(&setupScopeFlag, "scope", "user", "Where to save it: user (all projects) or project (this directory)")
	setupAgentCmd.Flags().StringVar(&setupEnvVarFlag, "env-var", "PACHIM_API_KEY", "Environment variable that holds the workspace API key")
	setupAgentCmd.Flags().StringVar(&setupNameFlag, "name", "pachim", "Name of the MCP server entry")
	setupAgentCmd.Flags().BoolVar(&setupDryRunFlag, "dry-run", false, "Show what would change without writing anything")
	setupAgentCmd.Flags().BoolVar(&setupForceFlag, "force", false, "Replace an existing entry with the same name")
	setupCmd.AddCommand(setupAgentCmd)
}

func mcpEndpoint() string {
	return strings.TrimRight(resolveBaseURL(), "/") + "/mcp/pachim"
}

func runSetupAgent(cmd *cobra.Command, args []string) error {
	if setupScopeFlag != "user" && setupScopeFlag != "project" {
		return failf(ExitUsage, "--scope must be user or project.")
	}

	if !validEnvName(setupEnvVarFlag) {
		return failf(ExitUsage, "--env-var must be a valid variable name (letters, digits, underscore).")
	}

	if !validServerName(setupNameFlag) {
		return failf(ExitUsage, "--name may only contain letters, digits, hyphens and underscores.")
	}

	agent := strings.ToLower(strings.TrimSpace(setupAgentFlag))
	if agent == "" {
		var err error
		if agent, err = chooseAgent(); err != nil {
			return err
		}
	}

	if _, ok := agentDescription[agent]; !ok {
		return failf(ExitUsage, "Unknown agent %q. Choose one of: %s", agent, strings.Join(setupAgentOrder, ", "))
	}

	spec := mcpSpec{Name: setupNameFlag, URL: mcpEndpoint(), EnvVar: setupEnvVarFlag}

	var (
		note string
		err  error
	)

	switch agent {
	case "claude-code":
		note, err = setupClaudeCode(spec)
	case "cursor":
		note, err = setupJSONFile(agentFile("cursor", spec), "mcpServers", cursorEntry(spec), spec)
	case "copilot":
		if setupScopeFlag == "project" {
			return failf(ExitUsage, "Copilot CLI is only configured per user here; use --scope user.")
		}

		note, err = setupJSONFile(agentFile("copilot", spec), "mcpServers", copilotEntry(spec), spec)
	case "pi":
		note, err = setupJSONFile(agentFile("pi", spec), "mcpServers", piEntry(spec), spec)
	case "antigravity":
		note, err = setupJSONFile(agentFile("antigravity", spec), "mcpServers", antigravityEntry(spec), spec)
	case "opencode":
		note, err = setupJSONFile(agentFile("opencode", spec), "mcp", opencodeEntry(spec), spec)
	case "codex":
		note, err = setupTOMLFile(agentFile("codex", spec), spec, codexBlock(spec), "[mcp_servers."+spec.Name+"]")
	case "grok":
		note, err = setupTOMLFile(agentFile("grok", spec), spec, grokBlock(spec), "[mcp_servers."+spec.Name+"]")
	case "devin", "print":
		note = printGeneric(spec, agent == "devin")
	}

	if err != nil {
		return err
	}

	if jsonFlag {
		return printJSON(map[string]any{"ok": true, "agent": agent, "endpoint": spec.URL, "env_var": spec.EnvVar, "dry_run": setupDryRunFlag})
	}

	fmt.Println(note)
	printKeyReminder(spec)

	return nil
}

type mcpSpec struct {
	Name   string
	URL    string
	EnvVar string
}

func validEnvName(s string) bool {
	if s == "" || (s[0] >= '0' && s[0] <= '9') {
		return false
	}

	for _, r := range s {
		if !(r == '_' || (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9')) {
			return false
		}
	}

	return true
}

func validServerName(s string) bool {
	if s == "" {
		return false
	}

	for _, r := range s {
		if !(r == '_' || r == '-' || (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9')) {
			return false
		}
	}

	return true
}

func printKeyReminder(spec mcpSpec) {
	fmt.Println()

	if os.Getenv(spec.EnvVar) == "" {
		color.Yellow("%s is not set in this shell.", spec.EnvVar)
		fmt.Println("Create a workspace API key in the panel (workspace settings > API keys), then set it once:")
		fmt.Printf("  PowerShell:  [Environment]::SetEnvironmentVariable(\"%s\", \"<key>\", \"User\")\n", spec.EnvVar)
		fmt.Printf("  bash/zsh:    export %s=<key>\n", spec.EnvVar)
		fmt.Println("Restart the agent afterwards so it picks the variable up.")

		return
	}

	color.Green("✓ %s is set. Restart the agent so it connects.", spec.EnvVar)
}

// ---- agent detection ---------------------------------------------------------------------------

func agentDetected(agent string) bool {
	home, _ := os.UserHomeDir()

	switch agent {
	case "claude-code":
		return lookPath("claude")
	case "cursor":
		return dirExists(filepath.Join(home, ".cursor"))
	case "codex":
		return lookPath("codex") || dirExists(filepath.Join(home, ".codex"))
	case "copilot":
		return lookPath("copilot") || dirExists(filepath.Join(home, ".copilot"))
	case "opencode":
		return lookPath("opencode")
	case "grok":
		return lookPath("grok") || dirExists(filepath.Join(home, ".grok"))
	case "pi":
		return lookPath("pi") || dirExists(filepath.Join(home, ".pi"))
	case "antigravity":
		return dirExists(filepath.Join(home, ".gemini"))
	case "devin":
		return lookPath("devin")
	}

	return false
}

func lookPath(name string) bool {
	_, err := exec.LookPath(name)

	return err == nil
}

func dirExists(path string) bool {
	info, err := os.Stat(path)

	return err == nil && info.IsDir()
}

func chooseAgent() (string, error) {
	if !isInteractive() {
		return "", failf(ExitUsage, "Choose an agent with --agent (%s).", strings.Join(setupAgentOrder, ", "))
	}

	fmt.Println("Which agent do you want to set up?")

	for i, a := range setupAgentOrder {
		mark := " "
		if agentDetected(a) {
			mark = color.GreenString("✓")
		}

		fmt.Printf("  %2d. %s %-12s %s\n", i+1, mark, a, agentDescription[a])
	}

	fmt.Print("Number or name: ")

	var answer string
	_, _ = fmt.Scanln(&answer)
	answer = strings.ToLower(strings.TrimSpace(answer))

	for i, a := range setupAgentOrder {
		if answer == a || answer == fmt.Sprint(i+1) {
			return a, nil
		}
	}

	return "", errCancelled
}

// ---- config locations --------------------------------------------------------------------------

func agentFile(agent string, spec mcpSpec) string {
	home, _ := os.UserHomeDir()
	project := setupScopeFlag == "project"
	cwd, _ := os.Getwd()

	switch agent {
	case "cursor":
		if project {
			return filepath.Join(cwd, ".cursor", "mcp.json")
		}

		return filepath.Join(home, ".cursor", "mcp.json")
	case "copilot":
		return filepath.Join(home, ".copilot", "mcp-config.json")
	case "pi":
		if project {
			return filepath.Join(cwd, ".pi", "mcp.json")
		}

		if dir := os.Getenv("PI_CODING_AGENT_DIR"); dir != "" {
			return filepath.Join(dir, "mcp.json")
		}

		return filepath.Join(home, ".pi", "agent", "mcp.json")
	case "antigravity":
		if project {
			return filepath.Join(cwd, ".agents", "mcp_config.json")
		}

		return filepath.Join(home, ".gemini", "config", "mcp_config.json")
	case "opencode":
		if project {
			return filepath.Join(cwd, "opencode.json")
		}

		return filepath.Join(home, ".config", "opencode", "opencode.json")
	case "codex":
		if project {
			return filepath.Join(cwd, ".codex", "config.toml")
		}

		return filepath.Join(home, ".codex", "config.toml")
	case "grok":
		if project {
			return filepath.Join(cwd, ".grok", "config.toml")
		}

		return filepath.Join(home, ".grok", "config.toml")
	}

	return ""
}

// ---- per-agent JSON entries (variable syntax differs per agent; verified against each agent's docs) ----

func cursorEntry(s mcpSpec) map[string]any {
	return map[string]any{"url": s.URL, "headers": map[string]string{"Authorization": "Bearer ${env:" + s.EnvVar + "}"}}
}

func copilotEntry(s mcpSpec) map[string]any {
	return map[string]any{"type": "http", "url": s.URL, "headers": map[string]string{"Authorization": "Bearer ${" + s.EnvVar + "}"}, "tools": []string{"*"}}
}

func piEntry(s mcpSpec) map[string]any {
	return map[string]any{"type": "http", "url": s.URL, "headers": map[string]string{"Authorization": "Bearer ${" + s.EnvVar + "}"}}
}

func antigravityEntry(s mcpSpec) map[string]any {
	// Antigravity documents no variable expansion for headers, so the key cannot be referenced here.
	return map[string]any{"serverUrl": s.URL, "headers": map[string]string{"Authorization": "Bearer YOUR_PACHIM_API_KEY"}}
}

func opencodeEntry(s mcpSpec) map[string]any {
	return map[string]any{"type": "remote", "url": s.URL, "oauth": false, "headers": map[string]string{"Authorization": "Bearer {env:" + s.EnvVar + "}"}}
}

// setupJSONFile adds entry under root[name] of a JSON config file, keeping everything else.
func setupJSONFile(path, root string, entry map[string]any, spec mcpSpec) (string, error) {
	doc := map[string]any{}

	if data, err := os.ReadFile(path); err == nil {
		if len(strings.TrimSpace(string(data))) > 0 {
			if err := json.Unmarshal(data, &doc); err != nil {
				return "", failf(ExitError, "%s is not plain JSON (%v). Edit it by hand and add:\n%s", path, err, renderEntry(root, spec.Name, entry))
			}
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", failf(ExitError, "Could not read %s: %v", path, err)
	}

	servers, _ := doc[root].(map[string]any)
	if servers == nil {
		servers = map[string]any{}
	}

	if _, exists := servers[spec.Name]; exists && !setupForceFlag {
		return "", failf(ExitUsage, "%s already has an entry named %q. Use --force to replace it, or --name.", path, spec.Name)
	}

	servers[spec.Name] = entry
	doc[root] = servers

	out, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return "", err
	}

	if setupDryRunFlag {
		return fmt.Sprintf("Would write %s:\n%s", path, string(out)), nil
	}

	if err := writeConfigFile(path, append(out, '\n')); err != nil {
		return "", err
	}

	msg := fmt.Sprintf("✓ Added %q to %s", spec.Name, path)
	if root == "mcp" {
		msg += "\n  (opencode needs the key in the variable below.)"
	}

	if _, isAnti := entry["serverUrl"]; isAnti {
		msg += "\n  Antigravity does not expand variables: replace YOUR_PACHIM_API_KEY in that file with your key."
	}

	return msg, nil
}

func renderEntry(root, name string, entry map[string]any) string {
	out, _ := json.MarshalIndent(map[string]any{root: map[string]any{name: entry}}, "", "  ")

	return string(out)
}

func writeConfigFile(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return failf(ExitError, "Could not create %s: %v", filepath.Dir(path), err)
	}

	// Config files can later hold a key (Antigravity), so keep them private.
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return failf(ExitError, "Could not write %s: %v", path, err)
	}

	return nil
}

// ---- TOML agents (append a table; never rewrite the user's file) ---------------------------------

func codexBlock(s mcpSpec) string {
	return fmt.Sprintf("[mcp_servers.%s]\nurl = %q\nbearer_token_env_var = %q\n", s.Name, s.URL, s.EnvVar)
}

func grokBlock(s mcpSpec) string {
	return fmt.Sprintf("[mcp_servers.%s]\nurl = %q\nenabled = true\nbearer_token_env_var = %q\n", s.Name, s.URL, s.EnvVar)
}

func setupTOMLFile(path string, spec mcpSpec, block, header string) (string, error) {
	existing := ""
	if data, err := os.ReadFile(path); err == nil {
		existing = string(data)
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", failf(ExitError, "Could not read %s: %v", path, err)
	}

	if strings.Contains(existing, header) {
		return "", failf(ExitUsage, "%s already has %s. Edit it by hand to change it (or use --name).", path, header)
	}

	if setupDryRunFlag {
		return fmt.Sprintf("Would append to %s:\n%s", path, block), nil
	}

	content := existing
	if content != "" && !strings.HasSuffix(content, "\n") {
		content += "\n"
	}

	if content != "" {
		content += "\n"
	}

	if err := writeConfigFile(path, []byte(content+block)); err != nil {
		return "", err
	}

	return fmt.Sprintf("✓ Added %q to %s", spec.Name, path), nil
}

// ---- Claude Code (uses its own CLI so its config format is never touched by us) -------------------

func setupClaudeCode(spec mcpSpec) (string, error) {
	scope := "user"
	if setupScopeFlag == "project" {
		scope = "project"
	}

	args := []string{"mcp", "add", "--transport", "http", "--scope", scope, spec.Name, spec.URL,
		"--header", "Authorization: Bearer ${" + spec.EnvVar + "}"}

	line := "claude " + strings.Join(quoteArgs(args), " ")

	if setupDryRunFlag {
		return "Would run:\n  " + line, nil
	}

	if !lookPath("claude") {
		return "", failf(ExitError, "The `claude` command was not found. Install Claude Code, or run this yourself:\n  %s", line)
	}

	if setupForceFlag {
		_ = exec.Command("claude", "mcp", "remove", "--scope", scope, spec.Name).Run()
	}

	c := exec.Command("claude", args...)
	out, err := c.CombinedOutput()
	if err != nil {
		return "", failf(ExitError, "claude mcp add failed: %s\n%s", strings.TrimSpace(string(out)), "Use --force to replace an existing entry.")
	}

	return fmt.Sprintf("✓ Added %q to Claude Code (%s scope)\n%s", spec.Name, scope, strings.TrimSpace(string(out))), nil
}

func quoteArgs(args []string) []string {
	out := make([]string, len(args))

	for i, a := range args {
		if strings.ContainsAny(a, " ${}") {
			out[i] = `"` + a + `"`
		} else {
			out[i] = a
		}
	}

	return out
}

// ---- print / devin ------------------------------------------------------------------------------

func printGeneric(spec mcpSpec, devin bool) string {
	var b strings.Builder

	fmt.Fprintf(&b, "Pachim MCP endpoint (streamable HTTP):\n  %s\n\n", spec.URL)
	fmt.Fprintf(&b, "Authentication: header  Authorization: Bearer <workspace API key>\n")
	fmt.Fprintf(&b, "Keep the key in an environment variable (%s) if your agent can expand variables.\n\n", spec.EnvVar)

	b.WriteString("Generic JSON (adapt the field names to your agent):\n")
	b.WriteString(renderEntry("mcpServers", spec.Name, map[string]any{
		"url":     spec.URL,
		"headers": map[string]string{"Authorization": "Bearer ${" + spec.EnvVar + "}"},
	}))
	b.WriteString("\n")

	if devin {
		b.WriteString("\nDevin for Terminal: add this entry to .devin/mcp_config.json (project) or ~/.config/devin/mcp_config.json,\n")
		b.WriteString("or use `devin mcp add`. Its exact remote-server fields were not verified here; check docs.devin.ai.\n")
	}


	return b.String()
}
