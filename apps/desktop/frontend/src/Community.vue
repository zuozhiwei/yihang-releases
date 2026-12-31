<script setup lang="ts">
import {computed,nextTick,onMounted,ref} from 'vue'
import {cloud,external,message} from './api'
import type {Batch,Me,Record,Submission} from './model'
import {labels,studentMySQL,evaluationLabel,reviewSources} from './model'
import {isMicro,stageGroups} from './learningRoute'
import GraduationHistory from './GraduationHistory.vue'
import OrganizationDialog from './OrganizationDialog.vue'
import PeerAvatar from './PeerAvatar.vue'
import MentorPicker from './MentorPicker.vue'
import GrowthDashboard from './GrowthDashboard.vue'
import ReplayReport from './ReplayReport.vue'
import AssignmentScorecard from './AssignmentScorecard.vue'
import type {AssignmentReview} from '../../../../packages/contracts/grades'
import Icon from './Icon.vue'

const props=defineProps<{page:string;me?:Me;catalog?:Batch;reviewId?:string}>()
const emit=defineEmits<{signin:[];question:[questionId:number,noticeId?:number];unreadQuestions:[count:number];jump:[id:string,taskId?:string];task:[id:string];people:[];sync:[];review:[id:string];jobs:[id?:string,groupId?:string]}>()
type Mentor={id:string;username:string;xp:number;status:'pending'|'confirmed'|'ended';studentId:string;mentorId:string;requestedBy:string}
type Member={
  userId:string; username:string; role:string; duty:string
  workStatus?:string; workVersion?:number; submissionId?:string
}
type Organization={
  id:string; title:string; role:string; ownerId:string; ownerName:string; kind:string; inviteCode?:string; projectId?:string; notes?:string
}
type OrganizationDetail=Organization & {
  canManage:boolean; memberCount:number; assignmentCount:number; members:Member[]
  assignments:{taskId:string;taskVersion:number}[]
}
type Notice={id:number;questionId?:number;jobId?:string;kind:string;message:string;submissionId?:string;taskId?:string;readAt?:string}
type Score={dimension:string;level:number|null;conclusion:string;requiredMet:boolean;evidence:string;issues:string}
type Round={
  id:string;status:string;submissionId:string;taskId:string;userId:string;assigned:boolean;snapshot?:Record
  receivedCount:number;requiredCount:number;resolution?:string
  reviews?:{reviewerId:string;evidence:string;scores:Score[]}[]
  results?:{dimension:string;level:number|null;conclusion:string;evidence:string;revokedAt?:string;revokedReason?:string}[]
}
type Work=Submission & {username?:string}
const mentors=ref<Mentor[]>([]),orgs=ref<Organization[]>([]),notifications=ref<Notice[]>([]),reviews=ref<Work[]>([]),rounds=ref<Round[]>([])
const error=ref(''),info=ref(''),loading=ref(false),saving=ref(false)
const picker=ref<InstanceType<typeof MentorPicker>>()
const inviting=ref(false),ending=ref('')
const orgDialog=ref<InstanceType<typeof OrganizationDialog>>()
const orgPanel=ref<HTMLElement>()
const assigning=ref(false)
let detailRequest=0
const organization=ref<OrganizationDetail>(),assignedTask=ref(''),tracking=ref(''),editing=ref<Member>()
const selectedReview=ref<Work>()
let focusReview=props.reviewId
const round=ref<Round>(),evidence=ref(''),scores=ref<Score[]>([])
const offset=ref(0),memberOffset=ref(0),assignmentOffset=ref(0),size=20
const listPath=computed(()=>'?limit='+size+'&offset='+offset.value)
const mayOrganize=computed(()=>props.me?.role==='admin'||props.me?.role==='mentor')
const signedIn=computed(()=>props.me && props.me.role!=='guest')
const titleText=computed(()=>props.page==='people'?'师父与同学':props.page==='messages'?'消息':'评审与评级')
const tasks=computed(()=>[...(props.catalog?.upserts.tasks??[]),...(props.catalog?.upserts.projects??[])])
const taskGroups=computed(()=>stageGroups(props.catalog).filter(group=>group.items.length))
const task=(id:string)=>tasks.value.find(t=>t.id===id)
const taskName=(id:string)=>task(id)?.title??id
const roles:{[key:string]:string}={owner:'创建者',member:'成员',leader:'组长'}
const workStates:{[key:string]:string}={...labels,not_started:'未开始',in_progress:'学习中'}
const mayPage=computed(()=>[orgs.value,notifications.value,reviews.value,rounds.value].some(items=>items.length===size))
const relationByUser=computed(()=>new Map(mentors.value.map(m=>[m.id,m])))
const relationToOwner=computed(()=>relationByUser.value.get(organization.value?.ownerId??''))
const groups=computed(()=>[
  {title:'等我确认',tone:'waiting',items:mentors.value.filter(m=>m.status==='pending'&&m.requestedBy!==props.me?.id)},
  {title:'我的师父',tone:'mentor',items:mentors.value.filter(m=>m.status==='confirmed'&&m.studentId===props.me?.id)},
  {title:'我的徒弟',tone:'student',items:mentors.value.filter(m=>m.status==='confirmed'&&m.mentorId===props.me?.id)},
  {title:'我发出的申请',tone:'sent',items:mentors.value.filter(m=>m.status==='pending'&&m.requestedBy===props.me?.id)}
].filter(group=>group.items.length))
function pendingLabel(item:Mentor){
  const mine=item.requestedBy===props.me?.id
  if(item.mentorId===props.me?.id)return mine?'收徒邀请':'想拜你为师'
  return mine?'拜师申请':'邀请你成为徒弟'
}
const student=ref<{id:string;username:string;apprentice:boolean}>()
let returnButton:HTMLElement|undefined,returnY=0
function seeGrowth(id:string,name:string,event:MouseEvent){
  if(!signedIn.value||props.page!=='people'||props.me?.id===id)return
  returnButton=event.currentTarget as HTMLElement
  returnY=window.scrollY
  const link=relationByUser.value.get(id)
  student.value={id,username:name,apprentice:link?.status==='confirmed'&&link.mentorId===props.me?.id}
  void nextTick(()=>window.scrollTo(0,0))
}
function closeGrowth(){
  student.value=undefined
  void nextTick(()=>{
    window.scrollTo(0,returnY)
    returnButton?.focus({preventScroll:true})
  })
}

