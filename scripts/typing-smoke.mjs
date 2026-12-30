import assert from 'node:assert/strict'
import {join} from 'node:path'
import {button,call,desktop,journey,out,shot,sign} from './learning-smoke-kit.mjs'
await journey('typing',async open=>{
  const web=await open(),mac=await open(desktop)
  const webToken=await sign(web,'lucky_word'),macToken=await sign(mac,'orange_cat')
  const before=await Promise.all([webToken,macToken].map(token=>call('me',token)))
  for(const p of [web,mac])await button(p,'打字追捕').click()
  await button(mac,'编程词汇').click()
  await web.locator('[data-typing-study]').waitFor()
  await mac.locator('[data-typing-study]').waitFor({state:'hidden'})
  await shot(web,'typing-start')
  const review=async()=>{
    const p=await open(),token=await sign(p,'review_guest','登录')
    await button(p,'打字追捕').click()
    await p.locator('[data-typing-study]').filter({hasText:'待复习 3'}).waitFor()
    const {study}=await call('typing/cet4',token)
    assert.equal(study.preview.word,'abandon')
    await button(p,'开始追捕').click()
    for(const [i,s] of ['abandon','ability','able','a','aboard','abolish','ice-cream'].entries()){
      await p.locator('[data-typing-word="'+s+'"]').waitFor()
      assert.match(await p.locator('.step').innerText(),i%3===0?/到期复习/:/新词/)
      if(i===0)await shot(p,'typing-review')
      await p.keyboard.type(s.replace('-',''),{delay:80})
    }
    await p.locator('[data-typing-word="abolition"]').waitFor()
    assert.match(await p.locator('[data-typing-study]').innerText(),/待复习 0/)
    assert.equal(await p.locator('.stats strong').nth(1).innerText(),'100.0%')
    await button(p,'放弃本局').click()
    await button(p,'确认放弃').click()
    await button(p,'开始追捕').waitFor()
    assert.deepEqual((await call('typing/cet4',token)).study,study)
  }
  const difficulty=(p,label)=>p.locator('[aria-label="追捕难度"]').getByRole('button',{name:label})
  const positions=p=>p.locator('.street').evaluate(el=>({
    officer:el.querySelector('.officer').style.transform,
    thief:el.querySelector('.thief').style.transform,
    moving:el.classList.contains('moving'),
    gap:parseFloat(el.dataset.gap),
    catches:parseInt(el.dataset.catches,10),
    camera:el.querySelector('.world').getBoundingClientRect().x
  }))
  const idleGaps={}
  const checkIdle=(from,to)=>{
    assert.equal(to.officer,from.officer,'officer advanced without input')
    assert.equal(to.moving,false)
    assert.notEqual(to.thief,from.thief,'raccoon stopped running')
    assert.equal(to.catches,from.catches,'idle time counted as a catch')
  }
  // Exercise the four speeds within the first real minute. Each burst starts
  // with an empty 2.4 s window, so screenshot time cannot affect the next gear.
  const paceCheck=p=>{
    const street=p.locator('.street')
    const bursts=[
      {keys:2,delay:380,gear:'walk'},
      {keys:6,delay:220,gear:'bike'},
      {keys:8,delay:150,gear:'motorbike'},
      {keys:12,delay:85,gear:'car'},
    ]
    let count=0,origin
    return async keys=>{
      for(const key of keys){
        const burst=bursts[0]
        if(!burst){
          await p.keyboard.type(key,{delay:110})
          continue
        }
        if(!count)origin=await positions(p)
        await p.keyboard.press(key)
        if(!count)await p.locator('.street.moving').waitFor({timeout:700})
        count++
        const gear=count>=10?'car':count>=7?'motorbike':count>=4?'bike':'walk'
        assert.equal(await street.getAttribute('data-gear'),gear,'gear at correct letter '+count)
        if(burst.gear==='walk'&&count===1){
          // The first word is just "a". Watch the officer coast into "abandon".
          await p.locator('[data-typing-word="abandon"]').waitFor()
          await p.waitForTimeout(160)
          const early=await positions(p)
          await p.waitForTimeout(220)
          const late=await positions(p)
          assert(early.moving&&late.moving,'officer braked at the word boundary')
          assert.notEqual(early.officer,late.officer)
          continue
        }
        if(burst.gear==='walk')assert((await positions(p)).moving,'first key of next word did not carry the chase forward')
        if(count<burst.keys){
          await p.waitForTimeout(burst.delay)
          continue
        }
        await p.waitForTimeout(150)
        const active=await positions(p)
        assert.notEqual(active.officer,origin.officer)
        assert.notEqual(active.thief,origin.thief)
        assert.equal(await street.getAttribute('data-gear'),burst.gear)
        await shot(p,'typing-'+burst.gear)
        await p.waitForTimeout(1000)
        const parked=await positions(p)
        assert.equal(parked.moving,false)
        await p.waitForTimeout(1450)
        checkIdle(parked,await positions(p))
        assert.equal(await street.getAttribute('data-gear'),'walk')
        bursts.shift()
        count=0
      }
    }
  }
  const play=async(p,total,name,again=false)=>{
    const street=p.locator('.street')
    const choice=name==='code'?'hard':again?'normal':'easy'
    const mode=difficulty(p,{easy:/入门/,normal:/标准/,hard:/挑战/}[choice])
    if(name==='cet4')assert.equal(await street.getAttribute('data-difficulty'),'easy')
    assert(await mode.isEnabled())
    await mode.click()
    assert.equal(await street.getAttribute('data-difficulty'),choice)
    await button(p,again?'再来一局':'开始追捕').click()
    const word=p.locator('[data-typing-word]')
    await word.waitFor()
    const first=await word.getAttribute('data-typing-word')
    if(name!=='code'){
      assert.equal(first,again?'about':'a')
      assert.match(await p.locator('.step').innerText(),/新词/)
    }
    const start=await positions(p)
    assert(start.officer&&start.thief&&start.gap>0)
    assert.equal(start.catches,0)
    assert.equal(await street.getAttribute('data-gear'),'walk')
    assert.equal(await street.getAttribute('data-difficulty'),choice)
    for(const label of [/入门/,/标准/,/挑战/])assert(await difficulty(p,label).isDisabled())
    const checkRoad=name==='cet4'
    const type=checkRoad?paceCheck(p):keys=>p.keyboard.type(keys,{delay:110})
    if(checkRoad){
      const circuit=await p.locator('.street .circuit').evaluate(path=>{
        const a=path.getPointAtLength(0),b=path.getPointAtLength(path.getTotalLength())
        return {gap:Math.hypot(a.x-b.x,a.y-b.y),width:path.getBoundingClientRect().width}
      })
      assert(circuit.gap<1,'route must close')
      assert(circuit.width>(await p.locator('.street').boundingBox()).width,'route must extend beyond the viewport')
    }
    if(checkRoad||name==='code'){
      await p.waitForTimeout(1000)
      const idle=await positions(p)
      checkIdle(start,idle)
      assert(idle.gap>start.gap,'raccoon did not increase its lead')
      idleGaps[choice]=idle.gap-start.gap
    }
    assert.match(await p.locator('.meaning').innerText(),/[\u4e00-\u9fff]/)
    await p.keyboard.type(first[0]==='q'?'x':'q')
    await p.locator('.term .wrong').waitFor()
    assert.equal(await word.getAttribute('data-typing-word'),first)
    if(checkRoad){
      await p.waitForTimeout(350)
      checkIdle(start,await positions(p))
    }
    let letters=0
    let closedIn=false,caught=false,followed=false
    for(let i=0;i<total;i++){
      const s=await word.getAttribute('data-typing-word')
      const keys=s.replace(/[^a-z]/ig,'')
      assert(keys)
      if(again){
        for(const key of keys){
          await p.keyboard.type(key,{delay:110})
          const now=await positions(p)
          if(!now.catches&&now.gap<start.gap/2)closedIn=true
          if(now.catches&&!caught){
            assert(closedIn,'catch counted before the officer closed the gap')
            caught=true
            // Leave the transient catch animation enabled for this screenshot.
            if(out&&await p.locator('.street .got').count()){
              await p.screenshot({path:join(out,'typing-caught.png'),fullPage:true})
            }
          }
          if(now.camera<start.camera-20)followed=true
        }
      }else await type(keys)
      await p.locator('[data-typing-word]:not([data-typing-word="'+s+'"])').waitFor()
      letters+=keys.length
      if(again&&i===7)await shot(p,'typing-bend')
      if(i===(checkRoad?5:3)){
        const moved=await positions(p)
        assert.notEqual(moved.officer,start.officer)
        assert.notEqual(moved.thief,start.thief)
        await shot(p,'typing-'+name)
      }
    }
    if(again){
      assert(caught,'fast typing never caught the raccoon')
      assert(followed,'camera did not follow the chase')
    }
    const tail=await word.getAttribute('data-typing-word')
    if(name==='cet4')assert.equal(tail,'about')
    if(tail.length>1){
      await p.keyboard.type(tail[0])
      letters++
    }
    await p.waitForTimeout(1100)
    const settled=await positions(p)
    await p.locator('[data-typing-result] h2').filter({hasText:'刷新个人最佳'}).waitFor({timeout:66000})
    assert.equal((await positions(p)).catches,settled.catches,'a stationary officer caught a passing raccoon')
    assert.equal(await street.locator('.captured').innerText(),'抓获 '+settled.catches+' 次')
    assert(await mode.isEnabled())
    assert.match(await p.locator('.gears').innerText(),/本局峰值/)
    if(checkRoad||name==='again'){
      assert.equal(await p.locator('.street').getAttribute('data-gear'),'car')
      assert.match(await p.locator('[data-typing-result]').innerText(),/最高档 汽车/)
    }
    assert.match(await p.locator('[data-typing-result]').innerText(),new RegExp('完成 '+total+' 词.*敲对 '+letters+' 个字母.*错 1 次'))
    assert.equal(await p.locator('.review-words strong').innerText(),first)
    if(name!=='code')assert.match(await p.locator('.study-recap').innerText(),/1 个错词将在 10 分钟后到期/)
    assert.equal(await p.locator('[data-typing-board] li.mine').count(),1)
    await shot(p,'typing-'+name+'-best')
    return letters
  }
  const [a,b]=await Promise.all([play(web,7,'cet4'),play(mac,10,'code'),review()])
  assert(idleGaps.hard>idleGaps.easy,'challenge mode should have a faster raccoon')
  for(const [deck,letters,token,count] of [['cet4',a,webToken,7],['code',b,macToken,10]]){
    const board=await call('typing/'+deck,token)
    assert.equal(board.best.wpm,letters/5)
    assert.equal(board.best.points,letters+count*5)
    assert.equal(board.best.errors,1)
    assert.equal(board.leaders.length,1)
    if(deck==='cet4'){
      assert(board.study.total>=6000)
      assert.equal(board.study.seen,7)
      assert.equal(board.study.due,0)
      assert.equal(board.study.nextWord,'about')
      assert.equal(board.study.preview.word,'about')
      assert(Math.abs(board.study.nextReviewAt-Date.now()-600000)<30000)
    }else{
      assert.equal(board.study,undefined)
      assert.equal((await call('typing/cet4',token)).study.seen,0)
    }
  }
  await button(mac,'四级词表').click()
  await mac.locator('[data-typing-board] li').filter({hasText:'lucky_word'}).waitFor()
  const [newA,newB]=await Promise.all([play(web,17,'again',true),play(mac,5,'second')])
  assert(newA>a&&newA>newB)
  await button(web,'刷新排行榜').click()
  await web.locator('[data-typing-board] li').filter({hasText:'orange_cat'}).waitFor()
  await shot(web,'typing-board')
  assert.equal(new URL(web.url()).hash,'#typing')
  await web.reload()
  await web.locator('[data-typing-board] li.mine').waitFor()
  assert.match(await web.locator('.personal').innerText(),new RegExp((newA/5).toFixed(1)))
  await web.setViewportSize({width:390,height:844})
  await web.locator('.personal').scrollIntoViewIfNeeded()
  await web.locator('.personal').waitFor()
  await web.locator('.chase-title').scrollIntoViewIfNeeded()
  await shot(web,'typing-mobile')
  assert(await web.evaluate(()=>document.documentElement.scrollWidth<=innerWidth))
  const board=await call('typing/cet4',macToken)
  assert.equal(board.study.seen,5)
  assert.equal((await call('typing/cet4',webToken)).study.seen,24)
  assert.equal(board.best.rank,2)
  assert.deepEqual(board.leaders.map(t=>t.wpm),[newA/5,newB/5])
  const cross=await open()
  await sign(cross,'orange_cat','登录')
  await button(cross,'打字追捕').click()
  await cross.locator('[data-typing-study]').filter({hasText:'abolish'}).waitFor()
  assert.equal(await cross.locator('.term').textContent(),'abolish')
  assert.deepEqual(await Promise.all([webToken,macToken].map(token=>call('me',token))),before)
  console.log('四局真实计时完成，三档难度、浣熊持续逃跑、换词滑行、警犬停打及误键不前进、四档换车、追及抓获、顺序续学、10 分钟错词复习、到期穿插、放弃不记进度、两端分榜、纠错、易错词、复练提速、排名、重载和学习记录隔离通过',a,b,newA,newB)
})
