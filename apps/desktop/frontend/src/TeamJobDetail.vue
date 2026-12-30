<script setup lang="ts">
import {computed,ref,watch} from 'vue'
import {cloud,message} from './api'
import type {Me} from './model'
import {budgetLabel,jobStatusLabels,jobTime,overdue,shortStatus,yuan,type Job,type JobActions,type JobRequest,type Team} from './teamJobs'
import Icon from './Icon.vue'
import TeamJobMembers from './TeamJobMembers.vue'
import TeamJobPlan from './TeamJobPlan.vue'
import TeamJobDelivery from './TeamJobDelivery.vue'
import TeamJobSettlement from './TeamJobSettlement.vue'
import TeamJobMatch from './TeamJobMatch.vue'
import TeamJobInvitePicker from './TeamJobInvitePicker.vue'
import TeamJobRecruitment from './TeamJobRecruitment.vue'
import {jobSkillLabels,type JobSkill} from '../../../../packages/contracts/jobMatch'

const props=defineProps<{job:Job;me:Me;busy:boolean;act:JobRequest;initialGroup?:string}>()
const emit=defineEmits<{people:[]}>()
const may=(action:keyof JobActions)=>props.job.actions.includes(action)
const publisher=computed(()=>props.me.id===props.job.publisherId)
const self=computed(()=>props.job.members.find(m=>m.userId===props.me.id))
const latest=computed(()=>props.job.deliveries.at(-1))
const previous=computed(()=>props.job.deliveries.slice(0,-1).reverse())
const group=ref(''),options=ref<Team[]>([]),groupError=ref(''),loadingGroups=ref(false)
const planning=ref(false),reason=ref(''),comment=ref(''),eventLimit=ref(8)
const events=computed(()=>props.job.events.slice(-eventLimit.value).reverse())
const verifying=ref(false)
const evidence=ref(''),url=ref(''),commit=ref(''),summary=ref(''),testNotes=ref('')
const phases=computed(()=>[props.job.recruiting&&props.job.recruitment?.status!=='confirmed'?'组队':'认领','分工','协作','交付','验收'].concat(props.job.budgetFen?['结算']:[]))
const active=computed(()=>({open:0,planning:1,working:props.job.contributedCount===props.job.participantCount?3:2,submitted:4,changes_requested:3,accepted:props.job.settlement?.status==='settled'?6:5,cancelled:0})[props.job.status])
const hint=computed(()=>{
  const j=props.job
  if(j.status==='cancelled')return '发布人已撤回这项任务。'
  if(j.status==='accepted'){
    if(!j.budgetFen)return '任务完成！交付和每轮反馈已保存，可以和队友一起复盘。'
    if(j.settlement?.status==='settled')return '任务完成！所有收款人都已确认到账。'
    if(publisher.value){
      if(j.settlement?.status==='disputed')return '有成员提出异议。请先与对方核对实际付款，再更正登记。'
      return may('record_payment')?'验收通过！请按锁定的分工份额在线下付款，逐人登记。':'等待成员核实到账并确认收款。'
    }
    const mine=j.payouts?.find(p=>p.userId===props.me.id)
    if(mine?.status==='confirmed')return '你已确认收款，其他成员还在核对。'
    if(mine?.status==='disputed')return '异议已提交，等待发布人核对并更正登记。'
    if(mine?.status==='recorded')return '发布人已登记付款。请先核对实际到账情况，再确认收款或提出异议。'
    return mine?'验收通过！请等待发布人登记线下付款。':'验收通过！可以和队友一起复盘了。'
  }
  if(j.status==='open'){
    if(overdue(j))return '认领时间已截止。'
    if(j.recruiting){
      if(may('claim'))return '名单已确认！你是受邀组长，请核对小组和队友后代表大家认领。'
      if(may('invite_accept'))return '你收到了一份组队邀请。请核对角色、截止时间和验收要求后再回复。'
      if(may('invite_confirm'))return '全员已接受，发布人确认组队后由受邀组长认领。'
      if(may('invite_add'))return '还有空位。请在组队进度下方重新推荐并补邀同学。'
      if(j.recruitment?.status==='confirmed')return '组队已确认，等待受邀组长认领。'
      return '当前正在邀请同学组队，已暂停公开认领。'
    }
    if(publisher.value)return may('invite_start')?'可以从推荐名单邀请同学组队，或等待组长公开认领。':'等待组长代表小组认领。你将负责按里程碑验收交付。'
    return may('claim')?'读完任务范围和验收条件，再代表小组认领。':'需要小组的组长认领。请先加入小组，或联系老师设置组长。'
  }
  if(may('takeover'))return '原组长已变更。你可以接管任务，继续带队交付。'
  if(may('confirm'))return '请核对自己的职责、里程碑和分配约定，确认后再开工。'
  if(may('review'))return '小组已交付，请核对固定版本并逐项验收。'
  if(j.status==='submitted')return '已交付，等待发布人验收。'
  if(j.status==='changes_requested')return '请先查看退回意见，再更新贡献，由组长提交新的固定版本。'
  if(!j.participantCount)return may('plan')?'安排至少两人参与，让每个里程碑都有人负责。':'等待负责组长安排分工。'
  if(j.confirmedCount<j.participantCount)return '还差 '+(j.participantCount-j.confirmedCount)+' 人确认分工。全员确认后就能提交贡献。'
  if(may('deliver'))return '全员已交贡献。请检查整合结果，提交小组共同版本。'
  if(may('contribute')&&!self.value?.contribution)return '完成自己的分工后，记录做了什么和可核对的证据。'
  return j.contributedCount===j.participantCount?'等待负责组长提交小组版本。':'还差 '+(j.participantCount-j.contributedCount)+' 人提交贡献。'
})
async function loadTeams(){
  groupError.value='';loadingGroups.value=true
  try {
    const groups:Team[]=[]
    for(let offset=0;;offset+=100){
      const {items}=await cloud<{items:Team[]}>('/organizations?limit=100&offset='+offset)
      groups.push(...items.filter(t=>t.kind==='group'&&t.role==='leader'))
      if(items.length<100)break
    }
    options.value=groups
    group.value=groups.find(t=>t.id===props.initialGroup)?.id??groups[0]?.id??''
  }catch(e){groupError.value=message(e)}finally{loadingGroups.value=false}
}
watch(()=>props.job,()=>{
  if(may('claim')&&!props.job.recruiting)void loadTeams()
  if(!may('plan'))planning.value=false
},{immediate:true})
watch(()=>self.value?.contribution?.createdAt,()=>{
  url.value=self.value?.contribution?.url??''
  evidence.value=self.value?.contribution?.summary??''
},{immediate:true})
async function deliver(){
  if(verifying.value||props.busy)return
  verifying.value=true
  try{
    if(await props.act('deliver',{commitUrl:commit.value.trim(),summary:summary.value.trim(),testNotes:testNotes.value.trim()})){
      commit.value='';summary.value='';testNotes.value=''
    }
  }finally{verifying.value=false}
}
async function discuss(){
  if(comment.value.trim()&&await props.act('comment',{message:comment.value.trim()}))comment.value=''
}
async function withdraw(){
  if(reason.value.trim()&&await props.act(may('cancel')?'cancel':'release',{reason:reason.value.trim()}))reason.value=''
}
</script>
<template>
  <div class="job-stack">
    <header class="mission" :class="{won:job.status==='accepted'}">
      <div class="job-row">
        <span class="state-pill" :data-state="job.recruiting?'planning':job.status">{{job.recruiting?'组队中':jobStatusLabels[job.status]}}<template v-if="job.status==='working'||job.status==='planning'"> · {{shortStatus(job)}}</template><template v-else-if="job.deliveryCount"> · 第 {{job.deliveryCount}} 版</template></span>
        <strong>{{budgetLabel(job.budgetFen)}}</strong>
      </div>
      <h1>{{job.title}}</h1>
      <div class="meta">
        <span>{{job.publisherName}} 发布</span>
        <span v-if="job.groupName">{{job.groupName}} · {{job.leaderName}} 负责</span>
        <span :class="{late:overdue(job)}">{{jobTime(job.dueAt)}} {{overdue(job)?'已截止':'截止'}}</span>
      </div>
      <ol v-if="job.status!=='cancelled'" aria-label="小组任务进度">
        <li v-for="(name,i) in phases" :key="i" :class="{done:i<active}" :aria-current="i===active?'step':undefined">
          <span><Icon v-if="i<active" name="check" :size="16"/><template v-else>{{i+1}}</template></span>{{name}}
        </li>
      </ol>
      <p>{{hint}}</p>
    </header>
    <TeamJobSettlement v-if="job.status==='accepted'" :job="job" :my-id="me.id" :busy="busy" :act="act"/>
    <TeamJobRecruitment v-if="job.status==='open'&&job.recruitment" :team="job.recruitment" :job="job" :my-id="me.id" :busy="busy" :act="act"/>
    <TeamJobMatch v-if="publisher&&job.status==='open'&&!overdue(job)&&(may('invite_start')||may('invite_add'))"
      :draft="job" :admin="me.role==='admin'" :busy="busy" published v-slot="{result}">
      <TeamJobInvitePicker :job="job" :result="result" :busy="busy" :act="act"/>
    </TeamJobMatch>
    <div class="job-layout" :class="{recruiting:job.recruiting}">
      <div class="job-stack workflow">
        <section v-if="job.status==='open'&&!job.recruiting" class="panel">
          <h2>小组认领</h2>
          <p v-if="loadingGroups">正在读取可认领的小组…</p>
          <p v-else-if="groupError" role="alert" class="job-error">{{groupError}} <button type="button" class="text-action" @click="loadTeams">重试</button></p>
          <form v-else-if="may('claim')&&!overdue(job)&&options.length" @submit.prevent="act('claim',{groupId:group})">
            <label>认领小组<select v-model="group" required :disabled="busy"><option v-for="team in options" :key="team.id" :value="team.id">{{team.title}}</option></select></label>
            <p>认领后其他小组无法再接这项任务。由你负责分工和交付，至少两位组员共同参与。</p>
            <button class="primary" :disabled="busy||!group"><Icon name="flag" :size="16"/>认领任务</button>
          </form>
          <template v-else-if="!publisher&&!overdue(job)">
            <p>只有小组的组长可以代表团队认领，班级不能直接认领。</p>
            <button class="quiet" @click="emit('people')">查看或加入小组</button>
          </template>
          <p v-else>{{overdue(job)?'已过认领截止时间。':'本任务尚未被认领。你可以在下方撤回。'}}</p>
        </section>
        <section v-if="may('takeover')" class="panel">
          <h2>组长交接</h2>
          <p>原负责人已不再是组长。{{!self&&job.participantCount?'你没有参与原分工，接管后原分工和贡献将清空，需要重新安排。':'接管后由你负责后续交付。'}}</p>
          <button class="primary" :disabled="busy" @click="act('takeover',{})">接管任务</button>
        </section>
        <section v-if="latest" class="panel">
          <TeamJobDelivery :key="latest.version" :job="job" :delivery="latest" :act="act" :my-id="me.id" :busy="busy"/>
          <details v-for="delivery in previous" :key="delivery.version" class="previous">
            <summary>第 {{delivery.version}} 版 · {{delivery.review?jobStatusLabels[delivery.review.decision]:'待验收'}} · {{jobTime(delivery.createdAt)}}</summary>
            <TeamJobDelivery :job="job" :delivery="delivery" :act="act" :my-id="me.id" :busy="busy"/>
          </details>
        </section>
        <TeamJobPlan v-if="may('plan')&&(!job.members.length||planning)" :job="job" :act="act" :busy="busy" @close="planning=false"/>
        <section v-if="job.members.length&&!planning&&!['submitted','accepted'].includes(job.status)" class="panel">
          <div class="job-row">
            <h2>分工与贡献</h2>
            <button v-if="may('plan')" class="quiet" :disabled="busy" @click="planning=true">调整分工</button>
          </div>
          <p>确认 {{job.confirmedCount}} / {{job.participantCount}}　提交贡献 {{job.contributedCount}} / {{job.participantCount}}</p>
          <div class="progress-track"><div :style="{width:100*job.contributedCount/job.participantCount+'%'}"/></div>
          <TeamJobMembers :members="job.members" :milestones="job.milestones" :budget-fen="job.budgetFen" :leader-id="job.leaderId" :my-id="me.id"/>
          <template v-if="may('confirm')&&self">
            <p>我确认承担以上分工{{job.budgetFen?'，同意我的份额为 '+yuan(self.shareFen):''}}。有疑问可先在任务中留言。</p>
            <button class="primary" :disabled="busy" @click="act('confirm',{})"><Icon name="check" :size="16"/>确认分工</button>
          </template>
          <p v-else-if="job.status==='planning'&&self?.confirmedAt">你已确认。请等待队友确认后再提交贡献。</p>
        </section>
        <form v-if="may('contribute')&&!planning" class="panel" @submit.prevent="act('contribute',{summary:evidence.trim(),url:url.trim()})">
          <fieldset class="submission-inputs" :disabled="busy">
            <h2>我的贡献</h2>
            <p>{{self?.duty}}</p>
            <label>贡献说明<textarea v-model="evidence" maxlength="2000" required placeholder="完成了哪些改动，如何检查？"/></label>
            <label>证据链接<input type="url" v-model.trim="url" placeholder="https://github.com/…/commit/…" maxlength="512" required></label>
            <p>提供可查阅的 HTTPS 提交、PR 或测试记录。链接会进入本次交付快照，请勿包含密钥或个人隐私。</p>
            <button class="primary" :disabled="!evidence.trim()||!url">{{self?.contribution?'更新贡献':'提交贡献'}}</button>
          </fieldset>
        </form>
        <form v-if="may('deliver')&&!planning" class="panel" @submit.prevent="deliver">
          <fieldset class="submission-inputs" :disabled="busy">
            <h2>小组交付 · 第 {{job.deliveryCount+1}} 版</h2>
            <p>请整合全员成果，在公开 GitHub 仓库的 Commits 中打开{{latest?'修正后的新提交':'本次提交'}}，复制含完整 40 位 SHA 的固定链接。</p>
            <label>固定提交链接<input type="url" v-model.trim="commit" maxlength="512" required placeholder="https://github.com/owner/repo/commit/…"></label>
            <label>交付说明<textarea v-model="summary" maxlength="3000" required :placeholder="latest?'对照上次反馈说明本次修改':'说明本版对应的里程碑和交付内容'"/></label>
            <label>复跑步骤<textarea v-model="testNotes" maxlength="3000" required placeholder="环境、启动命令、测试数据和预期结果"/></label>
            <p>平台会先向 GitHub 核验公开仓库和固定提交是否存在。通过后保存本版分工和贡献，由发布人复跑验收。验收期间暂停修改。</p>
            <p v-if="verifying" role="status" class="banner">正在核验 GitHub 仓库和提交，请稍候…</p>
            <button class="primary" :disabled="verifying||!commit||!summary.trim()||!testNotes.trim()">{{latest?'提交新版本':'提交交付'}}</button>
          </fieldset>
        </form>
        <section v-if="job.events.length||may('comment')" class="panel">
          <h2>协作记录</h2>
          <form v-if="may('comment')" @submit.prevent="discuss">
            <label>任务留言<textarea v-model="comment" placeholder="向发布人和小组沟通需求、进展或问题" required maxlength="1000" :disabled="busy"/></label>
            <button class="quiet" :disabled="busy||!comment.trim()">发送留言</button>
          </form>
          <ol class="activity">
            <li v-for="(e,i) in events" :key="job.events.length-i">
              <div class="job-row"><strong>{{e.username}}{{e.kind==='comment'?' 留言':''}}</strong><small>{{jobTime(e.createdAt)}}</small></div>
              <p class="job-block">{{e.message}}</p>
            </li>
          </ol>
          <button v-if="events.length<job.events.length" class="text-action" @click="eventLimit+=12">查看更多记录</button>
        </section>
        <details class="panel withdrawal" v-if="may('cancel')||may('release')" :key="job.status">
          <summary>{{may('cancel')?'撤回任务':'解除认领'}}</summary>
          <form @submit.prevent="withdraw">
            <p v-if="may('release')" class="job-error">解除后，当前分工、贡献和组内留言将从协作页面移除，小组需要重新认领。</p>
            <p v-else-if="job.recruiting" class="job-error">撤回任务会同时结束本轮邀请和公开认领。如果想保留任务，请改用上方「撤销邀请」。</p>
            <p v-else class="job-error">撤回后，任务将停止接受认领。</p>
            <label>原因<textarea v-model="reason" required maxlength="500" :disabled="busy"/></label>
            <button class="quiet" :disabled="busy||!reason.trim()">{{may('cancel')?'确认撤回':'确认解除认领'}}</button>
          </form>
        </details>
      </div>
      <aside class="panel brief">
        <h2>任务范围</h2>
        <p class="job-block">{{job.description}}</p>
        <p v-if="job.projectTitle">关联项目 · {{job.projectTitle}}</p>
        <small v-if="job.budgetFen">按验收通过的分工份额登记线下付款，由成员核实到账。平台不会转账。</small>
        <h2>验收清单</h2>
        <section v-for="(m,i) in job.milestones" :key="i">
          <h3><span>{{i+1}}</span>{{m.title}}</h3>
          <p class="job-block">{{m.criteria}}</p>
          <small v-if="m.skills?.length" class="job-skills">所需能力 · {{m.skills.map(key=>jobSkillLabels[key as JobSkill]??key).join('、')}}</small>
          <small v-if="job.members.length">负责 · {{job.members.filter(person=>person.milestones.includes(i)).map(person=>person.username).join('、')}}</small>
        </section>
      </aside>
    </div>
  </div>
