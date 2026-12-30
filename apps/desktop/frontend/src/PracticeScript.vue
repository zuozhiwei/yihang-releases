<script setup lang="ts">
import {computed,ref} from 'vue'
import linux from '../../../../scripts/acceptance/check-linux.py?raw'
import loans from '../../../../scripts/acceptance/check-loans.mjs?raw'

const props=defineProps<{kind:string}>()
const isLinux=computed(()=>props.kind==='linuxReport')
const source=computed(()=>isLinux.value?linux:loans)
const viewer=ref<HTMLTextAreaElement>()
const expanded=ref(false)
const message=ref('')
async function copy(){
  try {
    await navigator.clipboard.writeText(source.value)
    message.value='脚本已复制。请粘贴到下面指定的文件里，保存后再运行。'
  }catch{
    expanded.value=true
    message.value='请选中下方的脚本并复制。'
    requestAnimationFrame(()=>viewer.value?.select())
  }
}
</script>

<template>
  <div class="inset script">
    <h3>{{isLinux?'在 Linux 练习机上检查服务':'在本机检查借书和归还'}}</h3>
    <p v-if="isLinux">脚本会检查权限、日志和 8091 端口。看到脚本提示后，自己停止和重启服务。最后只复制输出的 JSON，日志留在练习机上。</p>
    <p v-else>只在本机练习库使用。确认后会通过 8091 端口实际借还《联调练习》，留下一笔借阅记录。请按教程准备两个专用练习账号。</p>
    <div class="actions">
      <button class="quiet" @click="copy">复制检查脚本</button>
      <button class="text-action" @click="expanded=!expanded">{{expanded?'收起脚本':'查看脚本'}}</button>
    </div>
    <p v-if="message" role="status">{{message}}</p>
    <textarea v-if="expanded" ref="viewer" readonly rows="9" aria-label="检查脚本" :value="source"></textarea>
    <ol v-if="isLinux">
      <li>在练习机主目录里新建 <code>check-linux.py</code>，粘贴脚本并保存。</li>
      <li>运行 <code>python3 -I ~/check-linux.py</code>，按提示操作。</li>
      <li>在电脑的作品目录新建 <code>linux-check.json</code>，粘贴脚本最后输出的一行并保存。</li>
    </ol>
    <ol v-else>
      <li>在作品目录新建 <code>check-loans.mjs</code>，粘贴脚本并保存。</li>
      <li>在这个目录运行 <code>node check-loans.mjs</code>，按提示操作。</li>
      <li>保留生成的 <code>loan-check.json</code>，把脚本移到仓库外。</li>
    </ol>
  </div>
</template>

<style scoped>
.script{margin:1rem 0;overflow-wrap:anywhere}
.script textarea{width:100%;font:13px/1.6 monospace;margin-top:12px}
.script ol{padding-left:1.3rem;line-height:1.85}
</style>
