import { describe, expect, it } from "vitest"
import { translate, type MessageKey } from "../../i18n"
import { describeFieldError, formatRunInZone, formatScheduleTime } from "./preview"

const en = (key: MessageKey) => translate("en", key)

describe("describeFieldError", () => {
  it("words a known code in the interface language rather than the server's text", () => {
    const got = describeFieldError({ field: "timezone", code: "unknown_timezone", message: "server text" }, en)
    expect(got).not.toBe("server text")
    expect(got).toContain("Asia/Shanghai")
  })

  it("falls back to the server's message for a code it does not know", () => {
    const got = describeFieldError({ field: "cron_expr", code: "newer_code" as never, message: "server text" }, en)
    expect(got).toBe("server text")
  })
})

describe("formatRunInZone", () => {
  it("shows a run on the schedule's clock, not the browser's", () => {
    // 01:00 UTC is 09:00 in Shanghai.
    expect(formatRunInZone("2000-01-03T01:00:00Z", "Asia/Shanghai", "en-US")).toContain("09:00")
  })
})

describe("formatScheduleTime", () => {
  it("shows a stored fire time on the schedule's clock, as the form previews it", () => {
    const at = "2000-01-03T01:00:00Z"
    expect(formatScheduleTime(at, "Asia/Shanghai", "en-US")).toBe(formatRunInZone(at, "Asia/Shanghai", "en-US"))
  })

  it("reads a missing time as a dash, and an unknown zone as the browser's clock", () => {
    expect(formatScheduleTime(null, "Asia/Shanghai", "en-US")).toBe("—")
    expect(formatScheduleTime("2000-01-03T01:00:00Z", "Not/AZone", "en-US")).toContain("2000")
  })
})
