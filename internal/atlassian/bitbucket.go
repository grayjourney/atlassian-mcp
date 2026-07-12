package atlassian

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/grayjourney/atlassian-mcp/internal/config"
)

const defaultCloudBaseURL = "https://api.bitbucket.org/2.0"

// RepoRef identifies a repository. Namespace is the workspace (Cloud) or the
// project key (Data Center).
type RepoRef struct {
	Namespace string
	RepoSlug  string
}

type PullRequest struct {
	ID           int        `json:"id"`
	Title        string     `json:"title"`
	Description  string     `json:"description,omitempty"`
	State        string     `json:"state"`
	Source       string     `json:"source"`
	Destination  string     `json:"destination"`
	Author       string     `json:"author"`
	Reviewers    []Reviewer `json:"reviewers,omitempty"`
	CommentCount int        `json:"comment_count,omitempty"`
	URL          string     `json:"url,omitempty"`
	CreatedOn    string     `json:"created_on,omitempty"`
	UpdatedOn    string     `json:"updated_on,omitempty"`
}

type Reviewer struct {
	Name     string `json:"name"`
	Approved bool   `json:"approved"`
	Status   string `json:"status"` // approved | changes_requested | none
}

type InlineAnchor struct {
	Path string `json:"path"`
	Line int    `json:"line"`
	Side string `json:"side,omitempty"` // from | to
}

type PRComment struct {
	ID        int           `json:"id"`
	Author    string        `json:"author"`
	Body      string        `json:"body"`
	CreatedOn string        `json:"created_on,omitempty"`
	Inline    *InlineAnchor `json:"inline,omitempty"`
}

type Branch struct {
	Name   string `json:"name"`
	Target string `json:"target"` // head commit sha
}

type Commit struct {
	SHA     string `json:"sha"`
	Author  string `json:"author"`
	Message string `json:"message"`
	Date    string `json:"date,omitempty"`
}

type FileChange struct {
	Path         string `json:"path"`
	Status       string `json:"status"` // added | modified | removed | renamed
	LinesAdded   int    `json:"lines_added"`
	LinesRemoved int    `json:"lines_removed"`
}

type NewComment struct {
	Body   string
	Inline *InlineAnchor // nil => general comment
}

type NewPullRequest struct {
	Title             string
	Description       string
	Source            string
	Destination       string
	Reviewers         []string
	CloseSourceBranch bool
}

type PRListOptions struct {
	State             string
	SourceBranch      string
	DestinationBranch string
	Author            string
	Limit             int
}

type MergeOptions struct {
	Strategy          string // merge_commit | squash | fast_forward
	Message           string
	CloseSourceBranch bool
}

// BitbucketProvider is the deployment-agnostic surface the tool layer depends on.
type BitbucketProvider interface {
	GetPullRequest(ctx context.Context, repo RepoRef, id int) (*PullRequest, error)
	ListPullRequests(ctx context.Context, repo RepoRef, opts PRListOptions) ([]PullRequest, error)
	GetPRDiff(ctx context.Context, repo RepoRef, id int) (string, error)
	ListPRFiles(ctx context.Context, repo RepoRef, id int) ([]FileChange, error)
	ListPRComments(ctx context.Context, repo RepoRef, id int) ([]PRComment, error)
	ListBranches(ctx context.Context, repo RepoRef, filter string, limit int) ([]Branch, error)
	GetCommit(ctx context.Context, repo RepoRef, sha string) (*Commit, error)
	GetFile(ctx context.Context, repo RepoRef, path, ref string) (string, error)

	AddPRComment(ctx context.Context, repo RepoRef, id int, c NewComment) (*PRComment, error)
	ApprovePR(ctx context.Context, repo RepoRef, id int) error
	UnapprovePR(ctx context.Context, repo RepoRef, id int) error
	DeclinePR(ctx context.Context, repo RepoRef, id int) error
	MergePR(ctx context.Context, repo RepoRef, id int, opts MergeOptions) (*PullRequest, error)

	CreatePR(ctx context.Context, repo RepoRef, in NewPullRequest) (*PullRequest, error)
	CreateBranch(ctx context.Context, repo RepoRef, name, fromRef string) (*Branch, error)
}

// NewBitbucketProvider builds the provider matching cfg.BitbucketType.
func NewBitbucketProvider(cfg *config.Config, hc *http.Client) (BitbucketProvider, error) {
	rc, err := bitbucketRESTClient(cfg, hc)
	if err != nil {
		return nil, err
	}
	switch cfg.BitbucketType {
	case "", "cloud":
		return &cloudProvider{rc: rc}, nil
	case "datacenter":
		return &dcProvider{rc: rc}, nil // implemented in Phase 4
	default:
		return nil, fmt.Errorf("unknown bitbucket_type %q", cfg.BitbucketType)
	}
}

