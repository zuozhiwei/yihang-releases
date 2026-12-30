import type {Batch,Check,Local,Me,SubmissionInput,TaskSummary} from './model'
import {assess,needsEvidence,readingState} from './assessment'

type Identity={token:string;user:Me}
type Shared={taskId:string;report:NonNullable<SubmissionInput['selfTest']>;createdAt:string}
type Args={key?:string;value?:unknown;path?:string;method?:string;taskId?:string;taskVersion?:number;completed?:boolean}
const scope='apprentice:'
const sessionKey=scope+'session'
let identity:Identity|undefined
let signingIn:Promise<void>|undefined
let signingOut=false
let catalog:Batch|undefined

function session(){
  if(identity)return identity
  try{
    const saved:Identity|null=JSON.parse(sessionStorage.getItem(sessionKey)??'null')
    if(typeof saved?.token==='string'&&saved.token&&saved.user?.id&&saved.user.role)identity=saved
  }catch{
    // Damaged session data must not prevent the sign-in page from opening.
    return undefined
  }
  return identity
}
export function hasWebSession():boolean{
  return !!session()
}
function remember(next?:Identity){
  identity=next
  if(next)sessionStorage.setItem(sessionKey,JSON.stringify(next))
  else sessionStorage.removeItem(sessionKey)
}
class WebError extends Error {
  code:string
  status:number
  constructor(code:string,message:string,status=0){super(message);this.code=code;this.status=status}
}
async function request<T>(path:string,method='GET',value?:unknown,token?:string,signal?:AbortSignal):Promise<T>{
  const result=await fetch(path,{method,redirect:'error',credentials:'omit',signal:signal??AbortSignal.timeout(25000),
    headers:{...(value!==undefined?{'Content-Type':'application/json'}:{}),...(token?{Authorization:'Bearer '+token}:{})},
    body:value!==undefined?JSON.stringify(value):undefined}).catch(e=>{
      if(signal?.aborted)throw e
      throw new WebError('OFFLINE','暂时无法连接学习服务器，请检查网络后重试。')
    })
  if(!result.ok){
    const data=await result.json().catch(()=>null)
    const code=data?.code??(result.status===401?'AUTH_REQUIRED':'HTTP_ERROR')
    const retry=result.headers.get('Retry-After')
    throw new WebError(code,(data?.message??'请求失败（HTTP '+result.status+'）')+(retry&&!data?.message?.includes('秒')?' 请在 '+retry+' 秒后重试。':''),result.status)
  }
  const data=result.status===204?null:await result.json()
  return data
}
async function ensureUser(startTrial=false){
  let current=session()
  if(!current&&!signingOut&&(startTrial||signingIn)){
    signingIn??=request<Identity>('/api/auth/guest','POST',{}).then(guest=>{
      if(!session())remember(guest)
    }).finally(()=>{signingIn=undefined})
    await signingIn
    current=session()
  }
  if(!current)throw new WebError('AUTH_REQUIRED','请登录或选择游客试学。')
  return current
}
const prefix=(u:Identity)=>scope+u.user.id+':'
const store=(u:Identity)=>u.user.role==='guest'?sessionStorage:localStorage
function moveDrafts(before:Identity,after:Identity){
  const old=store(before),next=store(after)
  for(const key of Object.keys(old).filter(k=>k.startsWith(prefix(before)))){
    const sub=key.slice(prefix(before).length)
    const target=prefix(after)+sub
    const previous=next.getItem(target)
    const incoming=old.getItem(key)!
    if(previous && previous!==incoming && sub.startsWith('task/')){
      const draft:Local=JSON.parse(incoming)
      if(draft.outgoing||draft.pending||draft.notes||draft.aiNotes||draft.repository||draft.directory||draft.commitSha){
        next.setItem(prefix(after)+'backup/'+crypto.randomUUID(),JSON.stringify({taskId:sub.slice(5),value:incoming}))
      }
    }else if(previous&&sub.startsWith('reading/')){
      const a=JSON.parse(previous),b=JSON.parse(incoming)
      if(a.taskVersion===b.taskVersion){
        const courses=catalog?.upserts.courses?.filter(c=>c.taskId===sub.slice(8))
        if(courses?.length)next.setItem(target,JSON.stringify({...readingState(a.taskVersion,courses,b,a),dirty:true}))
      }else if(b.taskVersion>a.taskVersion)next.setItem(target,incoming)
    }else if(!previous)next.setItem(target,incoming)
    old.removeItem(key)
  }
}
async function remote(path:string,method='GET',value?:unknown,signal?:AbortSignal):Promise<unknown>{
  if(path==='/api/auth/register'||path==='/api/auth/login'){
    const current=session()
    const guest=current?.user.role==='guest'?current:undefined
    let expiredGuest=false
    let next:Identity
    try{next=await request<Identity>(path,method,{...value as object,guestToken:guest?.token})}
    catch(e){
      if(!(e instanceof WebError) || !guest || e.code!=='GUEST_SESSION_EXPIRED')throw e
      expiredGuest=true
      next=await request<Identity>(path,method,value)
    }
    remember(next)
    if(guest)moveDrafts(guest,next)
    return {...next.user,expiredGuest}
  }
  if(path==='/api/auth/logout'){
    const current=session()
    if(!current)return null
    signingOut=true
    remember()
    try{return await request(path,method,value,current.token,signal)}
    finally{signingOut=false}
  }
  // Only entering the learning space via /me may start a trial. Requests
  // left over from a previous session must not sign the user in again.
  const current=await ensureUser(method==='GET'&&path==='/api/me')
  try{return await request(path,method,value,current.token,signal)}
  catch(e){
    if(e instanceof WebError && e.status===401 && e.code==='AUTH_REQUIRED' && session()===current){
      if(current.user.role==='guest')throw new WebError(e.code,'游客试学已过期，请登录或注册以保留本机草稿。')
      remember()
      window.dispatchEvent(new CustomEvent('allstack:session-expired'))
      throw new WebError(e.code,'登录状态已过期，请重新登录。')
    }
    throw e
  }
}
function asCheck(item:Shared):Check{
  const r=item.report
  return {worktreeDigest:r.worktreeDigest,createdAt:item.createdAt,taskVersion:r.taskVersion,ruleVersion:r.ruleVersion,result:r.results.map(x=>({...x,message:x.caseId,durationMs:0}))}
}
async function reports(){
  return (await remote('/api/me/checks') as {items:Shared[]}).items
}

