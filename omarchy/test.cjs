const fs=require('node:fs'),vm=require('node:vm'),assert=require('node:assert/strict'),path=require('node:path')
const desktop=path.resolve(__dirname,'desktop')
const ts=require(desktop+'/node_modules/typescript')
const source=fs.readFileSync(desktop+'/src/electron/idle-engine.ts','utf8')
const js=ts.transpileModule(source+'\nexport {tick,configure,cfg}',{compilerOptions:{module:ts.ModuleKind.CommonJS,target:ts.ScriptTarget.ES2022}}).outputText
const dir=fs.mkdtempSync(require('node:os').tmpdir()+'/pair-')
let remote=false,connected=false,inflight=0,events=[],healthy=true;let mib=0,gpu=0,idle=0,now=1e6,jobs=[],calls=[],ready=true
const engines=['strata','ollama','lmstudio','llamacpp','vllm'].map((engine,i)=>({engine,installed:true,enabled:i!==3,running:i!==3}))
const mods={
 './linux-activity':{watchInput(){},idleSource:()=>'Wayland input',idleSeconds:()=>idle,sample:async()=>({gpu,mib})},
 electron:{ipcMain:{handle(){},removeHandler(){}},app:{getPath:()=>dir},powerMonitor:{getSystemIdleTime:()=>idle}},
 'node:child_process':{execFile:(exe,args,opts,cb)=>{
 if(exe.includes('worker-link')){
 const phase=args[1];events.push(phase)
 return cb(connected?null:'gateway offline',JSON.stringify({protocol:'icarus-pause-1',resume:remote && phase==='paused',active:inflight,blocked:phase!=='ready'}))
 }
 cb(gpu===null?'unavailable':null,String(gpu))
}},
 './service-bridge/modular-supervisor':{getModularSupervisor:()=>({ready,callProcess:async(b,method,args)=>{
 if(method==='engine:get-installed')return {engines:engines.map(e=>({...e,healthy}))}
 const row=engines.find(r=>r.engine===args.engine)
 if(method==='engine:status')return {...row}
 if(method==='engine:get-settings')return {adopted:row.engine==='lmstudio',...row}
 if(method==='engine:stop' && row.stuck)return {running:false,enabled:false}
 row.awaiting_model=false
 events.push(method);calls.push(method+':'+row.engine);row.enabled=row.running=method==='engine:start';return row
 }})},
 './service-bridge/modular-state':{getModularBridgeState:()=>({getSelfId:()=>'me',getWorkloads:()=>jobs})},
 '@/shared/constants/engines':{EngineManagerNames:engines.map(e=>e.engine)}
}
let monitors=[]
const originalExec=mods['node:child_process'].execFile
mods['node:child_process'].execFile=(exe,args,opts,cb)=>{
 if(exe!=='hyprctl')return originalExec(exe,args,opts,cb)
 assert.equal(args.join(' '),'-j monitors')
 cb(null,JSON.stringify(monitors))
}
function boot(){
 let api={}
 vm.runInNewContext(js,{exports:api,process:{platform:'linux',pid:555,resourcesPath:'resources'},setInterval:()=>1,clearInterval:()=>{},Date:{now:()=>now},require:k=>mods[k]||require(k)})
 api.startIdle(()=>{});return api
}
const settle=()=>new Promise(r=>setImmediate(r))
async function tests(){
 const file=dir+'/idle-engines.json'
 const defaults=a=>assert.deepEqual([a.cfg.gpu,a.cfg.limit,a.cfg.vram,a.cfg.mib,a.cfg.input,a.cfg.manual,a.cfg.minutes],[true,10,true,256,false,false,5])
 let a=boot();await settle();defaults(a);assert.equal(calls.length,0);a.endIdle()
 const old={gpu:false,vram:false,mib:512,limit:25,input:false,minutes:5,manual:false,paused:[]}
 fs.writeFileSync(file,JSON.stringify(old))
 a=boot();await settle();defaults(a);a.configure(old);await settle();a.endIdle()
 a=boot();await settle();assert.equal(a.cfg.gpu||a.cfg.vram,false);a.endIdle()
 fs.writeFileSync(file,JSON.stringify({...old,mib:1024,gpu:true,minutes:15}))
 a=boot();await settle();assert.deepEqual([a.cfg.mib,a.cfg.minutes,a.cfg.gpu,a.cfg.vram],[1024,15,true,false]);a.endIdle()
 fs.unlinkSync(file);gpu=9.9;mib=255;events=[]
 a=boot();await settle();assert.equal(events.length,0)
 gpu=10;await a.tick();await settle();assert.equal(events.length,0);now+=2000;await a.tick();await settle();assert.equal(events.at(-1),'draining')
 a.endIdle();gpu=0;mib=0;events=[]
 a=boot();await settle();assert.equal(calls.length,0)
 console.log('PASS new defaults, factory migration, opt-out, custom settings and GPU threshold')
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
 await a.tick();await settle();assert.equal(events.at(-1),'draining');assert.ok(!events.includes('paused'))
 a.endIdle()
 idle=54;now+=54000;a=boot();await settle();assert.equal(calls.length,3)
 healthy=false;idle=360;now+=306000;await a.tick();await settle()
 assert.equal(a.cfg.paused.length,0);assert.equal(calls.length,6);assert.ok(!calls.some(c=>/lmstudio|llamacpp/.test(c)))
 await a.tick();await settle();assert.ok(!events.includes('ready'))
 healthy=true;await a.tick();await settle();assert.equal(events.at(-1),'ready')
 assert.ok(events.indexOf('resuming')<events.indexOf('engine:start'))
 calls=[];gpu=90;a.configure({input:false,gpu:true});await settle();assert.equal(calls.length,0);now+=2000;await a.tick();await settle();assert.equal(calls.length,3)
 now+=5000;await a.tick();await settle();assert.equal(calls.length,3)
 gpu=0;now+=280000;await a.tick();await settle();assert.equal(calls.length,3)
 now+=25000;await a.tick();await settle();assert.equal(calls.length,6)
 gpu=null;await a.tick();await settle();assert.equal(calls.length,6)
 gpu=0;idle=0;a.configure({input:true});await settle();assert.equal(calls.length,9)
 a.configure({input:false,gpu:false,vram:false});await settle();assert.equal(calls.length,12)
 await a.tick();await settle()
 calls=[];gpu=0;idle=500
 mib=255;a.configure({vram:true});await settle();assert.equal(calls.length,0)
 mib=256;await a.tick();await settle();assert.equal(calls.length,3)
 mib=4096;gpu=null;now+=360000;await a.tick();await settle();assert.equal(calls.length,3)
 mib=0;now+=200000;await a.tick();await settle();assert.equal(calls.length,3)
 now+=101000;await a.tick();await settle();assert.equal(calls.length,6)
 await a.tick();await settle()
 a.configure({manual:true,vram:false});await settle();assert.equal(calls.length,9)
 now+=610000;await a.tick();await settle();assert.equal(calls.length,9)
 a.configure({manual:false});await settle();assert.equal(calls.length,12)
 await a.tick();await settle()
 engines[2].running=engines[2].enabled=false
 const st=engines[0]
 Object.assign(st,{running:false,enabled:true,awaiting_model:true,stuck:true})
 engines[1].enabled=false
 events=[];calls=[]
 a.configure({manual:true});await settle()
 assert.ok(calls.includes('engine:stop:ollama'))
 assert.ok(!events.includes('paused'))
 assert.match(fs.readFileSync(dir+'/idle-status.json','utf8'),/Failed verifying stop/)
 st.stuck=false;now+=7000;await a.tick();await settle()
 assert.equal(st.awaiting_model,false)
 await a.tick();await settle();assert.equal(events.at(-1),'paused')
 Object.assign(st,{running:true,enabled:true,adopted:true,external:{preset:'pair',port:17832},port:17832,settings:{serverPort:17832}})
 now+=16000;await a.tick();await settle();assert.equal(st.running,false)
 st.running=st.enabled=true;st.external.port=17833
 now+=16000;await a.tick();await settle();assert.equal(st.running,true);assert.equal(events.at(-1),'draining')
 a.endIdle()
 fs.unlinkSync(file);Object.assign(st,{running:true,adopted:false,external:undefined,enabled:true})
 now+=2000;mib=600;gpu=0;a=boot();await settle();await a.tick();await settle()
 assert.ok(!st.running);a.endIdle();mib=0;now+=1000
 a=boot();await settle();assert.ok(!st.running)
 now+=83000;await a.tick();await settle()
 const read=()=>JSON.parse(fs.readFileSync(dir+'/idle-status.json')).telemetry
 assert.equal(read().remaining,217);assert.equal(read().mode,'idle')
 gpu=null;now+=300000;await a.tick();await settle();assert.equal(read().mode,'unknown');assert.ok(!st.running)
 gpu=0;now+=290000;await a.tick();await settle();assert.ok(!st.running)
 now+=11000;await a.tick();await settle();assert.ok(st.running)
 await a.tick();await settle()
 const step=async()=>{now+=7000;await a.tick();await settle()}
 const pause=async()=>{mib=600;await step();await step();assert.ok(!st.running);mib=0}
 await pause()
 st.enabled=st.running=true;healthy=false
 await step();await step();assert.ok(st.running);assert.notEqual(events.at(-1),'ready')
 healthy=true;await step();assert.equal(events.at(-1),'ready');defaults(a)
 await pause();remote=true;await step();remote=false;await step();await step()
 assert.ok(st.running);assert.equal(events.at(-1),'ready');defaults(a)
 a.configure({manual:true});await settle();await step()
 const resume=a.idleMenu()[0].submenu.find(x=>x.label==='Resume now')
 assert.ok(resume.enabled);resume.click();await settle();await step()
 defaults(a);assert.ok(st.running);assert.equal(events.at(-1),'ready')
 gpu=80;await step();assert.ok(st.running);await step();assert.ok(!st.running)
 assert.ok(a.cfg.paused.includes('strata'))
 st.manual_off=true;gpu=0;const offAt=calls.length
 await step();now+=310000;await step();await step();await step()
 assert.ok(!st.running && !a.cfg.paused.includes('strata'))
 assert.ok(!calls.slice(offAt).includes('engine:start:strata'))
 assert.equal(events.at(-1),'ready')
 a.endIdle()
 for(const row of engines)Object.assign(row,{enabled:false,starting:false,running:false,awaiting_model:false})
 connected=true;remote=false;gpu=0;mib=0;idle=900;jobs=[];events=[]
 mods.electron.dialog={}
 let starts=0,live=false,manual=false
 const companion={init:async()=>{},close(){},info:()=>({engine:'basalt',installed:true,adopted:false,running:live,enabled:live,healthy:live,manual_off:manual}),
 start:async()=>{starts++;live=true;return companion.info()},stop:async()=>{live=false;return companion.info()}}
 mods[path.join('resources','basalt.cjs')]={controller:()=>companion}
 const saved=()=>fs.writeFileSync(file,JSON.stringify({...old,resourceDefaults:1,minutes:5,gpu:true,vram:true,mib:2048,paused:['basalt','unknown']}))
 saved();a=boot();await settle();assert.equal(a.cfg.paused.join(','),'basalt')
 mib=4416;now+=310000;await step();assert.equal(starts,0)
 mib=530;now+=280000;await step();assert.equal(starts,0)
 now+=25000;await step();await step()
 assert.equal(starts,1);assert.ok(live);assert.equal(a.cfg.paused.length,0);assert.equal(events.at(-1),'ready')
 a.endIdle();manual=true;live=false;saved();a=boot();await settle();now+=310000;await step();await step()
 assert.equal(starts,1);assert.equal(a.cfg.paused.length,0);a.endIdle()
 // Display power replaces automatic thresholds but retains manual and drain rules.
 live=true;manual=false;events=[];inflight=1;gpu=99;mib=5000;idle=0
 fs.writeFileSync(file,JSON.stringify({...old,resourceDefaults:1,gpu:true,input:true,vram:true,display:true}))
 a=boot();await settle()
 const menuItem=label=>a.idleMenu()[0].submenu.find(x=>x.label===label)
 assert.equal(menuItem('Follow display power').checked,true)
 const signal=async state=>{
 monitors=state==='unknown'?[{}]:[{dpmsStatus:false},{dpmsStatus:state==='on'}]
 await settle()
 await step()
 }
 await signal('on')
 assert.ok(live);assert.equal(events.at(-1),'draining')
 inflight=0;await step();await step()
 assert.ok(!live);assert.equal(events.at(-1),'paused')
 await signal('unknown');assert.ok(!live)
 await signal('off');assert.ok(live);assert.equal(starts,2)
 await step();assert.equal(events.at(-1),'ready')
 await signal('on');await step();assert.ok(!live)
 menuItem('Resume now').click();await settle();await step()
 assert.ok(live)
 await signal('off');await signal('on');await step();assert.ok(!live)
 menuItem('Pause now (until unchecked)').click();await settle()
 await signal('off');assert.ok(!live)
 menuItem('Pause now (until unchecked)').click();await settle();await step()
 assert.ok(live)
 await signal('on');await step();assert.ok(!live)
 a.endIdle()
 monitors=[]
 a=boot();await settle()
 assert.ok(!live)
 await signal('off');await step();assert.ok(live)
 gpu=0;mib=0;idle=500
 menuItem('Follow display power').click();await settle()
 assert.equal(a.cfg.display,false)
 assert.ok(a.cfg.input&&a.cfg.vram&&a.cfg.gpu)
 assert.equal(JSON.parse(fs.readFileSync(file,'utf8')).display,false)
 menuItem('Turn off and resume engines').click();await settle()
 assert.equal(a.cfg.display,false)
 a.endIdle()
 const presetFile=dir+'/basalt-pair.json'
 fs.writeFileSync(presetFile,JSON.stringify({enabled:true,exe:'managed',manualOff:false}))
 fs.writeFileSync(file,JSON.stringify({...old,display:true,resourceDefaults:1}))
 live=false
 a=boot();await settle()
 await signal('on');await step();assert.ok(!live)
 assert.ok(a.cfg.paused.includes('basalt'))
 await signal('off');await step();assert.ok(live)
 a.endIdle()
 fs.writeFileSync(presetFile,JSON.stringify({enabled:false,exe:'managed',manualOff:true}))
 live=false;manual=true
 a=boot();await settle();await signal('off');await step()
 assert.ok(!live);assert.ok(!a.cfg.paused.includes('basalt'))
 a.endIdle()
 console.log('PASS display on, drain, missing reading, immediate restore, manual pause, override, restart and opt-out')
 console.log('PASS Basalt restart, external VRAM hold, idle restore once, manual OFF')
 console.log('PASS manual OFF supersedes pending restore')
 console.log('PASS manual Strata, delayed health, remote resume, tray, fresh activity re-pause')
 console.log('PASS reboot during pause, 3:37 remaining, lost telemetry holds, recovery')
 console.log('PASS awaiting model, mismatched enabled flag, false stop success, retry, verified pause, adopted port checks')
 console.log('PASS VRAM boundary, held allocation with unavailable GPU counter, idle GPU, delay and manual override')
 console.log('PASS active jobs, remote jobs, ownership, manual off, multiple engines, persistence, 5 min idle, GPU threshold, unavailable counters, resume now')
}
tests().catch(e=>{console.error(e);process.exitCode=1})
