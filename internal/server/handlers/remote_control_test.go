package handlers

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	coreremote "github.com/icloudbb/buildmax/internal/core/remotesession"
	wsconn "github.com/icloudbb/buildmax/internal/server/websocket"
	"github.com/icloudbb/buildmax/internal/testsupport"

	gws "github.com/gorilla/websocket"
)

// fakeRemoteStore records the calls the agent socket and the HTTP routes make.
type fakeRemoteStore struct {
	mu            sync.Mutex
	id            string
	registered    coreremote.NewRemoteSession
	registerCount int
	touched       int
	offline       bool
	list          []coreremote.RemoteSession
	get           map[string]coreremote.RemoteSession
}

func (f *fakeRemoteStore) RegisterRemoteSession(_ context.Context, in coreremote.NewRemoteSession) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.registered = in
	f.registerCount++
	if f.id == "" {
		f.id = "rcsession0000000000a"
	}
	return f.id, nil
}

func (f *fakeRemoteStore) registers() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.registerCount
}

func (f *fakeRemoteStore) TouchRemoteSession(_ context.Context, _ string, _ time.Time) error {
	f.mu.Lock()
	f.touched++
	f.mu.Unlock()
	return nil
}

func (f *fakeRemoteStore) MarkRemoteSessionOffline(_ context.Context, _ string, _ time.Time) error {
	f.mu.Lock()
	f.offline = true
	f.mu.Unlock()
	return nil
}

func (f *fakeRemoteStore) MarkStaleRemoteSessionsOffline(_ context.Context, _ time.Time) (int64, error) {
	return 0, nil
}

func (f *fakeRemoteStore) GetRemoteSession(_ context.Context, id string) (coreremote.RemoteSession, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if s, ok := f.get[id]; ok {
		return s, nil
	}
	return coreremote.RemoteSession{}, coreremote.ErrNotFound
}

func (f *fakeRemoteStore) setGet(s coreremote.RemoteSession) {
	f.mu.Lock()
	if f.get == nil {
		f.get = map[string]coreremote.RemoteSession{}
	}
	f.get[s.ID] = s
	f.mu.Unlock()
}

func (f *fakeRemoteStore) ListRemoteSessionsByUser(_ context.Context, _ string) ([]coreremote.RemoteSession, error) {
	return f.list, nil
}

func (f *fakeRemoteStore) counters() (touched int, offline bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.touched, f.offline
}

func dialAgentWS(t *testing.T, server *httptest.Server, token string) *gws.Conn {
	t.Helper()
	wsURL := "ws" + strings.TrimPrefix(server.URL, "http") + "/api/remote-control/agent-ws?token=" + token
	conn, resp, err := gws.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial agent ws: %v (resp=%v)", err, resp)
	}
	return conn
}

