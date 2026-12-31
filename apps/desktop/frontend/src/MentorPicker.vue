<script setup lang="ts">
import {computed,nextTick,ref,watch} from 'vue'
import {cloud,message} from './api'
import PeerAvatar from './PeerAvatar.vue'
import Icon from './Icon.vue'
import type {Me} from './model'

type Candidate={id:string;username:string;xp:number}
type Results={items:Candidate[];myXP:number;hasMore:boolean}
const props=defineProps<{me:Me;saving:boolean}>()
const student=defineModel<boolean>('student',{required:true})
const emit=defineEmits<{sync:[];send:[id:string,name:string,student:boolean]}>()
const query=ref(''),offset=ref(0),limit=4
const input=ref<HTMLInputElement>()
const items=ref<Candidate[]>([]),selected=ref<Candidate>()
const xp=ref(props.me.xp),hasMore=ref(false),loading=ref(false),error=ref(''),retry=ref(0)
const target=computed(()=>student.value?'徒弟':'师父')
const action=computed(()=>student.value?'收徒邀请':'拜师申请')

function switchMode(invite:boolean,name=''){
  student.value=invite
  query.value=name
  offset.value=0
  selected.value=undefined
}
function prefill(name:string,invite=false){
  switchMode(invite,name)
  retry.value++
  void nextTick(()=>{
    input.value?.focus({preventScroll:true})
    input.value?.scrollIntoView({block:'center'})
  })
}
defineExpose({prefill})

watch([query,student,offset,retry,()=>props.me.id],([q,invite,start],_,onCleanup)=>{
  selected.value=undefined
  items.value=[]
  hasMore.value=false
  loading.value=true
  error.value=''
  const params=new URLSearchParams({q:q.trim(),student:String(invite),limit:String(limit),offset:String(start)})
  const controller=new AbortController()
  const {signal}=controller
  const timer=setTimeout(async()=>{
    try{
      const result=await cloud<Results>('/mentors/candidates?'+params,'GET',undefined,signal)
      if(signal.aborted)return
      items.value=result.items
      xp.value=result.myXP
      if(result.myXP!==props.me.xp)emit('sync')
      hasMore.value=result.hasMore
    }catch(e){
      if(!signal.aborted)error.value=message(e)
    }finally{
      if(!signal.aborted)loading.value=false
    }
  },q&&!start?230:0)
  onCleanup(()=>{clearTimeout(timer);controller.abort()})
},{immediate:true})
</script>

<template>
  <section class="panel picker" aria-label="寻找师父或徒弟">
    <div class="picker-head">
      <div class="modes" role="group" aria-label="申请方向">
        <button :aria-pressed="!student" :disabled="saving" @click="switchMode(false)">找师父</button>
        <button :aria-pressed="student" :disabled="saving" @click="switchMode(true)">收徒弟</button>
      </div>
      <span class="balance"><Icon name="bolt" :size="15"/>{{xp}} XP</span>
    </div>
    <p>{{student?'邀请 XP 比你低的同学，一起过关。':'向 XP 比你高的同学学习，对方确认后结为师徒。'}}</p>
    <div class="search">
      <svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><circle cx="10" cy="10" r="7"/><path d="m15 15 6 6"/></svg>
      <input ref="input" v-model="query" type="search" :aria-label="'搜索'+target" placeholder="输入完整或部分用户名" maxlength="80" autocomplete="off" :disabled="saving" @input="offset=0">
    </div>
    <div class="results" :aria-busy="loading">
      <p v-if="loading" role="status">正在查找…</p>
      <p v-else-if="error" role="alert">{{error}} <button class="text-action" @click="retry++">重试</button></p>
      <p v-else-if="!items.length&&student&&xp===0" role="status">你目前有 0 XP。先完成练习，获得 XP 后就可以邀请经验比你少的同学。</p>
      <p v-else-if="!items.length" role="status">{{query.trim()?'没有匹配的'+target+'，试试其他用户名。':'暂时没有符合条件的'+target+'。'}}已有关系或申请中的同学不会重复列出。</p>
      <ul v-else :aria-label="'候选'+target">
        <li v-for="person in items" :key="person.id">
          <button class="mentor-option" :aria-expanded="person.id===selected?.id" :disabled="saving" @click="selected=selected?.id===person.id?undefined:person">
            <PeerAvatar :name="person.username"/>
            <span class="name">{{person.username}}<small>{{person.xp}} XP</small></span>
            <span class="send">{{person.id===selected?.id?'取消':student?'邀请':'拜师'}}</span>
          </button>
          <div v-if="selected?.id===person.id" class="confirm">
            <span>{{student?'邀请':'向'}} <strong>{{person.username}}</strong> {{student?'成为你的徒弟？':'拜师？'}}</span>
            <button class="primary" :disabled="saving" @click="emit('send',person.id,person.username,student)">发送{{action}}</button>
          </div>
        </li>
      </ul>
      <div v-if="!loading&&(offset||hasMore)" class="pages">
        <button class="text-action" :disabled="!offset||saving" @click="offset-=limit">上一页</button>
        <span>第 {{offset/limit+1}} 页</span>
        <button class="text-action" :disabled="!hasMore||saving" @click="offset+=limit">下一页</button>
      </div>
    </div>
  </section>
</template>

<style scoped>
.picker{min-width:0;background:linear-gradient(#f5f0ff,#fff 145px);border-color:#e2d9f5}
.picker-head,.modes,.pages,.mentor-option,.search,.balance,.confirm{display:flex;align-items:center}
.picker-head,.pages,.confirm{justify-content:space-between;gap:10px;flex-wrap:wrap}
.modes{background:#eae4f7;border-radius:13px;padding:4px}
.modes button{border-radius:10px;padding:8px 15px;color:var(--muted);font-size:14px;font-weight:700}
.modes [aria-pressed=true]{color:var(--accent);background:white;box-shadow:0 1px 4px #38276721}
.balance{color:var(--dark);font-size:13px;font-weight:700;gap:4px}
.balance svg{color:#ab6800}
.picker p{font-size:13px;margin:13px 0}
.search{position:relative}
.search svg{position:absolute;left:12px;color:var(--muted);pointer-events:none}
.search input[type=search]{padding:11px 10px 11px 37px;border:1px solid var(--line);border-radius:12px;font-size:14px;color:inherit}
.results{margin-top:9px}
ul{list-style:none;margin:0;padding:0}
li+li{border-top:1px solid #eeeaf4}
.mentor-option{gap:12px;width:100%;padding:12px 3px;text-align:left;font-size:14px;line-height:1.35}
.name{flex:1;min-width:0;overflow-wrap:anywhere;font-weight:700}
.name small{display:block;margin-top:4px;color:var(--muted);font-size:12px;font-weight:500}
.send{color:var(--accent);font-weight:650;font-size:13px;background:#f2edff;border-radius:10px;padding:7px 13px;white-space:nowrap}
.mentor-option:hover .send{background:#e7dcff}
.confirm{padding:12px;margin-bottom:12px;background:#f7f5fd;border-radius:13px;font-size:13px;overflow-wrap:anywhere}
.pages{font-size:12px;margin-top:6px;color:var(--muted)}
</style>
