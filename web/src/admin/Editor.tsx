import { useEffect, useRef, useState } from 'react'
import { Download, FileSpreadsheet, LoaderCircle, Upload } from 'lucide-react'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { cn } from '@/lib/utils'
import { downloadTemplate, useTask, type Api, type Contest, type Medals, type Preview, type Settings } from './api'
import { modes, rosterStatus } from '../contest'

export type Panel = 'create' | 'edit' | 'delete' | 'upload' | 'remove'

export function settings(c: Contest): Settings {
  const { url, title, mode, medals, public: visible, paused } = c
  return { url, title, mode, medals, public: visible, paused }
}

const defaultMedals = { enabled: true, gold: 10, silver: 20, bronze: 30 }
const medalFields = [['gold', '金牌'], ['silver', '银牌'], ['bronze', '铜牌']] as const

function MedalFields({ initial }: { initial: Medals }) {
  const [enabled, setEnabled] = useState(initial.enabled)
  return (
    <div className="grid min-w-0 gap-3">
      <div className="flex items-center gap-2">
        <Checkbox id="medals" name="medals" checked={enabled} onCheckedChange={v => setEnabled(v === true)} />
        <Label htmlFor="medals">正式榜显示奖牌</Label>
      </div>
      <fieldset hidden={!enabled} disabled={!enabled} className="min-w-0 space-y-2">
        <div className="grid grid-cols-3 gap-3">
          {medalFields.map(([key, label]) => (
            <div key={key} className="grid min-w-0 gap-1.5">
              <Label htmlFor={key}>{label}（%）</Label>
              <Input id={key} name={key} type="number" inputMode="decimal" min="0" max="100"
                step="0.01" required defaultValue={initial[key]} />
            </div>
          ))}
        </div>
        <p className="text-xs leading-5 text-muted-foreground">
          仅计入至少通过一题的正式选手或队伍，打星不占名额。各项单独填写，合计不超过 100%。按累计比例向上取整，并列同奖。
        </p>
      </fieldset>
    </div>
  )
}

type Props = {
  panel: Panel
  api: Api
  contest?: Contest
  origin: string
  once: boolean
  close: () => void
  saved: (contest: Contest, notice: string) => void
}

