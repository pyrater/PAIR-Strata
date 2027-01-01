// SPDX-License-Identifier: Apache-2.0
// PAIR desktop companion. Only a local user can select the binary and model.
'use strict'
const fs=require('node:fs'), path=require('node:path'),os=require('node:os'),cp=require('node:child_process')
const run=require('node:util').promisify(cp.execFile)
const {bits,tester,identity}=require('./cap-probe.cjs')
const windows=process.platform==='win32', port=17836
const wait=ms=>new Promise(r=>setTimeout(r,ms))
const supported=cc=>['8.0','8.6','8.9'].includes(cc)
function buildConfig(source,dir){
 const m=source.models?.[0]
 if(source.version!==2||source.models.length!==1||typeof m?.model!=='string'||!m.model||!(/^[a-zA-Z0-9_./:+@-]{1,180}$/).test(m.alias||''))throw Error('Use a v2 config with one model and its exact Strata model ID as alias.')
 const inherited={}
 for(const k of ['vision','max-context','max-running'])if(source.engine?.[k]!=null)inherited[k]=source.engine[k]
 const config={version:2,models:[{...inherited,...m,model:path.resolve(dir,m.model),gpu:0}],server:{host:'127.0.0.1',port}}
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
// Read-only, loopback-only inventory. Never send launch arguments, paths or model contents.
function capability(engine,model,row={},args='',props={}){
 const flag=name=>[...args.matchAll(new RegExp('(?:^|\\s)--(?:'+name+')(?:=|\\s+)["\x27]?([^\\s"\x27]+)','gi'))].at(-1)?.[1]?.toLowerCase()
 const tri=v=>[true,1,'true','on','yes','enabled','gpu','cpu'].includes(v)?1:[false,0,'false','disabled','no','off','none'].includes(v)?-1:0
 const num=v=>{const m=/^(\d+)(k)?$/i.exec(String(v));return m?+m[1]*(m[2]?1024:1):0}
 const has=(...keys)=>{
  let yes=false
  for(const src of [row,row.capabilities,row.features,props,props.capabilities,props.features]){
   if(!src)continue
   for(const k of keys){
    const val=tri(src[k])
    if(val<0)return -1
    if(val>0||Array.isArray(src)&&src.includes(k))yes=true
   }
  }
  return yes?1:0
 }
 const mods=props.modalities||row.modalities||{}
 const mod=k=>Array.isArray(mods)?(mods.includes(k)?1:0):tri(mods[k])
 const combine=(...a)=>a.includes(-1)?-1:a.includes(1)?1:0
 const vision=combine(tri(flag('vision')),mod('vision'),mod('image'),has('vision_enabled','vision','supports_vision'))
 // Prefer live per-model values. /api/ps describes Ollama's running instance.
 const limit=(...values)=>values.map(num).find(n=>n>0&&n<=16777216)||0
 const ctx=limit(row.meta?.n_ctx,row.loaded_context_length,props.default_generation_settings?.n_ctx,row.n_ctx,engine==='ollama'?row.context_length:0,engine==='vllm'?row.max_model_len:0,flag('context|ctx-size|max-model-len|num-ctx'))
 const native=limit(row.meta?.n_ctx_train,row.n_ctx_train,engine==='llamacpp'?row.context_length:0)
 const slots=num(props.total_slots||flag('parallel|max-num-seqs'))
 const tools=combine(has('tools','tool_use','tool_calling','function_calling','supports_tools','supports_tool_calls','supports_tool_calling','supports_function_calling','tool_calls','tools_enabled'),tri(flag('tools|tool-calling')),/\s--(?:no-tools|disable-tool-calling)(?:\s|$)/i.test(' '+args)?-1:0)
 const video=combine(mod('video'),has('video','video_input','supports_video','supports_video_input'),tri(flag('video')),vision===-1?-1:0)
 const c={Engine:engine,Model:model,Vision:vision,Tools:tools,
 Audio:combine(has('audio_input','supports_audio_input','audio'),mod('audio')),JSON:has('json_schema','structured_output','structured_outputs','supports_json_schema'),
 Thinking:combine(tri(flag('thinking')),has('thinking','reasoning')),Context:ctx<=16777216?ctx:0,Slots:slots>0&&slots<=64?slots:1}
 if(native)c.NativeContext=native
 if(video)c.Video=video
 // Family and template hints can suggest tests, never grant dispatch.
 const qwen=/(?:^|[/_-])qwen4[-_]35b[-_]a3b(?:$|[.:/_-])/i.test(model)
 let hints=qwen?bits.Vision|bits.Tools|bits.Thinking|bits.Video:0
 if(has('trained_for_tool_use','supports_tool_use_template')===1||props.chat_template_caps?.supports_tools||flag('tool-call-parser')||/--enable-auto-tool-choice\b/.test(args))hints|=bits.Tools
 if(hints)c.Advertised=hints
 if(qwen&&!c.Audio)c.Unsupported=bits.Audio
 return c
}
async function inspectRuntime(engine,invoke,read=get,basalt){
 let args='',p=basalt?.port,revision='',instance='',uncertain=false
 const bind=(c,r,eligible=true,meta={})=>{
 if(basalt?.config){
  const m=basalt.config
  if(m.vision==='off'){c.Vision=-1;c.Video=-1}
  if(!c.Context&&Number.isSafeInteger(m['max-context'])&&m['max-context']>0&&m['max-context']<=16777216)c.Context=m['max-context']
  if(Number.isInteger(m['max-running'])&&m['max-running']>0&&m['max-running']<=64)c.Slots=m['max-running']
 }
 const {scope,fingerprints}=identity(c,r,meta,args,basalt?.config)
 const signature=require('node:crypto').createHash('sha256').update(JSON.stringify([c,p,revision,instance,args,fingerprints,uncertain,r.loaded_at,r.digest,r.instance_id])).digest('hex')
 Object.defineProperties(c,{scope:{value:scope},fingerprints:{value:fingerprints},uncertain:{value:uncertain},signature:{value:signature},testPort:{value:eligible&&!uncertain?p:0}})
 return c
 }
 if(!basalt){
  const st=await invoke('status',engine,1400)
  if(!st?.running||st.starting||st.healthy===false)return []
  const snap=await invoke('get-settings',engine,1250).catch(()=>null)
  uncertain=!snap||!!(snap.running&&snap.adopted===false&&!snap.external&&(snap.appliedRevision!==snap.revision||snap.effectiveServerPort&&snap.effectiveServerPort!==st.port&&st.port))
  revision=snap?.appliedRevision;instance=st.pid||st.started_at; p=st.port||snap?.effectiveServerPort
  if(snap?.running&&snap.adopted===false&&!snap.external&&snap.appliedRevision===snap.revision&&(!snap.effectiveServerPort||snap.effectiveServerPort===p))
   args=snap.settings?.launchText||''
 }
 if(!Number.isInteger(p)||p<1024||p>65535)return []
 const query=(route,opt={})=>read(p,route,opt,1100)
 const valid=id=>typeof id==='string'&&/^[A-Za-z0-9_./:+@-]{1,180}$/.test(id)
 if(engine==='ollama'){
  const rows=(await query('/api/ps')).models||[]
  return Promise.all(rows.filter(r=>valid(r.name)).slice(0,8).map(async r=>{
   const info=await query('/api/show',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({model:r.name})}).catch(()=>({}))
   return bind(capability(engine,r.name,{...r,capabilities:info.capabilities}),r)
  }))
 }
 if(engine==='lmstudio'){
  const rows=(await query('/api/v0/models')).data||[]
  return rows.filter(r=>r.state==='loaded'&&valid(r.id)).map(r=>bind(capability(engine,r.id,r),r))
 }
 const [list,props]=await Promise.all([query('/v1/models'),['llamacpp','strata'].includes(engine)?query('/props').catch(()=>({})):{}])
 const rows=(list.data||[]).filter(r=>valid(r.id)&&r.loaded!==false&&r.state!=='unloaded')
 if(basalt&&(rows.length!==1||rows[0].id!==basalt.model))return []
 return rows.map(r=>bind(capability(engine,r.id,r,rows.length===1?args:'',rows.length===1?props:{}),r,rows.length===1||r.loaded===true||r.state==='loaded',rows.length===1?props:{}))
}
async function capabilities(invoke,basalt){
 const scans=['strata','ollama','lmstudio','llamacpp','vllm',...(basalt?['basalt']:[])].map(e=>inspectRuntime(e,invoke,get,e==='basalt'?basalt:null).catch(()=>[]))
 const unique=new Map()
 for(const c of (await Promise.all(scans)).flat())unique.set(c.Engine+':'+c.Model,c)
 return [...unique.values()].slice(0,12)
}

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
function presetView(settings,status=''){
 const m=settings.config?.models?.[0]
 if(!m||!settings.exe)return
 const Revision=require('node:crypto').createHash('sha256').update(JSON.stringify([settings.exe,settings.config])).digest('hex')
 const integer=(v,max)=>Number.isSafeInteger(v)&&v>0&&v<=max?v:0
 return {Revision,Status:status,Vision:['dynamic','cpu','off','0'].includes(String(m.vision))?String(m.vision):'keep',Context:integer(m['max-context'],1048576),Running:integer(m['max-running'],64)}
}
function presetChange(settings,state,cmd){
 const m=/^preset:([a-f0-9]{64}):(ready|off):(keep|dynamic|cpu|0|off):(\d{1,7}):(\d{1,2})$/.exec(cmd)
 if(!m||m[1]!==presetView(settings)?.Revision||m[2]!==state)return
 const ctx=Number(m[4]),running=Number(m[5])
 if(ctx>1048576||ctx&&ctx<1024||running>64||!ctx&&!running&&m[3]==='keep')return
 const config=JSON.parse(JSON.stringify(settings.config))
 const model=config.models[0]
 if(m[3]!=='keep')model.vision=m[3]==='0'?0:m[3]
 if(ctx)model['max-context']=ctx
 if(running)model['max-running']=running
 return {...settings,config,results:[]}
}
function controller({app,updater,changing,dialog,refresh,invoke,blocked,job,link,sampleBusy,deferRestore}){
 const user=app.getPath('userData'),file=path.join(user,'basalt-pair.json'),lease=path.join(os.homedir(),'.pair-basalt-live.json')
 const helper=path.join(process.resourcesPath,'pair-worker-link'+(windows?'.exe':''))
 const probes=tester(path.join(user,'capability-tests-v1.json'))
 let detected="",presetStatus=""
 let settings={},child,healthy=false,cap='',timer,operation='',note='',closing=false,benchmark=false,abort,reporting=false,restoring=false
 try{settings=JSON.parse(fs.readFileSync(file,'utf8').replace(/^\uFEFF/,''))}catch{}
 const save=()=>{fs.writeFileSync(file+'.tmp',JSON.stringify(settings,null,2),{mode:0o600});fs.renameSync(file+'.tmp',file)}
 const info=()=>({engine:'basalt',manual_off:settings.manualOff===true,installed:!!settings.exe,enabled:!!child,running:!!child,starting:!!child&&!healthy,healthy,port,adopted:false,settings:{serverPort:port},phase:'idle'})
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
 const activeBasalt=state==='ready'?{port:detected?18080:port,config:detected?null:settings.config?.models?.[0],model:detected||settings.alias}:null
 const rows=await capabilities(invoke,activeBasalt)
 const Caps=probes.merge(rows)
 if(closing||proc!==child)return
 const packet={...reportFields,Preset:supported(cap)?presetView(settings,presetStatus):undefined,Probe:probes.phase,ProbeID:probes.id,Caps,Native:native,PairVersion:'2.8.8',Model:detected||(live()?settings.alias:''),State:state,Results:settings.results||[],Remote:!!settings.exe&&supported(cap)}
 const response=await run(helper,[path.join(user,'cluster'),'basalt','idle',JSON.stringify(packet)],{windowsHide:true,timeout:6000})
 const reply=JSON.parse(response.stdout),cmd=reply.command
 if(typeof cmd==='string'&&cmd.startsWith('preset:')){
  void applyPreset(cmd)
  return
 }
 if(typeof cmd==='string'&&cmd.startsWith('probe:')&&probes.phase!=='testing'){
 const idle=()=>!changing?.()&&!closing&&!blocked()&&!job()&&!operation&&!benchmark&&!updates.running()&&child===proc
 const current=async row=>(await inspectRuntime(row.Engine,invoke,get,row.Engine==='basalt'?activeBasalt:null)).some(x=>x.signature===row.signature&&x.testPort===row.testPort)
 void probes.run(rows,idle,current,get,cmd.slice(6),()=>void report()).finally(()=>void report())
 return
 }
 if(probes.phase==='testing')return
 if(reply.updateVersion&&operation)return
 void updates.accept(reply,reportFields.UpdatePhase).catch(()=>{})
 if(updates.running())return
 if(settings.exe&&supported(cap)&&!blocked()&&!operation&&!closing&&!job()&&((cmd==='start'&&!child)||(cmd==='stop'&&live())))void toggle()
 }catch{}finally{reporting=false}
 }
 async function applyPreset(cmd){
  if(operation||closing||blocked()||job()||changing?.()||updates.running()||probes.phase==='testing'||!supported(cap))return
  const wasOn=!!live(),previous=settings
  const next=presetChange(previous,wasOn?'ready':child?'starting':'off',cmd)
  if(!next)return
  operation='Applying preset';presetStatus='applying'
  let stopped=false,drained=false
  try{
   if(wasOn){
    const ack=await link('draining');drained=true
    if(ack.active||job()||closing||blocked()||!live())throw Error('Busy')
    await stop();stopped=true
   }
   if(closing||blocked()||job())throw Error('Interrupted')
   settings=next
   if(wasOn)await start()
   save();presetStatus='applied'
  }catch{
   presetStatus='rejected'
   if(settings===next&&child)await stop().catch(()=>{})
   settings=previous
   if(stopped&&!child&&!closing&&!blocked()&&!job()){
    try{await start();presetStatus='restored'}catch{presetStatus='restore-failed'}
   }
  }finally{
   if(drained&&!closing&&!blocked())await link('ready').catch(()=>{})
   operation='';refresh();void report()
  }
 }
 async function configure(){
 const choose=async(title)=>{const a=await dialog.showOpenDialog({title,properties:['openFile']});return a.canceled?'':a.filePaths[0]}
 const exe=await choose('Select the trusted Basalt-Ampere executable')
 if(!exe)return
 if(path.basename(exe).toLowerCase()!==(windows?'basalt.exe':'basalt'))throw Error('Choose the basalt executable from its bin directory.')
 const source=await choose('Select a Basalt v2 JSON config with one model')
 if(!source)return
 const config=buildConfig(JSON.parse(fs.readFileSync(source,'utf8').replace(/^\uFEFF/,'')),path.dirname(source))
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
 if(operation||closing||probes.phase==='testing')return
 operation=label;note='';refresh()
 try{await fn()}catch(e){note=String(e.message).slice(0,220);dialog.showErrorBox('PAIR · Basalt',note)}
 finally{operation='';refresh();void report()}
 }
 function toggle(){return act('Switching',async()=>{
 if(blocked()||job())throw Error('Worker busy or paused')
 if(child){const ack=await link('draining');try{if(ack.active)throw Error('Requests are active');settings.enabled=false;settings.manualOff=true;save();await stop()}finally{await link('ready')}}else{await start();settings.enabled=true;settings.manualOff=false;save()}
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
 if(settings.enabled&&!settings.manualOff&&supported(cap)&&!blocked()&&!closing)void act('Starting',start)
 }
 return {action,init,info,stop,start,applyPreset,get busy(){return operation==='Applying preset'||benchmark||operation==='Switching'||operation==='Starting'},close(){closing=true;clearInterval(timer);abort?.abort();void stop().catch(()=>{})}}
}
module.exports={presetView,presetChange,capability,inspectRuntime,detectBasalt,desktopUpdate,controller,supported,buildConfig,measure}
