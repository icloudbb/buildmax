package task

import (
	"strings"
	"testing"

	coreplugin "github.com/icloudbb/buildmax/internal/core/plugin"
)

func handoffRun() *Run {
	revision, network, filesystem := 7, "restricted", "workspace"
	return &Run{
		ID: "run_1", TaskID: "tk_1", CreatedBy: "u_1", Status: string(RunStatusSucceeded),
		PluginHandoff: true, AgentRevision: &revision,
		SandboxNetworkTier: &network, SandboxFilesystemTier: &filesystem,
		PluginEnvironmentPending: []coreplugin.EnvironmentEntry{
			{PluginName: "docs", Version: "1.0.0"}, {PluginName: "charts", Version: "2.1.0"},
		},
	}
}

// The successor continues the same execution: the same Task, principal, Agent
// revision, and sandbox tiers, told which plugins it now has, under one key.
func TestHandoffSuccessorContinuesTheSameExecution(t *testing.T) {
	run := handoffRun()
	got := HandoffSuccessor(run)
	if got == nil {
		t.Fatal("HandoffSuccessor = nil")
	}
	if got.TaskID != "tk_1" || got.CreatedBy != "u_1" || got.CreatedByType != RunCreatedByTypeSystem ||
		got.TriggerSource != RunTriggerSourcePluginHandoff {
		t.Errorf("provenance = %+v", got)
	}
	if *got.AgentRevision != 7 || *got.SandboxNetworkTier != "restricted" || *got.SandboxFilesystemTier != "workspace" {
		t.Errorf("successor did not carry the run's revision and tiers: %+v", got)
	}
	if !strings.Contains(got.Input, "docs@1.0.0, charts@2.1.0") {
		t.Errorf("input = %q, want the plugins it now has", got.Input)
	}
	if got.IdempotencyKey == nil || *got.IdempotencyKey != HandoffIdempotencyKey("run_1") {
		t.Errorf("key = %v", got.IdempotencyKey)
	}
}

func TestHandoffSuccessorOnlyForASucceededRunThatAsked(t *testing.T) {
	for name, change := range map[string]func(*Run){
		"did not ask":     func(r *Run) { r.PluginHandoff = false },
		"failed":          func(r *Run) { r.Status = string(RunStatusFailed) },
		"asked questions": func(r *Run) { r.Questions = []byte(`[{"question":"which?"}]`) },
		"staged nothing":  func(r *Run) { r.PluginEnvironmentPending = nil },
	} {
		run := handoffRun()
		change(run)
		if got := HandoffSuccessor(run); got != nil {
			t.Errorf("%s: successor = %+v, want none", name, got)
		}
	}
}

func TestHandsOffToNamesOnlyTheRunsSuccessor(t *testing.T) {
	prev := handoffRun()
	other := "run_0"
	for name, tc := range map[string]struct {
		next *Run
		want bool
	}{
		"successor":     {&Run{TriggerSource: RunTriggerSourcePluginHandoff, PreviousTaskRunID: &prev.ID}, true},
		"user continue": {&Run{TriggerSource: RunTriggerSourcePortalTaskRerun, PreviousTaskRunID: &prev.ID}, false},
		"another's":     {&Run{TriggerSource: RunTriggerSourcePluginHandoff, PreviousTaskRunID: &other}, false},
		"none":          {nil, false},
	} {
		if got := HandsOffTo(prev, tc.next); got != tc.want {
			t.Errorf("%s: HandsOffTo = %t, want %t", name, got, tc.want)
		}
	}
}

func TestIsWorkflowStep(t *testing.T) {
	var none *Task
	if none.IsWorkflowStep() || (&Task{}).IsWorkflowStep() || (&Task{Origin: &Origin{Kind: OriginIssue}}).IsWorkflowStep() {
		t.Error("a Task no Workflow dispatched reads as a workflow step")
	}
	if !(&Task{Origin: &Origin{Kind: OriginWorkflow}}).IsWorkflowStep() {
		t.Error("a Workflow step's Task does not read as one")
	}
}
