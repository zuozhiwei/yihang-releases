<script setup lang="ts">
import {computed, nextTick, onMounted, ref, watch} from 'vue'
import Icon from './Icon.vue'
import brand from './assets/brand.svg'
import {isStudentWeb} from './api'

const props = defineProps<{busy:boolean; error:string; returning:boolean; retry:boolean}>()
const emit = defineEmits<{
  submit:[mode:'login'|'register',username:string,password:string]
  trial:[]; offline:[]; resume:[]; clear:[]
}>()
const island = isStudentWeb && import.meta.env.PROD
  ? '/home/island.c3c712986baa.webp'
  : new URL('../../../server/home/island.c3c712986baa.webp', import.meta.url).href
const registering = ref(false)
const username = ref(''), password = ref(''), confirmPassword = ref('')
const showPassword = ref(false)
const invalid = ref(''), field = ref('')
const form = ref<HTMLFormElement>()
const error = computed(()=>invalid.value || props.error)
function focusName(){
  if (window.matchMedia('(pointer:fine)').matches) form.value?.querySelector('input')?.focus({preventScroll:true})
}
onMounted(focusName)
function clear(){
  invalid.value = field.value = ''
  if (props.error) emit('clear')
}
function toggle(){
  registering.value = !registering.value
  password.value = confirmPassword.value = ''
  showPassword.value = false
  clear()
  nextTick(focusName)
}
function reject(key:string, text:string){
  field.value = key
  invalid.value = text
  form.value?.querySelector<HTMLInputElement>('input[name="'+key+'"]')?.focus()
}
function submit(){
  if(props.busy)return
  clear()
  const name = username.value.trim()
  if(!name)return reject('username','请输入用户名。')
  if(registering.value&&!/^[a-zA-Z0-9][a-zA-Z0-9._@+-]{2,79}$/.test(name))
    return reject('username','用户名为 3 至 80 位，以字母或数字开头，可使用 . _ @ + -')
  if(!password.value)return reject('password','请输入密码。')
  if(registering.value){
    const size = new TextEncoder().encode(password.value).length
    if(size<12 || size>256)return reject('password','密码长度为 12 至 256 字节，建议使用至少 12 个字母、数字或符号。')
    if(password.value!==confirmPassword.value)return reject('confirmPassword','两次输入的密码不一致。')
  }
  emit('submit', registering.value?'register':'login',name,password.value)
}
watch(()=>props.error,value=>{if(value){invalid.value='';showPassword.value=false}})
</script>
<template>
  <main class="auth-page">
    <header class="auth-bar">
      <div class="auth-brand"><img :src="brand" width="41" height="41" alt="">一行</div>
      <div class="auth-actions"><slot/>
      <button v-if="returning" type="button" class="back" :disabled="busy" @click="emit('resume')"><Icon name="back" :size="17"/>返回学习</button>
      <a v-else-if="isStudentWeb" class="back" href="/"><Icon name="back" :size="17"/>返回首页</a></div>
    </header>
    <div class="auth-body">
      <div class="auth-art" aria-hidden="true">
        <img :src="island" alt="" width="1536" height="1024" decoding="async">
        <p>从<strong>第一行代码</strong>开始<i></i></p>
      </div>
      <section class="auth-card" aria-labelledby="auth-heading">
        <h1 id="auth-heading">{{registering?'创建学习账号':'登录「一行」'}}</h1>
        <p class="auth-sub">{{returning?'登录或注册后，试学进度会合并到账号。':registering?'用同一个账号在网页和桌面端同步学习进度。':'登录后，继续上次的学习进度。'}}</p>
        <form ref="form" :key="String(registering)" novalidate @submit.prevent="submit" @input="clear" :aria-busy="busy">
          <div class="entry">
            <label for="student-name">用户名</label>
            <input id="student-name" name="username" type="text" v-model="username" autocomplete="username" autocapitalize="none" spellcheck="false" required
              :placeholder="registering?'3 至 80 位，以字母或数字开头':'请输入用户名'" :aria-invalid="field==='username'" :disabled="busy">
          </div>
          <div class="entry">
            <label for="student-password">密码</label>
            <div class="secret">
              <input id="student-password" name="password" v-model="password" :type="showPassword?'text':'password'" required
                :autocomplete="registering?'new-password':'current-password'" :placeholder="registering?'建议使用至少 12 个字母、数字或符号':'请输入密码'" :disabled="busy" :aria-invalid="field==='password'">
              <button type="button" :aria-label="showPassword?'隐藏密码':'显示密码'" :aria-pressed="showPassword" @click="showPassword=!showPassword">
                <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
                  <path d="M2 12s3.6-7 10-7 10 7 10 7-3.6 7-10 7S2 12 2 12Z"/><circle cx="12" cy="12" r="3"/><path v-if="showPassword" d="M3 3l18 18"/>
                </svg>
              </button>
            </div>
          </div>
          <div v-if="registering" class="entry">
            <label for="student-confirm">确认密码</label>
            <input id="student-confirm" name="confirmPassword" v-model="confirmPassword" :type="showPassword?'text':'password'" required
              autocomplete="new-password" placeholder="请再次输入密码" :disabled="busy" :aria-invalid="field==='confirmPassword'">
          </div>
          <div v-if="error" class="auth-error" role="alert">{{error}}</div>
          <button class="primary submit" type="submit" :disabled="busy">{{busy?'请稍候…':registering?'注册':'登录'}}</button>
        </form>
        <p class="switch">{{registering?'已有账号？':'还没有账号？'}}<button type="button" :disabled="busy" @click="toggle">{{registering?'去登录':'注册账号'}}</button></p>
        <div v-if="!returning" class="choices">
          <button v-if="retry" type="button" :disabled="busy" @click="emit('trial')"><Icon name="refresh" :size="16"/>重新连接</button>
          <button v-else type="button" :disabled="busy" @click="emit('trial')"><Icon name="map" :size="17"/>游客试学</button>
          <button v-if="!isStudentWeb" type="button" :disabled="busy" @click="emit('offline')"><Icon name="folder" :size="17"/>离线练习</button>
        </div>
      </section>
    </div>
  </main>
