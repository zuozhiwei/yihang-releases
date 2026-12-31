import type { Dimension, Entity, RecordGroup } from './api'
import './config-forms.css'

type Milestone = NonNullable<Entity['milestones']>[number]
type ConfigFields = Pick<Entity, 'milestones' | 'rubric'>

const rubricExamples: Record<string, Omit<Dimension, 'id'>> = {
  frontend: {
    title: '前端开发', maxLevel: 3,
    criteria: ['图书查询可操作，并明确显示加载、空结果和请求失败状态。'],
    required: ['提交的界面实际调用分页查询接口，网络中断后仍可恢复查询。'],
    levels: [
      '实现可读的图书列表并能说明数据来自哪里。',
      '接入查询和分页，输入变更后回到第一页。',
      '正确处理空结果和失败重试，能通过复跑演示完整流程。',
      '在慢请求和连续操作时保持页面状态正确，并提供回归用例。',
      '用可复跑的测试和数据说明界面体验的持续改进。',
    ],
  },
  backend: {
    title: '后端开发', maxLevel: 3,
    criteria: ['借阅和归还遵守明确的角色与业务状态。'],
    required: ['固定版本通过库存不足、重复归还和无权限借阅三项验收。'],
    levels: [
      '提供可调用的图书列表接口，并说明参数和返回值。',
      '完成借阅与归还，可复跑错误输入和状态变更。',
      '用测试证明权限、事务和重复操作符合契约。',
      '通过可复跑的并发用例验证库存一致性与异常补偿。',
      '结合负载测试和生产运行证据，解释具体取舍和回滚策略。',
    ],
  },
  database: {
    title: '数据库', maxLevel: 3,
    criteria: ['关系约束、库存更新和报表查询符合业务含义。'],
    required: ['从空练习库执行迁移，并通过前后数据核对证明归还没有重复增加库存。'],
    levels: [
      '按迁移建立图书、读者和借阅表。',
      '使用外键和查询区分当前借阅及历史记录。',
      '用事务前后记录证明库存与借阅状态一致。',
      '以执行计划和并发测试说明索引和隔离级别的选择。',
      '提供数据规模变化下的迁移、恢复和性能验证记录。',
    ],
  },
  deployment: {
    title: '部署运维', maxLevel: 3,
    criteria: ['部署说明覆盖运行依赖、反向代理、健康检查与回滚。'],
    required: ['在干净的练习环境按说明启动，通过 Nginx 访问前端和 API。'],
    levels: [
      '能运行应用并找到进程日志。',
      '配置反向代理，通过公开入口访问网页和 API。',
      '提供可复跑部署说明，重启后服务及数据仍可用。',
      '演练健康检查、告警和版本回滚并保存记录。',
      '用运行数据验证容量、恢复时间和持续维护方案。',
    ],
  },
  testing: {
    title: '测试质量', maxLevel: 3,
    criteria: ['测试覆盖关键流程以及特定失败场景，能定位失败原因。'],
    required: ['正常、权限拒绝和重复归还用例均可从干净环境复跑。'],
    levels: [
      '按清单重复执行一个主流程并记录实际结果。',
      '编写可复跑的正常和故障用例并说明如何运行。',
      '为权限、库存和重复操作各提供定向回归证据。',
      '覆盖环境失败和并发边界，测试数据可重复清理。',
      '以缺陷复盘和稳定性数据说明测试方案的改进效果。',
    ],
  },
  design: {
    title: '系统设计', maxLevel: 3,
    criteria: ['接口边界、角色权限和数据状态有一致的设计说明。'],
    required: ['固定提交包含借阅状态图、接口契约和前后端边界说明。'],
    levels: [
      '画出客户端、服务端和数据存储之间的调用关系。',
      '写清请求、响应以及借阅状态和权限边界。',
      '用代码和验收证据解释事务边界与接口设计决策。',
      '比较可行方案，使用故障证据说明扩展和可靠性取舍。',
      '记录上线后的演进，并核对设计假设和实际运行结果。',
    ],
  },
  communication: {
    title: '需求沟通', maxLevel: 3,
    criteria: ['需求确认记录表明沟通双方如何解决歧义并更新验收标准。'],
    required: ['提供两方参与的脱敏会议记录或评论链接，并说明采纳的反馈。'],
    levels: [
      '复述已确认的用户目标，并保留提问与反馈记录。',
      '澄清一项需求歧义，记录讨论结果及变更。',
      '将协商结果落实到交付标准，并得到相关方确认。',
      '协调多方意见并记录优先级和取舍依据。',
      '通过多个阶段的真实反馈证明需求沟通持续改进。',
    ],
  },
  coordination: {
    title: '项目统筹', maxLevel: 3,
    criteria: ['任务负责人、跨角色依赖及里程碑调整可追溯。'],
    required: ['提供真实小组分工、协作过程和至少一次里程碑检查记录。'],
    levels: [
      '列出可交付任务、负责人和计划时间。',
      '跟踪协作进展并记录一项依赖处理。',
      '根据反馈调整里程碑，能解释对其他成员的影响。',
      '处理多个任务依赖和风险，保存调整及跟踪结果。',
      '以交付和复盘证据说明协作流程调整的收益。',
    ],
  },
}

