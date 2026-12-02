import { describe, expect, it } from "vitest"
import { getInitials } from "./Avatar"

const graphemeCount = (s: string) =>
  Array.from(new Intl.Segmenter(undefined, { granularity: "grapheme" }).segment(s)).length

describe("getInitials", () => {
  it.each([
    ["Alice Smith", undefined, "AS"],
    ["  alice   bob  smith ", undefined, "AS"],
    ["alice", undefined, "AL"],
    ["A", undefined, "A"],
    ["", undefined, "?"],
    ["   ", "   ", "?"],
    [undefined, "deploy bot", "DE"],
  ])("keeps the word selection and fallback order: %j / %j", (name, fallback, want) => {
    expect(getInitials(name, fallback)).toBe(want)
  })

  it.each([
    ["😀 Smith", undefined, "😀S"],
    ["A😀", undefined, "A😀"],
    ["👩‍💻 Developer", undefined, "👩‍💻D"],
    ["🇨🇳 Team", undefined, "🇨🇳T"],
    ["张三", undefined, "张三"],
    ["张 三丰", undefined, "张三"],
    ["émile zola", undefined, "ÉZ"],
    ["", "😀ops", "😀O"],
    [undefined, "👩‍💻x", "👩‍💻X"],
  ])("never splits a displayed character: %j / %j", (name, fallback, want) => {
    const got = getInitials(name, fallback)
    expect(got).toBe(want)
    expect(got).not.toMatch(/\p{Cs}/u) // no lone surrogate halves
  })

  it("caps at two characters after uppercasing lengthens one", () => {
    expect(getInitials("ßa")).toBe("SS")
    expect(getInitials("ß ß")).toBe("SS")
    expect(graphemeCount(getInitials("ﬃx"))).toBeLessThanOrEqual(2)
  })
})
