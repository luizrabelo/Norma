package tool

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/luizrabelo/norma/permission"
)

// echoTool is a trivial deferred tool that echoes its "msg" param.
func echoTool() CoreTool {
	return Build(Spec{
		Name:        "echo",
		Description: "Echoes the msg parameter back.",
		Schema: map[string]any{
			"type":       "object",
			"properties": map[string]any{"msg": map[string]any{"type": "string"}},
			"required":   []any{"msg"},
		},
		Run: func(_ context.Context, in json.RawMessage, _ *ToolContext) (Result, error) {
			var a struct {
				Msg string `json:"msg"`
			}
			_ = json.Unmarshal(in, &a)
			return Text("echo:" + a.Msg), nil
		},
	})
}

func TestUnlockSet(t *testing.T) {
	s := NewUnlockSet("a", "b")
	if !s.Has("a") || !s.Has("b") || s.Has("c") {
		t.Fatalf("seed wrong: %v", s.List())
	}
	s.Add("c")
	if !s.Has("c") {
		t.Fatal("Add failed")
	}
	if got := s.List(); len(got) != 3 || got[0] != "a" || got[2] != "c" {
		t.Fatalf("List not sorted/complete: %v", got)
	}
}

func TestRenderDeferredToolsBlock(t *testing.T) {
	if RenderDeferredToolsBlock(nil) != "" {
		t.Fatal("empty names should render empty")
	}
	out := RenderDeferredToolsBlock([]string{"mcp__b__y", "mcp__a__x"})
	if !strings.Contains(out, "<available-deferred-tools>") ||
		!strings.Contains(out, "mcp__a__x") || !strings.Contains(out, "mcp__b__y") ||
		!strings.Contains(out, ExecuteExtraToolName) {
		t.Fatalf("block missing parts:\n%s", out)
	}
	// sorted: a before b
	if strings.Index(out, "mcp__a__x") > strings.Index(out, "mcp__b__y") {
		t.Fatal("names not sorted")
	}
}

func TestSearchExtraTools(t *testing.T) {
	reg := NewRegistry(echoTool())
	search := NewSearchExtraTools(reg, []string{"echo"})

	// exact select
	r, _ := search.Call(context.Background(), json.RawMessage(`{"query":"select:echo"}`), nil)
	txt := r.Content[0].Text
	if !strings.Contains(txt, "## echo") || !strings.Contains(txt, "params schema") {
		t.Fatalf("select:echo missing schema:\n%s", txt)
	}
	// keyword
	r, _ = search.Call(context.Background(), json.RawMessage(`{"query":"echoes"}`), nil)
	if !strings.Contains(r.Content[0].Text, "## echo") {
		t.Fatalf("keyword search failed:\n%s", r.Content[0].Text)
	}
	// non-deferred name → not found (registry has it but it is not in deferred list)
	reg2 := NewRegistry(echoTool())
	search2 := NewSearchExtraTools(reg2, []string{"other"})
	r, _ = search2.Call(context.Background(), json.RawMessage(`{"query":"select:echo"}`), nil)
	if !strings.Contains(r.Content[0].Text, "No matching") {
		t.Fatalf("non-deferred should not surface:\n%s", r.Content[0].Text)
	}
}

