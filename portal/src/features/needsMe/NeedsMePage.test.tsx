import { renderToStaticMarkup } from "react-dom/server"
import { describe, expect, it } from "vitest"
import type { ApiNeedsMeResponse } from "../../lib/api/types"
import { toNeedsMe } from "./model"
import { NeedsMeView } from "./NeedsMePage"

// The landing page in each state its read can be in. The view fetches
// nothing, so what a state shows is exactly what these assert.

const noop = () => {}
const empty = { items: [], total: 0 }

function render(props: Partial<Parameters<typeof NeedsMeView>[0]>): string {
  return renderToStaticMarkup(<NeedsMeView needs={null} error={null} onRetry={noop} {...props} />)
}

function text(html: string): string {
  return html.replace(/<[^>]+>/g, " ").replace(/&#x27;/g, "'").replace(/\s+/g, " ")
}

const issue = {
  id: "i_1",
  user_id: "u",
  space_id: "s_qa",
  title: "Release checklist",
  description: "",
  status: "in_progress",
  created_by: "u",
  created_at: "2026-03-04T09:00:00Z",
  updated_at: "2026-03-04T10:00:00Z",
  version: 1,
}

const request = {
  id: "wq_1",
  workflow_run_id: "wr_1",
  workflow_id: "w_1",
  node_run_id: "wn_1",
  node_id: "approve",
  kind: "input",
  prompt: "Approve the release notes?",
  status: "pending",
  created_at: "2026-03-04T08:00:00Z",
}

const waiting: ApiNeedsMeResponse = {
  attention_issues: { items: [{ space_id: "s_qa", space_name: "QA", issue, reason: "run_failed" }], total: 1 },
  failed_tasks: empty,
  awaiting_answer_tasks: empty,
  workflow_requests: { items: [{ space_id: "s_ops", space_name: "Ops", request }], total: 12 },
}

describe("NeedsMeView", () => {
  it("says it is loading rather than that nothing waits", () => {
    const shown = text(render({}))
    expect(shown).toContain("Waiting on you")
    expect(shown).not.toContain("Nothing in your Spaces is waiting on you")
  })

  it("offers the way to new work when nothing waits", () => {
    const needs = toNeedsMe({ attention_issues: empty, failed_tasks: empty, awaiting_answer_tasks: empty, workflow_requests: empty })
    const shown = text(render({ needs, onGoToIssues: noop }))
    expect(shown).toContain("Nothing in your Spaces is waiting on you")
    expect(shown).toContain("Go to Issues")
  })

  it("reports a failed read with a retry", () => {
    const shown = text(render({ error: { kind: "error", message: "Could not load what is waiting on you." } }))
    expect(shown).toContain("Could not load what is waiting on you.")
    expect(shown).toContain("Retry")
  })

  it("names each item's Space and links into it", () => {
    const html = render({ needs: toNeedsMe(waiting) })
    const shown = text(html)
    expect(shown).toContain("Release checklist")
    expect(shown).toContain("QA · Its latest run failed")
    expect(shown).toContain("Approve the release notes?")
    expect(shown).toContain("Ops")
    expect(html).toContain('href="#/spaces/s_qa/issues/i_1"')
    expect(html).toContain('href="#/spaces/s_ops/workflow-runs/wr_1"')
    // A group says when it shows fewer than matched; empty groups are left out.
    expect(shown).toContain("Showing 1 of 12")
    expect(shown).not.toContain("Failed runs")
  })
})
