export const platforms = {
  'windows-x64': { title: 'Windows x64 安装版', extension: '.exe' },
  'windows-x64-portable': { title: 'Windows x64 便携版', extension: '.exe' },
  'macos-arm64': { title: 'macOS · Apple 芯片', extension: '.dmg' },
  'macos-x64': { title: 'macOS · Intel 芯片', extension: '.dmg' },
}
export type Platform = keyof typeof platforms

const versionPattern = /^(?:0|[1-9]\d*)\.(?:0|[1-9]\d*)\.(?:0|[1-9]\d*)(?:-([a-z\d-]+(?:\.[a-z\d-]+)*))?(?:\+[a-z\d-]+(?:\.[a-z\d-]+)*)?$/i

export function updateMode(version: string, signature?: string) {
  if (signature && /-beta\.[1-9]\d*$/.test(version.split('+')[0])) return 'beta'
  if (version.split('+')[0].includes('-')) return 'preview'
  return signature ? 'stable' : 'manual'
}

// The same input accepts both files in either order. Browsers may include an
// empty File for an untouched secondary picker.
export function releaseFiles(values: FormData) {
  const files = [...values.getAll('file'), ...values.getAll('signatureFile')]
    .filter((value): value is File => value instanceof File && !!value.name)
  const packages = files.filter(file => !/\.sig$/i.test(file.name))
  if (packages.length !== 1) throw new Error('请每次选择一份安装包和对应的 .sig 签名。')
  const file = packages[0]
  const signature = files.find(item => item !== file)
  if (files.length > 2 || signature?.name !== file.name + '.sig') {
    throw new Error(`请为这份安装包选择打包时生成的签名文件 ${file.name}.sig。`)
  }
  return { file, signature }
}

export async function readSignature(file: File) {
  // Only the short base64 signature belongs in a text field. The server
  // verifies it against the package bytes, platform and version.
  if (!file.size || file.size > 512) throw new Error('签名文件大小异常，请重新选择 .sig 文件。')
  const value = (await file.text()).trim()
  if (!/^[A-Za-z0-9+/]{86}==$/.test(value) || btoa(atob(value)) !== value) {
    throw new Error('签名格式不正确，请使用打包时生成的 .sig 文件。')
  }
  return value
}

// The project packaging scripts encode both the platform and version.
export function packageInfo(name: string) {
  const match = name.match(/-v([a-z\d.+-]+)-(windows-x64(?:-portable)?|macos-(?:arm64|x64))\.(exe|dmg)$/i)
  if (!match || !versionPattern.test(match[1])) return
  return { version: match[1], platform: match[2].toLowerCase() as Platform }
}

export function releaseVersion(platform: Platform, file: Pick<File, 'name' | 'size'>, raw: string) {
  const { title, extension } = platforms[platform]
  if (!file.size || !file.name.toLowerCase().endsWith(extension)) {
    throw new Error(`请选择 ${title} 的 ${extension} 文件。`)
  }
  const info = packageInfo(file.name)
  if (info && info.platform !== platform) throw new Error(`该文件属于 ${platforms[info.platform].title}，请切换平台后上传。`)
  if (file.size > 1024 ** 3) throw new Error('安装包不能超过 1 GiB。')
  const version = raw.trim().replace(/^v/, '')
  const parts = version.match(versionPattern)
  if (version.length > 64 || !parts || parts[1]?.split('.').some(id => /^0\d+$/.test(id))) {
    throw new Error('请填写完整版本号，例如 26.12.25 或 26.12.25-beta.1。')
  }
  if (info && version !== info.version) throw new Error(`请核对版本号，安装包文件名中的版本为 ${info.version}。`)
  return version
}
