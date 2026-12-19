package hook

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/icloudbb/buildmax/internal/core/agent"
	corehook "github.com/icloudbb/buildmax/internal/core/hook"
)

// HTTPBlockingStatus is the HTTP status code an endpoint can use to deny an
// action without producing a structured JSON response. Picked to match
// "Unprocessable Entity" semantics; mirrors the spirit of CommandDriver's
// exit-2 contract.
const HTTPBlockingStatus = 422

// HTTPDriver posts the HookInput JSON to entry.URL and parses the response.
//
//   - 2xx with no body / non-JSON body: allow.
//   - 2xx with JSON {"decision":"block","reason":"..."}: block.
//   - HTTPBlockingStatus (422): block with the response body as reason.
//   - Any other non-2xx, network error, or timeout: fail open with a warn.
//
// Header values may contain "$VAR" / "${VAR}" placeholders. Only env vars
// listed in entry.AllowedEnv are substituted — this prevents accidental
// leakage of arbitrary process env into outbound requests.
//
// When the sandbox is active, entry.URL's host is checked against the same
// allowed_domains/denied_domains policy WebFetch enforces, before the
// request is ever built — a hook is a non-bash egress path exactly like
// WebFetch is, so it honors the same allow-list rather than reaching the
// network unconstrained.
type HTTPDriver struct {
	// Client is the http.Client used for outbound requests. Tests inject
	// their own; production constructs one with the per-entry timeout.
	Client *http.Client
	// sandbox gates outbound requests by hostname. Never nil after
	// NewHTTPDriver; defaults to agent.NoopSandbox{} (no enforcement).
	sandbox agent.SandboxView
}

// NewHTTPDriver returns a driver with a default client. Per-entry timeout is
// applied via context, so the client itself does not need a global timeout.
// sandbox nil is treated as agent.NoopSandbox{}, matching every other
// SandboxView consumer's nil-guard.
func NewHTTPDriver(sandbox agent.SandboxView) *HTTPDriver {
	if sandbox == nil {
		sandbox = agent.NoopSandbox{}
	}
	return &HTTPDriver{Client: &http.Client{}, sandbox: sandbox}
}

// Type satisfies Driver.
func (HTTPDriver) Type() string { return corehook.TypeHTTP }

// Run executes one HTTP hook entry.
func (d *HTTPDriver) Run(ctx context.Context, entry corehook.Entry, in agent.HookInput) agent.HookOutput {
	if entry.URL == "" {
		componentLog().Warn("http entry missing url", "event", in.Event)
		return failOpen("the hook has no url")
	}
	if d.sandbox.Enabled() {
		if u, err := url.Parse(entry.URL); err == nil {
			if ok, reason := d.sandbox.HostAllowed(u.Host); !ok {
				componentLog().Info("http blocked by sandbox host policy", "event", in.Event, "tool", in.ToolName, "url", entry.URL, "reason", reason)
				return agent.HookOutput{Decision: agent.HookDecisionBlock, Reason: reason}
			}
		}
	}
	body, err := json.Marshal(in)
	if err != nil {
		componentLog().Warn("marshal http body failed; failing open", "event", in.Event, "err", err)
		return failOpen("encode hook input: %v", err)
	}

	reqCtx, cancel := context.WithTimeout(ctx, resolveTimeout(entry.Timeout))
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, entry.URL, bytes.NewReader(body))
	if err != nil {
		componentLog().Warn("build http request failed; failing open", "event", in.Event, "url", entry.URL, "err", err)
		return failOpen("build the request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	env := allowedEnvLookup(entry.AllowedEnv)
	for k, v := range entry.Headers {
		req.Header.Set(k, expandEnv(v, env))
	}

	start := time.Now()
	resp, err := d.Client.Do(req)
	dur := time.Since(start)
	if err != nil {
		componentLog().Warn("http request failed; failing open",
			"event", in.Event,
			"url", entry.URL,
			"dur", dur,
			"err", err,
		)
		return failOpen("request failed: %v", err)
	}
	defer resp.Body.Close()

	respBody, readErr := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if readErr != nil {
		componentLog().Warn("read http response failed; failing open", "event", in.Event, "url", entry.URL, "err", readErr)
		return failOpen("read the response: %v", readErr)
	}

	switch {
	case resp.StatusCode == HTTPBlockingStatus:
		reason := strings.TrimSpace(string(respBody))
		if reason == "" {
			reason = fmt.Sprintf("hook %q returned HTTP %d", entry.URL, resp.StatusCode)
		}
		// A 422 body may still be JSON with a reason; prefer that when present.
		if parsed, ok := parseHookOutput(respBody); ok {
			if parsed.Reason != "" {
				reason = parsed.Reason
			}
		}
		componentLog().Info("http blocked via 422", "event", in.Event, "tool", in.ToolName, "url", entry.URL, "reason", reason, "dur", dur)
		return agent.HookOutput{Decision: agent.HookDecisionBlock, Reason: reason}
	case resp.StatusCode >= 200 && resp.StatusCode < 300:
		out, ok := parseHookOutput(respBody)
		if !ok {
			componentLog().Debug("http ok", "event", in.Event, "url", entry.URL, "dur", dur)
			return agent.HookOutput{}
		}
		if out.Blocked() {
			componentLog().Info("http blocked via json", "event", in.Event, "tool", in.ToolName, "url", entry.URL, "reason", out.Reason)
		}
		return out
	default:
		componentLog().Warn("http non-2xx; failing open",
			"event", in.Event,
			"url", entry.URL,
			"status", resp.StatusCode,
			"body", truncate(string(respBody), 500),
			"dur", dur,
		)
		return failOpen("returned HTTP %d: %s", resp.StatusCode, truncate(string(respBody), 500))
	}
}

// allowedEnvLookup returns a function that resolves only the env vars
// whitelisted in the entry. Anything outside the whitelist returns "".
func allowedEnvLookup(allowed []string) func(string) string {
	if len(allowed) == 0 {
		return func(string) string { return "" }
	}
	set := make(map[string]struct{}, len(allowed))
	for _, name := range allowed {
		set[name] = struct{}{}
	}
	return func(name string) string {
		if _, ok := set[name]; !ok {
			return ""
		}
		return os.Getenv(name)
	}
}

// expandEnv replaces "$VAR" and "${VAR}" with the lookup result. Unknown or
// disallowed names expand to the empty string (matching os.Expand).
func expandEnv(s string, lookup func(string) string) string {
	return os.Expand(s, lookup)
}
