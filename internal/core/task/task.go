package task

import (
	"context"
	"encoding/json"
	"time"

	coreplugin "github.com/icloudbb/buildmax/internal/core/plugin"
)

// RunStatus is the canonical lifecycle status for task runs.
type RunStatus string

const (
	RunStatusPending   RunStatus = "PENDING"
	RunStatusScheduled RunStatus = "SCHEDULED"
	RunStatusRunning   RunStatus = "RUNNING"
	RunStatusSucceeded RunStatus = "SUCCEEDED"
	RunStatusFailed    RunStatus = "FAILED"
	// RunStatusCanceled is terminal and distinct from FAILED: nothing went
	// wrong, someone stopped the run. A canceled run keeps whatever output and
	// artifacts it had produced by then.
	RunStatusCanceled RunStatus = "CANCELED"
)

// RunStatusTerminal reports whether a run in this status has finished. A run
// leaves a non-terminal status only through its worker, the scheduler, or a
// cancel; a terminal one never changes again.
func RunStatusTerminal(status string) bool {
	switch RunStatus(status) {
	case RunStatusSucceeded, RunStatusFailed, RunStatusCanceled:
		return true
	default:
		return false
	}
}

// ValidRunStatusTransition reports whether a run may move directly from one
// status to another. Terminal statuses are immutable.
func ValidRunStatusTransition(from, to RunStatus) bool {
	switch from {
	case RunStatusPending:
		return to == RunStatusScheduled || to == RunStatusCanceled
	case RunStatusScheduled:
		return to == RunStatusRunning || to == RunStatusFailed || to == RunStatusCanceled
	case RunStatusRunning:
		return to == RunStatusSucceeded || to == RunStatusFailed || to == RunStatusCanceled
	default:
		return false
	}
}

// ActiveRunStatuses returns the statuses a run passes through before it
// finishes. It returns a fresh slice so callers cannot mutate the lifecycle
// definition for the rest of the process.
func ActiveRunStatuses() []string {
	return []string{
		string(RunStatusPending),
		string(RunStatusScheduled),
		string(RunStatusRunning),
	}
}

const (
	RunCreatedByTypeUser    = "user"
	RunCreatedByTypeWebhook = "webhook"
	RunCreatedByTypeSystem  = "system"
)

const (
	RunTriggerSourceTaskCreate = "task_create"
	RunTriggerSourceTaskRerun  = "task_rerun"
	// RunTriggerSourceTaskRetry marks a run that repeats an earlier one's
	// input rather than carrying new instructions. It is distinct from a rerun
	// because "this was run again unchanged" and "someone asked for something
	// else" are different answers to why a run exists.
	RunTriggerSourceTaskRetry          = "task_retry"
	RunTriggerSourcePortalConversation = "portal_conversation"
	RunTriggerSourcePortalTaskCreate   = "portal_task_create"
	RunTriggerSourcePortalTaskRerun    = "portal_task_rerun"
	RunTriggerSourceIssueAgentRun      = "issue_agent_run"
	RunTriggerSourceWorkflowStep       = "workflow_step"
	RunTriggerSourceWebhook            = "webhook"
	// RunTriggerSourceSchedule marks a run a recurring time trigger admitted.
	// The Task also carries the schedule's id as an origin relation, so "why did
	// this run" points at a schedule rather than a person. See
	// docs/design/scheduled-agent-execution.md.
	RunTriggerSourceSchedule = "schedule"
	// RunTriggerSourcePluginHandoff marks the successor the Server started
	// because the previous run added a plugin and asked to continue with it.
	// See docs/design/plugin-space-distribution.md §16.1.
	RunTriggerSourcePluginHandoff = "plugin_handoff"
)

// Cancel reasons record why a run was canceled, so a canceled run explains
// itself beyond the terminal status. Immutable once first recorded.
const (
	// CancelReasonUserRequested is a person stopping the run.
	CancelReasonUserRequested = "user_requested"
	// CancelReasonWorkflowStopped is a sibling failure or cancellation stopping the graph.
	CancelReasonWorkflowStopped = "workflow_stopped"
	// CancelReasonWorkflowNodeTimeout is a Workflow node's per-attempt timeout
	// passing. The Workflow counts such a run as a failed attempt, not a stop.
	CancelReasonWorkflowNodeTimeout = "workflow_node_timeout"
	// CancelReasonCreatorDisabled is the run's initiating account being disabled.
	CancelReasonCreatorDisabled = "creator_disabled"
	// CancelReasonCreatorNotMember is the initiator being removed from the Space.
	CancelReasonCreatorNotMember = "creator_not_member"
)

// FailureClass says why a run failed, as operational metadata an administrator
// may read without Space membership. The component that fails the run sets it;
// nothing derives it from error text, which can carry Space content and internal
// addresses. See docs/design/system-administration.md §13 M7.
type FailureClass string

