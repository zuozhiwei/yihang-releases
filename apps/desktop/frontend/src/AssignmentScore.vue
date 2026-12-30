<script setup lang="ts">
import {computed} from 'vue'
import type {Submission} from './model'
import Icon from './Icon.vue'
import {studentMySQL,workLabel,reviewSources} from './model'
import {replayInProgress} from './replay'
import ReplayReport from './ReplayReport.vue'
const props=defineProps<{work:Submission}>()
const grade=computed(()=>props.work.grade)
const parts=computed(()=>[
  {name:grade.value?.automatic===60?'功能 · 自动':'功能正确性',score:grade.value?.automatic===60?60:grade.value?.functionality,max:60},
  {name:'代码质量',score:grade.value?.quality,max:20},
  {name:'规范与维护',score:grade.value?.standards,max:10},
  {name:'独立与理解',score:grade.value?.understanding,max:10},
])
</script>
<template>
  <section class="score-sheet" :class="{revise:work.status==='changes_requested'||work.replay?.state==='unavailable',pending:replayInProgress(work)}" aria-label="本次作品评分">
    <div class="score-title">
      <Icon :name="work.status==='passed'?'medal':'file'" :size="24"/>
      <strong>{{workLabel(work)}}</strong>
      <code>{{work.commitSha?.slice(0,8)}}</code>
      <b v-if="grade?.total!=null">{{grade.total}} / 100 分</b>
      <b v-else-if="grade?.automatic===60">已获自动分 60 / 60</b>
    </div>
    <ReplayReport v-if="work.replay" :report="work.replay" :sql="studentMySQL(work)"/>
    <p v-if="!work.replay&&work.status==='verification_pending'">暂时无法核验 GitHub 版本。核验成功前不计分，也不会发放通关奖励。</p>
    <p v-else-if="!work.replay&&grade?.automatic===100">已核对本地验收与 GitHub 作品，自动验收通过。</p>
    <p v-else-if="work.status==='pending_review'">{{work.reviewSource?'评审方式 · '+reviewSources[work.reviewSource]:'作品已交，等待分配评审人'}}。评审通过后通关。</p>
    <p v-else-if="work.status==='changes_requested'">请修改作品、重新验收，再推送并提交新版本。</p>
    <div v-if="grade&&grade.automatic!==100" class="scores">
      <div v-for="part in parts" :key="part.name"><span>{{part.name}}</span><strong>{{part.score==null?'待评':part.score}} / {{part.max}}</strong></div>
    </div>
    <p v-if="work.review?.feedback" class="opinion">评审意见：{{work.review.feedback}}</p>
  </section>
</template>
<style scoped>
.score-sheet{background:#eef8f3;border:1px solid #d0e9dd;color:#165a47;border-radius:15px;padding:17px;margin:12px 0}
.pending{background:#f4f1ff;border-color:#dad2fb;color:#533b9a}
.revise{background:#fff6e9;border-color:#f2ddbc;color:#774012}
.score-title{display:flex;align-items:center;gap:9px;flex-wrap:wrap}
.score-title code{font-size:13px}
.score-title b{font-size:19px;margin-left:auto}
.score-sheet p{margin:7px 0 0;color:inherit}
.scores{display:grid;grid-template-columns:repeat(auto-fit,minmax(108px,1fr));gap:8px;margin-top:14px}
.scores div{display:grid;padding:10px;background:#fff;border-radius:10px;gap:3px}
.scores span{font-size:12px;color:var(--muted)}
.opinion{padding-top:10px;border-top:1px solid #0001;white-space:pre-wrap}
</style>
