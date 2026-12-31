import DOMPurify from 'dompurify'
import MarkdownIt from 'markdown-it'
import { createCourseMarkdown, normalizeCourseVideo } from '../../../packages/contracts/markdown'
import { coursePlatform, coursePlatforms, type CoursePlatform } from '../../../packages/contracts/coursePlatform'
import type { Entity, Link, RecordGroup } from './api'
import { configForms } from './config-forms'
import { ruleField, validateRule } from './rule-editor'
import { readVideoFields } from './video-fields'

const markdown = new MarkdownIt({ html: false, linkify: true })
markdown.renderer.rules.image = (tokens, index) =>
  `<a href="${escape(tokens[index].attrGet('src') ?? '')}" rel="noreferrer" target="_blank">查看图片：${escape(tokens[index].content)}</a>`

const sanitizer = DOMPurify(window)
sanitizer.addHook('afterSanitizeAttributes', node => {
  if (node instanceof HTMLAnchorElement) {
    node.setAttribute('rel', 'noopener noreferrer')
    node.setAttribute('target', '_blank')
  }
})

export function escape(value: unknown) {
  return String(value ?? '').replace(/[&<>"']/g, character => ({
    '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;',
  })[character]!)
}

const renderMarkdown = createCourseMarkdown(markdown, (html, options) => sanitizer.sanitize(html, options))

export function input(name: string, label: string, value: unknown = '', attributes = '') {
  return `<label class="field"><span>${label}</span><input name="${name}" value="${escape(value)}" ${attributes}></label>`
}

export function area(name: string, label: string, value: unknown, rows = 3, attributes = '') {
  return `<label class="field"><span>${label}</span><textarea name="${name}" rows="${rows}" ${attributes}>${escape(value)}</textarea></label>`
}

export function select(name: string, label: string, value: unknown, options: Record<string, string>) {
  return `<label class="field"><span>${label}</span><select name="${name}">
    ${Object.entries(options).map(([key, text]) => `<option value="${escape(key)}" ${key === value ? 'selected' : ''}>${escape(text)}</option>`).join('')}
  </select></label>`
}

export function get(form: FormData, key: string) {
  return String(form.get(key) ?? '').trim()
}

export const split = (value: string) => value.split('\n').map(text => text.trim()).filter(Boolean)
const lines = (value?: string[]) => value?.join('\n') ?? ''
const links = (value?: Link[]) => value?.map(link => `${link.title} | ${link.url}`).join('\n') ?? ''
const lineFields = {
  prerequisites: '先修建议',
  requirements: '任务要求',
  deliverables: '交付物',
  standards: '验收标准',
  commonErrors: '常见错误',
  skills: '涉及技能',
} as const

export const groupLabels: Record<RecordGroup, string> = {
  stages: '学习阶段', tasks: '关卡', courses: '课程', projects: '项目',
}
export const groups = Object.keys(groupLabels) as RecordGroup[]
const kinds = { file: '文件与目录', web: '网页交互', http: 'HTTP 接口', database: '数据库', manual: '纯人工' }

function videoRow(video?: Link) {
  return `<div class="video-row">
    ${area('videoSource', 'B 站嵌入代码、视频链接或 BV 号', video?.url, 3,
      'spellcheck="false" autocapitalize="off" placeholder="从 Bilibili 的「分享」中复制完整的 &lt;iframe …&gt;&lt;/iframe&gt;，也可粘贴视频页长链接或 BV 号"')}
    <p class="video-error" role="alert"></p>
    <div class="video-caption">
      ${input('videoTitle', '视频标题（可选）', video?.title, 'maxlength="140" placeholder="教学视频"')}
      <button class="button small subtle danger" type="button" data-action="remove-video">移除视频</button>
    </div>
  </div>`
}

function videoEditor(entity: Entity, group: RecordGroup, existing: boolean) {
  if (group === 'stages') return ''
  const position = group === 'courses' ? '学生打开这节课时，会在课程正文下方看到视频。'
    : group === 'projects' ? '视频显示在项目教程正文下方。'
    : `<span data-task-video>视频显示在「任务与教程」的关卡说明下方、本关课程之前。</span>
       <span data-micro-video hidden>视频显示在「跟着做」的第一项，配套课程排在后面。</span>
       如需给某节课配视频，${existing ? '' : '先保存本关草稿，再'}点上方「管理本关课程」，选择或新建课程。`
  return `<fieldset data-video-editor>
    <legend>教学视频</legend>
    <p class="editor-guide">${position}</p>
    <div data-video-list>${entity.videos?.length ? entity.videos.map(videoRow).join('') : videoRow()}</div>
    <div class="video-actions">
      <button class="button small" type="button" data-action="add-video">＋ 添加视频</button>
      <button class="button small" type="button" data-action="preview-videos" aria-controls="video-preview" aria-expanded="false">预览视频</button>
    </div>
    <div id="video-preview" class="prose preview hidden"></div>
  </fieldset>`
}

