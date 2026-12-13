package db

import (
	"errors"
	"testing"

	"github.com/icloudbb/buildmax/internal/core/apierr"
	coreplugin "github.com/icloudbb/buildmax/internal/core/plugin"
	coretask "github.com/icloudbb/buildmax/internal/core/task"
)

// envEntries is a small ordered set used across the environment tests: one
// baseline entry and one autonomous Task-scoped addition.
func envEntries() []coreplugin.EnvironmentEntry {
	return []coreplugin.EnvironmentEntry{
		{
			PluginName: "search", Version: "1.2.0", Digest: "sha256:" + hex64('a'),
			Installer: coreplugin.EntryInstallerBaseline, Scope: coreplugin.EntryScopeSpace,
		},
		{
			PluginName: "grep", Version: "0.9.1", Digest: "sha256:" + hex64('b'),
			Source:    coreplugin.ReleaseSource{RemoteURL: "https://example.test/grep", Commit: "deadbeef"},
			Installer: coreplugin.EntryInstallerAutonomous, Scope: coreplugin.EntryScopeTask,
		},
	}
}

func TestFinalizePluginEnvironmentIsImmutableAndIdempotent(t *testing.T) {
	s, spaceID, taskID, runID := seedTaskForCheckpoint(t)
	ctx := t.Context()

	entries := envEntries()
	env, err := s.FinalizePluginEnvironment(ctx, coreplugin.CreateEnvironmentInput{
		SpaceID: spaceID, TaskID: taskID, SourceTaskRunID: runID, Entries: entries,
	})
	if err != nil {
		t.Fatalf("finalize environment: %v", err)
	}
	if env.ID == "" || len(env.Entries) != 2 {
		t.Fatalf("finalize returned %+v, want a handle and 2 entries", env)
	}

	// The revision reads back with its entries and provenance intact.
	got, err := s.GetPluginEnvironment(ctx, env.ID)
	if err != nil {
		t.Fatalf("GetPluginEnvironment: %v", err)
	}
	if got.SourceTaskRunID != runID || got.SpaceID != spaceID || got.TaskID != taskID {
		t.Errorf("owners = space %q task %q run %q, want %q/%q/%q",
			got.SpaceID, got.TaskID, got.SourceTaskRunID, spaceID, taskID, runID)
	}
	if got.Entries[1].Installer != coreplugin.EntryInstallerAutonomous ||
		got.Entries[1].Scope != coreplugin.EntryScopeTask ||
		got.Entries[1].Source.Commit != "deadbeef" {
		t.Errorf("autonomous entry did not round-trip: %+v", got.Entries[1])
	}

	// Idempotent: the same run and identical entries return the same revision.
	again, err := s.FinalizePluginEnvironment(ctx, coreplugin.CreateEnvironmentInput{
		SpaceID: spaceID, TaskID: taskID, SourceTaskRunID: runID, Entries: envEntries(),
	})
	if err != nil {
		t.Fatalf("finalize environment (idempotent): %v", err)
	}
	if again.ID != env.ID {
		t.Errorf("idempotent finalize returned %q, want the first revision %q", again.ID, env.ID)
	}

	// Conflict: the same run with different entries never rewrites the accepted
	// revision.
	changed := envEntries()
	changed[1].Version = "9.9.9"
	if _, err := s.FinalizePluginEnvironment(ctx, coreplugin.CreateEnvironmentInput{
		SpaceID: spaceID, TaskID: taskID, SourceTaskRunID: runID, Entries: changed,
	}); !errors.Is(err, coreplugin.ErrEnvironmentConflict) {
		t.Errorf("conflicting finalize error = %v, want ErrEnvironmentConflict", err)
	}
}

func TestFinalizePluginEnvironmentRejectsEmptyAndInvalidEntries(t *testing.T) {
	s, spaceID, taskID, runID := seedTaskForCheckpoint(t)
	ctx := t.Context()

	if _, err := s.FinalizePluginEnvironment(ctx, coreplugin.CreateEnvironmentInput{
		SpaceID: spaceID, TaskID: taskID, SourceTaskRunID: runID, Entries: nil,
	}); !errors.Is(err, coreplugin.ErrEnvironmentEmpty) {
		t.Errorf("empty entries error = %v, want ErrEnvironmentEmpty", err)
	}

	bad := []coreplugin.EnvironmentEntry{{
		PluginName: "search", Version: "1.0.0", Digest: "sha256:" + hex64('a'),
		Installer: "bogus", Scope: coreplugin.EntryScopeSpace,
	}}
	if _, err := s.FinalizePluginEnvironment(ctx, coreplugin.CreateEnvironmentInput{
		SpaceID: spaceID, TaskID: taskID, SourceTaskRunID: runID, Entries: bad,
	}); !errors.Is(err, coreplugin.ErrEnvironmentInvalidEntry) {
		t.Errorf("invalid installer error = %v, want ErrEnvironmentInvalidEntry", err)
	}
}

