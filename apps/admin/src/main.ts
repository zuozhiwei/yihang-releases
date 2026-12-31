import { APIError, request, restoreSession, setSession, type Audit, type Batch, type DimensionScore, type Entity, type List, type Rating, type RecordGroup, type User } from './api'
import { area, changeVideoRows, closePreviews, editedVideos, entityForm, escape as esc, get, groupLabels, groups, input, previewMarkdown, readEntity, select, syncEvaluation } from './editor'
import { changeRuleExample, ruleExampleAction, showRuleValidation } from './rule-editor'
import { handleConfigFormsAction, readConfigForms } from './config-forms'
import { handleMicroAction, microEditor, microInput, readMicro, syncMicro } from './micro-editor'
import './style.css'
import { JobAdmin } from './jobs'
import { updatePicker } from './job-invites'
import { GrowthAdmin } from './growth'
import { FeedbackAdmin } from './feedback'
import { ReleaseAdmin } from './releases'
import brand from './brand.svg'
import { replayReport, type Replay } from './replay'

import { capacity, dashboard, directory, dimensions, type ReviewTask, type Overview } from './workspace'
import books from './books.svg'
import './workspace.css'

type Section = 'home' | 'reviews' | 'catalog' | 'publish' | 'releases' | 'feedback' | 'jobs' | 'growth' | 'users' | 'ratings' | 'audit'
const labels: Record<Section, string> = {
  home:'工作台', reviews:'作业评审', catalog: '课程内容', publish: '发布审核', releases: '安装包', feedback:'问题反馈', jobs: '小组任务', growth: '学生成长', users: '账号管理', ratings: '专项评级', audit: '审计记录',
}
const navigation: [string,Section[]][] = [
  ['', ['home','feedback']],
  ['教学', ['catalog','publish','growth','jobs']],
  ['人员与评审', ['users','reviews','ratings']],
  ['系统', ['releases','audit']],
]
const icons: Record<Section, string> = {
  home:'<rect x="3" y="3" width="7" height="7" rx="2"/><rect x="14" y="3" width="7" height="7" rx="2"/><rect x="3" y="14" width="7" height="7" rx="2"/><rect x="14" y="14" width="7" height="7" rx="2"/>',
  reviews:'<path d="M5 4h9m-9 5h6M5 14h3M5 19h5m2-4 7-7 3 3-7 7-4 1z"/>',
  feedback:'<path d="M5 4h14a2 2 0 0 1 2 2v10a2 2 0 0 1-2 2h-8l-5 3v-3H5a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2ZM12 8v3m0 3v.1"/>',
  releases: '<path d="M3 7.5 12 3l9 4.5V17l-9 4-9-4zM3 7.5l9 4.5 9-4.5M12 12v9M7.5 5.25l9 4.5"/>',
  growth: '<path d="M3 4v16h18M6 14l5-5 3 3 7-8m-6 0h6v6"/>',
  jobs: '<rect x="3" y="7" width="18" height="14" rx="2"/><path d="M8 7V5a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2M3 12l9 2 9-2m-9 1v3"/>',
  catalog: '<path d="M4 5.5h7a2 2 0 0 1 2 2v12a2 2 0 0 0-2-2H4zM13 7.5a2 2 0 0 1 2-2h7v12h-7a2 2 0 0 0-2 2"/>',
  publish: '<path d="M12 16V4m-5 5 5-5 5 5M4 14v5c0 1 1 2 2 2h12c1 0 2-1 2-2v-5"/>',
  users: '<circle cx="9" cy="8" r="3"/><path d="M3 20v-2a4 4 0 0 1 4-4h4a4 4 0 0 1 4 4v2m1-15a3 3 0 0 1 0 6m1 3a4 4 0 0 1 4 4v2"/>',
  ratings: '<circle cx="12" cy="9" r="6"/><path d="M8 14l-2 8 6-3 6 3-2-8m-6-5 1.5 1.5L14 8"/>',
  audit: '<path d="M8 4h8l4 4v12a1 1 0 0 1-1 1H5a1 1 0 0 1-1-1V5a1 1 0 0 1 1-1h3zm0 8h8m-8 4h8m0-12v4h4"/>',
}
const statusLabels: Record<string, string> = {
  awaiting_assignment: '待分配', collecting: '收集评审', needs_review: '待复核', effective: '已生效',
  not_passed: '未通过', passed: '通过', not_evaluated: '待评估', revoked: '评级已撤销',
}
const limit = 20
const app = document.querySelector<HTMLDivElement>('#app')!
let jobs = new JobAdmin()
let growth = new GrowthAdmin()
let feedback = new FeedbackAdmin()
let releases = new ReleaseAdmin()
const brandMark = `<img class="brand-mark" src="${brand}" alt="">`
type ReviewFallback = Pick<User, 'id' | 'username'>
const state = {
  user: null as User | null,
  section: 'home' as Section,
  overview: null as Overview | null,
  userQuery: '',
  editContent: false,
  group: 'stages' as RecordGroup,
  stageId: '',
  taskId: '',
  selected: '',
  newMicro: false,
  choices: [] as Pick<Entity,'id'|'title'>[],
  catalog: null as Batch | null,
  drafts: null as Batch | null,
  users: [] as User[],
  reviewTasks: [] as ReviewTask[],
  fallbackReviewer: null as ReviewFallback | null,
  selectedUser: '',
  ratings: [] as Rating[],
  rating: null as Rating | null,
  revision: null as { repository: string; commitSha: string; directory: string; sourceUrl: string; notes: string; replay?: Replay } | null,
  audit: [] as Audit[],
  page: 0,
  busy: false,
  notice: '',
  failure: false,
}

const icon = (key: Section) => `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${icons[key]}</svg>`
const timestamp = (time: string) => {
  const date = new Date(time)
  return Number.isNaN(date.valueOf()) ? time : new Intl.DateTimeFormat('zh-CN', { dateStyle: 'short', timeStyle: 'short' }).format(date)
}
const action = (command: string, label: string, style = '', data = '') =>
  `<button type="button" class="button ${style}" data-action="${command}" ${data}>${label}</button>`
const param = (value: string) => encodeURIComponent(value)
const empty = (message: string) => `<div class="empty">${message}</div>`
const draftCount = () => groups.reduce((count, group) =>
  count + (state.drafts?.upserts[group]?.length ?? 0) + (state.drafts?.deletedIds[group]?.length ?? 0), 0)

function catalogRows(group: RecordGroup) {
  const published = new Map((state.catalog?.upserts[group] ?? []).map(record => [record.id, record]))
  const draft = new Map((state.drafts?.upserts[group] ?? []).map(record => [record.id, record]))
  const removals = new Set(state.drafts?.deletedIds[group] ?? [])
  const merged = new Map([...published, ...draft])
  return [...merged.values()].sort((a, b) => a.order - b.order || a.title.localeCompare(b.title, 'zh-CN')).map(record => ({
    record,
    old: published.get(record.id),
    status: removals.has(record.id) ? '待下架' : draft.has(record.id) ? '草稿' : '已发布',
  }))
}

