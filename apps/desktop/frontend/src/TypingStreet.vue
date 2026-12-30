<script setup lang="ts">
import {computed,onBeforeUnmount,onMounted,ref,watch} from 'vue'
import {lapMeters,type Difficulty,type Gear,type TypingDrive} from './typingDrive'
import TypingRunner from './TypingRunner.vue'
import TypingVillage from './TypingVillage.vue'
import Icon from './Icon.vue'

const props=defineProps<{
  running:boolean;seconds:number;errors:number;gear:Gear;difficulty:Difficulty
  drive:Pick<TypingDrive,'officer'|'thief'|'moving'|'gap'|'catches'>
}>()
const catches=computed(()=>props.drive.catches)
const lap=computed(()=>Math.floor(props.drive.officer/lapMeters)+1)
const gap=computed(()=>Math.ceil(props.drive.gap))
const side=ref<'left'|'right'|''>('')
const park=ref<SVGSVGElement>(), circuit=ref<SVGPathElement>(), world=ref<HTMLElement>()
const officer=ref<HTMLElement>(), thief=ref<HTMLElement>()
const policeDot=ref<SVGCircleElement>(),thiefDot=ref<SVGCircleElement>()
const moving=computed(()=>props.running&&props.drive.moving)
const width=ref(1500)
const height=334, turn=154, screens=1.85
const startX=computed(()=>width.value/screens*.30)
const road=computed(()=>`M${turn} 266 H${width.value-turn} a92 92 0 0 0 0 -184 H${turn} a92 92 0 0 0 0 184Z`)
const motion=window.matchMedia('(prefers-reduced-motion: reduce)')
let observer:ResizeObserver, length=0, scale=1

// Distance is measured in laps. The camera is clamped at each bend, so
// characters can round the corner before the scenery starts scrolling back.
function pose(laps:number,el:HTMLElement,dot:SVGCircleElement){
  const distance=startX.value-turn+laps*length
  const point=(n:number)=>circuit.value!.getPointAtLength((n%length+length)%length)
  const p=point(distance), ahead=point(distance+1)
  const dx=ahead.x-p.x, dy=ahead.y-p.y
  const facing=dx<0?-1:1
  const size=1+(p.y-174)*.00065
  const lean=motion.matches?0:dy*14*facing
  el.style.transform=`scale(${scale}) translate3d(${p.x}px,${p.y+12}px,0) scale(${size}) rotate(${lean}deg) scaleX(${facing*(1-.2*Math.abs(dy))}) translate(-41px,-76px)`
  el.style.zIndex=p.y>=174?'2':'1'
  // Project the same position onto the inset, including its semicircular ends.
  const axis=Math.max(turn,Math.min(width.value-turn,p.x))
  dot.setAttribute('cx',String(12+(axis-turn)*50/(width.value-2*turn)+(p.x-axis)*7/92))
  dot.setAttribute('cy',String(12+(p.y-174)*7/92))
  return p.x
}
function draw(){
  if(!length||!world.value||!officer.value||!thief.value||!policeDot.value||!thiefDot.value)return
  const target=pose(props.drive.thief/lapMeters,thief.value,thiefDot.value)
  const x=pose(props.drive.officer/lapMeters,officer.value,policeDot.value)
  const viewport=width.value/screens
  const pan=Math.max(0,Math.min(width.value-viewport,x-viewport/2))
  side.value=target<pan?'left':target>pan+viewport?'right':''
  world.value.style.transform=`translate3d(${-pan*scale}px,0,0)`
}

watch(()=>[props.drive.officer,props.drive.thief],draw,{flush:'post'})
function measure(){
  length=circuit.value!.getTotalLength()
  draw()
}
watch(width,measure,{flush:'post'})
onMounted(()=>{
  observer=new ResizeObserver(()=>{
    const el=park.value!
    if(!el.clientHeight||!el.clientWidth)return
    scale=el.clientHeight/height
    const next=el.clientWidth/scale
    if(next===width.value)measure()
    else width.value=next
  })
  observer.observe(park.value!)
  motion.addEventListener('change',draw)
})
onBeforeUnmount(()=>{
  observer.disconnect()
  motion.removeEventListener('change',draw)
})
</script>