func TestPluginEnvironmentChainsBaseAndResolvesRunPointer(t *testing.T) {
	s, spaceID, taskID, run1 := seedTaskForCheckpoint(t)
	ctx := t.Context()

	base, err := s.FinalizePluginEnvironment(ctx, coreplugin.CreateEnvironmentInput{
		SpaceID: spaceID, TaskID: taskID, SourceTaskRunID: run1, Entries: envEntries(),
	})
	if err != nil {
		t.Fatalf("finalize base environment: %v", err)
	}

	finishRun(t, s, ctx, run1)
	run2, err := s.CreateTaskRun(ctx, coretask.CreateRunInput{
		TaskID: taskID, Input: "continue", CreatedBy: newTestUser(t, s, "envc2"),
	})
	if err != nil {
		t.Fatalf("CreateTaskRun: %v", err)
	}

	// A successor revision chains to the base.
	next := append(envEntries(), coreplugin.EnvironmentEntry{
		PluginName: "fmt", Version: "2.0.0", Digest: "sha256:" + hex64('c'),
		Installer: coreplugin.EntryInstallerAutonomous, Scope: coreplugin.EntryScopeTask,
	})
	successor, err := s.FinalizePluginEnvironment(ctx, coreplugin.CreateEnvironmentInput{
		SpaceID: spaceID, TaskID: taskID, SourceTaskRunID: run2.ID,
		BaseEnvironmentID: &base.ID, Entries: next,
	})
	if err != nil {
		t.Fatalf("finalize successor environment: %v", err)
	}
	if successor.BaseEnvironmentID == nil || *successor.BaseEnvironmentID != base.ID {
		t.Errorf("successor base = %v, want %q", successor.BaseEnvironmentID, base.ID)
	}

	// A run with no base pointer resolves to nil, the common case.
	if got, err := s.GetRunPluginEnvironmentBase(ctx, run2.ID); err != nil || got != nil {
		t.Errorf("GetRunPluginEnvironmentBase(no base) = (%v, %v), want (nil, nil)", got, err)
	}

	// Once the run's base pointer is set, it resolves to the revision — the same
	// wiring the capability-handoff orchestration will use for a successor run.
	if err := s.db.WithContext(ctx).Exec(
		"UPDATE task_run SET plugin_environment_base_id = (SELECT id FROM plugin_environment WHERE public_id = ?) WHERE public_id = ?",
		base.ID, run2.ID,
	).Error; err != nil {
		t.Fatalf("set run2 environment base: %v", err)
	}
	resolved, err := s.GetRunPluginEnvironmentBase(ctx, run2.ID)
	if err != nil {
		t.Fatalf("GetRunPluginEnvironmentBase: %v", err)
	}
	if resolved == nil || resolved.ID != base.ID {
		t.Errorf("resolved base = %v, want %q", resolved, base.ID)
	}
}

func runningRun(t *testing.T, s *Store, runPublicID string) {
	t.Helper()
	if err := s.db.WithContext(t.Context()).Model(&taskRunRow{}).Where("public_id = ?", runPublicID).
		Update("status", string(coretask.RunStatusRunning)).Error; err != nil {
		t.Fatalf("start run %s: %v", runPublicID, err)
	}
}

func stagedEntry(name, version string, c byte) coreplugin.EnvironmentEntry {
	return coreplugin.EnvironmentEntry{
		PluginName: name, Version: version, Digest: "sha256:" + hex64(c),
		Installer: coreplugin.EntryInstallerAutonomous, Scope: coreplugin.EntryScopeTask,
		AddedBy: "u_1", AddedInTaskRunID: "run",
	}
}

func checkpointFor(spaceID, taskID, runID string, base *string, kind coretask.CheckpointKind, c byte) coretask.FinalizeCheckpointInput {
	return coretask.FinalizeCheckpointInput{
		SpaceID: spaceID, TaskID: taskID, SourceTaskRunID: runID, BaseCheckpointID: base,
		Kind: kind, PayloadFormat: coretask.PayloadFormatTarZstV1,
		PayloadSHA256: hex64(c), StorageKey: "k/" + string(c), SizeBytes: 10, UncompressedBytes: 20, EntryCount: 3,
	}
}

