package atlassian

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/grayjourney/atlassian-mcp/internal/config"
)

func TestNewBitbucketProviderSelectsCloud(t *testing.T) {
	cfg := &config.Config{BitbucketType: "cloud", BitbucketWorkspace: "ws", BitbucketToken: "t"}
	p, err := NewBitbucketProvider(cfg, http.DefaultClient)
	if err != nil {
		t.Fatalf("NewBitbucketProvider: %v", err)
	}
	if _, ok := p.(*cloudProvider); !ok {
		t.Errorf("provider type = %T, want *cloudProvider", p)
	}
}

func TestNewBitbucketProviderDCRequiresURL(t *testing.T) {
	cfg := &config.Config{BitbucketType: "datacenter", BitbucketWorkspace: "PROJ", BitbucketToken: "t"}
	if _, err := NewBitbucketProvider(cfg, http.DefaultClient); err == nil {
		t.Fatal("expected error when DC base URL missing")
	}
}

func TestCloudGetPullRequest(t *testing.T) {
	cap := &capture{}
	resp := `{"id":1251,"title":"Add tokenization","description":"body","state":"OPEN",
		"source":{"branch":{"name":"feature/x"}},"destination":{"branch":{"name":"develop"}},
		"author":{"display_name":"Alice"},"comment_count":3,
		"participants":[{"role":"REVIEWER","approved":true,"state":"approved","user":{"display_name":"Bob"}}],
		"links":{"html":{"href":"https://bitbucket.org/matchmove/platform/pull-requests/1251"}},
		"created_on":"2026-07-01T00:00:00Z","updated_on":"2026-07-02T00:00:00Z"}`
	srv := newServer(t, 200, resp, cap)
	p := &cloudProvider{rc: newRESTClient(srv.URL, "u@x", "tok", srv.Client())}

	pr, err := p.GetPullRequest(context.Background(), RepoRef{"matchmove", "platform"}, 1251)
	if err != nil {
		t.Fatalf("GetPullRequest: %v", err)
	}
	if cap.method != http.MethodGet || cap.path != "/repositories/matchmove/platform/pullrequests/1251" {
		t.Errorf("got %s %s", cap.method, cap.path)
	}
	wantBasicAuth(t, cap.auth, "u@x", "tok")
	if pr.ID != 1251 || pr.Source != "feature/x" || pr.Destination != "develop" || pr.Author != "Alice" {
		t.Errorf("pr = %+v", pr)
	}
	if len(pr.Reviewers) != 1 || !pr.Reviewers[0].Approved || pr.Reviewers[0].Name != "Bob" {
		t.Errorf("reviewers = %+v", pr.Reviewers)
	}
	if pr.URL == "" {
		t.Errorf("url empty")
	}
}

func TestDCGetPullRequest(t *testing.T) {
	cap := &capture{}
	resp := `{"id":1251,"version":3,"title":"Add tokenization","description":"body","state":"OPEN",
		"fromRef":{"displayId":"feature/x"},"toRef":{"displayId":"develop"},
		"author":{"user":{"displayName":"Alice"}},
		"reviewers":[{"approved":true,"status":"APPROVED","user":{"displayName":"Bob"}}],
		"links":{"self":[{"href":"https://bb.example.com/projects/PROJ/repos/repo/pull-requests/1251"}]}}`
	srv := newServer(t, 200, resp, cap)
	p := &dcProvider{rc: newBearerRESTClient(srv.URL, "pat", srv.Client())}

	pr, err := p.GetPullRequest(context.Background(), RepoRef{"PROJ", "repo"}, 1251)
	if err != nil {
		t.Fatalf("GetPullRequest: %v", err)
	}
	if cap.method != http.MethodGet || cap.path != "/rest/api/1.0/projects/PROJ/repos/repo/pull-requests/1251" {
		t.Errorf("got %s %s", cap.method, cap.path)
	}
	wantBearerAuth(t, cap.auth, "pat")
	if pr.ID != 1251 || pr.Source != "feature/x" || pr.Destination != "develop" || pr.Author != "Alice" {
		t.Errorf("pr = %+v", pr)
	}
	if len(pr.Reviewers) != 1 || !pr.Reviewers[0].Approved || pr.Reviewers[0].Name != "Bob" || pr.Reviewers[0].Status != "approved" {
		t.Errorf("reviewers = %+v", pr.Reviewers)
	}
	if pr.URL == "" {
		t.Errorf("url empty")
	}
}

func TestCloudListPRFiles(t *testing.T) {
	cap := &capture{}
	resp := `{"values":[{"status":"modified","lines_added":10,"lines_removed":2,"new":{"path":"a.go"}}],"next":""}`
	srv := newServer(t, 200, resp, cap)
	p := &cloudProvider{rc: newRESTClient(srv.URL, "u", "t", srv.Client())}
	files, err := p.ListPRFiles(context.Background(), RepoRef{"ws", "repo"}, 7)
	if err != nil {
		t.Fatalf("ListPRFiles: %v", err)
	}
	if cap.path != "/repositories/ws/repo/pullrequests/7/diffstat" {
		t.Errorf("path = %q", cap.path)
	}
	if len(files) != 1 || files[0].Path != "a.go" || files[0].LinesAdded != 10 || files[0].Status != "modified" {
		t.Errorf("files = %+v", files)
	}
}

