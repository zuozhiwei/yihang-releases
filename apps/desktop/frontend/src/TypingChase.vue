<script setup lang="ts">
import {computed,nextTick,onMounted,onUnmounted,ref,shallowRef,watch} from 'vue'
import type {TypingBoard,TypingDeck,TypingFinish,TypingResult,TypingRound,TypingScore} from '../../../../packages/contracts/typing'
import type {Me} from './model'
import {cloud,desktop,isStudentWeb,message} from './api'
import {freeResult,freeRound} from './offlineTyping'
import Icon from './Icon.vue'
import TypingStreet from './TypingStreet.vue'
import TypingGears from './TypingGears.vue'
import {difficulties,gears,levelAt,TypingDrive,windowMs,type Difficulty} from './typingDrive'

const props=defineProps<{me?:Me}>()
const decks={cet4:'四级词表',code:'编程词汇'}
const kinds={new:'新词',review:'到期复习',practice:'自由练习'}
const examples:Record<TypingDeck,Term>={
  cet4:{word:'a',meaning:'art. 一个，一位'},
  code:{word:'return',meaning:'从函数返回'},
}
const deck=ref<TypingDeck>('cet4')
const path=computed(()=>'/typing/'+deck.value)
const offline=computed(()=>!isStudentWeb&&!!props.me?.offline)
const bestKey=computed(()=>'typing/offline/'+deck.value)
const credits=ref('')
async function localBoard():Promise<TypingBoard>{
  const best=await desktop<TypingScore|null>('read',{key:bestKey.value})
  if(!credits.value)credits.value=(await import('../../../server/typing/ECDICT-LICENSE.txt?raw')).default
  return {leaders:[],best:best??undefined}
}
async function localRound():Promise<TypingRound>{
  const terms=deck.value==='cet4'?await import('../../../server/typing/cet4.txt?raw'):await import('../../../server/typing/code.txt?raw')
  return freeRound(deck.value,terms.default)
}
async function localResult(payload:TypingFinish):Promise<TypingResult>{
  const result=freeResult(payload,board.value?.best)
  if(result.newBest)await desktop('save',{key:bestKey.value,value:result.best})
  return result
}
const board=ref<TypingBoard>()
const study=computed(()=>board.value?.study)
const nextReview=computed(()=>{
  const at=study.value?.nextReviewAt
  return at?new Date(at).toLocaleString('zh-CN',{month:'short',day:'numeric',hour:'2-digit',minute:'2-digit',hour12:false}):''
})
const loading=ref(false), boardError=ref('')
let request=0
async function getBoard(){
  const token=++request
  loading.value=true
  boardError.value=''
  try{
    const data=offline.value?await localBoard():await cloud<TypingBoard>(path.value)
    if(token===request)board.value=data
  }catch(e){
    if(token===request)boardError.value=message(e)
  }finally{
    if(token===request)loading.value=false
  }
}
onMounted(getBoard)

