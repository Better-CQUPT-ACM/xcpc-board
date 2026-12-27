import { useCallback, useEffect, useState } from 'react'
import { LoaderCircle, LogOut, Moon, Sun } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { ApiError, message, request, useTask, type Api, type Session } from './api'
import Events from './Events'
import './admin.css'

function Theme() {
  const [dark, setDark] = useState(() => {
    try {
      const saved = localStorage.getItem('acm.admin.theme')
      if (saved) return saved === 'dark'
    } catch {
      /* Browser storage may be disabled. */
    }
    return matchMedia('(prefers-color-scheme: dark)').matches
  })
  useEffect(() => {
    document.documentElement.classList.toggle('dark', dark)
  }, [dark])
  const label = dark ? '切换到浅色模式' : '切换到深色模式'
  return (
    <Button
      variant="ghost"
      size="icon"
      title={label}
      aria-label={label}
      onClick={() => {
        setDark(!dark)
        try {
          localStorage.setItem('acm.admin.theme', dark ? 'light' : 'dark')
        } catch {
          /* Session only. */
        }
      }}
    >
      {dark ? <Sun /> : <Moon />}
    </Button>
  )
}

const expired = '登录已过期，请重新登录。'

export default function Admin() {
  const [session, setSession] = useState<Session | null>()
  const { busy, error, run, setError } = useTask()
  useEffect(() => {
    document.title = 'ACM 榜单管理'
    const controller = new AbortController()
    request<Session>('/session', { signal: controller.signal })
      .then((current) => {
        if (!controller.signal.aborted) setSession(current)
      })
      .catch((e) => {
        if (controller.signal.aborted) return
        if (e.status !== 401) setError(message(e))
        setSession(null)
      })
    return () => controller.abort()
  }, [setError])

  const expire = useCallback(() => {
    setSession((current) => (current === session ? null : current))
    setError(expired)
  }, [session, setError])

  const api: Api = useCallback(
    async <T,>(path: string, options?: Parameters<Api>[1]) => {
      if (!session) throw new ApiError(401, '请重新登录。')
      try {
        return await request<T>(path, options, session.csrf)
      } catch (e) {
        if (e instanceof ApiError && e.status === 401) {
          expire()
          throw new ApiError(401, expired)
        }
        throw e
      }
    },
    [session, expire],
  )

  if (!session)
    return (
      <main className="relative mx-auto grid min-h-dvh w-full max-w-6xl place-items-center px-4 py-16 sm:px-6">
        <div className="absolute top-4 right-4 sm:right-6">
          <Theme />
        </div>
        {session === undefined ? (
          <p className="flex items-center gap-2 text-sm text-muted-foreground" role="status">
            <LoaderCircle className="size-4 animate-spin" />
            正在检查登录状态…
          </p>
        ) : (
          <Card className="w-full max-w-sm">
            <CardHeader className="justify-items-center gap-3">
              <img src="/mark.svg" alt="" width="40" height="40" />
              <CardTitle>
                <h1 className="text-xl">ACM 榜单管理</h1>
              </CardTitle>
            </CardHeader>
            <CardContent>
              <form
                className="grid gap-5"
                method="post"
                onSubmit={(e) => {
                  e.preventDefault()
                  const data = Object.fromEntries(new FormData(e.currentTarget))
                  e.currentTarget.querySelector<HTMLInputElement>('input[type=password]')!.value = ''
                  void run(async () => setSession(await request<Session>('/login', { method: 'POST', data })))
                }}
              >
                <div className="grid gap-2">
                  <Label htmlFor="username">榜单管理员账号</Label>
                  <Input
                    id="username"
                    name="username"
                    autoComplete="username"
                    autoCapitalize="none"
                    spellCheck={false}
                    readOnly={busy}
                    required
                  />
                </div>
                <div className="grid gap-2">
                  <Label htmlFor="password">密码</Label>
                  <Input
                    id="password"
                    name="password"
                    type="password"
                    autoComplete="current-password"
                    readOnly={busy}
                    required
                  />
                </div>
                {error && (
                  <p className="text-sm text-destructive" role="alert">
                    {error}
                  </p>
                )}
                <Button type="submit" disabled={busy}>
                  {busy && <LoaderCircle className="animate-spin" />}
                  {busy ? '正在登录…' : '登录'}
                </Button>
              </form>
            </CardContent>
          </Card>
        )}
      </main>
    )

  return (
    <>
      <header className="border-b bg-card text-card-foreground">
        <div className="mx-auto flex h-16 w-full max-w-6xl items-center justify-between gap-3 px-4 sm:px-6">
          <a href="/admin" className="flex shrink-0 items-center gap-2 font-semibold">
            <img src="/mark.svg" alt="" width="28" height="28" />
            ACM 榜单管理
          </a>
          <div className="flex min-w-0 items-center gap-1">
            <span className="mr-2 hidden max-w-56 truncate text-sm text-muted-foreground sm:block">
              {session.username}
            </span>
            <Theme />
            <Button
              variant="ghost"
              aria-label="退出登录"
              title="退出登录"
              className="px-2"
              disabled={busy}
              onClick={() =>
                void run(async () => {
                  await api('/logout', { method: 'POST' })
                  setSession(null)
                })
              }
            >
              <LogOut />
              <span className="hidden sm:inline">退出登录</span>
            </Button>
          </div>
        </div>
      </header>
      <main className="mx-auto w-full max-w-6xl px-4 py-6 sm:px-6 sm:py-8">
        {error && (
          <p className="mb-4 rounded-md bg-destructive/10 p-3 text-sm text-destructive" role="alert">
            {error}
          </p>
        )}
        <Events api={api} expire={expire} />
      </main>
    </>
  )
}
