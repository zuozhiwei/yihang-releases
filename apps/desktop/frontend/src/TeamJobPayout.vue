<script setup lang="ts">
import {computed,ref,watch} from 'vue'
import {jobTime,paymentMethods,payoutLabels,yuan,type Job,type JobPayout,type JobRequest,type PaymentMethod} from './teamJobs'

const props=defineProps<{payout:JobPayout;publisher:boolean;actions:Job['actions'];busy:boolean;act:JobRequest;editing:boolean}>()
const emit=defineEmits<{open:[];close:[]}>()
const history=computed(()=>props.payout.history.slice().reverse())
const latest=computed(()=>history.value[0])
const mayRecord=computed(()=>props.publisher&&props.actions.includes('record_payment')&&['pending','disputed'].includes(props.payout.status))
const mayRespond=computed(()=>!props.publisher&&props.payout.status==='recorded'&&latest.value?.status==='recorded')
const mayConfirm=computed(()=>mayRespond.value&&props.actions.includes('confirm_receipt'))
const mayDispute=computed(()=>mayRespond.value&&props.actions.includes('dispute_payment'))
const recordTitle=computed(()=>props.payout.status==='disputed'?'更正登记':'登记付款')
type Mode='record'|'confirm'|'dispute'
const mode=ref<Mode>('record')
const method=ref<PaymentMethod|''>(''),paidAt=ref(''),note=ref(''),reason=ref('')
const checked=ref(false),error=ref(''),sending=ref(false)
const ready=computed(()=>{
  if(mode.value==='record')return mayRecord.value&&method.value&&paidAt.value&&checked.value
  if(mode.value==='confirm')return mayConfirm.value&&checked.value
  return mayDispute.value&&!!reason.value.trim()
})
function begin(next:Mode){
  mode.value=next
  checked.value=false;error.value=''
  emit('open')
}
watch([method,paidAt],()=>{checked.value=false;error.value=''})
// Preserve drafts across unrelated revisions. Never silently confirm a new payment attempt.
watch([()=>props.payout.status,()=>latest.value?.attempt,()=>props.payout.amountFen],()=>{
  method.value='';paidAt.value='';note.value='';reason.value='';error.value=''
  checked.value=false
  if(props.editing)emit('close')
})
async function save(){
  if(!ready.value||props.busy||sending.value)return
  const {amountFen,userId}=props.payout
  error.value='';sending.value=true
  try{
    let success=false
    if(mode.value==='record'&&method.value){
      const paid=new Date(paidAt.value)
      if(!Number.isFinite(paid.getTime())||paid.getTime()>Date.now()){
        error.value='请填写实际付款时间，不能晚于当前时间。'
        return
      }
      success=await props.act('record_payment',{userId,amountFen,method:method.value,paidAt:paid.toISOString(),note:note.value.trim()||undefined})
    }else if(mode.value==='confirm'){
      success=await props.act('confirm_receipt',{attempt:latest.value.attempt,amountFen})
    }else if(mode.value==='dispute'){
      success=await props.act('dispute_payment',{attempt:latest.value.attempt,reason:reason.value.trim()})
    }
    if(success){
      method.value='';paidAt.value='';note.value='';reason.value='';checked.value=false
      emit('close')
    }
  }finally{sending.value=false}
}
</script>
<template>
  <article class="payout" :aria-label="payout.username+' 的收款明细'">
    <div class="job-row">
      <div class="recipient">
        <h3>{{publisher?payout.username:'我的份额'}}</h3>
        <strong class="amount">{{yuan(payout.amountFen)}}</strong>
        <span class="state-pill" :data-state="payout.status==='confirmed'?'accepted':payout.status==='disputed'?'changes_requested':'planning'">{{payoutLabels[payout.status]}}</span>
      </div>
      <button v-if="mayRecord&&!editing" type="button" class="quiet" :disabled="busy" :aria-label="recordTitle+' '+payout.username" @click="begin('record')">{{recordTitle}}</button>
    </div>
    <details v-for="(entry,i) in history" :key="entry.attempt" :open="i===0" class="entry">
      <summary>第 {{entry.attempt}} 次登记 · {{paymentMethods[entry.method]}} · {{payoutLabels[entry.status]}}</summary>
      <div class="dates">
        <span>付款 {{jobTime(entry.paidAt)}}</span>
        <span>登记 {{jobTime(entry.recordedAt)}}</span>
        <span v-if="entry.respondedAt">{{entry.status==='confirmed'?'确认收款':'提出异议'}} {{jobTime(entry.respondedAt)}}</span>
      </div>
      <p v-if="entry.note" class="job-block">付款备注 · {{entry.note}}</p>
      <p v-if="entry.reason" class="job-block reason">异议原因 · {{entry.reason}}</p>
    </details>
    <div v-if="!editing&&(mayConfirm||mayDispute)" class="actions">
      <button v-if="mayConfirm" type="button" class="primary" :disabled="busy" @click="begin('confirm')">确认收款</button>
      <button v-if="mayDispute" type="button" class="quiet" :disabled="busy" @click="begin('dispute')">提出异议</button>
    </div>
    <form v-if="editing" autocomplete="off" @submit.prevent="save">
      <fieldset class="submission-inputs" :disabled="busy||sending">
        <template v-if="mode==='record'">
          <h3>{{recordTitle}} · {{payout.username}} <strong>{{yuan(payout.amountFen)}}</strong></h3>
          <p>{{payout.status==='disputed'?'请先核对异议，避免重复付款。更正后保留原记录，收款人需重新核对。':'请在线下完成全额付款后再登记。'}}平台不会转账。</p>
          <div class="fields">
            <label>付款方式
              <select v-model="method" aria-label="付款方式" required>
                <option value="" disabled>请选择</option>
                <option v-for="(name,key) in paymentMethods" :key="key" :value="key">{{name}}</option>
              </select>
            </label>
            <label>付款时间（本地时间）<input type="datetime-local" v-model="paidAt" required aria-label="付款时间" @keydown.enter.prevent></label>
          </div>
          <label>付款备注（可选）<textarea v-model="note" aria-label="付款备注" placeholder="仅填写本次付款说明，最多 200 字" maxlength="200"/></label>
        </template>
        <template v-else-if="mode==='confirm'">
          <h3>核实第 {{latest.attempt}} 次登记 · <strong>{{yuan(payout.amountFen)}}</strong></h3>
          <p>请核对 {{jobTime(latest.paidAt)}} 的{{paymentMethods[latest.method]}}付款。确认后无法撤销。若未足额收到，请取消并提出异议。</p>
        </template>
        <template v-else>
          <h3>对第 {{latest.attempt}} 次登记提出异议 · <strong>{{yuan(payout.amountFen)}}</strong></h3>
          <p>发布人更正登记后，你才能再次确认收款。</p>
          <label>异议原因<textarea v-model="reason" required aria-label="异议原因" placeholder="如未到账或实收金额不符，最多 500 字" maxlength="500"/></label>
        </template>
        <small v-if="mode!=='confirm'">仅发布人与收款人可见明细。请勿填写卡号、手机号、证件号、验证码等敏感信息。</small>
        <label v-if="mode!=='dispute'" class="checkbox">
          <input type="checkbox" v-model="checked" required>
          {{mode==='record'?'我已在线下支付该金额':'我已核实到账金额'}}
        </label>
        <p v-if="error" role="alert" class="job-error">{{error}}</p>
        <div class="actions">
          <button type="submit" class="primary" :disabled="!ready">{{sending?'正在提交…':mode==='record'?'保存付款登记':mode==='confirm'?'确认已收款':'提交异议'}}</button>
          <button type="button" class="quiet" @click="emit('close')">取消</button>
        </div>
      </fieldset>
    </form>
  </article>
</template>
<style scoped>
.payout{margin-top:15px;padding-top:15px;border-top:1px solid var(--line)}
.recipient,.dates{display:flex;align-items:center;flex-wrap:wrap;gap:7px 13px}
.amount,.payout h3 strong{font-size:21px;color:#155f47;letter-spacing:-.02em;font-variant-numeric:tabular-nums}
.entry{margin:10px 0 0;background:#f8f7fc;border-radius:12px;padding:10px 13px}
.entry summary{font-size:13px}
.entry p{font-size:13px;margin:6px 0 0}
.entry .reason{color:#943514}
.dates{margin-top:7px;font-size:12px;line-height:1.6;color:var(--muted)}
.payout form{background:#f5f0ff;border:1px solid #e4d9fb;border-radius:16px;padding:16px;margin-top:13px}
.fields{display:grid;grid-template-columns:1fr 1fr;gap:12px}
.fields label{margin:0}
.checkbox{cursor:pointer;line-height:1.6}
.checkbox input{accent-color:var(--accent);width:17px;height:17px;flex:none}
.payout .actions{margin:14px 0 0}
@container jobs (max-width:610px){
  .fields{grid-template-columns:minmax(0,1fr)}
  .payout form{padding:13px}
}
</style>
