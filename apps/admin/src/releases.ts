import { apiURL, privateRelease, request, uploadRelease, type List } from './api'
import { area, escape as esc, get, input } from './editor'
import { packageInfo, platforms, readSignature, releaseFiles, releaseVersion, updateMode, type Platform } from './release-fields'
import './releases.css'

const icons: Record<Platform, string> = {
  'windows-x64': '<rect x="3" y="4" width="18" height="12" rx="2"/><path d="M12 16v4m-4 0h8"/>',
  'windows-x64-portable': '<rect x="6" y="8" width="12" height="14" rx="2"/><path d="M8 8V2h8v6m-6-3v1m4-1v1m-4 12h4"/>',
  'macos-x64': '<rect x="4" y="4" width="16" height="13" rx="2"/><path d="M4 17l-2 3h20l-2-3M10 7h4"/>',
  'macos-arm64': '<rect x="4" y="4" width="16" height="13" rx="2"/><path d="M4 17l-2 3h20l-2-3M10 7h4"/>',
}
type Release = {
  id: string
  platform: Platform
  version: string
  filename: string
  size: number
  sha256: string
  signature?: string
  notes: string
  published: boolean
  createdAt: string
  url: string
  github?: boolean
  localCopy?: boolean
}

const githubRepo = 'https://github.com/zuozhiwei/yihang-releases'
const endpoint = '/api/admin/releases'
const homepage = ((!import.meta.env.VITE_ALLSTACK_API && import.meta.env.DEV) ? 'http://127.0.0.1:8080' : apiURL('')) + '/#download'
const size = (bytes: number) => (bytes / 1024 / 1024).toFixed(1) + ' MiB'
const date = new Intl.DateTimeFormat('zh-CN', { dateStyle: 'medium', timeStyle: 'short' })
const updateLabels = {
  stable: '稳定版 · 支持应用内更新',
  beta: 'Beta · 支持应用内更新',
  preview: '预发布版 · 仅手动下载',
  manual: '无更新签名 · 仅手动下载',
}

function versionRow(item: Release, batch: boolean) {
  const mode = updateMode(item.version, item.signature)
  const button = (command: string, label: string, style = '') =>
    `<button type="button" data-id="${esc(item.id)}" data-action="release-${command}" class="button small ${style}">${label}</button>`
  const link = item.github && item.url.startsWith(githubRepo + '/releases/download/')
    ? `<a class="button small" href="${esc(item.url)}" rel="noreferrer">下载</a>`
    : item.published && item.url?.startsWith('/downloads/')
    ? `<a class="button small" href="${esc(apiURL(item.url))}" download="${esc(item.filename)}" rel="noreferrer">下载</a>`
    : button('download', '下载')
  return `<li class="release-row">
    <div class="release-title">
      <h3>v${esc(item.version)}</h3>
      ${item.published ? '<span class="badge success">首页使用中</span>' : '<span class="badge">未发布</span>'}
      <span class="badge ${mode === 'stable' ? 'success' : 'pending'}">${updateLabels[mode]}</span>
    </div>
    <p class="release-file">${esc(item.filename)}</p>
    <p class="muted">${size(item.size)} · ${date.format(new Date(item.createdAt))} · ${item.github
      ? `<a href="${githubRepo}/releases/tag/v${encodeURIComponent(item.version)}" target="_blank" rel="noreferrer">GitHub Releases ↗</a>`
      : '本站存储'}</p>
    ${item.github && item.localCopy && item.version === '26.12.25-beta.2' ? '<p class="muted">保留本站副本，供 Beta.1 过渡更新。</p>' : ''}
    ${item.notes ? `<p class="release-notes">${esc(item.notes)}</p>` : ''}
    <details><summary>SHA-256 校验值</summary><code>${esc(item.sha256)}</code></details>
    <div class="form-actions">
      ${item.published ? link + button('unpublish', '下架', 'danger') :
        (batch ? button('batch', '发布全部平台', 'primary') : '') +
        button('publish', batch ? '仅发布此平台' : '发布到首页', batch ? '' : 'primary') + link + button('delete', '删除', 'danger')}
    </div>
  </li>`
}

