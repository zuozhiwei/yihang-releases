import { request, type Entity } from './api'
import { area, escape as esc, get, input, select } from './editor'
import { JobMatching, milestoneSkills } from './job-match'
import { readInvitation, recruitmentView } from './job-invites'
import { jobSkillLabels, type JobSkill } from '../../../packages/contracts/jobMatch'
import {
  jobExample, jobStatusLabels, paymentMethods, payoutLabels, settlementLabels,
  type Job, type JobActions, type JobDelivery, type JobMember, type JobPayout,
  type JobPublish, type JobSummary, type PaymentMethod, type PaymentRecord,
} from '../../../packages/contracts/jobs'
import './jobs.css'

type Page = { items: JobSummary[]; total: number }
type Draft = Omit<JobPublish, 'budgetFen'> & { budget: string }
const pageSize = 20
const scopes = { all: '全部任务', review: '待我验收', settlement: '待结清', published: '我发布的', open: '待认领' }
const noTasks: Record<keyof typeof scopes, string> = {
  all: '这里还没有任务。新建任务时可以一键填入示例，再按需要修改。',
  review: '暂无待你验收的交付。已处理的版本可在「我发布的」查看。',
  settlement: '你没有待结清的任务。已结清的记录可在「全部任务」查看。',
  published: '你还没有发布过小组任务。',
  open: '当前没有待认领的任务。',
}
const num = new Intl.NumberFormat('zh-CN', { style: 'currency', currency: 'CNY' })
const time = new Intl.DateTimeFormat('zh-CN', { dateStyle: 'medium', timeStyle: 'short' })
export const money = (fen: number) => num.format(fen / 100)
export const stamp = (value: string) => time.format(new Date(value))
const required = (length: number) => 'required maxlength="' + length + '"'
const url = (id: string) => '/api/jobs/' + encodeURIComponent(id)
const trigger = (name: string, label: string, style = '', extra = '') =>
  `<button type="button" data-action="job-${name}" class="button ${style}" ${extra}>${label}</button>`
const errorBox = '<p class="job-form-error" role="alert"></p>'
const learnURL = esc((import.meta.env.VITE_ALLSTACK_API ?? '').replace(/\/$/, '') + '/learn/')
const groupGuide = `<p class="job-description job-group-guide">
  <a href="${learnURL}" target="_blank" rel="noopener noreferrer">管理小组 ↗</a>
  用同一账号进入学习端「师父与同学」，创建小组、分享邀请码，成员加入后指定组长。
</p>`
const badge = (status: Job['status']) => {
  const style = { submitted: 'submitted', open: 'open', accepted: 'success', working: 'success', planning: 'pending', changes_requested: 'returned', cancelled: '' }
  return `<span class="badge ${style[status]}">${jobStatusLabels[status]}</span>`
}
function paymentBadge(status: keyof typeof payoutLabels | keyof typeof settlementLabels) {
  const style = { pending: 'pending', recorded: 'submitted', disputed: 'returned', confirmed: 'success', settled: 'success' }
  return `<span class="badge ${style[status]}">${status === 'confirmed' ? payoutLabels[status] : settlementLabels[status]}</span>`
}
const deadline = (job: JobSummary) => {
  const late = Date.parse(job.dueAt) < Date.now() && !['accepted', 'cancelled'].includes(job.status)
  return `<span class="${late ? 'job-deadline' : ''}">${stamp(job.dueAt)}${late ? ' · 已逾期' : ''}</span>`
}
const canMatch = (job: Job) => job.status === 'open' && Date.parse(job.dueAt) > Date.now()
  && (job.actions.includes('invite_start') || job.actions.includes('invite_add'))

function changeJob<K extends keyof JobActions>(job: Job, action: K, data: JobActions[K]) {
  if (!job.actions.includes(action)) throw new Error('当前无法执行此操作，请刷新任务。')
  return request<Job>(url(job.id) + '/' + action, 'POST', { revision: job.revision, ...data })
}

export function link(target: string, text: string) {
  try {
    const parsed = new URL(target)
    if (parsed.protocol === 'https:' && !parsed.username && !parsed.password) {
      return `<a href="${esc(parsed.href)}" target="_blank" rel="noopener noreferrer">${esc(text)}</a>`
    }
  } catch { /* Legacy or invalid links are shown as plain text. */ }
  return esc(target)
}

function blank(): Draft {
  const date = new Date()
  date.setDate(date.getDate() + 7)
  date.setHours(18, 0, 0, 0)
  return {
    title: '', description: '', budget: '0', milestones: [{ title: '', criteria: '' }],
    dueAt: new Date(date.valueOf() - date.getTimezoneOffset() * 60000).toISOString().slice(0, 16),
  }
}

