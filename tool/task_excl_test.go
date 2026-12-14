package tool

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A pre-planted file at the predictable first output path (shared temp dir)
// must not be truncated or followed: Spawn allocates the next free name
// exclusively.
func TestSpawnExcludesPreplantedOutput(t *testing.T) {
	if BackgroundTasksDisabled() {
		t.Skip("background tasks disabled")
	}
	m, err := NewManager("excl-test")
	if err != nil {
		t.Fatal(err)
	}
	planted := filepath.Join(m.dir, "task_1.output")
	if err := os.WriteFile(planted, []byte("victim"), 0o644); err != nil {
		t.Fatal(err)
	}
	task, err := m.Spawn(SpawnSpec{Command: "echo hello"})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Kill(task.ID)
	// Assert before Cleanup, which removes the whole session dir.
	b, err := os.ReadFile(planted)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != "victim" {
		t.Fatalf("pre-planted file was modified: %q", b)
	}
	if task.OutputPath == planted {
		t.Fatalf("spawn reused the pre-planted path %s", planted)
	}
	if !strings.HasSuffix(task.OutputPath, ".output") {
		t.Fatalf("unexpected output path %q", task.OutputPath)
	}
	m.Cleanup()
}
