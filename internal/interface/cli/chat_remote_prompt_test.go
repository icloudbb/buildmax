package cli

import (
	"strings"
	"testing"

	"github.com/icloudbb/buildmax/internal/util"
)

// A prompt a device sends during a run is queued like typed input, and the
// transcript line for it says it came from a remote device.
func TestRemotePromptWhileBusyIsQueuedAndMarked(t *testing.T) {
	m := NewModel(TUIOpts{Session: testSessionContext(), Workspace: util.FixedRoot(t.TempDir())})
	m.busy = true

	next, cmd := m.Update(remotePromptMsg{text: "  also check the tests  "})
	mod := next.(*Model)
	if got := mod.queue.Snapshot(); len(got) != 1 || got[0] != "also check the tests" {
		t.Fatalf("queue = %v, want the trimmed remote prompt", got)
	}
	if cmd == nil {
		t.Fatal("a queued remote prompt should print a transcript line")
	}
	if line := formatRemoteQueuedMsgForScrollback("also check the tests", 1); !strings.Contains(line, "remote") || !strings.Contains(line, "#1") {
		t.Errorf("queued remote line = %q, want it marked remote with its position", line)
	}
}

// A Stop from a device interrupts the running turn and says so; with nothing
// running it does nothing and prints nothing.
func TestRemoteCancelStopsRunAndSaysSo(t *testing.T) {
	m := NewModel(TUIOpts{Session: testSessionContext(), Workspace: util.FixedRoot(t.TempDir())})
	if _, cmd := m.Update(remoteCancelMsg{}); cmd != nil {
		t.Error("a remote Stop with no run should print nothing")
	}

	stopped := false
	m.runCancel = func() { stopped = true }
	_, cmd := m.Update(remoteCancelMsg{})
	if !stopped {
		t.Fatal("a remote Stop should cancel the running turn")
	}
	if cmd == nil {
		t.Fatal("a remote Stop should print a transcript line")
	}
	if line := formatRemoteNotice("run stopped from a remote device"); !strings.Contains(line, "remote device") {
		t.Errorf("notice = %q", line)
	}
}
