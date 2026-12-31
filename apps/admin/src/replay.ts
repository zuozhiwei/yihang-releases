import { escape as esc } from './editor'

export type Replay = {
  mode?: string
  state: 'queued' | 'running' | 'passed' | 'failed' | 'unavailable'
  message: string
  cases?: { caseId: string; status: string }[]
}

export type ReplaySubmission = {
  id: string
  userId: string
  taskId: string
  taskTitle?: string
  taskVersion: number
  ruleVersion: number
  createdAt: string
  repository: string
  commitSha: string
  directory: string
  replay: Replay
}

const states = {
  queued: '排队中', running: '复验中', passed: '复验通过', failed: '需修改', unavailable: '暂不可用',
}
const sqlStates = {
  queued: 'SQL 核验排队中', running: 'SQL 核验中', passed: 'SQL 作业核验通过', failed: 'SQL 核验需修改', unavailable: 'SQL 核验暂不可用',
}
const checks: Record<string, string> = {
  passed: '通过', assertion_failed: '需修改', environment_not_ready: '环境未就绪',
  timeout: '超时', runner_error: '执行失败', cancelled: '已取消',
}

export function replayReport(result: Replay, taskId: string) {
  const sql = result.mode === 'student_mysql' || taskId === 'mysql-borrows'
  const labels = sql ? sqlStates : states
  const cases = sql ? [] : result.cases ?? []
  const message = sql && /docker|隔离|重建数据库/i.test(result.message)
    ? '请按当前课程要求核对学生的本机自测和 GitHub 版本。' : result.message
  const style = result.state === 'passed' ? 'success' : result.state === 'failed' ? 'returned' : 'pending'
  return `<div class="replay-report">
    <span class="badge ${style}">${esc(labels[result.state] ?? result.state)}</span>
    ${esc(message)}
    ${cases.length ? `<details ${result.state === 'passed' ? '' : 'open'}>
      <summary>复验用例 · ${cases.filter(c => c.status === 'passed').length} / ${cases.length} 通过</summary>
      ${cases.map(c => `<div class="replay-case"><code>${esc(c.caseId)}</code>
        <span class="${c.status === 'passed' ? '' : 'growth-issue'}">${esc(checks[c.status] ?? c.status)}</span></div>`).join('')}
    </details>` : ''}
  </div>`
}
