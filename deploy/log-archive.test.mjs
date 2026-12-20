import { test } from 'node:test'
import assert from 'node:assert/strict'
import { randomBytes } from 'node:crypto'
import { mkdtempSync, readdirSync, readFileSync, writeFileSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { seal, inspect } from './log-archive.mjs'

test('cross-month retention, restore, capacity, tamper and expiry', t => {
  const dir=mkdtempSync(join(tmpdir(),'lefit-log-'))
  t.after(()=>rmSync(dir,{recursive:true}))
  const key=randomBytes(32)
  const now=Date.parse('2027-08-31T23:59:59Z')
  const id='a'.repeat(32)
  const row={purpose:'network',method:'GET',time:new Date(now),request_id:id,status:200,body:'MARKER'}
  const lines=[row,{...row,purpose:'security',status:403}].map(r=>JSON.stringify(r)).join('\n')
  assert.throws(()=>seal(dir,key,lines,now,Number.MAX_SAFE_INTEGER),/capacity/)
  assert.throws(()=>seal(dir,key,JSON.stringify({...row,method:'POST\nMARKER'}),now,1))
  assert.equal(readdirSync(dir).length,0)
  assert.equal(seal(dir,key,lines,now,1),2)
  assert.throws(()=>inspect(dir,key,{days:185}))
  assert.throws(()=>inspect(dir,randomBytes(32)))
  const spring=Date.parse('2028-03-01T00:00:00Z')
  assert.deepEqual(inspect(dir,key,{now:spring,id,prune:true}),{counts:{network:1,security:1},expired:0})
  assert.deepEqual(inspect(dir,key,{id:'missing'}).counts,{})
  const file=join(dir,readdirSync(dir)[0])
  const backup=readFileSync(file)
  assert.ok(!backup.includes('MARKER') && !backup.includes(id))
  writeFileSync(file,backup.subarray(1))
  const later=spring+10*86400000
  assert.throws(()=>inspect(dir,key,{now:later,prune:true}))
  assert.equal(readdirSync(dir).length,2)
  writeFileSync(file,backup)
  assert.equal(inspect(dir,key,{now:later,prune:true}).expired,2)
  assert.equal(readdirSync(dir).length,0)
})
