package runrelay

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	gws "github.com/gorilla/websocket"

	"github.com/icloudbb/buildmax/internal/core/agent"
)

func TestAgentWSURL(t *testing.T) {
	got, err := agentWSURL("https://buildmax.example:5678", "tok123")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(got, "wss://buildmax.example:5678/api/remote-control/agent-ws?") {
		t.Errorf("scheme/path wrong: %s", got)
	}
	if !strings.Contains(got, "token=tok123") {
		t.Errorf("token missing: %s", got)
	}
	// http downgrades to ws.
	got, _ = agentWSURL("http://localhost:5678/", "t")
	if !strings.HasPrefix(got, "ws://localhost:5678/api/remote-control/agent-ws?") {
		t.Errorf("http did not map to ws: %s", got)
	}
}

// The relay dials out, registers with its identity, receives its session id, and
// relays a content delta.
func TestRelayRegistersAndRelays(t *testing.T) {
	type recv struct {
		typ     string
		payload map[string]any
	}
	got := make(chan recv, 8)
	upgrader := gws.Upgrader{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("token") == "" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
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
			var env envelope
			if json.Unmarshal(data, &env) != nil {
				continue
			}
			var p map[string]any
			_ = json.Unmarshal(env.Payload, &p)
			got <- recv{typ: env.Type, payload: p}
			if env.Type == typeAgentRegister {
				reg, _ := json.Marshal(registeredPayload{SessionID: "rcsession0000000000a"})
				out, _ := json.Marshal(envelope{Type: typeAgentRegistered, Payload: reg})
				_ = c.WriteMessage(gws.TextMessage, out)
			}
		}
	}))
	defer server.Close()

	registered := make(chan string, 1)
	r := New(Config{
		ServerURL:    server.URL,
		TokenFunc:    func() (string, error) { return "tok", nil },
		DisplayName:  "myhost — proj",
		Platform:     "cli",
		Host:         "myhost",
		OnRegistered: func(id string) { registered <- id },
	})
	if r == nil {
		t.Fatal("New returned nil for a valid config")
	}
	r.Start(t.Context())
	defer r.Close()

	// First message is the registration carrying our identity.
	select {
	case m := <-got:
		if m.typ != typeAgentRegister {
			t.Fatalf("first message = %q, want register", m.typ)
		}
		if m.payload["platform"] != "cli" || m.payload["host"] != "myhost" {
			t.Errorf("register identity wrong: %+v", m.payload)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no register received")
	}

	select {
	case id := <-registered:
		if id != "rcsession0000000000a" {
			t.Errorf("session id = %q", id)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("OnRegistered never fired")
	}

	// A relayed delta reaches the server.
	r.OnDelta("hello from the laptop")
	select {
	case m := <-got:
		if m.typ != typeAgentEvent {
			t.Fatalf("relayed message = %q, want event", m.typ)
		}
		if m.payload["type"] != EventDelta || m.payload["content"] != "hello from the laptop" {
			t.Errorf("relayed delta = %+v", m.payload)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("delta never relayed")
	}

	// A turn boundary and a tool call travel as typed run events.
	r.SendEvent(Event{Type: EventToolStart, Tool: "Bash", ToolCallID: "c1", Args: `{"command":"ls"}`})
	r.SendEvent(Event{Type: EventTurnEnd, Status: TurnSucceeded})
	for _, want := range []string{EventToolStart, EventTurnEnd} {
		select {
		case m := <-got:
			if m.typ != typeAgentEvent || m.payload["type"] != want {
				t.Fatalf("relayed %q %+v, want event %q", m.typ, m.payload, want)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("%s never relayed", want)
		}
	}
}

// A full buffer drops a delta but not a turn boundary: the boundary evicts the
// oldest queued frame, so a device still learns the turn ended.
func TestRelayTurnBoundarySurvivesFullBuffer(t *testing.T) {
	r := &Relay{out: make(chan []byte, 2)}
	r.OnDelta("one")
	r.OnDelta("two")
	r.OnDelta("dropped")
	r.SendEvent(Event{Type: EventToolStart, Tool: "Bash"})
	r.SendEvent(Event{Type: EventTurnEnd, Status: TurnCanceled})

	var types []string
	for len(r.out) > 0 {
		var env envelope
		if err := json.Unmarshal(<-r.out, &env); err != nil {
			t.Fatal(err)
		}
		var ev Event
		if err := json.Unmarshal(env.Payload, &ev); err != nil {
			t.Fatal(err)
		}
		types = append(types, ev.Type+":"+ev.Content+ev.Status)
	}
	want := []string{"delta:two", "turn_end:canceled"}
	if fmt.Sprint(types) != fmt.Sprint(want) {
		t.Fatalf("queued %v, want %v", types, want)
	}
}

// An inbound prompt the server sends reaches OnRemotePrompt.
func TestRelayReceivesRemotePrompt(t *testing.T) {
	upgrader := gws.Upgrader{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer c.Close()
		// Wait for the register, then push a prompt.
		if _, _, err := c.ReadMessage(); err != nil {
			return
		}
		reg, _ := json.Marshal(registeredPayload{SessionID: "s1"})
		_ = c.WriteMessage(gws.TextMessage, mustEnvelope(typeAgentRegistered, reg))
		pr, _ := json.Marshal(promptPayload{Content: "run the tests"})
		_ = c.WriteMessage(gws.TextMessage, mustEnvelope(typeAgentPrompt, pr))
		// Keep the socket open so the client reads both frames.
		_, _, _ = c.ReadMessage()
	}))
	defer server.Close()

	prompts := make(chan string, 1)
	r := New(Config{
		ServerURL:      server.URL,
		TokenFunc:      func() (string, error) { return "tok", nil },
		OnRemotePrompt: func(content string) { prompts <- content },
	})
	r.Start(t.Context())
	defer r.Close()

	select {
	case got := <-prompts:
		if got != "run the tests" {
			t.Errorf("remote prompt = %q", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("OnRemotePrompt never fired")
	}
}

func mustEnvelope(typ string, payload json.RawMessage) []byte {
	out, _ := json.Marshal(envelope{Type: typ, Payload: payload})
	return out
}

// A remote approval decision reaches OnRemoteApproval; and the relay's outbound
// approval request reaches the server.
func TestRelayApprovalRoundTrip(t *testing.T) {
	got := make(chan envelope, 8)
	upgrader := gws.Upgrader{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer c.Close()
		if _, _, err := c.ReadMessage(); err != nil { // the register
			return
		}
		reg, _ := json.Marshal(registeredPayload{SessionID: "s1"})
		_ = c.WriteMessage(gws.TextMessage, mustEnvelope(typeAgentRegistered, reg))
		// Push a decision, then collect the relay's outbound approval request.
		resp, _ := json.Marshal(approvalResponsePayload{ID: "a1", Decision: "deny"})
		_ = c.WriteMessage(gws.TextMessage, mustEnvelope(typeAgentApprovalResponse, resp))
		for {
			_, data, err := c.ReadMessage()
			if err != nil {
				return
			}
			var env envelope
			if json.Unmarshal(data, &env) == nil {
				got <- env
			}
		}
	}))
	defer server.Close()

	decisions := make(chan string, 1)
	r := New(Config{
		ServerURL:        server.URL,
		TokenFunc:        func() (string, error) { return "tok", nil },
		OnRemoteApproval: func(id, decision string) { decisions <- id + ":" + decision },
	})
	r.Start(t.Context())
	defer r.Close()

	select {
	case d := <-decisions:
		if d != "a1:deny" {
			t.Errorf("remote approval = %q", d)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("OnRemoteApproval never fired")
	}

	r.SendApprovalRequest("a2", "bash", "ls")
	for {
		select {
		case env := <-got:
			if env.Type == typeAgentApproval {
				var p approvalPayload
				if json.Unmarshal(env.Payload, &p) == nil && p.ID == "a2" && p.Tool == "bash" {
					return
				}
			}
		case <-time.After(2 * time.Second):
			t.Fatal("outbound approval request never reached the server")
		}
	}
}

// A cancel the server sends reaches OnRemoteCancel.
func TestRelayReceivesCancel(t *testing.T) {
	upgrader := gws.Upgrader{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer c.Close()
		if _, _, err := c.ReadMessage(); err != nil {
			return
		}
		reg, _ := json.Marshal(registeredPayload{SessionID: "s1"})
		_ = c.WriteMessage(gws.TextMessage, mustEnvelope(typeAgentRegistered, reg))
		_ = c.WriteMessage(gws.TextMessage, mustEnvelope(typeAgentCancel, json.RawMessage(`{}`)))
		_, _, _ = c.ReadMessage()
	}))
	defer server.Close()

	canceled := make(chan struct{}, 1)
	r := New(Config{
		ServerURL:      server.URL,
		TokenFunc:      func() (string, error) { return "tok", nil },
		OnRemoteCancel: func() { canceled <- struct{}{} },
	})
	r.Start(t.Context())
	defer r.Close()

	select {
	case <-canceled:
	case <-time.After(2 * time.Second):
		t.Fatal("OnRemoteCancel never fired")
	}
}

