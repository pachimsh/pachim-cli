package archive

import "testing"

func TestMatcherGitignoreSemantics(t *testing.T) {
	m := &Matcher{}
	for _, line := range []string{
		"# comment",
		"*.log",
		"/build",
		"dist/",
		"docs/**/*.tmp",
		"!keep.log",
		"secret?.txt",
		"**/cache",
	} {
		m.Add("", line, "test")
	}

	cases := []struct {
		path  string
		isDir bool
		want  bool
	}{
		{"app.log", false, true},
		{"logs/app.log", false, true},
		{"keep.log", false, false},
		{"build", true, true},
		{"build/out.js", false, true},
		{"src/build/out.js", false, false}, // "/build" is anchored to the root
		{"dist", false, false},             // "dist/" only matches directories
		{"dist/app.js", false, true},
		{"packages/x/dist/app.js", false, true},
		{"docs/a/b/x.tmp", false, true},
		{"docs/x.tmp", false, true},
		{"other/x.tmp", false, false},
		{"secret1.txt", false, true},
		{"secret12.txt", false, false},
		{"a/b/cache/x", false, true},
		{"src/main.go", false, false},
	}

	for _, tc := range cases {
		if got := m.Ignored(tc.path, tc.isDir); got != tc.want {
			t.Errorf("Ignored(%q, dir=%v) = %v, want %v", tc.path, tc.isDir, got, tc.want)
		}
	}
}

func TestMatcherNestedBaseAndOverride(t *testing.T) {
	m := &Matcher{}
	m.Add("", ".env", "built-in")
	m.Add("api", "tmp/", "api/.gitignore")
	m.AddOverride("", "!.env", ".pachimignore")
	// A nested .gitignore loaded after .pachimignore must not beat it.
	m.Add("api", ".env", "api/.gitignore")

	if m.Ignored(".env", false) {
		t.Error(".env should be re-included by the override")
	}
	if m.Ignored("api/.env", false) {
		t.Error("override must win over a later nested rule")
	}
	if !m.Ignored("api/tmp/x", false) {
		t.Error("api/tmp/ should be ignored by the nested rule")
	}
	if m.Ignored("tmp/x", false) {
		t.Error("nested rule must not apply outside its directory")
	}
}

func TestMatcherCannotReincludeInsideIgnoredDir(t *testing.T) {
	m := &Matcher{}
	m.Add("", "node_modules/", "test")
	m.Add("", "!node_modules/keep.js", "test")

	if !m.Ignored("node_modules/keep.js", false) {
		t.Error("git does not re-include files inside an excluded directory")
	}
}

func TestDefaultRulesExcludeEnvButKeepExample(t *testing.T) {
	m := &Matcher{}
	for _, line := range defaultRules(false, true) {
		m.Add("", line, "built-in")
	}

	for path, want := range map[string]bool{
		".env":                 true,
		".env.production":      true,
		"config/.env":          true,
		".env.example":         false,
		".env.testing.example": false,
		".git/HEAD":            true,
		"environment.ts":       false,
	} {
		if got := m.Ignored(path, false); got != want {
			t.Errorf("Ignored(%q) = %v, want %v", path, got, want)
		}
	}
}
