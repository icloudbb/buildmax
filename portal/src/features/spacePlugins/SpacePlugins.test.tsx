import { renderToStaticMarkup } from "react-dom/server"
import { describe, expect, it } from "vitest"
import { AcquisitionControl } from "./SpacePlugins"

const noop = () => {}

function text(html: string): string {
  return html.replace(/<[^>]+>/g, " ").replace(/&#x27;/g, "'").replace(/\s+/g, " ")
}

describe("AcquisitionControl", () => {
  it("says what a catalog-only run may do and offers an admin both other policies", () => {
    const shown = text(
      renderToStaticMarkup(
        <AcquisitionControl acquisition="catalog" canManage busy={false} error={null} onChange={noop} />,
      ),
    )
    expect(shown).toContain("Catalog only")
    expect(shown).toContain("buildmax plugin add")
    expect(shown).toContain("Stop agents adding plugins")
    expect(shown).toContain("Also allow uploaded packages")
  })

  it("warns that an uploaded package is unreviewed and loads only while allowed", () => {
    const shown = text(
      renderToStaticMarkup(<AcquisitionControl acquisition="any" canManage busy={false} error={null} onChange={noop} />),
    )
    expect(shown).toContain("Any package")
    expect(shown).toContain("buildmax plugin add --path")
    expect(shown).toContain("Nobody reviews such a package")
    expect(shown).toContain("Allow catalog plugins only")
  })

  it("is off by default in what it says, and a member sees no control", () => {
    const shown = text(
      renderToStaticMarkup(
        <AcquisitionControl acquisition="off" canManage={false} busy={false} error={null} onChange={noop} />,
      ),
    )
    expect(shown).toContain("Off")
    expect(shown).toContain("uses only the plugins its agent names")
    expect(shown).not.toContain("Allow catalog plugins only")
  })
})