func bitbucketRESTClient(cfg *config.Config, hc *http.Client) (*restClient, error) {
	base := cfg.BitbucketURL
	if cfg.BitbucketType == "" || cfg.BitbucketType == "cloud" {
		if base == "" {
			base = defaultCloudBaseURL
		}
	} else if base == "" {
		return nil, fmt.Errorf("bitbucket_url is required for datacenter")
	}
	switch cfg.BitbucketAuthMode() {
	case "basic":
		return newRESTClient(base, cfg.BitbucketUsername, cfg.BitbucketAppPassword, hc), nil
	case "bearer":
		return newBearerRESTClient(base, cfg.BitbucketToken, hc), nil
	default:
		return nil, fmt.Errorf("bitbucket is not configured")
	}
}

// pagedResponse is the shape of a Cloud paginated collection.
type pagedResponse struct {
	Values json.RawMessage `json:"values"`
	Next   string          `json:"next"`
}

// followPaged GETs path and follows Cloud "next" links, appending each page's
// raw values into out (a pointer to a slice). It stops at limit items (0 = all).
func followPaged(ctx context.Context, rc *restClient, path string, query url.Values, limit int, appendPage func(json.RawMessage) (int, error)) error {
	next := ""
	total := 0
	for {
		var page pagedResponse
		if next == "" {
			if err := rc.do(ctx, http.MethodGet, path, query, nil, &page); err != nil {
				return err
			}
		} else if strings.HasPrefix(next, rc.baseURL) {
			// next is baseURL + path; strip the prefix and reuse do's path-based request.
			raw, _, err := rc.getRaw(ctx, http.MethodGet, next[len(rc.baseURL):], nil)
			if err != nil {
				return err
			}
			if err := json.Unmarshal(raw, &page); err != nil {
				return err
			}
		} else {
			// next doesn't share our baseURL (proxy/redirect) — fetch it as an
			// absolute URL rather than risk an out-of-range slice.
			raw, _, err := rc.getBytes(ctx, next)
			if err != nil {
				return err
			}
			if err := json.Unmarshal(raw, &page); err != nil {
				return err
			}
		}
		n, err := appendPage(page.Values)
		if err != nil {
			return err
		}
		total += n
		if page.Next == "" || (limit > 0 && total >= limit) {
			return nil
		}
		if page.Next == next {
			// Server returned the same "next" link again — the cursor isn't
			// advancing, so stop rather than loop forever.
			return nil
		}
		next = page.Next
	}
}

// cloudProvider implements BitbucketProvider against Bitbucket Cloud REST 2.0.
type cloudProvider struct{ rc *restClient }

// dcProvider is the Data Center implementation (Phase 4).
type dcProvider struct{ rc *restClient }

var _ BitbucketProvider = (*cloudProvider)(nil)
var _ BitbucketProvider = (*dcProvider)(nil)

// --- cloudProvider stubs (replaced incrementally in later tasks) ---

type cloudPR struct {
	ID          int    `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description"`
	State       string `json:"state"`
	Source      struct {
		Branch struct{ Name string } `json:"branch"`
	} `json:"source"`
	Destination struct {
		Branch struct{ Name string } `json:"branch"`
	} `json:"destination"`
	Author struct {
		DisplayName string `json:"display_name"`
	} `json:"author"`
	CommentCount int `json:"comment_count"`
	Participants []struct {
		Role     string `json:"role"`
		Approved bool   `json:"approved"`
		State    string `json:"state"`
		User     struct {
			DisplayName string `json:"display_name"`
		} `json:"user"`
	} `json:"participants"`
	Links struct {
		HTML struct{ Href string } `json:"html"`
	} `json:"links"`
	CreatedOn string `json:"created_on"`
	UpdatedOn string `json:"updated_on"`
}

func (c cloudPR) toPullRequest() *PullRequest {
	pr := &PullRequest{
		ID: c.ID, Title: c.Title, Description: c.Description, State: c.State,
		Source: c.Source.Branch.Name, Destination: c.Destination.Branch.Name,
		Author: c.Author.DisplayName, CommentCount: c.CommentCount,
		URL: c.Links.HTML.Href, CreatedOn: c.CreatedOn, UpdatedOn: c.UpdatedOn,
	}
	for _, part := range c.Participants {
		if part.Role != "REVIEWER" {
			continue
		}
		status := "none"
		if part.State != "" {
			status = part.State
		}
		pr.Reviewers = append(pr.Reviewers, Reviewer{Name: part.User.DisplayName, Approved: part.Approved, Status: status})
	}
	return pr
}

