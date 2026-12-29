const fs=require('fs'),assert=require('assert/strict'),vm=require('vm')
const src=fs.readFileSync('webui/app.js','utf8')
const ctx={setInterval(){},esc:String,performance:{now:()=>1e4}}
vm.runInNewContext(src.slice(src.indexOf('function pauseLabel'),src.indexOf('function render(data)')),ctx)
const p={mode:'idle',total:300,remaining:217,trigger:'VRAM',limit:10,gpu:2,threshold:256,mib:120}
const v={state:'paused',progress:p,age:0,reason:'gpu'}
let html=ctx.pauseBadge({workerPauses:{Joe:v}},'Joe')
for(const word of ['3:37','1:23 / 5:00','progress','120 / 256','Last reset · VRAM'])assert.ok(html.includes(word),word)
assert.equal(ctx.countdownView(v,7).label,'Resume in 3:30')
assert.match(ctx.countdownView(v,26).label,/awaiting update/)
for(const mode of ['busy','unknown','manual','checking']){p.mode=mode;assert.equal(ctx.countdownView(v,0).timer,undefined)}
assert.equal(ctx.countdownView({state:'resuming'},0).label,'Resuming')
console.log('PASS dashboard countdown, stale data, legacy, manual and trigger states')
vm.runInNewContext(src.slice(src.indexOf('const resumeRequests'),src.indexOf('function pauseLabel')),ctx)
const node={hostUuid:'Joe',identityVerification:'pinned'}
assert.match(ctx.speedLine({workerSpeeds:{Joe:{n:4,p:4,d:3,prefill:451.27,decode:68.43}}},node),/451\.3.*68\.4/)
assert.match(ctx.speedLine({},node),/—/)
p.session='test'
assert.match(ctx.resumeButton({workerPauses:{Joe:v}},node),/Resume now/)
assert.equal(ctx.resumeButton({workerPauses:{Joe:{...v,age:27}}},node),'')
assert.equal(ctx.resumeButton({workerPauses:{Joe:v}},{...node,identityVerification:'unverified'}),'')
console.log('PASS rates, missing data, stale and unverified worker controls')

ctx.workerTitle=id=>id==='a'?'JoeGaming':id
assert.match(ctx.speedLine({workerResults:{p:{status:'Retried on',worker:'a',at:1}}},{hostUuid:'p'}),/Retried on JoeGaming/)
assert.match(ctx.speedLine({workerResults:{p:{status:'Completed without timing data',at:2}}},{hostUuid:'p'}),/Completed without timing data/)

const badge=(v,kind='pinned')=>ctx.pairVersionBadge({version:'2.6.3',basalt:{Joe:{PairVersion:v,State:'unsupported'}}},{...node,identityVerification:kind})
assert.match(badge('2.6.2'),/v2.6.2.*Update locally/)
assert.match(badge('2.6.3'),/Matches desktop target/)
assert.match(badge('2.10.0'),/Newer than desktop target/)
assert.match(badge(undefined,'local'),/v2.6.3/)
for(const v of [undefined,'<script>','bad'])assert.match(badge(v),/PAIR unknown/)
assert.match(badge('2.6.2','unverified'),/PAIR unknown/)
console.log('PASS worker and gateway versions, numeric comparison, legacy and unverified nodes')

const remoteBadge=phase=>ctx.pairVersionBadge({version:'2.6.4',basalt:{Joe:{PairVersion:'2.6.4',LatestVersion:'2.7.0',UpdateSession:'a'.repeat(32),UpdatePhase:phase}}},node)
assert.match(remoteBadge('idle'),/desktopUpdate.*data-version="2.7.0"/)
assert.match(remoteBadge('waiting'),/Waiting for jobs/)
assert.doesNotMatch(remoteBadge('installing'),/desktopUpdate/)
assert.match(remoteBadge('failed'),/Update failed/)
console.log('PASS desktop update controls, wait, restart and failure')
const toggle=src.slice(src.indexOf(' const bs=n.identityVerification===\'pinned\'&&data.basalt?.[n.hostUuid];'),src.indexOf(' html+=(count?'))
function toggleFor(State){
 const c={data:{basalt:{Joe:{State,Remote:true}}},n:node,html:'',esc:String}
 vm.runInNewContext(toggle,c)
 return c.html
}
assert.equal(toggleFor('unsupported'),'')
assert.match(toggleFor('off'),/bsToggle/)
assert.match(toggleFor('ready'),/bsToggle/)
console.log('PASS unsupported hidden and supported controls retained')

const paired={hostUuid:'one',name:'Poppy',ipAddress:'192.168.2.15',identityVerification:'pinned'}
const claim={...paired,name:'POPPY',identityVerification:'unverified',discoveryRecordId:'another'}
for(const records of [[claim,paired],[paired,claim],[paired,{...claim,hostUuid:''}]]){
 const rows=ctx.cardNodes(records)
 assert.equal(rows.length,1);assert.equal(rows[0],paired);assert.equal(records.length,2)
}
for(const other of [{...claim,hostUuid:'two'},{...claim,ipAddress:'192.168.2.10'},{...paired,hostUuid:'two'}])assert.equal(ctx.cardNodes([paired,other]).length,2)
assert.equal(ctx.cardNodes([claim]).length,1)
assert.doesNotMatch(ctx.pairVersionBadge({version:'2.6.5',desktopVersion:'2.6.4',basalt:{Joe:{PairVersion:'2.6.4',UpdateSession:'test'}}},node),/Update/)
console.log('PASS duplicate discovery, distinct identities, raw records and independent desktop version')
