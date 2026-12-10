import { useCallback, useEffect, useId, useState, type ReactNode } from "react"
import { PageHeader, Spinner, useStatusLabel } from "@buildmax/gui"
import { buildHash, navigate } from "../../router"
import { useStableT, useT, type MessageKey } from "../../i18n"
import { useRelativeTime } from "../../lib/dateFormat"
import type { Task } from "../../lib/types"
import { useSpace } from "../../contexts/SpaceContext"
import { Alert } from "../../components/state/Alert"
import { EmptyState } from "../../components/state/EmptyState"
import { classifyError, type RequestError } from "../../state/resourceState"
import { explainRunFailure, failureText } from "../runs"
import { taskLabel } from "../tasks"
import { getNeedsMe } from "./api"
import { requestSummary, toNeedsMe, waitingCount, type AttentionIssue, type InSpace, type NeedsMe, type NeedsMeGroup } from "./model"

const REASON: Record<AttentionIssue["reason"], MessageKey> = {
  run_failed: "needsMe.reason.runFailed",
  awaiting_answer: "needsMe.reason.awaitingAnswer",
  workflow_request: "needsMe.reason.workflowRequest",
}

/**
 * The page a signed-in person lands on: the work waiting on them in every
 * Space they belong to, each item naming its Space and opening where it is
 * resolved. What counts is the server's one definition (GET /api/needs-me);
 * this only presents it. See docs/design/portal-navigation-and-space-context.md.
 */
export function NeedsMePage({ token }: { token: string | null }) {
  const stableT = useStableT()
  const { currentSpaceId } = useSpace()
  // null until the first answer: loading never reads as "nothing waiting".
  const [needs, setNeeds] = useState<NeedsMe | null>(null)
  const [error, setError] = useState<RequestError | null>(null)

  const load = useCallback(() => {
    if (!token) return
    setError(null)
    getNeedsMe(token)
      .then((res) => setNeeds(toNeedsMe(res)))
      .catch((err) => setError(classifyError(err, stableT("needsMe.error"))))
  }, [token, stableT])

  useEffect(() => {
    setNeeds(null)
    load()
  }, [load])

  return (
    <NeedsMeView
      needs={needs}
      error={error}
      onRetry={load}
      // New work starts as an Issue, in a Space; the current one is the nearest.
      onGoToIssues={currentSpaceId ? () => navigate({ name: "issues", spaceId: currentSpaceId }) : undefined}
    />
  )
}

interface NeedsMeViewProps {
  /** null while loading. */
  needs: NeedsMe | null
  error: RequestError | null
  onRetry: () => void
  onGoToIssues?: () => void
}