const milestoneExample: Milestone = {
  title: '完成图书查询与分页',
  description: '提交可运行的列表页和接口契约。验收时按关键词查询，并展示空结果和下一页。',
}

const removals = new WeakMap<HTMLElement, HTMLDetailsElement[]>()

function escape(text: string) {
  return text.replace(/[&<>"']/g, character => {
    switch (character) {
      case '&': return '&amp;'
      case '<': return '&lt;'
      case '>': return '&gt;'
      case '"': return '&quot;'
      default: return '&#39;'
    }
  })
}

function button(action: string, label: string, extra = '') {
  return `<button type="button" data-config-action="${action}" class="button small ${extra}">${label}</button>`
}

function field(name: string, title: string, value = '', multiline = false) {
  const control = multiline
    ? `<textarea rows="2" data-config-field="${name}" aria-label="${escape(title)}">${escape(value)}</textarea>`
    : `<input data-config-field="${name}" aria-label="${escape(title)}" value="${escape(value)}">`
  return `<label class="field"><span>${title}</span>${control}</label>`
}

function taskOptions(entity: Entity, tasks: readonly Entity[], selected = '') {
  const relevant = tasks.filter(task => (entity.id && task.projectId === entity.id) || (entity.stageId && entity.stageId === task.stageId))
  const remaining = tasks.filter(task => !relevant.includes(task))
  const group = (label: string, values: readonly Entity[]) => values.length
    ? `<optgroup label="${label}">${values.map(task =>
      `<option value="${escape(task.id)}" ${task.id === selected ? 'selected' : ''}>${escape(task.title || task.id)} · ${escape(task.id)}</option>`).join('')}</optgroup>`
    : ''
  const missing = selected && !tasks.some(task => task.id === selected)
    ? `<option value="${escape(selected)}" selected>当前不可选 · ${escape(selected)}</option>`
    : ''
  return missing + group('关联项目或同阶段', relevant) + group('其他阶段', remaining)
}

function taskChoice(options: string) {
  return `<div class="config-row" data-config-row>
    <label class="field"><span>关联关卡</span>
      <select data-config-task aria-label="关联关卡">
        <option value="">请选择关卡</option>${options}
      </select>
    </label>
    ${button('remove-row', '移除关卡', 'danger')}
  </div>`
}

function milestoneCard(value: Milestone, optionsFor: (selected: string) => string, active = false) {
  return `<details class="config-card" data-config-item ${active ? 'open' : ''}>
    <summary>${escape(value.title || '新里程碑')}</summary>
    <div class="config-card-body">
      ${field('title', '里程碑名称', value.title)}
      ${field('description', '交付与验收说明', value.description, true)}
      <div data-config-rows>${(value.taskIds ?? []).map(id => taskChoice(optionsFor(id))).join('')}</div>
      <div class="config-actions">
        ${button('link-task', '关联关卡')}
        ${button('remove-card', '删除里程碑', 'danger')}
      </div>
    </div>
  </details>`
}

