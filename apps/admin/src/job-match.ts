import { APIError, request } from './api'
import { escape as esc, get, select } from './editor'
import type { Job, JobMilestone } from '../../../packages/contracts/jobs'
import { invitationPicker, updatePicker } from './job-invites'
import {
  jobSkillLabels, type JobMatch, type JobMatchCandidate, type JobMatchOrganization,
  type JobMatchRequest, type JobSkill,
} from '../../../packages/contracts/jobMatch'
import './job-match.css'

export function milestoneSkills(m: JobMilestone, index: number) {
  return `<div class="job-skills" role="group" aria-label="里程碑 ${index + 1} 所需能力">
    <p><strong>所需能力</strong>　可多选，留空时根据任务内容自动识别。</p>
    <div class="job-actions">${Object.entries(jobSkillLabels).map(([key, label]) =>
      `<label><input type="checkbox" name="skills-${index}" value="${key}" ${m.skills?.includes(key) ? 'checked' : ''}>${label}</label>`
    ).join('')}</div>
  </div>`
}

const source = { manual: '手动指定', milestone: '根据里程碑识别', task: '根据任务识别', unknown: '未识别' }
const evidenceKind = { rating: '专项评级', personal: '个人项目', team: '小组实战' }
const names = (skills: JobSkill[]) => skills.map(s => jobSkillLabels[s]).join('、')

function requirements(result: JobMatch) {
  return `<section class="match-requirements">
    <h4>里程碑与能力缺口</h4>
    ${result.requirements.map((r, i) => `
      <div class="match-requirement">
        <div><strong>${i + 1}. ${esc(r.title)}</strong><small>${source[r.source]}</small></div>
        <div class="job-actions">
          ${r.skills.map(skill => r.missingSkills.includes(skill)
            ? `<span class="badge returned">${jobSkillLabels[skill]} · 缺少证据</span>`
            : `<span class="badge success">${jobSkillLabels[skill]} · 有证据</span>`).join('')
            || '<span class="badge pending">请手动指定能力或补充验收标准</span>'}
        </div>
      </div>`).join('')}
  </section>`
}

function candidate(person: JobMatchCandidate, result: JobMatch, role: 'leader' | 'member' | 'alternate') {
  const leader = role === 'leader'
  const alternate = role === 'alternate'
  const title = alternate ? '候补' : leader ? '建议组长' : '建议组员'
  return `<article class="match-candidate" ${leader ? 'data-match-leader' : ''}
    data-match-${alternate ? 'alternate' : 'member'}="${esc(person.userId)}">
    <div class="job-row">
      <div class="match-identity"><span class="avatar" aria-hidden="true">${esc(Array.from(person.username)[0]?.toUpperCase())}</span>
        <div><strong>${esc(person.username)}</strong><small>${title}${person.canLead ? ' · 现任组长' : leader ? ' · 需先任命' : ''}</small></div>
      </div>
      <span class="badge ${person.activeCount ? 'pending' : ''}">在做 ${person.activeCount} 项</span>
    </div>
    ${person.skills.length ? `<p class="match-skill-names">${names(person.skills)}</p>` : ''}
    ${person.milestones.length ? `<p>建议参与　${person.milestones.map(i => esc(result.requirements[i]?.title)).join('、')}</p>` : ''}
    ${person.reasons.map(reason => `<p class="job-description">${esc(reason)}</p>`).join('')}
    <details class="match-evidence">
      <summary>查看依据 · ${person.evidence.length} 条</summary>
      <p class="job-description">已验收 ${person.acceptedCount} 项，其中带队 ${person.leaderCount} 项、按期提交 ${person.onTimeCount} 项、退回后跟进 ${person.followupCount} 项。共与 ${person.collaboratorCount} 人合作。</p>
      ${person.evidence.map(e => `<div>
        <span class="badge">${evidenceKind[e.kind]}</span> <strong>${esc(e.title)}</strong>
        <p class="multiline">${esc(e.detail)}</p>
        ${e.skills.length ? `<small>${names(e.skills)}</small>` : ''}
      </div>`).join('')}
    </details>
  </article>`
}