export function editedVideos(form: HTMLFormElement, data: FormData, previous?: Entity) {
  const { videos, errors } = readVideoFields(data, previous?.videos, normalizeCourseVideo)
  const sources = form.querySelectorAll<HTMLTextAreaElement>('[name=videoSource]')
  sources.forEach((source, i) => {
    source.setAttribute('aria-invalid', String(Boolean(errors[i])))
    source.closest('.video-row')!.querySelector('.video-error')!.textContent = errors[i]
  })
  const first = errors.findIndex(Boolean)
  if (first >= 0) {
    sources[first].closest('details')?.setAttribute('open','')
    sources[first].focus()
    return
  }
  return { videos }
}

function setPreview(form: HTMLFormElement, id: string, content = '') {
  const preview = form.querySelector<HTMLElement>('#' + id)
  if (!preview || (!content && preview.classList.contains('hidden'))) return
  const button = form.querySelector<HTMLButtonElement>('[aria-controls="' + id + '"]')!
  button.setAttribute('aria-expanded', String(Boolean(content)))
  button.textContent = content ? '收起预览' : id === 'video-preview' ? '预览视频' : '预览正文'
  preview.classList.toggle('hidden', !content)
  preview.innerHTML = content
}

export function closePreviews(form: HTMLFormElement) {
  setPreview(form, 'video-preview')
  setPreview(form, 'markdown-preview')
}

export function previewMarkdown(form: HTMLFormElement, course: Entity | undefined, action: 'preview-videos' | 'markdown-preview' | 'refresh') {
  const videoOnly = action === 'preview-videos'
  const refresh = action === 'refresh'
  const id = videoOnly ? 'video-preview' : 'markdown-preview'
  const preview = form.querySelector<HTMLElement>('#' + id)!
  const open = !preview.classList.contains('hidden')
  if (refresh && !open) return
  closePreviews(form)
  if (open && !refresh) return
  const fields = editedVideos(form, new FormData(form), course)
  if (!fields) return
  if (videoOnly && !fields.videos?.length) {
    form.querySelector('.video-error')!.textContent = '请先填写要预览的 B 站视频。'
    form.querySelector<HTMLTextAreaElement>('[name=videoSource]')!.focus()
    return
  }
  const body = videoOnly ? '' : form.querySelector<HTMLTextAreaElement>('[name=markdown]')!.value
  const device = form.querySelector<HTMLSelectElement>('[name=previewPlatform]')!.value as CoursePlatform
  const html = renderMarkdown(body, fields.videos, videoOnly ? undefined : course?.id, device)
  setPreview(form, id, html || (body ? '当前设备没有可展示的步骤。' : '正文为空。'))
  if (!refresh) preview.scrollIntoView({ block: 'nearest' })
}

export function changeVideoRows(button: HTMLButtonElement) {
  const form = button.form!
  closePreviews(form)
  const list = form.querySelector('[data-video-list]')!
  const row = button.closest('.video-row')
  const neighbor = row?.nextElementSibling ?? row?.previousElementSibling
  row?.remove()
  if (!neighbor) list.insertAdjacentHTML('beforeend', videoRow())
  const target = neighbor ?? list.lastElementChild!
  target.querySelector<HTMLTextAreaElement>('[name=videoSource]')!.focus()
}

