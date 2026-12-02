package git

import "testing"

func TestCIBranchOnlyTrustsBranchRefs(t *testing.T) {
	for _, name := range []string{"GITHUB_REF_TYPE", "GITHUB_REF_NAME", "CI_COMMIT_BRANCH", "BITBUCKET_BRANCH", "CIRCLE_BRANCH"} {
		t.Setenv(name, "")
	}

	t.Setenv("GITHUB_REF_TYPE", "tag")
	t.Setenv("GITHUB_REF_NAME", "v1.2.3")
	if got := ciBranch(); got != "" {
		t.Fatalf("a tag is not a branch, got %q", got)
	}

	t.Setenv("GITHUB_REF_TYPE", "branch")
	t.Setenv("GITHUB_REF_NAME", "main")
	if got := ciBranch(); got != "main" {
		t.Fatalf("got %q", got)
	}

	t.Setenv("GITHUB_REF_TYPE", "")
	t.Setenv("CI_COMMIT_BRANCH", "production")
	if got := ciBranch(); got != "production" {
		t.Fatalf("got %q", got)
	}
}