// After the connection drops, the relay reconnects and re-registers carrying the
// session id it was assigned, so the server can reattach to the same session.
func TestRelayReattachesOnReconnect(t *testing.T) {
	registers := make(chan registerPayload, 4)
	var conns atomic.Int32
	upgrader := gws.Upgrader{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		n := conns.Add(1)
		_, data, err := c.ReadMessage()
		if err != nil {
			_ = c.Close()
			return
		}
		var env envelope
		_ = json.Unmarshal(data, &env)
		var reg registerPayload
		_ = json.Unmarshal(env.Payload, &reg)
		registers <- reg
		out, _ := json.Marshal(registeredPayload{SessionID: "s1"})
		_ = c.WriteMessage(gws.TextMessage, mustEnvelope(typeAgentRegistered, out))
		if n == 1 {
			// Drop the first connection to force a reconnect.
			_ = c.Close()
			return
		}
		// Keep the reconnected one open.
		for {
			if _, _, err := c.ReadMessage(); err != nil {
				return
			}
		}
	}))
	defer server.Close()

	r := New(Config{ServerURL: server.URL, TokenFunc: func() (string, error) { return "tok", nil }})
	r.Start(t.Context())
	defer r.Close()

	first := <-registers
	if first.SessionID != "" {
		t.Errorf("first register carried a session id: %q", first.SessionID)
	}
	select {
	case second := <-registers:
		if second.SessionID != "s1" {
			t.Errorf("reconnect register session id = %q, want s1", second.SessionID)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("relay did not reconnect")
	}
}

