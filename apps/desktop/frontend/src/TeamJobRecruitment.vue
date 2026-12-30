<script setup lang="ts">
import {computed,ref,watch} from 'vue'
import type {JobRecruitment} from '../../../../packages/contracts/jobInvites'
import {jobTime,overdue,type Job,type JobActions,type JobRequest} from './teamJobs'
import Icon from './Icon.vue'

const props=defineProps<{team:JobRecruitment;job:Job;myId:string;busy:boolean;act:JobRequest}>()
const publisher=computed(()=>props.job.publisherId===props.myId)
const locked=computed(()=>props.team.status==='confirmed')
const mine=computed(()=>props.team.invites.find(i=>i.userId===props.myId))
const active=computed(()=>props.team.invites.filter(i=>i.status==='pending'||i.status==='accepted').sort((a,b)=>Number(b.role==='leader')-Number(a.role==='leader')))
const history=computed(()=>props.team.invites.filter(i=>i.status==='declined'||i.status==='removed'))
const lists=computed(()=>[
  {title:locked.value?'已确认名单':'邀请名单',items:active.value},
  ...(!locked.value&&publisher.value?[
    {title:'组长候补',items:props.team.invites.filter(i=>i.status==='queued'&&i.role==='leader')},
    {title:'组员候补',items:props.team.invites.filter(i=>i.status==='queued'&&i.role==='member')},
  ]:[]),
].filter(list=>list.items.length))
const may=(action:keyof JobActions)=>props.job.actions.includes(action)&&(action==='invite_cancel'||!overdue(props.job))
const roles={leader:'组长',member:'组员'}
const statusLabels={pending:'待回复',accepted:'已接受',declined:'已退出',removed:'已移除',queued:'候补中'}
const agreement=ref(false),removing=ref(''),decision=ref<''|'cancel'|'confirm'|'decline'>('')
watch(()=>props.job.revision,()=>{decision.value='';removing.value=''})
watch([()=>mine.value?.id,()=>props.team.groupTitle],()=>{agreement.value=false})
function accept(){
  if(!mine.value||(props.team.newGroup&&!agreement.value)||!may('invite_accept'))return
  void props.act('invite_accept',{inviteId:mine.value.id})
}
function claim(){
  if(!may('claim')||!locked.value||mine.value?.role!=='leader'||mine.value.status!=='accepted')return
  void props.act('claim',{groupId:props.team.newGroup?'':props.team.groupId!})
}
</script>
<template>
  <section class="panel recruitment" :class="{locked}" aria-label="组队进度">
    <header class="job-row">
      <h2>{{publisher?'组队进度':'组队邀请'}}</h2>
      <span class="state-pill" :data-state="locked?'accepted':'planning'">{{locked?'组队已确认':'已接受 '+team.acceptedCount+' / '+team.teamSize+' 人'}}</span>
    </header>
    <div class="team-title">
      <Icon name="people" :size="18"/> <strong>{{team.groupTitle}}</strong>
      <small>{{team.newGroup?'新项目小组 · 认领时创建':'已有小组'}}</small>
    </div>
    <template v-if="!locked">
      <div class="progress-track" aria-hidden="true"><div :style="{width:100*team.acceptedCount/team.teamSize+'%'}"/></div>
      <div class="job-row">
        <small>{{team.pendingCount}} 人待回复 · 组长{{team.leaderVacant?'空缺':'已有人选'}} · 组员空缺 {{team.memberVacancies}} 人</small>
        <small>{{jobTime(job.dueAt)}} 前需完成认领</small>
      </div>
    </template>
    <fieldset class="submission-inputs" :disabled="busy">
      <template v-if="!publisher&&mine">
        <div class="my-invite">
          <h3>{{mine.backup?'候补邀请 · ':''}}受邀角色 · {{roles[mine.role]}} · {{statusLabels[mine.status]}}</h3>
          <p v-if="mine.status==='declined'">你已退出本轮邀请，无需继续操作。</p>
          <template v-else>
            <p v-if="team.newGroup">接受即同意在组长认领时加入「{{team.groupTitle}}」。发布人 {{job.publisherName}} 是新组组主，原有组织关系保持不变。</p>
            <p v-else>接受后，你将以「{{team.groupTitle}}」的{{roles[mine.role]}}身份参与。{{mine.role==='leader'?'你需要代表这个小组认领任务。':'由受邀组长统一认领。'}}</p>
            <p>分工和报酬需在认领后另行确认。{{locked?'名单已锁定。':'在发布人确认组队前可以退出。'}}</p>
            <label v-if="team.newGroup&&may('invite_accept')" class="checkbox">
              <input v-model="agreement" type="checkbox" aria-label="同意加入新建项目小组">同意加入新建项目小组
            </label>
            <div v-if="decision!=='decline'" class="actions">
              <button v-if="may('invite_accept')" type="button" class="primary" :disabled="team.newGroup&&!agreement" @click="accept">接受邀请</button>
              <button v-if="may('invite_decline')" type="button" class="quiet" @click="decision='decline'">{{mine.status==='accepted'?'退出邀请':'拒绝邀请'}}</button>
            </div>
            <template v-else-if="may('invite_decline')">
              <p class="job-error">退出后本轮不能再次加入，有同角色候补时会自动向下一位发出邀请。</p>
              <div class="actions">
                <button type="button" class="quiet" @click="act('invite_decline',{inviteId:mine.id})">{{mine.status==='accepted'?'确认退出':'确认拒绝'}}</button>
                <button type="button" class="text-action" @click="decision=''">取消</button>
              </div>
            </template>
          </template>
        </div>
      </template>
      <template v-if="publisher||locked">
        <p v-if="!locked">主选拒绝、退出或被移除后，同角色候补按顺序收到邀请。没有候补时，可以重新匹配并手动补邀。</p>
        <section v-for="list in lists" :key="list.title" class="roster">
          <h3>{{list.title}} · {{list.items.length}} 人</h3>
          <div v-for="(entry,index) in list.items" :key="entry.id" class="person">
            <div class="job-row">
              <div class="person-name">
                <span class="position">{{entry.status==='queued'?index+1:roles[entry.role]}}</span>
                <strong>{{entry.username}}</strong>
                <small v-if="entry.backup&&entry.status!=='queued'">候补递补</small>
              </div>
              <div class="person-action">
                <span class="state-pill" :data-state="entry.status==='accepted'?'accepted':entry.status==='queued'?'cancelled':'planning'">{{statusLabels[entry.status]}}</span>
                <button v-if="may('invite_remove')&&removing!==entry.id" type="button" class="text-action" :aria-label="'移除邀请 '+entry.username" @click="removing=entry.id;decision=''">移除</button>
              </div>
            </div>
            <div v-if="removing===entry.id&&may('invite_remove')" class="decision">
              <p>移除 {{entry.username}} 后本轮不能再邀请。{{entry.status==='queued'?'此人将离开候补队列。':'同角色候补将按顺序自动补位。'}}</p>
              <div class="actions">
                <button type="button" class="quiet" @click="act('invite_remove',{inviteId:entry.id})">确认移除</button>
                <button type="button" class="text-action" @click="removing=''">取消</button>
              </div>
            </div>
          </div>
        </section>
        <details v-if="publisher&&history.length">
          <summary>退出与移除记录 · {{history.length}} 人</summary>
          <p v-for="entry in history" :key="entry.id">{{entry.username}} · {{roles[entry.role]}} · {{statusLabels[entry.status]}}</p>
        </details>
      </template>
      <template v-if="publisher">
        <div v-if="decision==='confirm'&&may('invite_confirm')" class="decision">
          <p>确认后锁定 {{team.teamSize}} 人，只有受邀组长可以认领。{{team.newGroup?'认领时会创建项目小组并加入已确认的参与人。':'认领时复用已有小组，不新增成员。'}}</p>
          <div class="actions">
            <button type="button" class="primary" @click="act('invite_confirm',{})">确认锁定名单</button>
            <button type="button" class="quiet" @click="decision=''">返回核对</button>
          </div>
        </div>
        <div v-else-if="decision==='cancel'&&may('invite_cancel')" class="decision">
          <p>本轮全部邀请和候补将失效。任务保留，{{overdue(job)?'但认领已截止。':'其他小组将可以公开认领。'}}</p>
          <div class="actions">
            <button type="button" class="quiet" @click="act('invite_cancel',{})">确认撤销邀请</button>
            <button type="button" class="text-action" @click="decision=''">取消</button>
          </div>
        </div>
        <div v-else class="actions">
          <button v-if="may('invite_confirm')" type="button" class="primary" @click="decision='confirm';removing=''">确认组队</button>
          <button v-if="may('invite_cancel')" type="button" class="quiet" @click="decision='cancel';removing=''">撤销邀请</button>
        </div>
      </template>
      <template v-else-if="locked&&mine?.role==='leader'">
        <template v-if="may('claim')">
          <p>确认认领后，{{team.newGroup?'将创建项目小组并加入以上参与人。':''}}你负责安排全员分工并提交交付。</p>
          <button type="button" class="primary" @click="claim"><Icon name="flag" :size="16"/>认领任务</button>
        </template>
        <p v-else-if="!overdue(job)" class="job-error">当前无法认领，请联系发布人核对组长资格。</p>
      </template>
    </fieldset>
  </section>