function allowExample(draft: Draft) {
  return !draft.title && !draft.description && draft.milestones.length === 1 &&
    !draft.milestones[0].title && !draft.milestones[0].criteria && !draft.milestones[0].skills?.length
}

function readDraft(values: FormData): Draft {
  const titles = values.getAll('milestone')
  const checks = values.getAll('criteria')
  return {
    title: String(values.get('title') ?? ''), description: String(values.get('description') ?? ''),
    dueAt: get(values, 'dueAt'), budget: get(values, 'budget'), projectId: get(values, 'projectId'),
    milestones: titles.map((title, i) => {
      const skills = values.getAll('skills-' + i).map(String)
      return { title: String(title), criteria: String(checks[i]), skills: skills.length ? skills : undefined }
    }),
  }
}

function publication(draft: Draft): JobPublish {
  const due = new Date(draft.dueAt)
  if (!Number.isFinite(due.valueOf()) || due.valueOf() <= Date.now()) throw new Error('请设置将来的截止时间。')
  const match = /^(\d+)(?:\.(\d{1,2}))?$/.exec(draft.budget)
  if (!match) throw new Error('预算请填写非负金额，最多两位小数。')
  const budgetFen = Number(match[1]) * 100 + Number((match[2] ?? '').padEnd(2, '0'))
  if (budgetFen > 100_000_000) throw new Error('预算不能超过 100 万元。')
  return {
    title: draft.title.trim(), description: draft.description.trim(), projectId: draft.projectId || undefined,
    dueAt: due.toISOString(), budgetFen,
    milestones: draft.milestones.map(m => ({ ...m, title: m.title.trim(), criteria: m.criteria.trim() })),
  }
}

function publishView(draft: Draft, projects: Pick<Entity,'id'|'title'>[], matching: JobMatching) {
  return `<section class="panel">
    <div class="panel-heading">
      <div><h2>新建任务</h2><p>填写里程碑后可预览推荐组队。发布后，组长可以在任务大厅代表小组认领。</p></div>
      ${trigger('example', '填入库存筛选示例', 'small', allowExample(draft) ? '' : 'disabled title="示例只能填入空白任务"')}
    </div>
    <form class="job-section" data-form="job-publish">
      <div class="job-workspace">
        <div>
          ${input('title', '任务名称', draft.title, required(80) + ' placeholder="需要小组完成什么？"')}
          ${area('description', '需求与交付范围', draft.description, 5, required(3000) + ' placeholder="写明使用者、主要场景、交付物和不在本次范围内的内容。"')}
          ${select('projectId', '关联参考项目（可选）', draft.projectId, { '': '独立任务', ...Object.fromEntries(projects.map(p => [p.id, p.title])) })}
        </div>
        <div>
          ${input('dueAt', '截止时间（本地时间）', draft.dueAt, 'type="datetime-local" required')}
          ${input('budget', '预算（元）', draft.budget, 'type="number" min="0" max="1000000" step="0.01" required')}
          <p class="job-description">填 0 表示练习。验收通过后按约定份额逐人登记线下付款，成员确认到账后结清。平台不会转账。</p>
          <p class="callout">请仅发布允许公开源码的任务。交付时需要固定的 GitHub 提交链接，请勿包含个人信息、密钥或客户资料。</p>
        </div>
      </div>
      <div class="separated"><h3>里程碑与验收标准</h3><p>每项写明操作步骤和可观察的结果，交付后由你逐项验收。</p></div>
      ${draft.milestones.map((m, i) => `<fieldset>
        <legend>里程碑 ${i + 1}</legend>
        ${input('milestone', '里程碑名称', m.title, required(80))}
        ${area('criteria', '验收标准', m.criteria, 3, required(1000))}
        ${milestoneSkills(m, i)}
        ${draft.milestones.length > 1 ? trigger('remove', '移除这项', 'small subtle', 'data-index="' + i + '"') : ''}
      </fieldset>`).join('')}
      ${trigger('add', '＋ 添加里程碑', 'small', draft.milestones.length >= 8 ? 'disabled' : '')} <small>${draft.milestones.length} / 8</small>
      ${matching.view()}
      <div class="form-actions separated"><button type="submit" class="button primary">发布任务</button>
      ${trigger('back', '返回列表')}<small>发布前请复查金额、截止时间和验收要求。</small></div>
      ${errorBox}
    </form>
  </section>`
}

