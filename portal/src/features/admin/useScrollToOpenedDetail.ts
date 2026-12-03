import { useEffect, useRef, type RefObject } from "react"

/**
 * Scrolls a detail panel that renders below a list into view when a detail
 * opens; on a long list it would otherwise open off screen and the click read
 * as having done nothing.
 *
 * A detail opened from a link loads alongside the list. Scrolling while the
 * list is still loading lands short of the panel once the list renders above
 * it, so the scroll waits for the list.
 */
export function useScrollToOpenedDetail(
  ref: RefObject<HTMLElement | null>,
  opened: unknown,
  listLoading: boolean,
): void {
  const pending = useRef(false)
  useEffect(() => {
    if (opened) pending.current = true
  }, [opened])
  useEffect(() => {
    if (!pending.current || listLoading) return
    pending.current = false
    ref.current?.scrollIntoView({ behavior: "smooth", block: "start" })
  }, [ref, opened, listLoading])
}
