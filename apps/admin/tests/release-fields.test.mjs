import assert from 'node:assert/strict'
import test from 'node:test'
import { packageInfo, readSignature, releaseFiles, releaseVersion, updateMode } from '../src/release-fields.ts'

const exe = { name: '全栈学徒营-v0.2.0-Windows-x64.exe', size: 472250251 }
const portable = { name: '全栈学徒营-v0.2.0-beta.1+build.4-Windows-x64-Portable.exe', size: 189164544 }
const mac = { name: '全栈学徒营-v0.2.0-macOS-arm64.dmg', size: 162499222 }

test('recognizes the new name on all three release channels', () => {
  for (const [platform, suffix] of [
    ['windows-x64', 'Windows-x64.exe'],
    ['windows-x64-portable', 'Windows-x64-Portable.exe'],
    ['macos-arm64', 'macOS-arm64.dmg'],
    ['macos-x64', 'macOS-x64.dmg'],
  ]) {
    const name = '一行-v0.3.1-' + suffix
    assert.deepEqual(packageInfo(name), { version: '0.3.1', platform })
    assert.equal(releaseVersion(platform, { name, size: 1024 }, '0.3.1'), '0.3.1')
  }
})

test('recognizes all packaged filenames and accepts custom names', () => {
  assert.deepEqual(packageInfo(exe.name), { version: '0.2.0', platform: 'windows-x64' })
  assert.deepEqual(packageInfo(portable.name), { version: '0.2.0-beta.1+build.4', platform: 'windows-x64-portable' })
  assert.deepEqual(packageInfo(mac.name), { version: '0.2.0', platform: 'macos-arm64' })
  assert.equal(packageInfo('setup.exe'), undefined)
  assert.equal(releaseVersion('windows-x64', { name:'setup.exe', size:1024 }, 'v0.2.0-beta.1+build.4'), '0.2.0-beta.1+build.4')
})

test('rejects a wrong platform, oversized file or invalid version before transfer', () => {
  assert.throws(() => releaseVersion('windows-x64-portable', exe, '0.2.0'), /安装版/)
  assert.throws(() => releaseVersion('windows-x64', portable, '0.2.0'), /便携版/)
  assert.throws(() => releaseVersion('macos-x64', mac, '0.2.0'), /Apple/)
  assert.throws(() => releaseVersion('macos-arm64', portable, '0.2.0'), /dmg/)
  assert.throws(() => releaseVersion('macos-arm64', {...mac, size:1024 ** 3 + 1}, '0.2.0'), /1 GiB/)
  for (const raw of ['1', 'v1.2', '1.2.0-', '1.2.0-rc..1', '1.2.0+', '1.2.0+' + 'a'.repeat(64)]) {
    assert.throws(() => releaseVersion('windows-x64', exe, raw), /版本号/)
  }
})

const signature = btoa('a'.repeat(64))
function pair(names, extra) {
  const values = new FormData()
  for (const name of names) values.append('file', new File([name.endsWith('.sig') ? signature+'\n' : 'program'], name))
  if (extra) values.set('signatureFile', new File([signature], extra))
  return values
}

test('pairs one installer with its signature, independent of order or a separate second selection', async () => {
  for (const { name } of [exe, portable, mac]) {
    const sig = name + '.sig'
    for (const form of [pair([name, sig]), pair([sig, name]), pair([name], sig)]) {
      const files = releaseFiles(form)
      assert.equal(files.file.name, name)
      assert.equal(await readSignature(files.signature), signature)
    }
  }
})

test('rejects missing, wrong, duplicate, empty and malformed signatures before uploading', async () => {
  const name = exe.name, sig = name + '.sig'
  for (const form of [pair([name]), pair([sig]), pair([name], mac.name+'.sig'), pair([name, mac.name], sig), pair([name, sig], sig)]) {
    assert.throws(() => releaseFiles(form), /签名/)
  }
  for (const raw of ['', ' ', 'a'.repeat(513), signature.slice(1), 'x'.repeat(88), signature.slice(0,-3)+'h==']) {
    await assert.rejects(readSignature(new File([raw], sig)), /签名/)
  }
  for (const v of ['0.3.0', '01.2.3', '0.2.0-rc.01']) {
    assert.throws(() => releaseVersion('windows-x64', exe, v), /版本号/)
  }
})

test('only signed stable releases support automatic updates', () => {
  assert.equal(updateMode('26.12.25-beta.12', signature), 'beta')
  assert.equal(updateMode('26.12.25-beta.2+build-1', signature), 'beta')
  assert.equal(updateMode('0.3.1', signature), 'stable')
  assert.equal(updateMode('0.3.1+build-2', signature), 'stable')
  assert.equal(updateMode('0.3.1-rc.2+build3', signature), 'preview')
  assert.equal(updateMode('0.2.1', ''), 'manual')
  assert.equal(updateMode('0.2.0'), 'manual')
})