function criterionRow(label: string, value = '') {
  return `<div class="config-row" data-config-row>
    ${field('criterion', label, value, true)}
    ${button('remove-row', '移除', 'danger')}
  </div>`
}

function criterionList(key: 'criteria' | 'required', title: string, values: string[]) {
  return `<div class="config-criteria" data-config-criteria="${key}">
    <h3>${title}</h3>
    <div data-config-rows>${values.map(value => criterionRow(title, value)).join('')}</div>
    ${button('add-criterion', '添加' + (key === 'criteria' ? '标准' : '必达项'))}
  </div>`
}

function rubricCard(dimension: Dimension, active = false) {
  const { id, title, maxLevel, levels, criteria, required } = dimension
  const maxLevelOptions = [1, 2, 3, 4, 5].map(level =>
    `<option value="${level}" ${level === maxLevel ? 'selected' : ''}>${level} 级</option>`).join('')
  return `<details class="config-card" data-config-item data-config-dimension="${escape(id)}" ${active ? 'open' : ''}>
    <summary>${escape(title || rubricExamples[id]?.title || id)}</summary>
    <div class="config-card-body">
      <p class="muted">系统维度 ${escape(id)}</p>
      <div class="fields cols-2">
        ${field('title', '维度名称', title)}
        <label class="field"><span>项目可授予的最高等级</span><select data-config-field="maxLevel" aria-label="项目可授予的最高等级">${maxLevelOptions}</select></label>
      </div>
      ${criterionList('criteria', '评审标准', criteria)}
      ${criterionList('required', '必达项', required)}
      <div class="config-levels">
        <h3>各级可观察表现</h3>
        ${[1, 2, 3, 4, 5].map((level, index) => field('level', level + ' 级表现', levels[index], true)).join('')}
      </div>
      ${button('remove-card', '移除此维度', 'danger')}
    </div>
  </details>`
}

function configHeader() {
  return `<button type="button" data-config-action="undo" class="button small" hidden>撤销删除</button>
    <p class="config-status" role="status"></p>`
}

export function configForms(entity: Entity, group: RecordGroup, tasks: readonly Entity[]) {
  if (group !== 'tasks' && group !== 'projects') return ''
  const optionsFor = (selected = '') => taskOptions(entity, tasks, selected)
  const milestone = group === 'projects' || entity.milestones?.length
    ? `<fieldset class="config-editor" data-config-editor="milestones">
        <legend>里程碑</legend>
        <p class="muted">每项描述可检查的阶段成果，需要时关联对应关卡。</p>
        <div data-config-list>${(entity.milestones ?? []).map(item => milestoneCard(item, optionsFor)).join('')}</div>
        <template data-config-task-options>${optionsFor()}</template>
        <div class="config-actions">
          ${button('add-milestone', '添加里程碑')}${button('sample-milestone', '插入示例里程碑')}${configHeader()}
        </div>
      </fieldset>`
    : ''
  if(group==='tasks')return milestone
  const used = new Set(entity.rubric?.map(item => item.id))
  const dimensions = Object.entries(rubricExamples).map(([id, dim]) => `<option value="${id}" ${used.has(id) ? 'disabled' : ''}>${dim.title}</option>`).join('')
  return milestone + `<fieldset class="config-editor" data-config-editor="rubric">
    <legend>评分标准</legend>
    <p class="muted">专项评级至少设置一个维度。评审按可观察表现给出建议，必达项未满足时该维度不能获级。</p>
    <div data-config-list>${(entity.rubric ?? []).map(item => rubricCard(item)).join('')}</div>
    <div class="config-actions config-rubric-actions">
      <label class="field"><span>选择评分维度</span><select data-config-dimension-picker aria-label="选择评分维度"><option value="">请选择维度</option>${dimensions}</select></label>
      ${button('add-rubric', '添加空白维度')}${button('sample-rubric', '插入示例维度')}${configHeader()}
    </div>
  </fieldset>`
}

function activeCards(section: HTMLElement) {
  return Array.from(section.querySelectorAll<HTMLDetailsElement>('[data-config-item]:not([hidden])'))
}