function board(page: Page, scope: keyof typeof scopes, offset: number) {
  if(scope==='all'&&!page.total)return `<section class="panel empty">
    <h2>发布第一项小组任务</h2>
    <p>从一项练习开始，写清交付目标和验收条件。发布后就能邀请同学组队。</p>
    ${trigger('new', '新建任务', 'primary')}</section>`
  return `<section class="panel">
    <div class="panel-heading">
      <div><h2>任务大厅</h2><p>发布任务，跟进分工与贡献，按固定版本验收和登记线下付款。</p></div>
      ${trigger('new', '新建任务', 'primary')}
    </div>
    <div class="job-section">${groupGuide}</div>
    <div class="job-section job-row">
      <div class="tabs" role="group" aria-label="任务范围">${Object.entries(scopes).map(([key, label]) =>
        trigger('scope', label, '', `data-scope="${key}" aria-pressed="${key === scope}"`)).join('')}</div>
      <small>共 ${page.total} 项</small>
    </div>
    ${page.items.length ? `<div class="job-board">${page.items.map(job => `
      <button class="job-board-button" data-action="job-open" data-id="${esc(job.id)}">
        <span><strong>${esc(job.title)}</strong><small>${esc(job.publisherName)} 发布 · ${job.budgetFen ? money(job.budgetFen) : '练习任务'}</small></span>
        <span>${esc(job.groupName || '—')}<small>${job.settlement
          ? `已验收 · 已确认到账 ${job.settlement.confirmedCount}/${job.settlement.totalCount} 人`
          : job.recruiting ? '暂停公开认领' : job.groupId ? `已确认 ${job.confirmedCount}/${job.participantCount} 人 · 交付 ${job.deliveryCount} 次` : '暂无小组'}</small></span>
        <span>${deadline(job)}<small>截止时间</small></span>
        ${job.recruiting ? '<span class="badge pending">邀请组队中</span>' : job.settlement ? paymentBadge(job.settlement.status) : badge(job.status)}
        <svg viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.6" aria-hidden="true"><path d="m7 4 6 6-6 6"/></svg>
      </button>`).join('')}</div>` : `<div class="empty">${noTasks[scope]}</div>`}
    ${offset || page.total > pageSize ? `<div class="pagination">
      ${trigger('prev', '上一页', 'small', offset ? '' : 'disabled')}
      第 ${offset / pageSize + 1} 页
      ${trigger('next', '下一页', 'small', offset + pageSize < page.total ? '' : 'disabled')}
    </div>` : ''}
  </section>`
}

function contributions(job: Job, members: JobMember[], leaderId?: string) {
  return members.map(member => `<div class="job-record">
    <div class="job-row"><strong>${esc(member.username)}${leaderId === member.userId ? ' · 组长' : ''}</strong>
      <span class="badge ${member.confirmedAt ? 'success' : 'pending'}">${member.confirmedAt ? '已确认分工' : '待确认分工'}</span></div>
    <p class="multiline">${esc(member.duty)}</p>
    <p class="job-description">${member.milestones.map(index => esc(job.milestones[index]?.title)).join('、')}${job.budgetFen ? ' · 约定 ' + money(member.shareFen) : ''}</p>
    ${member.contribution ? `<p class="multiline">${esc(member.contribution.summary)}</p>
      <p>${link(member.contribution.url, '查看贡献证据')} <small>${stamp(member.contribution.createdAt)}</small></p>` : '<p class="job-description">尚未补充贡献证据。</p>'}
  </div>`).join('')
}

