package desktop

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/icloudbb/buildmax/internal/config"
)

// needsMeServer answers two Spaces' needs-me reads the way the Space API does.
// broken, when set, names a Space whose read fails.
func needsMeServer(t *testing.T, broken string) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/spaces":
			_, _ = w.Write([]byte(`[{"id":"s_a","name":"Alpha"},{"id":"s_b","name":"Beta"}]`))
		case "/api/spaces/s_a/needs-me":
			if broken == "s_a" {
				w.WriteHeader(http.StatusInternalServerError)
				_, _ = w.Write([]byte(`{"error":"boom"}`))
				return
			}
			_, _ = w.Write([]byte(`{
				"attention_issues":{"items":[{"issue":{"id":"i_1","title":"Release notes","status":"in_progress","version":3,"updated_at":"2026-09-20T00:00:00Z"},"reason":"run_failed"}],"total":1},
				"failed_tasks":{"items":[{"id":"t_1","title":"Draft notes","created_at":"2026-09-19T00:00:00Z","ended_at":"2026-09-19T01:00:00Z","error_message":"model refused","origin":{"kind":"issue","id":"i_1","name":"Release notes"}}],"total":1},
				"awaiting_answer_tasks":{"items":[],"total":0},
				"workflow_requests":{"items":[{"id":"r_1","workflow_run_id":"wr_1","node_id":"approve","kind":"input","prompt":"\n  Approve the release?\nDetails follow.","created_at":"2026-09-18T00:00:00Z"}],"total":1}}`))
		case "/api/spaces/s_b/needs-me":
			_, _ = w.Write([]byte(`{
				"attention_issues":{"items":[],"total":0},
				"failed_tasks":{"items":[{"id":"t_2","title":"Nightly check","created_at":"2026-09-21T00:00:00Z"}],"total":12},
				"awaiting_answer_tasks":{"items":[{"id":"t_3","title":"Pick a region","created_at":"2026-09-21T00:00:00Z","origin":{"kind":"workflow","id":"wr_9","name":"Deploy","step":2}}],"total":1},
				"workflow_requests":{"items":[{"id":"r_2","workflow_run_id":"wr_9","node_id":"region","kind":"question","questions":[{"question":"Which region?"}],"created_at":"2026-09-21T00:00:00Z"}],"total":1}}`))
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	signInTo(t, srv.URL)
	return srv.URL
}

// Home gathers the four groups across Spaces, each item carrying its Space and
// where it opens, and adds the Spaces' totals rather than counting rows.
func TestListNeedsMeGathersEveryGroupAcrossSpaces(t *testing.T) {
	needsMeServer(t, "")

	got, err := NewApp().ListNeedsMe()
	if err != nil {
		t.Fatalf("ListNeedsMe: %v", err)
	}
	if len(got.Warnings) != 0 {
		t.Fatalf("warnings = %v", got.Warnings)
	}
	if len(got.Issues.Items) != 1 || got.Issues.Items[0].Reason != "run_failed" || got.Issues.Items[0].Issue.SpaceName != "Alpha" || got.Issues.Items[0].Issue.Version != 3 {
		t.Errorf("issues = %+v", got.Issues)
	}
	if got.Failed.Total != 13 || len(got.Failed.Items) != 2 || got.Failed.Items[0].ID != "t_2" {
		t.Errorf("failed = %+v, want the Spaces' totals added and the newest first", got.Failed)
	}
	failed := got.Failed.Items[1]
	if failed.OriginKind != "issue" || failed.OriginName != "Release notes" || failed.Error != "model refused" ||
		failed.At != "2026-09-19T01:00:00Z" || failed.PortalPath != "#/spaces/s_a/tasks/t_1" {
		t.Errorf("failed run = %+v", failed)
	}
	if a := got.Awaiting.Items; len(a) != 1 || a[0].OriginStep != 2 || a[0].SpaceName != "Beta" {
		t.Errorf("awaiting = %+v", got.Awaiting)
	}
	r := got.Requests.Items
	if len(r) != 2 || r[0].ID != "r_1" || r[0].Summary != "Approve the release?" || r[0].PortalPath != "#/spaces/s_a/workflow-runs/wr_1" {
		t.Fatalf("requests = %+v, want the oldest first with its first line", r)
	}
	if r[1].Summary != "Which region?" {
		t.Errorf("question request summary = %q", r[1].Summary)
	}
}

// A Space that cannot be read is named, and the other Spaces still list.
func TestListNeedsMeNamesASpaceItCouldNotRead(t *testing.T) {
	needsMeServer(t, "s_a")

	got, err := NewApp().ListNeedsMe()
	if err != nil {
		t.Fatalf("ListNeedsMe: %v", err)
	}
	if len(got.Warnings) != 1 || !strings.Contains(got.Warnings[0], "Alpha") {
		t.Fatalf("warnings = %v, want one naming Alpha", got.Warnings)
	}
	if got.Awaiting.Total != 1 || len(got.Issues.Items) != 0 {
		t.Errorf("got %+v, want Beta's groups alone", got)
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
	server := needsMeServer(t, "")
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
