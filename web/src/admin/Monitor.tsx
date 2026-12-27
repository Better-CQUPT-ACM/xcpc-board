import { Activity, Clock3, Radio, RefreshCw, ScrollText, Timer } from 'lucide-react'
import { Badge } from '@/components/ui/badge'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import type { Contest } from './api'

const beijing = new Intl.DateTimeFormat('zh-CN', {
  timeZone: 'Asia/Shanghai',
  year: 'numeric',
  month: '2-digit',
  day: '2-digit',
  hour: '2-digit',
  minute: '2-digit',
  second: '2-digit',
  fractionalSecondDigits: 3,
  hourCycle: 'h23',
})

export function date(t: number, precise = false) {
  return beijing.format(t * 1000).slice(0, precise ? 19 : 16)
}

function EventTime({ at }: { at: number }) {
  return <time dateTime={new Date(at).toISOString()}>{beijing.format(at)}</time>
}

type Props = { c: Contest; once: boolean }

export function Connection({ c, once, compact }: Props & { compact?: boolean }) {
  let label: string
  let tone = 'bg-muted text-muted-foreground'
  if (c.finished) label = '已结束'
  else if (once) label = '单次同步'
  else if (c.paused) label = '已暂停'
  else if (c.live) {
    label = '已连接'
    tone = 'online bg-emerald-50 text-emerald-800 dark:bg-emerald-400/10 dark:text-emerald-300'
  } else if (c.blocked || (c.updated && !c.startsIn)) {
    label = c.blocked ? '同步受阻' : '重连中'
    tone = 'warning bg-amber-50 text-amber-800 dark:bg-amber-400/10 dark:text-amber-300'
  } else label = c.startsIn > 0 ? '开赛时连接' : '等待首次同步'

  return (
    <Badge variant="secondary" className={'connection gap-1.5 ' + tone}>
      <span aria-hidden="true" className="size-1.5 rounded-full bg-current" />
      {compact && 'Hydro '}
      {label}
    </Badge>
  )
}

export default function Monitor({ c, once }: Props) {
  const logs = c.liveLog ?? []
  return (
    <section className="hydro-monitor @container grid min-w-0 gap-4" aria-label="Hydro 长连接监控">
      <Card className="gap-4 py-5">
        <CardHeader className="gap-2 px-4 sm:px-6">
          <CardTitle className="flex flex-wrap items-center gap-2.5">
            <Activity aria-hidden="true" className="size-4.5 text-muted-foreground" />
            Hydro 长连接
            <Connection c={c} once={once} />
          </CardTitle>
          <CardDescription>按赛事累计统计，时间均为北京时间。</CardDescription>
        </CardHeader>
        <CardContent className="px-4 sm:px-6">
          <dl className="metrics grid grid-cols-2 gap-y-4 border-t pt-4 @2xl:grid-cols-[1.4fr_1fr_1fr] [&_dt]:flex [&_dt]:items-center [&_dt]:gap-1.5 [&_dt]:text-sm [&_dt]:text-muted-foreground [&_svg]:size-4 [&_dd]:mt-1.5 [&_dd]:text-xl [&_dd]:font-semibold [&_dd]:tabular-nums">
            <div className="col-span-2 @2xl:col-span-1">
              <dt>
                <Radio aria-hidden="true" />
                最近推送
              </dt>
              <dd>
                {c.lastPushAt ? (
                  <EventTime at={c.lastPushAt} />
                ) : (
                  <span className="text-sm font-normal text-muted-foreground">尚未收到提交推送</span>
                )}
              </dd>
            </div>
            <div className="@2xl:border-l @2xl:pl-6">
              <dt>
                <Timer aria-hidden="true" />
                上次同步延迟
              </dt>
              <dd>
                {c.syncDelayMs == null ? (
                  <span className="text-sm font-normal text-muted-foreground">暂无数据</span>
                ) : (
                  <>
                    {c.syncDelayMs} <span className="text-sm font-normal text-muted-foreground">ms</span>
                  </>
                )}
              </dd>
            </div>
            <div className="border-l pl-4 @2xl:pl-6">
              <dt>
                <RefreshCw aria-hidden="true" />
                成功重连次数
              </dt>
              <dd>
                {c.reconnects} <span className="text-sm font-normal text-muted-foreground">次</span>
              </dd>
            </div>
          </dl>
          <p className="mt-3 text-xs leading-5 text-muted-foreground">
            从收到该批最后一条推送到发布榜单，包含合并等待时间。
          </p>
        </CardContent>
      </Card>

      <Card className="live-log min-w-0 gap-4 overflow-hidden pt-5 pb-0">
        <CardHeader className="px-4 sm:px-6">
          <CardTitle className="flex items-center gap-2.5">
            <ScrollText aria-hidden="true" className="size-4.5 text-muted-foreground" />
            最近日志
            <Badge variant="secondary" className="tabular-nums">
              {logs.length} 条
            </Badge>
          </CardTitle>
          <CardDescription>本地保留最近 50 条，重启后可继续查看。</CardDescription>
        </CardHeader>
        <CardContent className="min-w-0 border-t px-0 [&_[data-slot=table-container]]:max-h-[60svh]">
          {logs.length ? (
            <Table aria-label="最近日志，最新在前" className="table-fixed @max-xl:block">
              <TableHeader className="sticky top-0 bg-muted @max-xl:sr-only">
                <TableRow>
                  <TableHead scope="col" className="w-64 pl-6">
                    时间（北京时间）
                  </TableHead>
                  <TableHead scope="col">事件</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody className="@max-xl:block">
                {logs.map(({ at, message }, index) => (
                  <TableRow key={index} className="@max-xl:grid @max-xl:gap-1 @max-xl:px-4 @max-xl:py-3">
                    <TableCell className="py-3 pl-6 align-top font-mono text-xs leading-5 text-muted-foreground @max-xl:p-0">
                      <EventTime at={at} />
                    </TableCell>
                    <TableCell className="py-3 pr-6 align-top leading-5 whitespace-normal [overflow-wrap:anywhere] @max-xl:p-0">
                      {message}
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          ) : (
            <p className="flex items-center justify-center gap-2 px-4 py-10 text-sm text-muted-foreground">
              <Clock3 aria-hidden="true" className="size-4" />
              暂无连接或同步记录
            </p>
          )}
        </CardContent>
      </Card>
    </section>
  )
}
