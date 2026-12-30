import type {Check,Local,Reading,Record,Submission,SubmissionInput,TaskSummary} from './model'

export const hasChecks=(item:Record)=>Boolean(item.rule?.cases?.length)
export const replayCase=(item:Record)=>item.rule?.cases?.find(c=>c.type && c.type!=='file')
export const usesMySQL=(item:Record)=>Boolean(item.rule?.cases?.some(c=>c.type==='database'&&c.driver==='mysql'))
export const checksBorrowSQL=(item:Record)=>Boolean(item.rule?.cases?.some(c=>c.type==='database'&&c.driver==='mysql'&&c.caseId==='loan-summary'))
export const needsEvidence=(item:Record)=>item.evaluation==='local'||item.evaluation==='auto'||Boolean(replayCase(item))||item.evaluation==='manual'&&hasChecks(item)
export function sourceHint(item:Record){
  if(item.evaluation==='local')return ''
  const archives=item.rule?.cases?.flatMap(c=>c.type==='file'&&c.kind==='zip'&&c.path&&c.entry&&c.restored
    ?[c.path+' 和 '+c.restored+'/'+c.entry]:[])??[]
  if(item.rule?.cases?.some(c=>c.kind==='loanReport'||c.kind==='linuxReport'))return '提交脚本生成的 JSON 和交付清单中的文件。系统检查记录和版本，老师结合演示复核。请勿上传账号凭据或整份日志。'
  const dynamic=replaySourceHint(item)
  if(!archives.length)return dynamic
  const folder=item.directory&&item.directory!=='.'?' '+item.directory+' 文件夹':'作品文件夹'
  return '请一起提交压缩包和解压出来的文件（'+archives.join('、')+'）。本地验收时选'+folder+'，GitHub 上也要提交这个文件夹里的同一份内容。解压后不要再编辑文件。'+dynamic
}
function replaySourceHint(item:Record){
  const current=replayCase(item)
  switch(current?.type){
    case 'java':return '提交 Main.java 和 README.md，不用交 Main.class。服务器会根据提交的源码重新编译，独立测试正确和错误输入。'
    case 'browser':
      if(item.id==='vue-catalog')return '提交 index.html、package.json、锁文件和入口引用的 .vue 组件。复验使用内置 Vue 3 和 Vite 离线构建，并提供同源 /api/books。'
      return '提交 index.html 和它引用的脚本、样式及资源。复验会从这个入口打开页面，按步骤实际操作。'
    case 'http':
      if(item.id==='nginx-proxy'||item.rule?.cases?.some(c=>c.kind==='nginxHome'||c.kind==='nginxProxy'))return '提交 nginx.conf、dist 和 deployment.md。站点监听 8080。平台在隔离环境提供 8091 端口的测试后端，不用另交后端代码。'
      return '在作品目录或 backend/ 下提交 Java 源码（src/main/java/ 或 Main.java），也支持 Node 入口 server.mjs 或 server.js。服务须离线启动并监听 8080。'
    case 'database':{
      const mysql=usesMySQL(item)
      if(mysql){
        const files=checksBorrowSQL(item)
          ?'提交 schema.sql 和只含一条只读查询的 queries.sql。初始数据可放入 seed.sql。平台核对固定版本摘要并静态检查 SQL。'
          :'按交付清单提交作品文件。平台核对 GitHub 固定版本和本机自测的文件摘要。'
        return files+'平台不启动或连接 MySQL，请勿提交连接信息。'
      }
      const queries=item.rule?.cases?.some(c=>c.type==='database'&&c.caseId==='borrowable')
      return '提交 schema.sql'+(queries?' 和 queries.sql':'')+'。可将初始数据放到 seed.sql。复验会重建 SQLite 练习库。如同时提交 books.db，两个库都要通过。'
    }
    default:return ''
  }
}
export const checkTarget=(item:Record,local:Local)=>{
  switch (item.inputType??item.kind) {
    case 'web': case 'http': return local.target??''
    case 'database': return usesMySQL(item)?'':local.databasePath??''
    default: return local.projectDir??''
  }
}

