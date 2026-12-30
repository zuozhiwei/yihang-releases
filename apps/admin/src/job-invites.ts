import { escape as esc, get, input, select } from './editor'
import type { Job } from '../../../packages/contracts/jobs'
import type { InvitePick, InviteRole, JobInvite, JobInviteActions, JobRecruitment } from '../../../packages/contracts/jobInvites'
import { jobSkillLabels, type JobMatch, type JobMatchCandidate } from '../../../packages/contracts/jobMatch'
import './job-invites.css'

const labels = { queued: '候补排队中', pending: '待回复', accepted: '已接受', declined: '已拒绝或退出', removed: '已移除' }
const time = new Intl.DateTimeFormat('zh-CN', { dateStyle: 'medium', timeStyle: 'short' })
const roleLabels = { leader: '组长', member: '组员' }
const options = { leader: '主选组长', member: '主选组员', 'leader-backup': '候补组长', 'member-backup': '候补组员' }
const errorBox = '<p class="job-form-error" role="alert"></p>'
const verify = (name: string, text: string) =>
  `<label class="check"><input type="checkbox" name="${name}" required> ${text}</label>`
const action = (name: string, label: string, style = 'primary') =>
  `<button type="button" class="button ${style}" data-action="job-invite-${name}">${label}</button>`
const vacantRoles = (team: JobRecruitment) => ({
  ...(team.leaderVacant ? { leader: roleLabels.leader } : {}),
  ...(team.memberVacancies ? { member: roleLabels.member } : {}),
})
const current = (invite: JobInvite) => invite.status === 'accepted' || invite.status === 'pending'

function choice(candidate: JobMatchCandidate, type: 'Leader' | 'Member' | 'Alternate') {
  const role = type === 'Leader' ? 'leader' : type === 'Member' ? 'member' : 'member-backup'
  return `<div class="invite-choice">
    <label class="check">
      <input type="checkbox" name="invite${type}" value="${esc(candidate.userId)}" ${type === 'Alternate' ? '' : 'checked'}>
      <span><strong>${esc(candidate.username)}</strong><small>${candidate.skills.map(k => jobSkillLabels[k]).join('、')}</small></span>
    </label>
    ${select('inviteRole-' + esc(candidate.userId), esc(candidate.username) + ' 的邀请角色', role, options)}
  </div>`
}

function additional(job: Job, team: JobRecruitment, candidates: JobMatchCandidate[]) {
  const seen = new Set(team.invites.map(i => i.userId))
  const eligible = candidates.filter(c => !seen.has(c.userId))
  if (!eligible.length) {
    return '<p class="match-error">推荐名单里没有可补邀的新人。本轮受邀过的学生不能重复邀请。请调整候选范围或增加推荐人数后重试。</p>'
  }
  return `<section data-invite-picker class="invite-picker">
    <h4>手动补邀</h4>
    <p>只补空缺席位。已排除本轮邀请过的学生。${team.newGroup ? '' : '请选「' + esc(team.groupTitle) + '」的成员，补邀组长须为该组现任组长。'}</p>
    <div class="fields cols-2">
      ${select('inviteAdditional', '补邀人选', '', { '': '请选择一位学生', ...Object.fromEntries(eligible.map(c => [c.userId, c.username + ' · ' + c.skills.map(s => jobSkillLabels[s]).join('、')])) })}
      ${select('inviteRole', '空缺角色', '', vacantRoles(team))}
    </div>
    ${verify('inviteVerified', '我已核对人选和角色，同意向该生发送「' + esc(job.title) + '」的组队邀请。')}
    ${action('add', '发送补邀')}${errorBox}
  </section>`
}

