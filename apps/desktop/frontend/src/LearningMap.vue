<script setup lang="ts">
import { computed,ref,watchPostEffect } from 'vue'
import Icon from './Icon.vue'
import DailyPractice from './DailyPractice.vue'
import {hasChecks} from './assessment'
import {chapters,isMicro,passedVersion} from './learningRoute'
import { evaluationLabel,type Me,type Record } from './model'
import mascot from './assets/brand.svg'

const props = defineProps<{
  stages: Record[]
  stageId: string
  tasks: Record[]
  allTasks:Record[]
  me?:Me
  selection?: Record
  completed: (id: string) => boolean
  taskStatus: (id: string) => string
  courseCount: number
  syncing: boolean
  version: number
  status: string
  network: string
}>()

defineEmits<{
  stage: [id: string]
  select: [id: string]
  lesson: [item: Record, tab?: string]
  sync: []
  review:[id:string]
}>()

const stageMarks = ['monitor', 'code', 'terminal', 'database', 'layers', 'bolt', 'projects', 'flag']
const caseMarks: { [kind: string]: string } = {
  file: 'folder',
  web: 'code',
  database: 'database',
  manual: 'shield',
  http: 'terminal',
}
const stageIndex = computed(() => props.stages.findIndex(stage => stage.id === props.stageId))
const picker=ref<HTMLElement>()
watchPostEffect(()=>{
  const stage=picker.value?.children[stageIndex.value] as HTMLElement|undefined
  if(!picker.value||!stage)return
  const left=stage.getBoundingClientRect().left-picker.value.getBoundingClientRect().left
  if(left<0||left+stage.offsetWidth>picker.value.clientWidth)picker.value.scrollLeft+=left-8
})
const activeStage = computed(() => props.stages[stageIndex.value])
const completedCount = computed(() => props.tasks.filter(task => props.completed(task.id)).length)
const allCompleted = computed(() => props.tasks.length > 0 && completedCount.value === props.tasks.length)
const progress = computed(() => (props.tasks.length ? completedCount.value / props.tasks.length : 0) * 100)
const practiceStage=computed(()=>props.tasks.some(isMicro))
const isExercise=computed(()=>isMicro(props.selection))
const routes=computed(()=>chapters(props.tasks).map(chapter=>{
  const items:(Record|undefined)[]=practiceStage.value?chapter.items:[...chapter.items,undefined]
  const columns=Math.min(items.length,4)
  const stops=items.map((item,index)=>{
    const row = Math.floor(index / columns)
    const step = index % columns
    const reverse = row % 2 === 1
    const column = reverse ? columns - 1 - step : step
    return {
      item, row, column, reverse,
      low: column % 2 === 1,
      hasNext: index < items.length - 1,
      turn: step === columns - 1,
    }
  })
  return {stops,columns,...chapter,hasBadge:chapter.challenge&&chapter.items.some(isMicro),
    won:chapter.items.length>0&&chapter.items.every(t=>passedVersion(props.me,t))}
}))
const target=computed(()=>routes.value.find(route=>route.items.some(t=>t.id===props.selection?.id))?.challenge)
const needsReview=(id:string)=>!!props.me?.practice?.retryTaskIds?.includes(id)
const selectedIndex = computed(() => props.tasks.findIndex(task => task.id === props.selection?.id))
const selectedStatus = computed(() => props.selection ? props.taskStatus(props.selection.id) : '')
const lessonAction = computed(() => {
  if(isExercise.value)return selectedStatus.value==='已完成'?'再练一次':selectedStatus.value==='未开始'?'开始练习':'继续练习'
  if (selectedStatus.value === '已完成') return '重看关卡'
  return selectedStatus.value === '未开始' ? '开始闯关' : '继续闯关'
})
</script>

