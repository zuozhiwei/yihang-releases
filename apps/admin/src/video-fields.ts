import type { Link } from './api'

// One textarea per video keeps newlines in copied iframe code intact.
export function readVideoFields(form: FormData, previous: readonly Link[] | undefined, normalize: (source: string) => string | undefined) {
  if (!form.has('videoSource')) return { videos: previous, errors: [] }
  const titles = form.getAll('videoTitle')
  const videos: Link[] = []
  const errors = form.getAll('videoSource').map((value, index) => {
    const source = String(value).trim()
    const title = String(titles[index] ?? '').trim()
    if (!source) return title ? '请填写视频地址或嵌入代码，或移除这条视频。' : ''

    // Earlier imports could contain other Bilibili page URLs. Leave those
    // links untouched unless the editor replaces the source.
    const url = previous?.find(link => link.url === source)?.url ?? normalize(source)
    if (!url && /\bb23\.tv\//i.test(source)) return '请先打开 B 站短链接，再复制浏览器地址栏中的视频页长链接。'
    if (!url) return '无法识别视频。请粘贴完整的 B 站 iframe 嵌入代码、视频页长链接或 BV 号。'
    videos.push({ title: title || '教学视频', url })
    return ''
  })
  return { videos, errors }
}
