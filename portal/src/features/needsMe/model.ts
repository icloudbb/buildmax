import type { ApiAttentionReason, ApiNeedsMeGroup, ApiNeedsMeResponse, ApiNeedsMeSpace } from "../../lib/api/types"
import { apiIssueToIssue, apiTaskToTask, apiWorkflowRequestToWorkflowRequest } from "../../lib/api/mappers"
import type { Issue, Task, WorkflowRequest } from "../../lib/types"

/** One item and the Space it waits in. */
export interface InSpace<T> {
  spaceId: string
  spaceName: string
  item: T
}

/** Up to ten items, and how many matched: more exist when total exceeds them. */
export interface NeedsMeGroup<T> {
  items: InSpace<T>[]
  total: number
}

export interface AttentionIssue {
  issue: Issue
  reason: ApiAttentionReason
}

/** The four groups across the person's Spaces, in the order the page shows them. */
export interface NeedsMe {
  issues: NeedsMeGroup<AttentionIssue>
  awaiting: NeedsMeGroup<Task>
  requests: NeedsMeGroup<WorkflowRequest>
  failed: NeedsMeGroup<Task>
}

function group<A extends ApiNeedsMeSpace, T>(api: ApiNeedsMeGroup<A> | undefined, map: (item: A) => T): NeedsMeGroup<T> {
  return {
    items: (api?.items ?? []).map((item) => ({ spaceId: item.space_id, spaceName: item.space_name, item: map(item) })),
    total: api?.total ?? 0,
  }
}

export function toNeedsMe(api: ApiNeedsMeResponse): NeedsMe {
  return {
    issues: group(api.attention_issues, (item) => ({ issue: apiIssueToIssue(item.issue), reason: item.reason })),
    awaiting: group(api.awaiting_answer_tasks, (item) => apiTaskToTask(item.task)),
    requests: group(api.workflow_requests, (item) => apiWorkflowRequestToWorkflowRequest(item.request)),
    failed: group(api.failed_tasks, (item) => apiTaskToTask(item.task)),
  }
}

/** How many things wait, across every group. */
export function waitingCount(needs: NeedsMe): number {
  return needs.issues.total + needs.awaiting.total + needs.requests.total + needs.failed.total
}

const SUMMARY_LIMIT = 140

/**
 * What a request asks, in one line: a human_input step's prompt, or the first
 * question a step's Agent asked. Empty when it carries neither.
 */
export function requestSummary(request: Pick<WorkflowRequest, "prompt" | "questions">): string {
  const text = (request.prompt.trim() || request.questions[0]?.question || "").trim()
  const line = text.split("\n").find((part) => part.trim() !== "")?.trim() ?? ""
  return line.length > SUMMARY_LIMIT ? `${line.slice(0, SUMMARY_LIMIT - 1)}…` : line
}
