import type {TypingDeck,TypingFinish,TypingResult,TypingRound,TypingScore} from '../../../../packages/contracts/typing'

export function freeRound(deck:TypingDeck,source:string):TypingRound{
  const words=source.trim().split(/\r?\n/).map(line=>{
    // CET-4 includes phrases, so spaces belong to the term.
    const sep=line.indexOf(deck==='cet4'?'\t':' ')
    return {word:line.slice(0,sep),meaning:line.slice(sep+1)}
  }).filter(term=>/[a-z]/i.test(term.word))
  for(let i=words.length-1;i>0;i--){
    const other=Math.floor(Math.random()*(i+1))
    const term=words[i]
    words[i]=words[other]
    words[other]=term
  }
  return {id:'offline',words:words.slice(0,1200)}
}

// Offline rounds have no server-issued ID. Their best score stays on this
// device and is never eligible for the leaderboard or spaced review.
export function freeResult({correct,errors,words}:TypingFinish,best?:TypingScore):TypingResult{
  const wpm=correct/5, accuracy=Math.round(correct*1000/Math.max(1,correct+errors))/10
  const score={name:'本机',wpm,accuracy,points:correct+words*5,correct,errors,words,rank:0,mine:true}
  const newBest=correct>0&&(!best||wpm>best.wpm||wpm===best.wpm&&accuracy>best.accuracy)
  return {score,newBest,best:newBest?score:best,leaders:[]}
}
