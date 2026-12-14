package subagent

import (
	"context"
	"iter"
	"strings"
	"testing"

	"github.com/luizrabelo/norma/llm"
	"github.com/luizrabelo/norma/permission"
	"github.com/luizrabelo/norma/tool"
)

// fakeProvider always answers with a fixed line of text and ends the turn.
type fakeProvider struct{ reply string }

func (f fakeProvider) Stream(_ context.Context, _ llm.CompletionRequest) iter.Seq2[llm.StreamEvent, error] {
	return func(yield func(llm.StreamEvent, error) bool) {
		yield(llm.StreamEvent{Type: llm.SETextDelta, Text: f.reply}, nil)
		yield(llm.StreamEvent{Type: llm.SEMessageDelta, StopReason: "end_turn"}, nil)
		yield(llm.StreamEvent{Type: llm.SEMessageStop}, nil)
	}
}

func (f fakeProvider) Complete(ctx context.Context, req llm.CompletionRequest) (llm.Message, string, llm.Usage, error) {
	acc := llm.NewAccumulator()
	for ev, err := range f.Stream(ctx, req) {
		if err != nil {
			return llm.Message{}, "", llm.Usage{}, err
		}
		acc.Add(ev)
	}
	return acc.Message(), acc.StopReason, acc.Usage, nil
}

func TestSubagentDispatch(t *testing.T) {
	agentTool := NewTool(Config{
		Provider:    fakeProvider{reply: "subagent answer"},
		ParentTools: tool.NewRegistry(tool.DefaultTools()...),
		Agents: map[string]Definition{
			"researcher": {Description: "researches", Prompt: []string{"You research."}, PermissionMode: permission.ModeBypass},
		},
	})
	res, err := agentTool.Call(context.Background(), []byte(`{"agent_type":"researcher","prompt":"find x"}`), &tool.ToolContext{})
	if err != nil {
		t.Fatalf("call: %v", err)
	}
	if !strings.Contains(res.Flatten(), "subagent answer") {
		t.Fatalf("subagent result: %q", res.Flatten())
	}
}

func TestUnknownAgentType(t *testing.T) {
	agentTool := NewTool(Config{Provider: fakeProvider{}, Agents: map[string]Definition{}})
	res, _ := agentTool.Call(context.Background(), []byte(`{"agent_type":"nope","prompt":"x"}`), &tool.ToolContext{})
	if !res.IsError {
		t.Fatal("expected error for unknown agent_type")
	}
}

func TestRecursionDepthGuard(t *testing.T) {
	agentTool := NewTool(Config{
		Provider: fakeProvider{reply: "x"},
		MaxDepth: 2,
		Agents:   map[string]Definition{"a": {Prompt: []string{"p"}, PermissionMode: permission.ModeBypass}},
	})
	// Simulate being already at max depth.
	ctx := context.WithValue(context.Background(), depthKey, 2)
	res, _ := agentTool.Call(ctx, []byte(`{"agent_type":"a","prompt":"x"}`), &tool.ToolContext{})
	if !res.IsError || !strings.Contains(res.Flatten(), "recursion depth") {
		t.Fatalf("expected depth guard, got %q", res.Flatten())
	}
}

// An unset definition mode inherits the parent's live mode (a plan-mode
// parent must not spawn an ask-mode child that can write); an explicit
// definition mode still wins; with neither, the explicit default applies.
func TestResolveModeInheritsParent(t *testing.T) {
	if got := resolveMode("", permission.ModePlan); got != permission.ModePlan {
		t.Fatalf("empty def + plan parent = %v, want plan", got)
	}
	if got := resolveMode(permission.ModeBypass, permission.ModePlan); got != permission.ModeBypass {
		t.Fatalf("explicit def should win, got %v", got)
	}
	if got := resolveMode("", ""); got != permission.ModeDefault {
		t.Fatalf("no modes anywhere = %v, want default", got)
	}
}
