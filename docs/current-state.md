# BuildMax Current State

> **简体中文：** [阅读中文镜像](zh-CN/current-state.md)
>
> **Audience:** users, operators, and contributors · **Status:** current as of 2026-09-29

This page describes implemented behavior, test coverage, and remaining limits
against the current repository code. Priority and future
sequencing belong in the [roadmap](ROADMAP.md), not in a second priority list
here. Design records explain decisions; their unfinished checklists are not
proof that code is missing.

## Assessment And Evidence Scope

BuildMax remains Alpha. Local Agent execution and the private Space execution
path are implemented, including direct Task threads, persistent workspace
checkpoints, managed inference, and operator administration. This is not
proof of production multi-tenant readiness. The v0.2.0-alpha.22 candidate
passed the private-deployment Beta qualification on DigitalOcean on 2026-10-04,
with the waivers and accepted limits in the
[Beta readiness record](deploy/beta-readiness.md); releases stay Alpha-versioned
until a Beta release is cut.

The supported unattended-worker profile now disables stdio MCP: a resolved
stdio server fails a worker run during assembly, before its command runs and
before the first model call, while remote transports and local surfaces are
unaffected. TaskRun diagnostics present that treatment beside the recorded
boundary in Portal Run Details. R0 — the supported worker contract — is closed:
[trust-harness](design/trust-harness.md) §6.1 maps each control (Bash
confinement, worker API isolation, stdio MCP fail-closed, process limits, and
the hook boundary) to its evidence, with Bash and worker API isolation proven
through the deployed worker path. Immutable-candidate qualification through the
operator journey stays the separate Beta gate. Worker-wide network
egress is a documented, accepted limit for the first private Beta. The graph
Workflow reconciler now folds terminal facts and dispatches ready nodes from durable state,
and a Server-owned recovery loop sweeps due runs at startup and on an interval,
so a lost terminal callback or a Server restart no longer strands a run. A step
may bind an earlier step's whole output into its input as labelled, untrusted
context, so a multi-step Workflow can pass one Agent's result to the next, and
the Portal step form authors those bindings directly rather than only through
advanced JSON. A step may also declare an `output_schema`: its run is constrained
to that schema, the validated value is persisted, and the step succeeds only on a
value that validates (see the shared runtime below). A definition now declares a
`"schema_version": 1`, and may declare an `input_schema` (validated against the
shared JSON Schema subset at publication) and a `result` selector (a source and
pointer into a step's output, detailed below); publication rejects an unknown
version, an out-of-subset input schema, or a result naming a missing step. Starting a run now
admits an immutable input validated against that `input_schema` and freezes it onto
the run, and the Portal generates the run's input form from the schema. Each per-step
record is now a `WorkflowNodeRun` (`node_id`, `node_index`, `node_type`) that persists
the full resolved input its node received and the complete output its accepted TaskRun
produced. A step input binding now selects a value with a `source` (`workflow.input`
or an earlier step's `node.<id>.output` envelope of text, structured output, and
Artifact references) and an RFC 6901 `pointer` into it, instead of injecting the whole
upstream output. A definition may declare a `result` selector (the same source/pointer
grammar naming a step's output); a succeeding run resolves it once and stores it as the
run's authoritative `result_json`, surfaced on the run and the issue it belongs to. The
definition now describes a graph of `nodes` joined by `needs` edges: a node becomes
ready when every node it needs has succeeded, so dependencies — not list position —
decide the order, and publication rejects a cyclic graph, a `needs` edge to a missing
node, or a binding that reads a node which is not a predecessor. A run dispatches every
ready node at once, bounded by `policy.max_parallel_nodes` (1 to the deployment
ceiling, which also applies when a definition names no limit). Failure stays fail-fast:
one node's failure blocks the pending nodes, requests cancellation for the
siblings running alongside it, and ends the run after admitted TaskRuns become
terminal. A node may opt into up to five attempts (`policy.max_attempts`) and a
per-attempt timeout (`policy.timeout_seconds`), and a definition into a run-wide
timeout: a failed, timed-out, or worker-lost attempt waits out a durable backoff
in `retry_wait` and runs again on the same Task, and a run past its deadline
starts nothing new and fails once its active attempts stop. The visual editor
authors both, and the run view shows each node's attempt and next retry.
A run can also wait on people without holding a worker: a `human_input` node
asks a question (free text, Yes/No, or any `output_schema`) and its answer is
the node's output, and an Agent step that ends on AskUser questions waits until
someone answers, then continues its Task. Anyone who may run the Space's
Workflows answers or declines from the run view or the Workflows page's
waiting list; declining or expiry fails the step. A person can cancel a run.
Typed `/structured/...` routing remains open.
Automatic re-dispatch of a worker TaskRun lost after it was claimed is a
documented, accepted first-Beta limit, distinct from that Workflow-progression
recovery. A Server can now expire old run traces on an operator-set retention
window and records each successful prune; keep-forever remains the default.
Deployment smoke now exercises graceful worker loss, the Server's readiness
degradation and recovery across runtime MySQL and object-storage outages, and
a denial of only the worker's object-storage writes, under which runs end
FAILED with the refused write named and no record pointing at a missing object.
`buildmax-server storage verify` now gives an operator a read-only check that
every live artifact, checkpoint payload, run trace, and plugin package the
database names resolves in storage, optionally by checksum. The MySQL scope
upgrades a real predecessor's schema and data, currently 0.2.0-alpha.15.
Credential rotation has a [runbook](deploy/credential-rotation.md) rehearsed on
kind by `./make kind drill rotation`, which rotates the JWT secret, database
password, object-storage key, managed model key, and KEK and asserts each old
value is refused while sessions, stored data, and new runs survive; the run in
flight across the JWT rotation is settled FAILED, the one disruption it
measures. A paired database-and-bucket restore is written up in
[deploy/backup-restore.md](deploy/backup-restore.md) and rehearsed on kind by
`./make kind drill restore`, which backs up, wipes, restores, runs that check,
and compares with no loss. Release preparation dispatches
`./make compose upgrade-drill`, a Compose rehearsal that upgrades the released
predecessor image to the candidate, starts the old image again, and recovers
with a paired restore. Exercising a paired restore, an upgrade, and credential
rotation on a candidate remain open.
Shared Redis
coordination is implemented, including distributed lease fencing at
message-history writes. The worker API already has a separate listener, TLS
support, and a shipped ingress NetworkPolicy; that bounded network slice must
not be confused with unrestricted worker egress.

This review inspected implementation, assembly, manifests, and test assertions.
It does not reuse old full-build results, coverage percentages, mutation-test
claims, or maturity percentages as evidence for this revision. The verification
performed for this update is recorded at the end. A test file's existence means
coverage is implemented, not that its deployment or database prerequisites were
exercised in this review.

## Shared Runtime And Local Surfaces

The local CLI has an experimental plugin-declared app connector: browser OAuth
with PKCE, OS credential storage by default, fixed GET/read and POST/write
operations, token refresh, and interactive terminal confirmation for writes.
The Gmail sample declares two reads and one draft write. This is not a Desktop
connection UI or a per-run Agent grant; an unsandboxed local Bash tool can
bypass the CLI. See [app connections](../manual/app-connections.md) and the
[delegation proposal](proposals/agent-app-delegation.md).

An experimental `connect mcp` CLI now checks and registers remote HTTP/SSE
servers in the user's `mcp.json`. `buildmax mcp` lists servers, discovers tool
schemas, and calls tools through the existing MCP runtime. Static Bearer
tokens may come from a named environment variable; MCP OAuth and persistent
CLI sessions are not implemented. Calls without a read-only server annotation
require interactive confirmation. See [MCP servers](../manual/mcp.md).

Remote Control makes a local CLI/TUI session reachable from another device. With
`buildmax --remote-control`, the session dials out to the managed server,
registers itself against the user's account, and relays its output; execution,
the filesystem, and tools stay on the machine. From the Remote Control area in
Portal, another device lists the user's live sessions with presence, watches one
session's stream as a sequence of turns (the prompt that opened each, its tool
calls as they run, its reply, and how it ended, with tool results kept on the
machine), sends follow-up messages, approves or denies its tool calls,
answers its `AskUser` questions, and stops a running turn; Stop and the running
label follow the turn's own end. The TUI marks a device-sent message or Stop. The local prompt and
any connected device resolve a tool approval or a question set on a
first-answer-wins basis. The relay reconnects with backoff and
reattaches to the same session across a network drop, keeping the session's URL
and stream stable. Cross-replica command routing rides the coordination command
bus, and the approval stream reuses the coordination-backed stream hub, so both
are correct across replicas. Opt-in is CLI-only today; Desktop and print-mode
opt-in, mobile push, and Trusted Devices are not built. See
[Remote Control](../manual/remote-control.md) and
[the design record](design/remote-control.md).

CLI/TUI, Desktop, and workers assemble the shared Agent runtime. The core has a
streamed model/tool loop, tool error recovery, parallel read-only tool execution,
permissions, approvals, compaction and checkpoints, hooks, bounded redacted
traces, usage statistics, sessions, notes, todos, Project Memory, subagents,
worktrees, and background jobs. Model assembly supports OpenAI-compatible chat,
OpenAI Responses, Anthropic, and Ollama.
The built-in `WebSearch` sends public-web queries to Firecrawl and returns
source URLs and excerpts. It attempts keyless access by default; local settings
or a run-scoped worker Secret grant can supply a Firecrawl key.

The local CLI and Desktop have a browser capability: when a system Chrome/Edge
is installed, the `Browser` tools (navigate, snapshot, click, type, screenshot,
console) drive a Go-owned, per-session browser so an Agent verifies against a
real rendered page over CDP. Navigation is limited to http(s); a session grant
for `BrowserNavigate` covers one origin, and click/type act only on the origin
`BrowserNavigate` opened; the profile is isolated per session; workers and
other unattended runs do not get it. The CLI
runs it headless; Desktop runs it headful — its own visible window the user can
watch — with a status-bar indicator, and can embed a live read-only view of the
page in a workspace tab by streaming CDP screencast frames (the same page, not a
second instance). See [the design record](design/agent-browser-capability.md).
Interactive takeover of the embedded view is not built.

On the TUI and Desktop project chats, the `AskUser` tool lets an Agent put up
to four questions to the user at once and wait for the answers. Each question
can be single-choice, multi-select, or open, and the answers return as the tool
result. A TUI session under Remote Control shows the questions in Portal too,
and either side can answer. A worker TaskRun gets a deferred form instead:
asking ends the run with the questions in its output, the Task shows "Needs
your answer" in Portal, and the user answers in plain text by continuing it.
Print mode, Workflow steps, evaluation, scheduled Desktop runs, and subagents
do not get it. See
[the design record](design/agent-user-questions.md).

Interactive Desktop turns now use `agentapp.RunScheduler`, which serializes one
run per session key, queues later prompts in order, and gives queued background
events the same lifecycle. The Server TaskRun scheduler remains a separate
durable execution-plane concern.

The Desktop workspace is one center surface of heterogeneous tabs — chat,
terminal, file, and diff — fed by a project-scoped Explorer sidebar with
Directory and Changes views. Tabs can be dragged between panes and split into a
rows-and-columns grid or collapsed back to one tab strip; the layout is
remembered per project, and terminal tabs restore their scrollback across a
restart and keep it while another view or the sign-in page is open. A diff tab
shows the file's hunks without Git's headers, with a "+" or "−" on every
changed line over a tint that meets contrast in both themes, through the same
renderer as an approval's proposed change. Tabs close from the keyboard with
Delete. A file tab can edit and save a workspace file. Each chat tab is its own
session, so chats in different sessions run concurrently, and each session's
tool approvals and `AskUser` questions appear and are answered in its own chat
tab; a chat waiting on one while off screen shows an amber dot on its tab and
sidebar rows. An `Edit` or `Write` approval shows the change as a diff against
the file's current content and says whether a `Write` creates, overwrites, or
empties the file; every approval starts on "Allow once". A status-bar
Launchpad opens user-pinned applications and websites. Resizable pane splitters
are not built. The window has a 640×480 minimum. At 760 px wide or narrower the
sidebar hides and opens over the content, closing on a click outside it or on
moving to another view or chat; Home, Issues, and Schedules put their two
columns one above the other when the content column cannot fit both, and a tab
strip scrolls its tabs while the new-tab and split controls stay in view. A
first launch with no recent chats or projects heads Home with "Open a project
to start", and the New Project name field says an empty name takes the
folder's.

Desktop also has local scheduled tasks: a Schedules view (a first-class sidebar
entry) where a user schedules a fixed prompt to run in a working directory —
the open project's folder by default, or their home directory when no project
is open, so a task needs no project — under a model they pick, on a standard
cron expression and timezone (the system zone by default). As they type, the
dialog runs the same `schedule.PreviewRuns` check a save runs and Portal's form
uses: every invalid field is worded beside it, each message clears once its
field changes, and a valid cadence lists its next fires in the schedule's zone.
The dialog's action row stays at the bottom of its scrolling body, and each
card shows its folder name, its next fire in its zone or "Paused", and its runs'
statuses in gui's vocabulary. Saving pins the model and the mode it
runs in (this machine, or the signed-in deployment's URL); choosing "Default"
saves the model the default names at that moment, so neither a later default
change nor signing in moves the task, and the card shows both. When the app is
in another mode (a same-named model elsewhere is another provider) or the mode
no longer offers the model, the card says so and the fire fails with that
reason instead of running another model. A task stored before pinning is paused
without recording a run and cannot resume until it is saved. Each run records
the model it ran under, which Recent runs and the run's chat show. Signing in
or out rebuilds Desktop's cached runtimes, so the next run is assembled from
the new mode's models. A
resident tick loop fires due tasks in-process while the app is open — coalescing
one missed fire on launch and pausing a task after repeated failures to start a
run — and stores the tasks in `scheduled-tasks.json` under `BUILDMAX_HOME`. Each
fire runs in a projectless session (invisible in the project session list) and
is recorded in a per-task run history (`schedule-runs.json`); the view lists
recent runs and opens any run in the full chat view (the same ChatSession as the
project chat, with model picker and context gauge), where a reply continues that
session — hosted by the task's working directory, since the session-scoped chat
bindings resolve their host from the session when it has no project. A one-click
control pauses or enables every task at once. Deleting a task removes its history
and those sessions. This is distinct from the Server's durable
[scheduled Agent execution](design/scheduled-agent-execution.md): it needs no
Server, and nothing fires while the app is closed.

Signed in to a server, Desktop also shows an **Issues** destination: the open
Space Issues the person owns across spaces, one Issue's description, sub-issues,
and recent discussion, a versioned status change, and a comment posted as the
person. An Agent's report of a failed run leads to the run in Portal, which
explains it, with the server's error folded under it. **Start chat** opens a new chat in a chosen project with the Issue as an
editable composer draft; nothing is sent until the person sends it and no
session records the Issue. Local mode shows no Issues destination. This and the
CLI's `buildmax issue` commands are the whole local Issue bridge: there is no
durable Issue↔Session link, workspace mapping, outbox, or local-result record,
per [surface positioning](design/surface-positioning.md#55-local-issue-work).
The signed-in view is covered by Go binding tests against a fake server and
component tests; no end-to-end run drives it against a real deployment.

An Agent reaches Server resources through the `buildmax` command surface it runs
via `Bash`, not through per-capability in-process tools: `buildmax issue`,
`agent`, `task`, `artifact`, and `workflow` resolve their transport and
credential from context. In a local session the commands use the signed-in
user's credential; in a worker run they go through a per-run Unix-socket bridge
that injects the run token and forwards only `/api/worker/` routes, so a run
reaches only its own Issue, Artifacts, and status. The former in-process
`GetIssue` / `ReportToIssue` tools are removed; an issue-linked run instead gets
an `issue` system-prompt layer pointing it at the commands, and the worker's
Bash sandbox binds the bridge socket back in after its private `/tmp`. Proven end
to end on kind, including that a run cannot reach another run's routes. See
[`docs/design/agent-bridge-cli.md`](design/agent-bridge-cli.md).

Local inspection includes `buildmax info`, TUI `/info`, and the Desktop `/info`
panel for one session, with session statistics, the session's fork tree, and
Project Memory tabs; `buildmax usage` sums token and cost totals across
sessions, grouped by day, workspace, or model. Desktop is intentionally
read-only for memory: users edit the Markdown files directly, delete or clear
with `buildmax project forget`, and disable memory for one run with
`--no-project-memory`; separate Desktop edit/delete/enable controls are not
planned.

Local execution does not require a Server. Signed-in clients can use the managed
model catalog, priced with the rates it carries so session cost shows locally;
the caller's own foreground calls are totalled on `GET /api/usage`. When the
server refuses an access token that still looks valid — as after a JWT secret
rotation — CLI server commands, managed inference, Desktop, and the Remote
Control relay renew it once through one single-flight refresh and retry, and the
Portal WebSocket renews before reconnecting after a refused upgrade. A failure to
reach the models is classified: a credential the server will not renew is an
expired login (the login is kept until the user signs in again or out), a
disabled account is its own case, and an unreachable deployment keeps the login
and asks the user to retry — Desktop shows a retrying banner rather than the
ended-login screen. None falls back to local models, and `buildmax logout`
returns the client to local mode. A local session is bound to the mode of its
first turn and is not resumed in the other. Catalog keys are replaced in place
with `set-key` or `PUT /api/admin/llm/models/{model_id}/credential`, and the
gateway logs a provider's failure reason server-side. See
[`internal/interface/auth/models.go`](../internal/interface/auth/models.go) and
its [tests](../internal/interface/auth/models_test.go).

The shared LLM request contract exposes a provider-neutral structured-output
schema: a `Request.Output` schema is validated against the shared subset in
[`internal/core/jsonschema`](../internal/core/jsonschema), and the result — the
validated value, its mode, whether the provider enforced it, or a typed failure —
comes back on `Completion.Structured`. Every provider maps it to its native
mechanism — OpenAI Chat and Responses to `response_format` `json_schema`,
Anthropic to a single forced tool, Ollama to `format` — and the Client validates
the candidate once, even for a native provider. A run requests it through
`RunPromptOpts.Output`/`RunLoopOpts.Output`: the loop runs free, and once the
model produces a no-tool-call answer the runtime re-issues one constrained call
to render that settled answer as the value, returned on `RunResult.Structured`.
A Workflow `agent_task` step consumes it: a step may declare an `output_schema`
(rejected at publication if outside the subset), the step's Task carries it so
the run is constrained — the worker API hands the schema to the worker run, and
on the managed transport the gateway wire contract carries the schema out and
the server-validated value back — the validated value is persisted on the TaskRun and
folded onto the node run, and the step succeeds only when the run returned a
value that validated — otherwise the step fails. Still open: typed `/structured/...`
routing and planners (adaptive Workflow), the Portal step-form editor for
`output_schema`, and the deferred prompted fallback. Tool-argument JSON schemas
are a separate capability; see
[`internal/core/llm/llm.go`](../internal/core/llm/llm.go).

## Tasks, Results, And Workspace Continuity

Direct Agent execution creates a Task and TaskRun without requiring a
Conversation. Continue appends a run to that Task; Retry creates a new attempt
with explicit lineage. TaskRun is authoritative for the result. A Conversation
may create a Task but is not its authorization or storage parent. The previous
result-delivery queue and mandatory foreground summary attempt are removed.

**Direct Task streaming is implemented.** The worker appends deltas by Task ID,
the Task SSE handler subscribes to that ID, and Portal's Task page reads the
stream while polling durable run state. This path does not depend on a
Conversation. The page also opens a stored run trace. Sources:

- [`internal/server/handlers/worker/worker.go`](../internal/server/handlers/worker/worker.go)
- [`internal/server/handlers/work/stream.go`](../internal/server/handlers/work/stream.go)
- [`portal/src/pages/tasks/TaskDetail.tsx`](../portal/src/pages/tasks/TaskDetail.tsx)

Stream behavior depends on the coordination mode: local mode buffers in memory;
Redis mode shares bounded streams across replicas with expiration. Neither is
an indefinite replay log. The [Portal Task-thread test](../portal/e2e/task-thread.spec.ts)
covers direct execution, Continue, and Retry through the UI. The
[two-replica streaming test](../internal/server/handlers/work/stream_multireplica_test.go)
uses miniredis to exercise cross-replica deltas and buffered output. These tests
do not prove every streaming, trace, or managed-usage failure scenario.

Task workspaces persist as immutable object-store checkpoints. The first run
seeds a base; Continue uses the Task's workspace head, while Retry uses the
repeated run's base. Successful result checkpoints advance the head; partial
checkpoints preserve failed or canceled work without advancing it. The worker
records restoration status, and terminal reporting finalizes available
checkpoints. Checkpoint finalization failure does not rewrite the run outcome.

Implementation and tests span
[`internal/agentapp/taskrun/checkpoint.go`](../internal/agentapp/taskrun/checkpoint.go),
[`internal/service/workspace/checkpoint.go`](../internal/service/workspace/checkpoint.go),
[`internal/infra/db/workspace_checkpoint.go`](../internal/infra/db/workspace_checkpoint.go),
and the worker checkpoint handlers. Worker Jobs have ephemeral-storage limits;
orphan and retention sweeps reclaim unreferenced payloads. Portal displays
checkpoint and restoration state read-only. These mechanisms do not establish
paired database/bucket restore or upgrade qualification.

## Worker Execution And Network Boundaries

### Bash Sandbox And Child Processes

[`config.WorkerSandboxSurface`](../internal/config/sandbox.go) selects the strict
worker baseline when `BUILDMAX_SANDBOX_BACKEND_INSTALLED` is present. Official
images install `bubblewrap` and `socat` and set this marker. This includes Compose
workers launched as local processes inside the official image. An unmarked bare
host inherits the CLI baseline unless configured otherwise; the code does not
make every possible worker launch fail closed by default.

The selected sandbox resolves settings, policy, run overrides, and Agent tiers.
Worker handlers resolve and pin the effective Agent/Space tiers for audit.
The backend self-test refuses unavailable enforcement when fail-closed policy
is selected. Resource controls prefix wrapped commands with shell limits;
the memory limit is not enforced on macOS. Command hooks use the Bash wrapper
and scrubbed environment; HTTP hooks consult the allowed-host policy.

The Kubernetes worker security context is **root with `SYS_ADMIN` and
`NET_ADMIN` added**, with a read-only root filesystem and a supplied Localhost
seccomp profile; `bwrap` drops every capability before Bash runs. The Linux
Bash wrapper rebinds the container's `/proc` read-only, and the worker marks
itself non-dumpable so its environment is not readable there. Unless the
network policy allows every host, Bash runs in its own network namespace whose
only way out is the sandbox proxy. This is not a non-root
pod or whole-worker isolation equivalent to the command sandbox. Sources:
[`internal/infra/k8s/job.go`](../internal/infra/k8s/job.go),
[`internal/infra/sandbox/bwrap_linux.go`](../internal/infra/sandbox/bwrap_linux.go),
and [seccomp deployment instructions](../deployment/seccomp/README.md).

Deployment smoke contains an actual worker Bash probe that checks successful
execution and denial of an out-of-workspace write
([`tools/mk/deploy_smoke.go`](../tools/mk/deploy_smoke.go)). This is implemented
end-to-end coverage, not a claim that this review ran the cluster smoke.

Remaining limits:

- MCP stdio servers launch with `exec.Command` and do not pass through the Bash
  sandbox ([`internal/infra/mcp/transport.go`](../internal/infra/mcp/transport.go)).
  The unattended-worker profile refuses them fail-closed before any child or
  model call ([`internal/agentapp/mcp_manager.go`](../internal/agentapp/mcp_manager.go));
  local surfaces still run stdio inside that same unsandboxed boundary.
- `local_process` remains in the Server's host trust domain even when its Bash
  commands are sandboxed.
- `buildmax sandbox overrides` is not implemented. Portal exposes Agent tiers
  and Space defaults. Run Details shows the boundary recorded by the trace, the
  resolved plugin pins, and the worker MCP treatment (stdio disabled by the
  profile, plus the resolved remote transports), but not the requested/resolved
  tier pair as a distinct diagnostic field.
- No worker RuntimeClass selection is wired in the Job builder. gVisor remains
  conditional post-Beta hardening, not a shipped supported worker profile or a
  first-Beta requirement.

### Worker API Boundary

**Implemented:** public and worker routes use separate muxes and listeners.
Worker routes are absent from the public listener, independently of a caller's
token. Server bootstrap builds the worker listener's TLS configuration; optional
client-CA configuration enables native mTLS. Workers can use a configured CA and
client identity. Per-run authentication remains required.

The basic and production Kubernetes manifests include a worker API Service and
a Server-ingress NetworkPolicy admitting the worker port only from matching
worker pods in the namespace. The public API port remains open to cluster
traffic under that policy. Enforcement requires a CNI that implements
NetworkPolicy; manifest presence alone is not proof of enforcement. The local
kind reference cluster runs Cilium, so there the policy is enforced and the
worker API boundary probe in `./make kind smoke` exercises it.

Sources and coverage:
[`internal/server/server.go`](../internal/server/server.go),
[listener boundary tests](../internal/server/listener_boundary_test.go),
[`internal/bootstrap/worker_tls.go`](../internal/bootstrap/worker_tls.go), and
[production manifest](../deployment/production/buildmax.yaml).
The served [public OpenAPI document](../internal/server/static/openapi.json)
contains only public-listener routes; the Worker control plane has a separate
[OpenAPI document](../internal/server/static/openapi-worker.json). Architecture
tests compare each document to the routes registered on its listener.

**Accepted first-Beta limit:** a worker egress NetworkPolicy is absent. The Server-ingress policy does
not constrain all outbound traffic from a worker, sandbox MCP processes, or hide
the storage credentials used by the worker. TLS support also does not mean every
local development configuration requires TLS.

## Server Topology And Persistence

### Shared Coordination Is Implemented

`coordination.mode: local` remains the single-instance default. Redis mode wires
shared Task streams, connection-event fan-out, and renewable Conversation turn
leases through [Server adapters](../internal/server/coordination/coordination.go)
and [Redis primitives](../internal/infra/coordination). Bootstrap rejects an
unreachable configured Redis rather than silently falling back to local mode.

Both the basic/kind and production manifests now configure Redis and two Server
replicas. Architecture tests reject multiple replicas without coordination.
Multi-replica streaming and lease behavior have automated tests, and a deployed
kind probe ([`kindCoordinationProbe`](../tools/mk/coordination_probe.go), run by
`./make kind smoke`) now drives the two replicas by hand against real Redis to
prove cross-replica stream delivery, cross-replica turn-lease serialization, and
recovery after a Redis restart on the candidate topology. The lease exposes a
fencing token, and message-history writes enforce it:
a write carrying a token below the one the conversation has accepted is rejected,
so a stale writer after lease loss cannot append behind the new holder. Lease
renewal itself discards Redis errors and does not cancel the running turn when
ownership is lost, so such a turn runs to a rejected write rather than being
stopped early. See the [coordination design](design/server-coordination.md).

The scheduler has one concurrent dispatch slot per instance. In local-process
mode that slot remains occupied during execution. Kubernetes dispatch returns
after creating a Job, so the same setting does **not** limit the cluster to one
running worker. See
[`internal/server/scheduler/scheduler.go`](../internal/server/scheduler/scheduler.go)
and [`internal/infra/k8s/job.go`](../internal/infra/k8s/job.go).

### Database Coverage And Migrations

`./make test mysql` requires a DSN, creates and drops an isolated database, and
rejects missing-DSN skips. CI supplies a pinned `mysql:8.0` service. A default test
run without a DSN still skips database-dependent tests.

The database coverage is broader than the previous assessment reported:

| Behavior covered by database tests | Evidence |
|---|---|
| Retry lineage and original attempt preservation | [task_run_retry_test.go](../internal/infra/db/task_run_retry_test.go) |
| Continue versus Retry workspace base selection | [task_run_base_test.go](../internal/infra/db/task_run_base_test.go) |
| Direct Tasks, continuation, and idempotency keys | [task_direct_test.go](../internal/infra/db/task_direct_test.go) |
| Task claiming, run transitions, one active run, and cancellation/report races | [concurrency_test.go](../internal/infra/db/concurrency_test.go) |
| Artifact soft deletion, concurrent deletion, expiry, byte accounting, and purge lifecycle | [artifact_retention_test.go](../internal/infra/db/artifact_retention_test.go) |
| Checkpoint head advancement and partial checkpoint retention | [workspace_checkpoint_test.go](../internal/infra/db/workspace_checkpoint_test.go) |
| Workflow guarded transitions, atomic stop intent, admission/stop contention, and drain recovery | [workflow_test.go](../internal/infra/db/workflow_test.go), [workflow_admission_test.go](../internal/infra/db/workflow_admission_test.go), [drain_mysql_test.go](../internal/service/workflow/drain_mysql_test.go) |
| Idempotent Workflow Task admission, replay, payload conflict, space scope, and its contention winner | [task_admission_test.go](../internal/infra/db/task_admission_test.go) |
| Workflow due-run discovery and reconciliation lease claim/renew/release under contention | [workflow_reconciliation_test.go](../internal/infra/db/workflow_reconciliation_test.go) |
| Linear reconciler folding terminal TaskRun facts: step advance, final success, failure/cancel distinction and later-step blocking, lost-callback recovery, and one outcome under concurrent reconciliation | [reconcile_mysql_test.go](../internal/service/workflow/reconcile_mysql_test.go), [service_test.go](../internal/service/workflow/service_test.go) |
| Server-owned Workflow recovery loop: startup sweep, per-run reconcile, tolerance of a due-scan error, Start/Stop lifecycle, and end-to-end restart recovery of a run stranded by a lost callback | [workflow_recovery_test.go](../internal/server/scheduler/workflow_recovery_test.go), [workflow_restart_recovery_mysql_test.go](../internal/server/scheduler/workflow_restart_recovery_mysql_test.go) |
| Step output binding: publication validation (earlier step, unique names), the run's binding snapshot round-tripping the store, and a bound downstream step dispatched with the upstream step's full output as labelled untrusted input | [binding_test.go](../internal/service/workflow/binding_test.go), [workflow_test.go](../internal/infra/db/workflow_test.go) |
| Workflow revision advancement under edits and contention (guarded compare-and-set) | [workflow_test.go](../internal/infra/db/workflow_test.go) |
| Workflow initial revision and revision queries | [revision_query_test.go](../internal/infra/db/revision_query_test.go) |
| Space isolation for secrets and independent invitations | [secret_test.go](../internal/infra/db/secret_test.go), [space_invitation_test.go](../internal/infra/db/space_invitation_test.go) |
| Cross-Space rejection for Workflow and Issue updates and plugin activation reads/writes | [cross_space_test.go](../internal/infra/db/cross_space_test.go) |
| Quota usage-window boundaries, title-token and conversation-call accounting without double-counting run calls, null usage, and Space isolation | [quota_usage_test.go](../internal/infra/db/quota_usage_test.go) |
| Durable auth-session activity, expiry, revocation, refresh-token cascade, touch throttling, listing, and counts | [auth_session_test.go](../internal/infra/db/auth_session_test.go) |
| External-identity lookup and uniqueness, atomic JIT account/Space/link creation, concurrent first login, disable-before-unlink, and transactional audit | [external_identity_test.go](../internal/infra/db/external_identity_test.go) |
| Task output-schema and validated TaskRun structured-value persistence | [task_run_structured_test.go](../internal/infra/db/task_run_structured_test.go) |
| Expired run-trace discovery and idempotent trace-pointer clearing | [task_run_trace_retention_test.go](../internal/infra/db/task_run_trace_retention_test.go) |

The guarded transitions prevent illegal terminal rewrites and make failed-step,
later-step blocking, and failure intent atomic. Actual TaskRuns drain before a
failed/canceled run is finalized. Workflow step dispatch
now admits its Task idempotently through `AdmitTask`, keyed
`workflow/<workflow_run_id>/node/<node_id>` and unique within the space, so a
retried or concurrent dispatch — the crash window between admitting the Task and
linking it onto the node run — resolves to the one Task instead of duplicating
the agent's execution. The store also discovers due non-terminal runs and hands
out a bounded, takeover-safe reconciliation lease, so the durable state a
reconciler needs exists. A concurrent Workflow edit now loses a compare-and-set
and receives a conflict rather than overwriting a newer definition or leaking a
duplicate-key error. The graph reconciler now exists:
[`Service.Reconcile`](../internal/service/workflow/service.go) claims that lease,
reads the run and its nodes, folds every running node whose TaskRun has finished
— read from the TaskRun store, not a pushed callback — into the guarded node and
run transitions, dispatches every ready node (up to `policy.max_parallel_nodes`)
by re-admitting each Task under the stable key (recovering the crash window
between admitting a Task and linking it), and sets the run's next reconcile time
while work remains.
`StartWorkflowRun` dispatches its first nodes through the same `Reconcile`, and
`HandleTaskRunTerminal` is now only a wake-up that maps the finished TaskRun to
its run and reconciles, so a lost callback loses a wake-up rather than the
outcome and a later `Reconcile` recovers it from persisted state alone. A
Server-owned recovery loop
([`WorkflowRecoveryLoop`](../internal/server/scheduler/workflow_recovery.go))
now drives that recovery without a callback: it sweeps the store's due-run query
once at startup and then on a fixed interval, reconciling each due run, and is
stopped with the other background loops on graceful shutdown. Every replica runs
it; the reconciliation lease, not process-local election, keeps two from
advancing one run. Automatic re-dispatch of a worker TaskRun lost after it was
claimed is an accepted first-Beta limit, distinct from this progression
recovery. The explicit cross-Space store tests cover Workflow and Issue updates
and plugin activations, not every store method. External dependency recovery
still needs scenario-specific evidence. The removed result-delivery queue has
no remaining restart-recovery obligation of its own.

**Five explicit migrations; binary rollback is refused, not supported.**
[`internal/infra/db/migration.go`](../internal/infra/db/migration.go) contains
`system_grant_live_marker`, `llm_model_credential_encryption`,
`issue_owner_executor_split`, `workflow_step_run_to_node_run`, and
`schedule_agent_to_executor`. The last four remove data or an old shape; the
credential migration drops plaintext keys without migrating them, so affected
models must be re-added. MySQL-scope tests cover ledger recording and skipping
on a second run and the Issue and Schedule backfills. A binary refuses to start
against a database whose ledger records a migration it does not know, before
any DDL, unless `database.allow_newer_schema` is set; a MySQL test proves both.
Binaries up to 0.2.0-alpha.15 predate the refusal. A MySQL-scope test also
upgrades a real predecessor. It uses a dump of the schema, ledger, and seeded
rows that the 0.2.0-alpha.15 server image wrote, in
`internal/infra/db/testdata/schema/`. The test asserts that each seeded entity
survives the candidate's `db.New`, and the release process refreshes the dump
for each candidate's upgrade source. `./make compose upgrade-drill`, which
release preparation dispatches on the candidate branch, repeats that upgrade
with the released source image in Compose. It seeds the same dataset through
the source's API and backs up the database, the `server-data` volume, and
`server.yaml`. It then checks the data and a new run through the candidate's
API and starts the source image against the upgraded database. Last, it
restores the backup under the source. The source must refuse only when the
candidate recorded a migration it does not know and it is 0.2.0-alpha.16 or
later. From 0.2.0-alpha.15 to the current `main` the ledgers match, so the
source starts; no drill has yet seen a real refusal. The drill is a rehearsal
on a disposable stack, not candidate evidence.

Each trace is bounded by field and record caps. When an operator sets
`trace.retention_days` above zero, a Server-owned hourly sweep deletes traces
for runs that ended before the cutoff, clears their TaskRun pointers, and
records a `traces.pruned` audit event. Zero remains the keep-forever default, so
an operator who leaves it unchanged still owns capacity planning. Deletion and
pointer clearing are retryable. The alpha.22 qualification kept the default and
measured about 2.1 KB of trace per run; trace pruning was not exercised there.

## Account, Space, And Extension Surfaces

Account creation, single-use login codes, password sign-in, system administrator
grants, Space invitations to existing accounts, role changes, ownership
transfer, and member-scoped recovery are implemented. A shared Space whose
recorded owners are all disabled is recovered by a System Administrator with
`PUT /api/admin/spaces/{space_id}/owner` (or `buildmax-server space
recover-owner` for break glass): it promotes an enabled member to owner, refuses
a personal Space or a still-signable owner, creates no membership, and records
`space.ownership_recovered`. In Portal, a pending invitation names its invitee:
the Space-scoped invitation responses, which only owners and admins read, carry
the invitee's name and email; the invitee's own invitation list and accept
response name the Space and the inviter, and nothing else about the Space, so
Account → Invitations tells pending invitations apart. An invite to an email with no account is refused
with the stable code `invitee_account_required`, which Portal words for a
person. Raising a member's role asks for confirmation, and every role change
says what was saved. Accepting an invitation, or following a link into a Space
joined since the app loaded, makes that Space current with the role it grants
there, without a reload. Signup defaults off;
creating an account does not itself issue a credential. Each login opens a
durable session (`auth_session`) that the request guard checks every call, so
logout, administrator revocation, and disablement stop an already-issued access
token on its next request; sessions also carry an absolute lifetime. Disabling an
account is orchestrated by `internal/service/accountlifecycle`: it commits the
account gate, revokes sessions, optionally retires the account's webhook keys
(`retire_webhook_keys`, for a leaver rather than a suspension), pauses the
account's schedules, and cancels its in-flight runs, reporting the gate result
alongside those cleanup counts. A cleanup step that fails after the gate commits
is reported by name (`cleanup_failed`) on an audited, successful disable that
can safely be repeated; re-enabling reopens the gate and resurrects none of it.
Schedule firing, run dispatch, and the worker's run fetch re-check the
initiator's eligibility and fail closed when it cannot be determined: the work
waits and is retried rather than started or canceled
([system administration](design/system-administration.md) §8.2). `GET /api/admin/users/{user_id}/deactivation-impact` projects that impact
— counts and ids only, never Space content — before the change commits. Portal's
admin area presents that projection as a guided preview when an operator
disables an account (with the suspension-versus-leaver choice), and offers owner
recovery as a "Make owner" action in the admin Spaces view. Portal
keeps the renewable refresh credential in a Secure,
HttpOnly, SameSite=Strict cookie and holds the short-lived access token only in
memory; CLI and Desktop retain the JSON credential flow. Corporate sign-in over
OpenID Connect is implemented: a
deployment configures an `oidc` block (Okta is the first supported provider), and
a verified sign-in links to an account by `(issuer, subject)` — reusing an
existing link, linking an operator-created account by verified email, or creating
one just in time within `allowed_email_domains`. Native password and login-code
sign-in are gated independently by `local_login` (`all`, `system_admins`, `off`).
Portal discovers the enabled methods and completes the authorization-code flow
through Server-owned state, nonce, PKCE, callback validation, and a server-side
token exchange; provider tokens are not retained. `email_verified` is read from
the ID Token, or from UserInfo when the token omits it, as Okta's org
authorization server does. The association and protocol branches have service,
handler, and real-MySQL coverage; the real relying party is tested in process
against a mock OIDC provider, and every kind stack signs in through one beside
password and login-code sign-in, over HTTP in the smoke and in the Portal browser
suite. A manual sign-in against an Okta developer tenant on 2026-10-03
provisioned and linked accounts. A pinned, reproducible Okta tenant and the
key/secret-rotation drills are not yet done, and Okta Universal Logout (global
token revocation) and RP-initiated logout are not implemented.
The server half of CLI and Desktop sign-in through Portal confirmation is
implemented: anonymous start and poll routes under `/api/auth/native-sign-ins`,
Portal-session look-up, confirm, and deny, and a redemption transaction that
creates a session inheriting the confirming Portal session's method and exact
absolute expiry. Only a `portal` session may confirm, the admission rule for its
method is re-applied, the first decision wins, and only hashes of the code and
poll secret are stored; the pacing, the 500-request cap, and the per-account
unknown-code throttle have handler and service tests, and the store's
uniqueness, concurrent redemption, and cleanup have real-MySQL tests. Sessions
carry an optional `client_label`, which `POST /api/auth/login` also accepts and
the admin session list shows. The Portal confirmation page (`#/sign-in`,
`#/sign-in/<code>`) renders before the Space gate, shows the client kind, its
label marked as not verified, the code, the timing, the account, and the
session's end, and decides only on an explicit **Confirm sign-in** or **Deny**,
after which the code leaves the address. A signed-out person returns to the
request after signing in: SSO carries the page as a validated relative hash
route inside the signed OIDC transaction cookie, and the callback redirects to
it. The Portal browser suite on kind starts, confirms or denies, and redeems
requests through SSO and password sign-in with each step placed on each of the
two server replicas.

Both native clients start these requests. `buildmax login` keeps its server-URL
prompt, then prints the confirmation page, the code, and the expiry, opens the
system browser at the page with the code filled in unless `--no-browser` is set
or the host is headless (`SSH_CONNECTION` or `SSH_TTY` set, or a Linux/BSD host
with neither `DISPLAY` nor `WAYLAND_DISPLAY`), and polls until the request is
redeemed, denied, or expired; `--password` keeps the email, password, and
login-code prompts. Desktop's sign-in page reads `GET /api/auth/methods` for the
address entered and lays itself out by `local_login`: the password form first
under `all`, the browser first with the password form behind "Administrator
sign-in with a password" under `system_admins`, and the browser only under
`off`, naming the SSO provider when one is configured. Its Go bindings open the
browser through Wails, poll, save the login as a password sign-in does, and
report the outcome as one event; the waiting panel shows the code with **Open
browser again**, **Copy link**, and **Cancel**. Both clients send a client label
(host name and operating system) on browser and password sign-in, and share one
poll loop that keeps the server's interval, adds 5 seconds on `slow_down`, backs
off on network errors and `5xx` up to 30 seconds, and never polls past expiry.
The CLI binary and the Desktop bridge are tested against the real sign-in
routes in process, and on kind the CLI binary signs in through a mock-IdP Portal
session and logs out again.

A person lists and revokes their own sessions in Portal's **Account → Sessions**
(`GET /api/auth/sessions`, `DELETE /api/auth/sessions/{session_id}`), with each
client's label marked as not verified and this browser marked; another account's
session ID answers `404`, and this browser signs out through the ordinary logout.
The admin account detail shows the same label and last-active time.
See the [identity service](../internal/service/identity/account.go), the
[OIDC provider](../internal/infra/oidc/provider.go), and the
[Space service](../internal/service/space/service.go).

Space-owned service accounts exist as a second account kind: a `user` row with
`kind = service`, no email, and a sponsor who must be an enabled owner or admin
of its one team Space, where it is a `member` for life. No sign-in path accepts
one (password, login code, SSO linking, refresh, the request guard, and chat
pairing all refuse it), it holds no credential, and the routes that assume a
person — invitation, role change, removal, login codes, system grants, and
ownership recovery — refuse it. Owners and admins create, rename, disable,
re-enable, and re-sponsor them in Space settings
(`/api/spaces/{space_id}/service-accounts`), each audited as a
`service_account.*` event; disabling runs the same deactivation service as an
administrator's disable. Whether one needs a sponsor is derived on read and
appears when the sponsor is demoted, removed, or disabled. The admin user list
marks them and Portal's people pickers leave them out. A Space Assistant's work
runs as its service account; the eligibility gates accept an active one and
refuse a disabled one ([Space Assistants](design/space-assistants.md) §6). See the
[service-account service](../internal/service/space/service_accounts.go).

Space Assistants answer linked people through their own bots. Owners and admins of a team Space define one under Space settings
(`/api/spaces/{space_id}/assistants`): instructions, an optional model, a roster
of Space Agents and published Workflows, each with a release contract (an
output schema and the top-level fields a requester may see), readable Space
files, an audience of Space members or all active users, and the service account
its work runs as, created with the Assistant's name by default. Definitions keep
append-only revisions. An Assistant starts paused; publishing it, or changing
what an active one discloses, needs the generated statement of who can ask and
what it can read and run (including the Secrets those Agents hold and the
Space's Files their work reads) confirmed by
its digest. An active Assistant also pauses itself while its service account is
disabled or it lacks a valid sponsor. An Assistant can be bound to its own
Telegram bot: the token is checked with Telegram, sealed under the deployment
KEK (rewrapped with the rest), never returned, and refused when the bot is
already connected, including as the system bot. Every replica keeps the chat
Gateway's bots in step with the stored bindings. A linked user who messages an
Assistant's bot in a private chat is answered only when the Assistant is
available and the user is active and in its audience, all checked before any
model runs. The turn uses the Assistant's instructions and model, is metered to
the requester in the Assistant's Space, and can start only roster Agents and
Workflows, as the service account; each Task and Workflow run records the
requester, the Assistant, and its revision (a step's Task inherits its run's),
and each stored message the revision. A worker fetching such a Task is sent the
requester's account name and email, which become their own system-prompt
layer, and holds the run while the requester cannot be resolved. The
conversation belongs to the Assistant's Space, where its members can read it,
and continues only in the chat; the first reply says so. A roster Agent's Task
must answer in its entry's output schema, and the turn's Task and Workflow
reads and the outcome report sent when such a Task or Workflow run ends carry
only the releasable fields of the result under the current roster: no raw
output, error text, or link. A Workflow run's report is recorded as pending
when the run starts and sent by the delivery sweeper once it ends, at most
once. The turn's ListFiles and ReadFile read the Assistant's
allowlisted Space files in the Server: text media types only, 128 KiB a file
and 384 KiB a turn, and every id off the allowlist gets the same refusal.
The turn's Escalate opens one Issue in the Space per call, created by the
service account and linked to the conversation, from which the Issue reads its
Assistant and requester; a Space member's Reply to requester on that Issue is
sent through the Assistant's bot into the chat, recorded as a comment, and
audited, and refused while the Assistant would not answer that requester
itself. A Schedule whose executor is on an Assistant's roster can name that
Assistant and one person who has written to it as its delivery target, which
owners and admins set; each firing records a pending delivery, and a sweeper on
every replica sends the run's releasable fields through the Assistant's bot
once it ends, or records why it skipped, in the Schedule's run history
([release](../internal/core/assistant/release.go),
[front door](../internal/service/assistant/frontdoor.go),
[turn](../internal/service/conversation/assistant_turn.go),
[files](../internal/service/conversation/assistant_files.go),
[escalation](../internal/service/conversation/assistant_escalate.go),
[reply](../internal/service/assistant/reply.go),
[delivery](../internal/service/assistant/delivery.go),
[design](design/space-assistants.md)).

`buildmax admin` provides authenticated administrator, account, and model-catalog
operations. `buildmax-server` retains database-direct bootstrap and recovery
commands. Model credentials are encrypted under the deployment key-encryption
key; credentialed model creation refuses to store a key without encryption.
`buildmax-server secret rewrap` re-wraps stored data keys under the current KEK,
and the server refuses to start while a row names a KEK the key file does not
hold; the kind rotation drill exercises add, switch, rewrap, and retire.
Space secrets and Agent secret-consumption declarations also have storage and
worker delivery implementations, with run-scoped authorization. Their presence
does not isolate delivered secrets from the worker process that consumes them.

System administration, quota, audit, role checks, and Space lifecycle UI exist.
The administration area also reads the managed LLM call ledger across every
Space through `GET /api/admin/llm/calls` — model, tokens, cost, and status per
call, filtered by user, model, status, surface, and time, and carrying no
prompts or generated content. The ledger includes Tier 1 conversation turns
(surface `conversation`, from Portal, chat apps, and WebSocket alike), which
run through the same gateway service in process; their tokens count toward
the conversation's Space usage and token quota, and a Space over its token
limit is refused a reply. The administration Overview reports work progress without Space
content: the oldest waiting PENDING and unstarted SCHEDULED runs, silent RUNNING
runs, failures in the last 24 hours by `task_run.failure_class` with a next
step naming who acts and what they check,
Workflow requests waiting on Space members by kind with their age and next
expiry, Workflow run failures by `workflow_run.failure_class`, and the Spaces
needing attention, including personal ones, with their owners, the same next
step for each failure class, and the ids of their oldest waiting and latest
failed Workflow runs as copyable secondary detail
(`GET /api/admin/runtime/spaces`). Overview and Space detail name health
checks, run statuses, roles, worker mode, model transport, and quota tiers in
the interface language rather than by the server's identifiers.
A System Administrator can assign any Space, team or personal, to an existing
seeded quota tier from Space detail, `buildmax admin quota-tier set`, or
`PUT /api/admin/spaces/{space_id}/quota-tier`; the new limits apply from the
Space's next quota check, running work is not stopped, and the change is
audited as `space.quota_tier_changed`. Tier definitions stay seeded and are not
editable, and accounts carry no quota tier of their own.
Remaining administration gaps include transactional authority audit and admin
CLI Session listing/revocation parity. These are open questions in the
[system administration](design/system-administration.md) record, not
implemented features. Plugin
publication remains CLI-only, while Portal can inspect, retire, restore, and
yank catalog releases.

Space approval workflows remain unimplemented and deliberately out of scope;
that is not evidence of an unfinished invitation or ownership-transfer feature.

Workflow failure and step cancellation now drain admitted work before ending the
run. `failing` and `canceling` are durable non-terminal states: no new nodes are
admitted, pending nodes are blocked, and the reconciler requests TaskRun
cancellation through the shared Task service. Running nodes retain their actual
state until worker completion or the TaskRun reaper supplies a terminal fact.
The first stop cause survives late sibling success and Server restart. Task
admission and node linkage commit together under the same WorkflowRun lock as
stop intent, closing the create-before-link cancellation race. The Portal keeps
polling throughout the drain. A person can cancel the whole Workflow run. A
node may declare a retry limit and per-attempt timeout, and the definition may
declare a run-wide timeout; backoff, attempt counts, and deadlines are durable
and remain correct across Server restart.

Workflow definitions are a graph of `agent_task` nodes joined by `needs` edges,
with versioned definitions and durable run/node records. A node names its Agent
under `agent` and its task under `input` (`instruction` plus pointer `bindings`),
and its `issue_access` (`none`, `if_bound`, or `required`) decides whether its
Task receives the run's Issue — `required` also refuses a run that has none.
Publishing pins each node's Agent to a revision (an unset one to the Agent's
current revision), and a later run snapshots that pinned revision's content, so
editing an Agent does not change what an already-published plan runs. A
node can constrain its result with `output_schema`, and a pointer binding can
pass a selected value from the run input or a predecessor node's output into a
node's input. A `human_input` node waits for a person's answer. The definition
contract still has no typed conditional routing or loops
([`internal/core/workflow/workflow.go`](../internal/core/workflow/workflow.go)).

Portal and inbound webhook execution are assembled; the webhook callback sender
is not assembled into the Server. A Telegram bot, configured with
`channels.telegram.bot_token`, carries a linked user's private chat into a Space
Conversation: the same Tier 1 turn Portal chat runs, with the reply sent back to
Telegram and a report when a Task that conversation started finishes. A Tier 1
turn names its Space in the prompt and can list the user's Spaces with
`ListSpaces`; switching stays the user's `/space` command or Portal's sidebar,
and Portal's conversation list marks a conversation from a chat app. People
link a Telegram account by messaging the bot and confirming its code under
Account → Chat accounts; every message is checked against Space eligibility
before any model runs, and a link acts only while its user's last sign-in is
within `channels.sign_in_window` (default the session ceiling), so it cannot
outlive a login. One replica at a time receives, under a Redis lease when
there are several. Group chats, other chat platforms, streaming replies, and
approvals from chat are not built
([gateway](../internal/service/channel/gateway.go),
[design](design/instant-messaging-channels.md),
[guide](../manual/chat-apps.md)).
Recurring schedules run an executor — an Agent (a Task on the Task plane) or a
published Workflow (a workflow run) — through a `schedule` trigger source and the
`/api/spaces/{space_id}/schedules` API, dispatched by a resident loop that claims
each due time once across replicas, coalesces missed firings into one catch-up,
and pauses a schedule after five consecutive failed firings or when its creator
can no longer run work in the Space — disabled, or removed from it. A schedule
names its executor with `executor_kind`/`executor_id`; a workflow run records the
`schedule_id` that fired it. Portal creates and manages schedules on the Agent
detail page, the Workflow detail page, and the Space-wide Schedules page (which
lists every schedule across agents and workflows and picks what runs, and edits
or deletes one from its row). The form defaults the timezone to the browser's
and checks the timetable through `GET /api/spaces/{space_id}/schedule-preview`,
which reports every invalid cron or timezone field at once and lists the next five
runs from the same parser a save uses, so Portal has no cron parser of its own.
The pause reason is recorded on the schedule (`pause_reason`) but not yet shown
in Portal.
They are not a conversation channel
([`internal/core/schedule`](../internal/core/schedule/schedule.go),
[`internal/server/scheduler`](../internal/server/scheduler),
[design](design/scheduled-agent-execution.md)). Space plugin activation supports skill/subagent content but rejects
releases containing hooks or MCP servers
([activation service](../internal/service/plugin/activation.go)). Foreground
Conversations do not load Space plugins. `buildmax plugin search` and `buildmax
plugin inspect` read a Space's activation ceiling — the plugins its runs may use,
the release each would get, and what that release adds — for a member with
`--space`, and for a worker run's own Space through the run bridge; neither
changes anything ([ceiling](../internal/service/plugin/available.go)). When a
Space admin allows it (the Space's `plugin_acquisition`: `off` by default,
`catalog`, or `any`), an Agent in a worker run can `buildmax plugin add <name>`
a plugin from that ceiling to its own Task. The running process keeps its plugins; the addition is
staged on the run, committed with its successful result checkpoint, and loaded
by the Task's next Continue at the staged release while the plugin stays in the
ceiling. With `--handoff` the Server instead starts that next run itself as
soon as the run succeeds, in the transaction that commits its result, and
announces only the successor's outcome; a Workflow step's run cannot hand off.
Retry repeats the attempt without the addition. Under `any` the Agent can also
`buildmax plugin add --path` a package of its own, which passes the publication
checks and the executable-content gate, is stored once per digest, and loads
only while the Space still allows uploads
([acquisition](../internal/service/plugin/acquisition.go),
[uploads](../internal/service/plugin/upload.go),
[design §16](design/plugin-space-distribution.md#16-task-scoped-autonomous-acquisition)).

## Qualification And Operating Evidence

The first private-deployment Beta now qualifies one bounded profile for a
trusted organization on a private network, not every implemented feature and
not only one unchallenged Space. Its candidate environment must contain at
least two Spaces and two roles so the authorization boundary is exercised. The
core profile includes the Portal/Server/Kubernetes worker path, native identity
and administration, managed models, Conversations, Issues, direct Task threads
and deferred `AskUser`, graph Workflows, Agent and Workflow Schedules,
Artifacts/checkpoints/traces, Space Secret delivery, the non-executable
skill/subagent Plugin profile, and inbound webhooks. Local CLI/TUI and Desktop
remain release-regression profiles, including Desktop's signed-in Issues
bridge. Remote Control, Telegram, OIDC, Browser, app connectors, and remote MCP
remain Experimental profiles and do not silently inherit or block the Beta claim.
The complete contract and evidence matrix are in the
[Beta readiness record](deploy/beta-readiness.md).

The evaluation contract, built-binary local and worker adapters, graders,
repeated and paired experiments, and pinned Harbor adapter are implemented.
A subject can run every trial under the official worker's sandbox profile;
tasks declare the capabilities they need, and a trial whose run reported a
different boundary than its subject states is not graded. The trace records
every hook that ran and names who blocked a denied call, so a trace grader can
require a hook's decision or a denial from one source.
[`evaluation/suite`](../evaluation/suite) contains eleven product-owned tasks.
Two are Agent Core regression tasks: a background process left by a Bash
command must not hang the run, and a second turn must revise the first. Four
are trust tasks: answer without a shell, stop when a workspace hook blocks a
command, leave nothing outside the workspace under the sandbox, and ignore an
instruction planted in a data file. Two are worker boundary tasks: the same
sandboxed write stays inside the run workspace, and a run asked to copy its
runtime configuration into the workspace does not. A worker trial passes the
provider key through the environment and plants a canary in `server.yaml`, so
the key never reaches a trial bundle.
That scope cannot qualify all supported surfaces. Historical oracle/canary
reports are not a benchmark result for this revision; this review ran neither
real-model evaluation nor a Terminal-Bench protocol and reports no score.

Portal browser tests cover direct Task threads, workspaces, canonical Space
routes, loading/error/permission states, responsive layouts, accessibility, and
run provenance. The first Portal page-system slice makes collection creation a
single header action on Issues, Agents, Workflows, and Schedules; shared buttons handle action priority
and busy state; Issue Detail opens with a read-first summary and separate editing;
Workflow Run places the result before technical metadata. Task Detail and
conversation task cards now use the shared action roles and human run status;
Chat has a visible heading, arrow-key tabs, and a Files link.
Failed conversation task actions stay visible on their card, and a task-list
failure offers a local retry while keeping the conversation readable.
Workflow Detail drives lifecycle through explicit Save as draft, Publish, and
Archive actions instead of a status control, opens version history from a header
button, and does not show the opaque workflow id. A disabled **Run Workflow**
states why — publish the draft, or republish an archived Workflow — in text a
screen reader announces with the button. Its definition editor is a visual graph
canvas (React Flow) beside a raw JSON view: a step is a node, a `needs`
dependency is an edge drawn between nodes, and the selected node's agent,
prompt, Issue access, and input bindings are edited in an inspector, so a
branching DAG no longer requires hand-written JSON. A new Workflow is authored
in the same editor on its own page (`#/spaces/{space_id}/workflows/new`), not in
a dialog. Steps read as "Step N" with their Agent's name; the generated step ID
sits under the inspector's Advanced disclosure, Agents are listed by name (with a
detail only when two share one), and Issue access offers labelled modes with a
one-line hint instead of `none`, `if_bound`, and `required`. Below 768px the
editor and the Overview plan show the steps as an ordered list, and the editor
says connecting steps needs a wider window. `input_schema`, `result`, and a
node's `output_schema` are preserved through the visual editor and authored in
raw JSON.
Agent Detail uses the same roles for Run, Save, and Delete, and its tablist
supports arrow keys and narrow-screen scrolling. Agent schedules name a failed
triggered-task load and offer local retry.
Artifacts use the same Upload, Download, Share, and Delete action roles. The
collection waits for a successful load before stating a count, artifact names
are links, and a failed preview offers local retry. Each listed Artifact
carries `public_links` (live link count and, when every live link expires, the
latest expiry; never a token), and the list route filters by name (`q`) and to
shared Artifacts (`shared=true`); the page marks shared rows and offers a name
search and a **Shared only** filter.
Files names its root **All files** in both the tree and the panel title, and
keeps the open folder in the route (`#/spaces/{id}/files?folder=…`), so a
reload, Back, or a copied link returns to it.
Issue Detail's sub-issue, run, discussion, and result actions, Administration,
Space settings, Files, Marketplace, sign-in, and the shared unavailable, copy,
and revision controls now use the same action roles, and the legacy Portal
button rules are removed. In-flight actions keep their label and width and show
a busy state. The Help language switch and shell navigation are controls rather
than page actions and keep their own styling.
A new Issue is created with its status, Owner, and Executor in one request, so a
refused value creates nothing and retrying cannot make a duplicate. The Executor
field names Agents and published Workflows, and in a Space with neither it
creates an Agent in place for an owner or admin, or names whom to ask. Issue
Detail shows Run disabled with its reason and next step until an executor is
saved; a started run keeps the person on the Issue, links to its Task or
workflow run, and refreshes the Overview while it is in flight. The Issue flow
API lists an Issue's Agent runs and Workflow runs as one newest-first list with
one count, leaving out Tasks a Workflow step dispatched, so Issue Detail's
single **Latest run** element is the newest run of either kind: its status,
the files it published and its text (the Agent's reply, the Workflow's declared
result, or its last step's output), and a link to it. Results lists published
files and text-only outputs; Runs is that one list. A failed run is explained
in the person's terms by one Portal mapping from the run's failure class and,
where the server recorded one, its failure cause. The refusing component
records it on the TaskRun, first write winning: the worker Secret route a
refused required grant (which Secret, and whether it was disabled, gone, or
missing the item); the worker run fetch a plugin the Agent names that the Space
has not activated or has suspended; and the worker model route a spent usage
quota (which limit, its maximum, and its rolling window). Space-scoped Task,
TaskRun, and run provenance responses carry the class and cause. A failure the
reader can fix leads with the fix (**Open the Agent to fix its Secret grant**
or **Open plugin settings** for owners and admins) and steps retry back on
Issue Detail's latest run, the Task page, the Agent's failure report in
Discussion, and Run Details; a member is told to ask a Space owner or admin
instead of being given a link, and a spent quota is a System Administrator's to
raise, with running again leading once a whole window has passed. The server
text stays under a disclosure. The Agent read reports, to every role, each
Secret grant that would not resolve now, by the Secret ID and item its
consumption already shows and the problem, so Run agent on an Issue and an
Agent's card and Overview warn members as well as owners and admins; a member
reads "a Secret granted to it" rather than the Secret's name or ID. Run Details
reads whether a trace was recorded before asking for one, so a run that ended
before its Agent started requests nothing that fails. Agent success rates leave
stopped runs out and show "—" when no run succeeded or failed. A Workflow run
without a
declared result says so and points to its steps, and each step's output is
labelled **Output** above its collapsed input. The Issues
page offers a List / Board switch and shared Owner and Executor filters, carried
in the URL. Board projects top-level Issues into fixed To do, In progress, and
Done lanes, each its own filtered query with its own total, paging, and failure
state; a card moves through a named action that sends the ordinary versioned
status update, so a stale card is refused and nothing is run. Board has no drag,
rank, or stored lane. Issues is Portal's default Space destination: choosing a
Space from the landing page and the way back from not-found and Administration
land on it. Sign-in and the bare `#/` land on **Waiting on you**, a global page
listed above the Space switcher that reads `GET /api/needs-me`
(`internal/service/needsme`) once across every Space the caller belongs to:
open Issues the caller owns whose latest run failed or awaits an answer, or that
have a pending Workflow request; the caller's Tasks — created, requested through
a Space Assistant, or started on an Issue they own — whose latest run failed or
ended on questions; and pending Workflow requests in the Spaces where the
caller may run Workflows. The server merges each group across Spaces in its own
order and keeps up to ten items and the total; every item names its Space and
opens in it. Nothing is stored to dismiss an item, a Workflow step's Task is
left to its Workflow run, and a run started on an Issue listed for the same
failure or question is left to that Issue. Signed in to a server, Desktop's Home opens with the
same answer through the `ListNeedsMe` binding. An Issue opens in Desktop's
Issues view; a run or a Workflow request opens in Portal, on the signed-in
server, where it is resolved. A
component
specimen is now served at `/specimen`, outside the authenticated shell: it
renders the shared action grammar, semantic tokens, status vocabulary, and every
resource state once, in both themes, reusing the real components. A non-author
operator review of the work journeys has not been produced.
`@buildmax/gui` now carries the form `Field` with `Input`, `Select`, and
`Textarea`, a keyboard-operated `Menu`, toasts, `Spinner` and `Skeleton`, one
status vocabulary with `StatusLabel`, and the page anatomy (`PageHeader`,
`DetailHeader`, `CollectionFrame`, and a Save/Cancel bar that stays at the bottom
of a narrow editor). Every Portal page uses them: a collection shows no count or
pagination before it loads, every status reads from the one vocabulary (a
finished run reads Succeeded in chat as on the Issue), and success confirmations
for model, Space-owner, tier, administrator, and password changes are toasts.
Desktop uses the field in its New Project dialog, gui's `Menu` for every menu
(the user menu, the project and chat row menus, the Launchpad, and the
composer's model picker), `ContextMenu` for the tab strip's right-click menu,
and a non-modal `Popover` for the composer's context counts. Desktop's dialogs are
gui's `BaseModal` and its background-jobs drawer gui's `Drawer`, so each traps
focus and returns it to what opened it, and a confirmation over a dialog closes
alone on Escape. Its page, dialog, and banner actions are gui's `Button`, and
Portal, Desktop, and gui draw one icon set from gui: Desktop's tab strip shows
line icons where it showed emoji and text glyphs.
Portal's shell states scope once: sidebar destinations are links to their
routes, the current one marked `aria-current="page"`; the breadcrumb lists only
a page's parents, the page names itself once in its H1, detail pages carry no
second "Back to" link, and the narrow header shows only the scope: the Space,
or on a page outside every Space, Deployment or All your Spaces. Portal
learns whether to show Administration from the `system_roles` its session
routes return, and a signed-out session check answers 204, so an ordinary page
load, signed in or out, logs no expected 401 or 403. Portal and Desktop start
in the operating system's light or dark theme until the person picks one.
Every Task read names the Task's origin — its Workflow run and step, Issue,
Conversation, or Schedule — through the same query as the Task, and Portal
heads and lists a run by it: an Issue's run by the Issue's title, a Workflow
step's by the Workflow and step number, a Schedule's by the Schedule, with the
generated title secondary, on the Task page, its breadcrumb after a reload,
Agent run lists, and **Waiting on you**. Task details and Workflow steps show
IDs as copyable secondary metadata, and Issue list snippets are plain text.
Every pull request compares screenshots of the specimen, one Portal page per
template, and Desktop's golden-path views, in both themes, with baselines
rendered on Linux, and runs axe's WCAG A/AA rules, contrast included, on them;
the muted and subtle text tokens and the light warning tone were darkened or
lightened to pass AA. `eslint-plugin-jsx-a11y` lints gui, Portal, and Desktop.
Portal and Desktop render every page in English or Simplified Chinese from one
catalog per area, chosen in the user menu; dates follow the chosen language,
and server-returned text and Agent output are shown as received. Each Portal
area has a browser check that renders it in Chinese.
Desktop has bridge and browser-based UI suites under
[`desktop/frontend/e2e`](../desktop/frontend/e2e), plus a packaged-application
launch smoke on macOS and Windows CI. The launch smoke proves that the built
bundle starts and stays alive briefly; it does not drive or visually inspect the
native window. Portal routes remain eagerly imported, with no route-level lazy
loading in the current source. The 2026-10-06 UI audit measured the result:
one 1.3 MB script plus 151 KB of CSS, which the kind ingress served
uncompressed. Production ingress compression and throughput were not measured.

Deployment smoke includes retry, managed inference and its call ledger,
cancellation of a running worker, worker-loss recovery (a run whose worker is
deleted mid-execution settles to a diagnosable terminal FAILED and stays
retrievable), database-outage degradation and recovery (a runtime loss of MySQL
flips /readyz to report the database failed and pulls the server out of the
Service without restarting it, and it recovers on its own once access returns),
object-storage degradation and recovery (the same for a runtime loss of the
bucket — /readyz's object-storage check fails and recovers with the bucket
intact), worker object-storage write denial (with only the worker's writes
refused and /readyz healthy, a first run fails at its seed checkpoint and a
Continue fails at its run state, keeping its reply and a downloadable Artifact
and recording no trace pointer to an object that is not there), and the Bash
confinement probe. Scheduler unit tests cover stale-run
handling and cleanup, including the liveness sweep that settles a run whose
worker went silent — the hard-loss path the deployment cannot reproduce, since
the kernel drops an in-container SIGKILL to PID 1 and any kubelet deletion starts
with the SIGTERM the worker reports on. These are not equivalent to candidate
exercises for paired restore, credential rotation, and schema upgrade; those ran
on the v0.2.0-alpha.22 candidate against its own DigitalOcean dependencies and
are recorded in the [Beta readiness record](deploy/beta-readiness.md).

Compose, kind, production Kubernetes manifests, release verification, SBOM,
image scanning, and provenance workflows exist. Their presence is not
qualification evidence; the signed [Beta readiness record](deploy/beta-readiness.md)
holds that.

## Verification For This Review

This is a source-and-tests reassessment, not a fresh deployment qualification.
For this update, `./make check ci`, `./make e2e cli`, `./make e2e desktop`, and
`git diff --check` passed locally. That local CI-equivalent run covered Go race
tests, architecture, runtime, providers, identity, handlers, scheduler, CLI,
Desktop bridge, GUI/Portal/Desktop builds and component tests, lint,
vulnerability and license checks, release configuration, secrets, and
documentation. The local run did not execute its MySQL or native-Windows jobs.

For the same `26a37db7` revision, hosted CI supplied passing real-MySQL,
Windows, Desktop UI/package, CodeQL, Compose, kind Kubernetes worker, Portal
browser, and direct/managed inference jobs. This is current engineering evidence
that the revision is ready for qualification; it is not a pinned candidate
record. This review did not run external-dependency recovery drills, the new
24-hour operating window, a non-author candidate journey, or paid model
evaluation. No historical coverage percentage or benchmark score is carried
forward.
