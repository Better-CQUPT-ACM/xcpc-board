import { timeline, type Contest } from './board'

export const categories = ['全部赛事', '进行中', '未开始', '已结束', '封榜中'] as const
export type Category = (typeof categories)[number]

export function browse(events: Contest[], query: string, category: Category, now: number) {
  const words = query.toLowerCase().trim().split(/\s+/)
  return events
    .filter(({ title }) => {
      const text = title.toLowerCase()
      return words.every((word) => text.includes(word))
    })
    .map((contest) => {
      const timing = timeline(contest, now)
      const group = now < contest.start ? 2 : now >= contest.end ? 3 : 1
      return { contest, timing, group }
    })
    .filter(({ group, timing }) =>
      category === '全部赛事' || category === categories[group] ||
      (category === '封榜中' && (timing.phase === 'FROZEN' || timing.phase === 'FINISHED_FROZEN')),
    )
    .sort((a, b) => a.group - b.group ||
      (a.group === 2 ? a.contest.start - b.contest.start : b.contest.start - a.contest.start))
}
