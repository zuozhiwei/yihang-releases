const menu = document.querySelector('.menu')
const nav = document.querySelector('nav')
function toggle(open) {
  menu.setAttribute('aria-expanded',String(open))
  menu.setAttribute('aria-label',open?'收起导航':'展开导航')
  nav.classList.toggle('open',open)
}
menu.addEventListener('click',()=>toggle(!nav.classList.contains('open')))
document.addEventListener('click',event=>{
  if (!menu.contains(event.target)) toggle(false)
})
document.addEventListener('keydown',event=>{
  if(event.key==='Escape' && nav.classList.contains('open')) {
    toggle(false)
    menu.focus()
  }
})
const anchors = Array.from(nav.querySelectorAll('a'))
const sections = anchors.map(link=>document.querySelector(link.hash))
function highlight(){
  const bottom = window.scrollY + window.innerHeight >= document.body.scrollHeight-2
  const at = bottom ? sections.length-1 : sections.findLastIndex(section=>section.getBoundingClientRect().top<=130)
  anchors.forEach((link,index)=>{
    if(index===at)link.setAttribute('aria-current','location')
    else link.removeAttribute('aria-current')
  })
}
window.addEventListener('scroll',highlight,{passive:true})
highlight()

for (const card of document.querySelectorAll('.package')) {
  const dialog = card.querySelector('dialog')
  if (!dialog) continue
  card.querySelector('.details').addEventListener('click',()=>dialog.showModal())
  dialog.querySelector('.close').addEventListener('click',()=>dialog.close())
  dialog.addEventListener('click',event=>{
    if (event.target!==dialog) return
    const rect=dialog.getBoundingClientRect()
    if(event.clientX<rect.left||event.clientX>rect.right||event.clientY<rect.top||event.clientY>rect.bottom) dialog.close()
  })
}

// An Intel Mac and an Apple Silicon Mac can advertise the same user agent.
// If we cannot confirm the architecture, keep the platform chooser.
async function recommend(){
  const agent = navigator.userAgentData
  if (!agent?.getHighEntropyValues || agent.mobile) return
  const {platform,architecture,bitness} = await agent.getHighEntropyValues(['architecture','bitness'])
  if(bitness!=='64')return
  const channel=platform==='Windows'&&architecture==='x86'?'windows-x64':
    platform==='macOS'&&architecture==='arm'?'macos-arm64':
    platform==='macOS'&&architecture==='x86'?'macos-x64':''
  if(!channel)return
  const card=document.querySelector('[data-platform="'+channel+'"]')
  const link=card?.querySelector('a.package-link')
  if (!link)return
  card.classList.add('suggested')
  const quick=document.querySelector('#quick')
  quick.href=link.href
  quick.download=''
  const label = channel==='macos-x64'?'Mac Intel':channel==='macos-arm64'?'Mac Apple 芯片':platform
  quick.querySelector('span').textContent='下载 '+label+' 版'
}
recommend().catch(()=>{})
