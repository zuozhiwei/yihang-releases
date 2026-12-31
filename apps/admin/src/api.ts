import type { MicroQuestion } from '../../../packages/contracts/micro'

const configuredBase = (import.meta.env.VITE_ALLSTACK_API as string | undefined)?.replace(/\/$/, '')
const sessionKey = 'apprentice:admin:' + (configuredBase || location.origin)
let session = ''

export class APIError extends Error {
  constructor(message: string, readonly status: number, readonly code: string) {
    super(message)
  }
}

export function setSession(token: string) {
  session = token
  try {
    if (token) sessionStorage.setItem(sessionKey, token)
    else sessionStorage.removeItem(sessionKey)
  } catch {
    // Storage can be disabled. Keep the current page usable in memory.
  }
}

export function restoreSession() {
  try {
    session = sessionStorage.getItem(sessionKey) ?? ''
  } catch {
    return false
  }
  return Boolean(session)
}

export const apiURL = (path: string) => (configuredBase ?? '') + path
const authHeaders = () => session ? { Authorization: 'Bearer ' + session } : undefined

async function responseError(response: Response) {
  const value = await response.json().catch(() => null)
  return new APIError(value?.message ?? `请求未完成（HTTP ${response.status}）`, response.status, value?.code ?? 'HTTP_ERROR')
}

export async function request<T>(path: string, method = 'GET', body?: unknown): Promise<T> {
  let response: Response
  try {
    response = await fetch(apiURL(path), {
      method,
      credentials: 'omit',
      headers: {
        ...authHeaders(),
        ...(body === undefined ? {} : { 'Content-Type': 'application/json' }),
      },
      body: body === undefined ? undefined : JSON.stringify(body),
      signal: AbortSignal.timeout(20_000),
    })
  } catch {
    throw new APIError('无法连接云端，请检查网络、API 地址和跨域配置。', 0, 'OFFLINE')
  }
  if (!response.ok) throw await responseError(response)
  if (response.status === 204) return undefined as T
  return await response.json() as T
}

// Installers can be hundreds of MiB. Use the browser's multipart encoder
// and upload progress events without the short JSON request deadline.
export function uploadRelease(data: FormData, signal: AbortSignal, progress: (percent: number) => void) {
  return new Promise<void>((resolve, reject) => {
    const xhr = new XMLHttpRequest()
    xhr.open('POST', apiURL('/api/admin/releases'))
    xhr.responseType = 'json'
    if (session) xhr.setRequestHeader('Authorization', 'Bearer ' + session)
    xhr.upload.onprogress = event => {
      if (event.lengthComputable) progress(Math.floor(event.loaded / event.total * 100))
    }
    xhr.onload = () => {
      if (xhr.status === 201) return resolve()
      const fallback = xhr.status === 413 ? '文件超过服务器允许的大小，请检查上传限制。' : `上传未完成（HTTP ${xhr.status}）`
      reject(new APIError(xhr.response?.message ?? fallback, xhr.status, xhr.response?.code ?? 'UPLOAD_ERROR'))
    }
    xhr.onerror = () => reject(new Error('上传中断，请检查网络后重试。'))
    xhr.onabort = () => reject(new Error('已取消上传。'))
    signal.addEventListener('abort', () => xhr.abort(), { once: true })
    xhr.send(data)
  })
}

// Keep admin credentials in the request header even for private downloads.
export async function privateRelease(id: string) {
  const response = await fetch(apiURL('/api/admin/releases/' + encodeURIComponent(id) + '/download'), {
    headers: authHeaders(), credentials: 'omit', redirect: 'error',
  })
  if (!response.ok) throw await responseError(response)
  return response.blob()
}

export type User = {
  id: string
  username: string
  role: string
  xp: number
  githubStatus: string
  githubLogin?: string
  qualifications?: string[]
  reviewTasks?: string[]
}

export type Link = { title: string; url: string }
export type Dimension = { id: string; title: string; maxLevel: number; criteria: string[]; required: string[]; levels: string[] }
export type RecordGroup = 'stages' | 'courses' | 'tasks' | 'projects'
export type Entity = {
  id: string
  title: string
  order: number
  stageId?: string
  taskId?: string
  projectId?: string
  kind?: string
  inputType?: string
  databaseDriver?: string
  summary?: string
  goal?: string
  markdown?: string
  directory?: string
  evaluation?: string
  aiPolicy?: string
  aiScope?: string
  contract?: string
  xp?: number
  tutorialXp?: number
  quiz?: MicroQuestion[]
  prerequisites?: string[]
  requirements?: string[]
  deliverables?: string[]
  standards?: string[]
  commonErrors?: string[]
  skills?: string[]
  videos?: Link[]
  resources?: Link[]
  milestones?: { title: string; description: string; taskIds?: string[] }[]
  rule?: { cases: unknown[] }
  rubric?: Dimension[]
  taskVersion?: number
  ruleVersion?: number
  rubricVersion?: number
}
export type Batch = {
  schemaVersion: number
  fromVersion: number
  toVersion: number
  upserts: Partial<Record<RecordGroup, Entity[]>>
  deletedIds: Partial<Record<RecordGroup, string[]>>
}
export type Rating = {
  id: string
  submissionId: string
  taskId: string
  userId: string
  status: string
  requiredCount: number
  receivedCount: number
  createdAt: string
  resolution?: string
  candidates?: Pick<User,"id"|"username">[]
  reviewerIds?: string[]
  snapshot?: Entity
  reviews?: { reviewerId: string; evidence: string; scores: DimensionScore[] }[]
  results?: (DimensionScore & { earnedAt: string; revokedAt?: string; revokedReason?: string })[]
}
export type DimensionScore = {
  dimension: string
  level: number | null
  conclusion: string
  requiredMet: boolean
  evidence: string
  issues: string
}
export type Audit = {
  actorName?: string
  id: string | number
  actorId: string
  action: string
  target: string
  details?: string
  detail?: string
  createdAt: string
}
export type List<T> = { items: T[] }