function setStatus(section: HTMLElement, message: string) {
  const status = section.querySelector<HTMLElement>('.config-status')
  if (status) status.textContent = message
}

function updateOptions(section: HTMLElement) {
  const undo = section.querySelector<HTMLButtonElement>('[data-config-action="undo"]')
  if (undo) undo.hidden = !removals.get(section)?.length
  const picker = section.querySelector<HTMLSelectElement>('[data-config-dimension-picker]')
  if (!picker) return
  const used = new Set(Array.from(section.querySelectorAll<HTMLElement>('[data-config-dimension]'), item => item.dataset.configDimension))
  for (const option of picker.options) option.disabled = used.has(option.value)
  if (used.has(picker.value)) picker.value = ''
}

function appendCard(section: HTMLElement, markup: string) {
  const list = section.querySelector<HTMLElement>('[data-config-list]')!
  list.insertAdjacentHTML('beforeend', markup)
  const card = list.lastElementChild as HTMLDetailsElement
  card.querySelector<HTMLInputElement>('input')?.focus()
  setStatus(section, '')
  updateOptions(section)
}

function undoRemoval(section: HTMLElement) {
  const card = removals.get(section)?.at(-1)
  if (!card) return
  removals.get(section)?.pop()
  card.hidden = false
  card.querySelector('summary')?.focus()
  setStatus(section, '已恢复，原有编辑内容仍在。')
  updateOptions(section)
}

export function handleConfigFormsAction(event: Event) {
  if (!(event.target instanceof Element)) return false
  const button = event.target.closest<HTMLButtonElement>('button[data-config-action]')
  const section = button?.closest<HTMLElement>('[data-config-editor]')
  if (!button || !section) return false
  const card = button.closest<HTMLDetailsElement>('[data-config-item]')
  const optionsFor = () => section.querySelector<HTMLTemplateElement>('[data-config-task-options]')?.innerHTML ?? ''
  switch (button.dataset.configAction) {
    case 'add-milestone':
      appendCard(section, milestoneCard({ title: '', description: '' }, optionsFor, true))
      break
    case 'sample-milestone':
      appendCard(section, milestoneCard(milestoneExample, optionsFor, true))
      break
    case 'add-rubric':
    case 'sample-rubric': {
      const picker = section.querySelector<HTMLSelectElement>('[data-config-dimension-picker]')!
      const id = picker.value
      if (!Object.hasOwn(rubricExamples, id) || activeCards(section).some(item => item.dataset.configDimension === id)) {
        setStatus(section, '请选择一个尚未添加的维度。')
        picker.focus()
        break
      }
      const sample = rubricExamples[id]
      const dimension = button.dataset.configAction === 'sample-rubric'
        ? { id, ...sample }
        : { id, title: sample.title, maxLevel: 3, criteria: [''], required: [''], levels: [] }
      appendCard(section, rubricCard(dimension, true))
      break
    }
    case 'link-task': {
      const list = card?.querySelector<HTMLElement>('[data-config-rows]')
      list?.insertAdjacentHTML('beforeend', taskChoice(optionsFor()))
      list?.lastElementChild?.querySelector('select')?.focus()
      break
    }
    case 'add-criterion': {
      const group = button.closest<HTMLElement>('[data-config-criteria]')
      const title = group?.dataset.configCriteria === 'required' ? '必达项' : '评审标准'
      const list = group?.querySelector<HTMLElement>('[data-config-rows]')
      list?.insertAdjacentHTML('beforeend', criterionRow(title))
      list?.lastElementChild?.querySelector('textarea')?.focus()
      break
    }
    case 'remove-row':
      button.closest('[data-config-row]')?.remove()
      break
    case 'remove-card':
      if (card) {
        const history = removals.get(section) ?? []
        history.push(card)
        removals.set(section, history)
        card.hidden = true
        setStatus(section, '待删除，保存草稿后生效。')
        updateOptions(section)
        section.querySelector<HTMLButtonElement>('[data-config-action="undo"]')?.focus()
      }
      break
    case 'undo':
      undoRemoval(section)
      break
  }
  return true
}

