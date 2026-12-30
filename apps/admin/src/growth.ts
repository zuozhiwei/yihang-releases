import { APIError, request, type Batch } from './api'
import { replayReport, type ReplaySubmission } from './replay'
import { escape as esc, get, input, select } from './editor'
import { JobAdmin, link, money, stamp } from './jobs'
import { jobStatusLabels, payoutLabels } from '../../../packages/contracts/jobs'
import type { GrowthList, GrowthMonth, GrowthProfile, GrowthProject, GrowthSummary } from '../../../packages/contracts/growth'
import './growth.css'

type Labels = Record<string, string>
type Filters = { q: string; organizationId: string }
const listSize = 20
const projectSize = 10
const initialFilters: Filters = { q: '', organizationId: '' }
const trigger = (action: string, label: string, id = '', disabled = false) =>
  `<button type="button" class="button small" data-action="growth-${action}" data-id="${esc(id)}" ${disabled ? 'disabled' : ''}>${label}</button>`
const badge = (text: string, style = '') => `<span class="badge ${style}">${esc(text)}</span>`

function pagination(total: number, offset: number, size: number) {
  if (!offset && total <= size) return ''
  return `<div class="pagination">
    ${trigger('prev', '上一页', '', offset === 0)}
    第 ${offset / size + 1} / ${Math.ceil(total / size)} 页
    ${trigger('next', '下一页', '', offset + size >= total)}
  </div>`
}

function studentRow(s: GrowthSummary) {
  return `<button type="button" class="growth-row" data-action="growth-open" data-id="${esc(s.id)}">
    <span class="growth-name"><span class="avatar" aria-hidden="true">${esc(Array.from(s.username)[0]?.toUpperCase())}</span>
      <span><strong>${esc(s.username)}</strong><small>通过 ${s.completedCount} 关 · ${s.xp} XP</small></span></span>
    <span><small>项目验收 / 参与</small><strong>${s.acceptedCount} / ${s.projectCount}</strong></span>
    <span><small>贡献证据</small><strong>${s.contributionCount} 项</strong></span>
    <span><small>协作经历</small><strong>带队 ${s.leaderCount} 次</strong><small>负责 ${s.milestoneCount} 个里程碑</small></span>
    <span><small>已确认实收</small><strong class="growth-received">${money(s.receivedFen)}</strong></span>
    <span><small>待收</small><strong>${money(s.pendingFen)}</strong>${s.disputedFen ? '<small class="growth-issue">含异议款</small>' : ''}</span>
    <svg viewBox="0 0 20 20" width="16" height="16" fill="none" stroke="currentColor" stroke-width="1.6" aria-hidden="true"><path d="m7 4 6 6-6 6"/></svg>
  </button>`
}

function roster(list: GrowthList, filters: Filters, offset: number) {
  const organizations = Object.fromEntries(list.organizations.map(org =>
    [org.id, (org.kind === 'class' ? '班级 · ' : '小组 · ') + org.title]))
  const filtered = filters.q || filters.organizationId
  return `<section class="panel growth-list">
    <div class="panel-heading">
      <div><h2>学生名册</h2><p>选择学生查看学习、专项评级、项目证据与收入。组织筛选只限定名单，数据涵盖该生的全部经历。</p></div>
      ${badge('共 ' + list.total + ' 人')}
    </div>
    <form class="growth-filters" data-form="growth-search">
      ${input('q', '学生用户名', filters.q, 'type="search" placeholder="输入全部或部分用户名" autocomplete="off"')}
      ${select('organizationId', '所属组织', filters.organizationId, { '': '全部班级和小组', ...organizations })}
      <div><button type="submit" class="button primary">查询</button>${trigger('reset', '重置')}</div>
    </form>
    ${list.items.length ? `<div class="growth-table" tabindex="-1">
      <div class="growth-row growth-columns" aria-hidden="true"><span>学生与学习进度</span><span>项目验收 / 参与</span>
        <span>贡献证据</span><span>协作经历</span><span>已确认实收</span><span>待收</span></div>
      ${list.items.map(studentRow).join('')}</div>`
    : `<p class="empty">${filtered ? '没有符合条件的学生，请调整用户名或所属组织。' : '暂无学生账号。学生注册后可在此查看成长记录。'}</p>`}
    ${pagination(list.total, offset, listSize)}
  </section>`
}

