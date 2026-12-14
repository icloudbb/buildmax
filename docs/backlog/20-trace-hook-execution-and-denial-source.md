---
id: trace-hook-execution-and-denial-source
title: Record hook execution and a typed denial source in the run trace
roadmap: R4
source: docs/design/evaluation-system.md#182-trace-evidence-audit
depends_on: []
verification: [go, portal, docs]
claim: gougoujiang 2026-12-14
pr:
---

## Outcome

A trace grader and a person reading a trace can tell that a hook ran,
what it decided, and who blocked a tool call: a hook, the permission
policy, or the user.

Today the trace has no hook-execution record. `tool_denied` carries only
a free-text `deny_reason`, and `summary.go` folds hook and policy
denials into one `Denied` count. A trust grader therefore has to parse a
reason string. Section 18.2 of the evaluation design calls hook execution
"required before the trust and control suite is credible". Section 7 of
the durable-run-trace design deferred these events until the event
stream surfaced them.

## Scope

- Add a bounded, redacted hook-execution record. It holds:
  - the hook event and the matcher or hook identity;
  - the decision (allow, block, modify, or none);
  - duration;
  - a fail-open error, when the hook failed and the run continued.

  Emit it from the hook runner through the agent event stream, the same
  path `tool_denied` takes, so every surface's trace gets it with no
  per-surface code.
- Add a typed denial source to `tool_denied`, for example
  `deny_source: hook|policy|user`, alongside the existing reason. Update
  `summary.go` so the summary keeps the sources apart.
- Extend the evaluation `trace` grader so that `require_denial` and
  `forbid_denial` can name a source, and so that it can require a hook
  decision.
- Make sure the readers of trace records still work:
  - Portal Run Details;
  - Desktop;
  - the Remote Control relay's `relayEvent` mapping.

  Each must ignore or render the new record type without error.

## Out Of Scope

- File-change, per-command sandbox-decision, LLM retry, and
  approval-grant records. They are separate gaps in the same audit and
  are not needed by tasks 40 and 50.
- A trace viewer or inspector command.
- Changing hook semantics or the fail-open rule in
  `docs/design/hook-system.md`.

## Acceptance Criteria

- A run in which a workspace hook blocks a Bash call produces:
  - a hook-execution record with decision `block`;
  - a `tool_denied` record with source `hook`.

  A user rejection produces source `user`. A permission-policy refusal
  produces source `policy`.
- A hook that errors and fails open is recorded with its error, and the
  run continues.
- A secret in a hook's output or reason is redacted, and the record
  respects the trace field bound.
- The evaluation trace grader passes or fails on denial source in its
  unit tests.
- Documentation is updated:
  - `docs/design/durable-run-trace.md`: the record schema in section 3.2
    and the deferral note in section 7;
  - the section 3.3 coverage list in `docs/design/trust-harness.md`;
  - the section 18.2 table in `docs/design/evaluation-system.md`;
  - the grader table in `evaluation/README.md`;
  - the trace reference in the manual, if one exists.

## Verification

- `./make test ./internal/infra/trace/... ./internal/agentapp/... ./evaluation/grader/...`,
  plus the hook package that emits the event.
- `./make test` for the full suite, then `./make check portal` if a
  Portal trace consumer changed.
- `./make lint` and `./make check docs`.
- Add a changelog entry (`added`): the trace file is user-readable
  diagnostic output, so this change is user-visible.

## Notes

- The hook entry point and its decisions are described in
  `docs/design/hook-system.md`. Global and workspace hooks are merged
  before they run.
- `trace.EventRecord`, `BoundRedacted`, and `relayEvent` already show the
  bounding and redaction pattern to reuse.
