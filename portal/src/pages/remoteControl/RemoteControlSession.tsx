import { useEffect, useRef, useState } from "react"
import { QuestionForm, type QuestionAnswer, type Translate, Button, DetailHeader, StatusLabel } from "@buildmax/gui"
import { useT, type MessageKey } from "../../i18n"
import { navigate } from "../../router"
import {
  cancelRemoteSession,
  listRemoteSessions,
  respondRemoteApproval,
  respondRemoteQuestion,
  sendRemotePrompt,
  streamRemoteApprovals,
  streamRemoteQuestions,
  streamRemoteSession,
  type ApprovalFrame,
  type QuestionFrame,
  type RemoteSession,
} from "../../features/remoteControl/api"
import { applyFrame, isRunning, type Turn, type TurnItem } from "../../features/remoteControl/turns"

interface RemoteControlSessionProps {
  token: string | null
  sessionId: string
}

export type StreamStatus = "connecting" | "streaming"

/**
 * Open a stream and reopen it whenever it ends, until the signal aborts. A
 * Remote Control session outlives any one connection, so a dropped stream is a
 * reason to reconnect, not to give up. Backoff grows for a stream that fails
 * immediately and resets for one that ran a while before dropping.
 */
async function reconnectingStream(
  signal: AbortSignal,
  open: () => Promise<void>,
  onReconnect?: () => void
): Promise<void> {
  const minBackoff = 1000
  const maxBackoff = 15000
  let backoff = minBackoff
  while (!signal.aborted) {
    const startedAt = Date.now()
    try {
      await open()
    } catch {
      // A failed open is just another reason to retry.
    }
    if (signal.aborted) return
    if (Date.now() - startedAt > maxBackoff) backoff = minBackoff
    onReconnect?.()
    await abortableSleep(backoff, signal)
    backoff = Math.min(backoff * 2, maxBackoff)
  }
}

function abortableSleep(ms: number, signal: AbortSignal): Promise<void> {
  return new Promise((resolve) => {
    const id = setTimeout(resolve, ms)
    signal.addEventListener(
      "abort",
      () => {
        clearTimeout(id)
        resolve()
      },
      { once: true }
    )
  })
}

/**
 * View of one live session. Execution stays on the user's machine; this is a
 * window onto its stream, read as a sequence of turns — the prompt that opened
 * each, its tool calls and reply, and how it ended — plus the controls a device
 * may use to steer it.
 */
