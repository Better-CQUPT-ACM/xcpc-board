import './xcpcio.css'
import { applyBalloonColors, type BoardProblem } from './board'
import { modes, type Mode } from './contest'
import { boardMessages } from './boardMessages'
import { pageLinks } from './pagination'
import { followBoard, refreshPolicy } from './polling'

const url = new URL(location.href)
const eventId = url.pathname.split('/')[2]
const endpoint = '/api/boards/' + eventId + '/xcpcio'
const params = url.searchParams
if (!params.has('group')) params.set('group', 'official')
if (!['board', 'resolver', 'balloon', 'countdown'].includes(params.get('component') ?? 'board')) {
  params.delete('component')
}
history.replaceState(history.state, '', url)

type Snapshot = {
  mode: Mode
  contest: { problems: BoardProblem[] }
  canResolve: boolean
  frozen: boolean
  submissions: { estimated?: boolean }[]
}

const status = document.querySelector('#contest-status')!
let policy: ReturnType<typeof refreshPolicy>

type Composer = {
  availableLocales: string[]
  mergeLocaleMessage: (locale: string, messages: ReturnType<typeof boardMessages>) => void
  t: (key: string) => string
}

let i18n: Composer
let mode: Mode | undefined

// Locales are loaded on demand, sometimes before the first contest snapshot.
function onBoardLocale(composer: Composer, locale: string) {
  i18n = composer
  if (mode) i18n.mergeLocaleMessage(locale, boardMessages(modes[mode], locale))
}

function onBoardSnapshot(snapshot: Snapshot, headers: Headers) {
  applyBalloonColors(snapshot.contest.problems)
  policy = refreshPolicy(headers)
  if (mode !== snapshot.mode) {
    mode = snapshot.mode
    document.documentElement.dataset.mode = mode
    for (const locale of i18n.availableLocales) onBoardLocale(i18n, locale)
  }
  document.documentElement.toggleAttribute('data-resolver', snapshot.canResolve)
  const hints = []
  if (policy.revision?.stale) hints.push('同步中断，正在显示上次的榜单')
  if (snapshot.frozen) hints.push('封榜中，待公布最终成绩')
  if (snapshot.submissions.some(s => s.estimated)) hints.push('部分提交仅有题格汇总，提交时间和回放可能不完整')
  const message = hints.join(' · ')
  if (message !== status.textContent) status.textContent = message
}

// Keep Vue Query's cache and rendering. Only the timing of live loads is ours.
function followXCPCIO(refetch: () => Promise<{ isError: boolean }>) {
  return followBoard(endpoint, async () => {
    const result = await refetch()
    return result.isError ? { delay: 5000 } : policy
  }, () => location.replace('/'))
}

// Vite's prebuilt XCPCIO chunks use this hook for CSS, locale and image URLs.
Object.assign(window, {
  pageLinks,
  onBoardLocale,
  boardText: (key: string) => i18n.t(key),
  onBoardSnapshot,
  followXCPCIO,
  __toAssetUrl: (path: string) => '/xcpcio/' + path,
  RUNTIME_CONFIG: {
    pageType: 'contest',
    baseUrl: '/',
    cdnHost: '/xcpcio/',
    dataHost: '/',
    dataSource: endpoint + '#allInOne=true',
    defaultLang: 'zh-CN',
  },
})

const back = document.querySelector<HTMLAnchorElement>('#return-board')!
back.href = location.pathname
