<script setup lang="ts">
import {computed,nextTick,ref,watch} from 'vue'
import {cloud,message} from './api'
import type {Batch,Me} from './model'
import {budgetLabel,jobStatusLabels,jobTime,overdue,shortStatus,type Job,type JobActions,type JobPublish,type JobRequest,type JobSummary} from './teamJobs'
import Icon from './Icon.vue'
import TeamJobDetail from './TeamJobDetail.vue'
import TeamJobPublish from './TeamJobPublish.vue'
import mascot from './assets/brand.svg'

const props=defineProps<{me?:Me;catalog?:Batch;initialId?:string;initialGroup?:string}>()
const emit=defineEmits<{people:[];settings:[];changed:[]}>()
const signedIn=computed(()=>!!props.me&&props.me.role!=='guest')
const canPublish=computed(()=>props.me?.role==='admin'||props.me?.role==='mentor')
const scopes={all:'全部任务',open:'待认领',invited:'我的邀请',mine:'我的小组',published:'我发布的',settlement:'待结清'}
type Scope=keyof typeof scopes
const scope=ref<Scope>('all'),groupFilter=ref(''),offset=ref(0),limit=12,total=ref(0)
const jobs=ref<JobSummary[]>([]),detail=ref<Job>(),posting=ref(false)
// Keep unfinished fields across concurrent edits, but never carry them to a new claim.
const claimKey=computed(()=>{
  const job=detail.value
  return [job?.id,job?.groupId,job?.events.find(e=>e.kind==='claim')?.createdAt].join('/')
})
const busy=ref(false),loading=ref(false),error=ref(''),info=ref('')
const notice=ref<HTMLDivElement>()
const resultLabels:Record<keyof JobActions,string>={
  claim:'已认领，接下来请安排分工。',plan:'分工已保存，请每位参与人确认。',confirm:'已确认分工。',
  contribute:'已记录你的贡献。',deliver:'已提交小组交付，等待发布人验收。',review:'已发送验收反馈。',
  comment:'已发送留言。',release:'已解除认领。',cancel:'已撤回任务。',takeover:'已接管任务。',
  record_payment:'已保存线下付款登记，等待收款人核对。',confirm_receipt:'已确认收款。',dispute_payment:'已提交异议，请等待发布人核对并更正登记。',
  invite_start:'已向主选同学发出邀请，公开认领已暂停。',invite_add:'补邀已发送，请等待对方回复。',
  invite_remove:'已移除，请核对最新组队进度。',invite_accept:'已接受邀请。组队确认前仍可退出。',
  invite_decline:'已退出本轮邀请。',invite_confirm:'已锁定名单，等待受邀组长认领任务。',
  invite_cancel:'本轮邀请已撤销。',
}
const scrollTop=()=>void nextTick(()=>window.scrollTo(0,0))
function fail(e:unknown){
  error.value=message(e)
  void nextTick(()=>notice.value?.scrollIntoView({block:'nearest'}))
}
let requestId=0
async function load(id='',start=offset.value){
  if(!signedIn.value||busy.value)return
  const seq=++requestId
  loading.value=true;error.value='';info.value=''
  try{
    if(id){
      const job=await cloud<Job>('/jobs/'+encodeURIComponent(id))
      if(seq!==requestId)return
      if(detail.value?.id!==id)scrollTop()
      detail.value=job
    }else{
      const params=new URLSearchParams({scope:scope.value,limit:String(limit),offset:String(start)})
      if(groupFilter.value)params.set('groupId',groupFilter.value)
      const result=await cloud<{items:JobSummary[];total:number}>('/jobs?'+params)
      if(seq!==requestId)return
      if(start>0&&start>=result.total){await load('',Math.max(0,start-limit));return}
      jobs.value=result.items;total.value=result.total;offset.value=start
    }
  }catch(e){if(seq===requestId)fail(e)}
  finally{if(seq===requestId)loading.value=false}
}
function showBoard(next:Scope=scope.value,keepGroup=true,start=0){
  posting.value=false;detail.value=undefined;scope.value=next
  if(!keepGroup)groupFilter.value=''
  jobs.value=[];total.value=0
  void load('',start)
  scrollTop()
}
function compose(){
  posting.value=true;error.value='';info.value='';scrollTop()
}
async function change(path:string,value:object,result:string){
  if(busy.value||loading.value||!signedIn.value)return false
  error.value='';info.value='';busy.value=true
  const seq=++requestId
  try{
    const job=await cloud<Job>(path,'POST',value)
    if(seq!==requestId)return false
    detail.value=job;posting.value=false;info.value=result
    emit('changed')
    scrollTop()
    return true
  }catch(e){
    if(seq===requestId){
      const help=path.endsWith('/deliver')?' 交付内容已保留在本页，请核对后重试。'
        :/\/(record_payment|confirm_receipt|dispute_payment)$/.test(path)?' 输入已保留在本页，请先刷新并核对最新记录，避免重复操作。':''
      fail(new Error(message(e)+help))
    }
    return false
  }
  finally{if(seq===requestId)busy.value=false}
}
function publish(value:JobPublish){void change('/jobs',value,'发布成功，小组可以认领了。')}
const act:JobRequest=async(action,values)=>{
  const job=detail.value
  if(!job||!job.actions.includes(action))return false
  return change('/jobs/'+encodeURIComponent(job.id)+'/'+action,{revision:job.revision,...values},resultLabels[action])
}
watch([()=>props.me?.id,()=>props.initialId,()=>props.initialGroup],()=>{
  requestId++;busy.value=false;loading.value=false
  detail.value=undefined;posting.value=false;error.value='';info.value=''
  groupFilter.value=props.initialGroup??''
  scope.value=groupFilter.value?'mine':'all'
  offset.value=0;jobs.value=[];total.value=0
  void load(props.initialId)
},{immediate:true})
</script>