// New returns nil when there is nothing to connect to, and the nil relay's
// methods are safe no-ops.
func TestNewInertWithoutServer(t *testing.T) {
	if r := New(Config{TokenFunc: func() (string, error) { return "t", nil }}); r != nil {
		t.Error("expected nil relay without a server URL")
	}
	var r *Relay
	r.Start(t.Context())
	r.OnDelta("x")
	r.SendEvent(Event{Type: EventTurnEnd})
	_ = r.Close()
}

// tokenGate upgrades only the token it was told is current, answering anything
// else the way the server answers a refused credential: a plain 401.
func tokenGate(t *testing.T, current string, attempts *atomic.Int32) *httptest.Server {
	t.Helper()
	upgrader := gws.Upgrader{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts.Add(1)
		if r.URL.Query().Get("token") != current {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		c, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		_ = c.Close()
	}))
	t.Cleanup(server.Close)
	return server
}

// A rotated JWT secret leaves the stored token looking valid while the server
// refuses it. The relay renews on that refusal and dials once more.
func TestDialRenewsARefusedToken(t *testing.T) {
	var attempts atomic.Int32
	server := tokenGate(t, "fresh", &attempts)
	var rejected []string
	r := New(Config{
		ServerURL: server.URL,
		TokenFunc: func() (string, error) { return "stale", nil },
		RenewToken: func(tok string) (string, error) {
			rejected = append(rejected, tok)
			return "fresh", nil
		},
	})

	conn, err := r.dial(t.Context())
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	_ = conn.Close()
	if len(rejected) != 1 || rejected[0] != "stale" {
		t.Errorf("RenewToken saw %v, want exactly the refused token", rejected)
	}
	if got := attempts.Load(); got != 2 {
		t.Errorf("upgrade attempts = %d, want the refused one and one retry", got)
	}
}