func (p *cloudProvider) prPath(repo RepoRef, id int) string {
	return fmt.Sprintf("/repositories/%s/%s/pullrequests/%d", repo.Namespace, repo.RepoSlug, id)
}

func (p *cloudProvider) GetPullRequest(ctx context.Context, repo RepoRef, id int) (*PullRequest, error) {
	var raw cloudPR
	if err := p.rc.do(ctx, http.MethodGet, p.prPath(repo, id), nil, nil, &raw); err != nil {
		return nil, err
	}
	return raw.toPullRequest(), nil
}

func (p *cloudProvider) ListPullRequests(ctx context.Context, repo RepoRef, opts PRListOptions) ([]PullRequest, error) {
	q := url.Values{}
	if opts.State != "" {
		q.Set("state", strings.ToUpper(opts.State))
	}
	var terms []string
	if opts.SourceBranch != "" {
		terms = append(terms, fmt.Sprintf(`source.branch.name="%s"`, opts.SourceBranch))
	}
	if opts.DestinationBranch != "" {
		terms = append(terms, fmt.Sprintf(`destination.branch.name="%s"`, opts.DestinationBranch))
	}
	if opts.Author != "" {
		terms = append(terms, fmt.Sprintf(`author.username="%s"`, opts.Author))
	}
	if len(terms) > 0 {
		q.Set("q", strings.Join(terms, " AND "))
	}
	if opts.Limit > 0 {
		q.Set("pagelen", fmt.Sprintf("%d", opts.Limit))
	}
	var out []PullRequest
	err := followPaged(ctx, p.rc, fmt.Sprintf("/repositories/%s/%s/pullrequests", repo.Namespace, repo.RepoSlug), q, opts.Limit, func(raw json.RawMessage) (int, error) {
		var page []cloudPR
		if err := json.Unmarshal(raw, &page); err != nil {
			return 0, err
		}
		for _, pr := range page {
			out = append(out, *pr.toPullRequest())
		}
		return len(page), nil
	})
	return out, err
}

func (p *cloudProvider) GetPRDiff(ctx context.Context, repo RepoRef, id int) (string, error) {
	body, _, err := p.rc.getRaw(ctx, http.MethodGet, p.prPath(repo, id)+"/diff", nil)
	if err != nil {
		return "", err
	}
	return string(body), nil
}

func (p *cloudProvider) ListPRFiles(ctx context.Context, repo RepoRef, id int) ([]FileChange, error) {
	var out []FileChange
	err := followPaged(ctx, p.rc, p.prPath(repo, id)+"/diffstat", nil, 0, func(raw json.RawMessage) (int, error) {
		var page []struct {
			Status       string                 `json:"status"`
			LinesAdded   int                    `json:"lines_added"`
			LinesRemoved int                    `json:"lines_removed"`
			New          *struct{ Path string } `json:"new"`
			Old          *struct{ Path string } `json:"old"`
		}
		if err := json.Unmarshal(raw, &page); err != nil {
			return 0, err
		}
		for _, f := range page {
			path := ""
			if f.New != nil {
				path = f.New.Path
			} else if f.Old != nil {
				path = f.Old.Path
			}
			out = append(out, FileChange{Path: path, Status: f.Status, LinesAdded: f.LinesAdded, LinesRemoved: f.LinesRemoved})
		}
		return len(page), nil
	})
	return out, err
}

func (p *cloudProvider) ListPRComments(ctx context.Context, repo RepoRef, id int) ([]PRComment, error) {
	var out []PRComment
	err := followPaged(ctx, p.rc, p.prPath(repo, id)+"/comments", nil, 0, func(raw json.RawMessage) (int, error) {
		var page []struct {
			ID   int `json:"id"`
			User struct {
				DisplayName string `json:"display_name"`
			} `json:"user"`
			Content struct{ Raw string } `json:"content"`
			Created string               `json:"created_on"`
			Inline  *struct {
				Path string `json:"path"`
				To   *int   `json:"to"`
				From *int   `json:"from"`
			} `json:"inline"`
		}
		if err := json.Unmarshal(raw, &page); err != nil {
			return 0, err
		}
		for _, c := range page {
			cm := PRComment{ID: c.ID, Author: c.User.DisplayName, Body: c.Content.Raw, CreatedOn: c.Created}
			if c.Inline != nil {
				anchor := &InlineAnchor{Path: c.Inline.Path}
				if c.Inline.To != nil {
					anchor.Line, anchor.Side = *c.Inline.To, "to"
				} else if c.Inline.From != nil {
					anchor.Line, anchor.Side = *c.Inline.From, "from"
				}
				cm.Inline = anchor
			}
			out = append(out, cm)
		}
		return len(page), nil
	})
	return out, err
}

