<script setup>
import {ref} from 'vue'
const query = ref('')
const message = ref('')
async function search() {
  message.value = '加载中'
  try {
    const res = await fetch('/api/books?' + new URLSearchParams({keyword: query.value}))
    if (!res.ok) throw new Error()
    const {items} = await res.json()
    message.value = items.map(row => row.title).join(' ') || '暂无结果'
  } catch {
    message.value = '查询失败'
  }
}
</script>
<template>
  <input id="query" v-model="query">
  <button id="search" @click="search">查询</button>
  <p id="results">{{message}}</p>
</template>
<style scoped>
#results { padding: 4px; }
</style>
