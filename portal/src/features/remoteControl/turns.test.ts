import { describe, expect, it } from "vitest"
import { applyFrame, isRunning, type RunFrame, type Turn } from "./turns"

function fold(frames: RunFrame[]): Turn[] {
  return frames.reduce(applyFrame, [] as Turn[])
}

describe("applyFrame", () => {
  it("keeps adjacent turns apart and attributes each to its prompt", () => {
    const turns = fold([
      { type: "turn_start", content: "first question" },
      { type: "delta", content: "First " },
      { type: "delta", content: "answer." },
      { type: "turn_end", status: "succeeded" },
      { type: "turn_start", content: "second question" },
      { type: "delta", content: "Second answer." },
      { type: "turn_end", status: "succeeded" },
    ])
    expect(turns).toHaveLength(2)
    expect(turns[0]).toMatchObject({ prompt: "first question", items: [{ kind: "text", text: "First answer." }] })
    expect(turns[1]).toMatchObject({ prompt: "second question", items: [{ kind: "text", text: "Second answer." }] })
  })

  it("shows a tool-only turn while its call runs and after it ends", () => {
    const running = fold([
      { type: "turn_start", content: "run the tests" },
      { type: "tool_start", tool: "Bash", tool_call_id: "c1", args: '{"command":"go test ./..."}' },
    ])
    expect(running[0].items).toEqual([
      { kind: "tool", id: "c1", tool: "Bash", args: '{"command":"go test ./..."}', state: "running" },
    ])
    expect(isRunning(running)).toBe(true)

    const done = applyFrame(running, { type: "tool_end", tool: "Bash", tool_call_id: "c1", duration_ms: 840 })
    expect(done[0].items[0]).toMatchObject({ state: "succeeded", durationMs: 840 })
    const failed = applyFrame(running, { type: "tool_end", tool_call_id: "c1", error_kind: "timeout" })
    expect(failed[0].items[0]).toMatchObject({ state: "failed", detail: "timeout" })
    const denied = applyFrame(running, { type: "tool_denied", tool_call_id: "c1", deny_reason: "user" })
    expect(denied[0].items[0]).toMatchObject({ state: "denied", detail: "user" })
  })

  it("is running only until the turn's end, whatever output arrived", () => {
    const started = fold([{ type: "turn_start", content: "hi" }])
    expect(isRunning(started)).toBe(true)
    const ended = applyFrame(started, { type: "turn_end", status: "canceled" })
    expect(isRunning(ended)).toBe(false)
    expect(ended[0].status).toBe("canceled")
    expect(isRunning(fold([]))).toBe(false)
  })

  it("ends a turn whose end was lost when the next one starts", () => {
    const turns = fold([
      { type: "turn_start", content: "one" },
      { type: "turn_start", content: "two" },
    ])
    expect(turns.map((t) => t.status)).toEqual(["succeeded", "running"])
  })

  it("keeps output whose turn start the buffer trimmed, without a prompt", () => {
    const turns = fold([
      { type: "delta", content: "…tail of a reply" },
      { type: "turn_end", status: "failed", error: "model unavailable" },
    ])
    expect(turns).toHaveLength(1)
    expect(turns[0]).toMatchObject({ status: "failed", error: "model unavailable" })
    expect(turns[0].prompt).toBeUndefined()
    expect(turns[0].items).toEqual([{ kind: "text", text: "…tail of a reply" }])
  })

  it("places a message added mid-turn between the output around it", () => {
    const turns = fold([
      { type: "turn_start", content: "refactor it" },
      { type: "delta", content: "Working." },
      { type: "user_input", content: "keep the API" },
      { type: "delta", content: "Keeping it." },
    ])
    expect(turns[0].items.map((i) => i.kind)).toEqual(["text", "input", "text"])
  })
})