// A local session registers, its heartbeat and events reach the server, and a
// disconnect marks it offline and closes the stream.
func TestAgentWSRegisterRelayAndDisconnect(t *testing.T) {
	store := &fakeRemoteStore{}
	h := NewHandler(Config{JWTSecret: wsTestSecret, CORSOrigin: "*", RemoteSessionStore: store})
	mux := http.NewServeMux()
	h.Register(mux)
	server := httptest.NewServer(mux)
	defer server.Close()

	conn := dialAgentWS(t, server, testsupport.SignJWT("u1", wsTestSecret))

	sendEnvelope(t, conn, wsconn.TypeAgentRegister, wsconn.AgentRegister{
		DisplayName: "myhost — proj", Platform: "cli", Host: "myhost",
	})
	env := readEnvelope(t, conn)
	if env.Type != wsconn.TypeAgentRegistered {
		t.Fatalf("first event = %q, want %q", env.Type, wsconn.TypeAgentRegistered)
	}
	var reg wsconn.AgentRegistered
	if err := json.Unmarshal(env.Payload, &reg); err != nil {
		t.Fatal(err)
	}
	if reg.SessionID != store.id {
		t.Fatalf("registered session id = %q, want %q", reg.SessionID, store.id)
	}
	if store.registered.Platform != "cli" || store.registered.Host != "myhost" {
		t.Errorf("register did not carry platform/host: %+v", store.registered)
	}

	// A relayed event reaches the session's stream.
	events, unsub := h.hub.Subscribe(reg.SessionID)
	defer unsub()
	sendEnvelope(t, conn, wsconn.TypeAgentEvent, wsconn.AgentEvent{Type: wsconn.AgentEventDelta, Content: "hello from the laptop"})
	select {
	case msg := <-events:
		if msg != `{"type":"delta","content":"hello from the laptop"}`+"\n" {
			t.Errorf("relayed delta = %q", msg)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("relayed event never reached the stream")
	}

	// A heartbeat touches presence.
	sendEnvelope(t, conn, wsconn.TypeAgentHeartbeat, struct{}{})
	waitFor(t, func() bool { n, _ := store.counters(); return n > 0 }, "heartbeat was not recorded")

	// Closing the socket marks the session offline, but does NOT end the stream:
	// the session may reconnect and reattach, so a watching device keeps its
	// stream open across the gap.
	_ = conn.Close()
	waitFor(t, func() bool { _, off := store.counters(); return off }, "disconnect did not mark the session offline")
	select {
	case msg := <-events:
		t.Errorf("stream should stay open across a disconnect, got %q", msg)
	case <-time.After(200 * time.Millisecond):
		// Expected: the stream stays open.
	}
}

func TestAgentWSRequiresToken(t *testing.T) {
	h := NewHandler(Config{JWTSecret: wsTestSecret, CORSOrigin: "*", RemoteSessionStore: &fakeRemoteStore{}})
	mux := http.NewServeMux()
	h.Register(mux)
	server := httptest.NewServer(mux)
	defer server.Close()

	wsURL := "ws" + strings.TrimPrefix(server.URL, "http") + "/api/remote-control/agent-ws"
	_, resp, err := gws.DefaultDialer.Dial(wsURL, nil)
	if err == nil {
		t.Fatal("expected error for missing token")
	}
	if resp != nil && resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", resp.StatusCode)
	}
}

// A follow-up prompt POSTed by the owner reaches the session's agent socket over
// the WebSocket, as agent.prompt.
func TestPromptDeliveredToAgentSocket(t *testing.T) {
	store := &fakeRemoteStore{}
	h := NewHandler(Config{JWTSecret: wsTestSecret, CORSOrigin: "*", RemoteSessionStore: store})
	mux := http.NewServeMux()
	h.Register(mux)
	server := httptest.NewServer(mux)
	defer server.Close()

	conn := dialAgentWS(t, server, testsupport.SignJWT("u1", wsTestSecret))
	defer conn.Close()
	sendEnvelope(t, conn, wsconn.TypeAgentRegister, wsconn.AgentRegister{Platform: "cli"})
	reg := readEnvelope(t, conn)
	if reg.Type != wsconn.TypeAgentRegistered {
		t.Fatalf("first event = %q, want registered", reg.Type)
	}
	var registered wsconn.AgentRegistered
	if err := json.Unmarshal(reg.Payload, &registered); err != nil {
		t.Fatal(err)
	}

	// The session must resolve as online and owned by u1 for the POST to pass.
	store.setGet(coreremote.RemoteSession{ID: registered.SessionID, UserID: "u1", Status: coreremote.StatusOnline})

	req, _ := http.NewRequest(
		http.MethodPost,
		server.URL+"/api/remote-control/sessions/"+registered.SessionID+"/prompt",
		strings.NewReader(`{"content":"do the thing"}`),
	)
	req.Header.Set("Authorization", "Bearer "+testsupport.SignJWT("u1", wsTestSecret))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("do: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("status = %d, want 202", resp.StatusCode)
	}

	env := readEnvelope(t, conn)
	if env.Type != wsconn.TypeAgentPrompt {
		t.Fatalf("agent received %q, want prompt", env.Type)
	}
	var prompt wsconn.AgentPrompt
	if err := json.Unmarshal(env.Payload, &prompt); err != nil {
		t.Fatal(err)
	}
	if prompt.Content != "do the thing" {
		t.Errorf("prompt content = %q", prompt.Content)
	}
}

