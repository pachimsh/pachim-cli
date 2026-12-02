package git

import (
	"os"
	"os/exec"
	"strings"
)

type Head struct {
	Branch string
	Commit string
}

func CurrentHead(dir string) (*Head, bool) {
	if !IsRepo(dir) {
		return nil, false
	}

	branchCmd := exec.Command("git", "rev-parse", "--abbrev-ref", "HEAD")
	branchCmd.Dir = dir
	branchOut, err := branchCmd.Output()
	if err != nil {
		return nil, false
	}

	commitCmd := exec.Command("git", "rev-parse", "HEAD")
	commitCmd.Dir = dir
	commitOut, err := commitCmd.Output()
	if err != nil {
		return nil, false
	}

	branch := strings.TrimSpace(string(branchOut))
	if branch == "HEAD" {
		// CI checkouts of a pushed commit are detached; the runner still knows the branch.
		branch = ciBranch()
	}

	return &Head{
		Branch: branch,
		Commit: strings.TrimSpace(string(commitOut)),
	}, true
}

// ciBranch returns the branch a CI runner says it is building, or "" (tags and
// pull-request merge refs are not branches we can map to a site).
func ciBranch() string {
	if os.Getenv("GITHUB_REF_TYPE") == "branch" {
		if b := os.Getenv("GITHUB_REF_NAME"); b != "" {
			return b
		}
	}
	for _, name := range []string{"CI_COMMIT_BRANCH", "BITBUCKET_BRANCH", "CIRCLE_BRANCH"} {
		if b := os.Getenv(name); b != "" {
			return b
		}
	}
	return ""
}

func IsRepo(dir string) bool {
	cmd := exec.Command("git", "rev-parse", "--is-inside-work-tree")
	cmd.Dir = dir
	return cmd.Run() == nil
}
