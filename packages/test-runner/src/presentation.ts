import type { Locator, Page } from 'playwright'
import { StepFailure } from './checks.js'

// A notification region may have no height until the first submission.
// Check its live semantics and exposed ancestors, not the initial box size.
export async function liveRegion(output: Locator) {
  if (await output.count() !== 1) throw new StepFailure('页面里应有一个接收提示的区域，请检查它的 id')
  const live = await output.evaluate(element => {
    let announce: boolean | undefined
    for (let node: Element | null = element; node; node = node.parentElement) {
      const style = getComputedStyle(node)
      if (node.getAttribute('aria-hidden')?.toLowerCase() === 'true' || node.hasAttribute('inert') ||
          style.display === 'none' || style.visibility !== 'visible' || style.contentVisibility === 'hidden') return false
      if (announce !== undefined) continue
      const mode = node.getAttribute('aria-live')?.trim().toLowerCase()
      const role = node.getAttribute('role')?.trim().toLowerCase()
      if (mode) announce = mode === 'polite' || mode === 'assertive'
      else if (role === 'status' || role === 'alert' || role === 'log' || (!role && node.tagName === 'OUTPUT')) announce = true
    }
    return announce === true
  })
  if (!live) throw new StepFailure('提示区域缺少读屏标记或被隐藏。请加上 aria-live="polite"，并确认它没有被隐藏')
}

// Compare only the pixels around a keyboard-focused link, in memory. This
// accepts default focus rings, custom backgrounds and pseudo-elements and
// rejects transparent or white-on-white outlines. Never activate the link.
async function keyboardFocus(page: Page, width: number) {
  for (let tab = 0; tab < 24; tab++) {
    await page.keyboard.press('Tab')
    const link = page.locator('a[href]:focus-visible')
    if (!await link.count()) continue
    const clip = await link.evaluate(element => {
      const rect = element.getBoundingClientRect()
      if (rect.width < 1 || rect.height < 1 || rect.right <= 0 || rect.left >= innerWidth ||
          rect.bottom <= 0 || rect.top >= innerHeight) return null
      const x = Math.max(0, Math.floor(rect.left) - 8)
      const y = Math.max(0, Math.floor(rect.top) - 8)
      return { x, y, width: Math.min(innerWidth, Math.ceil(rect.right) + 8) - x,
        height: Math.min(innerHeight, Math.ceil(rect.bottom) + 8) - y }
    })
    if (clip) {
      const snapshot = () => page.screenshot({ clip, animations: 'disabled', caret: 'hide' })
      const focused = await snapshot()
      await link.blur()
      if (!focused.equals(await snapshot())) return
    }
    throw new StepFailure(width + 'px 宽时，按 Tab 后看不清焦点。保留浏览器的默认轮廓，或用 a:focus-visible 突出当前链接')
  }
  throw new StepFailure(width + 'px 宽时，按 Tab 没有选中链接。检查网页里的 a 标签、href 和 tabindex')
}

async function checkLayout(cards: Locator, width: number) {
  const issue = await cards.evaluate(async (container, wide) => {
    await new Promise<void>(resolve => requestAnimationFrame(() => requestAnimationFrame(() => resolve())))
    const viewport = document.documentElement.clientWidth
    const page = document.scrollingElement ?? document.documentElement
    if (page.scrollWidth > viewport + 1) return '页面需要左右滚动，请检查固定宽度、外边距和长段文字'
    const display = getComputedStyle(container).display
    if (wide && !['grid', 'inline-grid', 'flex', 'inline-flex'].includes(display)) {
      return '卡片列表没有用上 Grid 或 Flexbox，请检查样式表和列表的 class'
    }
    if (container.children.length < 2) return '请在卡片列表中分别写出至少两条学习目标'
    if (container.scrollWidth > container.clientWidth + 1) return '卡片超出了列表宽度，请检查列宽和间距'
    const boxes: DOMRect[] = []
    for (const card of container.children) {
      const box = card.getBoundingClientRect()
      if (!(card instanceof HTMLElement) || !card.innerText.trim() || !box.width || !box.height ||
          !card.checkVisibility({ checkOpacity: true, checkVisibilityCSS: true })) {
        return '每张卡片都要有能看见的文字，请检查空白或隐藏的卡片'
      }
      if (box.left < -1 || box.right > viewport + 1 || card.scrollWidth > card.clientWidth + 1) {
        return '卡片或文字超出了可用宽度，请检查卡片的宽度和换行方式'
      }
      boxes.push(box)
    }
    // Allow for subpixel rounding and wrapped rows. An odd last card may stand alone.
    const intersects = (a: DOMRect, b: DOMRect) => Math.min(a.bottom, b.bottom) - Math.max(a.top, b.top) > 1
    if (wide && !intersects(boxes[0], boxes[1])) return '前两张卡片没有并排，请检查列数和媒体查询的生效范围'
    boxes.sort((a, b) => a.top - b.top)
    for (let i = 0; i < boxes.length; i++) {
      const a = boxes[i]
      for (let j = i + 1; j < boxes.length && boxes[j].top < a.bottom - 1; j++) {
        const b = boxes[j]
        if (!intersects(a, b)) continue
        if (!wide) return '卡片还在同一行。请让 640px 及以下的列表每行只放一张卡片'
        if (Math.min(a.right, b.right) - Math.max(a.left, b.left) > 1) return '卡片发生重叠，请检查列宽和定位'
      }
    }
    return ''
  }, width > 640)
  if (issue) throw new StepFailure(width + 'px 宽时，' + issue)
}

export async function responsiveCards(page: Page, cards: Locator) {
  await page.waitForLoadState('load')
  if (await cards.count() !== 1) throw new StepFailure('找不到唯一的卡片列表，请核对列表的 class')
  const mobile = await page.evaluate(() => {
    const viewport = document.querySelector('meta[name="viewport" i]')?.getAttribute('content')
    return /(?:^|[,;\s])width\s*=\s*device-width(?:$|[,;\s])/i.test(viewport ?? '')
  })
  if (!mobile) throw new StepFailure('请在 head 中添加 viewport 声明，设置 width=device-width，让手机按设备宽度排版')
  const before = page.viewportSize()
  try {
    for (const width of [1024, 641, 640, 375]) {
      await page.setViewportSize({ width, height: 800 })
      await checkLayout(cards, width)
      if (width === 1024 || width === 375) await keyboardFocus(page, width)
    }
  } finally {
    if (before) await page.setViewportSize(before)
  }
}
