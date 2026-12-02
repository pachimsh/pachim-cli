package archive

import (
	"bufio"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// IgnoreFileName is the project-level ignore file (gitignore syntax) read by `pachim push`.
const IgnoreFileName = ".pachimignore"

// rule is one gitignore-style pattern, scoped to the directory of the file it came from.
type rule struct {
	base    string // slash path of the directory the rule applies under ("" = project root)
	negate  bool
	dirOnly bool
	re      *regexp.Regexp
	source  string
}

// Matcher evaluates gitignore-style rules. Later rules win, like git.
// Override rules (.pachimignore) are always evaluated after the regular ones,
// even when a nested .gitignore is loaded later during a directory walk.
type Matcher struct {
	rules     []rule
	overrides []rule
}

// Add parses one pattern line. base is the slash-separated directory it is relative to.
func (m *Matcher) Add(base, line, source string) {
	if r, ok := parseRule(base, line, source); ok {
		m.rules = append(m.rules, r)
	}
}

// AddOverride parses a pattern that takes precedence over every Add rule.
func (m *Matcher) AddOverride(base, line, source string) {
	if r, ok := parseRule(base, line, source); ok {
		m.overrides = append(m.overrides, r)
	}
}

func parseRule(base, line, source string) (rule, bool) {
	line = strings.TrimRight(line, "\r")
	r := rule{base: strings.Trim(base, "/"), source: source}

	switch {
	case strings.HasPrefix(line, `\#`), strings.HasPrefix(line, `\!`):
		line = line[1:]
	case line == "", strings.HasPrefix(line, "#"):
		return r, false
	case strings.HasPrefix(line, "!"):
		r.negate = true
		line = line[1:]
	}

	// Trailing spaces are ignored unless escaped.
	for strings.HasSuffix(line, " ") && !strings.HasSuffix(line, `\ `) {
		line = line[:len(line)-1]
	}

	if strings.HasSuffix(line, "/") {
		r.dirOnly = true
		line = strings.TrimRight(line, "/")
	}
	if line == "" {
		return r, false
	}

	// A slash anywhere except the end anchors the pattern to base.
	anchored := strings.Contains(line, "/")
	line = strings.TrimPrefix(line, "/")

	expr := globToRegexp(line)
	if anchored {
		expr = "^" + expr + "$"
	} else {
		expr = "^(?:.*/)?" + expr + "$"
	}

	re, err := regexp.Compile(expr)
	if err != nil {
		return r, false
	}
	r.re = re

	return r, true
}

// AddFile loads rules from an ignore file located in directory base (slash path, "" = root).
// A missing file is not an error.
func (m *Matcher) AddFile(fsPath, base string, override bool) error {
	f, err := os.Open(fsPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		if override {
			m.AddOverride(base, scanner.Text(), fsPath)
		} else {
			m.Add(base, scanner.Text(), fsPath)
		}
	}

	return scanner.Err()
}

// Ignored reports whether rel (slash path relative to the project root) is excluded.
// A path inside an excluded directory is excluded too, as in git.
func (m *Matcher) Ignored(rel string, isDir bool) bool {
	rel = strings.Trim(filepath.ToSlash(rel), "/")
	if rel == "" {
		return false
	}

	parts := strings.Split(rel, "/")
	for i := 1; i < len(parts); i++ {
		if m.matchOne(strings.Join(parts[:i], "/"), true) {
			return true
		}
	}

	return m.matchOne(rel, isDir)
}

func (m *Matcher) matchOne(rel string, isDir bool) bool {
	ignored := false

	all := make([]rule, 0, len(m.rules)+len(m.overrides))
	all = append(all, m.rules...)
	all = append(all, m.overrides...)

	for _, r := range all {
		if r.dirOnly && !isDir {
			continue
		}

		target := rel
		if r.base != "" {
			if !strings.HasPrefix(rel, r.base+"/") {
				continue
			}
			target = strings.TrimPrefix(rel, r.base+"/")
		}

		if r.re.MatchString(target) {
			ignored = !r.negate
		}
	}

	return ignored
}

// globToRegexp converts a gitignore glob (without anchoring/negation) to a regexp body.
func globToRegexp(glob string) string {
	var b strings.Builder

	for i := 0; i < len(glob); i++ {
		c := glob[i]
		switch c {
		case '*':
			if i+1 < len(glob) && glob[i+1] == '*' {
				// "**/" matches zero or more directories; a trailing "/**" everything inside.
				switch {
				case i+2 < len(glob) && glob[i+2] == '/':
					b.WriteString("(?:.*/)?")
					i += 2
				case i+2 == len(glob):
					b.WriteString(".*")
					i++
				default:
					b.WriteString(".*")
					i++
				}
				continue
			}
			b.WriteString("[^/]*")
		case '?':
			b.WriteString("[^/]")
		case '[':
			end := strings.IndexByte(glob[i+1:], ']')
			if end < 0 {
				b.WriteString(`\[`)
				continue
			}
			class := glob[i+1 : i+1+end]
			if strings.HasPrefix(class, "!") {
				class = "^" + class[1:]
			}
			b.WriteString("[" + class + "]")
			i += end + 1
		case '\\':
			if i+1 < len(glob) {
				i++
				b.WriteString(regexp.QuoteMeta(string(glob[i])))
			}
		default:
			b.WriteString(regexp.QuoteMeta(string(c)))
		}
	}

	return b.String()
}

// defaultRules are applied before .gitignore/.pachimignore, so a project can
// re-include something with a "!" rule in .pachimignore.
func defaultRules(includeGitDir, gitProject bool) []string {
	rules := []string{
		// Local secrets never leave the machine. The server keeps its own .env.
		".env",
		".env.*",
		"!.env.example",
		"!.env.*.example",
	}

	if !includeGitDir {
		rules = append(rules, ".git/")
	}

	if !gitProject {
		// Without git there is no .gitignore discipline to rely on.
		rules = append(rules, "node_modules/", ".DS_Store", "Thumbs.db")
	}

	return rules
}
