<script setup lang="ts">
import {defineAsyncComponent,computed,onMounted,onBeforeUnmount,ref,nextTick} from 'vue'
import {version as appVersion} from '../package.json'
import {cloud,desktop,external,message,isStudentWeb} from './api'
import type {Batch,Me,PracticeResult,Record,Submission,TaskSummary} from './model'
import {workLabel,labels} from './model'
import {isMicro,passedVersion,recordPractice,stageGroups} from './learningRoute'
import {pendingAction} from './assessment'
import Icon from './Icon.vue'
import SignIn from './SignIn.vue'
import brand from './assets/brand.svg'
import Lesson from './Lesson.vue'
import MicroLesson from './MicroLesson.vue'
import Community from './Community.vue'
import TypingChase from './TypingChase.vue'
import TeamJobs from './TeamJobs.vue'
import GrowthDashboard from './GrowthDashboard.vue'
import LearningMap from './LearningMap.vue'
import AccountControls from './AccountControls.vue'
import DeviceSettings from './DeviceSettings.vue'
import DesktopUpdate from './DesktopUpdate.vue'
import Feedback from './Feedback.vue'
import {pending as reportQueue} from './diagnostics'

const Questions=defineAsyncComponent(()=>import('./Questions.vue'))
function initialPage(){
  if(isStudentWeb&&location.hash==='#questions')return 'questions'
  if(isStudentWeb&&location.hash==='#people')return 'people'
  return isStudentWeb&&location.hash==='#typing'?'typing':'map'
}
const catalog=ref<Batch>(), me=ref<Me>(), page=ref<string>(initialPage()), activeStage=ref(''), selected=ref(''), lesson=ref<Record>()
const lessonTab=ref('content'), evidenceId=ref(''), syncing=ref(false), status=ref('正在读取课程…')
const reviewFocus=ref('')
const focus=ref(false), network=ref(''), sessionError=ref(''), notice=ref(''), busy=ref(false)
const view=ref<'loading'|'signin'|'learning'>('loading')
const authError=ref(''), returning=ref(false), retry=ref(false)
const feedback=ref<InstanceType<typeof Feedback>>()
const reportArea=computed(()=>view.value==='loading'?'startup':view.value==='signin'?'signin':lesson.value?(isMicro(lesson.value)?'practice':'lesson'):page.value)
const updater=ref<InstanceType<typeof DesktopUpdate>>()
const editingSignIn=ref(false)
const canPromptUpdate=computed(()=>!feedback.value?.opened && !busy.value && !lesson.value &&
  (view.value==='signin' ? !editingSignIn.value : page.value==='map'||page.value==='settings'))