function deliveryView(job: Job, delivery: JobDelivery, expanded: boolean) {
  const { review } = delivery
  return `<details class="job-delivery"${expanded ? ' open' : ''}>
    <summary>第 ${delivery.version} 版 <small>${esc(delivery.leaderName)} · ${stamp(delivery.createdAt)}</small> ${badge(review?.decision ?? 'submitted')}</summary>
    <dl class="evidence">
      <dt>固定版本</dt><dd>${link(delivery.commitUrl, delivery.commitUrl)}
        ${delivery.repositoryId ? `<br><small>GitHub 已核验公开仓库 #${esc(String(delivery.repositoryId))} 和提交存在。功能和成员贡献由发布人核对。</small>` : ''}</dd>
      <dt>交付说明</dt><dd class="multiline">${esc(delivery.summary)}</dd>
      <dt>复跑步骤</dt><dd class="multiline">${esc(delivery.testNotes)}</dd>
    </dl>
    <details class="separated"><summary>交付时的分工与证据 · ${delivery.members.length} 人</summary>
      ${contributions(job, delivery.members, delivery.leaderId)}
    </details>
    ${review ? `<div class="separated"><strong>验收记录</strong> <small>${esc(review.reviewerName)} · ${stamp(review.createdAt)}</small>
      <p class="multiline">${esc(review.feedback)}</p>
      ${review.checks.map((check, i) => `<div class="job-record"><div class="job-row">
        <strong>${esc(job.milestones[i]?.title)}</strong>
        <span class="badge ${check.passed ? 'success' : 'returned'}">${check.passed ? '通过' : '待修改'}</span></div>
        <p class="multiline">${esc(check.feedback)}</p></div>`).join('')}
    </div>` : ''}
  </details>`
}

function reviewForm(job: Job, delivery: JobDelivery, saved: FormData) {
  const checked = (name: string, value: string) => saved.get(name) === value ? 'checked' : ''
  return `<form class="job-review" data-form="job-review" data-version="${delivery.version}">
    <h3>验收第 ${delivery.version} 版</h3>
    <p class="muted">检出上方固定版本，核对成员证据并按说明复跑。任一项未通过，任务将退回小组修改。</p>
    ${job.milestones.map((milestone, i) => `<fieldset>
      <legend>${i + 1}. ${esc(milestone.title)}</legend>
      <p class="multiline">${esc(milestone.criteria)}</p>
      <div class="job-actions">
        <label class="check"><input type="radio" name="check-${i}" value="passed" required ${checked('check-' + i, 'passed')}>通过</label>
        <label class="check reject"><input type="radio" name="check-${i}" value="changes_requested" required ${checked('check-' + i, 'changes_requested')}>需修改</label>
      </div>
      ${area('feedback-' + i, '复验记录', saved.get('feedback-' + i), 2, required(1000) + ' placeholder="写明实际结果、复现步骤或修改建议。"')}
    </fieldset>`).join('')}
    ${area('feedback', '总评', saved.get('feedback'), 3, required(2000))}
    ${job.budgetFen ? `<p class="callout">验收通过后，${money(job.budgetFen)} 的分配金额将按第 ${delivery.version} 版分工锁定。请先核对各成员份额。</p>` : ''}
    <label class="check"><input type="checkbox" name="verified" required ${checked('verified', 'on')}>我已核对本次固定提交，并按验收标准复跑。</label>
    <div class="form-actions"><button type="submit" class="button primary">提交验收结果</button><small data-review-progress></small></div>
    ${errorBox}
  </form>`
}

const canRecord = (payout: JobPayout) => payout.amountFen > 0 && (payout.status === 'pending' || payout.status === 'disputed')
// A new dispute starts a fresh form even when the same member is paid again.
const paymentDraft = (payout: JobPayout) => ['job-payment', payout.userId, payout.history.at(-1)?.attempt ?? 0].join('/')

function paymentEntry(entry: PaymentRecord, historical = false) {
  return `<div class="job-payment-entry">
    <div class="job-row"><strong>第 ${entry.attempt} 次登记 · ${paymentMethods[entry.method]}</strong>${historical ? paymentBadge(entry.status) : ''}</div>
    <p>付款于 ${stamp(entry.paidAt)} · 登记于 ${stamp(entry.recordedAt)}</p>
    ${entry.note ? `<p class="multiline">备注　${esc(entry.note)}</p>` : ''}
    ${entry.respondedAt ? `<p>${stamp(entry.respondedAt)} ${entry.status === 'confirmed' ? '确认收款' : '提出异议'}</p>` : ''}
    ${entry.reason ? `<p class="multiline job-deadline">异议原因　${esc(entry.reason)}</p>` : ''}
  </div>`
}

function paymentForm(payout: JobPayout, saved: FormData) {
  const correcting = payout.status === 'disputed'
  return `<form data-form="job-payment" data-user-id="${esc(payout.userId)}" autocomplete="off">
    ${correcting ? '<p class="job-description">请先与成员核实异议，再更正登记。请勿重复付款，原记录会保留。</p>' : ''}
    <div class="fields">
      ${select('method', '付款方式', saved.get('method'), { '': '请选择方式', ...paymentMethods })}
      ${input('paidAt', '实际付款时间（本地时间）', saved.get('paidAt'), 'type="datetime-local" required')}
    </div>
    ${area('note', '备注（可选，仅双方可见）', saved.get('note'), 2, 'maxlength="200" placeholder="请勿填写卡号、账号、流水号或联系方式等敏感信息。"')}
    <label class="check"><input type="checkbox" name="paid" required ${saved.has('paid') ? 'checked' : ''}>
      我已核对收款人，并已在线下向 ${esc(payout.username)} 支付 ${money(payout.amountFen)}。</label>
    <div class="form-actions"><button type="submit" class="button primary">${correcting ? '重新登记' : '登记已付款'}</button>
      <small>仅作登记，平台不会转账。</small></div>
    ${errorBox}
  </form>`
}

function settlementView(job: Job, userId: string, saved: (form: string) => FormData) {
  if (job.status !== 'accepted') return ''
  if (!job.budgetFen) return '<p class="callout">练习任务预算为 0 元，无需付款或确认收款。</p>'
  const summary = job.settlement
  const delivery = job.deliveries.at(-1)
  if (!summary || !delivery) return '<p class="callout">暂时无法读取结算信息，请刷新任务。</p>'
  const owner = job.publisherId === userId
  const priority = { disputed: 0, pending: 1, recorded: 2, confirmed: 3 }
  const payouts = job.payouts.filter(p => owner || p.userId === userId).sort((a, b) => priority[a.status] - priority[b.status])
  const zeroShare = delivery.members.filter(m => m.shareFen === 0)
  const canPay = owner && job.actions.includes('record_payment')
  return `<section class="panel job-settlement">
    <div class="panel-heading"><div><h2>线下结算</h2><p>按已验收的第 ${delivery.version} 版分工锁定金额。平台不会转账。</p></div>
      ${paymentBadge(summary.status)}</div>
    <div class="job-section">
      <div class="job-balance">
        <div><small>已登记（含已确认）</small><strong>${money(summary.recordedFen)}</strong></div>
        <div><small>已确认到账</small><strong>${money(summary.confirmedFen)}</strong></div>
        <div><small>已确认人数</small><strong>${summary.confirmedCount} / ${summary.totalCount}</strong></div>
      </div>
      ${summary.status === 'disputed' ? '<p class="job-description">存在异议的款项暂不计入已登记金额。</p>' : ''}
      ${zeroShare.length ? `<p class="job-description">${zeroShare.map(m => esc(m.username)).join('、')} 的份额为 0 元，无需登记或确认。</p>` : ''}
      ${owner ? (canPay ? '<p class="job-description">请逐人核对实际付款信息。成员在学习端确认全额到账后，该笔款项结清。</p>' : '')
        : payouts.length ? `<p class="job-description">仅显示你的收款明细。请用同一账号前往<a href="${learnURL}" target="_blank" rel="noopener noreferrer">学习端小组任务 ↗</a>确认收款或提出异议。</p>`
          : '<p class="job-description">你在本任务中没有应收款项。登记明细仅付款人和对应收款人可见。</p>'}
      ${payouts.map(p => {
        const [latest, ...previous] = [...p.history].reverse()
        return `<div class="job-payout" data-payee="${esc(p.userId)}">
          <div class="job-row"><h3>${esc(p.username)}</h3><strong>${money(p.amountFen)}</strong>${paymentBadge(p.status)}</div>
          ${latest ? paymentEntry(latest) : ''}
          ${previous.length ? `<details><summary>查看以往登记（${previous.length} 次）</summary>${previous.map(entry => paymentEntry(entry, true)).join('')}</details>` : ''}
          ${canPay && canRecord(p) ? paymentForm(p, saved(paymentDraft(p))) : ''}
        </div>`
      }).join('')}
    </div>
  </section>`
}

function jobDetail(job: Job, drafts: Map<string, FormData>, userId: string, backLabel: string, matching: JobMatching) {
  const ask = (action: keyof JobActions) => job.actions.includes(action)
  const latest = job.deliveries.at(-1)
  const canReview = ask('review') && latest && !latest.review
  const saved = (form: string) => drafts.get(draftKey(job, form)) ?? new FormData()
  const handBack = ask('release') ? 'release' : ask('cancel') ? 'cancel' : ''
  const deliveries = job.deliveries.length ? `<section class="panel">
    <div class="panel-heading"><h2>版本与验收</h2><small>共交付 ${job.deliveries.length} 次</small></div>
    <div class="job-section">
      ${[...job.deliveries].reverse().map(delivery => deliveryView(job, delivery, delivery === latest)).join('')}
      ${canReview ? reviewForm(job, latest, saved('job-review')) : job.status === 'submitted'
        ? `<p class="job-description separated">本次交付由发布人 ${esc(job.publisherName)} 验收。</p>` : ''}
    </div>
  </section>` : ''
  return `<div class="job-actions">${trigger('back', esc(backLabel), 'small subtle')}</div>
    <section class="panel job-brief">
      <div class="panel-heading">
        <div><h2>${esc(job.title)}</h2><p>${esc(job.publisherName)} 发布于 ${stamp(job.createdAt)}${job.projectTitle ? ' · ' + esc(job.projectTitle) : ''}</p></div>
        ${job.recruiting ? '<span class="badge pending">邀请组队中</span>' : badge(job.status)}
      </div>
      <div class="job-section">
        <div><small>认领小组</small><strong>${esc(job.groupName || '未认领')}</strong></div>
        ${job.groupName ? `<div><small>负责组长</small><strong>${esc(job.leaderName)}</strong></div>` : ''}
        <div><small>截止时间</small><strong>${deadline(job)}</strong></div>
        <div><small>约定预算</small><strong>${job.budgetFen ? money(job.budgetFen) : '练习任务'}</strong></div>
        <div><small>成员贡献</small><strong>${job.contributedCount} / ${job.participantCount}</strong></div>
      </div>
    </section>
    ${recruitmentView(job, userId)}
    ${canMatch(job) ? `<form data-form="job-match">${matching.view(job)}</form>` : ''}
    <div class="job-workspace">
      <div class="job-column">
        ${settlementView(job, userId, saved)}
        ${deliveries}
        <section class="panel">
          <div class="panel-heading"><h2>任务要求</h2><small>${job.milestones.length} 个里程碑</small></div>
          <div class="job-section">
            <p class="multiline">${esc(job.description)}</p>
            <ol class="job-checks separated">${job.milestones.map(m => `<li><strong>${esc(m.title)}</strong>
              <p class="multiline">${esc(m.criteria)}</p>
              ${m.skills?.length ? `<p class="job-description">指定能力　${m.skills.map(key => esc(jobSkillLabels[key as JobSkill] ?? key)).join('、')}</p>` : ''}
            </li>`).join('')}</ol>
            ${job.status === 'open' && !job.recruiting ? groupGuide : ''}
            ${handBack ? `<details class="job-danger separated">
              <summary>${handBack === 'release' ? '解除认领，重新开放' : '撤回任务'}</summary>
              <form data-form="job-${handBack}">
                <p>${handBack === 'release' ? '重新开放后移除本轮分工与贡献，其他小组看不到本轮留言。'
                  : job.recruiting ? '撤回任务会结束本轮邀请，小组将无法认领。若要保留任务并恢复公开认领，请在上方取消本轮招募。'
                    : '撤回后，小组将无法认领此任务。'}</p>
                ${area('reason', '操作原因', saved('job-' + handBack).get('reason'), 2, required(500))}
                <button class="button danger" type="submit">${handBack === 'release' ? '确认解除并重新开放' : '确认撤回任务'}</button>
                ${errorBox}
              </form></details>` : ''}
          </div>
        </section>
      </div>
      <div class="job-column">
        <section class="panel"><div class="panel-heading"><h2>分工与贡献</h2><small>已确认分工 ${job.confirmedCount} / ${job.participantCount} 人</small></div>
          <div class="job-section">
            ${contributions(job, job.members, job.leaderId) || `<p class="job-description">${esc(({ open: job.recruiting ? '确认名单并由组长认领后，才可安排分工。' : '组长可在截止前从学习端的小组任务列表认领。', cancelled: '任务已撤回。', planning: '等待组长安排分工。' } as Record<string, string>)[job.status] ?? '暂时没有分工。')}</p>`}
          </div>
        </section>
        <section class="panel">
          <div class="panel-heading"><h2>沟通与动态</h2><small>最近更新在前</small></div>
          <div class="job-section">
            ${ask('comment') ? `<form data-form="job-comment">
              ${area('message', '任务留言', saved('job-comment').get('message'), 3, required(1000) + ' placeholder="确认需求、说明变更或询问进度。"')}
              <button type="submit" class="button small">发送留言</button>${errorBox}</form>` : ''}
            <div class="job-comments">${[...job.events].reverse().map(event => `<div class="job-message ${event.kind === 'comment' ? 'own' : ''}">
              <div class="job-row"><strong>${esc(event.username)}</strong><small>${stamp(event.createdAt)}</small></div>
              <p class="multiline">${esc(event.message)}</p></div>`).join('')}</div>
          </div>
        </section>
      </div>
    </div>`
}

// Never carry a review from one fixed delivery to the next. Edits survive an
// in-app refresh, including recovery after an optimistic concurrency conflict.
const draftKey = (job: Job, kind: string) => [
  job.id, job.groupId, job.events.find(event => event.kind === 'claim')?.createdAt, kind, job.deliveries.at(-1)?.version,
].join('/')

function updateReview(form: HTMLFormElement, values: FormData) {
  const total = form.querySelectorAll('fieldset').length
  const decisions = Array.from({ length: total }, (_, i) => values.get('check-' + i)).filter(Boolean)
  const revise = decisions.includes('changes_requested')
  const submit = form.querySelector<HTMLButtonElement>('button[type=submit]')!
  submit.textContent = decisions.length < total ? '提交验收结果' : revise ? '退回修改' : '验收通过'
  submit.classList.toggle('danger', revise)
  submit.classList.toggle('primary', !revise)
  form.querySelector('[data-review-progress]')!.textContent = '已核对 ' + decisions.length + ' / ' + total + ' 项'
}

export class JobAdmin {
  constructor(private readonly backLabel = '← 返回任务列表') {}

  private page: Page = { items: [], total: 0 }
  private scope: keyof typeof scopes = 'all'
  private offset = 0
  private detail?: Job
  private creating = false
  private draft = blank()
  private matching = new JobMatching()
  private saved = new Map<string, FormData>()
  private focusTarget = ''

  view(projects: Pick<Entity,'id'|'title'>[], userId: string) {
    const html = this.creating ? publishView(this.draft, projects, this.matching) : this.detail
      ? jobDetail(this.detail, this.saved, userId, this.backLabel, this.matching) : board(this.page, this.scope, this.offset)
    return '<div class="jobs">' + html + '</div>'
  }

  afterRender(root: HTMLElement) {
    const review = root.querySelector<HTMLFormElement>('[data-form=job-review]')
    if (review) updateReview(review, new FormData(review))
    if (this.focusTarget) {
      const target = root.querySelector<HTMLElement>(this.focusTarget)
      target?.scrollIntoView({ block: 'nearest' })
      target?.focus({ preventScroll: true })
      this.focusTarget = ''
    }
  }

  remember(form: HTMLFormElement) {
    const type = form.dataset.form ?? ''
    const data = new FormData(form)
    if (type === 'job-publish' || type === 'job-match') this.matching.remember(form, data)
    if (type === 'job-match') return
    if (type === 'job-publish') {
      this.draft = readDraft(data)
      const trigger = form.parentElement?.querySelector<HTMLButtonElement>('[data-action="job-example"]')
      if (trigger) trigger.disabled = !allowExample(this.draft)
    }
    else if (this.detail) {
      const payout = type === 'job-payment' && this.detail.payouts.find(p => p.userId === form.dataset.userId)
      this.saved.set(draftKey(this.detail, payout ? paymentDraft(payout) : type), data)
      if (type === 'job-review') updateReview(form, data)
    }
  }

  preview(form: HTMLFormElement) {
    if (this.creating) this.draft = readDraft(new FormData(form))
    const task = this.creating ? this.draft : this.detail
    if (task) return this.matching.preview(form, task, this.creating ? undefined : this.detail, learnURL)
  }

  async invite(button: HTMLButtonElement) {
    const job = this.detail!
    const command = readInvitation(job, button)
    const form = button.form!
    form.inert = true
    try {
      this.detail = await changeJob(job, command.action, command.data)
    } finally {
      form.inert = false
      // After a conflict or uncertain network outcome, require a fresh confirmation.
      const confirmation = form.querySelector<HTMLInputElement>('input[name$="Verified"]')
      if (confirmation) confirmation.checked = false
      if (form.dataset.form === 'job-match') button.disabled = true
    }
    if (canMatch(this.detail)) await this.matching.load()
    this.focusTarget = '.notice'
    return command.message
  }

  async load() {
    if (this.creating) return this.matching.load()
    if (this.detail) {
      this.detail = await request<Job>(url(this.detail.id))
      if (canMatch(this.detail)) await this.matching.load()
    } else await this.list(this.scope, this.offset)
  }

  private async list(scope: keyof typeof scopes, offset: number) {
    const fetchPage = (start: number) => request<Page>('/api/jobs?scope=' + scope + '&limit=' + pageSize + '&offset=' + start)
    let page = await fetchPage(offset)
    // The last item on a pending review page may just have been resolved.
    if (offset && !page.items.length) {
      offset = Math.max(0, Math.floor((page.total - 1) / pageSize) * pageSize)
      if (page.total) page = await fetchPage(offset)
    }
    this.scope = scope
    this.offset = offset
    this.detail = undefined
    this.creating = false
    this.page = page
  }

  async open(id: string) {
    this.detail = await request<Job>(url(id))
    if (canMatch(this.detail)) await this.matching.load()
    this.focusTarget = '[data-action=job-back]'
  }

  async action(button: HTMLButtonElement, projects: Pick<Entity,'id'|'title'>[]) {
    const { action, index, id, scope } = button.dataset
    switch (action) {
      case 'job-new':
        await this.matching.load()
        this.creating = true
        this.focusTarget = '[data-form=job-publish] [name=title]'
        break
      case 'job-example':
        if (!allowExample(this.draft)) break
        Object.assign(this.draft, jobExample())
        this.draft.projectId ||= projects.find(p => p.id === 'library-practice')?.id
        return '已填入示例，请核对截止时间、预算与验收标准后发布。'
      case 'job-add':
        if (this.draft.milestones.length < 8) this.draft.milestones.push({ title: '', criteria: '' })
        this.focusTarget = '[data-form=job-publish] fieldset:last-of-type [name=milestone]'
        break
      case 'job-remove':
        if (this.draft.milestones.length > 1) this.draft.milestones.splice(Number(index), 1)
        break
      case 'job-open': return this.open(id!)
      case 'job-recruit-refresh':
        await this.load()
        this.focusTarget = '.job-recruitment'
        return '已刷新组队进度。'
      case 'job-scope': return this.list(scope as keyof typeof scopes, 0)
      case 'job-back': return this.list(this.scope, this.offset)
      case 'job-next': return this.list(this.scope, this.offset + pageSize)
      case 'job-prev': return this.list(this.scope, Math.max(0, this.offset - pageSize))
    }
  }

  async submit(form: HTMLFormElement) {
    const values = new FormData(form)
    const type = form.dataset.form!
    if (type === 'job-publish') {
      this.draft = readDraft(values)
      this.detail = await request<Job>('/api/jobs', 'POST', publication(this.draft))
      this.creating = false
      this.draft = blank()
      this.offset = 0
      this.scope = 'published'
      this.focusTarget = '.notice'
      return '已发布任务。可在下方重新推荐并发起邀请，也可等待组长公开认领。'
    }
    const job = this.detail!
    const post = <K extends keyof JobActions>(key: K, data: JobActions[K]) => changeJob(job, key, data)
    let message = ''
    let draft = type
    switch (type) {
      case 'job-payment': {
        const payout = job.payouts.find(p => p.userId === form.dataset.userId)
        if (!payout || !canRecord(payout)) throw new Error('该笔款项状态已变化，请刷新核对。')
        draft = paymentDraft(payout)
        const method = get(values, 'method') as PaymentMethod
        if (!Object.hasOwn(paymentMethods, method)) throw new Error('请选择实际付款方式。')
        const paidAt = new Date(get(values, 'paidAt'))
        if (!Number.isFinite(paidAt.valueOf()) || paidAt.valueOf() > Date.now()) throw new Error('请输入实际付款时间，不能晚于现在。')
        if (!values.has('paid')) throw new Error('请先核实收款人及线下付款金额。')
        this.detail = await post('record_payment', {
          userId: payout.userId, amountFen: payout.amountFen, method, paidAt: paidAt.toISOString(), note: get(values, 'note') || undefined,
        })
        message = `已登记向 ${payout.username} 线下付款 ${money(payout.amountFen)}，等待本人确认收款。`
        break
      }
      case 'job-comment':
        this.detail = await post('comment', { message: get(values, 'message') })
        message = '已发送留言。'
        break
      case 'job-release':
      case 'job-cancel':
        this.detail = await post(type === 'job-release' ? 'release' : 'cancel', { reason: get(values, 'reason') })
        if (canMatch(this.detail)) await this.matching.load()
        message = type === 'job-release' ? '已解除认领，任务已重新开放。' : '任务已撤回。'
        break
      case 'job-review': {
        const version = Number(form.dataset.version)
        if (version !== job.deliveries.at(-1)?.version) throw new Error('交付版本已变化，请刷新后再验收。')
        const checks = job.milestones.map((_, i) => {
          const state = get(values, 'check-' + i)
          if (!state) throw new Error('请为每个里程碑选择验收结果。')
          return { passed: state === 'passed', feedback: get(values, 'feedback-' + i) }
        })
        this.detail = await post('review', { version, checks, verified: values.has('verified'), feedback: get(values, 'feedback') })
        if (this.detail.status === 'accepted') {
          message = this.detail.budgetFen ? '验收通过，分工金额已锁定。请在完成线下付款后逐人登记。' : '验收通过，练习任务无需结算。'
        } else message = '已退回修改，小组可查看逐项反馈。'
        break
      }
    }
    this.saved.delete(draftKey(job, draft))
    if (type !== 'job-comment') this.focusTarget = '.notice'
    return message
  }
}
