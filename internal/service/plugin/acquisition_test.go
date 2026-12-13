package plugin

import (
	"context"
	"errors"
	"testing"

	coreaudit "github.com/icloudbb/buildmax/internal/core/audit"
	coreplugin "github.com/icloudbb/buildmax/internal/core/plugin"
	"github.com/icloudbb/buildmax/internal/mock"
)

const (
	testRun       = "run_1"
	testPrincipal = "u_owner"
)

func newAcquisitionService(t *testing.T, curation coreplugin.Curation, acquisition coreplugin.Acquisition) (*Service, *mock.MockPluginStore, *mock.MockPluginEnvironmentStore, *fakeAudit) {
	t.Helper()
	s, catalog, _, events := newActivationService(t, curation)
	if err := s.Spaces.SetSpacePluginAcquisition(context.Background(), testSpace, acquisition); err != nil {
		t.Fatalf("SetSpacePluginAcquisition: %v", err)
	}
	envs := mock.NewMockPluginEnvironmentStore()
	s.Environments = envs
	return s, catalog, envs, events
}

func addInput(name string, loaded ...coreplugin.Pin) AddToTaskInput {
	return AddToTaskInput{SpaceID: testSpace, TaskRunID: testRun, PluginName: name, PrincipalID: testPrincipal, Loaded: loaded}
}

func TestAddToTaskIsRefusedUnlessTheSpaceAllowsIt(t *testing.T) {
	s, catalog, envs, _ := newAcquisitionService(t, coreplugin.CurationOpen, coreplugin.AcquisitionOff)
	publishInto(t, catalog, "docs", "1.0.0", skillOnly())

	_, err := s.AddToTask(context.Background(), addInput("docs"))
	if !errors.Is(err, ErrAcquisitionOff) {
		t.Fatalf("err = %v, want ErrAcquisitionOff", err)
	}
	if len(envs.Staged[testRun]) != 0 {
		t.Fatalf("a refused add staged %v", envs.Staged[testRun])
	}
	if got, _ := s.Activations.GetPluginActivation(context.Background(), testSpace, "docs"); got != nil {
		t.Fatal("a refused add activated the plugin")
	}
}

func TestAddToTaskInACuratedSpaceTakesOnlyAnActivatedPin(t *testing.T) {
	s, catalog, envs, events := newAcquisitionService(t, coreplugin.CurationCurated, coreplugin.AcquisitionCatalog)
	ctx := context.Background()
	publishInto(t, catalog, "docs", "1.0.0", skillOnly())
	publishInto(t, catalog, "unactivated", "1.0.0", skillOnly())
	if _, err := s.Activate(ctx, ActivateInput{SpaceID: testSpace, PluginName: "docs", ActorID: testAdmin}); err != nil {
		t.Fatalf("Activate: %v", err)
	}
	publishInto(t, catalog, "docs", "2.0.0", skillOnly())

	if _, err := s.AddToTask(ctx, addInput("unactivated")); !errors.Is(err, ErrNotActivated) {
		t.Fatalf("unactivated err = %v, want ErrNotActivated", err)
	}
	got, err := s.AddToTask(ctx, addInput("docs"))
	if err != nil {
		t.Fatalf("AddToTask: %v", err)
	}
	if got.Outcome != AddStaged || got.Activated || got.Entry.Version != "1.0.0" {
		t.Fatalf("result = %+v, want docs staged at its 1.0.0 pin", got)
	}
	staged := envs.Staged[testRun]
	if len(staged) != 1 || staged[0].Installer != coreplugin.EntryInstallerAutonomous ||
		staged[0].Scope != coreplugin.EntryScopeTask || staged[0].AddedBy != testPrincipal || staged[0].AddedInTaskRunID != testRun {
		t.Fatalf("staged = %+v", staged)
	}
	var added *coreaudit.Event
	for i := range events.events {
		if events.events[i].Action == coreaudit.PluginTaskAdded {
			added = &events.events[i]
		}
	}
	if added == nil || added.ActorID != testPrincipal || added.TaskRunID != testRun {
		t.Fatalf("task-added audit = %+v", added)
	}

	again, err := s.AddToTask(ctx, addInput("docs"))
	if err != nil || again.Outcome != AddAlreadyStaged {
		t.Fatalf("repeat = %+v, %v; want already_staged", again, err)
	}
	if len(envs.Staged[testRun]) != 1 {
		t.Fatalf("a repeat staged twice: %v", envs.Staged[testRun])
	}
}