// What a run stages reaches the Task only with its successful result: in the
// transaction that advances the workspace head, as a revision recording the
// baseline it loaded and the addition. A Continue is based on that revision; a
// Retry on the repeated run's base; a partial commits nothing.
func TestStagedPluginsCommitWithTheSuccessfulCheckpoint(t *testing.T) {
	s, spaceID, taskID, run1 := seedTaskForCheckpoint(t)
	ctx := t.Context()

	if _, _, err := s.StageTaskRunPluginEntry(ctx, run1, stagedEntry("docs", "1.0.0", 'd'), false); !errors.Is(err, apierr.ErrNotFound) {
		t.Fatalf("staging on a run that is not executing = %v, want ErrNotFound", err)
	}
	seed, err := s.FinalizeWorkspaceCheckpoint(ctx, checkpointFor(spaceID, taskID, run1, nil, coretask.CheckpointKindSeed, 'a'))
	if err != nil {
		t.Fatalf("finalize seed: %v", err)
	}
	finishRun(t, s, ctx, run1)

	run2, err := s.CreateTaskRun(ctx, coretask.CreateRunInput{TaskID: taskID, Input: "continue", CreatedBy: newTestUser(t, s, "env2")})
	if err != nil {
		t.Fatalf("CreateTaskRun: %v", err)
	}
	run2 = reread(t, s, run2.ID)
	if run2.WorkspaceBaseCheckpointID == nil || *run2.WorkspaceBaseCheckpointID != seed.ID || run2.PluginEnvironmentBaseID != nil {
		t.Fatalf("run2 bases = workspace %v environment %v", run2.WorkspaceBaseCheckpointID, run2.PluginEnvironmentBaseID)
	}
	runningRun(t, s, run2.ID)
	baseline := coreplugin.Pin{PluginName: "search", Version: "1.2.0", Digest: "sha256:" + hex64('b')}
	if err := s.RecordTaskRunPluginPins(ctx, run2.ID, []coreplugin.Pin{baseline}); err != nil {
		t.Fatalf("RecordTaskRunPluginPins: %v", err)
	}
	if _, added, err := s.StageTaskRunPluginEntry(ctx, run2.ID, stagedEntry("docs", "1.0.0", 'd'), false); err != nil || !added {
		t.Fatalf("stage = added %t, %v", added, err)
	}
	if got, added, err := s.StageTaskRunPluginEntry(ctx, run2.ID, stagedEntry("docs", "2.0.0", 'e'), false); err != nil || added || got.Version != "1.0.0" {
		t.Fatalf("restage = %+v added %t, %v; want the first staging", got, added, err)
	}
	staged, err := s.GetTaskRun(ctx, run2.ID)
	if err != nil || len(staged.PluginEnvironmentPending) != 1 || staged.PluginEnvironmentStatus != string(coretask.PluginEnvironmentPending) {
		t.Fatalf("staged run = %+v, %v", staged, err)
	}

	if _, err := s.FinalizeWorkspaceCheckpoint(ctx, checkpointFor(spaceID, taskID, run2.ID, &seed.ID, coretask.CheckpointKindSuccessful, 'c')); err != nil {
		t.Fatalf("finalize successful: %v", err)
	}
	committed, err := s.GetTaskRun(ctx, run2.ID)
	if err != nil {
		t.Fatalf("GetTaskRun: %v", err)
	}
	if committed.PluginEnvironmentResultID == nil || committed.PluginEnvironmentStatus != string(coretask.PluginEnvironmentCommitted) {
		t.Fatalf("run2 environment = %v %q, want a committed result", committed.PluginEnvironmentResultID, committed.PluginEnvironmentStatus)
	}
	env, err := s.GetPluginEnvironment(ctx, *committed.PluginEnvironmentResultID)
	if err != nil {
		t.Fatalf("GetPluginEnvironment: %v", err)
	}
	if len(env.Entries) != 2 || env.Entries[0].Installer != coreplugin.EntryInstallerBaseline ||
		env.Entries[1].PluginName != "docs" || env.Entries[1].AddedBy != "u_1" {
		t.Fatalf("revision entries = %+v, want the baseline then docs with its provenance", env.Entries)
	}
	if head := environmentHead(t, s, taskID); head != env.ID {
		t.Fatalf("task environment head = %q, want %q", head, env.ID)
	}

	// Continue starts from the head.
	finishRun(t, s, ctx, run2.ID)
	run3, err := s.CreateTaskRun(ctx, coretask.CreateRunInput{TaskID: taskID, Input: "again", CreatedBy: newTestUser(t, s, "env3")})
	if err != nil {
		t.Fatalf("CreateTaskRun: %v", err)
	}
	run3 = reread(t, s, run3.ID)
	if run3.PluginEnvironmentBaseID == nil || *run3.PluginEnvironmentBaseID != env.ID {
		t.Fatalf("continue environment base = %v, want %q", run3.PluginEnvironmentBaseID, env.ID)
	}

	// A partial commits nothing.
	runningRun(t, s, run3.ID)
	if _, _, err := s.StageTaskRunPluginEntry(ctx, run3.ID, stagedEntry("charts", "1.0.0", 'f'), false); err != nil {
		t.Fatalf("stage on run3: %v", err)
	}
	head := committed.WorkspaceResultCheckpointID
	if _, err := s.FinalizeWorkspaceCheckpoint(ctx, checkpointFor(spaceID, taskID, run3.ID, head, coretask.CheckpointKindPartial, '9')); err != nil {
		t.Fatalf("finalize partial: %v", err)
	}
	if head := environmentHead(t, s, taskID); head != env.ID {
		t.Fatalf("a partial moved the environment head to %q", head)
	}

	// Retry repeats run2's attempt: run2's own base, without its addition.
	finishRun(t, s, ctx, run3.ID)
	retry, err := s.CreateTaskRun(ctx, coretask.CreateRunInput{TaskID: taskID, Input: "retry", RetryOfTaskRunID: &run2.ID, CreatedBy: newTestUser(t, s, "env4")})
	if err != nil {
		t.Fatalf("retry: %v", err)
	}
	retry = reread(t, s, retry.ID)
	if retry.PluginEnvironmentBaseID != nil {
		t.Fatalf("retry environment base = %v, want run2's base (none)", *retry.PluginEnvironmentBaseID)
	}
}

