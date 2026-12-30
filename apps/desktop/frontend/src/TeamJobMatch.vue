<script setup lang="ts">
import {computed,onBeforeUnmount,ref,shallowRef,watch} from 'vue'
import {jobSkillLabels,type JobMatch,type JobMatchOrganization,type JobMatchRequest} from '../../../../packages/contracts/jobMatch'
import {cloud,message} from './api'
import Icon from './Icon.vue'
import TeamJobCandidate from './TeamJobCandidate.vue'
import mascot from './assets/brand.svg'

const props=defineProps<{draft:JobMatchRequest;admin:boolean;busy:boolean;published?:boolean}>()
const open=ref(false),loading=ref(false),matching=ref(false),changed=ref(false),showAlternatives=ref(false)
const organizations=shallowRef<JobMatchOrganization[]>()
const organizationId=ref(''),teamSize=ref(3),scopeError=ref(''),error=ref('')
const result=shallowRef<JobMatch>()
const sourceLabels={manual:'手动指定',milestone:'从里程碑识别',task:'从任务识别',unknown:'未识别'}
const selected=computed(()=>result.value?Number(!!result.value.leader)+result.value.members.length:0)
const gaps=computed(()=>result.value?.requirements.filter(m=>!m.skills.length||m.missingSkills.length).length??0)
let sequence=0
function invalidate(){
  sequence++
  if(result.value||matching.value)changed.value=true
  matching.value=false;result.value=undefined;showAlternatives.value=false;error.value=''
}
// An edit can arrive while the server is matching. Never show the previous response for a new draft.
watch([()=>props.draft,organizationId,teamSize],invalidate,{deep:true,flush:'sync'})
onBeforeUnmount(()=>{sequence++})
async function loadScopes(){
  if(loading.value)return
  loading.value=true;scopeError.value=''
  try{
    const response=await cloud<{items:JobMatchOrganization[]}>('/job-matching/organizations')
    organizations.value=response.items
  }catch(e){scopeError.value=message(e)}
  finally{loading.value=false}
}
function toggle(){
  open.value=!open.value
  if(open.value&&!organizations.value)void loadScopes()
}
async function generate(){
  if(matching.value||loading.value||props.busy)return
  invalidate();changed.value=false
  const {title,description,milestones,projectId}=props.draft
  if(!milestones.length||milestones.length>8||milestones.some(m=>!m.title.trim()||!m.criteria.trim())){
    error.value='请先写完整每个里程碑的名称和验收条件。预览无需填写预算或截止时间。'
    return
  }
  const input:JobMatchRequest={
    title:title.trim(),description:description.trim(),projectId,
    milestones:milestones.map(m=>({title:m.title.trim(),criteria:m.criteria.trim(),skills:m.skills?.slice()})),
    organizationId:organizationId.value||undefined,teamSize:teamSize.value,
  }
  const request=sequence
  matching.value=true
  try{
    const response=await cloud<JobMatch>('/job-matching','POST',input)
    if(request===sequence)result.value=response
  }catch(e){if(request===sequence)error.value=message(e)}
  finally{if(request===sequence)matching.value=false}
}
</script>

