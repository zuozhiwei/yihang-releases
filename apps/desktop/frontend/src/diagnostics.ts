import {ref} from 'vue'
import {version} from '../package.json'
import {desktop,isStudentWeb} from './api'
import {reportAreas, type Issue} from '../../../../packages/contracts/feedback'

const storageKey='yihang:diagnostics:v1'
const allowedErrors=['TypeError','ReferenceError','RangeError','SyntaxError','Error','URIError','DOMException']
const jsLocation=/\/assets\/((?:index|web|app|chunk|vendor|feedback)(?:-[\w-]{5,20})?\.js:[1-9]\d{0,6}:\d{1,9})(?=\)?\s*$)/
export const platform=ref(isStudentWeb?'web':'desktop')
export const pending=ref<Issue[]>([])
let area='startup'
export function setArea(key:string){area=Object.hasOwn(reportAreas,key)?key:'other'}

export function newReport(): Issue {
  const id=Array.from(crypto.getRandomValues(new Uint8Array(16)),x=>x.toString(16).padStart(2,'0')).join('')
  return {id,version,platform:platform.value,kind:'manual',category:'feedback',area,
    occurredAt:new Date().toISOString(),description:'',frames:[]}
}

function persist(){
  // Crash records belong to the native monitor. Never persist text field contents here.
  const items=pending.value.filter(i=>i.kind==='ui').map(r=>({...r,description:''}))
  try {
    if(items.length)localStorage.setItem(storageKey,JSON.stringify(items))
    else localStorage.removeItem(storageKey)
  }catch{/* Storage may be disabled. Keep the in-memory copy. */}
}

export function startDiagnostics(){
  try{
    const saved=JSON.parse(localStorage.getItem(storageKey)??'[]')
    if(Array.isArray(saved))pending.value=saved.filter(r=>r?.kind==='ui'&&Array.isArray(r.frames)&&
      typeof r.id==='string'&&Date.now()-Date.parse(r.occurredAt)<30*86400000).slice(0,5)
    persist()
  }catch{/* Damaged reports must not block startup. */}
  window.addEventListener('error',e=>recordError(e.error,'Error'))
  window.addEventListener('unhandledrejection',e=>recordError(e.reason,'PromiseRejection'))
}

export async function loadNativeReports(){
  if(isStudentWeb)return
  try{
    const result=await desktop<{platform:string;reports:Issue[]}>('feedbackStatus')
    if(!result?.platform||!Array.isArray(result.reports))return
    platform.value=result.platform
    const local=pending.value.filter(r=>r.kind==='ui')
    for(const r of local)if(r.platform==='desktop')r.platform=result.platform
    pending.value=[...result.reports,...local]
    persist()
  }catch{/* Reports are optional, including when the app starts offline. */}
}

export function recordError(value:unknown,fallback:'Error'|'VueError'|'PromiseRejection'){
  try{
    const error=value instanceof Error?value:undefined
    const category=error&&allowedErrors.includes(error.name)?error.name:fallback
    // Do not serialize exception messages, source URLs, component state or user input.
    const frames=(error?.stack??'').split('\n').slice(0,18)
      .map(line=>line.match(jsLocation)?.[1]).filter((x):x is string=>!!x).slice(0,8)
    const previous=pending.value.filter(r=>r.kind==='ui')
    if(previous.some(r=>r.category===category&&r.area===area&&r.frames.join()===frames.join()&&r.version===version))return
    pending.value=[...pending.value.filter(r=>r.kind==='crash'),{...newReport(),kind:'ui',category,frames},...previous.slice(0,4)]
    persist()
  }catch{/* Avoid a recursive error loop if the WebView is failing. */}
}

export async function forget(issue:Issue){
  if(issue.kind==='crash')await desktop('discardCrash',{key:issue.id})
  pending.value=pending.value.filter(r=>r.id!==issue.id)
  persist()
}

export async function sendReport(issue:Issue){
  if(!isStudentWeb)return desktop<{id:string}>('sendFeedback',{value:issue})
  const response=await fetch('/api/feedback',{method:'POST',headers:{'Content-Type':'application/json'},
    credentials:'omit',referrerPolicy:'no-referrer',redirect:'error',signal:AbortSignal.timeout(15000),body:JSON.stringify(issue)})
  const result=await response.json().catch(()=>null)
  if(!response.ok||!result?.id)throw new Error(result?.message||'发送失败，请稍后重试。')
  return result as {id:string}
}
