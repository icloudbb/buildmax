import { useCallback } from "react"
import { useLocale, type Translate } from "@buildmax/gui"
import type { ApiScheduleFieldError } from "../../lib/api/types"
import type { MessageKey } from "../../i18n"
import { intlLocale } from "../../lib/dateFormat"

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

const runFormat: Intl.DateTimeFormatOptions = {
  weekday: "short",
  year: "numeric",
  month: "short",
  day: "numeric",
  hour: "2-digit",
  minute: "2-digit",
}

/** One upcoming run on the schedule's own clock, which is the clock its cron is read in. */
export function formatRunInZone(rfc3339: string, timeZone: string, locale: string | undefined): string {
  return new Date(rfc3339).toLocaleString(locale, { ...runFormat, timeZone })
}

/**
 * A stored schedule's fire time on the schedule's own clock, shown beside its
 * zone so one schedule never reads as two clock times. A zone this browser
 * does not know falls back to the browser's own.
 */
export function formatScheduleTime(rfc3339: string | null | undefined, timeZone: string, locale: string | undefined): string {
  if (!rfc3339 || Number.isNaN(new Date(rfc3339).getTime())) return "—"
  try {
    return formatRunInZone(rfc3339, timeZone, locale)
  } catch {
    return new Date(rfc3339).toLocaleString(locale, runFormat)
  }
}

/** {@link formatScheduleTime} in the interface language. */
export function useScheduleTime(): (rfc3339: string | null | undefined, timeZone: string) => string {
  const { locale } = useLocale()
  return useCallback(
    (rfc3339: string | null | undefined, timeZone: string) => formatScheduleTime(rfc3339, timeZone, intlLocale(locale)),
    [locale],
  )
}
