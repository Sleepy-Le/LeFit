// Offline collector for closed JSONL segments. No HTTP endpoints or application database access.
import { createCipheriv, createDecipheriv, randomBytes } from 'node:crypto'
import { openSync, closeSync, writeFileSync, readFileSync, statfsSync, lstatSync, readdirSync, unlinkSync, fsyncSync, linkSync } from 'node:fs'
import { join, resolve } from 'node:path'
import { pathToFileURL } from 'node:url'

const day = 86400000
const limit = 32 * 1024 * 1024
const purposes = ['network','security','admin','permission','consent','export','closure','rights','review']
const methods = ['GET','HEAD','POST','PUT','DELETE','PATCH','OPTIONS','OTHER']
const segment = /^(network|security|admin|permission|consent|export|closure|rights|review)-\d{13}-[a-f0-9]{24}\.gcm$/
function check(ok) {
  if (!ok) throw Error('invalid archive input or integrity failure')
}

function project(row, now) {
  const { purpose, method, request_id, status, time } = row
  const stamp = Date.parse(time)
  check(purposes.includes(purpose) && stamp <= now + 60000)
  const event = {purpose, time:new Date(stamp).toISOString()}
  if (purpose === 'review') {
    check(['release','withhold','stop'].includes(row.action))
    event.action = row.action
  } else {
    check(methods.includes(method) && Number.isInteger(status) && status >= 100 && status <= 599)
    Object.assign(event,{method,status})
  }
  if (typeof request_id === 'string' && /^(?:[a-f0-9]{32}|[a-f0-9]{8}(?:-[a-f0-9]{4}){3}-[a-f0-9]{12})$/.test(request_id))
    event.request_id = request_id
  for (const k of ['latency_ms','seconds','bytes','tokens_in','tokens_out','error_code'])
    if (Number.isFinite(row[k]) && row[k]>=0) event[k]=row[k]
  return event
}

export function seal(dir, key, lines, now=Date.now(), reserve=1024**3) {
  check(Buffer.byteLength(lines)<=limit && Number.isSafeInteger(reserve) && reserve>0)
  const groups = new Map()
  for (const line of lines.trim().split('\n')) {
    const row=project(JSON.parse(line), now)
    if (!groups.has(row.purpose)) groups.set(row.purpose, [])
    groups.get(row.purpose).push(row)
  }
  const disk=statfsSync(dir)
  if (disk.bavail*disk.bsize < reserve+3*Buffer.byteLength(lines)) throw Error('capacity alarm')
  for (const [purpose, events] of groups) {
    const nonce=randomBytes(12)
    const cutoff=events.reduce((n,e)=>Math.max(n, Date.parse(e.time)),now)
    const name=purpose+'-'+cutoff+'-'+nonce.toString('hex')+'.gcm'
    const cipher=createCipheriv('aes-256-gcm',key,nonce)
    cipher.setAAD(Buffer.from(name))
    const data=Buffer.concat([cipher.update(JSON.stringify(events)),cipher.final(),cipher.getAuthTag()])
    const target=join(dir,name)
    const fd=openSync(target+'.part','wx',0o600)
    try { writeFileSync(fd,data); fsyncSync(fd) } finally { closeSync(fd) }
    linkSync(target+'.part',target)
    unlinkSync(target+'.part')
  }
  return groups.size
}

export function inspect(dir,key,{now=Date.now(),days=190,id,prune=false}={}) {
  check(Number.isSafeInteger(days) && days>=186 && days<=3650)
  const expired=[]
  const counts={}
  for (const name of readdirSync(dir)) {
    if (name.endsWith('.part')) throw Error('incomplete segment')
    if (!name.endsWith('.gcm')) continue
    check(segment.test(name))
    const file=join(dir,name)
    const stat=lstatSync(file)
    check(stat.isFile() && stat.size<=limit*3)
    const [purpose,stamp,iv]=name.slice(0,-4).split('-')
    const data=readFileSync(file)
    const cipher=createDecipheriv('aes-256-gcm',key,Buffer.from(iv,'hex'))
    cipher.setAAD(Buffer.from(name))
    cipher.setAuthTag(data.subarray(-16))
    const rows=JSON.parse(Buffer.concat([cipher.update(data.subarray(0,-16)),cipher.final()]))
    for (const row of rows) {
      check(row.purpose===purpose)
      if (!id || row.request_id===id) counts[purpose]=(counts[purpose]||0)+1
    }
    if (now-Number(stamp)>=days*day) expired.push(file)
  }
  // Verify the entire key epoch before deleting anything.
  if (prune) for (const file of expired) unlinkSync(file)
  return {counts,expired:expired.length}
}

if (process.argv[1] && import.meta.url===pathToFileURL(process.argv[1]).href) {
  try {
    const [op,folder,keyFile,input]=process.argv.slice(2)
    check(['seal','check','prune'].includes(op))
    const dir=resolve(folder)
    const priv = path => {
      const stat=lstatSync(path)
      check(process.platform==='win32' || !(stat.mode & 0o077))
      return stat
    }
    check(priv(dir).isDirectory() && priv(keyFile).isFile() && priv(keyFile).size===32)
    const key=readFileSync(keyFile)
    if(op==='seal') {
      check(priv(input).isFile() && priv(input).size<=limit)
      console.log({segments:seal(dir,key,readFileSync(input,'utf8'),Date.now(),Number(process.env.ARCHIVE_RESERVE_BYTES||1024**3))})
    } else {
      check(op!=='prune' || input==='--confirm-expiry')
      console.log(inspect(dir,key,{days:Number(process.env.NETWORK_LOG_DAYS||190),prune:op==='prune',id:op==='check'?input:undefined}))
    }
  } catch (e) {
    console.error(e.message==='capacity alarm'?'ARCHIVE_CAPACITY_LOW':'ARCHIVE_CHECK_FAILED')
    process.exitCode=1
  }
}
