import type { Mode } from './contest'

export type Contest = {
  id: string
  title: string
  mode: Mode
  start: number
  end: number
  freeze: number
  unlocked: boolean
}

export const clock = (seconds: number) =>
  seconds < 0
    ? '—'
    : [Math.floor(seconds / 3600), Math.floor(seconds / 60) % 60, seconds % 60]
        .map((n) => String(n).padStart(2, '0'))
        .join(':')
export const stamp = (t: number) =>
  new Date((t + 8 * 3600) * 1000).toISOString().slice(0, 19).replace('T', ' ')

type Timing = Pick<Contest, 'start' | 'end' | 'freeze' | 'unlocked'>

export function timeline(b: Timing, now: number) {
  const duration = b.end - b.start
  const elapsed = Math.max(0, Math.min(duration, Math.floor(now) - b.start))
  // Submissions stamped exactly at lockAt remain visible in Hydro.
  const locked = b.freeze > 0 && now > b.freeze && !b.unlocked
  let phase: 'PENDING' | 'RUNNING' | 'FROZEN' | 'FINISHED' | 'FINISHED_FROZEN'
  if (now < b.start) phase = 'PENDING'
  else if (now >= b.end) phase = locked ? 'FINISHED_FROZEN' : 'FINISHED'
  else phase = locked ? 'FROZEN' : 'RUNNING'
  return { duration, elapsed, phase }
}
