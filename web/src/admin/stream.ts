// Each connection starts with the current revision, including after a restart.
// A burst during a GET needs only one more pass to pick up the latest state.
export function followAdmin(load: (signal: AbortSignal) => Promise<void>, expire: () => void) {
  const controller = new AbortController()
  const { signal } = controller
  let source: EventSource | undefined
  let timer: number
  let loading = false
  let queued = false

  async function refresh() {
    if (signal.aborted) return
    if (loading) {
      queued = true
      return
    }
    loading = true
    do {
      queued = false
      await load(signal)
    } while (queued && !signal.aborted)
    loading = false
  }

  function stop() {
    controller.abort()
    clearTimeout(timer)
    source?.close()
  }

  function retry() {
    source?.close()
    clearTimeout(timer)
    // A rejected handshake has no SSE payload. The GET also checks the session.
    void refresh()
    timer = globalThis.setTimeout(connect, 5000)
  }

  function connect() {
    let version: string | undefined
    try {
      source = new EventSource('/api/admin/stream')
    } catch {
      retry()
      return
    }
    timer = globalThis.setTimeout(retry, 5000)
    source.onerror = retry
    source.onmessage = ({ data }) => {
      clearTimeout(timer)
      if (version === data) return
      version = data
      void refresh()
    }
    source.addEventListener('unauthorized', () => {
      stop()
      expire()
    })
  }

  connect()
  return { refresh, stop }
}