function overview(p: GrowthProfile) {
  return `<section class="panel growth-head">
    <div class="panel-heading">
      <div><p class="eyebrow">成长档案</p><h2>${esc(p.username)}</h2>
        <p>${p.xp} XP · 通过 ${p.completedCount} / ${p.taskCount} 关（当前目录，含旧版通过记录）</p></div>
      ${p.lastActivityAt ? `<small>本人最近活动 ${stamp(p.lastActivityAt)}</small>` : ''}
    </div>
    <div class="growth-stats">
      <div><small>验收通过 / 参与</small><strong>${p.acceptedCount} / ${p.projectCount} 项</strong><small>按期提交通过版本 ${p.onTimeCount} 项</small></div>
      <div><small>有个人贡献证据</small><strong>${p.contributionCount} 项</strong><small>退回后本人更新贡献 ${p.followupCount} 项</small></div>
      <div><small>共同确认分工的搭档</small><strong>${p.collaboratorCount} 人</strong><small>本人担任组长 ${p.leaderCount} 次</small></div>
      <div><small>本人负责的里程碑</small><strong>${p.milestoneCount} 个</strong><small>仅计已验收的项目</small></div>
    </div>
    <p class="growth-foot">已验收的项目中，首版通过 ${p.firstPassCount} 项，退回后通过 ${p.revisedCount} 项。</p>
  </section>`
}

function income(p: GrowthProfile) {
  return `<section class="panel growth-income">
    <div class="panel-heading"><h2>收入明细</h2><small>人民币元</small></div>
    <dl>
      <dt>已验收份额</dt><dd>${money(p.earnedFen)}</dd>
      <dt>已确认实收</dt><dd class="growth-received">${money(p.receivedFen)}</dd>
      <dt>待收</dt><dd>${money(p.pendingFen)}</dd>
      ${p.disputedFen ? `<dt class="growth-issue">其中有异议</dt><dd class="growth-issue">${money(p.disputedFen)}</dd>` : ''}
    </dl>
    <p class="growth-foot">仅学生本人确认到账后计入实收。未验收的约定份额暂不计入待收。逐笔状态见实战记录。</p>
  </section>`
}

function trend(months: GrowthMonth[]) {
  const peakJobs = Math.max(1, ...months.map(m => m.acceptedCount))
  const peakIncome = Math.max(1, ...months.map(m => m.receivedFen))
  const bar = (value: number, max: number, display: string) =>
    `<span><span class="growth-track" aria-hidden="true"><i style="width:${100 * value / max}%"></i></span>${display}</span>`
  return `<section class="panel growth-trend">
    <div class="panel-heading"><h2>近六个月趋势</h2><small>北京时间</small></div>
    <div class="growth-month"><small>月份</small><small>验收通过</small><small>已确认实收</small></div>
    ${months.map(m => `<div class="growth-month"><time>${esc(m.month)}</time>
      ${bar(m.acceptedCount, peakJobs, m.acceptedCount + ' 项')}${bar(m.receivedFen, peakIncome, money(m.receivedFen))}</div>`).join('')}
  </section>`
}

function abilities(p: GrowthProfile, dimensions: Labels) {
  const rated = p.abilities.filter(a => a.level != null)
  const ungraded = p.abilities.filter(a => a.level == null)
  const dimension = (key: string) => esc(dimensions[key] ?? key)
  return `<section class="panel growth-abilities">
    <div class="panel-heading"><div><h2>正式能力等级</h2>
      <p>仅展示已生效的专项评级。项目数量、团队反馈和收入只记录经历，不能替代评级。</p></div></div>
    <div class="growth-body">
      ${rated.map(a => `<div class="growth-result">
        <div class="growth-line"><strong>${dimension(a.dimension)}</strong>${badge(a.level + ' 级', 'success')}</div>
        <small>${[a.earnedAt && stamp(a.earnedAt), a.rubricVersion && '评分标准第 ' + a.rubricVersion + ' 版'].filter(Boolean).join(' · ')}</small>
        ${a.evidence ? `<details><summary>评级依据</summary><p class="multiline">${esc(a.evidence)}</p></details>` : ''}
      </div>`).join('') || '<p class="muted">尚无生效的能力等级。</p>'}
      ${ungraded.length ? `<p class="growth-foot">未获评　${ungraded.map(a => dimension(a.dimension)).join('、')}</p>` : ''}
    </div>
  </section>`
}