const (
	// FailureDispatch is the server failing to start the run's worker.
	FailureDispatch FailureClass = "dispatch"
	// FailureWorkerLost is a started run whose worker stopped reporting.
	FailureWorkerLost FailureClass = "worker_lost"
	// FailureAbandoned is a run no worker finished within the run timeout.
	FailureAbandoned FailureClass = "abandoned"
	// FailureInterrupted is the worker process being shut down mid-run.
	FailureInterrupted FailureClass = "interrupted"
	// FailureInfrastructure is storage, checkpoint, or worker API failure.
	FailureInfrastructure FailureClass = "infrastructure"
	// FailureSpaceConfiguration is something the Space must fix: a plugin it
	// could not be given, a Secret its agent names that is unavailable, or its
	// usage quota being spent.
	FailureSpaceConfiguration FailureClass = "space_configuration"
	// FailureModel is the model provider refusing, throttling, timing out, or
	// failing a call, or the catalog model the run was given being unusable.
	FailureModel FailureClass = "model"
	// FailureRun is any other failure inside the Agent run itself.
	FailureRun FailureClass = "run"
	// FailureUnclassified is the fallback when no rule applied.
	FailureUnclassified FailureClass = "unclassified"
)

// WorkerLivenessGrace is how long a RUNNING run's worker may go without
// polling its own route before the run counts as having lost its worker. The
// stale-run reaper fails such runs; administration counts them as stale.
const WorkerLivenessGrace = 2 * time.Minute

// RuntimeSummary is deployment-wide run execution state for an administrator:
// timestamps and counts only, derived from durable run rows so every server
// replica gives the same answer.
type RuntimeSummary struct {
	// OldestPendingAt is when the oldest PENDING run was created; nil when none waits.
	OldestPendingAt *time.Time
	// OldestUnstartedAt is when the oldest SCHEDULED run that has not started
	// was created — a run dispatched to a worker that never came up.
	OldestUnstartedAt *time.Time
	// StaleRunning counts RUNNING runs whose worker has not polled since the
	// staleBefore cutoff.
	StaleRunning int
	// FailuresByClass counts runs that failed since the failedSince cutoff.
	FailuresByClass map[string]int
	// Workflow runs wait on people as well as workers, and can fail while
	// every node's TaskRun succeeded, so their waits and failures are counted
	// from the Workflow's own rows.
	WorkflowRuntime
}

// WorkflowRuntime is Workflow execution state an administrator reads beside
// TaskRun state: pending requests and failed runs, never a request's prompt,
// questions, answer, or any node content.
type WorkflowRuntime struct {
	// WaitingRequests counts pending Workflow requests by kind (input or
	// question). Any member of the request's Space may answer one.
	WaitingRequests map[string]int
	// OldestWaitingRequestAt is when the oldest pending request was opened.
	OldestWaitingRequestAt *time.Time
	// NextRequestExpiryAt is the earliest expiry among pending requests; nil
	// when none expires.
	NextRequestExpiryAt *time.Time
	// WorkflowFailuresByClass counts Workflow runs that failed since the
	// failedSince cutoff, by coreworkflow.FailureClass.
	WorkflowFailuresByClass map[string]int
}

// SpaceRunActivity is one Space's active runs, waiting Workflow requests, and
// recent failures, without any run content.
type SpaceRunActivity struct {
	SpaceID string
	// Active counts PENDING, SCHEDULED, and RUNNING runs by status.
	Active map[string]int
	// OldestActiveAt is when the Space's oldest active run was created.
	OldestActiveAt  *time.Time
	FailuresByClass map[string]int
	WorkflowRuntime
	// OldestWaitingWorkflowRunID is the Workflow run of the oldest pending
	// request, and LatestFailedWorkflowRunID the most recently failed Workflow
	// run in the window, so an operator can name the run to the Space's members.
	OldestWaitingWorkflowRunID string
	LatestFailedWorkflowRunID  string
}

// FailureClasses lists every class, in a stable order for reports.
func FailureClasses() []FailureClass {
	return []FailureClass{
		FailureDispatch, FailureWorkerLost, FailureAbandoned, FailureInterrupted,
		FailureInfrastructure, FailureSpaceConfiguration, FailureModel, FailureRun,
		FailureUnclassified,
	}
}

// NormalizeFailureClass returns the class named by s, or FailureUnclassified
// for an empty or unknown value, so a stored class is always one of the enum.
func NormalizeFailureClass(s string) FailureClass {
	for _, c := range FailureClasses() {
		if string(c) == s {
			return c
		}
	}
	return FailureUnclassified
}