const offline=computed(()=>!isStudentWeb&&!!me.value?.offline)
const disconnected=computed(()=>offline.value||!!network.value||!!sessionError.value)
const installURL=String(import.meta.env.VITE_ALLSTACK_INSTALL_URL??'').trim()||'https://s.somecoder.cn/#download'
const works=ref<Submission[]>([]), worksError=ref(''), version=ref(0), devices=ref<{[key:string]:unknown}>()
const local=ref<TaskSummary[]>([]), backups=ref<{id:string;taskId:string}[]>([])
const unreadQuestions=ref(0),assignmentCount=ref(0)
const questionTarget=ref<{questionId:number;noticeId?:number}>()
let updatesRequest=0
type NoticePreview={id:number;message:string;taskId?:string;jobId?:string;readAt?:string}
type UpdateSummary={items:NoticePreview[];unreadQuestions?:number;assignmentCount?:number}
const assigned=ref<{id:number;message:string;taskId:string}>()
const jobId=ref(''),groupId=ref('')
const jobUpdate=ref<{id:number;jobId:string;message:string}>()
const links=[['map','map','学习地图'],['projects','projects','项目挑战'],['jobs','jobs','小组任务'],['growth','growth','我的成长'],['people','people','师父与同学'],['questions','chat','学习问答'],['typing','keyboard','打字追捕']]
const sortRecords=(records?:Record[])=>[...(records??[])].sort((a,b)=>(a.order??0)-(b.order??0))
const route=computed(()=>stageGroups(catalog.value))
const stages=computed(()=>route.value.map(group=>group.stage))
const tasks=computed(()=>route.value.flatMap(group=>group.items))
const courses=computed(()=>sortRecords(catalog.value?.upserts.courses))
const lessonCourses=computed(()=>courses.value.filter(item=>item.taskId===lesson.value?.id))
const projects=computed(()=>sortRecords(catalog.value?.upserts.projects))
const allItems=computed(()=>[...tasks.value,...projects.value])
const stageTasks=computed(()=>tasks.value.filter(x=>x.stageId===activeStage.value))
const done=(id:string)=>me.value?.completion?.some(x=>x.taskId===id)??false
const currentDone=(id:string)=>taskStatus(id)==='已完成'
const started=(id:string)=>me.value?.progress?.some(x=>x.taskId===id)??false
const selection=computed(()=>stageTasks.value.find(x=>x.id===selected.value))
const nextItem=computed(()=>{
  const index=stageTasks.value.findIndex(x=>x.id===lesson.value?.id)
  if(index<0)return
  const next=stageTasks.value[index+1]
  if(next)return next
  const stageIndex=stages.value.findIndex(s=>s.id===activeStage.value)
  for(const stage of stages.value.slice(stageIndex+1)){
    const first=tasks.value.find(t=>t.stageId===stage.id)
    if(first)return first
  }
})
const completedCount=computed(()=>tasks.value.filter(t=>currentDone(t.id)).length)
const continueTask=computed(()=>tasks.value.find(t=>started(t.id)&&!currentDone(t.id))??tasks.value.find(t=>!currentDone(t.id)))
const member=computed(()=>!!me.value?.role&&me.value.role!=='guest'&&!me.value.modeOffline)
const missingReviewer=computed(()=>works.value.filter(w=>w.needsReviewer))
const titleFor=(id:string)=>allItems.value.find(item=>item.id===id)?.title??id
function taskStatus(id:string) {
  const item=allItems.value.find(t=>t.id===id)
  if(item&&isMicro(item)){
    if(passedVersion(me.value,item))return '已完成'
    if(me.value?.practice?.retryTaskIds?.includes(id))return '待复习'
    return done(id)?'已通旧版':started(id)?'进行中':'未开始'
  }
  const draft=local.value.find(t=>t.taskId===id)
  const work=works.value.find(x=>x.taskId===id && x.taskVersion===item?.taskVersion)
  if(item&&passedVersion(me.value,item))return '已完成'
  const action=item&&pendingAction(item,draft,work)
  if(action)return action
  if(work)return workLabel(work)
  if(done(id))return '已通旧版'
  return started(id)||draft?.seen?'进行中':'未开始'
}
function scrollTop(){void nextTick(()=>window.scrollTo(0,0))}
async function refreshLocal(){
  const profile=me.value?.id
  if(isStudentWeb&&!profile)return
  try{
    const state=await desktop<TaskSummary[]>('taskSummaries')
    if(me.value?.id===profile)local.value=state
  }catch(e){if(!isStudentWeb)notice.value=message(e)}
}
async function openAdmin(feedbackOnly=false){
  if(me.value?.role!=='admin'||offline.value)return
  const path=feedbackOnly?'/admin/#feedback':'/admin/'
  if(isStudentWeb){
    window.open(path,'_blank','noopener,noreferrer')
    return
  }
  try{
    const {current}=await desktop<{current:string}>('serverSettings')
    const url=new URL(path,current)
    if(url.protocol!=='https:'){
      notice.value='请在浏览器打开管理后台 '+url.href
      return
    }
    await external(url.href)
  }catch(e){notice.value=message(e)}
}
function openJobs(id='',group=''){
  openPage('jobs')
  jobId.value=id;groupId.value=group
}
async function openJobUpdate(){
  const latest=jobUpdate.value
  if(!latest)return
  openJobs(latest.jobId)
  try{await cloud('/notifications/'+latest.id,'PATCH',{});await loadUpdates()}catch(e){notice.value=message(e)}
}
function openQuestion(questionId:number,noticeId?:number){
  openPage('questions')
  questionTarget.value={questionId,noticeId}
}
function updateQuestionCount(count:number){
  updatesRequest++
  unreadQuestions.value=count
}
async function questionOpened(questionId:number){
  const target=questionTarget.value
  if(!target?.noticeId||target.questionId!==questionId)return
  const user=me.value?.id
  try{
    await cloud('/notifications/'+target.noticeId+'?questionId='+questionId,'PATCH',{})
    if(user===me.value?.id&&questionTarget.value===target){
      updateQuestionCount(Math.max(0,unreadQuestions.value-1))
      target.noticeId=undefined
    }
  }catch(e){
    if(questionTarget.value===target&&(e as {code?:string}).code!=='NOT_FOUND')notice.value='问题已打开，未能同步已读状态。'
  }
}
function openPage(value:string,reviewId='') {
  questionTarget.value=undefined
  reviewFocus.value=reviewId
  jobId.value='';groupId.value=''
  const linked=value==='typing'||value==='people'||value==='questions'
  if(isStudentWeb&&(linked||initialPage()!=='map')){
    history.replaceState(null,'',location.pathname+location.search+(linked?'#'+value:''))
  }
  page.value=value;lesson.value=undefined;notice.value='';focus.value=false;scrollTop()
  if(value==='growth')void refreshUser()
  if(value==='map'){void refreshLocal();void loadUpdates();void refreshMe(offline.value)}
}
function chooseDefault(){
  const list=stageTasks.value
  selected.value=(list.find(x=>started(x.id)&&!currentDone(x.id))??list.find(x=>!currentDone(x.id))??list[0])?.id??''
}
function pickTask(id:string){selected.value=id}
function pickStage(id:string){activeStage.value=id;chooseDefault()}
function assignCatalog(data:Batch) {
  catalog.value=data;version.value=data.toVersion
  if(!stages.value.some(s=>s.id===activeStage.value))pickStage(stages.value[0]?.id??'')
  else if(!stageTasks.value.some(t=>t.id===selected.value))chooseDefault()
}
let profileRequest=0
async function refreshMe(fromDevice=false) {
  const request=++profileRequest
  try {
    const current=fromDevice&&!isStudentWeb?await desktop<Me>('offlineMe'):await cloud<Me>('/me')
    if(request!==profileRequest)return
    if(current.id!==me.value?.id||current.offline){
      works.value=[];worksError.value='';assigned.value=undefined;jobUpdate.value=undefined
      updateQuestionCount(0)
    }
    me.value=current;sessionError.value=''
  }
  catch(e) {
    if(request!==profileRequest)return
    if((e as {code?:string})?.code==='AUTH_REQUIRED')sessionExpired(message(e))
    else sessionError.value=message(e)
  }
}
async function sendProgress() {
  if(offline.value||!me.value)return
  try {
    if(!isStudentWeb)await desktop('sendProgress')
    if(me.value)await refreshMe()
  }
  catch(e){sessionError.value=message(e)}
}
async function sync(reset=false,reconnect=true) {
  if(me.value?.modeOffline){openPage('settings');return}
  syncing.value=true
  try {
    assignCatalog(await desktop<Batch>(reset?'resetCatalog':'sync'))
    network.value='';status.value=''
    if(reconnect){
      await refreshMe()
      if(me.value&&!offline.value){await sendProgress();await Promise.all([loadWorks(),loadUpdates()])}
      await refreshLocal()
    }
  }
  catch(e){
    network.value=message(e)
    if(!catalog.value)status.value='课程读取失败，请检查网络后点击同步课程。'
    if(reconnect&&!isStudentWeb)await refreshMe()
  }
  finally { syncing.value=false }
}
async function modeChanged(enabled:boolean){
  notice.value=network.value=sessionError.value=''
  await refreshMe(true)
  await refreshLocal()
  if(!enabled&&me.value?.id==='offline'){showSignIn();return}
  if(!enabled)await sync()
}
async function loadUpdates(){
  const request=++updatesRequest
  const id=me.value?.id
  if(!id || offline.value || me.value?.role==='guest'){assigned.value=undefined;jobUpdate.value=undefined;unreadQuestions.value=0;return}
  try{
    const list=await cloud<UpdateSummary>('/notifications?summary=1')
    if(me.value?.id!==id||request!==updatesRequest)return
    unreadQuestions.value=list.unreadQuestions??0
    const tasks=list.items.filter(n=>n.taskId&&!n.readAt)
    const first=tasks[0]
    assigned.value=first?.taskId?{id:first.id,message:first.message,taskId:first.taskId}:undefined
    assignmentCount.value=list.assignmentCount??tasks.length
    const latest=list.items.find(n=>n.jobId)
    jobUpdate.value=latest?.jobId&&!latest.readAt?{id:latest.id,jobId:latest.jobId,message:latest.message}:undefined
  }catch(e){if(me.value?.id===id&&request===updatesRequest)sessionError.value=message(e)}
}
async function loadWorks(){
  const id=me.value?.id
  if(!id||offline.value)return
  try{
    const result=await cloud<{items:Submission[]}>('/submissions?limit=100')
    if(id===me.value?.id){works.value=result.items;worksError.value=''}
  }catch(e){if(id===me.value?.id)worksError.value=message(e)}
}
async function refreshUser(){await refreshMe(offline.value);await Promise.all([loadWorks(),loadUpdates(),refreshLocal()])}
async function openLesson(item:Record,tab='content',submissionId='') {
  if(item.evaluation==='local'&&tab==='submit'&&!submissionId)tab='local'
  evidenceId.value=submissionId;lesson.value=item;lessonTab.value=tab;notice.value='';scrollTop()
  if(tasks.value.some(t=>t.id===item.id)){activeStage.value=item.stageId!;selected.value=item.id}
  if(isMicro(item))return
  if(tab==='content' && !done(item.id) && item.taskVersion) {
    try {await desktop('progress',{taskId:item.id,taskVersion:item.taskVersion});if(me.value)await sendProgress()}
    catch(e){notice.value=message(e)}
  }
}
function backFromLesson(){
  lesson.value=undefined;focus.value=false;scrollTop();void refreshLocal();void loadUpdates()
  if(offline.value)void refreshMe(true)
}
function recordAnswer(result:PracticeResult){
  const item=lesson.value,user=me.value
  if(!user||!item)return
  profileRequest++
  recordPractice(user,item,result)
  if(result.completed&&result.correct&&!result.offline)void refreshMe()
}
async function reloadPractice(){
  const current=lesson.value
  await sync()
  if(lesson.value!==current||!current||network.value)return
  const fresh=tasks.value.find(t=>t.id===current.id)
  if(fresh)await openLesson(fresh)
  else {openPage('map');notice.value='这关已下架，请选择其他关卡。'}
}
function leavePractice(finished=false){
  const next=nextItem.value
  openPage('map')
  if(finished&&next){activeStage.value=next.stageId!;pickTask(next.id)}
}
function nextLesson(){
  const index=stageTasks.value.findIndex(x=>x.id===lesson.value?.id)
  backFromLesson()
  if(index<0)return
  page.value='map'
  const next=stageTasks.value[index+1]
  if(next)pickTask(next.id)
  else {
    const stage=stages.value[stages.value.findIndex(s=>s.id===activeStage.value)+1]
    if(stage)pickStage(stage.id)
  }
}
async function openTask(id:string,tab='content'){
  let item=allItems.value.find(t=>t.id===id)
  if(!item){await sync();item=allItems.value.find(t=>t.id===id)}
  if(item)await openLesson(item,tab)
  else notice.value='课程已下架或暂时无法读取，请联系老师。'
}
async function startAssignment(id:number,taskId:string){
  await openTask(taskId)
  if(lesson.value?.id===taskId){
    try {await cloud('/notifications/'+id,'PATCH',{});await loadUpdates()}catch(e){notice.value=message(e)}
  }
}
async function openNotification(id:string,taskId?:string){
  try{
    const item=allItems.value.find(t=>t.id===taskId)
    if(item){await openLesson(item,'submit',id);return}
    const work=await cloud<Submission>('/submissions/'+id)
    const record=allItems.value.find(x=>x.id===work.taskId)??work.snapshot
    if(record)await openLesson(record,'submit',id)
  }catch(e){notice.value=message(e)}
}
async function refreshBackups(){
  const profile=me.value?.id
  const items=await desktop<typeof backups.value>('draftBackups')
  if(me.value?.id===profile)backups.value=items
}
async function restoreWeb(id:string){
  try{const task=await desktop<string>('restoreDraft',{value:id});await refreshBackups();await openTask(task,'submit')}
  catch(e){notice.value=message(e)}
}
function clearIdentity(){
  questionTarget.value=undefined;updateQuestionCount(0)
  profileRequest++
  me.value=undefined;works.value=[];jobUpdate.value=undefined;assigned.value=undefined;local.value=[];devices.value=undefined;backups.value=[]
  worksError.value=sessionError.value=notice.value=network.value=''
  lesson.value=undefined;focus.value=false;jobId.value=groupId.value=evidenceId.value=''
  selected.value=activeStage.value=''
}
function showSignIn(){
  editingSignIn.value=false
  returning.value=view.value==='learning'
  retry.value=false;authError.value=''
  view.value='signin'
  scrollTop()
}
function sessionExpired(reason='登录状态已过期，请重新登录。'){
  clearIdentity()
  returning.value=retry.value=false
  view.value='signin';authError.value=reason
  scrollTop()
}
const expired=()=>sessionExpired()
function resume(){
  view.value='learning'
  returning.value=false
  scrollTop()
}
function enterLearning(){
  page.value=initialPage()
  if(!activeStage.value)pickStage(stages.value[0]?.id??'')
  resumeMap()
  resume()
}
async function refreshLearning(){
  const id=me.value?.id
  if(!id)return
  if(!offline.value){
    if(!isStudentWeb)await sendProgress()
    if(me.value?.id!==id)return
    await Promise.all([loadWorks(),loadUpdates(),refreshBackups().catch(e=>{notice.value=message(e)})])
  }
  if(me.value?.id===id)await refreshLocal()
}
function authMessage(e:unknown){
  if(e instanceof TypeError||e instanceof DOMException||e instanceof SyntaxError)return '暂时无法连接学习服务器，请检查网络后重试。'
  return message(e)
}
async function authenticate(mode:'login'|'register',username:string,password:string){
  if(busy.value)return
  busy.value=true;authError.value=''
  try{
    const state=await cloud<Me&{expiredGuest?:boolean}>('/auth/'+mode,'POST',{username,password})
    clearIdentity()
    me.value=state
    await Promise.all([sync(false,false),refreshMe()])
    if(!me.value)return
    enterLearning()
    if(state.expiredGuest)notice.value='游客凭证已过期。本机资料已保留，未合并原游客的云端记录。'
    await refreshLearning()
    if(backups.value.length)notice.value+=' 有同关草稿备份，可在「账号与设置」中恢复。'
  }catch(e){authError.value=authMessage(e)}
  finally{busy.value=false}
}
function renamed(username:string){
  if(!me.value)return
  me.value.username=username
  void refreshMe()
}
async function logout(){
  if(busy.value)return
  busy.value=true
  try{
    if(!offline.value)await cloud('/auth/logout','POST').catch(()=>{})
    await desktop('logout')
    sessionExpired('')
  }catch(e){notice.value=message(e)}
  finally{busy.value=false}
}
async function connect(){
  authError.value=''
  await Promise.all([sync(false,false),refreshMe()])
  if(!me.value){
    if(sessionError.value){
      authError.value=network.value?'暂时无法连接学习服务器，请检查网络后重试。':sessionError.value
      view.value='signin'
    }
    return
  }
  if(view.value!=='learning')enterLearning()
  await refreshLearning()
  if(me.value)resumeMap()
}
async function startTrial(){
  busy.value=true
  try{await connect()}
  catch(e){authError.value=authMessage(e)}
  finally{busy.value=false}
}
async function startOffline(){
  busy.value=true
  try{
    await desktop('setOffline',{value:true})
    await refreshMe(true)
    if(!me.value)throw new Error(sessionError.value||'暂时无法读取本机进度。')
    await refreshLocal()
    enterLearning()
  }catch(e){authError.value=authMessage(e)}
  finally{busy.value=false}
}
async function bindGitHub(id?:string){
  busy.value=true;notice.value=''
  try{devices.value=await cloud(id?'/github/device/'+id:'/github/device','POST',{});await refreshMe()}
  catch(e){notice.value=message(e)}
  finally{busy.value=false}
}
onMounted(async()=>{
  if(isStudentWeb){
    window.addEventListener('allstack:session-expired',expired)
    const {hasWebSession}=await import('./web')
    if(!hasWebSession()){showSignIn();return}
    retry.value=true
  }else{
    // Restore the local identity before any network calls. A fresh install
    // must not allocate a guest account until a learner chooses to try it.
    try{
      const [localCatalog]=await Promise.all([desktop<Batch>('catalog'),refreshMe(true)])
      assignCatalog(localCatalog);status.value=''
      await refreshLocal()
    }catch(e){status.value=message(e)}
    const saved=me.value
    if(!saved||saved.id==='offline'&&!saved.modeOffline&&!saved.progress?.length&&!saved.pending&&!local.value.some(row=>row.seen||row.pending||row.latestCheck)){
      showSignIn();return
    }
    enterLearning()
    if(saved.modeOffline)return
  }
  await connect()
})
onBeforeUnmount(()=>window.removeEventListener('allstack:session-expired',expired))
function resumeMap(){
  if(!lesson.value){
    const recent=me.value?.progress?.map(p=>tasks.value.find(t=>t.id===p.taskId&&!done(t.id))).find(Boolean)
    if(recent?.stageId){pickStage(recent.stageId);pickTask(recent.id)}
    else chooseDefault()
  }
}
</script>


