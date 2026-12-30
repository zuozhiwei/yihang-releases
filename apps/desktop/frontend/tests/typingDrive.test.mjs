import test from 'node:test'
import assert from 'node:assert/strict'
import {TypingDrive,gears,windowMs,headStart,lapMeters,difficulties} from '../src/typingDrive.ts'

function near(actual,expected){
  assert(Math.abs(actual-expected)<1e-7,actual+' vs '+expected)
}

test('all three speeds keep running while parked, including backwards crossings of the relative lead',()=>{
  for(const [difficulty,{speed}] of Object.entries(difficulties)){
    const run=new TypingDrive(difficulty)
    run.update(1000)
    assert.equal(run.officer,0)
    near(run.gap,headStart+speed)
    run.update(65000)
    assert(!run.moving)
    assert.equal(run.catches,0)
    near(run.thief,headStart+60*speed)
    assert.equal(run.officer,0)
    run.hit(65555,true)
    assert.equal(run.wpm,0)
  }
})

test('speed upgrades and decays without losing peak or moving a stopped officer',()=>{
  const run=new TypingDrive()
  for(let n=1;n<=10;n++){
    run.hit(n*160)
    assert.equal(run.wpm,n*5)
    assert.equal(gears[run.level].id,n>=10?'car':n>=7?'motorbike':n>=4?'bike':'walk')
  }
  run.update(2100)
  const parked=run.officer
  for(const [expired,level] of [[1,2],[4,1],[7,0],[10,0]]){
    run.update(expired*160+windowMs)
    assert.equal(run.level,level)
    assert.equal(run.officer,parked)
  }
  assert.equal(run.peakWpm,50)
  run.hit(45000)
  assert.equal(run.wpm,5)
  assert.equal(run.level,0)
  assert.equal(new TypingDrive().peakWpm,0)
})

test('a word boundary extends motion but never adds free distance',()=>{
  const ordinary=new TypingDrive(),wordEnd=new TypingDrive()
  ordinary.hit(0)
  wordEnd.hit(0,true)
  for(const run of [ordinary,wordEnd])run.update(450)
  assert(!ordinary.moving&&wordEnd.moving)
  const mid=wordEnd.officer
  wordEnd.update(750)
  assert(wordEnd.officer>mid)
  wordEnd.hit(750)
  wordEnd.update(850)
  assert(wordEnd.moving)
  wordEnd.update(1200)
  assert(!wordEnd.moving)
  near(wordEnd.officer,2*ordinary.officer)
  const end=wordEnd.officer
  wordEnd.update(30000)
  assert.equal(wordEnd.officer,end)
})

test('five words cannot guarantee a catch, even an unfinished word can catch up',()=>{
  const slow=new TypingDrive('hard')
  for(let i=0;i<25;i++)slow.hit(i*1100,i%5===4)
  slow.update(30000)
  assert.equal(slow.catches,0)
  const fast=new TypingDrive()
  for(let i=0;i<18;i++)fast.hit(i*100)
  fast.update(2200)
  assert.equal(fast.catches,1)
  near(fast.thief,2*headStart+4.4)
  assert(fast.gap>0&&fast.gap<headStart)
})

test('crossing inside a long frame counts, being passed by the raccoon does not',()=>{
  const run=new TypingDrive('hard')
  // One normal key adds 2.2 m over 400 ms. Against 10 m/s the officer
  // gains ~1.8 cm at 36 ms, but is behind again by 400 ms.
  run.officer=lapMeters-.01
  run.thief=lapMeters
  run.hit(0)
  run.update(400)
  assert.equal(run.catches,1)
  const lapped=new TypingDrive('hard')
  lapped.update(36200)
  assert.equal(lapped.catches,0)
  near(lapped.gap,2)
  for(let i=0;i<8;i++)lapped.hit(36200+i*90)
  lapped.update(37400)
  assert.equal(lapped.catches,1)
})

test('frame rate, long frames and lost focus do not change the result',()=>{
  function simulate(frameMs){
    const run=new TypingDrive('normal')
    let frame=0
    for(let i=0;i<190;i++){
      const at=i*192+(i>75?7400:0)
      while(frame<at){run.update(frame);frame+=frameMs}
      run.hit(at,i%7===0)
    }
    run.update(60000)
    return run
  }
  const slow=simulate(60000),smooth=simulate(1000/120)
  assert(slow.catches>=2)
  assert.equal(slow.catches,smooth.catches)
  near(slow.officer,smooth.officer)
  near(slow.thief,smooth.thief)
  const parked=smooth.officer
  smooth.update(62000)
  assert.equal(smooth.officer,parked)
})
