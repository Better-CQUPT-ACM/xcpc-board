import { useEffect, useState } from 'react'
import { Moon, Sun } from 'lucide-react'
import { clock, stamp, type Contest, type timeline } from './board'

export function preference(key: string) {
  try {
    return localStorage.getItem(key)
  } catch {
    return null
  }
}
export function savePreference(key: string, value: string) {
  try {
    localStorage.setItem(key, value)
  } catch {
    /* Stay usable without local storage. */
  }
}

export function ThemeButton() {
  const [dark, setDark] = useState(() => preference('dark') === '1')
  useEffect(() => {
    document.documentElement.classList.toggle('dark', dark)
    savePreference('dark', dark ? '1' : '0')
  }, [dark])
  const label = dark ? '切换浅色模式' : '切换深色模式'
  return (
    <button title={label} aria-label={label} onClick={() => setDark(!dark)}>
      {dark ? <Sun /> : <Moon />}
    </button>
  )
}

export function useNow(offset: number, end: number) {
  const [time, setTime] = useState(() => Date.now() / 1000)
  const now = time + offset
  const finished = now >= end
  useEffect(() => {
    if (finished) return
    const timer = setInterval(() => setTime(Date.now() / 1000), 1000)
    return () => clearInterval(timer)
  }, [finished])
  return now
}

export function Phase({ phase }: Pick<ReturnType<typeof timeline>, 'phase'>) {
  return <strong className={phase}>{phase.replace('_', ' · ')}</strong>
}

export function Track({ contest: b, elapsed, duration }: {
  contest: Contest
  elapsed: number
  duration: number
}) {
  return (
    <div
      className="track"
      role="progressbar"
      aria-label="比赛进度"
      aria-valuemin={0}
      aria-valuemax={duration}
      aria-valuenow={elapsed}
      title={clock(elapsed)}
    >
      <div style={{ width: (100 * elapsed) / duration + '%' }} />
      {b.freeze > b.start && b.freeze < b.end && !b.unlocked && (
        <i
          style={{ left: ((b.freeze - b.start) / duration) * 100 + '%' }}
          title={'封榜时间 ' + stamp(b.freeze)}
        />
      )}
    </div>
  )
}