type Phase='ready'|'countdown'|'starting'|'playing'|'saving'|'finished'
type Term=TypingRound['words'][number]
const phase=ref<Phase>('ready')
const playing=computed(()=>phase.value==='playing')
const finished=computed(()=>phase.value==='finished'||phase.value==='saving')
const busy=computed(()=>!['ready','finished'].includes(phase.value))
const round=shallowRef<TypingRound>(),result=ref<TypingResult>()
const seconds=ref(60),elapsed=ref(0),countdown=ref(3)
const correct=ref(0),errors=ref(0),words=ref(0),index=ref(0)
const difficulty=ref<Difficulty>('easy')
const drive=ref(new TypingDrive(difficulty.value))
const gap=computed(()=>Math.ceil(drive.value.gap))
const shownWpm=computed(()=>finished.value?drive.value.peakWpm:drive.value.wpm)
const level=computed(()=>levelAt(shownWpm.value))
const miss=ref(''),hint=ref(''),problem=ref(''),focused=ref(false)
const input=ref<HTMLInputElement>(),exitDialog=ref<HTMLDialogElement>()
const mistakes=ref(new Map<string,Term>())
const missed=new Set<number>()
const current=computed(()=>round.value?.words[words.value]??study.value?.preview??examples[deck.value])
// The cursor counts letters. A hyphen, space or apostrophe stays visible but needs no keystroke.
const positions=computed(()=>Array.from(current.value.word, (c,i)=>/[a-z]/i.test(c)?i:-1).filter(i=>i>=0))
const cursor=computed(()=>positions.value[index.value])
const summary=computed(()=>{
  const done=round.value?.words.slice(0,words.value)??[]
  const fresh=done.filter(w=>w.kind==='new').length,review=done.filter(w=>w.kind==='review').length
  return {fresh,review,extra:done.length-fresh-review,retry:done.filter((_,i)=>missed.has(i)).length}
})
const progress=computed(()=>{
  const saved=study.value
  if(!saved||!playing.value)return saved
  return {...saved,seen:Math.min(saved.total,saved.seen+summary.value.fresh),due:Math.max(0,saved.due-summary.value.review)}
})
const attempts=computed(()=>correct.value+errors.value)
const exhausted=computed(()=>attempts.value>=1200 || (round.value&&words.value>=round.value.words.length))
const score=computed(()=>result.value?.score.points??(correct.value+words.value*5))
const accuracy=computed(()=>result.value?.score.accuracy??(attempts.value?correct.value*100/attempts.value:0))
const speed=computed(()=>result.value?.score.wpm??(correct.value*12/Math.max(1,elapsed.value)))
let tick:number|undefined
let deadline=0, disposed=false, frame=0

// Update the preview when a review becomes due while this page sits idle.
watch([()=>study.value?.nextReviewAt,busy],([at,active],_,onCleanup)=>{
  if(active||!at||study.value?.due)return
  const timer=window.setTimeout(getBoard,Math.min(2_147_483_647,Math.max(500,at-Date.now()+300)))
  onCleanup(()=>window.clearTimeout(timer))
})

function reset(){
  window.clearInterval(tick)
  phase.value='ready'
  round.value=undefined
  cancelAnimationFrame(frame)
  drive.value=new TypingDrive(difficulty.value)
  result.value=undefined
  correct.value=errors.value=words.value=index.value=0
  hint.value=miss.value=problem.value=''
  focused.value=false
  mistakes.value.clear()
  missed.clear()
  input.value?.blur()
  elapsed.value=0
  seconds.value=60
  countdown.value=3
}
function switchDeck(key:TypingDeck){
  if(busy.value||deck.value===key)return
  reset()
  deck.value=key
  board.value=undefined
  void getBoard()
}
function prepare(){
  if(busy.value)return
  reset()
  phase.value='countdown'
  // Keep a real input mounted so tapping Start can also summon a mobile keyboard.
  input.value?.focus()
  tick=window.setInterval(()=>{
    if(--countdown.value===0){
      window.clearInterval(tick)
      void start()
    }
  },1000)
}
async function start(){
  phase.value='starting'
  try{
    const data=offline.value?await localRound():await cloud<TypingRound>(path.value+'/start','POST',deck.value==='cet4'?{study:true}:{})
    if(disposed)return
    if(!data.words.length)throw new Error('词库为空，请换个词库再试。')
    round.value=data
    drive.value=new TypingDrive(difficulty.value)
    phase.value='playing'
    deadline=performance.now()+60000
    tick=window.setInterval(updateClock,100)
    frame=requestAnimationFrame(animate)
    await nextTick()
    input.value?.focus()
  }catch(e){
    reset()
    problem.value=message(e)
  }
}
function selectDifficulty(choice:Difficulty){
  if(busy.value)return
  difficulty.value=choice
  if(!finished.value)drive.value=new TypingDrive(choice)
}
function raceTime(){return Math.min(60000,60000-(deadline-performance.now()))}
function animate(){
  if(!playing.value||disposed)return
  drive.value.update(raceTime())
  frame=requestAnimationFrame(animate)
}
// Keep the deadline independent of animation frames, including background tabs.
function updateClock(){
  if(!playing.value)return
  elapsed.value=raceTime()/1000
  drive.value.update(elapsed.value*1000)
  seconds.value=Math.ceil(60-elapsed.value)
  if(!seconds.value){
    window.clearInterval(tick)
    exitDialog.value?.close()
    void finish()
  }
}
async function finish(){
  if(!round.value||phase.value==='saving')return
  phase.value='saving'
  cancelAnimationFrame(frame)
  input.value?.blur()
  problem.value=''
  const payload:TypingFinish={id:round.value.id,correct:correct.value,errors:errors.value,words:words.value}
  if(deck.value==='cet4')payload.missed=[...missed]
  try{
    const data=round.value.id==='offline'?await localResult(payload):await cloud<TypingResult>(path.value+'/finish','POST',payload)
    ++request // A slow leaderboard response must never replace the newer result.
    loading.value=false
    boardError.value=''
    result.value=data
    board.value=data
  }catch(e){
    problem.value=message(e)
  }finally{
    phase.value='finished'
  }
}
onUnmounted(()=>{
  disposed=true
  cancelAnimationFrame(frame)
  window.clearInterval(tick)
})