<template>
<main v-if="view==='loading'" class="auth-loading" role="status"><img :src="brand" alt="" width="44" height="44">正在打开「一行」…</main>
<SignIn v-else-if="view==='signin'" :busy="busy" :error="authError" :returning="returning" :retry="retry"
  @input="editingSignIn=true" @clear="authError=''" @submit="authenticate" @trial="startTrial" @offline="startOffline" @resume="resume">
  <button type="button" class="issue-trigger" @click="feedback?.open()">问题反馈<i v-if="reportQueue.length"/></button>
</SignIn>
<div v-else class="shell" :class="{focused:focus, adventure:page==='map' && !lesson}">
  <aside class="sidebar" v-if="!focus">
    <button class="identity" @click="openPage('map')"><img class="logo" :src="brand" alt=""><span><strong>一行<sup v-if="!isStudentWeb&&appVersion.includes('-beta.')" class="beta-label">Beta</sup></strong><small>从第一行代码开始</small></span></button>

    <nav aria-label="主导航"><button v-for="[key,icon,title] in links" :key="key" :class="{active:page===key}" @click="openPage(key)"><span class="nav-icon" :data-nav="key"><Icon :name="icon"/></span>{{title}}</button></nav>
    <div class="utility">
      <button v-if="me?.role==='admin'&&!offline" class="admin-link" @click="openAdmin()"><Icon name="layers"/>管理后台</button>
      <button class="inbox-link" :aria-description="unreadQuestions&&!offline?unreadQuestions+' 个问题有新回复':undefined" :class="{active:page==='messages'}" @click="openPage('messages')"><Icon name="bell"/>消息<i v-if="unreadQuestions&&!offline" :title="unreadQuestions+' 个问题有新回复'" aria-hidden="true"/></button>
      <button v-if="me && me.role!=='guest'" :class="{active:page==='review'}" @click="openPage('review')"><Icon name="shield"/>评审与评级</button>
      <button :class="{active:page==='settings'}" @click="openPage('settings')"><Icon name="settings"/>账号与设置</button>
    </div>
    <button class="profile" @click="me?.modeOffline||me&&me.role!=='guest'?openPage('settings'):showSignIn()"><span class="avatar">{{me?.username?.[0]?.toUpperCase() || '学'}}</span><span><strong>{{me?.role==='guest'||!me?offline?'本机学习':'登录或注册':me.username}}</strong><small>{{offline?'离线练习':me?.role==='guest'||!me?'游客学习':labels[me.role]??me.role}}</small></span><Icon name="chevron" :size="15"/></button>
  </aside>
  <section class="workspace">
    <header class="topbar">
      <div><span class="crumb">学习空间</span><Icon name="chevron" :size="13"/><strong>{{lesson?.title ?? links.find(x=>x[0]===page)?.[2] ?? ({settings:'账号与设置',messages:'消息',review:'评审与评级'}[page])}}</strong></div>
      <div><button type="button" class="issue-trigger" @click="feedback?.open()">{{me?.role==='admin'?'提交反馈':'问题反馈'}}<i v-if="reportQueue.length"/></button><span class="online" :class="{offline:disconnected}"><i></i>{{syncing?'正在同步':disconnected?'离线':'已连接'}}</span><button class="xp" :title="offline?'联网同步后确认经验值':'云端确认经验'" @click="openPage('growth')"><Icon name="bolt" :size="15"/>{{me&&!offline ? me.xp+' XP':'XP 待同步'}}</button><button v-if="lesson" class="quiet" @click="focus=!focus">{{focus?'退出专注':'专注模式'}}</button></div>
    </header>
    <main class="main">
      <div v-if="notice" role="status" class="banner">{{notice}}</div>
      <MicroLesson v-if="lesson&&isMicro(lesson)" :key="[lesson.id,lesson.taskVersion,me?.id].join('/')" :item="lesson"
        :me="me" :next-item="nextItem" :stage-tasks="stageTasks" :courses="lessonCourses" :syncing="syncing" :network="network"
        @back="leavePractice" @answered="recordAnswer" @offline="refreshMe(true)" @next="nextItem&&openLesson(nextItem)" @sync="reloadPractice" @settings="openPage('settings')"/>
      <Lesson v-else-if="lesson" :key="lesson.id" :item="lesson" :courses="lessonCourses" :initial-tab="lessonTab" :submission-id="evidenceId" :current-status="taskStatus(lesson.id)" :online="!offline" :me="me" @back="backFromLesson" @local="refreshLocal" @changed="refreshUser" @people="openPage('people')" @settings="openPage('settings')" @task="openTask" :tasks="tasks" @next="nextLesson"/>
      <LearningMap v-else-if="page==='map'" :stages="stages" :stage-id="activeStage" :tasks="stageTasks"
        :selection="selection" :completed="currentDone" :task-status="taskStatus" :course-count="courses.filter(c=>c.taskId===selection?.id).length" :syncing="syncing" :version="version"
        :status="status" :network="network" :me="me" :all-tasks="tasks" @review="openTask" @sync="sync()" @stage="pickStage" @select="pickTask" @lesson="openLesson">
        <div v-if="sessionError" class="banner warning" role="alert">{{sessionError}} <button class="text-action" @click="openPage('settings')">账号与设置</button></div>
        <div v-else-if="isStudentWeb && (!me || me.role==='guest')" class="student-intro">
          <div><strong>欢迎来到「一行」</strong><p>可先试学。关闭标签页前请注册，以便保存进度、加入班级和同步验收。</p></div>
          <button class="primary" @click="showSignIn">登录或注册</button>
        </div>
        <div v-if="jobUpdate" class="student-intro">
          <div><strong>小组任务有新进展</strong><p>{{jobUpdate.message}}</p></div>
          <button class="primary" @click="openJobUpdate">查看小组任务</button>
        </div>
        <div v-if="assigned" class="student-intro">
          <div><strong>老师布置了新任务</strong><p>{{assigned.message}}</p></div>
          <button class="primary" @click="startAssignment(assigned.id,assigned.taskId)">开始任务</button>
          <button v-if="assignmentCount>1" class="quiet" @click="openPage('messages')">全部 {{assignmentCount}} 项</button>
        </div>
        <div v-if="missingReviewer.length" class="banner warning">有 {{missingReviewer.length}} 份作品正在等待平台分配课程评审人，无需重新提交。</div>
      </LearningMap>
      <section v-else-if="offline&&['jobs','messages','people','questions','review'].includes(page)" class="panel">
        <h2>联网后可以查看{{links.find(x=>x[0]===page)?.[2]??(page==='messages'?'消息':'评审')}}</h2>
        <p>现在可以继续阅读课程、做题、验收本机作品，或练习打字。</p>
        <div class="actions"><button class="primary" @click="openPage('map')">返回学习地图</button><button class="quiet" @click="openPage('settings')">账号与设置</button></div>
      </section>
      <TypingChase v-else-if="page==='typing'" :key="[me?.id,offline].join('/')" :me="me"/>
      <TeamJobs v-else-if="page==='jobs'" :key="me?.id??'guest'" :me="me" :catalog="catalog" :initial-id="jobId" :initial-group="groupId"
        @people="openPage('people')" @settings="openPage('settings')" @changed="loadUpdates"/>
      <template v-else-if="page==='projects'">
        <div class="page-heading"><div><p class="eyebrow">应用课堂所学</p><h1>项目挑战</h1><p>从业务需求出发，交付可运行、可评审的作品。</p></div></div>
        <div v-if="!projects.length" class="empty">暂无已发布项目。</div>
        <div class="cards"><article v-for="item in projects" :key="item.id" class="panel">
          <div class="card-title"><span class="stage-symbol"><Icon :name="item.kind==='rating'?'trophy':'projects'"/></span><span class="tag">{{item.kind==='rating'?'专项评级':'练习项目'}}</span></div>
          <h2>{{item.title}}</h2><p>{{item.goal||item.summary}}</p><div class="tags"><span v-for="skill in item.skills" :key="skill">{{skill}}</span></div>
          <ul><li v-for="value in item.deliverables?.slice(0,3)" :key="value">{{value}}</li></ul>
          <button class="primary" @click="openLesson(item)">查看项目<Icon name="arrow" :size="16"/></button>
        </article></div>
      </template>
      <GrowthDashboard v-else-if="page==='growth'" :key="me?.id??'guest'" :me="me" :stages="stages" :tasks="tasks"
        :works="works" :works-error="worksError" :title-for="titleFor" :session-error="sessionError"
        @refresh="offline?sync():refreshUser()" @settings="openPage('settings')" @jump="openNotification" @jobs="openJobs" @review="openTask"/>
      <template v-else-if="page==='questions'">
        <Questions v-if="member" :key="[me?.id,questionTarget?.questionId].join('/')" :initial-id="questionTarget?.questionId" @opened="questionOpened" :admin="me?.role==='admin'"/>
        <section v-else class="panel"><h2>学习问答</h2><p>登录后就能搜索问题、发帖和回复同学。</p><button class="primary" @click="showSignIn">登录或注册</button></section>
      </template>
      <section v-else-if="page==='settings'" class="personal">
        <div class="person">
          <span class="portrait">{{member?me?.username?.[0]?.toUpperCase():'学'}}</span>
          <div><small>个人中心 · {{me?.modeOffline?'离线练习':member?labels[me!.role]:'游客学习'}}</small>
            <h1>{{me?.modeOffline?'本机学习':member?me?.username:'你好，游客'}}</h1>
            <p v-if="!member&&!me?.modeOffline">登录或注册可保留游客学习记录。</p>
          </div>
          <div v-if="member&&me" class="account-actions">
            <AccountControls v-if="!offline" :key="me.id" :username="me.username" @renamed="renamed"/>
            <small v-else>联网后可修改用户名和密码</small>
            <button class="quiet" :disabled="busy" @click="logout">退出账号</button>
          </div>
          <button v-else-if="!me?.modeOffline" class="primary" @click="showSignIn">登录或注册</button>
        </div>
        <p v-if="sessionError" class="banner warning">{{sessionError}}</p>
        <section v-if="me?.role==='admin'&&!offline" class="panel admin-tools">
          <div><h2>管理后台</h2><p>当前是学习端。管理课程、账号和用户反馈，请在浏览器登录后台。</p></div>
          <button class="quiet" @click="openAdmin(true)">查看用户反馈</button>
          <button class="primary" @click="openAdmin()">进入后台<Icon name="arrow" :size="16"/></button>
        </section>
        <div class="dashboard">
          <section class="study">
            <div class="study-meta"><span>学习地图</span><span>{{offline?'经验待同步':(me?.xp??0)+' XP'}}</span></div>
            <h2>{{continueTask?.title??(tasks.length?'已完成所有关卡':'暂未加载课程')}}</h2>
            <progress v-if="tasks.length" :value="completedCount" :max="tasks.length" aria-label="已完成关卡"/>
            <p v-if="tasks.length">已完成 {{completedCount}} / {{tasks.length}} 关</p>
            <div class="actions">
              <button class="quiet" @click="continueTask?openLesson(continueTask):openPage('map')">{{continueTask?(started(continueTask.id)?'继续学习':'开始下一关'):'查看地图'}}<Icon name="arrow" :size="17"/></button>
              <button class="text-action" @click="openPage('growth')">查看成长记录</button>
            </div>
          </section>
          <section class="panel help-links">
            <button @click="openPage('questions')"><Icon name="chat"/><span>学习问答<small>搜问题，向同学请教</small></span><Icon name="chevron"/></button>
            <button @click="feedback?.suggest()"><Icon name="lightbulb"/><span>提意见<small>私下向管理员反馈使用体验</small></span><Icon name="chevron"/></button>
          </section>
        </div>
        <div class="cards">
          <DeviceSettings v-if="!isStudentWeb" :key="me?.id??'offline'" :catalog="catalog" @restored="(id:string)=>openTask(id,'submit')" @mode-changed="modeChanged"/>
          <section v-if="member&&!offline&&me&&(me.githubStatus==='verified'||me.githubStatus==='unverified')" class="panel">
            <h2>GitHub 身份</h2>
            <p v-if="me.githubStatus==='verified'">已绑定 · {{me.githubLogin}}</p>
            <template v-else>
              <p>仅申请专项评级时需要绑定。</p>
              <button class="quiet" :disabled="busy" @click="bindGitHub()">获取授权码</button>
              <div v-if="devices?.userCode" class="inset"><strong>{{devices.userCode}}</strong><div class="actions"><button class="quiet" @click="external(String(devices.verificationUri??devices.verificationURL??'https://github.com/login/device'))">打开 GitHub 授权</button><button class="primary" @click="bindGitHub(String(devices.id??devices.flowId))">我已授权</button></div></div>
            </template>
          </section>
          <section v-if="isStudentWeb&&backups.length" class="panel"><h2>同关草稿备份</h2><p>切换到备份时会保留当前草稿，不会自动提交。</p><button v-for="entry in backups" :key="entry.id" class="quiet" @click="restoreWeb(entry.id)">恢复 {{titleFor(entry.taskId)}}</button></section>
          <section v-if="isStudentWeb" class="panel web-tools">
            <div><h2>桌面学习器</h2><p>用同一账号登录，即可在电脑上验收本机作品。</p></div>
            <button v-if="installURL.startsWith('https://')" class="quiet" @click="external(installURL)">下载学习器<Icon name="arrow" :size="16"/></button>
            <p v-if="network" role="alert">{{network}} <button class="text-action" :disabled="syncing" @click="sync()">重新同步</button></p>
          </section>
          <section v-else class="panel">
            <h2>学习器</h2>
            <p>程序 v{{updater?.state?.current || appVersion}} · 课程 v{{version}}</p>
            <template v-if="updater?.state?.enabled">
              <button class="quiet" :disabled="me?.modeOffline || updater.checking || busy" @click="updater.check()">
                <Icon name="refresh" :size="16"/>{{updater.checking?'正在检查…':'检查更新'}}
              </button>
              <p role="status" v-if="me?.modeOffline">关闭「离线练习」后可检查学习器更新。</p>
              <p role="status" v-else-if="!updater.checking && updater.state.status==='latest'">学习器已是最新版本。</p>
              <p role="status" v-else-if="!updater.checking && updater.state.status==='available'">有新版本 v{{updater.state.version}}，可点「检查更新」查看。</p>
            </template>
            <p v-if="network">{{network}}</p>
            <div v-if="!me?.modeOffline" class="actions">
              <button class="quiet" :disabled="syncing" @click="sync()">同步课程</button>
              <button v-if="network" class="quiet" :disabled="syncing" @click="sync(true)">重建课程缓存</button>
            </div>
          </section>
        </div>
      </section>
      <Community v-else @signin="showSignIn" @question="openQuestion" @unread-questions="updateQuestionCount" @sync="refreshUser" :review-id="reviewFocus" @review="openPage('review',$event)" :key="[page,me?.id,me?.role].join('/')" @jobs="openJobs" :page="page" :me="me" :catalog="catalog" @jump="openNotification" @task="openTask" @people="openPage('people')"/>
    </main>
  </section>
