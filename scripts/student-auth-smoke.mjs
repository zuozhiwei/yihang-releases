// A new student chooses how to enter. Returning devices may resume the map.
const button=(scope,name)=>scope.getByRole('button',{name,exact:true})
const entry=p=>p.locator('.auth-page, .trail-action').first().waitFor()

export async function enterStudentMap(p){
  await entry(p)
  const auth=p.locator('.auth-page')
  if(await auth.isVisible())await button(auth,'游客试学').click()
  await p.locator('.trail-action').waitFor()
}

export async function authenticateStudent(p,name,password,action='登录'){
  await entry(p)
  const auth=p.locator('.auth-page')
  if(!await auth.isVisible())await p.locator('.sidebar .profile').click()
  if(action==='注册')await button(auth,'注册账号').click()
  await auth.getByLabel('用户名',{exact:true}).fill(name)
  await auth.getByLabel('密码',{exact:true}).fill(password)
  if(action==='注册')await auth.getByLabel('确认密码',{exact:true}).fill(password)
  await button(auth,action).click()
  await p.locator('.trail-action').waitFor()
}
