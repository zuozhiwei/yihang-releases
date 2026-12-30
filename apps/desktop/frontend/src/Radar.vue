<script setup lang="ts">
import {computed} from 'vue'
import {dimensions} from './model'
import type {Ability} from './model'
const props=defineProps<{abilities:Ability[]}>()
defineEmits<{select:[value:Ability]}>()
function point(index:number,radius:number) {
 const angle=(index-2)*Math.PI/4
 return [130+Math.cos(angle)*radius,103+Math.sin(angle)*radius]
}
const ring=(level:number)=>dimensions.map((_,index)=>point(index,level*15).join(',')).join(' ')
const rows=computed(()=>dimensions.map(([dimension,title],index)=>{
 const value=props.abilities.find(v=>v.dimension===dimension)??{dimension,level:null}
 return {title,index,value,position:point(index,88),data:value.level===null?null:point(index,value.level*15)}
}))
const complete=computed(()=>rows.value.every(r=>r.data))
</script>
<template>
<svg class="radar" viewBox="0 0 260 206" role="img" aria-label="正式能力等级雷达，未评估维度没有数据点">
  <polygon v-for="n in 5" :key="n" :points="ring(n)" fill="none" stroke="#dce8dc"/>
  <line v-for="r in rows" :key="r.title" x1="130" y1="103" :x2="point(r.index,75)[0]" :y2="point(r.index,75)[1]" stroke="#dce8dc"/>
  <polygon v-if="complete" :points="rows.map(r=>r.data?.join(',')).join(' ')" fill="#c8e5cf" stroke="#28784d" stroke-width="1.5"/>
  <circle v-for="r in rows.filter(x=>x.data)" :key="r.title" :cx="r.data?.[0]" :cy="r.data?.[1]" r="4" fill="#28784d"><title>{{r.title}} · 等级 {{r.value.level}}</title></circle>
  <text v-for="r in rows" :key="r.title" :x="r.position[0]" :y="r.position[1]+3" text-anchor="middle" font-size="10" :fill="r.data?'#235e3c':'#5d6f63'" @click="$emit('select',r.value)">{{r.title}}</text>
</svg>
</template>