// Relationship groups and counts are independent of the organization page.
async function activeMentors(){
  const all:Mentor[]=[]
  if(signedIn.value){
    for(let start=0;;start+=100){
      const {items}=await cloud<{items:Mentor[]}>('/mentors?active=1&limit=100&offset='+start)
      all.push(...items)
      if(items.length<100)break
    }
  }
  return all
}
async function load() {
  loading.value=true
  error.value=''
  info.value=''
  try {
    if(props.page==='people') {
      if(!signedIn.value)return
      const [m,o]=await Promise.all([activeMentors(),cloud<{items:Organization[]}>('/organizations'+listPath.value)])
      mentors.value=m
      ending.value=''
      orgs.value=o.items
      if(organization.value) await orgDetails(organization.value.id)
    } else if(props.page==='messages') {
      const inbox=await cloud<{items:Notice[];unreadQuestions?:number}>('/notifications'+listPath.value)
      notifications.value=inbox.items
      emit('unreadQuestions',inbox.unreadQuestions??0)
    } else {
      const [r,rr]=await Promise.all([cloud<{items:Work[]}>('/reviews'+listPath.value+(props.reviewId?'&focus='+encodeURIComponent(props.reviewId):'')),cloud<{items:Round[]}>('/ratings'+listPath.value)])
      reviews.value=r.items
      rounds.value=rr.items
      selectedReview.value=r.items.find(s=>s.id===(focusReview||selectedReview.value?.id))
      if(focusReview&&!selectedReview.value) info.value='这份作业已有人评审或已重新分配。'
      focusReview=undefined
      if(round.value) await selectRound(round.value,true)
    }
  } catch(e){error.value=message(e)} finally {loading.value=false}
}
async function change(path:string,method:string,value:object,after?:()=>unknown,success='') {
  if(saving.value) return
  saving.value=true
  error.value=''
  info.value=''
  try {
    await cloud(path,method,value)
    after?.()
    await load()
    info.value=success
  } catch(e){error.value=message(e)} finally {saving.value=false}
}
async function selectOrganization(id:string){
  await orgDetails(id)
  await nextTick()
  if(organization.value?.id===id){
    orgPanel.value?.focus({preventScroll:true})
    orgPanel.value?.scrollIntoView({block:'start'})
  }
}
async function joined(id:string,name:string,created:boolean){
  offset.value=0
  organization.value=undefined
  try{
    orgs.value=(await cloud<{items:Organization[]}>('/organizations'+listPath.value)).items
    await selectOrganization(id)
    info.value=(created?'已创建':'已加入')+'「'+name+'」。'
  }catch(e){error.value=message(e)}
}
function closeOrganization(){
  detailRequest++
  organization.value=undefined
  editing.value=undefined
}
async function orgDetails(id:string,members=memberOffset.value,assignments=assignmentOffset.value,taskId=tracking.value) {
  error.value=''
  info.value=''
  const request=++detailRequest
  const reset=organization.value?.id!==id
  if(reset) {members=0;assignments=0;taskId=''}
  const params=new URLSearchParams({limit:String(size),memberOffset:String(members),assignmentOffset:String(assignments),taskId})
  try {
    const value=await cloud<OrganizationDetail>('/organizations/'+id+'?'+params)
    if(request!==detailRequest)return
    if(reset || members!==memberOffset.value) editing.value=undefined
    if(reset){assignedTask.value='';assigning.value=false}
    memberOffset.value=members
    assignmentOffset.value=assignments
    tracking.value=taskId
    organization.value=value
  } catch(e){if(request===detailRequest)error.value=message(e)}
}
function assignTask() {
  if(!organization.value || !assignedTask.value) return
  const id=assignedTask.value
  void change('/organizations/'+organization.value.id+'/assignments/'+id,'PUT',{},()=>{
    tracking.value=id
    assigning.value=false
    memberOffset.value=0
    assignedTask.value=''
  },'已布置《'+taskName(id)+'》。成员可从消息直接打开。')
}
function saveMember() {
  if(!editing.value || !organization.value) return
  const {userId,role,duty}=editing.value
  void change('/organizations/'+organization.value.id+'/members/'+userId,'PUT',{role,duty},()=>editing.value=undefined,'分工已保存。')
}
function requestMentor(id:string,name:string,student:boolean) {
  void change('/mentors','POST',{userId:id,student},undefined,'已向 '+name+' 发送'+(student?'收徒邀请':'拜师申请')+'，等待对方确认。')
}
function updateMentor(id:string,status:'confirmed'|'ended') {
  const item=relationByUser.value.get(id)
  const result=status==='confirmed'?'已确认师徒关系。':item?.status==='confirmed'?'已解除师徒关系。':item?.requestedBy===props.me?.id?'已撤回申请。':'已拒绝申请。'
  void change('/mentors/'+id,'PATCH',{status},undefined,result)
}
function decide(review:AssignmentReview) {
  if(!selectedReview.value) return
  void change('/submissions/'+selectedReview.value.id+'/review','POST',review,()=>{
    selectedReview.value=undefined
  },'已发送作业评分和评审意见。')
}
function fixedSource(work:Work) {
  if(!work.repository || !work.commitSha) return work.sourceUrl||''
  const directory=work.directory?'/'+work.directory.split('/').map(encodeURIComponent).join('/'):''
  return work.repository+'/tree/'+work.commitSha+directory
}
async function selectRound(entry:Round,refresh=false) {
  error.value=''
  try {
    const current=await cloud<Round>('/ratings/'+entry.id)
    const mayScore=current.assigned && current.status==='collecting' && !current.reviews?.some(r=>r.reviewerId===props.me?.id)
    if(!refresh || !mayScore || current.id!==round.value?.id) {
      evidence.value=''
      scores.value=mayScore ? (current.snapshot?.rubric??[]).map(d=>({dimension:d.id,level:null,conclusion:'not_passed',requiredMet:false,evidence:'',issues:''})) : []
    }
    round.value=current
  } catch(e){error.value=message(e)}
}
const dimension=(id:string)=>round.value?.snapshot?.rubric?.find(d=>d.id===id)
function submitScore() {
  if(!round.value) return
  const values=scores.value.map(s=>({...s,level:s.conclusion==='passed'?s.level:null,requiredMet:s.conclusion!=='not_evaluated'&&s.requiredMet}))
  void change('/ratings/'+round.value.id+'/score','POST',{evidence:evidence.value,scores:values},()=>round.value=undefined,'已提交独立评价。')
}
async function openNotice(item:Notice) {
  try {
    if(item.questionId){
      emit('question',item.questionId,item.readAt?undefined:item.id)
      return
    }
    if(item.kind==='review_requested'&&item.submissionId){
      if(!item.readAt)await cloud('/notifications/'+item.id,'PATCH',{}).catch(e=>{if(e.code!=='NOT_FOUND')throw e})
      emit('review',item.submissionId)
      return
    }
    if(!item.readAt) {
      await cloud('/notifications/'+item.id,'PATCH',{})
      item.readAt=new Date().toISOString()
    }
    if(item.jobId)emit('jobs',item.jobId)
    else if(item.submissionId) emit('jump',item.submissionId,item.taskId)
    else if(item.taskId) emit('task',item.taskId)
    else if(item.kind.startsWith('mentor_')) emit('people')
  } catch(e){error.value=message(e)}
}
async function move(delta:number) {
  if(props.page==='people')closeOrganization()
  offset.value=Math.max(0,offset.value+delta)
  selectedReview.value=round.value=undefined
  await load()
}
onMounted(load)
</script>