func TestAddToTaskInAnOpenSpaceActivatesForThePrincipalAndRun(t *testing.T) {
	s, catalog, _, events := newAcquisitionService(t, coreplugin.CurationOpen, coreplugin.AcquisitionCatalog)
	ctx := context.Background()
	publishInto(t, catalog, "docs", "1.0.0", skillOnly())
	publishInto(t, catalog, "hooked", "1.0.0", withHook())

	if _, err := s.AddToTask(ctx, addInput("hooked")); !errors.Is(err, ErrExecutableContent) && !errors.Is(err, ErrNoActivatableRelease) {
		t.Fatalf("hooked err = %v; the executable-content gate must still apply", err)
	}
	got, err := s.AddToTask(ctx, addInput("docs"))
	if err != nil {
		t.Fatalf("AddToTask: %v", err)
	}
	if got.Outcome != AddStaged || !got.Activated {
		t.Fatalf("result = %+v, want staged and activated", got)
	}
	activation, _ := s.Activations.GetPluginActivation(ctx, testSpace, "docs")
	if activation == nil || activation.Origin != coreplugin.ActivationAutomatic {
		t.Fatalf("activation = %+v, want an automatic one", activation)
	}
	var activated *coreaudit.Event
	for i := range events.events {
		if events.events[i].Action == coreaudit.PluginActivated {
			activated = &events.events[i]
		}
	}
	if activated == nil || activated.ActorID != testPrincipal || activated.TaskRunID != testRun {
		t.Fatalf("activation audit = %+v, want the principal and the run", activated)
	}
}

func TestAddToTaskOfALoadedPluginAddsNothing(t *testing.T) {
	s, catalog, envs, _ := newAcquisitionService(t, coreplugin.CurationOpen, coreplugin.AcquisitionCatalog)
	publishInto(t, catalog, "docs", "1.0.0", skillOnly())
	loaded := coreplugin.Pin{PluginName: "docs", Version: "0.9.0", Digest: "sha256:old"}

	got, err := s.AddToTask(context.Background(), addInput("docs", loaded))
	if err != nil || got.Outcome != AddAlreadyLoaded || got.Entry.Version != "0.9.0" {
		t.Fatalf("result = %+v, %v; want already_loaded at the loaded pin", got, err)
	}
	if len(envs.Staged[testRun]) != 0 {
		t.Fatalf("staged %v for a loaded plugin", envs.Staged[testRun])
	}
}

func TestTaskAdditionPinsCarryTheStagedReleaseWhileItIsInTheCeiling(t *testing.T) {
	s, catalog, envs, _ := newAcquisitionService(t, coreplugin.CurationCurated, coreplugin.AcquisitionCatalog)
	ctx := context.Background()
	for _, name := range []string{"docs", "review"} {
		publishInto(t, catalog, name, "1.0.0", skillOnly())
		if _, err := s.Activate(ctx, ActivateInput{SpaceID: testSpace, PluginName: name, ActorID: testAdmin}); err != nil {
			t.Fatalf("Activate %s: %v", name, err)
		}
	}
	docs := autonomousEntry("docs", "1.0.0")
	envs.Environments["env_1"] = &coreplugin.PluginEnvironment{ID: "env_1", Entries: []coreplugin.EnvironmentEntry{
		{PluginName: "review", Version: "1.0.0", Digest: "sha256:review1.0.0", Installer: coreplugin.EntryInstallerBaseline, Scope: coreplugin.EntryScopeSpace},
		docs,
		autonomousEntry("review", "1.0.0"),
	}}
	base := "env_1"
	baseline := []coreplugin.Pin{{PluginName: "review", Version: "1.0.0", Digest: "sha256:review1.0.0"}}

	// A newer pin does not move an addition; the baseline wins a name clash.
	publishInto(t, catalog, "docs", "2.0.0", skillOnly())
	if _, err := s.MovePin(ctx, ActivateInput{SpaceID: testSpace, PluginName: "docs", Version: "2.0.0", ActorID: testAdmin}); err != nil {
		t.Fatalf("MovePin: %v", err)
	}
	got, err := s.TaskAdditionPins(ctx, testSpace, &base, baseline)
	if err != nil {
		t.Fatalf("TaskAdditionPins: %v", err)
	}
	if len(got) != 1 || got[0] != docs.Pin() {
		t.Fatalf("pins = %+v, want only docs@1.0.0", got)
	}

	if _, err := s.SetActivationEnabled(ctx, testSpace, "docs", false, testAdmin); err != nil {
		t.Fatalf("suspend: %v", err)
	}
	if _, err := s.TaskAdditionPins(ctx, testSpace, &base, baseline); !errors.Is(err, ErrAdditionUnavailable) {
		t.Fatalf("suspended err = %v, want ErrAdditionUnavailable", err)
	}
	if got, err := s.TaskAdditionPins(ctx, testSpace, nil, baseline); err != nil || got != nil {
		t.Fatalf("no base = %v, %v", got, err)
	}
}