function readField(card: HTMLElement, name: string) {
  return card.querySelector<HTMLInputElement | HTMLTextAreaElement | HTMLSelectElement>(`[data-config-field="${name}"]`)?.value ?? ''
}

function inputError(control: HTMLElement | null, message: string): never {
  const card = control?.closest<HTMLDetailsElement>('details[data-config-item]')
  if (card) card.open = true
  control?.focus()
  throw new Error(message)
}

function readMilestone(card: HTMLDetailsElement, index: number): Milestone {
  const title = readField(card, 'title')
  const description = readField(card, 'description')
  const context = '第 ' + (index + 1) + ' 个里程碑'
  if (!title.trim()) inputError(card.querySelector('[data-config-field="title"]'), context + '需要名称。')
  if (!description.trim()) inputError(card.querySelector('[data-config-field="description"]'), context + '需要交付与验收说明。')
  const taskIds: string[] = []
  for (const select of card.querySelectorAll<HTMLSelectElement>('[data-config-task]')) {
    const id = select.value
    if (!id) inputError(select, context + '存在未选择的关联关卡，请选择或移除。')
    if (taskIds.includes(id)) inputError(select, context + '重复关联了同一关卡。')
    taskIds.push(id)
  }
  return taskIds.length ? { title, description, taskIds } : { title, description }
}

function readCriteria(card: HTMLDetailsElement, key: 'criteria' | 'required', title: string) {
  const group = card.querySelector<HTMLElement>(`[data-config-criteria="${key}"]`)
  const items = Array.from(group?.querySelectorAll<HTMLTextAreaElement>('[data-config-field="criterion"]') ?? [])
  const label = key === 'required' ? '必达项' : '评审标准'
  if (!items.length) inputError(group?.querySelector('[data-config-action="add-criterion"]') ?? null, title + '需要至少一项' + label + '。')
  for (const item of items) {
    if (!item.value.trim()) inputError(item, title + '的' + label + '不能为空。')
  }
  return items.map(item => item.value)
}

function readRubric(card: HTMLDetailsElement): Dimension {
  const id = card.dataset.configDimension ?? ''
  const title = readField(card, 'title')
  if (!title.trim()) inputError(card.querySelector('[data-config-field="title"]'), '请填写评分维度名称。')
  if (!/^[a-z][a-z0-9_-]{0,95}$/.test(id)) inputError(card.querySelector('summary'), '评分维度标识无效。')
  const maxLevel = Number(readField(card, 'maxLevel'))
  if (!Number.isInteger(maxLevel) || maxLevel < 1 || maxLevel > 5) {
    inputError(card.querySelector('[data-config-field="maxLevel"]'), title + '的最高等级须在 1 至 5 级之间。')
  }
  const criteria = readCriteria(card, 'criteria', title)
  const required = readCriteria(card, 'required', title)
  const descriptors = Array.from(card.querySelectorAll<HTMLTextAreaElement>('[data-config-field="level"]'))
  const empty = descriptors.findIndex(control => !control.value.trim())
  if (empty !== -1) inputError(descriptors[empty], title + '需要填写 ' + (empty + 1) + ' 级可观察表现。')
  const levels = descriptors.map(control => control.value)
  return { id, title, maxLevel, levels, criteria, required }
}

export function readConfigForms(form: HTMLFormElement): ConfigFields {
  const values: ConfigFields = {}
  const milestone = form.querySelector<HTMLElement>('[data-config-editor="milestones"]')
  const rubric = form.querySelector<HTMLElement>('[data-config-editor="rubric"]')
  if (milestone) values.milestones = activeCards(milestone).map(readMilestone)
  if (rubric && !rubric.hidden) {
    values.rubric = activeCards(rubric).map(readRubric)
    if (!values.rubric.length && new FormData(form).get('evaluation') === 'rating') {
      inputError(rubric.querySelector('[data-config-dimension-picker]'), '专项评级至少需要一个评分维度。')
    }
    if (new Set(values.rubric.map(item => item.id)).size !== values.rubric.length) {
      inputError(rubric.querySelector('[data-config-dimension-picker]'), '评分维度不能重复。')
    }
  }
  return values
}
