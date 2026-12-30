<script setup lang="ts">
import {computed,ref} from 'vue'
import {chapterAwards,isMicro} from './learningRoute'
import type {Me,Record} from './model'
import Icon from './Icon.vue'

const props=defineProps<{me?:Me;tasks:Record[]}>()
defineEmits<{review:[id:string]}>()
const practice=computed(()=>props.me?.practice)
const awards=computed(()=>chapterAwards(props.tasks,props.me))
const count=computed(()=>awards.value.filter(a=>a.awarded).length)
const review=computed(()=>props.tasks.filter(t=>isMicro(t)&&practice.value?.retryTaskIds?.includes(t.id)))
const panel=ref<'awards'|'review'|'goal'>()
function toggle(key:'awards'|'review'|'goal'){panel.value=panel.value===key?undefined:key}
</script>
<template>
  <section v-if="practice" class="daily" aria-label="学习目标">
    <div class="ribbon">
      <button class="goal" :aria-expanded="panel==='goal'" @click="toggle('goal')">
        <strong>每日三关</strong>
        <span class="daily-dots" aria-hidden="true">
          <i v-for="n in 3" :key="n" :class="{lit:n<=practice.today}"><Icon :name="n<=practice.today?'check':'star'" :size="13"/></i>
        </span>
        {{practice.today>=3?'已达成':practice.today+' / 3'}}
      </button>
      <span class="flame"><Icon name="flame" :size="18"/>连续学习 {{practice.streak}} 天</span>
      <button v-if="awards.length" :aria-expanded="panel==='awards'" @click="toggle('awards')">
        <Icon name="medal" :size="18"/>章节徽章 {{count}} / {{awards.length}}
      </button>
      <button class="review" aria-label="复习错题" :aria-expanded="panel==='review'" @click="toggle('review')">
        <Icon name="refresh" :size="15"/>复习错题 · {{review.length}}
      </button>
    </div>
    <p v-if="panel==='goal'&&me?.offline" class="explain">离线时按本机答题记录统计，今天首次通过 {{practice.today}} 个小关。每日目标和连续学习天数以联网后的同步结果为准。</p>
    <p v-else-if="panel==='goal'" class="explain">今天首次过关 {{practice.today}} 次。按北京时间计算，每天首次通过任意一关可延续连续学习，完成三关达成当日目标。复练不重复计数。</p>
    <div v-else-if="panel==='review'" class="drawer">
      <p v-if="!review.length">没有待复习的小关。遇到错题时，可以从这里回到对应练习。</p>
      <template v-else>
        <p>把错题重新答对，就能从这里移除。已经获得的奖励会保留。</p>
        <button v-for="t in review" :key="t.id" :aria-label="'复习 '+t.title" @click="$emit('review',t.id)">{{t.title}} <Icon name="arrow" :size="15"/></button>
      </template>
    </div>
    <div v-else-if="panel==='awards'" class="drawer">
      <p>通过本章当前版本的全部小关和综合关，就能点亮这枚徽章。</p>
      <div class="collection">
        <div v-for="badge in awards" :key="badge.id" class="badge" :class="{won:badge.awarded}">
          <span><Icon name="medal" :size="24"/></span>
          <div><strong>{{badge.title}}</strong><small>{{badge.awarded?'已点亮':badge.passed+' / '+badge.total+' 关完成'}}</small></div>
        </div>
      </div>
    </div>
  </section>
</template>
<style scoped>
.daily{margin:0 0 15px;overflow-wrap:anywhere;container:goal / inline-size}
.ribbon{display:flex;align-items:center;gap:6px 13px;flex-wrap:wrap;color:#534276;font-size:13px;font-weight:690}
.ribbon>*{display:flex;align-items:center;gap:6px;min-height:34px;padding:5px 10px;border-radius:12px}
.ribbon button{background:#efe9ff;color:#52349c}
.ribbon button:hover,.ribbon button[aria-expanded=true]{box-shadow:inset 0 0 0 2px #a991e7}
.ribbon .goal{background:#e0f7eb;color:#116043}
.daily-dots{display:flex;gap:3px}
.daily-dots i{width:19px;height:19px;border-radius:8px;display:grid;place-items:center;background:#fff;color:#508565}
.daily-dots .lit{background:#25835b;color:white;box-shadow:0 2px 0 #1b623e}
.ribbon .flame{color:#994517;background:#fff0dc}
.ribbon .review{margin-left:auto;background:#fff;border:1px solid #e2d8fb}
.explain,.drawer{margin:9px 0 0;padding:13px 15px;background:white;border:1px solid var(--line);border-radius:14px;color:var(--muted);font-size:13px}
.drawer button{display:inline-flex;gap:7px;align-items:center;color:var(--accent);background:#f3edff;border-radius:9px;font-weight:690;margin:8px 6px 0 0;padding:9px 11px;max-width:100%;text-align:left}
.drawer button svg{flex:none}
.collection{display:grid;grid-template-columns:repeat(auto-fit,minmax(min(180px,100%),1fr));gap:9px;margin-top:10px}
.badge{display:flex;align-items:center;gap:9px;border-radius:14px;padding:10px;background:#f7f5fa}
.badge span{display:grid;place-items:center;width:39px;height:39px;border-radius:50%;background:#eae5ef;box-shadow:0 3px 0 #d7d0e6;flex:none}
.badge.won{background:#fff6dd;color:#754116}
.won span{background:#ffdb7d;box-shadow:0 3px 0 #dfa83b}
.badge small{display:block;margin-top:2px}
@container goal (max-width:620px){
  .ribbon{gap:6px;font-size:12px}
  .ribbon>*{padding:5px 8px}
  .ribbon .review{margin-left:0}
}
@container goal (max-width:405px){
  .ribbon{display:grid;grid-template-columns:repeat(2,minmax(0,1fr))}
  .ribbon>*{justify-content:center;gap:4px;padding-inline:4px}
  .daily-dots{display:none}
}
</style>