// FailureCause names what has to change for a FailureSpaceConfiguration run
// to succeed, recorded by the server component that refused the run at the
// moment it refused. The class says whose problem a failure is; the cause says
// which configuration to open, so a person is led to the fix rather than to a
// retry that fails the same way.
//
// Unlike the class, a cause names Space resources, so it is served only on
// Space-scoped reads, never in administration aggregates. It names only what
// every Space member may already read: a Secret by its ID, as the Agent's
// consumption does; a plugin by the name the Agent lists; a quota by the
// limits the Space's usage shows. Nil when the refusal recorded none: a
// backend that could not be read is not something the Space can fix.
type FailureCause struct {
	Kind FailureCauseKind `json:"kind"`
	// SecretID names the Space Secret a required grant of the run's Agent
	// could not be resolved from. Set for FailureCauseSecretGrant.
	SecretID string `json:"secret_id,omitempty"`
	// SecretProblem says why that grant failed. Set for FailureCauseSecretGrant.
	SecretProblem SecretProblem `json:"secret_problem,omitempty"`
	// SecretItem is the item a SecretItemMissing grant asked for.
	SecretItem string `json:"secret_item,omitempty"`
	// PluginName is the plugin the run's Agent names that the Space could not
	// give it. Set for FailureCausePlugin.
	PluginName string `json:"plugin_name,omitempty"`
	// PluginProblem says why. Set for FailureCausePlugin.
	PluginProblem PluginProblem `json:"plugin_problem,omitempty"`
	// QuotaLimit is the Space's usage limit that refused the run's model call:
	// "runs" or "tokens". Set for FailureCauseUsageQuota.
	QuotaLimit string `json:"quota_limit,omitempty"`
	// QuotaMax and QuotaPeriodDays are that limit as the Space's quota tier
	// set it when it refused: at most QuotaMax over a rolling window of
	// QuotaPeriodDays days.
	QuotaMax        int64 `json:"quota_max,omitempty"`
	QuotaPeriodDays int   `json:"quota_period_days,omitempty"`
}

// FailureCauseKind says which configuration a FailureCause points at.
type FailureCauseKind string

const (
	// FailureCauseSecretGrant is a required Space Secret grant of the run's
	// Agent that the server would not release.
	FailureCauseSecretGrant FailureCauseKind = "secret_grant"
	// FailureCausePlugin is a plugin the run's Agent names that the Space has
	// not activated or has suspended.
	FailureCausePlugin FailureCauseKind = "plugin"
	// FailureCauseUsageQuota is the Space's usage quota refusing the run's
	// model call. A System Administrator assigns the quota tier.
	FailureCauseUsageQuota FailureCauseKind = "usage_quota"
)

// PluginProblem is why a plugin an Agent names could not be given to its run.
type PluginProblem string

const (
	// PluginNotActivated is a plugin the Space has no activation of.
	PluginNotActivated PluginProblem = "not_activated"
	// PluginSuspended is a plugin whose Space activation is suspended.
	PluginSuspended PluginProblem = "suspended"
)

// SecretProblem is why a required Secret grant could not be released.
type SecretProblem string

const (
	// SecretDisabled is a Secret an owner disabled.
	SecretDisabled SecretProblem = "disabled"
	// SecretUnavailable is a Secret that was destroyed or no longer exists.
	SecretUnavailable SecretProblem = "unavailable"
	// SecretItemMissing is a Secret that no longer has the item a grant names.
	SecretItemMissing SecretProblem = "item_missing"
)

// Wait is what a Task's latest run leaves for a person to do.
type Wait string

const (
	// WaitFailed is a Task whose latest run failed. A retry or a continue
	// creates a newer run, which clears it.
	WaitFailed Wait = "failed"
	// WaitAnswer is a Task whose latest run ended on AskUser questions.
	WaitAnswer Wait = "answer"
)

// Task holds the user-visible state for a background task.
type Task struct {
	ID string `json:"id"`
	// ConversationID is an optional projection target for a task started from
	// a foreground conversation. It is never the task's ownership boundary.
	ConversationID string  `json:"conversation_id,omitempty"`
	SpaceID        string  `json:"space_id"`
	IssueID        *string `json:"issue_id,omitempty"`
	// ScheduleID is an optional origin relation for a Task a recurring time
	// trigger created. Like ConversationID and IssueID it is an origin, never the
	// Task's ownership or authorization boundary.
	ScheduleID            *string `json:"schedule_id,omitempty"`
	Status                string  `json:"status"`
	Input                 string  `json:"input"`
	Title                 string  `json:"title,omitempty"`
	TitlePromptTokens     int     `json:"title_prompt_tokens,omitempty"`
	TitleCompletionTokens int     `json:"title_completion_tokens,omitempty"`
	Output                *string `json:"output,omitempty"`
	// OutputSchema is a JSON Schema (in the shared subset) that this Task's runs
	// must satisfy as their final answer. Set by a caller that needs a
	// machine-readable result — a Workflow node with an output_schema; nil for a
	// free-text Task. It rides the Task because Continue reuses it across runs.
	// See docs/design/structured-output.md.
	OutputSchema *string `json:"output_schema,omitempty"`
	// CreatedBy is the authority the Task runs under. For a Task a Space
	// Assistant dispatched it is the Assistant's service account, and
	// RequestedBy is the person who asked, recorded as provenance only; with
	// AssistantID and AssistantRevision it names what answered them. See
	// docs/design/space-assistants.md §5.
	CreatedBy         string     `json:"created_by"`
	RequestedBy       string     `json:"requested_by,omitempty"`
	AssistantID       string     `json:"assistant_id,omitempty"`
	AssistantRevision int        `json:"assistant_revision,omitempty"`
	CreatedAt         time.Time  `json:"created_at"`
	StartedAt         *time.Time `json:"started_at,omitempty"`
	EndedAt           *time.Time `json:"ended_at,omitempty"`
	ErrorMessage      *string    `json:"error_message,omitempty"`
	SessionID         *string    `json:"session_id,omitempty"`
	LastRunID         *string    `json:"last_run_id,omitempty"`
	// AwaitingAnswer projects the latest run ending on AskUser questions: the
	// Task is waiting for the user to answer them by continuing it. See
	// docs/design/agent-user-questions.md.
	AwaitingAnswer bool `json:"awaiting_answer,omitempty"`
	// FailureClass and FailureCause are the latest run's, read with it, so a
	// list of Tasks can explain a failure without one run read per row.
	FailureClass string        `json:"failure_class,omitempty"`
	FailureCause *FailureCause `json:"failure_cause,omitempty"`
	// Origin is what the Task serves, named, read with it for the same reason.
	// Nil for a Task with no recorded origin.
	Origin  *Origin `json:"origin,omitempty"`
	AgentID *string `json:"agent_id,omitempty"`
	// WorkspaceHeadCheckpointID points at the latest checkpoint accepted as this
	// Task's recoverable workspace: its initial seed, then each successful
	// result. It is a database pointer among immutable checkpoints, never a
	// mutable object-store key, and nil until the first run commits a seed or
	// result. See docs/design/task-workspace-checkpoints.md §9.2.
	WorkspaceHeadCheckpointID *string `json:"workspace_head_checkpoint_id,omitempty"`
	// PluginEnvironmentHeadID points at the immutable Plugin environment
	// revision the next Continue uses. Nil for a Task that derives its
	// environment from the Agent revision and Space activation with no
	// autonomous install.
	PluginEnvironmentHeadID *string `json:"plugin_environment_head_id,omitempty"`
}

