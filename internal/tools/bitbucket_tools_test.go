package tools

import (
	"testing"

	"github.com/grayjourney/atlassian-mcp/internal/config"
)

func TestRepoRefDefaultsWorkspace(t *testing.T) {
	cfg := &config.Config{BitbucketWorkspace: "matchmove"}
	ref, err := repoRef(cfg, "", "platform-svc")
	if err != nil {
		t.Fatalf("repoRef: %v", err)
	}
	if ref.Namespace != "matchmove" || ref.RepoSlug != "platform-svc" {
		t.Errorf("ref = %+v", ref)
	}
}

func TestRepoRefExplicitWorkspaceWins(t *testing.T) {
	cfg := &config.Config{BitbucketWorkspace: "matchmove"}
	ref, _ := repoRef(cfg, "other", "repo")
	if ref.Namespace != "other" {
		t.Errorf("namespace = %q, want other", ref.Namespace)
	}
}

func TestRepoRefRequiresSlugAndNamespace(t *testing.T) {
	if _, err := repoRef(&config.Config{}, "", "repo"); err == nil {
		t.Error("expected error when no workspace")
	}
	if _, err := repoRef(&config.Config{BitbucketWorkspace: "ws"}, "", ""); err == nil {
		t.Error("expected error when no repo slug")
	}
}
