import { escape as esc, input, select, area } from './editor'
import type { User } from './api'

export type Overview = {
  students:number; tasks:number; projects:number; drafts:number; feedback:number; waiting:number
  ratings:number; required:number; fallback:string; fallbackRole:string
  capacity:{id:string;title:string;eligible:number;dimensions:string[];draft?:boolean}[]
}
export type ReviewTask = { id:string; title:string; waiting:number; reviewers:string }
export const roles = { student: '学生', mentor: '教师', admin: '管理员' }
export const dimensions: Record<string, string> = {
  frontend: '前端开发', backend: '后端开发', database: '数据库', deployment: '部署运维',
  testing: '测试质量', design: '系统设计', communication: '需求沟通', coordination: '项目统筹',
}
const roleName = (role: string) => roles[role as keyof typeof roles] ?? role
const jump=(target:string,label:string)=>`<button class="button small" data-action="section" data-target="${target}">${label} ↗</button>`
const arrow='<span class="trail-arrow" aria-hidden="true">›</span>'
export function capacity(data:Overview|null,drafts=false){
  const projects=data?.capacity.filter(p=>!!p.draft===drafts)??[]
  if(!data||!projects.length)return ''
  return `<section class="panel capacity">
    <div class="panel-heading"><div><h2>${drafts?'发布前检查':'评审人准备情况'}</h2><p>每人需具备项目的全部评级资格，申请人不能自评。</p></div>${jump('users','管理资格')}</div>
    ${projects.map(p=>`<div class="capacity-line"><strong>${esc(p.title)}<small>${p.dimensions.map(id=>`<span>${esc(dimensions[id]??id)}</span>`).join(' · ')}</small></strong><span>${p.eligible} 人具备资格 · 需要 ${data.required} 人</span>
      ${p.eligible<data.required?`<b class="signal">还缺 ${data.required-p.eligible} 人</b>`:'<b class="badge success">已达到最低人数</b>'}</div>`).join('')}
    ${projects.some(p=>p.eligible<data.required)?'<p>学生仍可练习和提交作品。评审人到位后才能申请正式评级。</p>':''}
  </section>`
}

export function dashboard(d:Overview|null, drawing:string, icon:(name:'feedback'|'reviews'|'publish'|'ratings')=>string){
  if(!d)return '<div class="panel empty">工作台数据未加载，点击刷新重试。</div>'
  const gaps=d.capacity.filter(p=>!p.draft&&p.eligible<d.required)
  const rows=[
    ['feedback','用户反馈',d.feedback,'条新反馈','查看意见和异常报告'],
    ['reviews','普通作业',d.waiting,'份还没有评审人','查看分配情况'],
    ['ratings','专项评级',d.ratings||gaps.length,d.ratings?'轮待分配或复核':'个项目缺少评审人','查看评级进度'],
    ['publish','发布审核',d.drafts,'条草稿变更','检查课程变更'],
  ] as const
  return `<section class="campus">
    <div><h2>学习概况</h2><div class="facts">
    ${([['growth',d.students,'学生'],['catalog',d.tasks,'关卡'],['catalog',d.projects,'项目']] as const).map(([key,n,label])=>`<button data-action="section" data-target="${key}" ${label==='项目'?'data-projects="true"':''}><strong>${n}</strong>${label}</button>`).join('')}
    </div></div><img src="${drawing}" alt=""></section>
    <div class="home-grid">
    <section class="panel agenda"><div class="panel-heading"><h2>待办事项</h2><small>${rows.some(r=>r[2])?rows.filter(r=>r[2]).length+' 类待处理':'已全部处理'}</small></div>
      ${[...rows].sort((a,b)=>Number(!a[2])-Number(!b[2])).map(([key,name,count,unit,caption])=>`<button data-action="section" data-target="${key}" ${key==='feedback'&&count?'data-new="true"':''}>
        <span class="tile ${key}">${icon(key)}</span><span><b>${name}</b><small>${count?count+' '+unit:caption}</small></span>
        <span class="${count?'signal':'done'}">${count?'去处理':'无待办'}</span>${arrow}</button>`).join('')}
    </section>
    <section class="panel duty"><h2>评审安排</h2>
      <div><small>普通作业 · 全站默认评审人</small>
        <h3>${esc(d.fallback||'尚未设置')} ${d.fallback?`<span class="badge">${esc(roleName(d.fallbackRole))}</span>`:''}</h3>
        <p>${d.fallback?'没有其他合格评审人时，由该账号接收作业。':'无人可评的作业需要手动分配。'}</p>${jump('reviews','查看安排')}</div>
      <div><small>专项评级 · 人员配置</small>
        <h3>${gaps.length?gaps.length+' 个项目缺少评审人':d.capacity.some(p=>!p.draft)?'已达到最低人数':'还没有评级项目'}</h3>
        <p>${gaps.length?'《'+esc(gaps[0].title)+'》还需 '+(d.required-gaps[0].eligible)+' 名合格评审人。':'每个项目至少需要 '+d.required+' 名合格评审人。'}</p>${jump('ratings','查看资格要求')}</div>
    </section></div>`
}

