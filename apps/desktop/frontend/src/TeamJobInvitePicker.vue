<script setup lang="ts">
import {computed,ref} from 'vue'
import type {InvitePick,InviteRole} from '../../../../packages/contracts/jobInvites'
import {jobSkillLabels,type JobMatch,type JobMatchCandidate} from '../../../../packages/contracts/jobMatch'
import {overdue,type Job,type JobRequest} from './teamJobs'
import Icon from './Icon.vue'

const props=defineProps<{job:Job;result:JobMatch;busy:boolean;act:JobRequest}>()
type Choice='leader'|'member'|'leader_backup'|'member_backup'|'none'
type Row={person:JobMatchCandidate;choice:Choice}
const open=ref(false)
const group=ref(props.result.readyGroup?.id??'new')
const name=ref(Array.from(props.job.title).slice(0,55).join('')+'项目组')
const rows=ref<Row[]>([
  ...(props.result.leader?[{person:props.result.leader,choice:'leader' as const}]:[]),
  ...props.result.members.map(person=>({person,choice:'member' as const})),
  ...props.result.alternatives.map(person=>({person,choice:'none' as const})),
])
const chosen=computed(()=>rows.value.filter(row=>row.choice!=='none'))
const backups=computed(()=>chosen.value.filter(row=>row.choice.endsWith('_backup')))
const mainCount=computed(()=>chosen.value.length-backups.value.length)
const warning=computed(()=>{
  if(overdue(props.job))return '认领时间已截止。'
  if(group.value==='new'&&!name.value.trim())return '请填写要新建的项目小组名称。'
  if(chosen.value.filter(row=>row.choice==='leader').length!==1)return '请指定一位主选组长。'
  if(mainCount.value<2||mainCount.value>30)return '还需要 1 至 29 位主选组员。'
  if(backups.value.length>8)return '候补上限为 8 人。'
  if(group.value!=='new'&&chosen.value.some(row=>row.choice.startsWith('leader')&&!row.person.canLead)){
    return '使用已有小组时，组长及组长候补都必须是该组现任组长。'
  }
  return ''
})
const queue=(choice:Choice)=>backups.value.filter(row=>row.choice===choice)
function move(row:Row,direction:number){
  const same=queue(row.choice)
  const other=same[same.indexOf(row)+direction]
  if(!other)return
  const i=rows.value.indexOf(row),j=rows.value.indexOf(other)
  rows.value[i]=other;rows.value[j]=row
}
function send(){
  if(props.busy||warning.value)return
  const picks:InvitePick[]=chosen.value.map(({person,choice})=>({
    userId:person.userId,role:choice.startsWith('leader')?'leader':'member',backup:choice.endsWith('_backup'),
  }))
  void props.act('invite_start',group.value==='new'?{newGroupTitle:name.value.trim(),picks}:{groupId:group.value,picks})
}
const supplement=ref<{person:JobMatchCandidate;role:InviteRole}>()
const available=computed(()=>rows.value.map(r=>r.person).filter(p=>!props.job.recruitment?.invites.some(i=>i.userId===p.userId)))
function add(){
  if(!supplement.value||props.busy)return
  const {person,role}=supplement.value
  void props.act('invite_add',{userId:person.userId,role})
}
</script>