func (p *cloudProvider) ListBranches(ctx context.Context, repo RepoRef, filter string, limit int) ([]Branch, error) {
	q := url.Values{}
	if filter != "" {
		q.Set("q", fmt.Sprintf(`name ~ "%s"`, filter))
	}
	if limit > 0 {
		q.Set("pagelen", fmt.Sprintf("%d", limit))
	}
	var out []Branch
	err := followPaged(ctx, p.rc, fmt.Sprintf("/repositories/%s/%s/refs/branches", repo.Namespace, repo.RepoSlug), q, limit, func(raw json.RawMessage) (int, error) {
		var page []struct {
			Name   string                `json:"name"`
			Target struct{ Hash string } `json:"target"`
		}
		if err := json.Unmarshal(raw, &page); err != nil {
			return 0, err
		}
		for _, b := range page {
			out = append(out, Branch{Name: b.Name, Target: b.Target.Hash})
		}
		return len(page), nil
	})
	return out, err
}

func (p *cloudProvider) GetCommit(ctx context.Context, repo RepoRef, sha string) (*Commit, error) {
	var raw struct {
		Hash    string `json:"hash"`
		Message string `json:"message"`
		Date    string `json:"date"`
		Author  struct {
			Raw  string `json:"raw"`
			User struct {
				DisplayName string `json:"display_name"`
			} `json:"user"`
		} `json:"author"`
	}
	if err := p.rc.do(ctx, http.MethodGet, fmt.Sprintf("/repositories/%s/%s/commit/%s", repo.Namespace, repo.RepoSlug, sha), nil, nil, &raw); err != nil {
		return nil, err
	}
	author := raw.Author.Raw
	if author == "" {
		author = raw.Author.User.DisplayName
	}
	return &Commit{SHA: raw.Hash, Author: author, Message: raw.Message, Date: raw.Date}, nil
}

func (p *cloudProvider) GetFile(ctx context.Context, repo RepoRef, path, ref string) (string, error) {
	if ref == "" {
		ref = "HEAD"
	}
	body, _, err := p.rc.getRaw(ctx, http.MethodGet, fmt.Sprintf("/repositories/%s/%s/src/%s/%s", repo.Namespace, repo.RepoSlug, ref, path), nil)
	if err != nil {
		return "", err
	}
	return string(body), nil
}

func (p *cloudProvider) AddPRComment(ctx context.Context, repo RepoRef, id int, c NewComment) (*PRComment, error) {
	body := map[string]any{"content": map[string]any{"raw": c.Body}}
	if c.Inline != nil {
		body["inline"] = map[string]any{"path": c.Inline.Path, "to": c.Inline.Line}
	}
	var raw struct {
		ID   int `json:"id"`
		User struct {
			DisplayName string `json:"display_name"`
		} `json:"user"`
		Content struct{ Raw string } `json:"content"`
		Created string               `json:"created_on"`
	}
	if err := p.rc.do(ctx, http.MethodPost, p.prPath(repo, id)+"/comments", nil, body, &raw); err != nil {
		return nil, err
	}
	out := &PRComment{ID: raw.ID, Author: raw.User.DisplayName, Body: raw.Content.Raw, CreatedOn: raw.Created}
	if c.Inline != nil {
		out.Inline = c.Inline
	}
	return out, nil
}

func (p *cloudProvider) ApprovePR(ctx context.Context, repo RepoRef, id int) error {
	return p.rc.do(ctx, http.MethodPost, p.prPath(repo, id)+"/approve", nil, nil, nil)
}

func (p *cloudProvider) UnapprovePR(ctx context.Context, repo RepoRef, id int) error {
	return p.rc.do(ctx, http.MethodDelete, p.prPath(repo, id)+"/approve", nil, nil, nil)
}

func (p *cloudProvider) DeclinePR(ctx context.Context, repo RepoRef, id int) error {
	return p.rc.do(ctx, http.MethodPost, p.prPath(repo, id)+"/decline", nil, nil, nil)
}

