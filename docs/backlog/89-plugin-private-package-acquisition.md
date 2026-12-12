---
id: plugin-private-package-acquisition
title: Let a run add a private or Agent-produced plugin package to its Task
roadmap: R5
source: docs/design/plugin-space-distribution.md#16-task-scoped-autonomous-acquisition
depends_on: []
verification: ["./make test", "./make test mysql", "./make e2e cli"]
claim:
pr:
---

## Outcome

`buildmax plugin add` adds only catalog releases inside the Space's activation
ceiling. An Agent that needs a capability no published release provides — a
package from a private source, or one it built — has no way to give its Task
that capability. §16 already decides the rule; this task builds it.

## Scope

- Accept a package from inside a worker run for the run's own Task: normalize,
  inspect, and digest-verify it with the publication path's archive checks, and
  store it once in the Plugin Package Store, keyed by digest, before any
  environment entry may reference it.
- Stage it on the run as a Task-scoped autonomous entry, like a catalog
  addition, under the same Space acquisition policy and the same
  executable-content gate. Decide with the maintainer whether such a package
  needs a further Space setting beyond `plugin_acquisition`.
- Let a later run of the Task materialize it from the store by digest; the
  worker download route currently serves only catalog releases a run is pinned
  to.

## Out Of Scope

- Promoting the package into the deployment catalog, which stays a System
  Administrator publication.
- The immediate capability handoff (task 86).

## Acceptance Criteria

- A package is stored once per digest and referenced by digest; extraction
  debris, downloads, and caches are never captured.
- A package that fails the archive checks or the executable-content gate is
  refused with an LLM-meaningful message and stages nothing.
- A later Continue loads the package at the stored digest, and only for that
  Task.

## Verification

- `go-unit`: store-once behavior, refusal paths, staging under the policy.
- `mysql`: persistence of the stored package reference and its environment
  entry.

## Notes

Split from the merged Task-scoped staging work, which deliberately shipped
catalog releases only. The staging, commit, and Continue loading it reuses are
`AddToTask`, `TaskAdditionPins`, and `commitPluginEnvironmentTx`.
