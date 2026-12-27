import { useState } from 'react'
import { modes, type Mode } from '../contest'

export type Session = { username: string; csrf: string }

export type Medals = { enabled: boolean; gold: number; silver: number; bronze: number }

export type Settings = {
  url: string
  title: string
  mode: Mode
  medals: Medals
  public: boolean
  paused: boolean
}
export type Roster = { rows: number; matched: number }
export type Contest = Settings & {
  id: string
  name: string
  start: number
  end: number
  freeze: number
  unlocked: boolean
  players: number
  problems: number
  updated: number
  finished: boolean
  startsIn: number
  blocked: boolean
  syncing: boolean
  live: boolean
  lastPushAt: number
  syncDelayMs: number | null
  reconnects: number
  liveLog?: { at: number; message: string }[]
  error: string
  roster: Roster | null
}
export type Catalog = { events: Contest[]; origin: string; once: boolean }
export type Preview = Roster & {
  samples: { displayName: string; name: string; members?: string[]; group?: string; starred?: boolean }[]
}

export class ApiError extends Error {
  constructor(
    readonly status: number,
    message: string,
  ) {
    super(message)
  }
}

type Options = {
  method?: 'POST' | 'PUT' | 'DELETE'
  data?: object
  signal?: AbortSignal
}
export type Api = <T>(path: string, options?: Options) => Promise<T>

export async function request<T>(path: string, { method, data, signal }: Options = {}, csrf?: string): Promise<T> {
  const headers = new Headers()
  if (method && csrf) headers.set('X-CSRF-Token', csrf)
  const upload = data instanceof FormData
  if (method && !upload) headers.set('Content-Type', 'application/json')
  const res = await fetch('/api/admin' + path, {
    method,
    signal,
    headers,
    cache: 'no-store',
    redirect: 'error',
    body: upload ? data : JSON.stringify(data),
  })
  if (!res.ok) {
    const error = await res.json().catch(() => null)
    throw new ApiError(res.status, error?.error || '请求未完成，请稍后重试。')
  }
  if (res.status === 204) return undefined as T
  if (path.startsWith('/roster-template')) return (await res.blob()) as T
  return res.json()
}

export function message(error: unknown) {
  return error instanceof ApiError ? error.message : '无法连接到榜单服务，请检查网络后重试。'
}

export function useTask() {
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  async function run(task: () => Promise<void>) {
    if (busy) return
    setBusy(true)
    setError('')
    try {
      await task()
    } catch (e) {
      setError(message(e))
    } finally {
      setBusy(false)
    }
  }
  return { busy, error, setError, run }
}

export async function downloadTemplate(api: Api, mode: Mode) {
  const blob = await api<Blob>('/roster-template?mode=' + mode)
  const link = document.createElement('a')
  link.href = URL.createObjectURL(blob)
  link.download = modes[mode].participant + '名单模板.xlsx'
  link.click()
  window.setTimeout(() => URL.revokeObjectURL(link.href), 1000)
}
