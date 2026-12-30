<script setup lang="ts">
import {computed, onBeforeUnmount, onMounted, ref, watch} from 'vue'
import {desktop, external, message} from './api'
import Icon from './Icon.vue'
import brand from './assets/brand.svg'

type Action = 'updateStatus'|'checkUpdate'|'installUpdate'|'cancelUpdate'
type UpdateState = {
  enabled:boolean
  current:string
  platform:string
  status:'idle'|'checking'|'available'|'latest'|'downloading'|'installing'|'error'
  version?:string
  notes?:string
  received?:number
  size?:number
  message?:string
}
const props = defineProps<{offline:boolean; canPrompt:boolean}>()
const state = ref<UpdateState>()
const dialog = ref<HTMLDialogElement>()
const pending = ref<Action>()
const checking = computed(()=>pending.value==='checkUpdate'||state.value?.status==='checking')
const transfer = computed(()=>state.value?.status==='downloading'||state.value?.status==='installing')
const percent = computed(()=>Math.min(100,Math.floor(100*(state.value?.received??0)/(state.value?.size||1))))
const progressError = ref('')
const linkError = ref('')
const manual = ref(false)
const postponed = ref(false)
let checked = false
let cancelling = false
let requestID = 0
let timer:number|undefined
const megabytes = (size:number)=> (size/1048576).toFixed(1)+' MB'

function dismiss(){
  if(pending.value || transfer.value || checking.value)return
  postponed.value=true
  dialog.value?.close()
}
function check(userInitiated=true){
  if(!state.value?.enabled || props.offline || pending.value || transfer.value || checking.value)return
  checked=true
  manual.value=userInitiated
  postponed.value=false
  linkError.value=''
  void run('checkUpdate')
}
defineExpose({state,checking,check})

// Only a manual check reports a network failure outside the settings page.
// Keep the result while a lesson, assessment or sign-in form has focus.
watch([state,checking,()=>props.canPrompt,()=>props.offline],()=>{
  const value=state.value
  if(!value?.enabled || !dialog.value || pending.value)return
  if(transfer.value){
    if(!dialog.value.open)dialog.value.showModal()
    return
  }
  if(props.offline || checking.value)return
  if(!checked && value.status==='idle')return check(false)
  if(!props.canPrompt || postponed.value)return
  if(value.status==='available' || (value.status==='error' && manual.value)){
    if(!dialog.value.open)dialog.value.showModal()
  }
},{flush:'post'})

async function run(action:Action){
  // A cancellation can overtake a status request. Never restore its stale progress.
  const id=++requestID
  window.clearTimeout(timer)
  if(action!=='updateStatus')pending.value=action
  if(action==='cancelUpdate')cancelling=true
  try{
    const value=await desktop<UpdateState>(action)
    if(id!==requestID)return
    progressError.value=''
    state.value=value
  }catch(e){
    if(id!==requestID || !state.value)return
    if(transfer.value){
      // Never treat a missed poll as a cancelled download. Go may still restart us.
      progressError.value='暂时无法确认更新进度，正在重试…'
    }else state.value={...state.value,status:'error',message:message(e)}
  }finally{
    if(id===requestID){
      pending.value=undefined
      if(transfer.value || checking.value)timer=window.setTimeout(()=>run('updateStatus'),600)
      else{
        const status=state.value?.status
        if(dialog.value?.open && (status==='latest'||status==='idle'||(cancelling&&status==='available')))dismiss()
        cancelling=false
      }
    }
  }
}
async function downloadPage(){
  try{await external('https://s.somecoder.cn/#download')}
  catch{linkError.value='请在浏览器中打开 https://s.somecoder.cn/#download'}
}
onMounted(()=>{void run('updateStatus')})
onBeforeUnmount(()=>{requestID++;window.clearTimeout(timer)})
</script>

<template>
  <dialog v-if="state?.enabled" ref="dialog" aria-labelledby="update-title" aria-describedby="update-summary" @cancel.prevent="dismiss">
    <header>
      <img :src="brand" alt="" width="48" height="48">
      <div>
        <h2 id="update-title" aria-live="polite">
          <template v-if="checking">正在检查更新</template>
          <template v-else-if="state.status==='installing'">正在安装更新</template>
          <template v-else-if="transfer">正在下载新版本</template>
          <template v-else-if="state.status==='error'">暂时无法更新</template>
          <template v-else>发现新版本</template>
        </h2>
        <p id="update-summary">当前 v{{state.current}}<template v-if="state.version"> → v{{state.version}}</template><template v-if="state.size"> · {{megabytes(state.size)}}</template></p>
      </div>
    </header>
    <template v-if="transfer">
      <template v-if="state.status==='downloading'">
        <progress :max="state.size || 1" :value="state.received || 0" aria-label="更新包下载进度"></progress>
        <div class="count"><span>{{megabytes(state.received || 0)}} / {{megabytes(state.size || 0)}}</span><strong>{{percent}}%</strong></div>
      </template>
      <p>安装完成后将自动重新打开学习器。请保持电脑开启。</p>
      <p v-if="progressError" role="alert">{{progressError}}</p>
      <footer v-if="state.status==='downloading'">
        <button class="quiet" :disabled="!!pending" @click="run('cancelUpdate')">{{pending?'正在取消…':'取消下载'}}</button>
      </footer>
    </template>
    <template v-else-if="state.status==='error'">
      <p role="alert">{{state.message || '请检查网络后重试，也可以从官网下载对应版本。'}}</p>
      <p v-if="linkError">{{linkError}}</p>
      <footer>
        <button class="text-action" @click="downloadPage">前往官网下载</button>
        <button class="quiet" @click="dismiss">稍后再说</button>
        <button class="primary" :disabled="checking" @click="check()">重新检查</button>
      </footer>
    </template>
    <template v-else-if="state.status==='available'">
      <div v-if="state.notes" class="notes" tabindex="0" role="region" aria-label="更新说明">{{state.notes}}</div>
      <p>更新会重启学习器，已保存的学习记录和草稿会保留。请先保存手头的工作。</p>
      <footer>
        <button class="quiet" autofocus :disabled="!!pending" @click="dismiss">稍后再说</button>
        <button class="primary" :disabled="!!pending || offline" @click="run('installUpdate')"><Icon name="refresh" :size="16"/>{{pending?'正在准备…':'更新并重启'}}</button>
      </footer>
    </template>
  </dialog>
</template>

<style scoped>
dialog{width:min(440px,92vw);border:1px solid #ebe6f8;border-radius:22px;padding:26px;color:inherit;box-shadow:0 18px 64px #24124730;overflow-wrap:anywhere}
dialog::backdrop{background:#24194552}
header,footer,.count{display:flex;align-items:center;gap:12px}
header{margin-bottom:20px}
header p{margin-top:4px;font-size:13px}
p,.count{font-size:14px;color:var(--muted)}
p[role=alert]{color:#9f382b}
.notes{white-space:pre-wrap;max-height:28vh;overflow:auto;margin-bottom:14px;padding:14px 16px;border-radius:12px;background:#f5f2fc;line-height:1.7;font-size:14px}
footer{justify-content:flex-end;flex-wrap:wrap;gap:10px;margin-top:22px}
footer button{min-height:40px;font-size:14px}
.text-action{margin-right:auto;padding:0}
progress{display:block;width:100%;height:14px;accent-color:var(--accent)}
.count{justify-content:space-between;margin:4px 0 14px;font-variant-numeric:tabular-nums;font-size:13px}
.count strong{color:var(--accent)}
</style>