<template>
  <div class="street" :class="{moving,running,late:seconds<=10}" :data-gear="gear"
    :data-difficulty="difficulty" :data-gap="gap" :data-catches="catches">
    <div ref="world" class="world" :style="{width:(screens*100)+'%'}">
      <svg ref="park" class="park" :viewBox="'0 0 '+width+' '+height" preserveAspectRatio="none" aria-hidden="true">
        <defs>
          <pattern id="track-check" width="14" height="14" patternUnits="userSpaceOnUse">
            <rect width="14" height="14" fill="#3b3d5a"/>
            <path fill="#fff" d="M0 0h7v7H0zM7 7h7v7H7z"/>
          </pattern>
          <pattern id="track-grass" width="87" height="61" patternUnits="userSpaceOnUse">
            <path d="M17 12l3 5 5-6m39 34 2 3 3-6" stroke="#79c877" fill="none" stroke-linecap="round" stroke-width="3"/>
            <circle cx="68" cy="11" r="2.3" fill="#e3f88d"/>
            <ellipse cx="33" cy="39" rx="5" ry="2" fill="#b4ed85"/>
          </pattern>
        </defs>
        <path :d="'M0 -40H'+width+'V334H0Z'" fill="#9be381"/>
        <path :d="'M0 -40H'+width+'V334H0Z'" fill="url(#track-grass)"/>
        <g fill="none">
          <path :d="road" stroke="#69bf75" stroke-width="88" transform="translate(0 5)"/>
          <path :d="road" stroke="#ffedc1" stroke-width="84"/>
          <path :d="road" stroke="#d8bd91" stroke-width="82" stroke-dasharray="1.5 16"/>
          <path :d="road" stroke="#ec9578" stroke-width="67"/>
          <path :d="road" stroke="#f67b65" stroke-width="65"/>
          <path :d="road" stroke="#fff6ee" stroke-width="65" stroke-dasharray="17 17"/>
          <path :d="road" stroke="#454762" stroke-width="55"/>
          <path :d="road" stroke="#686c88" stroke-width="51"/>
          <path :d="road" stroke="#737894" stroke-width="42"/>
          <path ref="circuit" class="circuit" :d="road" stroke="#ffeeb0" stroke-width="3.5" stroke-linecap="round" stroke-dasharray="16 17"/>
        </g>
        <rect :x="startX-10" y="241" width="21" height="50" fill="url(#track-check)" opacity=".9"/>
        <g fill="none" stroke-linecap="round" stroke-linejoin="round">
          <path v-for="x in [0,1]" :key="x" :d="`M${width/2+12-x*15} 72l-9 10 9 10`" stroke="#fff5cd" stroke-width="6"/>
          <path d="M52 166l10 9 10-9" stroke="#fff5cd" stroke-width="6"/>
          <path :d="`M${width-72} 182l10-9 10 9`" stroke="#fff5cd" stroke-width="6"/>
        </g>
        <TypingVillage :width="width"/>
      </svg>
      <div ref="thief" class="thief runner" aria-hidden="true">
        <div :key="catches" :class="{escape:catches&&running}">
          <TypingRunner :running="running"/>
        </div>
      </div>
      <div ref="officer" class="officer runner" aria-hidden="true">
        <div :key="errors" :class="{oops:errors&&running}">
          <TypingRunner officer :gear="gear" :running="moving"/>
        </div>
        <div v-if="catches>0&&running" :key="catches" class="spark"></div>
      </div>
    </div>
    <div v-if="side&&running" class="off-map" :class="side" aria-hidden="true">
      <Icon v-if="side==='left'" name="back" :size="15"/>浣熊 {{gap}} 米<Icon v-if="side==='right'" name="arrow" :size="15"/>
    </div>
    <div class="lap">
      <svg width="74" height="24" viewBox="0 0 74 24" aria-hidden="true">
        <rect x="5" y="5" width="64" height="14" rx="7" fill="none" stroke="#ada8d3" stroke-width="3"/>
        <circle ref="thiefDot" r="3.5" fill="#ff7561" stroke="#252244" stroke-width="1.3"/>
        <circle ref="policeDot" r="3.7" fill="#62cbff" stroke="white" stroke-width="1.3"/>
      </svg>
      第 {{lap}} 圈
    </div>
    <div role="timer" class="time" :class="{low:seconds<=10}">
      <svg viewBox="0 0 24 24" width="17" height="17" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round"><circle cx="12" cy="14" r="8"/><path d="M12 14V9m-3-7h6m-3 0v3m6 3 2-2"/></svg>
      {{seconds}} 秒
    </div>
    <div class="captured"><Icon name="shield" :size="17"/>抓获 {{catches}} 次</div>
    <div v-if="catches>0&&running" :key="catches" class="got" role="status">
      <Icon name="star" :size="16"/>抓住啦！
    </div>
    <span class="remaining" :style="{width:(seconds/60*100)+'%'}"></span>
  </div>
