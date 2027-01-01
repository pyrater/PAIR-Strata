const fs=require('node:fs'),vm=require('node:vm'),assert=require('node:assert/strict')
const src=fs.readFileSync('webui/app.js','utf8')
const ctx={esc:String,icon:()=>'',names:new Map([['gateway','icarus-pair']]),jobActive:()=>true,toMS:Number,jobInfo:()=>''}
vm.runInNewContext(src.slice(src.indexOf('function jobCard'),src.indexOf('function recordJobs'))+src.slice(src.indexOf('function cardCapabilities'),src.indexOf('function bindCapabilityHelp')),ctx)
const job={id:'gw-1',originatedFrom:'gateway',requestIP:'192.0.2.1',state:'running',createdAt:123}
assert.match(ctx.jobCard(job,0),/Requested from 192\.0\.2\.1/)
assert.match(ctx.jobCard({...job,requestHost:'desk'},0),/Requested from desk \(192\.0\.2\.1\)/)
assert.doesNotMatch(ctx.jobCard({...job,requestIP:null},0),/icarus-pair/)
const n={identityVerification:'pinned',hostUuid:'node'}
const Caps=[{Model:'alpha',Engine:'strata',Tools:1,Passed:2,Saved:2,Testable:true,Series:true}]
const data={previousCaps:{node:Caps}}
const paused=ctx.cardCapabilities(data,n,{Caps:[]})
assert.match(paused,/Last known/)
assert.match(paused,/Verified by a local test/)
assert.doesNotMatch(paused,/<button/)
assert.equal(ctx.cardCapabilities(data,{...n,identityVerification:'unverified'}),'')
assert.equal(ctx.cardCapabilities(data,{...n,loadedByEngine:{strata:['beta']}}),'')
const live=ctx.cardCapabilities(data,n,{Caps:[{...Caps[0],Tools:-1,Passed:0,Saved:0}],Probe:'idle'})
assert.doesNotMatch(live,/Last known|Verified by a local test/)
assert.match(live,/Tools .*disabled/)
assert.doesNotMatch(src,/Authorization:'Bearer '/)
console.log('PASS direct IP, hostname, paused and changed models, live overrides, pinned nodes only')
