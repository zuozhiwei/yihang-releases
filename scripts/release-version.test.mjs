import assert from 'node:assert/strict'
import test from 'node:test'
import {nextVersion} from './release-version.mjs'

test('Shanghai date, daily builds and promotion to stable',()=>{
  const day = new Date('2026-12-24T16:00:00Z')
  assert.equal(nextVersion('0.3.1','beta',day),'26.12.25-beta.1')
  assert.equal(nextVersion('26.12.25-beta.9','beta',day),'26.12.25-beta.10')
  assert.equal(nextVersion('26.12.25-beta.9','stable',day),'26.12.25')
  assert.throws(()=>nextVersion('26.12.25','beta',day))
  assert.throws(()=>nextVersion('26.12.26','stable',day))
  assert.equal(nextVersion('26.12.31-beta.7','beta',new Date('2026-12-31T16:00:00Z')),'27.1.1-beta.1')
})