export function RemoteControlSession({ token, sessionId }: RemoteControlSessionProps) {
  const t = useT()
  const [turns, setTurns] = useState<Turn[]>([])
  const [status, setStatus] = useState<StreamStatus>("connecting")
  const [meta, setMeta] = useState<RemoteSession | null>(null)
  const [draft, setDraft] = useState("")
  const [sending, setSending] = useState(false)
  const [sendError, setSendError] = useState<string | null>(null)
  const [approval, setApproval] = useState<ApprovalFrame | null>(null)
  const [question, setQuestion] = useState<QuestionFrame | null>(null)
  const bodyRef = useRef<HTMLDivElement>(null)

  // Header meta and presence: fetched from the list, which is the only place a
  // session's name and online state live.
  useEffect(() => {
    if (!token) return
    let active = true
    const load = () => {
      void listRemoteSessions(token)
        .then((sessions) => {
          if (active) setMeta(sessions.find((s) => s.id === sessionId) ?? null)
        })
        .catch(() => {})
    }
    load()
    const id = window.setInterval(load, 4000)
    return () => {
      active = false
      window.clearInterval(id)
    }
  }, [token, sessionId])

  // The stream itself. A session is long-lived, so a stream that ends — an idle
  // connection a proxy dropped, a replica draining, a brief network loss — is
  // reopened with backoff rather than left as a dead view. The server keeps an
  // idle stream alive with heartbeats, so this reconnect is for real drops, not
  // ordinary silence.
  useEffect(() => {
    if (!token) return
    const controller = new AbortController()
    setTurns([])
    setStatus("connecting")
    void reconnectingStream(controller.signal, async () => {
      // Each fresh connection replays the session's whole buffer before any live
      // frame, so start from empty and let the replay rebuild the turns. Folding
      // it into what a previous connection left would double every turn.
      setTurns([])
      await streamRemoteSession(
        sessionId,
        token,
        {
          onOpen: () => setStatus("streaming"),
          onFrame: (frame) => setTurns((prev) => applyFrame(prev, frame)),
          onDone: () => {},
          onError: () => {},
          onDraining: () => {},
        },
        { signal: controller.signal }
      )
    }, () => {
      if (!controller.signal.aborted) setStatus("connecting")
    })
    return () => controller.abort()
  }, [token, sessionId])

  // Pending tool approvals: a separate stream carrying request/dismiss frames,
  // reconnected the same way so a device can still answer a prompt after a drop.
  useEffect(() => {
    if (!token) return
    const controller = new AbortController()
    setApproval(null)
    void reconnectingStream(controller.signal, async () => {
      await streamRemoteApprovals(
        sessionId,
        token,
        {
          onFrame: (frame) => {
            setApproval((prev) => {
              if (frame.resolved) return prev && prev.id === frame.id ? null : prev
              return frame
            })
          },
          onDone: () => {},
          onError: () => {},
          onDraining: () => {},
        },
        { signal: controller.signal }
      )
    })
    return () => controller.abort()
  }, [token, sessionId])

  // Pending AskUser question sets: a third stream of request/dismiss frames,
  // reconnected like the approval stream. The session's own panel is still up;
  // whichever device answers first wins, and the other is dismissed.
  useEffect(() => {
    if (!token) return
    const controller = new AbortController()
    setQuestion(null)
    void reconnectingStream(controller.signal, async () => {
      await streamRemoteQuestions(
        sessionId,
        token,
        {
          onFrame: (frame) => {
            setQuestion((prev) => {
              if (frame.resolved) return prev && prev.id === frame.id ? null : prev
              return frame.questions?.length ? frame : prev
            })
          },
          onDone: () => {},
          onError: () => {},
          onDraining: () => {},
        },
        { signal: controller.signal }
      )
    })
    return () => controller.abort()
  }, [token, sessionId])

  // Keep the newest output in view as it streams.
  useEffect(() => {
    const el = bodyRef.current
    if (el) el.scrollTop = el.scrollHeight
  }, [turns])

  const online = meta?.status === "online"
  const running = status === "streaming" && isRunning(turns)
  const title = meta?.display_name || meta?.host || sessionId

  async function stopRun() {
    if (!token || !online) return
    try {
      await cancelRemoteSession(sessionId, token)
    } catch (err) {
      setSendError(err instanceof Error ? err.message : String(err))
    }
  }

  async function answerApproval(decision: "once" | "session" | "deny") {
    if (!approval || !token) return
    const id = approval.id
    setApproval(null) // optimistic; a resolved frame confirms
    try {
      await respondRemoteApproval(sessionId, id, decision, token)
    } catch (err) {
      setSendError(err instanceof Error ? err.message : String(err))
    }
  }

  async function answerQuestion(answer: QuestionAnswer) {
    if (!question || !token) return
    const id = question.id
    setQuestion(null) // optimistic; a resolved frame confirms
    try {
      await respondRemoteQuestion(sessionId, id, answer, token)
    } catch (err) {
      setSendError(err instanceof Error ? err.message : String(err))
    }
  }

  async function submitPrompt() {
    const content = draft.trim()
    if (!content || !token || sending) return
    setSending(true)
    setSendError(null)
    try {
      await sendRemotePrompt(sessionId, content, token)
      setDraft("")
    } catch (err) {
      setSendError(err instanceof Error ? err.message : String(err))
    } finally {
      setSending(false)
    }
  }

  return (
    <div className="rc-page rc-session">
      <DetailHeader
        title={title}
        meta={[meta?.platform, meta?.host, connectionLabel(status, online, running, t)].filter(Boolean).join(" · ")}
        actions={
          <>
            <Button variant="tertiary" onClick={() => navigate({ name: "remoteControl" })}>
              {t("remote.back")}
            </Button>
            {canStop(online, status, turns) ? (
              <Button variant="danger" onClick={() => void stopRun()}>
                {t("remote.stop")}
              </Button>
            ) : null}
          </>
        }
      />

      <div className="rc-stream" ref={bodyRef}>
        {turns.length ? (
          <TurnList turns={turns} />
        ) : (
          <p className="rc-stream__empty">
            {online ? t("remote.waiting") : t("remote.offlineBody")}
          </p>
        )}
      </div>

      {approval && online ? (
        <div className="rc-approval">
          <div className="rc-approval__body">
            <span className="rc-approval__title">{t("remote.approveTitle")}</span>
            <code className="rc-approval__tool">{approval.tool || t("remote.tool")}</code>
            {approval.summary ? <span className="rc-approval__summary">{approval.summary}</span> : null}
          </div>
          <div className="rc-approval__actions">
            <button type="button" className="rc-approval__btn" onClick={() => void answerApproval("once")}>
              {t("remote.allowOnce")}
            </button>
            <button type="button" className="rc-approval__btn" onClick={() => void answerApproval("session")}>
              {t("remote.allowSession")}
            </button>
            <button
              type="button"
              className="rc-approval__btn rc-approval__btn--deny"
              onClick={() => void answerApproval("deny")}
            >
              {t("remote.deny")}
            </button>
          </div>
        </div>
      ) : null}

      {question?.questions && online ? (
        <div className="rc-question" role="dialog" aria-label={t("remote.question")}>
          {/* keyed by id: a new set starts on its first question with no answers */}
          <QuestionForm key={question.id} questions={question.questions} onAnswer={(a) => void answerQuestion(a)} />
        </div>
      ) : null}

      <form
        className="rc-composer"
        onSubmit={(e) => {
          e.preventDefault()
          void submitPrompt()
        }}
      >
        <textarea
          className="rc-composer__input"
          value={draft}
          onChange={(e) => setDraft(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === "Enter" && !e.shiftKey) {
              e.preventDefault()
              void submitPrompt()
            }
          }}
          placeholder={online ? t("remote.placeholder") : t("remote.placeholderOffline")}
          rows={2}
          disabled={!online || sending}
        />
        <button type="submit" className="rc-composer__send" disabled={!online || sending || !draft.trim()}>
          {sending ? t("remote.sending") : t("remote.send")}
        </button>
      </form>
      {sendError ? <div className="rc-alert">{sendError}</div> : null}
    </div>
  )
}