func environmentHead(t *testing.T, s *Store, taskID string) string {
	t.Helper()
	var head string
	s.db.WithContext(t.Context()).Raw(
		"SELECT e.public_id FROM task t JOIN plugin_environment e ON e.id = t.plugin_environment_head_id WHERE t.public_id = ?", taskID,
	).Scan(&head)
	return head
}

// reread reads a run back: a create returns the row before its references
// resolve to public handles.
func reread(t *testing.T, s *Store, runID string) *coretask.Run {
	t.Helper()
	run, err := s.GetTaskRun(t.Context(), runID)
	if err != nil || run == nil {
		t.Fatalf("GetTaskRun %s: %v", runID, err)
	}
	return run
}

// A run that staged with a handoff gets exactly one successor, started in the
// transaction that commits its result and environment: based on both new
// heads, carrying its Agent revision, and marked as a handoff. A repeated
// report starts nothing more.
func TestAHandoffStartsOneSuccessorWithTheCommit(t *testing.T) {
	s, spaceID, taskID, run1 := seedTaskForCheckpoint(t)
	ctx := t.Context()
	seed, err := s.FinalizeWorkspaceCheckpoint(ctx, checkpointFor(spaceID, taskID, run1, nil, coretask.CheckpointKindSeed, 'a'))
	if err != nil {
		t.Fatalf("finalize seed: %v", err)
	}
	finishRun(t, s, ctx, run1)
	revision := 3
	run2, err := s.CreateTaskRun(ctx, coretask.CreateRunInput{TaskID: taskID, Input: "continue", CreatedBy: newTestUser(t, s, "ho2"), AgentRevision: &revision})
	if err != nil {
		t.Fatalf("CreateTaskRun: %v", err)
	}
	runningRun(t, s, run2.ID)
	if _, _, err := s.StageTaskRunPluginEntry(ctx, run2.ID, stagedEntry("docs", "1.0.0", 'd'), false); err != nil {
		t.Fatalf("stage: %v", err)
	}
	// A later repeat of the same add asks for the handoff; the request sticks.
	if _, added, err := s.StageTaskRunPluginEntry(ctx, run2.ID, stagedEntry("docs", "1.0.0", 'd'), true); err != nil || added {
		t.Fatalf("restage with handoff = added %t, %v", added, err)
	}
	finishRun(t, s, ctx, run2.ID)
	finished := reread(t, s, run2.ID)
	if !finished.PluginHandoff {
		t.Fatal("the run's handoff request was not recorded")
	}
	successor := coretask.HandoffSuccessor(finished)
	if successor == nil {
		t.Fatal("HandoffSuccessor = nil for a succeeded run that asked to hand off")
	}

	in := checkpointFor(spaceID, taskID, run2.ID, &seed.ID, coretask.CheckpointKindSuccessful, 'c')
	in.Successor = successor
	result, err := s.FinalizeWorkspaceCheckpoint(ctx, in)
	if err != nil {
		t.Fatalf("finalize successful: %v", err)
	}
	task, err := s.GetTask(ctx, taskID)
	if err != nil || task.LastRunID == nil || *task.LastRunID == run2.ID {
		t.Fatalf("task last run = %v, %v; want a successor", task.LastRunID, err)
	}
	next := reread(t, s, *task.LastRunID)
	if !coretask.HandsOffTo(finished, next) || next.CreatedByType != coretask.RunCreatedByTypeSystem {
		t.Fatalf("successor = trigger %q previous %v by %q", next.TriggerSource, next.PreviousTaskRunID, next.CreatedByType)
	}
	if next.WorkspaceBaseCheckpointID == nil || *next.WorkspaceBaseCheckpointID != result.ID {
		t.Errorf("successor workspace base = %v, want the result %q", next.WorkspaceBaseCheckpointID, result.ID)
	}
	if head := environmentHead(t, s, taskID); next.PluginEnvironmentBaseID == nil || *next.PluginEnvironmentBaseID != head {
		t.Errorf("successor environment base = %v, want the new head %q", next.PluginEnvironmentBaseID, head)
	}
	if next.AgentRevision == nil || *next.AgentRevision != revision || next.Status != "PENDING" {
		t.Errorf("successor = revision %v status %q, want revision %d PENDING", next.AgentRevision, next.Status, revision)
	}

	if _, err := s.FinalizeWorkspaceCheckpoint(ctx, in); err != nil {
		t.Fatalf("repeat finalize: %v", err)
	}
	var runs int64
	s.db.WithContext(ctx).Model(&taskRunRow{}).Where("task_id = (SELECT id FROM task WHERE public_id = ?)", taskID).Count(&runs)
	if runs != 3 {
		t.Fatalf("task has %d runs after a repeated report, want 3", runs)
	}
}