</template>
<style scoped>
.auth-page{min-height:100vh;min-height:100dvh;background:linear-gradient(110deg,#f1edff 0%,#f8f6ff 53%,#fcfcff);color:#211d3e;display:flex;flex-direction:column;isolation:isolate;position:relative}
.auth-page::before{content:"";position:absolute;inset:0;z-index:-1;pointer-events:none;background-image:linear-gradient(#795dc80e 1px,transparent 1px),linear-gradient(90deg,#795dc80e 1px,transparent 1px);background-size:34px 34px;mask-image:linear-gradient(100deg,black,transparent 86%)}
.auth-bar,.auth-body{width:min(1120px,90%);margin-inline:auto}
.auth-bar,.auth-brand,.back,.choices,.choices button{display:flex;align-items:center}
.auth-bar{min-height:94px;justify-content:space-between}
.auth-actions{display:flex;align-items:center;gap:12px}.auth-brand{gap:10px;font-size:25px;font-weight:850;letter-spacing:.04em}
.back{color:#514971;text-decoration:none;gap:7px;font-size:14px;font-weight:650;padding:10px 0}
.auth-body{flex:1;display:grid;grid-template-columns:minmax(0,1.32fr) minmax(388px,438px);gap:clamp(28px,6vw,92px);align-items:center;padding:24px 1.2% clamp(64px,11vh,134px)}
.auth-art{text-align:center;min-width:0}
.auth-art img{width:108%;height:auto;display:block;margin-left:-4%;filter:drop-shadow(0 20px 22px #47299214)}
.auth-art p{font-weight:780;font-size:clamp(21px,2vw,30px);letter-spacing:-.035em;margin-top:18px}
.auth-art strong{color:#6743db;font-weight:inherit}
.auth-art i{display:inline-block;background:#ffb236;height:.12em;width:.53em;margin-left:5px}
.auth-card{background:white;box-shadow:0 18px 56px #3c297a0d,0 2px 4px #3c297a06;border:1px solid #e6e1f4;border-radius:24px;padding:38px 40px 26px}
h1{font-size:30px;letter-spacing:-.04em;line-height:1.35}
.auth-sub,.switch{color:#6c6581;font-size:14px;margin-top:8px}
form{display:grid;gap:19px;margin-top:28px}
label{display:block;font-size:14px;margin:0 0 8px;color:#332c4d}
.entry input:not([type=checkbox]){border-color:#dbd7e8;padding:0 14px;height:47px;font-size:15px;color:#25213e;border-radius:10px}
.entry input::placeholder{color:#908aa3;font-size:14px}
.entry input:focus{border-color:#8b71de;outline:3px solid #7957ef1c;outline-offset:0}
.entry input[aria-invalid=true]{border-color:#c45544}
.secret{position:relative}
.secret input:not([type=checkbox]){padding-right:46px}
.secret button{color:#736d88;position:absolute;top:4px;bottom:4px;right:4px;width:40px;display:grid;place-items:center;border-radius:7px}
.secret svg{width:20px;height:20px}
.auth-error{color:#a8342e;background:#fff1f0;padding:9px 12px;font-size:13px;line-height:1.55;border-radius:9px;overflow-wrap:anywhere}
.submit{height:47px;font-size:16px;margin:4px 0;border-radius:11px}
.switch{margin:17px 0 0;text-align:center}
.switch button{color:#5b39c7;font-weight:680;padding:4px}
.switch button:hover{text-decoration:underline}
.choices{justify-content:center;gap:26px;border-top:1px solid #ece8f6;padding-top:16px;margin-top:19px}
.choices button{gap:7px;font-size:14px;color:#595172;font-weight:640;padding:7px}
.back:hover,.choices button:hover,.secret button:hover{color:#6545cb}
@media(max-width:840px){
  .auth-art{display:none}
  .auth-body{display:flex;justify-content:center;padding:12px 0 56px}
  .auth-card{width:min(440px,100%)}
}
@media(max-width:520px){
  .auth-bar{min-height:76px}
  .auth-brand{font-size:19px;gap:7px}
  .auth-brand img{width:35px;height:35px}
  .auth-card{padding:28px 22px 21px;border-radius:20px}
  h1{font-size:26px}
  form{margin-top:24px;gap:16px}
  .entry input:not([type=checkbox]){font-size:16px}
}
@media(max-height:710px){.auth-body{padding-block:12px 36px}.auth-bar{min-height:68px}.auth-card{padding-block:24px 18px}}
</style>