func (p *cloudProvider) MergePR(ctx context.Context, repo RepoRef, id int, opts MergeOptions) (*PullRequest, error) {
	body := map[string]any{}
	if opts.Strategy != "" {
		body["merge_strategy"] = opts.Strategy
	}
	if opts.Message != "" {
		body["message"] = opts.Message
	}
	if opts.CloseSourceBranch {
		body["close_source_branch"] = true
	}
	var raw cloudPR
	if err := p.rc.do(ctx, http.MethodPost, p.prPath(repo, id)+"/merge", nil, body, &raw); err != nil {
		return nil, err
	}
	return raw.toPullRequest(), nil
}

func (p *cloudProvider) CreatePR(ctx context.Context, repo RepoRef, in NewPullRequest) (*PullRequest, error) {
	body := map[string]any{
		"title":       in.Title,
		"source":      map[string]any{"branch": map[string]any{"name": in.Source}},
		"destination": map[string]any{"branch": map[string]any{"name": in.Destination}},
	}
	if in.Description != "" {
		body["description"] = in.Description
	}
	if in.CloseSourceBranch {
		body["close_source_branch"] = true
	}
	if len(in.Reviewers) > 0 {
		revs := make([]map[string]any, 0, len(in.Reviewers))
		for _, r := range in.Reviewers {
			revs = append(revs, map[string]any{"username": r})
		}
		body["reviewers"] = revs
	}
	var raw cloudPR
	if err := p.rc.do(ctx, http.MethodPost, fmt.Sprintf("/repositories/%s/%s/pullrequests", repo.Namespace, repo.RepoSlug), nil, body, &raw); err != nil {
		return nil, err
	}
	return raw.toPullRequest(), nil
}

func (p *cloudProvider) CreateBranch(ctx context.Context, repo RepoRef, name, fromRef string) (*Branch, error) {
	body := map[string]any{"name": name, "target": map[string]any{"hash": fromRef}}
	var raw struct {
		Name   string                `json:"name"`
		Target struct{ Hash string } `json:"target"`
	}
	if err := p.rc.do(ctx, http.MethodPost, fmt.Sprintf("/repositories/%s/%s/refs/branches", repo.Namespace, repo.RepoSlug), nil, body, &raw); err != nil {
		return nil, err
	}
	return &Branch{Name: raw.Name, Target: raw.Target.Hash}, nil
}

const defaultDCAPIPrefix = "/rest/api/1.0"

// dcPagedResponse is the shape of a Data Center paginated collection.
type dcPagedResponse struct {
	Values        json.RawMessage `json:"values"`
	IsLastPage    bool            `json:"isLastPage"`
	Start         int             `json:"start"`
	Limit         int             `json:"limit"`
	NextPageStart int             `json:"nextPageStart"`
}

// followDCPaged GETs path and follows Data Center start/isLastPage/nextPageStart
// pagination, appending each page's raw values into out via appendPage. It stops
// once the server reports isLastPage or the caller's limit cap (0 = all) is reached.
func followDCPaged(ctx context.Context, rc *restClient, path string, query url.Values, limit int, appendPage func(json.RawMessage) (int, error)) error {
	start := 0
	total := 0
	for {
		q := url.Values{}
		for k, v := range query {
			q[k] = v
		}
		q.Set("start", fmt.Sprintf("%d", start))
		if limit > 0 {
			q.Set("limit", fmt.Sprintf("%d", limit))
		}
		var page dcPagedResponse
		if err := rc.do(ctx, http.MethodGet, path, q, nil, &page); err != nil {
			return err
		}
		n, err := appendPage(page.Values)
		if err != nil {
			return err
		}
		total += n
		if page.IsLastPage || (limit > 0 && total >= limit) {
			return nil
		}
		if page.NextPageStart <= start {
			// Cursor did not advance — stop rather than loop forever.
			return nil
		}
		start = page.NextPageStart
	}
}

// dcPR is the raw Data Center (REST 1.0) pull request shape.
type dcPR struct {
	ID          int    `json:"id"`
	Version     int    `json:"version"`
	Title       string `json:"title"`
	Description string `json:"description"`
	State       string `json:"state"`
	FromRef     struct {
		DisplayID string `json:"displayId"`
	} `json:"fromRef"`
	ToRef struct {
		DisplayID string `json:"displayId"`
	} `json:"toRef"`
	Author struct {
		User struct {
			DisplayName string `json:"displayName"`
		} `json:"user"`
	} `json:"author"`
	Reviewers []struct {
		Approved bool   `json:"approved"`
		Status   string `json:"status"`
		User     struct {
			DisplayName string `json:"displayName"`
		} `json:"user"`
	} `json:"reviewers"`
	Links struct {
		Self []struct {
			Href string `json:"href"`
		} `json:"self"`
	} `json:"links"`
}

