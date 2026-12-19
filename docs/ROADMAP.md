# BuildMax Roadmap

> **简体中文：** [阅读中文镜像](zh-CN/ROADMAP.md)
>
> **Audience:** users, operators, and contributors · **Status:** current — Alpha
> **Last reviewed:** 2026-12-12

BuildMax is an open-source Agent runtime for local work and private Space
deployment. CLI/TUI, Desktop, and Server/Portal use the same Go Agent Core.
You can use the local tools without deploying a Server.

**The next milestone is a dependable private-deployment Beta:** an operator can
deploy, run work, understand failures, and recover using documented procedures.
The v0.2.0-alpha.22 candidate passed that gate on 2026-10-04, with the waivers
and accepted limits in the [Beta readiness record](deploy/beta-readiness.md).
The releases since, v0.2.0-alpha.23 through v0.2.0-alpha.26, have not been
qualified. Releases stay Alpha-versioned until a Beta release is cut; no date is committed
here, and readiness depends on evidence, not the number of features implemented.

## At A Glance

| Horizon | User outcome | Current position |
|---|---|---|
| Available in Alpha | Run Agents locally or in a private Space, with managed models, background and scheduled work, shared results, and diagnostic traces. | Implemented capabilities have different limits; see the [current-state assessment](current-state.md) and [user manual](../manual/introduction.md). |
| Next: private-deployment Beta | Trust the worker boundary, supported Server topology, persistence, and recovery procedures. | R0 through R3 are closed: on 2026-10-04 the v0.2.0-alpha.22 candidate passed the Beta qualification on DigitalOcean, with its evidence published on the release. A Beta release has not been cut, and the releases since, through v0.2.0-alpha.26 on 2026-12-07, have not been qualified. |
| Later: evidence-led expansion | Richer Workflows, integrations, and local experiences that solve demonstrated user problems. | Candidate directions, not release commitments. |

This roadmap owns priority, sequencing, and release gates. Implementation
evidence belongs in [current state](current-state.md), design rationale in
[design records](design/README.md), and release proof in the
[Beta readiness record](deploy/beta-readiness.md). Approved work decomposed into
ready-to-execute units lives in the [backlog](backlog/README.md). “Implemented”
does not mean qualified in a real deployment. Earlier P0–P4 phase names in design records are
historical capability groupings; the R0–R6 priorities below govern current work.

## Active Priority Order

R0 closed the supported worker contract, R1 durable state correctness, and R2
long-running operation and recovery. R3 qualified one immutable candidate,
v0.2.0-alpha.22, through the documented operator journey on 2026-10-04.
R4–R5 are post-Beta, evidence-led work rather than prerequisites hidden inside
the release path. R6, opened on 2026-10-05 because the Portal and Desktop
experience had not been validated beyond its implementers, closed on
2026-12-12. The Beta now waits on requalifying a candidate that carries it.
These are priorities, not claims that someone is currently assigned to every
item.

Each priority below opens with a machine-readable `**Status:**` line —
`open`, `in-progress`, `candidate-proof-remains`, or `done` — that `./make board`
reports and an architecture test requires. It is the one-word position; the
prose that follows still carries the real detail and the `Done when:` gate.

### R0. Close The Supported Worker Contract

**Status:** done

**Done.** Official worker images select and probe the worker sandbox baseline;
Bash confinement, process limits, hook transport policy, worker API isolation,
trace boundary presentation, and resolved plugin presentation are implemented.
The supported unattended-worker profile disables stdio MCP fail-closed: a
resolved stdio server fails the run during assembly, before its command runs,
and the treatment is legible in TaskRun diagnostics beside the run boundary. Each
control is mapped to its evidence in
[trust harness](design/trust-harness.md) §6.1: Bash confinement and worker API
isolation are proven through the deployed worker path (the deployment smoke's
`assertWorkerSandboxConfines` and the kind worker-API boundary check), and the
stdio MCP, process-limit, and hook controls are proven where each executes on
that same proven worker profile.

**Evidence recorded:** no stdio MCP child runs outside the boundary claimed by
the supported worker profile; unavailable required enforcement fails closed; the
actual boundary and MCP treatment are legible in TaskRun diagnostics; and
deployment evidence covers those claims at the level trust harness §6.1 records.
Pod-wide destination control and an outer runtime sandbox remain accepted
first-Beta limits, not R0 gates. Full immutable-candidate qualification through
the operator journey is R3 and the [Beta readiness record](deploy/beta-readiness.md),
which stay open; R0 closing the worker contract does not assert them.

