<script setup lang="ts">
import {computed, ref} from 'vue'
import {isStudentWeb} from './api'
import type {Local,Record} from './model'
import {directoryError,submissionLink} from './submissionLink'
import {checksBorrowSQL,needsEvidence,replayCase,usesMySQL} from './assessment'
import Icon from './Icon.vue'

const draft=defineModel<Local>({required:true})
const props=defineProps<{item:Record;ready:boolean;busy:boolean;outcome:string;github:string;passedCount:number;revising:boolean;error:string}>()
const emit=defineEmits<{save:[];submit:[];inspect:[];local:[];edit:[];clearError:[]}>()
const automatic=computed(()=>props.item.evaluation==='auto')
const rating=computed(()=>props.item.evaluation==='rating')
const checked=computed(()=>needsEvidence(props.item))
const mysql=computed(()=>usesMySQL(props.item))
const verification=computed(()=>mysql.value?(checksBorrowSQL(props.item)?'SQL 静态核验':'GitHub 版本核验'):'隔离复验')
const dynamic=computed(()=>!!replayCase(props.item))
const requiredAI=computed(()=>props.item.aiPolicy==='encouraged')
const link=computed(()=>submissionLink(draft.value.repository,draft.value.commitSha))
const badDir=computed(()=>directoryError(draft.value.directory,!!props.item.directory&&props.item.directory!=='.'))
const missingAI=computed(()=>requiredAI.value&&!draft.value.aiNotes?.trim())
const extra=ref(false)
const touched=ref(false)
const rules=computed(()=>{
  if(mysql.value&&dynamic.value){
    const steps='本机 MySQL 只读验收和'+verification.value+'都通过后，'
    if(rating.value)return steps+'可用已绑定 GitHub 的账号申请专项评级。'
    if(automatic.value)return steps+'得 100 分并通关。'
    return steps+'得功能分 60 分，评审人再评代码质量 20 分、规范 10 分和独立理解 10 分。'
  }
  if(dynamic.value){
    if(rating.value)return '本地验收与 GitHub 固定版本的隔离复验都通过后，可用已绑定 GitHub 的账号申请专项评级。'
    if(automatic.value)return '本地通过后提交 GitHub 链接。系统核对源码并在隔离环境重新验收，全部通过才得 100 分并通关。'
    return '本地通过后提交 GitHub 链接。隔离复验通过得功能分 60 分，评审人再评代码质量 20 分、规范 10 分和独立理解 10 分。'
  }
  if(rating.value)return '版本核验后，使用已绑定 GitHub 的账号申请专项评级。'
  if(automatic.value)return '本地检查全过，且 GitHub 作品与验收版本一致，即可自动通关并得 100 分。'
  if(checked.value)return '本地检查全过且作品核验一致，得功能分 60 分。评审人再评代码质量 20 分、规范 10 分、独立理解 10 分，并决定是否通过。'
  return '本关由评审人评分。功能 60 分、代码质量 20 分、规范 10 分、独立理解 10 分。'
})
const action=computed(()=>props.busy?'正在核验…':draft.value.pending?'重试提交':rating.value?'提交作品':automatic.value?'提交并验收':'提交评审')
const canSend=computed(()=>draft.value.outgoing || (props.ready&&!link.value.error&&!badDir.value&&!missingAI.value))
function changedLink(){
  touched.value=true
  draft.value.commitSha=''
  emit('clearError')
}
</script>

