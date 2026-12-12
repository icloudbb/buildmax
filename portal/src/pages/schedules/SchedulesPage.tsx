import { useCallback, useEffect, useMemo, useState } from "react"
import { Button, CollectionFrame, PageHeader, StatusLabel, useToast } from "@buildmax/gui"
import type { ApiSchedule } from "../../lib/api/types"
import { navigate } from "../../router"
import { getErrorMessage } from "../../lib/errorMessage"
import { getAgents } from "../../features/agents"
import { getWorkflows } from "../../features/workflows"
import { deleteSchedule, listSchedules, updateSchedule } from "../../features/schedules/api"
import { ScheduleForm, type ScheduleExecutorOption } from "../../features/schedules/ScheduleForm"
import { useScheduleTime } from "../../features/schedules/preview"
import { useSpace, useSpaceCapability } from "../../contexts/SpaceContext"
import { Alert } from "../../components/state/Alert"
import { EmptyState } from "../../components/state/EmptyState"
import { classifyError, deriveResourceState, type RequestError } from "../../state/resourceState"
import { isAllowed } from "../../state/permissionState"
import { useStableT, useT } from "../../i18n"

interface SchedulesPageProps {
  token: string | null
  spaceId: string
}


// This is the space-wide overview: every schedule across every agent, so an
// owner can see what unattended automation is running. A member can create a
// schedule here (picking which agent runs it), edit, pause, resume, or delete
// one, and open its agent. See docs/design/scheduled-agent-execution.md.
export function SchedulesPage({ token, spaceId }: SchedulesPageProps) {
  const { currentUserRole } = useSpace()
  const t = useT()
  const stableT = useStableT()
  const formatScheduleTime = useScheduleTime()
  const toast = useToast()
  // Any member may manage schedules (manage_schedules is member-tier), so the
  // capability is membership itself, not the owner/admin gate agents use.
  const canManageState = useSpaceCapability(
    currentUserRole === "owner" || currentUserRole === "admin" || currentUserRole === "member"
  )
  const canManage = isAllowed(canManageState)
  // Sending results through an Assistant speaks for the Space: owners and admins.
  const canDeliver = isAllowed(useSpaceCapability(currentUserRole === "owner" || currentUserRole === "admin"))
  // Creating needs a token to call the API; the pause/resume actions already do.
  const canCreate = canManage && !!token

  // null means "not yet successfully fetched", distinct from [] (no schedules).
  const [schedulesData, setSchedulesData] = useState<ApiSchedule[] | null>(null)
  const [executors, setExecutors] = useState<ScheduleExecutorOption[]>([])
  const [loading, setLoading] = useState(true)
  const [listError, setListError] = useState<RequestError | null>(null)
  const [busyId, setBusyId] = useState<string | null>(null)
  const [actionError, setActionError] = useState<string | null>(null)
  const [creating, setCreating] = useState(false)
  // The schedule open in the form for editing; one form shows at a time.
  const [editing, setEditing] = useState<ApiSchedule | null>(null)
  // Which bulk action, if any, is running — so both buttons and every row action
  // disable together while it does.
  const [bulkBusy, setBulkBusy] = useState<"enable" | "pause" | null>(null)

  // Names for the schedule list, keyed by "<kind>:<id>" so an agent and a
  // workflow that happen to share an id never collide.
  const executorNames = useMemo(
    () => Object.fromEntries(executors.map((e) => [`${e.kind}:${e.id}`, e.name])),
    [executors]
  )
  // Workflows a schedule cannot start, kept so a schedule pointing at one still
  // names it and says why its runs fail rather than showing a bare id.
  const [unrunnableWorkflows, setUnrunnableWorkflows] = useState<Record<string, { name: string; status: string }>>({})

  const fetchSchedules = useCallback(() => {
    if (!token || !spaceId) {
      setSchedulesData(null)
      setLoading(false)
      setListError(null)
      return Promise.resolve()
    }
    setLoading(true)
    setListError(null)
    // Agents and published workflows are both schedulable; a draft or archived
    // workflow cannot start a run, so it is not offered.
    return Promise.all([listSchedules(spaceId, token), getAgents(spaceId, token), getWorkflows(spaceId, token)])
      .then(([scheduleRes, agentList, workflowRes]) => {
        setSchedulesData(scheduleRes.schedules)
        const agentOptions: ScheduleExecutorOption[] = agentList.map((a) => ({ kind: "agent", id: a.id, name: a.name }))
        const workflowOptions: ScheduleExecutorOption[] = workflowRes.workflows
          .filter((w) => w.status === "published")
          .map((w) => ({ kind: "workflow", id: w.id, name: w.name, definition: w.definition }))
        setExecutors([...agentOptions, ...workflowOptions])
        setUnrunnableWorkflows(
          Object.fromEntries(
            workflowRes.workflows
              .filter((w) => w.status !== "published")
              .map((w) => [w.id, { name: w.name, status: w.status }])
          )
        )
      })
      // schedulesData from a prior fetch is left in place, so a failed refresh
      // reads as Stale rather than wiping the list.
      .catch((err) => setListError(classifyError(err, stableT("schedules.error.load"))))
      .finally(() => setLoading(false))
  }, [token, spaceId, stableT])

  useEffect(() => {
    void fetchSchedules()
  }, [fetchSchedules])

  const schedulesState = useMemo(
    () => deriveResourceState({ loading, data: schedulesData, error: listError, isEmpty: (data) => data.length === 0 }),
    [loading, schedulesData, listError]
  )

  const countLabel = t("schedules.count", { count: schedulesData?.length ?? 0 })

  // A kind a newer server added shows as stored rather than disappearing.
  function kindLabel(kind: string): string {
    if (kind === "agent") return t("schedules.kind.agent")
    if (kind === "workflow") return t("schedules.kind.workflow")
    return kind
  }

  function toggleEnabled(schedule: ApiSchedule) {
    if (!token || !spaceId) return
    setBusyId(schedule.id)
    setActionError(null)
    updateSchedule(spaceId, schedule.id, { enabled: !schedule.enabled }, token)
      .then(() => fetchSchedules())
      .catch((err) => setActionError(getErrorMessage(err, t("schedules.error.update"))))
      .finally(() => setBusyId(null))
  }

  function remove(schedule: ApiSchedule) {
    if (!token || !spaceId) return
    const key = schedule.executor_kind === "workflow" ? "schedules.card.confirmDeleteRuns" : "schedules.card.confirmDeleteTasks"
    if (!window.confirm(t(key, { name: schedule.name || schedule.cron_expr }))) return
    setBusyId(schedule.id)
    setActionError(null)
    deleteSchedule(spaceId, schedule.id, token)
      .then(() => {
        if (editing?.id === schedule.id) setEditing(null)
        return fetchSchedules()
      })
      .catch((err) => setActionError(getErrorMessage(err, t("schedules.error.delete"))))
      .finally(() => setBusyId(null))
  }

  // Only the bulk action that would change something shows: Pause all while any
  // schedule runs, Resume all once every one is paused.
  const enabledCount = schedulesData?.filter((s) => s.enabled).length ?? 0

  // setAllEnabled flips every schedule that is not already in the target state,
  // reusing the same per-schedule endpoint the row toggle uses. The calls run
  // together and settle independently, so one failure neither aborts the rest nor
  // hides that it happened — the count that failed is surfaced, and the list is
  // reloaded to show the true state either way.
  async function setAllEnabled(target: boolean) {
    if (!token || !spaceId || !schedulesData) return
    const affected = schedulesData.filter((s) => s.enabled !== target)
    if (affected.length === 0) return
    setBulkBusy(target ? "enable" : "pause")
    setActionError(null)
    const results = await Promise.allSettled(
      affected.map((s) => updateSchedule(spaceId, s.id, { enabled: target }, token))
    )
    const failed = results.filter((r) => r.status === "rejected").length
    if (failed > 0) {
      const key = target ? "schedules.error.bulkResume" : "schedules.error.bulkPause"
      setActionError(stableT(key, { failed, count: affected.length }))
    }
    await fetchSchedules()
    setBulkBusy(null)
  }

  return (
    <div className="page-activity">
      <PageHeader
        title={t("schedules.title")}
        subtitle={t("schedules.subtitle")}
        actions={
          <>
            {canManage && (schedulesData?.length ?? 0) > 0 ? (
              enabledCount > 0 ? (
                <Button
                  variant="secondary"
                  busy={bulkBusy === "pause"}
                  disabled={bulkBusy !== null || busyId !== null}
                  onClick={() => void setAllEnabled(false)}
                >
                  {t("schedules.pauseAll")}
                </Button>
              ) : (
                <Button
                  variant="secondary"
                  busy={bulkBusy === "enable"}
                  disabled={bulkBusy !== null || busyId !== null}
                  onClick={() => void setAllEnabled(true)}
                >
                  {t("schedules.resumeAll")}
                </Button>
              )
            ) : null}
            {canCreate && !creating ? (
              <Button
                variant="primary"
                onClick={() => {
                  setEditing(null)
                  setCreating(true)
                }}
              >
                {t("schedules.new")}
              </Button>
            ) : null}
          </>
        }
      />

      {canCreate && creating ? (
        <ScheduleForm
          token={token as string}
          spaceId={spaceId}
          executors={executors}
          canDeliver={canDeliver}
          onSaved={async () => {
            setCreating(false)
            await fetchSchedules()
          }}
          onCancel={() => setCreating(false)}
        />
      ) : null}
      {canCreate && editing ? (
        <ScheduleForm
          key={editing.id}
          token={token as string}
          spaceId={spaceId}
          executors={executors}
          existing={editing}
          onSaved={async (saved) => {
            setEditing(null)
            toast(t("schedules.saved", { name: saved.name || saved.cron_expr }))
            await fetchSchedules()
          }}
          onCancel={() => setEditing(null)}
        />
      ) : null}

      {(schedulesState.kind === "error" ||
        schedulesState.kind === "forbidden" ||
        schedulesState.kind === "notFound" ||
        schedulesState.kind === "stale") && (
        <Alert
          tone={schedulesState.kind === "stale" ? "stale" : schedulesState.kind}
          message={schedulesState.error.message}
          retry={{ label: t("shell.retry"), onClick: () => void fetchSchedules() }}
        />
      )}
      {actionError ? <Alert tone="error" message={actionError} /> : null}

      <CollectionFrame
        label={t("schedules.list")}
        loading={schedulesState.kind === "loading"}
        toolbar={schedulesData !== null ? <span className="page-activity__meta">{countLabel}</span> : null}
        // The header owns the one creation control, so the empty state has none.
        empty={schedulesState.kind === "readyEmpty" ? <EmptyState message={t("schedules.empty")} /> : null}
      >
        {schedulesState.kind === "error" || schedulesState.kind === "forbidden" || schedulesState.kind === "notFound" ? null : (
          <ul className="issues-page__list">
            {(schedulesData ?? []).map((s) => {
              const unrunnable = s.executor_kind === "workflow" ? unrunnableWorkflows[s.executor_id] : undefined
              const executorName =
                executorNames[`${s.executor_kind}:${s.executor_id}`] ?? unrunnable?.name ?? s.executor_id
              const openExecutor = () =>
                s.executor_kind === "workflow"
                  ? navigate({ name: "workflow", spaceId, workflowId: s.executor_id })
                  : navigate({ name: "agent", spaceId, agentId: s.executor_id })
              return (
                <li key={s.id} className="issues-page__list-item schedules-page__item">
                  <div className="schedules-page__main">
                    <span className="issues-page__row-title">{s.name || s.cron_expr}</span>
                    <span className="issues-page__row-desc">
                      <button
                        type="button"
                        className="schedules-page__agent-link"
                        onClick={openExecutor}
                      >
                        {executorName}
                      </button>
                      {` (${kindLabel(s.executor_kind)}) · `}
                      <code>{s.cron_expr}</code> {s.timezone}
                      {s.enabled ? t("schedules.next", { when: formatScheduleTime(s.next_fire_at, s.timezone) }) : ""}
                    </span>
                    {unrunnable ? (
                      <span className="schedules-page__warning">
                        {unrunnable.status === "archived"
                          ? t("schedules.workflowArchived")
                          : t("schedules.workflowUnpublished")}
                      </span>
                    ) : null}
                  </div>
                  <div className="schedules-page__side">
                    <StatusLabel status={s.enabled ? "enabled" : "paused"} />
                    {s.consecutive_failures > 0 ? (
                      <span className="schedules-page__failures">
                        {t("schedules.failures", { count: s.consecutive_failures })}
                      </span>
                    ) : null}
                    {canManage ? (
                      <>
                        {/* Editing a delivering schedule changes what the Space's bot says, which only owners and admins may do. */}
                        {canCreate && (!s.delivery || canDeliver) ? (
                          <Button
                            variant="secondary"
                            size="compact"
                            disabled={busyId === s.id || bulkBusy !== null}
                            aria-label={t("schedules.editNamed", { name: s.name || s.cron_expr })}
                            onClick={() => {
                              setCreating(false)
                              setEditing(s)
                            }}
                          >
                            {t("schedules.edit")}
                          </Button>
                        ) : null}
                        <Button
                          variant="secondary"
                          size="compact"
                          disabled={busyId === s.id || bulkBusy !== null}
                          onClick={() => toggleEnabled(s)}
                        >
                          {s.enabled ? t("schedules.pause") : t("schedules.resume")}
                        </Button>
                        <Button
                          variant="danger"
                          size="compact"
                          disabled={busyId === s.id || bulkBusy !== null}
                          aria-label={t("schedules.deleteNamed", { name: s.name || s.cron_expr })}
                          onClick={() => remove(s)}
                        >
                          {t("schedules.delete")}
                        </Button>
                      </>
                    ) : null}
                  </div>
                </li>
              )
            })}
          </ul>
        )}
      </CollectionFrame>
    </div>
  )
}