function banner() {
  return `<div class="notice ${state.failure ? 'failure' : ''} ${state.notice ? '' : 'hidden'}"
    role="${state.failure ? 'alert' : 'status'}">${esc(state.notice)}</div>`
}

function login() {
  return `<main class="login-layout">
    <div class="brand">
      ${brandMark}<span>一行<small>管理后台</small></span>
    </div>
    <div class="login-card panel">
      <h1>管理员登录</h1>
      <p>${location.hash === '#feedback' ? '登录后打开用户反馈。' : '管理课程、学生、安装包和用户反馈。'}</p>
      ${banner()}
      <form data-form="login">
        ${input('username', '用户名', '', 'autocomplete="username" autocapitalize="none" spellcheck="false" required')}
        <div class="field">
          <label for="admin-password">密码</label>
          <div class="login-password">
            <input id="admin-password" name="password" type="password" autocomplete="current-password" required>
            <button type="button" data-action="show-password" aria-controls="admin-password" aria-label="显示密码">显示</button>
          </div>
        </div>
        <button class="button primary" type="submit">登录</button>
      </form>
    </div>
    <div class="login-note">来这里学习？<a href="${esc((import.meta.env.VITE_ALLSTACK_API??'').replace(/\/$/,'')+'/learn/')}" target="_blank" rel="noopener noreferrer">前往学生登录</a></div>
  </main>`
}

function rowByID(group: RecordGroup, id: string) {
  return catalogRows(group).find(row => row.record.id === id)
}

function scopedRows() {
  const rows = catalogRows(state.group)
  if (state.group === 'tasks') return rows.filter(row => row.record.stageId === state.stageId)
  if (state.group === 'courses') return rows.filter(row => row.record.taskId === state.taskId && row.record.stageId === state.stageId)
  return rows
}

function catalogParents() {
  const stage = state.group === 'tasks' || state.group === 'courses' ? rowByID('stages', state.stageId) : undefined
  const task = state.group === 'courses' ? rowByID('tasks', state.taskId) : undefined
  return { stage, task }
}

function mayCreate() {
  const { stage, task } = catalogParents()
  if (state.group === 'tasks') return Boolean(stage && stage.status !== '待下架')
  if (state.group === 'courses') return Boolean(stage && task && stage.status !== '待下架' && task.status !== '待下架')
  return true
}

function navigateCatalog(group: RecordGroup, stageId = '', taskId = '', selected = '') {
  state.editContent=false
  state.group = group
  state.stageId = stageId
  state.taskId = taskId
  const rows = scopedRows()
  state.selected = rows.some(row => row.record.id === selected) ? selected : rows[0]?.record.id ?? ''
}

function reconcileCatalog() {
  const { stage, task } = catalogParents()
  if ((state.group === 'tasks' || state.group === 'courses') && !stage) {
    navigateCatalog('stages')
  } else if (state.group === 'courses' && (!task || task.record.stageId !== state.stageId)) {
    navigateCatalog('tasks', state.stageId)
  } else if (state.selected !== '@new' && !scopedRows().some(row => row.record.id === state.selected)) {
    state.selected = scopedRows()[0]?.record.id ?? ''
  } else if (state.selected === '@new' && !mayCreate()) {
    state.selected = scopedRows()[0]?.record.id ?? ''
  }
}

function catalogNavigation() {
  const { stage, task } = catalogParents()
  const inProjects = state.group === 'projects'
  return `<div class="catalog-navigation">
    <div class="tabs" role="group" aria-label="管理范围">
      <button type="button" data-action="catalog-scope" data-group="stages" aria-pressed="${!inProjects}">学习路线</button>
      <button type="button" data-action="catalog-scope" data-group="projects" aria-pressed="${inProjects}">项目</button>
    </div>
    ${stage ? `<nav class="catalog-path" aria-label="内容路径">
      ${action('catalog-back-stages', '学习阶段', 'subtle small')}
      <span aria-hidden="true">›</span>
      ${task ? `${action('catalog-back-tasks', esc(stage.record.title), 'subtle small')}
        <span aria-hidden="true">›</span>
        <strong aria-current="page">${esc(task.record.title)} · 课程</strong>` :
        `<strong aria-current="page">${esc(stage.record.title)} · 关卡</strong>`}
    </nav>` : ''}
  </div>`
}

function catalogChoices(group: RecordGroup, currentID?: string) {
  return catalogRows(group).filter(row => row.status !== '待下架' || row.record.id === currentID)
    .map(row => row.status === '待下架' ? { ...row.record, title: row.record.title + '（待下架）' } : row.record)
}

const evaluationNames:Record<string,string>={manual:'人工评审',micro:'即时练习',local:'本地实操',auto:'自动验收',rating:'专项评级'}
function catalogSummary(item:Entity, drill:string) {
  const children = state.group==='stages'?catalogRows('tasks').filter(r=>r.record.stageId===item.id):
    state.group==='tasks'?catalogRows('courses').filter(r=>r.record.taskId===item.id):[]
  return `<div class="content-preview">
    <div class="chips">${[evaluationNames[item.evaluation??''],item.xp!==undefined?item.xp+' XP':'',item.quiz?.length?item.quiz.length+' 道题':'',item.videos?.length?item.videos.length+' 个视频':''].filter(Boolean).map(t=>`<span>${t}</span>`).join('')}</div>
    <p>${esc(item.summary||item.goal||'暂无简介')}</p>
    <div class="form-actions">${drill}${action('edit-entity','编辑'+groupLabels[state.group],drill?'':'primary')}</div>
    ${children.length?`<h3>${state.group==='stages'?'本阶段关卡':'本关课程'} · ${children.length}</h3>
      ${children.map(({record:r},i)=>`<button class="child-row" data-action="open-child" data-id="${esc(r.id)}"><small>${String(i+1).padStart(2,'0')}</small><b>${esc(r.title)}</b><small>${evaluationNames[r.evaluation??'']||''} ›</small></button>`).join('')}`:''}
    ${item.quiz?.length?`<h3>题目</h3><ol>${item.quiz.map(q=>`<li>${esc(q.prompt)}</li>`).join('')}</ol>`:''}
    ${item.markdown?`<h3>正文摘录</h3><p class="excerpt">${esc(item.markdown.slice(0,420))}${item.markdown.length>420?'…':''}</p>`:''}
    ${item.requirements?.length?`<h3>任务要求</h3><ul>${item.requirements.map(r=>`<li>${esc(r)}</li>`).join('')}</ul>`:''}
  </div>`
}

