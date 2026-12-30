<script setup lang="ts">
import {computed,onMounted,ref,watchEffect} from 'vue'
import {reportAreas,reportLabels,reportPlatforms,type Issue} from '../../../../packages/contracts/feedback'
import {forget,loadNativeReports,newReport,pending,sendReport,setArea} from './diagnostics'
import {message} from './api'

const props=defineProps<{area:string;offline:boolean}>()
watchEffect(()=>setArea(props.area))
const box=ref<HTMLDialogElement>(),choice=ref<Issue>()
const busy=ref(false),status=ref(''),receipt=ref(''),hidden=ref(false),opened=ref(false)
const drafts=ref<Record<string,string>>({})
const manual=ref<Issue>()
const first=computed(()=>pending.value[0])
const title=(r:Issue)=>reportLabels[r.category]??r.category
const date=(r:Issue)=>new Date(r.occurredAt).toLocaleString('zh-CN',{hour12:false})
onMounted(loadNativeReports)
function select(r:Issue){
  choice.value=r
  status.value=receipt.value=''
}
function open(){show(false)}
function suggest(){show(true)}
function show(preferManual:boolean){
  if(!manual.value||!drafts.value[manual.value.id])manual.value=newReport()
  select(preferManual?manual.value:first.value??manual.value)
  hidden.value=opened.value=true
  box.value?.showModal()
}
function close(){
  if(!busy.value)box.value?.close()
}
async function discard(){
  if(!choice.value||busy.value)return
  busy.value=true
  try{
    await forget(choice.value)
    delete drafts.value[choice.value.id]
    if(first.value)select(first.value)
    else box.value?.close()
  }catch(e){status.value=message(e)}
  finally{busy.value=false}
}
async function submit(){
  const r=choice.value
  if(!r||busy.value)return
  const description=(drafts.value[r.id]??'').trim()
  if(r.kind==='manual'&&!description){status.value='请先写下遇到的问题。';return}
  if(props.offline){status.value='请先关闭离线练习，联网后再发送。';return}
  busy.value=true
  status.value=''
  try{
    const reply=await sendReport({...r,description})
    if(reply.id!==r.id)throw new Error('未收到确认，请稍后重试。')
    receipt.value=reply.id.slice(0,8)
    delete drafts.value[r.id]
    if(r.kind!=='manual'){
      try{await forget(r)}catch{status.value='反馈已送达，本机记录未能清除。'}
    }else manual.value=undefined
  }catch(e){
    status.value=e instanceof TypeError||e instanceof DOMException?'网络暂时不可用，内容仍在当前窗口，联网后请重试。':message(e)
  }finally{busy.value=false}
}
defineExpose({open,opened,suggest})
</script>

<template>
  <aside v-if="first && !hidden" class="pending-note" role="status">
    <div><strong>{{first.kind==='crash'?'上次运行出现异常':'检测到界面异常'}}</strong><small>摘要仅保存在本机，尚未发送。</small></div>
    <button @click="open">查看报告</button><button aria-label="稍后处理" @click="hidden=true">×</button>
  </aside>
  <dialog ref="box" class="issue-box" aria-labelledby="feedback-title" @close="opened=false" @cancel="busy && $event.preventDefault()">
    <div class="heading"><h2 id="feedback-title">问题反馈</h2><button aria-label="关闭反馈" :disabled="busy" @click="close">×</button></div>
    <section v-if="receipt" class="sent" role="status">
      <b>已收到反馈，谢谢你！</b><p>反馈编号 {{receipt}}</p><p v-if="status">{{status}}</p>
      <button class="primary" @click="close">完成</button>
    </section>
    <form v-else-if="choice" @submit.prevent="submit">
      <label v-if="pending.length && manual">反馈内容
        <select :value="choice.id" :disabled="busy" @change="select(pending.find(i=>i.id===($event.target as HTMLSelectElement).value)??manual!)">
          <option :value="manual.id">手动反馈其他问题</option>
          <option v-for="r in pending" :key="r.id" :value="r.id">{{title(r)}} · {{date(r)}}</option>
        </select>
      </label>
      <div v-if="choice.kind!=='manual'" class="evidence">
        <strong>{{title(choice)}}</strong>
        <span>{{reportPlatforms[choice.platform]}} · v{{choice.version}} · {{reportAreas[choice.area]}}</span>
        <small>{{date(choice)}}</small>
        <code v-if="choice.frames?.length">{{choice.frames.join('\n')}}</code>
      </div>
      <label>{{choice.kind==='manual'?'哪里不方便？你希望怎么改？':'补充说明（选填）'}}
        <textarea v-model="drafts[choice.id]" :disabled="busy" rows="4" maxlength="1500"
          placeholder="写下你的建议或遇到的问题…"/>
      </label>
      <p>仅管理员可查看，保留 90 天。随描述发送{{choice.kind==='manual'?'页面、平台、版本和时间':'上方摘要'}}。请勿填写密码、个人信息或作业代码。</p>
      <p v-if="choice.kind!=='manual'">未发送的异常摘要在本机最多保留 30 天。补充描述只在当前窗口暂存。</p>
      <p v-if="offline" role="status">已开启离线练习，请联网并关闭离线练习后再发送。</p>
      <p v-if="status" class="problem" role="alert">{{status}}</p>
      <div class="actions">
        <button v-if="choice.kind!=='manual'" class="remove" type="button" :disabled="busy" @click="discard">删除本机报告</button>
        <button type="button" :disabled="busy" @click="close">稍后</button>
        <button class="primary" :disabled="busy||offline" type="submit">{{busy?'发送中…':'发送反馈'}}</button>
      </div>
    </form>
  </dialog>
</template>

<style scoped>
.pending-note,.issue-box{border:1px solid #e1daf8;color:#241d40;background:white;box-shadow:0 12px 50px #23115b20}
.pending-note{position:fixed;right:18px;bottom:18px;max-width:calc(100vw - 36px);display:flex;align-items:center;gap:12px;padding:16px;border-radius:16px;z-index:55;font-size:14px}
.pending-note small{display:block;color:#6f6887;margin-top:5px}
.pending-note button,.issue-box button:not(.primary){background:none;color:#5c3bc3;font-weight:650;white-space:nowrap;padding:6px}
.issue-box{width:min(488px,94vw);max-height:90dvh;margin:auto;padding:24px;border-radius:22px;font-size:14px;overscroll-behavior:contain}
.issue-box::backdrop{background:#211c425c}
.heading,.actions{display:flex;align-items:center;gap:10px;justify-content:space-between}
.heading h2{margin:0;font-size:21px}.heading button{font-size:24px;line-height:1}
form,.sent{display:grid;grid-template-columns:minmax(0,1fr);gap:14px;margin-top:14px}
.evidence{display:grid;gap:4px;padding:14px 16px;border-radius:13px;background:#f5f3ff;font-size:13px;color:#5a5180}
.evidence strong{color:#342463;font-size:15px}
code{display:block;overflow-wrap:anywhere;white-space:pre-wrap;max-height:112px;overflow:auto;font-size:12px;line-height:1.55}
.issue-box label{display:grid;gap:8px;margin:0;font-weight:650}.issue-box textarea,.issue-box select{width:100%;min-width:0;font-weight:400;line-height:1.5;border:1px solid #d7d1ea;border-radius:10px;padding:10px;font-size:14px}
.issue-box p{margin:0;line-height:1.6;color:#696283;font-size:13px}.issue-box .problem,.issue-box .remove:not(.primary){color:#ac3643}
.actions{margin:0;justify-content:flex-end;flex-wrap:wrap}.remove{margin-right:auto}.sent{text-align:center}
</style>
