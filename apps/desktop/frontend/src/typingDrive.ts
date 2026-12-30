// The chase is visual only. The server still scores correct letters and
// completed words over a full minute, regardless of the selected difficulty.
export const windowMs=2400
export const lapMeters=400
export const headStart=40
export const difficulties={
  easy:  {label:'入门',speed:2},
  normal:{label:'标准',speed:5},
  hard:  {label:'挑战',speed:10},
} as const
export type Difficulty=keyof typeof difficulties
export const gears=[
  {id:'walk',      label:'步行',  threshold:0,  step:2.2},
  {id:'bike',      label:'自行车',threshold:20, step:2.7},
  {id:'motorbike', label:'摩托车',threshold:35, step:3.3},
  {id:'car',       label:'汽车',  threshold:50, step:4.0},
] as const
export type Gear=typeof gears[number]['id']

export function levelAt(wpm:number){
  let index=0
  while(index+1<gears.length && wpm>=gears[index+1].threshold)index++
  return index
}

export class TypingDrive {
  private hits:number[]=[]
  private now=0
  private strokes:{end:number;deceleration:number}[]=[]
  readonly difficulty:Difficulty
  peakWpm=0
  officer=0
  thief=headStart
  catches=0

  constructor(difficulty:Difficulty='easy'){
    this.difficulty=difficulty
  }

  get wpm(){return this.hits.length*12000/windowMs}
  get level(){return levelAt(this.wpm)}
  get moving(){return this.strokes.length>0}
  // Forward arc to the raccoon. Passing the start line never resets a chase.
  get gap(){return ((this.thief-this.officer)%lapMeters+lapMeters)%lapMeters}

  hit(nowMs:number,wordEnd=false){
    this.update(nowMs)
    if(this.now>=60000)return
    this.hits.push(this.now)
    this.peakWpm=Math.max(this.peakWpm,this.wpm)
    // Each correct key contributes a fixed distance under a linearly decaying
    // velocity. Stretch the final letter across the glance at the next word.
    // A new hit adds to the remaining momentum without cancelling it.
    const duration=wordEnd?800:400
    this.strokes.push({end:this.now+duration,deceleration:2*gears[this.level].step/(duration*duration)})
  }

  update(nowMs:number){
    const target=Math.min(nowMs,60000)
    const escape=difficulties[this.difficulty].speed/1000
    while(this.now<target){
      let end=target,velocity=0,deceleration=0
      for(const s of this.strokes){
        end=Math.min(end,s.end)
        velocity+=(s.end-this.now)*s.deceleration
        deceleration+=s.deceleration
      }
      const dt=end-this.now
      // Until the next stroke expires, relative velocity only decreases.
      // Test maximum gain inside the interval, not just its end: a coasting
      // officer can reach the thief and slow down again between two frames.
      if(velocity>escape){
        const closing=velocity-escape
        const t=Math.min(dt,closing/deceleration)
        const gain=t*(closing-deceleration*t/2)
        const gap=this.gap
        if(gain>=gap){
          const captures=1+Math.floor((gain-gap)/headStart)
          this.catches+=captures
          this.thief+=captures*headStart
        }
      }
      this.officer+=dt*(velocity-deceleration*dt/2)
      this.thief+=dt*escape
      this.now=end
      for(let i=this.strokes.length-1;i>=0;i--){
        if(this.strokes[i].end<=end)this.strokes.splice(i,1)
      }
    }
    while(this.hits.length && this.now-this.hits[0]>=windowMs)this.hits.shift()
  }
}
