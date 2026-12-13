// Package permission is the agent's safety boundary. It models tool-call
// decisions (allow / deny / ask), six permission modes, allow/deny rule lists
// with deny-priority, and a host-provided interactive callback. The four-stage
// pipeline in Evaluate combines a tool's own CheckPermissions verdict with
// policy and mode to produce a final decision.
package permission

import (
	"context"
	"encoding/json"
	"strings"
)

// Behavior is the kind of a permission decision.
type Behavior string

const (
	Allow Behavior = "allow"
	Deny  Behavior = "deny"
	Ask   Behavior = "ask"
)

// Update is a persistence suggestion ("always allow this") surfaced to the host
// (FR-05.6).
type Update struct {
	Type string `json:"type"` // e.g. "addAllowRule"
	Rule string `json:"rule"` // e.g. "Bash(git:*)"
}

// Decision is the outcome of a permission check.
type Decision struct {
	Behavior     Behavior
	UpdatedInput json.RawMessage // optional rewritten input (e.g. stripped flag)
	Message      string          // reason, shown to model on deny / to user on ask
	Suggestions  []Update        // optional "always allow" suggestions
}

// Allowed / Denied / AskUser build common decisions.
func Allowed() Decision          { return Decision{Behavior: Allow} }
func Denied(msg string) Decision { return Decision{Behavior: Deny, Message: msg} }
func AskUser(msg string) Decision {
	return Decision{Behavior: Ask, Message: msg}
}

// Mode is a permission mode (FR-05.4).
type Mode string

const (
	ModeDefault     Mode = "default"           // ask for non-read-only unless a rule allows
	ModeAcceptEdits Mode = "acceptEdits"       // auto-allow file edits/writes
	ModeBypass      Mode = "bypassPermissions" // allow everything (except deny rules)
	ModePlan        Mode = "plan"              // read-only only
	ModeDontAsk     Mode = "dontAsk"           // never prompt; rules + read-only only
	ModeAuto        Mode = "auto"              // like dontAsk but allows tool's own allow verdict
)

// Context is passed to a tool's CheckPermissions and the interactive callback.
type Context struct {
	Mode       Mode
	WorkingDir string
	Allowed    []string
	Disallowed []string
}

// CanUseTool is the host's interactive approval callback (CLI prompt, GUI, or
// automated policy). It is consulted only when the pipeline reaches the "ask"
// stage (FR-05.1, C-02).
type CanUseTool func(ctx context.Context, toolName string, input json.RawMessage, pc Context) Decision

// editTools are auto-allowed under ModeAcceptEdits.
var editTools = map[string]bool{"Write": true, "Edit": true, "NotebookEdit": true}

// Request bundles everything Evaluate needs without importing the tool package.
type Request struct {
	ToolName     string
	Input        json.RawMessage
	IsReadOnly   bool
	ToolDecision Decision // verdict from the tool's own CheckPermissions
	Ctx          Context
	Ask          CanUseTool
}

// Evaluate runs the four-stage pipeline (FR-05.3) and returns the final
// decision. Order encodes deny-priority (FR-05.5): an explicit deny rule wins
// over every mode, including bypass.
func Evaluate(ctx context.Context, req Request) Decision {
	// Stage 1 — deny rules (absolute priority).
	if matchRule(req.Ctx.Disallowed, req.ToolName, req.Input) {
		return Denied("denied: tool '" + req.ToolName + "' is disallowed by policy")
	}
	// A tool that hard-denies (e.g. failed self-validation) is also absolute.
	if req.ToolDecision.Behavior == Deny {
		return req.ToolDecision
	}

	// Stage 2 — mode short-circuits.
	switch req.Ctx.Mode {
	case ModeBypass:
		return Allowed()
	case ModePlan:
		if !req.IsReadOnly {
			return Denied("denied: plan mode permits read-only tools only")
		}
		return Allowed()
	}

	// Stage 3 — allow rules and mode-based auto-allows.
	if matchRule(req.Ctx.Allowed, req.ToolName, req.Input) {
		return Allowed()
	}
	if req.Ctx.Mode == ModeAcceptEdits && editTools[req.ToolName] {
		return Allowed()
	}
	if req.IsReadOnly {
		return Allowed()
	}
	if req.ToolDecision.Behavior == Allow {
		return req.ToolDecision
	}

	// Stage 4 — interactive confirmation (only if mode permits prompting).
	switch req.Ctx.Mode {
	case ModeDontAsk:
		return Denied("denied: '" + req.ToolName + "' requires approval but mode is dontAsk")
	case ModeAuto:
		return Denied("denied: '" + req.ToolName + "' not permitted by rules in auto mode")
	}
	if req.Ask != nil {
		d := req.Ask(ctx, req.ToolName, req.Input, req.Ctx)
		if d.Behavior == "" {
			return Denied("denied by approval callback")
		}
		return d
	}
	return Denied("denied: no approval handler configured for '" + req.ToolName + "'")
}

