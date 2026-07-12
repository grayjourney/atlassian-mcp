package atlassian

import (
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
