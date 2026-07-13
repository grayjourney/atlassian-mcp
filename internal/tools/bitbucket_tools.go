package tools

import (
	"context"
	"fmt"

	"github.com/grayjourney/atlassian-mcp/internal/atlassian"
	"github.com/grayjourney/atlassian-mcp/internal/config"
	"github.com/modelcontextprotocol/go-sdk/mcp"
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

type bitbucketGetPRInput struct {
	Workspace     string `json:"workspace,omitempty" jsonschema:"Bitbucket workspace; defaults to configured workspace"`
	RepoSlug      string `json:"repo_slug" jsonschema:"repository slug, e.g. platform-svc-card-tokenization"`
	PullRequestID int    `json:"pull_request_id" jsonschema:"the PR number, e.g. 1251"`
}

func (s *Server) bitbucketGetPullRequest(ctx context.Context, _ *mcp.CallToolRequest, in bitbucketGetPRInput) (*mcp.CallToolResult, any, error) {
	bb, cfg, err := s.bitbucket()
	if err != nil {
		return nil, nil, err
	}
	ref, err := repoRef(cfg, in.Workspace, in.RepoSlug)
	if err != nil {
		return nil, nil, err
	}
	pr, err := bb.GetPullRequest(ctx, ref, in.PullRequestID)
	if err != nil {
		return nil, nil, err
	}
	return textResult(pr)
}

func (s *Server) bitbucketGetPRDiff(ctx context.Context, _ *mcp.CallToolRequest, in bitbucketGetPRInput) (*mcp.CallToolResult, any, error) {
	bb, cfg, err := s.bitbucket()
	if err != nil {
		return nil, nil, err
	}
	ref, err := repoRef(cfg, in.Workspace, in.RepoSlug)
	if err != nil {
		return nil, nil, err
	}
	diff, err := bb.GetPRDiff(ctx, ref, in.PullRequestID)
	if err != nil {
		return nil, nil, err
	}
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: diff}}}, nil, nil
}

func (s *Server) bitbucketListPRFiles(ctx context.Context, _ *mcp.CallToolRequest, in bitbucketGetPRInput) (*mcp.CallToolResult, any, error) {
	bb, cfg, err := s.bitbucket()
	if err != nil {
		return nil, nil, err
	}
	ref, err := repoRef(cfg, in.Workspace, in.RepoSlug)
	if err != nil {
		return nil, nil, err
	}
	files, err := bb.ListPRFiles(ctx, ref, in.PullRequestID)
	if err != nil {
		return nil, nil, err
	}
	return textResult(files)
}

func (s *Server) bitbucketListPRComments(ctx context.Context, _ *mcp.CallToolRequest, in bitbucketGetPRInput) (*mcp.CallToolResult, any, error) {
	bb, cfg, err := s.bitbucket()
	if err != nil {
		return nil, nil, err
	}
	ref, err := repoRef(cfg, in.Workspace, in.RepoSlug)
	if err != nil {
		return nil, nil, err
	}
	comments, err := bb.ListPRComments(ctx, ref, in.PullRequestID)
	if err != nil {
		return nil, nil, err
	}
	return textResult(comments)
}

type bitbucketListPRsInput struct {
	Workspace         string `json:"workspace,omitempty" jsonschema:"workspace; defaults to configured"`
	RepoSlug          string `json:"repo_slug" jsonschema:"repository slug"`
	State             string `json:"state,omitempty" jsonschema:"OPEN | MERGED | DECLINED | SUPERSEDED"`
	SourceBranch      string `json:"source_branch,omitempty" jsonschema:"filter by source branch"`
	DestinationBranch string `json:"destination_branch,omitempty" jsonschema:"filter by target branch"`
	Author            string `json:"author,omitempty" jsonschema:"filter by author username"`
	Limit             int    `json:"limit,omitempty" jsonschema:"max PRs to return"`
}

func (s *Server) bitbucketListPullRequests(ctx context.Context, _ *mcp.CallToolRequest, in bitbucketListPRsInput) (*mcp.CallToolResult, any, error) {
	bb, cfg, err := s.bitbucket()
	if err != nil {
		return nil, nil, err
	}
	ref, err := repoRef(cfg, in.Workspace, in.RepoSlug)
	if err != nil {
		return nil, nil, err
	}
	prs, err := bb.ListPullRequests(ctx, ref, atlassian.PRListOptions{
		State:             in.State,
		SourceBranch:      in.SourceBranch,
		DestinationBranch: in.DestinationBranch,
		Author:            in.Author,
		Limit:             in.Limit,
	})
	if err != nil {
		return nil, nil, err
	}
	return textResult(prs)
}

type bitbucketListBranchesInput struct {
	Workspace string `json:"workspace,omitempty" jsonschema:"Bitbucket workspace; defaults to configured workspace"`
	RepoSlug  string `json:"repo_slug" jsonschema:"repository slug"`
	Filter    string `json:"filter,omitempty" jsonschema:"filter branches by name pattern"`
	Limit     int    `json:"limit,omitempty" jsonschema:"max branches to return"`
}

