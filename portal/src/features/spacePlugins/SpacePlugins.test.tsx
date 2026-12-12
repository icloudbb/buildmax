import { renderToStaticMarkup } from "react-dom/server"
import { describe, expect, it } from "vitest"
import { AcquisitionControl } from "./SpacePlugins"

const noop = () => {}

function text(html: string): string {
  return html.replace(/<[^>]+>/g, " ").replace(/&#x27;/g, "'").replace(/\s+/g, " ")
}

describe("AcquisitionControl", () => {
  it("says what an allowed run may do and offers an admin the way back", () => {
    const shown = text(
      renderToStaticMarkup(
        <AcquisitionControl acquisition="allowed" canManage busy={false} error={null} onChange={noop} />,
      ),
    )
    expect(shown).toContain("Allowed")
    expect(shown).toContain("buildmax plugin add")
    expect(shown).toContain("Stop agents adding plugins")
  })

  it("is off by default in what it says, and a member sees no control", () => {
    const shown = text(
      renderToStaticMarkup(
        <AcquisitionControl acquisition="off" canManage={false} busy={false} error={null} onChange={noop} />,
      ),
    )
    expect(shown).toContain("Off")
    expect(shown).toContain("uses only the plugins its agent names")
    expect(shown).not.toContain("Allow agents to add plugins")
  })
})