function personal(p: GrowthProfile, statuses: Labels) {
  const labels: Labels = { ...statuses, verification_pending: '待核验', pending_review: '待评审', changes_requested: '待修改',
    rating_pending: '待申请评级', effective: '评级已生效' }
  return `<section class="panel growth-personal">
    <div class="panel-heading"><div><h2>个人项目挑战 · ${p.personalCount} 项</h2>
      <p>每项显示最近一次提交及状态，最多展示最近 10 项。</p></div></div>
    <div class="growth-body">
      ${p.personalProjects.map(project => `<div class="growth-result">
        <div class="growth-line"><strong>${esc(project.title)}</strong>${badge(labels[project.status] ?? project.status)}</div>
        <small>${stamp(project.createdAt)} · 提交 ${project.attempts} 次</small>
        ${project.commitUrl ? `<p>${link(project.commitUrl, '查看提交 ↗')}</p>` : ''}
      </div>`).join('') || '<p class="muted">尚未提交个人项目。</p>'}
    </div>
  </section>`
}

function share(p: GrowthProject) {
  const amount = money(p.shareFen)
  if (p.status !== 'accepted') return '约定份额 ' + amount + ' · 尚未验收'
  if (!p.shareFen) return '份额为 0 元，无需结算'
  if (p.payoutStatus === 'confirmed') {
    return `<strong class="growth-received">实收 ${amount}</strong>${p.receivedAt ? ' · ' + stamp(p.receivedAt) + ' 确认到账' : ''}`
  }
  return `<strong>待收 ${amount}</strong> ${p.payoutStatus ? badge(payoutLabels[p.payoutStatus], 'pending') : ''}`
}

function experience(p: GrowthProject, index: number) {
  const style = p.status === 'accepted' ? 'success' : 'pending'
  return `<article class="growth-project" data-job-id="${esc(p.jobId)}">
    <div class="growth-line"><h3>${esc(p.title)}</h3>${badge(jobStatusLabels[p.status], style)}</div>
    <p class="muted">${esc(p.groupName)} · ${p.isLeader ? '组长' : '组员'}${p.projectTitle ? ' · ' + esc(p.projectTitle) : ''}</p>
    <p class="multiline"><strong>本人职责　</strong>${esc(p.duty)}</p>
    <p class="growth-share">${share(p)}</p>
    <details ${index === 0 ? 'open' : ''}>
      <summary>个人贡献与验收记录 · ${p.milestones.length} 个里程碑</summary>
      <p class="muted">${stamp(p.confirmedAt)} 确认分工 · 截止 ${stamp(p.dueAt)}</p>
      ${p.contribution ? `<p class="multiline">${esc(p.contribution.summary)}</p>
        <p>${link(p.contribution.url, '查看个人贡献证据 ↗')} <small>${stamp(p.contribution.createdAt)}</small>
          ${p.followedUp ? badge('退回后本人已更新贡献', 'success') : ''}</p>`
        : '<p class="muted">尚无个人贡献证据。</p>'}
      ${p.version ? `<p>${p.commitUrl ? link(p.commitUrl, '团队交付第 ' + p.version + ' 版 ↗') : '团队交付第 ' + p.version + ' 版'}
        ${p.deliveredAt ? ' · ' + stamp(p.deliveredAt) : ''}${p.onTime == null ? '' : p.onTime ? ' · 按期提交' : ' · 逾期提交'}</p>` : '<p class="muted">小组尚未交付。</p>'}
      <ol class="growth-milestones">${p.milestones.map(m => `<li>
        <div class="growth-line"><strong>${esc(m.title)}</strong>${m.passed == null ? badge('未验收') : m.passed ? badge('通过', 'success') : badge('需修改', 'pending')}</div>
        ${m.previousIssue ? `<p class="multiline muted">此前问题　${esc(m.previousIssue)}</p>` : ''}
        ${m.feedback ? `<p class="multiline">验收反馈　${esc(m.feedback)}</p>` : ''}
      </li>`).join('')}</ol>
      ${p.feedback ? `<p class="multiline"><strong>团队总评　</strong>${esc(p.feedback)}</p>` : ''}
    </details>
    <div class="growth-line"><small>${p.acceptedAt ? stamp(p.acceptedAt) + ' 验收通过' : stamp(p.updatedAt) + ' 更新'}</small>
      ${trigger('job', '查看小组任务', p.jobId)}</div>
  </article>`
}