/**
 * Whether Stop applies: the session is reachable and its stream says a turn is
 * under way. Driven by the turn's own end, not by whether output arrived — a
 * turn can run silently through tool calls, and a finished one has nothing to
 * stop.
 */
export function canStop(online: boolean, status: StreamStatus, turns: Turn[]): boolean {
  return online && status === "streaming" && isRunning(turns)
}

/** The session's stream as turns, oldest first. */
export function TurnList({ turns }: { turns: Turn[] }) {
  const t = useT()
  return (
    <ol className="rc-turns">
      {turns.map((turn, index) => (
        <TurnView key={index} turn={turn} t={t} />
      ))}
    </ol>
  )
}

/** One turn: what opened it, what it did in order, and how it ended if not plainly. */
function TurnView({ turn, t }: { turn: Turn; t: Translate<MessageKey> }) {
  return (
    <li className="rc-turn" data-status={turn.status}>
      {turn.source ? (
        <div className="rc-turn__prompt rc-turn__prompt--event">{t("remote.turn.event", { title: turn.prompt ?? "" })}</div>
      ) : turn.prompt ? (
        <div className="rc-turn__prompt">{turn.prompt}</div>
      ) : null}
      {turn.items.map((item, index) => (
        <TurnItemView key={index} item={item} />
      ))}
      {turn.status === "failed" || turn.status === "canceled" ? (
        <div className="rc-turn__end">
          <StatusLabel status={turn.status} />
          {turn.error ? <span className="rc-turn__error">{turn.error}</span> : null}
        </div>
      ) : null}
    </li>
  )
}

function TurnItemView({ item }: { item: TurnItem }) {
  if (item.kind === "text") return <pre className="rc-stream__body">{item.text}</pre>
  if (item.kind === "input") return <div className="rc-turn__prompt rc-turn__prompt--input">{item.text}</div>
  // A denied call never ran; "blocked" is the shared word for that.
  const status = item.state === "denied" ? "blocked" : item.state
  return (
    <div className="rc-tool" data-state={item.state}>
      <code className="rc-tool__name">{item.tool}</code>
      {item.args ? (
        <span className="rc-tool__args" title={item.args}>
          {item.args}
        </span>
      ) : null}
      <StatusLabel status={status} className="rc-tool__state" />
      {item.detail ? <span className="rc-tool__detail">{item.detail}</span> : null}
      {item.durationMs !== undefined && item.state !== "running" ? (
        <span className="rc-tool__duration">{formatDuration(item.durationMs)}</span>
      ) : null}
    </div>
  )
}

function formatDuration(ms: number): string {
  return ms < 1000 ? `${ms} ms` : `${(ms / 1000).toFixed(1)} s`
}

// The session's presence and whether a turn is under way. Presence is the
// connection, not a work status, so it is plain text rather than a status label.
function connectionLabel(status: StreamStatus, online: boolean, running: boolean, t: Translate<MessageKey>): string {
  if (!online) return t("remote.status.offline")
  if (status !== "streaming") return t("remote.status.connecting")
  return running ? t("remote.status.running") : t("remote.status.idle")
}