func TestDialReportsAFailedRenewalWithoutRetrying(t *testing.T) {
	var attempts atomic.Int32
	server := tokenGate(t, "fresh", &attempts)
	r := New(Config{
		ServerURL:  server.URL,
		TokenFunc:  func() (string, error) { return "stale", nil },
		RenewToken: func(string) (string, error) { return "", errors.New("login has expired") },
	})

	if _, err := r.dial(t.Context()); err == nil || !strings.Contains(err.Error(), "login has expired") {
		t.Fatalf("dial error = %v, want the renewal failure named", err)
	}
	if got := attempts.Load(); got != 1 {
		t.Errorf("upgrade attempts = %d, want no retry without a new token", got)
	}
}

// Only a refused credential is worth renewing; an outage is the backoff's.
func TestDialDoesNotRenewOnAnOutage(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "down", http.StatusServiceUnavailable)
	}))
	defer server.Close()
	renewed := false
	r := New(Config{
		ServerURL:  server.URL,
		TokenFunc:  func() (string, error) { return "tok", nil },
		RenewToken: func(string) (string, error) { renewed = true; return "other", nil },
	})

	if _, err := r.dial(t.Context()); err == nil {
		t.Fatal("dial succeeded against a server that refused the upgrade")
	}
	if renewed {
		t.Error("a 503 spent a token renewal")
	}
}

// A remote answer to a question set reaches OnRemoteQuestion; and the relay's
// outbound question set and its resolution reach the server.
func TestRelayQuestionRoundTrip(t *testing.T) {
	got := make(chan envelope, 8)
	upgrader := gws.Upgrader{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer c.Close()
		if _, _, err := c.ReadMessage(); err != nil { // the register
			return
		}
		reg, _ := json.Marshal(registeredPayload{SessionID: "s1"})
		_ = c.WriteMessage(gws.TextMessage, mustEnvelope(typeAgentRegistered, reg))
		resp, _ := json.Marshal(questionResponsePayload{ID: "q1", Answers: []string{"Postgres", "orders-api"}})
		_ = c.WriteMessage(gws.TextMessage, mustEnvelope(typeAgentQuestionResponse, resp))
		for {
			_, data, err := c.ReadMessage()
			if err != nil {
				return
			}
			var env envelope
			if json.Unmarshal(data, &env) == nil {
				got <- env
			}
		}
	}))
	defer server.Close()

	answers := make(chan string, 1)
	r := New(Config{
		ServerURL: server.URL,
		TokenFunc: func() (string, error) { return "tok", nil },
		OnRemoteQuestion: func(id string, values []string, declined bool) {
			answers <- fmt.Sprintf("%s:%v:%v", id, values, declined)
		},
	})
	r.Start(t.Context())
	defer r.Close()

	select {
	case a := <-answers:
		if a != "q1:[Postgres orders-api]:false" {
			t.Errorf("remote answer = %q", a)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("OnRemoteQuestion never fired")
	}

	r.SendQuestionRequest("q2", []agent.Question{{Header: "DB", Text: "Which database?", Options: []agent.QuestionOption{{Label: "Postgres"}}}})
	r.SendQuestionResolved("q2")
	sawRequest := false
	for {
		select {
		case env := <-got:
			switch env.Type {
			case typeAgentQuestion:
				var p questionPayload
				if json.Unmarshal(env.Payload, &p) == nil && p.ID == "q2" && len(p.Questions) == 1 && p.Questions[0].Options[0].Label == "Postgres" {
					sawRequest = true
				}
			case typeAgentQuestionResolved:
				if !sawRequest {
					t.Fatal("resolution arrived before the question set")
				}
				return
			}
		case <-time.After(2 * time.Second):
			t.Fatal("outbound question frames never reached the server")
		}
	}
}