</template>
<style scoped>
.recruitment{background:linear-gradient(145deg,#f4efff,white 54%);border-color:#dfd4f8}
.recruitment.locked{background:linear-gradient(145deg,#e6faf1,white 55%);border-color:#c2ebdb}
.team-title,.person-name,.person-action{display:flex;align-items:center;gap:6px 10px;flex-wrap:wrap}
.team-title{margin-top:13px;font-size:16px}
.team-title svg{color:var(--accent)}
.progress-track{margin:13px 0 7px}
.progress-track>div{background:#269d78}
.my-invite,.decision{margin-top:14px;padding:14px;border-radius:14px;background:#f6f5fc;border:1px solid #e6e0f2}
.decision{background:#fff7e7;border-color:#efd5a7}
.decision p{margin:0}
.recruitment .actions{margin-bottom:0}
.recruitment .checkbox{cursor:pointer;line-height:1.65}
.checkbox input{flex:none;width:17px;height:17px;accent-color:var(--accent)}
.roster{margin:15px 0}
.person{border-bottom:1px solid var(--line);padding:9px 0;font-size:14px}
.person-name{min-width:0}
.position{background:#eee8fb;color:#4b3293;font-weight:690;font-size:12px;border-radius:9px;padding:5px 9px}
.person-action button{min-height:30px;padding:5px}
@container jobs (max-width:480px){
  .my-invite,.decision{padding:11px}
  .person-action{gap:5px 7px}
}
</style>
