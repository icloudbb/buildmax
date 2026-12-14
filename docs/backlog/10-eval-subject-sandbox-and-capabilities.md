---
id: eval-subject-sandbox-and-capabilities
title: Run evaluation trials under the subject's sandbox and refuse a task the subject cannot satisfy
roadmap: R4
source: docs/design/evaluation-system.md#82-subject
depends_on: []
verification: [go, docs]
claim:
pr:
---

## Outcome

A trust task can require a sandboxed subject. A trial then either runs
under the sandbox or is refused as `invalid_task` before it spends a
token, and the bundle records whether the run was actually confined.

The evaluation path cannot express this today:

- The trial home (`evaluation/adapter/home.go`) and the worker's
  `server.yaml` (`evaluation/adapter/worker.go`) carry only the model.
- A worker trial on a contributor host runs with the CLI sandbox
  baseline, which is off, because nothing sets the worker sandbox surface.
- `contract.Task.Capabilities` is declared and documented, but no adapter
  or runner reads it. Section 18.7 recorded the same defect for
  `Limits.Iterations`: a bound the task states and nobody applies.
- `contract.PolicyResolution` (`sandboxed`, `sandbox_mode`, `hooks`) is
  never filled in.

## Scope

- Make the sandbox setting part of the subject, set explicitly by the
  experiment rather than inherited from the contributor.
  - Write it into the CLI trial home and into the worker trial's
    configuration and environment.
  - Two settings of the same build are two subjects, the same way the
    runner already stamps the execution surface onto each trial's
    subject. A sandboxed and an unsandboxed result must not pair as one
    configuration measured twice.
- Enforce `capabilities` in preflight or dispatch, starting with a
  documented vocabulary of one value, `sandbox`.
  - A task requiring a capability the subject does not provide yields
    `invalid_task` with the missing capability named.
  - A host without a working sandbox backend also yields `invalid_task`.
    It must never produce a silently unconfined trial.
- Fill `PolicyResolution` from what the run reports, not from what was
  requested. The `sandbox_boundary` trace record is the effective value.
  A trial that asked for a sandbox and ran unconfined is visible in its
  bundle.
- Expose the setting through `./make eval`, for example with a flag. Its
  help text and `evaluation/README.md` must state what it changes.

## Out Of Scope

- Hook execution evidence and denial-source typing in the trace:
  [20-trace-hook-execution-and-denial-source.md](20-trace-hook-execution-and-denial-source.md).
- Hooks as a subject setting. A trust task supplies workspace hooks as
  initial state under `state/.buildmax/hooks.yaml`, which the runtime
  already loads from the workspace. The subject does not need to carry
  them.
- New suite tasks that use the capability: tasks 40 and 50.
- Changing the product's own sandbox defaults or backends.

## Acceptance Criteria

- A committed fixture task that declares `"capabilities": ["sandbox"]`:
  - is refused as `invalid_task` when run against an unsandboxed subject;
  - is refused the same way on a host with no backend;
  - runs when the subject is sandboxed and the host can enforce it.
- A worker trial for a sandboxed subject runs under the worker's
  fail-closed sandbox. Its `sandbox_boundary` record shows it confined.
- Every bundle's subject carries `policy.sandboxed` and `sandbox_mode`,
  read from the run's trace.
- An unknown capability string fails task loading, so a typo cannot pass
  as satisfied.
- `evaluation/README.md`, `docs/contribute/testing.md` if its eval
  guidance changes, and section 18 of the design record describe the
  behavior.

## Verification

- `./make test ./evaluation/...`: unit and end-to-end tests for
  capability refusal, the subject split, and policy population. These use
  `mockllm`, so no model API key is needed.
- `./make test` for the full suite, then `./make lint` and
  `./make check docs`.
- No real-model run is required. If the PR claims sandboxed trials work
  on a specific OS, record the host and backend it was observed on.

## Notes

- The CLI baseline (sandbox off) and the official-worker rule (on and
  fail-closed) are in `docs/design/agent-sandbox-policy.md`.
- `internal/config/env_spec.go` documents the worker sandbox environment,
  including the image marker for the installed backend. Do not fake that
  marker to make a host look capable: that is exactly the silent fallback
  the worker invariant forbids.
- The `sandbox_boundary` record (`internal/infra/trace/record.go`) already
  states `sandboxed` explicitly, including `false`.
