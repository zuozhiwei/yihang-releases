<script setup lang="ts">
import {computed} from 'vue'
import TypingRide from './TypingRide.vue'
import type {Gear} from './typingDrive'

const props=defineProps<{officer?:boolean;running:boolean;gear?:Gear}>()
const ride=computed(()=>props.officer&&props.gear!=='walk'?props.gear:undefined)
const headPose={
  bike:'translate(-3 -3) scale(.77)',
  motorbike:'translate(4 -8) rotate(7 63 59) scale(.8)',
  car:'translate(-4 -3) scale(.82)',
}
</script>
<template>
  <svg viewBox="0 0 150 150" aria-hidden="true" :class="{running}">
    <ellipse cx="75" cy="139" :rx="ride?73:48" ry="6" fill="#1b1847" opacity=".32"/>
    <g stroke="#202141" stroke-width="3.5" stroke-linecap="round" stroke-linejoin="round">
      <g :class="ride?'rider':'stride'">
        <TypingRide v-if="ride" :gear="ride" :running="running"/>
        <g v-else>
          <!-- Far arm and shoe -->
          <g class="swing forward">
            <path d="M86 94q21 22 36-3" stroke-width="14" fill="none"/>
            <path d="M86 94q21 22 36-3" :stroke="officer?'#629dde':'#f5f2fc'" stroke-width="8" fill="none"/>
            <circle cx="122" cy="89" r="8" :fill="officer?'#ffcd83':'#3e4062'"/>
          </g>
          <g class="swing leg forward">
            <path d="M75 109l10 10-5 10" stroke-width="16" fill="none"/>
            <path d="M75 109l10 10-5 10" stroke-width="9" stroke="#363a70" fill="none"/>
            <path d="M74 124h14q12 0 12 11H73z" fill="#3e406a"/>
            <path d="M76 132h20" stroke="#d1cfeb" stroke-width="3"/>
          </g>
          <!-- Wagging tails -->
          <g class="tail">
            <path v-if="officer" d="M66 106Q43 90 39 96Q28 112 63 116Z" fill="#fff5d7"/>
            <g v-else>
              <path d="M65 106Q33 116 23 88C11 69-3 104 24 117Q49 130 69 115Z" fill="#aaa5ca"/>
              <path d="M11 104l15-7 5 9-14 5m13 8 7-12 7 1-5 14m13 0 1-14" fill="#393653" stroke="#393653"/>
            </g>
          </g>
          <g v-if="!officer" class="bag">
            <path d="M45 66l-7-16 11-3 3 7 5-6 6 8-11 14q22 19 4 33-18 13-33-2-15-26 22-35Z" fill="#ffac32"/>
            <path d="M33 76q-10 6-9 15" stroke="#ffe070" stroke-width="5" fill="none"/>
            <path d="M41 63l16 6" stroke-width="6"/>
            <path d="M40 78l3 6 7 1-5 5 1 7-6-3-6 3 1-7-5-5 7-1Z" fill="#fff5c1" stroke="none"/>
          </g>
          <path d="M69 86H94L99 110Q84 121 58 111Z" :fill="officer?'#4189ff':'#fbf2eb'"/>
          <g v-if="officer">
            <path d="M62 104l36 1 1 7q-22 6-41 0Z" fill="#353468"/>
            <rect x="82" y="104" width="9" height="7" rx="1" fill="#ffcf3a" stroke-width="2"/>
          </g>
          <path v-else d="M63 99h33m-36 11h39" stroke-width="6"/>
          <g class="swing leg back">
            <path d="M74 109l-9 14-13-1" fill="none" stroke-width="16"/>
            <path d="M74 109l-9 14-13-1" stroke="#545892" fill="none" stroke-width="9"/>
            <path d="M53 116l1 13q0 10-10 8-5-8-4-19Z" :fill="officer?'#3677da':'#fb694b'"/>
            <path d="M44 121l3 13" stroke-width="3" stroke="#fff"/>
          </g>
          <g class="swing back">
            <path d="M68 95l-14 3-7 9" fill="none" stroke-width="16"/>
            <path d="M68 95l-14 3-7 9" fill="none" stroke-width="9" :stroke="officer?'#4fa5ff':'white'"/>
            <circle cx="47" cy="108" r="8" :fill="officer?'#ffc26b':'#4c4a6d'"/>
          </g>
        </g>
        <!-- Corgi with a peaked cap -->
        <g v-if="officer" :transform="ride?headPose[ride]:undefined">
          <path d="M93 37q13-27 21-20 7 12-3 36Z" fill="#fcaf43"/>
          <path d="M57 49q23-29 51-5 6 5 8 20 24 15 0 27Q85 101 62 89 39 75 57 49Z" fill="#ffb540"/>
          <path d="M58 75q13 7 27-1 9-5 11-22l6-2 3 14q2 6 11 3l8 7q5 12-15 16-38 8-51-15" fill="#fff6df" stroke="none"/>
          <ellipse cx="117" cy="68" rx="7" ry="5" fill="#202141" stroke="none"/>
          <path d="M93 78q9 7 15 0" fill="none"/>
          <path d="M80 60l10 2" stroke-width="4"/>
          <ellipse cx="87" cy="68" rx="3.5" ry="5" stroke="none" fill="#202141"/>
          <ellipse cx="74" cy="76" rx="6" ry="3" fill="#ff8656" stroke="none"/>
          <path d="M61 48L40 29Q54 9 99 12L119 29 108 47Z" fill="#368ff5"/>
          <path d="M54 26Q67 18 88 18" stroke="#81c9ff" stroke-width="4" fill="none"/>
          <path d="M55 43l55-7-2 11-49 6Z" fill="#294383"/>
          <path d="M76 49l33-7 20 3-7 5-39 4Z" fill="#314483"/>
          <path d="M97 23l9 4q0 13-9 15-9-2-9-15Z" fill="#ffcf38" stroke-width="2.5"/>
          <path d="M55 64Q32 52 35 30q4-5 14-1 19 5 22 19" fill="#ffb540"/>
          <path d="M55 55q-10-5-13-18 12 2 18 11Z" fill="#ff7652" stroke="none"/>
        </g>
        <!-- Raccoon with a wool cap and a bag of stars -->
        <g v-else>
          <path d="M113 52q2 10 10 16l-5 3 7 8q-29 24-62 9L48 76l7-5-4-4 11-17Z" fill="#9f9abb"/>
          <path d="M56 75q22 7 36 1l11-10 12 6 6 7q-30 20-57 6Z" fill="#fff5e2" stroke="none"/>
          <path d="M58 68q11-23 36-12l10 4q15-8 14 10l-17 4-14 7q-20 1-29-13Z" fill="#2b2744" stroke="none"/>
          <path d="M77 64q5 16 13 1" fill="#fff" stroke="white" stroke-width="3"/>
          <path d="M83 66v4" stroke-width="4"/>
          <ellipse cx="111" cy="71" rx="6" ry="4" fill="#202141" stroke="none"/>
          <path d="M91 85q4-7 11-3" fill="none"/>
          <path d="M51 48Q55 16 80 17q30 1 33 27Z" fill="#f95145"/>
          <path d="M64 36q4-10 15-13" fill="none" stroke="#ff9971" stroke-width="5"/>
          <path d="M53 41q26-9 59-4l4 14-66 5Z" fill="#ff7150"/>
          <path d="M77 44l1 4m8-5 1 4m8-5 1 4m8-5 1 4" stroke="#b84043"/>
          <path d="M53 64q-15-13-8-26 10-7 24 9" fill="#aaa5ca"/>
          <path d="M54 57q-5-4-4-13l12 5Z" fill="#484368" stroke="none"/>
        </g>
      </g>
    </g>
  </svg>
</template>
<style scoped>
svg{display:block;width:100%;overflow:visible}
@media (prefers-reduced-motion:no-preference){
.stride{transform-origin:80px 120px}
.running .stride{animation:hop .17s ease-in-out alternate infinite}
.running .swing{animation:swing .34s ease-in-out alternate infinite;transform-origin:73px 96px}
.running .leg{transform-origin:75px 111px}
.running .forward:not(.leg),.running .leg.back{animation-direction:alternate-reverse}
.running .tail,.running .bag{animation:wag .34s ease-in-out alternate infinite;transform-origin:60px 88px}
@keyframes hop{to{transform:translateY(-4px) rotate(-2deg)}}
@keyframes swing{from{transform:rotate(26deg)}to{transform:rotate(-28deg)}}
@keyframes wag{to{transform:rotate(10deg)}}
}
</style>
