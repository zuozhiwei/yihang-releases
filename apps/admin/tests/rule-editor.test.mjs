import assert from 'node:assert/strict'
import test from 'node:test'
import {ruleField,validateRule} from '../src/rule-editor.ts'

const archive={caseId:'archive',type:'file',kind:'zip',path:'workshop.zip',entry:'exercise.txt',restored:'restored',text:'归档练习'}
const check=(...cases)=>validateRule(JSON.stringify({cases}),'auto')
const edit=(patch)=>check({...archive,...patch})

test('local practice requires checks and hides GitHub submission instructions',()=>{
  for(const source of ['', '{"cases":[]}']){
    assert.match(validateRule(source,'local').error,/本地实操至少需要一条/)
    assert.match(validateRule(source,'auto').error,/自动验收至少需要一条/)
    assert.equal(validateRule(source,'manual').error,undefined)
  }
  const rule={cases:[archive]}
  assert.deepEqual(validateRule(JSON.stringify(rule),'local').value,rule)
  assert.match(ruleField({kind:'file',evaluation:'local',rule},'tasks'),/data-submission-guide hidden/)
  assert.doesNotMatch(ruleField({kind:'file',evaluation:'auto',rule},'tasks'),/data-submission-guide hidden/)
})

test('the ZIP example is selectable, validates and preselects for existing ZIP tasks',()=>{
  const form=ruleField({kind:'file',rule:{cases:[archive]}},'tasks')
  assert.match(form,/<option value="zip" selected>ZIP 压缩与解压/)
  const sample=form.match(/data-rule-code[^>]*><code>([^<]+)<\/code>/)[1]
  assert.deepEqual(validateRule(sample,'auto').value,{cases:[archive]})
  assert.match(ruleField({kind:'file'},'tasks'),/<option value="file" selected>/)
  assert.equal(check(archive,{caseId:'note',type:'file',path:'note.txt',firstLine:'第一行'}).error,undefined)
  assert.equal(edit({path:'dir/workshop.ZIP',restored:'dir/out',timeoutMs:60000}).error,undefined)
  assert.match(edit({timeoutMs:60001}).error,/timeoutMs/)
})

test('ZIP-specific fields are required and exclusive even for empty or false properties',()=>{
  for(const key of ['path','entry','restored','text']){
    for(const value of [undefined,'',null,42,[]])assert.match(edit({[key]:value}).error,new RegExp(key))
  }
  for(const key of ['entry','restored','text']){
    for(const kind of ['file','directory',undefined]){
      assert.match(check({caseId:'note',type:'file',kind,path:'note',[key]:''}).error,/zip/)
    }
    assert.match(check({caseId:'api',type:'http',path:'/',[key]:null}).error,/zip/)
  }
  for(const [key,value] of Object.entries({extension:'.zip',firstLine:'归档练习',nonEmpty:false,contains:'',match:'',html:[],other:null})){
    assert.match(edit({[key]:value}).error,new RegExp(key))
  }
})

test('ZIPs and extracted files must have disjoint paths inside the submitted folder',()=>{
  for(const key of ['path','restored']){
    for(const name of ['/a.zip','../a.zip','./a.zip','sub//a.zip','sub/  /a.zip','a\\b.zip','b:c.zip','a\tb.zip','a\u0080b.zip']){
      assert.match(edit({[key]:name}).error,new RegExp(key))
    }
    for(const dir of ['.git','node_modules','.idea','.vscode','__pycache__']){
      assert.match(edit({[key]:'sub/'+dir+'/a.zip'}).error,new RegExp(key))
    }
  }
  assert.match(edit({path:'file.txt'}).error,/path/)
  for(const name of ['.','..','  ','/name','restored/name','a:b','a\\b','a\nb','a\u007fb','.DS_Store','desktop.ini','Thumbs.db','__MACOSX','.git','node_modules','.vscode','.idea','__pycache__']){
    assert.match(edit({entry:name}).error,/entry/)
  }
  for(const restored of ['workshop.zip','workshop.zip/out'])assert.match(edit({restored}).error,/restored/)
  assert.match(edit({path:'restored/sub/file.zip'}).error,/restored/)
  assert.equal(edit({path:'restored-workshop.zip'}).error,undefined)
  assert.equal(edit({path:'dir/'.repeat(31)+'a.zip'}).error,undefined)
  assert.match(edit({path:'dir/'.repeat(32)+'a.zip'}).error,/path/)
  assert.equal(edit({restored:'dir/'.repeat(30)+'x'}).error,undefined)
  assert.match(edit({restored:'dir/'.repeat(31)+'x'}).error,/restored/)
  assert.equal(edit({path:'课'.repeat(340)+'.zip'}).error,undefined)
  assert.match(edit({path:'课'.repeat(341)+'.zip'}).error,/path/)
  assert.equal(edit({restored:'a',entry:'b'.repeat(1022)}).error,undefined)
  assert.match(edit({restored:'a',entry:'b'.repeat(1023)}).error,/entry/)
})

test('ZIP text uses UTF-8 bytes, preserves spaces and requires exactly one nonempty line',()=>{
  for(const text of ['   ','a\nb','first\r','x\r\n'])assert.match(edit({text}).error,/text/)
  const text='练'.repeat(1365)+'x'
  assert.equal(edit({text}).value.cases[0].text,text)
  assert.match(edit({text:text+'x'}).error,/4096/)
  assert.equal(edit({text:' 归档 '}).value.cases[0].text,' 归档 ')
})

test('all published task rules validate and select their matching example',async()=>{
  const {readFile}=await import('node:fs/promises')
  const data=JSON.parse(await readFile(new URL('../../../content/seed/courses.json',import.meta.url),'utf8'))
  const samples={'css-layout':'layout','java-cost':'java','js-form':'browser','nginx-proxy':'nginx','linux-project':'linux','library-integration':'loans'}
  for(const task of data.tasks.filter(task=>task.kind!=='micro')){
    const result=validateRule(JSON.stringify(task.rule),task.evaluation)
    assert.equal(result.error,undefined,task.id+' '+result.error)
    if(samples[task.id])assert.ok(ruleField(task,'tasks').includes('value="'+samples[task.id]+'" selected'),task.id)
  }
})

test('fixed Java, nginx and browser probes cannot be replaced with commands',()=>{
  const java={caseId:'java-cost',type:'java'}
  assert.ok(check({...java,command:'anything'}).error)
  assert.ok(check({...java,caseId:'not-supported'}).error)
  assert.ok(check({caseId:'proxy',type:'http',kind:'nginxProxy',path:'/',method:'GET',statusCode:200}).error)
  assert.ok(check({caseId:'layout',type:'browser',steps:[{action:'responsiveCards'}]}).error)
  assert.ok(check({caseId:'signup',type:'browser',steps:[{action:'submitProbe',selector:'#name'}]}).error)
})
