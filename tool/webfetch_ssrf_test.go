package tool

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
)

func TestIPBlocked(t *testing.T) {
	blocked := []string{"127.0.0.1", "10.0.0.5", "192.168.1.1", "172.16.0.1", "169.254.1.1", "::1", "fe80::1", "fc00::1", "fd00::1", "0.0.0.0", "224.0.0.1"}
	for _, s := range blocked {
		if !ipBlocked(netip.MustParseAddr(s)) {
			t.Fatalf("%s should be blocked", s)
		}
	}
	allowed := []string{"8.8.8.8", "1.1.1.1", "93.184.216.34", "2606:4700:4700::1111"}
	for _, s := range allowed {
		if ipBlocked(netip.MustParseAddr(s)) {
			t.Fatalf("%s should be allowed", s)
		}
	}
}

func TestValidateFetchURL(t *testing.T) {
	bad := []string{
		"ftp://example.com/",
		"https://user:pass@example.com/",
		"http://127.0.0.1/admin",
		"http://[::1]/",
		"https://localhost:8080/",
		"https://svc.localhost/",
		"http://10.1.2.3/",
		"http://169.254.169.254/latest/meta-data/",
		"not-a-url",
	}
	for _, u := range bad {
		if _, err := validateFetchURL(u); err == nil {
			t.Fatalf("%q should be rejected", u)
		}
	}
	good := []string{"https://example.com/docs", "http://8.8.8.8/x", "https://sub.example.com:8443/a?b=c"}
	for _, u := range good {
		if _, err := validateFetchURL(u); err != nil {
			t.Fatalf("%q should be accepted: %v", u, err)
		}
	}
}

func TestRedirectDowngradeBlocked(t *testing.T) {
	policy := guardedRedirectPolicy(false)
	viaReq, _ := http.NewRequest(http.MethodGet, "https://example.com/start", nil)
	req, _ := http.NewRequest(http.MethodGet, "http://example.com/next", nil)
	if err := policy(req, []*http.Request{viaReq}); err == nil {
		t.Fatal("https->http downgrade redirect must be blocked")
	}
	req2, _ := http.NewRequest(http.MethodGet, "https://127.0.0.1/evil", nil)
	if err := policy(req2, []*http.Request{viaReq}); err == nil {
		t.Fatal("redirect to loopback literal must be blocked")
	}
}

func TestWebFetchSSRFIntegration(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("hello"))
	}))
	defer srv.Close()

	// Guarded (default): loopback test server URL is rejected before dialing.
	guarded := NewWebFetch(WebFetchConfig{})
	in, _ := json.Marshal(map[string]any{"url": srv.URL})
	res, _ := guarded.Call(context.Background(), in, toolContextForTest())
	if !res.IsError {
		t.Fatalf("guarded fetch to loopback should fail, got %+v", res.Content)
	}

	// Explicit opt-out for intranet targets: the same fetch succeeds.
	open := NewWebFetch(WebFetchConfig{AllowPrivateIPs: true})
	res, _ = open.Call(context.Background(), in, toolContextForTest())
	if res.IsError || !strings.Contains(res.Content[0].Text, "hello") {
		t.Fatalf("opt-out fetch should succeed, got %+v", res.Content)
	}
}

func toolContextForTest() *ToolContext { return &ToolContext{} }
