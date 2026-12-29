const fs=require('node:fs'),vm=require('node:vm'),assert=require('node:assert/strict'),path=require('node:path')
const desktop=path.resolve(__dirname,'desktop')
const ts=require(desktop+'/node_modules/typescript')
const source=fs.readFileSync(desktop+'/src/electron/idle-engine.ts','utf8')
const js=ts.transpileModule(source+'\nexport {tick,configure,cfg}',{compilerOptions:{module:ts.ModuleKind.CommonJS,target:ts.ScriptTarget.ES2022}}).outputText
const dir=fs.mkdtempSync(require('node:os').tmpdir()+'/pair-')
let connected=false,inflight=0,events=[],healthy=true;let mib=0,gpu=0,idle=0,now=1e6,jobs=[],calls=[],ready=true
const engines=['strata','ollama','lmstudio','llamacpp','vllm'].map((engine,i)=>({engine,installed:true,enabled:i!==3,running:i!==3}))
const mods={
 './linux-activity':{watchInput(){},idleSource:()=>'Wayland input',idleSeconds:()=>idle,sample:async()=>({gpu,mib})},
 electron:{ipcMain:{handle(){},removeHandler(){}},app:{getPath:()=>dir},powerMonitor:{getSystemIdleTime:()=>idle}},
 'node:child_process':{execFile:(exe,args,opts,cb)=>{
 if(exe.includes('worker-link')){
 const phase=args[1];events.push(phase)
 return cb(connected?null:'gateway offline',JSON.stringify({protocol:'icarus-pause-1',active:inflight,blocked:phase!=='ready'}))
 }
 cb(gpu===null?'unavailable':null,String(gpu))
}},
 './service-bridge/modular-supervisor':{getModularSupervisor:()=>({ready,callProcess:async(b,method,args)=>{
 if(method==='engine:get-installed')return {engines:engines.map(e=>({...e,healthy}))}
 const row=engines.find(r=>r.engine===args.engine)
 if(method==='engine:get-settings')return {...row,adopted:row.engine==='lmstudio'}
 events.push(method);calls.push(method+':'+row.engine);row.enabled=row.running=method==='engine:start';return row
 }})},
 './service-bridge/modular-state':{getModularBridgeState:()=>({getSelfId:()=>'me',getWorkloads:()=>jobs})},
 '@/shared/constants/engines':{EngineManagerNames:engines.map(e=>e.engine)}
}
function boot(){
 let api={}
 vm.runInNewContext(js,{exports:api,process:{platform:'linux',pid:555,resourcesPath:'resources'},setInterval:()=>1,clearInterval:()=>{},Date:{now:()=>now},require:k=>mods[k]||require(k)})
 api.startIdle(()=>{});return api
}
const settle=()=>new Promise(r=>setImmediate(r))
async function tests(){
 let a=boot();await settle();assert.equal(calls.length,0)
 jobs=[{scheduledOn:'me',state:'running'}]
 a.configure({input:true});await settle();assert.equal(calls.length,0)
 assert.equal(events.at(-1),'draining')
 jobs=[{scheduledOn:'peer',state:'running'}]
 await a.tick();await settle();assert.equal(calls.length,0)
 connected=true;inflight=1
 await a.tick();await settle();assert.equal(calls.length,0);assert.equal(events.at(-1),'draining')
 inflight=0
 jobs=[{scheduledOn:'me',state:'queued'}]
 await a.tick();await settle();assert.equal(calls.length,0)
 jobs=[]

 await a.tick();await settle();assert.deepEqual(calls,['engine:stop:strata','engine:stop:ollama','engine:stop:vllm'])
 assert.equal(a.cfg.paused.length,3)
 assert.equal(events[events.indexOf('engine:stop')-1],'draining')
 await a.tick();await settle();assert.equal(events.at(-1),'paused')
 a.endIdle()
 idle=54;now+=54000;a=boot();await settle();assert.equal(calls.length,3)
 healthy=false;idle=309;now+=255000;await a.tick();await settle()
 assert.equal(a.cfg.paused.length,0);assert.equal(calls.length,6);assert.ok(!calls.some(c=>/lmstudio|llamacpp/.test(c)))
 await a.tick();await settle();assert.ok(!events.includes('ready'))
 healthy=true;await a.tick();await settle();assert.equal(events.at(-1),'ready')
 assert.ok(events.indexOf('resuming')<events.indexOf('engine:start'))
 calls=[];gpu=90;a.configure({input:false,gpu:true});await settle();assert.equal(calls.length,3)
 now+=5000;await a.tick();await settle();assert.equal(calls.length,3)
 gpu=0;now+=280000;await a.tick();await settle();assert.equal(calls.length,3)
 now+=25000;await a.tick();await settle();assert.equal(calls.length,6)
 gpu=null;await a.tick();await settle();assert.equal(calls.length,6)
 idle=0;a.configure({input:true});await settle();assert.equal(calls.length,9)
 a.configure({input:false,gpu:false});await settle();assert.equal(calls.length,12)
 await a.tick();await settle()
 calls=[];gpu=0;idle=500
 mib=511;a.configure({vram:true});await settle();assert.equal(calls.length,0)
 mib=512;await a.tick();await settle();assert.equal(calls.length,3)
 mib=4096;gpu=null;now+=360000;await a.tick();await settle();assert.equal(calls.length,3)
 mib=0;now+=200000;await a.tick();await settle();assert.equal(calls.length,3)
 now+=101000;await a.tick();await settle();assert.equal(calls.length,6)
 await a.tick();await settle()
 a.configure({manual:true,vram:false});await settle();assert.equal(calls.length,9)
 now+=610000;await a.tick();await settle();assert.equal(calls.length,9)
 a.configure({manual:false});await settle();assert.equal(calls.length,12)
 console.log('PASS VRAM boundary, held allocation with unavailable GPU counter, idle GPU, delay and manual override')
 console.log('PASS default off, active jobs, remote jobs, ownership, manual off, multiple engines, persistence, 5 min idle, GPU threshold, unavailable counters, resume now')
}
tests().catch(e=>{console.error(e);process.exitCode=1})
