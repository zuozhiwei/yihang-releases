<script setup lang="ts">
import {ref} from 'vue'
import {jobSkillLabels,type JobMatchCandidate,type JobMatchRequirement} from '../../../../packages/contracts/jobMatch'
import Icon from './Icon.vue'

defineProps<{person:JobMatchCandidate;requirements:JobMatchRequirement[];leader?:boolean}>()
const expanded=ref(false)
const kinds={team:'小组实战',personal:'个人项目',rating:'正式评级'}
</script>
<template>
  <article class="match-person" :class="{leader}">
    <header class="job-row">
      <div class="name">
        <span class="badge"><Icon v-if="leader" name="flag" :size="17"/><template v-else>{{Array.from(person.username)[0]?.toUpperCase()}}</template></span>
        <strong>{{person.username}}</strong>
        <span v-if="person.canLead" class="tag">现任组长</span>
        <span v-else-if="leader" class="tag warning">需先任命</span>
      </div>
      <small>已验收 {{person.acceptedCount}} 项 · 进行中 {{person.activeCount}} 项</small>
    </header>
    <div class="abilities">
      <span v-for="skill in person.skills" :key="skill">{{jobSkillLabels[skill]}}</span>
    </div>
    <p v-if="person.milestones.length">可参与 · {{person.milestones.map(i=>requirements[i]?.title).join('、')}}</p>
    <p v-for="(reason,index) in person.reasons" :key="index" class="reason">{{reason}}</p>
    <button type="button" class="text-action" :aria-label="'查看匹配证据 '+person.username" :aria-expanded="expanded" @click="expanded=!expanded">
      {{expanded?'收起匹配证据':'查看匹配证据'}} · {{person.evidence.length}} 条 <Icon name="chevron" :size="14"/>
    </button>
    <div v-if="expanded" class="evidence">
      <small>已验收的项目中，担任组长 {{person.leaderCount}} 项，按期提交 {{person.onTimeCount}} 项，退回后更新贡献 {{person.followupCount}} 项，共与 {{person.collaboratorCount}} 人合作。</small>
      <section v-for="(entry,index) in person.evidence" :key="index">
        <strong>{{kinds[entry.kind]}}<template v-if="entry.title!==kinds[entry.kind]"> · {{entry.title}}</template></strong>
        <p>{{entry.detail}}</p>
        <small v-if="entry.skills.length">相关能力 · {{entry.skills.map(skill=>jobSkillLabels[skill]).join('、')}}</small>
      </section>
      <p v-if="!person.evidence.length">暂无可展示的匹配证据，请与本人核对。</p>
    </div>
  </article>
</template>
<style scoped>
.match-person{background:white;border:1px solid #e1e6ec;border-radius:15px;padding:13px 15px 8px;margin:9px 0;font-size:14px;min-width:0}
.match-person.leader{border-color:#e6d0a6;box-shadow:inset 4px 0 0 #f3cb70}
.name,.abilities{display:flex;align-items:center;min-width:0;gap:6px 9px;flex-wrap:wrap}
.badge{display:grid;place-items:center;background:#ebe5fe;color:#5233a3;font-weight:740;border-radius:10px;width:29px;height:29px}
.leader .badge{background:#ffefc6;color:#855213}
.abilities{margin:9px 0 6px}
.abilities span{font-size:12px;color:#2e5088;background:#ebf3ff;padding:4px 8px;border-radius:8px}
.match-person p{margin:4px 0;font-size:13px;color:#3a374e}
.match-person .reason,.evidence p{color:var(--muted)}
.match-person button{padding:5px 0;min-height:33px}
.match-person button[aria-expanded=true] svg{transform:rotate(90deg)}
.evidence{border-radius:12px;background:#f7f5fc;padding:12px;margin:4px 0 6px}
.evidence section{border-top:1px solid var(--line);margin-top:10px;padding-top:10px}
.evidence strong{font-size:13px}
.evidence p{white-space:pre-wrap}
</style>
