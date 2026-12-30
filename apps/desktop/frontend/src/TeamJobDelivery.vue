<script setup lang="ts">
import {computed,ref} from 'vue'
import {external,message} from './api'
import {jobTime,jobStatusLabels,type Job,type JobDelivery,type JobRequest} from './teamJobs'
import TeamJobMembers from './TeamJobMembers.vue'
import Icon from './Icon.vue'
const props=defineProps<{job:Job;delivery:JobDelivery;myId:string;act:JobRequest;busy:boolean}>()
const review=computed(()=>props.delivery.review)
const pending=computed(()=>!review.value&&props.job.actions.includes('review')&&props.delivery.version===props.job.deliveries.at(-1)?.version)
const error=ref(''),verified=ref(false),feedback=ref('')
const checks=ref(props.job.milestones.map(()=>({decision:'',feedback:''})))
const passed=computed(()=>checks.value.filter(c=>c.decision==='passed').length)
const ready=computed(()=>verified.value&&!!feedback.value.trim()&&checks.value.every(c=>c.decision&&c.feedback.trim()))
async function openVersion(){
  error.value=''
  try{await external(props.delivery.commitUrl)}catch(e){error.value=message(e)}
}
function send(){
  if(!ready.value)return
  void props.act('review',{version:props.delivery.version,verified:verified.value,feedback:feedback.value.trim(),
    checks:checks.value.map(c=>({passed:c.decision==='passed',feedback:c.feedback.trim()}))})
}
</script>
<template>
  <article class="job-delivery">
    <div class="job-row">
      <h2>第 {{delivery.version}} 版交付</h2>
      <span class="state-pill" :data-state="review?.decision??'submitted'">{{jobStatusLabels[review?.decision??'submitted']}}</span>
    </div>
    <p>{{delivery.leaderName}} · {{jobTime(delivery.createdAt)}}</p>
    <button type="button" class="commit" title="打开 GitHub 固定提交" @click="openVersion">
      <Icon name="code" :size="17"/><span>{{delivery.commitUrl}}</span><Icon name="arrow" :size="17"/>
    </button>
    <p v-if="error" class="job-error" role="alert">{{error}}</p>
    <h3>交付说明</h3><p class="job-block">{{delivery.summary}}</p>
    <h3>复跑步骤</h3><p class="job-block">{{delivery.testNotes}}</p>
    <details>
      <summary>本版分工与贡献 · {{delivery.members.length}} 人</summary>
      <TeamJobMembers :members="delivery.members" :milestones="job.milestones" :budget-fen="job.budgetFen" :leader-id="delivery.leaderId" :my-id="myId"/>
    </details>
    <section v-if="review" class="conclusion">
      <h3>验收意见</h3>
      <p><small>{{review.reviewerName}} · {{jobTime(review.createdAt)}} · 已核对固定版本</small></p>
      <div v-for="(item,i) in review.checks" :key="i" class="finding" :class="{failed:!item.passed}">
        <strong>{{item.passed?'通过':'需修改'}} · {{job.milestones[i].title}}</strong>
        <p class="job-block">{{item.feedback}}</p>
      </div>
      <h3>总评</h3><p class="job-block">{{review.feedback}}</p>
    </section>
    <form v-else-if="pending" @submit.prevent="send">
      <fieldset class="submission-inputs" :disabled="busy">
        <div class="job-row"><h2>逐项验收</h2><span class="tag">通过 {{passed}} / {{checks.length}}</span></div>
        <p>平台仅核验公开仓库和提交是否存在。请打开上方固定版本，逐项复跑并核对每位成员的贡献证据。</p>
        <div v-for="(item,i) in checks" :key="i" class="review-item">
          <h3>{{i+1}} · {{job.milestones[i].title}}</h3>
          <p class="job-block">{{job.milestones[i].criteria}}</p>
          <label>验收结论
            <select v-model="item.decision" :aria-label="'验收结论 '+(i+1)" required>
              <option disabled value="">请选择</option>
              <option value="passed">通过</option>
              <option value="failed">退回修改</option>
            </select>
          </label>
          <label>验收反馈<textarea v-model="item.feedback" :aria-label="'验收反馈 '+(i+1)" placeholder="记录复跑结果，未通过时写明要改的地方" maxlength="1000" required/></label>
        </div>
        <label>验收总评<textarea v-model="feedback" maxlength="2000" placeholder="说明本次验收结果及下一步" required/></label>
        <label class="checkbox"><input type="checkbox" v-model="verified" required>已核对固定版本</label>
        <p v-if="checks.some(c=>c.decision==='failed')" role="status" class="job-error">提交后将退回本版，小组需要修改并交付新版本。</p>
        <p v-else-if="passed===checks.length" role="status">全部通过。提交后本任务验收完成，不能再次修改。</p>
        <button type="submit" class="primary" :disabled="!ready">提交验收</button>
      </fieldset>
    </form>
  </article>
</template>
<style scoped>
.job-delivery h3:not(:first-child){margin-top:15px}
.commit{display:flex;align-items:center;gap:8px;max-width:100%;border:1px solid #e0d4f9;border-radius:12px;background:#f8f4ff;padding:10px;color:var(--accent);text-align:left;font:13px/1.5 ui-monospace,monospace}
.commit:hover{background:#f0e9ff}
.commit svg{flex:none}
.conclusion,form{border-top:1px solid var(--line);padding-top:17px;margin-top:15px}
.finding,.review-item{padding:14px;border-radius:12px;background:#edf9f4;margin-bottom:10px;font-size:14px}
.finding strong{color:#106049}
.finding p,.review-item label:last-child{margin-bottom:0}
.failed{background:#fff3e7}
.failed strong{color:#883c1a}
.review-item{background:#f8f5ff}
.checkbox{line-height:1.55}
</style>