// An approval decision POSTed by the owner reaches the agent socket as
// agent.approval_response.
func TestApprovalDeliveredToAgentSocket(t *testing.T) {
	store := &fakeRemoteStore{}
	h := NewHandler(Config{JWTSecret: wsTestSecret, CORSOrigin: "*", RemoteSessionStore: store})
	mux := http.NewServeMux()
	h.Register(mux)
	server := httptest.NewServer(mux)
	defer server.Close()

	conn := dialAgentWS(t, server, testsupport.SignJWT("u1", wsTestSecret))
	defer conn.Close()
	sendEnvelope(t, conn, wsconn.TypeAgentRegister, wsconn.AgentRegister{Platform: "cli"})
	reg := readEnvelope(t, conn)
	var registered wsconn.AgentRegistered
	if err := json.Unmarshal(reg.Payload, &registered); err != nil {
		t.Fatal(err)
	}
	store.setGet(coreremote.RemoteSession{ID: registered.SessionID, UserID: "u1", Status: coreremote.StatusOnline})

	req, _ := http.NewRequest(http.MethodPost,
		server.URL+"/api/remote-control/sessions/"+registered.SessionID+"/approval",
		strings.NewReader(`{"id":"a1","decision":"session"}`))
	req.Header.Set("Authorization", "Bearer "+testsupport.SignJWT("u1", wsTestSecret))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("do: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("status = %d, want 202", resp.StatusCode)
	}

	env := readEnvelope(t, conn)
	if env.Type != wsconn.TypeAgentApprovalResponse {
		t.Fatalf("agent received %q, want approval_response", env.Type)
	}
	var ar wsconn.AgentApprovalResponse
	if err := json.Unmarshal(env.Payload, &ar); err != nil {
		t.Fatal(err)
	}
	if ar.ID != "a1" || ar.Decision != "session" {
		t.Errorf("approval response = %+v", ar)
	}
}