</template>

<style scoped>
.mission{border:1px solid #ded2fa;border-radius:22px;padding:20px 24px;background:radial-gradient(circle at 2px 2px,#e2d6fb 1px,transparent 1.4px) 0 0/21px 21px,#f1ebff;color:#392769}
.mission.won{background:#e5fbf2;border-color:#c7eede;color:#125941}
.mission h1{margin:12px 0 9px;font-size:clamp(25px,3vw,37px);letter-spacing:-.035em}
.meta{display:flex;gap:6px 20px;flex-wrap:wrap;font-size:13px;line-height:1.6}
.late{color:#983c0b}
.mission ol{display:flex;list-style:none;max-width:610px;padding:0;margin:20px 0 12px}
.mission li{position:relative;flex:1;color:#74698f;font-size:13px;display:flex;align-items:center;gap:8px;font-weight:670}
.mission li:last-child{flex:none}
.mission li:not(:last-child)::after{content:'';flex:1;margin-right:9px;border-top:2px dashed #bcaddf}
.mission li span{display:grid;place-items:center;width:29px;height:29px;border-radius:11px;color:#513894;background:#fff;border:1px solid #e3d9f9;box-shadow:0 2px 0 #dccffb}
.mission li[aria-current],.mission li.done{color:#352267}
.mission li[aria-current] span{background:#6945c7;color:#fff;border-color:#643bc9;box-shadow:0 3px 0 #4a2b8a}
.mission li.done span{background:#197957;color:#fff;box-shadow:0 3px 0 #095d45;border-color:#197957}
.mission p{font-size:14px;font-weight:640;margin-top:12px}
.job-layout{display:grid;gap:15px;grid-template-columns:minmax(0,1fr) minmax(265px,33%);align-items:start}
.job-layout.recruiting{grid-template-columns:minmax(0,1fr)}
.recruiting .brief{grid-row:1}
.recruiting .workflow:empty{display:none}
.brief h2:not(:first-child){margin-top:20px}
.brief section{border-top:1px solid var(--line);margin-top:12px;padding-top:13px}
.brief h3{display:flex;align-items:baseline;gap:8px}
.brief h3 span{flex:none;display:grid;place-items:center;width:23px;height:23px;background:#eee6ff;color:#513494;border-radius:8px;font-size:13px}
.brief p,.brief small{margin-bottom:4px}
.job-skills{display:block}
.activity{padding:0;margin:15px 0 0;list-style:none}
.activity li{border-top:1px solid var(--line);padding:12px 0 5px;color:#342f44}
.activity p{margin-bottom:3px}
.previous{border-top:1px solid var(--line);padding-top:16px}
.previous summary{margin-bottom:14px}
.withdrawal{padding-block:15px}
.withdrawal summary{cursor:pointer;font-size:14px;color:#963a1a}
@container jobs (max-width:715px){
  .job-layout{grid-template-columns:minmax(0,1fr)}
  .brief{grid-row:1}
}
@container jobs (max-width:565px){
  .mission{padding:15px}
  .mission li,.mission li:last-child{flex:1;flex-direction:column;align-items:center;gap:5px;font-size:12px}
  .mission li:not(:last-child)::after{position:absolute;left:calc(50% + 16px);top:14px;width:calc(100% - 32px);margin:0}
}
</style>
