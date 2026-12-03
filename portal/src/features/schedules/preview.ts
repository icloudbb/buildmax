import type { Translate } from "@buildmax/gui"
import type { ApiScheduleFieldError } from "../../lib/api/types"
import type { MessageKey } from "../../i18n"

/** The browser's IANA zone, so a new schedule runs on the person's own clock. */
export function browserTimezone(): string {
  try {
    return Intl.DateTimeFormat().resolvedOptions().timeZone || "UTC"
  } catch {
    return "UTC"
  }
}

const fieldErrorKeys: Record<string, MessageKey> = {
  "cron_expr:required": "schedules.form.error.cronRequired",
  "cron_expr:invalid_cron": "schedules.form.error.cronInvalid",
  "timezone:required": "schedules.form.error.timezoneRequired",
  "timezone:unknown_timezone": "schedules.form.error.timezoneUnknown",
}

/** A preview's field error in the interface language; the server's English for a code this Portal does not know. */
export function describeFieldError(e: ApiScheduleFieldError, t: Translate<MessageKey>): string {
  const key = fieldErrorKeys[`${e.field}:${e.code}`]
  return key ? t(key) : e.message
}

/** One upcoming run on the schedule's own clock, which is the clock its cron is read in. */
export function formatRunInZone(rfc3339: string, timeZone: string, locale: string | undefined): string {
  return new Date(rfc3339).toLocaleString(locale, {
    timeZone,
    weekday: "short",
    year: "numeric",
    month: "short",
    day: "numeric",
    hour: "2-digit",
    minute: "2-digit",
  })
}