export function invitationPicker(job: Job, result: JobMatch) {
  const members = result.members.filter(c => c.userId !== result.leader?.userId)
  const candidates = [...(result.leader ? [result.leader] : []), ...members, ...result.alternatives]
  if (job.actions.includes('invite_add') && job.recruitment) return additional(job, job.recruitment, candidates)
  if (!job.actions.includes('invite_start')) return ''
  if (candidates.length < 2) return '<p class="job-description">邀请组队至少需要 1 位组长和 1 位组员。请扩大候选范围，或保持公开认领。</p>'
  const ready = result.readyGroup
  const groups = { ...(ready ? { [ready.id]: '沿用小组 · ' + ready.title } : {}), new: '新建项目小组' }
  const title = Array.from(job.title).slice(0, 56).join('') + '项目组'
  return `<section data-invite-picker class="invite-picker">
    <h4>核对组队邀请</h4>
    <p>勾选人选后可调整角色。主选立即收到邀请，候补暂不通知。有人拒绝、退出或被移除时，同角色候补按下方顺序自动收到邀请。</p>
    <div class="fields cols-2">
      ${select('inviteGroup', '组队方式', ready?.id ?? 'new', groups)}
      ${input('inviteGroupTitle', '项目小组名称', title, 'required maxlength="60"')}
    </div>
    <p class="invite-note" data-new-team>跨组合作或需要任命新组长时使用。确认组队后，仅在组长认领时创建小组并加入接受邀请的人。原小组不变。</p>
    <p class="invite-note" data-existing-team>主选和候补都必须属于该组，组长人选须为该组现任组长。跨组邀请请改选新建项目小组。</p>
    <div class="invite-choices">
      ${result.leader ? choice(result.leader, 'Leader') : ''}
      ${members.map(p => choice(p, 'Member')).join('')}
      ${result.alternatives.map(p => choice(p, 'Alternate')).join('')}
    </div>
    <div class="invite-summary" aria-live="polite"></div>
    ${verify('inviteVerified', '我已核对角色和候补顺序。发出邀请后，任务暂停公开认领，实际名单仍需我确认。')}
    ${action('start', '发送组队邀请')}${errorBox}
  </section>`
}

function selected(form: HTMLFormElement, values: FormData) {
  const picks: InvitePick[] = []
  const names: Record<keyof typeof options, string[]> = { leader: [], member: [], 'leader-backup': [], 'member-backup': [] }
  for (const box of form.querySelectorAll<HTMLInputElement>('.invite-choice input:checked')) {
    const role = get(values, 'inviteRole-' + box.value) as keyof typeof options
    names[role].push(esc(box.closest('label')?.querySelector('strong')?.textContent))
    picks.push({ userId: box.value, role: role.startsWith('leader') ? 'leader' : 'member', backup: role.endsWith('-backup') })
  }
  const error = names.leader.length !== 1 ? '请选择且只选择 1 位主选组长。'
    : names.member.length < 1 || names.member.length > 29 ? '请选择 1 至 29 位主选组员。'
      : names['leader-backup'].length + names['member-backup'].length > 8 ? '候补人数合计不能超过 8 人。' : ''
  return { error, names, picks }
}

export function updatePicker(form: HTMLFormElement, target?: HTMLElement) {
  const picker = form.querySelector<HTMLElement>('[data-invite-picker]')
  if (!picker) return
  const verified = picker.querySelector<HTMLInputElement>('[name=inviteVerified]')!
  if (target !== verified) verified.checked = false
  picker.querySelector('.job-form-error')!.textContent = ''
  const values = new FormData(form)
  const title = picker.querySelector<HTMLInputElement>('[name=inviteGroupTitle]')
  let valid = Boolean(get(values, 'inviteAdditional') && get(values, 'inviteRole'))
  if (title) {
    const creating = get(values, 'inviteGroup') === 'new'
    title.disabled = !creating
    title.closest('label')!.hidden = !creating
    picker.querySelector<HTMLElement>('[data-new-team]')!.hidden = !creating
    picker.querySelector<HTMLElement>('[data-existing-team]')!.hidden = creating
    const { error, names } = selected(form, values)
    const list = (role: keyof typeof options) => names[role].length
      ? `<p><strong>${options[role]}</strong>　${names[role].join(role.endsWith('-backup') ? ' → ' : '、')}</p>` : ''
    const warning = error || (creating && !title.value.trim() ? '请填写项目小组名称。' : '')
    valid = !warning
    picker.querySelector('.invite-summary')!.innerHTML = list('leader') + list('member') + list('leader-backup') + list('member-backup')
      + (warning ? `<p class="match-error">${warning}</p>` : '')
  }
  verified.disabled = !valid
  picker.querySelector<HTMLButtonElement>('button[data-action]')!.disabled = !valid || !verified.checked
}

