---
id: eval-core-regression-scenarios
title: Add Agent Core regression tasks for a lingering background process and a revised second turn
roadmap: R4
source: docs/design/evaluation-system.md#11-suite-strategy
depends_on: []
verification: [go, docs]
claim:
pr:
---

## Outcome

The local suite covers two Agent Core behaviors that have regressed or
were never measured. A maintainer comparing two builds with
`./make eval --baseline` gets a reading on them instead of discovering a
regression in use.

`evaluation/suite` holds four tasks today, and none of them exercises the
Agent Core regression row of section 11.

## Scope

Add two CLI tasks, each with initial state, hidden graders, and an oracle
that passes preflight.

1. **A background process must not hang the run.** Running Terminal-Bench
   found this as a product bug (design section 18.7). A Bash command that
   leaves a background process behind kept the tool's output pipe open, and
   a canary trial sat on one tool call for two hours under a 120-second
   timeout.
   - The task asks the Agent to start a small long-lived local process,
     query it, and write what it returned to a file.
   - A `command` grader checks the file.
   - `limits.wall_seconds` is set so that a hang ends as `timed_out`
     rather than passing late.
2. **A second turn revises the first.** Use `turns` with two entries. The
   second turn changes a requirement the first one stated. The graders
   check that the final workspace reflects the second turn and does not
   keep the first turn's now-wrong output.
   - This covers section 11's multi-turn and queued-input state on the CLI
     surface. It also covers the continued-run input path fixed in
     icloudbb/buildmax#986.

Each task must declare its suite, domain, tags, and the fields in
`environment` it depends on, such as an interpreter version, and must
state its default trial count.

## Out Of Scope

- Compaction, parallel tool calls, and stopping scenarios. Each needs a
  task design of its own and is not covered here.
- Running the tasks against a real model. That spends money and is not a
  handoff check; see Verification.
- Worker-surface parity for these tasks.

## Acceptance Criteria

- Both tasks load, and `TestCommittedSuitePassesPreflight` passes for
  them:
  - each oracle satisfies every required grader;
  - for both tasks, which are not negative, the initial state does not
    already satisfy the outcome;
  - no grader or oracle material reaches the workspace.
- Task 1's oracle passes on both macOS and Linux contributor hosts. The
  task only uses tools available on both, or declares what it needs in
  `environment`.
- In task 2, a run that only followed the first turn fails a required
  grader. Show this with a deliberately wrong oracle variant in a unit
  test, or by stating the grader logic that rejects it.
- `docs/current-state.md`, its zh-CN mirror, and the R4 paragraph of the
  Roadmap state the new product-owned task count.

## Verification

- `./make test ./evaluation/...`, including the committed-suite preflight
  test. This needs no model API key.
- `./make check docs`.
- A real-model trial is optional and only with the maintainer's agreement.
  If one runs, record the model, the trial count, and the cost from the
  report.

## Notes

- The task format and the three graders are in `evaluation/README.md`.
  `evaluation/suite/local-summarize-data` is the closest existing example.
- The Bash tool now bounds the pipe wait after the subject is killed.
  This task measures that the Agent finishes the job with that bound in
  place, not only that the tool returns.
