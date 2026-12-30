import test from 'node:test'
import assert from 'node:assert/strict'
import {submissionLink,directoryError} from '../src/submissionLink.ts'

test('fixed GitHub URLs need a single field and cannot inherit a stale version',()=>{
  const repo='https://github.com/student/work', sha='c'.repeat(40)
  for(const url of [repo+'/commit/'+sha,repo+'/pull/27']){
    assert.equal(submissionLink(url).error,'')
    assert.equal(submissionLink(' '+url+' ','b'.repeat(40)).commitSha,undefined)
  }
  assert.equal(submissionLink(repo,sha).commitSha,sha)
  assert.equal(submissionLink(repo).bare,true)
  for(const url of ['',repo,'1',repo+'/commit/abc',repo+'/pull/0',repo+'/tree/main',repo+'?a=1',repo.replace('github.com','github.com.invalid')])assert.ok(submissionLink(url).error)
  for(const bad of ['../notes','/Users/st/file-workspace','code/.git','code//file','a:b','.',''])assert.ok(directoryError(bad,true))
  assert.equal(directoryError('my-course/关卡一',true),'')
})