</div>
<Feedback ref="feedback" :area="reportArea" :offline="!!me?.modeOffline"/>
<DesktopUpdate v-if="!isStudentWeb && view!=='loading'" ref="updater" :offline="!!me?.modeOffline" :can-prompt="canPromptUpdate"/>
</template>

<style scoped>
.utility .admin-link{color:var(--accent);background:#f5f1ff}
.admin-tools{display:flex;align-items:center;flex-wrap:wrap;gap:12px;margin-bottom:18px}
.admin-tools div{flex:1;min-width:min(260px,100%)}
.admin-tools p{margin:4px 0 0}
.inbox-link{position:relative}
.inbox-link i{position:absolute;top:7px;left:24px;background:#d63b54;border-radius:50%;width:9px;height:9px;box-shadow:0 0 0 2px white}
@media(max-width:790px){.inbox-link i{left:calc(50% + 5px);top:2px}}
.issue-trigger{color:#584d82;background:none;font-size:13px;display:inline-flex;gap:5px;align-items:center;white-space:nowrap;padding:7px 3px;font-weight:600}
.issue-trigger:hover{color:#6d3fea;text-decoration:underline}
.issue-trigger i{width:7px;height:7px;background:#ec7527;border-radius:50%}
.beta-label{display:inline-block;font-size:10px;line-height:1.4;letter-spacing:0;margin-left:5px;color:#613bcd;background:#f0eaff;border-radius:6px;padding:1px 5px}
@media(max-width:540px){.issue-trigger{font-size:12px}.topbar .online{display:none}}
</style>

<style scoped>
.profile strong{display:block;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
.web-tools{display:flex;align-items:center;justify-content:space-between;gap:14px;flex-wrap:wrap}
.web-tools p{margin-bottom:0}
.personal{max-width:1020px;margin:auto;overflow-wrap:anywhere}
.person{display:flex;align-items:center;gap:17px;flex-wrap:wrap;margin-bottom:26px}
.person h1{font-size:32px;margin-top:4px;letter-spacing:-.03em}
.person small,.help-links small{color:var(--muted);font-size:13px;font-weight:500}
.person>button,.account-actions{margin-left:auto}
.account-actions{display:flex;align-items:center;justify-content:flex-end;gap:8px;flex-wrap:wrap}
@media(max-width:630px){.account-actions{width:100%;justify-content:flex-start;gap:4px}.account-actions :deep(button){padding-inline:7px}}
.portrait{display:grid;place-items:center;width:70px;height:70px;border-radius:25px;background:#ebe3ff;color:#5037b0;font-size:31px;font-weight:800;transform:rotate(-4deg)}
.dashboard{display:grid;grid-template-columns:minmax(0,1.55fr) minmax(270px,1fr);gap:17px;margin-bottom:24px}
.study{background:radial-gradient(circle at 95% 130%,#9675ed 0 26%,#7855d9 26% 38%,transparent 38%),linear-gradient(120deg,#382767,#6040bf);border-radius:20px;padding:26px;color:white}
.study-meta{display:flex;justify-content:space-between;font-weight:650;font-size:14px}
.study h2{margin:20px 0 10px;font-size:24px}
.study progress{appearance:none;border:none;height:7px;width:100%;border-radius:7px;overflow:hidden;background:#ffffff40}
.study progress::-webkit-progress-bar{background:transparent}
.study progress::-webkit-progress-value{background:#b2f3ce;border-radius:7px}
.study p{font-size:13px;color:#eeeaff;margin:4px 0 18px}
.study .text-action{color:white}
.study .actions{margin-bottom:0}
.help-links{display:grid;grid-template-rows:1fr 1fr;padding-block:8px}
.help-links button{display:flex;align-items:center;gap:14px;font-weight:700;text-align:left;padding:20px 0;color:var(--dark)}
.help-links button+button{border-top:1px solid var(--line)}
.help-links button:hover{color:var(--accent)}
.help-links svg:first-child{padding:10px;width:42px;height:42px;border-radius:14px;background:#e6f7f2;color:#14765c;flex:none}
.help-links button+button svg:first-child{background:#fff1d7;color:#975903}
.help-links small{display:block;margin-top:5px}
.help-links svg:last-child{margin-left:auto;flex:none}
.personal .cards h2{font-size:17px}
.personal .cards>.panel:only-child{grid-column:1/-1}
@media(max-width:880px){.dashboard{grid-template-columns:1fr}.study{padding:20px}.person{gap:10px}.portrait{width:50px;height:50px;border-radius:16px}.person h1{font-size:24px}}
</style>