func TestExecuteExtraTool(t *testing.T) {
	reg := NewRegistry(echoTool())
	unlock := NewUnlockSet("echo")
	exec := NewExecuteExtraTool(reg, unlock)

	// unlocked → runs
	r, _ := exec.Call(context.Background(), json.RawMessage(`{"tool_name":"echo","params":{"msg":"hi"}}`), nil)
	if r.IsError || r.Content[0].Text != "echo:hi" {
		t.Fatalf("expected echo:hi, got %+v", r)
	}

	// locked → rejected
	locked := NewExecuteExtraTool(reg, NewUnlockSet())
	r, _ = locked.Call(context.Background(), json.RawMessage(`{"tool_name":"echo","params":{"msg":"hi"}}`), nil)
	if !r.IsError || !strings.Contains(r.Content[0].Text, "not unlocked") {
		t.Fatalf("locked tool should be rejected, got %+v", r)
	}

	// unknown tool
	r, _ = exec.Call(context.Background(), json.RawMessage(`{"tool_name":"nope","params":{}}`), nil)
	if !r.IsError || !strings.Contains(r.Content[0].Text, "unknown tool") {
		t.Fatalf("unknown tool should error, got %+v", r)
	}

	// invalid params (missing required msg) → schema validation error
	r, _ = exec.Call(context.Background(), json.RawMessage(`{"tool_name":"echo","params":{}}`), nil)
	if !r.IsError || !strings.Contains(r.Content[0].Text, "invalid params") {
		t.Fatalf("invalid params should error, got %+v", r)
	}

	// nil unlock set → fail-closed (nothing callable)
	noGate := NewExecuteExtraTool(reg, nil)
	r, _ = noGate.Call(context.Background(), json.RawMessage(`{"tool_name":"echo","params":{"msg":"hi"}}`), nil)
	if !r.IsError || !strings.Contains(r.Content[0].Text, "not unlocked") {
		t.Fatalf("nil unlock set should reject everything, got %+v", r)
	}
}

// gatedTool asks for approval (like Bash/WebFetch) and is not read-only.
func gatedTool() CoreTool {
	return Build(Spec{
		Name:        "gated",
		Description: "A tool that requires approval.",
		Schema: map[string]any{
			"type":       "object",
			"properties": map[string]any{"msg": map[string]any{"type": "string"}},
			"required":   []any{"msg"},
		},
		Permissions: func(context.Context, json.RawMessage, permission.Context) permission.Decision {
			return permission.AskUser("gated?")
		},
		Run: func(_ context.Context, in json.RawMessage, _ *ToolContext) (Result, error) {
			var a struct {
				Msg string `json:"msg"`
			}
			_ = json.Unmarshal(in, &a)
			return Text("gated:" + a.Msg), nil
		},
	})
}

func TestExecuteExtraToolInnerPermission(t *testing.T) {
	reg := NewRegistry(gatedTool(), echoTool())
	exec := NewExecuteExtraTool(reg, NewUnlockSet("gated", "echo"))
	call := json.RawMessage(`{"tool_name":"gated","params":{"msg":"hi"}}`)

	// Default mode + asking inner + no approval callback → denied by inner evaluation.
	tc := &ToolContext{PermContext: &permission.Context{Mode: permission.ModeDefault}}
	r, _ := exec.Call(context.Background(), call, tc)
	if !r.IsError || !strings.Contains(r.Content[0].Text, "not permitted") {
		t.Fatalf("inner AskUser without callback should deny, got %+v", r)
	}

	// Approval callback approves the inner tool → runs.
	tc.CanUseTool = func(_ context.Context, _ string, _ json.RawMessage, _ permission.Context) permission.Decision {
		return permission.Allowed()
	}
	r, _ = exec.Call(context.Background(), call, tc)
	if r.IsError || r.Content[0].Text != "gated:hi" {
		t.Fatalf("approved inner call should run, got %+v", r)
	}

	// Host deny rule on the inner name beats bypass mode.
	tc2 := &ToolContext{PermContext: &permission.Context{Mode: permission.ModeBypass, Disallowed: []string{"gated"}}}
	r, _ = exec.Call(context.Background(), call, tc2)
	if !r.IsError || !strings.Contains(r.Content[0].Text, "not permitted") {
		t.Fatalf("inner deny rule should deny even in bypass, got %+v", r)
	}

	// Plan mode denies the mutating inner tool; wrapper ReadOnly delegates.
	tc3 := &ToolContext{PermContext: &permission.Context{Mode: permission.ModePlan}}
	r, _ = exec.Call(context.Background(), call, tc3)
	if !r.IsError {
		t.Fatalf("plan mode should deny mutating inner tool, got %+v", r)
	}
	if exec.IsReadOnly(call) {
		t.Fatalf("wrapper IsReadOnly must delegate to the inner tool (false expected)")
	}
}