function teamAdvice(result: JobMatch, count: number, draft: boolean) {
  const { leader, readyGroup } = result
  if (!result.poolCount) return '这个范围还没有可推荐的学生，请切换班级、小组或选择全部学生。'
  if (!result.matchedCount) return '暂时没有匹配的能力证据。请核对下方识别结果，必要时手动指定能力或扩大候选范围。'
  if (!leader) return '组长席位暂时空缺。请扩大范围，或在发布后选择一位愿意带队的学生担任新项目小组组长。'
  const name = esc(leader.username)
  if (readyGroup && leader.canLead) {
    return `${name} 是「${esc(readyGroup.title)}」的组长，建议成员同属该组。${draft ? '任务发布后，' : ''}可由这位组长在截止前代表小组认领。`
  }
  if (!leader.canLead) {
    return `${name} 在当前范围内还不能以组长身份认领。可以邀请其带领新项目小组，确认组队后再由本人认领。`
  }
  return `${name} 是现任组长，可代表自己的小组认领。${count < 2 ? '还需至少一位同组成员才能分工。' : '推荐成员尚未全部同组，请先协调入组再分工。'}`
}

function resultView(result: JobMatch, job: Job | undefined, learnURL: string) {
  const members = result.members.filter(m => m.userId !== result.leader?.userId)
  const count = members.length + Number(Boolean(result.leader))
  const complete = result.requirements.filter(r => r.skills.length && !r.missingSkills.length).length
  return `<div class="job-match-result">
    <div class="match-summary">
      <div><small>候选学生</small><strong>${result.poolCount} 人</strong></div>
      <div><small>有匹配证据</small><strong>${result.matchedCount} 人</strong></div>
      <div><small>推荐 / 期望人数</small><strong>${count} / ${result.teamSize} 人</strong></div>
      <div><small>能力证据齐全的里程碑</small><strong>${complete} / ${result.requirements.length} 项</strong></div>
    </div>
    ${job?.recruiting ? '' : `<div class="match-advice ${result.readyGroup ? 'ready' : ''}">
      <strong>${result.readyGroup ? '已有可认领小组' : '组队建议'}</strong>
      <p>${teamAdvice(result, count, !job)}</p>
      ${count && count < result.teamSize ? `<p>比期望人数少 ${result.teamSize - count} 人，建议扩大候选范围或调整人数。</p>` : ''}
      ${!result.readyGroup ? `<a href="${learnURL}" target="_blank" rel="noopener noreferrer">前往学习端「师父与同学」管理小组 ↗</a>` : ''}
    </div>`}
    ${requirements(result)}
    ${job ? invitationPicker(job, result) : '<p class="job-description">当前仅预览。请先发布任务，再在待认领详情里重新推荐、核对名单并发送邀请。</p>'}
    ${count ? '<h4>推荐依据</h4>' : ''}
    ${count ? `<div class="match-candidates">
      ${result.leader ? candidate(result.leader, result, 'leader') : ''}
      ${members.map(person => candidate(person, result, 'member')).join('')}
    </div>` : ''}
    ${result.alternatives.length ? `<h4>候补成员 · ${result.alternatives.length} 人</h4>
      <div class="match-candidates">${result.alternatives.map(person => candidate(person, result, 'alternate')).join('')}</div>`
      : count ? '<p class="job-description">当前范围暂无其他有匹配证据的候补成员。</p>' : ''}
    <p class="job-description">推荐依据仅供讨论分工。缺少证据表示暂无可核对的记录，实际能力请结合学生意愿和作品判断。</p>
  </div>`
}

export class JobMatching {
  private organizations?: JobMatchOrganization[]
  private organizationId = ''
  private teamSize = '3'

  async load() {
    try {
      this.organizations = (await request<{ items: JobMatchOrganization[] }>('/api/job-matching/organizations')).items
    } catch (error) {
      if (error instanceof APIError && error.status === 401) throw error
      // A failed optional lookup must leave the publication form usable.
      this.organizations = undefined
    }
  }

