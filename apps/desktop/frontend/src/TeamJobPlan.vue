<script setup lang="ts">
import {computed,onMounted,ref} from 'vue'
import {cloud,message} from './api'
import {parseFen,yuan,type Job,type JobRequest} from './teamJobs'

const props=defineProps<{job:Job;act:JobRequest;busy:boolean}>()
const emit=defineEmits<{close:[]}>()
type Member={userId:string;username:string;duty:string;role:string}
type Candidate=Member & {selected:boolean;amount:string;milestones:number[]}
const roster=ref<Candidate[]>([]),loading=ref(false),error=ref(''),search=ref(''),resetOK=ref(false)
const locked=computed(()=>props.job.recruitment?.status==='claimed')
const selected=computed(()=>roster.value.filter(m=>m.selected))
const filtered=computed(()=>roster.value.filter(m=>m.selected||m.username.toLowerCase().includes(search.value.toLowerCase())))
const total=computed(()=>selected.value.reduce((n,m)=>n+parseFen(m.amount),0))
const needsReset=computed(()=>props.job.members.some(m=>m.confirmedAt||m.contribution))
const warning=computed(()=>{
  if(locked.value&&selected.value.length!==props.job.recruitment?.teamSize)return '组队名单不完整，请刷新任务后重新核对。'
  if(selected.value.length<2)return '至少需要两位参与人，请再选一位队友。'
  if(selected.value.length>30)return '最多选择 30 位参与人。'
  if(selected.value.some(m=>!m.duty.trim()||!m.milestones.length))return '每人都要填写职责，并至少负责一个里程碑。'
  if(props.job.milestones.some((_,i)=>!selected.value.some(m=>m.milestones.includes(i))))return '请给每个里程碑安排负责人。'
  if(!Number.isFinite(total.value))return '分配金额需为非负数字，最多保留两位小数。'
  if(total.value!==props.job.budgetFen)return '请将分配总额调整到任务预算。'
  return ''
})
function distribute(){
  const n=selected.value.length
  selected.value.forEach((m,i)=>{
    const share=Math.floor(props.job.budgetFen/n)+(i<props.job.budgetFen%n?1:0)
    m.amount=(share/100).toFixed(2)
  })
}
async function load(){
  loading.value=true;error.value=''
  try{
    const all:Member[]=[]
    if(locked.value){
      for(const person of props.job.recruitment!.invites){
        if(person.status==='accepted')all.push({userId:person.userId,username:person.username,role:person.role,duty:''})
      }
    }else{
      while(true){
        const result=await cloud<{members:Member[];memberCount:number}>('/organizations/'+props.job.groupId+'?limit=100&memberOffset='+all.length)
        all.push(...result.members)
        if(!result.members.length||all.length>=result.memberCount)break
      }
    }
    roster.value=all.filter(m=>m.userId!==props.job.publisherId&&m.role!=='owner').map(m=>{
      const assigned=props.job.members.find(x=>x.userId===m.userId)
      return {
        ...m,selected:locked.value||!!assigned||m.userId===props.job.leaderId,duty:assigned?.duty??m.duty??'',
        milestones:assigned?[...assigned.milestones]:props.job.milestones.length===1?[0]:[],
        amount:String((assigned?.shareFen??0)/100),
      }
    }).sort((a,b)=>Number(b.userId===props.job.leaderId)-Number(a.userId===props.job.leaderId))
  }catch(e){error.value=message(e)}finally{loading.value=false}
}
async function submit(){
  if(warning.value||(needsReset.value&&!resetOK.value))return
  const members=selected.value.map(m=>({userId:m.userId,duty:m.duty.trim(),milestones:m.milestones,shareFen:parseFen(m.amount)}))
  if(await props.act('plan',{members}))emit('close')
}
onMounted(load)
</script>