export class ReleaseAdmin {
  private platform: Platform = 'windows-x64'
  private items: Release[] | null = null

  async load() {
    this.items = null
    this.items = (await request<List<Release>>(endpoint)).items ?? []
  }

  private current(platform: string) {
    return this.items?.find(item => item.platform === platform && item.published)
  }

  private batch(version: string) {
    return (this.items ?? []).filter(item => item.github && item.version === version)
  }

  private completeBatch(version: string) {
    const batch = this.batch(version)
    const legacy = version === '26.12.25-beta.1' || version === '26.12.25-beta.2'
    return Object.keys(platforms).every(platform =>
      (legacy && platform === 'macos-x64') || batch.some(item => item.platform === platform))
  }

  async importGitHub(values: FormData) {
    const tag = get(values, 'tag').replace(/^v/, '')
    if (!/^\d+\.\d+\.\d+(-beta\.[1-9]\d*)?$/.test(tag)) throw new Error('请填写版本标签，例如 v26.12.25-beta.2。')
    const result = await request<List<Release>>(endpoint + '/github/import', 'POST', {tag: 'v' + tag})
    await this.load()
    return `已核对 v${tag} 的 ${result.items.length} 个安装包。首页保持原样，可在版本记录中发布。`
  }

  selectFiles(field: HTMLInputElement) {
    const form = field.form!
    const files = Array.from(form.querySelector<HTMLInputElement>('input[name=file]')!.files ?? [])
    const extra = form.querySelector<HTMLInputElement>('input[name=signatureFile]')!
    const summary = form.querySelector<HTMLElement>('[data-selected-files]')!
    const error = form.querySelector<HTMLElement>('.release-error')!
    error.textContent = summary.textContent = ''
    if (field.name === 'file') {
      extra.value = ''
      const supplement = files.length === 1 && !/\.sig$/i.test(files[0].name)
      extra.closest('label')!.classList.toggle('hidden', !supplement)
      extra.disabled = !supplement
      const version = form.querySelector<HTMLInputElement>('input[name=version]')!
      if (!version.value || version.value === version.dataset.suggested) {
        version.value = version.dataset.suggested = files.map(f => packageInfo(f.name)).find(Boolean)?.version ?? ''
      }
    }
    if (!files.length || (!extra.disabled && !extra.files?.length)) return
    try {
      const { file } = releaseFiles(new FormData(form))
      summary.textContent = `${file.name} · 已选配套签名，上传时校验。`
    } catch (e) {
      error.textContent = e instanceof Error ? e.message : '请重新选择安装包和签名。'
    }
  }

