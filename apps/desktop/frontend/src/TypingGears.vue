<script setup lang="ts">
import {gears} from './typingDrive'
import Icon from './Icon.vue'

defineProps<{level:number;wpm:number;finished:boolean}>()
</script>

<template>
  <div class="gears" aria-label="打字速度与换车门槛">
    <div class="pace">
      <small>{{finished?'本局峰值':'即时速度'}}</small>
      <div><b>{{wpm}}</b> WPM</div>
    </div>
    <div class="ladder">
      <template v-for="(g,i) in gears" :key="g.id">
        <Icon v-if="i" name="chevron" :size="14" :class="{reached:i<=level}"/>
        <div class="mode" :class="{current:level===i}" :aria-current="level===i?'step':undefined">
          <svg class="vehicle" viewBox="0 0 32 26" fill="none" stroke="currentColor" stroke-width="2.15" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
            <g v-if="g.id==='walk'">
              <circle cx="18" cy="4" r="2.3"/>
              <path d="m6 14 3-5 6-1 4 5 5 1M15 8l-2 8 6 2 1 6M13 16l-3 5-5 2"/>
            </g>
            <g v-else-if="g.id==='bike'">
              <circle cx="6.5" cy="18" r="5"/><circle cx="25.5" cy="18" r="5"/>
              <path d="m6 18 6-9h9l-6 9H6m9 0L11 6H8m6 0h-3m15 12L20 4h4"/>
            </g>
            <g v-else-if="g.id==='motorbike'">
              <circle cx="6.5" cy="18" r="5"/><circle cx="25.5" cy="18" r="5"/>
              <path d="M6 18l6-7h-2L3 8h7l3 2q2-4 8-3l-3-4h-3m6 4 5 11M10 13l4 5h3l5-8m0-4h4v3h-3"/>
            </g>
            <g v-else>
              <path d="M6 19H2v-7l3-2 4-6h11l5 6 5 2v7h-3m-6 0H11M5 10h20M14 4v6m-1-8h4m10 13h2M3 14h2"/>
              <circle cx="8" cy="19" r="3.1"/><circle cx="24" cy="19" r="3.1"/>
            </g>
          </svg>
          <div>{{g.label}}<small v-if="g.threshold">{{g.threshold}}<span> WPM</span></small></div>
        </div>
      </template>
    </div>
  </div>
</template>
<style scoped>
.gears{display:flex;align-items:center;color:white;background:#282448;padding:7px 12px;gap:12px;font-weight:680;font-size:13px}
.pace{min-width:16%;border-right:1px solid #ffffff36;font-size:11px;padding-right:10px;font-weight:550}
.pace small{font-size:11px;color:#dbd6ff;display:block}
.pace b{font-size:20px;line-height:1.1;color:#ffe580}
.ladder{flex:1;display:flex;align-items:center;justify-content:space-between;gap:2px}
.ladder>svg{color:#827da7;flex:none}
.ladder>svg.reached{color:#ffda55}
.mode{display:flex;align-items:center;justify-content:center;gap:8px;border-radius:10px;color:#e0def3;flex:1;min-height:42px;line-height:1.25}
.vehicle{width:clamp(23px,4.7cqi,31px);height:25px}
.mode>div{text-align:left}
.mode small{display:block;font-size:11px;font-weight:590;color:#c0bddb;white-space:nowrap}
.mode.current{color:#312338;background:#ffdc65;box-shadow:inset 0 -3px #e6a334,inset 0 2px #fff1a1}
.current small{color:#644413}
@media(prefers-reduced-motion:no-preference){.current .vehicle{animation:pop .24s ease-out}}
@keyframes pop{from{transform:translateY(2px) scale(.85)}60%{transform:translateY(-3px) scale(1.08)}}
@container game (max-width:510px){
  .gears{padding:6px;gap:4px}
  .pace{min-width:56px;padding:0 4px 0 0;font-size:10px}
  .pace b{font-size:16px}
  .mode{font-size:11px;gap:3px}
  .mode small span{display:none}
  .ladder>svg{width:10px}
}
@container game (max-width:407px){
  .mode{flex-direction:column;gap:1px;min-height:49px}
  .mode>div{text-align:center;line-height:1.12}
  .mode small{margin-top:1px}
  .vehicle{width:21px;height:18px}
  .ladder>svg{width:8px}
  .pace b{display:block;font-size:18px}
}
@container game (max-width:284px){.ladder>svg{display:none}.pace{min-width:44px}.pace small{font-size:10px}}
</style>
