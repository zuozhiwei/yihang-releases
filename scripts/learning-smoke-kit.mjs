// The journey tests supply a disposable API, student site and desktop profile.
import {createRequire} from 'node:module'
import {join} from 'node:path'
import assert from 'node:assert/strict'
import {authenticateStudent,enterStudentMap} from './student-auth-smoke.mjs'
const {chromium}=createRequire(new URL('../packages/test-runner/package.json',import.meta.url))('playwright')
export const {SMOKE_API:api,SMOKE_DESKTOP:desktop,SMOKE_ADMIN_USERNAME:admin,SMOKE_ADMIN_PASSWORD:password,ALLSTACK_SMOKE_OUT:out}=process.env
assert(api&&desktop&&admin&&password,'Run via the opt-in server journey tests')
for(const origin of [api,desktop])assert.match(origin,/^http:\/\/127\.0\.0\.1:\d+$/)
export const button=(p,name)=>p.getByRole('button',{name,exact:true})
export const shot=async(p,id)=>{if(out)await p.screenshot({path:join(out,id+'.png'),fullPage:true,animations:'disabled'})}
export async function call(path,token,body){
  const r=await fetch(api+'/api/'+path,{method:body?'POST':'GET',headers:{'Content-Type':'application/json',...(token?{Authorization:'Bearer '+token}:{})},body:body?JSON.stringify(body):undefined})
  assert(r.ok,path+' '+r.status)
  return r.json()
}
export async function journey(name,run){
  const browser=await chromium.launch({headless:true})
  const pages=[], errors=[]
  async function open(url=api+'/learn/'){
    const p=await browser.newPage({viewport:{width:1360,height:900}})
    p.setDefaultTimeout(8500)
    p.on('pageerror',err=>errors.push(err.message))
    pages.push(p)
    await p.goto(url)
    if(url!==api)await enterStudentMap(p)
    return p
  }
  try{
    await run(open)
    assert.deepEqual(errors,[])
  }catch(err){
    for(const [i,p] of pages.entries()){
      await shot(p,name+'-debug-'+i)
      console.log('page',i,(await p.locator('body').innerText()).slice(-380))
    }
    throw err
  }finally{await browser.close()}
}
export async function sign(p,name,action='注册'){
  await authenticateStudent(p,name,password,action)
  return (await call('auth/login','',{username:name,password})).token
}
