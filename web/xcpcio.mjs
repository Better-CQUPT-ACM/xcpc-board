import { readFileSync, readdirSync } from 'node:fs'

const app = 'node_modules/@xcpcio/board-app'
const assets = app + '/dist/assets'

// @xcpcio/board-app 0.108.0 only ships a bundled browser entry. Apply these
// changes to the embedded copy, and fail on upgrades that change a patch site.
const patches = {
  index: [
    ['B_.global.setLocaleMessage(e,t.default)',
      'B_.global.setLocaleMessage(e,t.default),window.onBoardLocale(B_.global,e)'],
  ],
  rank: [
    // Keep the native CCPC rank, tie and official-group logic. Thresholds in
    // basis points avoid rounding an exact integer quota up by one place.
    ...['.1', '.3', '.6'].map((ratio, i) => [
      'Math.ceil(e*' + ratio + ')',
      'Math.ceil(this.contest.medalCutoffs?e*this.contest.medalCutoffs[' + i + ']/10000:e*' + ratio + ')',
    ]),
    // Red and blue denote comparison groups in either contest mode.
    ['} Team`', '} side`', 2],
    // Hydro ties depend on solved count and penalty, never the last AC minute.
    ['&&this.lastSolvedProblemStatistics?.solvedTimestampToMinute===e.lastSolvedProblemStatistics?.solvedTimestampToMinute', ''],
    ['e.lastSolvedProblemStatistics&&t.lastSolvedProblemStatistics?e.lastSolvedProblemStatistics.solvedTimestampToMinute-t.lastSolvedProblemStatistics.solvedTimestampToMinute:e.name<t.name?-1:+(e.name>t.name)', '0'],
  ],
  Resolver: [
    // Hydro includes the whole lock second. Upstream slices also exposed the
    // first frozen run before rolling and dropped the last one from the roll.
    ['sortedIndex(n.map(e=>e.timestamp),t);r=n.slice(0,a+1),i=n.slice(a,-1)',
      'sortedIndex(n.map(e=>e.timestamp),t+1000);r=n.slice(0,a),i=n.slice(a)'],
    // A FROZEN verdict in the final standings could loop forever. A direct
    // resolver URL must use the same gate as the button, on the actual snapshot.
    ['ne.value!==null&&ne.value!==void 0&&(',
      'if(ne.value&&!ne.value.canResolve){location.replace(location.pathname);return}ne.value!==null&&ne.value!==void 0&&('],
  ],
  TheInput: [
    ['t.medal=e.medal,', 't.medal=e.medal,t.medalCutoffs=e.medal_cutoffs,'],
    // The group list from the snapshot replaces the built-in "all" entry.
    ['n===`official`&&i.name.set(`en`,`Official`)',
      'n===`all`&&i.name.set(`en`,`All`),n===`official`&&i.name.set(`en`,`Official`)'],
    // A hidden event must not leave a stale query result on screen.
    ['if(a>=400||a<200)throw new Vi(a,o);',
      'if(r.allInOne&&a===404)location.replace("/");if(a>=400||a<200)throw new Vi(a,o);'],
    ['if(r.allInOne)return s;', 'if(r.allInOne){window.onBoardSnapshot(s,i.headers);return s}'],
    // The resolver is a one-shot query. For live views, followBoard owns the
    // first GET and subsequent refetches. ie is Vue's onScopeDispose.
    ['let n=de().refetchInterval??15e3;return t&&(n=!1),je({queryKey:[e],',
      'const q=je({enabled:t,queryKey:[e],'],
    ['staleTime:3e4,refetchInterval:n})}',
      'staleTime:3e4});if(!t)ie(window.followXCPCIO(q.refetch));return q}'],
  ],
  Board: [
    // Upstream doubles the step between page links, skipping e.g. page 3 of 4.
    ['get leftDecrPage(){let e=[],t=1,n=this.currentPage-t;for(;n>0;)e.push(n),t<<=1,n-=t;return e.reverse()}get rightIncrPage(){let e=[],t=1,n=this.currentPage+t;for(;n+1<this.totalPage;)e.push(n),t<<=1,n+=t;return e}',
      'get leftDecrPage(){return window.pageLinks(this.currentPage,this.totalPage).left}get rightIncrPage(){return window.pageLinks(this.currentPage,this.totalPage).right}'],
    ['H(`li`,{key:e},[j(`a`,', 'H(`li`,{key:e},[e===null?j(`span`,{class:O(f1)},"…"):j(`a`,', 2],
    ['re.value.currentPage=re.value.totalPage-1', 're.value.currentPage=Math.max(0,re.value.totalPage-1)'],
    ['I(h(i).currentLeft)+`-`+I(Math.max(0,h(i).currentRight-1))', 'I(h(i).totalSize?h(i).currentLeft+1:0)+`-`+I(h(i).currentRight)'],
    // Keep members in the team dialog. Only individual rows have a subtitle.
    ['t.isCompactLayout&&h(v)&&h(p).organization?',
      'j("small",{class:"contest-secondary"},document.documentElement.dataset.mode==="individual"?h(p).description?.getOrDefault(h(d))||"": "",1),t.isCompactLayout&&h(v)&&h(p).organization?'],
    // Route hard-coded labels through the same messages as the standings.
    // Without a separate display name, the main value can be a Hydro nickname.
    ['label:n(`team_info.team_name`)', 'label:n(o.value.description?"team_info.team_name":"standings.team")'],
    ['e.push(c(`filter_modal.team`),c(`filter_modal.location`))', 'e.push(c(`filter_modal.team`))'],
    ['n.push(`Team`,`Solved`', 'n.push(window.boardText("team_info.team_name"),`Solved`'],
    ['` Team ID: `+I(h(f).id)', 'window.boardText("team_info.team_id")+window.boardText("common.colon")+I(h(f).id)'],
    ['placeholder:`Team`,onSelect:C},null,8,[`options`,`selected-options`]',
      'placeholder:h(n)("standings.team"),onSelect:C},null,8,[`options`,`selected-options`,`placeholder`]'],
    ['r[3]||=j(`th`,{scope:`col`,class:`px-4 py-3`},` Team `,-1)',
      'j(`th`,{scope:`col`,class:`px-4 py-3`},I(h(n)("standings.team")),1)'],
    ['n[4]||=j(`div`,{"text-sm":``,flex:``,"items-center":``},` Team: `,-1)',
      'j(`div`,{"text-sm":``,flex:``,"items-center":``},h(i)("standings.team")+h(i)("common.colon"),1)'],
    ['} Team`', '} side`'],
    [' Equal Teams ', ' Equal sides '],
    [' Include fake Russian teams (100 placeholder teams) ', ' Include 100 placeholder entries from Russia '],
    [' Problem, solved by N teams out of M, ', ' Problem, solved by N out of M participants, ', 3],
    ['alt:`team photo`', 'alt:`photo`'],
    ['alt:`team badge`', 'alt:`badge`'],
    ['===0?`NaN`:', '===0?`—`:', 3],
    ['===0?`Null`:', '===0?`—`:', 2],
    ['e.isUnSubmitted||(t+=', 'e.isUnSubmitted||e.isPending&&!e.failedCount||(t+='],
  ],
}