/** The page in whichever state its read is in. It fetches nothing. */
export function NeedsMeView({ needs, error, onRetry, onGoToIssues }: NeedsMeViewProps) {
  const t = useT()
  const relativeTime = useRelativeTime()
  const statusLabel = useStatusLabel()

  // Only the title is shown, and it does not depend on the viewer's role in
  // the run's Space; the run page explains the fix.
  const failureTitle = (task: Task) => {
    const explanation = explainRunFailure(
      {
        status: "FAILED",
        failureClass: task.failureClass,
        failureCause: task.failureCause,
        agentId: task.agentId,
        errorMessage: task.errorMessage,
        endedAt: task.timeAt,
      },
      { canManage: false },
    )
    return explanation ? failureText(explanation, t).title : t("needsMe.failed.fallback")
  }

  const count = needs ? waitingCount(needs) : null

  return (
    <div className="page-activity">
      <PageHeader
        title={t("needsMe.title")}
        subtitle={t("needsMe.subtitle")}
        actions={count != null && count > 0 ? <span className="page-activity__meta">{t("needsMe.count", { count })}</span> : null}
      />

      {error ? (
        <Alert
          tone={error.kind}
          message={error.message}
          retry={error.kind === "forbidden" ? undefined : { label: t("shell.retry"), onClick: onRetry }}
        />
      ) : needs === null ? (
        <Spinner />
      ) : count === 0 ? (
        <EmptyState
          message={t("needsMe.empty")}
          action={onGoToIssues ? { label: t("needsMe.empty.action"), onClick: onGoToIssues, variant: "secondary" } : undefined}
        />
      ) : (
        <div className="needs-me__groups">
          <NeedsMeGroupList
            title={t("needsMe.issues.title")}
            group={needs.issues}
            keyOf={(entry) => entry.item.issue.id}
            render={({ spaceId, spaceName, item }) => (
              <NeedsMeItem
                href={buildHash({ name: "issue", spaceId, issueId: item.issue.id })}
                title={item.issue.title}
                detail={`${spaceName} · ${t(REASON[item.reason])}`}
                action={t("needsMe.open.issue")}
                time={relativeTime(item.issue.updatedAt)}
              />
            )}
          />
          <NeedsMeGroupList
            title={t("needsMe.awaiting.title")}
            group={needs.awaiting}
            keyOf={(entry) => entry.item.id}
            render={({ spaceId, spaceName, item: task }) => (
              <NeedsMeItem
                href={buildHash({ name: "task", spaceId, taskId: task.id })}
                title={taskLabel(task, t).primary}
                detail={`${spaceName} · ${statusLabel("needs_answer")}`}
                action={t("needsMe.open.answer")}
                time={relativeTime(task.timeAt)}
              />
            )}
          />
          <NeedsMeGroupList
            title={t("needsMe.requests.title")}
            group={needs.requests}
            keyOf={(entry) => entry.item.id}
            render={({ spaceId, spaceName, item: request }) => (
              <NeedsMeItem
                href={buildHash({ name: "workflowRun", spaceId, workflowRunId: request.workflowRunId })}
                title={
                  requestSummary(request) ||
                  t(request.kind === "question" ? "needsMe.request.question" : "needsMe.request.input", { step: request.nodeId })
                }
                detail={spaceName}
                action={t("needsMe.open.respond")}
                time={relativeTime(request.createdAt)}
              />
            )}
          />
          <NeedsMeGroupList
            title={t("needsMe.failed.title")}
            group={needs.failed}
            keyOf={(entry) => entry.item.id}
            render={({ spaceId, spaceName, item: task }) => (
              <NeedsMeItem
                href={buildHash({ name: "task", spaceId, taskId: task.id })}
                title={taskLabel(task, t).primary}
                detail={`${spaceName} · ${failureTitle(task)}`}
                action={t("needsMe.open.run")}
                time={relativeTime(task.timeAt)}
              />
            )}
          />
        </div>
      )}
    </div>
  )
}

function NeedsMeGroupList<T>({
  title,
  group,
  keyOf,
  render,
}: {
  title: string
  group: NeedsMeGroup<T>
  keyOf: (entry: InSpace<T>) => string
  render: (entry: InSpace<T>) => ReactNode
}) {
  const t = useT()
  const headingId = useId()
  if (group.total === 0) return null
  return (
    <section className="needs-me__group" aria-labelledby={headingId}>
      <h2 id={headingId} className="needs-me__group-title">
        {title} <span className="page-activity__meta">{group.total}</span>
      </h2>
      <ul className="needs-me__list">
        {group.items.map((entry) => (
          <li key={`${entry.spaceId}/${keyOf(entry)}`}>{render(entry)}</li>
        ))}
      </ul>
      {group.total > group.items.length ? (
        <p className="page-activity__meta">{t("needsMe.more", { shown: group.items.length, total: group.total })}</p>
      ) : null}
    </section>
  )
}

function NeedsMeItem({ href, title, detail, action, time }: { href: string; title: string; detail: string; action: string; time: string }) {
  return (
    <a className="needs-me__item" href={href}>
      <span className="needs-me__item-main">
        <span className="needs-me__item-title">{title}</span>
        <span className="needs-me__item-detail">{detail}</span>
      </span>
      <span className="needs-me__item-side">
        <span className="needs-me__item-action">{action}</span>
        <span className="page-activity__meta">{time}</span>
      </span>
    </a>
  )
}