type Directory = {
  section:string; users:User[]; selectedUser:string; userQuery:string; reviewTasks:ReviewTask[]
  fallbackReviewer:Pick<User,'id'|'username'>|null
}
function account(user:User){
  return `<details class="setting"><summary>平台角色 <small>${esc(roleName(user.role))}</small></summary>
    <form data-form="role"><p>教师可以管理班级、小组和实战任务。学生也可以拜师和收徒。</p>
      ${select('role','平台角色',user.role,roles)}<button class="button" type="submit">更新角色</button>
    </form></details>
    <details class="setting"><summary>正式评级资格 <small>${user.qualifications?.length||0} 项</small></summary>
    <form data-form="qualifications"><p>只授予已经核实的专项能力。评审时须具备该项目要求的所有资格。</p>
      <div class="check-grid">${Object.entries(dimensions).map(([id,title])=>`<label><input type="checkbox" name="dimensions" value="${id}" ${user.qualifications?.includes(id)?'checked':''}>${title}</label>`).join('')}</div>
      <button class="button" type="submit">保存评审资格</button></form></details>
    <details class="setting"><summary>调整经验账本</summary>
      <form data-form="xp">${input('amount','XP 变动额度（允许负值）','','type="number" required min="-1000" max="1000"')}
        ${input('taskId','相关关卡 ID（可选）')}${area('reason','调整原因','',3,'required')}
        <button class="button" type="submit">写入账本</button></form></details>
    <details class="setting"><summary>账号详情</summary><p>用户 ID　<code>${esc(user.id)}</code></p>
      <p>GitHub　${user.githubStatus==='verified'?esc(user.githubLogin??'已验证'):'未验证'}</p></details>`
}
function grants(s:Directory,user:User){
  const active=user.id===s.fallbackReviewer?.id
  return `<form class="default-choice" data-form="review-fallback">
    <p>${active?'此人负责其他人无法评审的作业。':'设为默认后，该账号可查看并批改无人接手的普通作业。'}</p>
    <button type="submit" class="button ${active?'danger':'primary'}">${active?'取消全站默认评审人':'设为全站默认评审人'}</button>
    </form>
    ${s.reviewTasks.length?`<details class="setting" ${s.reviewTasks.some(t=>t.waiting)?'open':''}><summary>指定部分作业 <small>已授权 ${user.reviewTasks?.length||0} 项</small></summary>
      <form data-form="review-tasks"><p>仅列出人工评审的关卡和项目，含仍待处理的旧版本。选中后可评审该项所有版本，无需本人通关。</p>
      ${s.reviewTasks.map(t=>`<label class="course-reviewer"><input type="checkbox" name="taskIds" value="${esc(t.id)}" ${user.reviewTasks?.includes(t.id)?'checked':''}>
        <span>${esc(t.title)}${t.waiting?`<strong> · ${t.waiting} 份待分配</strong>`:''}
        <small>${t.reviewers?'已指定 '+esc(t.reviewers):'按默认顺序分配'} · ${esc(t.id)}</small></span></label>`).join('')}
        <button class="button" type="submit">保存课程评审权限</button></form></details>`:''}`
}

export function directory(s:Directory,pager:string){
  const review=s.section==='reviews'
  const pending=s.reviewTasks.filter(t=>t.waiting)
  const user=s.users.find(u=>u.id===s.selectedUser)
  const avatar=(u:User)=>`<span class="person-icon" aria-hidden="true">${esc(u.username.slice(0,1).toUpperCase())}</span>`
  return `${review?`<section class="panel assignment"><div><small>全站默认评审人</small>
      <h2>${esc(s.fallbackReviewer?.username??'尚未设置')}</h2></div>
      <div><b>师父 → 合格同学 → 指定评审人 → 全站默认</b><p>师父与同学需通过同版本关卡，同学还需有更高的 XP。所有人均不能自评。</p></div></section>
      ${pending.length?`<div class="review-backlog" role="status"><strong>以下作业还没有人接手</strong>${pending.map(t=>`<div>${esc(t.title)} · ${t.waiting} 份</div>`).join('')}</div>`:''}`:''}
    <div class="workspace directory">
      <section class="panel records">
        <div class="panel-heading"><h2>${review?'选择评审人':'注册账号'}</h2></div>
        <form class="lookup" data-form="user-search"><input type="search" name="q" aria-label="搜索用户名" placeholder="搜索用户名" value="${esc(s.userQuery)}" maxlength="80"><button class="button small">搜索</button></form>
        <ul class="record-list">${s.users.map(u=>`<li><button data-action="select-user" data-id="${esc(u.id)}" class="${user?.id===u.id?'selected':''}">
          ${avatar(u)}<span class="who"><strong>${esc(u.username)}</strong><small>${u.xp} XP${review&&u.reviewTasks?.length?' · 指定 '+u.reviewTasks.length+' 项':''}</small></span>
          <span class="badge">${review&&u.id===s.fallbackReviewer?.id?'全站默认':esc(roleName(u.role))}</span></button></li>`).join('')}</ul>
        ${s.users.length?'':'<p class="empty">没有匹配的账号。</p>'}${pager}
      </section>
      <section class="panel profile-pane" tabindex="-1">${user?`
        <div class="person-heading">${avatar(user)}<div><h2>${esc(user.username)}</h2><p>${esc(roleName(user.role))} · ${user.xp} XP</p></div></div>
        ${review?grants(s,user):account(user)}`:`<div class="empty">选择一个账号，${review?'设置普通作业的评审权限':'查看账号详情'}。</div>`}</section>
    </div>`
}
