import type {Batch,Me,PracticeResult,Record} from './model'
import type {MicroState} from '../../../../packages/contracts/micro'

export function resumeIndex(state:MicroState,total:number){
  if(!state.completed)return state.nextIndex
  const retry=state.retryIndex
  return retry!==undefined&&Number.isInteger(retry)&&retry>=0&&retry<total?retry:0
}

export function isMicro(task?:Record){
  return task?.kind==='micro'||task?.evaluation==='micro'
}

export function passedVersion(me:Me|undefined,task:Record){
  return !!me?.completion?.some(c=>c.taskId===task.id&&c.taskVersion===task.taskVersion)
}

// A local result can advance the map immediately. Only the server grants XP.
export function recordPractice(user:Me,item:Record,result:PracticeResult){
  if(!isMicro(item)||item.taskVersion!==result.taskVersion)return
  user.practice=result.practice
  if(result.offline)user.offline=true
  else user.xp+=result.awardedXp
  if(!user.progress?.some(p=>p.taskId===item.id))user.progress=[{taskId:item.id},...user.progress??[]]
  if(result.completed&&!passedVersion(user,item)){
    user.completion=[...user.completion?.filter(c=>c.taskId!==item.id)??[],{taskId:item.id,taskVersion:result.taskVersion}]
  }
}

// Task order restarts at each stage. Both the badge list and the class assignment
// picker should follow the same route as the student map.
export function stageGroups(catalog?:Batch){
  const sorted=(records?:Record[])=>[...(records??[])].sort((a,b)=>(a.order??0)-(b.order??0))
  const tasks=sorted(catalog?.upserts.tasks)
  return sorted(catalog?.upserts.stages).map(stage=>({
    stage,items:tasks.filter(task=>task.stageId===stage.id),
  }))
}

export type Chapter={items:Record[];challenge?:Record}
// Respect the published order. A chapter ends with the next regular challenge.
export function chapters(tasks:Record[]):Chapter[]{
  if(!tasks.some(isMicro))return [{items:tasks}]
  const parts:Chapter[]=[]
  let items:Record[]=[]
  for(const task of tasks){
    items.push(task)
    if(!isMicro(task)){
      parts.push({items,challenge:task})
      items=[]
    }
  }
  if(items.length)parts.push({items})
  return parts
}

export function chapterAwards(tasks:Record[],me?:Me){
  const stages=new Map<string,Record[]>()
  for(const task of tasks){
    if(!task.stageId)continue
    if(!stages.has(task.stageId))stages.set(task.stageId,[])
    stages.get(task.stageId)!.push(task)
  }
  return [...stages.values()].flatMap(chapters).flatMap(({items,challenge})=>{
    if(!challenge||!items.some(isMicro))return []
    const passed=items.filter(item=>passedVersion(me,item)).length
    return [{id:challenge.id,title:challenge.title,passed,total:items.length,awarded:passed===items.length}]
  })
}
