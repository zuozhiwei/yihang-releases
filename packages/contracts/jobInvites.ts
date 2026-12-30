// 仅已发布且未截止的 open 任务允许发起。沿用 POST /api/jobs/{id}/{action} 和 revision。
// 发起后暂停公开认领。选用现有组时全体主选与候补须已在组内，组长须是该组现任组长。
// 新组在受邀组长认领时才建立，发布人是组主，仅加入全体明确接受者，不改原有组织。
// 候选人须在发布人可见范围内，且至少有一项任务所需能力的匹配证据。
export type InviteRole='leader'|'member'
export type InvitePick={userId:string;role:InviteRole;backup?:boolean}
export type JobInviteActions={
  invite_start:{groupId?:string;newGroupTitle?:string;picks:InvitePick[]} // 二选一，主选 1 位组长和 1-29 位组员，候补最多 8 位，同角色依次递补
  invite_add:{userId:string;role:InviteRole} // 只补空位，不能重复邀请本轮已退出的人
  invite_remove:{inviteId:string} // 撤回一个名额或移出候补，空位按同角色自动补发
  invite_accept:{inviteId:string}
  invite_decline:{inviteId:string} // 确认组队前也可退出已接受的邀请
  invite_confirm:{} // 全体主选都已接受，发布人锁定实际名单
  invite_cancel:{} // 结束本轮，恢复公开认领。已确认但未认领时也可用
}
export type InviteStatus='queued'|'pending'|'accepted'|'declined'|'removed'
export type JobInvite={
  id:string;userId:string;username:string;role:InviteRole;status:InviteStatus;backup:boolean
  invitedAt?:string;respondedAt?:string
}
export type JobRecruitment={
  status:'inviting'|'confirmed'|'claimed';groupId?:string;groupTitle:string;newGroup:boolean
  teamSize:number;acceptedCount:number;pendingCount:number;leaderVacant:boolean;memberVacancies:number
  invites:JobInvite[] // 发布人全部，受邀者仅本人，确认后接受者可见实际名单。认领后仅返回已确认的参与者。
}
// JobSummary.recruiting 为 true 时暂停公开认领。scope=invited 列本人待回复、已接受且仍待认领的有效邀请。
// Job.recruitment 仅有权限时返回。确认后专属组长调用 claim，已有组传 groupId，新建组传空字符串。
// 认领后 plan 必须覆盖且仅包含已确认名单，分工和报酬仍需另行逐人确认。
