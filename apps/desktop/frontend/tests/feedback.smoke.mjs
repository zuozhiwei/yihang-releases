// Run after npm run build. No network or live learner profile.
import assert from 'node:assert/strict'
import {createRequire} from 'node:module'
import {readFile} from 'node:fs/promises'
import {join} from 'node:path'
import {fileURLToPath} from 'node:url'
const {chromium}=createRequire(new URL('../../../../packages/test-runner/package.json',import.meta.url))('playwright')
const dist=fileURLToPath(new URL('../dist/',import.meta.url))
const catalog={toVersion:10,upserts:JSON.parse(await readFile(join(dist,'preview.json')))}
const browser=await chromium.launch()
try{
  const p=await browser.newPage({viewport:{width:900,height:690}})
  const sent=[],removed=[]
  p.setDefaultTimeout(5000)
  const button=name=>p.getByRole('button',{name,exact:true})
  const capture=async name=>{if(process.env.ALLSTACK_SMOKE_OUT) await p.screenshot({path:join(process.env.ALLSTACK_SMOKE_OUT,name+'.png')})}
  const crash={id:'a'.repeat(32),kind:'crash',category:'panic',version:'26.12.25-beta.1',area:'startup',occurredAt:'2026-12-25T02:00:00Z',platform:'windows-x64',description:'',frames:['service.go:125']}
  await p.route('**/*',async route=>{
    const req=route.request(),path=new URL(req.url()).pathname
    if(path!=='/_apprentice'){
      if(!/^\/(assets\/[\w.-]+)?$/.test(path))return route.abort()
      return route.fulfill({path:join(dist,path==='/'?'index.html':path)})
    }
    const {action,key,value}=req.postDataJSON()
    if(action==='sendFeedback')sent.push(value)
    if(action==='discardCrash')removed.push(key)
    const json=action==='catalog'||action==='sync'?catalog:action==='offlineMe'?{id:'offline',offline:true,modeOffline:false}:
      action==='feedbackStatus'?{platform:'windows-x64',reports:removed.length?[]:[crash]}:
      action==='sendFeedback'?{id:value.id}:action==='discardCrash'?true:action==='updateStatus'?{enabled:false,status:'idle'}:[]
    await route.fulfill({json})
  })
  await p.goto('https://diagnostics.test/')
  await button('查看报告').click()
  await p.getByText('service.go:125').waitFor()
  assert.equal(sent.length,0)
  await capture('feedback-crash')
  await button('稍后').click()
  assert.equal(sent.length+removed.length,0)
  await button('问题反馈').click()
  await p.locator('.issue-box textarea').fill('打开第一关后点击验收，学习器退出。')
  await button('发送反馈').click()
  await button('完成').click()
  assert.equal(sent.length,1)
  assert.equal(sent[0].kind,'crash')
  assert.deepEqual(removed,[crash.id])
  await p.evaluate(()=>{
    const error=new TypeError('/Users/private/profile password=not-reportable')
    error.stack='TypeError: never share this\n at run (https://diagnostics.test/assets/index-asDf4888.js:22:182)\n at /Users/private/profile'
    for(let i=0;i<8;i++)window.dispatchEvent(new ErrorEvent('error',{error}))
  })
  await p.reload()
  await button('查看报告').click()
  await p.getByText('index-asDf4888.js:22:182').waitFor()
  assert.equal(await p.locator('.issue-box select option').count(),2)
  assert.equal(sent.length,1)
  assert.doesNotMatch(await p.locator('.issue-box').innerText(),/private|password|reportable|Users/)
  await button('删除本机报告').click()
  await button('问题反馈').click()
  await p.locator('.issue-box textarea').fill('登录按钮一直是灰色。')
  await button('发送反馈').click()
  await button('完成').click()
  assert.equal(sent[1].kind,'manual')
  assert.equal(sent[1].area,'signin')
  assert.equal(sent.length,2)
  assert.doesNotMatch(JSON.stringify(sent),/private|password|reportable|Users/)
  console.log('崩溃提示、主动发送、延后、去重、脱敏、重启、删除和手动反馈均通过')
}finally{await browser.close()}
