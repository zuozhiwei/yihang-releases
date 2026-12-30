<script setup lang="ts">
import {ref} from 'vue'
import {external,message} from './api'
import {jobTime,yuan,type JobMember,type JobMilestone} from './teamJobs'
import Icon from './Icon.vue'
defineProps<{members:JobMember[];milestones:JobMilestone[];budgetFen:number;leaderId?:string;myId:string}>()
const error=ref('')
async function open(url:string){
  error.value=''
  try{await external(url)}catch(e){error.value=message(e)}
}
</script>
<template>
  <div class="job-members">
    <article v-for="m in members" :key="m.userId">
      <header class="job-row">
        <strong>{{m.username}}{{myId===m.userId?'（我）':''}} <span v-if="m.userId===leaderId" class="tag">组长</span></strong>
        <span class="member-state" :class="{confirmed:m.confirmedAt}">{{m.contribution?'已交贡献':m.confirmedAt?'已确认':'待确认'}}</span>
      </header>
      <p class="job-block">{{m.duty}}</p>
      <div class="assignments">
        <span v-for="n in m.milestones" :key="n">{{n+1}} · {{milestones[n]?.title}}</span>
        <strong v-if="budgetFen">分配 {{yuan(m.shareFen)}}</strong>
      </div>
      <section v-if="m.contribution">
        <small>贡献 · {{jobTime(m.contribution.createdAt)}}</small>
        <p class="job-block">{{m.contribution.summary}}</p>
        <button class="evidence" type="button" @click="open(m.contribution.url)"><Icon name="code" :size="16"/><span>{{m.contribution.url}}</span></button>
      </section>
    </article>
    <p class="job-error" v-if="error" role="alert">{{error}}</p>
  </div>
</template>
<style scoped>
.job-members{display:grid;gap:9px;margin:12px 0;grid-template-columns:minmax(0,1fr)}
article{padding:13px 14px;background:#fcfbff;border:1px solid var(--line);border-radius:14px;font-size:14px}
article p.job-block{color:#39344a;margin:7px 0}
.member-state{color:#835011;font-size:12px;font-weight:690}
.confirmed{color:#106649}
.assignments{display:flex;align-items:center;gap:6px;flex-wrap:wrap;font-size:12px;color:#5f5084}
.assignments span{background:#f0e9fc;padding:4px 7px;border-radius:7px}
.assignments strong{margin-left:auto;color:#805715}
section{margin-top:10px;border-top:1px dashed #ddd7ed;padding-top:8px}
.evidence{display:flex;align-items:center;gap:6px;text-align:left;max-width:100%;padding:0;color:var(--accent);font-size:13px;overflow-wrap:anywhere}
.evidence:hover{text-decoration:underline}
.evidence svg{flex:none}
</style>