function enterLetter(key:string){
  updateClock()
  if(!playing.value||!focused.value||exhausted.value)return
  if(/^[ .’'-]$/.test(key))return
  if(!/^[a-z]$/i.test(key)){
    hint.value='请切换到英文输入法，逐个敲字母。'
    return
  }
  hint.value=''
  const term=current.value
  if(key.toLowerCase()!==term.word[cursor.value].toLowerCase()){
    miss.value=key
    errors.value++
    missed.add(words.value)
    mistakes.value.set(term.word,term)
    return
  }
  miss.value=''
  drive.value.hit(elapsed.value*1000,index.value+1===positions.value.length)
  correct.value++
  if(++index.value===positions.value.length){
    words.value++
    index.value=0
  }
}
// A hardware keyboard uses keydown. Mobile keyboards that omit it use input.
// The input never keeps raw text. A whole pasted word cannot advance progress.
function handleKey(event:KeyboardEvent){
  if(event.ctrlKey||event.altKey||event.metaKey||event.isComposing||event.key.length!==1)return
  event.preventDefault()
  if(!event.repeat&&event.key!==' ')enterLetter(event.key)
}
function handleInput(event:Event){
  const el=event.target as HTMLInputElement
  const e=event as InputEvent
  el.value=''
  if(e.inputType==='insertText'&&!e.isComposing&&e.data?.length===1){
    if(e.data!==' ')enterLetter(e.data)
  }else if(playing.value&&!e.inputType?.startsWith('delete')){
    hint.value='请使用英文键盘，逐个敲字母。'
  }
}
function resume(){
  exitDialog.value?.close()
  input.value?.focus()
}
</script>

<template>
<section class="typing-chase" aria-label="打字追捕">
  <header class="chase-title">
    <div>
      <h1>打字追捕</h1>
      <p>浣熊一直在跑！打对字母加速，从后面追上它。</p>
    </div>
    <div class="decks" role="group" aria-label="选择词库">
      <button v-for="(title,key) in decks" :key="key" :aria-pressed="key===deck" :disabled="busy" @click="switchDeck(key)">
        <Icon :name="key==='code'?'code':'file'" :size="17"/>{{title}}
      </button>
    </div>
  </header>

  <div class="chase-grid">
    <div>
      <div class="arena">
        <div class="difficulty" role="group" aria-label="追捕难度">
          <span>{{finished?'下局难度':'浣熊速度'}}</span>
          <button v-for="(mode,key) in difficulties" :key="key" :disabled="busy"
            :aria-pressed="difficulty===key" @click="selectDifficulty(key)">
            <span class="bars" aria-hidden="true"><i/><i/><i/></span>
            {{mode.label}} <small>{{mode.speed}} 米/秒</small>
          </button>
        </div>
        <TypingStreet :running="playing" :seconds="seconds" :drive="drive" :difficulty="difficulty" :gear="gears[level].id" :errors="errors"/>
        <TypingGears :level="level" :wpm="shownWpm" :finished="finished"/>
        <div class="stats">
          <div><span>本局均速</span><strong>{{speed.toFixed(1)}}<small> WPM</small></strong></div>
          <div><span>准确率</span><strong>{{attempts?accuracy.toFixed(1)+'%':'—'}}</strong></div>
          <div><span>本局得分</span><strong>{{score}}</strong></div>
        </div>

        <div class="typing-box">
          <input ref="input" type="text" class="capture" :class="{live:playing}"
            aria-label="打字输入" :aria-describedby="playing?'typing-prompt':undefined"
            :tabindex="playing?0:-1" autocomplete="off" autocorrect="off" autocapitalize="off" :spellcheck="false" lang="en"
            @paste.prevent="hint='逐个按键才能推进，试着自己拼出单词。'" @drop.prevent @keydown="handleKey" @input="handleInput"
            @focus="focused=true" @blur="focused=false" @keydown.esc="playing&&exitDialog?.showModal()"/>

          <div v-if="finished" class="recap" data-typing-result role="status">
            <h2 v-if="phase==='saving'">正在保存成绩…</h2>
            <h2 v-else-if="result?.newBest"><Icon name="trophy" :size="24"/> 刷新个人最佳！</h2>
            <h2 v-else>{{correct?'追捕结束！':'热身完毕，再来试试？'}}</h2>
            <p>完成 {{words}} 词 · 敲对 {{correct}} 个字母 · 错 {{errors}} 次</p>
            <p v-if="correct">{{difficulties[drive.difficulty].label}} · 抓获 {{drive.catches}} 次 · 最高档 {{gears[level].label}}</p>
            <p v-if="result?.study&&words" class="study-recap">
              新词 {{summary.fresh}} 个 · 复习 {{summary.review}} 个
              <template v-if="summary.extra"> · 自由练习 {{summary.extra}} 个</template>
              <template v-if="summary.retry"> · {{summary.retry}} 个错词将在 10 分钟后到期</template>
            </p>
            <p v-if="result?.score.rank" class="my-rank">{{decks[deck]}} · 第 {{result.score.rank}} 名</p>
          </div>

          <div v-else-if="phase==='countdown'||phase==='starting'" role="status">
            <strong class="count" :key="countdown">{{countdown||'出发！'}}</strong>
            <p>切换到英文输入法，看到单词就开打。</p>
          </div>

          <div v-else-if="exhausted" role="status">本局已打满，倒计时结束后保存成绩。</div>

          <div v-else id="typing-prompt" class="prompt" :class="{paused:playing&&!focused}">
            <p class="step">
              <b v-if="current.kind" :class="current.kind" :data-study-kind="current.kind">{{kinds[current.kind]}} · 第 {{current.position}} 词</b>
              <template v-if="playing">浣熊在前方 {{gap}} 米</template>
              <template v-else>{{current.kind?'本局首词':'试读单词'}}</template>
            </p>
            <div class="term" :style="{'--letters':Math.max(7,current.word.length)}" :data-typing-word="playing?current.word:undefined" lang="en">
              <span v-for="(c,i) in current.word" :key="i" :class="{hit:i<cursor,here:playing&&i===cursor,wrong:i===cursor&&miss}">{{c}}</span>
            </div>
            <p class="meaning">{{current.meaning}}</p>
            <p v-if="playing" class="guidance" :class="{error:miss||hint}" role="status">
              <template v-if="!focused">点击单词继续打字，倒计时仍在进行</template>
              <template v-else-if="hint">{{hint}}</template>
              <template v-else-if="miss">敲成了 {{miss}}，直接重敲 {{current.word[cursor]}} 就好</template>
              <template v-else>跟着下划线打字，空格和标点自动跳过</template>
            </p>
          </div>
        </div>

        <div class="controls">
          <p v-if="problem" class="error" role="alert">{{problem}}<template v-if="!offline&&phase==='finished'"> 可刷新排行榜确认个人最佳。</template></p>
          <template v-if="!busy">
            <button v-if="phase==='finished'&&problem" class="quiet" @click="finish">重试保存</button>
            <button class="primary" @click="prepare">{{phase==='finished'?'再来一局':'开始追捕'}}<Icon name="arrow" :size="18"/></button>
          </template>
          <button v-else-if="playing" class="leave" @click="exitDialog?.showModal()">放弃本局</button>
          <button v-else-if="phase==='countdown'" class="leave" @click="reset">取消倒计时</button>
        </div>
      </div>

      <div v-if="finished&&mistakes.size" class="review-words">
        <h3>本局易错词 · {{mistakes.size}}</h3>
        <p v-for="item in mistakes.values()" :key="item.word"><strong lang="en">{{item.word}}</strong> {{item.meaning}}</p>
      </div>

      <div class="rules">
        <p>每局 60 秒，浣熊先跑 40 米。追上才算抓获，下一只会在前方 40 米处出现。</p>
        <p>换词时小警犬会滑行 0.8 秒，接着打就能续上。打错直接重敲，大小写都可以。</p>
        <p>最近 {{windowMs/1000}} 秒的速度决定车型。每 5 个正确字母折算 1 个标准词，速度榜看整局均速。</p>
        <p>正确字母 +1 分，拼完一词额外 +5 分。分数独立，不影响关卡或 XP。</p>
      </div>
    </div>

    <aside data-typing-board>
      <div v-if="progress" class="study" data-typing-study>
        <div class="study-title"><h3>四级进度</h3><b :class="{due:progress.due}">待复习 {{progress.due}}</b></div>
        <p>已练 <strong>{{progress.seen.toLocaleString('zh-CN')}}</strong> / {{progress.total.toLocaleString('zh-CN')}} 词</p>
        <progress :max="progress.total" :value="progress.seen" aria-label="四级词表进度"></progress>
        <template v-if="playing">
          <p>本局已完成 <b>{{words}}</b> 词，含复习 {{summary.review}} 词</p>
          <p>计时结束后保存进度</p>
        </template>
        <template v-else>
          <p v-if="progress.nextWord">下一个新词 <b lang="en">{{progress.nextWord}}</b></p>
          <p v-else>已练完整本词表，可以自由练习啦！</p>
          <p v-if="progress.due">下局先复习{{progress.nextWord?'，再穿插新词':''}}</p>
          <p v-else-if="nextReview">下次复习 {{nextReview}}</p>
          <p v-else>按 A–Z 学新词，每局结束保存进度</p>
        </template>
        <details>
          <summary>怎么安排复习？</summary>
          每局结束时保存拼完的词。出错后隔 10 分钟复习，连续拼对后依次间隔 1、2、4、7、15、30 天。到期时，每复习 1 词穿插 2 个新词。
        </details>
      </div>
      <div class="personal">
        <h3><Icon name="medal" :size="20"/>{{offline?'本机最佳':'个人最佳'}}</h3>
        <p><strong>{{board?.best?.wpm.toFixed(1)??'—'}}</strong> WPM</p>
        <small v-if="board?.best">{{board.best.accuracy.toFixed(1)}}% 准确率 · {{board.best.points}} 分 <template v-if="board.best.rank">· 第 {{board.best.rank}} 名</template></small>
        <small v-else>{{loading?'读取中…':boardError?'暂时无法读取':'完成一局，留下你的纪录'}}</small>
      </div>
      <div v-if="offline" class="study">
        <h3>离线自由练习</h3>
        <p>每局从{{decks[deck]}}随机抽词，结束后可以查看本局易错词。本机最佳分开记录，不参与排行榜，也不改变四级复习计划。</p>
        <p v-if="boardError" class="error" role="alert">{{boardError}}</p>
        <details v-if="credits&&deck==='cet4'"><summary>四级释义来源与许可</summary><div class="credits">ECDICT · {{credits}}</div></details>
      </div>
      <div v-else class="ranking">
        <header>
          <h2><Icon name="trophy" :size="19"/> 打字速度榜</h2>
          <button title="刷新排行榜" aria-label="刷新排行榜" @click="getBoard" :disabled="loading||phase==='saving'"><Icon name="refresh" :size="16"/></button>
        </header>
        <p class="ranking-hint">{{decks[deck]}}前十 · 同速看准确率</p>
        <p v-if="boardError" class="error" role="alert">{{boardError}}</p>
        <ol v-else-if="board?.leaders.length">
          <li v-for="entry in board.leaders" :key="entry.rank" :class="{mine:entry.mine}">
            <span>{{entry.rank}}</span>
            <div><strong>{{entry.name}}{{entry.mine?'（我）':''}}</strong><small>准确率 {{entry.accuracy.toFixed(1)}}%</small></div>
            <b>{{entry.wpm.toFixed(1)}} <small>WPM</small></b>
          </li>
        </ol>
        <div v-else class="unclaimed">
          <Icon name="flag" :size="27"/>
          <p>{{loading?'读取中…':'还没有学生上榜'}}</p>
        </div>
        <small v-if="props.me?.role!=='student'">{{props.me?.role==='guest'?'游客只记个人最佳，注册为学生后可上榜。':'只有学生账号参与排名。'}}</small>
      </div>
    </aside>
  </div>
  <dialog ref="exitDialog" aria-labelledby="typing-exit" @cancel.prevent="resume">
    <h2 id="typing-exit">放弃本局？</h2>
    <p>本局成绩将不计入纪录。倒计时仍在进行。</p>
    <div class="actions">
      <button class="primary" @click="resume">继续追捕</button>
      <button class="quiet" @click="exitDialog?.close();reset()">确认放弃</button>
    </div>
  </dialog>
</section>
</template>
<style scoped>
.typing-chase{container:chase / inline-size;max-width:1150px;margin:auto;--ink:#272141;--soft:#665f79;color:var(--ink);font-variant-numeric:tabular-nums;overflow-wrap:anywhere}
.chase-title{display:flex;flex-wrap:wrap;gap:12px;align-items:center;justify-content:space-between;margin:0 0 20px}
.chase-title h1{font-size:clamp(27px,3.4cqi,40px);letter-spacing:-.035em}
.chase-title p{font-size:14px;margin-top:6px;color:var(--soft)}
.decks{display:flex;padding:4px;border:1px solid #e3dced;background:#eeeaf5;border-radius:14px}
.decks button{border-radius:10px;display:flex;gap:6px;align-items:center;justify-content:center;padding:10px 15px;font-weight:680;font-size:14px;color:#615974}
.decks button:hover:not(:disabled){color:var(--accent)}
.decks button[aria-pressed=true]{color:var(--accent);background:#fff;box-shadow:0 2px 5px #44377a1c;opacity:1}
.chase-grid{display:grid;gap:22px;grid-template-columns:minmax(0,1fr) clamp(264px,27cqi,298px);align-items:start}
.arena,.ranking,.review-words,.study{background:white;border-radius:22px;border:1px solid #e7e0ef;box-shadow:0 3px 0 #efeaf4}
.arena{container:game / inline-size;overflow:hidden;text-align:center}
.difficulty{display:flex;gap:5px;align-items:center;justify-content:center;padding:8px 12px;color:var(--soft);font-size:13px;font-weight:650}
.difficulty>span{margin-right:8px;white-space:nowrap}
.difficulty button{display:flex;flex:1;max-width:29%;align-items:center;gap:7px;justify-content:center;padding:7px 4px;border:1px solid transparent;border-radius:10px;font:inherit;color:inherit;white-space:nowrap}
.difficulty button[aria-pressed=true]{background:#f1ebff;color:#5833bd;border-color:#cfbff8;opacity:1}
.difficulty button:hover:not(:disabled){background:#f5f2fd}
.difficulty button:disabled:not([aria-pressed=true]){opacity:.72}
.difficulty small{font-size:12px;font-weight:510}
.bars{display:flex;align-items:end;gap:2px;color:#109b71}
.bars i{width:3px;height:6px;border-radius:2px;background:currentColor}
.bars i:nth-child(2){height:10px}
.bars i:nth-child(3){height:14px}
.difficulty button:nth-of-type(2) .bars{color:#d48510}
.difficulty button:nth-of-type(3) .bars{color:#e45351}
.difficulty button:first-of-type .bars i:not(:first-child),.difficulty button:nth-of-type(2) .bars i:last-child{background:#d8d5df}
@container game (max-width:520px){
  .difficulty{gap:4px;padding:7px}
  .difficulty>span{display:none}
  .difficulty button{max-width:none;gap:5px;flex-wrap:wrap;padding:4px;line-height:1.1}
  .difficulty small{font-size:11px}
}
@container game (max-width:405px){.difficulty small{width:100%}}
.stats{display:flex;justify-content:center;align-items:center;border-bottom:1px solid #eeebf4;padding:9px 0}
.stats>div{display:flex;align-items:baseline;justify-content:center;gap:9px;flex:1}
@container game (max-width:555px){.stats>div{display:grid;gap:1px}}
.stats>div+div{border-left:1px solid #efebf5}
.stats span{font-size:12px;color:var(--soft);font-weight:590}
.stats strong{font-size:clamp(18px,3.3cqi,24px)}
.stats div:first-child strong,.recap h2{color:var(--accent)}
.stats small{font-size:12px}
.typing-box{position:relative;padding:13px 12px 10px;display:grid;place-items:center;min-height:128px}
input.capture{position:absolute;inset:0;height:100%;z-index:-1;opacity:0;pointer-events:none;outline:none;font-size:16px}
input.capture.live{pointer-events:auto;z-index:1;cursor:text}
.prompt{width:100%}
.step,.guidance{font-size:13px;color:var(--soft)}
.step b,.study-title b{display:inline-block;padding:3px 9px;border-radius:8px;font-size:12px;background:#e8f8f1;color:#067358}
.step b{margin-right:9px}
.step .review,.study-title .due{color:#994408;background:#fff1d5}
.term{display:flex;align-items:center;justify-content:center;user-select:none;margin:9px auto;font:bold min(48px,10cqi,calc(105cqi / var(--letters))) / 1.25 ui-monospace,Menlo,Consolas,monospace}
.term span{display:block;min-width:.79em;border-radius:8px;white-space:pre}
.term .hit{color:#06815e}
.term .here{color:#5431c6;background:#f0ebff;box-shadow:inset 0 -4px #8152e7}
.term .wrong{color:#b52a43;background:#ffe9e5;box-shadow:inset 0 -4px #ee5c58}
.meaning,.typing-box p:not(.guidance,.step){color:#514b62;font-size:15px}
.guidance{margin:12px auto 0;border-radius:9px;min-height:24px}
.paused .guidance{color:var(--accent);font-weight:bold}
.count,.recap h2{display:flex;align-items:center;justify-content:center;gap:8px}
.count{font-size:48px;color:var(--accent);animation:pop .34s}
@keyframes pop{from{transform:scale(.8)}}
.recap p{margin-top:7px}
.controls{display:flex;gap:12px;justify-content:center;align-items:center;flex-wrap:wrap;min-height:60px;padding:2px 12px 21px}
.controls .primary{font-size:16px;min-width:min(200px,100%);padding:10px 20px;min-height:46px;border-radius:13px}
.controls .primary:active{transform:translateY(2px);box-shadow:0 1px #443093}
.leave{color:var(--soft);font-size:13px;text-decoration:underline;text-underline-offset:3px;padding:8px}
.error{font-size:13px;color:#b82a46;flex-basis:100%}
.rules{font-size:13px;color:var(--soft);padding:15px 2px}
.review-words{margin-top:16px;padding:18px}
.review-words p{display:flex;flex-wrap:wrap;gap:0 15px;border-top:1px dashed #ece4f0;margin-top:7px;padding-top:7px;color:var(--soft);font-size:14px}
.review-words strong{min-width:30%;color:var(--ink);font-family:ui-monospace,Menlo,monospace}
aside{display:grid;gap:16px;align-items:start}
.study{padding:17px 19px;color:var(--soft);font-size:13px}
.study-title{display:flex;justify-content:space-between;align-items:center;margin-bottom:7px}
.study-title h3,.study p b{color:var(--ink);font-size:16px}
.study p b{margin-left:5px}
.study p strong{color:var(--accent);font-size:22px}
.study p+p{margin-top:4px}
.study progress{display:block;margin:5px 0 10px;appearance:none;width:100%;height:8px;border:0;border-radius:6px;overflow:hidden;background:#eee9f8}
.study progress::-webkit-progress-bar{background:#eee9f8}
.study progress::-webkit-progress-value{background:#7652e6;border-radius:6px}
.study progress::-moz-progress-bar{background:#7652e6;border-radius:6px}
.study details{margin-top:8px;line-height:1.6}
.credits{white-space:pre-wrap;font-size:12px}
.study summary{cursor:pointer;font-weight:650;color:var(--accent)}
.study details[open] summary{margin-bottom:4px}
.personal{position:relative;isolation:isolate;padding:21px;color:white;background:linear-gradient(112deg,#49319c,#7350d7);border-radius:20px;box-shadow:0 3px #ded4f7;overflow:hidden}
.personal:after,.personal:before{content:"";position:absolute;transform:rotate(27deg);top:-30%;height:130%;width:13%;background:#ffffff0d;right:8%;z-index:-1}
.personal:before{right:25%;width:6%}
.personal h3,.ranking h2,.ranking header{display:flex;align-items:center;gap:7px}
.personal h3{font-size:15px}
.personal h3 svg{color:#ffe36e}
.personal p{font-weight:740;font-size:15px}
.personal strong{font-size:35px}
.personal small{display:block;color:#f1eaff;font-size:12px}
.ranking{padding:16px 18px 18px}
.ranking header{justify-content:space-between}
.ranking h2{font-size:17px}
.ranking h2 svg{color:#bd7600}
.ranking button{display:grid;place-items:center;color:var(--soft);width:32px;height:32px;border-radius:50%}
.ranking button:hover{color:var(--accent);background:#f4eeff}
.ranking-hint,.ranking small,.unclaimed{color:var(--soft);font-size:12px}
.ranking>small{display:block;padding-top:10px;border-top:1px solid #f1eef6;line-height:1.6}
.unclaimed{text-align:center;padding:34px 8px}
.unclaimed svg{color:#9271da;margin-bottom:5px}
.unclaimed p{font-size:14px}
ol{list-style:none;margin:10px 0 0;padding:0}
li{display:grid;grid-template-columns:24px 1fr auto;gap:9px;align-items:center;padding:10px 0;font-size:13px;border-top:1px solid #f1eef6}
li>span{font-size:12px;display:grid;place-items:center;width:24px;height:24px;border-radius:8px;font-weight:720;color:#746882}
li:first-child>span{background:#ffe095;color:#7c4507}
li:nth-child(2)>span{background:#e3e9fb;color:#44577b}
li:nth-child(3)>span{background:#ffdfc6;color:#9a4c2d}
li strong{display:block}
li b{font-size:15px}
li b small{font-size:10px}
li.mine{color:var(--accent);background:#f6f2ff}
dialog{max-width:min(92%,400px);border-radius:20px;border:0;padding:24px;color:inherit}
dialog::backdrop{background:#2a1d4755}
dialog p{font-size:14px;color:var(--soft);margin:12px 0}
@media (max-height:920px) and (min-width:800px){
  .difficulty{padding-block:5px}
  .chase-title{margin-bottom:12px}
  .chase-title h1{font-size:28px}
  .stats{padding:8px 0}
  .typing-box{padding:9px 12px;min-height:116px}
  .term{margin:5px auto}
  .controls{padding-bottom:13px}
  .guidance{margin-top:6px}
}
@container chase (max-width:834px){
  .chase-grid{grid-template-columns:minmax(0,1fr);gap:4px}
  aside{grid-template-columns:220px 1fr}
  .study{grid-column:1/-1}
  .decks button{font-size:13px;padding:8px 10px}
  .chase-title{margin-bottom:14px}
}
@container chase (max-width:560px){
  aside{grid-template-columns:minmax(0,1fr)}
  .chase-title p{font-size:13px}
  .decks{width:100%}
  .decks button{flex:1;white-space:nowrap}
  .controls{padding-bottom:16px}
  .stats{padding:7px 0}
  .stats small{font-size:10px}
  .typing-box{padding-top:10px;min-height:108px}
  .term{margin:5px auto}
  .rules p{margin-bottom:4px}
}
</style>
