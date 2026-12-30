<script setup lang="ts">
import {onMounted,ref} from 'vue'
import {cloud,message} from './api'
import Icon from './Icon.vue'
const props=defineProps<{admin:boolean;initialId?:number}>()
const emit=defineEmits<{opened:[questionId:number]}>()
type Post={id:number;title?:string;body?:string;author:string;mine:boolean;created:string;replies:number}
type Page={question?:Post;items:Post[];more:boolean}
const data=ref<Page>(),busy=ref(false),error=ref('')
const search=ref(''),term=ref(''),mine=ref(false),listOffset=ref(0),offset=ref(0)
const composing=ref(false),title=ref(''),body=ref(''),reply=ref('')
const date=(s:string)=>new Date(s).toLocaleString('zh-CN',{month:'numeric',day:'numeric',hour:'2-digit',minute:'2-digit'})
async function run(action:()=>Promise<void>){
  if(busy.value)return
  busy.value=true
  error.value=''
  try{await action()}catch(e){error.value=message(e)}
  finally{busy.value=false}
}
async function load(parent=0,start=0,query=term.value,personal=mine.value){
  const filter=parent?'parent='+parent:'q='+encodeURIComponent(query)+'&mine='+Number(personal)
  const result=await cloud<Page>('/questions?'+filter+'&offset='+start)
  if(data.value?.question?.id!==result.question?.id)reply.value=''
  if(parent)composing.value=false
  data.value=result
  offset.value=start
  if(!parent){listOffset.value=start;term.value=query;mine.value=personal}
  window.scrollTo(0,0)
}
function refresh(start=offset.value){
  return run(async()=>{
    if(!data.value&&props.initialId){
      try{await load(props.initialId)}
      catch(e){
        if((e as {code?:string}).code==='NOT_FOUND')throw new Error('这条问题已被删除。')
        throw e
      }
      emit('opened',props.initialId)
    }else await load(data.value?.question?.id,start)
  })
}
function publish(){
  const parent=data.value?.question?.id
  return run(async()=>{
    const post=await cloud<{id:number}>('/questions','POST',parent?{parent,body:reply.value}:{title:title.value,body:body.value})
    if(parent)reply.value=''
    else{title.value=body.value='';composing.value=false}
    try{await load(parent||post.id)}catch{error.value='已发布，暂时无法加载内容，请刷新。'}
  })
}
function remove(p:Post){
  if(!window.confirm(p.title?'删除这个问题及全部回复？':'删除这条回复？'))return
  run(async()=>{
    await cloud('/questions/'+p.id,'DELETE')
    if(p.title)await load(0,listOffset.value)
    else await load(data.value?.question?.id,data.value?.items.length===1?Math.max(0,offset.value-12):offset.value)
  })
}
onMounted(()=>refresh())
</script>
<template>
<section class="board">
  <div class="page-heading">
    <div><h1>学习问答</h1><p>遇到难题，先搜搜同学问过的问题。</p></div>
    <button v-if="data?.question||(!data&&initialId)" class="quiet" :disabled="busy" @click="run(()=>load(0,listOffset))"><Icon name="back"/>全部问题</button>
    <button v-else class="primary" :disabled="busy" @click="composing=!composing">{{composing?'收起':'＋ 提问'}}</button>
  </div>
  <p v-if="error" role="alert" class="banner warning">{{error}}</p>
  <form v-if="composing||data?.question" class="panel editor" @submit.prevent="publish">
    <template v-if="data?.question">
      <h2>{{data.question.title}}</h2>
      <small>{{data.question.author}} · {{date(data.question.created)}}
        <button v-if="admin||data.question.mine" type="button" :disabled="busy" @click="remove(data.question)">删除问题</button>
      </small>
      <p>{{data.question.body}}</p>
      <textarea v-model="reply" aria-label="回复" placeholder="分享你的思路或补充问题…" rows="3" maxlength="1000" :disabled="busy" required/>
    </template>
    <template v-else>
      <input v-model="title" aria-label="问题标题" placeholder="用一句话说明你卡在哪里" maxlength="80" :disabled="busy" required>
      <textarea v-model="body" aria-label="问题详情" placeholder="在哪一关？试过什么？实际结果是什么？" rows="5" maxlength="1000" :disabled="busy" required/>
    </template>
    <div class="bar"><small>用户名和内容对登录用户可见。请勿发布个人信息、密钥或完整作业。</small>
      <button class="primary" :disabled="busy||!(data?.question?reply.trim():title.trim()&&body.trim())">{{data?.question?'发布回复':'发布问题'}}</button>
    </div>
  </form>
  <section class="panel">
    <div class="bar">
      <h3 v-if="data?.question">回复 · 最新在前</h3>
      <form v-else class="bar" @submit.prevent="run(()=>load(0,0,search.trim()))">
        <input type="search" v-model="search" maxlength="80" placeholder="搜索问题标题" aria-label="搜索问题标题">
        <button class="quiet" :disabled="busy">搜索</button>
        <button type="button" class="quiet" :aria-pressed="mine" :disabled="busy" @click="run(()=>load(0,0,search.trim(),!mine))">我的提问</button>
      </form>
      <button class="text-action" :disabled="busy" @click="refresh()"><Icon name="refresh" :size="15"/> 刷新</button>
    </div>
    <p v-if="busy" role="status">加载中…</p>
    <div v-else-if="data&&!data.items.length" class="empty">{{data.question?'还没有回复':term?'没有匹配的问题，换个关键词试试。':'还没有问题，来发起第一个提问吧。'}}</div>
    <article v-for="p in data?.items" :key="p.id">
      <button v-if="p.title" class="topic" :disabled="busy" @click="run(()=>load(p.id))">
        <span><strong>{{p.title}}</strong><small>{{p.author}} · {{date(p.created)}}</small></span>
        <span class="tag">{{p.replies}} 回复</span>
      </button>
      <template v-else><small>{{p.author}} · {{date(p.created)}} <button v-if="admin||p.mine" :disabled="busy" @click="remove(p)">删除回复</button></small><p>{{p.body}}</p></template>
    </article>
    <div v-if="offset||data?.more" class="actions">
      <button class="quiet" :disabled="busy||!offset" @click="refresh(offset-12)">上一页</button>
      <button class="quiet" :disabled="busy||!data?.more" @click="refresh(offset+12)">下一页</button>
    </div>
  </section>
</section>
</template>
<style scoped>
.board{max-width:940px;margin:auto;overflow-wrap:anywhere}
.bar,.topic{display:flex;align-items:center;justify-content:space-between;gap:12px;flex-wrap:wrap}
.bar input,.editor input,.editor textarea{min-width:0;max-width:100%;border:1px solid #dcd5ec;border-radius:12px;padding:11px 14px;font:inherit}
.editor{display:grid;grid-template-columns:minmax(0,1fr);gap:14px;margin-bottom:18px}
.editor textarea{resize:vertical;line-height:1.6}
.panel p{white-space:pre-wrap;margin:10px 0}
small{display:block;color:var(--muted);font-size:13px}
small button{color:#ac354b}
article{border-top:1px solid var(--line);margin-top:16px;padding-top:16px}
.topic{width:100%;text-align:left;padding:4px 0;flex-wrap:nowrap}
.topic:hover strong{color:var(--accent)}
.topic small{margin-top:6px}
.tag{flex:none}
button[aria-pressed=true]{background:var(--accent);color:white}
</style>
