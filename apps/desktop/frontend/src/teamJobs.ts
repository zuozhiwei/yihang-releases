import {settlementLabels,type JobActions,type JobSummary} from '../../../../packages/contracts/jobs'
export {jobStatusLabels,paymentMethods,payoutLabels,settlementLabels} from '../../../../packages/contracts/jobs'
export type {Job, JobActions, JobSummary, JobPublish, JobMilestone, JobDuty, JobMember, JobDelivery, JobPayout, PaymentMethod} from '../../../../packages/contracts/jobs'

export type JobRequest = <A extends keyof JobActions>(action:A, values:JobActions[A])=>Promise<boolean>
export type Team = {id:string;title:string;kind:string;role:string}
export const maxBudget = 100_000_000
export function parseFen(text:string):number {
  const [yuan,fraction='']=text.split('.')
  if(!/^\d{1,7}(\.\d{1,2})?$/.test(text))return NaN
  return Number(yuan)*100+Number(fraction.padEnd(2,'0'))
}
const amount = new Intl.NumberFormat('zh-CN',{style:'currency',currency:'CNY',minimumFractionDigits:2,maximumFractionDigits:2})
export const yuan=(fen:number)=>amount.format(fen/100)
export const budgetLabel=(fen:number)=>fen?yuan(fen):'练习任务'
const timeFormat=new Intl.DateTimeFormat('zh-CN',{year:'numeric',month:'2-digit',day:'2-digit',hour:'2-digit',minute:'2-digit',hour12:false})
export const jobTime=(time:string)=>timeFormat.format(new Date(time))
export const overdue=(job:JobSummary)=>!['accepted','cancelled'].includes(job.status)&&Date.parse(job.dueAt)<=Date.now()
export const shortStatus=(job:JobSummary)=>{
  const {participantCount:n,confirmedCount:c,contributedCount:done}=job
  switch(job.status){
    case 'open':return overdue(job)?'已截止':job.recruiting?'组队中 · 暂停公开认领':'等待组长认领'
    case 'planning':return n?'已确认分工 '+c+' / '+n:'等待组长分工'
    case 'working':return done===n?'待组长交付':'已交贡献 '+done+' / '+n
    case 'submitted':return '第 '+job.deliveryCount+' 版待验收'
    case 'changes_requested':return '第 '+job.deliveryCount+' 版已退回'
    case 'accepted':return job.settlement
      ?settlementLabels[job.settlement.status]+' · '+job.settlement.confirmedCount+' / '+job.settlement.totalCount+' 人已确认'
      :'第 '+job.deliveryCount+' 版通过'
    case 'cancelled':return '发布人已撤回'
  }
}
