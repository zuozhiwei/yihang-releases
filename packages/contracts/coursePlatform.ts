export const coursePlatforms = { macos: 'macOS', windows: 'Windows', other: '其他设备' } as const
export type CoursePlatform = keyof typeof coursePlatforms

type Device = {
  platform?: string
  userAgent?: string
  userAgentData?: { platform?: string }
  maxTouchPoints?: number
}

export function coursePlatform(device: Device = globalThis.navigator ?? {}): CoursePlatform {
  const platform = device.userAgentData?.platform || device.platform || ''
  const ua = device.userAgent || ''
  // iPadOS can advertise a desktop Mac user agent. Give touch devices the generic steps.
  if (/iPhone|iPad|iPod|Android/i.test(ua) ||
      (/mac/i.test(platform) && (device.maxTouchPoints ?? 0) > 1)) return 'other'
  if (/^win/i.test(platform)) return 'windows'
  if (/^mac/i.test(platform)) return 'macos'
  if (/Windows NT/i.test(ua)) return 'windows'
  if (/Macintosh|Mac OS X/i.test(ua)) return 'macos'
  return 'other'
}

// Select Markdown source before rendering. In particular, a hidden alternative's
// iframe, images and links should never reach the DOM. Leave fenced samples intact.
export function selectCourseSteps(body: string, platform = coursePlatform()): string {
  if (!body.includes(':::')) return body
  const output: string[] = []
  let block: string | undefined
  let fence = ''
  for (const line of body.split(/\r?\n/)) {
    if (fence) {
      const end = /^ {0,3}(`{3,}|~{3,})\s*$/.exec(line)?.[1]
      if (end?.startsWith(fence)) fence = ''
    } else {
      fence = /^ {0,3}(`{3,}|~{3,})/.exec(line)?.[1] ?? ''
      const os = /^:::(macos|windows|other)\s*$/.exec(line)?.[1]
      if (os) { block = os; continue }
      if (block && /^:::\s*$/.test(line)) { block = undefined; continue }
    }
    if (!block || block === platform) output.push(line)
  }
  return output.join('\n')
}