function catalogView() {
  const rows = scopedRows()
  const current = rows.find(row => row.record.id === state.selected)
  const creating = state.selected === '@new'
  const selection: Entity | null = current?.record ?? (creating ? {
    id: '', title: '', stageId: state.stageId || undefined, order: rows.reduce((order, row) => Math.max(order, row.record.order), 0) + 1,
    ...(state.group === 'tasks' && state.newMicro ? { kind: 'micro', evaluation: 'micro', xp: 5 } : {}),
  } : null)
  const canCreate = mayCreate()
  const drill = current && (state.group === 'stages' || state.group === 'tasks')
    ? action('catalog-drill', state.group === 'stages' ? '管理本阶段关卡' : '管理本关课程', 'small')
    : ''
  return `${catalogNavigation()}
  ${canCreate ? '' : '<p class="callout">上级内容已计划下架。可继续查看和处理已有内容。</p>'}
  <div class="workspace">
    <section class="panel records">
      <div class="panel-heading"><div><h2>${groupLabels[state.group]}</h2><p>${rows.length} 条记录</p></div>
        ${action('create', '新建' + groupLabels[state.group], 'primary small', canCreate ? '' : 'disabled')}</div>
      ${state.group === 'tasks' ? `<div class="micro-create">
        ${action('create-micro', '新建即时练习', 'small', canCreate ? '' : 'disabled')}
        <small>单选、填空或改错，答对即通关。</small>
      </div>` : ''}
      ${rows.length ? `<ul class="record-list">
        ${rows.map(({ record, status }) => `<li><button type="button" data-action="select-entity" data-id="${esc(record.id)}"
          class="${record.id === state.selected ? 'selected' : ''}" aria-pressed="${record.id === state.selected}">
          <span><strong>${esc(record.title)}</strong><small>${record.kind==='micro'?'即时练习 · '+record.quiz?.length+' 题':evaluationNames[record.evaluation??'']??''}</small></span><span class="badge ${status === '已发布' ? 'success' : 'pending'}">${status}</span>
        </button></li>`).join('')}
      </ul>` : empty('此处暂无' + groupLabels[state.group] + '。')}
    </section>
    <section class="panel editor">
      ${selection ? `<div class="panel-heading"><div><h2>${creating ? '新建' + groupLabels[state.group] : esc(selection.title)}</h2>
        <p>${current?.old?.taskVersion
          ? current.old.kind === 'micro' ? `已发布即时练习 v${current.old.taskVersion}` : `已发布 v${current.old.taskVersion}${current.old.rule?.cases?.length?' · 验收规则 v'+current.old.ruleVersion:''}${current.old.evaluation==='rating'?' · 评级标准 v'+current.old.rubricVersion:''}`
          : creating ? '保存草稿后，可在发布审核中查看。' : esc(current?.status)}</p></div></div>
        ${current?.status === '待下架' ? `<p class="callout">此记录将在下次发布时下架。${draftButtons(current.status, Boolean(current.old))}</p>` :
          !creating&&!state.editContent ? catalogSummary(selection,drill) :
          `<form data-form="entity">
            ${entityForm(selection, state.group, Boolean(current), catalogChoices('stages', selection.stageId), catalogChoices('projects', selection.projectId), catalogChoices('tasks'))}
            ${state.group === 'tasks' ? microEditor(selection.quiz) : ''}
            <div class="form-actions">
              <button class="button primary" type="submit">保存草稿</button>
              ${action('cancel-edit','取消')} ${draftButtons(current?.status, Boolean(current?.old))}
            </div>
          </form>`}
      ` : empty('选择一条记录编辑，或新建' + groupLabels[state.group] + '。')}
    </section>
  </div>`
}

function draftButtons(status: string | undefined, published: boolean) {
  return (status === '草稿' || status === '待下架' ? action('discard', '撤销草稿') : '') +
    (published && status !== '待下架' ? action('unpublish', '计划下架', 'danger') : '')
}

function missingParent(group: RecordGroup, record: Entity) {
  if (group === 'stages') return ''
  const stage = rowByID('stages', record.stageId ?? '')
  if (!stage || stage.status === '待下架') return '所属阶段缺失或已计划下架，请先处理关联内容。'
  if (group !== 'courses') return ''
  const task = rowByID('tasks', record.taskId ?? '')
  if (!task || task.status === '待下架' || task.record.stageId !== stage.record.id) {
    return '所属关卡缺失、已计划下架，或不在同一阶段。请先处理关联内容。'
  }
  return ''
}

function publishView() {
  return `${capacity(state.overview,true)}<div class="publish-grid">
    <section class="panel">
      <div class="panel-heading"><div><h2>待发布变化</h2><p>当前公共版本 v${state.catalog?.toVersion ?? 0} · ${draftCount()} 条变更</p></div></div>
      ${draftCount() ? `<div class="review-list">
        ${groups.map(group => catalogRows(group).filter(row => row.status !== '已发布').map(({ record, status, old }) =>
          `<details><summary><span>${esc(record.title)} <small>${groupLabels[group]} · ${esc(record.id)}</small></span>
            <span class="badge pending">${status === '待下架' ? '下架' : old ? '修改' : '新增'}</span></summary>
            <div class="diff">${status === '待下架' ? '<p>发布后将从公共课程中移除，历史提交仍能引用此版本。</p>' :
              draftDiff(group, record, old)}</div></details>`).join('')).join('')}
        </div><div class="form-actions">${action('publish', '正式发布', 'primary')}</div>` : empty('所有草稿已同步到当前公共版本。')}
    </section>
    <section class="panel">
      <div class="panel-heading"><div><h2>批量导入草稿</h2><p>上传按实体类型分组的课程 JSON，文件上限 4 MiB。</p></div></div>
      <details class="tool-fold"><summary>选择导入文件</summary><form data-form="import" class="import-form">
        <label class="field"><span>课程 JSON 文件</span><input type="file" name="file" accept=".json,application/json" required></label>
        <button class="button" type="submit">导入草稿</button>
      </form></details>
    </section>
  </div>`
}

function draftDiff(group: RecordGroup, after: Entity, before?: Entity) {
  const warning = missingParent(group, after)
  return (warning ? `<div class="orphan-draft"><p class="muted">${warning}</p>
    ${action('discard-orphan', '撤销这条草稿', 'small', 'data-group="' + group + '" data-id="' + esc(after.id) + '"')}</div>` : '') +
    diff(before, after)
}

function diff(before: Entity | undefined, after: Entity) {
  const source = { ...before, taskVersion: undefined, ruleVersion: undefined, rubricVersion: undefined }
  const draft = { ...after, taskVersion: undefined, ruleVersion: undefined, rubricVersion: undefined }
  const keys = [...new Set([...Object.keys(source), ...Object.keys(draft)])] as (keyof Entity)[]
  const changes = keys.filter(key => JSON.stringify(source[key]) !== JSON.stringify(draft[key]))
  if (!changes.length) return '<p>内容与当前版本相同。</p>'
  return changes.map(key => `<div class="diff-row"><strong>${esc(fieldLabel(key))}</strong>
    <pre>${esc(display(source[key], key))}</pre><pre>${esc(display(draft[key], key))}</pre></div>`).join('')
}

