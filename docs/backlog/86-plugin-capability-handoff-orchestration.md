---
id: plugin-capability-handoff-orchestration
title: Add the immediate capability handoff orchestration
roadmap: R5
source: docs/design/plugin-space-distribution.md#161-the-immediate-capability-handoff-transition
depends_on: []
verification: ["./make test", "./make test mysql", "./make e2e cli"]
claim:
---

## Outcome

When an Agent needs a just-installed capability within the same objective, the
run continues in a successor TaskRun that loads it, presented as one continuous
execution. This is the transition specified in plugin-space-distribution.md
§16.1; it reuses the shipped Task workspace checkpoint machinery.

## Scope

- Let `buildmax plugin add` request an immediate handoff, so an Agent that only
  prepares future capability does not force an extra run. Staging, the Space
  acquisition policy, and committing the staged additions as the Task's
  environment head with the successful result checkpoint already ship
  (`internal/service/plugin/acquisition.go`, `commitPluginEnvironmentTx` in
  `internal/infra/db/plugin_environment.go`).
- When a run that requested a handoff reaches its TaskRun boundary: quiesce the
  worker through the graceful-shutdown path and commit its successful result
  checkpoint through the existing task-workspace-checkpoints.md §5.5 protocol,
  which commits the environment with it.
- The Server (not the worker) spawns exactly one successor TaskRun whose base is
  the new workspace head, the committed session, and the new environment head; it
  materializes the expanded plugin set as its fail-closed preparation gate.

## Out Of Scope

- Deployment/kind end-to-end evidence (task 88).
- Hot-loading the current process; capability never changes mid-run.

## Acceptance Criteria

- No successor and no head advance on checkpoint or environment commit failure;
  the completed work stands, the run's pending additions are not committed, and
  the user may Continue from the last durable head (fail-open, never silent).
- A successor whose materialization fails fails closed; it never falls back to the
  prior capability set.
- Retry of the pre-handoff run reconstructs its base environment without the
  addition.
- Exactly one successor is created per committed immediate-handoff report;
  duplicate or late reports cannot create a second.

## Verification

- `go-unit`: fail-open on commit failure; fail-closed on successor
  materialization failure; single-successor idempotency.
- `mysql`: the paired head advance and successor creation against real MySQL.

## Notes

The checkpoint machinery this reuses (seed/restore/result/partial, atomic head
advance, fail-closed restore) already ships on main, and so does the paired
environment-head advance. This task adds the handoff request and the successor
spawn. The exact
transition is designed in plugin-space-distribution.md §16.1 and referenced from
task-workspace-checkpoints.md §5.4.
