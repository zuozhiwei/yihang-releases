<script setup lang="ts">
import {defineAsyncComponent,computed,onBeforeUnmount,onMounted,ref,watch} from 'vue'
import {cloud,desktop,external,message,renderMarkdown,isStudentWeb} from './api'
import type {Check,Local,Me,Reading,Record,Submission,SubmissionInput} from './model'
import {assess,canSubmit,checksBorrowSQL,checkTarget,hasChecks,localCheckInput,needsEvidence,readingState,replayCase,sourceHint,summary,usesMySQL} from './assessment'
import {mayRetry,pollReplay,replayInProgress} from './replay'
import {labels,dimensions,retryLabel,workLabel} from './model'
import Icon from './Icon.vue'
const PracticeScript=defineAsyncComponent(()=>import('./PracticeScript.vue'))
import AssignmentScore from './AssignmentScore.vue'
import SubmissionForm from './SubmissionForm.vue'
import RepositoryLink from './RepositoryLink.vue'
import {submissionLink,directoryError} from './submissionLink'
const props=defineProps<{item:Record; tasks:Record[]; courses:Record[]; initialTab:string; submissionId?:string; currentStatus:string; online:boolean; me?:Me}>()
const emit=defineEmits<{back:[];changed:[];local:[];next:[];people:[];settings:[];task:[id:string]}>()
const tab=ref(props.initialTab), loading=ref(true), running=ref(false), busy=ref(false), info=ref(''), history=ref<Check[]>([])
const draft=ref<Local>({}), github=ref(''), mysqlConnection=ref<HTMLInputElement|null>(null), allowRemote=ref(false)
const submissions=ref<Submission[]>([]), picked=ref<Submission>(), comments=ref<{id:string;body:string;author?:string;username?:string}[]>([])
const comment=ref(''), cloudError=ref(''), submissionOffset=ref(0)
type Round={status:string;receivedCount:number;requiredCount:number;resolution?:string
  results?:{dimension:string;level:number|null;conclusion:string;evidence:string;revokedAt?:string;revokedReason?:string}[]
  reviews?:{reviewerId:string;scores:{dimension:string;issues:string}[]}[]}