// Read the password input only when invoking the local desktop bridge.
// It is never part of the reactive draft, the saved target or the cloud report.
export function localCheckInput(item:Record,local:Local,allowRemote:boolean,connection?:{value:string}|null){
  const projectDir=local.projectDir??''
  if(usesMySQL(item)){
    const databaseDSN=connection?.value??''
    if(connection)connection.value=''
    if(!databaseDSN.trim())throw new Error('请填写本机 MySQL 练习库的连接信息。')
    return {projectDir,databaseDSN}
  }
  return {projectDir,target:local.target??'',databasePath:local.databasePath??'',allowRemote}
}

type Verdict = {state:'manual'|'unbound'|'waiting'|'passed'|'failed'|'environment'; check?:Check}

// The input history is newest first. A previous pass must never mask a later failure.
export function assess(item:Record, history:Check[], local?:Local):Verdict {
  if(!hasChecks(item)) return {state:'manual'}
  if(local?.checkedDirectory!==undefined && local.checkedDirectory!==(local.projectDir??'')) return {state:'waiting'}
  if(local?.checkedTarget!==undefined && local.checkedTarget!==checkTarget(item,local)) return {state:'waiting'}
  const check=history.find(c=>c.taskVersion===item.taskVersion && c.ruleVersion===item.ruleVersion)
  if(!check?.result?.length) return {state:'waiting'}
  const cases=item.rule!.cases!
  const ids=new Set(cases.map(c=>c.caseId))
  if(ids.size!==cases.length || !check.result.every(r=>ids.delete(r.caseId)) || ids.size) return {state:'failed',check}
  if(check.result.every(r=>r.status==='passed')) {
    if(needsEvidence(item) && !/^[a-f0-9]{64}$/.test(check.worktreeDigest??'')) return {state:'unbound'}
    return {state:'passed',check}
  }
  return {state:check.result.some(r=>r.status==='environment_not_ready')?'environment':'failed',check}
}

export function canSubmit(item:Record, history:Check[], local?:Local) {
  if(item.evaluation==='local'||item.evaluation==='micro'||item.kind==='micro')return false
  return !needsEvidence(item) || assess(item,history,local).state==='passed'
}

// A local pass counts toward completion only after the server records the report.
export function pendingAction(item:Record, draft?:TaskSummary, work?:Submission) {
  const local=item.evaluation==='local'
  if(!local && draft?.pending)return '待重试'
  const check=draft?.latestCheck
  if(!check||check.taskVersion!==item.taskVersion||check.ruleVersion!==item.ruleVersion)return
  if(!local && work?.createdAt && Date.parse(check.createdAt)<=Date.parse(work.createdAt))return
  if(!check.passed)return '需要修改'
  return local?'待同步':'待提交'
}

export function summary(item:Record,history:Check[],local?:Local):SubmissionInput['selfTest'] {
  const {state,check}=assess(item,history,local)
  if(!check) return
  return {worktreeDigest:check.worktreeDigest,taskVersion:check.taskVersion,ruleVersion:check.ruleVersion,status:state==='passed'?'passed':'assertion_failed',
    results:check.result.map(({caseId,status})=>({caseId,status}))}
}

export function completedCount(tasks:{id:string}[],completion:{taskId:string}[]){
  const ids=new Set(completion.map(c=>c.taskId))
  return tasks.filter(t=>ids.has(t.id)).length
}

export function readingState(taskVersion:number,courses:{id:string}[],...states:(Reading|undefined|null)[]):Reading{
  const current=states.filter((s):s is Reading=>s?.taskVersion===taskVersion)
  const read=new Set(current.flatMap(x=>x.read))
  const courseId=current.find(s=>courses.some(c=>c.id===s.courseId))?.courseId??courses[0]?.id??''
  return {taskVersion,courseId,read:courses.filter(c=>read.has(c.id)).map(c=>c.id)}
}
