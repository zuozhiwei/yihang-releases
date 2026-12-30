<script setup lang="ts">
import {nextTick,ref} from 'vue'
import {cloud,message} from './api'

const props=defineProps<{username:string}>()
const emit=defineEmits<{renamed:[username:string]}>()
const dialog=ref<HTMLDialogElement>()
const rename=ref(false),saving=ref(false)
const username=ref(''),current=ref(''),password=ref(''),confirmation=ref('')
const error=ref(''),success=ref('')

function clear(){
  current.value=password.value=confirmation.value=error.value=''
}
async function open(editName:boolean){
  clear()
  success.value=''
  rename.value=editName
  username.value=props.username
  await nextTick()
  dialog.value?.showModal()
}
async function submit(){
  if(saving.value)return
  error.value=''
  if(rename.value){
    if(username.value.trim()===props.username){error.value='请输入新的用户名。';return}
  }else{
    if(password.value!==confirmation.value){error.value='两次输入的新密码不一致。';return}
    if(password.value===current.value){error.value='新密码不能与当前密码相同。';return}
    const size=new TextEncoder().encode(password.value).length
    if(size<12||size>256){error.value='密码长度应为 12 至 256 字节。';return}
  }
  saving.value=true
  try{
    const change=rename.value?{username:username.value.trim()}:{newPassword:password.value}
    const result=await cloud<{username:string}>('/me/credentials','PATCH',{currentPassword:current.value,...change})
    dialog.value?.close()
    if(rename.value)emit('renamed',result.username)
    success.value=(rename.value?'用户名已修改，下次请用新用户名登录。':'密码已修改。')+'其他会话已退出。'
  }catch(e){error.value=message(e)}
  finally{saving.value=false}
}
</script>

<template>
  <button class="text-action" @click="open(true)">修改用户名</button>
  <button class="quiet" @click="open(false)">修改密码</button>
  <dialog ref="dialog" aria-labelledby="account-heading" @close="clear" @cancel="saving && $event.preventDefault()">
    <form @submit.prevent="submit">
      <h2 id="account-heading">{{rename?'修改用户名':'修改密码'}}</h2>
      <p>{{rename?'用户名也是登录名，学习记录会保留。':'修改后请用新密码登录。'}}本次登录会保留，其他会话将退出。</p>
      <template v-if="rename">
        <label>新用户名<input v-model="username" name="username" autocomplete="username" autocapitalize="none" spellcheck="false" maxlength="80" :disabled="saving" required></label>
        <p>3 至 80 位，以英文字母或数字开头，可使用 . _ @ + -。同学能看到这个名字。</p>
      </template>
      <input v-else type="hidden" name="username" autocomplete="username" :value="props.username">
      <label>当前密码<input v-model="current" name="currentPassword" type="password" autocomplete="current-password" :disabled="saving" required></label>
      <template v-if="!rename">
        <label>新密码<input v-model="password" name="newPassword" type="password" autocomplete="new-password" :disabled="saving" required aria-describedby="password-hint"></label>
        <p id="password-hint">12 至 256 字节，常用汉字通常占 3 字节。</p>
        <label>确认新密码<input v-model="confirmation" type="password" autocomplete="new-password" :disabled="saving" required></label>
      </template>
      <p v-if="error" role="alert">{{error}}</p>
      <div class="actions">
        <button class="quiet" type="button" :disabled="saving" @click="dialog?.close()">取消</button>
        <button class="primary" :disabled="saving">{{saving?'保存中…':'确认修改'}}</button>
      </div>
    </form>
  </dialog>
  <p v-if="success" role="status">{{success}}</p>
</template>

<style scoped>
dialog{width:min(420px,92vw);padding:26px;margin:auto;border:1px solid var(--line);border-radius:20px;color:var(--dark);box-shadow:0 18px 70px #28125b25}
dialog::backdrop{background:#22174060}
dialog p{font-size:13px;color:var(--muted);margin-top:8px}
dialog label{margin:16px 0 0}
dialog input:not([type=checkbox]){border-color:#d7d1ea;color:var(--dark);padding:11px;font-size:16px}
.actions{justify-content:flex-end;margin:22px 0 2px}
p[role=alert]{color:#ad2a42}
p[role=status]{font-size:13px;color:#15704f;flex-basis:100%}
</style>
