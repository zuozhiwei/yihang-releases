import test from 'node:test'
import assert from 'node:assert/strict'
import {chapters,chapterAwards,isMicro,passedVersion,resumeIndex,stageGroups} from '../src/learningRoute.ts'
import {canSubmit} from '../src/assessment.ts'

const exercise={id:'one',kind:'micro',evaluation:'micro',stageId:'computer',taskVersion:2}
const final={id:'final',kind:'file',evaluation:'auto',stageId:'computer',taskVersion:3}
const second={...exercise,id:'two'}
const other={...exercise,id:'other',stageId:'web'}

test('class assignments and badges follow stage order even when task numbering restarts',()=>{
  const stages=[{id:'web',order:2},{id:'computer',order:1}]
  const tasks=[{...other,order:1},{...final,order:2,evaluation:'local'},{...exercise,order:1}]
  const groups=stageGroups({upserts:{stages,tasks}})
  assert.deepEqual(groups.map(g=>g.stage.id),['computer','web'])
  assert.deepEqual(groups.map(g=>g.items.map(t=>t.id)),[['one','final'],['other']])
  assert.ok(chapterAwards(groups.flatMap(g=>g.items),{completion:tasks.map(t=>({taskId:t.id,taskVersion:t.taskVersion}))})[0].awarded)
})

test('resume first attempts, review missed questions, restart successful runs',()=>{
  assert.equal(resumeIndex({completed:false,nextIndex:2},3),2)
  assert.equal(resumeIndex({completed:true,nextIndex:3,retryIndex:1},3),1)
  assert.equal(resumeIndex({completed:true,nextIndex:3,retryIndex:0},3),0)
  assert.equal(resumeIndex({completed:true,nextIndex:3,retryIndex:9},3),0)
  assert.equal(resumeIndex({completed:true,nextIndex:3},3),0)
})

test('group by the next challenge and keep unfinished chapters selectable',()=>{
  assert.ok(isMicro(exercise))
  assert.ok(!canSubmit(exercise,[]))
  assert.deepEqual(chapters([final]),[{items:[final]}])
  assert.deepEqual(chapters([exercise,final,second]),[{items:[exercise,final],challenge:final},{items:[second]}])
  assert.deepEqual(chapterAwards([exercise,{...final,stageId:'web'}]),[])
})

test('a chapter badge needs every current exercise plus the challenge in this stage',()=>{
  const items=[exercise,other,second,final]
  const learner={completion:[{taskId:'one',taskVersion:1},{taskId:'two',taskVersion:2},{taskId:'final',taskVersion:3}]}
  assert.ok(!passedVersion(learner,exercise))
  const partial=chapterAwards(items,learner)
  assert.equal(partial.length,1)
  assert.equal(partial[0].total,3)
  assert.equal(partial[0].passed,2)
  assert.equal(partial[0].awarded,false)
  learner.completion.push({taskId:'one',taskVersion:2})
  const full=chapterAwards(items,learner)
  assert.equal(full[0].passed,3)
  assert.equal(full[0].awarded,true)
})
