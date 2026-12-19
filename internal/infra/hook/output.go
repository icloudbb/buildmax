package hook

import (
	"bytes"
	"encoding/json"
	"fmt"
	"time"

	"github.com/icloudbb/buildmax/internal/core/agent"
	corehook "github.com/icloudbb/buildmax/internal/core/hook"
)

// parseHookOutput tries to decode an agent.HookOutput from a hook's textual
// response. Returns (output, true) when the body looks like a JSON object
// that includes the "decision" or "reason" key; otherwise (zero, false).
// Used by every driver whose response channel carries text (command stdout,
// HTTP body, MCP tool text, prompt completion).
func parseHookOutput(b []byte) (agent.HookOutput, bool) {
	trimmed := bytes.TrimSpace(b)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return agent.HookOutput{}, false
	}
	var raw struct {
		Decision string `json:"decision"`
		Reason   string `json:"reason"`
	}
	if err := json.Unmarshal(trimmed, &raw); err != nil {
		return agent.HookOutput{}, false
	}
	if raw.Decision == "" && raw.Reason == "" {
		return agent.HookOutput{}, false
	}
	out := agent.HookOutput{Reason: raw.Reason}
	if raw.Decision == string(agent.HookDecisionBlock) {
		out.Decision = agent.HookDecisionBlock
	}
	return out, true
}

// resolveTimeout returns the duration to enforce on one hook invocation;
// zero or negative entries fall back to corehook.DefaultTimeoutSecs.
func resolveTimeout(seconds int) time.Duration {
	if seconds <= 0 {
		return time.Duration(corehook.DefaultTimeoutSecs) * time.Second
	}
	return time.Duration(seconds) * time.Second
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max] + "..."
}

// failOpen is the result of a hook that decided nothing because it could not
// run or answer. The action goes ahead, and the reason travels with the result
// so a run's trace records the hook as failed rather than as having allowed it.
func failOpen(format string, args ...any) agent.HookOutput {
	return agent.HookOutput{Error: fmt.Sprintf(format, args...)}
}
