package archive

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

// Options controls what goes into the deploy package.
type Options struct {
	// IncludeGitDir ships the .git directory. Git-merge uploads need it; full-replace
	// uploads do not (a project can still force it with "!.git/" in .pachimignore).
	IncludeGitDir bool
}

// FileList is the set of files that will be packaged.
type FileList struct {
	Files      []string // slash paths relative to the project root, sorted
	Excluded   []string // files git would ship but the default/.pachimignore rules dropped
	GitProject bool
	TotalBytes int64
}

// CollectFiles decides which files belong in the deploy package.
//
// Git projects: what `git ls-files --cached --others --exclude-standard` lists
// (so .gitignore applies), plus .git when IncludeGitDir is set.
// Other projects: every file, filtered by .gitignore files found while walking.
// Both: built-in rules (.env*, …) first, then .pachimignore, which wins.
func CollectFiles(projectDir string, opts Options) (*FileList, error) {
	gitFiles, gitErr := gitListFiles(projectDir)
	gitProject := gitErr == nil

	m := &Matcher{}
	for _, line := range defaultRules(opts.IncludeGitDir, gitProject) {
		m.Add("", line, "built-in")
	}
	if err := m.AddFile(filepath.Join(projectDir, IgnoreFileName), "", true); err != nil {
		return nil, fmt.Errorf("failed to read %s: %w", IgnoreFileName, err)
	}

	list := &FileList{GitProject: gitProject}

	if gitProject {
		for _, rel := range gitFiles {
			if m.Ignored(rel, false) {
				list.Excluded = append(list.Excluded, rel)
				continue
			}
			list.Files = append(list.Files, rel)
		}

		if !m.Ignored(".git", true) {
			gitDir := filepath.Join(projectDir, ".git")
			if info, err := os.Stat(gitDir); err == nil && info.IsDir() {
				files, err := walkAll(projectDir, gitDir)
				if err != nil {
					return nil, err
				}
				list.Files = append(list.Files, files...)
			}
		}
	} else {
		files, err := walkFiltered(projectDir, m)
		if err != nil {
			return nil, err
		}
		list.Files = files
	}

	// Drop entries that vanished from disk (deleted but still in the git index).
	kept := list.Files[:0]
	for _, rel := range list.Files {
		info, err := os.Stat(filepath.Join(projectDir, filepath.FromSlash(rel)))
		if err != nil || info.IsDir() {
			continue
		}
		list.TotalBytes += info.Size()
		kept = append(kept, rel)
	}
	list.Files = kept

	sort.Strings(list.Files)
	sort.Strings(list.Excluded)

	return list, nil
}

// gitListFiles returns tracked + untracked-but-not-ignored files. -z keeps
// non-ASCII names (e.g. Persian) intact instead of git's quoted escapes.
func gitListFiles(dir string) ([]string, error) {
	cmd := exec.Command("git", "ls-files", "-z", "--cached", "--others", "--exclude-standard")
	cmd.Dir = dir

	output, err := cmd.Output()
	if err != nil {
		return nil, err
	}

	var files []string
	seen := map[string]bool{}
	for _, name := range bytes.Split(output, []byte{0}) {
		rel := strings.TrimSpace(string(name))
		if rel == "" || seen[rel] {
			continue
		}
		seen[rel] = true
		files = append(files, rel)
	}

	return files, nil
}

func walkAll(baseDir, dir string) ([]string, error) {
	var files []string
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(baseDir, p)
		if err != nil {
			return err
		}
		files = append(files, filepath.ToSlash(rel))
		return nil
	})
	return files, err
}

func walkFiltered(baseDir string, m *Matcher) ([]string, error) {
	var files []string

	err := filepath.WalkDir(baseDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		rel, err := filepath.Rel(baseDir, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)

		if d.IsDir() {
			if rel != "." && m.Ignored(rel, true) {
				return filepath.SkipDir
			}
			base := rel
			if base == "." {
				base = ""
			}
			return m.AddFile(filepath.Join(p, ".gitignore"), base, false)
		}

		if !m.Ignored(rel, false) {
			files = append(files, rel)
		}
		return nil
	})

	return files, err
}

// CreateZip writes files (from CollectFiles) into outputPath.
func CreateZip(projectDir, outputPath string, files []string, progress ProgressFunc) (err error) {
	outFile, err := os.Create(outputPath)
	if err != nil {
		return err
	}
	defer func() {
		if cerr := outFile.Close(); err == nil {
			err = cerr
		}
	}()

	w := zip.NewWriter(outFile)

	total := len(files)
	for i, rel := range files {
		if err := addFile(w, projectDir, rel); err != nil {
			_ = w.Close()
			return err
		}
		if progress != nil && total > 0 {
			progress((i + 1) * 100 / total)
		}
	}

	// Close writes the central directory; a failure here means a corrupt zip.
	if err := w.Close(); err != nil {
		return fmt.Errorf("failed to finish zip: %w", err)
	}

	if progress != nil {
		progress(100)
	}

	return nil
}

func addFile(w *zip.Writer, projectDir, rel string) error {
	fullPath := filepath.Join(projectDir, filepath.FromSlash(rel))

	info, err := os.Stat(fullPath)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}

	header, err := zip.FileInfoHeader(info)
	if err != nil {
		return err
	}
	header.Name = rel
	header.Method = zip.Deflate

	entry, err := w.CreateHeader(header)
	if err != nil {
		return err
	}

	f, err := os.Open(fullPath)
	if err != nil {
		return err
	}
	defer f.Close()

	_, err = io.Copy(entry, f)
	return err
}
