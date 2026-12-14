package permission

import (
	"context"
	"encoding/json"
	"testing"
)

func eval(req Request) Behavior {
	return Evaluate(context.Background(), req).Behavior
}

func TestDenyPriorityOverBypass(t *testing.T) {
	req := Request{ToolName: "Bash", Ctx: Context{Mode: ModeBypass, Disallowed: []string{"Bash"}}}
	if b := eval(req); b != Deny {
		t.Fatalf("deny must beat bypass, got %v", b)
	}
}

func TestReadOnlyAutoAllow(t *testing.T) {
	if b := eval(Request{ToolName: "Read", IsReadOnly: true, Ctx: Context{Mode: ModeDefault}}); b != Allow {
		t.Fatalf("read-only should allow, got %v", b)
	}
}

func TestPlanModeDeniesWrites(t *testing.T) {
	if b := eval(Request{ToolName: "Write", IsReadOnly: false, Ctx: Context{Mode: ModePlan}}); b != Deny {
		t.Fatalf("plan mode should deny writes, got %v", b)
	}
}

func TestAcceptEditsAllowsEdit(t *testing.T) {
	if b := eval(Request{ToolName: "Edit", Ctx: Context{Mode: ModeAcceptEdits}}); b != Allow {
		t.Fatalf("acceptEdits should allow Edit, got %v", b)
	}
}

func TestAskReachesCallback(t *testing.T) {
	called := false
	req := Request{
		ToolName: "Bash", IsReadOnly: false,
		ToolDecision: AskUser("?"),
		Ctx:          Context{Mode: ModeDefault},
		Ask: func(_ context.Context, _ string, _ json.RawMessage, _ Context) Decision {
			called = true
			return Allowed()
		},
	}
	if b := eval(req); b != Allow || !called {
		t.Fatalf("ask callback not honored: b=%v called=%v", b, called)
	}
}

func TestAllowRuleMatchesParenForm(t *testing.T) {
	// A content-bearing allow rule must fail closed: it only allows when the
	// spec matches the call content, never on the tool name alone.
	cases := []struct {
		input json.RawMessage
		want  Behavior
	}{
		{json.RawMessage(`{"command":"git status"}`), Allow},
		{json.RawMessage(`{"command":"git"}`), Allow},
		{json.RawMessage(`{"command":"git\tlog"}`), Allow},
		{json.RawMessage(`{"command":"gitx status"}`), Deny}, // no Ask callback: falls through to deny
		{json.RawMessage(`{"command":"rm -rf /"}`), Deny},
		{nil, Deny}, // no input: content rule cannot match
		{json.RawMessage(`{"other":1}`), Deny},
	}
	for _, tc := range cases {
		req := Request{ToolName: "Bash", Input: tc.input, Ctx: Context{Mode: ModeDefault, Allowed: []string{"Bash(git:*)"}}}
		if b := eval(req); b != tc.want {
			t.Fatalf("input %s: got %v, want %v", tc.input, b, tc.want)
		}
	}
}

func TestAllowRuleGlobSpec(t *testing.T) {
	req := Request{ToolName: "Bash", Input: json.RawMessage(`{"command":"npm test -- --watch"}`),
		Ctx: Context{Mode: ModeDefault, Allowed: []string{"Bash(npm test*)"}}}
	if b := eval(req); b != Allow {
		t.Fatalf("glob allow rule should match, got %v", b)
	}
	req.Input = json.RawMessage(`{"command":"npmx test"}`)
	if b := eval(req); b == Allow {
		t.Fatalf("glob allow rule must not match unrelated command")
	}
}

func TestDenyRuleContentMatches(t *testing.T) {
	req := Request{ToolName: "Bash", Input: json.RawMessage(`{"command":"rm -rf /tmp/x"}`),
		Ctx: Context{Mode: ModeBypass, Disallowed: []string{"Bash(rm:*)"}}}
	if b := eval(req); b != Deny {
		t.Fatalf("content deny rule must beat bypass, got %v", b)
	}
	req.Input = json.RawMessage(`{"command":"git status"}`)
	if b := eval(req); b != Allow {
		t.Fatalf("non-matching deny spec must not deny, got %v", b)
	}
}