func (d dcPR) toPullRequest() *PullRequest {
	pr := &PullRequest{
		ID: d.ID, Title: d.Title, Description: d.Description, State: d.State,
		Source: d.FromRef.DisplayID, Destination: d.ToRef.DisplayID,
		Author: d.Author.User.DisplayName,
	}
	if len(d.Links.Self) > 0 {
		pr.URL = d.Links.Self[0].Href
	}
	for _, r := range d.Reviewers {
		status := "none"
		switch r.Status {
		case "APPROVED":
			status = "approved"
		case "NEEDS_WORK":
			status = "changes_requested"
		}
		pr.Reviewers = append(pr.Reviewers, Reviewer{Name: r.User.DisplayName, Approved: r.Approved, Status: status})
	}
	return pr
}

func (p *dcProvider) prPath(repo RepoRef, id int) string {
	return fmt.Sprintf("%s/projects/%s/repos/%s/pull-requests/%d", defaultDCAPIPrefix, repo.Namespace, repo.RepoSlug, id)
}

// --- dcProvider stubs (implemented in Phase 4) ---

func (p *dcProvider) GetPullRequest(ctx context.Context, repo RepoRef, id int) (*PullRequest, error) {
	var raw dcPR
	if err := p.rc.do(ctx, http.MethodGet, p.prPath(repo, id), nil, nil, &raw); err != nil {
		return nil, err
	}
	return raw.toPullRequest(), nil
}

func (p *dcProvider) ListPullRequests(ctx context.Context, repo RepoRef, opts PRListOptions) ([]PullRequest, error) {
	q := url.Values{}
	if opts.State != "" {
		q.Set("state", strings.ToUpper(opts.State))
	}
	if opts.DestinationBranch != "" {
		q.Set("at", "refs/heads/"+opts.DestinationBranch)
	}
	path := fmt.Sprintf("%s/projects/%s/repos/%s/pull-requests", defaultDCAPIPrefix, repo.Namespace, repo.RepoSlug)
	var out []PullRequest
	err := followDCPaged(ctx, p.rc, path, q, opts.Limit, func(raw json.RawMessage) (int, error) {
		var page []dcPR
		if err := json.Unmarshal(raw, &page); err != nil {
			return 0, err
		}
		for _, v := range page {
			out = append(out, *v.toPullRequest())
		}
		return len(page), nil
	})
	return out, err
}

func (p *dcProvider) GetPRDiff(ctx context.Context, repo RepoRef, id int) (string, error) {
	body, _, err := p.rc.getRaw(ctx, http.MethodGet, p.prPath(repo, id)+".diff", nil)
	if err != nil {
		return "", err
	}
	return string(body), nil
}

func (p *dcProvider) ListPRFiles(ctx context.Context, repo RepoRef, id int) ([]FileChange, error) {
	var out []FileChange
	err := followDCPaged(ctx, p.rc, p.prPath(repo, id)+"/changes", nil, 0, func(raw json.RawMessage) (int, error) {
		var page []struct {
			Path struct {
				ToString string `json:"toString"`
			} `json:"path"`
			Type string `json:"type"`
		}
		if err := json.Unmarshal(raw, &page); err != nil {
			return 0, err
		}
		for _, f := range page {
			status := ""
			switch f.Type {
			case "ADD":
				status = "added"
			case "MODIFY":
				status = "modified"
			case "DELETE":
				status = "removed"
			case "MOVE", "COPY", "RENAME":
				status = "renamed"
			default:
				status = strings.ToLower(f.Type)
			}
			// DC's changes endpoint does not report per-file line counts (unlike
			// Cloud's diffstat), so LinesAdded/LinesRemoved are always 0 here.
			out = append(out, FileChange{Path: f.Path.ToString, Status: status})
		}
		return len(page), nil
	})
	return out, err
}

