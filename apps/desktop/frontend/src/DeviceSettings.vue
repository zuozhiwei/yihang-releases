<script setup lang="ts">
import {onMounted, ref} from 'vue'
import {desktop, message} from './api'
import type {Batch} from './model'

type Servers = {current:string, next:string, default:string, locked:boolean, offline:boolean}
type Backup = {id:number, taskId:string, pending:boolean, createdAt:string}
const props = defineProps<{catalog?:Batch}>()
const emit = defineEmits<{restored:[taskId:string];modeChanged:[enabled:boolean]}>()
const servers = ref<Servers>()
const address = ref('')
const backups = ref<Backup[]>([])
const busy = ref(false)
const feedback = ref('')
const serverError = ref('')
const backupError = ref('')

function title(id:string) {
  const records = props.catalog?.upserts
  return [...records?.tasks??[], ...records?.projects??[]].find(item=>item.id===id)?.title??id
}
function applyServers(value:Servers) {
  servers.value = value
  address.value = value.next
}
async function saveServer(path:string) {
  busy.value = true
  serverError.value = ''
  feedback.value = ''
  try {
    applyServers(await desktop<Servers>('setServer',{path}))
    if (servers.value?.current===servers.value?.next) feedback.value='已保留当前连接。'
  } catch (error) {serverError.value=message(error)}
  finally {busy.value=false}
}
async function toggleOffline(){
  if(!servers.value||busy.value)return
  busy.value=true
  serverError.value=feedback.value=''
  try{
    const state=await desktop<Servers>('setOffline',{value:!servers.value.offline})
    servers.value=state
    emit('modeChanged',state.offline)
  }catch(error){serverError.value=message(error)}
  finally{busy.value=false}
}
async function refreshBackups() {
  backupError.value = ''
  try {backups.value = await desktop<Backup[]>('draftBackups')}
  catch (error) {backupError.value = message(error)}
}
async function restore(id:number) {
  busy.value = true
  backupError.value = ''
  try {
    const taskId = await desktop<string>('restoreDraft',{value:id})
    await refreshBackups()
    emit('restored',taskId)
  } catch (error) {backupError.value=message(error)}
  finally {busy.value=false}
}
onMounted(async()=>{
  void refreshBackups()
  try {applyServers(await desktop<Servers>('serverSettings'))}
  catch (error) {serverError.value = message(error)}
})
</script>

<template>
  <section class="panel device-settings">
    <h2>学习方式</h2>
    <template v-if="servers">
      <div class="mode">
        <h3 id="offline-label">离线练习</h3>
        <button role="switch" aria-labelledby="offline-label" :aria-checked="servers.offline" :disabled="busy" @click="toggleOffline">
          <span aria-hidden="true"></span>{{servers.offline?'已开启':'已关闭'}}
        </button>
      </div>
      <p>联网时，学习器会在打开时自动更新课程。你也可以在学习地图点「同步课程」。</p>
      <p>开启离线练习后，可阅读已保存的课程、做随包练习和本地验收。关闭后会尝试同步课程与学习记录，并确认经验值。</p>
      <details v-if="!servers.locked">
        <summary>课程服务器</summary>
        <p>当前连接 <code>{{servers.current}}</code></p>
        <p>只填写老师提供的可信 HTTPS 地址。不同服务器的账号、课程缓存和草稿分开保存，切回原地址后仍可使用。</p>
        <form @submit.prevent="saveServer(address.trim())">
          <label>服务器地址<input v-model="address" type="url" autocomplete="off" spellcheck="false" required placeholder="https://learn.example.com"></label>
          <div class="actions">
            <button class="quiet" type="submit" :disabled="busy||!address.trim()||address.trim()===servers.next">保存地址</button>
            <button v-if="servers.next!==servers.default" class="text-action" type="button" :disabled="busy" @click="saveServer('')">恢复默认地址</button>
          </div>
        </form>
        <p v-if="servers.next!==servers.current" class="banner" role="status">请完全退出并重新打开学习器，届时将连接 <code>{{servers.next}}</code>。</p>
        <p v-if="feedback" role="status">{{feedback}}</p>
      </details>
    </template>
    <p v-if="serverError" role="alert">{{serverError}}</p>
  </section>
  <section v-if="backups.length||backupError" class="panel device-settings">
    <h2>草稿备份</h2>
    <p v-if="backupError" role="alert">{{backupError}}</p>
    <template v-else>
      <p>恢复时会备份当前草稿。请核对内容后再手动提交。</p>
      <ul class="flat-list">
        <li v-for="draft in backups" :key="draft.id">
          <div>
            <strong>{{title(draft.taskId)}}</strong>
            <div>{{new Date(draft.createdAt).toLocaleString('zh-CN')}} · {{draft.pending?'待提交':'已保存'}}</div>
          </div>
          <button class="quiet" type="button" :disabled="busy" @click="restore(draft.id)">恢复草稿</button>
        </li>
      </ul>
    </template>
  </section>
</template>

<style scoped>
summary{cursor:pointer;font-weight:650;color:var(--accent)}
.device-settings {min-width:0;overflow-wrap:anywhere}
.mode{display:flex;align-items:center;justify-content:space-between;gap:10px;margin-top:12px}
.mode h3{margin:0}
.mode button{display:flex;align-items:center;gap:7px;border-radius:20px;padding:7px 11px;background:#f2f1f7;color:var(--muted);font-size:13px;font-weight:650}
.mode button span{width:28px;height:16px;border-radius:16px;padding:2px;background:#827c90}
.mode button span:after{content:"";display:block;width:12px;height:12px;border-radius:50%;background:white}
.mode button[aria-checked=true]{background:#e6f6ed;color:#116043}
.mode button[aria-checked=true] span{background:#228259}
.mode button[aria-checked=true] span:after{margin-left:auto}
.device-settings [role=alert] {color:#9f382b}
.device-settings .actions button {white-space:normal}
</style>