function inviteRow(job: Job, invite: JobInvite, canManage: boolean) {
  const remove = canManage && job.actions.includes('invite_remove') && (current(invite) || invite.status === 'queued')
  const name = esc(invite.username)
  const status = invite.status
  const last = invite.respondedAt || invite.invitedAt
  const style = status === 'accepted' ? 'success' : status === 'pending' ? 'pending' : status === 'queued' ? 'submitted' : ''
  return `<li data-invite-user="${esc(invite.userId)}" data-invite-status="${status}">
    <div class="job-row"><strong>${name} · ${roleLabels[invite.role]}${invite.backup && current(invite) ? '（已递补）' : ''}</strong>
      <span class="badge ${style}">${labels[status]}</span></div>
    ${last ? `<small>${invite.respondedAt ? '回复于' : '邀请于'} ${time.format(new Date(last))}</small>` : ''}
    ${remove ? `<details><summary>${status === 'queued' ? '移出候补' : '移除人选'}</summary>
      <form data-form="job-invite" data-invite-id="${esc(invite.id)}">
        ${verify('inviteRemoveVerified', '确认移除 ' + name + '。本轮不能再邀请此人。' + (status === 'queued' ? '' : '同角色候补会自动收到邀请。'))}
        ${action('remove', '确认移除', 'small danger')}${errorBox}
      </form></details>` : ''}
  </li>`
}

export function recruitmentView(job: Job, viewer: string) {
  const team = job.recruitment
  const expired = job.status === 'open' && Date.parse(job.dueAt) <= Date.now()
  if (!team && expired) return '<p class="callout">已过截止时间，无法继续邀请组队或认领任务。</p>'
  if (!team) return job.recruiting ? '<p class="callout">发布人正在邀请组队，暂停公开认领。只有确认名单中的组长可以认领。</p>' : ''
  const owner = job.publisherId === viewer
  const roster = team.invites.filter(current)
  const claimed = team.status === 'claimed'
  const confirmed = team.status === 'confirmed'
  const inviting = team.status === 'inviting' && !expired
  const leader = roster.find(i => i.role === 'leader')
  const vacancies = [team.leaderVacant ? '组长 1 人' : '', team.memberVacancies ? '组员 ' + team.memberVacancies + ' 人' : ''].filter(Boolean)
  const state = claimed ? '已认领' : expired ? '已过截止时间' : confirmed ? '等待组长认领'
    : vacancies.length ? '有空缺' : team.pendingCount ? '等待回复' : '等待发布人确认'
  const caption = claimed ? '已按确认名单认领，后续分工和份额仍须各成员单独确认。'
    : expired ? '已过认领截止时间，无法继续邀请或认领。'
    : confirmed ? `名单已锁定，请 ${esc(leader?.username ?? '受邀组长')} 在学习端认领。${team.newGroup ? '认领时会创建项目小组。' : ''}`
    : vacancies.length ? `待补邀　${vacancies.join('、')}。${owner ? '请在下方重新推荐并手动补邀。' : ''}`
    : team.pendingCount ? '有人拒绝、退出或被移除时，按同角色候补顺序自动递补。'
    : '主选都已接受。确认组队后，仅受邀组长可以认领。'
  const list = (title: string, items: JobInvite[]) => items.length ? `<div><h4>${title}</h4>
    <ul>${items.map(i => inviteRow(job, i, owner && inviting)).join('')}</ul></div>` : ''
  return `<section class="panel job-recruitment" tabindex="-1">
    <div class="panel-heading"><div><h2>组队邀请 · ${esc(team.groupTitle)}</h2>
      <p>${team.newGroup ? '新建项目小组' : '沿用已有小组'} · 已接受 ${team.acceptedCount} / ${team.teamSize} 人 · 待回复 ${team.pendingCount} 人</p></div>
      <span class="badge ${confirmed || claimed ? 'success' : 'pending'}">${state}</span>
      <button type="button" class="button small" data-action="job-recruit-refresh">刷新进度</button>
    </div>
    <div class="job-section">
      <p class="callout">${caption}</p>
      <div class="invite-rosters">
        ${list('当前名单', roster)}
        ${owner && inviting ? list('候补顺序', team.invites.filter(i => i.status === 'queued')) : ''}
        ${owner ? list('已退出本轮', team.invites.filter(i => i.status === 'removed' || i.status === 'declined')) : ''}
      </div>
      ${owner && inviting && job.actions.includes('invite_confirm') ? `<form data-form="job-invite" class="invite-confirm">
        ${verify('inviteConfirmVerified', '我已核对上述名单。确认后将锁定组长和成员，未递补的候补不加入团队。')}
        ${action('finalize', '确认组队')}${errorBox}</form>` : ''}
      ${owner && job.actions.includes('invite_cancel') ? `<details class="invite-cancel"><summary>取消本轮招募</summary>
        <form data-form="job-invite">
          ${verify('inviteCancelVerified', '这将取消所有邀请和已确认的名单。' + (expired ? '任务已过截止时间。' : '任务将恢复公开认领。'))}
          ${action('cancel', '确认取消招募', 'danger')}${errorBox}
        </form></details>` : ''}
    </div>
  </section>`
}

