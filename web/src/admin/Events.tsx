import { createElement, useEffect, useRef, useState, type ReactNode } from 'react'
import {
  Activity,
  ArrowLeft,
  ArrowUpRight,
  CalendarDays,
  Check,
  Copy,
  Download,
  Ellipsis,
  ExternalLink,
  Eye,
  EyeOff,
  LayoutDashboard,
  Link2,
  ListChecks,
  Pause,
  Pencil,
  Play,
  Plus,
  RefreshCw,
  Trash2,
  Upload,
  UserRound,
  UsersRound,
} from 'lucide-react'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { Input } from '@/components/ui/input'
import { Progress } from '@/components/ui/progress'
import { timeline } from '../board'
import { ApiError, downloadTemplate, message, useTask, type Api, type Catalog, type Contest } from './api'
import Editor, { settings, type Panel } from './Editor'
import Monitor, { Connection, date } from './Monitor'
import { modes, rosterStatus, type Mode } from '../contest'
import { followAdmin } from './stream'

const route = /^\/admin\/events\/([\w-]+)(?:\/(monitor|roster))?$/.exec(location.pathname)
const id = route?.[1]
const section = route?.[2] ?? ''
const endpoint = id ? '/events/' + id : '/events'
const readEndpoint = id && section !== 'monitor' ? endpoint + '?summary=1' : endpoint
const participantIcons = { individual: UserRound, team: UsersRound }
const pages = (mode: Mode = 'individual') => [
  { path: '', title: '赛事概览', icon: LayoutDashboard },
  { path: 'monitor', title: '连接监控', icon: Activity },
  { path: 'roster', title: modes[mode].participant + '名单', icon: participantIcons[mode] },
]
const eventURL = (c: Contest, path = '') => '/admin/events/' + c.id + (path ? '/' + path : '')

function Schedule({ c }: { c: Contest }) {
  const start = date(c.start),
    end = date(c.end)
  return (
    <p className="flex items-center gap-2 text-sm text-muted-foreground">
      <CalendarDays />
      {c.start && c.end
        ? start + ' 至 ' + (start.slice(0, 10) === end.slice(0, 10) ? end.slice(-5) : end)
        : '赛程待同步'}
    </p>
  )
}

function Status({ c }: { c: Contest }) {
  const labels = {
    PENDING: '未开始',
    RUNNING: '进行中',
    FROZEN: '封榜中',
    FINISHED: c.freeze && c.unlocked ? '已结束，已解榜' : '已结束',
    FINISHED_FROZEN: '已结束，仍在封榜',
  }
  return (
    <div className="flex flex-wrap items-center gap-2">
      <Badge variant="secondary">{c.updated ? labels[timeline(c, Date.now() / 1000).phase] : '等待同步'}</Badge>
      <Badge variant="outline">{modes[c.mode].label}</Badge>
      <Badge variant="outline" className="text-muted-foreground">
        {c.public ? <Eye /> : <EyeOff />}
        {c.public ? '已公开' : '已隐藏'}
      </Badge>
      {c.error && <Badge variant="destructive">同步失败</Badge>}
    </div>
  )
}

function BoardLink({ c, children }: { c: Contest; children?: ReactNode }) {
  const input = useRef<HTMLInputElement>(null)
  const [hint, setHint] = useState('')
  const link = location.origin + '/board/' + c.id
  useEffect(() => {
    if (!hint) return
    const t = window.setTimeout(() => setHint(''), 2400)
    return () => clearTimeout(t)
  }, [hint])
  async function copy() {
    try {
      await navigator.clipboard.writeText(link)
      setHint('已复制')
    } catch {
      input.current?.select()
      setHint('请手动复制')
    }
  }
  return (
    <div className="grid min-w-0 gap-3">
      <Input
        ref={input}
        aria-label="公开链接"
        value={link}
        readOnly
        onFocus={(e) => e.target.select()}
        className="bg-muted/50"
      />
      <div className="flex flex-wrap gap-2">
        <Button variant="outline" size="sm" aria-live="polite" onClick={copy}>
          {hint === '已复制' ? <Check /> : <Copy />}
          {hint || '复制链接'}
        </Button>
        {c.public && (
          <Button asChild variant="outline" size="sm">
            <a href={link} target="_blank" rel="noopener noreferrer">
              <ExternalLink />
              打开榜单
            </a>
          </Button>
        )}
        {children}
      </div>
    </div>
  )
}

