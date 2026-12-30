<script setup lang="ts">
import {computed,ref} from 'vue'
import type {GrowthProfile} from '../../../../packages/contracts/growth'
import {jobTime,yuan} from './teamJobs'
import Icon from './Icon.vue'
import robot from './assets/brand.svg'

const props=defineProps<{profile:GrowthProfile}>()
const trend=ref<'acceptedCount'|'receivedFen'>('acceptedCount')
const peak=computed(()=>Math.max(1,...props.profile.months.map(row=>row[trend.value])))
const share=(count:number)=>100*count/Math.max(1,props.profile.projectCount)+'%'
</script>
<template>
  <section class="panel overview" aria-labelledby="growth-summary">
    <header class="growth-row">
      <div class="caption">
        <img :src="robot" alt="">
        <div><h2 id="growth-summary">实战记录</h2><small>按已确认分工的小组任务统计，独立于正式评级</small></div>
      </div>
      <small v-if="profile.lastActivityAt">最近活动 · {{jobTime(profile.lastActivityAt)}}</small>
    </header>
    <dl class="metrics">
      <div class="projects">
        <dt><Icon name="jobs" :size="17"/>参与项目</dt>
        <dd>{{profile.projectCount}}<span>项</span></dd>
        <small>担任组长 {{profile.leaderCount}} 项</small>
      </div>
      <div class="collaboration">
        <dt><Icon name="people" :size="17"/>提交贡献</dt>
        <dd>{{profile.contributionCount}}<span>项</span></dd>
        <small>通过 {{profile.milestoneCount}} 个里程碑</small>
      </div>
      <div class="accepted">
        <dt><Icon name="trophy" :size="17"/>验收通过</dt>
        <dd>{{profile.acceptedCount}}<span>项</span></dd>
        <small>按期提交 {{profile.onTimeCount}} 项</small>
      </div>
      <div class="income">
        <dt><Icon name="check" :size="17"/>已确认收入</dt>
        <dd>{{yuan(profile.receivedFen)}}</dd>
        <small>待收 {{yuan(profile.pendingFen)}}</small>
      </div>
    </dl>
    <div class="highlights">
      <div class="breakdown">
        <div class="growth-row">
          <h3>协作与验收</h3>
          <small>合作搭档 {{profile.collaboratorCount}} 人 · 退回后更新贡献 {{profile.followupCount}} 项</small>
        </div>
        <div class="segments" aria-hidden="true">
          <span :style="{width:share(profile.firstPassCount)}"></span>
          <span :style="{width:share(profile.revisedCount)}"></span>
        </div>
        <div class="legend">
          <span>首版通过 {{profile.firstPassCount}}</span>
          <span>修改后通过 {{profile.revisedCount}}</span>
          <span>尚未通过 {{profile.projectCount-profile.acceptedCount}}</span>
        </div>
        <p>已验收份额 <strong>{{yuan(profile.earnedFen)}}</strong>，仅本人确认到账的款项计入收入。<strong class="dispute" v-if="profile.disputedFen">待收中有 {{yuan(profile.disputedFen)}} 存在异议。</strong></p>
      </div>
      <div class="recent">
        <div class="growth-row">
          <h3>近 6 个月 <small>上海时间</small></h3>
          <div class="switcher" role="group" aria-label="近况指标">
            <button :aria-pressed="trend==='acceptedCount'" @click="trend='acceptedCount'">验收通过</button>
            <button :aria-pressed="trend==='receivedFen'" @click="trend='receivedFen'">确认到账</button>
          </div>
        </div>
        <div class="chart" :class="{money:trend==='receivedFen'}" aria-live="polite">
          <div v-for="row in profile.months" :key="row.month" :title="row.month" class="month">
            <strong>{{trend==='receivedFen'?yuan(row.receivedFen):row.acceptedCount}}</strong>
            <span class="bar" :style="{'--portion':100*row[trend]/peak+'%'}"></span>
            <span>{{Number(row.month.slice(-2))}} 月</span>
          </div>
        </div>
      </div>
    </div>
  </section>
