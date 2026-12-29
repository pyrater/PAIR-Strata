// Test the emitted Electron adapter, including its real module boundaries.
const fs=require('node:fs'),vm=require('node:vm'),assert=require('node:assert/strict'),path=require('node:path')
const platform=process.argv[2], res=path.resolve(process.argv[3])
const archive=fs.readFileSync(path.join(res,'app.asar'))
const header=JSON.parse(archive.subarray(16,16+archive.readUInt32LE(12)))
const file=header.files.out.files.main.files['main.js']
const start=8+archive.readUInt32LE(4)+Number(file.offset)
const main=archive.subarray(start,start+file.size).toString()
const from=main.indexOf('const {startIdle,endIdle,idleMenu}=')
const to=main.indexOf('},require);',from)
assert(from>0&&to>from)
const script=main.slice(from,to+11)+'\n;({startIdle,endIdle,idleMenu})'
for(const missing of [false,true]){
 const tmp=fs.mkdtempSync(path.join(require('node:os').tmpdir(),'pair-check-'))
 try{
 const electron={app:{getPath:()=>tmp},dialog:{},ipcMain:{handle(){},removeHandler(){}},powerMonitor:{getSystemIdleTime:()=>100}}
 const noop=()=>{}
 const ctx={console,process:{platform,resourcesPath:res,pid:1},getModularSupervisor:()=>({ready:false}),getModularBridgeState:()=>({getWorkloads:()=>[]}),EngineManagerNames:['strata','ollama'],idleSeconds:()=>100,idleSource:()=>'',watchInput:noop,sample$1:async()=>({gpu:0,mib:0}),setInterval:()=>1,clearInterval:noop,setTimeout,clearTimeout,require:id=>{
 if(id==='electron')return electron
 if(id==='node:child_process')return {execFile:noop}
 if(id.endsWith('basalt.cjs')){
 if(missing)throw Object.assign(new Error('missing module'),{code:'MODULE_NOT_FOUND'})
 // Run actual controller and menu without touching real GPU, home or network.
 const c={module:{exports:{}},process:ctx.process,require:k=>k==='node:os'?{homedir:()=>tmp}:k==='node:child_process'?{execFile:noop}:require(k),clearInterval,setInterval:()=>1}
 vm.runInNewContext(fs.readFileSync(id,'utf8'),c)
 return c.module.exports
 }
 return require(id)
 }}
 const api=vm.runInNewContext(script,ctx)
 api.startIdle(noop)
 const menu=api.idleMenu()
 assert(menu.length)
 assert.equal(menu.some(x=>x.label?.startsWith('Basalt ·')), !missing)
 api.endIdle()
 console.log('PASS',platform,missing?'missing companion':'packaged tray startup')
 }finally{fs.rmSync(tmp,{force:true,recursive:true})}
}
