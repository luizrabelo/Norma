package llm

import (
	"net/http"
	"testing"
)

func TestDefaultHTTPClientResponseHeaderTimeout(t *testing.T) {
	for _, proxy := range []string{"", "http://127.0.0.1:8080"} {
		c, err := defaultHTTPClient(proxy)
		if err != nil {
			t.Fatal(err)
		}
		tr, ok := c.Transport.(*http.Transport)
		if !ok {
			t.Fatalf("proxy %q: transport is %T, want *http.Transport", proxy, c.Transport)
		}
		if tr.ResponseHeaderTimeout != defaultResponseHeaderTimeout {
			t.Fatalf("proxy %q: ResponseHeaderTimeout = %v, want %v", proxy, tr.ResponseHeaderTimeout, defaultResponseHeaderTimeout)
		}
		if tr.ResponseHeaderTimeout == 0 {
			t.Fatal("ResponseHeaderTimeout must be bounded by default")
		}
	}
}
