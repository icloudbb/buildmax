import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useId,
  useLayoutEffect,
  useRef,
  useState,
  type KeyboardEvent,
  type ReactNode,
  type RefObject,
} from "react"

export interface MenuTriggerProps {
  ref: RefObject<HTMLButtonElement | null>
  id: string
  "aria-haspopup": "menu"
  "aria-expanded": boolean
  "aria-controls": string | undefined
  onClick: () => void
  onKeyDown: (e: KeyboardEvent<HTMLButtonElement>) => void
}

export interface MenuProps {
  /** Renders the button that opens the menu; spread the props onto a `<button>`. */
  trigger: (props: MenuTriggerProps) => ReactNode
  /** The menu's accessible name; defaults to the trigger's. */
  label?: string
  /** Opens above the trigger, for a trigger at the bottom of the screen. */
  placement?: "below" | "above"
  /** Extra class on the menu panel, for placement only. */
  className?: string
  /** Extra class on the element that anchors the panel. */
  anchorClassName?: string
  /** Whether the menu is open, for a menu something else can open as well. */
  open?: boolean
  onOpenChange?: (open: boolean) => void
  children: ReactNode
}

interface MenuContextValue {
  select: (action: () => void) => void
}

const MenuContext = createContext<MenuContextValue | null>(null)

const ITEM_SELECTOR = '[role="menuitem"]:not(:disabled), [role="menuitemradio"]:not(:disabled), [role="menuitemcheckbox"]:not(:disabled)'

/**
 * The panel both menus share: arrow keys move between items, Home and End jump
 * to the ends, Escape and Tab close it, and choosing an item closes it before
 * the item's action runs, so an action that moves focus elsewhere still wins.
 */
function useMenuPanel(close: () => void) {
  const menuRef = useRef<HTMLDivElement>(null)

  const items = useCallback(
    () => Array.from(menuRef.current?.querySelectorAll<HTMLElement>(ITEM_SELECTOR) ?? []),
    [],
  )

  function onKeyDown(e: KeyboardEvent<HTMLDivElement>) {
    const list = items()
    const index = list.indexOf(document.activeElement as HTMLElement)
    let next: HTMLElement | undefined
    switch (e.key) {
      case "ArrowDown":
        next = list[(index + 1) % list.length]
        break
      case "ArrowUp":
        next = list[(index - 1 + list.length) % list.length]
        break
      case "Home":
        next = list[0]
        break
      case "End":
        next = list[list.length - 1]
        break
      case "Escape":
        // Only this menu closes: an enclosing dialog or drawer stays open.
        e.preventDefault()
        e.stopPropagation()
        close()
        return
      case "Tab":
        // Focus goes back first, so the browser's own Tab lands next to where
        // the menu came from rather than at the top of the document.
        close()
        return
      default:
        return
    }
    e.preventDefault()
    next?.focus()
  }

  const context: MenuContextValue = {
    select(action) {
      close()
      action()
    },
  }

  return { menuRef, items, onKeyDown, context }
}

/**
 * Calls `onDismiss` for a pointer press outside `ref` while `active`, as every
 * menu and popover closes on a click elsewhere.
 */
export function useOutsidePress(active: boolean, ref: RefObject<HTMLElement | null>, onDismiss: () => void) {
  const dismiss = useRef(onDismiss)
  useLayoutEffect(() => {
    dismiss.current = onDismiss
  })
  useEffect(() => {
    if (!active) return
    function handlePointerDown(e: PointerEvent) {
      if (ref.current && !ref.current.contains(e.target as Node)) dismiss.current()
    }
    document.addEventListener("pointerdown", handlePointerDown)
    return () => document.removeEventListener("pointerdown", handlePointerDown)
  }, [active, ref])
}

/**
 * A menu button. Escape, Tab, and choosing an item return focus to the
 * trigger; a click outside closes the menu. It keeps its own open state unless
 * given `open`, as when a command can open it too.
 */
export function Menu({
  trigger,
  label,
  placement = "below",
  className,
  anchorClassName,
  open: openProp,
  onOpenChange,
  children,
}: MenuProps) {
  const [ownOpen, setOwnOpen] = useState(false)
  const open = openProp ?? ownOpen
  const setOpen = (next: boolean) => {
    if (openProp === undefined) setOwnOpen(next)
    onOpenChange?.(next)
  }
  const [initialFocus, setInitialFocus] = useState<"first" | "last">("first")
  const anchorRef = useRef<HTMLDivElement>(null)
  const triggerRef = useRef<HTMLButtonElement>(null)
  const triggerId = useId()
  const menuId = useId()
  const { menuRef, items, onKeyDown, context } = useMenuPanel(() => {
    triggerRef.current?.focus()
    setOpen(false)
  })

  useLayoutEffect(() => {
    if (!open) return
    const list = items()
    const target = initialFocus === "last" ? list[list.length - 1] : list[0]
    ;(target ?? menuRef.current)?.focus()
  }, [open, initialFocus, items, menuRef])

  useOutsidePress(open, anchorRef, () => setOpen(false))

  function openAt(focus: "first" | "last") {
    setInitialFocus(focus)
    setOpen(true)
  }

  function handleTriggerKeyDown(e: KeyboardEvent<HTMLButtonElement>) {
    if (e.key === "ArrowDown" || e.key === "ArrowUp") {
      e.preventDefault()
      openAt(e.key === "ArrowUp" ? "last" : "first")
    }
  }

  return (
    <div ref={anchorRef} className={["bm-menu-anchor", anchorClassName].filter(Boolean).join(" ")}>
      {trigger({
        ref: triggerRef,
        id: triggerId,
        "aria-haspopup": "menu",
        "aria-expanded": open,
        "aria-controls": open ? menuId : undefined,
        onClick: () => (open ? setOpen(false) : openAt("first")),
        onKeyDown: handleTriggerKeyDown,
      })}
      {open ? (
        <div
          ref={menuRef}
          id={menuId}
          role="menu"
          tabIndex={-1}
          aria-label={label}
          aria-labelledby={label ? undefined : triggerId}
          className={["bm-menu", `bm-menu--${placement}`, className].filter(Boolean).join(" ")}
          onKeyDown={onKeyDown}
        >
          <MenuContext.Provider value={context}>{children}</MenuContext.Provider>
        </div>
      ) : null}
    </div>
  )
}