<template>
  <form class="panel" @submit.prevent="submit">
    <div class="job-row">
      <h2>{{job.members.length?'调整分工':'安排分工'}}</h2>
      <button v-if="job.members.length" type="button" class="text-action" :disabled="busy" @click="emit('close')">取消调整</button>
    </div>
    <p v-if="locked">名单已按组队邀请锁定。请为每位参与人安排职责和里程碑，提交后仍需全员确认分工和报酬。</p>
    <p v-else>组长必须参与。与队友商量职责和里程碑，发布人和小组创建者不参与分工。</p>
    <p v-if="loading" role="status">正在读取小组成员…</p>
    <p v-else-if="error" class="job-error" role="alert">{{error}} <button type="button" class="text-action" @click="load">重试</button></p>
    <fieldset v-else class="submission-inputs" :disabled="busy">
      <p v-if="!locked&&roster.length<2" class="job-error">请联系老师邀请更多同学加入，再刷新成员。</p>
      <div class="job-row">
        <strong>已选 {{selected.length}} 人</strong>
        <button v-if="!locked" type="button" class="text-action" @click="load">刷新成员并重置选择</button>
      </div>
      <label v-if="!locked&&roster.length>8">查找成员<input v-model.trim="search" type="search" placeholder="输入用户名，已选成员始终显示"></label>
      <div v-for="m in filtered" :key="m.userId" class="candidate" :class="{chosen:m.selected}">
        <label class="checkbox">
          <input v-model="m.selected" type="checkbox" :aria-label="'选择成员 '+m.username" :disabled="locked||m.userId===job.leaderId||(!m.selected&&selected.length>=30)">
          {{m.username}}<span class="tag" v-if="m.userId===job.leaderId">负责组长</span>
        </label>
        <template v-if="m.selected">
          <label>分工<input v-model="m.duty" :aria-label="'分工 '+m.username" placeholder="具体负责什么，要交付什么？" maxlength="500" required></label>
          <div class="responsibilities">
            <label v-for="(milestone,i) in job.milestones" :key="i" class="checkbox">
              <input v-model="m.milestones" type="checkbox" :value="i" :aria-label="'里程碑 '+(i+1)+' '+m.username">
              {{i+1}} · {{milestone.title}}
            </label>
          </div>
          <label v-if="job.budgetFen">分配金额（元）<input v-model.trim="m.amount" inputmode="decimal" :aria-label="'分配金额 '+m.username" maxlength="10" required></label>
        </template>
      </div>
      <template v-if="job.budgetFen">
        <div class="job-row allocation">
          <strong>已分配 {{Number.isFinite(total)?yuan(total):'—'}} / {{yuan(job.budgetFen)}}</strong>
          <button type="button" class="quiet" :disabled="selected.length<2" @click="distribute">平均分配</button>
        </div>
        <small>平均分配后余下的分依次给前几位成员。验收通过时锁定份额，金额为 0 的成员无需确认收款。平台不会转账。</small>
      </template>
      <label v-if="needsReset" class="checkbox reset"><input type="checkbox" v-model="resetOK" required>确认替换分工并清除已提交的分工确认和贡献，所有人须重新确认。</label>
      <p v-if="warning" class="job-error">{{warning}}</p>
      <button class="primary" :disabled="!!warning||(needsReset&&!resetOK)">保存分工</button>
    </fieldset>
  </form>
</template>

<style scoped>
.candidate{margin:8px 0;border:1px solid var(--line);border-radius:13px;padding:0 14px}
.candidate.chosen{background:#f8f5ff;border-color:#dacff8}
.responsibilities{display:flex;gap:6px 14px;flex-wrap:wrap;margin:2px 0 14px}
.responsibilities label{margin:0;font-weight:550;line-height:1.5}
.checkbox{cursor:pointer}
.checkbox input{flex:none;accent-color:var(--accent)}
.allocation{margin:14px 0 5px;color:var(--accent);font-size:14px}
.reset{background:#fff5e5;color:#8b4a0a;padding:12px;border-radius:12px;line-height:1.6}
.primary{display:flex;margin-top:12px}
</style>
