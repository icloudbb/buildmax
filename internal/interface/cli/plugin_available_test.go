package cli

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/icloudbb/buildmax/internal/config"
	coreplugin "github.com/icloudbb/buildmax/internal/core/plugin"
	"github.com/icloudbb/buildmax/internal/infra/pluginwire"
)

func runPluginCommand(t *testing.T, args ...string) (string, error) {
	t.Helper()
	var out strings.Builder
	root := NewRootCommand()
	root.SetArgs(args)
	root.SetOut(&out)
	root.SetErr(io.Discard)
	err := root.Execute()
	return out.String(), err
}

func inRun(t *testing.T, handler http.HandlerFunc) {
	t.Helper()
	t.Setenv(config.EnvKeyBuildmaxBridgeSock, bridgeStub(t, handler))
	t.Setenv(config.EnvKeyBuildmaxTaskRunID, "run-1")
}

func pdfTools() pluginwire.AvailablePlugin {
	return pluginwire.AvailablePlugin{
		Name: "pdf-tools", DisplayName: "PDF Tools", Description: "Extract text and tables from PDFs.",
		Version: "1.2.0", Digest: "sha256:abc", Activated: false,
		Inspection: coreplugin.Inspection{
			Skills:    []string{"extract-tables"},
			Subagents: []coreplugin.Subagent{{Name: "pdf-reader", Tools: []string{"Read"}, Model: "fast"}},
			EnvRefs:   []string{"PDF_LICENSE"},
		},
	}
}

// Inside a worker run, search reads the run's own space through the bridge and
// passes every term as one query.
func TestPluginSearchRoutesThroughBridgeInWorkerRun(t *testing.T) {
	var gotPath, gotQuery string
	inRun(t, func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotQuery = r.URL.Path, r.URL.Query().Get("q")
		_ = json.NewEncoder(w).Encode(pluginwire.AvailablePluginsResponse{
			Curation: coreplugin.CurationOpen, Plugins: []pluginwire.AvailablePlugin{pdfTools()},
			Matches: 3, Available: 9,
		})
	})

	out, err := runPluginCommand(t, "plugin", "search", "pdf", "tables")
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if gotPath != "/api/worker/task-runs/run-1/available-plugins" || gotQuery != "pdf tables" {
		t.Fatalf("request = %s ?q=%q, want the worker route with both terms", gotPath, gotQuery)
	}
	for _, want := range []string{
		"Plugins available to this run's space (open:",
		"pdf-tools", "1.2.0", "not activated", "1 skill: extract-tables; 1 subagent: pdf-reader",
		"Showing 1 of 3 matches",
		"buildmax plugin inspect <name>",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("output lacks %q:\n%s", want, out)
		}
	}
}

func TestPluginSearchNamesItsSpace(t *testing.T) {
	inRun(t, func(w http.ResponseWriter, _ *http.Request) {
		t.Error("a request should not be sent when --space is refused")
	})
	if _, err := runPluginCommand(t, "plugin", "search", "--space", "tm_other"); err == nil || !strings.Contains(err.Error(), "drop --space") {
		t.Fatalf("err = %v, want --space refused inside a run", err)
	}

	t.Setenv(config.EnvKeyBuildmaxBridgeSock, "")
	t.Setenv(config.EnvKeyBuildmaxTaskRunID, "")
	if _, err := runPluginCommand(t, "plugin", "inspect", "pdf-tools"); err == nil || !strings.Contains(err.Error(), "--space is required") {
		t.Fatalf("err = %v, want --space required locally", err)
	}
}

func TestPluginInspectShowsWhatAReleaseAdds(t *testing.T) {
	var gotPath string
	inRun(t, func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		_ = json.NewEncoder(w).Encode(pdfTools())
	})

	out, err := runPluginCommand(t, "plugin", "inspect", "pdf-tools")
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if gotPath != "/api/worker/task-runs/run-1/available-plugins/pdf-tools" {
		t.Fatalf("path = %q", gotPath)
	}
	for _, want := range []string{
		"pdf-tools 1.2.0 — PDF Tools",
		"Digest: sha256:abc",
		"the first agent that names it activates this release",
		"Skills: extract-tables",
		"Subagents: pdf-reader (tools: Read; model: fast)",
		"MCP servers: none",
		"Hooks: none",
		"Environment variables read: PDF_LICENSE",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("output lacks %q:\n%s", want, out)
		}
	}
}

// A plugin outside the ceiling fails with the server's reason and where to look
// instead, so a model can act on the refusal.
func TestPluginInspectExplainsARefusal(t *testing.T) {
	cases := []struct {
		status int
		body   string
		want   []string
	}{
		{http.StatusUnprocessableEntity, `{"error":"this space has not activated this plugin: docs"}`,
			[]string{`plugin "docs" is not available to this run's space`, "has not activated", "buildmax plugin search"}},
		{http.StatusNotFound, `{"error":"no plugin named docs is in the catalog"}`,
			[]string{`no plugin named "docs" is in the catalog`, "buildmax plugin search"}},
	}
	for _, tc := range cases {
		inRun(t, func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(tc.status)
			_, _ = w.Write([]byte(tc.body))
		})
		_, err := runPluginCommand(t, "plugin", "inspect", "docs")
		if err == nil {
			t.Fatalf("%d: no error", tc.status)
		}
		for _, want := range tc.want {
			if !strings.Contains(err.Error(), want) {
				t.Fatalf("%d: err %q lacks %q", tc.status, err, want)
			}
		}
	}
}

func TestPluginSearchMissSaysWhatCameUpEmpty(t *testing.T) {
	cases := []struct {
		name string
		got  pluginwire.AvailablePluginsResponse
		want string
	}{
		{"curated and empty", pluginwire.AvailablePluginsResponse{Curation: coreplugin.CurationCurated},
			"it curates its plugins and has activated none"},
		{"open and empty", pluginwire.AvailablePluginsResponse{Curation: coreplugin.CurationOpen},
			"the catalog has no plugin it could use"},
		{"query miss", pluginwire.AvailablePluginsResponse{Curation: coreplugin.CurationOpen, Available: 4},
			`matches "pdf" (4 plugins are available)`},
	}
	for _, tc := range cases {
		var out strings.Builder
		writeAvailableSearch(&out, tc.got, "pdf", "space tm_1")
		if !strings.Contains(out.String(), tc.want) {
			t.Fatalf("%s: output lacks %q:\n%s", tc.name, tc.want, out.String())
		}
	}
}
