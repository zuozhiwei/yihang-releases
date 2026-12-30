<script setup lang="ts">
import {computed,ref} from 'vue'
import type {Batch} from './model'
import {jobExample} from '../../../../packages/contracts/jobs'
import {jobSkillLabels} from '../../../../packages/contracts/jobMatch'
import {parseFen,maxBudget,type JobMilestone,type JobPublish} from './teamJobs'
import Icon from './Icon.vue'
import TeamJobMatch from './TeamJobMatch.vue'
const props=defineProps<{catalog?:Batch;busy:boolean;admin:boolean}>()
const emit=defineEmits<{publish:[value:JobPublish]}>()
const title=ref(''),description=ref(''),project=ref(''),budget=ref('0'),due=ref(''),error=ref('')
const milestones=ref<JobMilestone[]>([{title:'',criteria:''}])
const projects=computed(()=>props.catalog?.upserts.projects??[])
const canExample=computed(()=>!title.value&&!description.value&&!project.value&&!due.value&&budget.value==='0'&&milestones.value.length===1&&!milestones.value[0].title&&!milestones.value[0].criteria&&!milestones.value[0].skills?.length)
const draft=computed(()=>({
  title:title.value,description:description.value,projectId:project.value||undefined,
  due:due.value,budget:budget.value,milestones:milestones.value,
}))
function toggleSkill(m:JobMilestone,id:string){
  const selected=m.skills??[]
  m.skills=selected.includes(id)?selected.filter(skill=>skill!==id):[...selected,id]
  if(!m.skills.length)delete m.skills
}
function example(){
  const sample=jobExample()
  title.value=sample.title
  project.value=projects.value.find(p=>p.id==='library-practice')?.id??''
  description.value=sample.description
  milestones.value=sample.milestones
  const day=new Date()
  day.setDate(day.getDate()+7)
  day.setHours(18,0,0,0)
  due.value=new Date(day.getTime()-day.getTimezoneOffset()*60000).toISOString().slice(0,16)
}
function publish(){
  error.value=''
  const budgetFen=parseFen(budget.value)
  if(!Number.isFinite(budgetFen)||budgetFen>maxBudget){error.value='预算请输入 0 到 100 万元，最多保留两位小数。';return}
  const date=new Date(due.value)
  if(!(date.getTime()>Date.now())){error.value='请选择未来的截止时间。';return}
  if(!title.value.trim()||!description.value.trim()||milestones.value.some(m=>!m.title.trim()||!m.criteria.trim())){
    error.value='请写清任务名称、范围和每项里程碑的验收条件。';return
  }
  emit('publish',{title:title.value.trim(),description:description.value.trim(),budgetFen,projectId:project.value||undefined,
    dueAt:date.toISOString(),milestones:milestones.value.map(m=>({title:m.title.trim(),criteria:m.criteria.trim(),skills:m.skills}))})
}
</script>
<template>
  <form class="panel publish-job" @submit.prevent="publish">
    <fieldset class="submission-inputs" :disabled="busy">
      <div class="job-row">
        <h2>任务说明</h2>
        <button type="button" class="quiet" :disabled="!canExample" @click="example"><Icon name="layers" :size="16"/>使用图书查询示例</button>
      </div>
      <p>发布后登录用户可以查看任务，组长代表小组认领。请勿填写敏感信息，只使用可公开的代码和数据。</p>
      <label>任务名称<input v-model.trim="title" placeholder="例如，图书查询增加库存筛选" maxlength="80" required></label>
      <label>任务范围与交付要求<textarea v-model="description" rows="4" placeholder="谁会使用、要完成哪些功能、交付哪些材料？" maxlength="3000" required/></label>
      <div class="job-fields">
        <label>截止时间（本地时间）<input v-model="due" type="datetime-local" required></label>
        <label>预算（元）<input v-model.trim="budget" inputmode="decimal" maxlength="10" required></label>
        <label>关联项目（可选）<select v-model="project"><option value="">不关联项目</option><option v-for="p in projects" :key="p.id" :value="p.id">{{p.title}}</option></select></label>
      </div>
      <small>预算填 0 表示练习。有预算的任务验收后，按最终分工登记线下付款，由成员确认收款。平台不会转账。</small>
      <div class="job-row milestone-heading"><h2>里程碑与验收</h2><small>{{milestones.length}} / 8</small></div>
      <p>每个里程碑可选多项能力。留空时，推荐组队会从里程碑和任务内容中自动识别。能力选择不影响验收规则。</p>
      <div v-for="(m,i) in milestones" :key="i" class="milestone-edit">
        <div class="job-row">
          <strong>里程碑 {{i+1}}</strong>
          <button v-if="milestones.length>1" type="button" class="text-action" :aria-label="'移除里程碑 '+(i+1)" @click="milestones.splice(i,1)">移除</button>
        </div>
        <label>里程碑名称<input v-model="m.title" maxlength="80" required></label>
        <label>验收条件<textarea v-model="m.criteria" placeholder="写明操作步骤和可检查的结果" maxlength="1000" required/></label>
        <div class="job-row skill-title">
          <span>所需能力（可选）</span>
          <button v-if="m.skills?.length" type="button" class="text-action" :aria-label="'里程碑 '+(i+1)+' 恢复自动识别'" @click="delete m.skills">恢复自动识别</button>
          <small v-else>自动识别</small>
        </div>
        <div class="skill-options" role="group" :aria-label="'里程碑 '+(i+1)+' 所需能力'">
          <label v-for="(name,id) in jobSkillLabels" :key="id" :class="{chosen:m.skills?.includes(id)}">
            <input type="checkbox" :aria-label="'里程碑 '+(i+1)+' '+name" :checked="m.skills?.includes(id)" @change="toggleSkill(m,id)">{{name}}
          </label>
        </div>
      </div>
      <button type="button" class="quiet" :disabled="milestones.length>=8" @click="milestones.push({title:'',criteria:''})">＋ 添加里程碑</button>
      <TeamJobMatch :draft="draft" :admin="admin" :busy="busy"/>
      <p v-if="error" role="alert" class="job-error">{{error}}</p>
      <footer class="job-row">
        <span>你负责按以上条件验收每次交付。</span>
        <button type="submit" class="primary">{{busy?'正在发布…':'确认发布'}}</button>
      </footer>
    </fieldset>
  </form>
