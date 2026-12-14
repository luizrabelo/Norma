package transcript

import (
	"path/filepath"
	"strings"
	"testing"
)

// Hostile session/agent IDs must stay confined inside the store dir.
func TestPathIDsSanitized(t *testing.T) {
	s := NewStore(filepath.FromSlash("/tmp/store"))
	cases := []string{"../evil", "..\\evil", "/abs/path", "a/b", "..", ""}
	for _, id := range cases {
		p := s.MainPath(id)
		if !strings.HasPrefix(p, filepath.FromSlash("/tmp/store")+string(filepath.Separator)) {
			t.Fatalf("MainPath(%q) = %q escapes store", id, p)
		}
		if strings.Contains(p, "..") {
			t.Fatalf("MainPath(%q) = %q contains traversal", id, p)
		}
	}
	// Legitimate generated IDs pass through unchanged.
	if got := s.MainPath("sess-ABC_123"); !strings.HasSuffix(got, "sess-ABC_123.jsonl") {
		t.Fatalf("legit ID altered: %q", got)
	}
	ap := s.AgentPath("../../x", "../y")
	if strings.Contains(ap, "..") {
		t.Fatalf("AgentPath traversal survived: %q", ap)
	}
}
