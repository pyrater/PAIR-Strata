// Exercise each packaged platform updater with a fake release and installer.
const fs=require('node:fs'),vm=require('node:vm'),assert=require('node:assert/strict'),path=require('node:path'),crypto=require('node:crypto')
async function check(res,win){
 const buf=fs.readFileSync(path.join(res,'app.asar')),hdr=JSON.parse(buf.subarray(16,16+buf.readUInt32LE(12)))
 const f=hdr.files.out.files.main.files['main.js'],offset=8+buf.readUInt32LE(4)+Number(f.offset)
 const main=buf.subarray(offset,offset+f.size).toString()
 const ver=main.match(/const strataVersion = "([\d.]+)"/)[1]
 const next=process.argv[4]||'9.0.0',tag=(win?'windows':'omarchy')+'-v'+next
 const name='PAIR-Strata-'+(win?'Windows-x64':'Omarchy-x86_64')+'-'+next+'.zip'
 const digest='sha256:'+crypto.createHash('sha256').update('fixture').digest('hex')
 let installs=0,verified=0
 const env={strataVersion:ver,notifyUpdateAvailable(){},process:{env:{ProgramFiles:'/fake'},pid:5,execPath:'/test/.local/opt/nvpair-strata-774b52f/PAIR',resourcesPath:res},require$$0:{app:{getPath:()=>'/test'},BrowserWindow:{getAllWindows:()=>[]}},node_util:{promisify:()=>async(exe,args)=>({stdout:JSON.stringify([{tag_name:tag,assets:[{name,digest}]}])})},node_crypto:crypto,path$2:path,fs$1:{existsSync:()=>true,constants:fs.constants,createReadStream:async function*(){verified++;yield Buffer.from('fixture')}},promises$1:{mkdtemp:async()=>'/fixture',access:async()=>{},copyFile:async()=>{}},node_child_process:{spawn(){installs++;return {once(){}}}}}
 const api=vm.runInNewContext(main.slice(main.indexOf('const repo = "pyrater/PAIR-Strata"'),main.indexOf('function registerUpdateIpc()'))+';({getUpdateStatus,checkForUpdates,downloadUpdate,quitAndInstallUpdate})',env)
 assert.match(main,/id==="\.\/updater"\?\{getUpdateStatus,checkForUpdates,downloadUpdate,quitAndInstallUpdate\}/)
 const u=require(path.resolve(res,'basalt.cjs')).desktopUpdate(()=>api,()=>false)
 await u.accept({updateVersion:next},'idle')
 assert.equal(u.fields().UpdatePhase,'waiting',JSON.stringify(api.getUpdateStatus()))
 await u.accept({active:0,updateHold:true},'waiting')
 assert.equal(installs,1,JSON.stringify(api.getUpdateStatus()))
 assert.equal(verified,2)
 console.log('PASS',win?'Windows':'Omarchy',ver,'packaged updater verifies twice and launches simulated installer')
}
check(process.argv[2]||'stage/PAIR-Strata/resources',true).then(()=>check(process.argv[3]||'stage/PAIR-Omarchy/PAIR/resources',false)).catch(e=>{console.error(e);process.exitCode=1})
