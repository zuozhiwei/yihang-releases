import type { Entity, RecordGroup } from './api'

const presets = {
  file: {
    label: '文件与目录',
    guide: 'path 填作品文件夹里的相对路径。普通文件用 kind: "file"，文件夹用 "directory"。检查压缩包请切换到“ZIP 压缩与解压”示例。nonEmpty 检查非空，firstLine 精确核对 UTF-8 首行，contains 查原文，match 用 Go 正则。html 可选 doctype、charset、title、heading、paragraph、list、httpsLink、stylesheet。',
    environment: '输入类型选文件与目录，到客户端选择仓库里的 examples/acceptance/files/pass 目录试跑。',
    cases: [
      { caseId: 'note', type: 'file', path: 'notes/readme.txt', firstLine: '我的学习笔记' },
      { caseId: 'profile', type: 'file', path: 'index.html', html: ['heading', 'paragraph', 'list', 'httpsLink'] },
    ],
  },
  zip: {
    label: 'ZIP 压缩与解压',
    guide: 'type 填 file，kind 填 zip。path 填 ZIP 文件的相对路径，entry 只填压缩包第一层唯一的文件名，restored 填解压后的文件夹路径。压缩包放在这个文件夹外。text 填一行非空文字，按 UTF-8 编码最多 4096 字节。另可设置 timeoutMs。不能混用 firstLine、contains 等普通文件字段。',
    environment: '输入类型选“文件与目录”。验收时选同时放着 workshop.zip 和 restored 文件夹的作品目录。ZIP 最大 1 MiB，支持 Store 和 Deflate，解压后合计不超过 64 KiB。restored 里只放 exercise.txt，文件内容必须与包内文件逐字节相同。比对 text 时允许开头有 UTF-8 BOM，末尾有一次 LF 或 CRLF 换行。',
    cases: [{
      caseId: 'archive', type: 'file', kind: 'zip', path: 'workshop.zip',
      entry: 'exercise.txt', restored: 'restored', text: '归档练习',
    }],
  },
  layout: {
    label:'响应式卡片与键盘焦点',
    guide:'responsiveCards 的 selector 指向至少含两个子元素的列表。检查真实布局、可视区域和 Tab 焦点。页面请保留一个能聚焦的链接。',
    environment:'输入选文件与目录。用 examples/acceptance/layout/pass 和 fail 两个目录对照试跑。需要含网页验收组件的客户端。',
    cases:[{caseId:'styles',type:'file',path:'index.html',html:['stylesheet']},{caseId:'responsive-layout',type:'browser',timeoutMs:30000,steps:[{action:'goto',path:'/'},{action:'responsiveCards',selector:'.cards'}]}],
  },
  java: {
    label:'Java 费用计算器',
    guide:'固定用例的 caseId 必须为 java-cost。用 JDK 21 在临时目录编译 Main.java，再测试正常输入、边界值和错误输入。不接受命令、脚本地址或自定义参数。',
    environment:'输入选文件与目录。选 examples/acceptance/replay/java-cost 试跑。需要 JDK 21。服务器在隔离环境中独立编译。',
    cases:[{caseId:'source',type:'file',path:'Main.java',nonEmpty:true},{caseId:'java-cost',type:'java',timeoutMs:30000}],
  },
  nginx: {
    label:'Nginx 静态站点与代理',
    guide:'nginxHome 对比 dist/index.html 和站点资源。nginxProxy 检查 /api/health 和 X-Allstack-Upstream 响应头。复验时隔离环境会提供测试后端，确认代理转发。',
    environment:'输入选接口检查。本地启动站点，提交配置监听 8080，上游为 127.0.0.1:8091。',
    cases:[{caseId:'site-home',type:'http',kind:'nginxHome',method:'GET',path:'/',statusCode:200},{caseId:'proxied-health',type:'http',kind:'nginxProxy',method:'GET',path:'/api/health',statusCode:200,assert:[{path:'status',equals:'ok'}]}],
  },
  linux: {
    label:'Linux 练习机记录',
    guide:'linuxReport 检查脚本生成的版本、权限、日志和服务启停记录。无法独立证明练习机现场情况，请保留人工复核。',
    environment:'输入选文件与目录，选择人工评审。学习器提供只读 Python 3 检查脚本。',
    cases:[{caseId:'linux-observations',type:'file',kind:'linuxReport',path:'linux-check.json'},{caseId:'instructions',type:'file',path:'deployment.md',nonEmpty:true}],
  },
  loans: {
    label:'图书借阅联调记录',
    guide:'loanReport 核对借阅编号、库存、权限和重启结果。老师再复核实际演示和代码。脚本只用于学生本机练习服务。',
    environment:'输入选文件与目录，选择人工评审。学习器提供 Node.js 脚本，需要两个虚构读者账号。',
    cases:[{caseId:'loan-observations',type:'file',kind:'loanReport',path:'loan-check.json'},{caseId:'instructions',type:'file',path:'README.md',nonEmpty:true}],
  },
  browser: {
    label: '网页交互',
    guide: 'goto、url 使用 path。click、clickStay、wait、visible 使用 selector。fill、select、text、exactText 使用 selector 和 value。clickStay 检查点击时没有跳转。text 匹配子串，exactText 比对完整可见文字。liveRegion 检查结果区的读屏提示语义。submitProbe 用随机姓名按回车提交，value 填结果前缀。',
    environment: '输入类型选网页交互，到客户端选择 examples/acceptance/browser/pass/index.html。fail 目录可验证失败提示。',
    cases: [{
      caseId: 'form-feedback', type: 'browser',
      steps: [
        { action: 'goto', path: '/' },
        { action: 'liveRegion', selector: '#output' },
        { action: 'clickStay', selector: 'button' },
        { action: 'exactText', selector: '#output', value: '请输入姓名' },
        { action: 'fill', selector: '#name', value: '小林' },
        { action: 'clickStay', selector: 'button' },
        { action: 'exactText', selector: '#output', value: '报名成功：小林' },
        { action: 'submitProbe', selector: '#name', resultSelector:'#output',value:'报名成功：' },
      ],
    }],
  },
  search: {
    label: '网页与接口联调',
    guide: 'clickGet 等待用户点击产生的同源 GET，核对 HTTP 200 和 JSON。loadingSelector 与 loadingText 可一起使用。clickProbe 将上次同一响应中的指定文字临时替换为随机值并核对页面。click503 模拟一次接口故障。',
    environment: '输入类型选网页交互。启动查询页及同源 API，用页面网址验收。将示例中的路径、选择器、响应字段和预期文字换成课程约定值。',
    cases: [{
      caseId: 'search', type: 'browser', timeoutMs: 30000,
      steps: [
        { action: 'goto', path: '/' },
        { action: 'fill', selector: '#query', value: '数据库' },
        { action: 'clickGet', selector: '#search', path: '/api/books?keyword=数据库',
          loadingSelector: '#results', loadingText: '加载中', assert: [{ path: 'items.0.title', equals: '数据库入门' }] },
        { action: 'exactText', selector: '#results', value: '数据库入门' },
        { action: 'clickProbe', selector: '#search', path: '/api/books?keyword=数据库', field: 'items.0.title', resultSelector: '#results' },
        { action: 'click503', selector: '#search', path: '/api/books?keyword=数据库' },
        { action: 'exactText', selector: '#results', value: '查询失败' },
      ],
    }],
  },
  http: {
    label: 'HTTP 接口',
    guide: 'path 以 / 开头。method 默认 GET，statusCode 默认 200。headers 和 query 用对象填写。assert 每项用 equals 检查字段值，或用 count 检查数组长度。',
    environment: '输入类型选 HTTP 接口。启动本仓库的开发 API，在客户端输入 http://127.0.0.1:8080 即可试跑。',
    cases: [{
      caseId: 'health-check', type: 'http', method: 'GET', path: '/healthz', statusCode: 200,
      assert: [{ path: 'status', equals: 'ok' }],
    }],
  },
  sqlite: {
    label: 'SQLite',
    guide: 'type 写 database，driver 写 sqlite。query 只允许一条只读 SELECT。结果是行对象数组，0.ready 表示第一行的 ready 字段。',
    environment: '输入类型选数据库，练习库选 SQLite。到客户端选择一个已创建的 SQLite 文件，无需预建表。',
    cases: [{
      caseId: 'sqlite-ready', type: 'database', driver: 'sqlite', query: 'SELECT 1 AS ready',
      assert: [{ count: 1 }, { path: '0.ready', equals: 1 }],
    }],
  },
  mysql: {
    label: 'MySQL',
    guide: 'type 写 database，driver 写 mysql。query 只允许一条只读 SELECT。学生在桌面端连接本机已有的 MySQL 练习库。不要在规则、教程或仓库中写入账号密码。',
    environment: '输入类型选数据库，练习库选 MySQL。建议学生使用本机只读账号，不向公网开放数据库端口。连接信息仅本次自测使用，不保存、不上传。',
    cases: [{
      caseId: 'mysql-ready', type: 'database', driver: 'mysql', query: 'SELECT 1 AS ready',
      assert: [{ count: 1 }, { path: '0.ready', equals: 1 }],
    }],
  },
  manual: {
    label: '纯人工',
    guide: '纯人工任务可以用空 cases。请在完成方式选择人工评审，并在任务要求和验收标准中写明交付物、验收步骤和通过条件。',
    environment: '',
    cases: [],
  },
}