function EventList({ catalog, create }: { catalog: Catalog; create: () => void }) {
  return (
    <>
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h1>赛事列表</h1>
        <div className="flex items-center gap-2">
          <Button asChild variant="outline" size="sm">
            <a href="/" target="_blank" rel="noopener noreferrer">
              <ExternalLink className="hidden sm:block" />
              查看首页
            </a>
          </Button>
          <Button size="sm" onClick={create}>
            <Plus className="hidden min-[360px]:block" />
            新建赛事
          </Button>
        </div>
      </div>
      {catalog.events.length ? (
        <div className="grid grid-cols-1 gap-5 md:grid-cols-2">
          {catalog.events.map((c) => (
            <Card key={c.id} className="min-w-0 gap-4 py-5">
              <CardHeader className="gap-3 px-4 sm:px-6">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <Status c={c} />
                  <a href={eventURL(c, 'monitor')} aria-label={c.name + ' 的连接监控'}>
                    <Connection c={c} once={catalog.once} compact />
                  </a>
                </div>
                <a className="group grid gap-2 rounded-md" href={eventURL(c)}>
                  <h2 className="flex items-start justify-between gap-2 text-balance group-hover:underline">
                    {c.name}
                    <ArrowUpRight className="mt-1 text-muted-foreground" />
                  </h2>
                  <Schedule c={c} />
                </a>
              </CardHeader>
              <CardContent className="mt-auto grid min-w-0 gap-4 px-4 sm:px-6">
                <div className="flex flex-wrap items-center gap-x-4 gap-y-1 border-b pb-4 text-sm">
                  <span className="flex items-center gap-1.5">
                    {createElement(participantIcons[c.mode])}
                    {c.players} {modes[c.mode].unit}
                  </span>
                  <span className="flex items-center gap-1.5">
                    <ListChecks />
                    {c.problems} 题
                  </span>
                  <span className="ml-auto text-xs text-muted-foreground">
                    {c.updated ? date(c.updated, true) + ' 更新' : '尚未同步'}
                  </span>
                </div>
                <BoardLink c={c}>
                  <Button asChild variant="ghost" size="sm">
                    <a href={eventURL(c)}>管理赛事</a>
                  </Button>
                </BoardLink>
              </CardContent>
            </Card>
          ))}
        </div>
      ) : (
        <Card className="items-center gap-3 px-4 py-16 text-center">
          <CalendarDays className="size-8 text-muted-foreground" />
          <h2>暂无赛事</h2>
          <p className="text-muted-foreground">点击“新建赛事”，粘贴 Hydro 比赛链接即可添加。</p>
        </Card>
      )}
    </>
  )
}

type Props = {
  api: Api
  c: Contest
  once: boolean
  open: (panel: Panel) => void
  saved: (contest: Contest) => void
}

