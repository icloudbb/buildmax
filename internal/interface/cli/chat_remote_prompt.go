package cli

import (
	"fmt"
	"strings"
	"sync"

	tea "charm.land/bubbletea/v2"
)

// remotePromptMsg is a follow-up prompt that arrived from another device through
// Remote Control. It is handled exactly like a locally typed message.
type remotePromptMsg struct{ text string }

// remoteCancelMsg asks the model to stop the current run — a device pressed Stop.
type remoteCancelMsg struct{}

// remotePromptSink bridges the Remote Control relay — a goroutine the AgentApp
// owns — to the Bubble Tea model. The relay calls Deliver from its own goroutine;
// the program is wired in after tea.NewProgram, the same lifecycle the approval
// handler uses (see chat_approval.go).
type remotePromptSink struct {
	mu      sync.Mutex
	program *tea.Program
}

func newRemotePromptSink() *remotePromptSink { return &remotePromptSink{} }

// SetProgram wires in the program once it exists, after tea.NewProgram.
func (s *remotePromptSink) SetProgram(p *tea.Program) {
	s.mu.Lock()
	s.program = p
	s.mu.Unlock()
}

// Deliver forwards a remote prompt into the model. It is safe to call before the
// program is wired in: a prompt that races startup is dropped, which is
// acceptable for a best-effort follow-up.
func (s *remotePromptSink) Deliver(content string) {
	s.send(remotePromptMsg{text: content})
}

// Cancel asks the model to stop the current run. Wired to
// AppConfig.RemoteCancelHandler.
func (s *remotePromptSink) Cancel() {
	s.send(remoteCancelMsg{})
}

func (s *remotePromptSink) send(msg tea.Msg) {
	s.mu.Lock()
	p := s.program
	s.mu.Unlock()
	if p != nil {
		p.Send(msg)
	}
}

// handleRemotePrompt treats a remote prompt like a locally typed message —
// enqueued if a run is active, so the running turn picks it up at its next
// iteration boundary, or started as a new turn if idle — but says in the
// transcript that a device sent it, so the person at this terminal can tell it
// from their own typing.
func handleRemotePrompt(m *Model, text string) (tea.Model, tea.Cmd) {
	text = strings.TrimSpace(text)
	if text == "" {
		return m, nil
	}
	if m.busy {
		pos, err := m.queue.Enqueue(text)
		if err != nil {
			m.err = fmt.Sprintf("remote prompt dropped: %v", err)
			return m, nil
		}
		return m, tea.Println(formatRemoteQueuedMsgForScrollback(text, pos) + "\n")
	}
	return m, tea.Sequence(tea.Println(formatRemoteNotice("prompt from a remote device")), startRun(m, text))
}

// handleRemoteCancel stops the current foreground run when a device presses Stop.
// It interrupts just this turn; the TUI stays usable. The transcript names the
// device as the cause, so a stop nobody here asked for is not a mystery.
func handleRemoteCancel(m *Model) (tea.Model, tea.Cmd) {
	if m.runCancel == nil {
		return m, nil
	}
	m.runCancel()
	return m, tea.Println(formatRemoteNotice("run stopped from a remote device") + "\n")
}