function fieldLabel(key: keyof Entity) {
  return ({ id: '编号', title: '名称', markdown: '正文', summary: '简介', aiPolicy: 'AI 政策',
    rule: '验收规则', rubric: '评分标准', xp: '奖励 XP', directory: '作品目录', quiz: '练习题卡', kind: '类型', evaluation: '完成方式',
    contract: '接口契约', order: '排序', stageId: '所属阶段', taskId: '所属关卡', videos: '教学视频', resources: '外链' } as Partial<Record<keyof Entity, string>>)[key] ?? key
}

function display(value: unknown, key?: keyof Entity) {
  if (value === undefined || value === '') return '—'
  if (key === 'quiz' && Array.isArray(value)) {
    return (value as NonNullable<Entity['quiz']>).map((q, i) =>
      [`${i + 1}. ${q.type === 'choice' ? '单选' : '填空 / 改错'}　${q.prompt}`, q.snippet,
        q.options?.join(' / '), '答案　' + q.answers?.join(' 或 '), '提示　' + q.hint, '解析　' + q.explanation].filter(Boolean).join('\n')
    ).join('\n\n')
  }
  if (value === 'micro' && (key === 'kind' || key === 'evaluation')) return '即时练习'
  if (key === 'evaluation' && value === 'local') return '本地实操'
  return typeof value === 'object' ? JSON.stringify(value, null, 2) : value
}

function pagination(length: number) {
  return `<div class="pagination">
    ${action('previous', '上一页', 'small', state.page === 0 ? 'disabled' : '')}
    <span>第 ${state.page + 1} 页</span>
    ${action('next', '下一页', 'small', length < limit ? 'disabled' : '')}
  </div>`
}

function usersView() {
  return directory(state,state.page || state.users.length===limit ? pagination(state.users.length) : '')
}

function ratingsView() {
  const readiness=capacity(state.overview)
  if(!state.page&&!state.ratings.length)return readiness+'<section class="panel empty">还没有专项评级申请。</section>'
  return `${readiness}<div class="workspace">
    <section class="panel records">
      <div class="panel-heading"><div><h2>评级轮次</h2><p>分配独立评审，处理待复核结论。</p></div></div>
      ${state.ratings.length ? `<ul class="record-list">${state.ratings.map(item => `<li><button data-action="select-rating" data-id="${esc(item.id)}"
        class="${state.rating?.id === item.id ? 'selected' : ''}"><span><strong>${esc(state.overview?.capacity.find(project => !project.draft && project.id === item.taskId)?.title ?? item.taskId)}</strong>
          <small>${item.receivedCount}/${item.requiredCount} 份 · ${esc(timestamp(item.createdAt))}</small></span>
          <span class="badge ${item.status === 'effective' ? 'success' : 'pending'}">${esc(statusLabels[item.status] ?? item.status)}</span></button></li>`).join('')}</ul>` :
        empty('当前页没有专项评级申请。')}
      ${pagination(state.ratings.length)}
    </section>
    <section class="panel editor">${state.rating ? ratingDetail(state.rating) : empty('选择评级轮次，查看源码证据与评审进度。')}</section>
  </div>`
}

function ratingDetail(rating: Rating) {
  const canAssign = rating.status === 'awaiting_assignment' || rating.status === 'collecting'
  const candidates = rating.candidates ?? []
  const revision = state.revision
  const link = safeSource(revision?.repository && /^[0-9a-f]{40}$/i.test(revision.commitSha)
    ? revision.repository + '/tree/' + revision.commitSha + (revision.directory ? '/' + revision.directory.split('/').map(param).join('/') : '')
    : revision?.sourceUrl)
  return `<div class="panel-heading"><div><h2>${esc(rating.snapshot?.title ?? rating.taskId)}</h2>
    <p>${esc(statusLabels[rating.status])} · ${rating.receivedCount}/${rating.requiredCount} 份独立评价</p></div></div>
    ${revision ? `<dl class="evidence">
      <dt>固定提交</dt><dd><code>${esc(revision.commitSha)}</code></dd>
      <dt>仓库与目录</dt><dd>${esc(revision.repository)} · ${esc(revision.directory)} ${link ? `<a href="${esc(link)}" target="_blank" rel="noopener noreferrer">查看 GitHub 源码</a>` : ''}</dd>
      <dt>任务与标准</dt><dd>任务 v${rating.snapshot?.taskVersion ?? '—'} · 规则 v${rating.snapshot?.ruleVersion ?? '—'} · 标准 v${rating.snapshot?.rubricVersion ?? '—'}</dd>
      ${revision.replay ? `<dt>提交核验</dt><dd>${replayReport(revision.replay, rating.taskId)}</dd>` : ''}
      <dt>作品说明</dt><dd>${esc(revision.notes || '—')}</dd>
    </dl>` : ''}
    ${canAssign ? `<form class="separated" data-form="assign">
      <h3>分配 ${rating.requiredCount} 名正式评审者</h3>
      <p>${candidates.length} 名合格候选人。已提交的评分会保留，不能替换评分人。</p>
      ${Array.from({ length: rating.requiredCount }, (_, index) => {
        const current=rating.reviewerIds?.[index]
        const names:Record<string,string>={'':'选择评审人'}
        if(current) names[current]='原评审人（保留已提交的评分）'
        for(const u of candidates)names[u.id]=u.username
        return select('reviewer','评审者 '+(index+1),current,names)
      }).join('')}
      <button class="button primary" type="submit">保存评审分配</button>
    </form>` : ''}
    ${rating.reviews?.length ? `<div class="separated review-list"><h3>已公开的独立评审</h3>
      ${rating.reviews.map(review => `<details><summary>评审者 ${esc(review.reviewerId)}</summary>
        <p class="multiline">${esc(review.evidence)}</p>
        <ul>${review.scores.map(score => `<li><strong>${esc(dimensions[score.dimension] ?? score.dimension)}</strong> · ${esc(scoreLabel(score))}
          <p>${esc(score.evidence || score.issues)}</p></li>`).join('')}</ul></details>`).join('')}
    </div>` : rating.status === 'collecting' ? '<p class="callout">独立评审收齐前仅显示收集进度。</p>' : ''}
    ${rating.status === 'needs_review' ? resolutionForm(rating) : ''}
    ${rating.results?.length ? `<div class="separated"><h3>正式结果</h3>
      ${rating.resolution ? `<p class="multiline">${esc(rating.resolution)}</p>` : ''}
      ${rating.results.map(result => `<details class="result"><summary>${esc(dimensions[result.dimension] ?? result.dimension)} · ${esc(scoreLabel(result))} ${result.revokedAt ? '<span class="badge pending">已撤销</span>' : ''}</summary>
        <p class="multiline">${esc(result.evidence || '暂无证据说明。')}</p>
        ${result.level && !result.revokedAt ? `<form data-form="revoke" data-dimension="${esc(result.dimension)}">
          ${input('reason', '撤销理由', '', 'required maxlength="2000"')}<button class="button danger" type="submit">撤销该等级</button></form>`
     : result.revokedReason ? `<p>撤销原因 · ${esc(result.revokedReason)}</p>` : ''}</details>`).join('')}
    </div>` : ''}`
}

