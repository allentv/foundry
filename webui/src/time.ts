// formatAge renders a compact relative age from an RFC3339 timestamp —
// the meta-line vocabulary the critique backlog pins (F2 "parked 2d",
// F34 "latest park reason · 2d ago", F86 "opened 2d"): 'just now' while
// under an hour, then hour / day / week buckets ('4h', '2d', '3w').
// Missing or unparseable input yields null so callers omit the cue
// instead of inventing one; future timestamps clamp to 'just now'.
export function formatAge(iso?: string): string | null {
  if (!iso) return null
  const then = Date.parse(iso)
  if (Number.isNaN(then)) return null
  const age = Date.now() - then
  const minute = 60_000
  const hour = 60 * minute
  const day = 24 * hour
  if (age < hour) return 'just now'
  if (age < day) return `${Math.floor(age / hour)}h`
  if (age < 7 * day) return `${Math.floor(age / day)}d`
  return `${Math.floor(age / (7 * day))}w`
}