// When the environment cannot be committed, nothing is: no workspace head
// advance, no environment, and no successor. The run's outcome stands and a
// person may Continue from the last durable head.
func TestAFailedEnvironmentCommitStartsNoSuccessor(t *testing.T) {
	s, spaceID, taskID, run1 := seedTaskForCheckpoint(t)
	ctx := t.Context()
	seed, err := s.FinalizeWorkspaceCheckpoint(ctx, checkpointFor(spaceID, taskID, run1, nil, coretask.CheckpointKindSeed, 'a'))
	if err != nil {
		t.Fatalf("finalize seed: %v", err)
	}
	finishRun(t, s, ctx, run1)
	run2, err := s.CreateTaskRun(ctx, coretask.CreateRunInput{TaskID: taskID, Input: "continue", CreatedBy: newTestUser(t, s, "hof")})
	if err != nil {
		t.Fatalf("CreateTaskRun: %v", err)
	}
	runningRun(t, s, run2.ID)
	if _, _, err := s.StageTaskRunPluginEntry(ctx, run2.ID, stagedEntry("docs", "1.0.0", 'd'), true); err != nil {
		t.Fatalf("stage: %v", err)
	}
	finishRun(t, s, ctx, run2.ID)
	// A base revision that no longer resolves makes the commit fail.
	if err := s.db.WithContext(ctx).Model(&taskRunRow{}).Where("public_id = ?", run2.ID).
		Update("plugin_environment_base_id", uint64(1<<62)).Error; err != nil {
		t.Fatalf("break base: %v", err)
	}
	in := checkpointFor(spaceID, taskID, run2.ID, &seed.ID, coretask.CheckpointKindSuccessful, 'c')
	in.Successor = coretask.HandoffSuccessor(reread(t, s, run2.ID))
	if in.Successor == nil {
		t.Fatal("HandoffSuccessor = nil")
	}
	if _, err := s.FinalizeWorkspaceCheckpoint(ctx, in); err == nil {
		t.Fatal("finalize succeeded over an environment that cannot commit")
	}
	task, err := s.GetTask(ctx, taskID)
	if err != nil {
		t.Fatalf("GetTask: %v", err)
	}
	if task.LastRunID == nil || *task.LastRunID != run2.ID {
		t.Errorf("task last run = %v, want run2 and no successor", task.LastRunID)
	}
	var head string
	s.db.WithContext(ctx).Raw("SELECT c.public_id FROM task t JOIN workspace_checkpoint c ON c.id = t.workspace_head_checkpoint_id WHERE t.public_id = ?", taskID).Scan(&head)
	if head != seed.ID {
		t.Errorf("workspace head = %q, want the seed %q", head, seed.ID)
	}
	if head := environmentHead(t, s, taskID); head != "" {
		t.Errorf("environment head = %q, want none", head)
	}
}