const round=ref<Round>()
const dimensionName=(id:string)=>dimensions.find(([key])=>key===id)?.[1]??id
const key='task/'+props.item.id
const inputType=computed(()=>props.item.inputType??props.item.kind)
const mysql=computed(()=>usesMySQL(props.item))
function clearConnection(){
  if(mysqlConnection.value)mysqlConnection.value.value=''
}
watch([tab,()=>props.item.id,()=>props.item.taskVersion],clearConnection,{flush:'sync'})
const hasCheck=computed(()=>hasChecks(props.item))
const localOnly=computed(()=>props.item.evaluation==='local')
const needsSource=computed(()=>needsEvidence(props.item))
const defaultSource=computed(()=>inputType.value==='web'&&!/^https?:/i.test(draft.value.target??'')||inputType.value==='database'&&!mysql.value)
const showSource=computed(()=>inputType.value!=='file'&&needsSource.value&&(!localOnly.value||!defaultSource.value||draft.value.projectDir))
const syncingCheck=ref(false)
const reportKind=computed(()=>props.item.rule?.cases?.find(c=>c.kind==='loanReport'||c.kind==='linuxReport')?.kind)
const javaCheck=computed(()=>replayCase(props.item)?.type==='java')
const dynamic=computed(()=>!!replayCase(props.item))
const hint=computed(()=>sourceHint(props.item))
const verdict=computed(()=>assess(props.item,history.value,draft.value))
const results=computed(()=>verdict.value.check?.result??[])
const past=computed(()=>history.value.filter(c=>c!==verdict.value.check))
const outcome=computed(()=>({
  unbound:'这次自测没有记录作品版本，请用自己的作品目录重新验收。',manual:props.item.kind==='rating'?'需要专项评级':'需要人工评审',waiting:'当前版本和目标尚未验收',
  passed:localOnly.value&&!props.online?'本地自测通过，进度已存本机':localOnly.value&&props.currentStatus==='已完成'?'本地自测通过，本关已完成！':'本地自测通过',
  failed:'本地自测需要修改',environment:'环境未就绪'
})[verdict.value.state])
const ready=computed(()=>canSubmit(props.item,history.value,draft.value))
const submitError=ref(''),editing=ref(false)
const latest=ref<Submission>()
const verifying=ref(false),pollExpired=ref(false),refreshPoll=ref(0)
const visible=ref(!document.hidden)
const updateVisibility=()=>{visible.value=!document.hidden}
const owns=(work:Submission)=>!work.userId||work.userId===props.me?.id
const following=computed(()=>{
  if(tab.value!=='submit'||!visible.value||editing.value||busy.value||verifying.value)return
  return [latest.value,picked.value].find(entry=>entry&&owns(entry)&&replayInProgress(entry))?.id
})
function updateSubmission(detail:Submission){
  if(latest.value?.id===detail.id)latest.value=detail
  if(picked.value?.id===detail.id)picked.value=detail
  const index=submissions.value.findIndex(entry=>entry.id===detail.id)
  if(index>=0)submissions.value[index]=detail
}
watch([following,refreshPoll],([id],_,cleanup)=>{
  pollExpired.value=false
  if(!id)return
  const stop=pollReplay(id,
    signal=>cloud<Submission>('/submissions/'+encodeURIComponent(id),'GET',undefined,signal),
    detail=>{
      // Only replace this submission. Keep drafts, history selection, comments
      // and the student's current tab intact while the server is working.
      updateSubmission(detail)
      if(!replayInProgress(detail))emit('changed')
    },
    ()=>{pollExpired.value=true})
  cleanup(stop)
})
const passedCount=computed(()=>results.value.filter(r=>r.status==='passed').length)
const showForm=computed(()=>editing.value || draft.value.outgoing || !latest.value || latest.value.status==='changes_requested')
const heading=computed(()=>{
  if(running.value)return '正在验收'
  if(tab.value==='submit'&&latest.value&&!editing.value&&!draft.value.pending){
    if(latest.value.status==='passed')return '已完成'
    return workLabel(latest.value)
  }
  if(verdict.value.state==='unbound' && props.currentStatus!=='已完成')return '需重新验收'
  if(['已完成','待重试','待评审','待核验'].includes(props.currentStatus))return props.currentStatus
  if(verdict.value.state==='manual' && ['进行中','未开始','已通旧版'].includes(props.currentStatus))return props.item.kind==='rating'?'需要专项评级':'需要人工评审'
  if(verdict.value.state==='waiting' && ['待提交','需要修改'].includes(props.currentStatus))return '等待验收'
  return props.currentStatus
})
const scope=props.item.kind==='practice'||props.item.kind==='rating'?'project':'stage'
const binding=ref<InstanceType<typeof RepositoryLink>>()
const scopeID=scope==='project'?props.item.id:props.item.stageId
const tutorialRead=computed(()=>props.me?.progress?.find(p=>p.taskId===props.item.id)?.tutorialCompletedAt)
const ai=computed(()=>props.item.aiPolicy==='encouraged'?'鼓励使用 AI':'限制使用 AI')
const courseId=ref(''), read=ref<string[]>([]), savingRead=ref(false)
const readingKey='reading/'+props.item.id
const readingPath='/me/reading/'+encodeURIComponent(props.item.id)
const courseList=computed(()=>props.courses.length?props.courses:props.item.tutorials??[])
const activeCourse=computed(()=>courseList.value.find(course=>course.id===courseId.value)??courseList.value[0])
const tutorialHTML=computed(()=>renderMarkdown(props.item.markdown,props.item.videos))
const courseHTML=computed(()=>renderMarkdown(activeCourse.value?.markdown,activeCourse.value?.videos,activeCourse.value?.id))
// Build the index from the visible headings, after platform filtering and sanitization.
const courseBody=ref<HTMLElement>()
const stepTitles=ref<string[]>([])
watch([courseBody,courseHTML],()=>{
  const headings=courseBody.value?.querySelectorAll(':scope > h2')
  stepTitles.value=headings && headings.length>=6 ? Array.from(headings,h=>h.textContent??'') : []
},{flush:'post'})
function jumpToStep(event:Event){
  const menu=event.currentTarget as HTMLSelectElement
  const heading=courseBody.value?.querySelectorAll<HTMLElement>(':scope > h2')[menu.selectedIndex-1]
  if(!heading)return
  menu.selectedIndex=0
  heading.tabIndex=-1
  heading.focus({preventScroll:true})
  heading.scrollIntoView({block:'start'})
}

