import { useEffect, useMemo, useState } from "react"
import { Button, Field, Input, Select, Spinner, Textarea, useLocale } from "@buildmax/gui"
import type { ApiAssistant, ApiAssistantRequester, ApiSchedule, ApiSchedulePreview } from "../../lib/api/types"
import { getErrorMessage } from "../../lib/errorMessage"
import { intlLocale } from "../../lib/dateFormat"
import { listAssistantRequesters, listAssistants } from "../assistants"
import { WorkflowRunInputForm } from "../workflows/RunInputForm"
import { buildInputValue, inputFormValues, parseInputSchema, type InputFormValues } from "../workflows/runInput"
import { createSchedule, previewSchedule, updateSchedule } from "./api"
import { deliveringAssistants } from "./delivery"
import { browserTimezone, describeFieldError, formatRunInZone } from "./preview"
import { useStableT, useT } from "../../i18n"

// ScheduleExecutorOption is one thing a schedule can fire: an agent (its input is
// a prompt) or a workflow (its input is the run input its input_schema declares,
// carried here as the workflow's definition JSON so the form can render it).
export interface ScheduleExecutorOption {
  kind: "agent" | "workflow"
  id: string
  name: string
  definition?: string
}

interface ScheduleFormProps {
  token: string
  spaceId: string
  // Fixed executor: a detail page pins its own agent or workflow, so no picker shows.
  pinned?: ScheduleExecutorOption
  // Selectable executors: the space overview lets a member choose what runs. An
  // empty array means the space has nothing to schedule yet.
  executors?: ScheduleExecutorOption[]
  // Editing: the form opens with this schedule's values and saves a patch. Its
  // executor and delivery target are fixed here.
  existing?: ApiSchedule
  // Owners and admins may send each result to a person through a Space
  // Assistant, which speaks for the Space.
  canDeliver?: boolean
  onSaved: (schedule: ApiSchedule) => Promise<void>
  onCancel: () => void
}

type FieldName = "executor" | "prompt" | "input" | "cron_expr" | "timezone" | "recipient"
type FieldErrors = Partial<Record<FieldName, string>>

// How long typing pauses before the cron expression and timezone are checked.
const previewDelayMs = 350

