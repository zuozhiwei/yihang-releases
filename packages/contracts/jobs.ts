// GET /api/jobs?scope=all|open|mine|published|review|settlement|invited&limit=20&offset=0
// all 是可见的任务，mine 是自己所在组，published 是自己发布的，review 为自己发布且待验收的，settlement 为本人尚未结清的应付或应收。
// -> {items: JobSummary[], total:number}，新发布或更新在前。
// GET /api/jobs/{id}, POST /api/jobs (201 JobPublish), POST /api/jobs/{id}/{action} (200 JobActions[action])
// 详情和写入均返回 Job。更新已有任务带 revision，过期返回 409，需要刷新。仅登录的非游客使用。
// POST 创建只收 JobPublish。mentor/admin 发布，发布者验收。管理员可旁观和留言。
// 所有金额以整数分表示，0 表示练习，展示为人民币元，仅登记线下付款和收款确认，不处理资金。
// dueAt 为未来的 RFC3339 UTC 字符串，超时后不可认领，已认领允许继续交付。
// 标题 1-80 字，描述 1-3000 字，里程碑 1-8 个，各项标题 1-80 字，验收标准 1-1000 字。
// 可选 projectId 关联已发布的项目作为参考。独立于个人作业、XP 和评级。
import type {JobInviteActions, JobRecruitment} from './jobInvites'
export type JobStatus='open'|'planning'|'working'|'submitted'|'changes_requested'|'accepted'|'cancelled'
export type JobMilestone={title:string;criteria:string;skills?:string[]}
export type JobPublish={title:string;description:string;dueAt:string;budgetFen:number;milestones:JobMilestone[];projectId?:string}
export const paymentMethods={bank:'银行转账',wechat:'微信',alipay:'支付宝',cash:'现金',other:'其他'} as const
export type PaymentMethod=keyof typeof paymentMethods
export const settlementLabels={pending:'待付款登记',recorded:'待收款确认',disputed:'有异议',settled:'已结清'} as const
export const payoutLabels={pending:'待付款登记',recorded:'待收款确认',disputed:'有异议',confirmed:'已确认收款'} as const
export type JobSettlement={
  status:keyof typeof settlementLabels;totalCount:number;confirmedCount:number
  recordedFen:number;confirmedFen:number // 已登记含已确认，不含有异议的款项
}
export type PaymentRecord={
  attempt:number;method:PaymentMethod;paidAt:string;note?:string;recordedAt:string
  status:'recorded'|'disputed'|'confirmed';respondedAt?:string;reason?:string
}
export type JobPayout={
  userId:string;username:string;amountFen:number;status:keyof typeof payoutLabels;history:PaymentRecord[]
}
export type JobSummary=JobPublish & {
  recruiting?:boolean
  settlement?:JobSettlement // 已验收且预算大于 0，按验收版本的正额份额统计
  id:string;status:JobStatus;revision:number;publisherId:string;publisherName:string;createdAt:string;updatedAt:string
  groupId?:string;groupName?:string;leaderId?:string;leaderName?:string;projectTitle?:string
  deliveryCount:number;participantCount:number;confirmedCount:number;contributedCount:number
}
export type JobDuty={userId:string;duty:string;milestones:number[];shareFen:number} // 里程碑下标从 0 开始
export type JobEvidence={summary:string;url:string} // 贡献说明、本人工作证据 HTTPS 链接
export type JobMember=JobDuty & {username:string;confirmedAt?:string;contribution?:(JobEvidence & {createdAt:string})}
export type JobCheck={passed:boolean;feedback:string} // 每项明确给出结论与复验记录，按原里程碑顺序
export type JobReview={checks:JobCheck[];feedback:string;verified:boolean}
export type JobDeliveryInput={commitUrl:string;summary:string;testNotes:string}
export type JobDelivery=JobDeliveryInput & {
  repository:string;repositoryId:number;commitSha:string // GitHub 核验结果由服务端写入
  version:number;createdAt:string;leaderId:string;leaderName:string;members:JobMember[]
  review?:(JobReview & {reviewerName:string;createdAt:string;decision:'accepted'|'changes_requested'})
}
export type JobEvent={kind:string;username:string;message:string;createdAt:string}
export type Job=JobSummary & {
  recruitment?:JobRecruitment
  payouts:JobPayout[] // 发布人可见全部，其他成员仅可见本人明细。history 按轮次升序。
  members:JobMember[];deliveries:JobDelivery[];events:JobEvent[] // 按从旧到新
  actions:(keyof JobActions)[] // 该用户当前允许的动作，由服务端决定
}
export type JobActions=JobInviteActions & {
  record_payment:{userId:string;amountFen:number;method:PaymentMethod;paidAt:string;note?:string} // 逐人登记，金额须等于已确认的份额，时间 RFC3339，备注最多 200 字
  confirm_receipt:{attempt:number;amountFen:number} // 仅本人确认当前轮次的全额到账
  dispute_payment:{attempt:number;reason:string} // 仅本人，原因 1-500 字，原记录保留
  claim:{groupId:string} // 邀请组队见 jobInvites.ts。公开任务由当前 group 组长认领，不能是发布者，班级不行。GET /organizations 可选 role=leader, kind=group
  plan:{members:JobDuty[]} // 负责组长分配 2-30 人，含自己，不含发布者。每人至少一个里程碑，每项有人负责，总额等于预算，分工说明 1-500 字。首次提交前可调整，重置确认与贡献。
  confirm:{} // 组员本人确认，全部确认后 working
  contribute:JobEvidence // working/changes_requested，组员本人新增或更新。1-2000 字，HTTPS 链接
  deliver:JobDeliveryInput // 组长交付，要求全员都有贡献；commitUrl 必须是 https://github.com/owner/repo/commit/完整40位SHA，修订换新 SHA，说明和复跑方法各 1-3000 字
  review:JobReview & {version:number} // 只审最新待验收版本，发布者手动核对版本后勾选 verified=true。每项反馈 1-1000 字，总评 1-2000 字。全过即 accepted，任一未过 changes_requested
  comment:{message:string} // 认领后团队及发布人围绕该任务留言，1-1000 字
  release:{reason:string} // 尚无交付时，负责组长或发布人可解除认领、重新开放，清除本轮内部记录，对外只显示公开任务信息
  cancel:{reason:string} // 发布人撤回未认领任务。原因 1-500 字
  takeover:{} // 原负责人不再是组长时由同组现任组长接管
}
export const jobStatusLabels:Record<JobStatus,string>={
  open:'待认领',planning:'待分工确认',working:'协作中',submitted:'待验收',changes_requested:'待修改',accepted:'已验收',cancelled:'已撤回',
}

// Return fresh fields so a teacher can edit this example without changing future tasks.
export function jobExample(): Pick<JobPublish, 'title' | 'description' | 'milestones'> {
  return {
    title: '图书查询增加库存筛选',
    description: '读者可以在图书搜索结果中切换「仅看有库存」。切换时保留关键词并回到第一页。请提交前端、查询接口、可重复执行的测试和启动说明。',
    milestones: [
      { title: '筛选与分页', criteria: '使用同一关键词查询有库存和无库存的两本书。勾选后只显示有库存的书，取消后两本都显示。翻到第二页再切换，结果回到第一页。' },
      { title: '空结果与重试', criteria: '查询全部无库存的关键词，勾选筛选后显示空结果。模拟接口返回 503，页面提示查询失败，恢复后可在保留筛选条件的情况下重试。' },
      { title: '接口测试与复跑', criteria: '在干净的工作目录检出本次提交，按 README 启动，运行接口测试。核对库存为 0 时被排除，分页总数与筛选后记录数相符。' },
    ],
  }
}