// An approval request the agent raises reaches the session's approval stream.
func TestAgentApprovalReachesStream(t *testing.T) {
	store := &fakeRemoteStore{}
	h := NewHandler(Config{JWTSecret: wsTestSecret, CORSOrigin: "*", RemoteSessionStore: store})
	mux := http.NewServeMux()
	h.Register(mux)
	server := httptest.NewServer(mux)
	defer server.Close()

	conn := dialAgentWS(t, server, testsupport.SignJWT("u1", wsTestSecret))
	defer conn.Close()
	sendEnvelope(t, conn, wsconn.TypeAgentRegister, wsconn.AgentRegister{Platform: "cli"})
	reg := readEnvelope(t, conn)
	var registered wsconn.AgentRegistered
	if err := json.Unmarshal(reg.Payload, &registered); err != nil {
		t.Fatal(err)
	}

	events, unsub := h.hub.Subscribe(wsconn.ApprovalStreamKey(registered.SessionID))
	defer unsub()
	sendEnvelope(t, conn, wsconn.TypeAgentApproval, wsconn.AgentApproval{ID: "a1", Tool: "bash", Summary: `{"cmd":"ls"}`})
	select {
	case frame := <-events:
		if !strings.Contains(frame, `"id":"a1"`) || !strings.Contains(frame, `"tool":"bash"`) {
			t.Errorf("approval frame = %q", frame)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("approval frame never reached the stream")
	}
}

// A cancel POSTed by the owner reaches the agent socket as agent.cancel.
func TestCancelDeliveredToAgentSocket(t *testing.T) {
	store := &fakeRemoteStore{}
	h := NewHandler(Config{JWTSecret: wsTestSecret, CORSOrigin: "*", RemoteSessionStore: store})
	mux := http.NewServeMux()
	h.Register(mux)
	server := httptest.NewServer(mux)
	defer server.Close()

	conn := dialAgentWS(t, server, testsupport.SignJWT("u1", wsTestSecret))
	defer conn.Close()
	sendEnvelope(t, conn, wsconn.TypeAgentRegister, wsconn.AgentRegister{Platform: "cli"})
	reg := readEnvelope(t, conn)
	var registered wsconn.AgentRegistered
	if err := json.Unmarshal(reg.Payload, &registered); err != nil {
		t.Fatal(err)
	}
	store.setGet(coreremote.RemoteSession{ID: registered.SessionID, UserID: "u1", Status: coreremote.StatusOnline})

	req, _ := http.NewRequest(http.MethodPost,
		server.URL+"/api/remote-control/sessions/"+registered.SessionID+"/cancel", nil)
	req.Header.Set("Authorization", "Bearer "+testsupport.SignJWT("u1", wsTestSecret))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("do: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("status = %d, want 202", resp.StatusCode)
	}

	env := readEnvelope(t, conn)
	if env.Type != wsconn.TypeAgentCancel {
		t.Fatalf("agent received %q, want cancel", env.Type)
	}
}

// A reconnect that carries the assigned session id reattaches to the same
// session instead of creating a new one.
func TestReattachKeepsSameSession(t *testing.T) {
	store := &fakeRemoteStore{}
	h := NewHandler(Config{JWTSecret: wsTestSecret, CORSOrigin: "*", RemoteSessionStore: store})
	mux := http.NewServeMux()
	h.Register(mux)
	server := httptest.NewServer(mux)
	defer server.Close()

	// First connection: a fresh registration assigns an id.
	conn1 := dialAgentWS(t, server, testsupport.SignJWT("u1", wsTestSecret))
	sendEnvelope(t, conn1, wsconn.TypeAgentRegister, wsconn.AgentRegister{Platform: "cli"})
	var first wsconn.AgentRegistered
	if err := json.Unmarshal(readEnvelope(t, conn1).Payload, &first); err != nil {
		t.Fatal(err)
	}
	store.setGet(coreremote.RemoteSession{ID: first.SessionID, UserID: "u1", Status: coreremote.StatusOnline})
	_ = conn1.Close()

	// Second connection: reattach by id.
	conn2 := dialAgentWS(t, server, testsupport.SignJWT("u1", wsTestSecret))
	defer conn2.Close()
	sendEnvelope(t, conn2, wsconn.TypeAgentRegister, wsconn.AgentRegister{SessionID: first.SessionID, Platform: "cli"})
	var second wsconn.AgentRegistered
	if err := json.Unmarshal(readEnvelope(t, conn2).Payload, &second); err != nil {
		t.Fatal(err)
	}
	if second.SessionID != first.SessionID {
		t.Errorf("reattach id = %q, want %q", second.SessionID, first.SessionID)
	}
	if n := store.registers(); n != 1 {
		t.Errorf("RegisterRemoteSession called %d times, want 1 (reattach must not create a new session)", n)
	}
}

// A prompt for an offline session is refused with 409, not delivered.
func TestPromptRejectedWhenOffline(t *testing.T) {
	store := &fakeRemoteStore{}
	store.setGet(coreremote.RemoteSession{ID: "s9", UserID: "u1", Status: coreremote.StatusOffline})
	h := NewHandler(Config{JWTSecret: wsTestSecret, RemoteSessionStore: store})
	mux := http.NewServeMux()
	h.Register(mux)
	server := httptest.NewServer(mux)
	defer server.Close()

	req, _ := http.NewRequest(http.MethodPost, server.URL+"/api/remote-control/sessions/s9/prompt",
		strings.NewReader(`{"content":"hi"}`))
	req.Header.Set("Authorization", "Bearer "+testsupport.SignJWT("u1", wsTestSecret))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("do: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusConflict {
		t.Errorf("status = %d, want 409", resp.StatusCode)
	}
}

func TestListRemoteSessions(t *testing.T) {
	store := &fakeRemoteStore{list: []coreremote.RemoteSession{
		{ID: "s1", UserID: "u1", DisplayName: "one", Platform: "cli", Status: coreremote.StatusOnline, CreatedAt: time.Now()},
	}}
	h := NewHandler(Config{JWTSecret: wsTestSecret, RemoteSessionStore: store})
	mux := http.NewServeMux()
	h.Register(mux)
	server := httptest.NewServer(mux)
	defer server.Close()

	body := getJSON(t, server, "/api/remote-control/sessions", testsupport.SignJWT("u1", wsTestSecret))
	if !strings.Contains(body, `"id":"s1"`) || !strings.Contains(body, `"status":"online"`) {
		t.Errorf("list response missing session: %s", body)
	}
}

// A session owned by someone else is reported as not found, so ownership is not
// probeable.
func TestRemoteSessionStreamRejectsForeignOwner(t *testing.T) {
	store := &fakeRemoteStore{get: map[string]coreremote.RemoteSession{
		"s2": {ID: "s2", UserID: "someone-else"},
	}}
	h := NewHandler(Config{JWTSecret: wsTestSecret, RemoteSessionStore: store})
	mux := http.NewServeMux()
	h.Register(mux)
	server := httptest.NewServer(mux)
	defer server.Close()

	req, _ := http.NewRequest(http.MethodGet, server.URL+"/api/remote-control/sessions/s2/stream", nil)
	req.Header.Set("Authorization", "Bearer "+testsupport.SignJWT("u1", wsTestSecret))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("do: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("status = %d, want 404", resp.StatusCode)
	}
}

func getJSON(t *testing.T, server *httptest.Server, path, token string) string {
	t.Helper()
	req, _ := http.NewRequest(http.MethodGet, server.URL+path, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("do: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	b, _ := io.ReadAll(resp.Body)
	return string(b)
}

func waitFor(t *testing.T, cond func() bool, msg string) {
	t.Helper()
	for range 100 {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal(msg)
}

// An idle stream must keep emitting SSE comment frames, so a proxy read timeout
// does not close a quiet session's stream and the watching device is not left
// reading a dead connection. See F1 in the 2026-09-23 exploratory run.
func TestRemoteSessionStreamEmitsHeartbeat(t *testing.T) {
	old := sseHeartbeatInterval
	sseHeartbeatInterval = 15 * time.Millisecond
	defer func() { sseHeartbeatInterval = old }()

	store := &fakeRemoteStore{get: map[string]coreremote.RemoteSession{
		"s1": {ID: "s1", UserID: "u1", Status: coreremote.StatusOnline},
	}}
	h := NewHandler(Config{JWTSecret: wsTestSecret, RemoteSessionStore: store})
	mux := http.NewServeMux()
	h.Register(mux)
	server := httptest.NewServer(mux)
	defer server.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+"/api/remote-control/sessions/s1/stream", nil)
	req.Header.Set("Authorization", "Bearer "+testsupport.SignJWT("u1", wsTestSecret))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("do: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}

	// The session relays nothing, so the only bytes on a working stream are the
	// heartbeat comments. Read until one arrives or the deadline fires.
	buf := make([]byte, 0, 256)
	tmp := make([]byte, 64)
	for !strings.Contains(string(buf), ": ping") {
		n, err := resp.Body.Read(tmp)
		buf = append(buf, tmp[:n]...)
		if err != nil {
			t.Fatalf("idle stream never emitted a heartbeat; read %q then %v", buf, err)
		}
	}
}

// registeredAgent dials the agent socket, registers, and marks the session
// online in the store, returning the handler, server, socket, and session id.
func registeredAgent(t *testing.T) (*Handler, *httptest.Server, *gws.Conn, string) {
	t.Helper()
	store := &fakeRemoteStore{}
	h := NewHandler(Config{JWTSecret: wsTestSecret, CORSOrigin: "*", RemoteSessionStore: store})
	mux := http.NewServeMux()
	h.Register(mux)
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	conn := dialAgentWS(t, server, testsupport.SignJWT("u1", wsTestSecret))
	t.Cleanup(func() { conn.Close() })
	sendEnvelope(t, conn, wsconn.TypeAgentRegister, wsconn.AgentRegister{Platform: "cli"})
	reg := readEnvelope(t, conn)
	var registered wsconn.AgentRegistered
	if err := json.Unmarshal(reg.Payload, &registered); err != nil {
		t.Fatal(err)
	}
	store.setGet(coreremote.RemoteSession{ID: registered.SessionID, UserID: "u1", Status: coreremote.StatusOnline})
	return h, server, conn, registered.SessionID
}

func postQuestion(t *testing.T, server *httptest.Server, sessionID, body string) int {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPost, server.URL+"/api/remote-control/sessions/"+sessionID+"/question", strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+testsupport.SignJWT("u1", wsTestSecret))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("do: %v", err)
	}
	resp.Body.Close()
	return resp.StatusCode
}

// An answer POSTed by the owner reaches the agent socket as
// agent.question_response; malformed answers never leave the server.
func TestQuestionAnswerDeliveredToAgentSocket(t *testing.T) {
	_, server, conn, sid := registeredAgent(t)
	for _, bad := range []string{`{"answers":["a"]}`, `{"id":"q1"}`, `{"id":"q1","answers":["a"," "]}`} {
		if code := postQuestion(t, server, sid, bad); code != http.StatusBadRequest {
			t.Errorf("%s: status = %d, want 400", bad, code)
		}
	}
	if code := postQuestion(t, server, sid, `{"id":"q1","answers":["Postgres","orders-api"]}`); code != http.StatusAccepted {
		t.Fatalf("status = %d, want 202", code)
	}
	env := readEnvelope(t, conn)
	if env.Type != wsconn.TypeAgentQuestionResponse {
		t.Fatalf("agent received %q, want question_response", env.Type)
	}
	var qr wsconn.AgentQuestionResponse
	if err := json.Unmarshal(env.Payload, &qr); err != nil {
		t.Fatal(err)
	}
	if qr.ID != "q1" || strings.Join(qr.Answers, "|") != "Postgres|orders-api" || qr.Declined {
		t.Errorf("question response = %+v", qr)
	}

	if code := postQuestion(t, server, sid, `{"id":"q2","answers":["ignored"],"declined":true}`); code != http.StatusAccepted {
		t.Fatalf("dismissal status = %d, want 202", code)
	}
	env = readEnvelope(t, conn)
	qr = wsconn.AgentQuestionResponse{}
	if err := json.Unmarshal(env.Payload, &qr); err != nil {
		t.Fatal(err)
	}
	if qr.ID != "q2" || !qr.Declined || len(qr.Answers) != 0 {
		t.Errorf("dismissal = %+v, want declined with no answers", qr)
	}
}

// A question set the agent raises, and its resolution, reach the session's
// question stream with the questions passed through unread.
func TestAgentQuestionReachesStream(t *testing.T) {
	h, _, conn, sid := registeredAgent(t)
	events, unsub := h.hub.Subscribe(wsconn.QuestionStreamKey(sid))
	defer unsub()
	sendEnvelope(t, conn, wsconn.TypeAgentQuestion, wsconn.AgentQuestion{
		ID: "q1", Questions: json.RawMessage(`[{"question":"Which database?","options":[{"label":"Postgres"}]}]`),
	})
	sendEnvelope(t, conn, wsconn.TypeAgentQuestionResolved, wsconn.AgentQuestionResolved{ID: "q1"})
	var frames []string
	for len(frames) < 2 {
		select {
		case frame := <-events:
			frames = append(frames, frame)
		case <-time.After(2 * time.Second):
			t.Fatalf("question frames never reached the stream; got %q", frames)
		}
	}
	if !strings.Contains(frames[0], `"id":"q1"`) || !strings.Contains(frames[0], `"label":"Postgres"`) {
		t.Errorf("question frame = %q", frames[0])
	}
	if !strings.Contains(frames[1], `"resolved":true`) {
		t.Errorf("resolution frame = %q", frames[1])
	}
}

// A bus-forwarded answer reaches a session held by this replica.
func TestForwardedQuestionAnswerReachesSocket(t *testing.T) {
	h, _, conn, sid := registeredAgent(t)
	incoming := make(chan []byte, 1)
	go h.consumeRemoteCommands(incoming)
	payload, _ := json.Marshal(remoteCommand{SessionID: sid, Kind: commandKindQuestion, QuestionID: "q9", Answers: []string{"yes"}})
	incoming <- payload
	close(incoming)
	env := readEnvelope(t, conn)
	var qr wsconn.AgentQuestionResponse
	if env.Type != wsconn.TypeAgentQuestionResponse || json.Unmarshal(env.Payload, &qr) != nil || qr.ID != "q9" {
		t.Fatalf("forwarded answer = %q %s", env.Type, env.Payload)
	}
}

// The session stream carries a turn as typed lines: what opened it, its tool
// calls, and its end. An unknown type is refused rather than relayed, and an
// oversized field is capped.
func TestAgentWSRelaysTurnEvents(t *testing.T) {
	store := &fakeRemoteStore{}
	h := NewHandler(Config{JWTSecret: wsTestSecret, CORSOrigin: "*", RemoteSessionStore: store})
	mux := http.NewServeMux()
	h.Register(mux)
	server := httptest.NewServer(mux)
	defer server.Close()

	conn := dialAgentWS(t, server, testsupport.SignJWT("u1", wsTestSecret))
	defer conn.Close()
	sendEnvelope(t, conn, wsconn.TypeAgentRegister, wsconn.AgentRegister{Platform: "cli"})
	var reg wsconn.AgentRegistered
	if err := json.Unmarshal(readEnvelope(t, conn).Payload, &reg); err != nil {
		t.Fatal(err)
	}

	events, unsub := h.hub.Subscribe(reg.SessionID)
	defer unsub()
	for _, ev := range []wsconn.AgentEvent{
		{Type: wsconn.AgentEventTurnStart, Content: "list the files"},
		{Type: "run_secret_dump", Content: "refused"},
		{Type: wsconn.AgentEventToolStart, Tool: "Bash", ToolCallID: "c1", Args: strings.Repeat("a", 20000)},
		{Type: wsconn.AgentEventToolEnd, Tool: "Bash", ToolCallID: "c1", DurationMS: 12},
		{Type: wsconn.AgentEventTurnEnd, Status: "succeeded"},
	} {
		sendEnvelope(t, conn, wsconn.TypeAgentEvent, ev)
	}

	var got []wsconn.AgentEvent
	for len(got) < 4 {
		select {
		case msg := <-events:
			if !strings.HasSuffix(msg, "\n") || strings.Count(msg, "\n") != 1 {
				t.Fatalf("stream frame is not one line: %q", msg)
			}
			var ev wsconn.AgentEvent
			if err := json.Unmarshal([]byte(msg), &ev); err != nil {
				t.Fatalf("stream frame is not JSON: %v", err)
			}
			got = append(got, ev)
		case <-time.After(2 * time.Second):
			t.Fatalf("stream carried %d events, want 4", len(got))
		}
	}
	types := []string{got[0].Type, got[1].Type, got[2].Type, got[3].Type}
	if strings.Join(types, ",") != "turn_start,tool_start,tool_end,turn_end" {
		t.Fatalf("stream types = %v", types)
	}
	if got[0].Content != "list the files" || got[3].Status != "succeeded" {
		t.Errorf("turn boundary lost its prompt or status: %+v %+v", got[0], got[3])
	}
	if n := len(got[1].Args); n > 8<<10 {
		t.Errorf("tool args were not capped: %d bytes", n)
	}
}
