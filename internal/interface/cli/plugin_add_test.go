package cli

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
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

// With --path, a plugin directory is packed and uploaded as the body; the
// server's checks and its answer are the same as for a catalog addition.
func TestPluginAddPathUploadsAPackedDirectory(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "plugin.yaml"), []byte("name: my-tools\nversion: 0.1.0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var gotPath, gotQuery, gotType string
	var gotBody []byte
	inRun(t, func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotQuery, gotType = r.URL.Path, r.URL.RawQuery, r.Header.Get("Content-Type")
		gotBody, _ = io.ReadAll(r.Body)
		_ = json.NewEncoder(w).Encode(pluginwire.AddTaskPluginResponse{
			Outcome: "staged", Name: "my-tools", Version: "0.1.0", Digest: "sha256:abc", Handoff: true,
		})
	})

	out, err := runPluginCommand(t, "plugin", "add", "--path", dir, "--handoff")
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if gotPath != "/api/worker/task-runs/run-1/task-plugin-uploads" || gotQuery != "handoff=true" || gotType != "application/gzip" {
		t.Fatalf("request = %s?%s (%s)", gotPath, gotQuery, gotType)
	}
	if len(gotBody) < 2 || gotBody[0] != 0x1f || gotBody[1] != 0x8b {
		t.Fatalf("body is not a gzip archive (%d bytes)", len(gotBody))
	}
	if !strings.Contains(out, "Added my-tools 0.1.0 to this Task") || !strings.Contains(out, "End your turn now") {
		t.Fatalf("output = %s", out)
	}
}

func TestPluginAddTakesANameOrAPathButNotBoth(t *testing.T) {
	inRun(t, func(http.ResponseWriter, *http.Request) { t.Fatal("no request should be made") })
	for _, args := range [][]string{{"plugin", "add"}, {"plugin", "add", "pdf-tools", "--path", "."}} {
		if _, err := runPluginCommand(t, args...); err == nil || !strings.Contains(err.Error(), "either a plugin name") {
			t.Errorf("%v err = %v", args, err)
		}
	}
}

func TestPluginAddPathRefusalsCarryTheServersReason(t *testing.T) {
	inRun(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusConflict)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "the catalog already has a plugin named \"docs\""})
	})
	dir := t.TempDir()
	_, err := runPluginCommand(t, "plugin", "add", "--path", dir)
	if err == nil || !strings.Contains(err.Error(), "the catalog already has a plugin named") {
		t.Fatalf("err = %v", err)
	}
}