Design: [trust harness](design/trust-harness.md),
[worker API network boundary](design/worker-api-network-boundary.md), and
[sandbox boundaries](design/sandbox-boundaries.md).

### R1. Close Durable State Correctness

**Status:** done

**Done.** Redis mode supplies shared streams, connection events, and Conversation
turn leases, and the reference manifests run two coordinated Server replicas.
Workflow run and step-run transitions use guarded compare-and-set writes, with
failed-step finalization made atomic. Message-history writes enforce lease
fencing, so a stale writer is rejected rather than corrupting a conversation. A
task is no longer refused for the tokens its generated title spent, so a space
under its run limit no longer strands a Conversation on a token refusal. The
linear Workflow precursor is durably reconciled: a Server-owned recovery loop
sweeps due runs from stored state, so a lost callback or a restart no longer
strands one, proven against real MySQL.

**Evidence recorded:** the deployed candidate exercise the bar required now
exists. [`kindCoordinationProbe`](../tools/mk/coordination_probe.go), run by
`./make kind smoke` against the two-replica + Redis kind stack, drives the two
replicas by hand and proves the delivery, serialization, and recovery the bar
names: a task's worker output reaches a stream opened on either replica; a turn
holding the conversation lease on one replica keeps a turn on the other replica
from reaching the model until it releases; and both recover after the Redis pod
restarts. Stale writers cannot commit (fencing), refused work leaves no orphan
record (the title-token fix), and persisted work converges after interruption
without duplicate execution (the Server-owned reconciliation loop, proven against
real MySQL). Propagating a lost lease to the running turn and a Server
rolling-update drill remain open, but are R3 deployment-qualification concerns
rather than durable-state-correctness gaps; R1 closing does not assert full
immutable-candidate qualification, which stays with R3 and the
[Beta readiness record](deploy/beta-readiness.md).

Design: [Server coordination](design/server-coordination.md) and
[Workflow runtime](design/workflow-runtime.md).

### R2. Bound Long-Running Operation And Recovery

**Status:** done

**Test infrastructure implemented; lifecycle evidence remains.** The MySQL
scope runs on pull requests that change Go code and covers critical authorization, TaskRun state,
checkpoint, Artifact, and Workflow transition behavior. Deployment smoke covers
ordinary execution, cancellation, and now worker-loss recovery: a run whose
worker is deleted mid-execution settles to a diagnosable terminal FAILED and
stays retrievable. That drill exercises the graceful-termination path a rollout,
eviction, or drained node takes; the silent hard-loss path the liveness reaper
settles cannot be reproduced from the deployment and is covered at the store
level instead. Deployment smoke also proves database-outage degradation and
recovery: a runtime loss of MySQL flips `/readyz` to report the database failed
and takes the server out of the Service without restarting it, and it recovers
on its own once access returns, and it proves the same for object storage: a
runtime loss of the bucket flips `/readyz`'s object-storage check and recovers
with the bucket intact. It also denies only the worker's object-storage
writes while the server's path stays healthy: a run whose seed or run state
storage refuses ends FAILED with a cause naming the refused write, keeps its
reply and the Artifacts it published through the server, and records no trace
pointer to an object that is not there. A server now expires persisted run
traces on an operator-set window, defaulting to keep-forever and recording each
prune. Binary rollback is not supported: a binary refuses to start against a
database a newer release has migrated, and recovery is a paired restore. That
pull-request MySQL job also upgrades a real predecessor's schema and data: a dump
of what the declared upgrade source's server image wrote. Credential rotation
has a [runbook](deploy/credential-rotation.md) and a kind rehearsal,
`./make kind drill rotation`: the JWT secret, database password, object-storage
key, managed model key, and KEK are each rotated by Secret patch and rollout,
their old values are refused, sessions recover through refresh, stored data
survives, and the one measured disruption is the run in flight across the JWT
rotation, settled FAILED. Paired restore has a
[runbook](deploy/backup-restore.md) and a kind rehearsal,
`./make kind drill restore`: a quiesced `mysqldump --single-transaction`
then `mc mirror` backup, a wipe of the database, bucket, and server
namespaces, a restore with the original KEK, a clean
`storage verify --checksums`, and an unchanged API fingerprint, row counts,
and object digests, with a measured recovery time. A kind rehearsal is not
candidate evidence. Release preparation dispatches a Compose upgrade drill that
rehearses the predecessor image's upgrade to the candidate. It then starts the
old image against the upgraded database and recovers by restoring the
pre-upgrade backup. That is a rehearsal too, not candidate evidence. The
v0.2.0-alpha.22 candidate then proved paired restore, its upgrade, and
credential rotation on its own DigitalOcean dependencies (R3).

