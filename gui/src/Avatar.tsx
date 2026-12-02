function cn(...classes: Array<string | false | null | undefined>) {
  return classes.filter(Boolean).join(" ")
}

export interface AvatarProps {
  label: string
  size?: "sm" | "md" | "lg"
  className?: string
}

// Initials count displayed characters (grapheme clusters), not UTF-16 code
// units, so an emoji, ZWJ sequence, or combining mark is never split.
const graphemeSegmenter = new Intl.Segmenter(undefined, { granularity: "grapheme" })

function graphemes(text: string): string[] {
  return Array.from(graphemeSegmenter.segment(text), (s) => s.segment)
}

// Uppercasing can lengthen a character ("ß" → "SS"), so the two-character cap
// is applied after it, again by grapheme.
function cap(text: string): string {
  return graphemes(text.toUpperCase()).slice(0, 2).join("")
}

export function getInitials(name?: string, fallback?: string): string {
  if (name?.trim()) {
    const parts = name.trim().split(/\s+/)
    if (parts.length >= 2) {
      return cap(graphemes(parts[0])[0] + graphemes(parts[parts.length - 1])[0])
    }
    return cap(graphemes(parts[0]).slice(0, 2).join(""))
  }

  if (fallback?.trim()) {
    return cap(graphemes(fallback.trim()).slice(0, 2).join(""))
  }

  return "?"
}

export function Avatar({ label, size = "md", className }: AvatarProps) {
  return (
    <span
      className={cn("bm-avatar", size && `bm-avatar--${size}`, className)}
      aria-hidden
    >
      {label}
    </span>
  )
}