func (p *dcProvider) ListPRComments(ctx context.Context, repo RepoRef, id int) ([]PRComment, error) {
	var out []PRComment
	err := followDCPaged(ctx, p.rc, p.prPath(repo, id)+"/activities", nil, 0, func(raw json.RawMessage) (int, error) {
		var page []struct {
			Action  string `json:"action"`
			Comment *struct {
				ID     int    `json:"id"`
				Text   string `json:"text"`
				Author struct {
					DisplayName string `json:"displayName"`
				} `json:"author"`
				CreatedDate int64 `json:"createdDate"`
			} `json:"comment"`
			CommentAnchor *struct {
				Path     string `json:"path"`
				Line     int    `json:"line"`
				FileType string `json:"fileType"`
			} `json:"commentAnchor"`
		}
		if err := json.Unmarshal(raw, &page); err != nil {
			return 0, err
		}
		for _, a := range page {
			if a.Action != "COMMENTED" || a.Comment == nil {
				continue
			}
			cm := PRComment{
				ID:        a.Comment.ID,
				Author:    a.Comment.Author.DisplayName,
				Body:      a.Comment.Text,
				CreatedOn: dcMillisToRFC3339(a.Comment.CreatedDate),
			}
			if a.CommentAnchor != nil {
				side := ""
				switch a.CommentAnchor.FileType {
				case "TO":
					side = "to"
				case "FROM":
					side = "from"
				}
				cm.Inline = &InlineAnchor{Path: a.CommentAnchor.Path, Line: a.CommentAnchor.Line, Side: side}
			}
			out = append(out, cm)
		}
		return len(page), nil
	})
	return out, err
}

func (p *dcProvider) ListBranches(ctx context.Context, repo RepoRef, filter string, limit int) ([]Branch, error) {
	q := url.Values{}
	if filter != "" {
		q.Set("filterText", filter)
	}
	path := fmt.Sprintf("%s/projects/%s/repos/%s/branches", defaultDCAPIPrefix, repo.Namespace, repo.RepoSlug)
	var out []Branch
	err := followDCPaged(ctx, p.rc, path, q, limit, func(raw json.RawMessage) (int, error) {
		var page []struct {
			DisplayID    string `json:"displayId"`
			LatestCommit string `json:"latestCommit"`
		}
		if err := json.Unmarshal(raw, &page); err != nil {
			return 0, err
		}
		for _, b := range page {
			out = append(out, Branch{Name: b.DisplayID, Target: b.LatestCommit})
		}
		return len(page), nil
	})
	return out, err
}

// dcMillisToRFC3339 converts Data Center epoch-millisecond timestamps to an
// RFC-3339 UTC string, matching the ISO-8601 format Cloud returns. Returns "" for 0.
func dcMillisToRFC3339(ms int64) string {
	if ms == 0 {
		return ""
	}
	return time.UnixMilli(ms).UTC().Format(time.RFC3339)
}

func (p *dcProvider) GetCommit(ctx context.Context, repo RepoRef, sha string) (*Commit, error) {
	var raw struct {
		ID      string `json:"id"`
		Message string `json:"message"`
		Author  struct {
			Name         string `json:"name"`
			EmailAddress string `json:"emailAddress"`
		} `json:"author"`
		AuthorTimestamp int64 `json:"authorTimestamp"`
	}
	path := fmt.Sprintf("%s/projects/%s/repos/%s/commits/%s", defaultDCAPIPrefix, repo.Namespace, repo.RepoSlug, sha)
	if err := p.rc.do(ctx, http.MethodGet, path, nil, nil, &raw); err != nil {
		return nil, err
	}
	return &Commit{
		SHA:     raw.ID,
		Author:  raw.Author.Name,
		Message: raw.Message,
		Date:    dcMillisToRFC3339(raw.AuthorTimestamp),
	}, nil
}

func (p *dcProvider) GetFile(ctx context.Context, repo RepoRef, path, ref string) (string, error) {
	q := url.Values{}
	if ref != "" {
		q.Set("at", ref)
	}
	filePath := fmt.Sprintf("%s/projects/%s/repos/%s/raw/%s", defaultDCAPIPrefix, repo.Namespace, repo.RepoSlug, path)
	body, _, err := p.rc.getRaw(ctx, http.MethodGet, filePath, q)
	if err != nil {
		return "", err
	}
	return string(body), nil
}

func (p *dcProvider) repoPath(repo RepoRef) string {
	return fmt.Sprintf("%s/projects/%s/repos/%s", defaultDCAPIPrefix, repo.Namespace, repo.RepoSlug)
}

