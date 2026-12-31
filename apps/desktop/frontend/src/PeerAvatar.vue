<script setup lang="ts">
import {computed} from 'vue'
const props=defineProps<{name:string}>()
const tone=computed(()=>Array.from(props.name).reduce((n,c)=>n+c.charCodeAt(0),0)%5)
</script>
<template>
  <span class="portrait" :data-tone="tone" aria-hidden="true">{{name.slice(0,1).toUpperCase()}}</span>
</template>
<style scoped>
.portrait{display:grid;place-items:center;flex:none;width:40px;height:40px;border-radius:15px;background:#ede6ff;color:#5931b8;font-size:18px;font-weight:750}
[data-tone="1"]{background:#ffeadc;color:#9c4715}
[data-tone="2"]{background:#ccf4e8;color:#146152}
[data-tone="3"]{background:#dfeeff;color:#295f9b}
[data-tone="4"]{background:#fce1ef;color:#9a3b66}
</style>