function Overview({ api, c, once, saved }: Props) {
  const { busy, run, error } = useTask()
  function toggle(key: 'public' | 'paused') {
    void run(async () =>
      saved(
        await api<Contest>(endpoint, {
          method: 'PUT',
          data: { ...settings(c), [key]: !c[key] },
        }),
      ),
    )
  }
  return (
    <>
      {error && (
        <p role="alert" className="text-destructive">
          {error}
        </p>
      )}
      <div className="grid grid-cols-1 gap-5 lg:grid-cols-[1.2fr_1fr]">
        <Card className="gap-5 py-5">
          <CardHeader className="px-4 sm:px-6">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <CardTitle className="flex items-center gap-2">
                <Activity />
                榜单同步
              </CardTitle>
              <a href={eventURL(c, 'monitor')} aria-label="查看 Hydro 连接监控">
                <Connection c={c} once={once} compact />
              </a>
            </div>
            <CardDescription>
              {c.updated ? '上次成功同步于 ' + date(c.updated, true) + '（北京时间）' : '等待首次同步'}
            </CardDescription>
          </CardHeader>
          <CardContent className="grid gap-5 px-4 sm:px-6">
            {c.freeze > 0 && !c.unlocked && (
              <p className="rounded-lg bg-sky-50 px-4 py-3 leading-relaxed text-sky-900 dark:bg-sky-400/10 dark:text-sky-200">
                {c.finished
                  ? '请先在 Hydro 解榜，再点“立即同步”。同步成功后，已打开的大屏会自动更新。'
                  : `封榜时间为 ${date(c.freeze, true)}（北京时间），此后的提交逐条显示为 Frozen，隐藏语言和用时。`}
              </p>
            )}
            <dl className="grid grid-cols-2 divide-x rounded-lg bg-muted/60 py-3 [&_div]:px-4 [&_dt]:text-sm [&_dt]:text-muted-foreground [&_dd]:mt-1 [&_dd]:text-xl [&_dd]:font-semibold">
              <div>
                <dt>参赛{modes[c.mode].participant}</dt>
                <dd>{c.players}</dd>
              </div>
              <div>
                <dt>题目数量</dt>
                <dd>{c.problems}</dd>
              </div>
            </dl>
            <div className="flex flex-wrap gap-2">
              <Button
                disabled={busy || c.syncing}
                onClick={() =>
                  void run(async () => saved(await api<Contest>(endpoint + '/sync', { method: 'POST' })))
                }
              >
                <RefreshCw className={c.syncing ? 'animate-spin' : ''} />
                {c.syncing ? '同步中…' : '立即同步'}
              </Button>
              {!once && !c.finished && (
                <Button variant="outline" disabled={busy} onClick={() => toggle('paused')}>
                  {c.paused ? <Play /> : <Pause />}
                  {c.paused ? '恢复自动同步' : '暂停自动同步'}
                </Button>
              )}
            </div>
          </CardContent>
        </Card>
        <Card className="min-w-0 gap-5 py-5">
          <CardHeader className="px-4 sm:px-6">
            <CardTitle className="flex items-center gap-2">
              <Link2 />
              公开榜单
            </CardTitle>
            <CardDescription>
              {!c.public
                ? '首页不显示此赛事，原链接也无法查看榜单。'
                : c.updated
                  ? '赛事已列入首页，任何人都可查看榜单。'
                  : '首次同步成功后，赛事将列入首页。'}
            </CardDescription>
          </CardHeader>
          <CardContent className="grid gap-4 px-4 sm:px-6">
            <div className="text-sm">
              <span className="font-medium">正式榜奖牌</span>
              <span className="ml-3 text-muted-foreground">
                {c.medals.enabled
                  ? `金 ${c.medals.gold}% · 银 ${c.medals.silver}% · 铜 ${c.medals.bronze}%`
                  : '未启用'}
              </span>
            </div>
            <BoardLink c={c}>
              <Button variant="ghost" size="sm" disabled={busy} onClick={() => toggle('public')}>
                {c.public ? <EyeOff /> : <Eye />}
                {c.public ? '隐藏榜单' : '公开榜单'}
              </Button>
            </BoardLink>
          </CardContent>
        </Card>
      </div>
    </>
  )
}

