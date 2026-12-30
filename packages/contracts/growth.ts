import type {JobStatus,JobPayout} from './jobs'

// GET /api/growth/me 或 /api/growth/{userId}?limit=10&offset=0
// 小组经历仅含本人已确认分工的任务。统计跨所有分页，每个任务最多一次，验收后使用通过版本。
// scope=peer 仅提供徒弟的关卡进度、经验和已生效等级，项目与月份列表为空。
// scope=managed 时仅含教师本人可访问的项目（发布或所在组），不含学生其他小组、付款明细及个人作品。
export type GrowthSummary={
  id:string;username:string;xp:number;completedCount:number // 已通过的当前课程目录关卡，含旧版
  projectCount:number;acceptedCount:number;contributionCount:number;leaderCount:number
  collaboratorCount:number;followupCount:number // 同项目不同已确认搭档人数，退回后本人更新贡献的项目数
  firstPassCount:number;revisedCount:number;onTimeCount:number;milestoneCount:number
  // firstPassCount / revisedCount 为首版通过 / 退回后通过的团队任务数，onTimeCount 为通过版按期提交数
  // milestoneCount 为已通过项目中本人负责的里程碑数。贡献按有个人证据的项目去重。
  earnedFen:number;receivedFen:number;pendingFen:number;disputedFen:number // 已验收份额=本人确认到账+待收，异议含在待收内
  lastActivityAt?:string
}
export type GrowthMilestone={title:string;passed?:boolean;feedback?:string;previousIssue?:string}
export type GrowthProject={
  jobId:string;title:string;groupName:string;projectTitle?:string;status:JobStatus;isLeader:boolean;followedUp:boolean
  duty:string;confirmedAt:string;dueAt:string;updatedAt:string;version:number // 0 未交付
  contribution?:{summary:string;url:string;createdAt:string}
  milestones:GrowthMilestone[] // 仅个人负责的里程碑，未评审不填 passed
  commitUrl?:string;deliveredAt?:string;acceptedAt?:string;onTime?:boolean;feedback?:string // 发布人对团队最近一次总评
  shareFen:number // 未验收时只是约定
  payoutStatus?:JobPayout['status'];receivedAt?:string // 只有 confirmed 计为收入，managed 不返回逐笔状态或时间
}
export type GrowthMonth={month:string;acceptedCount:number;receivedFen:number} // 最近 6 个自然月，上海时区，YYYY-MM，升序
export type GrowthAbility={dimension:string;level:number|null;earnedAt?:string;rubricVersion?:number;submissionId?:string;evidence?:string}
export type PersonalProject={taskId:string;title:string;submissionId:string;status:string;createdAt:string;commitUrl?:string;attempts:number}
export type GrowthProfile=GrowthSummary & {
  scope:'self'|'admin'|'managed'|'peer';taskCount:number;abilities:GrowthAbility[]
  months:GrowthMonth[];items:GrowthProject[];total:number // items 为小组经历，按进展时间倒序，均可进入对应任务
  personalProjects:PersonalProject[] // 独立项目挑战，每个项目最近一次提交，最新 10 个
  personalCount:number
}
// GET /api/admin/growth?q=...&organizationId=...&limit=20&offset=0 仅学生角色，按用户名搜索；仅管理员
export type GrowthList={items:GrowthSummary[];total:number;organizations:{id:string;title:string;kind:'class'|'group'}[]}
