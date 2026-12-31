<script setup lang="ts">
import {nextTick,ref} from 'vue'
import {cloud,message} from './api'
import type {Batch} from './model'
import Icon from './Icon.vue'

defineProps<{catalog?:Batch}>()
const emit=defineEmits<{done:[id:string,title:string,created:boolean]}>()
const box=ref<HTMLDialogElement>()
const creating=ref(false),busy=ref(false),error=ref('')
const invite=ref(''),title=ref(''),kind=ref('class'),project=ref(''),notes=ref('')
async function open(create=false){
  creating.value=create
  error.value=''
  await nextTick()
  box.value?.showModal()
}
defineExpose({open})
async function submit(){
  if(busy.value)return
  busy.value=true
  error.value=''
  const create=creating.value
  try{
    const value=create?{kind:kind.value,title:title.value,notes:notes.value,projectId:kind.value==='group'?project.value:''}:{inviteCode:invite.value}
    const result=await cloud<{id:string;title:string}>(create?'/organizations':'/organizations/join','POST',value)
    if(create)title.value=notes.value=project.value=''
    else invite.value=''
    box.value?.close()
    emit('done',result.id,result.title,create)
  }catch(e){
    error.value=!create&&(e as {code?:string}).code==='NOT_FOUND'?'没有找到对应的班级或小组，请核对邀请码。':message(e)
  }finally{busy.value=false}
}
</script>
<template>
  <dialog ref="box" aria-labelledby="org-title" @cancel="busy&&$event.preventDefault()">
    <form @submit.prevent="submit">
      <h2 id="org-title">{{creating?'创建班级或小组':'加入班级或小组'}}</h2>
      <template v-if="creating">
        <label>类型<select v-model="kind" :disabled="busy"><option value="class">班级</option><option value="group">小组</option></select></label>
        <label>名称<input v-model.trim="title" autofocus required maxlength="100" :disabled="busy"></label>
        <label v-if="kind==='group'">项目<select v-model="project" :disabled="busy"><option value="">无</option><option v-for="item in catalog?.upserts.projects" :key="item.id" :value="item.id">{{item.title}}</option></select></label>
        <label>协作说明（选填）<textarea v-model="notes" :disabled="busy" rows="3"/></label>
      </template>
      <template v-else>
        <p>输入老师或小组创建者分享的 16 位邀请码。</p>
        <label>邀请码<input v-model.trim="invite" autofocus autocomplete="off" spellcheck="false" required :disabled="busy" placeholder="粘贴邀请码"></label>
      </template>
      <p v-if="error" role="alert">{{error}}</p>
      <div class="actions">
        <button type="button" class="quiet" :disabled="busy" @click="box?.close()">取消</button>
        <button class="primary" :disabled="busy||!(creating?title:invite)">{{creating?'创建':'加入'}}<Icon name="arrow" :size="16"/></button>
      </div>
    </form>
  </dialog>
</template>
<style scoped>
dialog{width:min(430px,92vw);margin:auto;border:1px solid var(--line);border-radius:22px;padding:26px;color:inherit;box-shadow:0 18px 70px #22104926}
dialog::backdrop{background:#22174060}
label{margin:18px 0 0}
dialog input:not([type=checkbox]),dialog select,dialog textarea{font:inherit;font-size:15px;font-weight:400;color:inherit;border-color:#d9d2e9;border-radius:10px;padding:11px}
p{margin-top:10px;color:var(--muted);font-size:14px}
[role=alert]{color:#ae3044}
.actions{justify-content:flex-end;margin:22px 0 2px}
</style>