export interface ContextMenuProps {
  /** The viewport point to open at, from the contextmenu event; null keeps it closed. */
  at: { x: number; y: number } | null
  onClose: () => void
  /** The menu's accessible name: it has no trigger to take one from. */
  label: string
  children: ReactNode
}

/**
 * A menu opened at a point, for a right-click or the context-menu key. It
 * behaves as Menu does, and returns focus to whatever had it when it opened.
 * The panel stays inside the viewport when the point is near an edge.
 */
export function ContextMenu({ at, onClose, label, children }: ContextMenuProps) {
  const returnTo = useRef<HTMLElement | null>(null)
  const [position, setPosition] = useState<{ x: number; y: number } | null>(null)
  const close = useCallback(() => {
    returnTo.current?.focus()
    onClose()
  }, [onClose])
  const { menuRef, items, onKeyDown, context } = useMenuPanel(close)
  const open = at !== null
  // Keyed on the point, not the object, so a caller that rebuilds `at` on
  // every render does not pull focus back to the first item.
  const x = at?.x
  const y = at?.y

  useLayoutEffect(() => {
    if (x === undefined || y === undefined) return
    if (!menuRef.current?.contains(document.activeElement)) {
      returnTo.current = document.activeElement as HTMLElement | null
    }
    const rect = menuRef.current?.getBoundingClientRect()
    const width = rect?.width ?? 0
    const height = rect?.height ?? 0
    setPosition({
      x: Math.max(0, Math.min(x, window.innerWidth - width)),
      y: Math.max(0, Math.min(y, window.innerHeight - height)),
    })
    ;(items()[0] ?? menuRef.current)?.focus()
  }, [x, y, items, menuRef])

  useOutsidePress(open, menuRef, onClose)

  if (!at) return null
  const point = position ?? at
  return (
    <div
      ref={menuRef}
      role="menu"
      tabIndex={-1}
      aria-label={label}
      className="bm-menu bm-menu--context"
      style={{ top: point.y, left: point.x }}
      onKeyDown={onKeyDown}
      onContextMenu={(e) => e.preventDefault()}
    >
      <MenuContext.Provider value={context}>{children}</MenuContext.Provider>
    </div>
  )
}

function useMenu(): MenuContextValue {
  const menu = useContext(MenuContext)
  if (!menu) throw new Error("menu items belong inside a Menu")
  return menu
}

export interface MenuItemProps {
  onSelect: () => void
  /** A decorative icon before the label. */
  icon?: ReactNode
  disabled?: boolean
  /** Marks an item that removes or deletes something. */
  tone?: "danger"
  children: ReactNode
}

export function MenuItem({ onSelect, icon, disabled, tone, children }: MenuItemProps) {
  const menu = useMenu()
  return (
    <button
      type="button"
      role="menuitem"
      tabIndex={-1}
      className={tone === "danger" ? "bm-menu__item bm-menu__item--danger" : "bm-menu__item"}
      disabled={disabled}
      onClick={() => menu.select(onSelect)}
    >
      <span className="bm-menu__icon" aria-hidden="true">
        {icon}
      </span>
      {children}
    </button>
  )
}

export interface MenuItemRadioProps {
  checked: boolean
  onSelect: () => void
  /** The language the label is written in, when it differs from the page's. */
  lang?: string
  children: ReactNode
}

export function MenuItemRadio({ checked, onSelect, lang, children }: MenuItemRadioProps) {
  const menu = useMenu()
  return (
    <button
      type="button"
      role="menuitemradio"
      aria-checked={checked}
      tabIndex={-1}
      lang={lang}
      className="bm-menu__item"
      onClick={() => menu.select(onSelect)}
    >
      <span className="bm-menu__icon" aria-hidden="true">
        {checked ? "✓" : ""}
      </span>
      {children}
    </button>
  )
}

/** Items that belong together, under a visible name. */
export function MenuGroup({ label, children }: { label: string; children: ReactNode }) {
  const labelId = useId()
  return (
    <div role="group" aria-labelledby={labelId} className="bm-menu__group">
      <span id={labelId} className="bm-menu__group-label">
        {label}
      </span>
      {children}
    </div>
  )
}

export function MenuSeparator() {
  return <div role="separator" className="bm-menu__separator" />
}

/** Non-interactive context at the top of a menu, such as who is signed in. */
export function MenuSection({ children }: { children: ReactNode }) {
  return (
    <div role="none" className="bm-menu__section">
      {children}
    </div>
  )
}
