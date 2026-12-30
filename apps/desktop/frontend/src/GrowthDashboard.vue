<script setup lang="ts">
import {computed,nextTick,onBeforeUnmount,ref,shallowRef,watch} from 'vue'
import type {GrowthProfile} from '../../../../packages/contracts/growth'
import {cloud,message} from './api'
import type {Me,Record,Submission} from './model'
import Icon from './Icon.vue'
import GrowthOverview from './GrowthOverview.vue'
import GrowthExperience from './GrowthExperience.vue'
import GrowthLearning from './GrowthLearning.vue'
import DailyPractice from './DailyPractice.vue'

const props=defineProps<{
  me?:Me;student?:{id:string;username:string;apprentice?:boolean};sessionError?:string
  stages?:Record[];tasks?:Record[];works?:Submission[];worksError?:string;titleFor?:(id:string)=>string
}>()
const emit=defineEmits<{refresh:[];back:[];settings:[];jobs:[id?:string];jump:[id:string,taskId?:string];review:[id:string]}>()
const profile=shallowRef<GrowthProfile>()
const signedIn=computed(()=>!!props.me&&props.me.role!=='guest')
const loading=ref(false),error=ref(''),offset=ref(0),limit=5
const records=ref<HTMLElement>()
let requestId=0
async function load(start=0,move=false){
  const person=props.student?.id??props.me?.id
  if(!signedIn.value||!person||props.me?.offline)return
  const request=++requestId
  error.value='';loading.value=true;offset.value=start
  try{
    const path='/growth/'+(props.student?encodeURIComponent(person):'me')
    const result=await cloud<GrowthProfile>(path+'?limit='+limit+'&offset='+start)
    if(request!==requestId)return
    const scope=props.student?(props.me?.role==='admin'?'admin':props.me?.role==='mentor'?'managed':'peer'):'self'
    if(result.id!==person||result.scope!==scope)throw new Error('登录身份已变化，请刷新后再查看。')
    if(start>0&&start>=result.total){
      await load(Math.max(0,Math.floor((result.total-1)/limit)*limit),move)
      return
    }
    profile.value=result
    if(move)void nextTick(()=>records.value?.scrollIntoView({block:'start'}))
  }catch(e){
    if(request!==requestId)return
    profile.value=undefined
    error.value=message(e)
  }finally{if(request===requestId)loading.value=false}
}
function refresh(){
  if(!props.student)emit('refresh')
  void load(offset.value)
}
watch([()=>props.me?.id,()=>props.me?.role,()=>props.me?.offline,()=>props.student?.id],()=>{
  requestId++;profile.value=undefined;loading.value=false;error.value='';offset.value=0
  void load()
},{immediate:true})
onBeforeUnmount(()=>{requestId++})
</script>
<template>
  <section class="growth-dashboard" :aria-busy="loading">
    <button v-if="student" class="text-action back" @click="emit('back')"><Icon name="back" :size="17"/>返回师父与同学</button>
    <header class="growth-row">
      <h1>{{student?student.username+' 的成长档案':'我的成长'}}</h1>
      <button class="quiet" :disabled="loading" @click="refresh"><Icon name="refresh" :size="16"/>{{loading?'刷新中…':me?.modeOffline?'离线设置':'刷新'}}</button>
    </header>
    <DailyPractice v-if="!student&&tasks" :me="me" :tasks="tasks" @review="emit('review',$event)"/>
    <div v-if="sessionError" role="status" class="banner warning">{{sessionError}}</div>
    <p v-if="student" class="scope-note">
      <Icon name="shield" :size="17"/>
      <span v-if="me?.role==='student'">师父视角 · 仅可查看徒弟的学习进度、云端 XP 和已生效的专项等级。</span>
      <span v-else-if="me?.role==='mentor'">{{student.apprentice?'师父':'教师'}}视角 · 仅统计你发布或所在小组的实战项目及对应收入。可查看学习进度和正式等级，个人作品、评级证据和付款明细不在此展示。</span>
      <span v-else>管理员视角 · 可查看这名学生的完整成长档案。收入以学生本人确认到账为准。</span>
    </p>
    <p v-if="me?.offline" class="offline-note">当前显示本机练习进度。联网后可同步学习记录、查看正式评级和作品。</p>
    <div v-else-if="!signedIn&&!student" class="student-intro">
      <div><h2>解锁实战记录</h2><p>登录后加入小组，确认分工。你的贡献、验收反馈和已确认收入将显示在这里。</p></div>
      <button class="primary" @click="emit('settings')">登录或注册</button>
    </div>
    <div v-else-if="error" role="alert" class="banner warning growth-row">
      <span>成长档案读取失败。{{error}}</span><button class="quiet" @click="refresh">重试</button>
    </div>
    <div v-else-if="loading&&!profile" class="empty" role="status">正在读取成长档案…</div>
    <template v-if="profile&&profile.scope!=='peer'">
      <GrowthOverview :profile="profile"/>
      <section ref="records" class="panel experiences" aria-labelledby="growth-projects">
        <div class="growth-row">
          <h2 id="growth-projects">项目经历</h2>
          <small>{{loading?'读取中…':'按最新进展排序 · 共 '+profile.total+' 项'}}</small>
        </div>
        <template v-if="profile.total">
          <GrowthExperience v-for="item in profile.items" :key="item.jobId" :project="item" :managed="profile.scope==='managed'" @open="emit('jobs',item.jobId)"/>
          <nav v-if="profile.total>limit" class="growth-row pages" aria-label="项目经历翻页">
            <button class="quiet" :disabled="loading||!offset" @click="load(offset-limit,true)">上一页经历</button>
            <small>{{offset/limit+1}} / {{Math.ceil(profile.total/limit)}}</small>
            <button class="quiet" :disabled="loading||offset+limit>=profile.total" @click="load(offset+limit,true)">下一页经历</button>
          </nav>
        </template>
        <p v-else-if="student">{{profile.scope==='managed'?'当前权限范围内还没有已确认分工的项目。':'这名学生还没有确认过小组分工。'}}</p>
        <div v-else class="growth-row first-job">
          <p>确认小组分工后，第一段项目经历就会出现在这里。</p>
          <button class="primary" @click="emit('jobs')">去小组任务 <Icon name="arrow" :size="16"/></button>
        </div>
      </section>
    </template>
    <GrowthLearning v-if="!student||profile" :profile="profile" :self="!student" :me="me" :tasks="tasks" :stages="stages"
      :works="works" :works-error="worksError" :title-for="titleFor" @jump="(id:string,taskId?:string)=>emit('jump',id,taskId)"/>
  </section>