export function xcpcio() {
  const names = readdirSync(assets)
  function entry(prefix, ext = 'js') {
    const files = names.filter(name => name.startsWith(prefix + '-') && name.endsWith('.' + ext))
    if (files.length !== 1) throw new Error('XCPCIO 入口不匹配 ' + prefix)
    return files[0]
  }
  return {
    name: 'xcpcio',
    apply: 'build',
    transformIndexHtml(html, ctx) {
      if (ctx.path !== '/board.html') return html
      return [
        { tag: 'link', attrs: { rel: 'stylesheet', href: '/xcpcio/assets/' + entry('index', 'css') }, injectTo: 'head-prepend' },
        { tag: 'script', attrs: { type: 'module', src: '/xcpcio/assets/' + entry('index') }, injectTo: 'body' },
      ]
    },
    generateBundle() {
      const files = new Map(names.map(name => [name, readFileSync(assets + '/' + name)]))
      for (const [prefix, changes] of Object.entries(patches)) {
        const file = entry(prefix)
        let code = files.get(file).toString()
        for (const [from, to, count = 1] of changes) {
          const parts = code.split(from)
          if (parts.length !== count + 1) throw new Error('请核对 XCPCIO 适配点 ' + prefix + ' ' + from)
          code = parts.join(to)
        }
        files.set(file, code)
      }
      for (const [name, source] of files) {
        this.emitFile({ type: 'asset', fileName: 'xcpcio/assets/' + name, source })
      }
      this.emitFile({ type: 'asset', fileName: 'xcpcio/LICENSE.txt', source: readFileSync(app + '/LICENSE') })
    },
  }
}
