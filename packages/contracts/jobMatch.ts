import type {JobMilestone} from './jobs'

export const jobSkillLabels={
  frontend:'前端开发',backend:'后端开发',database:'数据库',deployment:'部署运维',
  testing:'测试质量',design:'系统设计',communication:'需求沟通',coordination:'项目统筹',
} as const
export type JobSkill=keyof typeof jobSkillLabels
export type JobMatchOrganization={id:string;title:string;kind:'class'|'group'}
// GET /api/job-matching/organizations -> {items:JobMatchOrganization[]}
// POST /api/job-matching -> JobMatch。仅管理员和教师预览。无需预算和截止日期。
export type JobMatchRequest={
  title:string;description:string;milestones:JobMilestone[];projectId?:string
  organizationId?:string;teamSize?:number // 含组长 2-30，默认 3
}
export type JobMatchRequirement={
  title:string;source:'manual'|'milestone'|'task'|'unknown';skills:JobSkill[]
  missingSkills:JobSkill[] // 建议名单仍缺证据的能力
}
export type JobMatchEvidence={
  kind:'team'|'personal'|'rating';title:string;detail:string;skills:JobSkill[]
}
export type JobMatchCandidate={
  userId:string;username:string;skills:JobSkill[];milestones:number[] // 有依据的需求和可承担的里程碑下标，从 0 开始
  reasons:string[];evidence:JobMatchEvidence[]
  acceptedCount:number;leaderCount:number;onTimeCount:number;followupCount:number;collaboratorCount:number
  // 以上均按已验收项目，组长经历为通过版的负责人。以下为进行中的已确认分工数。
  activeCount:number
  canLead:boolean // 是候选范围内可见的某个小组的现任组长，可发起认领
}
export type JobMatch={
  poolCount:number;matchedCount:number;teamSize:number
  requirements:JobMatchRequirement[];leader:JobMatchCandidate|null;members:JobMatchCandidate[]
  alternatives:JobMatchCandidate[] // 最多 8 位有匹配证据的备选
  readyGroup?:{id:string;title:string} // 有组长和组员、同属可认领小组时返回
}
