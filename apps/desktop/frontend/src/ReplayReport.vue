<script setup lang="ts">
import {computed} from 'vue'
import {labels, type Replay} from './model'

const props=defineProps<{report:Replay;sql:boolean}>()
const checkName=computed(()=>props.sql?'SQL 作业核验':'隔离复验')
const detail=computed(()=>{
  if(!props.sql||!/docker|隔离|重建数据库/i.test(props.report.message))return props.report.message
  // Older records can refer to a retired database environment.
  return props.report.state==='unavailable'?'请稍后重试 GitHub 版本核验。':'请按当前课程要求核对本机自测与 GitHub 提交。'
})
const cases=computed(()=>props.sql?[]:props.report.cases??[])
const passed=computed(()=>cases.value.filter(c=>c.status==='passed').length)
const active=computed(()=>['queued','running'].includes(props.report.state))
</script>

<template>
  <div class="replay" :data-state="report.state">
    <div role="status">
      <span v-if="active" aria-hidden="true" class="progress"></span>
      <strong v-else>{{checkName}}{{report.state==='failed'?'未通过':report.state==='passed'?'通过':'暂不可用'}}</strong>
      {{detail}}
      <p v-if="active">{{sql?'SQL 核验':'复验'}}完成前暂不计分。可以先去做其他练习，稍后回来查看结果。</p>
    </div>
    <details v-if="cases.length" :open="report.state!=='passed'">
      <summary>复验用例 · {{passed}} / {{cases.length}} 通过</summary>
      <ul>
        <li v-for="entry in cases" :key="entry.caseId">
          <code>{{entry.caseId}}</code>
          <span :class="{problem:entry.status!=='passed'}">{{entry.status==='passed'?'通过':labels[entry.status]??entry.status}}</span>
        </li>
      </ul>
    </details>
  </div>
</template>

<style scoped>
.replay{margin-top:10px;font-size:14px;line-height:1.6;overflow-wrap:anywhere}
strong{margin-right:8px}
p{margin:4px 0 0;color:inherit}
.progress{display:inline-block;background:currentColor;width:8px;height:8px;margin-right:8px;border-radius:50%}
details{margin-top:6px}
ul{margin:6px 0 0;padding:0;list-style:none;display:grid;gap:4px}
li{display:flex;gap:12px;justify-content:space-between;border-radius:8px;padding:6px 10px;background:#ffffffc7;color:#275e4c}
li span{flex-shrink:0}
.problem{color:#a23717;font-weight:650}
</style>
