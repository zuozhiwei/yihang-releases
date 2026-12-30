import {readFileSync} from 'node:fs'
import assert from 'node:assert/strict'
import test from 'node:test'
import {coursePlatform,selectCourseSteps} from '../../../../packages/contracts/coursePlatform.ts'
import {adaptLegacyCourse} from '../../../../packages/contracts/legacyCourseSteps.ts'

const {courses,tasks}=JSON.parse(readFileSync(new URL('../../../../content/seed/courses.json',import.meta.url),'utf8'))
const body=(id,os)=>selectCourseSteps(adaptLegacyCourse(courses.find(c=>c.id===id).markdown,id),os)
const webCourses=os=>courses.filter(c=>c.stageId==='web').map(c=>body(c.id,os)).join('\n')

test('choose the local device without server settings',()=>{
  for (const [device,expected] of [
    [{platform:'MacIntel'},'macos'],
    [{userAgentData:{platform:'macOS'}},'macos'],
    [{userAgent:'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit'},'macos'],
    [{platform:'Win32'},'windows'],
    [{userAgentData:{platform:'Windows'}},'windows'],
    [{userAgent:'Mozilla/5.0 (Windows NT 10.0; Win64; x64)'},'windows'],
    [{platform:'MacIntel',maxTouchPoints:5},'other'],
    [{userAgent:'iPhone; CPU iPhone OS 17_0 like Mac OS X'},'other'],
    [{platform:'Linux x86_64'},'other'],
    [{},'other'],
  ]) assert.equal(coursePlatform(device),expected)
})

test('filter before Markdown rendering, including hidden embeds and fenced snippets',()=>{
  const source=['通用介绍',':::macos','打开访达','```sh','pwd','```',':::',':::windows',
    '<iframe src="https://example.org/"></iframe>',':::',':::other','打开文件夹',':::','通用结尾'].join('\r\n')
  assert.equal(selectCourseSteps(source,'macos'),'通用介绍\n打开访达\n```sh\npwd\n```\n通用结尾')
  assert.equal(selectCourseSteps(source,'windows'),'通用介绍\n<iframe src="https://example.org/"></iframe>\n通用结尾')
  assert.equal(selectCourseSteps(source,'other'),'通用介绍\n打开文件夹\n通用结尾')
  const code='~~~text\n:::macos\n这是语法示例\n:::\n~~~'
  assert.equal(selectCourseSteps(code,'windows'),code)
})

test('historical standalone and embedded tutorials work without changing teacher additions or IDs',()=>{
  const old='1. macOS 打开 Finder，Windows 打开文件资源管理器。进入自己有写入权限的“文稿”或“文档”。'
  const original=old+'\n教师补充，比较 Windows 与 macOS 上的网络调试。'
  const adapted=adaptLegacyCourse(original,'file-workspace-lesson')
  assert.match(selectCourseSteps(adapted,'macos'),/^1\. 打开“访达”.*\n教师补充，比较 Windows 与 macOS/)
  assert.match(selectCourseSteps(adapted,'windows'),/^1\. 按 Win \+ E/)
  assert.equal(adaptLegacyCourse(original,'my-course'),original)
  assert.equal(adaptLegacyCourse('教师原文','file-workspace-lesson'),'教师原文')
})

