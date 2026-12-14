package skill

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeSkill(t *testing.T, dir, sub, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, sub), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, sub, "SKILL.md"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// Two skills with the same name in one directory are a hard error, not a
// silent shadow of the first by the second.
func TestLoadDirDuplicateNameRejected(t *testing.T) {
	dir := t.TempDir()
	writeSkill(t, dir, "a", "---\nname: dup\ndescription: one\n---\nbody a\n")
	writeSkill(t, dir, "b", "---\nname: dup\ndescription: two\n---\nbody b\n")
	if _, err := LoadDir(dir); err == nil || !strings.Contains(err.Error(), "duplicate") {
		t.Fatalf("expected duplicate error, got %v", err)
	}
}

func TestLoadDirOversizedRejected(t *testing.T) {
	dir := t.TempDir()
	writeSkill(t, dir, "big", "---\nname: big\ndescription: b\n---\n"+strings.Repeat("x", maxSkillFileBytes))
	if _, err := LoadDir(dir); err == nil {
		t.Fatal("expected oversized error")
	}
}