function scoreLabel(score: { conclusion: string; level: number | null }) {
  return score.level === null ? statusLabels[score.conclusion] ?? score.conclusion : '等级 ' + score.level
}

function safeSource(source?: string) {
  try {
    const url = new URL(source ?? '')
    if (url.protocol === 'https:' && url.hostname === 'github.com' && !url.username && !url.password) return url.href
  } catch {
    return ''
  }
  return ''
}

function resolutionForm(rating: Rating) {
  return `<form class="separated" data-form="resolve">
    <h3>记录复核结论</h3>
    <p class="muted">填写补充验收、复跑或答辩证据。服务端仅对有分歧的维度采用复核结论。</p>
    ${area('reason', '复核理由', '', 3, 'required maxlength="2000"')}
    ${area('evidence', '补充证据', '', 3, 'required maxlength="6000"')}
    ${rating.snapshot?.rubric?.map(dimension => `<fieldset data-dimension="${esc(dimension.id)}">
      <legend>${esc(dimension.title)}</legend>
      <p class="muted">必达：${esc(dimension.required.join('；'))} · 可证明上限 ${dimension.maxLevel} 级</p>
      <div class="fields cols-2">
        ${select('conclusion', '结论', 'not_evaluated', { not_evaluated: '待评估', not_passed: '未通过', passed: '通过' })}
        ${input('level', '通过等级（其他结论留空）', '', `type="number" min="1" max="${dimension.maxLevel}"`)}
        ${area('dimensionEvidence', '维度证据（通过时必填）', '', 2, 'maxlength="4000"')}
        ${area('issues', '问题或未评估理由', '', 2, 'maxlength="4000"')}
      </div>
      <label class="check"><input type="checkbox" name="requiredMet">已核对必达项</label>
    </fieldset>`).join('') ?? ''}
    <button class="button primary" type="submit">保存复核结论</button>
  </form>`
}

const auditLabels:Record<string,string>={
  'user.role':'修改平台角色','rating.qualifications':'更新评级资格','xp.adjust':'调整经验账本',
  'review.fallback':'更改默认评审人','course.reviewers':'修改作业授权','feedback.status':'处理反馈',
  'content.publish':'发布课程','github.bind':'绑定 GitHub','guest.claim':'合并游客进度',
  'rating.assign':'分配评级评审人','rating.resolve':'复核评级','rating.revoke':'撤销评级',
  'release.github.import':'从 GitHub 导入安装包','release.publish':'发布安装包','release.unpublish':'撤回安装包',
  'release.delete':'删除安装包','release.upload':'上传安装包','job.publish':'发布小组任务',
  'job.claim':'认领任务','job.plan':'安排分工','job.confirm':'确认分工','job.contribute':'提交个人贡献',
  'job.deliver':'提交交付物','job.review':'验收任务','job.takeover':'接管任务','job.cancel':'取消任务','job.release':'释放任务',
  'job.record_payment':'登记付款','job.confirm_receipt':'确认收款','job.dispute_payment':'提出款项异议',
  'job.invite_start':'发起组队','job.invite_accept':'接受邀请','job.invite_decline':'拒绝邀请','job.invite_add':'追加邀请',
  'job.invite_remove':'移除邀请','job.invite_cancel':'取消组队','job.invite_confirm':'确认组队',
}
function auditView() {
  return `<section class="panel">
    <div class="panel-heading"><div><h2>管理操作</h2><p>按时间倒序排列，展开查看操作对象和完整记录。</p></div></div>
    ${state.audit.length ? state.audit.map(entry => `<details class="audit-event">
      <summary><b>${esc(auditLabels[entry.action]??entry.action)}</b><span>${esc(entry.actorName || entry.actorId || '系统')}</span>
        <time>${esc(timestamp(entry.createdAt))}</time></summary>
      <dl><dt>操作</dt><dd>${esc(entry.action)}</dd><dt>对象</dt><dd>${esc(entry.target||'—')}</dd>
        <dt>操作者 ID</dt><dd>${esc(entry.actorId || '系统')}</dd><dt>详情</dt><dd class="multiline">${esc(entry.detail || '—')}</dd></dl>
    </details>`).join('') : empty('当前页没有审计记录。')}
    ${pagination(state.audit.length)}
  </section>`
}

const activeJobs = () => state.section === 'growth' ? growth.task : state.section === 'jobs' ? jobs : undefined
const views: Record<Section, () => string> = {
  home: () => dashboard(state.overview, books, icon),
  reviews: usersView,
  releases: () => releases.view(),
  feedback: () => feedback.view(),
  jobs: () => jobs.view(state.choices, state.user!.id),
  growth: () => growth.task?.view([], state.user!.id) ?? growth.view(dimensions, statusLabels),
  catalog: catalogView, publish: publishView, users: usersView, ratings: ratingsView, audit: auditView,
}

function render() {
  if (!state.user) {
    app.innerHTML = login()
    return
  }
  app.innerHTML = `<div class="layout">
    <aside class="sidebar">
      <div class="brand">${brandMark}<span>一行<small>管理后台</small></span></div>
      <nav id="management" aria-label="管理功能">
        ${navigation.map(([title,keys])=>`${title?`<small>${title}</small>`:''}
          ${keys.map(key=>`<button data-action="section" data-section="${key}" aria-current="${key===state.section?'page':'false'}">
            ${icon(key)} ${labels[key]}
          </button>`).join('')}`).join('')}
      </nav>
      <div class="identity"><div class="avatar" aria-hidden="true">${esc(state.user.username.at(0)?.toUpperCase())}</div>
        <div><strong>${esc(state.user.username)}</strong><small>管理员</small></div>${action('logout', '退出', 'subtle small')}
        <button data-action="menu" class="button small menu" aria-controls="management" aria-expanded="false">菜单</button></div>
    </aside>
    <main class="main">
      <header class="page-heading"><div><p class="eyebrow">${navigation.find(([,keys])=>keys.includes(state.section))?.[0]||'管理后台'}</p><h1>${labels[state.section]}</h1></div>
        ${action('refresh', '刷新', 'small')}</header>
      ${banner()}
      ${views[state.section]()}
    </main>
  </div>`
  const currentNav=app.querySelector<HTMLElement>('.sidebar nav [aria-current=page]')!
  if(innerWidth<=740)currentNav.parentElement!.scrollLeft=currentNav.offsetLeft-30
  else currentNav.closest('aside')!.scrollTop=Math.max(0,currentNav.offsetTop-innerHeight+90)
  for (const list of app.querySelectorAll<HTMLElement>('.record-list')){
    const active=list.querySelector<HTMLElement>('.selected')
    if(active)list.scrollTop=Math.max(0,active.getBoundingClientRect().top-list.getBoundingClientRect().top-list.clientHeight/2)
  }
  activeJobs()?.afterRender(app)
  if (state.section === 'growth') growth.afterRender(app)
  const form = app.querySelector<HTMLFormElement>('form[data-form=entity]')
  if (form) {
    syncEvaluation(form)
    const micro = form.querySelector<HTMLElement>('[data-micro-editor]')
    if (micro) syncMicro(micro)
    showRuleValidation(form)
  }
}