  view() {
    if (!this.items) return '<div class="panel empty">未能读取安装包，请点击上方的「刷新」重试。</div>'
    const channel = platforms[this.platform]
    const records = this.items.filter(item => item.platform === this.platform)
      .sort((a, b) => Number(b.published) - Number(a.published) || b.createdAt.localeCompare(a.createdAt))
    return `<section class="releases">
      <div class="release-overview">
        <h2>首页下载与客户端更新</h2>
        <a href="${esc(homepage)}" target="_blank" rel="noopener noreferrer">查看首页 ↗</a>
      </div>
      <div class="release-platforms" role="group" aria-label="选择安装包平台">
        ${Object.entries(platforms).map(([key, platform]) => {
          const active = this.current(key)
          return `<button type="button" data-action="release-platform" data-platform="${key}" aria-pressed="${key === this.platform}">
            <svg viewBox="0 0 24 24" aria-hidden="true" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round">${icons[key as Platform]}</svg>
            <span><strong>${platform.title}</strong>
              <small>${active ? `v${esc(active.version)} · ${size(active.size)}` : '暂未发布'}</small>
            </span>
          </button>`
        }).join('')}
      </div>
      <div class="release-grid">
        <section class="panel editor">
          <div class="panel-heading"><div><h2>从 GitHub 导入</h2>
            <p><a href="${githubRepo}/releases" target="_blank" rel="noreferrer">zuozhiwei/yihang-releases ↗</a></p>
          </div></div>
          <details class="release-local"><summary>导入新版本</summary><form data-form="release-github">
            ${input('tag', 'Release 标签', '', 'placeholder="v26.12.25-beta.2" maxlength="65" required autocomplete="off"')}
            <p class="muted">一次导入 Windows 安装版、便携版和两款 Mac 安装包及更新说明。文件留在 GitHub，核对签名后可在版本记录中发布。</p>
            <button class="button primary" type="submit">导入并校验</button>
            <p class="release-error" role="alert"></p>
          </form></details>
          <details class="release-local">
          <summary>上传到本站</summary>
          <p class="muted">${channel.title} · ${channel.extension} · 最大 1 GiB。下载会使用本站带宽。</p>
          <form data-form="release">
            <fieldset>
              <input type="hidden" name="platform" value="${this.platform}">
              <label class="field"><span>安装包与更新签名</span>
                <input type="file" name="file" accept="${channel.extension},.sig" multiple required aria-describedby="release-help">
              </label>
              <p id="release-help" class="muted">可同时选择 ${channel.extension} 安装包和同名的 ${channel.extension}.sig 签名文件，也可先选安装包，再补选签名。</p>
              <label class="field hidden"><span>补选更新签名</span>
                <input type="file" name="signatureFile" accept=".sig" disabled required>
              </label>
              <p data-selected-files role="status"></p>
              ${input('version', '版本号', '', 'placeholder="例如 26.12.25-beta.1" maxlength="64" required autocomplete="off"')}
              ${area('notes', '更新说明（可选）', '', 4, 'placeholder="向学员介绍新功能和修复的问题" maxlength="2000"')}
              <p class="muted">上传后仅管理员可下载。核对后在版本记录中发布。更新说明会显示在学生的更新提示中。</p>
              <button class="button primary" type="submit">上传安装包</button>
            </fieldset>
            <div class="release-progress" hidden>
              <progress max="100" value="0" aria-label="上传进度"></progress>
              <div><output>正在上传…</output><button type="button" class="button small" data-cancel>取消上传</button></div>
            </div>
            <p class="release-error" role="alert"></p>
          </form>
          </details>
        </section>
        <section class="panel">
          <div class="panel-heading"><div><h2>版本记录 · ${records.length}</h2>
            <p>每个平台提供一个版本。发布后替换首页下载和更新提示，也可以重新发布历史版本。</p>
            <p>下架只影响官网和更新提示，GitHub 上的附件仍可公开下载。</p>
          </div></div>
          ${records.length ? `<ul>${records.map(item => versionRow(item, !!item.github && this.completeBatch(item.version))).join('')}</ul>` :
            '<div class="empty">这个平台尚未上传安装包。</div>'}
        </section>
      </div>
    </section>`
  }

  async upload(form: HTMLFormElement, values: FormData) {
    const { file, signature } = releaseFiles(values)
    const title = platforms[this.platform].title
    const version = releaseVersion(this.platform, file, get(values, 'version'))
    if (this.items?.some(item => item.platform === this.platform && item.version === version)) {
      throw new Error(`${title} 的 v${version} 已存在，请检查版本记录。`)
    }
    const payload = new FormData()
    payload.set('platform', this.platform)
    payload.set('version', version)
    payload.set('notes', get(values, 'notes'))
    payload.set('signature', await readSignature(signature))
    payload.set('file', file)
    const ctrl = new AbortController()
    const fields = form.querySelector('fieldset')!
    const progress = form.querySelector<HTMLElement>('.release-progress')!
    const bar = progress.querySelector('progress')!
    const label = progress.querySelector('output')!
    const cancel = progress.querySelector('button')!
    const onProgress = (percent: number) => {
      bar.value = percent
      label.value = percent < 100 ? `正在上传 ${percent}% · 共 ${size(file.size)}` : '正在校验安装包和签名…'
      cancel.hidden = percent === 100
    }
    onProgress(0)
    fields.disabled = true
    progress.hidden = false
    cancel.onclick = () => ctrl.abort()
    form.querySelector('.release-error')!.textContent = ''
    try {
      await uploadRelease(payload, ctrl.signal, onProgress)
      form.reset()
    } finally {
      cancel.onclick = null
      fields.disabled = false
      progress.hidden = true
    }
    await this.load()
    return `${title} v${version} 已上传，尚未发布到首页。`
  }