function replayHistory(items: ReplaySubmission[] | undefined, catalog?: Batch['upserts']) {
  const names = new Map([...(catalog?.tasks ?? []), ...(catalog?.projects ?? [])].map(item => [item.id, item.title]))
  const empty = items ? '还没有需要核验的提交。' : '暂时无法读取核验记录，请稍后刷新。'
  return `<section class="panel growth-replays">
    <div class="panel-heading">
      <div><h2>作业提交核验</h2><p>最近 10 次 GitHub 固定版本的核验结果。MySQL 关卡由学生在本机只读自测，平台只核对文件摘要和 SQL。</p></div>
      ${trigger('replays', '刷新结果')}
    </div>
    <div class="growth-body">
      ${items?.map(entry => {
        const src = /^https:\/\/github\.com\/[\w.-]+\/[\w.-]+$/i.test(entry.repository) && /^[a-f0-9]{40}$/i.test(entry.commitSha)
          ? entry.repository + '/tree/' + entry.commitSha + '/' + (entry.directory || '').split('/').map(encodeURIComponent).join('/') : ''
        return `<div class="growth-result">
          <div class="growth-line">
            <strong>${esc(names.get(entry.taskId) ?? entry.taskId)}</strong>
            <small>${stamp(entry.createdAt)} · 任务 v${esc(entry.taskVersion)} · 规则 v${esc(entry.ruleVersion)}
              ${src ? ' · ' + link(src, '查看 ' + entry.commitSha.slice(0, 8) + ' ↗') : ''}</small>
          </div>
          ${replayReport(entry.replay, entry.taskId)}
        </div>`
      }).join('') || `<p class="muted">${empty}</p>`}
    </div>
  </section>`
}

function profile(p: GrowthProfile, offset: number, dimensions: Labels, statuses: Labels, replays: string) {
  return `<div class="growth-profile" data-user-id="${esc(p.id)}">
    <div>${trigger('back', '← 返回学生名册')}</div>
    ${overview(p)}
    ${replays}
    <div class="growth-grid">${trend(p.months)}${income(p)}</div>
    <div class="growth-grid">
      <section class="panel growth-history" tabindex="-1">
        <div class="panel-heading"><div><h2>小组实战记录 · ${p.total} 项</h2>
          <p>仅统计本人已确认分工的项目，每项计一次。通过验收后以通过版本为准。</p></div></div>
        ${p.items.map(experience).join('') || '<p class="empty">尚未在小组任务中确认分工。</p>'}
        ${pagination(p.total, offset, projectSize)}
      </section>
      <div class="growth-aside">${abilities(p, dimensions)}${personal(p, statuses)}</div>
    </div>
  </div>`
}

// Refreshing may remove the last matching student or the last confirmed duty.
async function paged<T extends { total: number }>(path: string, size: number, offset: number, filters?: Filters) {
  const read = (start: number) => {
    const params = new URLSearchParams({ ...filters, limit: String(size), offset: String(start) })
    return request<T>(path + '?' + params)
  }
  let data = await read(offset)
  if (offset && offset >= data.total) {
    offset = Math.max(0, Math.floor((data.total - 1) / size) * size)
    if (data.total) data = await read(offset)
  }
  return { data, offset }
}

