import type { modes, Mode } from './contest'

// XCPCIO ships the runtime-only Vue I18n build, which accepts message functions.
// Override just the participant keys, leaving contest data and other text intact.
export function boardMessages(mode: (typeof modes)[Mode], locale: string) {
  const zh = locale === 'zh-CN'
  const participant = () => zh ? mode.participant : mode.english
  const plural = () => zh ? participant() : participant() + 's'
  const count = () => zh ? participant() + '数' : plural()
  const solved = () => zh ? '通过' + mode.unit + '数' : plural() + ' Who Solved It'
  return {
    filter_modal: { team: () => zh ? '搜索' + participant() : 'Search ' + plural().toLowerCase() },
    problem_statistics: { accepted_teams: solved },
    type_menu: { teams: plural },
    utility: {
      teams: count,
      decrease_teams: () => zh ? '减少' + count() : 'Decrease ' + participant().toLowerCase() + ' count',
      increase_teams: () => zh ? '增加' + count() : 'Increase ' + participant().toLowerCase() + ' count',
      image_team: participant,
    },
    standings: {
      team: participant,
      teams: plural,
      statistics: {
        tabs: { teams: plural },
        head_data: { teams: count },
        solved_teams: solved,
        team_solved_count: () => zh ? participant() + '过题数' : 'Problems Solved per ' + participant(),
      },
    },
    team_info: {
      team_id: () => participant() + ' ID',
      team_name: () => zh ? mode.name : participant() + ' Name',
      description: () => zh ? '显示名' : 'Display name',
    },
    org_info: { teams_count: count },
    pending_page: {
      no_teams: () => zh ? '比赛开始后公布参赛名单' : 'The roster will be available when the contest starts.',
      teams_tab: () => zh ? participant() + '列表' : plural(),
    },
  }
}