<template>
  <section class="learning-map">
    <div class="map-heading">
      <h1>学习地图</h1>
      <button class="quiet map-sync" :disabled="syncing" @click="$emit('sync')">
        <Icon name="refresh" :size="16"/>
        {{syncing ? '同步中…' : me?.modeOffline?'离线设置':'同步课程'}}<span v-if="version">· v{{version}}</span>
      </button>
    </div>

    <slot/>
    <div v-if="status || !stages.length" class="empty">{{status || '暂无已发布课程。'}}</div>
    <template v-else>
      <DailyPractice :me="me" :tasks="allTasks" @review="$emit('review',$event)"/>
      <nav ref="picker" class="stage-picker" aria-label="学习阶段">
        <button v-for="(stage, index) in stages" :key="stage.id" :data-palette="index % 4"
          :aria-pressed="stage.id === stageId" @click="$emit('stage', stage.id)">
          <span class="stage-picker-icon"><Icon :name="stageMarks[index] ?? 'file'" :size="18"/></span>
          <span>{{stage.title}}</span>
        </button>
      </nav>

      <div v-if="me?.offline&&!syncing" class="offline-note" role="status">
        <strong>{{me.modeOffline?'离线练习已开启':'暂时无法连接课程服务器'}}</strong>
        可以阅读、答题、复习错题和本地验收。进度保存在本机。{{me.modeOffline?'关闭离线练习后，学习器会尝试同步进度并确认 XP。':'联网后点“同步课程”即可同步进度并确认 XP。'}}
        <span v-if="me.pending">{{me.pending}} 条记录待同步。</span>
      </div>
      <div v-else-if="network" class="offline-note" role="status">{{network}}，正在显示本地课程。</div>
      <div v-if="activeStage" class="map-adventure" :data-palette="stageIndex % 4">
        <header class="expedition">
          <div class="expedition-content">
            <p class="expedition-phase"><Icon name="flag" :size="16"/>阶段 {{stageIndex + 1}} / {{stages.length}}</p>
            <h2>{{activeStage.title}}</h2>
            <p v-if="activeStage.summary || activeStage.goal" class="expedition-description">{{activeStage.summary || activeStage.goal}}</p>
            <div class="expedition-progress">
              <div class="expedition-track" role="progressbar" aria-label="本阶段已完成关卡"
                :aria-valuemin="0" :aria-valuemax="Math.max(1, tasks.length)" :aria-valuenow="completedCount">
                <span :style="{width: progress + '%'}"></span>
              </div>
              <span>{{completedCount}} / {{tasks.length}} 关完成</span>
            </div>
          </div>
          <img :src="mascot" alt="" class="expedition-mascot" width="512" height="500">
        </header>

        <div class="adventure-grid">
          <section class="trail" aria-labelledby="trail-title">
            <div class="trail-heading">
              <h2 id="trail-title">闯关路线</h2>
              <span v-if="allCompleted" class="trail-complete"><Icon name="trophy" :size="16"/>阶段已完成</span>
            </div>
            <p v-if="!tasks.length" class="trail-empty">本阶段暂时没有已发布关卡。</p>
            <section v-for="(route,chapterIndex) in routes" v-else :key="route.items[0]?.id" :class="{'chapter':practiceStage}">
              <div v-if="practiceStage" class="chapter-heading">
                <strong>第 {{chapterIndex+1}} 章 · {{route.challenge?.title??'小关练习'}}</strong>
                <span v-if="route.hasBadge" :class="{earned:route.won}"><Icon name="medal" :size="16"/>{{route.won?'徽章已点亮':'通章得徽章'}}</span>
              </div>
              <ol class="trail-stops" :style="{ '--trail-columns': route.columns }">
              <li v-for="stop in route.stops" :key="stop.item ? 'task:' + stop.item.id : 'end'"
                class="trail-stop" :class="{ 'trail-stop-low': stop.low, 'trail-end': !stop.item }"
                :style="{ gridColumn: stop.column + 1, gridRow: stop.row + 1 }">
                <svg v-if="stop.hasNext" class="trail-connector"
                  :class="{ 'trail-connector-turn': stop.turn, 'trail-connector-reverse': stop.reverse }"
                  :viewBox="stop.turn ? '0 0 40 100' : '0 0 100 36'" preserveAspectRatio="none" aria-hidden="true">
                  <path :d="stop.turn ? 'M0 1 C34 1 37 19 37 37 V63 C37 81 34 99 0 99' :
                    stop.low ? 'M0 34 C40 34 60 2 100 2' : 'M0 2 C40 2 60 34 100 34'"
                    :class="{ 'trail-connector-passed': stop.item && completed(stop.item.id) }"/>
                </svg>
                <button v-if="stop.item" class="trail-button" :data-task-id="stop.item.id"
                  :class="{ 'trail-current': stop.item.id === selection?.id, 'trail-passed': completed(stop.item.id),'trial-boss':practiceStage&&!isMicro(stop.item) }"
                  :aria-current="stop.item.id === selection?.id ? 'step' : undefined" @click="$emit('select', stop.item.id)">
                  <span class="trail-disc"><Icon :name="completed(stop.item.id)?'check':practiceStage?isMicro(stop.item)?(stop.item.quiz?.[0]?.type==='fill'?'code':'bolt'):'trophy':caseMarks[stop.item.kind??'']??'file'" :size="30"/>
                    <span v-if="practiceStage&&!completed(stop.item.id)" class="node-label">{{isMicro(stop.item)?tasks.indexOf(stop.item)+1:'★'}}</span>
                  </span>
                  <span class="trail-name">{{stop.item.title}}</span>
                  <span class="trail-state"><span v-if="practiceStage" class="node-type">{{isMicro(stop.item)?'小关':'综合关'}} · </span>{{needsReview(stop.item.id)?'待复习':taskStatus(stop.item.id)}}</span>
                </button>
                <template v-else>
                  <span class="trail-disc" :class="{ 'trail-end-won': allCompleted }"><Icon name="flag" :size="28"/></span>
                  <span class="trail-name">阶段终点</span>
                </template>
              </li>
              </ol>
            </section>
          </section>

          <aside v-if="selection" class="trial-card" aria-label="关卡预览">
            <div class="trial-meta">
              <span class="trial-number">第 {{selectedIndex + 1}} 关{{practiceStage?isExercise?' · 小关':' · 综合关':''}}</span>
              <span class="trial-status">{{needsReview(selection.id)?'待复习':selectedStatus}}</span>
            </div>
            <h2>{{selection.title}}</h2>
            <p>{{selection.goal || selection.summary}}</p>
            <div class="trial-facts">
              <span v-if="isExercise"><Icon name="layers" :size="17"/>{{selection.quiz?.length??0}} 道题</span>
              <span v-else-if="courseCount"><Icon name="layers" :size="17"/>{{courseCount}} 门课程</span>
              <span><Icon name="shield" :size="17"/>{{evaluationLabel(selection)}}</span>
              <span class="trial-reward"><Icon name="bolt" :size="17"/>{{completed(selection.id)?'已通过':me?.offline?'联网后确认 XP':'首次奖励 '+(selection.xp??0)+' XP'}}</span>
            </div>
            <button class="trail-action" @click="$emit('lesson', selection)">{{lessonAction}}<Icon name="arrow" :size="18"/></button>
            <button v-if="isExercise&&target" class="text-action trial-jump" @click="$emit('lesson',target)">直接挑战综合关 <Icon name="arrow" :size="14"/></button>
            <button v-else-if="!isExercise" class="text-action trial-jump" @click="$emit('lesson', selection, hasChecks(selection) ? 'local' : 'submit')">{{hasChecks(selection)?'已掌握，直接验收':'已掌握，提交评审'}}</button>
          </aside>
        </div>
      </div>
    </template>
  </section>
</template>
