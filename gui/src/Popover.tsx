import { useId, useLayoutEffect, useRef, useState, type ReactNode, type RefObject } from "react"
import { useOutsidePress } from "./Menu"

export interface PopoverTriggerProps {
  ref: RefObject<HTMLButtonElement | null>
  "aria-expanded": boolean
  "aria-controls": string | undefined
  onClick: () => void
}

export interface PopoverProps {
  /** Renders the button that opens the popover; spread the props onto a `<button>`. */
  trigger: (props: PopoverTriggerProps) => ReactNode
  /** The panel's accessible name. */
  label: string
  /** Opens above the trigger, for a trigger at the bottom of the screen. */
  placement?: "below" | "above"
  /** Extra class on the panel, for placement only. */
  className?: string
  /** Extra class on the element that anchors the panel. */
  anchorClassName?: string
  children: ReactNode
}

/**
 * A non-modal panel of details under a button, for what is read rather than
 * chosen (a menu is for choices), so it holds no controls. Focus moves into the
 * panel when it opens so it is announced and Escape reaches it; Escape returns
 * focus to the trigger, and Tab or a click outside closes it.
 */
export function Popover({ trigger, label, placement = "below", className, anchorClassName, children }: PopoverProps) {
  const [open, setOpen] = useState(false)
  const anchorRef = useRef<HTMLDivElement>(null)
  const triggerRef = useRef<HTMLButtonElement>(null)
  const panelRef = useRef<HTMLDivElement>(null)
  const panelId = useId()

  useLayoutEffect(() => {
    const panel = panelRef.current
    if (!open || !panel) return
    panel.focus()
    panel.addEventListener("keydown", onKeyDown)
    return () => panel.removeEventListener("keydown", onKeyDown)
  }, [open])

  useOutsidePress(open, anchorRef, () => setOpen(false))

  function onKeyDown(e: KeyboardEvent) {
    if (e.key === "Tab") {
      // Closed on the key rather than on blur: WebKit does not focus a clicked
      // button, so a blur would close the panel before its trigger's click
      // reopened it. Focus goes back first, so the browser's own Tab lands
      // next to the trigger rather than at the top of the document.
      triggerRef.current?.focus()
      setOpen(false)
      return
    }
    if (e.key !== "Escape") return
    // Only this popover closes: an enclosing dialog or drawer stays open.
    e.preventDefault()
    e.stopPropagation()
    triggerRef.current?.focus()
    setOpen(false)
  }

  return (
    <div ref={anchorRef} className={["bm-menu-anchor", anchorClassName].filter(Boolean).join(" ")}>
      {trigger({
        ref: triggerRef,
        "aria-expanded": open,
        "aria-controls": open ? panelId : undefined,
        onClick: () => setOpen((v) => !v),
      })}
      {open ? (
        <div
          ref={panelRef}
          id={panelId}
          role="dialog"
          tabIndex={-1}
          aria-label={label}
          className={["bm-popover", `bm-menu--${placement}`, className].filter(Boolean).join(" ")}
        >
          {children}
        </div>
      ) : null}
    </div>
  )
}
