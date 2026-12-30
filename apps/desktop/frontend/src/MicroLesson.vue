<script setup lang="ts">
import {computed,nextTick,onBeforeUnmount,onMounted,ref,watch} from 'vue'
import type {MicroAnswer,MicroState} from '../../../../packages/contracts/micro'
import {cloud,desktop,external,isStudentWeb,message,renderMarkdown} from './api'
import {chapters,isMicro,passedVersion,resumeIndex} from './learningRoute'
import type {Me,PracticeResult,Record} from './model'
import Icon from './Icon.vue'
import mascot from './assets/brand.svg'

const props=defineProps<{
  item:Record;me?:Me;nextItem?:Record;stageTasks:Record[];courses:Record[];syncing:boolean;network:string
}>()
const emit=defineEmits<{
  back:[finished?:boolean];answered:[result:PracticeResult];next:[];sync:[];settings:[];offline:[]
}>()
const id=props.item.id
const endpoint='/micro/'+encodeURIComponent(id)
const quiz=computed(()=>props.item.quiz??[])
const position=computed(()=>props.stageTasks.findIndex(t=>t.id===id)+1)
const target=computed(()=>chapters(props.stageTasks).find(group=>group.items.some(t=>t.id===id))?.challenge)
const materials=computed(()=>[...(props.item.markdown||props.item.videos?.length?[props.item]:[]),...props.courses].map(course=>({
  ...course,body:renderMarkdown(course.markdown,course.videos,course.id)
})))
const loading=ref(false),ready=ref(false),checking=ref(false),error=ref(''),linkError=ref('')
const index=ref(0),answer=ref(''),result=ref<PracticeResult>(),reviewing=ref(false)
const current=computed(()=>quiz.value[index.value])
const passed=computed(()=>passedVersion(props.me,props.item))
const offline=computed(()=>!isStudentWeb&&!!props.me?.offline)
const finished=computed(()=>!!(result.value?.correct&&result.value.completed&&index.value===quiz.value.length-1))
const feedback=ref<HTMLElement>(),entry=ref<HTMLInputElement>(),prompt=ref<HTMLHeadingElement>()
let alive=true
onBeforeUnmount(()=>{alive=false})
function practice<T>(value?:MicroAnswer){
  const path=endpoint+(value?'/answer':'')
  const method=value?'POST':'GET'
  return offline.value?desktop<T>('offlineQuiz',{method,path:'/api'+path,value}):cloud<T>(path,method,value)
}
async function load(){
  if(loading.value||!props.me)return
  loading.value=true
  error.value=''
  try{
    const state=await practice<MicroState & {offline?:boolean}>()
    if(!alive)return
    if(state.offline&&!offline.value)emit('offline')
    if(state.taskVersion!==props.item.taskVersion||!quiz.value.length)throw new Error('本关已更新，请同步课程后继续。')
    index.value=resumeIndex(state,quiz.value.length)
    reviewing.value=state.completed&&state.retryIndex===index.value
    ready.value=true
  }catch(e){error.value=message(e)}
  finally{loading.value=false}
}
onMounted(load)
watch(()=>props.item,()=>{if(!ready.value)void load()})
async function check(){
  if(!ready.value||result.value||checking.value||!answer.value.trim()||!props.item.taskVersion)return
  error.value=''
  checking.value=true
  try{
    const payload:MicroAnswer={taskVersion:props.item.taskVersion,questionIndex:index.value,answer:answer.value.trim()}
    const checked=await practice<PracticeResult>(payload)
    if(!alive)return
    result.value=checked
    emit('answered',checked)
    await nextTick()
    feedback.value?.focus({preventScroll:true})
    feedback.value?.scrollIntoView({block:'nearest'})
  }catch(e){error.value=message(e)}
  finally{checking.value=false}
}
async function show(i:number){
  const retry=!!result.value&&!result.value.correct
  if(!retry)reviewing.value=false
  if(!retry||current.value.type!=='fill')answer.value=''
  index.value=i
  result.value=undefined
  await nextTick()
  prompt.value?.scrollIntoView({block:'nearest'})
  if(entry.value){entry.value.focus();if(retry)entry.value.select()}
  else prompt.value?.focus({preventScroll:true})
}
async function open(url:string){
  linkError.value=''
  try{await external(url)}catch(e){linkError.value=message(e)}
}
function follow(event:MouseEvent){
  const link=(event.target as HTMLElement).closest('a')
  if(link?.href.startsWith('https://')){event.preventDefault();void open(link.href)}
}
</script>
<template>
  <article class="micro-lesson">
    <div class="micro-nav">
      <button class="text-action" @click="emit('back',finished)"><Icon name="back" :size="17"/>返回学习地图</button>
      <span v-if="offline" class="tag"><Icon name="folder" :size="14"/>离线练习 · 进度保存在本机</span>
      <span v-else-if="passed" class="tag"><Icon name="check" :size="14"/>已通过 · 复练不重复计分</span>
      <span v-else-if="me?.completion?.some(c=>c.taskId===id)" class="tag">已通旧版 · 不重复计分</span>
      <span v-else class="tag warning"><Icon name="bolt" :size="15"/>首次通过 +{{item.xp??0}} XP</span>
    </div>
    <header class="mission">
      <img :src="mascot" alt="" width="84" height="82">
      <div>
        <div class="eyebrow">第 {{position}} 关 · 即时练习</div>
        <h1>{{item.title}}</h1>
        <p>{{item.goal||item.summary}}</p>
      </div>
    </header>
    <div class="micro-grid" :class="{'quiz-only':!materials.length}">
      <section v-if="materials.length" class="panel study">
        <div class="study-title"><Icon name="layers" :size="18"/>跟着做</div>
        <article v-for="course in materials" :key="course.id">
          <h2>{{course.title}}</h2>
          <div @click="follow" class="markdown" v-html="course.body"></div>
          <button v-for="link in course.resources" :key="link.url" class="text-action" @click="open(link.url)">{{link.title}}</button>
        </article>
        <p v-if="linkError" role="alert">{{linkError}}</p>
        <p v-if="target" class="save-tip"><Icon name="folder" :size="16"/>练习文件留在自己电脑上，到「{{target.title}}」{{target.evaluation==='local'?'用桌面学习器验收。':'再提交作品。'}}</p>
      </section>
      <section class="exercise panel" aria-label="即时练习">
        <div v-if="!me||error" class="banner warning" role="alert">
          {{error||network||'连接后可答题并保存进度。'}}
          <div class="actions">
            <button class="quiet" :disabled="syncing" @click="emit('sync')">{{syncing?'同步中…':me?.modeOffline?'离线设置':'同步课程'}}</button>
            <button v-if="!me" class="text-action" @click="emit('settings')">账号与设置</button>
            <button v-else-if="!ready" class="text-action" :disabled="loading" @click="load">{{offline?'重试':'重新连接'}}</button>
          </div>
        </div>
        <p v-if="loading" role="status">正在读取答题进度…</p>
        <template v-if="ready&&current">
          <div v-if="reviewing" class="retry-tip">
            <span>{{result?.correct?'已纠正这道题':'错题复习'}}</span>
            <button v-if="index>0&&!result" :disabled="checking" class="text-action" @click="show(0)">从头练习</button>
          </div>
          <div class="quiz-top">
            <span>第 {{index+1}} / {{quiz.length}} 题 · {{current.type==='choice'?'单选':'填空'}}</span>
            <div class="stars" aria-hidden="true">
              <Icon v-for="i in quiz.length" :key="i" name="star" :size="21" :class="{lit:i<=index||i===index+1&&result?.correct}"/>
            </div>
          </div>
          <form :key="index" @submit.prevent="check">
            <h2 id="quiz-prompt" tabindex="-1" ref="prompt">{{current.prompt}}</h2>
            <pre v-if="current.snippet"><code>{{current.snippet}}</code></pre>
            <fieldset v-if="current.type==='choice'" :disabled="!!result||checking" aria-labelledby="quiz-prompt">
              <label v-for="(opt,i) in current.options" :key="opt" :class="{chosen:answer===opt}">
                <input v-model="answer" type="radio" name="answer" :value="opt" :aria-label="opt">
                <span aria-hidden="true">{{'ABCDE'[i]}}</span>
                <strong>{{opt}}</strong>
              </label>
            </fieldset>
            <label v-else class="fill">你的答案
              <input ref="entry" type="text" v-model="answer" :disabled="!!result||checking" maxlength="200" autocapitalize="off" autocomplete="off" autocorrect="off" spellcheck="false">
            </label>
            <button v-if="!result" type="submit" class="primary wide" :disabled="checking||!answer.trim()">
              <Icon name="check" :size="19"/>{{checking?'检查中…':'检查答案'}}
            </button>
          </form>
          <section v-if="result" ref="feedback" tabindex="-1" role="status" class="micro-feedback" :data-verdict="result.correct?'correct':'wrong'">
            <h3><Icon :name="finished?'trophy':result.correct?'check':'lightbulb'"/>{{finished?'本关通过！':result.correct?'答对了！':'再想一想'}}</h3>
            <p>{{result.feedback}}</p>
            <template v-if="finished">
              <div class="prize">
                <strong v-if="result.offline"><Icon name="check"/>已存本机 · 联网后确认 XP</strong>
                <strong v-else-if="result.firstCompletion"><Icon name="bolt"/>+{{result.awardedXp}} XP</strong>
                <strong v-else>复练完成 · 不重复计分</strong>
                <div>{{result.practice.today>=3?'每日三关已达成':'每日三关 '+result.practice.today+' / 3'}} · 连续学习 {{result.practice.streak}} 天</div>
              </div>
              <p v-if="nextItem">下一站 · {{isMicro(nextItem)?'小关':'综合关'}}「{{nextItem.title}}」</p>
              <button v-if="nextItem" class="primary wide" @click="emit('next')">继续下一关<Icon name="arrow" :size="17"/></button>
              <button class="text-action wide" @click="show(0)"><Icon name="refresh" :size="15"/>再练一次</button>
            </template>
            <button v-else-if="result.correct" class="primary wide" @click="show(index+1)">下一题<Icon name="arrow" :size="17"/></button>
            <button v-else class="quiet wide" @click="show(index)"><Icon name="refresh" :size="15"/>再试一次</button>
          </section>
          <div v-else class="note">全部答对就过关 · 答错可重试 · 无需提交作品</div>
        </template>
      </section>
    </div>
  </article>
