package cli

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/icloudbb/buildmax/internal/config"
	"github.com/icloudbb/buildmax/internal/infra/pluginwire"
)

// Inside a run, add posts the name to the run's own Task and tells the Agent
// the plugin arrives with the Task's next run, not this one.
func TestPluginAddStagesForTheNextRun(t *testing.T) {
	var gotMethod, gotPath, gotName string
	inRun(t, func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotPath = r.Method, r.URL.Path
		var req pluginwire.AddTaskPluginRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		gotName = req.PluginName
		_ = json.NewEncoder(w).Encode(pluginwire.AddTaskPluginResponse{
			Outcome: "staged", Name: "pdf-tools", Version: "1.2.0", Digest: "sha256:abc", Activated: true,
		})
	})

	out, err := runPluginCommand(t, "plugin", "add", "pdf-tools")
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if gotMethod != http.MethodPost || gotPath != "/api/worker/task-runs/run-1/task-plugins" || gotName != "pdf-tools" {
		t.Fatalf("request = %s %s %q", gotMethod, gotPath, gotName)
	}
	for _, want := range []string{"Added pdf-tools 1.2.0 to this Task", "activated it in the space", "This run cannot use it", "next run loads it"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
}

func TestPluginAddOfALoadedPluginSaysToUseIt(t *testing.T) {
	inRun(t, func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(pluginwire.AddTaskPluginResponse{Outcome: "already_loaded", Name: "pdf-tools", Version: "1.0.0"})
	})
	out, err := runPluginCommand(t, "plugin", "add", "pdf-tools")
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if !strings.Contains(out, "already loaded in this run") || strings.Contains(out, "cannot use it") {
		t.Fatalf("output = %s", out)
	}
}

func TestPluginAddRefusalsCarryTheServersReason(t *testing.T) {
	for status, want := range map[int]string{
		http.StatusForbidden:           "a space admin can allow it",
		http.StatusUnprocessableEntity: "is not available to this run's space",
		http.StatusNotFound:            "no plugin named \"pdf-tools\" is in the catalog",
		// A run that ended, or a Workflow step asking to hand off: the
		// server's message is the reason.
		http.StatusConflict: "a space admin can allow it",
	} {
		inRun(t, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(status)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "this space does not let a running agent add plugins to its Task; a space admin can allow it"})
		})
		_, err := runPluginCommand(t, "plugin", "add", "pdf-tools")
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("status %d error = %v, want it to contain %q", status, err, want)
		}
	}
}

func TestPluginAddOutsideARunPointsAtTheAgent(t *testing.T) {
	t.Setenv(config.EnvKeyBuildmaxBridgeSock, "")
	t.Setenv(config.EnvKeyBuildmaxTaskRunID, "")
	_, err := runPluginCommand(t, "plugin", "add", "pdf-tools")
	if err == nil || !strings.Contains(err.Error(), "only inside a worker run") {
		t.Fatalf("err = %v", err)
	}
}

// --handoff asks for a successor and tells the Agent to end its turn, because
// the next run carries on with the plugin as soon as this one ends.
func TestPluginAddWithHandoffSaysToEndTheTurn(t *testing.T) {
	var gotHandoff bool
	inRun(t, func(w http.ResponseWriter, r *http.Request) {
		var req pluginwire.AddTaskPluginRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		gotHandoff = req.Handoff
		_ = json.NewEncoder(w).Encode(pluginwire.AddTaskPluginResponse{
			Outcome: "staged", Name: "pdf-tools", Version: "1.2.0", Handoff: req.Handoff,
		})
	})
	out, err := runPluginCommand(t, "plugin", "add", "pdf-tools", "--handoff")
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if !gotHandoff {
		t.Fatal("--handoff did not reach the request")
	}
	for _, want := range []string{"End your turn now", "successor run"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "run this again with --handoff") {
		t.Errorf("output offers --handoff to a run that used it:\n%s", out)
	}
}
