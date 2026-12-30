import assert from 'node:assert/strict'
import {registerHooks} from 'node:module'
import test,{beforeEach} from 'node:test'

// Node's type stripping, unlike Vite, requires extensions on relative imports.
const hook=registerHooks({resolve(id,context,next){
  return next(id==='./assessment'?'./assessment.ts':id,context)
}})
const {hasWebSession,webAction}=await import('../src/web.ts')
hook.deregister()

class Storage {
  getItem(key){return this[key]??null}
  setItem(key,value){this[key]=String(value)}
  removeItem(key){delete this[key]}
}
const sessionKey='apprentice:session'
const account={token:'student-token',user:{id:'student',role:'student',username:'alice'}}
const guest={token:'guest-token',user:{id:'guest',role:'guest'}}
const credentials={username:'alice',password:'test passphrase'}
const cloud=(path,method='GET',value)=>webAction('cloud',{path:'/api'+path,method,value})
const sign=(mode='login')=>cloud('/auth/'+mode,'POST',credentials)
const error=(code,status=401)=>Response.json({code,message:code},{status})
let calls,replies,expired

beforeEach(async t=>{
  globalThis.sessionStorage=new Storage()
  globalThis.localStorage=new Storage()
  globalThis.window=new EventTarget()
  expired=0
  window.addEventListener('allstack:session-expired',()=>{expired++})
  calls=[]
  replies=[]
  t.mock.method(globalThis,'fetch',async (path,{headers,body,method})=>{
    calls.push({path,method,token:headers.Authorization,body:body&&JSON.parse(body)})
    assert.ok(replies.length,'unexpected request to '+path)
    return replies.shift()
  })
  await webAction('logout',{})
})

for(const mode of ['login','register']){
  test(mode+' starts directly without creating a guest',async()=>{
    sessionStorage.setItem(sessionKey,'{')
    assert.equal(hasWebSession(),false)
    replies.push(Response.json(account))
    assert.deepEqual(await sign(mode),{...account.user,expiredGuest:false})
    assert.deepEqual(calls,[{path:'/api/auth/'+mode,method:'POST',token:undefined,body:credentials}])
    assert.equal(hasWebSession(),true)
    assert.deepEqual(JSON.parse(sessionStorage.getItem(sessionKey)),account)
    assert.deepEqual(Object.keys(localStorage),[])
  })
}

test('trial uses a single guest and account registration adopts its draft',async()=>{
  replies.push(Response.json(guest),Response.json(guest.user),Response.json(guest.user),Response.json(account))
  await Promise.all([cloud('/me'),cloud('/me')])
  assert.deepEqual(calls.map(c=>c.path),['/api/auth/guest','/api/me','/api/me'])
  assert.equal(calls[1].token,'Bearer '+guest.token)
  const key='task/first',value={notes:'draft'}
  await webAction('save',{key,value})
  await sign('register')
  assert.deepEqual(calls.at(-1).body,{...credentials,guestToken:guest.token})
  assert.equal(sessionStorage.getItem('apprentice:guest:'+key),null)
  assert.deepEqual(await webAction('read',{key}),value)
})

test('guest errors retain drafts and only confirmed expiry retries without the guest token',async()=>{
  sessionStorage.setItem(sessionKey,JSON.stringify(guest))
  const key='task/first',value={notes:'guest draft'}
  await webAction('save',{key,value})
  localStorage.setItem('apprentice:student:'+key,JSON.stringify({notes:'existing draft'}))
  replies.push(error('AUTH_REQUIRED'),error('INVALID_CREDENTIALS'),error('CONFLICT',409),
    error('GUEST_SESSION_EXPIRED',400),Response.json(account))
  await assert.rejects(cloud('/me'),/游客试学已过期/)
  await assert.rejects(sign(),{code:'INVALID_CREDENTIALS'})
  await assert.rejects(sign(),{code:'CONFLICT'})
  assert.deepEqual(await webAction('read',{key}),value)
  assert.equal(expired,0)
  assert.equal((await sign()).expiredGuest,true)
  assert.deepEqual(calls.slice(1).map(c=>c.body.guestToken),[guest.token,guest.token,guest.token,undefined])
  assert.deepEqual(await webAction('read',{key}),{notes:'existing draft'})
  const [backup]=await webAction('draftBackups',{})
  await webAction('restoreDraft',{value:backup.id})
  assert.deepEqual(await webAction('read',{key}),value)
})

test('only the first protected request rejected for this session announces expiry',async()=>{
  sessionStorage.setItem(sessionKey,JSON.stringify(account))
  assert.equal(hasWebSession(),true)
  assert.equal(calls.length,0)
  replies.push(error('AUTH_REQUIRED'),error('AUTH_REQUIRED'))
  await Promise.all([assert.rejects(cloud('/me')),assert.rejects(cloud('/notifications'))])
  assert.equal(expired,1)
  assert.equal(hasWebSession(),false)
  assert.equal(sessionStorage.getItem(sessionKey),null)
  await assert.rejects(webAction('taskSummaries',{}),{code:'AUTH_REQUIRED'})
  assert.equal(calls.length,2)
})

test('password, network and rate-limit errors do not expire the current session',async()=>{
  sessionStorage.setItem(sessionKey,JSON.stringify(account))
  replies.push(error('INVALID_CREDENTIALS'),new Response('busy',{status:429,headers:{'Retry-After':'8'}}))
  await assert.rejects(sign(),{code:'INVALID_CREDENTIALS'})
  await assert.rejects(cloud('/me'),/8 秒后重试/)
  replies.push(Promise.reject(new TypeError('Failed to fetch')))
  await assert.rejects(cloud('/me'),{code:'OFFLINE'})
  assert.equal(expired,0)
  assert.equal(hasWebSession(),true)
  assert.deepEqual(JSON.parse(sessionStorage.getItem(sessionKey)),account)
})

test('a late 401 cannot invalidate a newer sign-in and logout never starts another session',async()=>{
  sessionStorage.setItem(sessionKey,JSON.stringify(account))
  const late=Promise.withResolvers()
  const next={token:'new-token',user:{...account.user,id:'other'}}
  replies.push(late.promise,Response.json(next),error('AUTH_REQUIRED'))
  const previous=cloud('/me')
  await Promise.resolve()
  await sign()
  late.resolve(error('AUTH_REQUIRED'))
  await assert.rejects(previous)
  assert.deepEqual(JSON.parse(sessionStorage.getItem(sessionKey)),next)
  await assert.rejects(cloud('/auth/logout','POST'))
  assert.equal(calls.at(-1).token,'Bearer '+next.token)
  await cloud('/auth/logout','POST')
  assert.equal(calls.length,3)
  assert.equal(expired,0)
  assert.equal(hasWebSession(),false)
})

test('refreshes during sign-out cannot start a guest or signal session expiry',async()=>{
  sessionStorage.setItem(sessionKey,JSON.stringify(account))
  const pending=Promise.withResolvers()
  replies.push(pending.promise)
  const logout=cloud('/auth/logout','POST')
  await assert.rejects(cloud('/me'),{code:'AUTH_REQUIRED'})
  pending.resolve(new Response(null,{status:204}))
  await logout
  assert.deepEqual(calls.map(c=>c.path),['/api/auth/logout'])
  assert.equal(expired,0)
  assert.equal(hasWebSession(),false)
})