</template>
<style scoped>
.publish-job{max-width:870px;margin:auto}
.job-fields{display:grid;grid-template-columns:repeat(auto-fit,minmax(min(210px,100%),1fr));gap:0 14px}
.job-fields label,.job-fields input,.job-fields select{min-width:0;max-width:100%}
small,footer{color:var(--muted);font-size:13px}
.milestone-heading{margin:24px 0 12px}
.milestone-edit{padding:14px 16px;margin-bottom:12px;background:#faf8ff;border:1px solid #e6e0f5;border-radius:15px}
.milestone-edit strong{color:var(--accent);font-size:14px}
.skill-title{font-size:13px;font-weight:690;min-height:27px}
.skill-title button{min-height:27px;padding:2px 0}
.skill-options{display:flex;flex-wrap:wrap;gap:6px;margin-top:4px}
.skill-options label{display:inline-flex;align-items:center;gap:5px;cursor:pointer;font-size:12px;font-weight:570;margin:0;padding:7px;background:white;border:1px solid #e5deef;border-radius:10px;color:#555168}
.skill-options label:hover,.skill-options .chosen{border-color:#bba8ef;color:#48229e;background:#f1ebff}
.skill-options input{margin:0;width:14px;height:14px;accent-color:var(--accent)}
footer{margin:24px 0 4px;padding-top:16px;border-top:1px solid var(--line)}
</style>
