// Run through TestStudentJourney only. The Go test owns the database, keyring
// namespace, local ports and GitHub transport.
import assert from 'node:assert/strict'
import {createRequire} from 'node:module'
import {fileURLToPath} from 'node:url'
import {readFile} from 'node:fs/promises'
import {createServer} from 'node:http'
import {once} from 'node:events'
import {join} from 'node:path'
import {authenticateStudent,enterStudentMap} from './student-auth-smoke.mjs'
const require=createRequire(new URL('../packages/test-runner/package.json',import.meta.url))
const {chromium}=require('playwright')
const {SMOKE_API:api,SMOKE_DESKTOP:desktop,SMOKE_ADMIN_PASSWORD:password,ALLSTACK_SMOKE_OUT:out}=process.env
for(const origin of [api,desktop])assert.match(origin,/^http:\/\/127\.0\.0\.1:\d+$/)
const fixture=path=>fileURLToPath(new URL('../examples/acceptance/'+path,import.meta.url))
const catalog=await readFile(fixture('catalog/pass/index.html'))
const demo=createServer((req,res)=>{
  const u=new URL(req.url,'http://localhost')
  if(u.pathname==='/'){res.writeHead(200,{'content-type':'text/html; charset=utf-8'});res.end(catalog);return}
  if(u.pathname==='/api/books'){
    res.writeHead(200,{'content-type':'application/json'})
    res.end(JSON.stringify({items:u.searchParams.get('keyword')==='数据库'?[{id:1,title:'数据库入门'}]:[]}));return
  }
  res.writeHead(404);res.end()
})
demo.listen(0,'127.0.0.1')
await once(demo,'listening')
async function request(path,method='GET',body,token){
  const response=await fetch(api+'/api/'+path,{method,headers:{...(token?{Authorization:'Bearer '+token}:{}),'Content-Type':'application/json'},body:JSON.stringify(body)})
  const result=response.status===204?null:await response.json()
  assert.ok(response.ok,path+' '+response.status+' '+result?.message)
  return result
}
const browser=await chromium.launch({headless:true})
const errors=[]
const pages=[]
async function page(url){
  const p=await browser.newPage({viewport:{width:1360,height:930}})
  pages.push(p)
  p.setDefaultTimeout(8000)
  p.on('pageerror',err=>errors.push(err.message))
  await p.goto(url)
  await enterStudentMap(p)
  await p.getByText('已连接',{exact:true}).waitFor()
  return p
}
const button=(p,name)=>p.getByRole('button',{name,exact:true})
const see=(p,text)=>p.getByText(text,{exact:true}).first().waitFor()
const shot=async(p,name)=>{if(out)await p.screenshot({path:join(out,name+'.png'),fullPage:true})}
async function checkDeviceTutorial(p,name){
  const section=p.locator('.course-section')
  const body=await section.locator('.markdown').innerText()
  assert.doesNotMatch(body,/:::/)
  if(process.platform==='darwin')assert.match(body,/访达/)
  else assert.doesNotMatch(body,/访达|Finder|Shift \+ Command/)
  if(process.platform==='win32')assert.match(body,/文件资源管理器/)
  else assert.doesNotMatch(body,/Windows|文件资源管理器|记事本/)
  if(out)await section.screenshot({path:join(out,name+'.png')})
}
const auth=(p,name,action)=>authenticateStudent(p,name,password,action)
const course=async(p,id)=>{
  const task=data.tasks.find(t=>t.id===id)
  await p.locator('.stage-picker button').filter({hasText:data.stages.find(s=>s.id===task.stageId).title}).click()
  await p.locator('[data-task-id="'+id+'"]').click()
  if(['linux-project','library-integration'].includes(id))await see(p,'自动 60 分 + 人工 40 分')
  await p.locator('.trail-action').click()
  await p.locator('.lesson-content').waitFor()
}
const back=async p=>{await button(p,'返回').click();await p.locator('.trail-action').waitFor()}
const check=async(p,input,passed)=>{
  await p.locator('.submission-inputs input:not([type=checkbox])').first().fill(input)
  await button(p,'开始验收').click()
  await p.getByRole('heading',{name:passed?'本地自测通过':'本地自测需要修改'}).waitFor({timeout:22000})
  await button(p,'开始验收').waitFor({timeout:15000})
}
const data=(await request('content/sync?sinceVersion=0')).upserts
const submit=async(p,sha,status,repo='work')=>{
  await p.getByLabel('GitHub 作业链接').fill('https://github.com/camp/'+repo+'/commit/'+sha.repeat(40))
  if(await button(p,'更多选项').count())await button(p,'更多选项').click()
  await p.getByLabel('完成说明或修改说明').fill('已按要求准备目录并复查 '+sha)
  await p.getByLabel('AI 使用说明').fill('本次未使用 AI')
  const response=p.waitForResponse(r=>r.url().endsWith('/api/submissions')&&r.request().method()==='POST')
  await button(p,status!=='pending_review'?'提交并验收':'提交评审').click()
  const record=await (await response).json()
  assert.equal(record.status,status,record.message)
  await p.getByText('已按要求准备目录并复查 '+sha,{exact:true}).waitFor()
  return record
}
try{
  const web=await page(api+'/learn/')
  await shot(web,'web')
  await auth(web,'student_one','注册')
  await course(web,'file-workspace')
  await checkDeviceTutorial(web,'tutorial-web')
  const download=web.waitForEvent('download')
  await web.getByRole('link',{name:'下载工作区练习清单'}).click()
  assert.equal((await download).suggestedFilename(),'workspace-checklist.txt')
  await button(web,'标记已读，继续下一节').click()
  await see(web,'本关课程 · 已读 1 / 3')
  await see(web,'0 XP')
  await web.reload()
  await web.locator('.trail-action').click()
  await see(web,'本关课程 · 已读 1 / 3')
  const notesTitle=data.courses.find(c=>c.id==='computer-course').title
  await see(web,notesTitle)
  assert.equal(await button(web,'提交与反馈').count(),0)
  assert.equal(await web.getByLabel('GitHub 作业链接').count(),0)
  const mac=await page(desktop)
  await auth(mac,'student_one','登录')
  await course(mac,'file-workspace')
  await see(mac,'本关课程 · 已读 1 / 3')
  await see(mac,notesTitle)
  await checkDeviceTutorial(mac,'tutorial-desktop')
  await button(mac,'标记已读，继续下一节').click()
  await see(mac,'本关课程 · 已读 2 / 3')
  await mac.getByRole('button',{name:/完成本关阅读/}).click()
  await see(mac,'5 XP')
  await shot(mac,'reading')
  console.log('跨端续读、三节全部读完才发 5 XP')
  await button(mac,'本地验收').click()
  await check(mac,process.env.SMOKE_WORKDIR,true)
  await button(mac,'继续下一关').waitFor()
  await see(mac,'25 XP')
  assert.equal(await button(mac,'去提交').count(),0)
  await back(mac)
  await back(web)
  // An additional teacher-defined online exercise keeps the remote verification
  // tests independent of the local starter route.
  await course(web,'online-file-workspace')
  await course(mac,'online-file-workspace')
  await button(mac,'本地验收').click()
  await check(mac,process.env.SMOKE_WORKDIR,true)
  await back(mac)
  await course(mac,'manual-cost-review')
  await see(mac,'需要人工评审')
  assert.equal(await button(mac,'本地验收').count(),0)
  await button(mac,'提交与反馈').click()
  assert.equal(await mac.getByText('本地自测通过').count(),0)
  await shot(mac,'manual')
  await back(mac)
  await course(mac,'online-file-workspace')
  await see(mac,'待提交')
  await button(mac,'本地验收').click()
  await check(mac,fixture('files/fail/'),false)
  assert.equal(await mac.locator('.page-heading .tag').innerText(),'需要修改')
  await button(web,'提交与反馈').click()
  await see(web,'本地自测需要修改')
  assert.ok(await button(web,'提交并验收').isDisabled())
  await check(mac,process.env.SMOKE_WORKDIR,true)
  await button(web,'桌面验收').first().click()
  await button(web,'刷新验收结果').click()
  await button(web,'去提交').click()
  const link=web.getByLabel('GitHub 作业链接')
  await link.fill('1')
  assert.ok(await button(web,'提交并验收').isDisabled())
  await link.fill('https://github.com/camp/work')
  await web.getByLabel('完整提交编号（40 位 SHA）').fill('1'.repeat(40))
  assert.ok(await button(web,'提交并验收').isEnabled())
  for (const [repo,code] of [['incomplete','REMOTE_CHECK_FAILED'],['edited','WORKTREE_MISMATCH']]){
    await link.fill('https://github.com/camp/'+repo+'/commit/'+'a'.repeat(40))
    assert.equal(await web.getByLabel('完整提交编号（40 位 SHA）').count(),0)
    const pending=web.waitForResponse(r=>r.url().endsWith('/api/submissions')&&r.request().method()==='POST')
    await button(web,'提交并验收').click()
    const refused=await pending
    const result=await refused.json()
    assert.equal(refused.status(),422,JSON.stringify(result))
    assert.equal(result.code,code)
    await see(web,result.message)
    assert.ok(await link.isEditable())
    await see(web,'25 XP')
    assert.equal(await web.locator('.submission-line').count(),0)
    await shot(web,repo)
  }
  console.log('远端缺少笔记、同名文件内容不一致均被拒绝，不发 XP，允许原地更正')
  const work=await submit(web,'a','passed')
  assert.equal(work.grade.total,100)
  assert.equal(work.selfTest.worktreeDigest,process.env.SMOKE_DIGEST)
  await see(web,'100 / 100 分')
  assert.equal(work.selfTest.results.length,3)
  assert.deepEqual(work.grade,{automatic:100,total:100})
  await shot(web,'submitted')
  console.log('无自动用例走人工，跨关卡保留状态，最近失败覆盖通过，修好后从网页提交成功')
  await back(mac)
  for(const [id,folder,valid] of [['js-form','browser',fixture('browser/pass/index.html')],['web-publish','browser',fixture('browser/pass/index.html')],['vue-catalog','catalog','http://127.0.0.1:'+demo.address().port]]){
    await course(mac,id)
    await button(mac,'本地验收').click()
    await check(mac,fixture(folder+'/static/index.html'),false)
    await shot(mac,id+'-reject')
    if(id==='vue-catalog')await mac.getByPlaceholder('选择与 GitHub 作品目录对应的本地文件夹').fill(fixture('catalog/pass/'))
    await check(mac,valid,true)
    await shot(mac,id+'-pass')
    if(id==='js-form'){
      await button(mac,'继续下一关').waitFor()
      assert.equal(await button(mac,'提交与反馈').count(),0)
    }
    if(id==='web-publish'){
      await button(mac,'提交与反馈').click()
      await mac.getByLabel('GitHub 作业链接').fill('https://github.com/camp/edited/commit/'+'d'.repeat(40))
      if(await button(mac,'更多选项').count())await button(mac,'更多选项').click()
      await mac.getByLabel('AI 使用说明').fill('本次未使用 AI')
      const submitted=()=>mac.waitForResponse(r=>{
        if(!r.url().endsWith('/_apprentice'))return false
        const op=r.request().postDataJSON()
        return op.path==='/api/submissions' && op.method==='POST'
      })
      const wrong=submitted()
      await button(mac,'提交并验收').click()
      assert.equal((await (await wrong).json()).status,'verification_pending')
      await mac.locator('.replay[data-state=failed]').getByText(/文件不一致/).waitFor({timeout:15000})
      await shot(mac,'replay-mismatch')
      if(await button(mac,'提交新版本').count())await button(mac,'提交新版本').click()
      await mac.getByLabel('GitHub 作业链接').fill('https://github.com/camp/web/commit/'+'e'.repeat(40))
      const response=submitted()
      await button(mac,'提交并验收').click()
      const pending=await (await response).json()
      assert.equal(pending.status,'verification_pending',pending.message)
      assert.equal(pending.replay.state,'queued')
      assert.equal(pending.grade,undefined)
      await shot(mac,'replay-queued')
      await mac.getByText('100 / 100 分',{exact:true}).first().waitFor({timeout:35000})
      await shot(mac,'replay-passed')
      console.log('桌面本地验收 → 固定提交 → 服务器复验 → 自动更新 100 分')
    }
    await back(mac)
    console.log(id+' 静态页面拒绝，动态正例通过')
  }
  await back(web)
  await course(mac,'archive-exercise')
  await button(mac,'本地验收').click()
  await check(mac,process.env.SMOKE_ARCHIVE_BAD,false)
  assert.equal(await mac.locator('.result .warning').count(),1)
  await shot(mac,'archive-reject')
  await course(web,'archive-exercise')
  await button(web,'桌面验收').first().click()
  await see(web,'本地自测需要修改')
  assert.equal(await button(web,'提交与反馈').count(),0)
  await check(mac,process.env.SMOKE_ARCHIVE_GOOD,true)
  await button(mac,'继续下一关').waitFor()
  await shot(mac,'archive-pass')
  await button(web,'刷新验收结果').click()
  await web.locator('.page-heading .tag').filter({hasText:'已完成'}).waitFor()
  await shot(web,'archive-completed')
  console.log('压缩包和解压件不一致时提示修改，修好后桌面验收并自动通关，网页同步进度')
  await back(mac)
  await back(web)
  for(const [id,script] of [['linux-project','check-linux.py'],['library-integration','check-loans.mjs']]){
    await course(mac,id)
    await button(mac,'本地验收').click()
    await button(mac,'复制检查脚本').waitFor()
    await button(mac,'查看脚本').click()
    assert.equal(await mac.getByLabel('检查脚本',{exact:true}).inputValue(),await readFile(fixture('../../scripts/acceptance/'+script),'utf8'))
    await mac.getByText(/剩余 40 分由评审人打分/).waitFor()
    await button(mac,'收起脚本').click()
    await shot(mac,id+'-guide')
    await back(mac)
  }
  const converted=[]
  for(const [id,folder,invalid] of [['css-layout','layout/pass/',fixture('layout/fail/')],['java-cost','replay/java-cost/',process.env.SMOKE_JAVA_BAD],['nginx-proxy','replay/nginx/',null]]){
    await course(mac,id)
    await button(mac,'本地验收').click()
    if(invalid){
      await check(mac,invalid,false)
      await shot(mac,id+'-reject')
    }
    if(id==='nginx-proxy'){
      await mac.getByPlaceholder('选择与 GitHub 作品目录对应的本地文件夹').fill(fixture(folder))
      await check(mac,'http://127.0.0.1:'+demo.address().port,false)
      await shot(mac,id+'-reject')
    }
    await check(mac,id==='nginx-proxy'?process.env.SMOKE_NGINX:fixture(folder),true)
    await shot(mac,id+'-pass')
    await back(mac)
    await course(web,id)
    if(id==='css-layout'){
      await web.locator('.page-heading .tag').filter({hasText:'已完成'}).waitFor()
      assert.equal(await button(web,'提交与反馈').count(),0)
      await back(web)
      continue
    }
    await button(web,'提交与反馈').click()
    const repo={'java-cost':'java','nginx-proxy':'nginx-proxy'}[id]
    const work=await submit(web,String(converted.length+1),'verification_pending',repo)
    assert.equal(work.grade,undefined)
    await web.getByText('100 / 100 分',{exact:true}).first().waitFor({timeout:45000})
    await web.locator('.page-heading .tag').filter({hasText:'已完成'}).waitFor()
    await shot(web,id+'-submitted')
    await back(web)
    converted.push(id)
    console.log(id+' 本地阻止错误、正确作品通过、网页提交、服务端复验后 100 分')
  }
  await course(web,'manual-cost-review')
  await button(web,'提交与反馈').click()
  const first=await submit(web,'b','pending_review','java')
  await web.getByText(/暂时没有合格的评审人/).waitFor()
  const admin=await request('auth/login','POST',{username:'owner',password})
  const teacher=await request('auth/register','POST',{username:'teacher_one',password})
  const learner=await request('auth/login','POST',{username:'student_one',password})
  // An ordinary learner can review a confirmed apprentice's work.
  await request('admin/users/'+teacher.user.id+'/xp','POST',{amount:1000,reason:'师徒评审演练',idempotencyKey:'phase1-coach-xp'},admin.token)
  await request('mentors','POST',{username:'student_one',student:true},teacher.token)
  await request('mentors/'+teacher.user.id,'PATCH',{status:'confirmed'},learner.token)
  // Neither a high XP score nor the relationship qualifies an untested reviewer.
  assert.equal((await request('reviews','GET',undefined,teacher.token)).items.length,0)
  await request('admin/users/'+teacher.user.id+'/review-tasks','PUT',{taskIds:['manual-cost-review']},admin.token)
  assert.equal((await request('reviews','GET',undefined,teacher.token)).items[0].reviewSource,'course')
  const coach=await page(api+'/learn/')
  await auth(coach,'teacher_one','登录')
  const grade=async(submission,points,feedback,decision)=>{
    assert.deepEqual(submission.grade,{automatic:0})
    await button(coach,'评审与评级').click()
    const title=data.tasks.find(t=>t.id===submission.taskId).title
    await coach.getByRole('button',{name:'student_one · '+title}).click()
    const inputs=coach.locator('.grade-card input')
    assert.equal(await inputs.count(),4)
    await coach.getByLabel('评审意见').fill(feedback)
    assert.ok(await button(coach,decision).isDisabled())
    for(let i=0;i<points.length;i++)await inputs.nth(i).fill(String(points[i]))
    await inputs.first().fill('61')
    assert.ok(await button(coach,decision).isDisabled())
    await inputs.first().fill(String(points[0]))
    const total=points.reduce((a,b)=>a+b)
    await see(coach,'合计 '+total+' / 100 分')
    await shot(coach,decision==='通过'?'score-pass':'score-revise')
    const response=coach.waitForResponse(r=>r.url().endsWith('/api/submissions/'+submission.id+'/review'))
    await button(coach,decision).click()
    const review=await (await response).json()
    assert.equal(review.grade?.total,total,JSON.stringify(review))
    await see(coach,'已发送作业评分和评审意见。')
    await button(coach,'学习地图').click()
  }
  await grade(first,[32,12,2,6],'请补充第 7 天和第 8 天的测试记录','要求修改')
  await button(web,'提交与反馈').click()
  await web.getByText(/评审意见：请补充第 7 天和第 8 天的测试记录/).waitFor()
  await see(web,'52 / 100 分')
  const revised=await submit(web,'c','pending_review','java')
  await grade(revised,[58,19,9,9],'复核通过','通过')
  await button(web,'提交与反馈').click()
  await web.getByText(/评审意见：复核通过/).waitFor()
  await see(web,'95 / 100 分')
  await shot(web,'review')
  const me=await request('me','GET',undefined,learner.token)
  const earned=[...converted,'archive-exercise','file-workspace','online-file-workspace','manual-cost-review','css-layout','js-form','web-publish']
  for(const id of earned)assert.equal(me.completion.filter(x=>x.taskId===id).length,1)
  const submitted=(await request('submissions','GET',undefined,learner.token)).items
  assert(!submitted.some(s=>data.tasks.find(t=>t.id===s.taskId)?.evaluation==='local'))
  assert.equal(me.xp,5+data.tasks.filter(t=>earned.includes(t.id)).reduce((n,t)=>n+t.xp,0))
  console.log('无评审人提示、未通关的师父不可批改、指定课程评审人、退回、修改重交、复核通过与首次 XP')
  const adminPage=await browser.newPage({viewport:{width:1380,height:980}})
  adminPage.setDefaultTimeout(8000)
  adminPage.on('pageerror',err=>errors.push(err.message))
  await adminPage.goto(api)
  assert.equal(await adminPage.locator('a[href="/learn/"]').count(),1)
  await adminPage.locator('[name="username"]').fill('owner')
  await adminPage.locator('[name="password"]').fill(password)
  await button(adminPage,'显示密码').click()
  assert.equal(await adminPage.locator('[name="password"]').getAttribute('type'),'text')
  await button(adminPage,'隐藏密码').click()
  await adminPage.locator('[name="password"]').press('Enter')
  await adminPage.locator('[data-section="catalog"]').waitFor()
  await adminPage.reload()
  await adminPage.locator('[data-section="catalog"]').waitFor()
  for(const p of [web,mac,adminPage]){
    await p.route('https://player.bilibili.com/**',r=>r.fulfill({contentType:'text/html',body:'<p>播放器</p>'}))
  }
  for(const id of ['computer','file-workspace','file-workspace-lesson']){
    await adminPage.locator('[data-action="select-entity"][data-id="'+id+'"]').click()
    if(id!=='file-workspace-lesson')await adminPage.locator('[data-action="catalog-drill"]').click()
  }
  const markdown=adminPage.locator('[name="markdown"]')
  const platform=adminPage.locator('select[name="previewPlatform"]')
  const preview=adminPage.locator('#markdown-preview')
  await platform.selectOption('macos')
  await button(adminPage,'预览正文').click()
  assert.match(await preview.innerText(),/访达/)
  assert.doesNotMatch(await preview.innerText(),/Windows|资源管理器|:::/)
  if(out)await preview.screenshot({path:join(out,'tutorial-macos.png')})
  await platform.selectOption('windows')
  assert.match(await preview.innerText(),/文件资源管理器/)
  assert.doesNotMatch(await preview.innerText(),/访达|Finder|Command|:::/)
  if(out)await preview.screenshot({path:join(out,'tutorial-windows.png')})
  await button(adminPage,'收起预览').click()
  console.log('课程预览按设备显示单一操作路径')
  const phrase='今日新增练习：记录一次修改。'
  await markdown.fill(await markdown.inputValue()+'\n\n'+phrase)
  const videoTitle='整理文件示范'
  if(out)await adminPage.locator('[data-video-editor]').screenshot({path:join(out,'course-video-field.png')})
  await adminPage.locator('[name="videoSource"]').fill('<iframe src="//player.bilibili.com/player.html?bvid=BV1ab4y1C7xD&amp;cid=125&amp;p=2&amp;autoplay=1" onload="alert(1)"></iframe>')
  await adminPage.locator('[name="videoTitle"]').fill(videoTitle)
  await button(adminPage,'预览视频').click()
  const videoSelector='.course-video iframe[title="'+videoTitle+'"]'
  const frame=adminPage.locator('#video-preview '+videoSelector)
  const src=await frame.getAttribute('src')
  const player=new URL(src)
  assert.equal(player.origin,'https://player.bilibili.com')
  assert.equal(player.searchParams.get('p'),'2')
  assert.equal(player.searchParams.get('cid'),'125')
  assert.equal(player.searchParams.get('autoplay'),'0')
  assert.equal(await frame.getAttribute('onload'),null)
  const saved=adminPage.waitForResponse(r=>r.request().method()==='PUT'&&r.url().includes('/api/admin/drafts/courses/'))
  await button(adminPage,'保存草稿').click()
  assert.ok((await saved).ok())
  assert.ok(!(await request('content/sync?sinceVersion=0')).upserts.courses.some(c=>c.markdown.includes(phrase)))
  await adminPage.locator('[data-section="publish"]').click()
  await button(adminPage,'正式发布').waitFor()
  await shot(adminPage,'publish')
  const release=adminPage.waitForResponse(r=>r.url().endsWith('/api/admin/publish'))
  await button(adminPage,'正式发布').click()
  const batch=await (await release).json()
  async function syncMap(p,v){
    await p.getByRole('button',{name:/同步课程/}).click()
    await p.getByRole('button',{name:new RegExp('v'+v+'$')}).waitFor()
  }
  await back(web)
  for(const p of [web,mac]){
    await syncMap(p,batch.toVersion)
    await course(p,'file-workspace')
    await see(p,phrase)
    assert.equal(await p.locator(videoSelector).getAttribute('src'),src)
    await button(p,p===web?'桌面验收':'本地验收').first().click()
    await see(p,'当前版本和目标尚未验收')
    assert.equal(await button(p,'提交与反馈').count(),0)
    await back(p)
  }
  console.log('管理员刷新恢复、B 站分 P 预览、编辑草稿、正式发布、网页和客户端视频同步，验收随版本失效')
  for(const n of [30,31,40]){
    const base=data.tasks.find(t=>t.id==='online-file-workspace')
    const record={...base,rule:{cases:Array.from({length:n},(_,i)=>({...base.rule.cases[i===n-1?2:0],caseId:'case-'+i}))}}
    await request('admin/drafts/tasks/'+record.id,'PUT',record,admin.token)
    const {toVersion}=await request('admin/publish','POST',{},admin.token)
    await syncMap(mac,toVersion)
    await course(mac,base.id)
    await button(mac,'本地验收').click()
    if(n===40){
      await check(mac,fixture('files/fail/'),false)
      assert.equal(await mac.locator('.result .warning').count(),1)
      await button(mac,'提交与反馈').click()
      assert.ok(await button(mac,'提交并验收').isDisabled())
      await button(mac,'本地验收').click()
    }
    await check(mac,process.env.SMOKE_WORKDIR,true)
    assert.equal(await mac.locator('.result').count(),n)
    await button(mac,'去提交').click()
    await mac.getByLabel('GitHub 作业链接').fill('https://github.com/camp/work/commit/'+({30:'d',31:'e',40:'f'})[n].repeat(40))
    await button(mac,'更多选项').click()
    await mac.getByLabel('完成说明或修改说明').fill('核对全部用例 '+n)
    await mac.getByLabel('AI 使用说明').fill('未使用 AI')
    await button(mac,'提交并验收').click()
    await see(mac,'核对全部用例 '+n)
    const entries=await request('submissions?taskId=online-file-workspace','GET',undefined,learner.token)
    assert.equal(entries.items[0].selfTest.results.length,n)
    assert.equal(entries.items[0].status,'passed')
    await back(mac)
  }
  console.log('30、31、40 条用例在桌面实际验收并完整提交，失败时阻止新提交')
  if(process.env.ALLSTACK_SMOKE_REPLAY==='1'){
    await adminPage.locator('[data-section=growth]').click()
    await adminPage.locator('[data-action=growth-open][data-id="'+learner.user.id+'"]').click()
    const history=adminPage.locator('.growth-replays')
    await history.getByText('复验通过',{exact:true}).first().waitFor()
    await history.getByText(/文件不一致/).first().waitFor()
    assert.equal(await history.locator('.growth-result').count(),2+converted.length)
    await history.locator('summary').first().click()
    if(out)await history.screenshot({path:join(out,'replay-admin.png')})
    console.log('管理员成长档案显示多次提交、版本不一致原因与通过用例')
  }
  await adminPage.locator('[data-action="logout"]').click()
  await button(adminPage,'登录').waitFor()
  await adminPage.reload()
  await button(adminPage,'登录').waitFor()
  assert.deepEqual(errors,[])
} catch(e){
  for(const [i,p] of pages.entries()){
    console.error(i,(await p.locator('body').innerText()).slice(-610))
    await shot(p,'error-'+i)
  }
  console.error(errors)
  throw e
}finally{await browser.close();demo.close()}