function Roster({ api, c, open }: Props) {
  const { busy, run, error } = useTask()
  const roster = c.roster && rosterStatus(c.roster, c)
  return (
    <Card className="gap-5 py-5">
      <CardHeader className="px-4 sm:px-6">
        <CardTitle className="flex items-center gap-2">
          {createElement(participantIcons[c.mode])}
          {modes[c.mode].participant}名单
        </CardTitle>
        <CardDescription>
          {c.mode === 'team'
            ? '每名队员一行，相同账户自动归为一队。主榜显示队名，点击队名可查看队员。打星队伍不参加正式排名和评奖。'
            : '按比赛账号匹配选手，匹配后显示姓名和 Hydro 显示名。'}
          选填“榜单分组”后，观众可按“新生”“高年级”等分组筛选榜单。
        </CardDescription>
      </CardHeader>
      <CardContent className="grid gap-5 px-4 sm:px-6">
        <div className="grid gap-3 rounded-lg bg-muted/60 p-4">
          {c.roster && roster ? (
            <>
              <p className="font-medium">{roster.summary}</p>
              <Progress aria-label="名单匹配进度" value={Math.round((100 * c.roster.matched) / c.roster.rows)} />
              {roster.hint && <p className="text-muted-foreground">{roster.hint}</p>}
            </>
          ) : (
            <p>
              {c.startsIn > 0 ? '可在赛前导入名单，开赛后自动匹配。' : '尚未导入名单，榜单仅显示 Hydro 显示名。'}
            </p>
          )}
        </div>
        {error && (
          <p role="alert" className="text-destructive">
            {error}
          </p>
        )}
        <div className="flex flex-wrap gap-2">
          <Button disabled={busy} onClick={() => open('upload')}>
            <Upload />
            {c.roster ? '更换名单' : '导入名单'}
          </Button>
          <Button variant="outline" disabled={busy} onClick={() => void run(() => downloadTemplate(api, c.mode))}>
            <Download />
            下载模板
          </Button>
          {c.roster && (
            <Button
              variant="ghost"
              className="text-destructive hover:text-destructive"
              disabled={busy}
              onClick={() => open('remove')}
            >
              <Trash2 />
              移除名单
            </Button>
          )}
        </div>
      </CardContent>
    </Card>
  )
}

function Detail(props: Props) {
  const { c, once, open } = props
  return (
    <>
      <div className="flex flex-wrap items-center justify-between gap-2">
        <Button asChild variant="ghost" size="sm" className="-ml-2 text-muted-foreground">
          <a href="/admin">
            <ArrowLeft />
            返回赛事列表
          </a>
        </Button>
        <div className="flex gap-2">
          <Button variant="outline" size="sm" onClick={() => open('edit')}>
            <Pencil />
            编辑赛事
          </Button>
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <Button variant="outline" size="icon-sm" aria-label="更多赛事操作">
                <Ellipsis />
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end">
              <DropdownMenuItem asChild>
                <a href={c.url} target="_blank" rel="noopener noreferrer">
                  <ExternalLink />在 Hydro 中查看
                </a>
              </DropdownMenuItem>
              <DropdownMenuSeparator />
              <DropdownMenuItem variant="destructive" onSelect={() => open('delete')}>
                <Trash2 />
                删除赛事
              </DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenu>
        </div>
      </div>
      <div className="grid gap-2.5">
        <div className="flex flex-wrap items-center gap-x-3 gap-y-2">
          <h1 className="text-xl leading-snug text-balance sm:text-2xl">{c.name}</h1>
          <Status c={c} />
        </div>
        <Schedule c={c} />
      </div>
      <nav aria-label="赛事管理" className="flex items-center gap-1 border-b sm:gap-4">
        {pages(c.mode).map(({ path, title, icon: Icon }) => (
          <Button
            key={path}
            asChild
            variant="ghost"
            className="h-10 min-w-0 flex-1 rounded-none border-b-2 border-transparent text-muted-foreground transition-colors hover:bg-muted/60 aria-[current=page]:border-primary aria-[current=page]:text-foreground max-sm:gap-1 max-sm:has-[>svg]:px-0 max-sm:text-[13px] sm:flex-none"
          >
            <a aria-current={section === path ? 'page' : undefined} href={eventURL(c, path)}>
              <Icon />
              {title}
            </a>
          </Button>
        ))}
      </nav>
      {c.error && (
        <p role="alert" className="rounded-lg bg-destructive/10 px-4 py-3 text-destructive">
          {c.error}
        </p>
      )}
      {section === 'monitor' ? (
        <Monitor c={c} once={once} />
      ) : section === 'roster' ? (
        <Roster {...props} />
      ) : (
        <Overview {...props} />
      )}
    </>
  )
}