export default function Editor({ panel, api, contest, origin, once, close, saved }: Props) {
  const trigger = useRef<HTMLElement>(null)
  const request = useRef<AbortController>(null)
  const { busy, error, setError, run } = useTask()
  const [file, setFile] = useState<File>()
  const [preview, setPreview] = useState<Preview>()
  const [drag, setDrag] = useState(false)
  const endpoint = contest ? '/events/' + contest.id : '/events'
  const removing = panel === 'delete' || panel === 'remove'
  const manual = once || contest?.finished
  const uploading = panel === 'upload'
  const status = preview && rosterStatus(preview, contest)
  const mode = contest?.mode ?? 'individual'
  const medals = contest?.medals ?? defaultMedals
  const team = mode === 'team'
  const rosterName = modes[mode].participant + '名单'

  useEffect(() => {
    const controller = new AbortController()
    request.current = controller
    return () => controller.abort()
  }, [])

  function choose(files: FileList | null) {
    if (busy || !files?.length) return
    setFile(undefined)
    setPreview(undefined)
    const f = files[0]
    if (files.length !== 1 || !/\.xlsx$/i.test(f.name)) return setError('请选择一个 XLSX 文件。')
    if (!f.size) return setError('文件为空，请重新选择。')
    if (f.size > 5 * 1024 * 1024) return setError('文件不能超过 5 MB。')
    setError('')
    setFile(f)
  }
  async function submit(fields: FormData) {
    const signal = request.current?.signal
    if (panel === 'delete') {
      // The deletion event can unmount this editor before the response arrives.
      await api(endpoint, { method: 'DELETE' })
      location.replace('/admin')
    } else if (panel === 'remove') {
      saved(await api<Contest>(endpoint + '/roster', { method: 'DELETE', signal }), rosterName + '已移除。')
    } else if (uploading) {
      if (!file) return
      const data = new FormData()
      data.set('file', file)
      if (preview) {
        saved(await api<Contest>(endpoint + '/roster', { method: 'PUT', data, signal }), rosterName + '已更新。')
      } else {
        setPreview(await api<Preview>(endpoint + '/roster/preview', { method: 'POST', data, signal }))
      }
    } else {
      const data: Settings = {
        url: contest?.url ?? String(fields.get('url')).trim(),
        title: String(fields.get('title')).trim(),
        mode: (fields.get('mode') ?? mode) === 'team' ? 'team' : 'individual',
        medals: fields.has('medals')
          ? { enabled: true, gold: Number(fields.get('gold')), silver: Number(fields.get('silver')), bronze: Number(fields.get('bronze')) }
          : { ...medals, enabled: false },
        public: fields.has('public'),
        paused: manual ? !!contest?.paused : !fields.has('auto'),
      }
      const result = await api<Contest>(endpoint, { method: contest ? 'PUT' : 'POST', data, signal })
      if (signal?.aborted) return
      if (contest) saved(result, '赛事设置已保存。')
      else location.assign('/admin/events/' + result.id)
    }
  }
  const [heading, action] = {
    create: ['新建赛事', '创建赛事'],
    edit: ['编辑赛事', '保存修改'],
    delete: ['删除赛事', '确认删除'],
    remove: ['移除' + rosterName, '确认移除'],
    upload: [
      (contest?.roster ? '更换' : '导入') + rosterName,
      !preview ? '预览名单' : contest?.roster ? '确认更换' : '确认导入',
    ],
  }[panel]

  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open && !busy) close()
      }}
    >
      <DialogContent
        showCloseButton={!busy}
        className="max-h-[90dvh] overflow-y-auto bg-card text-card-foreground sm:max-w-lg"
        onOpenAutoFocus={() => {
          if (document.activeElement instanceof HTMLElement) trigger.current = document.activeElement
        }}
        onCloseAutoFocus={(event) => {
          event.preventDefault()
          trigger.current?.focus()
        }}
      >
        <DialogHeader className="pr-6 text-left">
          <DialogTitle>{heading}</DialogTitle>
          <DialogDescription
            className={cn('text-sm leading-relaxed wrap-anywhere', !removing && !uploading && 'sr-only')}
          >
            {panel === 'delete' ? (
              <>
                将删除“{contest?.name}”的本地榜单和{rosterName}，公开链接将失效。删除后无法恢复，不影响 Hydro
                上的比赛。
              </>
            ) : panel === 'remove' ? (
              '移除后，榜单只显示 Hydro 显示名。'
            ) : uploading ? (
              <>
                {team
                  ? '每名队员一行，每行填写全队共用的 Hydro 账户。同一账户自动归为一队，至少填一次“队名”。任一行“是否打星”选“是”则整队打星，否则沿用 Hydro。'
                  : '首张工作表须包含“比赛账号”和“姓名”。账号列也可写成“账号”或“账户”。'}
                可选填“榜单分组”，每个账号限一个公开分组，最多 32 个字符。
              </>
            ) : (
              '设置赛事类型、榜单标题和公开范围。'
            )}
          </DialogDescription>
        </DialogHeader>
        <form
          className="grid min-w-0 gap-5"
          onSubmit={(e) => {
            e.preventDefault()
            const fields = new FormData(e.currentTarget)
            void run(() => submit(fields))
          }}
        >
          {uploading && (
            <div className="grid min-w-0 gap-4">
              <Label
                htmlFor="roster-file"
                className={cn(
                  'flex min-w-0 cursor-pointer flex-col justify-center gap-2 rounded-lg border border-dashed p-6 text-center transition-colors hover:bg-muted/60 focus-within:ring-2 focus-within:ring-ring',
                  drag && 'border-primary bg-muted',
                  busy && 'cursor-wait opacity-60',
                )}
                onDragOver={(e) => {
                  e.preventDefault()
                  if (!busy) setDrag(true)
                }}
                onDragLeave={() => setDrag(false)}
                onDrop={(e) => {
                  e.preventDefault()
                  setDrag(false)
                  choose(e.dataTransfer.files)
                }}
              >
                <input
                  id="roster-file"
                  className="sr-only"
                  type="file"
                  accept=".xlsx"
                  disabled={busy}
                  aria-label="选择名单文件"
                  onChange={(e) => {
                    choose(e.target.files)
                    e.target.value = ''
                  }}
                />
                {file ? (
                  <FileSpreadsheet className="size-6" />
                ) : (
                  <Upload className="size-6 text-muted-foreground" />
                )}
                <span className="max-w-full leading-5 wrap-anywhere">
                  {file?.name ?? '选择名单文件或拖到此处'}
                </span>
                <span className="text-xs font-normal text-muted-foreground">
                  {file ? '重新选择文件' : 'XLSX 格式，不超过 5 MB'}
                </span>
              </Label>
              <div className="flex flex-wrap items-center justify-between gap-2">
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  disabled={busy}
                  onClick={() => void run(() => downloadTemplate(api, mode))}
                >
                  <Download />
                  下载模板
                </Button>
                {status && (
                  <Badge variant="secondary" role="status">
                    {status.summary}
                  </Badge>
                )}
              </div>
              {preview && (
                <>
                  {preview.samples?.length > 0 && (
                    <div className="overflow-hidden rounded-lg border">
                      <Table className="table-fixed">
                        <TableHeader className="bg-muted/60">
                          <TableRow>
                            <TableHead className="px-3">{modes[mode].name}</TableHead>
                            {team && <TableHead className="px-3">队员</TableHead>}
                            <TableHead className="px-3">Hydro 显示名</TableHead>
                          </TableRow>
                        </TableHeader>
                        <TableBody>
                          {preview.samples.map((sample, i) => (
                            <TableRow key={i}>
                              <TableCell className="px-3 wrap-anywhere whitespace-normal">
                                {sample.name}
                                {sample.starred && <Badge variant="outline" className="ml-1">打星</Badge>}
                                {sample.group && (
                                  <Badge variant="secondary" className="mt-1 block max-w-full whitespace-normal">
                                    <span className="sr-only">榜单分组</span>
                                    {sample.group}
                                  </Badge>
                                )}
                              </TableCell>
                              {team && (
                                <TableCell className="px-3 wrap-anywhere whitespace-normal">
                                  {sample.members?.join('、') || '—'}
                                </TableCell>
                              )}
                              <TableCell className="px-3 wrap-anywhere whitespace-normal">
                                {sample.displayName}
                              </TableCell>
                            </TableRow>
                          ))}
                        </TableBody>
                      </Table>
                    </div>
                  )}
                  {status?.hint && (
                    <p className="rounded-md bg-muted p-3 text-sm">可先导入名单。{status.hint}</p>
                  )}
                  <p className="text-sm text-muted-foreground">
                    {contest?.roster && '导入后将覆盖原名单。'}
                    {team
                      ? '主榜显示队名，点击队名可查看队员。已填写的队员姓名、Hydro 显示名和榜单分组都会公开。'
                      : '匹配后，公开榜单会显示姓名、Hydro 显示名和已填的榜单分组。'}
                  </p>
                </>
              )}
            </div>
          )}
          {!uploading && !removing && (
            <fieldset className="grid min-w-0 gap-5" disabled={busy}>
              <div className="grid min-w-0 gap-2">
                <Label htmlFor="contest-url">Hydro 比赛链接</Label>
                <Input
                  id="contest-url"
                  name="url"
                  required
                  type="url"
                  defaultValue={contest?.url}
                  readOnly={!!contest}
                  className="read-only:bg-muted read-only:text-muted-foreground"
                  spellCheck={false}
                  placeholder={(origin || 'https://example.com') + '/contest/…'}
                />
                <p className="text-xs leading-5 wrap-anywhere text-muted-foreground">
                  {contest ? '赛事创建后无法修改比赛链接。' : <>请粘贴 {origin} 的比赛链接或普通榜单链接。</>}
                </p>
              </div>
              <div className="grid min-w-0 gap-2">
                <Label htmlFor="contest-title">榜单标题</Label>
                <Input
                  id="contest-title"
                  name="title"
                  defaultValue={contest?.title}
                  maxLength={128}
                  placeholder="留空时使用 Hydro 上的比赛名称"
                />
              </div>
              <fieldset disabled={!!contest?.roster} className="grid min-w-0 gap-2">
                <legend className="mb-2 font-medium">赛事类型</legend>
                <div className="grid grid-cols-2 gap-3">
                  {Object.entries(modes).map(([value, { label }]) => (
                    <label
                      key={value}
                      className="flex cursor-pointer items-center gap-2 rounded-md border border-input px-3 py-2 has-checked:border-primary has-checked:bg-muted has-disabled:cursor-not-allowed"
                    >
                      <input
                        type="radio"
                        className="accent-primary"
                        name="mode"
                        value={value}
                        defaultChecked={mode === value}
                      />
                      {label}
                    </label>
                  ))}
                </div>
                <p className="text-xs leading-5 text-muted-foreground">
                  {contest?.roster
                    ? '如需切换赛事类型，请先移除现有名单。'
                    : '单人赛每人一个比赛账号，多人赛每队共用一个比赛账号。'}
                </p>
              </fieldset>
              <MedalFields initial={medals} />
              <div className="flex flex-wrap gap-x-6 gap-y-4">
                <div className="flex items-center gap-2">
                  <Checkbox
                    id="contest-public"
                    name="public"
                    defaultChecked={contest?.public ?? true}
                    aria-describedby="contest-public-hint"
                  />
                  <Label htmlFor="contest-public">公开榜单</Label>
                </div>
                {!manual && (
                  <div className="flex items-center gap-2">
                    <Checkbox id="contest-auto" name="auto" defaultChecked={!contest?.paused} />
                    <Label htmlFor="contest-auto">自动同步</Label>
                  </div>
                )}
              </div>
              <p id="contest-public-hint" className="text-sm leading-relaxed text-muted-foreground">
                公开的赛事将在首次同步成功后列入首页。隐藏后，赛事从首页移除，原链接也无法查看榜单。
              </p>
            </fieldset>
          )}
          {error && (
            <p role="alert" className="text-sm text-destructive">
              {error}
            </p>
          )}
          <DialogFooter>
            <Button type="button" variant="outline" disabled={busy} onClick={close}>
              取消
            </Button>
            <Button
              type="submit"
              variant={removing ? 'destructive' : 'default'}
              disabled={busy || (uploading && !file)}
            >
              {busy && <LoaderCircle className="animate-spin" />}
              {busy ? '处理中…' : action}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
