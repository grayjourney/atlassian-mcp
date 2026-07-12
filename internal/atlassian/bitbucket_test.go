package atlassian

import (
	"context"
	"net/http"
	"testing"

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
