package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

type Credentials struct {
	Token         string `json:"token"`
	Email         string `json:"email"`
	Name          string `json:"name"`
	WorkspaceID   string `json:"workspace_id,omitempty"`
	WorkspaceName string `json:"workspace_name,omitempty"`
	WorkspaceSlug string `json:"workspace_slug,omitempty"`
}

type SiteConfig struct {
	ID            string `json:"site_id"`
	Domain        string `json:"domain"`
	DeployBranch  string `json:"deploy_branch,omitempty"`
	Label         string `json:"label,omitempty"`
	WorkspaceID   string `json:"workspace_id,omitempty"`
	WorkspaceName string `json:"workspace_name,omitempty"`
}

// DisplayName returns the human-friendly site name (label, or alias).
func (s SiteConfig) DisplayName(alias string) string {
	if label := strings.TrimSpace(s.Label); label != "" {
		return label
	}
	return alias
}

type ProjectConfig struct {
	WorkspaceID string                `json:"workspace_id,omitempty"`
	Default     string                `json:"default"`
	Sites       map[string]SiteConfig `json:"sites"`
}

type GlobalConfig struct {
	APIURL string `json:"api_url,omitempty"`
}

func PachimDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}

	return filepath.Join(home, ".pachim"), nil
}

func ProfilePath(profile string) (string, error) {
	dir, err := PachimDir()
	if err != nil {
		return "", err
	}

	return filepath.Join(dir, "profiles", profile+".json"), nil
}

func ProjectConfigPath() string {
	return ".pachim.json"
}

func GlobalConfigPath() (string, error) {
	dir, err := PachimDir()
	if err != nil {
		return "", err
	}

	return filepath.Join(dir, "pachim.json"), nil
}

func LoadGlobalConfig() (*GlobalConfig, error) {
	path, err := GlobalConfigPath()
	if err != nil {
		return nil, err
	}

	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return &GlobalConfig{}, nil
		}
		return nil, err
	}

	var cfg GlobalConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, err
	}

	return &cfg, nil
}

func SaveGlobalConfig(cfg *GlobalConfig) error {
	path, err := GlobalConfigPath()
	if err != nil {
		return err
	}

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}

	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}

	return os.WriteFile(path, data, 0600)
}

func SaveGlobalAPIURL(apiURL string) error {
	cfg, err := LoadGlobalConfig()
	if err != nil {
		return err
	}

	cfg.APIURL = apiURL

	return SaveGlobalConfig(cfg)
}

func ClearGlobalAPIURL() error {
	path, err := GlobalConfigPath()
	if err != nil {
		return err
	}

	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}

	return nil
}

// TokenEnvVar lets CI and servers authenticate without a saved profile.
const TokenEnvVar = "PACHIM_TOKEN"

func LoadCredentials(profile string) (*Credentials, error) {
	if token := strings.TrimSpace(os.Getenv(TokenEnvVar)); token != "" {
		return &Credentials{Token: token, Name: "API token (" + TokenEnvVar + ")"}, nil
	}

	path, err := ProfilePath(profile)
	if err != nil {
		return nil, err
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	var creds Credentials
	if err := json.Unmarshal(data, &creds); err != nil {
		return nil, err
	}

	return &creds, nil
}

func SaveCredentials(profile string, creds *Credentials) error {
	path, err := ProfilePath(profile)
	if err != nil {
		return err
	}

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}

	data, err := json.MarshalIndent(creds, "", "  ")
	if err != nil {
		return err
	}

	return os.WriteFile(path, data, 0600)
}

func DeleteCredentials(profile string) error {
	path, err := ProfilePath(profile)
	if err != nil {
		return err
	}

	return os.Remove(path)
}

func ListProfiles() ([]string, error) {
	dir, err := PachimDir()
	if err != nil {
		return nil, err
	}

	profilesDir := filepath.Join(dir, "profiles")
	entries, err := os.ReadDir(profilesDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}

	var profiles []string
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if ext := filepath.Ext(name); ext == ".json" {
			profiles = append(profiles, name[:len(name)-len(ext)])
		}
	}

	return profiles, nil
}

func LoadProjectConfig() (*ProjectConfig, error) {
	data, err := os.ReadFile(ProjectConfigPath())
	if err != nil {
		return nil, err
	}

	var cfg ProjectConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, err
	}

	return &cfg, nil
}

func SaveProjectConfig(cfg *ProjectConfig) error {
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}

	return os.WriteFile(ProjectConfigPath(), data, 0644)
}