</template>
<style scoped>
.growth-dashboard{min-width:0;overflow-wrap:anywhere;container:growth / inline-size}
.growth-dashboard :deep(.growth-row){display:flex;align-items:center;justify-content:space-between;flex-wrap:wrap;gap:8px 14px}
.growth-dashboard :deep(.panel){min-width:0;margin-bottom:16px}
.growth-dashboard :deep(h2){font-size:19px}
.growth-dashboard :deep(small){color:var(--muted);font-size:12px;line-height:1.6}
.growth-dashboard :deep(.quiet),.growth-dashboard :deep(.primary){border-radius:12px;min-height:38px;max-width:100%;white-space:normal}
.growth-dashboard :deep(.text-action){min-width:0;text-align:left;max-width:100%}
.growth-dashboard :deep(svg:not(.radar)){flex-shrink:0}
.growth-dashboard header{margin-bottom:18px}
.growth-dashboard h1{font-size:clamp(27px,3.1vw,39px);letter-spacing:-.045em}
.scope-note{display:flex;align-items:flex-start;gap:8px;font-size:13px;line-height:1.55;color:var(--muted);margin:-4px 0 16px}
.scope-note svg{color:var(--accent);margin-top:2px}
.experiences{scroll-margin:14px}
.first-job,.pages{margin-top:12px}
.first-job p{margin:0}
@container growth (max-width:490px){
  .pages{gap:5px}
  .pages button{font-size:12px;padding-inline:7px}
}
</style>