export async function webAction(action:string,args:Args,signal?:AbortSignal):Promise<unknown>{
  switch(action){
    case 'cloud':return remote(args.path!,args.method,args.value,signal)
    case 'catalog':return catalog
    case 'sync':case 'resetCatalog':
      catalog=await request<Batch>('/api/content/sync?sinceVersion=0')
      return catalog
    case 'logout':remember();return true
    case 'checks':return (await reports()).filter(c=>c.taskId===args.taskId).map(asCheck)
    case 'progress':return remote('/api/progress/'+args.taskId,'POST',{taskVersion:args.taskVersion,completed:args.completed})
    case 'sendProgress':return true
  }
  const user=await ensureUser(), data=store(user),base=prefix(user)
  const key=base+args.key
  switch(action){
    case 'read':return JSON.parse(data.getItem(key)??'null')
    case 'save':data.setItem(key,JSON.stringify(args.value));return true
    case 'taskSummaries':{
      const checks=await reports()
      return (catalog?.upserts.tasks??[]).map((item):TaskSummary=>{
        const draft:Local=JSON.parse(data.getItem(base+'task/'+item.id)??'{}')
        const found=checks.find(x=>x.taskId===item.id)
        const check=found && (found.report.status!=='passed'||found.report.worktreeDigest||!needsEvidence(item))?asCheck(found):undefined
        return {taskId:item.id,seen:!!draft.seen,pending:!!draft.pending,latestCheck:check?{
          taskVersion:check.taskVersion,ruleVersion:check.ruleVersion,createdAt:check.createdAt,
          passed:assess(item,[check]).state==='passed'}:undefined}
      })
    }
    case 'draftBackups':return Object.keys(data).filter(k=>k.startsWith(base+'backup/')).map(k=>({id:k,taskId:JSON.parse(data.getItem(k)!).taskId}))
    case 'restoreDraft':{
      const id=String(args.value)
      if(!id.startsWith(base+'backup/'))throw new Error('备份不可用')
      const {taskId,value}=JSON.parse(data.getItem(id)!)
      const target=base+'task/'+taskId, old=data.getItem(target)
      data.setItem(target,value)
      if(old)data.setItem(id,JSON.stringify({taskId,value:old}))
      else data.removeItem(id)
      return taskId
    }
    default:throw new Error('此操作需要使用桌面学习器。')
  }
}
