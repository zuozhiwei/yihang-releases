import {selectCourseSteps, type CoursePlatform} from './coursePlatform'
import {adaptLegacyCourse} from './legacyCourseSteps'

type VideoLink = { title: string; url: string }
type Player = { src: string; original: string; title: string; referrerPolicy: ReferrerPolicy }
type RenderEnvironment = { players: (Player | undefined)[] }

type InlineState = {
  src: string
  pos: number
  posMax: number
  env: unknown
  push(type: string, tag: string, nesting: -1 | 0 | 1): { content: string }
}

type MarkdownParser = {
  inline: { ruler: { before(before: string, name: string, rule: (state: InlineState, silent: boolean) => boolean): void } }
  render(value: string, environment: RenderEnvironment): string
  set(options: { html: false }): unknown
}

type Purifier = (html: string, options: { FORBID_TAGS: string[]; ALLOW_DATA_ATTR: boolean }) => string

const embed = /^<iframe(?=[\t\n\r />])(?:[^<>"']|"[^"]*"|'[^']*')*>\s*<\/iframe\s*>/i
const videoID = /^BV[\dA-Za-z]{5,20}$/
const decimal = /^\d{1,15}$/

function httpsURL(value: string) {
  const source = value.trim()
  // Bilibili's copied embed code may use a scheme-relative address.
  if (!/^https:\/\//i.test(source) && !source.startsWith('//')) return
  try {
    const url = new URL(source.startsWith('//') ? 'https:' + source : source)
    if (url.protocol === 'https:' && !url.port && !url.username && !url.password) return url
  } catch {
    return
  }
}

function bilibiliID(url: URL) {
  const bvid = url.searchParams.get('bvid') ?? ''
  const aid = url.searchParams.get('aid') ?? ''
  if (videoID.test(bvid)) return { key: 'bvid', value: bvid, path: bvid }
  if (decimal.test(aid)) return { key: 'aid', value: aid, path: 'av' + aid }
}

function resolvePlayer(source: string, title: string): Player | undefined {
  const url = httpsURL(source)
  if (!url) return
  if (url.hostname === 'player.bilibili.com' && url.pathname === '/player.html') {
    const id = bilibiliID(url)
    if (!id) return
    const src = new URL('https://player.bilibili.com/player.html')
    src.searchParams.set(id.key, id.value)
    const cid = url.searchParams.get('cid') ?? ''
    if (decimal.test(cid)) src.searchParams.set('cid', cid)
    const page = url.searchParams.get('p') || url.searchParams.get('page') || ''
    if (/^[1-9]\d{0,8}$/.test(page)) {
      src.searchParams.set('p', page)
      src.searchParams.set('page', page)
    }
    src.searchParams.set('isOutside', 'true')
    src.searchParams.set('autoplay', '0')
    const original = new URL('https://www.bilibili.com/video/' + id.path)
    if (src.searchParams.has('p')) original.searchParams.set('p', page)
    return { src: src.href, original: original.href, title, referrerPolicy: 'no-referrer' }
  }

  if (['www.youtube.com', 'www.youtube-nocookie.com'].includes(url.hostname)) {
    const id = /^\/embed\/([\w-]{11})$/.exec(url.pathname)?.[1]
    if (!id) return
    const src = new URL('https://www.youtube-nocookie.com/embed/' + id)
    const start = url.searchParams.get('start') ?? ''
    if (decimal.test(start)) src.searchParams.set('start', start)
    return { src: src.href, original: 'https://www.youtube.com/watch?v=' + id, title, referrerPolicy: 'strict-origin-when-cross-origin' }
  }

  if (url.hostname === 'player.vimeo.com') {
    const id = /^\/video\/(\d{1,15})$/.exec(url.pathname)?.[1]
    if (!id) return
    const src = new URL('https://player.vimeo.com/video/' + id)
    const hash = url.searchParams.get('h') ?? ''
    if (/^[\da-f]{6,64}$/i.test(hash)) src.searchParams.set('h', hash)
    src.searchParams.set('dnt', '1')
    const original = 'https://vimeo.com/' + id + (src.searchParams.has('h') ? '/' + hash : '')
    return { src: src.href, original, title, referrerPolicy: 'strict-origin-when-cross-origin' }
  }
}

function parseEmbed(value: string) {
  // Template contents are inert, including iframe and image network loads.
  const template = document.createElement('template')
  template.innerHTML = value
  const frame = template.content.firstElementChild
  if (frame?.localName !== 'iframe') return
  return resolvePlayer(frame.getAttribute('src') ?? '', cleanTitle(frame.getAttribute('title')))
}

function cleanTitle(title: string | null) {
  return title?.trim().slice(0, 140) || '教程视频'
}

function videoToken(state: InlineState, silent: boolean) {
  if (state.src[state.pos] !== '<') return false
  const tag = embed.exec(state.src.slice(state.pos, Math.min(state.pos + 8192, state.posMax)))?.[0]
  if (!tag) return false
  if (!silent) {
    const players = (state.env as RenderEnvironment).players
    const index = players.push(parseEmbed(tag)) - 1
    state.push('html_inline', '', 0).content = `<span class="course-video-slot">${index}</span>`
  }
  state.pos += tag.length
  return true
}

function platformLink(url: string, text: string) {
  const anchor = document.createElement('a')
  anchor.href = url
  anchor.textContent = text
  anchor.target = '_blank'
  anchor.rel = 'noreferrer noopener'
  return anchor
}

function videoElement(player: Player | undefined) {
  const box = document.createElement('span')
  if (!player) {
    box.className = 'course-video-unavailable'
    box.textContent = '无法嵌入此视频，请检查播放器地址。'
    return box
  }

  box.className = 'course-video'
  const frame = document.createElement('iframe')
  frame.title = player.title
  frame.loading = 'lazy'
  frame.referrerPolicy = player.referrerPolicy
  frame.setAttribute('sandbox', 'allow-scripts allow-same-origin allow-presentation')
  frame.setAttribute('allow', 'fullscreen; encrypted-media')
  frame.src = player.src
  box.append(frame, platformLink(player.original, '在视频原站打开'))
  return box
}

function bilibiliPage(url: URL, title: string) {
  if (!['www.bilibili.com', 'bilibili.com', 'm.bilibili.com'].includes(url.hostname)) return
  const id = /^\/video\/(BV[\dA-Za-z]{5,20}|av\d{1,15})\/?$/.exec(url.pathname)?.[1]
  if (!id) return
  const player = new URL('https://player.bilibili.com/player.html')
  player.searchParams.set(id.startsWith('BV') ? 'bvid' : 'aid', id.startsWith('BV') ? id : id.slice(2))
  for (const key of ['cid', 'p', 'page']) {
    const value = url.searchParams.get(key)
    if (value) player.searchParams.set(key, value)
  }
  return resolvePlayer(player.href, title)
}

// Keep the existing page-link contract for cached courses and older clients.
// Do not persist and replay pasted attributes, HTML, or tracking parameters.
export function normalizeCourseVideo(source: string): string | undefined {
  const text = source.trim()
  if (!text || text.length > 8192) return
  let player: Player | undefined
  if (text.startsWith('<')) {
    if (embed.exec(text)?.[0] !== text) return
    player = parseEmbed(text)
  } else {
    const url = httpsURL(videoID.test(text) ? 'https://www.bilibili.com/video/' + text : text)
    if (url) player = bilibiliPage(url, '') ?? resolvePlayer(url.href, '')
  }
  if (!player || new URL(player.src).hostname !== 'player.bilibili.com') return
  const page = new URL(player.original)
  const cid = new URL(player.src).searchParams.get('cid')
  if (cid) page.searchParams.set('cid', cid)
  return page.href
}

function linkedVideo(link: VideoLink) {
  const url = httpsURL(link.url)
  if (!url) return
  const title = cleanTitle(link.title)
  const player = bilibiliPage(url, title) ?? resolvePlayer(url.href, title)
  if (!player) return platformLink(url.href, title)
  const element = videoElement(player)
  if (title !== '教学视频' && title !== '教程视频') {
    const label = document.createElement('span')
    label.className = 'course-video-title'
    label.textContent = title
    element.prepend(label)
  }
  return element
}

// Keep raw HTML disabled in MarkdownIt. Only input parsed as a video token can
// produce a frame, and frames are built from validated data after sanitization.
export function createCourseMarkdown(markdown: MarkdownParser, purify: Purifier) {
  markdown.set({ html: false })
  markdown.inline.ruler.before('html_inline', 'course_video', videoToken)
  return (body: string | undefined, videos: readonly VideoLink[] = [], id?: string, platform?: CoursePlatform) => {
    const environment: RenderEnvironment = { players: [] }
    const text = selectCourseSteps(adaptLegacyCourse(body ?? '', id), platform)
    const html = purify(markdown.render(text, environment), {
      FORBID_TAGS: ['style', 'iframe', 'form'],
      ALLOW_DATA_ATTR: false,
    })
    if (!environment.players.length && !videos.length) return html

    const template = document.createElement('template')
    template.innerHTML = html
    for (const slot of template.content.querySelectorAll<HTMLSpanElement>('span.course-video-slot')) {
      const player = environment.players[Number(slot.textContent)]
      slot.replaceWith(videoElement(player))
    }
    const linked = videos.map(linkedVideo).filter((element): element is HTMLElement => !!element)
    if (linked.length) {
      const heading = document.createElement('span')
      heading.className = 'course-video-heading'
      heading.textContent = '教学视频'
      template.content.append(heading, ...linked)
    }
    return template.innerHTML
  }
}