<template>
  <section v-if="job.actions.includes('invite_start')" class="picker">
    <p v-if="rows.length<2">发起邀请至少需要一名组长和一名组员。试试扩大范围或调整人数。</p>
    <template v-else>
      <button v-if="!open" type="button" class="primary" :disabled="busy" @click="open=true"><Icon name="people" :size="16"/>发起组队邀请</button>
      <fieldset v-else class="submission-inputs" :disabled="busy">
        <h3>核对邀请名单</h3>
        <label>邀请小组
          <select v-model="group" aria-label="邀请小组">
            <option v-if="result.readyGroup" :value="result.readyGroup.id">已有小组 · {{result.readyGroup.title}}</option>
            <option value="new">新建项目小组</option>
          </select>
        </label>
        <template v-if="group==='new'">
          <label>项目小组名称<input v-model="name" aria-label="项目小组名称" maxlength="60"></label>
          <p>同学接受邀请即同意加入新组。受邀组长认领时才会建组，你是组主。只加入已确认的名单，不影响原有组织。</p>
        </template>
        <p v-else>主选和候补都须在该组内，组长及组长候补须为这个小组的现任组长。跨组搭配请选「新建项目小组」。</p>
        <div v-for="row in rows" :key="row.person.userId" class="row" :class="{skipped:row.choice==='none'}">
          <div class="person">
            <strong>{{row.person.username}}</strong>
            <small>{{row.person.skills.map(s=>jobSkillLabels[s]).join('、')}}</small>
          </div>
          <select v-model="row.choice" :aria-label="'邀请角色 '+row.person.username">
            <option value="none">不邀请</option>
            <option value="leader">主选组长</option>
            <option value="member">主选组员</option>
            <option value="leader_backup">组长候补</option>
            <option value="member_backup">组员候补</option>
          </select>
          <div v-if="row.choice.endsWith('_backup')" class="queue">
            <small>同角色第 {{queue(row.choice).indexOf(row)+1}} 位</small>
            <button type="button" class="text-action" :disabled="queue(row.choice)[0]===row" :aria-label="'上移候补 '+row.person.username" @click="move(row,-1)">上移</button>
            <button type="button" class="text-action" :disabled="queue(row.choice).at(-1)===row" :aria-label="'下移候补 '+row.person.username" @click="move(row,1)">下移</button>
          </div>
        </div>
        <strong class="totals">主选 {{mainCount}} 人 · 候补 {{backups.length}} / 8 人</strong>
        <p>发送后暂停公开认领，仅主选收到邀请。有人拒绝、退出或被移除时，按同角色候补顺序自动补发。分工和报酬仍需另行确认。</p>
        <p v-if="warning" role="status" class="job-error">{{warning}}</p>
        <div class="actions">
          <button type="button" class="primary" :disabled="!!warning" @click="send">发送组队邀请</button>
          <button type="button" class="quiet" @click="open=false">暂不发送</button>
        </div>
      </fieldset>
    </template>
  </section>
  <section v-else-if="job.actions.includes('invite_add')&&job.recruitment" class="picker">
    <h3>补邀空缺角色</h3>
    <p>仅列出本轮尚未邀请的同学。{{job.recruitment.newGroup?'接受后随组长认领加入新组。':'只能邀请「'+job.recruitment.groupTitle+'」已有成员，组长须是本组现任组长。'}}</p>
    <p v-if="!available.length">本次推荐中暂无新人选。可更换范围或增加组队人数后再试。</p>
    <template v-if="!supplement">
      <div v-for="person in available" :key="person.userId" class="job-row row">
        <strong>{{person.username}}</strong>
        <div class="actions">
          <button v-if="job.recruitment.leaderVacant&&(job.recruitment.newGroup||person.canLead)" type="button" class="quiet" :disabled="busy" :aria-label="'补邀组长 '+person.username" @click="supplement={person,role:'leader'}">补邀组长</button>
          <button v-if="job.recruitment.memberVacancies" type="button" class="quiet" :disabled="busy" :aria-label="'补邀组员 '+person.username" @click="supplement={person,role:'member'}">补邀组员</button>
          <small v-if="!job.recruitment.memberVacancies&&!job.recruitment.newGroup&&!person.canLead">暂不具备组长资格</small>
        </div>
      </div>
    </template>
    <template v-else>
      <p>邀请 <strong>{{supplement.person.username}}</strong> 担任「{{job.recruitment.groupTitle}}」的{{supplement.role==='leader'?'组长':'组员'}}？确认后会立即发送。</p>
      <div class="actions">
        <button type="button" class="primary" :disabled="busy" @click="add">确认补邀</button>
        <button type="button" class="quiet" :disabled="busy" @click="supplement=undefined">取消</button>
      </div>
    </template>
  </section>
</template>

<style scoped>
.picker{border-top:1px solid #cce6df;margin-top:17px;padding-top:16px;font-size:14px}
.row{display:flex;align-items:center;gap:7px 14px;padding:10px 0;border-top:1px solid #dceae7;flex-wrap:wrap}
.row.skipped{color:var(--muted)}
.person{flex:1 1 140px;min-width:0}
.person small{display:block;margin-top:3px}
.row select{width:138px;max-width:100%}
.queue{display:flex;gap:8px;align-items:center;flex-wrap:wrap}
.queue button{padding:5px}
.totals{display:block;margin-top:12px;color:var(--accent)}
.picker .actions{margin:0}
@container jobs (max-width:515px){
  .row select{width:100%}
  .person{flex-basis:100%}
}
</style>
