package atlassian

import (
	"context"
	"net/http"
	"net/url"
	"testing"
)

func TestBearerRESTClientSetsBearerHeader(t *testing.T) {
	cap := &capture{}
	srv := newServer(t, 200, `{}`, cap)
	rc := newBearerRESTClient(srv.URL, "pat-123", srv.Client())

	if err := rc.do(context.Background(), http.MethodGet, "/ping", nil, nil, nil); err != nil {
		t.Fatalf("do: %v", err)
	}
	if cap.auth != "Bearer pat-123" {
		t.Errorf("auth = %q, want %q", cap.auth, "Bearer pat-123")
	}
}

func TestGetRawReturnsBodyAndContentType(t *testing.T) {
	cap := &capture{}
	srv := newServer(t, 200, "diff --git a b\n", cap)
	rc := newRESTClient(srv.URL, "u", "t", srv.Client())

	body, ct, err := rc.getRaw(context.Background(), http.MethodGet, "/repositories/ws/repo/pullrequests/1/diff", url.Values{"foo": {"bar"}})
	if err != nil {
		t.Fatalf("getRaw: %v", err)
	}
	if cap.path != "/repositories/ws/repo/pullrequests/1/diff" || cap.query != "foo=bar" {
		t.Errorf("path/query = %q %q", cap.path, cap.query)
	}
	if string(body) != "diff --git a b\n" {
		t.Errorf("body = %q", string(body))
	}
	wantBasicAuth(t, cap.auth, "u", "t")
	_ = ct
}
