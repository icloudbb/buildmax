import { renderToStaticMarkup } from "react-dom/server"
import { describe, expect, it } from "vitest"
import { applyFrame, type RunFrame, type Turn } from "../../features/remoteControl/turns"
import { TurnList, canStop } from "./RemoteControlSession"

function fold(frames: RunFrame[]): Turn[] {
  return frames.reduce(applyFrame, [] as Turn[])
}

function text(html: string): string {
  return html.replace(/<[^>]+>/g, " ").replace(/&quot;/g, '"').replace(/\s+/g, " ")
}

describe("TurnList", () => {
  it("renders each turn under its own prompt, tool calls included", () => {
    const html = renderToStaticMarkup(
      <TurnList
        turns={fold([
          { type: "turn_start", content: "list the files" },
          { type: "tool_start", tool: "Glob", tool_call_id: "c1", args: '{"pattern":"*"}' },
          { type: "tool_end", tool: "Glob", tool_call_id: "c1", duration_ms: 12 },
          { type: "delta", content: "Two files." },
          { type: "turn_end", status: "succeeded" },
          { type: "turn_start", content: "delete them" },
          { type: "tool_denied", tool: "Bash", tool_call_id: "c2", deny_reason: "user" },
          { type: "turn_end", status: "canceled" },
        ])}
      />
    )
    expect(html.match(/class="rc-turn"/g)).toHaveLength(2)
    const shown = text(html)
    expect(shown).toMatch(/list the files Glob \{"pattern":"\*"\} Succeeded 12 ms Two files\./)
    expect(shown).toMatch(/delete them Bash Blocked user Canceled/)
  })

  it("names a turn a background event opened", () => {
    const shown = text(
      renderToStaticMarkup(<TurnList turns={fold([{ type: "turn_start", source: "command_result", content: "npm test" }])} />)
    )
    expect(shown).toContain("Background event: npm test")
  })
})

describe("canStop", () => {
  const running = fold([{ type: "turn_start", content: "go" }, { type: "tool_start", tool: "Bash", tool_call_id: "c1" }])
  const ended = applyFrame(running, { type: "turn_end", status: "succeeded" })

  it("offers Stop only while a turn runs on a reachable session", () => {
    expect(canStop(true, "streaming", running)).toBe(true)
    expect(canStop(true, "streaming", ended)).toBe(false)
    expect(canStop(false, "streaming", running)).toBe(false)
    expect(canStop(true, "connecting", running)).toBe(false)
  })
})