<template>
  <section class="match" :class="{panel:published}">
    <button type="button" class="disclosure" aria-label="推荐组队" :aria-expanded="open" :disabled="busy" @click="toggle">
      <img :src="mascot" alt="">
      <span><strong>推荐组队</strong><small>根据实战和评级证据，看看谁能互相补位</small></span>
      <Icon name="chevron" :size="19"/>
    </button>
    <div v-if="open" class="match-body">
      <p>{{published?'生成建议不会发送邀请。请核对组长、成员和候补顺序后再邀请。':'这里仅预览建议。发布后可在任务详情重新匹配并邀请同学，不会自动建组、分配成员或认领任务。'}}</p>
      <div class="filters">
        <label>候选范围
          <select v-model="organizationId" aria-label="候选范围" :disabled="loading||busy">
            <option value="">{{loading?'正在读取组织…':admin?'全部学生':'我的全部学生'}}</option>
            <option v-for="o in organizations" :key="o.id" :value="o.id">{{o.kind==='class'?'班级':'小组'}} · {{o.title}}</option>
          </select>
        </label>
        <label>组队人数（含组长）
          <select v-model.number="teamSize" aria-label="组队人数" :disabled="busy">
            <option v-for="n in 29" :key="n" :value="n+1">{{n+1}} 人</option>
          </select>
        </label>
        <button type="button" class="primary" :disabled="loading||matching||busy" @click="generate">
          <Icon name="people" :size="16"/>{{matching?'正在匹配…':'生成组队建议'}}
        </button>
      </div>
      <small v-if="!admin">仅在你管理的班级、小组成员和已确认的徒弟中推荐。</small>
      <p v-if="scopeError" role="alert" class="job-error">{{scopeError}} <button type="button" class="text-action" @click="loadScopes">重试读取组织</button></p>
      <p v-if="error" role="alert" class="job-error">{{error}}</p>
      <p v-else-if="matching" role="status">正在核对候选人的项目经历、贡献和能力记录…</p>
      <p v-else-if="changed" role="status">任务或筛选条件已变化，请重新生成组队建议。</p>
      <section v-if="result" class="suggestions" aria-label="组队建议">
        <div class="job-row">
          <h3>组队建议</h3>
          <span class="count" role="status">建议 {{selected}} / {{result.teamSize}} 人</span>
        </div>
        <p>范围内 {{result.poolCount}} 人，{{result.matchedCount}} 人有匹配证据。<template v-if="selected&&selected<result.teamSize">还缺 {{result.teamSize-selected}} 人，可扩大候选范围。</template></p>
        <div class="readiness" :class="{ready:result.readyGroup&&result.leader?.canLead}">
          <template v-if="!result.poolCount">当前范围内没有候选学生。请更换范围，或先邀请学生加入。</template>
          <template v-else-if="!result.leader&&selected">只有组员人选。请先协调同学加入同一小组，并安排一名现任组长认领。</template>
          <template v-else-if="!result.leader">暂未找到有匹配证据的同学。请核对里程碑所需能力，或扩大候选范围。</template>
          <template v-else-if="result.readyGroup&&result.leader.canLead">
            <Icon name="check" :size="17"/>
            <span>{{published?'':'发布后，'}}<strong>{{result.leader.username}}</strong> 可代表「{{result.readyGroup.title}}」认领，建议成员都在这个小组。</span>
          </template>
          <template v-else-if="result.leader.canLead">
            {{result.leader.username}} 是现任组长，可代表已有小组认领。请先协调组员加入同一小组，再安排分工。
          </template>
          <template v-else>{{result.leader.username}} 是潜在组长，目前不能代表已有小组认领。可邀请同学组成新项目小组，或由管理者先任命组长。</template>
        </div>
        <div class="job-row section-title">
          <h3>里程碑覆盖</h3>
          <small>{{gaps?'有 '+gaps+' 项需要补充证据或人工核对':'所需能力均有匹配证据'}}</small>
        </div>
        <div v-for="(m,i) in result.requirements" :key="i" class="requirement">
          <div><strong>{{i+1}} · {{m.title}}</strong><small>{{sourceLabels[m.source]}}</small></div>
          <div class="chips">
            <span v-for="id in m.skills" :key="id" :class="{missing:m.missingSkills.includes(id)}">
              {{jobSkillLabels[id]}} · {{m.missingSkills.includes(id)?'缺少证据':'已覆盖'}}
            </span>
            <span v-if="!m.skills.length" class="missing">{{published?'请人工核对能力要求':'请为这项里程碑指定能力'}}</span>
          </div>
        </div>
        <template v-if="result.leader">
          <h3 class="section-title">建议组长</h3>
          <TeamJobCandidate :person="result.leader" :requirements="result.requirements" leader/>
        </template>
        <template v-if="result.members.length">
          <h3 class="section-title">建议组员</h3>
          <TeamJobCandidate v-for="person in result.members" :key="person.userId" :person="person" :requirements="result.requirements"/>
        </template>
        <template v-if="result.alternatives.length">
          <button type="button" class="quiet alternatives" :aria-expanded="showAlternatives" aria-label="查看替补人选" @click="showAlternatives=!showAlternatives">
            {{showAlternatives?'收起替补人选':'查看替补人选'}} · {{result.alternatives.length}} 人 <Icon name="chevron" :size="15"/>
          </button>
          <template v-if="showAlternatives">
            <TeamJobCandidate v-for="person in result.alternatives" :key="person.userId" :person="person" :requirements="result.requirements"/>
          </template>
        </template>
        <slot :result="result"/>
      </section>
    </div>
  </section>
</template>

<style scoped>
.match{min-width:0;margin-top:20px;border:1px solid #c1e5d9;border-radius:18px;overflow-wrap:anywhere;background:linear-gradient(#e4f9f1 0 62px,#f8fffc 165px)}
.match.panel{padding:0;margin:0}
.disclosure{display:flex;width:100%;text-align:left;gap:12px;align-items:center;padding:14px 17px;color:#155e48;border-radius:17px}
.disclosure img{width:43px;transform:rotate(-7deg)}
.disclosure span{flex:1;min-width:0}
.disclosure strong{display:block;font-size:17px;letter-spacing:-.02em}
.match .disclosure small{color:#366850;display:block;margin-top:2px}
.match button[aria-expanded=true]>svg{transform:rotate(90deg)}
.match-body{padding:0 18px 18px}
.match-body>p:first-child{margin-top:0}
.filters{display:grid;align-items:end;grid-template-columns:minmax(0,1fr) 148px auto;gap:10px;margin-bottom:5px}
.filters label{margin:0}
.filters select{height:39px}
.suggestions{margin-top:18px;padding-top:16px;border-top:1px solid #d6e8e1}
.count{font-weight:690;font-size:13px;border-radius:99px;background:#eae2ff;color:#50349a;padding:5px 11px}
.readiness{background:#fff1d4;color:#744410;font-size:13px;line-height:1.7;padding:11px 14px;border-radius:13px}
.readiness.ready{display:flex;align-items:center;gap:7px;background:#d8f6e8;color:#175941}
.ready svg{flex:none}
.match .suggestions .section-title{margin:18px 0 9px}
.requirement{display:flex;justify-content:space-between;gap:6px 10px;align-items:center;flex-wrap:wrap;padding:10px 0;border-bottom:1px solid #e1ede8;font-size:14px}
.requirement small{display:block}
.chips{display:flex;gap:5px;flex-wrap:wrap}
.chips span{border-radius:10px;padding:5px 8px;font-size:12px;color:#126046;background:#ddf6eb}
.chips .missing{background:#ffeadc;color:#953d16}
.alternatives{margin-top:11px}
@container jobs (max-width:630px){
  .match-body{padding:0 13px 14px}
  .disclosure{padding:13px;gap:8px}
  .disclosure img{width:36px}
  .filters{grid-template-columns:minmax(0,1fr)}
  .filters button{margin-bottom:5px}
}
</style>