// TestFollowPagedGuardsNonPrefixNext exercises followPaged's fallback when a
// "next" link does not share the client's baseURL prefix (e.g. a proxy or
// CDN redirect) — it must fetch the absolute URL instead of slicing it, which
// would otherwise panic or produce a bogus path.
func TestFollowPagedGuardsNonPrefixNext(t *testing.T) {
	srv2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"values":[{"status":"added","lines_added":1,"lines_removed":0,"new":{"path":"b.go"}}],"next":""}`)
	}))
	defer srv2.Close()

	srv1 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, fmt.Sprintf(`{"values":[{"status":"modified","lines_added":10,"lines_removed":2,"new":{"path":"a.go"}}],"next":%q}`, srv2.URL))
	}))
	defer srv1.Close()

	p := &cloudProvider{rc: newRESTClient(srv1.URL, "u", "t", srv1.Client())}
	files, err := p.ListPRFiles(context.Background(), RepoRef{"ws", "repo"}, 7)
	if err != nil {
		t.Fatalf("ListPRFiles: %v", err)
	}
	if len(files) != 2 || files[0].Path != "a.go" || files[1].Path != "b.go" {
		t.Errorf("files = %+v, want 2 pages combined (a.go, b.go)", files)
	}
}

func TestCloudGetPRDiff(t *testing.T) {
	cap := &capture{}
	srv := newServer(t, 200, "diff --git a/x b/x\n+added\n", cap)
	p := &cloudProvider{rc: newRESTClient(srv.URL, "u", "t", srv.Client())}
	diff, err := p.GetPRDiff(context.Background(), RepoRef{"ws", "repo"}, 7)
	if err != nil {
		t.Fatalf("GetPRDiff: %v", err)
	}
	if cap.path != "/repositories/ws/repo/pullrequests/7/diff" {
		t.Errorf("path = %q", cap.path)
	}
	if diff != "diff --git a/x b/x\n+added\n" {
		t.Errorf("diff = %q", diff)
	}
}

func TestCloudListPRComments(t *testing.T) {
	cap := &capture{}
	resp := `{"values":[
		{"id":1,"user":{"display_name":"Bob"},"content":{"raw":"nit"},"created_on":"t","inline":{"path":"a.go","to":12}},
		{"id":2,"user":{"display_name":"Al"},"content":{"raw":"lgtm"},"created_on":"t"}],"next":""}`
	srv := newServer(t, 200, resp, cap)
	p := &cloudProvider{rc: newRESTClient(srv.URL, "u", "t", srv.Client())}
	cs, err := p.ListPRComments(context.Background(), RepoRef{"ws", "repo"}, 7)
	if err != nil {
		t.Fatalf("ListPRComments: %v", err)
	}
	if cap.path != "/repositories/ws/repo/pullrequests/7/comments" {
		t.Errorf("path = %q", cap.path)
	}
	if len(cs) != 2 || cs[0].Body != "nit" || cs[0].Inline == nil || cs[0].Inline.Path != "a.go" || cs[0].Inline.Line != 12 {
		t.Errorf("comments = %+v", cs)
	}
	if cs[1].Inline != nil {
		t.Errorf("second comment should be general")
	}
}

func TestCloudListPullRequests(t *testing.T) {
	cap := &capture{}
	resp := `{"values":[{"id":1,"title":"A","state":"OPEN","source":{"branch":{"name":"x"}},"destination":{"branch":{"name":"develop"}},"author":{"display_name":"Al"}}],"next":""}`
	srv := newServer(t, 200, resp, cap)
	p := &cloudProvider{rc: newRESTClient(srv.URL, "u", "t", srv.Client())}
	prs, err := p.ListPullRequests(context.Background(), RepoRef{"ws", "repo"}, PRListOptions{State: "open", DestinationBranch: "develop", Limit: 25})
	if err != nil {
		t.Fatalf("ListPullRequests: %v", err)
	}
	if cap.path != "/repositories/ws/repo/pullrequests" {
		t.Errorf("path = %q", cap.path)
	}
	if !strings.Contains(cap.query, "state=OPEN") {
		t.Errorf("query = %q", cap.query)
	}
	if len(prs) != 1 || prs[0].ID != 1 {
		t.Errorf("prs = %+v", prs)
	}
}

func TestCloudListBranches(t *testing.T) {
	cap := &capture{}
	resp := `{"values":[{"name":"feature/abu-engine","target":{"hash":"abc123"}}],"next":""}`
	srv := newServer(t, 200, resp, cap)
	p := &cloudProvider{rc: newRESTClient(srv.URL, "u", "t", srv.Client())}
	bs, err := p.ListBranches(context.Background(), RepoRef{"ws", "repo"}, "feature", 10)
	if err != nil {
		t.Fatalf("ListBranches: %v", err)
	}
	if cap.path != "/repositories/ws/repo/refs/branches" {
		t.Errorf("path = %q", cap.path)
	}
	if len(bs) != 1 || bs[0].Name != "feature/abu-engine" || bs[0].Target != "abc123" {
		t.Errorf("branches = %+v", bs)
	}
}

func TestCloudGetCommit(t *testing.T) {
	cap := &capture{}
	resp := `{"hash":"abc123","message":"fix bug","date":"2026-07-01","author":{"raw":"Al <al@x>"}}`
	srv := newServer(t, 200, resp, cap)
	p := &cloudProvider{rc: newRESTClient(srv.URL, "u", "t", srv.Client())}
	c, err := p.GetCommit(context.Background(), RepoRef{"ws", "repo"}, "abc123")
	if err != nil {
		t.Fatalf("GetCommit: %v", err)
	}
	if cap.path != "/repositories/ws/repo/commit/abc123" {
		t.Errorf("path = %q", cap.path)
	}
	if c.SHA != "abc123" || c.Message != "fix bug" || c.Author != "Al <al@x>" {
		t.Errorf("commit = %+v", c)
	}
}

func TestCloudGetFile(t *testing.T) {
	cap := &capture{}
	srv := newServer(t, 200, "package main\n", cap)
	p := &cloudProvider{rc: newRESTClient(srv.URL, "u", "t", srv.Client())}
	content, err := p.GetFile(context.Background(), RepoRef{"ws", "repo"}, "cmd/main.go", "develop")
	if err != nil {
		t.Fatalf("GetFile: %v", err)
	}
	if cap.path != "/repositories/ws/repo/src/develop/cmd/main.go" {
		t.Errorf("path = %q", cap.path)
	}
	if content != "package main\n" {
		t.Errorf("content = %q", content)
	}
}

func TestCloudAddPRCommentInline(t *testing.T) {
	cap := &capture{}
	srv := newServer(t, 201, `{"id":9,"user":{"display_name":"Me"},"content":{"raw":"nit"}}`, cap)
	p := &cloudProvider{rc: newRESTClient(srv.URL, "u", "t", srv.Client())}
	c, err := p.AddPRComment(context.Background(), RepoRef{"ws", "repo"}, 7, NewComment{Body: "nit", Inline: &InlineAnchor{Path: "a.go", Line: 12}})
	if err != nil {
		t.Fatalf("AddPRComment: %v", err)
	}
	if cap.method != http.MethodPost || cap.path != "/repositories/ws/repo/pullrequests/7/comments" {
		t.Errorf("got %s %s", cap.method, cap.path)
	}
	content := cap.body["content"].(map[string]any)
	if content["raw"] != "nit" {
		t.Errorf("content.raw = %v", content["raw"])
	}
	inline := cap.body["inline"].(map[string]any)
	if inline["path"] != "a.go" || inline["to"].(float64) != 12 {
		t.Errorf("inline = %v", inline)
	}
	if c.ID != 9 {
		t.Errorf("id = %d", c.ID)
	}
}

func TestCloudAddPRCommentGeneralOmitsInline(t *testing.T) {
	cap := &capture{}
	srv := newServer(t, 201, `{"id":1,"content":{"raw":"lgtm"}}`, cap)
	p := &cloudProvider{rc: newRESTClient(srv.URL, "u", "t", srv.Client())}
	if _, err := p.AddPRComment(context.Background(), RepoRef{"ws", "repo"}, 7, NewComment{Body: "lgtm"}); err != nil {
		t.Fatalf("AddPRComment: %v", err)
	}
	if _, ok := cap.body["inline"]; ok {
		t.Errorf("inline should be omitted for general comment")
	}
}

func TestCloudApproveAndUnapprove(t *testing.T) {
	cap := &capture{}
	srv := newServer(t, 200, `{"approved":true}`, cap)
	p := &cloudProvider{rc: newRESTClient(srv.URL, "u", "t", srv.Client())}
	if err := p.ApprovePR(context.Background(), RepoRef{"ws", "repo"}, 7); err != nil {
		t.Fatalf("ApprovePR: %v", err)
	}
	if cap.method != http.MethodPost || cap.path != "/repositories/ws/repo/pullrequests/7/approve" {
		t.Errorf("approve: %s %s", cap.method, cap.path)
	}
	if err := p.UnapprovePR(context.Background(), RepoRef{"ws", "repo"}, 7); err != nil {
		t.Fatalf("UnapprovePR: %v", err)
	}
	if cap.method != http.MethodDelete {
		t.Errorf("unapprove method = %s", cap.method)
	}
}

func TestCloudDeclinePR(t *testing.T) {
	cap := &capture{}
	srv := newServer(t, 200, `{"state":"DECLINED"}`, cap)
	p := &cloudProvider{rc: newRESTClient(srv.URL, "u", "t", srv.Client())}
	if err := p.DeclinePR(context.Background(), RepoRef{"ws", "repo"}, 7); err != nil {
		t.Fatalf("DeclinePR: %v", err)
	}
	if cap.method != http.MethodPost || cap.path != "/repositories/ws/repo/pullrequests/7/decline" {
		t.Errorf("got %s %s", cap.method, cap.path)
	}
}

func TestCloudMergePR(t *testing.T) {
	cap := &capture{}
	srv := newServer(t, 200, `{"id":7,"state":"MERGED","title":"x","source":{"branch":{"name":"f"}},"destination":{"branch":{"name":"develop"}},"author":{"display_name":"Al"}}`, cap)
	p := &cloudProvider{rc: newRESTClient(srv.URL, "u", "t", srv.Client())}
	pr, err := p.MergePR(context.Background(), RepoRef{"ws", "repo"}, 7, MergeOptions{Strategy: "squash", CloseSourceBranch: true})
	if err != nil {
		t.Fatalf("MergePR: %v", err)
	}
	if cap.method != http.MethodPost || cap.path != "/repositories/ws/repo/pullrequests/7/merge" {
		t.Errorf("got %s %s", cap.method, cap.path)
	}
	if cap.body["merge_strategy"] != "squash" || cap.body["close_source_branch"] != true {
		t.Errorf("body = %v", cap.body)
	}
	if pr.State != "MERGED" {
		t.Errorf("state = %q", pr.State)
	}
}

func TestCloudCreatePR(t *testing.T) {
	cap := &capture{}
	srv := newServer(t, 201, `{"id":42,"title":"New","state":"OPEN","source":{"branch":{"name":"feature/x"}},"destination":{"branch":{"name":"develop"}},"author":{"display_name":"Me"}}`, cap)
	p := &cloudProvider{rc: newRESTClient(srv.URL, "u", "t", srv.Client())}
	pr, err := p.CreatePR(context.Background(), RepoRef{"ws", "repo"}, NewPullRequest{Title: "New", Source: "feature/x", Destination: "develop", Description: "desc"})
	if err != nil {
		t.Fatalf("CreatePR: %v", err)
	}
	if cap.method != http.MethodPost || cap.path != "/repositories/ws/repo/pullrequests" {
		t.Errorf("got %s %s", cap.method, cap.path)
	}
	if cap.body["title"] != "New" {
		t.Errorf("title = %v", cap.body["title"])
	}
	src := cap.body["source"].(map[string]any)["branch"].(map[string]any)
	if src["name"] != "feature/x" {
		t.Errorf("source = %v", src)
	}
	if pr.ID != 42 {
		t.Errorf("id = %d", pr.ID)
	}
}

func TestDCGetPRDiff(t *testing.T) {
	cap := &capture{}
	srv := newServer(t, 200, "diff --git a/x b/x\n+added\n", cap)
	p := &dcProvider{rc: newBearerRESTClient(srv.URL, "pat", srv.Client())}
	diff, err := p.GetPRDiff(context.Background(), RepoRef{"PROJ", "repo"}, 7)
	if err != nil {
		t.Fatalf("GetPRDiff: %v", err)
	}
	if !strings.HasSuffix(cap.path, "/rest/api/1.0/projects/PROJ/repos/repo/pull-requests/7.diff") {
		t.Errorf("path = %q", cap.path)
	}
	wantBearerAuth(t, cap.auth, "pat")
	if diff != "diff --git a/x b/x\n+added\n" {
		t.Errorf("diff = %q", diff)
	}
}

func TestDCGetFile(t *testing.T) {
	cap := &capture{}
	srv := newServer(t, 200, "package main\n", cap)
	p := &dcProvider{rc: newBearerRESTClient(srv.URL, "pat", srv.Client())}
	content, err := p.GetFile(context.Background(), RepoRef{"PROJ", "repo"}, "cmd/main.go", "develop")
	if err != nil {
		t.Fatalf("GetFile: %v", err)
	}
	if cap.path != "/rest/api/1.0/projects/PROJ/repos/repo/raw/cmd/main.go" {
		t.Errorf("path = %q", cap.path)
	}
	if !strings.Contains(cap.query, "at=develop") {
		t.Errorf("query = %q", cap.query)
	}
	if content != "package main\n" {
		t.Errorf("content = %q", content)
	}
}

func TestDCGetFileNoRefOmitsAtQuery(t *testing.T) {
	cap := &capture{}
	srv := newServer(t, 200, "package main\n", cap)
	p := &dcProvider{rc: newBearerRESTClient(srv.URL, "pat", srv.Client())}
	if _, err := p.GetFile(context.Background(), RepoRef{"PROJ", "repo"}, "cmd/main.go", ""); err != nil {
		t.Fatalf("GetFile: %v", err)
	}
	if strings.Contains(cap.query, "at=") {
		t.Errorf("query should omit at param, got %q", cap.query)
	}
}

func TestDCListBranches(t *testing.T) {
	cap := &capture{}
	resp := `{"values":[{"displayId":"feature/x","latestCommit":"abc123"}],"isLastPage":true}`
	srv := newServer(t, 200, resp, cap)
	p := &dcProvider{rc: newBearerRESTClient(srv.URL, "pat", srv.Client())}
	bs, err := p.ListBranches(context.Background(), RepoRef{"PROJ", "repo"}, "feature", 10)
	if err != nil {
		t.Fatalf("ListBranches: %v", err)
	}
	if cap.path != "/rest/api/1.0/projects/PROJ/repos/repo/branches" {
		t.Errorf("path = %q", cap.path)
	}
	if !strings.Contains(cap.query, "filterText=feature") {
		t.Errorf("query = %q", cap.query)
	}
	if len(bs) != 1 || bs[0].Name != "feature/x" || bs[0].Target != "abc123" {
		t.Errorf("branches = %+v", bs)
	}
}

func TestDCGetCommit(t *testing.T) {
	cap := &capture{}
	resp := `{"id":"abc123","message":"fix","author":{"name":"Al","emailAddress":"al@x"},"authorTimestamp":1600000000000}`
	srv := newServer(t, 200, resp, cap)
	p := &dcProvider{rc: newBearerRESTClient(srv.URL, "pat", srv.Client())}
	c, err := p.GetCommit(context.Background(), RepoRef{"PROJ", "repo"}, "abc123")
	if err != nil {
		t.Fatalf("GetCommit: %v", err)
	}
	if cap.path != "/rest/api/1.0/projects/PROJ/repos/repo/commits/abc123" {
		t.Errorf("path = %q", cap.path)
	}
	wantDate := time.UnixMilli(1600000000000).UTC().Format(time.RFC3339)
	if c.SHA != "abc123" || c.Message != "fix" || c.Author != "Al" || c.Date != wantDate {
		t.Errorf("commit = %+v, want Date = %q", c, wantDate)
	}
}

func TestDCListPullRequests(t *testing.T) {
	cap := &capture{}
	resp := `{"values":[{"id":1,"title":"A","state":"OPEN","fromRef":{"displayId":"x"},"toRef":{"displayId":"develop"},"author":{"user":{"displayName":"Al"}}}],"isLastPage":true}`
	srv := newServer(t, 200, resp, cap)
	p := &dcProvider{rc: newBearerRESTClient(srv.URL, "pat", srv.Client())}
	prs, err := p.ListPullRequests(context.Background(), RepoRef{"PROJ", "repo"}, PRListOptions{State: "open", DestinationBranch: "develop", Limit: 25})
	if err != nil {
		t.Fatalf("ListPullRequests: %v", err)
	}
	if cap.path != "/rest/api/1.0/projects/PROJ/repos/repo/pull-requests" {
		t.Errorf("path = %q", cap.path)
	}
	if !strings.Contains(cap.query, "state=OPEN") {
		t.Errorf("query = %q", cap.query)
	}
	if !strings.Contains(cap.query, "at=refs%2Fheads%2Fdevelop") {
		t.Errorf("query missing at=refs%%2Fheads%%2Fdevelop: %q", cap.query)
	}
	wantBearerAuth(t, cap.auth, "pat")
	if len(prs) != 1 || prs[0].ID != 1 || prs[0].Source != "x" || prs[0].Destination != "develop" {
		t.Errorf("prs = %+v", prs)
	}
}

func TestDCListPRFiles(t *testing.T) {
	cap := &capture{}
	resp := `{"values":[{"path":{"toString":"src/a.go"},"type":"MODIFY"}],"isLastPage":true}`
	srv := newServer(t, 200, resp, cap)
	p := &dcProvider{rc: newBearerRESTClient(srv.URL, "pat", srv.Client())}
	files, err := p.ListPRFiles(context.Background(), RepoRef{"PROJ", "repo"}, 1251)
	if err != nil {
		t.Fatalf("ListPRFiles: %v", err)
	}
	if cap.path != "/rest/api/1.0/projects/PROJ/repos/repo/pull-requests/1251/changes" {
		t.Errorf("path = %q", cap.path)
	}
	wantBearerAuth(t, cap.auth, "pat")
	if len(files) != 1 || files[0].Path != "src/a.go" || files[0].Status != "modified" {
		t.Errorf("files = %+v", files)
	}
	if files[0].LinesAdded != 0 || files[0].LinesRemoved != 0 {
		t.Errorf("expected zero line counts for DC, got %+v", files[0])
	}
}

func TestDCListPRComments(t *testing.T) {
	cap := &capture{}
	resp := `{"values":[
		{"action":"COMMENTED","comment":{"id":101,"text":"nit","author":{"displayName":"Bob"},"createdDate":1600000000000},"commentAnchor":{"path":"src/a.go","line":12,"fileType":"TO"}},
		{"action":"APPROVED"},
		{"action":"COMMENTED","comment":{"id":102,"text":"general comment","author":{"displayName":"Alice"},"createdDate":1600000001000}}
	],"isLastPage":true}`
	srv := newServer(t, 200, resp, cap)
	p := &dcProvider{rc: newBearerRESTClient(srv.URL, "pat", srv.Client())}
	comments, err := p.ListPRComments(context.Background(), RepoRef{"PROJ", "repo"}, 1251)
	if err != nil {
		t.Fatalf("ListPRComments: %v", err)
	}
	if cap.path != "/rest/api/1.0/projects/PROJ/repos/repo/pull-requests/1251/activities" {
		t.Errorf("path = %q", cap.path)
	}
	wantBearerAuth(t, cap.auth, "pat")
	if len(comments) != 2 {
		t.Fatalf("expected 2 comments (APPROVED skipped), got %d: %+v", len(comments), comments)
	}
	c0 := comments[0]
	wantCreated0 := time.UnixMilli(1600000000000).UTC().Format(time.RFC3339)
	if c0.ID != 101 || c0.Author != "Bob" || c0.Body != "nit" || c0.CreatedOn != wantCreated0 {
		t.Errorf("comment0 = %+v, want CreatedOn = %q", c0, wantCreated0)
	}
	if c0.Inline == nil || c0.Inline.Path != "src/a.go" || c0.Inline.Line != 12 || c0.Inline.Side != "to" {
		t.Errorf("comment0.Inline = %+v", c0.Inline)
	}
	c1 := comments[1]
	wantCreated1 := time.UnixMilli(1600000001000).UTC().Format(time.RFC3339)
	if c1.ID != 102 || c1.Author != "Alice" || c1.Body != "general comment" || c1.CreatedOn != wantCreated1 {
		t.Errorf("comment1 = %+v, want CreatedOn = %q", c1, wantCreated1)
	}
	if c1.Inline != nil {
		t.Errorf("comment1.Inline should be nil, got %+v", c1.Inline)
	}
}

func TestCloudCreateBranch(t *testing.T) {
	cap := &capture{}
	srv := newServer(t, 201, `{"name":"feature/new","target":{"hash":"def456"}}`, cap)
	p := &cloudProvider{rc: newRESTClient(srv.URL, "u", "t", srv.Client())}
	b, err := p.CreateBranch(context.Background(), RepoRef{"ws", "repo"}, "feature/new", "develop")
	if err != nil {
		t.Fatalf("CreateBranch: %v", err)
	}
	if cap.method != http.MethodPost || cap.path != "/repositories/ws/repo/refs/branches" {
		t.Errorf("got %s %s", cap.method, cap.path)
	}
	if cap.body["name"] != "feature/new" {
		t.Errorf("name = %v", cap.body["name"])
	}
	target := cap.body["target"].(map[string]any)
	if target["hash"] != "develop" {
		t.Errorf("target.hash = %v", target["hash"])
	}
	if b.Name != "feature/new" || b.Target != "def456" {
		t.Errorf("branch = %+v", b)
	}
}

func TestDCAddPRComment(t *testing.T) {
	cap := &capture{}
	resp := `{"id":9,"text":"nit","author":{"displayName":"Me"},"createdDate":1600000000000}`
	srv := newServer(t, 201, resp, cap)
	p := &dcProvider{rc: newBearerRESTClient(srv.URL, "pat", srv.Client())}
	c, err := p.AddPRComment(context.Background(), RepoRef{"PROJ", "repo"}, 7, NewComment{Body: "nit", Inline: &InlineAnchor{Path: "a.go", Line: 12, Side: "to"}})
	if err != nil {
		t.Fatalf("AddPRComment: %v", err)
	}
	if cap.method != http.MethodPost || !strings.HasSuffix(cap.path, "/pull-requests/7/comments") {
		t.Errorf("got %s %s", cap.method, cap.path)
	}
	wantBearerAuth(t, cap.auth, "pat")
	if cap.body["text"] != "nit" {
		t.Errorf("text = %v", cap.body["text"])
	}
	anchor, ok := cap.body["anchor"].(map[string]any)
	if !ok {
		t.Fatalf("anchor missing from body: %v", cap.body)
	}
	if anchor["path"] != "a.go" || anchor["line"].(float64) != 12 || anchor["fileType"] != "TO" {
		t.Errorf("anchor = %v", anchor)
	}
	wantCreated := time.UnixMilli(1600000000000).UTC().Format(time.RFC3339)
	if c.ID != 9 || c.Author != "Me" || c.Body != "nit" || c.CreatedOn != wantCreated {
		t.Errorf("comment = %+v, want CreatedOn = %q", c, wantCreated)
	}
	if c.Inline == nil || c.Inline.Path != "a.go" {
		t.Errorf("inline = %+v", c.Inline)
	}
}

func TestDCAddPRCommentGeneralOmitsAnchor(t *testing.T) {
	cap := &capture{}
	resp := `{"id":1,"text":"lgtm","author":{"displayName":"Me"},"createdDate":1600000000000}`
	srv := newServer(t, 201, resp, cap)
	p := &dcProvider{rc: newBearerRESTClient(srv.URL, "pat", srv.Client())}
	if _, err := p.AddPRComment(context.Background(), RepoRef{"PROJ", "repo"}, 7, NewComment{Body: "lgtm"}); err != nil {
		t.Fatalf("AddPRComment: %v", err)
	}
	if _, ok := cap.body["anchor"]; ok {
		t.Errorf("anchor should be omitted for general comment, got body = %v", cap.body)
	}
}

func TestDCApprovePR(t *testing.T) {
	cap := &capture{}
	srv := newServer(t, 200, `{"approved":true}`, cap)
	p := &dcProvider{rc: newBearerRESTClient(srv.URL, "pat", srv.Client())}
	if err := p.ApprovePR(context.Background(), RepoRef{"PROJ", "repo"}, 7); err != nil {
		t.Fatalf("ApprovePR: %v", err)
	}
	if cap.method != http.MethodPost || !strings.HasSuffix(cap.path, "/pull-requests/7/approve") {
		t.Errorf("got %s %s", cap.method, cap.path)
	}
	wantBearerAuth(t, cap.auth, "pat")
}

func TestDCUnapprovePR(t *testing.T) {
	cap := &capture{}
	srv := newServer(t, 200, `{}`, cap)
	p := &dcProvider{rc: newBearerRESTClient(srv.URL, "pat", srv.Client())}
	if err := p.UnapprovePR(context.Background(), RepoRef{"PROJ", "repo"}, 7); err != nil {
		t.Fatalf("UnapprovePR: %v", err)
	}
	if cap.method != http.MethodDelete || !strings.HasSuffix(cap.path, "/pull-requests/7/approve") {
		t.Errorf("got %s %s", cap.method, cap.path)
	}
	wantBearerAuth(t, cap.auth, "pat")
}

// TestDCDeclinePR proves DeclinePR performs a GET (to read "version") followed
// by the mutating POST /decline?version={n}, and that the version used in the
// POST comes from the GET response rather than being hardcoded.
func TestDCDeclinePR(t *testing.T) {
	var gotVersionGet bool
	var declineMethod, declinePath, declineQuery, declineAuth string
	var declineCalled bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/pull-requests/7"):
			gotVersionGet = true
			w.WriteHeader(200)
			_, _ = io.WriteString(w, `{"id":7,"version":7,"title":"x","state":"OPEN","fromRef":{"displayId":"f"},"toRef":{"displayId":"develop"},"author":{"user":{"displayName":"Al"}}}`)
		case strings.HasSuffix(r.URL.Path, "/decline"):
			declineCalled = true
			declineMethod = r.Method
			declinePath = r.URL.Path
			declineQuery = r.URL.RawQuery
			declineAuth = r.Header.Get("Authorization")
			w.WriteHeader(200)
			_, _ = io.WriteString(w, `{"id":7,"version":8,"title":"x","state":"DECLINED","fromRef":{"displayId":"f"},"toRef":{"displayId":"develop"},"author":{"user":{"displayName":"Al"}}}`)
		default:
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(srv.Close)

	p := &dcProvider{rc: newBearerRESTClient(srv.URL, "pat", srv.Client())}
	if err := p.DeclinePR(context.Background(), RepoRef{"PROJ", "repo"}, 7); err != nil {
		t.Fatalf("DeclinePR: %v", err)
	}
	if !gotVersionGet {
		t.Errorf("expected a version GET before the decline POST")
	}
	if !declineCalled {
		t.Fatalf("expected a decline POST to be issued")
	}
	if declineMethod != http.MethodPost || !strings.HasSuffix(declinePath, "/pull-requests/7/decline") {
		t.Errorf("decline request = %s %s", declineMethod, declinePath)
	}
	if !strings.Contains(declineQuery, "version=7") {
		t.Errorf("decline query = %q, want version=7 (sourced from GET, not hardcoded)", declineQuery)
	}
	wantBearerAuth(t, declineAuth, "pat")
}

// TestDCDeclinePRVersionFetchFails proves that when the version-fetch GET
// fails, DeclinePR returns an error WITHOUT issuing the mutating decline POST.
func TestDCDeclinePRVersionFetchFails(t *testing.T) {
	var declineCalled bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/decline") {
			declineCalled = true
		}
		w.WriteHeader(404)
	}))
	t.Cleanup(srv.Close)

	p := &dcProvider{rc: newBearerRESTClient(srv.URL, "pat", srv.Client())}
	if err := p.DeclinePR(context.Background(), RepoRef{"PROJ", "repo"}, 7); err == nil {
		t.Fatal("expected error when version fetch fails")
	}
	if declineCalled {
		t.Errorf("decline POST must not be issued when version fetch fails")
	}
}

// TestDCMergePR proves MergePR performs a GET (to read "version") followed by
// the mutating POST /merge?version={n} using the value from the GET, and that
// Cloud-only merge fields (merge_strategy, close_source_branch) are NOT sent
// since DC ignores them.
func TestDCMergePR(t *testing.T) {
	var gotVersionGet bool
	var mergeMethod, mergePath, mergeQuery, mergeAuth string
	var mergeBody map[string]any
	var mergeCalled bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/pull-requests/7"):
			gotVersionGet = true
			w.WriteHeader(200)
			_, _ = io.WriteString(w, `{"id":7,"version":7,"title":"x","state":"OPEN","fromRef":{"displayId":"f"},"toRef":{"displayId":"develop"},"author":{"user":{"displayName":"Al"}}}`)
		case strings.HasSuffix(r.URL.Path, "/merge"):
			mergeCalled = true
			mergeMethod = r.Method
			mergePath = r.URL.Path
			mergeQuery = r.URL.RawQuery
			mergeAuth = r.Header.Get("Authorization")
			if raw, _ := io.ReadAll(r.Body); len(raw) > 0 {
				_ = json.Unmarshal(raw, &mergeBody)
			}
			w.WriteHeader(200)
			_, _ = io.WriteString(w, `{"id":7,"state":"MERGED","fromRef":{"displayId":"f"},"toRef":{"displayId":"develop"},"author":{"user":{"displayName":"Al"}}}`)
		default:
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(srv.Close)

	p := &dcProvider{rc: newBearerRESTClient(srv.URL, "pat", srv.Client())}
	pr, err := p.MergePR(context.Background(), RepoRef{"PROJ", "repo"}, 7, MergeOptions{Strategy: "squash", CloseSourceBranch: true})
	if err != nil {
		t.Fatalf("MergePR: %v", err)
	}
	if !gotVersionGet {
		t.Errorf("expected a version GET before the merge POST")
	}
	if !mergeCalled {
		t.Fatalf("expected a merge POST to be issued")
	}
	if mergeMethod != http.MethodPost || !strings.HasSuffix(mergePath, "/pull-requests/7/merge") {
		t.Errorf("merge request = %s %s", mergeMethod, mergePath)
	}
	if !strings.Contains(mergeQuery, "version=7") {
		t.Errorf("merge query = %q, want version=7 (sourced from GET, not hardcoded)", mergeQuery)
	}
	if _, ok := mergeBody["merge_strategy"]; ok {
		t.Errorf("merge_strategy should not be sent to DC, got body = %v", mergeBody)
	}
	if _, ok := mergeBody["close_source_branch"]; ok {
		t.Errorf("close_source_branch should not be sent to DC, got body = %v", mergeBody)
	}
	wantBearerAuth(t, mergeAuth, "pat")
	if pr.State != "MERGED" {
		t.Errorf("state = %q", pr.State)
	}
}

// TestDCMergePRVersionFetchFails proves that when the version-fetch GET
// fails, MergePR returns an error WITHOUT issuing the mutating merge POST.
func TestDCMergePRVersionFetchFails(t *testing.T) {
	var mergeCalled bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/merge") {
			mergeCalled = true
		}
		w.WriteHeader(404)
	}))
	t.Cleanup(srv.Close)

	p := &dcProvider{rc: newBearerRESTClient(srv.URL, "pat", srv.Client())}
	if _, err := p.MergePR(context.Background(), RepoRef{"PROJ", "repo"}, 7, MergeOptions{Strategy: "squash"}); err == nil {
		t.Fatal("expected error when version fetch fails")
	}
	if mergeCalled {
		t.Errorf("merge POST must not be issued when version fetch fails")
	}
}

func TestDCCreatePR(t *testing.T) {
	cap := &capture{}
	resp := `{"id":42,"title":"New","state":"OPEN","fromRef":{"displayId":"feature/x"},"toRef":{"displayId":"develop"},"author":{"user":{"displayName":"Me"}}}`
	srv := newServer(t, 201, resp, cap)
	p := &dcProvider{rc: newBearerRESTClient(srv.URL, "pat", srv.Client())}
	pr, err := p.CreatePR(context.Background(), RepoRef{"PROJ", "repo"}, NewPullRequest{Title: "New", Source: "feature/x", Destination: "develop", Description: "desc", Reviewers: []string{"bob"}})
	if err != nil {
		t.Fatalf("CreatePR: %v", err)
	}
	if cap.method != http.MethodPost || cap.path != "/rest/api/1.0/projects/PROJ/repos/repo/pull-requests" {
		t.Errorf("got %s %s", cap.method, cap.path)
	}
	wantBearerAuth(t, cap.auth, "pat")
	if cap.body["title"] != "New" {
		t.Errorf("title = %v", cap.body["title"])
	}
	fromRef, ok := cap.body["fromRef"].(map[string]any)
	if !ok || fromRef["id"] != "refs/heads/feature/x" {
		t.Errorf("fromRef = %v", fromRef)
	}
	toRef, ok := cap.body["toRef"].(map[string]any)
	if !ok || toRef["id"] != "refs/heads/develop" {
		t.Errorf("toRef = %v", toRef)
	}
	reviewers, ok := cap.body["reviewers"].([]any)
	if !ok || len(reviewers) != 1 {
		t.Fatalf("reviewers = %v", cap.body["reviewers"])
	}
	first, ok := reviewers[0].(map[string]any)
	if !ok {
		t.Fatalf("reviewers[0] = %v", reviewers[0])
	}
	user, ok := first["user"].(map[string]any)
	if !ok || user["name"] != "bob" {
		t.Errorf("reviewers[0].user = %v", first["user"])
	}
	if pr.ID != 42 {
		t.Errorf("id = %d", pr.ID)
	}
}

func TestDCCreateBranch(t *testing.T) {
	cap := &capture{}
	resp := `{"displayId":"feature/new","latestCommit":"def456"}`
	srv := newServer(t, 200, resp, cap)
	p := &dcProvider{rc: newBearerRESTClient(srv.URL, "pat", srv.Client())}
	b, err := p.CreateBranch(context.Background(), RepoRef{"PROJ", "repo"}, "feature/new", "develop")
	if err != nil {
		t.Fatalf("CreateBranch: %v", err)
	}
	if cap.method != http.MethodPost || cap.path != "/rest/api/1.0/projects/PROJ/repos/repo/branches" {
		t.Errorf("got %s %s", cap.method, cap.path)
	}
	wantBearerAuth(t, cap.auth, "pat")
	if cap.body["name"] != "feature/new" || cap.body["startPoint"] != "develop" {
		t.Errorf("body = %v", cap.body)
	}
	if b.Name != "feature/new" || b.Target != "def456" {
		t.Errorf("branch = %+v", b)
	}
}