<template>
  <GrowthDashboard v-if="student&&signedIn" :me="me" :student="student" @back="closeGrowth"
    @jobs="emit('jobs',$event)" @jump="(id:string,taskId?:string)=>emit('jump',id,taskId)"/>
  <div v-show="!student">
  <div class="page-heading">
    <div><h1>{{titleText}}</h1><p>{{page==='people'?'拜师、收徒，和同学一起做项目。':page==='messages'?'查看问答回复、小组进展、课程任务、师徒邀请和评审反馈。':'处理普通作品，查看自己申请或参与的专项评级。'}}</p></div>
    <div class="people-tools">
      <button v-if="page!=='people'||signedIn" class="quiet" :disabled="loading||saving" @click="load"><Icon name="refresh" :size="16"/>刷新</button>
      <button v-if="page==='people'&&signedIn" class="primary" :disabled="loading||saving" @click="orgDialog?.open()">加入班级或小组<Icon name="arrow" :size="16"/></button>
    </div>
  </div>
  <div v-if="error||info" role="status" class="banner">{{error||info}}</div>
  <div v-if="loading" class="empty">正在加载…</div>
  <template v-else-if="page==='people'">
    <section v-if="!signedIn||!me" class="panel guest-peers">
      <Icon name="people" :size="36"/><h2>登录后，和同学一起学习</h2>
      <p>用学习账号建立师徒关系，也可以通过邀请码加入老师的班级。</p>
      <button class="primary" @click="emit('signin')">登录或注册</button>
    </section>
    <template v-else>
    <OrganizationDialog ref="orgDialog" :catalog="catalog" @done="joined"/>
    <div class="peers">
      <div class="connections">
      <section class="panel relations">
        <div class="section-head">
          <h2><Icon name="people"/>我的师徒关系</h2>
          <span v-if="mentors.length" class="total">{{mentors.filter(m=>m.status==='confirmed').length}} 人已确认</span>
        </div>
        <div v-if="!groups.length" class="welcome">
          <svg viewBox="0 0 154 90" aria-hidden="true">
            <ellipse cx="78" cy="81" rx="66" ry="6" fill="#ddd4fa"/>
            <g transform="rotate(-8 48 49)">
              <rect x="15" y="17" width="64" height="62" rx="21" fill="#8053db"/>
              <path d="M24 75q8-24 46 0" fill="#5733aa"/>
              <circle cx="41" cy="42" r="3.5" fill="white"/><circle cx="59" cy="42" r="3.5" fill="white"/>
              <path d="M44 51q6 8 12 0" fill="none" stroke="white" stroke-width="3" stroke-linecap="round"/>
            </g>
            <g transform="rotate(8 106 54)">
              <rect x="72" y="27" width="60" height="54" rx="20" fill="#ffca5c"/>
              <circle cx="89" cy="48" r="3.3" fill="#542e5f"/><circle cx="106" cy="48" r="3.3" fill="#542e5f"/>
              <path d="M93 56q5 6 10 0" stroke="#542e5f" stroke-width="3" stroke-linecap="round" fill="none"/>
            </g>
            <path d="M43 62l31 7 31-7v17l-31 7-31-7z" fill="#fff" stroke="#9f83db" stroke-width="2" stroke-linejoin="round"/>
            <path d="M74 69v16" stroke="#9f83db" stroke-width="2"/>
            <path d="M92 1l3 9 9 3-9 3-3 9-3-9-9-3 9-3z" fill="#19ad89"/>
            <path d="M139 25v11m-5-5h10" stroke="#8668e2" stroke-width="3" stroke-linecap="round"/>
          </svg>
          <strong>找位师父，一起过关</strong>
          <p>你可以同时拜多位师父，向他们请教。</p>
          <button class="quiet" @click="picker?.prefill('')">去找师父<Icon name="arrow" :size="15"/></button>
        </div>
        <section v-for="group in groups" :key="group.title" class="relation-group" :data-tone="group.tone" :aria-label="group.title">
          <h3>{{group.title}} <span>{{group.items.length}}</span></h3>
          <div v-for="item in group.items" :key="item.id" class="submission-line">
            <PeerAvatar :name="item.username"/>
            <div class="peer">
              <strong>{{item.username}}</strong>
              <small>{{item.xp}} XP</small>
              <div v-if="item.status==='pending'">{{pendingLabel(item)}}<template v-if="item.requestedBy===me.id"> · <span>等待对方确认</span></template></div>
            </div>
            <template v-if="item.status==='pending'">
              <button v-if="item.requestedBy!==me.id" class="primary" :disabled="saving" @click="updateMentor(item.id,'confirmed')">确认</button>
              <button class="quiet" :disabled="saving" @click="updateMentor(item.id,'ended')">{{item.requestedBy===me.id?'撤回':'拒绝'}}</button>
            </template>
            <template v-else-if="ending===item.id">
              <button class="quiet" :disabled="saving" @click="ending=''">取消</button>
              <button class="quiet danger" :disabled="saving" @click="updateMentor(item.id,'ended')">确认解除</button>
            </template>
            <template v-else>
              <button v-if="item.mentorId===me.id" class="text-action" :aria-label="'查看徒弟成长档案 '+item.username" @click="seeGrowth(item.id,item.username,$event)"><Icon name="growth" :size="16"/>成长档案</button>
              <button class="end-link" :disabled="saving" @click="ending=item.id">解除</button>
            </template>
          </div>
        </section>
        <details class="rules">
          <summary>师父能做什么？怎样出师？</summary>
          <p>师父能查看徒弟的学习进度和专项等级，通过同版本关卡后才可以师父身份评审。徒弟的 XP 追平或超过师父，并通过师父已完成的全部关卡，就会自动出师。</p>
        </details>
      </section>
      <section class="panel organization org-list">
        <div class="section-head">
          <h2><Icon name="layers"/>班级与小组</h2>
          <button v-if="mayOrganize" class="quiet" @click="orgDialog?.open(true)">＋ 新建</button>
        </div>
        <button v-if="!orgs.length" class="join-hint" @click="orgDialog?.open()">
          <span>有邀请码？<small>加入后可以查看成员和已布置的任务</small></span><Icon name="arrow"/>
        </button>
        <button v-for="entry in orgs" :key="entry.id" class="org-row" :aria-label="entry.title" :aria-pressed="organization?.id===entry.id" @click="selectOrganization(entry.id)">
          <span class="org-icon" :class="entry.kind"><Icon :name="entry.kind==='class'?'layers':'projects'"/></span>
          <span class="org-name">{{entry.title}}<small>{{labels[entry.kind]}} · {{entry.role==='owner'?'我创建的':'创建者 '+entry.ownerName}}</small></span>
          <Icon name="chevron" :size="16"/>
        </button>
        <div v-if="offset||mayPage" class="actions">
          <button class="quiet" :disabled="!offset" @click="move(-size)">上一页</button>
          <button class="quiet" :disabled="!mayPage" @click="move(size)">下一页</button>
        </div>
      </section>
      </div>
      <MentorPicker ref="picker" v-model:student="inviting" :me="me" :saving="saving" @send="requestMentor" @sync="emit('sync')"/>
    </div>
    <section v-if="organization" ref="orgPanel" tabindex="-1" class="panel organization org-detail">
      <div class="section-head">
        <div><h2>{{organization.title}}</h2><p>{{organization.memberCount}} 人 · {{organization.assignmentCount}} 项任务</p></div>
        <button class="quiet" @click="closeOrganization">收起详情</button>
      </div>
      <div v-if="organization.kind==='group'" class="inset">
        <strong>小组协作</strong>
        <p>老师在下方「设置分工」指定组长。组长可认领任务并安排本次交付，组员分别确认分工、填写贡献证据链接。</p>
        <div class="actions"><button class="quiet" @click="emit('jobs','',organization.id)">本组任务</button><button class="text-action" @click="emit('jobs')">前往任务大厅</button></div>
      </div>
      <p v-if="organization.notes">{{organization.notes}}</p>
      <p v-if="organization.inviteCode">邀请码 <code>{{organization.inviteCode}}</code></p>
      <button v-if="organization.projectId" class="text-action" @click="emit('task',organization.projectId)">关联项目 · {{taskName(organization.projectId)}}</button>
      <div v-if="!organization.canManage" class="actions">
        <span>创建者 {{organization.ownerName}}</span>
        <span v-if="relationToOwner?.status==='confirmed'" class="tag">已确认师徒关系</span>
        <template v-else-if="relationToOwner?.status==='pending'">
          <span v-if="relationToOwner.requestedBy===me?.id">等待对方确认师徒关系</span>
          <button v-else class="quiet" @click="updateMentor(organization.ownerId,'confirmed')">确认师徒关系</button>
        </template>
        <button v-else-if="signedIn&&organization.ownerId!==me?.id" class="quiet" @click="picker?.prefill(organization.ownerName)">向创建者拜师</button>
      </div>
      <div class="section-head detail-head">
        <h3>已布置任务</h3>
        <button v-if="organization.canManage" class="quiet" :aria-expanded="assigning" @click="assigning=!assigning">{{assigning?'取消布置':'＋ 布置任务'}}</button>
      </div>
      <div v-if="organization.canManage&&assigning" class="inset">
        <p v-if="isMicro(task(assignedTask))">小关答题后即时反馈，全部答对即通过。可在「查看进度」跟进，无需提交作品或人工评审。</p>
        <p v-else-if="task(assignedTask)?.evaluation==='local'">学生用桌面学习器验收，全部通过并同步后即可完成。老师可以查看进度，学生无需上传作品。</p>
        <p v-else>布置后成员会收到消息。人工任务优先分给已通过同版本关卡的师父。可以在后台「作业评审」指定课程评审人。</p>
        <div class="actions">
          <select v-model="assignedTask" aria-label="分配课程任务">
            <option value="">选择关卡或项目</option>
            <optgroup v-for="{stage,items} in taskGroups" :key="stage.id" :label="stage.title">
              <option v-for="item in items" :key="item.id" :value="item.id">{{item.title}} · {{evaluationLabel(item)}}</option>
            </optgroup>
            <optgroup v-if="catalog?.upserts.projects?.length" label="项目挑战">
              <option v-for="item in catalog.upserts.projects" :key="item.id" :value="item.id">{{item.title}} · {{evaluationLabel(item)}}</option>
            </optgroup>
          </select>
          <button class="primary" :disabled="!assignedTask||saving" @click="assignTask">布置任务</button>
        </div>
      </div>
      <p v-if="!organization.assignments.length">暂无任务。</p>
      <div v-for="entry in organization.assignments" :key="entry.taskId" class="submission-line">
        <button class="text-action" @click="emit('task',entry.taskId)">{{taskName(entry.taskId)}}</button>
        <span v-if="isMicro(task(entry.taskId))" class="tag">练习小关</span>
        <span v-else-if="task(entry.taskId)?.evaluation==='local'" class="tag">本地实操</span>
        <span>v{{entry.taskVersion}}</span>
        <span v-if="task(entry.taskId)?.taskVersion!==entry.taskVersion" class="tag warning">{{task(entry.taskId)?'课程已更新':'请先同步课程'}}</span>
        <button v-if="organization.canManage" class="quiet" :aria-pressed="tracking===entry.taskId" @click="orgDetails(organization.id,0,assignmentOffset,entry.taskId)">查看进度</button>
      </div>
      <div v-if="organization.assignmentCount>size" class="actions">
        <button class="quiet" :disabled="assignmentOffset===0" @click="orgDetails(organization.id,memberOffset,assignmentOffset-size)">上一页任务</button>
        <button class="quiet" :disabled="assignmentOffset+size>=organization.assignmentCount" @click="orgDetails(organization.id,memberOffset,assignmentOffset+size)">下一页任务</button>
      </div>
      <h3 class="detail-head">成员和分工</h3>
      <div v-if="tracking" class="actions">
        <strong>《{{taskName(tracking)}}》最新进度</strong>
        <span v-if="isMicro(task(tracking))" class="tag">小关 · 全部答对即通过</span>
        <span v-else-if="task(tracking)?.evaluation==='local'" class="tag">本地实操 · 验收结果已同步后记为完成</span>
        <button class="text-action" @click="orgDetails(organization.id,memberOffset,assignmentOffset,'')">收起进度</button>
      </div>
      <div v-for="entry in organization.members" :key="entry.userId" class="member">
        <div class="actions">
          <PeerAvatar :name="entry.username"/><strong>{{entry.username}}</strong><span class="tag">{{roles[entry.role]}}</span><span>{{entry.duty}}</span>
          <span v-if="entry.workStatus" class="tag">{{workStates[entry.workStatus]}} {{entry.workVersion?'· v'+entry.workVersion:''}}</span>
          <button v-if="entry.submissionId&&!isMicro(task(tracking))" class="text-action" @click="emit('jump',entry.submissionId,tracking)">查看作品</button>
          <template v-if="organization.canManage && entry.role!=='owner'">
            <template v-if="entry.userId!==me?.id">
              <button v-if="mayOrganize" class="text-action" :aria-label="'查看成员成长档案 '+entry.username" @click="seeGrowth(entry.userId,entry.username,$event)"><Icon name="growth" :size="16"/>成长档案</button>
              <span v-if="relationByUser.get(entry.userId)?.status==='confirmed'">已确认师徒关系</span>
              <template v-else-if="relationByUser.get(entry.userId)?.status==='pending'">
                <span v-if="relationByUser.get(entry.userId)?.requestedBy===me?.id">等待对方确认</span>
                <button v-else class="quiet" @click="updateMentor(entry.userId,'confirmed')">确认师徒关系</button>
              </template>
              <button v-else class="quiet" @click="picker?.prefill(entry.username,true)">邀请成为徒弟</button>
            </template>
            <button class="quiet" @click="editing={...entry}">设置分工</button>
          </template>
        </div>
        <div v-if="editing && editing.userId===entry.userId" class="inset">
          <label>角色<select v-model="editing.role"><option value="member">成员</option><option value="leader">组长</option></select></label>
          <label>分工<input v-model="editing.duty"></label>
          <button class="primary" :disabled="saving" @click="saveMember">保存分工</button>
          <button class="text-action" @click="editing=undefined">取消</button>
        </div>
      </div>
      <div v-if="organization.memberCount>size" class="actions">
        <button class="quiet" :disabled="memberOffset===0" @click="orgDetails(organization.id,memberOffset-size)">上一页成员</button>
        <span>{{memberOffset+1}}–{{memberOffset+organization.members.length}} / {{organization.memberCount}}</span>
        <button class="quiet" :disabled="memberOffset+size>=organization.memberCount" @click="orgDetails(organization.id,memberOffset+size)">下一页成员</button>
      </div>
    </section>
    <GraduationHistory :user-id="me.id"/>
    </template>
  </template>
  <template v-else-if="page==='messages'">
    <section class="panel">
      <p v-if="!notifications.length">当前没有消息。</p>
      <div v-for="entry in notifications" :key="entry.id" class="submission-line">
        <span class="tag">{{entry.readAt?'已读':'未读'}}</span>
        <button class="text-action" @click="openNotice(entry)">{{entry.questionId?'学习问答 · ':entry.kind==='job'?'小组任务 · ':''}}{{entry.message}}</button>
      </div>
    </section>
  </template>
  <div v-else class="cards">
    <section class="panel">
      <h2>普通评审</h2>
      <p v-if="!reviews.length">当前没有可评审的提交。</p>
      <div v-for="entry in reviews" :key="entry.id" class="submission-line">
        <span v-if="entry.reviewSource" class="tag">{{reviewSources[entry.reviewSource]}} · v{{entry.taskVersion}}</span>
        <button class="text-action" :disabled="saving" :aria-pressed="selectedReview?.id===entry.id" @click="selectedReview=entry">{{entry.username}} · {{taskName(entry.taskId)}} · {{entry.commitSha?.slice(0,10)}}</button>
      </div>
      <div v-if="selectedReview" class="inset">
        <strong>{{selectedReview.username}} · {{taskName(selectedReview.taskId)}} · {{selectedReview.commitSha?.slice(0,10)}}</strong>
        <p v-if="selectedReview.notes">{{selectedReview.notes}}</p>
        <p v-if="selectedReview.aiNotes">AI 使用说明　{{selectedReview.aiNotes}}</p>
        <div class="actions">
        <button class="text-action" @click="emit('jump',selectedReview.id,selectedReview.taskId)">查看提交与历史要求</button>
        <button v-if="fixedSource(selectedReview)" class="text-action" @click="external(fixedSource(selectedReview))">打开固定版本源码</button>
        </div>
        <ReplayReport v-if="selectedReview.replay" :report="selectedReview.replay" :sql="studentMySQL(selectedReview)"/>
        <AssignmentScorecard :key="selectedReview.id" :automatic="selectedReview.grade?.automatic??0" :saving="saving" @submit="decide"/>
      </div>
    </section>
    <section class="panel">
      <h2>专项评级</h2>
      <p v-if="!rounds.length">当前没有专项评级轮次。</p>
      <div v-for="entry in rounds" :key="entry.id" class="submission-line">
        <button class="text-action" @click="selectRound(entry)">{{entry.userId===me?.id?'我的申请':entry.assigned?'我参与的评审':'评级'}} · {{taskName(entry.taskId)}} · {{entry.id.slice(0,8)}}</button>
        <span class="tag">{{labels[entry.status]}}</span>
      </div>
      <div v-if="round" class="inset">
        <p>{{labels[round.status]}} · 已收齐 {{round.receivedCount}} / {{round.requiredCount}} 份评价</p>
        <p v-if="round.resolution">复核记录 · {{round.resolution}}</p>
        <p v-for="result in round.results" :key="result.dimension">
          <strong>{{dimension(result.dimension)?.title??result.dimension}}</strong>
          <span v-if="result.revokedAt" class="tag warning">已撤销 · {{result.revokedReason}}</span>
          <span v-else>{{result.level?'等级 '+result.level:labels[result.conclusion]}}</span>
          {{result.evidence}}
        </p>
        <button class="text-action" @click="emit('jump',round.submissionId)">查看固定源码和标准</button>
        <details v-for="(review,index) in round.reviews" :key="review.reviewerId">
          <summary>评审反馈 {{index+1}}</summary>
          <p>{{review.evidence}}</p>
          <p v-for="score in review.scores" :key="score.dimension">
            <strong>{{dimension(score.dimension)?.title??score.dimension}}</strong>
            {{score.level?'建议等级 '+score.level:labels[score.conclusion]}} · {{score.evidence}} {{score.issues}}
          </p>
        </details>
        <template v-if="scores.length">
          <label>检出复跑、过程或答辩证据<textarea v-model="evidence"></textarea></label>
          <fieldset v-for="score in scores" :key="score.dimension">
            <legend>{{dimension(score.dimension)?.title??score.dimension}}</legend>
            <p v-for="criterion in dimension(score.dimension)?.criteria" :key="criterion">{{criterion}}</p>
            <p v-for="criterion in dimension(score.dimension)?.required" :key="criterion">必达项 · {{criterion}}</p>
            <details><summary>等级参考 · 最高可授予 {{dimension(score.dimension)?.maxLevel}} 级</summary>
              <ol><li v-for="level in dimension(score.dimension)?.levels" :key="level">{{level}}</li></ol>
            </details>
            <label>结论<select v-model="score.conclusion"><option value="passed">通过</option><option value="not_passed">未通过</option><option value="not_evaluated">待评估</option></select></label>
            <label v-if="score.conclusion==='passed'">等级建议<input v-model.number="score.level" type="number" min="1" max="5"></label>
            <label v-if="score.conclusion!=='not_evaluated'" class="checkbox"><input v-model="score.requiredMet" type="checkbox">满足必达项</label>
            <label>维度证据<textarea v-model="score.evidence"></textarea></label>
            <label>问题和改进建议<textarea v-model="score.issues"></textarea></label>
          </fieldset>
          <button class="primary" :disabled="!evidence.trim()||saving" @click="submitScore">提交独立评价</button>
        </template>
      </div>
    </section>
  </div>
  <div v-if="page!=='people'" class="actions">
    <button v-if="offset" class="quiet" @click="move(-size)">上一页</button>
    <button v-if="mayPage" class="quiet" @click="move(size)">下一页</button>
  </div>
  </div>
