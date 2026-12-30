import assert from 'node:assert/strict'
import test from 'node:test'
import {assess,canSubmit,checksBorrowSQL,checkTarget,localCheckInput,needsEvidence,sourceHint,summary,usesMySQL} from '../src/assessment.ts'
import {retryLabel,studentMySQL,workLabel} from '../src/model.ts'
import {mayRetry,pollReplay,replayInProgress} from '../src/replay.ts'

const task=(type,id='exercise',caseId='one')=>({id,taskVersion:1,ruleVersion:3,evaluation:'rating',rule:{cases:[{caseId,type}]}})
const report={taskVersion:1,ruleVersion:3,result:[{caseId:'one',status:'passed'}]}
test('rating with browser/API/DB checks requires a matching local run with evidence',()=>{
  for(const type of ['browser','http','database']){
    const item=task(type)
    assert.equal(needsEvidence(item),true)
    assert.equal(canSubmit(item,[]),false)
    assert.equal(assess(item,[report]).state,'unbound')
    assert.equal(canSubmit(item,[report]),false)
    const check={...report,worktreeDigest:'b'.repeat(64)}
    assert.equal(canSubmit(item,[check]),true)
    assert.equal(canSubmit(item,[check],{projectDir:'new',checkedDirectory:'old'}),false)
    assert.equal(canSubmit(item,[{...check,ruleVersion:1}]),false)
  }
  assert.equal(canSubmit(task('file'),[]),true)
  assert.equal(canSubmit({...task('file'),rule:undefined},[]),true)
})

test('submission instructions correspond to the executable artifacts',()=>{
  assert.match(sourceHint(task('browser')),/index\.html/)
  assert.match(sourceHint(task('browser','vue-catalog')),/\.vue/)
  assert.match(sourceHint(task('http')),/8080/)
  assert.match(sourceHint(task('http','nginx-proxy')),/nginx\.conf/)
  assert.match(sourceHint(task('database')),/schema\.sql/)
  assert.doesNotMatch(sourceHint(task('database')),/queries\.sql/)
  assert.match(sourceHint(task('database','sqlite-catalog','borrowable')),/queries\.sql/)
  const mysql=task('database','mysql-borrows','loan-summary')
  mysql.rule.cases[0].driver='mysql'
  assert.equal(checksBorrowSQL(mysql),true)
  assert.match(sourceHint(mysql),/静态检查 SQL/)
  assert.match(sourceHint(mysql),/queries\.sql/)
  assert.doesNotMatch(sourceHint(mysql),/books\.db|重建|隔离|Docker/i)
  assert.equal(sourceHint(task('file')),'')
})

const entry=(state,status='verification_pending')=>({id:'task-one',status,replay:{state}})
test('only unavailable or legacy unverified submissions can be retried',()=>{
  for(const state of ['queued','running']){
    const work=entry(state)
    assert.equal(replayInProgress(work),true)
    assert.equal(mayRetry(work),false)
    assert.match(workLabel(work),/复验/)
  }
  assert.equal(mayRetry(entry('unavailable')),true)
  assert.equal(mayRetry({status:'verification_pending'}),true)
  assert.equal(mayRetry(entry('failed','changes_requested')),false)
  assert.equal(mayRetry(entry('passed','passed')),false)
  assert.equal(workLabel(entry('passed','pending_review')),'待评审')
  assert.equal(workLabel(entry('passed','rating_pending')),'待申请评级')
  assert.equal(workLabel(entry('failed','changes_requested')),'待修改')
})

test('polling runs one request at a time and stops on server decisions',async t=>{
  t.mock.timers.enable({apis:['setTimeout']})
  for(const result of [entry('failed','changes_requested'),entry('passed','passed'),entry('unavailable')]){
    const seen=[]
    let calls=0
    const stop=pollReplay('task-one',async()=>++calls===1?entry('running'):result,
      work=>seen.push(work),()=>assert.fail('unexpected timeout'))
    t.mock.timers.tick(1500)
    t.mock.timers.tick(6000)
    assert.equal(calls,1)
    await Promise.resolve()
    t.mock.timers.tick(3000)
    await Promise.resolve()
    t.mock.timers.tick(250_000)
    assert.deepEqual(seen,[entry('running'),result])
    assert.equal(calls,2)
    stop()
  }
})
test('leaving the page or reaching a deadline aborts pending IO and ignores late results',async t=>{
  t.mock.timers.enable({apis:['setTimeout']})
  for(const timeout of [false,true]){
    let signal,finish
    let expired=false
    const stop=pollReplay('task-one',s=>new Promise(resolve=>{signal=s;finish=resolve}),
      ()=>assert.fail('stale response updated the page'),()=>{expired=true})
    t.mock.timers.tick(1500)
    if(timeout)t.mock.timers.tick(240_000)
    else stop()
    assert.equal(signal.aborted,true)
    finish(entry('passed','passed'))
    await Promise.resolve()
    t.mock.timers.tick(250_000)
    assert.equal(expired,timeout)
  }
})

test('student MySQL mode follows actual rule cases, not the form default',()=>{
  for(const type of ['database','browser','http']){
    const old={...task(type),databaseDriver:'mysql'}
    assert.equal(usesMySQL(old),false)
    assert.equal('databaseDSN' in localCheckInput(old,{},false,{value:'ignored'}),false)
    assert.equal(studentMySQL({...entry('running'),snapshot:old}),false)
  }
  const lesson=task('database')
  lesson.rule.cases[0].driver='mysql'
  assert.equal(usesMySQL(lesson),true)
  assert.equal(checksBorrowSQL(lesson),false)
  assert.match(sourceHint(lesson),/文件摘要/)
  assert.doesNotMatch(sourceHint(lesson),/重建|隔离|Docker|静态|queries\.sql|schema\.sql/i)
})

test('MySQL connection is read once and never included in the draft, saved target or cloud report',()=>{
  const lesson={...task('database'),kind:'database'}
  lesson.rule.cases[0].driver='mysql'
  const secret='reader:local-only@tcp(127.0.0.1:3306)/practice'
  const draft={projectDir:'/exercise'}
  const input={value:secret}
  assert.deepEqual(localCheckInput(lesson,draft,true,input),{projectDir:'/exercise',databaseDSN:secret})
  assert.equal(input.value,'')
  assert.throws(()=>localCheckInput(lesson,draft,false,input),/本机 MySQL/)
  assert.deepEqual(draft,{projectDir:'/exercise'})
  assert.equal(checkTarget(lesson,draft),'')
  const reportWithDetails={...report,worktreeDigest:'a'.repeat(64),result:[{...report.result[0],message:secret,actual:secret}]}
  const sent=summary(lesson,[reportWithDetails],draft)
  assert.equal(sent.status,'passed')
  assert.doesNotMatch(JSON.stringify(sent),/local-only|databaseDSN|practice|projectDir|tcp\(/)
})

test('student MySQL queue keeps the existing retry policy without suggesting a server database',()=>{
  for(const state of ['queued','running','unavailable']){
    const work=entry(state)
    work.replay.mode='student_mysql'
    assert.equal(studentMySQL(work),true)
    assert.equal(replayInProgress(work),state!=='unavailable')
    assert.equal(mayRetry(work),state==='unavailable')
    assert.match(workLabel(work),/SQL 核验/)
    assert.doesNotMatch(workLabel(work)+retryLabel(work),/隔离|Docker/i)
  }
  assert.equal(studentMySQL({...entry('running'),taskId:'mysql-borrows'}),true)
})
