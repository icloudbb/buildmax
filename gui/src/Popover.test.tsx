import { cleanup, fireEvent, render, screen } from "@testing-library/react"
import { afterEach, describe, expect, it } from "vitest"
import { Popover } from "./Popover"

afterEach(cleanup)

function Harness() {
  return (
    <div>
      <Popover
        label="Context window"
        trigger={(props) => (
          <button type="button" aria-label="Context used" {...props}>
            45%
          </button>
        )}
      >
        <p>12k of 200k tokens</p>
      </Popover>
      <button type="button">after</button>
    </div>
  )
}

describe("Popover", () => {
  it("opens a named panel that takes focus and reports its state on the trigger", () => {
    render(<Harness />)
    const trigger = screen.getByRole("button", { name: "Context used" })
    expect(trigger.getAttribute("aria-expanded")).toBe("false")
    fireEvent.click(trigger)
    const panel = screen.getByRole("dialog", { name: "Context window" })
    expect(panel.textContent).toContain("12k of 200k tokens")
    expect(document.activeElement).toBe(panel)
    expect(trigger.getAttribute("aria-expanded")).toBe("true")
    expect(trigger.getAttribute("aria-controls")).toBe(panel.id)
  })

  it("closes on Escape and returns focus to the trigger", () => {
    render(<Harness />)
    const trigger = screen.getByRole("button", { name: "Context used" })
    fireEvent.click(trigger)
    fireEvent.keyDown(screen.getByRole("dialog"), { key: "Escape" })
    expect(screen.queryByRole("dialog")).toBeNull()
    expect(document.activeElement).toBe(trigger)
  })

  it("closes on Tab, from the trigger so the next stop follows it", () => {
    render(<Harness />)
    const trigger = screen.getByRole("button", { name: "Context used" })
    fireEvent.click(trigger)
    fireEvent.keyDown(screen.getByRole("dialog"), { key: "Tab" })
    expect(screen.queryByRole("dialog")).toBeNull()
    expect(document.activeElement).toBe(trigger)
  })

  it("closes on a press outside and toggles from its trigger", () => {
    render(<Harness />)
    const trigger = screen.getByRole("button", { name: "Context used" })
    fireEvent.click(trigger)
    fireEvent.pointerDown(screen.getByRole("button", { name: "after" }))
    expect(screen.queryByRole("dialog")).toBeNull()
    fireEvent.click(trigger)
    fireEvent.pointerDown(screen.getByRole("dialog"))
    expect(screen.getByRole("dialog")).toBeTruthy()
    fireEvent.click(trigger)
    expect(screen.queryByRole("dialog")).toBeNull()
  })
})
