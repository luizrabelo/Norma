package plan

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/luizrabelo/norma/tool"
)

// A nil Approver must fail closed: ExitPlanMode refuses to leave plan mode
// instead of auto-approving.
func TestExitPlanModeNilApproverRefuses(t *testing.T) {
	c := NewController("", "")
	c.Enter()
	exit := ExitTool(c, nil)
	res, err := exit.Call(context.Background(), json.RawMessage(`{"plan":"do things"}`), &tool.ToolContext{})
	if err != nil {
		t.Fatal(err)
	}
	if !res.IsError || !c.InPlan() {
		t.Fatalf("nil approver must keep plan mode, got %+v inPlan=%v", res, c.InPlan())
	}
}

// An approver that approves exits plan mode into the target mode.
func TestExitPlanModeApproverApproves(t *testing.T) {
	c := NewController("", "")
	c.Enter()
	exit := ExitTool(c, func(_ context.Context, plan string) (bool, string) {
		return plan == "do things", "revise"
	})
	res, err := exit.Call(context.Background(), json.RawMessage(`{"plan":"do things"}`), &tool.ToolContext{})
	if err != nil {
		t.Fatal(err)
	}
	if res.IsError || c.InPlan() {
		t.Fatalf("approved plan should exit plan mode, got %+v inPlan=%v", res, c.InPlan())
	}
}

// Oversized plans are refused before reaching the approver.
func TestExitPlanModeOversizedPlanRefused(t *testing.T) {
	c := NewController("", "")
	c.Enter()
	called := false
	exit := ExitTool(c, func(context.Context, string) (bool, string) {
		called = true
		return true, ""
	})
	big := strings.Repeat("x", maxPlanBytes+1)
	in, _ := json.Marshal(map[string]string{"plan": big})
	res, err := exit.Call(context.Background(), in, &tool.ToolContext{})
	if err != nil {
		t.Fatal(err)
	}
	if !res.IsError || called || !c.InPlan() {
		t.Fatalf("oversized plan must be refused pre-approval, got %+v called=%v inPlan=%v", res, called, c.InPlan())
	}
}