</template>
<style scoped>
.overview{background:radial-gradient(ellipse at top left,#f0eaff,transparent 42%),white;padding-top:16px;font-variant-numeric:tabular-nums}
.caption{display:flex;gap:12px;align-items:center}
.caption img{width:49px;transform:rotate(-8deg);filter:drop-shadow(0 3px 0 #4434671d)}
.metrics{display:grid;grid-template-columns:repeat(3,minmax(0,1fr)) minmax(0,1.16fr);gap:11px;margin:15px 0 20px}
.metrics>div{min-width:0;border-radius:16px;padding:14px 16px;background:var(--tint);box-shadow:inset 0 -3px 0 var(--shade);color:var(--ink)}
.projects{--ink:#4c3597;--shade:#ded2fc;--tint:#eee8ff}
.collaboration{--ink:#2d568c;--shade:#c7dffb;--tint:#e6f3ff}
.accepted{--ink:#125f4e;--shade:#b6e9d3;--tint:#ddf8ed}
.income{--ink:#7b4912;--shade:#f5d69d;--tint:#fff2d5}
.metrics dt{font-size:14px;font-weight:700;display:flex;gap:7px;align-items:center}
.metrics dd{font-size:clamp(24px,3.3cqi,33px);margin:5px 0 2px;line-height:1.25;font-weight:780;letter-spacing:-.035em}
.metrics dd span{font-size:13px;margin-left:6px}
.metrics .income dd{font-size:clamp(19px,2.8cqi,28px);line-height:1.5}
.overview .metrics small{color:inherit}
.highlights{display:grid;grid-template-columns:minmax(0,1fr) minmax(0,1fr);gap:26px}
.overview h3{font-size:15px;margin:0}
.overview h3 small{font-weight:500;margin-left:4px}
.breakdown{padding-top:6px}
.segments{display:flex;overflow:hidden;border-radius:9px;height:10px;margin:14px 0 11px;background:#e6e2ee}
.segments span:first-child,.legend span:first-child::before{background:#2ba87a}
.segments span:last-child,.legend span:nth-child(2)::before{background:#8e6fe0}
.legend{display:flex;flex-wrap:wrap;gap:6px 15px;font-size:12px;font-weight:650}
.legend span::before{content:'';display:inline-block;width:8px;height:8px;background:#e6e2ee;border-radius:50%;margin-right:5px}
.breakdown p{font-size:13px;margin:13px 0 0}
.dispute{color:#9e4913;display:block}
.recent{min-width:0;container:history / inline-size}
.switcher{display:flex;gap:3px;background:#f3eff8;border-radius:11px;padding:3px}
.switcher button{padding:5px 8px;border-radius:8px;font-size:12px;color:var(--muted);font-weight:660}
.switcher button[aria-pressed=true]{background:#fff;box-shadow:0 1px 4px #40266321;color:var(--accent)}
.chart{display:grid;grid-template-columns:repeat(6,minmax(0,1fr));gap:5px;margin-top:6px;font-size:12px;color:var(--muted);--bar:#3bae84;--edge:#1d8d68}
.chart.money{--bar:#f2b93d;--edge:#d69226}
.month{display:grid;justify-items:center;align-items:end;grid-template-rows:1fr 45px auto;gap:4px}
.month strong{color:var(--dark);font-weight:670;letter-spacing:-.02em}
.bar{display:flex;align-items:flex-end;height:100%;width:100%;border-bottom:1px solid var(--line);justify-content:center}
.bar::after{content:'';display:block;height:var(--portion);width:min(26px,85%);border-radius:7px 7px 0 0;background:var(--bar);box-shadow:inset 0 -2px 0 var(--edge)}
@container growth (max-width:770px){
  .metrics{grid-template-columns:repeat(2,minmax(0,1fr));gap:9px}
  .metrics>div{padding:12px}
  .highlights{grid-template-columns:minmax(0,1fr);gap:15px}
  .breakdown{padding-top:0}
}
@container growth (max-width:395px){
  .metrics{gap:7px}
  .metrics>div{padding:10px}
  .metrics dt{font-size:13px;gap:4px}
  .caption img{width:39px}
}
@container history (max-width:510px){
  .money{grid-template-columns:minmax(0,1fr)}
  .money .month{display:flex;gap:10px;align-items:center;flex-direction:row-reverse}
  .money .month span:last-child{width:31px;flex-shrink:0}
  .money .month strong{flex-shrink:0;max-width:52%}
  .money .bar{display:block;height:8px;border:0;background:#fff8e6;border-radius:6px}
  .money .bar::after{height:8px;width:var(--portion);border-radius:6px}
}
</style>
