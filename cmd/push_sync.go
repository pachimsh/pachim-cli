package cmd

import (
	"fmt"
	"strings"

	"github.com/fatih/color"
	"github.com/pachimsh/cli/internal/api"
	"github.com/pachimsh/cli/internal/config"
)

var errNoConfiguredSites = errNoConfiguredSite

// catalogScope lists what a catalog response can vouch for.
func catalogScope(catalog *api.Catalog) config.CatalogScope {
	scope := config.CatalogScope{
		SiteIDs:      remoteSiteIDsFromCatalog(catalog),
		WorkspaceIDs: map[string]struct{}{},
	}
	if catalog == nil {
		return scope
	}

	for _, workspace := range catalog.Workspaces {
		if workspace.IsPersonal {
			scope.IncludesPersonal = true
			continue
		}
		if id := strings.TrimSpace(workspace.ID); id != "" {
			scope.WorkspaceIDs[id] = struct{}{}
		}
	}

	return scope
}

// syncProjectConfigWithServer removes sites that were deleted on Pachim.
// It only touches sites whose workspace the catalog covers, never rewrites
// .pachim.json without a terminal, and asks before removing anything.
func syncProjectConfigWithServer(projCfg *config.ProjectConfig, creds *config.Credentials) error {
	if len(projCfg.Sites) == 0 {
		return errNoConfiguredSites
	}

	client := newCatalogAPIClient(creds)
	catalog, err := client.ListCatalog()
	if err != nil {
		return failAPI("Failed to fetch sites from Pachim", err)
	}

	stale := config.StaleSites(projCfg, catalogScope(catalog))
	if len(stale) == 0 {
		return nil
	}

	if !quietFlag || !isInteractive() {
		fmt.Println()
		color.Yellow("These sites in .pachim.json no longer exist on Pachim (or you lost access):")
		for _, alias := range stale {
			fmt.Printf("  • %s (%s)\n", alias, projCfg.Sites[alias].Domain)
		}
	}

	if !isInteractive() {
		fmt.Println("  Leaving .pachim.json unchanged. Run 'pachim link sync' in a terminal to clean it up.")
		fmt.Println()
		return nil
	}

	if !readYesNo("Remove them from .pachim.json? [Y/n]: ", true) {
		fmt.Println()
		return nil
	}

	removed, changed := config.RemoveSites(projCfg, stale)
	if !changed {
		return nil
	}
	logVerbose("Removed stale sites: %v", removed)

	if err := config.SaveProjectConfig(projCfg); err != nil {
		return failf(ExitError, "Failed to save .pachim.json: %s", err)
	}

	if !quietFlag {
		if projCfg.Default != "" {
			fmt.Printf("  Default site is now: %s\n", projCfg.Default)
		}
		color.Green("✓ Updated .pachim.json")
		fmt.Println()
	}

	if len(projCfg.Sites) == 0 {
		return errNoConfiguredSites
	}

	return nil
}
