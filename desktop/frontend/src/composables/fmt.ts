// Ports of Fmt.short / Fmt.created from the Swift app.
export function short(iso?: string, now = Date.now()): string {
  if (!iso) return ''
  const s = (now - new Date(iso).getTime()) / 1000
  if (s < 45) return 'now'
  if (s < 3600) return `${Math.max(1, Math.round(s / 60))}m`
  if (s < 86400) return `${Math.round(s / 3600)}h`
  if (s < 14 * 86400) return `${Math.round(s / 86400)}d`
  if (s < 60 * 86400) return `${Math.round(s / (7 * 86400))}w`
  return `${Math.round(s / (30 * 86400))}mo`
}
const MON = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec']
const DAY = ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat']
const hm = (d: Date) => `${String(d.getHours()).padStart(2, '0')}:${String(d.getMinutes()).padStart(2, '0')}`
export function created(iso?: string, now = new Date()): string {
  if (!iso) return ''
  const d = new Date(iso)
  if (d.toDateString() === now.toDateString()) return hm(d)
  if ((now.getTime() - d.getTime()) / 86400000 < 6) return `${DAY[d.getDay()]} ${hm(d)}`
  if (d.getFullYear() === now.getFullYear()) return `${MON[d.getMonth()]} ${d.getDate()}`
  return `${MON[d.getMonth()]} ${d.getDate()} ${d.getFullYear()}`
}
export function tilde(p?: string, home = ''): string {
  if (!p) return ''
  const h = home || (/^\/Users\/[^/]+/.exec(p)?.[0] ?? /^\/home\/[^/]+/.exec(p)?.[0] ?? '')
  return h && p.startsWith(h) ? '~' + p.slice(h.length) : p
}
export const MODE_LABEL: Record<string, { text: string; color: string }> = {
  default: { text: 'manual', color: 'var(--gray)' },
  plan: { text: 'plan', color: 'var(--blue)' },
  acceptEdits: { text: 'accept edits', color: 'var(--green)' },
  auto: { text: 'auto', color: 'var(--orange)' },
  bypassPermissions: { text: 'bypass', color: 'var(--red)' },
}
export const STATE_LABEL: Record<string, { text: string; color: string }> = {
  working: { text: 'Working', color: 'var(--green)' },
  needsApproval: { text: 'Needs approval', color: 'var(--orange)' },
  done: { text: 'Done', color: 'var(--blue)' },
  idle: { text: 'Ended', color: 'var(--gray)' },
}