<template>
  <section class="team-jobs" :aria-busy="busy||loading">
    <header class="job-row job-heading">
      <button v-if="detail||posting" type="button" class="text-action back" :disabled="busy||loading" @click="showBoard(scope,true,offset)"><Icon name="back" :size="17"/>返回任务大厅</button>
      <h1 v-else>小组任务</h1>
      <div v-if="signedIn&&!posting" class="job-tools">
        <button type="button" class="quiet" :disabled="busy||loading" @click="load(detail?.id)"><Icon name="refresh" :size="16"/>{{loading?'刷新中…':'刷新'}}</button>
        <button v-if="canPublish&&!detail" type="button" class="primary" :disabled="busy||loading" @click="compose"><Icon name="flag" :size="16"/>发布任务</button>
      </div>
    </header>
    <div ref="notice">
      <div v-if="error" class="banner warning" role="alert">{{error}}</div>
      <div v-if="info" class="banner" role="status">{{info}}</div>
    </div>
    <section v-if="!signedIn" class="job-invite">
      <div>
        <h2>和队友一起完成第一单</h2>
        <p>登录后加入小组，由组长认领任务。每个人都能记录自己的贡献，跟进交付和验收。</p>
        <button type="button" class="primary" @click="emit('settings')">登录或注册 <Icon name="arrow" :size="16"/></button>
      </div>
      <img :src="mascot" alt="">
    </section>
    <template v-else-if="posting">
      <h1 class="post-title">发布小组任务</h1>
      <TeamJobPublish :catalog="catalog" :busy="busy" :admin="me?.role==='admin'" @publish="publish"/>
    </template>
    <TeamJobDetail v-else-if="detail&&me" :key="claimKey" :job="detail" :me="me" :busy="busy||loading" :initial-group="initialGroup" :act="act" @people="emit('people')"/>
    <template v-else>
      <section class="job-invite">
        <div>
          <template v-if="scope==='invited'">
            <h2>一起组队吧</h2>
            <p>这里列出待回复和已接受、仍待认领的邀请。请先核对角色、任务范围和截止时间。组长认领后，到「我的小组」查看分工。</p>
          </template>
          <template v-else-if="scope==='settlement'">
            <h2>我的待结清任务</h2>
            <p>这里只列出与你有关的未结清任务。{{canPublish?'发布人在线下付款后登记，收款人核实到账后确认。':'等待发布人登记付款，核实到账后再确认。如金额不符，可以提出异议。'}}平台不会转账。</p>
          </template>
          <template v-else>
            <h2>{{canPublish?'给小组一个真实挑战':'和队友一起接任务'}}</h2>
            <p>{{canPublish?'发布任务，写清里程碑和通过条件。交付后逐项复跑，给小组留下改进建议。':'组长认领和交付，成员确认分工、记录贡献，发布人逐项验收。'}}</p>
            <button type="button" class="quiet" @click="emit('people')"><Icon name="people" :size="16"/>{{canPublish?'管理小组':'查看或加入小组'}}</button>
          </template>
        </div>
        <img :src="mascot" alt="">
      </section>
      <div class="job-row filters">
        <nav aria-label="任务范围">
          <template v-for="(name,key) in scopes" :key="key">
            <button v-if="key!=='published'||canPublish" :aria-pressed="scope===key" :disabled="loading" @click="showBoard(key,false)">{{name}}</button>
          </template>
        </nav>
        <small v-if="!loading">共 {{total}} 项</small>
      </div>
      <button v-if="groupFilter" class="text-action" :disabled="loading" @click="showBoard('mine',false)">当前只看所选小组 · 查看我的全部小组 <Icon name="arrow" :size="15"/></button>
      <div v-if="jobs.length" class="job-board">
        <button v-for="j in jobs" :key="j.id" :disabled="loading" class="job-card" :data-state="j.status" @click="load(j.id)">
          <span class="job-row"><span class="state-pill" :data-state="j.recruiting?'planning':j.status">{{j.recruiting?'组队中':jobStatusLabels[j.status]}}</span><strong class="budget">{{budgetLabel(j.budgetFen)}}</strong></span>
          <strong class="job-name">{{j.title}}</strong>
          <span class="job-excerpt">{{j.description}}</span>
          <span class="job-row job-card-context"><span>{{j.groupName||j.publisherName+' 发布'}}</span><span>{{j.milestones.length}} 个里程碑</span></span>
          <span class="job-row job-card-footer">
            <span><strong :class="{late:j.settlement?.status==='disputed'}">{{shortStatus(j)}}</strong><small v-if="j.settlement">{{j.publisherId===me?.id?'我发布的':j.publisherName+' 发布'}} · 第 {{j.deliveryCount}} 版通过</small><small v-else :class="{late:overdue(j)}">{{jobTime(j.dueAt)}} 截止</small></span>
            <span class="open-job"><Icon name="arrow" :size="17"/></span>
          </span>
        </button>
      </div>
      <div v-else-if="loading" class="empty" role="status">正在读取任务…</div>
      <section v-else-if="!error&&scope==='invited'" class="panel job-empty">
        <Icon name="people" :size="28"/>
        <h2>暂无进行中的邀请</h2>
        <p>收到邀请后，可以从消息或这里进入任务详情。候补轮到你时才会收到邀请。</p>
        <button class="quiet" @click="showBoard('mine',false)">查看我的小组</button>
      </section>
      <section v-else-if="!error&&scope==='settlement'" class="panel job-empty">
        <Icon name="check" :size="28"/>
        <h2>暂无待结清任务</h2>
        <p>有预算的任务验收后，发布人和有份额的成员可在这里跟进。已确认的收款记录可在原任务中查看。</p>
        <button class="quiet" @click="showBoard('all',false)">查看全部任务</button>
      </section>
      <section v-else-if="!error" class="panel job-empty">
        <Icon name="flag" :size="28"/>
        <h2>{{scope==='mine'?'小组还没有认领任务':scope==='published'?'你还没有发布任务':scope==='open'?'暂无可认领的任务':'任务大厅还没有任务'}}</h2>
        <p v-if="scope==='mine'">先挑一个符合团队能力的任务，商量好分工和截止时间。</p>
        <p v-else-if="canPublish">从一项练习开始，发布时可以套用图书查询示例。</p>
        <p v-else>和同学组队，等老师发布新任务后再来看看。</p>
        <button v-if="scope==='mine'" class="primary" @click="showBoard('open',false)">去看待认领任务</button>
        <button v-else-if="canPublish" class="primary" @click="compose">创建第一项任务</button>
      </section>
      <nav v-if="total>limit" class="job-row pages" aria-label="任务翻页">
        <button class="quiet" :disabled="loading||!offset" @click="showBoard(scope,true,offset-limit)">上一页</button>
        <span>{{offset/limit+1}} / {{Math.ceil(total/limit)}}</span>
        <button class="quiet" :disabled="loading||offset+limit>=total" @click="showBoard(scope,true,offset+limit)">下一页</button>
      </nav>
    </template>
  </section>