  view(job?: Job) {
    const scopes = Object.fromEntries((this.organizations ?? []).map(o => [o.id, (o.kind === 'class' ? '班级 · ' : '小组 · ') + o.title]))
    if (this.organizationId && !scopes[this.organizationId]) scopes[this.organizationId] = '原范围不可用，请重新选择'
    const sizes = Object.fromEntries(Array.from({ length: 29 }, (_, i) => [i + 2, i + 2 + ' 人']))
    return `<section class="job-matching">
      <div class="job-actions"><h3>${job?.recruiting ? '推荐补邀人选' : '推荐组队'}</h3><span class="badge open">${job ? '先推荐，再核对' : '仅预览'}</span></div>
      <p class="job-description">${job?.recruiting ? '重新匹配并选择一位新人填补空位。'
        : job ? '查看推荐后可勾选主选和候补，核对后再发邀请。发出邀请前仍可公开认领。'
          : '按里程碑能力和带队经历推荐互补成员。先发布任务，再到详情重新推荐并邀请。'}查看推荐不会发送通知或自动分配。</p>
      <div class="match-filters">
        ${select('matchOrganizationId', '候选范围', this.organizationId, { '': '全部学生', ...scopes })}
        ${select('matchSize', '期望人数（含组长）', this.teamSize, sizes)}
        <button type="button" data-action="job-match" class="button">查看推荐</button>
      </div>
      ${this.organizations ? '' : '<p class="job-description">暂时无法读取班级和小组。可刷新后重试，任务仍可正常发布。</p>'}
      <div data-match-feedback tabindex="-1" aria-live="polite"></div>
    </section>`
  }

  remember(form: HTMLFormElement, values: FormData) {
    this.organizationId = get(values, 'matchOrganizationId')
    this.teamSize = get(values, 'matchSize') || '3'
    form.querySelector('[data-match-feedback]')?.replaceChildren()
    const button = form.querySelector<HTMLButtonElement>('[data-action=job-match]')
    if (button) button.disabled = false
  }

  async preview(form: HTMLFormElement, task: Pick<JobMatchRequest, 'title' | 'description' | 'projectId' | 'milestones'>, job: Job | undefined, learnURL: string) {
    this.remember(form, new FormData(form))
    const output = form.querySelector<HTMLElement>('[data-match-feedback]')!
    const button = form.querySelector<HTMLButtonElement>('[data-action=job-match]')!
    const missing = task.milestones.findIndex(m => !m.title.trim() || !m.criteria.trim())
    if (missing >= 0) {
      output.innerHTML = `<p class="match-error" role="alert">请先补全里程碑 ${missing + 1} 的名称和验收标准。</p>`
      form.querySelectorAll<HTMLFieldSetElement>('fieldset')[missing]?.querySelector<HTMLElement>(':invalid')?.focus()
      return
    }
    const payload: JobMatchRequest = {
      title: task.title.trim(), description: task.description.trim(), projectId: task.projectId || undefined,
      milestones: task.milestones, organizationId: this.organizationId || undefined, teamSize: Number(this.teamSize),
    }
    const pending = document.createElement('p')
    pending.className = 'job-description'
    pending.textContent = '正在核对里程碑与候选学生的经历…'
    output.append(pending)
    button.disabled = true
    try {
      const result = await request<JobMatch>('/api/job-matching', 'POST', payload)
      // Any edit or navigation removes this request's placeholder immediately.
      if (!pending.isConnected) return
      output.innerHTML = resultView(result, job, learnURL)
      updatePicker(form)
    } catch (error) {
      if (!pending.isConnected) return
      if (error instanceof APIError && error.status === 401) throw error
      output.innerHTML = `<p class="match-error" role="alert">${esc(error instanceof Error ? error.message : '无法生成推荐，请稍后重试。')}</p>`
    }
    button.disabled = false
    output.focus({ preventScroll: true })
    output.scrollIntoView({ block: 'start', behavior: 'auto' })
  }
}
