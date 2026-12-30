// SPDX-License-Identifier: Apache-2.0
// PAIR desktop companion. Only a local user can select the binary and model.
'use strict'
const fs=require('node:fs'), path=require('node:path'),os=require('node:os'),cp=require('node:child_process')
const run=require('node:util').promisify(cp.execFile)
const windows=process.platform==='win32', port=17836
const wait=ms=>new Promise(r=>setTimeout(r,ms))
const supported=cc=>['8.0','8.6','8.9'].includes(cc)
function buildConfig(source,dir){
 const m=source.models?.[0]
 if(source.version!==2||source.models.length!==1||typeof m?.model!=='string'||!m.model||!(/^[a-zA-Z0-9_./:+@-]{1,180}$/).test(m.alias||''))throw Error('Use a v2 config with one model and its exact Strata model ID as alias.')
 const config={version:2,models:[{...m,model:path.resolve(dir,m.model),gpu:0}],server:{host:'127.0.0.1',port}}
 return config
}
async function get(port,route,opts={},ms=4000){
 const r=await fetch('http://127.0.0.1:'+port+route,{redirect:'error',signal:AbortSignal.timeout(ms),...opts})
 if(!r.ok)throw Error('HTTP '+r.status+' on '+route)
 return r.json()
}
async function measure(engine,port,model,signal,request=get){
 const samples=[]
 for(let i=0;i<3;i++){
 const started=performance.now()
 const v=await request(port,'/v1/chat/completions',{method:'POST',headers:{'Content-Type':'application/json'},signal:AbortSignal.any([signal,AbortSignal.timeout(120000)]),body:JSON.stringify({model,stream:false,temperature:0,max_tokens:128,messages:[{role:'user',content:'Trial '+i+'. Write a 200 word travel report based on the following data. '+('The expedition reached a glacier at sunset. The crew logged the weather and terrain. '.repeat(32))}]})})
 if(v.error||!v.choices?.length)throw Error('Invalid response from '+engine)
 if(!i)continue // warmup
 const t=v.timings||v.usage?.timings||{}
 const rate=(n,ms,...values)=>values.concat(n*1000/ms).find(x=>Number.isFinite(x)&&x>0&&x<1e6)||0
 samples.push({Seconds:(performance.now()-started)/1000,Prefill:rate(t.prompt_n,t.prompt_ms,t.prompt_per_second,t.prefill_per_second,t.prefill_tps),Decode:rate(t.predicted_n,t.predicted_ms,t.predicted_per_second,t.decode_per_second,t.decode_tps)})
 }
 const avg=k=>samples.reduce((n,x)=>n+x[k],0)/Math.max(1,samples.filter(x=>x[k]).length)
 return {Engine:engine,Model:model,At:Math.floor(Date.now()/1000),Seconds:avg('Seconds'),Prefill:avg('Prefill'),Decode:avg('Decode')}
}
// Use only the installed platform updater. A remote request cannot supply a URL,
// credential, command line, installer or checksum.
// The worker operator must enable this read-only integration explicitly.
// Never inherit a model or port from an incoming cluster command.
async function detectBasalt(request=get){
 try{
 const health=await request(18080,'/health',{},1200)
 if(health?.loaded!==true)return ''
 const list=await request(18080,'/v1/models',{},1200)
 const id=list?.data?.[0]?.id
 return list?.data?.length===1&&typeof id==='string'&&/^[a-zA-Z0-9_./:+@-]{1,180}$/.test(id)?id:''
 }catch{return ''}
}
function desktopUpdate(api,busy,clock=Date.now){
 const session=require('node:crypto').randomBytes(16).toString('hex')
 let phase='idle',target='',deadline=0
 const running=()=>['checking','downloading','waiting','installing'].includes(phase)
 const valid=v=>typeof v==='string'&&/^\d{1,6}\.\d{1,6}\.\d{1,6}$/.test(v)
 function newer(a,b){
 if(!valid(a)||!valid(b))return false
 const x=a.split('.').map(Number),y=b.split('.').map(Number)
 return (x[0]-y[0]||x[1]-y[1]||x[2]-y[2])>0
 }
 function fields(){
 if(!api)return {}
 const s=api().getUpdateStatus()
 if((phase==='waiting'||phase==='installing')&&clock()>deadline)phase='timeout'
 if(phase==='installing'&&s.phase==='error')phase='failed'
 const latest=['available','downloaded'].includes(s.phase)&&newer(s.latestVersion,s.currentVersion)?s.latestVersion:''
 return {UpdateSession:session,UpdatePhase:phase,LatestVersion:latest}
 }
 async function begin(v){
 if(!api||running())return
 try{
 const u=api(),get=()=>u.getUpdateStatus()
 if(!newer(v,get().currentVersion))return
 if(['checking','downloading'].includes(get().phase)){phase='busy';return}
 phase='checking';target=v
 if(get().phase!=='downloaded')await u.checkForUpdates()
 if(get().phase==='error'){phase='failed';return}
 if(get().latestVersion!==v){phase='changed';return}
 if(get().phase==='available'){phase='downloading';await u.downloadUpdate()}
 if(get().phase!=='downloaded'||get().latestVersion!==target){phase='failed';return}
 deadline=clock()+15*60*1000;phase='waiting'
 }catch{phase='failed'}
 }
 async function accept(reply,sent){
 if(!api)return
 if(reply.updateVersion&&!running())return begin(reply.updateVersion)
 if(phase!=='waiting'||sent!=='waiting'||reply.updateHold!==true||reply.active!==0||busy())return
 if(clock()>deadline){phase='timeout';return}
 try{
 const u=api(),s=u.getUpdateStatus()
 if(s.phase!=='downloaded'||s.latestVersion!==target||!newer(target,s.currentVersion)){phase='failed';return}
 phase='installing';deadline=clock()+90000
 await u.quitAndInstallUpdate()
 if(u.getUpdateStatus().phase==='error')phase='failed'
 }catch{phase='failed'}
 }
 return {accept,fields,running}
}
function controller({app,updater,changing,dialog,refresh,invoke,blocked,job,link,sampleBusy,deferRestore}){
 const user=app.getPath('userData'),file=path.join(user,'basalt-pair.json'),lease=path.join(os.homedir(),'.pair-basalt-live.json')
 const helper=path.join(process.resourcesPath,'pair-worker-link'+(windows?'.exe':''))
 let detected=""
 let settings={},child,healthy=false,cap='',timer,operation='',note='',closing=false,benchmark=false,abort,reporting=false,restoring=false
 try{settings=JSON.parse(fs.readFileSync(file,'utf8'))}catch{}
 const save=()=>{fs.writeFileSync(file+'.tmp',JSON.stringify(settings,null,2),{mode:0o600});fs.renameSync(file+'.tmp',file)}
 const info=()=>({engine:'basalt',installed:!!settings.exe,enabled:!!child,running:!!child,starting:!!child&&!healthy,healthy,port,adopted:false,settings:{serverPort:port},phase:'idle'})
 const live=()=>healthy&&child&&!benchmark
 function clear(){try{fs.unlinkSync(lease)}catch{}}
 const updates=desktopUpdate(updater,()=>closing||benchmark||!!operation||!!changing?.()||job())
 async function report(){
 if(reporting||closing)return
 reporting=true
 try{
 const proc=child
 detected=''
 if(process.env.PAIR_BASALT_DETECT==='1'&&supported(cap)&&!settings.exe&&!child&&!blocked()&&!operation&&!benchmark){
 const other=await invoke('status','strata').catch(()=>null)
 if(other&&!other.running&&!other.starting)detected=await detectBasalt()
 if(closing||child||settings.exe||blocked()||operation||benchmark)detected=''
 }
 if(closing)return
 if(proc&&healthy){
 const ok=await get(port,'/health').then(v=>!!v.loaded).catch(()=>false)
 if(proc!==child)return
 if(!ok){clear();note='Health check failed';return}else note=''
 }
 if(live()||detected){
 fs.writeFileSync(lease+'.tmp',JSON.stringify({Model:detected||settings.alias,Detected:!!detected,Until:Math.floor(Date.now()/1000)+18}),{mode:0o600})
 fs.renameSync(lease+'.tmp',lease)
 }else clear()
 const state=benchmark?'benchmark':(live()||detected)?'ready':child?'starting':!supported(cap)?'unsupported':'off'
 const reportFields=updates.fields()
 let native=false
 if(state==='ready'&&process.env.PAIR_NATIVE_BASALT==='1'){
 native=await get(18081,'/_pair/basalt-ready',{},1000).then(v=>v.service==='pair-basalt-v1').catch(()=>false)
 if(closing||blocked()||proc!==child)return
 }
 const response=await run(helper,[path.join(user,'cluster'),'basalt','idle',JSON.stringify({...reportFields,Native:native,PairVersion:'2.7.0',Model:detected||(live()?settings.alias:''),State:state,Results:settings.results||[],Remote:!!settings.exe&&supported(cap)})],{windowsHide:true,timeout:6000})
 const reply=JSON.parse(response.stdout),cmd=reply.command
 if(reply.updateVersion&&operation)return
 void updates.accept(reply,reportFields.UpdatePhase).catch(()=>{})
 if(updates.running())return
 if(settings.exe&&supported(cap)&&!blocked()&&!operation&&!closing&&!job()&&((cmd==='start'&&!child)||(cmd==='stop'&&live())))void toggle()
 }catch{}finally{reporting=false}
 }
 async function configure(){
 const choose=async(title)=>{const a=await dialog.showOpenDialog({title,properties:['openFile']});return a.canceled?'':a.filePaths[0]}
 const exe=await choose('Select the trusted Basalt-Ampere executable')
 if(!exe)return
 if(path.basename(exe).toLowerCase()!==(windows?'basalt.exe':'basalt'))throw Error('Choose the basalt executable from its bin directory.')
 const source=await choose('Select a Basalt v2 JSON config with one model')
 if(!source)return
 const config=buildConfig(JSON.parse(fs.readFileSync(source,'utf8')),path.dirname(source))
 if(!fs.statSync(config.models[0].model).isFile())throw Error('Missing local model')
 const result=await dialog.showMessageBox({type:'question',buttons:['Cancel','Use this executable'],defaultId:0,cancelId:0,message:'Allow PAIR to run this local Basalt installation?',detail:exe+'\n'+config.models[0].model+'\nModel ID · '+config.models[0].alias+'\nThe paired Icarus administrator can start and stop this preset. PAIR will use GPU 0 and loopback port '+port+'.'})
 if(result.response!==1)return
 settings={exe,source,alias:config.models[0].alias,config};save()
 }
 async function stop(){
 const proc=child;healthy=false;clear()
 if(!proc)return info()
 if(windows){
 await run('taskkill.exe',['/PID',String(proc.pid),'/T','/F'],{windowsHide:true,timeout:12000}).catch(()=>{})
 }else{try{process.kill(-proc.pid,'SIGTERM')}catch{}}
 for(let i=0;i<70&&child===proc;i++)await wait(100)
 if(child===proc&&!windows){try{process.kill(-proc.pid,'SIGKILL')}catch{};await wait(400)}
 if(child===proc)throw Error('Basalt did not stop')
 await report();return info()
 }
 async function start(){
 if(child||closing||!supported(cap)||!settings.exe)throw Error('Check Basalt setup and GPU compatibility')
 const row=await invoke('status','strata').catch(()=>null)
 if(!row||row.running||row.enabled||row.starting)throw Error('Turn off Strata on this PC first.')
 const config=buildConfig(settings.config,user)
 const file=path.join(user,'basalt-local.json')
 fs.writeFileSync(file,JSON.stringify(config),{mode:0o600})
 await new Promise((resolve,reject)=>{const s=require('node:net').createServer();s.once('error',()=>reject(Error('Local Basalt port is occupied')));s.listen(port,'127.0.0.1',()=>s.close(resolve))})
 if(closing||child||abort?.signal.aborted)throw Error('Cancelled')
 const log=fs.openSync(path.join(user,'basalt-start.log'),'w',0o600)
 let proc
 try{proc=child=cp.spawn(settings.exe,['serve','--config',file],{cwd:path.dirname(settings.source),windowsHide:true,detached:!windows,stdio:['ignore',log,log]})}finally{fs.closeSync(log)}
 const lost=()=>{if(child===proc){child=null;healthy=false;clear();refresh()}}
 proc.once('exit',lost);proc.once('error',lost)
 try{
 const until=Date.now()+240000
 while(child===proc&&!closing&&Date.now()<until){
 if(abort?.signal.aborted)throw Error('Cancelled')
 const h=await get(port,'/health').catch(()=>null)
 if(h?.loaded){
 const models=await get(port,'/v1/models')
 if(!models.data?.some(m=>m.id===settings.alias))throw Error('Basalt returned a different model ID')
 if(child!==proc||closing)break
 healthy=true;await report();refresh();return info()
 }
 await wait(1000)
 }
 throw Error('Basalt failed to load. Check basalt-start.log in the PAIR profile.')
 }catch(e){if(child===proc)await stop();throw e}
 }
 async function compare(){
 const st=await invoke('status','strata'),opts=await invoke('get-settings','strata')
 if(!st.running||opts.adopted!==false||opts.external||!st.port||child||job()||blocked())throw Error('Start PAIR-managed Strata with the same model and wait until idle.')
 const v=await get(st.port,'/v1/models')
 if(!v.data?.some(m=>m.id===settings.alias))throw Error('The Strata model ID must match the Basalt alias.')
 if((await dialog.showMessageBox({buttons:['Cancel','Benchmark'],defaultId:0,cancelId:0,message:'Compare Strata and Basalt on this PC?',detail:'Icarus will drain this worker. PAIR runs a warmup and two timed requests per engine, then restores Strata. This can take several minutes.'})).response!==1)return
 if(blocked()||job())throw Error('Worker busy')
 benchmark=true;abort=new AbortController()
 let stopped=false,refreshing=false,interval,external=false
 try{
 const ack=await link('draining')
 if(ack.active||job()||closing||blocked())throw Error('Active requests detected. Try again when idle.')
 interval=setInterval(async()=>{
 if(refreshing)return
 refreshing=true
 try{if(await sampleBusy()){external=true;abort?.abort()}else if((await link('draining')).active||closing)abort?.abort()}catch{abort?.abort()}finally{refreshing=false}
 },5000)
 const runTest=async(engine,p)=>{operation='Testing '+engine;refresh();return measure(engine,p,settings.alias,abort.signal)}
 const a=await runTest('strata',st.port)
 if(abort.signal.aborted||job())throw Error('Interrupted')
 await invoke('stop','strata',120000);stopped=true
 operation='Loading Basalt';refresh()
 await start()
 const b=await runTest('basalt',port)
 settings.results=[a,b];save()
 }finally{
 clearInterval(interval)
 try{
 await stop()
 if(stopped&&!closing){
 if(external){deferRestore();await link('paused')}
 else{operation='Restoring Strata';refresh();await invoke('start','strata',300000)}
 }
 }finally{
 abort=null;benchmark=false
 if(!closing&&!(stopped&&external))await link('ready').catch(()=>{})
 }
 }
 }
 async function act(label,fn){
 if(operation||closing)return
 operation=label;note='';refresh()
 try{await fn()}catch(e){note=String(e.message).slice(0,220);dialog.showErrorBox('PAIR · Basalt',note)}
 finally{operation='';refresh();void report()}
 }
 function toggle(){return act('Switching',async()=>{
 if(blocked()||job())throw Error('Worker busy or paused')
 if(child){const ack=await link('draining');try{if(ack.active)throw Error('Requests are active');await stop();settings.enabled=false;save()}finally{await link('ready')}}else{await start();settings.enabled=true;save()}
 })}
 function card(){
 const state=!cap?'checking':!supported(cap)?'unsupported':benchmark?'benchmark':(live()||detected)?'ready':child?'starting':settings.exe?'off':'setup'
 const detail=detected?"Detected locally · managed outside PAIR":operation||note||(state==='unsupported'?'GPU 0 is unavailable or unsupported':state==='setup'?'Choose a local installation and model config':blocked()?'Worker paused or busy':'GPU 0 · SM '+cap)
 return {state,detail,alias:detected||settings.alias||'',busy:!!detected||!!operation||!!closing,blocked:!!blocked(),benchmark,
 results:(settings.results||[]).map(x=>x.Engine+' · '+x.Seconds.toFixed(2)+' s · '+(x.Decode?x.Decode.toFixed(1)+' tok/s':'no timing'))}
 }
 async function action(key){
 if(key==='status'||closing||updates.running())return card()
 if(key==='cancel'&&benchmark)abort?.abort()
 if(key==='releases')await require('electron').shell.openExternal('https://github.com/dunkman/Basalt-Ampere/releases')
 if(!operation&&!detected&&supported(cap)){
 if(key==='configure'&&!child)await act('Configuring',configure)
 if(settings.exe&&!blocked()){
 if((key==='start'&&!child)||(key==='stop'&&live()))await toggle()
 if(key==='benchmark'&&!child)await act('Preparing benchmark',compare)
 }
 }
 return card()
 }
 async function init(){
 clear()
 try{cap=(await run('nvidia-smi',['--query-gpu=compute_cap','--format=csv,noheader','-i','0'],{timeout:6000,windowsHide:true})).stdout.trim()}catch{cap='unknown'}
 if(closing)return
 refresh();void report();timer=setInterval(report,7000)
 if(settings.enabled&&supported(cap)&&!blocked()&&!closing)void act('Starting',start)
 }
 return {action,init,info,stop,start,get busy(){return benchmark||operation==='Switching'||operation==='Starting'},close(){closing=true;clearInterval(timer);abort?.abort();void stop().catch(()=>{})}}
}
module.exports={detectBasalt,desktopUpdate,controller,supported,buildConfig,measure}
