// Fixed links carry the version. Never send a SHA left over from inspecting
// another project. Only a bare repository uses the manual SHA field.
export function submissionLink(raw='', sha=''){
  const repository=raw.trim()
  const invalid=(error:string,bare=false)=>({repository,bare,commitSha:undefined,error})
  if(!repository)return invalid('请粘贴这次的 GitHub 提交链接。')
  const match=repository.match(/^https:\/\/github\.com\/([\w.-]{1,100})\/([\w.-]{1,104})(?:\/(commit|pull)\/([^/]+))?\/?$/)
  if(!match||[match[1],match[2].replace(/\.git$/,'')].some(s=>!s||s==='.'||s==='..'||s.length>100))
    return invalid('请使用公开 GitHub 提交链接，例如 https://github.com/用户名/仓库名/commit/完整提交编号。')
  if(match[3]==='commit'&&!/^[a-f\d]{40}$/i.test(match[4]))return invalid('提交编号不完整。打开 GitHub 的 Commits，点开本次提交并复制完整地址。')
  if(match[3]==='pull'&&!/^[1-9]\d{0,11}$/.test(match[4]))return invalid('请复制以 /pull/数字 结尾的 PR 地址。')
  const bare=!match[3]
  if(bare&&!/^[a-f\d]{40}$/i.test(sha.trim()))return invalid('这是仓库首页。请改贴本次提交链接，或填写下面的 40 位提交编号。',true)
  return {repository,bare,commitSha:bare?sha.trim():undefined,error:''}
}

export function directoryError(raw='',required=false){
  const dir=raw.trim().replace(/\/$/,'')
  if(!dir||dir==='.')return required?'请填写作品在仓库中的子目录。':''
  if(raw.startsWith('/')||dir.length>512||dir.split('/').length>12||dir.split('/').some(d=>['','..','.','.git'].includes(d.toLowerCase()))||/[\\:\u0000-\u001f]/.test(dir))return '请使用仓库内的相对路径，例如 file-workspace。'
  return ''
}
