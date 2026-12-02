package archive

import (
	"archive/zip"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
)

func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for rel, content := range files {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestCollectFilesWithoutGitRespectsIgnoreRules(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"index.php":           "<?php",
		".env":                "SECRET=1",
		".env.example":        "SECRET=",
		"node_modules/x/i.js": "x",
		".gitignore":          "storage/\n*.log\n",
		"storage/cache.bin":   "x",
		"app.log":             "x",
		"api/.gitignore":      "tmp/\n",
		"api/tmp/a.txt":       "x",
		"api/main.go":         "package main",
		"public/robots.txt":   "x",
		".pachimignore":       "public/robots.txt\n",
	})

	list, err := CollectFiles(dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if list.GitProject {
		t.Fatal("temp dir must not be detected as a git project")
	}

	want := []string{".env.example", ".gitignore", ".pachimignore", "api/.gitignore", "api/main.go", "index.php"}
	if !slices.Equal(list.Files, want) {
		t.Fatalf("files = %v\nwant    %v", list.Files, want)
	}
}

func TestCollectFilesPachimignoreCanReincludeEnv(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"index.html":    "x",
		".env":          "PUBLIC=1",
		".pachimignore": "!.env\n",
	})

	list, err := CollectFiles(dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(list.Files, ".env") {
		t.Fatalf("expected .env to be re-included, got %v", list.Files)
	}
}

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.email=t@t", "-c", "user.name=t", "-c", "core.autocrlf=false"}, args...)...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func TestCollectFilesGitProject(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}

	dir := t.TempDir()
	git(t, dir, "init", "-q")
	writeFiles(t, dir, map[string]string{
		"main.go":       "package main",
		".env":          "SECRET=1", // committed by mistake
		".gitignore":    "vendor/\n",
		"vendor/lib.go": "x",
		"فایل.txt":      "persian name",
		"untracked.txt": "x",
	})
	git(t, dir, "add", "main.go", ".env", ".gitignore", "فایل.txt")
	git(t, dir, "commit", "-qm", "init")

	list, err := CollectFiles(dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !list.GitProject {
		t.Fatal("expected git project")
	}

	want := []string{".gitignore", "main.go", "untracked.txt", "فایل.txt"}
	if !slices.Equal(list.Files, want) {
		t.Fatalf("files = %v\nwant    %v", list.Files, want)
	}
	if !slices.Equal(list.Excluded, []string{".env"}) {
		t.Fatalf("excluded = %v, want [.env]", list.Excluded)
	}

	withGit, err := CollectFiles(dir, Options{IncludeGitDir: true})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(withGit.Files, ".git/HEAD") {
		t.Fatal("IncludeGitDir should ship .git")
	}
}

func TestCreateZipRoundTrip(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{"a.txt": "hello", "sub/b.txt": "world"})

	out := filepath.Join(t.TempDir(), "p.zip")
	var last int
	if err := CreateZip(dir, out, []string{"a.txt", "sub/b.txt"}, func(p int) { last = p }); err != nil {
		t.Fatal(err)
	}
	if last != 100 {
		t.Fatalf("progress ended at %d", last)
	}

	r, err := zip.OpenReader(out)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()

	var names []string
	for _, f := range r.File {
		names = append(names, f.Name)
	}
	if !slices.Equal(names, []string{"a.txt", "sub/b.txt"}) {
		t.Fatalf("zip entries = %v", names)
	}
}

func TestCollectFilesIncludeShipsGitignoredBuildOutput(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		".gitignore":          "vendor/\ndist/\n",
		"index.php":           "<?php",
		"vendor/autoload.php": "<?php",
		"vendor/.env":         "SECRET=1",
		"dist/app.js":         "x",
		"dist/app.js.map":     "x",
	})
	for _, args := range [][]string{{"init", "-q"}, {"add", "-A"}, {"-c", "user.email=a@b.c", "-c", "user.name=t", "commit", "-qm", "init"}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Skipf("git unavailable: %v %s", err, out)
		}
	}

	plain, err := CollectFiles(dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(plain.Files, "vendor/autoload.php") {
		t.Fatal("gitignored build output must not ship without --include")
	}

	list, err := CollectFiles(dir, Options{Include: []string{"vendor", "dist/app.js", "vendor/"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"vendor/autoload.php", "dist/app.js"} {
		if !slices.Contains(list.Files, want) {
			t.Fatalf("%s missing from %v", want, list.Files)
		}
	}
	if slices.Contains(list.Files, "vendor/.env") {
		t.Fatal("--include must never upload .env files")
	}
	if slices.Contains(list.Files, "dist/app.js.map") {
		t.Fatal("only the named file under dist was requested")
	}
	seen := map[string]bool{}
	for _, f := range list.Files {
		if seen[f] {
			t.Fatalf("duplicate entry %s", f)
		}
		seen[f] = true
	}
}

func TestCollectFilesIncludeRejectsEscapesAndMissingPaths(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{"a.txt": "x"})

	for _, bad := range []string{"../etc", "..", ".", "nope", filepath.Join(dir, "a.txt")} {
		if _, err := CollectFiles(dir, Options{Include: []string{bad}}); err == nil {
			t.Fatalf("--include %q should fail", bad)
		}
	}
}

func TestCreateZipNeverShipsWorldWritableFiles(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{"index.html": "x"})
	// Simulate what Windows reports for every file.
	if err := os.Chmod(filepath.Join(dir, "index.html"), 0o666); err != nil {
		t.Fatal(err)
	}

	out := filepath.Join(t.TempDir(), "p.zip")
	if err := CreateZip(dir, out, []string{"index.html"}, nil); err != nil {
		t.Fatal(err)
	}

	r, err := zip.OpenReader(out)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()

	if got := r.File[0].Mode().Perm(); got != 0o644 {
		t.Fatalf("mode = %o, want 644", got)
	}
}
