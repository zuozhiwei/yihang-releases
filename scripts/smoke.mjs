import {createRequire} from 'node:module'
import {fileURLToPath} from 'node:url'
import assert from 'node:assert/strict'
import {enterStudentMap} from './student-auth-smoke.mjs'

const require = createRequire(new URL('../packages/test-runner/package.json',import.meta.url))
const {chromium} = require('playwright')
const local = process.env.SMOKE_DESKTOP ?? 'http://127.0.0.1:5173'
const api = process.env.SMOKE_API ?? 'http://127.0.0.1:8080'
const admin = process.env.SMOKE_ADMIN_URL
const username = process.env.SMOKE_ADMIN_USERNAME
const password = process.env.SMOKE_ADMIN_PASSWORD
assert(username && password,'本测试需要临时数据库的管理员配置')
async function request(path,{method='GET',token,body}={}) {
  const result=await fetch(api+path,{method,headers:{...(body?{'Content-Type':'application/json'}:{}),...(token?{Authorization:'Bearer '+token}:{})},body:body&&JSON.stringify(body)})
  assert(result.ok,path+' HTTP '+result.status)
  return result.status===204?null:result.json()
}
const auth=await request('/api/auth/login',{method:'POST',body:{username,password}})
const catalog=await request('/api/content/sync?sinceVersion=0')
const task=catalog.upserts.tasks.find(record=>record.id==='file-workspace')
assert(task)
const course=catalog.upserts.courses?.filter(record=>record.taskId===task.id).sort((a,b)=>a.order-b.order)[0]
const file=course??task
const contentPath='/api/admin/drafts/'+(course?'courses':'tasks')+'/'+file.id
const empty=await request('/api/content/sync?sinceVersion='+catalog.toVersion)
assert.deepEqual(Object.keys(empty.upserts),[])
assert.equal(empty.toVersion,catalog.toVersion)
const browser=await chromium.launch({headless:true})
let restored=false
const token=auth.token
const amended={...file,markdown:(file.markdown??'')+'\n\n联调验证：管理员发布的新增教程段落。'}
async function put(record) { await request(contentPath,{method:'PUT',token,body:record}) }
async function publish() { await request('/api/admin/publish',{method:'POST',token,body:{}}) }
try {
  const page=await browser.newPage({viewport:{width:1320,height:850}})
  page.on('pageerror',error=>console.error(error.message))
  await page.goto(local)
  await enterStudentMap(page)
  await page.getByRole('heading',{name:'学习地图'}).waitFor()
  await page.getByText('已连接',{exact:true}).waitFor()
  if (process.env.SMOKE_SCREENSHOT) await page.screenshot({path:process.env.SMOKE_SCREENSHOT})
  await page.locator('[data-task-id=file-workspace]').click()
  await page.getByRole('button',{name:'开始闯关',exact:true}).click()
  assert.equal(await page.getByText('联调验证：管理员发布的新增教程段落。',{exact:true}).count(),0)
  await page.getByRole('button',{name:'本地验收',exact:true}).click()
  const path=page.getByPlaceholder('工程目录的绝对路径')
  await path.fill(fileURLToPath(new URL('../examples/acceptance/files/fail/',import.meta.url)))
  await page.getByRole('button',{name:'开始验收',exact:true}).click()
  await page.getByRole('heading',{name:'本地自测需要修改'}).waitFor()
  await path.fill(fileURLToPath(new URL('../examples/acceptance/files/pass/',import.meta.url)))
  await page.getByRole('button',{name:'开始验收',exact:true}).click()
  await page.getByRole('heading',{name:'本地自测通过'}).waitFor()
  await page.reload()
  await page.locator('[data-task-id=file-workspace]').click()
  await page.getByRole('button',{name:'已掌握，直接验收'}).click()
  await page.getByRole('heading',{name:'本地自测通过'}).waitFor()
  await page.getByRole('button',{name:'返回',exact:true}).click()
  await put(amended)
  restored=true
  const draftOnly=await request('/api/content/sync?sinceVersion='+catalog.toVersion)
  assert.equal(draftOnly.toVersion,catalog.toVersion)
  await publish()
  await page.getByRole('button',{name:/同步课程/}).click()
  await page.getByRole('button',{name:new RegExp('v'+(catalog.toVersion+1)+'$')}).waitFor()
  await page.locator('[data-task-id=file-workspace]').click()
  await page.getByRole('button',{name:'继续闯关',exact:true}).click()
  await page.getByText('联调验证：管理员发布的新增教程段落。',{exact:true}).waitFor()
  await page.getByRole('button',{name:'本地验收',exact:true}).click()
  await page.getByText('当前版本和目标尚未验收',{exact:true}).waitFor()
  await page.getByText('历史验收记录',{exact:true}).waitFor()
  assert.equal(await page.getByRole('heading',{name:'本地自测通过'}).count(),0)
  await page.getByRole('button',{name:'开始验收',exact:true}).click()
  await page.getByRole('heading',{name:'本地自测通过'}).waitFor()
  if(admin) {
    const adminPage=await browser.newPage()
    await adminPage.goto(admin)
    await adminPage.getByRole('heading',{name:/管理/}).first().waitFor()
  }
  console.log('通过：草稿隔离、云端发布、桌面增量、Vue 显示、失败和通过的文件验收、本地记录保留')
} finally {
  if(restored) { await put(file);await publish() }
  await browser.close()
}