// The single schedule form, shared by the agent-detail section, the
// workflow-detail section, and the space-wide overview, for creating and for
// editing. The server checks the cron expression and timezone: the form shows
// its preview while the person types and asks it again on save, so every
// invalid field is reported at once and the Portal never parses cron itself.
export function ScheduleForm({ token, spaceId, pinned, executors, existing, canDeliver, onSaved, onCancel }: ScheduleFormProps) {
  const t = useT()
  const stableT = useStableT()
  const { locale } = useLocale()
  const editing = existing !== undefined
  const [selectedId, setSelectedId] = useState(existing?.executor_id ?? pinned?.id ?? executors?.[0]?.id ?? "")
  const [name, setName] = useState(existing?.name ?? "")
  const [prompt, setPrompt] = useState(existing?.executor_kind === "agent" ? existing.input : "")
  // A workflow schedule being edited opens with its stored run input.
  const [inputValues, setInputValues] = useState<InputFormValues>(() => {
    if (existing?.executor_kind !== "workflow") return {}
    const ex = pinned ?? executors?.find((e) => e.kind === "workflow" && e.id === existing.executor_id)
    const schema = ex?.definition ? parseInputSchema(ex.definition) : null
    return schema ? inputFormValues(schema.fields, existing.input) : {}
  })
  const [cronExpr, setCronExpr] = useState(existing?.cron_expr ?? "")
  const [timezone, setTimezone] = useState(existing?.timezone ?? browserTimezone)
  const [preview, setPreview] = useState<ApiSchedulePreview | null>(null)
  const [busy, setBusy] = useState(false)
  const [fieldErrors, setFieldErrors] = useState<FieldErrors>({})
  const [inputErrors, setInputErrors] = useState<string[]>([])
  const [err, setErr] = useState<string | null>(null)
  const [assistants, setAssistants] = useState<ApiAssistant[]>([])
  const [deliveryAssistantId, setDeliveryAssistantId] = useState("")
  const [requesters, setRequesters] = useState<ApiAssistantRequester[] | null>(null)
  const [requesterId, setRequesterId] = useState("")

  // Delivery is chosen at creation, so editing does not load it.
  const offerDelivery = canDeliver && !editing
  useEffect(() => {
    if (!offerDelivery) return
    let cancelled = false
    listAssistants(spaceId, token)
      .then((list) => {
        if (!cancelled) setAssistants(list)
      })
      .catch(() => {})
    return () => {
      cancelled = true
    }
  }, [offerDelivery, spaceId, token])

  useEffect(() => {
    setRequesters(null)
    setRequesterId("")
    if (!deliveryAssistantId) return
    let cancelled = false
    listAssistantRequesters(spaceId, deliveryAssistantId, token)
      .then((list) => {
        if (cancelled) return
        setRequesters(list)
        setRequesterId(list[0]?.user_id ?? "")
      })
      .catch((e) => {
        if (!cancelled) setErr(getErrorMessage(e, stableT("schedules.form.error.loadRequesters")))
      })
    return () => {
      cancelled = true
    }
  }, [deliveryAssistantId, spaceId, token, stableT])

  const nothingToSchedule = !editing && executors !== undefined && executors.length === 0
  const executor = useMemo<ScheduleExecutorOption | undefined>(
    () =>
      pinned ??
      executors?.find((e) => e.id === selectedId && (!existing || e.kind === existing.executor_kind)),
    [pinned, executors, selectedId, existing],
  )
  const deliveryOptions = useMemo(
    () => (executor && offerDelivery ? deliveringAssistants(assistants, executor.kind, executor.id) : []),
    [assistants, executor, offerDelivery],
  )
  // A choice made for another executor in the picker no longer applies.
  const deliveryVia = deliveryOptions.some((a) => a.id === deliveryAssistantId) ? deliveryAssistantId : ""
  // A workflow's input_schema drives a generated form; null means it takes no input.
  const inputSchema = useMemo(
    () => (executor?.kind === "workflow" && executor.definition ? parseInputSchema(executor.definition) : null),
    [executor],
  )
  // Editing a workflow schedule whose workflow is no longer offered (unpublished
  // since) cannot render its input form, so the stored input is kept as is.
  const keepStoredInput = existing?.executor_kind === "workflow" && !executor

  // Check the timetable while the person types; a required field stays quiet
  // until save, so an untouched form shows no errors.
  useEffect(() => {
    const cron = cronExpr.trim()
    const zone = timezone.trim()
    if (!cron) {
      setPreview(null)
      return
    }
    const controller = new AbortController()
    const timer = setTimeout(() => {
      previewSchedule(spaceId, cron, zone, token, controller.signal)
        .then((p) => setPreview(p))
        // A failed preview only hides it; save asks again and reports there.
        .catch(() => {
          if (!controller.signal.aborted) setPreview(null)
        })
    }, previewDelayMs)
    return () => {
      clearTimeout(timer)
      controller.abort()
    }
  }, [cronExpr, timezone, spaceId, token])

  const liveErrors: FieldErrors = {}
  for (const e of preview?.errors ?? []) liveErrors[e.field] = describeFieldError(e, t)
  const shown: FieldErrors = { ...liveErrors, ...fieldErrors }

  async function submit() {
    const errors: FieldErrors = {}
    let workflowErrors: string[] = []
    if (!executor && !keepStoredInput) errors.executor = t("schedules.form.error.chooseExecutor")
    let input: string | undefined
    if (keepStoredInput) {
      input = undefined
    } else if (executor?.kind === "workflow") {
      if (inputSchema && inputSchema.fields.length > 0) {
        const built = buildInputValue(inputSchema.fields, inputValues)
        workflowErrors = built.errors
        input = JSON.stringify(built.value)
      } else {
        input = ""
      }
    } else if (executor) {
      if (!prompt.trim()) errors.prompt = t("schedules.form.error.promptRequired")
      input = prompt
    }
    if (deliveryVia && !requesterId) errors.recipient = t("schedules.form.error.chooseRecipient")

    setBusy(true)
    setErr(null)
    try {
      // Ask the server again so the timetable errors are current and complete,
      // reported beside the form's own in one pass.
      const checked = await previewSchedule(spaceId, cronExpr.trim(), timezone.trim(), token)
      setPreview(checked)
      for (const e of checked.errors) errors[e.field] = describeFieldError(e, t)
    } catch {
      // Without a preview, the save itself reports a bad timetable.
    }
    setFieldErrors(errors)
    setInputErrors(workflowErrors)
    if (Object.keys(errors).length > 0 || workflowErrors.length > 0) {
      setBusy(false)
      return
    }
    try {
      const fields = { name: name.trim(), cron_expr: cronExpr.trim(), timezone: timezone.trim() }
      const saved = existing
        ? await updateSchedule(spaceId, existing.id, { ...fields, ...(input !== undefined ? { input } : {}) }, token)
        : await createSchedule(
            spaceId,
            {
              ...fields,
              executor_kind: executor!.kind,
              executor_id: executor!.id,
              input: input ?? "",
              ...(deliveryVia ? { delivery: { assistant_id: deliveryVia, requester_id: requesterId } } : {}),
            },
            token,
          )
      await onSaved(saved)
    } catch (e) {
      setErr(getErrorMessage(e, t(editing ? "schedules.error.update" : "schedules.error.create")))
    } finally {
      setBusy(false)
    }
  }

  const previewZone = timezone.trim()
  const nextRuns = preview && preview.errors.length === 0 ? preview.next_runs : []

  return (
    <form
      className="agent-schedules__form"
      noValidate
      onSubmit={(e) => {
        e.preventDefault()
        void submit()
      }}
    >
      {executors && !editing ? (
        nothingToSchedule ? (
          <p className="agent-schedules__note">{t("schedules.form.nothing")}</p>
        ) : (
          <Field label={t("schedules.form.runs")} error={shown.executor}>
            <Select value={selectedId} onChange={(e) => setSelectedId(e.target.value)}>
              {executors.map((e) => (
                <option key={`${e.kind}:${e.id}`} value={e.id}>
                  {t("schedules.form.executorOption", { name: e.name, kind: t(`schedules.kind.${e.kind}`) })}
                </option>
              ))}
            </Select>
          </Field>
        )
      ) : null}
      <Field label={t("schedules.form.name")} optional>
        <Input value={name} onChange={(e) => setName(e.target.value)} placeholder={t("schedules.form.namePlaceholder")} />
      </Field>
      {keepStoredInput ? (
        <p className="agent-schedules__note">{t("schedules.form.inputKept")}</p>
      ) : executor?.kind === "workflow" ? (
        inputSchema && inputSchema.fields.length > 0 ? (
          <>
            <WorkflowRunInputForm
              fields={inputSchema.fields}
              values={inputValues}
              disabled={busy}
              onChange={(fieldName, value) => setInputValues((prev) => ({ ...prev, [fieldName]: value }))}
            />
            {inputErrors.length > 0 ? (
              <ul className="agent-schedules__field-errors" role="alert">
                {inputErrors.map((m) => (
                  <li key={m}>{m}</li>
                ))}
              </ul>
            ) : null}
          </>
        ) : (
          <p className="agent-schedules__note">{t("schedules.form.noInput")}</p>
        )
      ) : (
        <Field label={t("schedules.form.prompt")} error={shown.prompt}>
          <Textarea value={prompt} onChange={(e) => setPrompt(e.target.value)} rows={3} placeholder={t("schedules.form.promptPlaceholder")} />
        </Field>
      )}
      <Field label={t("schedules.form.cron")} hint={t("schedules.form.cronHint")} error={shown.cron_expr}>
        <Input
          value={cronExpr}
          onChange={(e) => {
            setCronExpr(e.target.value)
            setFieldErrors(({ cron_expr: _, ...rest }) => rest)
          }}
          placeholder="0 9 * * *"
        />
      </Field>
      <Field label={t("schedules.form.timezone")} hint={t("schedules.form.timezoneHint")} error={shown.timezone}>
        <Input
          value={timezone}
          onChange={(e) => {
            setTimezone(e.target.value)
            setFieldErrors(({ timezone: _, ...rest }) => rest)
          }}
          placeholder="Asia/Shanghai"
        />
      </Field>
      <div className="agent-schedules__preview" aria-live="polite">
        {nextRuns.length > 0 ? (
          <>
            <p className="agent-schedules__preview-title">{t("schedules.form.nextRuns", { zone: previewZone })}</p>
            <ol className="agent-schedules__preview-list">
              {nextRuns.map((run) => (
                <li key={run}>{formatRunInZone(run, previewZone, intlLocale(locale))}</li>
              ))}
            </ol>
          </>
        ) : null}
      </div>
      {deliveryOptions.length > 0 ? (
        <Field group label={t("schedules.form.deliver")} optional hint={t("schedules.form.deliverHint")}>
          <Field label={t("schedules.form.through")}>
            <Select value={deliveryVia} onChange={(e) => setDeliveryAssistantId(e.target.value)}>
              <option value="">{t("schedules.form.dontSend")}</option>
              {deliveryOptions.map((a) => (
                <option key={a.id} value={a.id}>
                  {a.name}
                </option>
              ))}
            </Select>
          </Field>
          {deliveryVia ? (
            requesters === null ? (
              <Spinner />
            ) : requesters.length === 0 ? (
              <p className="agent-schedules__note">{t("schedules.form.noRequesters")}</p>
            ) : (
              <Field label={t("schedules.form.to")} error={shown.recipient}>
                <Select value={requesterId} onChange={(e) => setRequesterId(e.target.value)}>
                  {requesters.map((r) => (
                    <option key={r.user_id} value={r.user_id}>
                      {r.name || t("schedules.form.user", { id: r.user_id.slice(0, 8) })}
                    </option>
                  ))}
                </Select>
              </Field>
            )
          ) : null}
        </Field>
      ) : null}
      {err ? <p className="agent-schedules__error" role="alert">{err}</p> : null}
      <div className="agent-schedules__form-actions">
        <Button type="submit" variant="primary" busy={busy} disabled={nothingToSchedule}>
          {editing ? t("schedules.form.save") : t("schedules.form.create")}
        </Button>
        <Button variant="secondary" onClick={onCancel} disabled={busy}>
          {t("schedules.form.cancel")}
        </Button>
      </div>
    </form>
  )
}
