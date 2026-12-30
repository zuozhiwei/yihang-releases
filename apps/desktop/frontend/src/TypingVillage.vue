<script setup lang="ts">
import {computed} from 'vue'
const props=defineProps<{width:number}>()
// Leave room for both hairpins. Longer straights reveal more of the town.
const blocks=computed(()=>Math.max(3,Math.min(8,Math.round((props.width-210)/172))))
const span=computed(()=>(props.width-210)/blocks.value)
const scale=computed(()=>Math.min(.88,span.value/132))
const at=(i:number)=>105+span.value*(i+.5)
const place=(i:number,y=192)=>`translate(${at(i)} ${y}) scale(${scale.value})`
</script>
<template>
  <g stroke-linecap="round" stroke-linejoin="round">
    <defs>
      <g id="track-tree">
        <ellipse cx="5" cy="2" rx="18" ry="6" fill="#477e5c" opacity=".26"/>
        <path d="M-3 0v-19h6V0" fill="#a56f55" stroke="#875741" stroke-width="2"/>
        <path d="M0-9Q-22-8-21-24Q-22-31-15-35Q-14-53 0-53Q16-53 17-34Q24-30 21-20Q19-7 0-9Z" fill="#289e6e" stroke="#2b9864" stroke-width="2"/>
        <path d="M-18-25Q-20-31-13-35Q-12-50 0-52Q10-52 13-44Q16-31 9-24Q-4-14-18-25Z" fill="#57c961"/>
        <path d="M-10-38Q-8-47 0-47" fill="none" stroke="#a4e962" stroke-width="6"/>
        <circle cx="-11" cy="-30" r="3" fill="#99eb76"/>
      </g>
      <g id="track-bush">
        <ellipse cy="1" rx="20" ry="6" fill="#549d56" opacity=".45"/>
        <path d="M-20 0Q-24-13-13-12Q-4-28 7-13Q20-19 20 1Q3 7-20 0Z" fill="#35ac6c"/>
        <path d="M-16-7L-13-9M-10-11Q-6-18 1-14" stroke="#90e567" stroke-width="4" fill="none"/>
        <circle cx="5" cy="-7" r="2.6" fill="#ffe568"/>
        <circle cx="13" cy="-9" r="2.5" fill="#fff"/>
      </g>
      <g id="track-lamp" stroke="#3a5470" stroke-width="3">
        <path d="M0 0v-25M-3 0h6M-6-34l6-5 6 5" fill="#4a657c"/>
        <path d="M-6-34H6L4-23h-8Z" fill="#ffef93"/>
      </g>
      <g id="track-flower">
        <circle r="4" fill="#fffce6"/><circle r="2" fill="#ff9674"/>
      </g>
      <g id="track-garden">
        <use href="#track-tree" transform="translate(-23 -4) scale(.7)"/>
        <use href="#track-tree" transform="translate(6 0)"/>
        <use href="#track-bush" transform="translate(24 3) scale(.77)"/>
      </g>
    </defs>

    <!-- Park promenade and the little footpaths leading to the shops. -->
    <rect x="119" y="182" :width="width-238" height="22" rx="11" fill="#e4c080"/>
    <rect x="119" y="182" :width="width-238" height="19" rx="10" fill="#fbe5a6"/>
    <path :d="`M133 192H${width-133}`" fill="none" stroke="#edd498" stroke-width="16" stroke-dasharray="2 16"/>
    <g :transform="place(1,175)">
      <ellipse cy="24" rx="65" ry="22" fill="#d1a864" opacity=".4"/>
      <ellipse cy="20" rx="60" ry="21" fill="#a1a2b5" stroke="#6e8190" stroke-width="2"/>
      <ellipse cy="14" rx="60" ry="21" fill="#eae7d9" stroke="#8590a5" stroke-width="2"/>
      <ellipse cy="14" rx="51" ry="15" fill="#39b6e0"/>
      <ellipse cy="17" rx="50" ry="12" fill="#64dfed"/>
      <ellipse class="ripples" cy="14" rx="32" ry="7" fill="none" stroke="#e1fffc" stroke-width="2.8"/>
      <path d="M-8-13Q-40-34-38 12M8-13Q40-34 38 12" stroke="#5fcbf0" stroke-width="6" fill="none"/>
      <path d="M-8-13Q-40-34-38 12M8-13Q40-34 38 12" stroke="white" stroke-width="2" fill="none"/>
      <path d="M-11 10L-8-16H8L11 10Q0 19-11 10Z" fill="#dfebf4" stroke="#7395ac" stroke-width="2"/>
      <path d="M-25-20Q-22-4 0-5Q22-4 25-20Z" fill="#c3daed" stroke="#7395ac" stroke-width="2"/>
      <ellipse cy="-20" rx="25" ry="6.5" fill="#70dafa" stroke="#ebf4fb" stroke-width="3"/>
      <path d="M0-54L6-44L18-42L9-33L11-21L0-27L-11-21L-9-33L-18-42L-6-44Z" fill="#ffcf30" stroke="#cd842d" stroke-width="3"/>
      <path d="M-11-41L-3-42L0-48" fill="none" stroke="#fff9a4" stroke-width="3.5"/>
      <g class="glint" fill="#fff"><path d="M26-47l2 6 5 2-5 2-2 6-2-6-5-2 5-2Z"/><circle cx="-28" cy="-33" r="3"/></g>
    </g>
    <!-- Striped awning and bakery counter. -->
    <g :transform="place(0)">
      <ellipse cy="3" rx="63" ry="9" fill="#759855" opacity=".45"/>
      <rect x="-50" y="-58" width="100" height="61" rx="6" fill="#ffe4a1" stroke="#b87649" stroke-width="2.5"/>
      <path d="M-49-11h98v12h-98Z" fill="#ffab69"/>
      <rect x="-41" y="-35" width="45" height="25" rx="3" fill="#75d6ee" stroke="#c97655" stroke-width="3"/>
      <path d="M-35-17l12-13m-4 14 9-10" stroke="white" stroke-width="4" opacity=".7"/>
      <path d="M16 2v-37h23V2Z" fill="#65bccc" stroke="#a75c54" stroke-width="3"/>
      <circle cx="22" cy="-12" r="2.4" fill="#ffec69"/>
      <path d="M-44-68h88l14 22h-116Z" fill="#ef6564" stroke="#b55257" stroke-width="2"/>
      <path d="M-43-64h86" stroke="#ff9c80" stroke-width="5"/>
      <g v-for="i in 9" :key="i" :transform="`translate(${(i-5)*13} -46)`">
        <path d="M-6.5 0H6.5V8a6.5 6.5 0 0 1-13 0Z" :fill="i%2?'#f0555a':'#fff7de'"/>
      </g>
      <rect x="-25" y="-71" width="50" height="19" rx="8" fill="#fff5dd" stroke="#f89c68" stroke-width="3"/>
      <path d="M-11-59q4-13 10-5 6-8 12 5l-6 2-6-2-5 2Z" fill="#ffa937" stroke="#c37838" stroke-width="1.5"/>
      <use href="#track-bush" transform="translate(-48 4)"/>
    </g>
    <!-- Police station -->
    <g :transform="place(2)">
      <ellipse cy="3" rx="60" ry="9" fill="#759855" opacity=".42"/>
      <rect x="-51" y="-62" width="102" height="66" rx="5" fill="#fff9dd" stroke="#5c70a5" stroke-width="2.5"/>
      <path d="M-49-46h98v6h-98ZM-49-9h98V2h-98Z" fill="#8fbbfe"/>
      <path d="M-48-68h96l10 12v10h-116v-10Z" fill="#487fd2" stroke="#4464a8" stroke-width="2"/>
      <path d="M-48-66h96l7 8H-55Z" fill="#85c6ff"/>
      <rect x="-14" y="-27" width="28" height="30" rx="1.5" fill="#528ebf" stroke="#3b67ab" stroke-width="3"/>
      <path d="M0-25V2" stroke="#3b67ab" stroke-width="3"/>
      <g v-for="x in [-32,32]" :key="x" :transform="`translate(${x} 0)`">
        <rect x="-9" y="-31" width="18" height="16" rx="2" fill="#87d4f0" stroke="#4581c1" stroke-width="2"/>
        <path d="M-5-20l6-7" stroke="white" stroke-width="3"/>
      </g>
      <path d="M0-75l17 7Q18-45 0-37Q-18-45-17-68Z" fill="#326abe" stroke="#fbc84d" stroke-width="4"/>
      <path d="M0-67l4 7 8 1-6 6 1 7-7-4-7 4 1-7-6-6 8-1Z" fill="#ffe85e"/>
      <use href="#track-bush" transform="translate(41 4)"/>
    </g>
    <!-- Duck pond. The low shoreline always clears the inside kerb. -->
    <g v-if="blocks>=4" :transform="place(3,180)">
      <use href="#track-garden" transform="translate(-19 -18) scale(.74)"/>
      <path d="M-72 8Q-66-9-40-12Q-9-21 8-17Q25-15 38-20Q71-26 74-4Q77 11 55 19Q42 22 30 30Q10 41-19 30Q-67 32-72 8Z" fill="#fbe7a1" stroke="#81be61" stroke-width="3"/>
      <path d="M-65 8Q-61-6-38-7Q-8-15 8-11Q28-8 42-15Q65-20 68-5Q69 7 51 13Q37 16 26 25Q14 33-18 24Q-58 26-65 8Z" fill="#54d5e9" stroke="#38b6d6" stroke-width="3"/>
      <path d="M-49 7h14m42 12h12m9-9h8m8-14h12" fill="none" stroke="#c6fffa" stroke-width="3"/>
      <g stroke="#d28c24" stroke-width="2.5">
        <ellipse cy="9" rx="22" ry="4.5" fill="#ceffff" stroke="none"/>
        <g class="duck">
          <path d="M-20-9Q-10-5-4-8Q-11-25 6-27Q23-28 16-11Q14-9 10-8Q18 5 5 8Q-20 12-20-9Z" fill="#ffda41"/>
          <path d="M14-18l9 3q-1 6-10 3Z" fill="#ff954c"/>
          <circle cx="10" cy="-19" r="2.3" fill="#452e44" stroke="none"/>
          <path d="M-10-2q7 6 12 0" fill="none"/>
        </g>
      </g>
      <path d="M-54 19q2-15 16-7l-6 4 8 1q-5 8-18 2M37 2q5-11 18-1l-6 1 5 4q-12 5-17-4" fill="#55cb7a" stroke="#2fa86a" stroke-width="2"/>
      <g stroke="#418d59" stroke-width="3">
        <path d="M-54-7l-10-16m9 14 2-22M56 19l3-21m-3 21 12-17"/>
        <path d="M-53-26l1-6M-65-23l-3-5M67 5l3-6" stroke="#b2723d" stroke-width="6"/>
      </g>
    </g>
    <!-- A little mill and its picket fence. -->
    <g v-if="blocks>=5" :transform="place(4,199)">
      <ellipse cy="-3" rx="68" ry="15" fill="#79be61"/>
      <g v-for="sign in [-1,1]" :key="sign" :transform="`scale(${sign} 1)`">
        <use href="#track-bush" transform="translate(45 -13) scale(.9)"/>
        <path d="M28-2h32m-32-6h32M34 0v-13M45 0v-13M56 0v-13" fill="none" stroke="#fff8d9" stroke-width="4"/>
      </g>
      <path d="M-20-55h40L31 0Q0 11-31 0Z" fill="#fff2ce" stroke="#bd7654" stroke-width="3"/>
      <path d="M-30-48Q-19-75 0-77Q20-75 30-48Z" fill="#f65c55" stroke="#b64b4e" stroke-width="3"/>
      <path d="M-10 3v-17a10 10 0 0 1 20 0V3Z" fill="#47abc4" stroke="#916153" stroke-width="2.5"/>
      <circle cx="4" cy="-6" r="2" fill="#fff4ad"/>
      <g transform="translate(0 -43)">
        <g class="sails">
          <g v-for="i in 4" :key="i" :transform="`rotate(${i*90+37})`">
            <path d="M0 0v-37" stroke="#995c48" stroke-width="4"/>
            <path d="M0-36h12L7-12H0Z" fill="#fffdfa" stroke="#a76652" stroke-width="2"/>
            <path d="M2-31h7" stroke="#f36b52" stroke-width="5" stroke-linecap="butt"/>
          </g>
        </g>
        <circle r="7" fill="#fc963e" stroke="#a4523b" stroke-width="3"/>
        <circle r="3.5" fill="#ffe95a"/>
      </g>
    </g>
    <!-- Balloon launch field. -->
    <g v-if="blocks>=6" :transform="place(5,173)">
      <use href="#track-garden" transform="translate(-25 2) scale(.74)"/>
      <use href="#track-bush" transform="translate(39 -3) scale(.96)"/>
      <ellipse cy="23" rx="26" ry="5" fill="#ae7d57" opacity=".35"/>
      <g class="balloon">
        <path d="M-11-1l5 13H6l5-13" fill="none" stroke="#775453" stroke-width="2"/>
        <path d="M-26-21C-31-54 31-54 26-21Q24-11 9-2H-9Q-24-11-26-21Z" fill="#ff7a75" stroke="#b04b66" stroke-width="2.5"/>
        <path d="M0-43C-23-41-13-12-4-3H4C13-12 23-41 0-43Z" fill="#fff6ca"/>
        <path d="M0-43C-10-36-3-10-1-3H1C3-10 10-36 0-43Z" fill="#ffc837"/>
        <path d="M-9-1H9" stroke="#9a4656" stroke-width="4"/>
        <path d="M-10 9h20l-2 11H-8Z" fill="#fdac51" stroke="#934e51" stroke-width="2.5"/>
        <path d="M-6 12H6" stroke="#ffe67e" stroke-width="3"/>
      </g>
    </g>
    <!-- Clock tower at the school gates. -->
    <g v-if="blocks>=7" :transform="place(6,191)">
      <ellipse cy="5" rx="66" ry="9" fill="#6fb462"/>
      <rect x="-55" y="-42" width="110" height="46" rx="4" fill="#ffe5ae" stroke="#a27762" stroke-width="2.5"/>
      <path d="M-59-38l7-13H52l7 13Z" fill="#8c76ce" stroke="#644e9f" stroke-width="3"/>
      <g v-for="x in [-43,-29,29,43]" :key="x">
        <path :d="`M${x}-31v9m0 8v9`" stroke="#4a92bf" stroke-width="8" stroke-linecap="square"/>
      </g>
      <path d="M-18 5v-51L0-64l18 18V5Z" fill="#fff5cf" stroke="#aa7561" stroke-width="2"/>
      <path d="M-21-48L0-67l21 19" fill="none" stroke="#6a54ad" stroke-width="8"/>
      <path d="M-10 5v-14a10 10 0 0 1 20 0V5Z" fill="#9a6b64"/>
      <circle cy="-38" r="12" fill="#fffdf8" stroke="#8465ce" stroke-width="3"/>
      <path d="M0-45v7l5 3" stroke="#5b4867" stroke-width="3" fill="none"/>
      <use href="#track-bush" transform="translate(-48 6) scale(.7)"/>
    </g>
    <!-- Colourful fairground just before the far bend. -->
    <g v-if="blocks>=8" :transform="place(7,166)">
      <ellipse cy="37" rx="49" ry="6" fill="#b78d50" opacity=".4"/>
      <circle r="35" fill="#cef6fe" stroke="#7664b2" stroke-width="4"/>
      <path d="M-29 37L0-6l29 43Z" fill="none" stroke="#7860a3" stroke-width="6"/>
      <g v-for="(color,i) in ['#ff7562','#ffbe44','#6ce5ca','#ff7562','#ffbe44','#6ce5ca']" :key="i" :transform="`rotate(${i*60})`">
        <path d="M0 0v-34" stroke="#9186cb" stroke-width="3"/>
        <g :transform="`translate(0 -34) rotate(${-i*60})`">
          <rect x="-9" y="-8" width="18" height="17" rx="6" :fill="color" stroke="#625996" stroke-width="2.5"/>
          <rect x="-5" y="-5" width="10" height="7" rx="2" fill="#fff"/>
        </g>
      </g>
      <circle r="9" fill="#ffe362" stroke="#7c68c0" stroke-width="3"/>
      <path d="M-34 37h68" stroke="#60528f" stroke-width="7"/>
    </g>
    <g v-if="span>113">
      <g v-for="i in blocks-1" :key="i" :transform="`translate(${at(i-.5)} 0)`">
        <use :href="span>181?'#track-garden':'#track-tree'" transform="translate(0 169) scale(.73)"/>
        <use v-if="i%2" href="#track-bush" transform="translate(0 173) scale(.65)"/>
        <use v-if="i%3" href="#track-lamp" transform="translate(6 210) scale(.89)"/>
        <use href="#track-flower" x="-21" y="211"/>
        <use href="#track-flower" x="-10" y="215"/>
      </g>
    </g>
    <g v-for="i in blocks" :key="i" :transform="`translate(${at(i-1)} 0)`">
      <use v-if="i>1&&i<blocks" :href="i%2?'#track-garden':'#track-bush'" transform="translate(-10 28) scale(1.12)"/>
      <use v-if="span>130" :href="i%2?'#track-bush':'#track-garden'" :transform="`translate(18 ${i%2?329:352}) scale(1.15)`"/>
      <use v-if="span>150" href="#track-bush" transform="translate(49 14)"/>
    </g>
    <!-- Trees frame the bends without covering the racing line. -->
    <g v-for="side in [0,1]" :key="side" :transform="side?`translate(${width} 0) scale(-1 1)`:undefined">
      <use href="#track-garden" transform="translate(30 67) scale(1.25)"/>
      <use href="#track-tree" transform="translate(8 120)"/>
      <use href="#track-bush" transform="translate(10 162) rotate(-40)"/>
      <use href="#track-tree" transform="translate(12 251)"/>
      <use href="#track-garden" transform="translate(32 303) scale(1.25)"/>
      <use href="#track-tree" transform="translate(74 325) scale(1.3)"/>
      <use href="#track-bush" transform="translate(90 331)"/>
      <use href="#track-tree" transform="translate(101 32) scale(1.05)"/>
      <use href="#track-bush" transform="translate(147 30) scale(1.12)"/>
      <use href="#track-bush" transform="translate(180 17)"/>
    </g>
  </g>
</template>
<style scoped>
@media (prefers-reduced-motion:no-preference){
  .ripples{transform-origin:0 14px;animation:ripple 2s ease-out infinite}
  .glint{animation:shine 2s ease-in-out infinite}
  .sails{transform-origin:0 0;animation:spin 18s linear infinite}
  .duck{animation:float 2s ease-in-out infinite alternate}
  .balloon{animation:float 3.5s ease-in-out infinite alternate}
}
@keyframes spin{to{transform:rotate(360deg)}}
@keyframes float{to{transform:translateY(-3px)}}
@keyframes ripple{0%{opacity:1;transform:scale(.55)}100%{opacity:0;transform:scale(1.55)}}
@keyframes shine{0%,100%{opacity:.1}50%{opacity:1}}
</style>
