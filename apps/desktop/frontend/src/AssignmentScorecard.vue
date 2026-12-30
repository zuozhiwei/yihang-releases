<script setup lang="ts">
import {computed,ref} from 'vue'
import type {AssignmentReview} from '../../../../packages/contracts/grades'

const props=defineProps<{automatic:number;saving:boolean}>()
const emit=defineEmits<{submit:[review:AssignmentReview]}>()
const rubric=[
  {key:'functionality',title:'功能正确性',max:60,tip:'逐条对照本关验收标准，检查交付物是否完整可用。'},
  {key:'quality',title:'代码质量',max:20,tip:'检查实现是否清晰，文件类作业看内容与结构。'},
  {key:'standards',title:'规范与可维护性',max:10,tip:'检查命名、目录和说明，确认他人可以复现。'},
  {key:'understanding',title:'独立完成与理解',max:10,tip:'结合提交记录和学生对关键步骤的解释判断。'},
] as const
const fields=computed(()=>rubric.filter(field=>field.key!=='functionality'||props.automatic===0))
const values=ref<Partial<AssignmentReview['scores']>>({})
const feedback=ref('')
function valid(field:typeof rubric[number]){
  const n=values.value[field.key]
  return typeof n==='number'&&Number.isInteger(n)&&n>=0&&n<=field.max
}
const scores=computed(()=>{
  if(!fields.value.every(valid))return
  const {quality,standards,understanding,functionality}=values.value
  if(quality===undefined||standards===undefined||understanding===undefined)return
  return {quality,standards,understanding,...(props.automatic===0?{functionality}:{})}
})
const total=computed(()=>scores.value?props.automatic+scores.value.quality+scores.value.standards+scores.value.understanding+(scores.value.functionality??0):undefined)
function submit(decision:AssignmentReview['decision']){
  if(props.saving||!scores.value||!feedback.value.trim())return
  emit('submit',{decision,feedback:feedback.value.trim(),scores:scores.value})
}
</script>

<template>
  <fieldset class="grade-card" :disabled="saving">
    <legend>作业评分 · 满分 100</legend>
    <div v-if="automatic===60" class="auto-result">功能正确性 <strong>自动验收 60 / 60</strong></div>
    <p v-else>本次提交没有自动得分，请核对固定版本并为四项打分。</p>
    <label v-for="field in fields" :key="field.key" class="grade-row">
      <span>{{field.title}}<small>{{field.tip}}</small></span>
      <input v-model.number="values[field.key]" :aria-label="field.title" type="number" inputmode="numeric"
        min="0" :max="field.max" step="1" required placeholder="分数" :aria-describedby="'grade-'+field.key">
      <span :id="'grade-'+field.key">/ {{field.max}}</span>
      <small v-if="values[field.key]!=null&&String(values[field.key])!==''&&!valid(field)" class="invalid" role="alert">请输入 0 到 {{field.max}} 的整数</small>
    </label>
    <div class="grade-total" role="status">{{total===undefined?'请填写每项得分':'合计 '+total+' / 100 分'}}</div>
    <label>评审意见<textarea v-model="feedback" required placeholder="说明通过依据或指出要修改的地方"></textarea></label>
    <p>选择「通过」后记录完成。要求修改时，学生能看到本次得分和意见，可修改后重新提交。</p>
    <div class="actions">
      <button class="primary" :disabled="!scores||!feedback.trim()" @click="submit('passed')">通过</button>
      <button class="quiet" :disabled="!scores||!feedback.trim()" @click="submit('changes_requested')">要求修改</button>
    </div>
  </fieldset>
</template>

<style scoped>
.grade-card{border:0;padding:0;margin:12px 0 0;min-width:0}
legend{color:var(--dark);font-weight:740;font-size:15px;padding:0}
.grade-row,.auto-result{display:grid;align-items:center;grid-template-columns:minmax(0,1fr) 76px 34px;gap:8px;border-bottom:1px solid #dfe6df;padding:11px 0;margin:0}
.auto-result{grid-template-columns:1fr auto;color:#2f6445}
small,p{display:block;margin:4px 0 0;color:var(--muted);line-height:1.6;font-size:12px;font-weight:400}
.grade-total{margin-top:12px;color:var(--dark);font-size:15px;font-weight:760;text-align:right}
.invalid{grid-column:1/-1;color:#a53b1c}
@media(max-width:430px){.grade-row{grid-template-columns:76px 1fr}.grade-row span:first-child{grid-column:1/-1}}
</style>
