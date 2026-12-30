import test from 'node:test'
import assert from 'node:assert/strict'
import {readFileSync} from 'node:fs'
import {passedVersion,recordPractice} from '../src/learningRoute.ts'
import {freeResult,freeRound} from '../src/offlineTyping.ts'

const item={id:'one',kind:'micro',taskVersion:2}
const result={taskVersion:2,completed:true,awardedXp:5,practice:{today:1,streak:1,retryTaskIds:[]}}
test('local answers, retries and completions can change the map but never grant XP',()=>{
  const me={xp:14,completion:[{taskId:'one',taskVersion:1}]}
  recordPractice(me,item,{...result,offline:true,completed:false,practice:{...result.practice,retryTaskIds:['one']}})
  assert.equal(me.xp,14)
  assert.ok(me.offline)
  assert.deepEqual(me.practice.retryTaskIds,['one'])
  assert.equal(passedVersion(me,item),false)
  for(let i=0;i<2;i++)recordPractice(me,item,{...result,offline:true})
  assert.deepEqual(me.practice.retryTaskIds,[])
  assert.equal(me.progress.length,1)
  assert.equal(me.completion.length,1)
  assert.ok(passedVersion(me,item))
  assert.equal(me.xp,14)
})

test('only current-version server responses can advance XP',()=>{
  const me={xp:10}
  recordPractice(me,item,{...result,taskVersion:1})
  assert.deepEqual(me,{xp:10})
  recordPractice(me,item,result)
  assert.equal(me.xp,15)
  assert.ok(passedVersion(me,item))
})

test('both local typing decks preserve phrases and definitions and start free rounds',()=>{
  assert.deepEqual(freeRound('cet4','ice cream\t冰淇淋').words,[{word:'ice cream',meaning:'冰淇淋'}])
  assert.deepEqual(freeRound('code','access 访问资源 或成员').words,[{word:'access',meaning:'访问资源 或成员'}])
  for(const deck of ['cet4','code']){
    const source=readFileSync(new URL('../../../server/typing/'+deck+'.txt',import.meta.url),'utf8')
    const {id,words}=freeRound(deck,source)
    assert.equal(id,'offline')
    assert.equal(words.length,Math.min(1200,source.trim().split('\n').length))
    assert.ok(words.every(term=>term.meaning&&/[a-z]/i.test(term.word)&&!term.kind))
  }
})

test('local typing best is independent of league rank and review schedules',()=>{
  const run=freeResult({correct:12,errors:2,words:3})
  assert.equal(run.best.wpm,2.4)
  assert.equal(run.best.accuracy,85.7)
  assert.equal(run.best.points,27)
  assert.equal(run.score.rank,0)
  assert.equal(run.study,undefined)
  assert.deepEqual(run.leaders,[])
  assert.ok(run.newBest)
  assert.equal(freeResult({correct:11,errors:0,words:2},run.best).best,run.best)
  assert.ok(freeResult({correct:12,errors:0,words:2},run.best).newBest)
  assert.equal(freeResult({correct:0,errors:0,words:0}).newBest,false)
})
