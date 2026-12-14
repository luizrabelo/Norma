package memory

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/luizrabelo/norma/permission"
)

// Recording a persistent, auto-injected memory is a cross-session mutation:
// its permission verdict must be Ask (host approval), while recall stays
// allowed.
func TestRecordMemoryAsksRecallAllows(t *testing.T) {
	s := NewStore(t.TempDir())
	rec := RecordTool(s)
	dec := rec.CheckPermissions(context.Background(), json.RawMessage(`{"name":"x","content":"y"}`), permission.Context{Mode: permission.ModeDefault})
	if dec.Behavior != permission.Ask {
		t.Fatalf("RecordMemory verdict = %v, want ask", dec.Behavior)
	}
	dec = RecallTool(s).CheckPermissions(context.Background(), json.RawMessage(`{"query":"x"}`), permission.Context{Mode: permission.ModeDefault})
	if dec.Behavior != permission.Allow {
		t.Fatalf("RecallMemory verdict = %v, want allow", dec.Behavior)
	}
	if rec.IsReadOnly(json.RawMessage(`{}`)) {
		t.Fatal("RecordMemory must not be read-only")
	}
}
