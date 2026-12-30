// Run with node tests/release-upload.smoke.mjs after npm run build.
// The in-memory endpoint only accepts test data on an ephemeral loopback port.
import assert from 'node:assert/strict'
import {createRequire} from 'node:module'
import {createServer} from 'node:http'
import {readFile} from 'node:fs/promises'
import {once} from 'node:events'
const {chromium}=createRequire(new URL('../../../packages/test-runner/package.json',import.meta.url))('playwright')
const base={platform:'windows-x64',size:120000,sha256:'a'.repeat(64),createdAt:'2026-01-01T00:00:00Z'}
const signature=btoa('a'.repeat(64))
const items=[
  {...base,id:'1',version:'0.2.1',filename:'old.exe',signature:'',published:true},
  {...base,id:'2',version:'26.12.25-beta.1',filename:'beta.exe',signature},
  {...base,id:'3',version:'26.12.25-rc.1',filename:'rc.exe',signature},
]
const uploaded=[]
const server=createServer(async(req,res)=>{
  const json=value=>{res.setHeader('Content-Type','application/json');res.end(JSON.stringify(value))}
  if(req.url==='/api/auth/login')return json({token:'fixture',user:{id:'test',username:'test',role:'admin'}})
  if(req.url.startsWith('/api/admin/releases/github/')){
    const {tag}=await new Response(req).json()
    assert.equal(tag,'v26.12.30-beta.1')
    if(req.url.endsWith('/import')){
      const batch=['windows-x64','windows-x64-portable','macos-arm64','macos-x64'].map((platform,i)=>({
        ...base,id:String(40+i),github:true,platform,signature,version:tag.slice(1),filename:'app-'+i,
        url:'https://github.com/zuozhiwei/yihang-releases/releases/download/'+tag+'/app-'+i,
        notes:'测试 <script> 标签',published:false,
      }))
      items.push(...batch)
      return json({items:batch})
    }
    assert.equal(req.url,'/api/admin/releases/github/publish')
    for(const row of items) row.published=!!row.github
    return res.writeHead(204).end()
  }
  if(req.url==='/api/admin/releases'){
    if(req.method==='POST'){
      const data=await new Response(req,{headers:req.headers}).formData()
      uploaded.push(data)
      items.push({...base,...Object.fromEntries(data),id:'new',filename:data.get('file').name})
      res.statusCode=201
      return json({})
    }
    return json({items})
  }
  if(req.url.startsWith('/api/admin/'))return json({upserts:{},deletedIds:{},toVersion:0})
  const file=req.url==='/'?'index.html':req.url.slice(1)
  if(!/^(index\.html|assets\/[\w.-]+)$/.test(file))return res.writeHead(404).end()
  res.setHeader('Content-Type',file.endsWith('.js')?'text/javascript':file.endsWith('.css')?'text/css':file.endsWith('.svg')?'image/svg+xml':'text/html')
  res.end(await readFile(new URL('../dist/'+file,import.meta.url)))
})
server.listen(0,'127.0.0.1')
await once(server,'listening')
const browser=await chromium.launch()
try{
  const p=await browser.newPage({viewport:{width:1340,height:970}})
  const errors=[]
  p.on('pageerror',e=>errors.push(e.message))
  p.setDefaultTimeout(3500)
  await p.goto('http://127.0.0.1:'+server.address().port)
  await p.getByLabel('用户名').fill('test')
  await p.getByLabel('密码',{exact:true}).fill('test')
  await p.getByRole('button',{name:'登录'}).click()
  await p.getByRole('button',{name:'安装包'}).click()
  await p.getByText('上传到本站',{exact:true}).click()
  const picker=p.getByLabel('安装包与更新签名')
  const extra=p.getByLabel('补选更新签名')
  const submit=p.getByRole('button',{name:'上传安装包'})
  const fixture=(name,data='sample')=>({name,mimeType:'application/octet-stream',buffer:Buffer.from(data)})
  const exe=fixture('一行-v0.3.1-Windows-x64.exe')
  const sig=fixture(exe.name+'.sig',signature+'\n')
  await picker.setInputFiles(exe)
  await extra.setInputFiles(fixture('other.exe.sig',signature))
  await submit.click()
  await p.locator('.release-error').getByText(/请选择|请为/).waitFor()
  assert.equal(uploaded.length,0)
  await picker.setInputFiles([sig,exe])
  assert.equal(await extra.isVisible(),false)
  assert.equal(await p.getByLabel('版本号').inputValue(),'0.3.1')
  await submit.click()
  await p.getByText('稳定版 · 支持应用内更新').waitFor()
  await p.getByText('预发布版 · 仅手动下载').waitFor()
  const beta=p.locator('.release-row').filter({hasText:'26.12.25-beta.1'})
  await beta.getByText('Beta · 支持应用内更新').waitFor()
  assert.equal(await p.getByText('发布到测试页').count(),0)
  const confirmation=p.waitForEvent('dialog')
  const publishing=beta.getByRole('button',{name:'发布到首页'}).click()
  const question=await confirmation
  assert.match(question.message(),/将替换首页的 v0\.2\.1/)
  await question.dismiss()
  await publishing
  await p.getByText('无更新签名 · 仅手动下载').waitFor()
  const dmg=fixture('一行-v0.3.1-macOS-arm64.dmg')
  await p.locator('[data-platform=macos-arm64]').click()
  await p.getByText('上传到本站',{exact:true}).click()
  await picker.setInputFiles(dmg)
  await extra.setInputFiles(fixture(dmg.name+'.sig',signature))
  await submit.click()
  await p.getByText('稳定版 · 支持应用内更新').waitFor()
  assert.equal(uploaded.length,2)
  for(const [i,data] of uploaded.entries()){
    assert.deepEqual([...data.keys()].sort(),['file','notes','platform','signature','version'])
    assert.equal(data.get('file').name,[exe.name,dmg.name][i])
    assert.equal(data.get('platform'),['windows-x64','macos-arm64'][i])
    assert.equal(data.get('signature'),signature)
    assert.equal(data.get('version'),'0.3.1')
  }
  await p.locator('[data-platform=macos-x64]').click()
  await p.getByLabel('Release 标签').fill('v26.12.30-beta.1')
  await p.getByRole('button',{name:'导入并校验'}).click()
  const row=p.locator('.release-row').filter({hasText:'26.12.30-beta.1'})
  await row.getByText('测试 <script> 标签').waitFor()
  assert.equal(await row.getByRole('link',{name:'下载'}).getAttribute('href'),'https://github.com/zuozhiwei/yihang-releases/releases/download/v26.12.30-beta.1/app-3')
  await row.getByText('未发布',{exact:true}).waitFor()
  p.once('dialog',async dialog=>{assert.match(dialog.message(),/全部平台/);await dialog.accept()})
  await row.getByRole('button',{name:'发布全部平台'}).click()
  await row.getByText('首页使用中').waitFor()
  assert.equal(items.filter(i=>i.published).length,4)
  assert.deepEqual(errors,[])
  console.log('安装包与签名同选、分选、版本识别、拒绝错配和上传字段通过')
}finally{await browser.close();server.close()}
