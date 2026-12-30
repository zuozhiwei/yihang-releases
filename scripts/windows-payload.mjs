// Write a precise uninstall list. Never remove user-created files, the
// learning profile or a shared WebView2 runtime on uninstall.
import {readFileSync, readdirSync, writeFileSync} from 'node:fs'
import {join} from 'node:path'
import {createHash} from 'node:crypto'
import {createReadStream} from 'node:fs'
import assert from 'node:assert/strict'

const [stage,action,webview]=process.argv.slice(2)
const src=join(stage,'payload'),dest=join(stage,'check')
function list(root,rel=''){
  const files=[]
  for(const entry of readdirSync(join(root,rel),{withFileTypes:true})){
    const path=join(rel,entry.name)
    assert(!entry.isSymbolicLink(),'不应打包软链接 '+path)
    if(entry.isDirectory())files.push(...list(root,path))
    else if(entry.isFile())files.push(path)
  }
  return files
}
const files=list(src)
const windows=file=>file.replaceAll('/','\\')
async function digest(path) {
  const hash=createHash('sha256')
  for await(const chunk of createReadStream(path))hash.update(chunk)
  return hash.digest('hex')
}
if(action==='prepare'){
  const seen=new Set(),dirs=new Set()
  const install=[],remove=[]
  let current
  const runtime='Resources/test-runner'
  const core=runtime+'/node_modules/playwright-core'
  const browsers=JSON.parse(readFileSync(join(src,core,'browsers.json'))).browsers
  const rev=browsers.find(b=>b.name==='chromium-headless-shell').revision
  const appName=process.env.ALLSTACK_OFFICIAL==='1'?'AllstackDesktop.exe':'AllstackTrial.exe'
  for(const name of ['App/'+appName,runtime+'/node.exe',
      core+'/.local-browsers/chromium_headless_shell-'+rev+'/chrome-headless-shell-win64/chrome-headless-shell.exe']){
    const data=readFileSync(join(src,name))
    const pos=data.readUInt32LE(60)
    assert(data.readUInt16LE(0)===0x5a4d && data.readUInt32LE(pos)===0x4550 && data.readUInt16LE(pos+4)===0x8664,'需要 Windows x64 程序 '+name)
    if(name.startsWith('App/'))assert.equal(data.readUInt16LE(pos+24+68),2,'需要图形界面程序')
  }
  for(const path of files){
    assert(!/[\x00-\x1f<>:"\\|?*$]/.test(path)&&!seen.has(path.toLowerCase()),'无效的 Windows 文件名 '+path)
    seen.add(path.toLowerCase())
    const parts=path.split('/')
    parts.pop()
    for(let i=1;i<=parts.length;i++)dirs.add(parts.slice(0,i).join('\\'))
    const folder=['$INSTDIR',...parts].join('\\')
    if(current!==folder)install.push('SetOutPath "'+folder+'"')
    current=folder
    install.push('File "${STAGE}/payload/'+path+'"')
    remove.push('Delete "$INSTDIR\\'+windows(path)+'"')
  }
  for(const dir of [...dirs].reverse())remove.push('RMDir "$INSTDIR\\'+dir+'"')
  writeFileSync(join(stage,'install.nsh'),install.join('\n')+'\n')
  writeFileSync(join(stage,'remove.nsh'),remove.join('\n')+'\n')
}else if(action==='verify'){
  const extracted=list(dest)
  const setup=extracted.find(name=>name.endsWith('MicrosoftEdgeWebView2RuntimeInstallerX64.exe'))
  assert(setup,'缺少 WebView2 离线安装程序')
  assert.equal(await digest(join(dest,setup)),await digest(webview))
  for(const name of files)assert.equal(await digest(join(dest,name)),await digest(join(src,name)),name)
  console.log('已逐项核对解包后的 '+files.length+' 个文件及 WebView2 离线安装程序。')
}else throw new Error('请选择 prepare 或 verify')
