/**
 * One run event on a Remote Control session stream, in the run-trace record's
 * field names. The session redacts and bounds it before it leaves the machine.
 */
export interface RunFrame {
  type: "delta" | "turn_start" | "turn_end" | "tool_start" | "tool_end" | "tool_denied" | "user_input"
  content?: string
  source?: string
  tool?: string
  tool_call_id?: string
  args?: string
  duration_ms?: number
  error_kind?: string
  deny_reason?: string
  status?: "succeeded" | "failed" | "canceled"
  error?: string
}

export type ToolState = "running" | "succeeded" | "failed" | "denied"

/** What happened inside a turn, in order: reply text, tool calls, and messages added mid-turn. */
export type TurnItem =
  | { kind: "text"; text: string }
  | { kind: "tool"; id: string; tool: string; args?: string; state: ToolState; durationMs?: number; detail?: string }
  | { kind: "input"; text: string }

export type TurnStatus = "running" | "succeeded" | "failed" | "canceled"

export interface Turn {
  /** The prompt that opened the turn; absent when the stream lost its start. */
  prompt?: string
  /** Set when a background event, not a prompt, opened the turn. */
  source?: string
  items: TurnItem[]
  status: TurnStatus
  error?: string
}

/**
 * Fold one frame into the turns seen so far. Pure, so a replayed buffer and a
 * live stream build the same view.
 *
 * Frames that arrive with no open turn — the hub trimmed the buffer's front, or
 * the turn_start was lost — open an unattributed turn rather than being
 * dropped, so text and tool calls are never silently hidden.
 */
export function applyFrame(turns: Turn[], frame: RunFrame): Turn[] {
  if (frame.type === "turn_start") {
    // A start without an end before it means the end was lost; the earlier
    // turn is over either way, and showing it as still running would be wrong.
    const closed = turns.map((t) => (t.status === "running" ? { ...t, status: "succeeded" as const } : t))
    return [...closed, { prompt: frame.content ?? "", source: frame.source, items: [], status: "running" }]
  }
  if (frame.type === "turn_end") {
    const last = turns[turns.length - 1]
    if (!last || last.status !== "running") return turns
    return replaceLast(turns, { ...last, status: frame.status ?? "succeeded", error: frame.error })
  }

  const open = turns[turns.length - 1]
  const base = open && open.status === "running" ? turns : [...turns, { items: [], status: "running" as const }]
  const turn = base[base.length - 1]
  const items = applyItem(turn.items, frame)
  return items === turn.items ? turns : replaceLast(base, { ...turn, items })
}

function applyItem(items: TurnItem[], frame: RunFrame): TurnItem[] {
  switch (frame.type) {
    case "delta": {
      if (!frame.content) return items
      const last = items[items.length - 1]
      if (last?.kind === "text") return [...items.slice(0, -1), { kind: "text", text: last.text + frame.content }]
      return [...items, { kind: "text", text: frame.content }]
    }
    case "user_input":
      return frame.content ? [...items, { kind: "input", text: frame.content }] : items
    case "tool_start":
      return [
        ...items,
        { kind: "tool", id: frame.tool_call_id ?? "", tool: frame.tool ?? "", args: frame.args, state: "running" },
      ]
    case "tool_end":
    case "tool_denied": {
      const state: ToolState =
        frame.type === "tool_denied" ? "denied" : frame.error_kind ? "failed" : "succeeded"
      const detail = frame.type === "tool_denied" ? frame.deny_reason : frame.error_kind
      const index = findToolIndex(items, frame.tool_call_id)
      if (index < 0) {
        return [
          ...items,
          { kind: "tool", id: frame.tool_call_id ?? "", tool: frame.tool ?? "", state, durationMs: frame.duration_ms, detail },
        ]
      }
      const call = items[index] as Extract<TurnItem, { kind: "tool" }>
      const next = items.slice()
      next[index] = { ...call, state, durationMs: frame.duration_ms, detail }
      return next
    }
    default:
      return items
  }
}

function findToolIndex(items: TurnItem[], id: string | undefined): number {
  if (!id) return -1
  for (let i = items.length - 1; i >= 0; i--) {
    const item = items[i]
    if (item.kind === "tool" && item.id === id) return i
  }
  return -1
}

function replaceLast(turns: Turn[], turn: Turn): Turn[] {
  return [...turns.slice(0, -1), turn]
}

/** Whether the session is working on a turn right now, as its stream last said. */
export function isRunning(turns: Turn[]): boolean {
  return turns[turns.length - 1]?.status === "running"
}