</template>
<style scoped>
.street{--gutter:24px;height:calc(clamp(min(206px,72cqi),40cqi,312px) + var(--gutter));position:relative;isolation:isolate;background:#9be381;overflow:hidden}
@media (max-height:920px) and (min-width:800px){
  .street{max-height:clamp(215px,100vh - 566px,334px)}
}
.world{position:absolute;inset:0 auto 0 0;will-change:transform}
.park{position:absolute;top:var(--gutter);left:0;width:100%;height:calc(100% - var(--gutter));overflow:visible}
.runner{position:absolute;top:var(--gutter);left:0;width:82px;height:82px;transform-origin:0 0;will-change:transform;pointer-events:none}
.runner>div:first-child{width:100%;position:relative;filter:drop-shadow(0 1px 0 white) drop-shadow(0 -1px 0 white)}
.moving .officer>div:first-child:before,.running .thief>div:first-child:before{content:"";position:absolute;left:4px;width:13px;bottom:17px;height:4px;background:#ffffffe6;border-radius:8px;box-shadow:-6px 6px #ffffffcf;animation:dust .48s ease-out infinite}
.running .thief>div:first-child:before{animation-delay:.2s}
.off-map{position:absolute;top:48%;z-index:3;display:flex;gap:3px;align-items:center;color:#fff;font-size:12px;font-weight:700;line-height:1.2;padding:6px 8px;background:#883848eb;box-shadow:0 2px 3px #45243e38}
.off-map.left{left:0;border-radius:0 15px 15px 0}
.off-map.right{right:0;border-radius:15px 0 0 15px}
.time,.lap,.captured,.got{position:absolute;display:flex;align-items:center;gap:5px;font-size:13px;font-weight:760;line-height:1;font-variant-numeric:tabular-nums;top:10px;border-radius:18px;padding:7px 11px;z-index:3;box-shadow:0 2px 4px #3354472e}
.time{left:10px;color:white;background:#242449}
.lap{left:50%;transform:translateX(-50%);background:#242449;color:white;padding:4px 11px 4px 7px;gap:8px;white-space:nowrap}
.time.low{background:#bf3453}
.captured{right:10px;color:#292443;background:#fff}
.captured svg{color:#6444bd}
.got{top:50%;left:50%;background:#ffe075;transform:translateX(-50%);color:#412349;box-shadow:0 3px #db8c2d;animation:got .96s ease-out forwards;opacity:0}
.spark{position:absolute;width:85px;height:85px;bottom:2px;left:-2px;border:7px dotted #ffec71;border-radius:50%;opacity:0;animation:burst .56s ease-out}
.remaining{position:absolute;bottom:0;left:0;background:#4c46c9;height:4px;transition:width 1s linear}
.late .remaining{background:#ff8169}
@keyframes got{0%{opacity:0;transform:translate(-50%,15px) scale(.6)}18%,75%{opacity:1}100%{opacity:0;transform:translate(-50%,-30px)}}
@keyframes burst{0%{opacity:1;transform:scale(.7)}100%{opacity:0;transform:scale(1.45)}}
@keyframes dust{0%{opacity:0;transform:translateX(-5px)}35%{opacity:1}100%{transform:translateX(-18px);opacity:0}}
.oops{animation:stumble .3s ease-out}
.escape{animation:escape .45s ease-out}
@keyframes stumble{40%{transform:translateX(-10%) rotate(-12deg)}}
@keyframes escape{0%{opacity:0;transform:scale(.2)}40%{opacity:0}80%{transform:scale(1.12)}100%{opacity:1;transform:scale(1)}}
@container (max-width:460px){
  .street{--gutter:19px}
  .time,.captured,.lap{top:6px;padding:4px 7px;font-size:12px;gap:3px}
  .lap svg{width:53px;height:17px}
}
@container (max-width:305px){.time svg,.captured svg{display:none}.time,.captured{height:25px}}
@container (max-width:233px){.lap svg{display:none}.lap{height:25px}}
@media(prefers-reduced-motion:reduce){.escape,.oops,.spark,.got,.runner>div:first-child:before{animation:none!important}.remaining{transition:none}}
</style>