export function entityForm(entity: Entity, group: RecordGroup, existing: boolean, stages: Entity[], projects: Entity[], tasks: Entity[]) {
  const options = (entities: Entity[], selected?: string) => {
    const choices: Record<string, string> = { '': '请选择', ...Object.fromEntries(entities.map(record => [record.id, record.title])) }
    if (selected && !Object.hasOwn(choices, selected)) choices[selected] = selected + '（记录不可用）'
    return choices
  }
  const work = group === 'tasks' || group === 'projects'
  const basics=`<div class="fields cols-2">
    ${input('id', '记录 ID', entity.id, 'required pattern="[a-z][a-z0-9_\\-]{0,95}" ' + (existing ? 'readonly' : 'placeholder="例如 html-profile"'))}
    ${input('title', '名称', entity.title, 'required maxlength="180"')}
    ${input('order', '排序', entity.order, 'type="number" min="0" required')}
    ${group === 'projects' ? select('stageId', '学习阶段', entity.stageId, options(stages, entity.stageId)) : ''}
    ${group === 'tasks' ? select('projectId', '关联项目（可选）', entity.projectId, options(projects, entity.projectId)) : ''}
  </div>
  ${area('summary', '简介', entity.summary)}`
  if(group==='stages')return basics
  return `${basics}
  <details class="editor-fold"><summary>教学视频${entity.videos?.length?' · '+entity.videos.length:''}</summary>${videoEditor(entity, group, existing)}</details>
  ${work ? `<fieldset><legend>${group === 'tasks' ? '关卡设置' : '学习与交付'}</legend>
    <div class="fields cols-2">
      ${select('kind', group === 'tasks' ? '关卡类型' : '项目类别', entity.kind,
        group === 'tasks' ? { ...kinds, micro: '即时练习' } : { practice: '普通练习', rating: '专项评级' })}
      ${group === 'projects' ? select('inputType', '本地验收输入', entity.inputType, { '': '无', ...kinds }) : ''}
      ${select('evaluation', '完成方式', entity.evaluation, { manual: '人工评审', auto: '自动验收（提交作品）', ...(group === 'projects' ? { rating: '多人独立评级' } : { local: '本地实操（验收通过即完成）', micro: '逐题答对即通关' }) })}
      ${select('databaseDriver', '练习数据库', entity.databaseDriver, { '': '不适用', sqlite: 'SQLite', mysql: 'MySQL' })}
      ${input('directory', 'GitHub 交付目录', entity.directory, 'placeholder="独立项目根目录填 ."')}
      ${input('xp', '首次完成奖励 XP', entity.xp ?? 0, 'type="number" min="0" max="1000" required')}
      ${group==='tasks'?input('tutorialXp', '首次阅读教程奖励 XP', entity.tutorialXp ?? 0, 'type="number" min="0" max="1000" required'):''}
    </div>
    <div data-full-task>
      <p class="editor-guide" id="grading-guide" role="status"></p>
      ${area('goal', '成果目标', entity.goal)}
      <details class="editor-fold"><summary>要求、交付物和验收标准</summary><div class="fields cols-2">
        ${Object.entries(lineFields).filter(([key])=>key!=='skills'||group==='projects').map(([key, label]) => area(key, label + '（每行一项）', lines(entity[key as keyof typeof lineFields]))).join('')}
      </div></details>
    </div>
  </fieldset>` : ''}
  <details class="editor-fold" data-full-task ${work?'':'open'}><summary>${group==='tasks'?'补充说明与资料':'正文与资料'}</summary>
  <fieldset data-full-task><legend>${group === 'tasks' ? '关卡补充说明' : '正文与资料'}</legend>
    ${area('markdown', group === 'courses' ? '课程正文（Markdown）' : '正文（Markdown）', entity.markdown, 12, 'spellcheck="false"')}
    <p class="editor-guide">想在段落之间播放视频？可直接在正文中插入 Bilibili、YouTube 或 Vimeo 的 iframe 代码，无需在「教学视频」中重复添加。</p>
    <details class="course-device-help">
      <summary>怎样让学生只看到本机操作？</summary>
      <p>通用内容照常写。系统专属步骤按下方示例分段，标记各占一行。学生端自动选择，你可以切换预览查看效果。</p>
      <pre>:::macos
打开访达，按 Shift + Command + N 新建文件夹。
:::
:::windows
打开文件资源管理器，按 Ctrl + Shift + N 新建文件夹。
:::
:::other
在文件管理器中新建文件夹。
:::</pre>
    </details>
    <div class="course-preview-controls">
      ${select('previewPlatform', '预览设备', coursePlatform(), coursePlatforms)}
      <button class="button small" type="button" data-action="markdown-preview" aria-controls="markdown-preview" aria-expanded="false">预览正文</button>
    </div>
    <div id="markdown-preview" class="prose preview hidden"></div>
    ${area('resources', '资料外链（每行：名称 | HTTPS 地址）', links(entity.resources))}
  </fieldset></details>
  ${work ? `<details data-full-task class="editor-fold"><summary>验收规则与 AI 政策</summary><fieldset data-full-task><legend>验收与 AI 政策</legend>
    ${select('aiPolicy', 'AI 政策', entity.aiPolicy, { restricted: '限制 AI 使用', encouraged: '鼓励 AI 使用' })}
    ${area('aiScope', '使用范围及披露要求', entity.aiScope)}
    ${area('contract', '接口与交付契约（Markdown）', entity.contract, 5)}
    ${ruleField(entity, group)}
  </fieldset></details>` : ''}
  ${configForms(entity, group, tasks)}`
}