type PresetKey = keyof typeof presets
type JSONObject = Record<string, unknown>
type RuleSet = { cases: unknown[] }
type Validation = { value: RuleSet | undefined; error?: never } | { error: string; value?: never }

const caseTypes = {
  file: ['path', 'kind', 'extension', 'contains', 'match', 'nonEmpty', 'firstLine', 'html'],
  java: [],
  http: ['kind','path', 'method', 'headers', 'query', 'body', 'statusCode', 'assert', 'capture', 'cleanup', 'allowRemote'],
  database: ['driver', 'query', 'assert'],
  browser: ['steps', 'allowRemote'],
}
type CaseType = keyof typeof caseTypes
const zipFields = ['path', 'kind', 'entry', 'restored', 'text']

const browserActions = {
  responsiveCards:['selector'], liveRegion:['selector'],submitProbe:['selector','resultSelector','value'],
  goto: ['path'], click: ['selector'], fill: ['selector', 'value'], select: ['selector', 'value'],
  wait: ['selector'], visible: ['selector'], text: ['selector', 'value'], url: ['path', 'value'],
  clickStay: ['selector'], exactText: ['selector', 'value'],
  clickGet: ['selector', 'path', 'loadingSelector', 'loadingText', 'assert'],
  clickProbe: ['selector', 'path', 'field', 'resultSelector'], click503: ['selector', 'path'],
}

