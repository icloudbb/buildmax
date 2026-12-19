package agentapp

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/icloudbb/buildmax/internal/core/llm"
)

// A workspace hook that blocks a Bash call leaves the trace a reader needs:
// that each configured hook ran, what it decided or why it failed, and that
// the hook, not the policy or the user, denied the call. The hook that fails
// open does not stop the run.
func TestAgentApp_TraceRecordsHookRunsAndTheirDenial(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("hook commands are sh syntax")
	}
	home := t.TempDir()
	t.Setenv("BUILDMAX_HOME", home)
	settings := "log_level: error\nmodels:\n  - model: stub\n    name: stub\n    api_key: x\n"
	if err := os.WriteFile(filepath.Join(home, "settings.yaml"), []byte(settings), 0o644); err != nil {
		t.Fatal(err)
	}
	ws := t.TempDir()
	if err := os.MkdirAll(filepath.Join(ws, ".buildmax"), 0o755); err != nil {
		t.Fatal(err)
	}
	hooks := `
user_prompt_submit:
  - command: "true"
pre_tool_use:
  - matcher: "^Bash$"
    command: "echo broken 1>&2; exit 3"
  - matcher: "^Bash$"
    command: "echo 'not with Bearer secrettoken123456' 1>&2; exit 2"
`
	if err := os.WriteFile(filepath.Join(ws, ".buildmax", "hooks.yaml"), []byte(hooks), 0o644); err != nil {
		t.Fatal(err)
	}
	app, err := NewAgentApp(AppConfig{WorkspaceDir: ws})
	if err != nil {
		t.Fatalf("NewAgentApp: %v", err)
	}
	t.Cleanup(func() { _ = app.Close() })
	app.policy = traceAllowPolicy{}
	app.llmClients.clients["stub"] = &traceScriptClient{completions: []llm.Completion{
		{ToolCalls: []llm.ToolCall{{ID: "call_bash", Name: "Bash", Arguments: `{"command":"echo hi"}`}}},
		{Content: "done"},
	}}

	sess, err := app.OpenSession("")
	if err != nil {
		t.Fatalf("OpenSession: %v", err)
	}
	defer app.CloseSession(sess)
	result, err := app.RunPrompt(context.Background(), sess, "run it", RunPromptOpts{})
	if err != nil {
		t.Fatalf("RunPrompt: %v", err)
	}
	if result.Reply != "done" {
		t.Fatalf("Reply = %q, want the run to finish after the denial", result.Reply)
	}

	var prompt, failed, blocked, denied map[string]any
	for _, rec := range readTrace(t, sess.ID(), result.TraceID) {
		switch {
		case rec["type"] == "hook_run" && rec["hook_event"] == "UserPromptSubmit":
			prompt = rec
		case rec["type"] == "hook_run" && rec["hook_event"] == "PreToolUse" && rec["error"] != nil:
			failed = rec
		case rec["type"] == "hook_run" && rec["hook_event"] == "PreToolUse" && rec["decision"] == "block":
			blocked = rec
		case rec["type"] == "tool_denied":
			denied = rec
		}
	}
	if prompt == nil || prompt["decision"] != "allow" || prompt["hook"] != "true" {
		t.Errorf("UserPromptSubmit hook run = %v, want an allow by the configured command", prompt)
	}
	if failed == nil || !strings.Contains(failed["error"].(string), "exited with code 3") || failed["decision"] != nil {
		t.Errorf("failed hook run = %v, want its error and no decision", failed)
	}
	if blocked == nil || blocked["tool"] != "Bash" || blocked["tool_call_id"] != "call_bash" || blocked["hook_type"] != "command" {
		t.Fatalf("blocking hook run = %v", blocked)
	}
	if reason, _ := blocked["reason"].(string); reason == "" || strings.Contains(reason, "secrettoken123456") {
		t.Errorf("blocking hook reason = %q, want it present and redacted", reason)
	}
	if denied == nil || denied["deny_reason"] != "hook" || denied["tool"] != "Bash" {
		t.Errorf("tool_denied = %v, want the hook as its source", denied)
	}
}
