import assert from 'node:assert/strict'
import test from 'node:test'
import {hasChecks, assess, summary, completedCount, canSubmit, readingState, sourceHint, replayCase, checkTarget, pendingAction} from '../src/assessment.ts'
import {evaluationLabel} from '../src/model.ts'

const item = {id:'book', evaluation:'auto', rule:{cases:[{caseId:'a'},{caseId:'b'}]}, taskVersion:2, ruleVersion:3}
const check = {...item,worktreeDigest:'a'.repeat(64),result:[{caseId:'a',status:'passed'},{caseId:'b',status:'passed'}]}
const fail = {...check,result:[check.result[0],{caseId:'b',status:'assertion_failed'}]}
test('local practice needs a bound pass but never a submission, including ZIP and browser rules',()=>{
  for(const extra of [{type:'file',kind:'zip',path:'a.zip',entry:'a.txt',restored:'out'},{type:'browser'}]){
    const local={...item,evaluation:'local',rule:{cases:[{caseId:'a',...extra},{caseId:'b'}]}}
    assert.match(evaluationLabel(local),/本地实操/)
    assert.equal(sourceHint(local),'')
    assert.equal(canSubmit(local,[check]),false)
    assert.equal(assess(local,[{...check,worktreeDigest:''}]).state,'unbound')
    assert.equal(assess(local,[fail,check]).state,'failed')
    assert.equal(assess(local,[check]).state,'passed')
    assert.equal(summary(local,[check]).worktreeDigest,check.worktreeDigest)
    assert.equal(summary(local,[check],{checkedDirectory:'a',projectDir:'b'}),undefined)
  }
})
test('current local reports wait for sync and ignore retired submission drafts',()=>{
  const local={...item,evaluation:'local'}
  const latestCheck={taskVersion:2,ruleVersion:3,passed:true,createdAt:'2026-01-02'}
  assert.equal(pendingAction(local,{pending:true}),undefined)
  assert.equal(pendingAction(local,{pending:true,latestCheck}),'待同步')
  assert.equal(pendingAction(local,{latestCheck:{...latestCheck,passed:false}}),'需要修改')
  assert.equal(pendingAction(local,{latestCheck:{...latestCheck,ruleVersion:2}}),undefined)
  assert.equal(pendingAction(local,{latestCheck:{...latestCheck,taskVersion:1}}),undefined)
  assert.equal(pendingAction(item,{latestCheck}),'待提交')
  assert.equal(pendingAction(item,{latestCheck,pending:true}),'待重试')
  assert.equal(pendingAction(item,{latestCheck},{createdAt:'2026-01-03'}),undefined)
})
test('ZIP assignments use the project folder and the paths from their published rule',()=>{
  const archive={caseId:'a',type:'file',kind:'zip',path:'workshop.zip',entry:'exercise.txt',restored:'restored',text:'归档练习'}
  const assignment={...item,kind:'file',directory:'archive-exercise',rule:{cases:[archive]}}
  const hint=sourceHint(assignment)
  for(const part of ['archive-exercise','workshop.zip','restored/exercise.txt','GitHub'])assert.ok(hint.includes(part))
  assert.doesNotMatch(hint,/verify\.md/)
  assert.equal(checkTarget(assignment,{projectDir:'/demo/lesson',target:'workshop.zip'}),'/demo/lesson')
  assert.equal(replayCase(assignment),undefined)
  assert.equal(canSubmit(assignment,[]),false)
  assert.equal(canSubmit(assignment,[{...check,result:[check.result[0]]}]),true)
  const custom={...archive,path:'zip/lesson.zip',entry:'a.txt',restored:'new'}
  const mixed=sourceHint({...assignment,rule:{cases:[custom,{caseId:'b',type:'browser'}]}})
  for(const part of ['zip/lesson.zip','new/a.txt','index.html'])assert.ok(mixed.includes(part))
})
test('no local verdict for empty rules or results',()=>{
  for (const rule of [undefined,{}, {cases:[]}]) {
    const manual={...item,rule,evaluation:'manual'}
    assert.equal(hasChecks(manual),false)
    assert.equal(assess(manual,[{...check,result:[]}]).state,'manual')
    assert.equal(canSubmit(manual,[]),true)
    assert.equal(canSubmit({...manual,evaluation:'auto'},[]),false)
  }
})
test('only the latest complete report of the current version counts',()=>{
  assert.equal(assess(item,[check,fail]).state,'passed')
  for(const other of [fail,{...check,result:[]},{...check,result:[check.result[1]]},
    {...check,result:[check.result[0],check.result[0]]},{...check,result:[check.result[0],{caseId:'other',status:'passed'}]}]){
    assert.equal(canSubmit(item,[other,check]),false)
  }
  assert.equal(assess(item,[{...check,taskVersion:1}]).state,'waiting')
  assert.equal(assess(item,[{...check,ruleVersion:1}]).state,'waiting')
  assert.equal(canSubmit(item,[check],{checkedTarget:'old',projectDir:'new'}),false)
  assert.equal(canSubmit(item,[check],{checkedTarget:'new',projectDir:'new'}),true)
})
test('send all case IDs without logs for 30, 31 and 40 cases',()=>{
  for(const n of [30,31,40]){
    const cases=Array.from({length:n},(_,i)=>({caseId:'test-'+i}))
    const results=cases.map(c=>({...c,status:'passed',message:'private path'}))
    const report=summary({...item,rule:{cases}},[{...check,result:results}])
    assert.equal(report.results.length,n)
    assert.equal(report.results[0].message,undefined)
  }
})
test('count stable task IDs, not revisions, projects or unpublished work',()=>{
  assert.equal(completedCount([item],[{taskId:'book'},{taskId:'book'},{taskId:'other'}]),1)
})
test('reading progress is scoped to a revision and merges across devices',()=>{
  const courses=[{id:'one'},{id:'two'}]
  const a={taskVersion:2,courseId:'two',read:['one']}
  assert.deepEqual(readingState(2,courses,a,{...a,read:['two']}),{taskVersion:2,courseId:'two',read:['one','two']})
  assert.deepEqual(readingState(3,courses,a),{taskVersion:3,courseId:'one',read:[]})
})

test('automatic and mixed submissions require a bound run, superseded projects and legacy checks cannot submit',()=>{
  for(const evaluation of ['auto','manual']){
    const task={...item,evaluation}
    assert.equal(canSubmit(task,[]),false)
    assert.equal(canSubmit(task,[{...check,worktreeDigest:undefined}]),false)
    assert.equal(canSubmit(task,[{...check,worktreeDigest:'bad'}]),false)
    assert.equal(canSubmit(task,[fail,check]),false)
    assert.equal(canSubmit(task,[check],{checkedDirectory:'old',projectDir:'new'}),false)
    assert.equal(canSubmit(task,[check]),true)
    assert.equal(summary(task,[check]).worktreeDigest,check.worktreeDigest)
  }
  assert.equal(canSubmit({...item,evaluation:'rating'},[]),true)
})