async function loadCatalog() {
  const [catalog, drafts] = await Promise.all([
    request<Batch>('/api/admin/content/sync?sinceVersion=0'),
    request<Batch>('/api/admin/drafts'),
  ])
  state.catalog = catalog
  state.drafts = drafts
  reconcileCatalog()
}

const pageParams = () => '?limit=' + limit + '&offset=' + state.page * limit

async function loadSection() {
  if (['home','ratings','publish'].includes(state.section)) {
    state.overview = await request<Overview>('/api/admin/overview')
  }
  switch (state.section) {
    case 'home': return
    case 'releases': return releases.load()
    case 'feedback': return feedback.load()
    case 'jobs': return jobs.load()
    case 'growth': return growth.load()
    case 'catalog':
    case 'publish':
      return loadCatalog()
    case 'reviews':
    case 'users': {
      const [users, tasks] = await Promise.all([
        request<List<User>>('/api/admin/users' + pageParams() + '&q=' + param(state.userQuery)),
        state.section==='reviews'?request<List<ReviewTask> & { fallbackReviewer?: ReviewFallback | null }>('/api/admin/review-tasks'):undefined,
      ])
      state.users = users.items ?? []
      if(!state.users.some(u=>u.id===state.selectedUser))state.selectedUser=state.users[0]?.id??''
      state.reviewTasks = tasks?.items ?? []
      state.fallbackReviewer = tasks?.fallbackReviewer ?? null
      break
    }
    case 'ratings':
      state.ratings = (await request<List<Rating>>('/api/ratings' + pageParams())).items ?? []
      if (state.rating) await loadRating(state.rating.id)
      break
    case 'audit':
      state.audit = (await request<List<Audit>>('/api/admin/audit' + pageParams())).items ?? []
  }
}

async function loadRating(id: string) {
  const rating = await request<Rating>('/api/ratings/' + param(id))
  const revision = await request<NonNullable<typeof state.revision>>('/api/submissions/' + param(rating.submissionId))
  state.rating = rating
  state.revision = revision
}

async function openAdmin(user: User) {
  if (user.role !== 'admin') {
    try { await request('/api/auth/logout', 'POST') } finally { setSession('') }
    throw new Error('此账号没有管理员权限。学习课程请前往学生登录。')
  }
  state.user = user
  state.section = location.hash === '#feedback' ? 'feedback' : 'home'
  await loadSection()
}

async function loginUser(form: FormData) {
  const result = await request<{ token: string; user: User }>('/api/auth/login', 'POST', {
    username: get(form, 'username'), password: String(form.get('password') ?? ''),
  })
  setSession(result.token)
  await openAdmin(result.user)
}

async function start() {
  if (restoreSession()) {
    app.innerHTML = '<main class="login-layout" role="status">正在确认登录状态…</main>'
    try {
      await openAdmin(await request<User>('/api/me'))
    } catch (error) {
      if (error instanceof APIError && (error.status === 401 || error.status === 403)) signedOut()
      state.failure = true
      state.notice = error instanceof APIError && error.status === 401 ? '登录已过期，请重新登录。'
        : error instanceof Error ? error.message : '无法恢复登录，请重新登录。'
    }
  }
  render()
}

function signedOut() {
  setSession('')
  releases = new ReleaseAdmin()
  feedback = new FeedbackAdmin()
  jobs = new JobAdmin()
  growth = new GrowthAdmin()
  state.overview=null
  state.userQuery=''
  state.editContent=false
  state.selectedUser=''
  state.user = null
  state.choices=[]
  state.catalog = null
  state.drafts = null
  navigateCatalog('stages')
  state.users = []
  state.reviewTasks = []
  state.fallbackReviewer = null
  state.ratings = []
  state.rating = null
  state.revision = null
  state.audit = []
  state.page = 0
}

function hasDependents(group: RecordGroup, id: string) {
  switch (group) {
    case 'stages':
      return [...catalogRows('tasks'), ...catalogRows('courses'), ...catalogRows('projects')]
        .some(row => row.record.stageId === id)
    case 'tasks':
      return catalogRows('courses').some(row => row.record.taskId === id) ||
        catalogRows('projects').some(row => row.record.milestones?.some(item => item.taskIds?.includes(id)))
    case 'projects':
      return catalogRows('tasks').some(row => row.record.projectId === id)
    default:
      return false
  }
}

async function discardDraft(group: RecordGroup, id: string) {
  const current = rowByID(group, id)
  if (!current || current.status === '已发布') return
  if (!current.old && hasDependents(group, id)) {
    throw new Error('此草稿还有关联内容。请先处理这些记录，再撤销草稿。')
  }
  await request('/api/admin/draft-changes/' + group + '/' + param(id), 'DELETE')
  await loadSection()
  return '已撤销此草稿。'
}

async function run(work: () => Promise<void | string>, source?: HTMLFormElement) {
  if (state.busy) return
  const signedIn = Boolean(state.user)
  state.busy = true
  app.setAttribute('aria-busy', 'true')
  const progress = app.querySelector<HTMLDivElement>('.notice')!
  progress.classList.remove('failure', 'hidden')
  progress.textContent = '正在处理…'
  let preserveForm = false
  try {
    state.notice = (await work()) || ''
    state.failure = false
  } catch (error) {
    if (error instanceof APIError && error.status === 401 && state.user) signedOut()
    else if (state.section === 'growth' && error instanceof APIError && [403, 404].includes(error.status)) growth = new GrowthAdmin()
    else preserveForm = (!signedIn || Boolean(state.user)) && progress.isConnected && Boolean(source?.isConnected || document.activeElement?.closest('form'))
    state.notice = error instanceof Error ? error.message : '操作未完成。'
    state.failure = true
  } finally {
    state.busy = false
    app.removeAttribute('aria-busy')
    if (preserveForm) {
      progress.scrollIntoView({block:"nearest"})
      progress.classList.add('failure')
      progress.setAttribute('role', 'alert')
      progress.textContent = state.notice
      const inForm = source?.querySelector<HTMLElement>('.job-form-error, .release-error')
      if (inForm) {
        inForm.textContent = state.notice
        inForm.scrollIntoView({ block: 'nearest' })
      }
    } else {
      render()
    }
  }
}

