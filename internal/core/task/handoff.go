package task

import (
	"strings"
)

// The immediate capability handoff: a run that added plugins to its Task and
// asked to continue with them ends, and the Server starts one successor that
// loads them. See docs/design/plugin-space-distribution.md §16.1.

// IsWorkflowStep reports whether a Workflow step dispatched this Task. Its
// Workflow run owns what happens after each of its runs, so nothing else may
// start one.
func (t *Task) IsWorkflowStep() bool {
	return t != nil && t.Origin != nil && t.Origin.Kind == OriginWorkflow
}

// HandoffSuccessor is the run to start when run's successful result commits a
// new Plugin environment, or nil when run did not ask for one. A run that ended
// on questions waits for its answer instead: the person's Continue loads the
// additions anyway.
//
// The successor carries run's Agent revision and sandbox tiers, because it is
// the same execution continued, not a new request.
func HandoffSuccessor(run *Run) *CreateRunInput {
	if run == nil || !run.PluginHandoff || run.Status != string(RunStatusSucceeded) ||
		len(run.Questions) > 0 || len(run.PluginEnvironmentPending) == 0 {
		return nil
	}
	key := HandoffIdempotencyKey(run.ID)
	return &CreateRunInput{
		TaskID:                run.TaskID,
		Input:                 handoffInput(run),
		CreatedBy:             run.CreatedBy,
		CreatedByType:         RunCreatedByTypeSystem,
		TriggerSource:         RunTriggerSourcePluginHandoff,
		AgentRevision:         run.AgentRevision,
		SandboxNetworkTier:    run.SandboxNetworkTier,
		SandboxFilesystemTier: run.SandboxFilesystemTier,
		IdempotencyKey:        &key,
	}
}

// HandoffIdempotencyKey is the one successor key for a run, so however many
// times its report lands, the Task gets one successor.
func HandoffIdempotencyKey(runID string) string { return "plugin_handoff/" + runID }

// HandsOffTo reports whether next is the successor prev handed off to.
func HandsOffTo(prev, next *Run) bool {
	return prev != nil && next != nil && next.TriggerSource == RunTriggerSourcePluginHandoff &&
		next.PreviousTaskRunID != nil && *next.PreviousTaskRunID == prev.ID
}

func handoffInput(run *Run) string {
	names := make([]string, 0, len(run.PluginEnvironmentPending))
	for _, e := range run.PluginEnvironmentPending {
		names = append(names, e.PluginName+"@"+e.Version)
	}
	return "The plugins you added in the previous run are now loaded: " + strings.Join(names, ", ") +
		". Continue the objective from where that run stopped."
}