// Run is one execution (initial or follow-up) of a task.
type Run struct {
	ID     string `json:"id"`
	TaskID string `json:"task_id"`
	// SpaceID is the owning Task's Space, read with the run so server logs can
	// name it. Never serialized: the worker API returns this struct, and a
	// worker is not told which Space it runs for.
	SpaceID string `json:"-"`
	// PreviousTaskRunID names the immediately preceding run in this Task's
	// linear history. It is fixed when the run is created, so later updates to
	// Task.LastRunID cannot change where this run restores its session from.
	// Nil for the Task's first run.
	PreviousTaskRunID *string `json:"previous_task_run_id,omitempty"`
	Input             string  `json:"input"`
	CreatedBy         string  `json:"created_by,omitempty"`
	CreatedByType     string  `json:"created_by_type,omitempty"`
	TriggerSource     string  `json:"trigger_source,omitempty"`
	Status            string  `json:"status"`
	Output            *string `json:"output,omitempty"`
	// Structured is the validated machine-readable answer as JSON text, set only
	// when the run requested an output schema and the value validated. Nil for a
	// free-text run, or when the model's answer did not satisfy the schema. See
	// docs/design/structured-output.md.
	Structured *string `json:"structured,omitempty"`
	// Questions is the AskUser question set the run ended on, in the
	// agent.Question JSON shape, for the user to answer by continuing the
	// Task. Nil when the run did not ask. The server stores it unread.
	Questions        json.RawMessage `json:"questions,omitempty"`
	ErrorMessage     *string         `json:"error_message,omitempty"`
	StartedAt        *time.Time      `json:"started_at,omitempty"`
	EndedAt          *time.Time      `json:"ended_at,omitempty"`
	SessionID        *string         `json:"session_id,omitempty"`
	WorkerType       string          `json:"worker_type,omitempty"`
	K8sJobName       *string         `json:"k8s_job_name,omitempty"`
	K8sJobCreatedAt  *time.Time      `json:"k8s_job_created_at,omitempty"`
	PromptTokens     *int            `json:"prompt_tokens,omitempty"`
	CompletionTokens *int            `json:"completion_tokens,omitempty"`
	// TracePath locates this run's durable trace inside run-global storage,
	// e.g. "traces/<session>/rt_….jsonl". Nil when no trace was stored — the
	// run failed before an agent started, tracing was disabled, or storage
	// refused the upload.
	TracePath *string `json:"trace_path,omitempty"`
	// CancelRequestedAt is when someone asked this run to stop. A cancel is
	// recorded rather than applied because the only thing that can stop a
	// started run is its own worker: the server states the intent, the worker
	// honors it and reports CANCELED. Nil means nobody has asked.
	CancelRequestedAt *time.Time `json:"cancel_requested_at,omitempty"`
	// CancelRequestedBy is the user who asked. A space's runs can be stopped by
	// anyone on the space, so "why did this stop" needs a name to answer. Empty
	// when a background reconciler, not a person, requested the cancel.
	CancelRequestedBy *string `json:"cancel_requested_by,omitempty"`
	// CancelReason records why a canceled run was canceled — a person, or an
	// authority withdrawal (creator disabled or removed from the Space). Empty on
	// a run that was not canceled. Immutable once set.
	CancelReason string `json:"cancel_reason,omitempty"`
	// FailureClass says why a FAILED run failed. Empty on a run that did not
	// fail and on runs that predate the column.
	FailureClass string `json:"failure_class,omitempty"`
	// FailureCause is what a FAILED run needed fixed, when the component that
	// refused it knew. See FailureCause.
	FailureCause *FailureCause `json:"failure_cause,omitempty"`
	// RetryOfTaskRunID names the run this one repeats. Nil for every run that
	// carries its own instructions. The lineage is one level deep by record but
	// unbounded by use: retrying a retry points at the run it repeated, not at
	// the first of the chain.
	RetryOfTaskRunID *string `json:"retry_of_task_run_id,omitempty"`
	// AgentRevision numbers the agent definition this run was actually given.
	//
	// The definition is resolved when a worker asks for its run, not when the
	// task was created, so an edit takes effect on the next run. That is what
	// someone editing the field expects and it is also why this is recorded: a
	// run's instructions are otherwise whatever the agent says today, and no
	// record says which text produced this outcome. Nil for a run with no agent
	// and for runs that predate the column.
	AgentRevision *int `json:"agent_revision,omitempty"`
	// SpaceAgentInstructionsRevision numbers the Space-level instruction text
	// this run received. Revision 0 records that no Space instructions were
	// configured; nil means the run predates this provenance or the space could
	// not be resolved at dispatch.
	SpaceAgentInstructionsRevision *int `json:"space_agent_instructions_revision,omitempty"`
	// PluginPins are the releases this run was given, resolved when its worker
	// claimed it and fixed from that moment.
	//
	// Recorded for the reason AgentRevision is: afterwards nothing else can say
	// which versions this run actually had. The trace says so too, but a trace
	// is fail-open and lives in run-global storage, while this is the queryable
	// fact and what a retry reads. Nil for a run that resolved no plugins.
	PluginPins []coreplugin.Pin `json:"plugin_pins,omitempty"`
	// SandboxNetworkTier and SandboxFilesystemTier are this run's agent-
	// declared sandbox tiers, resolved and recorded at the same moment as
	// AgentRevision and PluginPins, for the same reason: afterwards nothing
	// else can say what boundary this run actually had, even if the agent's
	// declared tier changes later. Nil for a run with no agent, one that
	// predates this column, or one whose agent declared no tier on that
	// axis. See docs/design/agent-sandbox-policy.md §4.4.
	SandboxNetworkTier    *string `json:"sandbox_network_tier,omitempty"`
	SandboxFilesystemTier *string `json:"sandbox_filesystem_tier,omitempty"`
	// SourceMessageID names the conversation message this run was asked for in.
	//
	// Input is what Tier 1 decided to send a worker; this is what the person
	// actually said. They are not the same text and the difference is the point:
	// without it, nobody can tell a constraint the model dropped from one the
	// user never gave. Nil for a run with no message behind it — a workflow
	// step, an issue agent run, a retry, or a task created straight from the API.
	SourceMessageID *string `json:"source_message_id,omitempty"`
	// LastSeenAt is when this run's worker last called a route scoped to it.
	//
	// A worker polls its own run every few seconds for the whole time it is
	// RUNNING, so a run that stops reporting has lost its worker. Recording the
	// poll it already makes is what turns that into an observation: without it
	// a SIGKILLed worker is indistinguishable from a slow one until the run
	// timeout, hours later. Nil for a run no worker has claimed yet.
	LastSeenAt *time.Time `json:"last_seen_at,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
	// IdempotencyKey is the caller's dedup key for this run, when it supplied
	// one. Unique per task: a Continue request that repeats a key gets back
	// this same run rather than a second one. Nil for a run created without a
	// key — a retry, a workflow step, an issue agent run, or an older client.
	IdempotencyKey *string `json:"idempotency_key,omitempty"`

	// Workspace checkpoint provenance. See
	// docs/design/task-workspace-checkpoints.md §9.3. The base is the immutable
	// workspace this run was authorized to read and modify, fixed before
	// execution; the result and partial are what it captured. The status fields
	// exist because a missing pointer alone cannot tell "not requested" from
	// "attempted and failed". Errors are bounded operator-facing text.
	WorkspaceBaseCheckpointID    *string `json:"workspace_base_checkpoint_id,omitempty"`
	WorkspaceResultCheckpointID  *string `json:"workspace_result_checkpoint_id,omitempty"`
	WorkspacePartialCheckpointID *string `json:"workspace_partial_checkpoint_id,omitempty"`
	WorkspaceRestoreStatus       string  `json:"workspace_restore_status,omitempty"`
	WorkspaceRestoreError        *string `json:"workspace_restore_error,omitempty"`
	WorkspaceCheckpointStatus    string  `json:"workspace_checkpoint_status,omitempty"`
	WorkspaceCheckpointError     *string `json:"workspace_checkpoint_error,omitempty"`
	// Plugin environment provenance. The base is the immutable Plugin set this
	// run materialized; the result is a new set a committed autonomous install
	// requested, which takes effect on the next TaskRun boundary.
	PluginEnvironmentBaseID   *string `json:"plugin_environment_base_id,omitempty"`
	PluginEnvironmentResultID *string `json:"plugin_environment_result_id,omitempty"`
	PluginEnvironmentStatus   string  `json:"plugin_environment_status,omitempty"`
	PluginEnvironmentError    *string `json:"plugin_environment_error,omitempty"`
	// PluginEnvironmentPending is what this run staged for its Task: committed
	// with its successful result into PluginEnvironmentResultID, or dropped if
	// the run produced none.
	PluginEnvironmentPending []coreplugin.EnvironmentEntry `json:"plugin_environment_pending,omitempty"`
	// PluginHandoff is set when the run asked for its staged additions in a
	// successor run as soon as it ends, rather than at the next Continue.
	PluginHandoff bool `json:"plugin_handoff,omitempty"`
}

// RunTerminalInfo describes a task run that reached a terminal state.
// Used by the workflow service to advance or finalize workflow step runs.
type RunTerminalInfo struct {
	TaskRunID      string
	TaskID         string
	ConversationID string
	// SpaceID is the space that owns the task.
	SpaceID string
	UserID  string
	Status  string
	Output  *string
	// Structured is the run's validated structured answer, when it has one.
	Structured   *string
	ErrorMessage *string
	// AwaitingAnswer marks a run that ended on AskUser questions: it finished,
	// but its Task waits for the user's answer. The questions close its output.
	AwaitingAnswer bool
}

// CreateInput is the input for CreateTask.
type CreateInput struct {
	ConversationID          string
	SpaceID                 string
	Input                   string
	Title                   string
	CreatedBy               string
	InitialRunCreatedBy     string
	InitialRunCreatedByType string
	InitialRunTriggerSource string
	// InitialRunSourceMessageID names the message that asked for this task.
	InitialRunSourceMessageID       *string
	TitlePromptTokens               int
	TitleCompletionTokens           int
	AgentID                         *string
	InitialRunAgentRevision         *int
	InitialRunSandboxNetworkTier    *string
	InitialRunSandboxFilesystemTier *string
	IssueID                         *string
	ScheduleID                      *string
	// AdmissionKey makes task creation idempotent for a caller that owns a
	// durable objective and may replay its dispatch — a Workflow node whose
	// coordinator can crash between admitting the Task and recording the link.
	// Empty (the common case) creates a task unconditionally. Non-empty binds
	// the task under a unique key scoped to its space, so a replay returns the
	// first call's task instead of a duplicate. See AdmitTask and
	// docs/design/workflow-runtime.md §11.
	AdmissionKey string
	// WorkflowNodeRunID makes admission and node linkage atomic with Workflow
	// stop intent. Empty for admission callers outside the Workflow runtime.
	WorkflowNodeRunID string
	// OutputSchema is a JSON Schema (shared subset) the task's runs must satisfy
	// as their final answer, or nil for free text. See
	// docs/design/structured-output.md.
	OutputSchema *string
	// RequestedBy, AssistantID, and AssistantRevision record a Space
	// Assistant's dispatch: the requester and the Assistant revision, beside
	// CreatedBy, its service account. Empty otherwise.
	RequestedBy       string
	AssistantID       string
	AssistantRevision int
}

// UpdateInput updates a task to the given status with optional fields.
type UpdateInput struct {
	TaskID       string
	Status       string
	StartedAt    *time.Time
	EndedAt      *time.Time
	Output       *string
	ErrorMessage *string
	SessionID    *string
}

// ClaimInput atomically transitions a task from ExpectedStatus to NewStatus.
type ClaimInput struct {
	TaskID         string
	ExpectedStatus string
	NewStatus      string
	StartedAt      *time.Time
	EndedAt        *time.Time
	Output         *string
	ErrorMessage   *string
	SessionID      *string
}

// TransitionRunInput atomically moves a run from ExpectedStatus to
// NewStatus and projects the accepted state onto its task.
// ActiveRunRef identifies a run still in an active status together with the
// facts a cleanup or projection needs — its initiator, its Space, and its
// status — without loading the whole run. It is what the eligibility reconciler
// scans and what a deactivation impact counts.
type ActiveRunRef struct {
	TaskRunID string
	SpaceID   string
	CreatedBy string
	Status    string
}

type TransitionRunInput struct {
	TaskRunID      string
	ExpectedStatus RunStatus
	NewStatus      RunStatus
	StartedAt      *time.Time
	EndedAt        *time.Time
	Output         *string
	Structured     *string
	// Questions is the AskUser question set as JSON text; nil leaves the
	// column alone.
	Questions        *string
	ErrorMessage     *string
	SessionID        *string
	PromptTokens     *int
	CompletionTokens *int
	TracePath        *string
	// CancelReason is written when NewStatus is CANCELED and the row has no
	// reason yet — the direct PENDING→CANCELED an eligibility refusal takes.
	// A run canceled through RequestTaskRunCancel already carries its reason, so
	// the reaper settling it later leaves this nil.
	CancelReason *string
	// FailureClass is written when NewStatus is FAILED. A FAILED transition
	// that names none is stored as FailureUnclassified, so every failed run
	// carries a class.
	FailureClass FailureClass
}

// Store provides task persistence. Tasks belong to a space and may optionally
// retain the conversation that requested them.
// CreateTask creates a task plus its first Run (both in one transaction).
type Store interface {
	// ListTasksByConversation returns tasks in the conversation. order is "asc" (oldest first) or "desc" (latest first); default "desc".
	ListTasksByConversation(ctx context.Context, conversationID string, order string) ([]Task, error)
	// ListTasksByConversationPaginated returns tasks with optional executed_only filter, ordered by created_at DESC. total is total matching count.
	ListTasksByConversationPaginated(ctx context.Context, conversationID string, executedOnly bool, limit, offset int) ([]Task, int, error)
	// ListIssueAgentTasks returns the Agent runs started on an Issue, newest
	// first, leaving out Tasks a Workflow step dispatched: those belong to
	// their Workflow run. total is the count ignoring limit and offset.
	ListIssueAgentTasks(ctx context.Context, issueID string, limit, offset int) ([]Task, int, error)
	ListTasksByAgent(ctx context.Context, spaceID, agentID string, limit, offset int) ([]Task, int, error)
	// ListTasksBySchedule returns the tasks a recurring schedule created, newest
	// first, scoped to the space so a schedule id cannot read another space's
	// tasks. total is the count ignoring limit and offset.
	ListTasksBySchedule(ctx context.Context, spaceID, scheduleID string, limit, offset int) ([]Task, int, error)
	// ListTasksWaitingOn returns the Space's Tasks in wait that are userID's:
	// they created it, asked for it through a Space Assistant (RequestedBy),
	// or own the Issue it was started on. Tasks a Workflow step dispatched are
	// left out, because their retry and their questions belong to the Workflow
	// run. Most recently ended first, at most limit, with the total.
	ListTasksWaitingOn(ctx context.Context, spaceID, userID string, wait Wait, limit int) ([]Task, int, error)
	GetTask(ctx context.Context, taskID string) (*Task, error)
	GetTaskBySessionID(ctx context.Context, sessionID string) (*Task, error)
	// CreateTask creates a new task and its first Run (input, title, PENDING). Returns the task with last_run_id set.
	CreateTask(ctx context.Context, in *CreateInput) (*Task, error)
	// AdmitTask idempotently creates a task and its first Run for in.AdmissionKey,
	// which must be non-empty and is unique within the task's space. The first
	// call creates them; a replay with the same key and an identical admitted
	// payload returns that same task; a replay with a conflicting payload returns
	// ErrTaskAdmissionConflict. It is the durable-recovery admission a Workflow
	// node dispatch uses so a retried or concurrent dispatch cannot duplicate
	// execution. See docs/design/workflow-runtime.md §11.
	AdmitTask(ctx context.Context, in *CreateInput) (*Task, error)
	UpdateTask(ctx context.Context, in UpdateInput) error
	ClaimTask(ctx context.Context, in ClaimInput) (updated bool, err error)
}

// CreateRunInput describes a new run on an existing task.
type CreateRunInput struct {
	TaskID        string
	Input         string
	CreatedBy     string
	CreatedByType string
	TriggerSource string
	// RetryOfTaskRunID names the run this one repeats, when it repeats one.
	RetryOfTaskRunID *string
	// SourceMessageID names the conversation message that asked for this run.
	SourceMessageID       *string
	AgentRevision         *int
	SandboxNetworkTier    *string
	SandboxFilesystemTier *string
	// IdempotencyKey scopes this request against the task's other runs: a
	// second CreateTaskRun for the same task with the same key returns the run
	// the first call created instead of starting another one. Nil (the common
	// case) creates a new run unconditionally, the same as before this field
	// existed.
	IdempotencyKey *string
	// WorkflowNodeRunID, WorkflowNodeFrom, and WorkflowAttempt make a Workflow
	// node's next run admission atomic with its node link and the run's stop
	// intent: the run is created only while the Workflow run is running and the
	// node is at WorkflowNodeFrom -- retry_wait after attempt WorkflowAttempt-1
	// for a retry, or waiting on attempt WorkflowAttempt for an answered
	// question. Empty for every other run.
	WorkflowNodeRunID string
	WorkflowNodeFrom  string
	WorkflowAttempt   int
}

// RunStore provides task run persistence.
// RunTraceRef locates one run's durable trace: the run whose pointer to clear,
// and the space/task/run coordinates a storage backend needs to remove the
// object. It is what a retention sweep reads instead of a whole Run.
type RunTraceRef struct {
	SpaceID   string
	TaskID    string
	TaskRunID string
	TracePath string
}

type RunStore interface {
	// CreateTaskRun creates a new run (PENDING). Returns ErrRunInProgress if the task has any run in PENDING/SCHEDULED/RUNNING.
	CreateTaskRun(ctx context.Context, in CreateRunInput) (*Run, error)
	// CountTaskRunsByStatus returns how many runs are in each status. It is
	// the one number that answers "is work flowing through this deployment",
	// and it carries no space, input, or output — only counts.
	CountTaskRunsByStatus(ctx context.Context) (map[string]int, error)
	// RuntimeSummary reports stall ages, stale RUNNING runs (no worker poll
	// since staleBefore), pending Workflow requests, and TaskRun and Workflow
	// run failures by class since failedSince.
	RuntimeSummary(ctx context.Context, staleBefore, failedSince time.Time) (RuntimeSummary, error)
	// ListSpaceRunActivity pages through the Spaces that have an active run, a
	// pending Workflow request, or a TaskRun or Workflow run failure since
	// failedSince — longest waiting first, by the older of their oldest active
	// run and oldest pending request — with the total.
	ListSpaceRunActivity(ctx context.Context, failedSince time.Time, limit, offset int) ([]SpaceRunActivity, int, error)
	// GetNextPendingTaskRun returns the oldest run with status PENDING (by created_at), or (nil, nil) if none.
	GetNextPendingTaskRun(ctx context.Context) (*Run, error)
	GetTaskRun(ctx context.Context, taskRunID string) (*Run, error)
	// ListTaskRunsByTask returns every turn and attempt in chronological order.
	ListTaskRunsByTask(ctx context.Context, taskID string) ([]Run, error)
	// GetTaskRunWithTask returns the run and its task, or (nil, nil, nil) if run not found.
	GetTaskRunWithTask(ctx context.Context, taskRunID string) (*Run, *Task, error)
	// ListTaskRunIDsByTasks returns each task's run IDs, newest first, keyed by
	// task ID. Tasks with no runs are absent from the map.
	//
	// It exists because a task's last run is not its only run: a retried task
	// has earlier ones, and what those produced did not stop existing.
	ListTaskRunIDsByTasks(ctx context.Context, taskIDs []string) (map[string][]string, error)
	// GetActiveTaskRunByTask returns the task's run in PENDING, SCHEDULED, or
	// RUNNING, or (nil, nil) when the task has none. A task holds at most one.
	GetActiveTaskRunByTask(ctx context.Context, taskID string) (*Run, error)
	// ListActiveTaskRunsByCreator returns every active run a given account
	// initiated, with its Space and status. It is the per-account scan a
	// deactivation uses to cancel that account's in-flight work and to project
	// the impact of doing so.
	ListActiveTaskRunsByCreator(ctx context.Context, createdBy string) ([]ActiveRunRef, error)
	// RequestTaskRunCancel records who asked a run to stop, why, and when, on a
	// run that has not reached a terminal status. requestedBy is empty when a
	// background reconciler, not a person, asked. Returns false when the run is
	// already terminal or already carries a request, so a second cancel neither
	// resets the clock the backstop measures nor overwrites the first reason or
	// the name of whoever asked first.
	RequestTaskRunCancel(ctx context.Context, taskRunID, requestedBy, reason string, requestedAt time.Time) (bool, error)
	// TransitionTaskRun atomically updates a run only when its current status
	// matches ExpectedStatus, then updates the task projection in the same
	// transaction. A false result means another actor won the transition.
	TransitionTaskRun(ctx context.Context, in TransitionRunInput) (bool, error)
	UpdateTaskRunWorkerInfo(ctx context.Context, taskRunID, workerType string, k8sJobName *string, k8sJobCreatedAt *time.Time) error
	// MarkTaskRunSeen records that this run's worker is still reporting. It
	// writes only while the run is active, so a terminal run's last signal
	// stays the one it gave while it was working.
	MarkTaskRunSeen(ctx context.Context, taskRunID string, seenAt time.Time) error
	// RecordTaskRunAgentRevision stores which agent definition a run was given.
	// The first write wins: a run executes under the instructions it was handed
	// at dispatch, and a later edit does not retroactively change what ran.
	RecordTaskRunAgentRevision(ctx context.Context, taskRunID string, revision int) error
	// RecordTaskRunSpaceAgentInstructionsRevision stores which Space-level
	// instruction revision a run was given. The first write wins.
	RecordTaskRunSpaceAgentInstructionsRevision(ctx context.Context, taskRunID string, revision int) error
	// RecordTaskRunPluginPins stores the releases a run was given. Like the
	// agent revision, the first write wins: a worker polls its run, and a
	// space's activation edited mid-run must not rewrite what actually ran.
	RecordTaskRunPluginPins(ctx context.Context, taskRunID string, pins []coreplugin.Pin) error
	// RecordTaskRunSandboxTiers stores the agent-declared sandbox tiers a run
	// was given. Like the agent revision, the first write wins, and it is
	// written even when both tiers are empty -- see Run.SandboxNetworkTier.
	RecordTaskRunSandboxTiers(ctx context.Context, taskRunID string, networkTier, filesystemTier string) error
	// RecordTaskRunFailureCause stores what a refused run needed fixed. The
	// first write wins: the cause is the one that stopped the run.
	RecordTaskRunFailureCause(ctx context.Context, taskRunID string, cause FailureCause) error
	// ListTaskRunsWithExpiredTrace returns runs that ended on or before cutoff
	// and still point at a trace, oldest first, up to limit. It drives trace
	// retention: a run with no EndedAt or no TracePath is never returned, so an
	// in-flight run's trace is never a candidate.
	ListTaskRunsWithExpiredTrace(ctx context.Context, cutoff time.Time, limit int) ([]RunTraceRef, error)
	// ClearTaskRunTracePath sets a run's trace pointer to NULL after its trace
	// has been removed, so the run reports that it has no trace rather than one
	// that fails to load. Clearing a run that already has none is not an error.
	ClearTaskRunTracePath(ctx context.Context, taskRunID string) error
}