export function syncEvaluation(form: HTMLFormElement) {
  const kind = form.querySelector<HTMLSelectElement>('select[name=kind]')
  const evaluation = form.querySelector<HTMLSelectElement>('select[name=evaluation]')
  if (!kind || !evaluation) return
  const special = kind.value === 'rating' || kind.value === 'micro'
  const micro = kind.value === 'micro'
  if (micro && evaluation.value !== 'micro') evaluation.dataset.previous = evaluation.value
  for (const option of evaluation.options) {
    option.hidden = option.disabled = special ? option.value !== kind.value
      : ['rating', 'micro'].includes(option.value) || (option.value === 'local' && kind.value === 'manual')
  }
  if (special) evaluation.value = kind.value
  else if (kind.value === 'manual') evaluation.value = 'manual'
  else if (!evaluation.value || ['rating', 'micro'].includes(evaluation.value)) evaluation.value = evaluation.dataset.previous || 'manual'
  const rubric = form.querySelector<HTMLFieldSetElement>('[data-config-editor=rubric]')
  if(rubric)rubric.disabled=rubric.hidden=evaluation.value!=='rating'
  const database = form.querySelector<HTMLSelectElement>('[name=databaseDriver]')
  const inputKind = form.querySelector<HTMLSelectElement>('[name=inputType]')?.value ?? kind.value
  if(database)database.closest('label')!.hidden=inputKind!=='database'
  const editor = form.querySelector<HTMLFieldSetElement>('[data-micro-editor]')
  if (!editor) return
  form.querySelector<HTMLElement>('[data-task-video]')!.hidden = micro
  form.querySelector<HTMLElement>('[data-micro-video]')!.hidden = !micro
  editor.hidden = editor.disabled = !micro
  const local = evaluation.value === 'local'
  const directory = form.querySelector<HTMLInputElement>('[name=directory]')!
  directory.closest('label')!.querySelector('span')!.textContent = local ? '建议练习目录（可选）' : 'GitHub 交付目录'
  directory.placeholder = local ? '例如 file-workspace' : '例如 html-profile'
  form.querySelector<HTMLElement>('[data-submission-guide]')!.hidden = local
  for (const block of form.querySelectorAll<HTMLElement>('[data-full-task], [data-config-editor=milestones]')) {
    block.hidden = micro
    if (block instanceof HTMLFieldSetElement) block.disabled = micro
  }
  for (const name of ['projectId', 'directory', 'tutorialXp']) {
    const field = form.querySelector<HTMLInputElement | HTMLSelectElement>('[name=' + name + ']')!
    field.disabled = micro
    field.closest('label')!.hidden = micro
  }
}

function parseLinks(form: FormData, key: string): Link[] {
  return split(get(form, key)).map(line => {
    const splitAt = line.indexOf('|')
    if (splitAt < 0) throw new Error('资料每行须按「名称 | HTTPS 地址」填写。')
    return { title: line.slice(0, splitAt).trim(), url: line.slice(splitAt + 1).trim() }
  })
}

export function readEntity(form: FormData, group: RecordGroup, parents: { stageId: string; taskId: string }, media: Pick<Entity, 'videos'>, previous?:Entity): Entity {
  const record: Entity = { id: get(form, 'id'), title: get(form, 'title'), order: Number(get(form, 'order')) }
  if (group === 'projects') record.stageId = get(form, 'stageId')
  if (group === 'tasks' || group === 'courses') record.stageId = parents.stageId
  if (group === 'courses') record.taskId = parents.taskId
  record.summary = get(form, 'summary')
  if(group==='stages')return {...record, markdown:previous?.markdown,resources:previous?.resources,videos:previous?.videos}
  if (media.videos?.length) record.videos = media.videos
  if (group === 'tasks' && get(form, 'kind') === 'micro') {
    return { ...record, kind: 'micro', evaluation: 'micro', xp: Number(get(form, 'xp')) }
  }
  record.markdown = get(form, 'markdown')
  record.resources = parseLinks(form, 'resources')
  if (group === 'tasks' || group === 'projects') {
    for (const key of ['projectId', 'kind', 'inputType', 'databaseDriver', 'evaluation', 'directory', 'goal', 'aiPolicy', 'aiScope', 'contract'] as const) {
      record[key] = get(form, key)
    }
    for (const key of Object.keys(lineFields) as (keyof typeof lineFields)[]) {
      record[key] = split(get(form, key))
    }
    record.xp = Number(get(form, 'xp'))
    record.tutorialXp = group==='tasks'?Number(get(form, 'tutorialXp')):previous?.tutorialXp
    if(group==='tasks') record.skills=previous?.skills
    if(record.evaluation!=='rating')record.rubric=previous?.rubric
    if((record.inputType||record.kind)!=='database')record.databaseDriver=previous?.databaseDriver??''
    const rule = validateRule(get(form, 'rule'), record.evaluation ?? '')
    if (rule.error) throw new Error(rule.error)
    record.rule = rule.value
  }
  return record
}