app.addEventListener('input', event => {
  const textarea = event.target
  if (textarea instanceof HTMLElement && textarea.closest('[data-micro-editor]')) return microInput(textarea)
  if ((textarea instanceof HTMLTextAreaElement || textarea instanceof HTMLInputElement) && textarea.form?.dataset.form === 'entity') {
    const row = textarea.closest('.video-row')
    if (row) {
      row.querySelector('.video-error')!.textContent = ''
      row.querySelector('[name=videoSource]')!.removeAttribute('aria-invalid')
    }
    if (row || textarea.name === 'markdown') closePreviews(textarea.form)
  }
  if (activeJobs() && textarea instanceof HTMLElement) {
    const form = textarea.closest('form')
    if (form && textarea.closest('[data-invite-picker]')) return updatePicker(form, textarea)
    if (form?.dataset.form === 'job-invite') return
    if (form) activeJobs()?.remember(form)
  }
  if (textarea instanceof HTMLTextAreaElement && textarea.name === 'rule' && textarea.form) {
    showRuleValidation(textarea.form)
  }
})

app.addEventListener('keydown', event => {
  if (event.key !== 'Enter' || event.isComposing || !(event.target instanceof HTMLInputElement)) return
  const preview = event.target.closest('[data-micro-preview]')
  if (!preview) return
  event.preventDefault()
  preview.querySelector<HTMLButtonElement>('[data-micro-action=check]')?.click()
})

app.addEventListener('change', event => {
  const select = event.target
  if (select instanceof HTMLSelectElement && select.dataset.feedbackFilter && state.section === 'feedback') {
    return void run(() => feedback.filter(select.dataset.feedbackFilter!,select.value))
  }
  if (select instanceof HTMLInputElement && select.form?.dataset.form === 'release' && select.type === 'file') {
    return releases.selectFiles(select)
  }
  if (!(select instanceof HTMLSelectElement) || select.form?.dataset.form !== 'entity') return
  if (select.name === 'rule-example') changeRuleExample(select.form)
  if (select.name === 'previewPlatform') previewMarkdown(select.form, selectedRecord(), 'refresh')
  if (select.name === 'evaluation' || select.name === 'kind' || select.name==='inputType') {
    if (select.name === 'kind') closePreviews(select.form)
    syncEvaluation(select.form)
    showRuleValidation(select.form)
  }
})

const selectedRow = () => scopedRows().find(item => item.record.id === state.selected)
const selectedRecord = () => selectedRow()?.record

app.addEventListener('click', event => {
  if (state.busy || handleMicroAction(event) || handleConfigFormsAction(event)) return
  const button = (event.target as HTMLElement).closest<HTMLButtonElement>('button[data-action]')
  if (!button) return

  const action = button.dataset.action
  const id = button.dataset.id ?? ''
  if (action === 'show-password') {
    const password = app.querySelector<HTMLInputElement>('#admin-password')!
    const show = password.type === 'password'
    password.type = show ? 'text' : 'password'
    button.textContent = show ? '隐藏' : '显示'
    button.setAttribute('aria-label', show ? '隐藏密码' : '显示密码')
    password.focus()
    return
  }
  if (action === 'release-platform' && button.getAttribute('aria-pressed') === 'true') return
  if (action?.startsWith('job-invite-') && button.form) {
    const task = activeJobs()
    if (task && button.form.reportValidity()) void run(() => task.invite(button), button.form)
    return
  }
  if (action === 'job-match' && button.form) {
    // Matching is optional. Keep the draft editable while the read-only lookup is running.
    const form = button.form
    void activeJobs()?.preview(form)?.catch(error => {
      if (form.isConnected) void run(() => Promise.reject(error), form)
    })
    return
  }
  if (action === 'select-entity' && id === state.selected) return
  if(action==='menu'){
    const expanded=button.getAttribute('aria-expanded')!=='true'
    button.setAttribute('aria-expanded',String(expanded))
    app.querySelector('.sidebar nav')!.classList.toggle('expanded',expanded)
    return
  }
  if (['open-child','select-entity','edit-entity','catalog-drill','create','create-micro'].includes(action??'') && innerWidth<=740) {
    requestAnimationFrame(()=>app.querySelector('.editor')?.scrollIntoView({block:'start'}))
  }
  if (action === 'catalog-scope' && (state.group === 'projects') === (button.dataset.group === 'projects')) return
  if (action === 'add-video' || action === 'remove-video') return changeVideoRows(button)
  if (action === 'markdown-preview' || action === 'preview-videos') return previewMarkdown(button.form!, selectedRecord(), action)

  if (action === 'copy-rule-example' || action === 'insert-rule-example') {
    const form = button.closest('form')
    if (form) void ruleExampleAction(form, action)
    return
  }

  void run(async () => {
    if (state.section === 'feedback' && action?.startsWith('feedback-')) return feedback.action(button)
    if (state.section === 'releases' && action?.startsWith('release-')) return releases.action(button)
    if (state.section === 'growth' && (action?.startsWith('growth-') || action === 'job-back')) return growth.action(button)
    if (action==='job-new') state.choices=(await request<List<Pick<Entity,'id'|'title'>>>('/api/admin/project-choices')).items
    if (action?.startsWith('job-')) return activeJobs()?.action(button, state.choices)
    switch (action) {
      case 'section':
        if (state.section === 'growth') growth = new GrowthAdmin()
        state.section = (button.dataset.section ?? button.dataset.target) as Section
        state.userQuery=''
        state.selectedUser=''
        state.editContent=false
        if (state.selected==='@new') state.selected=''
        if (state.section==='catalog')navigateCatalog(button.dataset.projects?'projects':'stages')
        if (state.section==='feedback')feedback=new FeedbackAdmin(button.dataset.new?'new':'')
        if (state.section === 'feedback' || location.hash === '#feedback') {
          history.replaceState(null, '', location.pathname + location.search + (state.section === 'feedback' ? '#feedback' : ''))
        }
        state.page = 0
        state.rating = null
        await loadSection()
        window.scrollTo(0,0)
        break
      case 'refresh':
        await loadSection()
        return '已刷新。'
      case 'logout':
        try { await request('/api/auth/logout', 'POST') } finally { signedOut() }
        break
      case 'catalog-scope':
        if (button.dataset.group === 'projects') navigateCatalog('projects')
        else if (state.group === 'projects') navigateCatalog('stages')
        break
      case 'open-child':
        if(state.group==='stages') navigateCatalog('tasks',state.selected,'',id)
        else if(state.group==='tasks') navigateCatalog('courses',state.stageId,state.selected,id)
        break
      case 'catalog-drill': {
        const parent = selectedRecord()
        if (!parent) break
        if (state.group === 'stages') navigateCatalog('tasks', parent.id)
        else if (state.group === 'tasks') navigateCatalog('courses', state.stageId, parent.id)
        break
      }
      case 'catalog-back-stages':
        navigateCatalog('stages', '', '', state.stageId)
        break
      case 'catalog-back-tasks':
        navigateCatalog('tasks', state.stageId, '', state.taskId)
        break
      case 'create':
      case 'create-micro':
        if (mayCreate()) {
          state.newMicro = action === 'create-micro'
          state.selected = '@new'
        }
        break
      case 'edit-entity':
        state.editContent=true
        break
      case 'cancel-edit':
        state.editContent=false
        reconcileCatalog()
        if(state.selected==='@new') state.selected=scopedRows()[0]?.record.id??''
        break
      case 'select-entity':
        state.editContent=false
        if (scopedRows().some(row => row.record.id === id)) state.selected = id
        break
      case 'select-user':
        state.selectedUser = id
        requestAnimationFrame(()=>app.querySelector<HTMLElement>('.profile-pane')?.focus({preventScroll:innerWidth>740}))
        break
      case 'unpublish':
        await request('/api/admin/drafts/' + state.group + '/' + param(state.selected), 'DELETE')
        await loadCatalog()
        return '下架已加入待发布变化。'
      case 'discard':
        return discardDraft(state.group, state.selected)
      case 'discard-orphan': {
        const group = button.dataset.group as RecordGroup
        if (groups.includes(group) && rowByID(group, id)?.status === '草稿') return discardDraft(group, id)
        break
      }
      case 'publish': {
        const result = await request<Batch>('/api/admin/publish', 'POST')
        await loadSection()
        return result.toVersion === result.fromVersion ? '没有内容变更。' : '已发布公共课程 v' + result.toVersion + '。'
      }
      case 'select-rating':
        await loadRating(id)
        break
      case 'previous':
      case 'next':
        state.page += action === 'previous' ? -1 : 1
        state.rating = null
        state.selectedUser = ''
        await loadSection()
        break
    }
  })
})

