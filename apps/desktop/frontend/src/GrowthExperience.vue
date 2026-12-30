<script setup lang="ts">
import {computed,ref} from 'vue'
import type {GrowthProject} from '../../../../packages/contracts/growth'
import {external,message} from './api'
import {jobStatusLabels,jobTime,payoutLabels,yuan} from './teamJobs'
import Icon from './Icon.vue'

const props=defineProps<{project:GrowthProject;managed:boolean}>()
defineEmits<{open:[]}>()
const expanded=ref(false),error=ref('')
const payment=computed(()=>props.managed?undefined:props.project.payoutStatus)
const receipt=computed(()=>{
  const p=props.project
  if(p.status!=='accepted')return p.shareFen?'约定份额 '+yuan(p.shareFen):'暂无收入'
  if(!p.shareFen)return '无需收款'
  return (payment.value?payoutLabels[payment.value]:'验收份额')+' '+yuan(p.shareFen)
})
async function visit(url:string){
  error.value=''
  if(!/^https:\/\//i.test(url)){error.value='证据链接不可用。';return}
  try{await external(url)}catch(e){error.value=message(e)}
}
</script>
<template>
  <article class="experience" :data-status="project.status">
    <button class="project-toggle" :aria-label="(expanded?'收起项目经历 ':'查看项目经历 ')+project.title" :aria-expanded="expanded" @click="expanded=!expanded">
      <span class="stamp"><Icon :name="project.status==='accepted'?'trophy':project.isLeader?'flag':'jobs'" :size="21"/></span>
      <span class="intro">
        <strong>{{project.title}}</strong>
        <small>{{project.groupName}} · {{project.isLeader?'组长':'组员'}} · {{project.version?'第 '+project.version+' 版':'未交付'}}</small>
      </span>
      <span class="result-info">
        <span class="state">{{jobStatusLabels[project.status]}}</span>
        <small :class="{dispute:payment==='disputed'}">{{receipt}}</small>
      </span>
      <Icon class="chevron" name="chevron" :size="17"/>
    </button>
    <div v-if="expanded" class="experience-body">
      <div class="subgrid">
        <section>
          <h3>个人职责</h3>
          <p>{{project.duty}}</p>
          <small>{{jobTime(project.confirmedAt)}} 确认分工</small>
          <h3>个人贡献</h3>
          <template v-if="project.contribution">
            <p>{{project.contribution.summary}}</p>
            <small>{{jobTime(project.contribution.createdAt)}} 提交贡献</small>
            <span class="outcome pass" v-if="project.followedUp">退回后已更新贡献</span>
            <button class="source" :title="project.contribution.url" @click="visit(project.contribution.url)">
              <Icon name="code" :size="17"/>查看贡献证据 <Icon name="arrow" :size="16"/>
            </button>
          </template>
          <p v-else>尚未提交个人贡献。</p>
        </section>
        <section>
          <h3>负责的里程碑</h3>
          <div v-for="(item,index) in project.milestones" :key="index" class="milestone">
            <div class="growth-row">
              <strong>{{item.title}}</strong>
              <span class="outcome" :class="{pass:item.passed===true,revise:item.passed===false}">{{item.passed===true?'通过':item.passed===false?'需修改':'待评估'}}</span>
            </div>
            <p v-if="item.previousIssue" class="previous">此前问题 · {{item.previousIssue}}</p>
            <p v-if="item.feedback">验收反馈 · {{item.feedback}}</p>
          </div>
          <p v-if="!project.milestones.length">暂无负责的里程碑。</p>
        </section>
      </div>
      <section class="delivery">
        <div class="growth-row">
          <h3>{{project.version?'第 '+project.version+' 版交付':'小组交付'}}</h3>
          <small v-if="project.projectTitle">关联项目 · {{project.projectTitle}}</small>
        </div>
        <div class="dates">
          <span>{{jobTime(project.dueAt)}} 截止</span>
          <span v-if="project.deliveredAt">{{jobTime(project.deliveredAt)}} 提交{{project.onTime===true?' · 按期':project.onTime===false?' · 逾期':''}}</span>
          <span v-if="project.acceptedAt">{{jobTime(project.acceptedAt)}} 验收通过</span>
        </div>
        <button v-if="project.commitUrl" class="source" :title="project.commitUrl" @click="visit(project.commitUrl)">
          <Icon name="code" :size="17"/>查看固定提交 · {{project.commitUrl.split('/').pop()?.slice(0,10)}} <Icon name="arrow" :size="16"/>
        </button>
        <p v-if="project.feedback">{{project.status==='submitted'?'上一版发布人总评':'发布人总评'}} · {{project.feedback}}</p>
      </section>
      <p v-if="error" role="alert" class="dispute">{{error}}</p>
      <footer class="growth-row">
        <div>
          <strong :class="{dispute:payment==='disputed'}">{{receipt}}</strong>
          <small v-if="payment==='confirmed'&&project.receivedAt">{{jobTime(project.receivedAt)}} 确认到账</small>
          <small v-else-if="project.status!=='accepted'">验收前的约定不计入收入</small>
          <small v-else-if="payment==='recorded'">等待收款人核对实际到账</small>
          <small v-else-if="payment==='disputed'">等待发布人核对并更正登记</small>
        </div>
        <button class="primary" :aria-label="'打开小组任务 '+project.title" @click="$emit('open')">打开小组任务 <Icon name="arrow" :size="15"/></button>
      </footer>
    </div>
  </article>
</template>
<style scoped>
.experience{--tone:#5333a6;--light:#efe9ff;border-top:1px solid var(--line)}
.experience:first-of-type{margin-top:12px}
.experience[data-status=accepted]{--tone:#106147;--light:#dff8ed}
.experience[data-status=changes_requested]{--tone:#974418;--light:#ffeadb}
.experience[data-status=submitted]{--tone:#7b5010;--light:#fff1cf}
.project-toggle{width:100%;display:grid;grid-template-columns:auto minmax(0,1fr) minmax(0,auto) auto;align-items:center;gap:12px;text-align:left;padding:14px 4px}
.project-toggle:hover .intro strong,.project-toggle[aria-expanded=true] .intro strong{color:var(--accent)}
.stamp{display:grid;place-items:center;width:41px;height:41px;border-radius:15px;background:var(--light);color:var(--tone)}
.intro strong{font-size:16px}
.experience small{display:block;margin-top:4px}
.result-info{text-align:right}
.state,.outcome{display:inline-block;font-size:12px;font-weight:710;padding:4px 9px;border-radius:99px;background:var(--light);color:var(--tone)}
.chevron{color:var(--muted)}
.project-toggle[aria-expanded=true] .chevron{transform:rotate(90deg)}
.experience-body{background:#f8f7fc;border:1px solid #ece7f2;border-radius:17px;padding:17px;margin-bottom:15px;font-size:14px}
.subgrid{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:20px}
.experience-body h3{font-size:15px;margin:0}
.experience-body h3:not(:first-child){margin-top:16px}
.experience-body p{white-space:pre-wrap;margin:6px 0;color:#464057}
.source{display:flex;align-items:center;gap:7px;font-size:13px;font-weight:690;max-width:100%;padding:9px 0;text-align:left;color:var(--accent)}
.source:hover{text-decoration:underline}
.milestone{padding:12px;margin-top:8px;background:white;border-radius:12px}
.milestone p{font-size:13px;margin:6px 0 0}
.outcome{background:#f3f0f7;color:var(--muted)}
.outcome.pass{color:#14644b;background:#dff8ed}
.outcome.revise{color:#974418;background:#ffeadb}
.milestone .previous,.experience .dispute{color:#943d16}
.delivery,.experience-body footer{border-top:1px solid var(--line);margin-top:15px;padding-top:14px}
.dates{display:flex;gap:5px 15px;flex-wrap:wrap;margin-top:6px;color:var(--muted);font-size:12px}
@container growth (max-width:645px){
  .subgrid{grid-template-columns:minmax(0,1fr);gap:14px}
}
@container growth (max-width:500px){
  .stamp{display:none}
  .project-toggle{grid-template-columns:minmax(0,1fr) auto;gap:7px;padding-inline:0}
  .chevron{grid-column:2;grid-row:1/3}
  .result-info{display:flex;flex-wrap:wrap;align-items:center;gap:4px 9px;text-align:left}
  .result-info small{margin:0}
  .experience-body{padding:12px}
}
</style>