// matchRule reports whether a call to toolName with the given input matches
// any rule. A rule is "*", a bare tool name, or "Name(spec)" where spec
// constrains the textual content of the call (see matchContentSpec). A
// content-bearing rule matches only when the spec actually matches the input
// content: it never degrades to a bare name match (fail-closed).
func matchRule(rules []string, toolName string, input json.RawMessage) bool {
	var text string
	textOK := false
	for _, r := range rules {
		r = strings.TrimSpace(r)
		if r == "*" || r == toolName {
			return true
		}
		i := strings.IndexByte(r, '(')
		if i <= 0 || !strings.HasSuffix(r, ")") || r[:i] != toolName {
			continue
		}
		spec := strings.TrimSpace(r[i+1 : len(r)-1])
		if spec == "" {
			return true // "Name()" is a bare name rule
		}
		if !textOK {
			text, textOK = inputText(input)
		}
		if textOK && matchContentSpec(spec, text) {
			return true
		}
	}
	return false
}

// inputText extracts the textual payload of a tool call for content matching:
// the first string field among the conventional names tools use for their
// main text argument ("command" for Bash, "path"/"file_path" for file tools,
// etc.). ok=false when the input carries no such field.
func inputText(input json.RawMessage) (text string, ok bool) {
	if len(input) == 0 {
		return "", false
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(input, &obj); err != nil {
		return "", false
	}
	for _, field := range []string{"command", "cmd", "text", "prompt", "query", "path", "file_path", "filePath", "url", "pattern"} {
		raw, present := obj[field]
		if !present {
			continue
		}
		var s string
		if err := json.Unmarshal(raw, &s); err == nil {
			return s, true
		}
	}
	return "", false
}

// matchContentSpec matches a rule content spec against the call text.
// Supported forms: "*" (any), "prefix:*" (text equals prefix or starts with
// prefix followed by a space/tab, so "git:*" does not match "gitx …"), and
// glob patterns where "*" matches any (possibly empty) run of characters.
func matchContentSpec(spec, text string) bool {
	if spec == "*" {
		return true
	}
	if strings.HasSuffix(spec, ":*") {
		p := spec[:len(spec)-2]
		return text == p || strings.HasPrefix(text, p+" ") || strings.HasPrefix(text, p+"\t")
	}
	return globMatch(spec, text)
}

// globMatch reports whether text matches pattern, where '*' is the only
// wildcard (any run of characters, including empty). All other bytes are
// literal. Byte-wise; specs and call texts are short.
func globMatch(pattern, text string) bool {
	for {
		if pattern == "" {
			return text == ""
		}
		if pattern[0] != '*' {
			if text == "" || text[0] != pattern[0] {
				return false
			}
			return globMatch(pattern[1:], text[1:])
		}
		pattern = pattern[1:]
		// Collapse consecutive stars.
		for len(pattern) > 0 && pattern[0] == '*' {
			pattern = pattern[1:]
		}
		if pattern == "" {
			return true
		}
		for i := 0; i <= len(text); i++ {
			if globMatch(pattern, text[i:]) {
				return true
			}
		}
		return false
	}
}
