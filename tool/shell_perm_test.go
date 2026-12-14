package tool

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/luizrabelo/norma/permission"
)

// shell_open executes an arbitrary interactive program and shell_send drives
// it, so both must Ask. The read/close/list control operations auto-allow.
func TestShellToolsPermissionVerdicts(t *testing.T) {
	ctx := permission.Context{Mode: permission.ModeDefault}
	ask := map[string]CoreTool{"shell_open": NewShellOpen(), "shell_send": NewShellSend()}
	for name, tl := range ask {
		dec := tl.CheckPermissions(context.Background(), json.RawMessage(`{}`), ctx)
		if dec.Behavior != permission.Ask {
			t.Fatalf("%s verdict = %v, want ask", name, dec.Behavior)
		}
	}
	auto := map[string]CoreTool{"shell_read": NewShellRead(), "shell_close": NewShellClose(), "shell_list": NewShellList()}
	for name, tl := range auto {
		dec := tl.CheckPermissions(context.Background(), json.RawMessage(`{}`), ctx)
		if dec.Behavior != permission.Allow {
			t.Fatalf("%s verdict = %v, want allow", name, dec.Behavior)
		}
	}
}
