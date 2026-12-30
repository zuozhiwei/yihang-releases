import type {Submission} from './model'

export function replayInProgress(entry?:Submission) {
  return entry?.status==='verification_pending' && (entry.replay?.state==='queued'||entry.replay?.state==='running')
}

export function mayRetry(entry:Submission) {
  return entry.status==='verification_pending' && (!entry.replay || entry.replay.state==='unavailable')
}

// A watcher owns one request chain for one submission. Requests never overlap.
// Stopping a watcher also invalidates a response already in the browser queue.
export function pollReplay(
  id:string,
  read:(signal:AbortSignal)=>Promise<Submission>,
  update:(entry:Submission)=>void,
  timedOut:()=>void,
){
  const controller=new AbortController()
  const signal=controller.signal
  let timer:ReturnType<typeof setTimeout>
  const deadline=setTimeout(()=>{
    stop()
    timedOut()
  },240_000)
  function stop(){
    controller.abort()
    clearTimeout(timer)
    clearTimeout(deadline)
  }
  async function tick(){
    if(signal.aborted)return
    let entry:Submission
    try {
      entry=await read(signal)
      if(entry.id!==id)throw new Error('提交编号不匹配')
    } catch {
      if(!signal.aborted)timer=setTimeout(tick,6000)
      return
    }
    if(signal.aborted)return
    if(replayInProgress(entry))timer=setTimeout(tick,3000)
    else stop()
    update(entry)
  }
  timer=setTimeout(tick,1500)
  return stop
}
