package desktop

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/icloudbb/buildmax/internal/config"
)

// needsMeServer answers the needs-me read the way the server does: already
// merged across Spaces, each item naming its Space. broken makes it fail.
func needsMeServer(t *testing.T, broken bool) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path != "/api/needs-me" {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if broken {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"error":"boom"}`))
			return
		}
		_, _ = w.Write([]byte(`{
			"attention_issues":{"items":[{"space_id":"s_a","space_name":"Alpha","issue":{"id":"i_1","title":"Release notes","status":"in_progress","version":3,"updated_at":"2026-09-20T00:00:00Z"},"reason":"run_failed"}],"total":1},
			"failed_tasks":{"items":[
				{"space_id":"s_b","space_name":"Beta","task":{"id":"t_2","title":"Nightly check","created_at":"2026-09-21T00:00:00Z"}},
				{"space_id":"s_a","space_name":"Alpha","task":{"id":"t_1","title":"Draft notes","created_at":"2026-09-19T00:00:00Z","ended_at":"2026-09-19T01:00:00Z","error_message":"model refused","origin":{"kind":"issue","id":"i_1","name":"Release notes"}}}],"total":13},
			"awaiting_answer_tasks":{"items":[{"space_id":"s_b","space_name":"Beta","task":{"id":"t_3","title":"Pick a region","created_at":"2026-09-21T00:00:00Z","origin":{"kind":"workflow","id":"wr_9","name":"Deploy","step":2}}}],"total":1},
			"workflow_requests":{"items":[
				{"space_id":"s_a","space_name":"Alpha","request":{"id":"r_1","workflow_run_id":"wr_1","node_id":"approve","kind":"input","prompt":"\n  Approve the release?\nDetails follow.","created_at":"2026-09-18T00:00:00Z"}},
				{"space_id":"s_b","space_name":"Beta","request":{"id":"r_2","workflow_run_id":"wr_9","node_id":"region","kind":"question","questions":[{"question":"Which region?"}],"created_at":"2026-09-21T00:00:00Z"}}],"total":2}}`))
	}))
	t.Cleanup(srv.Close)
	signInTo(t, srv.URL)
	return srv.URL
}

// Home shapes the server's groups as they come, each item carrying its Space
// and where it opens, with the server's totals rather than a count of rows.
func TestListNeedsMeShapesEveryGroup(t *testing.T) {
	needsMeServer(t, false)

	got, err := NewApp().ListNeedsMe()
	if err != nil {
		t.Fatalf("ListNeedsMe: %v", err)
	}
	if len(got.Issues.Items) != 1 || got.Issues.Items[0].Reason != "run_failed" || got.Issues.Items[0].Issue.SpaceName != "Alpha" || got.Issues.Items[0].Issue.Version != 3 {
		t.Errorf("issues = %+v", got.Issues)
	}
	if got.Failed.Total != 13 || len(got.Failed.Items) != 2 || got.Failed.Items[0].ID != "t_2" {
		t.Errorf("failed = %+v, want the server's total and order", got.Failed)
	}
	failed := got.Failed.Items[1]
	if failed.OriginKind != "issue" || failed.OriginName != "Release notes" || failed.Error != "model refused" ||
		failed.At != "2026-09-19T01:00:00Z" || failed.PortalPath != "#/spaces/s_a/tasks/t_1" || failed.SpaceName != "Alpha" {
		t.Errorf("failed run = %+v", failed)
	}
	if a := got.Awaiting.Items; len(a) != 1 || a[0].OriginStep != 2 || a[0].SpaceName != "Beta" {
		t.Errorf("awaiting = %+v", got.Awaiting)
	}
	r := got.Requests.Items
	if len(r) != 2 || r[0].ID != "r_1" || r[0].Summary != "Approve the release?" || r[0].PortalPath != "#/spaces/s_a/workflow-runs/wr_1" {
		t.Fatalf("requests = %+v, want the first line of the prompt", r)
	}
	if r[1].Summary != "Which region?" {
		t.Errorf("question request summary = %q", r[1].Summary)
	}
}

// A failed read is an error, never an empty answer.
func TestListNeedsMeReportsAFailedRead(t *testing.T) {
	needsMeServer(t, true)

	if got, err := NewApp().ListNeedsMe(); err == nil {
		t.Fatalf("got %+v, want an error", got)
	}
}

func TestListNeedsMeRequiresALogin(t *testing.T) {
	t.Setenv(config.EnvKeyBuildmaxHome, t.TempDir())
	if _, err := NewApp().ListNeedsMe(); err == nil || !strings.Contains(err.Error(), "sign in") {
		t.Fatalf("err = %v, want a sign-in message", err)
	}
}

// Portal pages open on the signed-in server, and nothing but a Portal route
// is opened.
func TestOpenInPortalOpensARouteOnTheSignedInServer(t *testing.T) {
	server := needsMeServer(t, false)
	app := NewApp()
	var opened []string
	app.signIns.open = func(_ context.Context, url string) { opened = append(opened, url) }

	if err := app.OpenInPortal("#/spaces/s_a/tasks/t_1"); err != nil {
		t.Fatalf("OpenInPortal: %v", err)
	}
	if err := app.OpenInPortal("https://elsewhere.example.com"); err == nil {
		t.Error("an address outside Portal's routes was accepted")
	}
	if len(opened) != 1 || opened[0] != server+"/#/spaces/s_a/tasks/t_1" {
		t.Fatalf("opened = %v", opened)
	}
}