const unread=computed(()=>courseList.value.filter(c=>!read.value.includes(c.id)))
const markLabel=computed(()=>{
  if(!activeCourse.value)return tutorialRead.value?'教程已读':'标记教程已读'
  if(read.value.includes(activeCourse.value.id))return '本节已读'
  if(unread.value.length>1)return '标记已读，继续下一节'
  return '完成本关阅读'+(props.online && props.item.tutorialXp && !tutorialRead.value?' · '+props.item.tutorialXp+' XP':'')
})
function applyReading(state:Reading){
  courseId.value=state.courseId
  read.value=state.read
}
async function loadReading(){
  if(!courseList.value.length||!props.item.taskVersion)return
  const saved=await desktop<Reading|null>('read',{key:readingKey})
  const shared=props.online?await cloud<Reading>(readingPath).catch(()=>undefined):undefined
  const current=readingState(props.item.taskVersion,courseList.value,...(saved?.dirty?[saved,shared]:[shared,saved]))
  applyReading(current)
  if(props.online && saved?.dirty && saved.taskVersion===current.taskVersion)await selectCourse(current.courseId)
  else if(shared){
    await desktop('save',{key:readingKey,value:current})
    if(!unread.value.length&&!tutorialRead.value)await finishTutorial()
  }
}
async function selectCourse(id:string,mark=false){
  if(!props.item.taskVersion||savingRead.value)return
  savingRead.value=true
  info.value=''
  try{
    const next=mark?courseList.value.find(c=>c.id!==id && !read.value.includes(c.id))?.id:undefined
    const state:Reading={taskVersion:props.item.taskVersion,courseId:next??id,read:mark?[...new Set([...read.value,id])]:read.value}
    await desktop('save',{key:readingKey,value:{...state,dirty:true}})
    applyReading(state)
    if(!props.online)info.value='阅读进度已存本机，联网后同步。'
    else try{
      const shared=await cloud<Reading>(readingPath,'PUT',state)
      applyReading(shared)
      await desktop('save',{key:readingKey,value:shared})
      if(!unread.value.length&&!tutorialRead.value)await finishTutorial()
    }catch(e){info.value='阅读位置已保留，重新打开本关时再同步。'+message(e)}
    if(next)document.getElementById('lesson-courses-title')?.scrollIntoView({block:'start'})
  }catch(e){info.value=message(e)}finally{savingRead.value=false}
}
async function save() {
  await desktop('save',{key,value:draft.value})
  emit('local')
}
async function saveDraft() {
  try { await save();if(!running.value&&!busy.value)info.value='草稿已保存到此设备。' } catch(e){info.value=message(e)}
}
async function saveSubmission(){
  try{await save()}catch(e){submitError.value=message(e)}
}
async function loadHistory() {
  history.value=(await desktop<Check[]>('checks',{taskId:props.item.id}))??[]
  if(isStudentWeb)emit('local')
}
async function openSubmit(){
  tab.value='submit'
  info.value=''
  submitError.value=''
  if(hasCheck.value)await loadHistory().catch(e=>{history.value=[];info.value=message(e)})
  await loadSubmissions()
  emit('changed')
}
async function loadSubmissions(offset=0) {
  if(!props.online)return
  try {
    const previous=picked.value?.id??props.submissionId
    submissions.value=(await cloud<{items:Submission[]}>('/submissions?taskId='+encodeURIComponent(props.item.id)+'&limit=12&offset='+offset)).items
    if(offset===0)latest.value=submissions.value.find(x=>x.taskVersion===props.item.taskVersion)
    submissionOffset.value=offset
    cloudError.value=''
    const current=previous?submissions.value.find(w=>w.id===previous)??{id:previous}:submissions.value[0]
    if(current)await viewSubmission(current)

  } catch(e){cloudError.value=message(e)}
}
function workLink(work:Submission){
  const repo=work.repositoryUrl||work.repository
  if(repo&&work.commitSha)return repo+'/tree/'+work.commitSha+'/'+(work.directory??'').split('/').map(encodeURIComponent).join('/')
  return work.sourceUrl||repo||''
}
let viewRequest=0
async function viewSubmission(entry:Pick<Submission,'id'>) {
  const request=++viewRequest
  comments.value=[];round.value=undefined
  try {
    const detail=await cloud<Submission>('/submissions/'+entry.id)
    if(request!==viewRequest)return
    picked.value=detail
    updateSubmission(detail)
  } catch(e){cloudError.value=message(e);return}
  try {
    const id=picked.value.ratingId
    if(id && (picked.value.userId===props.me?.id||props.me?.role==='admin')) {
      const data=await cloud<Round>('/ratings/'+id)
      if(request===viewRequest)round.value=data
    }
  } catch(e){cloudError.value=message(e)}
  try { const data=await cloud<{items:typeof comments.value}>('/submissions/'+entry.id+'/comments');if(request===viewRequest)comments.value=data.items }
  catch(e){cloudError.value=message(e)}
}
async function choose(field:'projectDir'|'target'|'databasePath',mode:string) {
  try { const path=await desktop<string>('choose',{key:mode});if(path){draft.value[field]=path;await save()} }
  catch(e){info.value=message(e)}
}
async function syncResult(){
  const report=summary(props.item,history.value,draft.value)
  if(!report||syncingCheck.value||isStudentWeb)return
  if(!props.online){
    info.value=localOnly.value&&report.status==='passed'?'可以继续下一关，联网后同步验收结果并确认 XP。':'验收结果已存本机。'
    emit('changed')
    return
  }
  syncingCheck.value=true
  try{
    await cloud('/me/checks/'+encodeURIComponent(props.item.id),'PUT',report)
    if(localOnly.value){
      info.value='验收结果已同步。'
      emit('changed')
    }
  }catch(e){
    if(localOnly.value)emit('changed')
    const retry=localOnly.value&&report.status==='passed'?'请联网后点“同步验收结果”。':'请联网后重新验收。'
    info.value='结果已存本机，尚未同步。'+retry+message(e)
  }finally{syncingCheck.value=false}
}
async function refreshResults(){
  try{await loadHistory();emit('changed');info.value='已刷新当前版本的验收结果。'}
  catch(e){history.value=[];info.value=message(e)}
}
async function check() {
  if(running.value||syncingCheck.value||!hasCheck.value||isStudentWeb)return
  running.value=true;info.value=''
  try {
    const target=checkTarget(props.item,draft.value)
    await save()
    info.value=''
    history.value=[]
    await desktop('run',{taskId:props.item.id,input:localCheckInput(props.item,draft.value,allowRemote.value,mysqlConnection.value)})
    draft.value.checkedTarget=target
    draft.value.checkedDirectory=draft.value.projectDir??''
    await save()
    await loadHistory()
    await syncResult()
  } catch(e){info.value=message(e)}
  finally{clearConnection();running.value=false;emit('local')}
}
async function inspect() {
  submitError.value='';github.value=''
  try {
    let dir=draft.value.projectDir
    if(!dir&&inputType.value==='web'&&draft.value.target&&!/^https?:/i.test(draft.value.target))dir=parentDir(draft.value.target)
    if(!dir&&inputType.value==='database'&&draft.value.databasePath)dir=parentDir(draft.value.databasePath)
    if(!dir)dir=await desktop<string>('choose',{key:'directory'})
    if(!dir)return
    const state=await desktop<{repository:string;sha:string;dirty:boolean;unpushed:boolean;tracking:boolean;directory:string}>('git',{input:{projectDir:dir}})
    if(!state.repository)throw new Error('请先把作品推送到公开 GitHub 仓库，或直接粘贴本次提交链接。')
    if(state.unpushed)throw new Error('当前提交尚未推送，请先推送到 GitHub。')
    draft.value.repository=state.repository+'/commit/'+state.sha
    draft.value.commitSha=''
    if(state.directory)draft.value.directory=state.directory
    github.value='已读取本机提交 '+state.sha.slice(0,8)+'。'+(state.dirty?'还有未提交的修改，请核对后再交作业。':'')+(!state.tracking?'请确认该版本已推送。':'')
    await saveSubmission()
  } catch(e){submitError.value=message(e)}
}
function parentDir(file:string) {
  return file.slice(0,Math.max(0,file.lastIndexOf('/'),file.lastIndexOf(String.fromCharCode(92))))
}
async function submit() {
  if(localOnly.value||busy.value||running.value)return
  busy.value=true;info.value='';submitError.value=''
  try {
    if (!draft.value.outgoing) {
      if(hasCheck.value)await loadHistory()
      if(!ready.value){submitError.value='请先通过当前版本的全部验收。';return}
      const ref=submissionLink(draft.value.repository,draft.value.commitSha)
      const pathError=directoryError(draft.value.directory,!!props.item.directory&&props.item.directory!=='.')
      if(ref.error||pathError){submitError.value=ref.error||pathError;return}
      const selfTest=summary(props.item,history.value,draft.value)
      draft.value.outgoing={
        taskId:props.item.id,taskVersion:props.item.taskVersion,repository:ref.repository,commitSha:ref.commitSha,
        directory:draft.value.directory?.trim()??'',notes:draft.value.notes??'',aiNotes:draft.value.aiNotes??'',idempotencyKey:crypto.randomUUID(),selfTest
      } satisfies SubmissionInput
    }
    draft.value.pending=true
    await save()
    if(!props.online){info.value='作业草稿已保存在这台电脑上，联网后请重试提交。';return}
    const entry=await cloud<Submission>('/submissions','POST',draft.value.outgoing)
    draft.value.pending=false;draft.value.outgoing=undefined
    editing.value=false
    picked.value=entry;latest.value=entry
    await save();await loadSubmissions();emit('changed')
  } catch(e){
    const code=(e as {code?:string})?.code
    // A definitive refusal can be corrected in place. Only ambiguous network
    // failures retain the exact payload and idempotency key for replay.
    if(code && /^(WORKTREE_|REMOTE_CHECK_|GITHUB_|SELF_TEST_|REPLAY_BUSY|INVALID_INPUT|CONFLICT|VERIFIED_GITHUB_REQUIRED)/.test(code)){
      draft.value.pending=false;draft.value.outgoing=undefined
      await saveSubmission()
    }
    submitError.value=message(e)
    if(code==='CONFLICT'&&submitError.value.includes('仓库'))void binding.value?.open()
  } finally{busy.value=false}
}
async function editSubmission() {
  editing.value=true
  submitError.value='';github.value=''
  if(!draft.value.outgoing){draft.value.repository='';draft.value.commitSha=''}
  draft.value.pending=false
  draft.value.outgoing=undefined
  await saveSubmission()
}
async function finishTutorial() {
  if(scope!=='stage'||!props.item.taskVersion) return
  try {
    await desktop('progress',{taskId:props.item.id,taskVersion:props.item.taskVersion,completed:true})
    if(!props.online){info.value='教程进度已保存在本机，联网后同步。';return}
    try {await desktop('sendProgress');emit('changed');info.value='教程阅读进度已同步。' }
    catch {info.value='教程进度已保存在本机，联网后同步。'}
  } catch(e){info.value=message(e)}
}
async function verify(work:Submission) {
  if(verifying.value||busy.value||!owns(work)||!mayRetry(work))return
  verifying.value=true
  info.value=''
  try{
    const entry=await cloud<Submission>('/submissions/'+encodeURIComponent(work.id)+'/verify','POST',{})
    updateSubmission(entry)
    emit('changed')
  }catch(e){info.value=message(e)}
  finally{verifying.value=false}
}
async function addComment() {
  if(!picked.value||!comment.value.trim()) return
  try { await cloud('/submissions/'+picked.value.id+'/comments','POST',{body:comment.value,idempotencyKey:crypto.randomUUID()});comment.value='';await viewSubmission(picked.value) }
  catch(e){info.value=message(e)}
}
async function applyRating(id:string) {
  try {await cloud('/ratings','POST',{submissionId:id});await loadSubmissions();info.value='已申请专项评级。'}
  catch(e){info.value=message(e)}
}
function followLink(event:MouseEvent) {
  const target=(event.target as HTMLElement).closest('a')
  if(!target) return
  if (target.href.startsWith('https://')) {event.preventDefault();void external(target.href).catch(e=>{info.value=message(e)})}
}
onBeforeUnmount(()=>{
  clearConnection()
  document.removeEventListener('visibilitychange',updateVisibility)
})
onMounted(async()=>{
  document.addEventListener('visibilitychange',updateVisibility)
  if(!hasCheck.value && tab.value==='local') tab.value='submit'
  try {
    draft.value=(await desktop<Local|null>('read',{key}))??{}
    if(!localOnly.value)draft.value.directory??=props.item.directory
    draft.value.seen=true
    await save()
    if(hasCheck.value) await loadHistory()
    await loadReading()
  } catch(e){info.value=message(e)}
  finally{loading.value=false}
  if(tab.value==='submit') await loadSubmissions()
})
</script>