export default function Events({ api, expire }: { api: Api; expire: () => void }) {
  const [catalog, setCatalog] = useState<Catalog>()
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  const [panel, setPanel] = useState<Panel>()
  const reload = useRef<() => void>(() => {})
  const contest = id ? catalog?.events[0] : undefined
  useEffect(() => {
    let index: Catalog | undefined
    const stream = followAdmin(async (signal) => {
      try {
        if (!id || !index) index = await api<Catalog>('/events', { signal })
        const events = id ? [await api<Contest>(readEndpoint, { signal })] : index.events
        if (signal.aborted) return
        setCatalog({ ...index, events })
        setError('')
      } catch (e) {
        if (signal.aborted) return
        if (e instanceof ApiError && e.status === 404 && index) {
          setCatalog({ ...index, events: [] })
          setPanel(undefined)
          setError('')
        } else setError(message(e))
      }
    }, expire)
    reload.current = stream.refresh
    return stream.stop
  }, [api, expire])
  useEffect(() => {
    const page = pages(contest?.mode).find((p) => p.path === section)
    document.title = (contest ? page?.title + ' · ' + contest.name : '赛事列表') + ' - ACM 榜单管理'
    return () => {
      document.title = 'ACM 榜单管理'
    }
  }, [contest?.name, contest?.mode])
  useEffect(() => {
    if (!notice) return
    const t = window.setTimeout(() => setNotice(''), 4000)
    return () => clearTimeout(t)
  }, [notice])

  function saved(c: Contest, text = '') {
    setPanel(undefined)
    setNotice(text)
    setCatalog((prev) => prev && { ...prev, events: [c] })
    reload.current()
  }
  return (
    <div className="grid min-w-0 grid-cols-1 gap-5 sm:gap-6">
      {error && (
        <div
          className="flex items-center justify-between gap-3 rounded-lg border border-destructive/30 p-3"
          role="alert"
        >
          <span className="text-destructive">{error}</span>
          <Button variant="outline" onClick={() => reload.current()}>
            重新加载
          </Button>
        </div>
      )}
      {notice && (
        <p className="rounded-lg bg-muted px-4 py-3" role="status">
          {notice}
        </p>
      )}
      {catalog?.once && (
        <p className="rounded-lg bg-muted px-4 py-3">单次同步模式下，请在赛事概览中点击“立即同步”更新榜单。</p>
      )}
      {!catalog && !error && (
        <p className="text-muted-foreground" role="status">
          正在读取赛事信息…
        </p>
      )}
      {catalog &&
        (!id ? (
          <EventList catalog={catalog} create={() => setPanel('create')} />
        ) : contest ? (
          <Detail api={api} c={contest} once={catalog.once} open={setPanel} saved={saved} />
        ) : (
          <Card className="items-center px-4 py-14">
            <h2>赛事不存在或已删除</h2>
            <Button variant="outline" asChild>
              <a href="/admin">
                <ArrowLeft />
                返回赛事列表
              </a>
            </Button>
          </Card>
        ))}
      {catalog && panel && (
        <Editor
          key={panel === 'upload' ? contest?.mode : panel}
          api={api}
          panel={panel}
          origin={catalog.origin}
          once={catalog.once}
          contest={contest}
          close={() => setPanel(undefined)}
          saved={saved}
        />
      )}
    </div>
  )
}
