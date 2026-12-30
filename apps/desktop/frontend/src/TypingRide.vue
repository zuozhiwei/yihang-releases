<script setup lang="ts">
import {computed} from 'vue'
import type {Gear} from './typingDrive'

const props=defineProps<{gear:Exclude<Gear,'walk'>;running:boolean}>()
// All wheels meet the same baseline as the walking character.
const wheels=computed(()=>({
  bike:{centers:[25,124],radius:25},
  motorbike:{centers:[24,126],radius:23},
  car:{centers:[30,123],radius:19},
})[props.gear])
</script>
<template>
  <g :class="[gear,{rolling:running}]">
    <g v-if="gear==='car'">
      <!-- Open patrol car, light bar, windscreen and steering wheel. -->
      <path d="M12 92V49h20l23 41" fill="#405690"/>
      <rect x="1" y="35" width="39" height="17" rx="7" fill="#3397ff"/>
      <path d="M21 35h12q7 0 7 8t-7 9H21Z" fill="#ff485c"/>
      <path d="M8 41h5m14 0h6" stroke="#fff" stroke-width="4"/>
      <path class="beacon" d="M2 23l5 5m15-11v8m18-3-5 6" stroke="#fff599" stroke-width="5"/>
      <path d="M101 83l4-36q3-6 8 1l18 35" fill="#69ceff"/>
      <path d="M109 56l10 18" stroke="#e3faff" stroke-width="5"/>
      <path d="M37 92l9-32 31 9 5 22Z" fill="#448fff"/>
      <path d="M93 69l-8 15" stroke-width="7"/>
      <circle cx="89" cy="78" r="7" fill="#ffbb42"/>
      <path d="M-4 87Q-4 76 8 76h29l9 8h46l9-8h26l21 10q9 4 9 17v12q0 9-10 9H1q-7 0-7-9Z" fill="#4585fb"/>
      <path d="M-5 94h160v16H-5Z" fill="#fffbee" stroke="none"/>
      <path d="M5 85h21m90 0h11" stroke="#afdfff" stroke-width="5"/>
      <path d="M53 89h48l-5 32H56Z" stroke="none" fill="#fffbee"/>
      <path d="M76 89l12 5q0 15-12 20-12-5-12-20Z" fill="#ffcf3d" stroke="#284e9d"/>
      <path d="M48 118H103" stroke="#3059b0" stroke-width="6"/>
      <rect x="-6" y="90" width="13" height="14" rx="4" fill="#ff6d53"/>
      <path d="M135 92h19v12h-11Z" fill="#ffec76"/>
      <path d="M-4 116H9m135 0h12" stroke-width="8"/>
    </g>
    <g v-for="x in wheels.centers" :key="x" :transform="'translate('+x+' '+(139-wheels.radius)+')'">
      <circle :r="wheels.radius" :fill="gear==='bike'?'#b2faff':'#29274b'"/>
      <g class="wheel" fill="none">
        <g v-if="gear==='bike'">
          <circle r="21" stroke="#39657c" stroke-width="2"/>
          <path d="M-21 0H21M0-21v42M-15 15l30-30M-15-15l30 30" stroke="#6187ab" stroke-width="2"/>
          <path d="M-21 0q0-11 10-18M21 0q0 11-10 18" stroke="white"/>
        </g>
        <g v-else>
          <circle :r="wheels.radius-7" fill="#99a6ca" :stroke="gear==='car'?'#d7edff':'#ffb644'" stroke-width="3"/>
          <path d="M0-9V0l8 5M0 0l-8 5" stroke="#4e5075" stroke-width="5"/>
          <path d="M-10-5l4-4" stroke="#fff"/>
        </g>
      </g>
      <circle r="4.5" fill="white"/>
    </g>
    <g v-if="gear==='bike'">
      <!-- Mint diamond frame and crank. -->
      <path d="M26 114L57 84L102 80L71 111L54 76M26 114l45-3M125 114L97 65l12-3" stroke-width="10" fill="none"/>
      <path d="M26 114L57 84L102 80L71 111L54 76M26 114l45-3M125 114L97 65l12-3" stroke="#39ecc2" stroke-width="5" fill="none"/>
      <path d="M42 79h27" stroke-width="9"/>
      <path d="M110 72h17v11h-12Z" fill="#fff074"/>
      <circle cx="71" cy="111" r="10" fill="#ffe16a"/>
      <path d="M53 70Q28 48 24 61t26 14Z" fill="#fff1c8"/>
      <path d="M44 77l9-23 24 5-10 22Z" fill="#338bfd"/>
      <g class="thigh">
        <path d="M59 74h24" stroke-width="17"/>
        <path d="M59 74h24" stroke-width="10" stroke="#495695"/>
      </g>
      <g class="crank">
        <path d="M62 111h18" stroke-width="5"/>
        <g class="shoe">
          <g class="calf">
            <path d="M77 104V85" stroke-width="14"/>
            <path d="M77 104V85" stroke-width="7" stroke="#495695"/>
          </g>
          <path d="M71 101h11q10 0 9 9H71Z" fill="#fefeff"/>
        </g>
      </g>
      <path d="M63 66l15 9 19-9" stroke-width="15" fill="none"/>
      <path d="M63 66l15 9 19-9" stroke="#60aaff" stroke-width="8" fill="none"/>
      <circle cx="98" cy="65" r="7" fill="#ffbf5f"/>
    </g>
    <g v-if="gear==='motorbike'">
      <!-- Sport fairing, headlamp, tank and exhaust. -->
      <path d="M21 115l45-10 28 7m33 5-19-44" stroke-width="12" fill="none"/>
      <path d="M127 117l-19-44" stroke-width="5" stroke="#ffbf3a"/>
      <path d="M8 108l50 1-8 11-44 1Z" fill="#9cafcf"/>
      <path d="M13 113h21" stroke="white"/>
      <path d="M45 85Q22 53 18 65q-7 18 29 25Z" fill="#fff1c8"/>
      <path d="M41 83l16-26 26 10-14 21Z" fill="#428afa"/>
      <path d="M14 72l31 7 29 6q16-21 37-12l12 14-31 33H54l-8-24-29-9Z" fill="#ff5d49"/>
      <path d="M25 76l22 3 25 7H48Z" fill="#4d4c78" stroke-width="6"/>
      <path d="M62 102l32-12 19-1-21 26H57Z" fill="#f88325" stroke="none"/>
      <path d="M10 71h15l5 9H14Z" fill="#ffdc46"/>
      <path d="M92 90l-12 13 8-1-8 12 23-19-10 2 6-7Z" fill="#fff9ae" stroke="none"/>
      <path d="M103 81l8-28 18 25Z" fill="#69dfff"/>
      <path d="M105 70l18 2 20 17-28 1Z" fill="#ff5d49"/>
      <path d="M123 79l14 1 8 8h-18Z" fill="#fff6a5"/>
      <path d="M106 100q17-18 36-4" fill="none" stroke="#ff7555" stroke-width="6"/>
      <path d="M51 82l24 9-13 15" fill="none" stroke-width="18"/>
      <path d="M51 82l24 9-13 15" fill="none" stroke="#414e8d" stroke-width="11"/>
      <path d="M56 103l11-1 10 7-1 5H54Z" fill="white"/>
      <path d="M56 64l16 9 30-2" fill="none" stroke-width="15"/>
      <path d="M56 64l16 9 30-2" fill="none" stroke="#60aaff" stroke-width="8"/>
      <circle cx="103" cy="71" r="7" fill="#ffc352"/>
    </g>
  </g>
