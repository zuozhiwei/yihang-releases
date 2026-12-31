import type {AssignmentGrade} from '../../../../packages/contracts/grades'
import type {MicroQuestion,MicroResult,PracticeStats} from '../../../../packages/contracts/micro'
export type Link = { title: string; url: string }
export type Dimension = { id: string; title: string; maxLevel: number; levels?: string[]; criteria?: string[]; required?: string[] }
export type Tutorial = { id:string; title:string; summary?:string; markdown?:string; videos?:Link[]; resources?:Link[] }
export type Record = {
  id: string; title: string; stageId?: string; taskId?: string; courseId?: string; projectId?: string
  kind?: string; summary?: string; goal?: string; markdown?: string; directory?: string
  quiz?: MicroQuestion[]
  evaluation?: string; aiPolicy?: string; aiScope?: string; order?: number; xp?: number; tutorialXp?:number
  prerequisites?: string[]; requirements?: string[]; deliverables?: string[]; standards?: string[]
  commonErrors?: string[]; skills?: string[]; videos?: Link[]; resources?: Link[]
  milestones?: { title: string; description: string; taskIds?: string[] }[]
  contract?: string; rubric?: Dimension[]; tutorials?: Tutorial[]
  rule?: {cases?:{caseId:string; type?:string; driver?:string; kind?:string; path?:string; entry?:string; restored?:string; allowRemote?:boolean}[]}
  inputType?: string; databaseDriver?: string
  taskVersion?: number; ruleVersion?: number; rubricVersion?: number
}
export type Batch = { schemaVersion:number; fromVersion:number; toVersion:number; upserts: { stages?:Record[]; courses?:Record[]; tasks?:Record[]; projects?:Record[] } }
export type Result = { caseId:string; status:string; message:string; durationMs:number; actual?:unknown; expected?:unknown; details?:unknown }
export type Check = { worktreeDigest?:string; taskVersion:number; ruleVersion:number; createdAt:string; result:Result[] }
export type Ability = { dimension:string; level:number|null; earnedAt?:string; rubricVersion?:number; submissionId?:string; evidence?:string }
export type Me = {
  id:string; username:string; role:string; xp:number; githubStatus:string; githubLogin?:string
  completion?:{taskId:string; taskVersion:number}[]; progress?:{taskId:string; tutorialCompletedAt?:string|null}[]
  abilities?:Ability[]; practice?:PracticeStats
  offline?:boolean; modeOffline?:boolean; pending?:number
}
export type PracticeResult = MicroResult & {offline?:boolean}
export type Replay = {
  mode?:string
  state:'queued'|'running'|'passed'|'failed'|'unavailable'
  message:string
  cases?: {caseId:string;status:string}[]
}
export const reviewSources={mentor:'师父评审',peer:'同学互评',course:'课程评审人'}
export type Submission = { replay?:Replay; grade?:AssignmentGrade; needsReviewer?:boolean; reviewSource?:'mentor'|'peer'|'course'; ratingBlocked?:boolean; ratingId?:string; ratingStatus?:string; userId?:string; id:string; taskId:string; status:string; repository?:string; repositoryUrl?:string; directory?:string; commitSha?:string; notes?:string; aiNotes?:string; sourceUrl?:string; review?:{grade?:AssignmentGrade;feedback:string;decision:string}; verificationStatus?:string; createdAt?:string; snapshot?:Record; taskVersion?:number; ruleVersion?:number; rubricVersion?:number }
export type Local = { checkedDirectory?:string; checkedTarget?:string; seen?:boolean; projectDir?:string; target?:string; databasePath?:string; pending?:boolean; repository?:string; directory?:string; commitSha?:string; notes?:string; aiNotes?:string; outgoing?:SubmissionInput }
export type SubmissionInput = { taskId:string;taskVersion?:number;repository?:string;commitSha?:string;directory:string;notes:string;aiNotes:string;idempotencyKey:string;selfTest?:{worktreeDigest?:string;taskVersion:number;ruleVersion:number;status:string;results:{caseId:string;status:string}[]} }
export const dimensions = [
  ['frontend','前端开发'],['backend','后端开发'],['database','数据库'],['deployment','部署运维'],
  ['testing','测试质量'],['design','系统设计'],['communication','需求沟通'],['coordination','项目统筹'],
] as const
export const labels: {[key:string]:string} = {
  micro:'即时练习',retry:'待复习',
  file:'文件检查', web:'网页交互', http:'接口检查', database:'数据库检查', manual:'人工评审',
  local:'本地实操 · 验收通过即完成', auto:'本地验收 + 提交核验', rating:'多人专项评审', practice:'练习项目',
  passed:'任务通过', changes_requested:'待修改', pending_review:'待评审', verification_pending:'待核验', rating_pending:'待申请评级', awaiting_assignment:'等待分配', collecting:'评审中', effective:'评级已生效', needs_review:'待复核',
  environment_not_ready:'环境未就绪', assertion_failed:'需要修改', runner_error:'执行失败', timeout:'超时', cancelled:'已取消',
  guest:'游客', student:'学生', mentor:'教师', admin:'管理员',
  class:'班级', group:'小组', confirmed:'已确认', pending:'待确认', ended:'已解除',
  revoked:'评级已撤销', reviewing:'评审中', disputed:'待复核', completed:'已完成', not_passed:'未通过', not_evaluated:'待评估',
}

export const studentMySQL=(entry:Submission)=>entry.replay?.mode==='student_mysql'||entry.taskId==='mysql-borrows'||Boolean(entry.snapshot?.rule?.cases?.some(c=>c.type==='database'&&c.driver==='mysql'))

export function retryLabel(entry:Submission){
  if(!entry.replay)return '重试 GitHub 核验'
  return studentMySQL(entry)?'重试 SQL 核验':'重试隔离复验'
}

export function workLabel(entry:Submission) {
  if(entry.status==='verification_pending'){
    const sql=studentMySQL(entry)
    switch(entry.replay?.state){
      case 'queued':return sql?'SQL 核验排队中':'复验排队中'
      case 'running':return sql?'SQL 核验中':'隔离复验中'
      case 'unavailable':return sql?'SQL 核验待重试':'复验待重试'
    }
  }
  return labels[entry.ratingStatus||entry.status]??entry.status
}

export type TaskSummary = {taskId:string; seen:boolean; pending:boolean; latestCheck?:{taskVersion:number; ruleVersion:number; passed:boolean; createdAt:string}}
export type Reading = {taskVersion:number; courseId:string; read:string[]; dirty?:boolean}

export function evaluationLabel(item:Record) {
  if(item.evaluation==='manual' && item.rule?.cases?.length)return '自动 60 分 + 人工 40 分'
  return labels[item.evaluation??'manual']
}
