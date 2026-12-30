// tasks 中 kind 和 evaluation 均为 micro。1-6 题，每题只检查一个动作。
// 教师编辑时答案必填。公开课程接口只返回题面和选项。桌面离线包由 Go 读取配套题库，联网后服务端重新判题。
export type MicroQuestion={
  type:'choice'|'fill'
  prompt:string // 必填，最多 300 字
  snippet?:string // 可选代码或示例，最多 1000 字
  options?:string[] // 单选 2-5 项，各 1-200 字，去掉两端空白后不能重复
  answers?:string[] // 单选 1 个选项原文，填空 1-6 个可接受文本，均去掉两端空白再精确比较，区分大小写，最多 200 字
  hint?:string // 教师必填，答错时显示，最多 300 字
  explanation?:string // 教师必填，答对后显示，最多 500 字
}
// 关卡 Record.quiz?: MicroQuestion[]，xp 0..1000，tutorialXp 为0或省略。
// GET /api/me 附带 practice，包含游客。每日及连学按北京时间的首次完成学习关卡计算，目标每天3关。
export type PracticeStats={
  today:number;streak:number;retryTaskIds:string[]
}
// GET /api/micro/{id} -> MicroState，nextIndex 从0开始，全部答对后为题数，已完成允许从第0题开始复练。
// 已通过后复练出错时，GET 附带首道尚未纠正的题号。仍可选择从头练习。
export type MicroState={taskVersion:number;nextIndex:number;completed:boolean;retryIndex?:number}
// POST /api/micro/{id}/answer -> MicroResult，答案为选项原文或填空文本
export type MicroAnswer={taskVersion:number;questionIndex:number;answer:string}
export type MicroResult=MicroState & {
  correct:boolean;feedback:string;awardedXp:number;firstCompletion:boolean
  practice:PracticeStats
}
