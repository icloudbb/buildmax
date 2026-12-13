package worker

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	coreplugin "github.com/icloudbb/buildmax/internal/core/plugin"
	corespace "github.com/icloudbb/buildmax/internal/core/space"
	coretask "github.com/icloudbb/buildmax/internal/core/task"
	"github.com/icloudbb/buildmax/internal/infra/pluginwire"
	"github.com/icloudbb/buildmax/internal/mock"
	"github.com/icloudbb/buildmax/internal/service/audit"
	pluginsvc "github.com/icloudbb/buildmax/internal/service/plugin"
)

// newCeilingFixture has the run's space curate its plugins while another space
// activates one of its own, so a read that leaked across spaces would show it.
func newCeilingFixture(t *testing.T, status coretask.RunStatus) (*http.ServeMux, *pluginsvc.Service) {
	t.Helper()
	return newCeilingFixtureFor(t, status, coretask.Task{ID: "tk_1", SpaceID: pluginTestSpace, CreatedBy: "u_1"})
}

func newCeilingFixtureFor(t *testing.T, status coretask.RunStatus, task coretask.Task) (*http.ServeMux, *pluginsvc.Service) {
	t.Helper()
	ctx := context.Background()
	spaces := &mock.MockSpaceStore{Spaces: []corespace.Space{
		{ID: pluginTestSpace, Name: "Run space", PluginCuration: coreplugin.CurationCurated},
		{ID: "tm_other", Name: "Other", PluginCuration: coreplugin.CurationCurated},
	}}
	catalog := mock.NewMockPluginStore()
	svc := &pluginsvc.Service{
		Catalog: catalog, Activations: mock.NewMockPluginActivationStore(), Spaces: spaces,
		Audit: audit.NewRecorder(&mock.MockAuditStore{}),
	}
	for _, name := range []string{"code-review", "other-only", "unactivated"} {
		if _, err := catalog.CreatePlugin(ctx, coreplugin.CreateInput{Name: name, CreatedBy: "u_1"}); err != nil {
			t.Fatalf("CreatePlugin: %v", err)
		}
		if _, err := catalog.CreatePluginRelease(ctx, coreplugin.CreateReleaseInput{
			PluginName: name, Version: "1.0.0", Digest: "sha256:" + name, ObjectKey: "bm/" + name,
			Inspection: coreplugin.Inspection{Skills: []string{name + "-skill"}}, PublishedBy: "u_1",
		}); err != nil {
			t.Fatalf("CreatePluginRelease: %v", err)
		}
	}
	for space, name := range map[string]string{pluginTestSpace: "code-review", "tm_other": "other-only"} {
		if _, err := svc.Activate(ctx, pluginsvc.ActivateInput{SpaceID: space, PluginName: name, ActorID: "u_1"}); err != nil {
			t.Fatalf("Activate: %v", err)
		}
	}
	runs := &mock.MockTaskRunStore{
		Runs:     []coretask.Run{{ID: pluginTestRun, TaskID: "tk_1", Status: string(status)}},
		TaskList: []coretask.Task{task},
	}
	h := New(Config{JWTSecret: workerTestSecret, TaskRuns: runs, Plugins: svc})
	mux := http.NewServeMux()
	h.Register(mux)
	return mux, svc
}

func getAsRun(t *testing.T, mux *http.ServeMux, path string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.Header.Set("Authorization", "Bearer "+runTokenFor(t, pluginTestRun, "tk_1"))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func TestARunReadsOnlyItsOwnSpacesCeiling(t *testing.T) {
	mux, _ := newCeilingFixture(t, coretask.RunStatusRunning)
	base := "/api/worker/task-runs/" + pluginTestRun + "/available-plugins"

	rec := getAsRun(t, mux, base)
	if rec.Code != http.StatusOK {
		t.Fatalf("search: %d %s", rec.Code, rec.Body)
	}
	var page pluginwire.AvailablePluginsResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if page.Available != 1 || len(page.Plugins) != 1 || page.Plugins[0].Name != "code-review" {
		t.Fatalf("a run saw %+v; want only its own space's activation", page)
	}
	// The space comes from the run; there is no parameter to name another.
	rec = getAsRun(t, mux, base+"?q=other&space_id=tm_other")
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil || page.Matches != 0 {
		t.Fatalf("search for another space's plugin = %+v, %v", page, err)
	}

	rec = getAsRun(t, mux, base+"/code-review")
	var one pluginwire.AvailablePlugin
	if err := json.Unmarshal(rec.Body.Bytes(), &one); err != nil || one.Inspection.Skills[0] != "code-review-skill" || !one.Activated {
		t.Fatalf("inspect = %d %+v, %v", rec.Code, one, err)
	}
	for _, name := range []string{"other-only", "unactivated"} {
		if rec := getAsRun(t, mux, base+"/"+name); rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("inspect %s: %d, want 422 (%s)", name, rec.Code, rec.Body)
		}
	}
	if rec := getAsRun(t, mux, base+"/missing"); rec.Code != http.StatusNotFound {
		t.Fatalf("inspect missing: %d", rec.Code)
	}
}

