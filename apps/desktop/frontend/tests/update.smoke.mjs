// Run after npm run build. Everything, including the desktop bridge, is local
// fixture data. This test cannot download, install or open a real package.
import assert from 'node:assert/strict'
import {createRequire} from 'node:module'
import {readFile} from 'node:fs/promises'
import {join} from 'node:path'
import {fileURLToPath} from 'node:url'
const {chromium}=createRequire(new URL('../../../../packages/test-runner/package.json',import.meta.url))('playwright')
const dist=fileURLToPath(new URL('../dist/',import.meta.url))
const catalog={toVersion:10,upserts:JSON.parse(await readFile(join(dist,'preview.json')))}
const base={enabled:true,current:'0.3.1',platform:'windows-x64',status:'idle'}
const offer={...base,status:'available',version:'0.3.2',size:256*1048576,notes:'优化离线练习，修复课程视频加载问题。'}
const errors=[]
const browser=await chromium.launch()
const button=(p,name)=>p.getByRole('button',{name,exact:true})
const shot=async(p,name)=>{if(process.env.ALLSTACK_SMOKE_OUT)await p.screenshot({path:join(process.env.ALLSTACK_SMOKE_OUT,name+'.png')})}
async function open({offline=false,enabled=true,signedIn=false,waitForCheck}={}){
  const p=await browser.newPage({viewport:{width:900,height:660}})
  p.setDefaultTimeout(4500)
  const calls=[]
  const me={id:offline||!signedIn?'offline':'user',role:signedIn?'student':'guest',offline:offline||!signedIn,modeOffline:offline}
  let state={...base,enabled}
  let reply=offer
  p.on('pageerror',err=>errors.push(err.message))
  await p.route('**/*',async route=>{
    const req=route.request(),path=new URL(req.url()).pathname
    if(path!=='/_apprentice'){
      if(!/^\/(assets\/[\w.-]+)?$/.test(path))return route.abort()
      return route.fulfill({path:join(dist,path==='/'?'index.html':path)})
    }
    const {action,path:api}=req.postDataJSON()
    calls.push(action)
    if(action==='checkUpdate'){
      if(waitForCheck)await waitForCheck
      state=reply
    }
    if(action==='installUpdate')state={...offer,status:'downloading',received:offer.size/4}
    if(action==='cancelUpdate')state=offer
    const json=action==='updateStatus'||action.endsWith('Update')?state:
      action==='catalog'||action==='sync'?catalog:action==='offlineMe'||api==='/api/me'?me:
      action==='serverSettings'?{locked:true,offline}:action==='cloud'?{items:[]}:[]
    await route.fulfill({json})
  })
  await p.goto('https://updater.test/')
  await p.locator('.auth-page,.learning-map').first().waitFor()
  return {p,calls,dialog:p.getByRole('dialog'),respond:value=>{state=value},offer:value=>{reply=value}}
}
try{
  {
    const {p,calls,dialog}=await open()
    await dialog.getByText('发现新版本').waitFor()
    assert.match(await dialog.innerText(),/0\.3\.1.*256\.0 MB/)
    await p.locator('.auth-art img').evaluate(image=>image.decode())
    await shot(p,'update-offer')
    await button(dialog,'更新并重启').click()
    await dialog.getByText('25%').waitFor()
    await shot(p,'update-download')
    await button(dialog,'取消下载').click()
    await dialog.waitFor({state:'hidden'})
    assert.equal(calls.filter(x=>x==='installUpdate').length,1)
    await p.close()
  }
  {
    const {p,calls,dialog,respond,offer:next}=await open({signedIn:true})
    await button(dialog,'稍后再说').click()
    await button(p,'账号与设置').click()
    assert.equal(calls.filter(x=>x==='checkUpdate').length,1)
    next({...base,status:'latest'})
    await button(p,'检查更新').click()
    await p.getByText('学习器已是最新版本。').waitFor()
    next(offer)
    await button(p,'检查更新').click()
    await button(dialog,'更新并重启').click()
    await dialog.getByText('25%').waitFor()
    respond({...offer,status:'error',message:'无法验证此更新包。'})
    await dialog.getByText('无法验证此更新包。').waitFor()
    await button(dialog,'前往官网下载').waitFor()
    await button(dialog,'重新检查').click()
    await button(dialog,'更新并重启').click()
    await dialog.getByText('25%').waitFor()
    respond({...offer,status:'installing'})
    await dialog.getByText('正在安装更新').waitFor()
    await p.keyboard.press('Escape')
    assert.ok(await dialog.isVisible())
    assert.equal(await button(dialog,'取消下载').count(),0)
    await p.close()
  }
  for(const enabled of [true,false]){
    const {p,calls}=await open({enabled,offline:enabled,signedIn:true})
    await button(p,'账号与设置').click()
    await p.getByRole('switch').waitFor()
    assert.equal(calls.includes('checkUpdate'),false)
    if(enabled)assert.equal(await button(p,'检查更新').isEnabled(),false)
    else assert.equal(await button(p,'检查更新').count(),0)
    await p.close()
  }
  {
    let release
    const waitForCheck=new Promise(resolve=>{release=resolve})
    const {p,dialog}=await open({waitForCheck})
    const name=p.getByLabel('用户名')
    await name.fill('student')
    const response=p.waitForResponse(r=>r.request().postDataJSON()?.action==='checkUpdate')
    release()
    await response
    await p.keyboard.press('a')
    assert.equal(await name.inputValue(),'studenta')
    assert.equal(await dialog.count(),0)
    await p.close()
  }
  assert.deepEqual(errors,[])
  console.log('更新提示、推迟、手动检查、进度、取消、重试、重启、禁用、离线与登录输入保护通过')
}finally{await browser.close()}
