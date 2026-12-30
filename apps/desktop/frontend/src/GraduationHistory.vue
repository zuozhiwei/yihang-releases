<script setup lang="ts">
import {onMounted,ref} from 'vue'
import {cloud,message} from './api'
defineProps<{userId:string}>()
type Graduation={id:number;studentId:string;mentorName:string;studentName:string;studentXP:number;mentorXP:number;graduatedAt:string}
const items=ref<Graduation[]>([]),more=ref(false),loading=ref(false),error=ref('')
async function load(){
  loading.value=true
  error.value=''
  try{
    const page=await cloud<{items:Graduation[];hasMore:boolean}>('/mentors/graduations?limit=10&offset='+items.value.length)
    items.value.push(...page.items)
    more.value=page.hasMore
  }catch(e){error.value=message(e)}finally{loading.value=false}
}
onMounted(load)
</script>

<template>
  <section v-if="items.length||error" class="panel history" aria-label="出师记录">
    <h2>出师记录</h2>
    <p>这段师徒关系已结束，学习记录和评审反馈会保留。下方 XP 按出师时记录。</p>
    <div v-for="item in items" :key="item.id" class="entry">
      <span class="tag">{{item.studentId===userId?'我已出师':'徒弟出师'}}</span>
      <strong>{{item.studentId===userId?'师父 '+item.mentorName:'徒弟 '+item.studentName}}</strong>
      <small>徒弟 {{item.studentXP}} XP · 师父 {{item.mentorXP}} XP</small>
      <time :datetime="item.graduatedAt">{{new Date(item.graduatedAt).toLocaleDateString('zh-CN')}}</time>
    </div>
    <p v-if="error" role="alert">{{error}}</p>
    <button v-if="more||error" class="text-action" :disabled="loading" @click="load">{{error?'重试':'查看更多记录'}}</button>
  </section>
</template>

<style scoped>
.history{margin-bottom:17px}
.entry{display:flex;align-items:center;flex-wrap:wrap;gap:6px 14px;padding:12px 0;border-top:1px solid var(--line);font-size:14px;overflow-wrap:anywhere}
.entry:last-child{padding-bottom:0}
.entry small,time{color:var(--muted);font-size:13px}
time{margin-left:auto}
</style>