</template>

<style scoped>
.panel {overflow-wrap:anywhere}
.people-tools,.section-head,.section-head h2,.org-row,.join-hint{display:flex;align-items:center;gap:10px}
.people-tools,.section-head{flex-wrap:wrap}
.section-head{justify-content:space-between}
.section-head h2{font-size:19px;letter-spacing:0}
.section-head h2 svg{color:var(--accent)}
.total{font-size:13px;color:var(--muted)}
.peers{display:grid;grid-template-columns:minmax(0,1.2fr) minmax(335px,1fr);gap:20px;align-items:start;margin-bottom:20px}
.connections{display:grid;gap:18px;min-width:0;grid-template-columns:minmax(0,1fr)}
.relations,.org-list{container-type:inline-size}
.guest-peers{text-align:center;padding:48px 20px}
.guest-peers svg{color:var(--accent);margin-bottom:10px}
.welcome{text-align:center;margin:20px 0 0;background:linear-gradient(130deg,#faf7ff,#f2effe);padding:18px;border-radius:16px}
.welcome>svg{display:block;width:124px;margin:0 auto 12px}
.welcome strong{font-size:18px;color:var(--dark)}
.welcome p{max-width:305px;margin:6px auto 14px;font-size:13px}
.relation-group{margin-top:20px}
.relation-group h3{display:flex;align-items:center;gap:8px;font-size:14px;color:var(--muted)}
.relation-group h3 span{background:#f1eef9;border-radius:8px;color:var(--accent);font-size:12px;padding:2px 7px}
.relation-group[data-tone=waiting]{background:#fff7e5;color:#76461f;padding:14px;border-radius:14px}
.relation-group[data-tone=waiting] h3{color:#814910}
.relation-group[data-tone=waiting] h3 span{background:#ffe5ab;color:inherit}
.relations .submission-line{border-color:var(--line);padding:13px 0;gap:10px}
.relations .submission-line:last-child{border:0;padding-bottom:0}
.peer{flex:1;min-width:76px}
.peer small,.org-name small,.join-hint small{display:block;color:var(--muted);font-weight:450;font-size:12px;margin-top:4px}
.peer div{margin-top:4px;font-size:12px;color:var(--accent)}
.end-link{color:var(--muted);font-size:13px;padding:8px}
.end-link:hover,.danger{color:#a03535}
.rules{border-top:1px solid var(--line);margin-top:19px;padding-top:15px}
.rules summary{font-size:13px;color:var(--muted);cursor:pointer}
.rules p{font-size:13px;margin-bottom:0}
.org-row,.join-hint{width:100%;text-align:left;border-radius:13px;gap:12px;justify-content:space-between;color:var(--dark);font-size:14px;font-weight:680}
.org-row{padding:11px 8px;margin-top:8px}
.org-row:hover,.join-hint:hover{background:#f6f2ff}
.org-row .org-icon{display:grid;place-items:center;flex:none;width:40px;height:40px;background:#e8f0ff;border-radius:13px;color:#3065aa}
.org-icon.group{background:#dbf5ec;color:#14765c}
.org-name{min-width:0;flex:1}
.org-row svg,.join-hint svg{flex:none}
.join-hint{padding:16px;margin-top:15px;background:#f0faf7;color:#196454}
.org-detail{margin-bottom:18px;scroll-margin-top:15px}
.org-detail:focus{outline:none}
.detail-head{margin:20px 0 12px;padding-top:18px;border-top:1px solid var(--line)}
@container (max-width:350px){
  .relations .text-action,.relations .quiet,.end-link{padding-inline:6px}
  .relations .submission-line{gap:6px}
}
@media(max-width:920px){.peers{grid-template-columns:minmax(0,1fr)}}
@media(max-width:630px){.people-tools{margin-top:7px}.section-head h2{font-size:17px}}
.member {border-bottom:1px solid var(--line)}
.member, .submission-line, .actions {font-size:14px}
.actions select {flex:1; min-width:12em; max-width:32em}
code {user-select:text}
[aria-pressed=true] {color:var(--dark); background:#f1ebff; border-radius:9px}
.text-action {text-align:left; min-width:0}
</style>