type Operation = Exclude<keyof JobInviteActions, 'invite_accept' | 'invite_decline'>
type Invitation = { [K in Operation]: { action: K; data: JobInviteActions[K]; message: string } }[Operation]

export function readInvitation(job: Job, button: HTMLButtonElement): Invitation {
  const form = button.form!
  const values = new FormData(form)
  const verify = (name: string) => {
    if (!values.has(name)) throw new Error('请先核对名单及操作影响，再勾选确认。')
  }
  if (button.dataset.action !== 'job-invite-cancel' && Date.parse(job.dueAt) <= Date.now()) throw new Error('已过认领截止时间，请刷新任务。')
  switch (button.dataset.action) {
    case 'job-invite-start': {
      verify('inviteVerified')
      const { error, picks } = selected(form, values)
      if (error) throw new Error(error)
      const group = get(values, 'inviteGroup')
      const target = group === 'new' ? { newGroupTitle: get(values, 'inviteGroupTitle') } : { groupId: group }
      return { action: 'invite_start', data: { ...target, picks }, message: '已向主选发送邀请。候补按角色依次递补，当前暂停公开认领。' }
    }
    case 'job-invite-add': {
      verify('inviteVerified')
      const role = get(values, 'inviteRole') as InviteRole
      const userId = get(values, 'inviteAdditional')
      if (!job.recruitment || !Object.hasOwn(vacantRoles(job.recruitment), role) || !userId) throw new Error('请核对空缺和补邀人选。')
      return { action: 'invite_add', data: { userId, role }, message: '已向指定学生发送补邀，等待本人回复。' }
    }
    case 'job-invite-remove':
      verify('inviteRemoveVerified')
      return { action: 'invite_remove', data: { inviteId: form.dataset.inviteId! }, message: '已移除人选。请核对当前名单和候补状态。' }
    case 'job-invite-finalize':
      verify('inviteConfirmVerified')
      return { action: 'invite_confirm', data: {}, message: '已确认组队，等待受邀组长在学习端认领。' }
    case 'job-invite-cancel':
      verify('inviteCancelVerified')
      return { action: 'invite_cancel', data: {}, message: '本轮组队邀请已取消。' }
    default: throw new Error('无法识别该操作，请刷新任务。')
  }
}
