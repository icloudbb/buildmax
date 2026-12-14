package agentapp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	gws "github.com/gorilla/websocket"

	"github.com/icloudbb/buildmax/internal/core/llm"
	"github.com/icloudbb/buildmax/internal/infra/runrelay"
	"github.com/icloudbb/buildmax/internal/util/secretscan"
)

// relayCollector is a stand-in Remote Control server: it registers whatever
// dials it and hands every relayed run event to the test.
func relayCollector(t *testing.T) (*httptest.Server, <-chan runrelay.Event) {
	t.Helper()
	events := make(chan runrelay.Event, 64)
	upgrader := gws.Upgrader{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer c.Close()
		for {
			_, data, err := c.ReadMessage()
			if err != nil {
				return
			}
			var env struct {
				Type    string          `json:"type"`
				Payload json.RawMessage `json:"payload"`
			}
			if json.Unmarshal(data, &env) != nil {
				continue
			}
			switch env.Type {
			case "agent.register":
				_ = c.WriteMessage(gws.TextMessage, []byte(`{"type":"agent.registered","payload":{"session_id":"rc1"}}`))
			case "agent.event":
				var ev runrelay.Event
				if json.Unmarshal(env.Payload, &ev) == nil {
					events <- ev
				}
			}
		}
	}))
	t.Cleanup(server.Close)
	return server, events
}

type discardSink struct{}

func (discardSink) OnDelta(string) {}

// A watched turn reaches the device as a sequence: the prompt that opened it,
// its tool call, the reply text, and its end — with this run's secret values
// redacted and the tool's output kept on the machine.
func TestRemoteControlRelaysTurn(t *testing.T) {
	app := makeAgentAppForHookTests(t)
	app.policy = traceAllowPolicy{}
	app.secretRedactor = secretscan.NewRedactor([]string{"s3cr3t-value-xyz"})
	app.llmClients.clients["stub"] = &traceScriptClient{completions: []llm.Completion{
		{ToolCalls: []llm.ToolCall{{ID: "call_1", Name: "Glob", Arguments: `{"pattern":"*"}`}}},
		{Content: "nothing here"},
	}}
	server, events := relayCollector(t)
	app.remoteRelay = runrelay.New(runrelay.Config{
		ServerURL: server.URL,
		TokenFunc: func() (string, error) { return "tok", nil },
	})
	app.remoteRelay.Start(t.Context())

	sess, err := app.OpenSession("")
	if err != nil {
		t.Fatalf("OpenSession: %v", err)
	}
	defer app.CloseSession(sess)
	if _, err := app.RunPrompt(context.Background(), sess, "list files, token s3cr3t-value-xyz", RunPromptOpts{Stream: discardSink{}}); err != nil {
		t.Fatalf("RunPrompt: %v", err)
	}

	var got []runrelay.Event
	for len(got) == 0 || got[len(got)-1].Type != runrelay.EventTurnEnd {
		select {
		case ev := <-events:
			got = append(got, ev)
		case <-time.After(3 * time.Second):
			t.Fatalf("relay stopped before turn_end: %+v", got)
		}
	}
	var types []string
	for _, ev := range got {
		types = append(types, ev.Type)
	}
	if want := "turn_start tool_start tool_end delta turn_end"; strings.Join(types, " ") != want {
		t.Fatalf("relayed %v, want %s", types, want)
	}
	start, toolEnd, end := got[0], got[2], got[4]
	if strings.Contains(start.Content, "s3cr3t-value-xyz") || !strings.HasPrefix(start.Content, "list files") {
		t.Errorf("turn_start content = %q, want the prompt with its secret redacted", start.Content)
	}
	if got[1].Tool != "Glob" || got[1].ToolCallID != "call_1" || got[1].Args == "" {
		t.Errorf("tool_start = %+v", got[1])
	}
	if toolEnd.ToolCallID != "call_1" || toolEnd.Content != "" {
		t.Errorf("tool_end = %+v, want the call id and no output", toolEnd)
	}
	if end.Status != runrelay.TurnSucceeded {
		t.Errorf("turn_end status = %q", end.Status)
	}
}

// A turn's end says whether it was stopped or failed, and a stop is never
// reported as a failure.
func TestRelayTurnEndStatus(t *testing.T) {
	app := &AgentApp{secretRedactor: secretscan.NewRedactor([]string{"hunter2"})}
	live := context.Background()
	stopped, cancel := context.WithCancel(live)
	cancel()
	for _, c := range []struct {
		name   string
		ctx    context.Context
		err    error
		status string
	}{
		{"succeeded", live, nil, runrelay.TurnSucceeded},
		{"failed", live, errors.New("model refused: hunter2"), runrelay.TurnFailed},
		{"stopped", stopped, nil, runrelay.TurnCanceled},
		{"stopped with error", live, fmt.Errorf("agent: %w", context.Canceled), runrelay.TurnCanceled},
	} {
		ev := app.relayTurnEnd(c.ctx, c.err)
		if ev.Status != c.status {
			t.Errorf("%s: status = %q, want %q", c.name, ev.Status, c.status)
		}
		if strings.Contains(ev.Error, "hunter2") {
			t.Errorf("%s: error carried a secret: %q", c.name, ev.Error)
		}
	}
}