  async action(button: HTMLButtonElement) {
    const { action, id, platform } = button.dataset
    if (action === 'release-platform') {
      if (platform && Object.hasOwn(platforms, platform)) this.platform = platform as Platform
      return
    }
    const item = this.items?.find(row => row.id === id && row.platform === this.platform)
    if (!item) throw new Error('找不到安装包，请刷新后重试。')
    const name = `${platforms[item.platform].title} v${item.version}`
    if (action === 'release-download') {
      button.textContent = '下载中…'
      const file = await privateRelease(item.id)
      if (file.size !== item.size) throw new Error('下载文件大小不符，请重试。')
      const link = document.createElement('a')
      link.href = URL.createObjectURL(file)
      link.download = item.filename
      link.click()
      setTimeout(() => URL.revokeObjectURL(link.href), 60_000)
      return `已请求浏览器保存 ${name}。`
    }
    const path = endpoint + '/' + encodeURIComponent(item.id)
    let notice: string
    switch (action) {
      case 'release-batch': {
        const batch = this.batch(item.version)
        if (!item.github || !this.completeBatch(item.version)) throw new Error('请先导入全部平台的安装包。')
        const summary = batch.map(row =>
          `${platforms[row.platform].title} · ${size(row.size)} · 当前 ${this.current(row.platform)?.version ?? '未发布'}`
        ).join('\n')
        if (!confirm(`将 v${item.version} 发布到本版的全部平台吗？\n${summary}\n\n以上平台的首页下载和客户端更新提示将一起切换。已安装的更高版本不会降级。`)) return
        await request(endpoint + '/github/publish', 'POST', { tag: 'v' + item.version })
        notice = `${batch.length} 个平台已发布 v${item.version}，下载由 GitHub 提供。`
        break
      }
      case 'release-publish': {
        const previous = this.current(item.platform)
        const change = previous ? `\n将替换首页的 v${previous.version}，旧版保留在版本记录中。` : ''
        const mode = updateMode(item.version, item.signature)
        const delivery = mode === 'stable'
          ? '同平台 v0.3.0 及以上的较旧客户端下次联网打开时会提示更新。已安装的更高版本不会降级。'
          : mode === 'beta' ? '已安装较早 Beta 的用户会收到更新提示。其他用户首次升级到 Beta 需从首页下载。' : `${updateLabels[mode]}，学生不会收到更新提示。`
        if (!confirm(`确定将 ${name} 发布到首页吗？${change}\n${delivery}\n文件名为 ${item.filename}`)) return
        await request(path + '/publish', 'POST')
        notice = `首页已提供 ${name} 下载。`
        break
      }
      case 'release-unpublish':
        if (!confirm(`确定下架 ${name} 吗？该平台的首页下载和更新提示将暂停，文件保留在版本记录中。`)) return
        await request(path + '/unpublish', 'POST')
        notice = `${name} 已从首页下架。`
        break
      case 'release-delete':
        const cleanup = item.github
          ? `将删除本站记录${item.localCopy ? '和本站副本' : ''}，保留 GitHub 上的公开文件。` +
            (item.version === '26.12.25-beta.2' && item.localCopy ? '这也会停止 Beta.1 的过渡更新。' : '')
          : '将永久删除本站文件。'
        if (!confirm(`确定删除 ${name} 吗？${cleanup}`)) return
        await request(path, 'DELETE')
        notice = `已删除 ${name}。`
        break
      default:
        return
    }
    await this.load()
    return notice
  }
}