**Closed by the alpha.22 qualification:** paired database-and-bucket restore on
the candidate's own dependencies, the upgrade from the predecessor binary, and
credential rotation on the candidate. Trace storage is capacity-planned from the
measured growth; disk and bucket monitoring is waived for the first Beta.
Real-MySQL coverage for
[quota windows](https://github.com/icloudbb/buildmax/issues/498) and cross-Space
store scoping, and the deployed worker-loss, database-outage,
object-storage-readiness outage/recovery, and worker object-storage write-denial
drills, are done. Retire plans for removed mechanisms,
including the old result-delivery queue, rather than recreate them for a
checklist.

**Done when:** a long-lived deployment has bounded or explicitly capacity-planned
trace storage, critical persistence paths have real-database regression tests,
and the candidate has durable evidence for failure, restore, upgrade, rollback,
and rotation behavior.

Design: [verification program](design/verification-program.md) and
[end-to-end testing](design/end-to-end-testing.md).

### R3. Qualify One Private-Deployment Candidate

**Status:** done

**Qualified: v0.2.0-alpha.22 passed on 2026-10-04.** Account bootstrap,
login-code recovery, Space membership, managed models, direct and Issue-linked
Tasks, graph Workflows with human requests and retry/timeout policy, Schedules,
Secrets, the supported Plugin profile,
artifacts, traces, usage, audit, Compose/kind, and the production reference all
exist. None of that substitutes for exercising the immutable Server, worker,
and Portal artifacts proposed for release with external dependencies. The
expanded readiness contract is allowed to reveal small product gaps; such a gap
is R3 work when it prevents a documented core journey or operator diagnosis.

A 2026-10-02 exercise on DigitalOcean began on v0.2.0-alpha.18; the defects it
found were fixed through v0.2.0-alpha.21. A full rerun on v0.2.0-alpha.22 on
2026-10-03 exercised every gate on that one release, including a 24-hour
operating window that closed on 2026-10-04, and found no product defect and no
failed item. The project owner waived the non-author operator journey,
database password rotation, and disk and bucket monitoring, accepted the
remaining partial rows as limits, and signed the decision on 2026-10-04; the
redacted evidence bundle is published on the release.

**Next:** requalify a later candidate, now that R6 is done, then cut the Beta
from it. The gate qualifies the immutable artifacts proposed for
release, and v0.2.0-alpha.23 through v0.2.0-alpha.26 shipped Portal, Desktop,
sign-in, and security updates without qualification. On 2026-12-03 the project
owner chose this over cutting the Beta from the qualified v0.2.0-alpha.22
artifacts, so the first Beta carries those security updates and the rework. The
waived monitoring stays open for the first Beta.
Fix only gaps that the journey demonstrates. A 2026-09-28 operator drill showed the diagnosis
journey could not detect stalled or failing work from Administration; runtime
operations metadata
([system administration](design/system-administration.md) §13 M7) now closes
that gap. Quota-tier assignment blocked the quota-refusal journey, which could
otherwise change a tier only in MySQL, so it is now built. Transactional
authority audit and admin CLI Session parity remain open questions in that
record unless they block this outcome.

**Done when:** every required row in the Beta readiness record has durable
evidence, failures and accepted limits are explicit, and the qualification
operator, engineering owner, and release owner sign the decision.

Design: [Space membership lifecycle](design/space-membership-lifecycle.md) and
[Space governance](design/space-governance.md).

### R4. Measure Product Quality Beyond The Beta Gate

**Status:** in-progress

**Post-Beta; framework implemented and coverage limited.** Eleven
BuildMax-owned tasks and a one-task external canary establish the evaluation
path, not platform-wide reliability or a Terminal-Bench score. Public benchmark
breadth is not a prerequisite for qualifying the private-deployment contract.

**Next:** expand product-owned local, worker, Conversation, trust-boundary, and
deployment scenarios from observed failures. Collect performance and soak
evidence separately. Run the pinned Harbor canary before the full benchmark
protocol; publish a score only with the completed protocol and its conditions.
Evaluation subjects already run sandboxed and are held to task capabilities;
the trace records hook execution for trace graders to assert on; the Agent Core
regression suite has its first two tasks; and the trust and worker suites cover
hooks, the sandbox's write boundary, injected instructions, and the worker's
runtime configuration. Conversation and deployment adapters, performance and
soak evidence, and real-model runs are not yet decomposed.

**Done when:** product changes can be compared across representative,
reproducible scenarios, with uncertainty, failures, and limits reported
explicitly.

Design: [evaluation system](design/evaluation-system.md).

### R5. Deepen Product Capability From Evidence

**Status:** open

**Later; scope depends on demand and qualification results.** Durable Workflow
reconciliation, graph execution, and typed data bindings are implemented.
Failure and step cancellation now drain the actual TaskRuns before the Workflow
ends, with atomic Task admission/linkage and restart recovery of stop intent.
Candidate work includes conditional routing, further chat-platform adapters,
executable Space plugins, Portal performance, Desktop automation beyond its
in-app scheduled tasks, and throughput. The first real channel adapter ships: Telegram private chats reach
Space Conversations under the
[instant-messaging channels](design/instant-messaging-channels.md) design, whose
later phases (Feishu and group chats, streaming, Remote Control push, more
platforms) stay demand-driven. [Space Assistants](design/space-assistants.md)
are accepted: a Space publishes a service front door on its own bot that
dispatches a roster of its Agents and Workflows as a Space-owned service
account, releasing only contracted result fields to requesters outside the
Space. The maintainer chose to build its validation slice without a named
adopting team, and that slice is built; see [current state](current-state.md). Local
CLI/TUI and Desktop improvements remain welcome when they address concrete
problems; the Beta focus does not make Portal the only product.

The [Agent browser capability](design/agent-browser-capability.md) is accepted
and in progress as a local capability: a Go-owned Chromium over CDP that lets an
Agent verify a change against a real rendered page. It ships headless on the CLI
and as a visible window on Desktop, with a read-only live view of the page in a
Desktop workspace tab; workers stay off pending the egress-sandbox story.
Interactive takeover and a managed browser download remain. Its evidence gate is
portable cross-platform delivery and the trust boundaries in that record, not
demand — peers already ship the workflow.

[Remote Control](design/remote-control.md) ships its first four phases: a local
CLI/TUI session opted in with `--remote-control` can be watched turn by turn,
prompted, approved, and stopped from Portal on another device while execution
stays local. Push notifications with per-device trust and Desktop and print-mode
opt-in remain.

Conditional security hardening also belongs here rather than in the Beta gate:
Pod-wide destination policy, a dedicated egress proxy, and an outer runtime such
as gVisor should be selected only when deployment evidence or a stronger threat
model requires them. Reopen that work for untrusted multi-tenant operation,
untrusted repositories, or workers holding high-value credentials; do not make
a particular CNI or proxy an unconditional BuildMax dependency without that
evidence.

Corporate SSO now has both an accepted direction and its first two implemented
phases in the [enterprise identity and access](design/enterprise-identity-and-access.md)
record: durable revocable sessions, the Portal's HttpOnly refresh cookie,
OIDC authorization-code login, external-identity linking, bounded JIT
provisioning, and the independent native-login posture. A manual sign-in
against an Okta developer tenant has succeeded, and kind exercises the flow
against a mock provider on every run. Phase 3 remains an R5 qualification slice
and waits on a pinned, reproducible real-Okta tenant plus the
per-deployment offboarding, rotation, outage, and break-glass inputs named by
that record. Native CLI/Desktop sign-in was decided on 2026-10-11. A client
starts a short-lived sign-in request that the person confirms in Portal,
shaped after RFC 8628 device authorization, with no loopback redirect. Its
server half, the Portal confirmation page, the CLI and Desktop clients, and
self-service sessions are built.

The local Issue work bridge is decided and shipped at its narrow scope: the
CLI's `buildmax issue` commands and, while signed in, a Desktop Issues view that
receives owned work, starts a local chat from it, and returns a comment and a
status change. A durable Issue↔Session link, workspace mapping, local-result
projection, decomposition, and governance were decided against until use shows
a need; see [surface positioning](design/surface-positioning.md#55-local-issue-work).

After the Beta gate, evaluate and deliver the previously unplanned plugin and
credential follow-ons in this order. Each step still needs its stated evidence;
an ordered place here is not permission to skip a proposal's acceptance decision.

1. Add [Space Secret](design/space-secrets.md) credential-file delivery before
   widening plugins that commonly need credential files.
2. Add [executable Space plugin content](design/plugin-space-distribution.md)
   only after R0 has a supported, confined hook/MCP process and network boundary
   — the unattended-worker profile disables stdio MCP today rather than confining
   it — while preserving release eligibility, exact pins, and run-scoped
   materialization.
3. Task-scoped autonomous plugin acquisition has shipped for the plugins a
   Space can load today, those without hooks or MCP servers: search and
   inspection, catalog additions, uploaded packages, and the immediate handoff.
   It creates a later TaskRun and never hot-loads a running process.
   Executable plugins join it when item 2 lands.
4. Consider short-lived credential exchange, external Secret providers, and
   workload identity in that order, and only for a concrete provider and
   operator journey.

The provider-neutral structured-output runtime contract, provider mappings,
TaskRun persistence, Workflow `output_schema`, graph execution, and JSON-pointer
bindings are implemented. Typed conditional routes, planners, evaluators, and
the Portal schema editor remain open; channel names or partial adapters do not
count as delivered integrations.

Design: [Workflow runtime](design/workflow-runtime.md) and
[orchestration and continuity decisions](design/orchestration-and-continuity-decisions.md).
The ordered follow-ons above are specified by the linked records rather than
being duplicated here.

### R6. Validate And Rebuild The Portal And Desktop Experience

**Status:** done

**Closed 2026-12-12.** Opened on 2026-10-05: the
v0.2.0-alpha.22 qualification proved the journeys work, but only their
implementers drove them: the non-author operator journey was waived, the Desktop
UI suite and packaged launch were accepted as partial, and no Portal or Desktop
screen had been reviewed against a new person's expectations. The frontends
also lacked the foundation a rework needs — about sixty references to undefined
design tokens, hard-coded colors that ignore dark mode, no visual-regression or
contrast guardrail, a Desktop that reuses almost none of `@buildmax/gui`, and an
English-only interface.

**Foundation and rework shipped.** Every Portal page composes its
fields, menus, toasts, loading, status, and page anatomy from `@buildmax/gui`,
and Desktop takes its dialogs, drawer, buttons, and icons from it, with one icon
set across Portal, Desktop, and gui. Every referenced token is defined for both
themes, and Stylelint rejects raw colors and undefined custom properties in all
three packages. Every pull request that changes a frontend compares Portal and
Desktop screenshots with Linux-rendered baselines and runs axe with contrast,
and `eslint-plugin-jsx-a11y` lints all three packages. Both surfaces ship
complete English and Simplified Chinese interfaces, chosen in the user menu.
The audit of the core journeys found no Blocker and eight Major findings across
the two surfaces. On 2026-10-07 the maintainer chose to refine the current
visual language rather than replace it, and decided that whatever page a
signed-in person lands on shows the work that needs them. The Portal rework
shipped its landing on Issues with what is waiting on the person, real sidebar
navigation, run and work naming, Administration in human labels, and full-page
Workflow authoring by 2026-10-21. Portal's schedule form and Files and
Artifacts findability, and Desktop's narrow windows, first launch, diff and
terminal tabs, schedule form, and a Home across Spaces that shows what waits on
the person followed by 2026-12-03. The CLI/TUI is out of scope.

**Re-audits.** Every finding of the 2026-12-03 re-audit, which ran after the
last rework tasks shipped, is fixed. It resolved seven of the eight baseline
Majors. The eighth, Desktop's Start chat
opening no chat the first time after the app starts (D3), was fixed on
2026-12-05. The one new Major, a member of several Spaces landing in Portal
where nothing waits while their work waits in another Space (N1), was decided
on 2026-12-10: Portal now lands on the work waiting on the person across every
Space they belong to, read once from the account-scoped `GET /api/needs-me`
that Desktop's Home shares. Portal's Minor and Cosmetic findings (N2–N9) were
fixed on 2026-12-11, and Desktop's (D7 and N1–N3) on 2026-12-12. A
confirmation re-audit of v0.2.0-alpha.27 on 2026-12-12 found no Blocker and one
new Major, Desktop's chat Delete removing a transcript without asking; it and
every Minor and Cosmetic finding were fixed the same day, when Desktop's last
hand-rolled menus and panels also moved to gui. The maintainer accepted closing
on those fixes without a third full re-audit.

**Done when:** every Blocker and Major audit finding is resolved or accepted
with a reason and a re-audit finds none new, the token, contrast, and
visual-regression guardrails run in CI, Desktop renders no hand-rolled overlay
or icon set, and both surfaces ship complete English and Simplified Chinese
catalogs.

Design: [UI experience program](design/ui-experience-program.md); tasks are in
the [backlog](backlog/README.md).

## Beta Gate

The first Beta targets **one trusted organization on a private network**. Its
qualification environment uses at least two Spaces and two roles so the Space
authorization boundary is exercised, without claiming public, untrusted
multi-tenant readiness. Qualification uses the same immutable Server, worker,
and Portal artifacts proposed for release and the exact enabled/disabled
feature profile recorded with them.

| Required proof | Acceptance outcome |
|---|---|
| Candidate contract | Pin image digests, rendered configuration, enabled/disabled feature profile, topology, dependency/model versions, retention/capacity envelope, RPO/RTO, operator, and date. |
| Identity and Space boundary | Exercise native sign-in and Session lifecycle, two users and two Spaces, role and cross-Space refusal, account disablement, owner recovery, quota refusal, and audit. |
| Core product journeys | Qualify Conversations, direct Tasks with Continue/Retry/cancel/AskUser, Issue execution, graph Workflows with human requests and retry/timeout policy, Schedules, Artifacts/checkpoints, Space Secrets, the supported non-executable Plugin profile, inbound webhooks, and Administration diagnostics. |
| Execution boundary and topology | Prove the supported sandbox, run-token and worker-API isolation, resource limits, Secret redaction, hook/MCP/Plugin treatment, two-Server + Redis behavior, graceful drain, and Server rolling recovery. Record residual Pod-wide egress and storage-credential limits explicitly. |
| Persistence and failure behavior | Attach passing critical MySQL tests; exercise concurrency, cancellation, worker loss, MySQL/Redis/storage/provider outages, Workflow recovery, and Schedule claims. Work reaches documented terminal states and retains available results and diagnostic evidence. |
| Recovery and maintenance | Restore the database and bucket together across the full resource model; exercise a schema upgrade, previous-binary refusal, paired-restore rollback, credential/TLS rotation, retention, and a bounded operating window. Record RPO, RTO, data checks, capacity, and accepted loss. |
| Product and release quality | A non-author operator completes and diagnoses the journeys; the selected real model has a recorded product-evaluation report; current CI, MySQL, Windows, local/Desktop regressions, direct and managed Compose/kind smoke, Portal browser E2E, archive verification, image scans, SBOMs, and provenance pass. |

Engineering closes the supported worker contract first, then the remaining
state-correctness and long-running recovery gaps. External candidate
qualification follows and ends with a signed readiness record. Broader model
evaluation and public benchmarks do not block that decision.

The [Beta readiness record](deploy/beta-readiness.md) holds the detailed
procedure, feature-profile split, and evidence. Passing unit tests or local
smoke does not replace candidate journeys, failure, restore, upgrade, rotation,
and operating-window exercises. Remote Control, Telegram, OIDC, Browser, app
connectors, and remote MCP remain Experimental profiles rather than hidden Beta
blockers. Desktop polish, qualified SSO, executable Space Plugin content,
additional providers, and general durable Session sync are outside the first
Beta gate.

## How To Help

Start with [CONTRIBUTING.md](../CONTRIBUTING.md) and the
[testing guide](contribute/testing.md). You do not need to tackle an entire
priority to make a useful contribution.

| If you want to… | A useful contribution |
|---|---|
| Make a first contribution | Follow a local setup or operator journey and improve unclear documentation; browse [good first issues](https://github.com/icloudbb/buildmax/issues?q=is%3Aissue+is%3Aopen+label%3A%22good+first+issue%22). |
| Improve reliability | Reproduce a failure and add a focused regression test, especially for the R1–R2 state and recovery paths. |
| Help qualify private deployment | Run a documented deployment journey and report versions, topology, expected/actual behavior, and redacted evidence. |
| Shape a feature | Describe the user problem, a concrete example, and why existing behavior is insufficient in [Discussions](https://github.com/icloudbb/buildmax/discussions). |

Search [existing issues](https://github.com/icloudbb/buildmax/issues) before
opening a bug or implementation proposal. For substantial work, link the
relevant R priority and design record and discuss scope before implementing it.
An entry here does not imply an assigned owner or an open implementation issue.

Maintainers should update this page when a priority, completion criterion, or
release gate changes, and keep the Chinese mirror in sync. Routine implementation
details belong in the linked evidence and issue, rather than growing this page
into another implementation inventory.