func TestSetAcquisitionValidatesAndAudits(t *testing.T) {
	s, _, _, events := newAcquisitionService(t, coreplugin.CurationOpen, coreplugin.AcquisitionOff)
	ctx := context.Background()
	if err := s.SetAcquisition(ctx, testSpace, "sometimes", testAdmin); !errors.Is(err, ErrInvalidAcquisition) {
		t.Fatalf("err = %v, want ErrInvalidAcquisition", err)
	}
	if err := s.SetAcquisition(ctx, testSpace, coreplugin.AcquisitionCatalog, testAdmin); err != nil {
		t.Fatalf("SetAcquisition: %v", err)
	}
	space, _ := s.Spaces.GetSpace(ctx, testSpace)
	if space.PluginAcquisition != coreplugin.AcquisitionCatalog || !events.has(coreaudit.SpacePluginAcquisition) {
		t.Fatalf("acquisition = %q, audited = %t", space.PluginAcquisition, events.has(coreaudit.SpacePluginAcquisition))
	}
}

func autonomousEntry(name, version string) coreplugin.EnvironmentEntry {
	return coreplugin.EnvironmentEntry{
		PluginName: name, Version: version, Digest: "sha256:" + name + version,
		Installer: coreplugin.EntryInstallerAutonomous, Scope: coreplugin.EntryScopeTask,
	}
}

// A handoff request travels with the addition, is refused in a Workflow step's
// run before anything is staged, and is moot for a plugin the run already has.
func TestAddToTaskCarriesTheHandoffRequest(t *testing.T) {
	s, catalog, envs, _ := newAcquisitionService(t, coreplugin.CurationOpen, coreplugin.AcquisitionCatalog)
	publishInto(t, catalog, "docs", "1.0.0", skillOnly())
	ctx := context.Background()

	step := addInput("docs")
	step.Handoff, step.WorkflowStep = true, true
	if _, err := s.AddToTask(ctx, step); !errors.Is(err, ErrHandoffInWorkflowStep) {
		t.Fatalf("workflow step handoff = %v, want ErrHandoffInWorkflowStep", err)
	}
	if len(envs.Staged[testRun]) != 0 {
		t.Fatalf("a refused handoff staged %v", envs.Staged[testRun])
	}

	loaded := addInput("docs", coreplugin.Pin{PluginName: "docs", Version: "0.9.0"})
	loaded.Handoff = true
	if got, err := s.AddToTask(ctx, loaded); err != nil || got.Handoff || envs.Handoff[testRun] {
		t.Fatalf("loaded = %+v, %v; a plugin the run has needs no handoff", got, err)
	}

	in := addInput("docs")
	in.Handoff = true
	got, err := s.AddToTask(ctx, in)
	if err != nil || got.Outcome != AddStaged || !got.Handoff || !envs.Handoff[testRun] {
		t.Fatalf("handoff add = %+v, %v; stored %t", got, err, envs.Handoff[testRun])
	}
}
