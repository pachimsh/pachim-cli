package cmd

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/pachimsh/cli/internal/api"
)

func TestPreviousFinishedDeploymentSkipsFailedAndCurrent(t *testing.T) {
	items := []api.DeploymentListItem{
		{ID: "d5", Status: "finished"},
		{ID: "d4", Status: "failed"},
		{ID: "d3", Status: "finished"},
		{ID: "d2", Status: "finished"},
	}

	got := previousFinishedDeployment(items)
	if got == nil || got.ID != "d3" {
		t.Fatalf("got %+v, want d3", got)
	}

	if previousFinishedDeployment(items[:2]) != nil {
		t.Fatal("a single finished deployment has nothing to go back to")
	}
}

func TestSetupJSONFileKeepsOtherServersAndRefusesDuplicates(t *testing.T) {
	setupDryRunFlag, setupForceFlag = false, false
	t.Cleanup(func() { setupDryRunFlag, setupForceFlag = false, false })

	path := filepath.Join(t.TempDir(), "sub", "mcp.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"mcpServers":{"other":{"url":"https://x"}},"theme":"dark"}`), 0o600); err != nil {
		t.Fatal(err)
	}

	spec := mcpSpec{Name: "pachim", URL: "https://api.pachim.sh/mcp/pachim", EnvVar: "PACHIM_API_KEY"}

	if _, err := setupJSONFile(path, "mcpServers", cursorEntry(spec), spec); err != nil {
		t.Fatal(err)
	}

	raw, _ := os.ReadFile(path)

	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}

	servers := doc["mcpServers"].(map[string]any)
	if _, ok := servers["other"]; !ok {
		t.Fatal("existing server was lost")
	}
	if doc["theme"] != "dark" {
		t.Fatal("unrelated settings were lost")
	}
	if strings.Contains(string(raw), "pachim_") || !strings.Contains(string(raw), "${env:PACHIM_API_KEY}") {
		t.Fatalf("the key must be referenced by variable, got: %s", raw)
	}

	if _, err := setupJSONFile(path, "mcpServers", cursorEntry(spec), spec); err == nil {
		t.Fatal("a second run must not silently replace the entry")
	}

	setupForceFlag = true
	if _, err := setupJSONFile(path, "mcpServers", cursorEntry(spec), spec); err != nil {
		t.Fatalf("--force should replace: %v", err)
	}
}

func TestSetupJSONFileDryRunWritesNothing(t *testing.T) {
	setupDryRunFlag = true
	t.Cleanup(func() { setupDryRunFlag = false })

	path := filepath.Join(t.TempDir(), "mcp.json")
	spec := mcpSpec{Name: "pachim", URL: "https://api.pachim.sh/mcp/pachim", EnvVar: "PACHIM_API_KEY"}

	if _, err := setupJSONFile(path, "mcpServers", piEntry(spec), spec); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err == nil {
		t.Fatal("dry run created a file")
	}
}

func TestSetupJSONFileRejectsBrokenJSONWithoutTouchingIt(t *testing.T) {
	setupDryRunFlag, setupForceFlag = false, false

	path := filepath.Join(t.TempDir(), "mcp.json")
	original := "{ not json // comment\n"
	if err := os.WriteFile(path, []byte(original), 0o600); err != nil {
		t.Fatal(err)
	}

	spec := mcpSpec{Name: "pachim", URL: "u", EnvVar: "K"}
	if _, err := setupJSONFile(path, "mcpServers", cursorEntry(spec), spec); err == nil {
		t.Fatal("expected an error for a file we cannot parse")
	}

	if got, _ := os.ReadFile(path); string(got) != original {
		t.Fatal("an unparseable file must be left untouched")
	}
}

func TestSetupTOMLFileAppendsAndKeepsExistingContent(t *testing.T) {
	setupDryRunFlag, setupForceFlag = false, false

	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte("model = \"x\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	spec := mcpSpec{Name: "pachim", URL: "https://api.pachim.sh/mcp/pachim", EnvVar: "PACHIM_API_KEY"}

	if _, err := setupTOMLFile(path, spec, codexBlock(spec), "[mcp_servers.pachim]"); err != nil {
		t.Fatal(err)
	}

	got, _ := os.ReadFile(path)
	if !strings.HasPrefix(string(got), "model = \"x\"\n") || !strings.Contains(string(got), "bearer_token_env_var = \"PACHIM_API_KEY\"") {
		t.Fatalf("unexpected file: %s", got)
	}

	if _, err := setupTOMLFile(path, spec, codexBlock(spec), "[mcp_servers.pachim]"); err == nil {
		t.Fatal("a second run must not append a duplicate table")
	}
}

func TestSetupNamesAreValidated(t *testing.T) {
	for _, bad := range []string{"", "1ABC", "A B", "A-B", "A;rm"} {
		if validEnvName(bad) {
			t.Errorf("%q should not be a valid env name", bad)
		}
	}
	for _, bad := range []string{"", "a b", "a.b", "a]b"} {
		if validServerName(bad) {
			t.Errorf("%q should not be a valid server name", bad)
		}
	}
	if !validEnvName("PACHIM_API_KEY") || !validServerName("pachim-prod_1") {
		t.Fatal("valid names rejected")
	}
}

func TestWriteSecretFileIsPrivate(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(path, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := writeSecretFile(path, "SECRET=1\n"); err != nil {
		t.Fatal(err)
	}

	got, _ := os.ReadFile(path)
	if string(got) != "SECRET=1\n" {
		t.Fatalf("content = %q", got)
	}

	if runtime.GOOS != "windows" {
		info, _ := os.Stat(path)
		if info.Mode().Perm() != 0o600 {
			t.Fatalf("mode = %o, want 600", info.Mode().Perm())
		}
	}
}