function scores(form: HTMLFormElement): DimensionScore[] {
  return Array.from(form.querySelectorAll<HTMLFieldSetElement>('fieldset[data-dimension]'), field => {
    const value = (name: string) => field.querySelector<HTMLInputElement | HTMLSelectElement | HTMLTextAreaElement>('[name=' + name + ']')?.value.trim() ?? ''
    const conclusion = value('conclusion')
    return {
      dimension: field.dataset.dimension!,
      level: conclusion === 'passed' && value('level') ? Number(value('level')) : null,
      requiredMet: conclusion === 'passed' && Boolean(field.querySelector<HTMLInputElement>('[name=requiredMet]')?.checked),
      conclusion,
      evidence: value('dimensionEvidence'),
      issues: value('issues'),
    }
  })
}

app.addEventListener('submit', event => {
  event.preventDefault()
  if (state.busy) return
  const form = event.target as HTMLFormElement
  const task = activeJobs()
  if (form.dataset.form === 'job-match' || form.dataset.form === 'job-invite') return
  if (task && form.dataset.form?.startsWith('job-')) {
    void run(() => task.submit(form), form)
    return
  }
  if (form.dataset.form === 'entity' && !showRuleValidation(form, true)) return
  const values = new FormData(form)
  const media = form.dataset.form === 'entity' ? editedVideos(form, values, selectedRecord()) : {}
  if (!media) return
  if (state.section === 'releases' && form.dataset.form === 'release-github') {
    void run(() => releases.importGitHub(values), form)
    return
  }
  if (state.section === 'releases' && form.dataset.form === 'release') {
    void run(() => releases.upload(form, values), form)
    return
  }
  if (state.section === 'growth' && form.dataset.form === 'growth-search') {
    void run(() => growth.search(values), form)
    return
  }
  const user = '/api/admin/users/' + param(state.selectedUser)
  const rating = '/api/admin/ratings/' + param(state.rating?.id ?? '')
  void run(async () => {
    switch (form.dataset.form) {
      case 'login':
        return loginUser(values)
      case 'entity': {
        const record = {
          ...readEntity(values, state.group, state, media, selectedRecord()),
          ...(state.group === 'tasks' && get(values, 'kind') === 'micro' ? { quiz: readMicro(form) } : readConfigForms(form)),
        }
        await request('/api/admin/drafts/' + state.group + '/' + param(record.id), 'PUT', record)
        state.editContent=false
        state.selected = record.id
        await loadCatalog()
        return '草稿已保存。'
      }
      case 'import': {
        const file = values.get('file')
        if (!(file instanceof File) || !file.size || file.size > 4 * 1024 * 1024) throw new Error('请选择不超过 4 MiB 的课程 JSON 文件。')
        await request('/api/admin/content/import', 'POST', JSON.parse(await file.text()))
        await loadSection()
        return '已导入为草稿。'
      }
      case 'user-search':
        state.userQuery=get(values,'q')
        state.page=0
        state.selectedUser=''
        await loadSection()
        return
      case 'role':
        await request(user + '/role', 'PUT', { role: get(values, 'role') })
        await loadSection()
        return '已更新角色。'
      case 'review-fallback': {
        const candidate = state.users.find(item => item.id === state.selectedUser)
        if (!candidate) throw new Error('请先选择账号。')
        const previousId = state.fallbackReviewer?.id ?? ''
        const clear = previousId === candidate.id
        const prompt = clear ? '取消全站默认评审人后，仍无人可评的作业将提醒管理员处理。'
          : '将「' + candidate.username + '」设为全站默认评审人，接收所有无人可评的普通作业。'
        if (!confirm(prompt + '确认继续吗？')) return
        await request('/api/admin/review-fallback', 'PUT', { reviewerId: clear ? '' : candidate.id, previousId })
        await loadSection()
        return clear ? '已取消全站默认评审人。' : '已设置全站默认评审人。'
      }
      case 'review-tasks':
        await request(user + '/review-tasks', 'PUT', { taskIds: values.getAll('taskIds') })
        await loadSection()
        return '已更新课程评审权限。'
      case 'qualifications':
        await request(user + '/qualifications', 'PUT', { dimensions: values.getAll('dimensions') })
        await loadSection()
        return '已更新评审资格。'
      case 'xp':
        form.dataset.idempotencyKey ||= crypto.randomUUID()
        await request(user + '/xp', 'POST', {
          taskId: get(values, 'taskId'), amount: Number(get(values, 'amount')),
          reason: get(values, 'reason'), idempotencyKey: form.dataset.idempotencyKey,
        })
        await loadSection()
        return '已写入经验账本。'
      case 'assign':
        if(values.getAll('reviewer').some(v=>!v))throw new Error('请选择所有评审人。')
        await request(rating + '/assign', 'POST', { reviewerIds: values.getAll('reviewer').map(value => String(value).trim()) })
        await loadSection()
        return '已分配独立评审。'
      case 'resolve':
        await request(rating + '/resolve', 'POST', { reason: get(values, 'reason'), evidence: get(values, 'evidence'), scores: scores(form) })
        await loadSection()
        return '已记录复核。'
      case 'revoke':
        await request(rating + '/revoke', 'POST', { dimension: form.dataset.dimension, reason: get(values, 'reason') })
        await loadSection()
        return '已撤销该等级，保留历史记录。'
    }
  }, form.dataset.form === 'login' ? form : undefined)
})

void start()