<template>
  <div class="submit-guide">
    <div class="guide-title">
      <h2>{{revising?'提交修改后的作品':rating?'提交评级作品':'提交作业'}}</h2>
      <span v-if="item.xp" class="reward"><Icon name="bolt" :size="16"/>首次通关 +{{item.xp}} XP</span>
    </div>
    <div class="steps" aria-label="作业进度">
      <template v-if="checked">
        <span :class="ready?'done':'active'"><Icon :name="ready?'check':'monitor'" :size="16"/>本地验收 {{passedCount}}/{{item.rule?.cases?.length}}</span>
        <Icon name="chevron" :size="14"/>
      </template>
      <span :class="{active:ready}"><Icon name="code" :size="16"/>提交作品</span><Icon name="chevron" :size="14"/>
      <template v-if="dynamic">
        <span><Icon name="shield" :size="16"/>{{verification}}</span>
        <Icon v-if="!automatic" name="chevron" :size="14"/>
      </template>
      <span v-if="!dynamic||!automatic"><Icon :name="automatic?'shield':'people'" :size="16"/>{{rating?'专项评级':automatic?'自动验收':'人工评分'}}</span>
    </div>
    <p>{{rules}}</p>
  </div>
  <div v-if="!ready&&!draft.outgoing" class="before-check" role="status">
    <span>{{outcome}}</span>
    <button class="text-action" @click="emit('local')">{{isStudentWeb?'查看桌面验收方法':'去本地验收'}}<Icon name="arrow" :size="16"/></button>
  </div>
  <p v-if="draft.outgoing" class="banner">提交结果尚未确认。重试会发送原来那份作品，不会重复计分。</p>
  <fieldset class="submission-inputs" :disabled="busy||Boolean(draft.outgoing)">
    <div class="link-label">
      <label for="work-link">GitHub 作业链接</label>
      <button v-if="!isStudentWeb" class="text-action" @click="emit('inspect')"><Icon name="folder" :size="16"/>从本地 Git 获取</button>
    </div>
    <input id="work-link" v-model.trim="draft.repository" type="url" placeholder="https://github.com/用户名/仓库名/commit/…" autocomplete="off" spellcheck="false"
      aria-describedby="work-link-help work-link-error" :aria-invalid="!!link.error&&!!(draft.repository||touched)"
      @input="changedLink" @change="emit('save')" @blur="touched=true">
    <p id="work-link-help" class="hint">先推送到公开仓库，再打开 Commits，复制本次提交的完整链接。也可粘贴 PR 链接。</p>
    <p v-if="github" role="status" class="hint">{{github}}</p>
    <p id="work-link-error" class="problem" role="status">{{draft.repository||touched?link.error:''}}</p>
    <label v-if="link.bare">完整提交编号（40 位 SHA）<input v-model.trim="draft.commitSha" @input="emit('clearError')" @change="emit('save')" autocomplete="off"></label>
    <label v-if="requiredAI">AI 使用说明（必填）<textarea v-model="draft.aiNotes" placeholder="说明使用方式，或填写未使用 AI" @change="emit('save')"></textarea></label>
    <div class="dir-row"><span>作品目录　<code>{{draft.directory||'仓库根目录'}}</code></span>
      <button class="text-action" :aria-expanded="extra" aria-controls="submit-extra" @click="extra=!extra">{{extra?'收起选项':'更多选项'}}<Icon name="chevron" :size="14"/></button>
    </div>
    <p v-if="badDir" class="problem" role="alert">{{badDir}}请在更多选项中修改。</p>
    <div id="submit-extra" v-show="extra" class="options">
      <label>仓库内目录<input v-model="draft.directory" @input="emit('clearError')" @change="emit('save')"></label>
      <label>完成说明或修改说明（选填）<textarea v-model="draft.notes" @change="emit('save')"></textarea></label>
      <label v-if="!requiredAI">AI 使用说明（选填）<textarea v-model="draft.aiNotes" @change="emit('save')"></textarea></label>
    </div>
  </fieldset>
  <p v-if="error" class="problem" role="alert">{{error}}</p>
  <div class="actions">
    <button class="primary" :disabled="busy||!canSend" @click="emit('submit')">{{action}} <Icon name="arrow" :size="16"/></button>
    <button v-if="draft.outgoing" class="quiet" :disabled="busy" @click="emit('edit')">新建提交请求</button>
    <small v-else>草稿保存在本机</small>
  </div>
</template>

<style scoped>
.guide-title,.link-label,.dir-row,.before-check{display:flex;align-items:center;justify-content:space-between;gap:6px;flex-wrap:wrap}
.guide-title h2{margin:0;font-size:21px}
.reward,.steps,.steps span{display:flex;gap:6px;align-items:center;font-size:13px;font-weight:670}
.reward{color:#865214;background:#fff4d9;padding:5px 11px;border-radius:20px}
.steps{margin:18px 0 10px;flex-wrap:wrap;color:var(--muted)}
.steps span{border-radius:10px;background:#f5f4f9;padding:7px 10px}
.steps .done{background:#e1f6e9;color:#1a6547}
.steps .active{background:#efe9ff;color:#5238ac}
.submit-guide{border-bottom:1px solid var(--line);padding-bottom:3px}
.before-check{margin:12px 0 2px;padding:6px 12px;color:#77401b;background:#fff5e9;border-radius:10px;font-size:14px}
.link-label{margin-top:12px}
.link-label label{font-size:15px}
#work-link{padding:12px;font-size:14px;border-radius:10px}
#work-link[aria-invalid=true]{border-color:#c97660}
p.hint,small,.dir-row{font-size:13px;color:var(--muted)}
p.problem{font-size:14px;color:#a23717;background:#fff2ed;padding:9px 12px;border-radius:10px}
p.problem:empty{display:none}
.text-action{padding:5px 0}
.options{background:#f7f6fc;padding:1px 14px;border-radius:12px}
.options textarea{min-height:68px}
.actions{gap:16px;margin:14px 0 0}
.actions .primary{min-width:152px;min-height:43px;border-radius:12px}
</style>
