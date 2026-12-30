<script setup lang="ts">
import {computed,ref} from 'vue'
import type {GrowthProfile} from '../../../../packages/contracts/growth'
import type {Me,Record,Submission} from './model'
import {dimensions,labels,workLabel} from './model'
import {completedCount} from './assessment'
import {isMicro,passedVersion} from './learningRoute'
import {external,message} from './api'
import {jobTime} from './teamJobs'
import Radar from './Radar.vue'

const props=defineProps<{
  profile?:GrowthProfile;self:boolean;me?:Me;stages?:Record[];tasks?:Record[]
  works?:Submission[];worksError?:string;titleFor?:(id:string)=>string
}>()
defineEmits<{jump:[id:string,taskId?:string]}>()
const selected=ref(''),error=ref('')
const abilities=computed(()=>props.profile?.abilities??(props.self?props.me?.abilities:undefined)??[])
const ability=computed(()=>abilities.value.find(item=>item.dimension===selected.value))
const stageProgress=computed(()=>(props.stages??[]).map(stage=>{
  const tasks=(props.tasks??[]).filter(item=>item.stageId===stage.id)
  return {id:stage.id,title:stage.title,total:tasks.length,done:completedCount(tasks,props.me?.completion??[])}
}))
const total=computed(()=>props.profile?.taskCount??props.tasks?.length??0)
const exercises=computed(()=>(props.tasks??[]).filter(isMicro))
const challenges=computed(()=>(props.tasks??[]).filter(item=>!isMicro(item)))
const tally=(items:Record[])=>items.filter(item=>passedVersion(props.me,item)).length
const passed=computed(()=>props.profile?.completedCount??completedCount(props.tasks??[],props.me?.completion??[]))
const personal=computed(()=>props.profile?.personalProjects??[])
const remaining=computed(()=>{
  const shown=new Set(personal.value.map(p=>p.submissionId))
  return (props.works??[]).filter(w=>!shown.has(w.id)&&!exercises.value.some(t=>t.id===w.taskId))
})
function toggle(id:string){selected.value=selected.value===id?'':id}
async function source(url:string){
  error.value=''
  try{await external(url)}catch(e){error.value=message(e)}
}
</script>
<template>
  <div class="learning" :class="{offline:me?.offline}">
    <section class="panel progress">
      <div class="growth-row">
        <h2>学习进度</h2>
        <span class="xp">{{me&&!me.offline?(profile?.xp??me.xp)+' XP':'经验待同步'}}</span>
      </div>
      <strong class="progress-stat">{{passed}} / {{total}}</strong>
      <p>已通过关卡（含旧版）</p>
      <div class="progress-track"><div :style="{width:100*passed/Math.max(total,1)+'%'}"/></div>
      <div v-if="self&&exercises.length" class="learning-counts">
        <strong>小关 {{tally(exercises)}} / {{exercises.length}}</strong>
        <strong>综合关 {{tally(challenges)}} / {{challenges.length}}</strong>
        <small v-if="me?.offline">按当前课程版本计算。答对全部题目、通过本地实操都会计入本机进度。</small>
        <small v-else>按当前课程版本计算。小关答对全部题目、本地实操通过验收并同步后，都计入进度。</small>
      </div>
      <ul v-if="self" class="flat-list stages">
        <li v-for="row in stageProgress" :key="row.id"><span>{{row.title}}</span><strong>{{row.done}} / {{row.total}}</strong></li>
      </ul>
      <p v-if="profile?.scope==='managed'">每个小组项目可展开查看个人职责、贡献证据与验收反馈。</p>
    </section>
    <section v-if="!me?.offline" class="panel ratings">
      <h2>正式能力评价</h2>
      <p>仅展示已生效的专项评级。选择维度查看详情，待评估维度不计分。</p>
      <Radar :abilities="abilities" @select="toggle($event.dimension)"/>
      <div class="ability-grid">
        <button v-for="[id,title] in dimensions" :key="id" :aria-pressed="selected===id" @click="toggle(id)">
          <span>{{title}}</span>
          <strong>{{abilities.find(a=>a.dimension===id)?.level?'等级 '+abilities.find(a=>a.dimension===id)?.level:'待评估'}}</strong>
        </button>
      </div>
      <div v-if="selected" class="inset">
        <strong>{{dimensions.find(d=>d[0]===selected)?.[1]}}</strong>
        <p v-if="ability?.level">等级 {{ability.level}}<template v-if="ability.rubricVersion"> · 标准 v{{ability.rubricVersion}}</template><template v-if="ability.earnedAt"> · {{jobTime(ability.earnedAt)}}</template></p>
        <p v-else>待评估</p>
        <template v-if="self||profile?.scope==='admin'">
          <p v-if="ability?.evidence">评审证据 · {{ability.evidence}}</p>
          <button v-if="ability?.submissionId" class="quiet" @click="$emit('jump',ability.submissionId)">查看项目证据</button>
        </template>
      </div>
    </section>
    <section class="panel works" v-if="!me?.offline&&(self||profile?.scope==='admin')">
      <div class="growth-row">
        <h2>作品</h2>
        <small v-if="profile">独立项目挑战 · {{profile.personalCount}} 项</small>
      </div>
      <p v-if="error" role="alert">{{error}}</p>
      <template v-if="personal.length">
        <p>每个独立项目展示最近一次提交，最多 10 项。</p>
        <ul class="flat-list">
          <li v-for="item in personal" :key="item.submissionId">
            <div>
              <button class="text-action" @click="$emit('jump',item.submissionId,item.taskId)">{{item.title}}</button>
              <small>{{labels[item.status]??item.status}} · 提交 {{item.attempts}} 次 · {{jobTime(item.createdAt)}}</small>
            </div>
            <button v-if="item.commitUrl" class="quiet" @click="source(item.commitUrl)">固定提交</button>
          </li>
        </ul>
      </template>
      <p v-if="worksError" role="alert">{{worksError}}</p>
      <p v-else-if="!personal.length&&!remaining.length">{{self?'提交作品后会在这里显示。':'暂无独立项目提交。'}}</p>
      <template v-if="self&&remaining.length">
        <h3 v-if="personal.length">其他作品与历史提交</h3>
        <ul class="flat-list">
          <li v-for="item in remaining" :key="item.id">
            <div>
              <button class="text-action" @click="$emit('jump',item.id,item.taskId)">{{titleFor?.(item.taskId)??item.taskId}}</button>
              <small>{{workLabel(item)}}<template v-if="item.createdAt"> · {{jobTime(item.createdAt)}}</template></small>
            </div>
            <button v-if="item.sourceUrl||item.repositoryUrl||item.repository" class="quiet" @click="source(item.sourceUrl||item.repositoryUrl||item.repository||'')">GitHub</button>
          </li>
        </ul>
      </template>
    </section>
  </div>
</template>
<style scoped>
.learning{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));grid-template-rows:auto 1fr;gap:0 16px;align-items:start}
.learning.offline{display:block}
.progress{grid-column:1}
.learning-counts{display:flex;align-items:center;flex-wrap:wrap;gap:6px 13px;padding:11px 13px;background:#f4f1fd;border-radius:13px;color:var(--accent);font-size:13px;margin-top:13px}
.learning-counts small{flex-basis:100%}
.ratings{grid-column:2;grid-row:1/3}
.works{grid-column:1}
.learning .flat-list{margin-bottom:0}
.stages strong{flex:none}
.learning .ability-grid>button{flex-wrap:wrap;gap:3px;padding:9px;line-height:1.45;border-radius:9px}
.ability-grid [aria-pressed=true]{color:var(--accent);background:#ece4ff}
.works .flat-list li{flex-wrap:wrap}
.works .text-action{padding-inline:0}
.works small{display:block}
.works .flat-list>li>div{min-width:0;max-width:100%}
.works h3{font-size:15px}
@container growth (max-width:670px){
  .learning{display:block}
}
</style>