const isObject = (value: unknown): value is JSONObject => Boolean(value) && typeof value === 'object' && !Array.isArray(value)
const isInteger = (value: unknown, min: number, max: number) =>
  typeof value === 'number' && Number.isInteger(value) && value >= min && value <= max
const unknownKey = (value: JSONObject, allowed: readonly string[]) => Object.keys(value).find(key => !allowed.includes(key))
const nonString = (value: JSONObject, keys: string[]) => keys.find(key => key in value && typeof value[key] !== 'string')

function assertShape(value: unknown): string {
  if (!Array.isArray(value)) return 'assert 要写成数组。'
  for (const [index, item] of value.entries()) {
    const location = 'assert[' + index + ']'
    if (!isObject(item)) return location + ' 要写成对象。'
    const extra = unknownKey(item, ['path', 'equals', 'count'])
    if (extra !== undefined) return location + ' 不支持字段「' + extra + '」。'
    if (nonString(item, ['path'])) return location + '.path 要写成字符串。'
    const byCount = Object.hasOwn(item, 'count')
    if (byCount === Object.hasOwn(item, 'equals')) return location + ' 要在 equals 和 count 中选择一个。'
    if (byCount && !isInteger(item.count, 0, Number.MAX_SAFE_INTEGER)) return location + '.count 要写成非负整数。'
  }
  return ''
}

function projectPath(path: unknown): path is string {
  return typeof path === 'string' && !/[\\:\0]/.test(path) && path.split('/').every(part => part && part !== '.' && part !== '..')
}

// Match the server's zipcheck.validPath, including the full restored/entry path.
function submittedPath(path: string): boolean {
  const parts = path.split('/')
  return !/\p{Cc}/u.test(path) && new TextEncoder().encode(path).length <= 1024 && parts.length <= 32 &&
    parts.every(part => /\P{White_Space}/u.test(part) && !['.git', 'node_modules', '.idea', '.vscode', '__pycache__'].includes(part))
}

