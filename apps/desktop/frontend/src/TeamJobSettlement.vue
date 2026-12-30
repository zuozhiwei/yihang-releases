<script setup lang="ts">
import {computed,ref} from 'vue'
import {settlementLabels,yuan,type Job,type JobRequest} from './teamJobs'
import TeamJobPayout from './TeamJobPayout.vue'
import Icon from './Icon.vue'

const props=defineProps<{job:Job;myId:string;busy:boolean;act:JobRequest}>()
const publisher=computed(()=>props.job.publisherId===props.myId)
const summary=computed(()=>props.job.settlement)
const payouts=computed(()=>(props.job.payouts??[]).filter(p=>publisher.value||p.userId===props.myId))
const myShare=computed(()=>props.job.deliveries.at(-1)?.members.find(m=>m.userId===props.myId)?.shareFen)
const editing=ref('')
</script>
<template>
  <section class="panel settlement">
    <div class="job-row">
      <h2>报酬结算</h2>
      <span v-if="summary" class="state-pill" :data-state="summary.status==='settled'?'accepted':summary.status==='disputed'?'changes_requested':'submitted'">
        <Icon v-if="summary.status==='settled'" name="check" :size="15"/>{{settlementLabels[summary.status]}}
      </span>
    </div>
    <p v-if="!job.budgetFen">这是 0 元练习任务，无需登记付款或确认收款。</p>
    <p v-else-if="!summary">暂时无法查看结算进度，请刷新任务后重试。</p>
    <template v-else>
      <p>份额已按第 {{job.deliveryCount}} 版分工锁定。平台仅记录线下付款和收款确认，<strong>不会转账</strong>。</p>
      <dl class="totals">
        <div><dt>收款确认进度</dt><dd>{{summary.confirmedCount}} / {{summary.totalCount}} 人</dd></div>
        <div><dt>已登记（含已确认）</dt><dd>{{yuan(summary.recordedFen)}}</dd></div>
        <div><dt>已确认收款</dt><dd>{{yuan(summary.confirmedFen)}}</dd></div>
      </dl>
      <small v-if="summary.status==='disputed'">有异议的金额暂不计入已登记金额。</small>
      <template v-if="payouts.length">
        <TeamJobPayout v-for="p in payouts" :key="p.userId" :payout="p" :publisher="publisher"
          :busy="busy" :act="act" :actions="job.actions" :editing="editing===p.userId"
          @open="editing=p.userId" @close="editing=''"/>
      </template>
      <p v-else-if="!publisher&&myShare===0">你在本版分工中的份额为 0 元，无需确认收款。</p>
      <p v-else-if="!publisher&&myShare===undefined">你在这项任务中没有分配份额，仅可查看小组结算进度。</p>
      <p v-else>暂时无法查看付款明细，请刷新任务后重试。</p>
    </template>
  </section>
</template>
<style scoped>
.settlement>p:last-child{margin-bottom:0}
.totals{display:flex;align-items:center;gap:12px 24px;flex-wrap:wrap;margin:0;background:#f6f3ff;padding:15px 17px;border-radius:15px}
.totals div{flex:1 1 150px}
.totals dt{font-size:12px;color:var(--muted)}
.totals dd{font-size:19px;font-weight:760;color:#513598;margin:3px 0 0;font-variant-numeric:tabular-nums}
.settlement>small{display:block;margin-top:8px}
@container jobs (max-width:610px){
  .totals{display:grid;gap:9px;padding:13px}
  .totals div{display:flex;gap:6px;align-items:center;justify-content:space-between;flex-wrap:wrap}
  .totals dd{font-size:16px;margin:0}
}
</style>