test('each published stock course shows exactly one workflow and preserves shared code',()=>{
  for (const course of courses) {
    const mac=body(course.id,'macos'),win=body(course.id,'windows'),other=body(course.id,'other')
    for (const source of [mac,win,other]) {
      assert.ok(source.trim(),course.id)
      assert.doesNotMatch(source,/^:::/m,course.id)
    }
    assert.doesNotMatch(mac,/Windows|PowerShell|文件资源管理器|Win \+ E|记事本|mvnw\.cmd|文稿”或“文档/i,course.id)
    assert.doesNotMatch(win,/访达|Finder|Shift \+ Command|Mac\b|macOS|\.\/mvnw\b|文本编辑”/i,course.id)
    assert.doesNotMatch(other,/访达|Finder|PowerShell|文件资源管理器|记事本|Mac\b|Windows/i,course.id)
  }
  for(const id of ['workspace-folders-lesson','file-workspace-lesson','computer-course','fix-extension-lesson','zip-practice-lesson','archive-exercise-lesson']){
    assert.match(body(id,'macos'),/访达/,id)
    assert.match(body(id,'windows'),/文件资源管理器/,id)
  }
  assert.match(body('first-note-lesson','macos'),/文本编辑/)
  assert.match(body('first-note-lesson','windows'),/记事本/)
  assert.match(body('spring-catalog-lesson','macos'),/\.\/mvnw spring-boot:run/)
  assert.ok(body('spring-catalog-lesson','windows').includes('.\\mvnw.cmd spring-boot:run'))
  assert.match(body('linux-project-lesson','macos'),/Linux/)
  assert.equal(body('linux-project-lesson','macos'),body('linux-project-lesson','windows'))
  assert.match(body('first-github','macos'),/从本地 Git 获取/)
  assert.match(body('first-github','windows'),/提交并验收/)
})

test('local practice precedes Git, GitHub submission follows the completed web form',()=>{
  const sequence=tasks.filter(t=>t.stageId==='web').sort((a,b)=>a.order-b.order)
  const lesson=(t)=>JSON.stringify([t,...courses.filter(c=>c.taskId===t.id)])
  const layout=sequence.findIndex(t=>t.id==='css-layout')
  const form=sequence.findIndex(t=>t.id==='js-form')
  assert.ok(layout>0&&form>layout)
  for(const task of [...tasks.filter(t=>t.stageId==='computer'),...sequence.slice(0,layout+1)]){
    assert.doesNotMatch(lesson(task),/\bgit\b|github|\.gitkeep/i,task.id)
  }
  for(const task of sequence.slice(layout+1,form+1)){
    assert.doesNotMatch(lesson(task),/github|git push|gh auth/i,task.id)
  }
  for(const id of ['file-workspace','archive-exercise','html-profile','css-layout','js-form']){
    assert.equal(tasks.find(t=>t.id===id)?.evaluation,'local',id)
  }
  for(const command of ['git commit','git diff','git restore']){
    assert.ok(sequence.slice(layout+1,form).some(t=>lesson(t).includes(command)),command)
  }
  assert.equal(sequence.at(-1).id,'web-publish')
  assert.equal(sequence.at(-1).evaluation,'auto')
  assert.equal(sequence.at(-1).directory,'js-form')
  assert.equal(courses.find(c=>c.id==='first-github').stageId,'web')
  assert.doesNotMatch(readFileSync(new URL('../public/assets/workspace-checklist.txt',import.meta.url),'utf8'),/git|仓库/i)
})

test('the web stage explains the two codes and HTTPS, with SSH reserved for Linux',()=>{
  for(const os of ['macos','windows','other']){
    const git=webCourses(os)
    for(const command of ['git --version','gh --version','gh auth login','gh auth status','git init -b main','git add js-form','git commit -m','git push -u origin main','/commit/']){
      assert.ok(git.includes(command),command)
    }
    for(const word of ['GitHub.com','Login with a web browser','HTTPS','credential helper','设备码','两步验证','github.com/login/device']){
      assert.ok(git.includes(word),word)
    }
    for(const course of courses.filter(c=>c.stageId==='computer'||c.stageId==='web')){
      assert.doesNotMatch(body(course.id,os),/\bssh\b|git@github\.com/i,course.id)
    }
    assert.match(body('linux-project-lesson',os),/ssh -T git@github\.com/)
    const zip=body('zip-practice-lesson',os)
    for(const term of ['archive-exercise','文件夹','文本文件','归档练习','exercise.txt','restored']){
      assert.ok(zip.includes(term),term)
    }
  }
  assert.match(webCourses('macos'),/brew install gh/)
  assert.match(webCourses('windows'),/winget install --id GitHub.cli/)
})