func (s *Server) bitbucketListBranches(ctx context.Context, _ *mcp.CallToolRequest, in bitbucketListBranchesInput) (*mcp.CallToolResult, any, error) {
	bb, cfg, err := s.bitbucket()
	if err != nil {
		return nil, nil, err
	}
	ref, err := repoRef(cfg, in.Workspace, in.RepoSlug)
	if err != nil {
		return nil, nil, err
	}
	branches, err := bb.ListBranches(ctx, ref, in.Filter, in.Limit)
	if err != nil {
		return nil, nil, err
	}
	return textResult(branches)
}

type bitbucketGetCommitInput struct {
	Workspace string `json:"workspace,omitempty" jsonschema:"Bitbucket workspace; defaults to configured workspace"`
	RepoSlug  string `json:"repo_slug" jsonschema:"repository slug"`
	Sha       string `json:"sha" jsonschema:"commit SHA hash"`
}

func (s *Server) bitbucketGetCommit(ctx context.Context, _ *mcp.CallToolRequest, in bitbucketGetCommitInput) (*mcp.CallToolResult, any, error) {
	bb, cfg, err := s.bitbucket()
	if err != nil {
		return nil, nil, err
	}
	ref, err := repoRef(cfg, in.Workspace, in.RepoSlug)
	if err != nil {
		return nil, nil, err
	}
	commit, err := bb.GetCommit(ctx, ref, in.Sha)
	if err != nil {
		return nil, nil, err
	}
	return textResult(commit)
}

type bitbucketGetFileInput struct {
	Workspace string `json:"workspace,omitempty" jsonschema:"Bitbucket workspace; defaults to configured workspace"`
	RepoSlug  string `json:"repo_slug" jsonschema:"repository slug"`
	Path      string `json:"path" jsonschema:"file path, e.g. cmd/main.go"`
	Ref       string `json:"ref,omitempty" jsonschema:"branch or commit ref; defaults to HEAD"`
}

func (s *Server) bitbucketGetFile(ctx context.Context, _ *mcp.CallToolRequest, in bitbucketGetFileInput) (*mcp.CallToolResult, any, error) {
	bb, cfg, err := s.bitbucket()
	if err != nil {
		return nil, nil, err
	}
	ref, err := repoRef(cfg, in.Workspace, in.RepoSlug)
	if err != nil {
		return nil, nil, err
	}
	content, err := bb.GetFile(ctx, ref, in.Path, in.Ref)
	if err != nil {
		return nil, nil, err
	}
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: content}}}, nil, nil
}

type bitbucketAddCommentInput struct {
	Workspace     string `json:"workspace,omitempty" jsonschema:"workspace; defaults to configured"`
	RepoSlug      string `json:"repo_slug" jsonschema:"repository slug"`
	PullRequestID int    `json:"pull_request_id" jsonschema:"the PR number"`
	Body          string `json:"body" jsonschema:"comment text (Markdown)"`
	Path          string `json:"path,omitempty" jsonschema:"file path for an inline comment"`
	Line          int    `json:"line,omitempty" jsonschema:"line number (in the new file) for an inline comment"`
}

func (s *Server) bitbucketAddPRComment(ctx context.Context, _ *mcp.CallToolRequest, in bitbucketAddCommentInput) (*mcp.CallToolResult, any, error) {
	bb, cfg, err := s.bitbucket()
	if err != nil {
		return nil, nil, err
	}
	ref, err := repoRef(cfg, in.Workspace, in.RepoSlug)
	if err != nil {
		return nil, nil, err
	}
	newComment := atlassian.NewComment{Body: in.Body}
	if in.Path != "" && in.Line > 0 {
		newComment.Inline = &atlassian.InlineAnchor{Path: in.Path, Line: in.Line}
	}
	comment, err := bb.AddPRComment(ctx, ref, in.PullRequestID, newComment)
	if err != nil {
		return nil, nil, err
	}
	return textResult(comment)
}

func (s *Server) bitbucketApprovePR(ctx context.Context, _ *mcp.CallToolRequest, in bitbucketGetPRInput) (*mcp.CallToolResult, any, error) {
	bb, cfg, err := s.bitbucket()
	if err != nil {
		return nil, nil, err
	}
	ref, err := repoRef(cfg, in.Workspace, in.RepoSlug)
	if err != nil {
		return nil, nil, err
	}
	if err := bb.ApprovePR(ctx, ref, in.PullRequestID); err != nil {
		return nil, nil, err
	}
	return textResult(map[string]any{"status": "approved", "pull_request_id": in.PullRequestID})
}