</template>

<style scoped>
.team-jobs{min-width:0;overflow-wrap:anywhere;container:jobs / inline-size}
.team-jobs :deep(.job-row){display:flex;align-items:center;justify-content:space-between;gap:10px;flex-wrap:wrap}
.team-jobs :deep(.job-stack){display:grid;grid-template-columns:minmax(0,1fr);gap:15px;align-content:start}
.team-jobs :deep(.job-block){white-space:pre-wrap;overflow-wrap:anywhere}
.team-jobs :deep(.panel){min-width:0}
.team-jobs :deep(.panel h3){margin:0;font-size:15px}
.team-jobs :deep(.panel h2){font-size:19px}
.team-jobs :deep(.panel small){color:var(--muted);font-size:12px;line-height:1.65}
.team-jobs :deep(.panel .job-error),.late{color:#a33d17}
.team-jobs :deep(.panel .job-error){font-size:13px;margin:9px 0}
.team-jobs :deep(.quiet),.team-jobs :deep(.primary){white-space:normal;min-height:39px;max-width:100%;border-radius:12px}
.team-jobs :deep(.panel label),.team-jobs :deep(.panel input),.team-jobs :deep(.panel select){min-width:0}
.team-jobs :deep(.panel textarea){min-height:86px;line-height:1.55}
.team-jobs :deep(.state-pill){display:inline-flex;align-items:center;gap:5px;padding:5px 11px;border-radius:99px;font-size:12px;font-weight:720;line-height:1.3;background:#ece5ff;color:#523498}
.team-jobs :deep(.state-pill[data-state="accepted"]),.team-jobs :deep(.state-pill[data-state="open"]){color:#12634c;background:#d5f5e9}
.team-jobs :deep(.state-pill[data-state="planning"]),.team-jobs :deep(.state-pill[data-state="submitted"]){background:#feefcb;color:#77520f}
.team-jobs :deep(.state-pill[data-state="changes_requested"]){background:#ffe2d5;color:#913d1f}
.team-jobs :deep(.state-pill[data-state="cancelled"]){background:#eeedf1;color:#656076}
.job-heading{margin-bottom:18px}
.job-heading h1,.post-title{font-size:clamp(28px,3.1vw,41px);letter-spacing:-.045em}
.job-tools,.filters nav{display:flex;gap:9px;align-items:center;flex-wrap:wrap}
.post-title{max-width:870px;margin:0 auto 20px}
.back{margin:0}
.job-invite{display:flex;isolation:isolate;position:relative;align-items:center;justify-content:space-between;gap:16px;border:1px solid #c4e7db;border-radius:24px;background:#ddf7ed;overflow:hidden;color:#1d624c;padding:21px 26px}
.job-invite h2{font-size:clamp(19px,2.1vw,26px)}
.job-invite p{margin:6px 0 13px;font-size:14px;max-width:36em}
.job-invite img{width:132px;max-width:25%;margin-right:5%;filter:drop-shadow(0 4px 0 #0e70552c)}
.job-invite::after{content:'';position:absolute;z-index:-1;right:-15px;bottom:-70px;width:305px;height:212px;transform:rotate(-28deg);border:2px dashed #a2d8c9;border-radius:50%}
.filters{margin:20px 0 15px}
.filters small,.pages{font-size:13px;color:var(--muted)}
.filters nav button{font-size:14px;font-weight:680;color:var(--muted);padding:8px 13px;border-radius:12px}
.filters nav button:hover{background:#efeaf8}
.filters nav button[aria-pressed="true"]{color:var(--dark);background:#e9dfff}
.job-board{display:grid;gap:17px;grid-template-columns:repeat(auto-fit,minmax(min(100%,305px),1fr))}
.job-card{display:flex;flex-direction:column;gap:10px;border:1.5px solid #e6e0ed;border-radius:20px;box-shadow:0 4px 0 #e9e3f2;padding:19px;text-align:left;background:#fff;min-width:0}
.job-card:hover{border-color:#b9aae9;box-shadow:0 4px 0 #d4c9f5}
.job-card .job-row{width:100%}
.job-name{font-size:19px;letter-spacing:-.02em;margin-top:2px}
.job-excerpt{font-size:14px;color:var(--muted);line-height:1.6;display:-webkit-box;-webkit-box-orient:vertical;-webkit-line-clamp:2;overflow:hidden}
.job-card-context{font-size:12px;color:var(--muted);margin-top:auto;padding-top:6px}
.job-card-footer{border-top:1px solid var(--line);padding-top:12px;color:var(--accent);font-size:13px}
.job-card-footer small{display:block;font-size:12px;margin-top:4px}
.open-job{display:grid;place-items:center;font-weight:bold;border-radius:13px;width:36px;height:36px;background:#eee8ff}
.job-card:hover .open-job{background:var(--accent);color:#fff}
.budget{font-size:14px;color:#856016}
.job-empty{text-align:center;padding:40px 20px}
.job-empty>svg{color:var(--accent);margin-bottom:10px}
.pages{margin-top:20px}
@container jobs (max-width:600px){
  .job-invite{padding:17px}
  .job-invite h2{max-width:70%;min-height:47px}
  .job-invite p{margin-top:13px}
  .job-invite img{position:absolute;top:10px;right:0;width:64px;height:auto}
  .job-invite::after{display:none}
  .filters nav{gap:5px}
  .filters nav button{font-size:13px;padding:7px}
}
</style>
