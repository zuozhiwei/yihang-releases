import {createApp} from 'vue'
import App from './App.vue'
import './style.css'
import './learning-map.css'
import {recordError,startDiagnostics} from './diagnostics'

startDiagnostics()
const app=createApp(App)
app.config.errorHandler=(error)=>{
  recordError(error,'VueError')
  if(import.meta.env.DEV)console.error(error)
}
app.mount('#app')