<template>
  <button class="back text-action" @click="emit('back')"><Icon name="back" :size="17"/>返回</button>
  <div class="page-heading"><div><p class="eyebrow">{{item.kind==='rating'?'专项评级':item.kind==='practice'?'项目挑战':'当前关卡'}}</p><h1>{{item.title}}</h1><p>{{item.summary||item.goal}}</p></div><span class="tag" :class="{warning:heading==='需要修改'}">{{heading}}</span></div>
  <nav class="tabs" aria-label="关卡页面"><button :class="{chosen:tab==='content'}" @click="tab='content'">任务与教程</button><button v-if="hasCheck" :class="{chosen:tab==='local'}" @click="tab='local'">{{isStudentWeb?'桌面验收':'本地验收'}}</button><button v-if="!localOnly||submissionId" :class="{chosen:tab==='submit'}" @click="openSubmit()">{{localOnly?'旧版反馈':'提交与反馈'}}</button></nav>
  <div v-if="info" class="banner" :class="{warning:/尚未|失败|重试|请先/.test(info)}" role="status" >{{info}}</div><div v-if="loading" class="empty">正在加载本地记录…</div>
  <div v-else class="lesson-grid">
    <section v-if="tab==='content'" class="panel lesson-content">
      <template v-if="item.summary && item.goal && item.summary.trim()!==item.goal.trim()">
        <h2>要做到什么程度？</h2><p>{{item.goal}}</p>
      </template>
      <template v-if="item.prerequisites?.length"><h3>开始前的准备</h3><ul><li v-for="s in item.prerequisites" :key="s">{{s}}</li></ul></template>
      <h3>任务要求</h3><ul><li v-for="s in item.requirements" :key="s">{{s}}</li></ul>
      <div v-if="tutorialHTML">
        <h3>{{activeCourse ? '关卡说明' : '教程步骤'}}</h3>
        <div class="markdown" @click="followLink" v-html="tutorialHTML"></div>
      </div>
      <section v-if="activeCourse" class="lesson-courses" aria-labelledby="lesson-courses-title">
        <h3 id="lesson-courses-title">本关课程 · 已读 {{read.length}} / {{courseList.length}}</h3>
        <nav v-if="courseList.length>1" class="course-switcher" aria-label="本关课程">
          <button v-for="(course,index) in courseList" :key="course.id" :aria-pressed="course.id===activeCourse.id"
            :disabled="savingRead" @click="selectCourse(course.id)"><span>{{read.includes(course.id)?'✓':index+1}}</span>{{course.title}}</button>
        </nav>
        <article :key="activeCourse.id" class="course-section">
          <h4>{{activeCourse.title}}</h4>
          <p v-if="activeCourse.summary">{{activeCourse.summary}}</p>
          <label v-if="stepTitles.length" class="step-picker">跳到步骤
            <select aria-label="跳到步骤" @change="jumpToStep">
              <option disabled selected>选择要看的步骤</option>
              <option v-for="(title,index) in stepTitles" :key="index">{{title}}</option>
            </select>
          </label>
          <div ref="courseBody" class="markdown" @click="followLink" v-html="courseHTML"></div>
          <p v-if="isStudentWeb&&activeCourse.id==='file-workspace-lesson'">
            <a class="text-action" href="/learn/assets/workspace-checklist.txt" download="workspace-checklist.txt">下载工作区练习清单</a>
            把清单存到 assets 文件夹里，做完一项就打个勾。
          </p>
          <div v-if="activeCourse.resources?.length" class="course-links">
            <button v-for="resource in activeCourse.resources" :key="resource.url" class="text-action" @click="external(resource.url)">{{resource.title}}</button>
          </div>
        </article>
      </section>
      <p v-if="!activeCourse && !tutorialHTML">本关暂未添加课程，可以直接查看任务要求。</p>
      <details v-if="item.contract"><summary>接口契约</summary><div class="markdown" @click="followLink" v-html="renderMarkdown(item.contract)"></div></details>
      <template v-if="item.milestones?.length"><h3>项目里程碑</h3><ol><li v-for="m in item.milestones" :key="m.title"><strong>{{m.title}}</strong><p>{{m.description}}</p><button v-for="task in tasks.filter(t=>m.taskIds?.includes(t.id))" :key="task.id" class="text-action" @click="emit('task',task.id)">{{task.title}}</button></li></ol></template>
      <template v-if="item.resources?.length"><h3>参考资料</h3><button v-for="v in item.resources" :key="v.url" class="text-action" @click="external(v.url)">{{v.title}}</button></template>
      <button v-if="scope==='stage'&&(activeCourse||tutorialHTML)" class="quiet" :disabled="savingRead||(activeCourse?read.includes(activeCourse.id):Boolean(tutorialRead))" @click="activeCourse?selectCourse(activeCourse.id,true):finishTutorial()">{{markLabel}}</button>
      <button v-if="activeCourse&&read.includes(activeCourse.id)&&unread.length" class="text-action" :disabled="savingRead" @click="selectCourse(unread[0].id)">继续未读课程</button>
      <h3>验收标准</h3><ul><li v-for="s in item.standards" :key="s">{{s}}</li></ul>
      <details v-if="item.commonErrors?.length"><summary>常见错误</summary><ul><li v-for="s in item.commonErrors" :key="s">{{s}}</li></ul></details>
      <details v-for="dimension in item.rubric" :key="dimension.id"><summary>{{dimension.title}} · 最高 {{dimension.maxLevel}} 级</summary><ol><li v-for="level in dimension.levels" :key="level">{{level}}</li></ol><p v-for="criterion in dimension.criteria" :key="criterion">{{criterion}}</p><p v-for="required in dimension.required" :key="required">必达：{{required}}</p></details>
    </section>
    <section v-else-if="tab==='local'" class="panel">
      <PracticeScript v-if="reportKind" :key="reportKind" :kind="reportKind"/>
      <template v-if="isStudentWeb">
        <h2>在桌面学习器验收</h2>
        <p v-if="mysql">请使用已运行 MySQL 的电脑和本机只读账号。请勿向公网开放数据库端口，也不要在网页或 GitHub 填写连接信息。</p>
        <p>在桌面学习器登录同一账号，打开「{{item.title}}」运行本地验收。{{localOnly?'全部通过并同步后自动通关，回到这里刷新结果就能看到进度。':'回到这里刷新结果即可提交。'}}网页不会读取你的文件、数据库和本地服务。</p>
        <p v-if="me?.role==='guest'">请先注册，保留学习进度。</p>
        <div class="actions"><button class="quiet" @click="emit('settings')">账号与下载</button><button class="primary" @click="refreshResults()">刷新验收结果</button><button class="quiet" v-if="ready" @click="openSubmit()">去提交</button></div>
      </template>
      <template v-else>
      <h2>本地验收</h2>
      <p v-if="localOnly">先保存练习，<template v-if="inputType==='file'&&item.directory&&item.directory!=='.'">选中 <code>{{item.directory}}</code> 文件夹，</template>再点“开始验收”。文件留在你的电脑上，只同步文件摘要和检查结果。</p>
      <p v-else>选择本关作品，保存修改后再验收。只同步文件摘要和检查结果，提交时会核对 GitHub 上的同一目录。</p>
      <p v-if="javaCheck" class="inset">点“开始验收”后，学习器会在临时目录用 JDK 21 编译并运行 Main.java，检查 12 组输入。请只选择自己写的练习程序。</p>
      <p v-if="item.id==='css-layout'" class="inset">选择同时包含 index.html 和 style.css 的文件夹。学习器会打开浏览器，检查四种窗口宽度和 Tab 键焦点。</p>
      <fieldset class="submission-inputs" :disabled="running||syncingCheck">
      <label v-if="inputType==='file'">工程目录<div class="input-row"><input v-model="draft.projectDir" placeholder="工程目录的绝对路径" @change="saveDraft"><button class="quiet" @click="choose('projectDir','directory')">选择目录</button></div></label>
      <label v-if="inputType==='web'||inputType==='http'">本地访问地址或网页文件<div class="input-row"><input v-model="draft.target" placeholder="http://127.0.0.1:3000" @change="saveDraft"><button v-if="inputType==='web'" class="quiet" @click="choose('target','file')">选择文件</button></div></label>
      <label v-if="(inputType==='web'||inputType==='http')&&(!localOnly||item.rule?.cases?.some(c=>c.allowRemote))" class="checkbox"><input v-model="allowRemote" type="checkbox">明确允许配置所支持的远端部署地址</label>
      <label v-if="inputType==='database'&&!mysql">SQLite 练习库<div class="input-row"><input v-model="draft.databasePath" @change="saveDraft"><button class="quiet" @click="choose('databasePath','file')">选择文件</button></div></label>
      <template v-if="inputType==='database'&&mysql">
        <p>请先在本机启动已有的 MySQL，准备好练习库。建议使用只读账号，请勿向公网开放数据库端口。</p>
        <p v-if="checksBorrowSQL(item)">学习器会只读检查真实外键和借阅汇总，并运行作品目录中的 queries.sql 核对结果。</p>
        <label>本机 MySQL 练习库连接字符串
          <input ref="mysqlConnection" type="password" autocomplete="off" :spellcheck="false" maxlength="4096" aria-describedby="mysql-help" placeholder="student:密码@tcp(127.0.0.1:3306)/practice">
        </label>
        <p id="mysql-help">连接信息只用于本次本地验收，使用后立即清空，不保存、不上传。</p>
      </template>
      <p v-if="showSource&&!defaultSource&&!mysql">请选择运行中服务对应的源码目录。<template v-if="!localOnly">提交后，系统将拉取 GitHub 固定版本，在隔离环境重新验收。</template></p>
      <label v-if="showSource">作品源码目录{{defaultSource?'（默认使用所选文件的目录）':'（必填）'}}
        <div class="input-row"><input v-model="draft.projectDir" :placeholder="localOnly?'选择本关练习文件夹':'选择与 GitHub 作品目录对应的本地文件夹'" @change="saveDraft"><button class="quiet" @click="choose('projectDir','directory')">选择目录</button></div>
      </label>
      </fieldset>
      <div class="actions">
        <button class="primary" :disabled="running||syncingCheck" @click="check">{{syncingCheck?'同步中…':running?'验收运行中…':'开始验收'}}</button>
        <button v-if="running&&!syncingCheck" class="quiet" @click="desktop('cancel')">取消验收</button>
        <button v-if="ready&&!running" class="quiet" @click="openSubmit()">去提交</button>
        <button v-if="online&&localOnly&&!running&&verdict.state==='passed'&&currentStatus!=='已完成'" class="quiet" :disabled="syncingCheck" @click="syncResult()">同步验收结果</button>
      </div>
      </template>
      <p v-if="item.evaluation==='manual'">本地检查全过且{{mysql?'GitHub 版本核验通过':dynamic?'隔离复验通过':'作品核验一致'}}后获得功能分 60 分，剩余 40 分由评审人打分。</p>
      <p v-if="!results.length&&!running">{{outcome}}</p>
      <div v-if="results.length&&!running" class="inset" :class="{'check-failed':verdict.state!=='passed'}"><div role="status"><h3>{{outcome}}</h3></div><div v-for="result in results" :key="result.caseId" class="result"><span class="tag" :class="{warning:result.status!=='passed'}">{{result.status==='passed'?'通过':labels[result.status]??result.status}}</span><span>{{result.message}}</span><details v-if="!isStudentWeb"><summary>详情 · {{result.durationMs}} ms</summary><pre>{{JSON.stringify(result,null,2)}}</pre></details></div></div>
      <button v-if="localOnly&&!running&&(currentStatus==='已完成'||!online&&verdict.state==='passed')" class="primary" @click="emit('next')">继续下一关 <Icon name="arrow" :size="16"/></button>
      <details v-if="past.length"><summary>历史验收记录</summary><details v-for="(entry,index) in past" :key="index"><summary>{{entry.createdAt}} · 关卡 v{{entry.taskVersion}} · 规则 v{{entry.ruleVersion}}</summary><pre>{{JSON.stringify(entry.result,null,2)}}</pre></details></details>
    </section>
    <section v-else class="panel">
      <p v-if="!online" class="banner">离线时可填写和保存草稿。联网后才能提交作品、查看反馈。</p>
      <p v-if="cloudError" class="banner warning" role="alert">{{cloudError}}</p>
      <AssignmentScore v-if="latest&&!editing" :work="latest"/>
      <div v-if="following&&pollExpired" class="banner" role="status">
        自动刷新已暂停，{{mysql?'SQL 核验':'复验'}}仍可在后台完成。<button class="text-action" @click="refreshPoll++">继续刷新结果</button>
      </div>
      <div v-if="latest&&!showForm" class="actions">
        <button v-if="latest.status==='passed'&&scope==='stage'" class="primary" @click="emit('next')">继续下一关 <Icon name="arrow" :size="16"/></button>
        <button v-if="latest.status==='pending_review'" class="quiet" @click="openSubmit()">刷新评审结果</button>
        <button v-if="owns(latest)&&mayRetry(latest)" class="primary" :disabled="busy||verifying" @click="verify(latest)">{{verifying?'正在重试…':retryLabel(latest)}}</button>
        <button v-if="!replayInProgress(latest)" class="quiet" :disabled="busy||verifying" @click="editSubmission">提交新版本</button>
      </div>
      <SubmissionForm v-if="!localOnly&&showForm" v-model="draft" :item="item" :ready="ready" :busy="busy||running" :github="github"
        :outcome="outcome" :passed-count="passedCount" :revising="!!latest" :error="submitError" @save="saveSubmission" @inspect="inspect"
        @submit="submit" @local="tab='local'" @edit="editSubmission" @clear-error="submitError='';github=''"/>
      <RepositoryLink v-if="online&&!localOnly&&scopeID&&!draft.outgoing" ref="binding" :scope="scope" :scope-id="scopeID" :link="draft.repository" :disabled="busy||verifying||running||replayInProgress(latest)" @changed="submitError=''"/>
      <h3 v-if="submissions.length||submissionOffset">历史提交</h3>
      <div v-for="entry in submissions" :key="entry.id" class="submission-line"><button class="text-action" @click="viewSubmission(entry)">{{entry.commitSha?.slice(0,10)||entry.id}} · {{entry.createdAt?new Date(entry.createdAt).toLocaleString('zh-CN',{hour12:false}):''}}</button><strong v-if="entry.grade?.total!=null">{{entry.grade.total}} 分</strong><span class="tag" :class="{warning:entry.status==='changes_requested'}">{{workLabel(entry)}}</span></div>
      <div class="actions"><button v-if="submissionOffset" class="quiet" @click="loadSubmissions(Math.max(0,submissionOffset-12))">上一页</button><button v-if="submissions.length===12" class="quiet" @click="loadSubmissions(submissionOffset+12)">下一页</button></div>
      <div v-if="picked" class="inset"><h3>提交详情与反馈</h3><button v-if="picked.sourceUrl || picked.repositoryUrl || picked.repository" class="text-action" @click="external(workLink(picked))">查看 GitHub 固定版本</button><p>{{picked.notes}}</p><p v-if="picked.aiNotes">AI 使用：{{picked.aiNotes}}</p><AssignmentScore v-if="picked.id!==latest?.id||editing" :work="picked"/>
        <details><summary>固定版本</summary><p class="mono">{{picked.commitSha}}</p><p>任务 v{{picked.taskVersion}} · 规则 v{{picked.ruleVersion}} · 标准 v{{picked.rubricVersion}}</p><div v-if="picked.snapshot?.markdown || picked.snapshot?.videos?.length" class="markdown" @click="followLink" v-html="renderMarkdown(picked.snapshot.markdown,picked.snapshot.videos)"></div>
          <details v-for="course in picked.snapshot?.tutorials" :key="course.id" class="snapshot-course">
            <summary>{{course.title}}</summary>
            <p v-if="course.summary">{{course.summary}}</p>
            <div class="markdown" @click="followLink" v-html="renderMarkdown(course.markdown,course.videos,course.id)"></div>
            <button v-for="resource in course.resources" :key="resource.url" class="text-action" @click="external(resource.url)">{{resource.title}}</button>
          </details>
        </details>
        <div class="actions"><button v-if="owns(picked)&&mayRetry(picked)&&picked.id!==latest?.id" class="quiet" :disabled="busy||verifying||replayInProgress(latest)" @click="verify(picked)">{{retryLabel(picked)}}</button><button v-if="owns(picked)&&item.kind==='rating'&&picked.status==='rating_pending'&&!picked.ratingId&&!picked.ratingBlocked" class="quiet" :disabled="me?.githubStatus!=='verified'" @click="applyRating(picked.id)">申请专项评级</button></div>
        <p v-if="picked.ratingBlocked" class="banner" role="status">作品已保留，合格评审人到位后就能申请专项评级。<button class="text-action" @click="viewSubmission(picked)">刷新申请状态</button></p>
        <p v-if="picked.needsReviewer" class="banner warning">暂时没有合格的评审人。已通知平台安排课程评审人，无需重新提交。</p>
        <div v-if="round"><h3>评级进度 · {{labels[round.status]??round.status}} · {{round.receivedCount}} / {{round.requiredCount}}</h3>
          <p v-if="round.resolution">{{round.resolution}}</p>
          <p v-for="r in round.results" :key="r.dimension"><strong>{{dimensionName(r.dimension)}} · {{r.revokedAt?'已撤销':r.level!=null?'Lv.'+r.level:(labels[r.conclusion]??r.conclusion)}}</strong> {{r.revokedReason||r.evidence}}</p>
          <template v-for="review in round.reviews" :key="review.reviewerId">
            <p v-for="score in review.scores.filter(s=>s.issues)" :key="score.dimension">{{dimensionName(score.dimension)}} · {{score.issues}}</p>
          </template>
        </div>
        <h3>任务留言</h3><p v-for="entry in comments" :key="entry.id">{{entry.author||entry.username}} {{entry.body}}</p><textarea v-model="comment" aria-label="任务留言" placeholder="写下关于这次提交的问题或说明"></textarea><button class="quiet" :disabled="!comment.trim()" @click="addComment">发送留言</button>
      </div>
    </section>
    <aside class="panel lesson-side">
      <h2>{{localOnly?'练习清单':'交付清单'}}</h2>
      <p v-if="localOnly&&!online">在这台电脑上验收通过即可继续练习。联网后同步结果，无需上传作品。</p>
      <p v-else-if="localOnly">用桌面学习器检查下列内容。全部通过并同步后即可通关，无需上传作品。</p>
      <p v-else-if="!hasCheck&&tab!=='submit'">{{outcome}}，请准备好作品后提交。</p>
      <ul><li v-for="s in item.deliverables" :key="s">{{s}}</li></ul>
      <p v-if="item.directory">建议目录 <code>{{item.directory}}</code></p>
      <div v-if="hint" class="source-hint"><strong>GitHub 需要提交哪些文件？</strong><p>{{hint}}</p></div>
      <div class="inset"><strong>{{ai}}</strong><p>{{item.aiScope}}</p></div>
      <button v-if="tab==='content' && hasCheck" class="primary wide" @click="tab='local'">{{isStudentWeb?'桌面验收':'开始验收'}}</button>
      <button v-else-if="tab==='content'&&!localOnly" class="primary wide" @click="openSubmit()">去提交</button>
      <button v-if="currentStatus==='已完成'&&tab!=='submit'&&(!localOnly||tab==='content')" class="quiet wide" @click="emit('next')">继续下一关</button>
    </aside>
  </div>
</template>

<style scoped>
.source-hint{padding:12px 0;border-top:1px solid var(--line);overflow-wrap:anywhere}
.source-hint p{font-size:14px;margin:5px 0 0}
.check-failed{background:#fff7ed;border:1px solid #f2d4ad;color:#713c10}
.check-failed .result{border-color:#f2d4ad}

</style>
