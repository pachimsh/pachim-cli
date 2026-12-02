package config

import "testing"

func TestSitesForBranch(t *testing.T) {
	cfg := &ProjectConfig{
		Sites: map[string]SiteConfig{
			"staging":    {DeployBranch: "develop"},
			"production": {DeployBranch: "main"},
			"legacy":     {DeployBranch: "main"},
		},
	}

	matches := SitesForBranch(cfg, "develop")
	if len(matches) != 1 || matches[0] != "staging" {
		t.Fatalf("expected [staging], got %#v", matches)
	}

	matches = SitesForBranch(cfg, "main")
	if len(matches) != 2 {
		t.Fatalf("expected 2 matches for main, got %#v", matches)
	}

	if len(SitesForBranch(cfg, "feature")) != 0 {
		t.Fatal("expected no matches for unknown branch")
	}
}

func TestSitesMissingDeployBranch(t *testing.T) {
	cfg := &ProjectConfig{
		Sites: map[string]SiteConfig{
			"a": {DeployBranch: "main"},
			"b": {},
			"c": {DeployBranch: "develop"},
		},
	}

	missing := SitesMissingDeployBranch(cfg)
	if len(missing) != 1 || missing[0] != "b" {
		t.Fatalf("expected [b], got %#v", missing)
	}

	if SiteAliasForBranch(cfg, "main") != "a" {
		t.Fatal("expected site a for main branch")
	}
}

func TestStaleSitesOnlyInsideCatalogScope(t *testing.T) {
	cfg := &ProjectConfig{
		Sites: map[string]SiteConfig{
			"personal-gone": {ID: "p1"},
			"personal-live": {ID: "p2"},
			"team-a-gone":   {ID: "a1", WorkspaceID: "ws-a"},
			"team-b":        {ID: "b1", WorkspaceID: "ws-b"}, // not visible to this token
		},
	}

	// Full user catalog: personal + team A, but not team B.
	stale := StaleSites(cfg, CatalogScope{
		SiteIDs:          map[string]struct{}{"p2": {}},
		WorkspaceIDs:     map[string]struct{}{"ws-a": {}},
		IncludesPersonal: true,
	})
	if len(stale) != 2 || stale[0] != "personal-gone" || stale[1] != "team-a-gone" {
		t.Fatalf("unexpected stale sites: %v", stale)
	}

	// API key pinned to team A: personal sites and team B are out of scope.
	stale = StaleSites(cfg, CatalogScope{
		SiteIDs:      map[string]struct{}{},
		WorkspaceIDs: map[string]struct{}{"ws-a": {}},
	})
	if len(stale) != 1 || stale[0] != "team-a-gone" {
		t.Fatalf("API-key scope should only flag team A sites, got %v", stale)
	}

	// Empty catalog response: never prune.
	if stale := StaleSites(cfg, CatalogScope{}); len(stale) != 0 {
		t.Fatalf("empty catalog must not prune, got %v", stale)
	}
}

func TestStaleSitesUsesProjectWorkspaceFallback(t *testing.T) {
	cfg := &ProjectConfig{
		WorkspaceID: "ws-a",
		Sites:       map[string]SiteConfig{"site": {ID: "s1"}},
	}

	// Site has no workspace of its own; project says ws-a, which is not in scope.
	stale := StaleSites(cfg, CatalogScope{SiteIDs: map[string]struct{}{"x": {}}, IncludesPersonal: true})
	if len(stale) != 0 {
		t.Fatalf("site in ws-a must not be pruned by a catalog without ws-a, got %v", stale)
	}
}

func TestRemoveSitesRepairsDefault(t *testing.T) {
	cfg := &ProjectConfig{
		Default: "gone",
		Sites: map[string]SiteConfig{
			"gone": {ID: "id-1", Domain: "gone.example.com"},
			"live": {ID: "id-2", Domain: "live.example.com"},
		},
	}

	removed, changed := RemoveSites(cfg, []string{"gone"})
	if !changed || len(removed) != 1 || removed[0] != "gone" {
		t.Fatalf("unexpected prune result: changed=%v removed=%#v", changed, removed)
	}

	if cfg.Default != "live" {
		t.Fatalf("expected default live, got %q", cfg.Default)
	}

	if len(cfg.Sites) != 1 {
		t.Fatal("expected one site left")
	}
}

func TestOnlySiteAlias(t *testing.T) {
	cfg := &ProjectConfig{
		Sites: map[string]SiteConfig{
			"only": {Domain: "api.example.com"},
		},
	}

	alias, ok := OnlySiteAlias(cfg)
	if !ok || alias != "only" {
		t.Fatalf("expected only site alias, got %q ok=%v", alias, ok)
	}

	cfg.Sites["second"] = SiteConfig{}
	if _, ok := OnlySiteAlias(cfg); ok {
		t.Fatal("expected false when multiple sites configured")
	}
}
