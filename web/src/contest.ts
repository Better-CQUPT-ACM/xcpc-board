import type { Contest, Roster } from './admin/api'

export const modes = {
  individual: { label: '单人赛', participant: '选手', name: '姓名', unit: '人', english: 'Contestant' },
  team: { label: '多人赛', participant: '队伍', name: '队名', unit: '队', english: 'Team' },
}

export type Mode = keyof typeof modes

export function rosterStatus({ rows, matched }: Roster, contest?: Contest) {
  const { unit, participant } = modes[contest?.mode ?? 'individual']
  const total = `共 ${rows} ${unit}`
  if (!matched && !contest?.players) {
    return {
      summary: total + '，待匹配',
      hint: contest?.startsIn ? '开赛后首次同步时，系统会自动匹配。' : `获取${participant}信息后，系统会自动匹配。`,
    }
  }
  return {
    summary: `${total}，已匹配 ${matched} ${unit}`,
    hint: matched ? '' : '请核对比赛账号。下次同步时会重新匹配。',
  }
}