function zipShape(value: JSONObject): string {
  const { path, entry, restored, text } = value
  if (!projectPath(path) || !path.toLowerCase().endsWith('.zip')) {
    return 'path 要填作品文件夹内 ZIP 文件的相对路径，例如 workshop.zip。'
  }
  if (!submittedPath(path)) return 'path 不能含空白路径段、控制字符或忽略的文件夹。最多 1024 字节、32 层。'
  if (!projectPath(entry) || entry.includes('/') || !submittedPath(entry)) {
    return 'entry 只填压缩包第一层的文件名，例如 exercise.txt。不能含路径、冒号或控制字符。'
  }
  if (['.DS_Store', 'Thumbs.db', 'desktop.ini', '__MACOSX'].includes(entry)) return 'entry 不能使用系统或保留文件名。'
  if (!projectPath(restored)) return 'restored 要填解压后文件夹的相对路径，例如 restored。'
  if (!submittedPath(restored + '/' + entry)) {
    return 'restored/entry 不能含空白路径段、控制字符或忽略的文件夹。最多 1024 字节、32 层。'
  }
  if (path === restored || path.startsWith(restored + '/') || restored.startsWith(path + '/')) {
    return 'restored 和 path 不能相同或互相包含。请把 ZIP 文件放在解压文件夹外面。'
  }
  if (typeof text !== 'string' || !/\P{White_Space}/u.test(text) || /[\r\n]/.test(text)) return 'text 要填一行非空文字，不要加换行符。'
  if (new TextEncoder().encode(text).length > 4096) return 'text 按 UTF-8 编码不能超过 4096 字节。'
  return ''
}

function fileShape(value: JSONObject): string {
  if (value.kind === 'zip') return zipShape(value)
  if (!projectPath(value.path)) {
    return 'path 要填写项目内的相对路径，例如 notes/readme.txt。'
  }
  if ('kind' in value && !['', 'file', 'directory', 'linuxReport', 'loanReport'].includes(value.kind as string)) return 'kind 可填写 file、directory、zip、linuxReport 或 loanReport。'
  if ('nonEmpty' in value && typeof value.nonEmpty !== 'boolean') return 'nonEmpty 要填写 true 或 false。'
  if ('firstLine' in value && (typeof value.firstLine !== 'string' || !value.firstLine || /[\r\n]/.test(value.firstLine))) {
    return 'firstLine 要填写一行非空文字。'
  }
  const html = ['doctype', 'charset', 'title', 'heading', 'paragraph', 'list', 'httpsLink', 'stylesheet']
  if ('html' in value && (!Array.isArray(value.html) || !value.html.length || value.html.some(key => !html.includes(key)))) {
    return 'html 请填写非空数组，可选 ' + html.join('、') + '。'
  }
  if (value.kind === 'directory' && ['contains','match','firstLine','html'].some(key => key in value)) {
    return '目录不能检查文件内容。'
  }
  const invalid = nonString(value, ['extension', 'contains', 'match'])
  return invalid ? invalid + ' 要写成字符串。' : ''
}