func (p *dcProvider) AddPRComment(ctx context.Context, repo RepoRef, id int, c NewComment) (*PRComment, error) {
	body := map[string]any{"text": c.Body}
	if c.Inline != nil {
		fileType := "TO"
		if strings.ToUpper(c.Inline.Side) == "FROM" {
			fileType = "FROM"
		}
		body["anchor"] = map[string]any{
			"path":     c.Inline.Path,
			"line":     c.Inline.Line,
			"lineType": "CONTEXT",
			"fileType": fileType,
		}
	}
	var raw struct {
		ID     int    `json:"id"`
		Text   string `json:"text"`
		Author struct {
			DisplayName string `json:"displayName"`
		} `json:"author"`
		CreatedDate int64 `json:"createdDate"`
	}
	if err := p.rc.do(ctx, http.MethodPost, p.prPath(repo, id)+"/comments", nil, body, &raw); err != nil {
		return nil, err
	}
	out := &PRComment{
		ID:        raw.ID,
		Author:    raw.Author.DisplayName,
		Body:      raw.Text,
		CreatedOn: strconv.FormatInt(raw.CreatedDate, 10),
	}
	if c.Inline != nil {
		out.Inline = c.Inline
	}
	return out, nil
}

func (p *dcProvider) ApprovePR(ctx context.Context, repo RepoRef, id int) error {
	return p.rc.do(ctx, http.MethodPost, p.prPath(repo, id)+"/approve", nil, nil, nil)
}

func (p *dcProvider) UnapprovePR(ctx context.Context, repo RepoRef, id int) error {
	return p.rc.do(ctx, http.MethodDelete, p.prPath(repo, id)+"/approve", nil, nil, nil)
}

// prVersion fetches the current PR to read its "version" field, which Data
// Center requires for optimistic-locking on decline/merge requests.
func (p *dcProvider) prVersion(ctx context.Context, repo RepoRef, id int) (int, error) {
	var raw dcPR
	if err := p.rc.do(ctx, http.MethodGet, p.prPath(repo, id), nil, nil, &raw); err != nil {
		return 0, err
	}
	return raw.Version, nil
}

func (p *dcProvider) DeclinePR(ctx context.Context, repo RepoRef, id int) error {
	version, err := p.prVersion(ctx, repo, id)
	if err != nil {
		return err
	}
	q := url.Values{}
	q.Set("version", strconv.Itoa(version))
	return p.rc.do(ctx, http.MethodPost, p.prPath(repo, id)+"/decline", q, nil, nil)
}

// MergePR fetches the PR version for optimistic locking, then merges it. Data
// Center's merge endpoint has no equivalent of Cloud's merge_strategy or
// close_source_branch fields, so opts.Strategy and opts.CloseSourceBranch are
// ignored here; only opts.Message (if set) is sent.
func (p *dcProvider) MergePR(ctx context.Context, repo RepoRef, id int, opts MergeOptions) (*PullRequest, error) {
	version, err := p.prVersion(ctx, repo, id)
	if err != nil {
		return nil, err
	}
	q := url.Values{}
	q.Set("version", strconv.Itoa(version))
	var body any
	if opts.Message != "" {
		body = map[string]any{"message": opts.Message}
	}
	var raw dcPR
	if err := p.rc.do(ctx, http.MethodPost, p.prPath(repo, id)+"/merge", q, body, &raw); err != nil {
		return nil, err
	}
	return raw.toPullRequest(), nil
}

func (p *dcProvider) CreatePR(ctx context.Context, repo RepoRef, in NewPullRequest) (*PullRequest, error) {
	body := map[string]any{
		"title":   in.Title,
		"fromRef": map[string]any{"id": "refs/heads/" + in.Source},
		"toRef":   map[string]any{"id": "refs/heads/" + in.Destination},
	}
	if in.Description != "" {
		body["description"] = in.Description
	}
	if len(in.Reviewers) > 0 {
		revs := make([]map[string]any, 0, len(in.Reviewers))
		for _, r := range in.Reviewers {
			revs = append(revs, map[string]any{"user": map[string]any{"name": r}})
		}
		body["reviewers"] = revs
	}
	var raw dcPR
	if err := p.rc.do(ctx, http.MethodPost, p.repoPath(repo)+"/pull-requests", nil, body, &raw); err != nil {
		return nil, err
	}
	return raw.toPullRequest(), nil
}

func (p *dcProvider) CreateBranch(ctx context.Context, repo RepoRef, name, fromRef string) (*Branch, error) {
	body := map[string]any{"name": name, "startPoint": fromRef}
	var raw struct {
		DisplayID    string `json:"displayId"`
		LatestCommit string `json:"latestCommit"`
	}
	if err := p.rc.do(ctx, http.MethodPost, p.repoPath(repo)+"/branches", nil, body, &raw); err != nil {
		return nil, err
	}
	return &Branch{Name: raw.DisplayID, Target: raw.LatestCommit}, nil
}