</template>
<style scoped>
.thigh{transform-origin:59px 74px;transform:rotate(28deg)}
.calf{transform-origin:77px 104px;transform:rotate(10deg)}
@media (prefers-reduced-motion:no-preference){
  .rolling .wheel,.rolling .crank,.rolling .shoe{animation:spin .64s linear infinite}
  .rolling.motorbike .wheel{animation-duration:.41s}
  .rolling.car .wheel{animation-duration:.28s}
  .rolling .crank{transform-origin:71px 111px}
  .rolling .shoe{transform-origin:80px 111px;animation-direction:reverse}
  .rolling .thigh{animation:pedal .64s linear infinite}
  .rolling .calf{animation:flex .64s linear infinite}
  .rolling .beacon{animation:pulse .54s alternate infinite}
}
/* A 9-unit crank carries the ankle around (68,104). Angles at eighth turns
   join the 24-unit thigh and 19-unit calf between hip and pedal. */
@keyframes pedal{
  12.5%{transform:rotate(46deg)}
  25%,37.5%{transform:rotate(58deg)}
  50%{transform:rotate(51deg)}
  62.5%{transform:rotate(37deg)}
  75%{transform:rotate(19deg)}
  87.5%{transform:rotate(15deg)}
}
@keyframes flex{
  12.5%{transform:rotate(4deg)}
  25%{transform:rotate(11deg)}
  37.5%{transform:rotate(32deg)}
  50%{transform:rotate(53deg)}
  62.5%{transform:rotate(61deg)}
  75%{transform:rotate(46deg)}
  87.5%{transform:rotate(24deg)}
}
@keyframes spin{to{transform:rotate(360deg)}}
@keyframes pulse{to{opacity:.18}}
</style>
