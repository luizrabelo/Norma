package tool

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func callTool(t *testing.T, tl CoreTool, dir string, in map[string]any) Result {
	t.Helper()
	raw, _ := json.Marshal(in)
	res, err := tl.Call(context.Background(), raw, &ToolContext{WorkingDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// A file over the size cap must be refused by Stat before any read (sparse
// file: no real I/O cost).
func TestReadRefusesOversized(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "big.txt")
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(maxFileBytes + 1); err != nil {
		t.Fatal(err)
	}
	f.Close()
	res := callTool(t, NewRead(), dir, map[string]any{"file_path": p})
	if !res.IsError || !strings.Contains(res.Content[0].Text, "over the") {
		t.Fatalf("oversized read should be refused by size, got %+v", res.Content)
	}
}

// Write refuses oversized content; Edit preserves the existing file's mode
// and leaves no temp files behind.
func TestWriteAtomicAndModePreserved(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "a.txt")
	if err := os.WriteFile(p, []byte("hello world"), 0o600); err != nil {
		t.Fatal(err)
	}
	res := callTool(t, NewEdit(), dir, map[string]any{"file_path": p, "old_string": "world", "new_string": "there"})
	if res.IsError {
		t.Fatalf("edit failed: %+v", res.Content)
	}
	b, _ := os.ReadFile(p)
	if string(b) != "hello there" {
		t.Fatalf("content = %q", b)
	}
	// Mode preservation is relative (Windows reports coarse modes): the mode
	// after the edit must equal the mode before it.
	before, _ := os.Stat(p)
	res2 := callTool(t, NewEdit(), dir, map[string]any{"file_path": p, "old_string": "there", "new_string": "again"})
	if res2.IsError {
		t.Fatalf("second edit failed: %+v", res2.Content)
	}
	after, _ := os.Stat(p)
	if after.Mode().Perm() != before.Mode().Perm() {
		t.Fatalf("mode changed %v -> %v across atomic rewrite", before.Mode().Perm(), after.Mode().Perm())
	}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".norma-write-") {
			t.Fatalf("temp file left behind: %s", e.Name())
		}
	}
	// Oversized write refused.
	big := strings.Repeat("x", maxFileBytes+1)
	res = callTool(t, NewWrite(), dir, map[string]any{"file_path": filepath.Join(dir, "big.txt"), "content": big})
	if !res.IsError {
		t.Fatalf("oversized write should be refused, got %+v", res.Content)
	}
}