func (s *Server) bitbucketUnapprovePR(ctx context.Context, _ *mcp.CallToolRequest, in bitbucketGetPRInput) (*mcp.CallToolResult, any, error) {
	bb, cfg, err := s.bitbucket()
	if err != nil {
		return nil, nil, err
	}
	ref, err := repoRef(cfg, in.Workspace, in.RepoSlug)
	if err != nil {
		return nil, nil, err
	}
	if err := bb.UnapprovePR(ctx, ref, in.PullRequestID); err != nil {
		return nil, nil, err
	}
	return textResult(map[string]any{"status": "unapproved", "pull_request_id": in.PullRequestID})
}

func (s *Server) bitbucketDeclinePR(ctx context.Context, _ *mcp.CallToolRequest, in bitbucketGetPRInput) (*mcp.CallToolResult, any, error) {
	bb, cfg, err := s.bitbucket()
	if err != nil {
		return nil, nil, err
	}
	ref, err := repoRef(cfg, in.Workspace, in.RepoSlug)
	if err != nil {
		return nil, nil, err
	}
	if err := bb.DeclinePR(ctx, ref, in.PullRequestID); err != nil {
		return nil, nil, err
	}
	return textResult(map[string]any{"status": "declined", "pull_request_id": in.PullRequestID})
}

type bitbucketMergeInput struct {
	Workspace         string `json:"workspace,omitempty" jsonschema:"workspace; defaults to configured"`
	RepoSlug          string `json:"repo_slug" jsonschema:"repository slug"`
	PullRequestID     int    `json:"pull_request_id" jsonschema:"the PR number"`
	Strategy          string `json:"strategy,omitempty" jsonschema:"merge_commit | squash | fast_forward"`
	Message           string `json:"message,omitempty" jsonschema:"custom merge commit message"`
	CloseSourceBranch bool   `json:"close_source_branch,omitempty" jsonschema:"delete the source branch after merge"`
}

func (s *Server) bitbucketMergePR(ctx context.Context, _ *mcp.CallToolRequest, in bitbucketMergeInput) (*mcp.CallToolResult, any, error) {
	bb, cfg, err := s.bitbucket()
	if err != nil {
		return nil, nil, err
	}
	ref, err := repoRef(cfg, in.Workspace, in.RepoSlug)
	if err != nil {
		return nil, nil, err
	}
	pr, err := bb.MergePR(ctx, ref, in.PullRequestID, atlassian.MergeOptions{
		Strategy:          in.Strategy,
		Message:           in.Message,
		CloseSourceBranch: in.CloseSourceBranch,
	})
	if err != nil {
		return nil, nil, err
	}
	return textResult(pr)
}

type bitbucketCreatePRInput struct {
	Workspace         string   `json:"workspace,omitempty" jsonschema:"workspace; defaults to configured"`
	RepoSlug          string   `json:"repo_slug" jsonschema:"repository slug"`
	Title             string   `json:"title" jsonschema:"PR title"`
	SourceBranch      string   `json:"source_branch" jsonschema:"source branch name"`
	DestinationBranch string   `json:"destination_branch" jsonschema:"target branch name"`
	Description       string   `json:"description,omitempty" jsonschema:"PR description (Markdown)"`
	Reviewers         []string `json:"reviewers,omitempty" jsonschema:"reviewer usernames"`
	CloseSourceBranch bool     `json:"close_source_branch,omitempty" jsonschema:"delete source branch on merge"`
}

func (s *Server) bitbucketCreatePullRequest(ctx context.Context, _ *mcp.CallToolRequest, in bitbucketCreatePRInput) (*mcp.CallToolResult, any, error) {
	bb, cfg, err := s.bitbucket()
	if err != nil {
		return nil, nil, err
	}
	ref, err := repoRef(cfg, in.Workspace, in.RepoSlug)
	if err != nil {
		return nil, nil, err
	}
	pr, err := bb.CreatePR(ctx, ref, atlassian.NewPullRequest{
		Title:             in.Title,
		Source:            in.SourceBranch,
		Destination:       in.DestinationBranch,
		Description:       in.Description,
		Reviewers:         in.Reviewers,
		CloseSourceBranch: in.CloseSourceBranch,
	})
	if err != nil {
		return nil, nil, err
	}
	return textResult(pr)
}

type bitbucketCreateBranchInput struct {
	Workspace string `json:"workspace,omitempty" jsonschema:"Bitbucket workspace; defaults to configured workspace"`
	RepoSlug  string `json:"repo_slug" jsonschema:"repository slug"`
	Name      string `json:"name" jsonschema:"new branch name"`
	FromRef   string `json:"from_ref" jsonschema:"source commit hash or branch name"`
}

func (s *Server) bitbucketCreateBranch(ctx context.Context, _ *mcp.CallToolRequest, in bitbucketCreateBranchInput) (*mcp.CallToolResult, any, error) {
	bb, cfg, err := s.bitbucket()
	if err != nil {
		return nil, nil, err
	}
	ref, err := repoRef(cfg, in.Workspace, in.RepoSlug)
	if err != nil {
		return nil, nil, err
	}
	branch, err := bb.CreateBranch(ctx, ref, in.Name, in.FromRef)
	if err != nil {
		return nil, nil, err
	}
	return textResult(branch)
}
