import { request } from './api'
import { escape as esc } from './editor'
import { reportAreas, reportKinds, reportLabels, reportPlatforms, type Issue } from '../../../packages/contracts/feedback'
import './feedback.css'

const endpoint='/api/admin/feedback'
const states={new:'待处理',investigating:'排查中',resolved:'已解决'}
type Status=keyof typeof states
type Entry=Issue & {createdAt:string;status:Status;similar:number}
type Page={items:Entry[];total:number;versions:string[]}
const pageSize=15
const date=(s:string)=>new Date(s).toLocaleString('zh-CN',{hour12:false})

export class FeedbackAdmin {
  private page=0
  private data?:Page
  private filters:Record<string,string>={status:'',kind:'',version:'',platform:''}

  constructor(status:Status|''=''){this.filters.status=status}
  async load(){
    const q=new URLSearchParams({...this.filters,limit:String(pageSize),offset:String(this.page*pageSize)})
    this.data=await request<Page>(endpoint+'?'+q)
    if(!this.data.items.length&&this.page>0){
      this.page=Math.max(0,Math.ceil(this.data.total/pageSize)-1)
      await this.load()
    }
  }
  async filter(key:string,value:string){
    if(!Object.hasOwn(this.filters,key))return
    this.filters[key]=value
    this.page=0
    await this.load()
  }
  async action(button:HTMLButtonElement){
    const {action,id,status}=button.dataset
    if(action==='feedback-tab')return this.filter('status',status??'')
    if(action==='feedback-prev')this.page=Math.max(0,this.page-1)
    else if(action==='feedback-next')this.page++
    else if(action==='feedback-status'&&id&&status&&Object.hasOwn(states,status)){
      await request(endpoint+'/'+encodeURIComponent(id),'PATCH',{status})
      await this.load()
      return '已将反馈 '+id.slice(0,8)+' 标为「'+states[status as Status]+'」。'
    }else return
    await this.load()
  }
  private select(key:string,label:string,options:Record<string,string>){
    return `<label>${label}<select data-feedback-filter="${key}"><option value="">全部</option>
      ${Object.entries(options).map(([k,v])=>`<option value="${esc(k)}" ${this.filters[key]===k?'selected':''}>${esc(v)}</option>`).join('')}</select></label>`
  }
  private row(r:Entry){
    const info=[reportPlatforms[r.platform],'v'+r.version,reportAreas[r.area]].map(esc).join(' · ')
    const next=r.status==='new'?['investigating','resolved']:r.status==='investigating'?['resolved','new']:['new']
    return `<article>
      <div class="issue-heading"><strong>${esc(reportKinds[r.kind])}${r.kind==='manual'?'':' · '+esc(reportLabels[r.category]??r.category)}</strong>
        <span class="badge ${r.status==='resolved'?'success':r.status==='new'?'pending':''}">${states[r.status]}</span>
        ${r.similar>1?`<span class="badge">相同报告 ${r.similar} 份</span>`:''}
        <small>编号 ${esc(r.id.slice(0,8))} · ${esc(date(r.createdAt))} 收到</small>
      </div>
      <p class="issue-meta">${info}${r.kind==='manual'?'':' · '+esc(date(r.occurredAt))+' 发生'}</p>
      ${r.description?`<p class="issue-body">${esc(r.description)}</p>`:''}
      ${r.frames?.length?`<details><summary>错误位置 · ${esc(r.frames[0])}</summary><pre>${esc(r.frames.join('\n'))}</pre></details>`:''}
      <div class="form-actions">${next.map(s=>`<button class="button small ${s===next[0]?'primary':''}" data-action="feedback-status" data-id="${esc(r.id)}" data-status="${s}">${s==='resolved'?'标为已解决':s==='new'?'重新打开':'开始排查'}</button>`).join('')}</div>
    </article>`
  }
  view(){
    if(!this.data)return '<p class="empty">请刷新反馈列表。</p>'
    const {total,items,versions}=this.data
    const last=Math.max(1,Math.ceil(total/pageSize))
    return `<section class="panel feedback-inbox">
      <div class="panel-heading"><div><h2>收件箱 · ${total}</h2><p>用户建议与异常报告保留 90 天。</p></div></div>
      <div class="inbox-tabs tabs" role="group" aria-label="处理状态">
        ${Object.entries({'':'全部',...states}).map(([k,v])=>`<button data-action="feedback-tab" data-status="${k}" aria-pressed="${this.filters.status===k}">${v}</button>`).join('')}
      </div>
      <details class="inbox-more" ${this.filters.kind||this.filters.platform||this.filters.version?'open':''}>
        <summary>按类型、平台或版本筛选</summary>
        <div class="issue-filters">${this.select('kind','类型',reportKinds)}${this.select('platform','平台',reportPlatforms)}${this.select('version','程序版本',Object.fromEntries(versions.map(v=>[v,'v'+v])))}</div>
      </details>
      ${items.length?items.map(i=>this.row(i)).join(''):'<div class="empty">当前没有符合条件的反馈。</div>'}
      ${last>1?`<div class="issue-pager"><button data-action="feedback-prev" class="button small" ${!this.page?'disabled':''}>上一页</button>
        ${this.page+1} / ${last}<button data-action="feedback-next" class="button small" ${this.page+1>=last?'disabled':''}>下一页</button></div>`:''}
    </section>`
  }
}
