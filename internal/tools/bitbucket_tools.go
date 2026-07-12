package tools

import (
	"fmt"

	"github.com/grayjourney/atlassian-mcp/internal/atlassian"
	"github.com/grayjourney/atlassian-mcp/internal/config"
)

// repoRef resolves the workspace/namespace (defaulting from config) and repo slug.
func repoRef(cfg *config.Config, workspace, repoSlug string) (atlassian.RepoRef, error) {
	ns := workspace
	if ns == "" {
		ns = cfg.BitbucketWorkspace
	}
	if ns == "" {
		return atlassian.RepoRef{}, fmt.Errorf("workspace is required (set BITBUCKET_WORKSPACE or pass workspace)")
	}
	if repoSlug == "" {
		return atlassian.RepoRef{}, fmt.Errorf("repo_slug is required")
	}
	return atlassian.RepoRef{Namespace: ns, RepoSlug: repoSlug}, nil
}
