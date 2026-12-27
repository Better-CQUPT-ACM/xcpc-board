import { useEffect, useRef, useState } from 'react'
import { ArrowRight, ChevronDown, FolderTree, Search } from 'lucide-react'
import { clock, stamp, type Contest } from './board'
import { modes } from './contest'
import { browse, categories, type Category } from './directory'
import { Phase, ThemeButton, Track, useNow } from './PublicUI'
import { useFeed } from './useFeed'
import './style.css'
import './home.css'

export default function Home() {
  const { data, error, offset, reload } = useFeed<Contest[]>('/api/boards')
  const [query, setQuery] = useState('')
  const [category, setCategory] = useState<Category>('全部赛事')
  const search = useRef<HTMLInputElement>(null)
  const events = data ?? []
  const now = useNow(offset, events.reduce((last, c) => Math.max(last, c.end), 0))
  const items = browse(events, query, category, now)
  useEffect(() => {
    document.title = '赛事首页 - CQUPT ACM 公开榜'
    const find = (e: KeyboardEvent) => {
      if ((e.ctrlKey || e.metaKey) && !e.shiftKey && !e.altKey && e.key.toLowerCase() === 'f') {
        e.preventDefault()
        search.current?.focus()
        search.current?.select()
      }
    }
    window.addEventListener('keydown', find)
    return () => window.removeEventListener('keydown', find)
  }, [])

  return (
    <main className="directory" aria-label="CQUPT ACM 公开赛事">
      <header>
        <label className="contest-search">
          <Search size={20} />
          <input
            type="search"
            ref={search}
            aria-label="搜索赛事"
            placeholder="搜索赛事名称…"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'Escape') setQuery('')
              if (e.key === 'Enter' && !e.nativeEvent.isComposing && items.length === 1)
                location.assign('/board/' + items[0].contest.id)
            }}
          />
          <kbd>{/Mac/.test(navigator.platform) ? '⌘ F' : 'Ctrl F'}</kbd>
        </label>
        <ThemeButton />
      </header>
      <label className="browse">
        <FolderTree size={17} />
        {category === '全部赛事' ? '浏览' : category}
        <span aria-live="polite">{items.length}</span>
        <ChevronDown size={16} />
        <select aria-label="按状态筛选赛事" value={category} onChange={(e) => setCategory(e.target.value as Category)}>
          {categories.map((name) => <option key={name}>{name}</option>)}
        </select>
      </label>
      {error && <div className="empty" role="alert">{error} <button onClick={reload}>重新加载</button></div>}
      {!data && !error && <div className="empty" role="status">正在读取赛事…</div>}
      {data && !items.length && (
        <div className="empty" role="status">
          {!events.length ? '暂无公开赛事' : (
            <>没有匹配的赛事 <button onClick={() => { setQuery(''); setCategory('全部赛事') }}>清除筛选</button></>
          )}
        </div>
      )}
      <ul>
        {items.map(({ contest: c, timing }) => (
          <li key={c.id}>
            <a href={'/board/' + c.id} className="contest-link">
              <h2>
                <img src="/mark.svg" alt="" width="38" height="38" />
                <span>{c.title}</span>
                <small>{modes[c.mode].label}</small>
              </h2>
              <div className="schedule">
                <div>开始时间：<time>{stamp(c.start)}</time><sup>GMT+8</sup></div>
                <div>持续时长：<time>{clock(timing.duration)}</time></div>
              </div>
              <div className="contest-progress">
                <div className="moments"><Phase phase={timing.phase} /></div>
                <Track contest={c} elapsed={timing.elapsed} duration={timing.duration} />
              </div>
              <span className="open-board" aria-hidden="true"><ArrowRight size={32} strokeWidth={2.4} /></span>
            </a>
          </li>
        ))}
      </ul>
    </main>
  )
}
