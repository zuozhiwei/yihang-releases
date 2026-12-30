import MarkdownIt from 'markdown-it'
import DOMPurify from 'dompurify'
import {createCourseMarkdown} from '../../../../packages/contracts/markdown'
const markdown = new MarkdownIt({html:false, linkify:true})
markdown.validateLink = (value) => /^https:\/\//i.test(value) || value.startsWith('#')
export const renderMarkdown = createCourseMarkdown(markdown, (html, options) => DOMPurify.sanitize(html, options))

export const isStudentWeb=import.meta.env.MODE==='student'
export async function desktop<T>(action: string, args: object = {}, signal?:AbortSignal): Promise<T> {
  if(isStudentWeb)return await (await import('./web')).webAction(action,args,signal) as T
  const response = await fetch('/_apprentice', {signal,method:'POST', headers:{'Content-Type':'application/json'}, body:JSON.stringify({action, ...args})})
  const value = await response.json()
  if (!response.ok) throw Object.assign(new Error(value.message ?? '请求失败'),{code:value.code})
  return value as T
}
export function cloud<T>(path: string, method = 'GET', value?: object, signal?:AbortSignal): Promise<T> {
  return desktop<T>('cloud',{path:'/api'+path,method,value},signal)
}
export async function external(value: string) {
  if (!/^https:\/\//i.test(value)) return
  if (isStudentWeb || location.protocol === 'http:' && ['localhost','127.0.0.1','[::1]'].includes(location.hostname) && location.port) {
    window.open(value,'_blank','noopener,noreferrer')
  } else await desktop('external',{path:value})
}
export function message(e: unknown) {
  return e instanceof Error ? e.message : '操作失败，请重试'
}