function httpShape(value: JSONObject): string {
  if ('kind' in value) {
    if(value.kind!=='nginxHome'&&value.kind!=='nginxProxy')return 'HTTP 的 kind 仅支持 nginxHome 或 nginxProxy。'
    if(value.path!==(value.kind==='nginxHome'?'/':'/api/health') || value.method!=='GET'||value.statusCode!==200)return 'Nginx 检查需用 GET 和 200，首页填 /，代理填 /api/health。'
  }
  const path = value.path
  if (typeof path !== 'string' || !/^\/(?!\/)/.test(path) || /[\\?#]/.test(path)) {
    return 'path 要以单个 / 开头。查询参数请填写在 query。'
  }
  try {
    if (decodeURIComponent(path).split('/').some(part => part === '.' || part === '..')) return 'path 不能包含点目录。'
  } catch {
    return 'path 含无效的 URL 编码。'
  }
  const method = typeof value.method === 'string' ? value.method.toUpperCase() : value.method
  if (method !== undefined && !['', 'GET', 'HEAD', 'POST', 'PUT', 'PATCH', 'DELETE'].includes(method as string)) {
    return 'method 可填写 GET、HEAD、POST、PUT、PATCH 或 DELETE。'
  }
  if ('statusCode' in value && value.statusCode !== 0 && !isInteger(value.statusCode, 100, 599)) return 'statusCode 要写成 HTTP 状态码整数。'
  if ('query' in value && (!isObject(value.query) || Object.values(value.query).some(item => !['string', 'number', 'boolean'].includes(typeof item)))) {
    return 'query 要写成对象，参数值可以是字符串、数字或布尔值。'
  }
  for (const key of ['headers', 'capture'] as const) {
    if (key in value && (!isObject(value[key]) || Object.values(value[key]).some(item => typeof item !== 'string'))) {
      return key + ' 要写成对象，每个值都要是字符串。'
    }
  }
  if (isObject(value.capture) && Object.keys(value.capture).some(key => key === 'runId' || !/^[a-z][a-z0-9_]*$/i.test(key))) {
    return 'capture 的变量名要以英文字母开头，不能使用保留名 runId。'
  }
  if ('cleanup' in value && typeof value.cleanup !== 'boolean') return 'cleanup 要填写 true 或 false。'
  if (value.cleanup && (method !== 'DELETE' || !/\$\{[a-z][a-z0-9_]*\}/i.test(path))) {
    return 'cleanup 为 true 时必须用 DELETE，并在 path 中引用本次创建资源的变量。'
  }
  return 'assert' in value ? assertShape(value.assert) : ''
}

function databaseShape(value: JSONObject): string {
  if ('driver' in value && !['', 'sqlite', 'mysql'].includes(value.driver as string)) return 'driver 可填写 sqlite 或 mysql。'
  const query = typeof value.query === 'string' ? value.query.trim().replace(/;$/, '').trim() : ''
  if (query.length > 4096 || !/^select\s/i.test(query) || /[;#]|\/\*|--|\b(INTO|LOAD_EXTENSION|LOAD_FILE|SLEEP|BENCHMARK|GET_LOCK|RELEASE_LOCK)\b/i.test(query)) {
    return 'query 要填写一条只读 SELECT，且不能包含注释。'
  }
  return 'assert' in value ? assertShape(value.assert) : ''
}

function browserShape(value: JSONObject): string {
  if (!Array.isArray(value.steps) || !value.steps.length || value.steps.length > 40) return 'steps 要包含 1 至 40 个网页步骤。'
  let lastRequest = ''
  for (const [index, step] of value.steps.entries()) {
    const location = 'steps[' + index + ']'
    if (!isObject(step)) return location + ' 要写成对象。'
    if (typeof step.action !== 'string' || !Object.hasOwn(browserActions, step.action)) return location + '.action 不是支持的网页操作。'
    const allowed = browserActions[step.action as keyof typeof browserActions]
    const extra = unknownKey(step, ['action', ...allowed])
    if (extra !== undefined) return location + ' 不支持字段「' + extra + '」。'
    const invalid = nonString(step, allowed.filter(key => key !== 'assert'))
    if (invalid) return location + '.' + invalid + ' 要写成字符串。'
    for (const key of ['selector','resultSelector','loadingSelector']) {
      if (!allowed.includes(key) || (key === 'loadingSelector' && !(key in step))) continue
      const selector = step[key]
      if (typeof selector !== 'string' || !selector.trim() || selector.length > 512 || /(?:^|>>)\s*(xpath|react|vue)=/i.test(selector)) {
        return location + '.' + key + ' 要填写可用的元素选择器。'
      }
    }
    if (['text','exactText','submitProbe'].includes(step.action) && (typeof step.value !== 'string' || !step.value.trim())) return location + '.value 要填写预期文字。'
    if (['clickGet', 'clickProbe', 'click503'].includes(step.action)) {
      if (typeof step.path !== 'string' || !/^\/(?!\/)/.test(step.path) || /[\\#]/.test(step.path)) return location + '.path 要填写同源请求路径，如 /api/books?keyword=数据库。'
      if (step.action === 'clickGet') {
        if (('loadingSelector' in step) !== ('loadingText' in step) || step.loadingText === '') return location + ' 需同时填写 loadingSelector 和 loadingText。'
        const issue = assertShape(step.assert)
        if (issue) return location + ' ' + issue
        if (!(step.assert as unknown[]).length) return location + '.assert 至少需要一条响应断言。'
        lastRequest = step.path
      } else if (step.action === 'clickProbe') {
        if (lastRequest !== step.path) return location + ' 需要先使用相同路径的 clickGet。'
        if (typeof step.field !== 'string' || !step.field.trim() || step.field === '$') return location + '.field 请指定要替换的字符串字段。'
      }
    }
  }
  return ''
}

const validators = { java:(item:JSONObject)=>item.caseId==='java-cost'?'':'Java 用例编号必须是 java-cost。', file: fileShape, http: httpShape, database: databaseShape, browser: browserShape }

export function validateRule(source: string, evaluation: string): Validation {
  const required = evaluation === 'local' || evaluation === 'auto'
  const empty = evaluation === 'local' ? '本地实操至少需要一条用例。' : '自动验收至少需要一条用例。'
  if (!source.trim()) return required ? { error: empty } : { value: undefined }
  if (new TextEncoder().encode(source).length > 64 * 1024) return { error: '验收规则超过 64 KiB，请拆分。' }
  let root: unknown
  try {
    root = JSON.parse(source)
  } catch (error) {
    const offset = error instanceof Error ? /position (\d+)/.exec(error.message)?.[1] : undefined
    const line = offset === undefined ? '' : '第 ' + source.slice(0, Number(offset)).split('\n').length + ' 行附近的'
    return { error: line + 'JSON 格式无效。请检查双引号、逗号及括号。' }
  }
  if (!isObject(root) || !Array.isArray(root.cases)) return { error: '最外层要写成对象，并提供 cases 数组。' }
  const extra = unknownKey(root, ['cases'])
  if (extra !== undefined) return { error: '最外层不支持字段「' + extra + '」。' }
  if (required && !root.cases.length) return { error: empty }
  if (root.cases.length > 40) return { error: 'cases 最多可以填写 40 条用例。' }

  const ids = new Set<string>()
  let runtime = ''
  for (const [index, item] of root.cases.entries()) {
    const location = 'cases[' + index + ']'
    if (!isObject(item)) return { error: location + ' 要写成对象。' }
    if (typeof item.caseId !== 'string' || !/^[a-z][a-z0-9_-]{0,95}$/.test(item.caseId)) {
      return { error: location + '.caseId 要以小写英文字母开头，可用 1 至 96 个小写字母、数字、下划线或连字符。' }
    }
    if (ids.has(item.caseId)) return { error: location + ' 的 caseId 与前面的用例重复。' }
    ids.add(item.caseId)
    if (typeof item.type !== 'string' || !Object.hasOwn(caseTypes, item.type)) {
      return { error: location + '.type 可填写 file、browser、java、http 或 database。' }
    }
    const kind = item.type as CaseType
    const zip = kind === 'file' && item.kind === 'zip'
    const extraKey = unknownKey(item, ['caseId', 'type', 'timeoutMs', ...(zip ? zipFields : caseTypes[kind])])
    if (extraKey !== undefined) {
      if (['entry', 'restored', 'text'].includes(extraKey)) return { error: location + ' 的「' + extraKey + '」仅在 type 为 file、kind 为 zip 时使用。' }
      return { error: location + ' 的 ' + (zip ? 'ZIP' : kind) + ' 用例不支持字段「' + extraKey + '」。' }
    }
    if ('timeoutMs' in item && !isInteger(item.timeoutMs, 0, 60_000)) return { error: location + '.timeoutMs 要写成 0 至 60000 的整数。' }
    if ('allowRemote' in item && typeof item.allowRemote !== 'boolean') return { error: location + '.allowRemote 要填写 true 或 false。' }
    const error = validators[kind](item)
    if (error) return { error: location + ' ' + error }
    if (kind !== 'file') {
      const environment = kind === 'database' ? String(item.driver || 'sqlite') : kind
      if (runtime && runtime !== environment) {
        return { error: location + ' 使用了另一种验收环境。网页、接口、Java、SQLite 和 MySQL 请分开设关，文件检查可搭配其中一种。' }
      }
      runtime = environment
    }
  }
  return { value: { cases: root.cases } }
}

function presetFor(entity: Entity, group: RecordGroup): PresetKey {
  const type = group === 'projects' ? entity.inputType : entity.kind
  const cases=entity.rule?.cases??[]
  if(cases.some(c=>isObject(c)&&c.type==='java'))return 'java'
  if(cases.some(c=>isObject(c)&&c.kind==='linuxReport'))return 'linux'
  if(cases.some(c=>isObject(c)&&c.kind==='loanReport'))return 'loans'
  if(cases.some(c=>isObject(c)&&c.kind==='nginxHome'))return 'nginx'
  if(cases.some(c=>isObject(c)&&Array.isArray(c.steps)&&c.steps.some(step=>isObject(step)&&step.action==='responsiveCards')))return 'layout'
  if (type === 'file' && entity.rule?.cases.some(c => isObject(c) && c.type === 'file' && c.kind === 'zip')) return 'zip'
  if (type === 'web') return 'browser'
  if (type === 'database') return entity.databaseDriver === 'mysql' ? 'mysql' : 'sqlite'
  if (type === 'http' || type === 'manual') return type
  return 'file'
}

const jsonOf = (preset: PresetKey) => JSON.stringify({ cases: presets[preset].cases }, null, 2)
const escape = (value: string) => value.replaceAll('&', '&amp;').replaceAll('<', '&lt;').replaceAll('>', '&gt;')

export function ruleField(entity: Entity, group: RecordGroup) {
  const preset = presetFor(entity, group)
  const source = JSON.stringify(entity.rule ?? { cases: [] }, null, 2)
  return `<label class="field">
    <span>验收规则（JSON）</span>
    <textarea name="rule" rows="8" spellcheck="false" class="code" aria-describedby="rule-shape rule-feedback">${escape(source)}</textarea>
  </label>
  <p class="rule-shape" id="rule-shape">用 <code>cases</code> 数组列出用例，每条必填唯一的 <code>caseId</code> 和 <code>type</code>。JSON 字段名使用双引号，末项后不加逗号。可用 <code>timeoutMs</code> 设置单条用例的毫秒超时。</p>
  <p class="rule-feedback" id="rule-feedback" role="status"></p>
  <details class="rule-examples" data-submission-guide${entity.evaluation === 'local' ? ' hidden' : ''}>
    <summary>核验 GitHub 作业时要学生提交哪些文件？</summary>
    <div class="rule-example-body">
      <p>网页、接口、Java 和 SQLite 用例会在断网环境重新运行。请在交付清单写明入口文件和端口，学生只需提交包含源码的 GitHub 固定版本。</p>
      <ul>
        <li>ZIP 练习同时提交压缩包和解压后的文件。示例中两条路径是 <code>workshop.zip</code> 和 <code>restored/exercise.txt</code>。学生本地选择的作品文件夹要与 GitHub 上提交的作品目录一致。</li>
        <li>网页需提供 <code>index.html</code> 及本地资源。内置 Vue 图书关另需 <code>package.json</code> 和入口引用的 <code>.vue</code> 组件，使用预装 Vue 3、Vite 和同源图书接口。</li>
        <li>接口需从作品目录或 <code>backend/</code> 启动，监听 8080。支持 <code>server.mjs</code>、<code>server.js</code>、<code>Main.java</code> 或 <code>src/main/java/</code>。内置代理关还需 <code>nginx.conf</code>，测试后端由平台在 8091 端口提供。</li>
        <li>SQLite 通过 <code>schema.sql</code> 和可选的 <code>seed.sql</code> 建库。内置图书查询还需 <code>queries.sql</code>。如提交 <code>books.db</code>，会同时核对练习库。</li>
        <li>MySQL 由学生在桌面端只读验收已有的本机练习库。平台只比对 GitHub 固定版本摘要，不启动或连接 MySQL。内置借阅关还需提交 <code>schema.sql</code>、<code>queries.sql</code>，可附 <code>seed.sql</code>。学生本机检查真实外键、借阅汇总和查询结果，平台对提交的 SQL 做静态检查。</li>
      </ul>
    </div>
  </details>
  <details class="rule-examples">
    <summary>语法说明和可运行示例</summary>
    <div class="rule-example-body">
      <label class="field">示例类型
        <select name="rule-example">${(Object.keys(presets) as PresetKey[]).map(key =>
          `<option value="${key}"${key === preset ? ' selected' : ''}>${presets[key].label}</option>`).join('')}</select>
      </label>
      <p data-rule-guide>${presets[preset].guide}</p>
      <p class="rule-environment" data-rule-environment${presets[preset].environment ? '' : ' hidden'}>${presets[preset].environment}</p>
      <pre class="rule-code" data-rule-code tabindex="0"><code>${escape(jsonOf(preset))}</code></pre>
      <div class="form-actions">
        <button class="button small" type="button" data-action="copy-rule-example">复制示例</button>
        <button class="button small" type="button" data-action="insert-rule-example" aria-describedby="rule-insert-note"${canInsert(source) ? '' : ' disabled'}>插入到空规则</button>
      </div>
      <p class="rule-environment" id="rule-insert-note">已有用例时可复制示例，再按需合并。</p>
      <p class="rule-feedback" data-rule-action-status role="status"></p>
    </div>
  </details>`
}

function controls(form: HTMLFormElement) {
  return {
    text: form.querySelector<HTMLTextAreaElement>('textarea[name=rule]'),
    selection: form.querySelector<HTMLSelectElement>('select[name=rule-example]')!,
    feedback: form.querySelector<HTMLElement>('#rule-feedback')!,
    guide: form.querySelector<HTMLElement>('[data-rule-guide]')!,
    environment: form.querySelector<HTMLElement>('[data-rule-environment]')!,
    code: form.querySelector<HTMLElement>('[data-rule-code] code')!,
    insert: form.querySelector<HTMLButtonElement>('button[data-action=insert-rule-example]')!,
    actionStatus: form.querySelector<HTMLElement>('[data-rule-action-status]')!,
  }
}

function canInsert(source: string): boolean {
  const rule = validateRule(source, 'manual')
  return !rule.error && !rule.value?.cases.length
}

export function showRuleValidation(form: HTMLFormElement, focus = false): boolean {
  const { text, feedback, insert } = controls(form)
  if (!text || text.matches(':disabled')) return true
  const evaluation = form.querySelector<HTMLSelectElement>('select[name=evaluation]')?.value ?? ''
  const result = validateRule(text.value, evaluation)
  const issue = result.error ?? ''
  const guide = form.querySelector<HTMLElement>('#grading-guide')
  if (guide) {
    const dynamic = result.value?.cases.some(c => isObject(c) && c.type !== 'file')
    const mysql = result.value?.cases.find(c => isObject(c) && c.type === 'database' && c.driver === 'mysql')
    const scripts = result.value?.cases.some(c => isObject(c) && c.type === 'database' && c.driver === 'mysql' && c.caseId === 'loan-summary')
    const checks = mysql ? '学生本机 MySQL 只读验收和 GitHub 固定版本核验都通过' + (scripts ? '（含 SQL 静态检查）' : '')
      : dynamic ? '本地验收和 GitHub 固定版本的隔离复验都通过' : '本地检查全部通过并核验提交版本'
    if (issue) guide.textContent = '请先修正下方的验收规则，再确认评分方式。'
    else if (evaluation === 'rating') guide.textContent = dynamic
      ? checks + '后才可申请专项评级，最终等级由评审人决定。'
      : '学生提交作品后可申请专项评级，最终等级由评审人决定。'
    else if (evaluation === 'local') guide.textContent = '本地实操 · 桌面学习器检查全部通过并同步后，记录通关和首次奖励。学生无需上传文件，老师可查看进度。'
    else if (evaluation === 'auto') guide.textContent = '自动评分 · ' + checks + '后记 100 分。'
    else if (evaluation === 'manual') guide.textContent = result.value?.cases.length
      ? '混合评分 · ' + checks + '后得 60 分。评审人另评代码质量 20 分、规范与可维护性 10 分、独立完成与理解 10 分，并决定是否通过。'
      : '人工评分 · 未配置自动用例。评审人打分并决定是否通过，功能正确性占 60 分、代码质量 20 分、规范与可维护性 10 分、独立完成与理解 10 分。'
    else guide.textContent = ''
  }
  feedback.textContent = issue
  feedback.classList.toggle('failure', Boolean(issue))
  text.setAttribute('aria-invalid', String(Boolean(issue)))
  insert.disabled = !canInsert(text.value)
  if (issue && focus) {
    text.closest('details')?.setAttribute('open','')
    text.focus()
  }
  return !issue
}

export function changeRuleExample(form: HTMLFormElement) {
  const { selection, guide, environment, code, actionStatus } = controls(form)
  const key = selection.value as PresetKey
  const preset = presets[key]
  guide.textContent = preset.guide
  environment.textContent = preset.environment
  environment.hidden = !preset.environment
  code.textContent = jsonOf(key)
  actionStatus.textContent = ''
}

export async function ruleExampleAction(form: HTMLFormElement, action: string) {
  const { text, selection, code, actionStatus } = controls(form)
  if (!text) return
  const example = jsonOf(selection.value as PresetKey)
  if (action === 'insert-rule-example') {
    if (!canInsert(text.value)) return
    text.value = example
    actionStatus.textContent = '示例已填入，可修改后再保存草稿。'
    showRuleValidation(form)
    text.focus()
    return
  }
  try {
    await navigator.clipboard.writeText(example)
    actionStatus.textContent = '已复制示例。'
  } catch {
    const range = document.createRange()
    range.selectNodeContents(code)
    window.getSelection()?.removeAllRanges()
    window.getSelection()?.addRange(range)
    actionStatus.textContent = '已选中示例，请用系统复制快捷键。'
  }
}
