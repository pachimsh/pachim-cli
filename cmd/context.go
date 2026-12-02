package cmd

import (
	"strings"

	"github.com/pachimsh/cli/internal/config"
)

func requireCredentials() (*config.Credentials, error) {
	creds, err := config.LoadCredentials(resolveProfile())
	if err != nil {
		return nil, errNotLoggedIn
	}
	return creds, nil
}

func requireProjectConfig() (*config.ProjectConfig, error) {
	projCfg, err := config.LoadProjectConfig()
	if err != nil {
		return nil, errNotInitialized
	}
	return projCfg, nil
}

// projectSite returns the site for alias (or the default site when alias is empty).
func projectSite(projCfg *config.ProjectConfig, alias string) (config.SiteConfig, error) {
	if alias == "" {
		alias = projCfg.Default
	}

	if site, ok := projCfg.Sites[alias]; ok {
		return site, nil
	}

	if len(projCfg.Sites) == 0 {
		return config.SiteConfig{}, errNoConfiguredSite
	}

	if alias == "" {
		return config.SiteConfig{}, failf(ExitUsage, "No default site set. Use --site <alias> or run: pachim use\nAvailable sites: %s",
			strings.Join(config.SortedSiteAliases(projCfg), ", "))
	}

	return config.SiteConfig{}, failf(ExitUsage, "Site '%s' not found in .pachim.json\nAvailable sites: %s",
		alias, strings.Join(config.SortedSiteAliases(projCfg), ", "))
}
