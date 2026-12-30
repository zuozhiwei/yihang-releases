// 独立的打字训练，所有请求都要求登录或游客凭证。GET /api/typing/{deck}
export type TypingDeck='cet4'|'code'
export type TypingScore={
  name:string;wpm:number;accuracy:number;points:number;correct:number;errors:number;words:number;rank:number;mine:boolean
}
// 四级按词表顺序学习，到期复习与新词交替。seen 仅统计完整拼过的不同词，nextReviewAt 是 Unix 毫秒。
export type TypingStudy={total:number;seen:number;due:number;nextReviewAt?:number;nextWord?:string;preview?:TypingWord}
export type TypingWord={word:string;meaning:string;kind?:'new'|'review'|'practice';position?:number} // position 为 1 基词表序号
export type TypingBoard={study?:TypingStudy;best?:TypingScore;leaders:TypingScore[]}
// POST /api/typing/{deck}/start 四级传 {study:true} 保留完整拼写，编程传 {}。收到后立刻开始 60 秒
export type TypingRound={id:string;words:TypingWord[]}
// POST /api/typing/{deck}/finish
// 正确自动进入下一字符，整词打完自动切词，无需打空格。只计算英文字母，错字不进位，大小写忽略。
// correct 含尾词已输入的正确字符，errors 为敲错的字母数。不上报具体按键。
// 速度 = correct / 5，准确率 0..100 = correct / (correct + errors) * 100，均保留1位小数
// 每完整单词 +5 分，每正确字母 +1 分。榜单按 WPM、准确率排序。rank 为 0 表示不参与排名
// missed 是出现错误的本局词下标（从 0 开始，去重，允许含尾词），不传原始输入。
export type TypingFinish={missed?:number[];id:string;correct:number;errors:number;words:number}
export type TypingResult=TypingBoard & {score:TypingScore;newBest:boolean}