</template>
<style scoped>
.micro-lesson{max-width:1100px;margin:auto;overflow-wrap:anywhere}
.micro-nav,.quiz-top{display:flex;align-items:center;justify-content:space-between;gap:6px;flex-wrap:wrap;color:var(--accent);font-size:13px;font-weight:740}
.micro-nav button{padding-left:0}
.micro-nav .tag{gap:5px;font-size:12px;padding:6px 10px}
.mission{display:flex;position:relative;gap:20px;align-items:center;padding:18px 25px;border-radius:22px;background:linear-gradient(110deg,#e9deff,#f4edff);color:#452b82;margin:10px 0 17px}
.mission img{object-fit:contain;filter:drop-shadow(0 4px 0 #6d49cb29)}
.mission h1{font-size:clamp(22px,3.1vw,32px);letter-spacing:-.03em}
.mission p{font-size:14px;margin-top:4px}
.micro-grid{display:grid;grid-template-columns:minmax(0,1fr) minmax(0,1fr);align-items:start;gap:17px}
.micro-grid.quiz-only{display:block;max-width:630px;margin:auto}
.micro-grid .panel{min-width:0;box-shadow:0 4px 0 #ede8f5}
.study-title,.micro-feedback h3,.prize strong,.save-tip{display:flex;align-items:center;gap:7px}
.study article+article{border-top:1px solid var(--line);margin-top:16px;padding-top:16px}
.study-title{font-size:13px;color:var(--accent);font-weight:760;margin-bottom:9px}
.study .save-tip{font-size:12px;color:#615478;margin:17px 0 0;padding:9px;background:#f6f3fc;border-radius:10px}
.save-tip svg{flex:none}
.study h2,.exercise h2{font-size:18px;line-height:1.5}
.study :deep(code){background:#f0edfa;color:#493a74;border-radius:4px;padding:2px 4px}
.study :deep(pre code){background:none;padding:0}
.study :deep(pre),.exercise pre{background:#f5f3fa;border-radius:10px;font-size:13px;line-height:1.5;color:#3a3250}
.exercise{border-color:#dacdfa}
.retry-tip{display:flex;align-items:center;justify-content:space-between;gap:6px;flex-wrap:wrap;margin-bottom:10px;padding:6px 10px;border-radius:10px;background:#f1ecff;font-size:13px;color:#563897;font-weight:700}
.retry-tip button{min-height:26px;padding:3px 6px}
.exercise h2{margin:12px 0 16px}
.stars{display:flex;gap:3px;color:#d5cde6}
.stars .lit{color:#ca850d;fill:#ffda66;animation:hop .4s ease-out}
.exercise fieldset{min-width:0;margin:0 0 16px;padding:0;border:0;display:grid;gap:10px}
.exercise fieldset label{display:flex;gap:11px;align-items:center;position:relative;border:2px solid #eae6f2;border-radius:13px;padding:10px;margin:0;cursor:pointer;box-shadow:0 2px 0 #eae6f2;font-size:14px}
.exercise fieldset:disabled label{cursor:default}
.exercise fieldset:not(:disabled) label:hover{border-color:#cec0f7}
.exercise fieldset label.chosen{background:#f6f1ff;border-color:#8964df;color:#5136aa;box-shadow:0 2px 0 #8964df}
.exercise fieldset label:focus-within{outline:3px solid #bcacf0;outline-offset:3px}
.exercise fieldset input{position:absolute;opacity:0;inset:0;margin:0;height:100%;cursor:inherit}
.exercise fieldset span{display:grid;place-items:center;flex:none;color:#5f5376;background:#f2eef9;border-radius:8px;width:27px;height:27px}
.exercise fieldset strong{white-space:pre-wrap;min-width:0}
.exercise fieldset .chosen span{background:#7651d1;color:white}
.fill input{border:2px solid #ddd4f3;padding:11px;font-size:16px;font-weight:580}
.exercise .primary{border-radius:12px;min-height:43px;font-size:15px}
.micro-feedback{border-radius:15px;padding:16px;background:#e7f9ef;color:#185d47;outline:none;animation:arrive .22s ease-out;scroll-margin-bottom:15px}
.micro-feedback[data-verdict=wrong]{background:#fff4de;color:#824509}
.micro-feedback h3{margin:0}
.micro-feedback p{color:inherit;margin:6px 0 12px;white-space:pre-wrap}
.micro-feedback .primary{background:#167a56;border-color:#146c4d;box-shadow:0 3px 0 #10553d}
.micro-feedback .primary:hover{background:#136a4b}
.micro-feedback .text-action{color:inherit;margin-top:8px}
.prize{display:flex;gap:8px;align-items:center;flex-wrap:wrap;font-size:12px;margin:12px 0 16px;font-weight:690}
.prize strong{font-size:15px;background:#fff2bd;color:#774308;border-radius:25px;box-shadow:0 3px 0 #edbe63;padding:6px 10px;animation:hop .48s ease-out}
.note{color:var(--muted);font-size:12px;margin:14px 0 0;text-align:center;line-height:1.5}
@keyframes hop{40%{transform:scale(1.13) translateY(-3px)}}
@keyframes arrive{from{transform:translateY(6px)}}
@media(max-width:880px){
  .micro-grid{grid-template-columns:minmax(0,1fr)}
  .mission{gap:12px;padding:14px}
  .mission img{width:62px;height:auto}
}
@media(max-width:500px){
  .mission img{display:none}
  .micro-grid .panel{padding:14px}
  .stars{gap:0}
  .stars svg{width:17px}
  .study h2,.exercise h2{font-size:16px}
}
</style>
