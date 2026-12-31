<script setup lang="ts">
import {computed, ref} from 'vue'
import {cloud, message} from './api'
import {submissionLink} from './submissionLink'

const props=defineProps<{scope:string;scopeId:string;link?:string;disabled:boolean}>()
const emit=defineEmits<{changed:[]}>()
type Binding={repository:string;directory:string}
const expanded=ref(false),busy=ref(false),editing=ref(false),confirming=ref(false)
const current=ref<Binding>(),target=ref(''),error=ref(''),saved=ref(false)
const path=computed(()=>'/repositories/'+props.scope+'/'+encodeURIComponent(props.scopeId))
const label=computed(()=>props.scope==='stage'?'本阶段所有关卡':'本项目')
function root(value=''){
  const result=submissionLink(value)
  if(result.error&&!result.bare)return ''
  return result.repository.split('/').slice(0,5).join('/').replace(/\.git$/,'')
}
const next=computed(()=>root(target.value))
async function open(){
  if(busy.value)return
  expanded.value=busy.value=true
  editing.value=confirming.value=saved.value=false
  error.value=''
  current.value=undefined
  try{current.value=await cloud<Binding>(path.value)}
  catch(e){if((e as {code?:string}).code!=='NOT_FOUND')error.value=message(e)}
  finally{busy.value=false}
}
function edit(){
  const url=root(props.link)
  target.value=url===current.value?.repository?'':url
  editing.value=true
  saved.value=confirming.value=false
}
async function replace(){
  if(!current.value||!next.value||busy.value||!confirming.value)return
  busy.value=true
  error.value=''
  try{
    current.value=await cloud<Binding>(path.value,'PUT',{repository:next.value,directory:current.value.directory,previousRepository:current.value.repository})
    editing.value=confirming.value=false
    saved.value=true
    emit('changed')
  }catch(e){error.value=message(e);confirming.value=false}
  finally{busy.value=false}
}
defineExpose({open})
</script>
<template>
  <div class="binding">
    <button type="button" class="text-action" :disabled="busy||disabled" :aria-expanded="expanded" @click="expanded?expanded=false:open()">{{expanded?'收起仓库关联':'查看关联仓库'}}</button>
    <section v-if="expanded" class="inset">
      <p v-if="busy" role="status">正在同步仓库关联…</p>
      <p v-else-if="!current&&!error">还没有关联仓库。首次提交核验时会自动关联。</p>
      <template v-if="current">
        <p>{{label}}使用 <strong>{{current.repository}}</strong></p>
        <p v-if="saved" role="status">已更新关联。提交前请核对作业链接和目录，历史版本保持不变。</p>
        <button v-if="!editing" type="button" class="text-action" :disabled="busy||disabled" @click="edit">更换仓库</button>
        <template v-else>
          <p v-if="confirming">确认将{{label}}改为使用 <strong>{{next}}</strong>？只影响后续提交，历史作品会保留。</p>
          <label v-else>新仓库地址<input v-model.trim="target" type="url" placeholder="https://github.com/用户名/仓库名" :disabled="busy"></label>
          <p v-if="target&&!next">请粘贴 GitHub 仓库首页或完整提交链接。</p>
          <div class="actions">
            <button type="button" class="quiet" :disabled="busy" @click="editing=confirming=false;error=''">取消</button>
            <button v-if="confirming" type="button" class="primary" :disabled="busy||disabled" @click="replace">确认更换</button>
            <button v-else type="button" class="quiet" :disabled="busy||disabled||!next||next.toLowerCase()===current.repository.toLowerCase()" @click="confirming=true;error=''">核对更换</button>
          </div>
        </template>
      </template>
      <p v-if="error" class="problem" role="alert">{{error}} <button type="button" class="text-action" @click="open">刷新关联</button></p>
    </section>
  </div>
</template>
<style scoped>
.binding{margin:12px 0;font-size:14px;overflow-wrap:anywhere}
.binding p{margin:8px 0}
</style>
