import { useState, useEffect, useRef } from 'react'
import { followBoard, refreshPolicy } from './polling'

export function useFeed<T>(endpoint: string) {
  const [data, setData] = useState<T | null>(null)
  const [error, setError] = useState('')
  const [updated, setUpdated] = useState(0)
  const [offset, setOffset] = useState(0)
  const [refresh, setRefresh] = useState(0)
  const [streaming, setStreaming] = useState(false)
  const version = useRef('')
  useEffect(() => {
    setStreaming(false)
    const clear = (message = '赛事不存在或暂未公开') => {
      version.current = ''
      setData(null)
      setError(message)
    }
    return followBoard(endpoint, async (signal) => {
      try {
        const r = await fetch(endpoint, {
          cache: 'no-cache',
          signal: AbortSignal.any([signal, AbortSignal.timeout(10000)]),
        })
        if (signal.aborted) return
        if (r.status === 404 || r.status === 403) {
          clear()
          return
        }
        if (r.status === 503) {
          const delay = Number(r.headers.get('Retry-After')) * 1000
          clear(delay ? '榜单尚未同步，正在重试' : '榜单暂未开放')
          return { delay }
        }
        if (!r.ok) throw new Error()
        const tag = r.headers.get('etag') || ''
        if (!tag || tag !== version.current) {
          const next: T = await r.json()
          if (signal.aborted) return
          version.current = tag
          setData(next)
        }
        const now = Math.floor(Date.now() / 1000)
        const serverTime = Date.parse(r.headers.get('date') || '') / 1000
        const stale = r.headers.get('X-Board-Status') === 'stale'
        setOffset(serverTime ? serverTime - now : 0)
        setUpdated(Number(r.headers.get('X-Board-Updated')) || now)
        setError(stale ? '同步中断，上次更新' : '')
        return refreshPolicy(r.headers)
      } catch {
        if (!signal.aborted) setError('暂时无法同步榜单')
        return { delay: 5000 }
      }
    }, clear, setStreaming)
  }, [endpoint, refresh])
  return { data, error, updated, offset, streaming, reload: () => setRefresh((n) => n + 1) }
}