func TestAFinishedRunCannotReadTheCeiling(t *testing.T) {
	mux, _ := newCeilingFixture(t, coretask.RunStatusSucceeded)
	rec := getAsRun(t, mux, "/api/worker/task-runs/"+pluginTestRun+"/available-plugins")
	if rec.Code == http.StatusOK {
		t.Fatalf("a finished run read the ceiling: %s", rec.Body)
	}
}

func postAsRun(t *testing.T, mux *http.ServeMux, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+runTokenFor(t, pluginTestRun, "tk_1"))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func TestARunAddsAPluginToItsTaskOnlyWhenItsSpaceAllows(t *testing.T) {
	mux, svc := newCeilingFixture(t, coretask.RunStatusRunning)
	envs := mock.NewMockPluginEnvironmentStore()
	svc.Environments = envs
	path := "/api/worker/task-runs/" + pluginTestRun + "/task-plugins"

	if rec := postAsRun(t, mux, path, `{"plugin_name":"code-review"}`); rec.Code != http.StatusForbidden ||
		!strings.Contains(rec.Body.String(), "space admin") {
		t.Fatalf("acquisition off = %d %s, want 403 that says who can allow it", rec.Code, rec.Body.String())
	}
	if len(envs.Staged) != 0 {
		t.Fatalf("a refused add staged %v", envs.Staged)
	}

	if err := svc.Spaces.SetSpacePluginAcquisition(context.Background(), pluginTestSpace, coreplugin.AcquisitionCatalog); err != nil {
		t.Fatalf("allow: %v", err)
	}
	for body, want := range map[string]int{
		`{"plugin_name":"other-only"}`:  http.StatusUnprocessableEntity,
		`{"plugin_name":"unactivated"}`: http.StatusUnprocessableEntity,
		`{"plugin_name":"missing"}`:     http.StatusNotFound,
		`{}`:                            http.StatusBadRequest,
	} {
		if rec := postAsRun(t, mux, path, body); rec.Code != want {
			t.Errorf("%s = %d %s, want %d", body, rec.Code, rec.Body.String(), want)
		}
	}

	rec := postAsRun(t, mux, path, `{"plugin_name":"code-review"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("add = %d %s", rec.Code, rec.Body.String())
	}
	var got pluginwire.AddTaskPluginResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.Outcome != "staged" || got.Version != "1.0.0" {
		t.Fatalf("response = %+v", got)
	}
	staged := envs.Staged[pluginTestRun]
	if len(staged) != 1 || staged[0].AddedBy != "u_1" {
		t.Fatalf("staged = %+v, want code-review attributed to the Task's principal", staged)
	}
}

func TestOnlyAnExecutingRunAddsAPlugin(t *testing.T) {
	mux, svc := newCeilingFixture(t, coretask.RunStatusSucceeded)
	svc.Environments = mock.NewMockPluginEnvironmentStore()
	rec := postAsRun(t, mux, "/api/worker/task-runs/"+pluginTestRun+"/task-plugins", `{"plugin_name":"code-review"}`)
	if rec.Code != http.StatusConflict {
		t.Fatalf("finished run = %d, want 409", rec.Code)
	}
}

// --handoff is recorded with the addition and echoed back, except in a
// Workflow step's run: its Workflow decides what runs next.
func TestARunAsksToHandOffUnlessItIsAWorkflowStep(t *testing.T) {
	path := "/api/worker/task-runs/" + pluginTestRun + "/task-plugins"
	allow := func(t *testing.T, svc *pluginsvc.Service) *mock.MockPluginEnvironmentStore {
		t.Helper()
		envs := mock.NewMockPluginEnvironmentStore()
		svc.Environments = envs
		if err := svc.Spaces.SetSpacePluginAcquisition(context.Background(), pluginTestSpace, coreplugin.AcquisitionCatalog); err != nil {
			t.Fatalf("allow: %v", err)
		}
		return envs
	}

	mux, svc := newCeilingFixture(t, coretask.RunStatusRunning)
	envs := allow(t, svc)
	rec := postAsRun(t, mux, path, `{"plugin_name":"code-review","handoff":true}`)
	var got pluginwire.AddTaskPluginResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("add = %d %s", rec.Code, rec.Body.String())
	}
	if !got.Handoff || !envs.Handoff[pluginTestRun] {
		t.Fatalf("handoff = response %t, stored %t; want both", got.Handoff, envs.Handoff[pluginTestRun])
	}

	step := coretask.Task{ID: "tk_1", SpaceID: pluginTestSpace, CreatedBy: "u_1",
		Origin: &coretask.Origin{Kind: coretask.OriginWorkflow, ID: "wr_1"}}
	mux, svc = newCeilingFixtureFor(t, coretask.RunStatusRunning, step)
	envs = allow(t, svc)
	rec = postAsRun(t, mux, path, `{"plugin_name":"code-review","handoff":true}`)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "workflow") {
		t.Fatalf("workflow step handoff = %d %s, want 409 naming the workflow", rec.Code, rec.Body.String())
	}
	if len(envs.Staged) != 0 {
		t.Fatalf("a refused handoff staged %v", envs.Staged)
	}
	if rec := postAsRun(t, mux, path, `{"plugin_name":"code-review"}`); rec.Code != http.StatusOK {
		t.Fatalf("workflow step add without handoff = %d %s", rec.Code, rec.Body.String())
	}
}
