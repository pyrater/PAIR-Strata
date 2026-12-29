const {desktopUpdate}=require('./basalt.cjs'),assert=require('node:assert/strict')
async function test(){
 let state={currentVersion:'2.6.4',phase:'idle'},busy=true,now=1,calls=[]
 const api={getUpdateStatus:()=>state,checkForUpdates:async()=>{calls.push('check');state={...state,latestVersion:'2.10.0',phase:'available'}},downloadUpdate:async()=>{calls.push('download');state.phase='downloaded'},quitAndInstallUpdate:async()=>calls.push('install')}
 const d=desktopUpdate(()=>api,()=>busy,()=>now),cmd=updateVersion=>d.accept({updateVersion},'idle')
 const ack=(active=0,updateHold=true)=>d.accept({active,updateHold},'waiting')
 for(const v of ['2.6.4','2.5.0','https://example.org'])await cmd(v)
 assert.deepEqual(calls,[])
 await cmd('2.6.5');assert.equal(d.fields().UpdatePhase,'changed')
 await cmd('2.10.0');assert.equal(d.fields().UpdatePhase,'waiting')
 await ack();busy=false;await ack(1);await ack(0,false)
 assert.deepEqual(calls,['check','check','download'])
 await ack();await ack();assert.equal(calls.filter(x=>x==='install').length,1)
 state.phase='error';assert.equal(d.fields().UpdatePhase,'failed')
 await cmd('2.10.0');now+=901000;await ack();assert.equal(d.fields().UpdatePhase,'timeout')
 state.phase='idle';api.downloadUpdate=async()=>{state.phase='error'}
 await cmd('2.10.0');assert.equal(d.fields().UpdatePhase,'failed')
 console.log('PASS exact version, busy desktop, drain, missing lease, failed verification, single restart and timeout')
}
test().catch(e=>{console.error(e);process.exitCode=1})
