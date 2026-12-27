// A browser timeout cannot represent more than about 24 days. Split long
// waits locally so a distant contest never causes a request before its start.
export function scheduleRefresh(delay: number, task: () => void) {
  const deadline = Date.now() + delay
  let timer: number
  function tick() {
    const remaining = deadline - Date.now()
    if (remaining > 0) timer = globalThis.setTimeout(tick, Math.min(remaining, 2147483647))
    else task()
  }
  tick()
  return () => clearTimeout(timer)
}

type Revision = { tag: string; stale: boolean }
type Snapshot = { delay: number; revision?: Revision }

export function refreshPolicy(headers: Headers): Snapshot {
  if (headers.get('X-Board-Stream') === '1') {
    const tag = headers.get('etag') || ''
    const stale = headers.get('X-Board-Status') === 'stale'
    return { delay: 5000, revision: { tag, stale } }
  }
  const startsIn = Number(headers.get('X-Starts-In'))
  return { delay: startsIn > 0 ? (startsIn + 1) * 1000 : 0 }
}

// Subscribe after the first GET. The initial SSE message covers changes that
// occurred while opening the connection. Only one snapshot GET runs at a time.
export function followBoard(
  endpoint: string,
  load: (signal: AbortSignal) => Promise<Snapshot | undefined>,
  hidden: () => void,
  connected?: (online: boolean) => void,
) {
  const controller = new AbortController()
  const { signal } = controller
  let source: EventSource | undefined
  let cancel: (() => void) | undefined
  let current: Snapshot
  let pending: Revision | 'idle' | undefined
  let loading = false

  function close() {
    cancel?.()
    source?.close()
    source = undefined
  }

  function stop() {
    controller.abort()
    close()
  }

  function fallback() {
    close()
    connected?.(false)
    cancel = scheduleRefresh(current.delay || 5000, refresh)
  }

  function monitor(delay = 35000) {
    cancel?.()
    // Heartbeats arrive every 15s. Also recover from a silent buffering proxy.
    cancel = scheduleRefresh(delay, fallback)
  }

  function subscribe() {
    try {
      source = new EventSource(endpoint + '/stream')
    } catch {
      fallback()
      return
    }
    monitor(Math.min(current.delay || 5000, 10000))
    source.onerror = fallback
    source.onmessage = ({ data }) => {
      try {
        const next = JSON.parse(data)
        if (typeof next.tag !== 'string' || typeof next.stale !== 'boolean') return fallback()
        connected?.(true)
        monitor()
        pending = next
        check()
      } catch {
        fallback()
      }
    }
    source.addEventListener('hidden', () => {
      stop()
      connected?.(false)
      hidden()
    })
    source.addEventListener('idle', () => {
      close()
      connected?.(false)
      pending = 'idle'
      check()
    })
  }

  function check() {
    if (loading || !pending) return
    const next = pending
    pending = undefined
    if (next === 'idle' || next.tag !== current.revision?.tag || next.stale !== current.revision.stale) refresh()
  }

  async function refresh() {
    if (loading || signal.aborted) return
    loading = true
    const snapshot = await load(signal)
    loading = false
    if (signal.aborted) return
    if (!snapshot || !snapshot.revision) {
      close()
      connected?.(false)
      pending = undefined
      if (snapshot?.delay) cancel = scheduleRefresh(snapshot.delay, refresh)
      return
    }
    current = snapshot
    check()
    if (loading || source) return
    if (typeof EventSource === 'undefined') fallback()
    else subscribe()
  }

  refresh()
  return stop
}