export class GrowthAdmin {
  private list?: GrowthList
  private filters = initialFilters
  private offset = 0
  private student?: GrowthProfile
  private replays?: ReplaySubmission[]
  private projectOffset = 0
  private focus = ''
  private jobId = ''
  task?: JobAdmin

  view(dimensions: Labels, statuses: Labels, catalog?: Batch['upserts']) {
    const content = this.student ? profile(this.student, this.projectOffset, dimensions, statuses, replayHistory(this.replays, catalog))
      : this.list ? roster(this.list, this.filters, this.offset)
        : '<section class="panel empty">暂时无法查看学生名册，请刷新重试。</section>'
    return '<div class="growth">' + content + '</div>'
  }

  afterRender(root: HTMLElement) {
    if (!this.focus) return
    const target = root.querySelector<HTMLElement>(this.focus)
    target?.scrollIntoView({ block: this.focus.startsWith('.') ? 'start' : 'nearest' })
    target?.focus({ preventScroll: true })
    this.focus = ''
  }

  private async roster(filters: Filters, start: number) {
    const page = await paged<GrowthList>('/api/admin/growth', listSize, start, filters)
    this.list = page.data
    this.filters = filters
    this.offset = page.offset
    this.student = undefined
    this.replays = undefined
  }

  private async readReplays(id: string) {
    const result = await request<{ items: ReplaySubmission[] }>('/api/admin/users/' + encodeURIComponent(id) + '/replays?limit=10')
    return (result.items ?? []).filter(item => item.userId === id && item.replay)
  }

  private async showStudent(id: string, start: number) {
    const [page, replays] = await Promise.all([
      paged<GrowthProfile>('/api/growth/' + encodeURIComponent(id), projectSize, start),
      this.readReplays(id).catch(() => undefined),
    ])
    if (page.data.scope !== 'admin' || page.data.id !== id) {
      throw new APIError('无法读取该学生的完整档案，请刷新名册。', 403, 'FORBIDDEN')
    }
    this.student = page.data
    this.replays = replays
    this.projectOffset = page.offset
  }

  load() {
    if (this.task) return this.task.load()
    if (this.student) return this.showStudent(this.student.id, this.projectOffset)
    return this.roster(this.filters, this.offset)
  }

  search(values: FormData) {
    return this.roster({ q: get(values, 'q'), organizationId: get(values, 'organizationId') }, 0)
  }

  async action(button: HTMLButtonElement) {
    const { action, id } = button.dataset
    switch (action) {
      case 'growth-open':
        await this.showStudent(id!, 0)
        this.focus = '[data-action=growth-back]'
        break
      case 'growth-replays':
        if (this.student) {
          this.replays = await this.readReplays(this.student.id)
          this.focus = '[data-action=growth-replays]'
        }
        break
      case 'growth-back': {
        const student = this.student!
        await this.roster(this.filters, this.offset)
        this.focus = '[data-action=growth-open][data-id="' + CSS.escape(student.id) + '"]'
        break
      }
      case 'growth-reset': return this.roster(initialFilters, 0)
      case 'growth-job': {
        const task = new JobAdmin('← 返回成长档案')
        await task.open(id!)
        this.task = task
        this.jobId = id!
        break
      }
      case 'job-back':
        await this.showStudent(this.student!.id, this.projectOffset)
        this.task = undefined
        this.focus = '[data-action=growth-job][data-id="' + CSS.escape(this.jobId) + '"]'
        break
      case 'growth-next':
      case 'growth-prev': {
        const direction = action === 'growth-next' ? 1 : -1
        if (this.student) {
          await this.showStudent(this.student.id, Math.max(0, this.projectOffset + direction * projectSize))
          this.focus = '.growth-history'
        } else {
          await this.roster(this.filters, Math.max(0, this.offset + direction * listSize))
          this.focus = '.growth-table'
        }
      }
    }
  }
}
