// Test the emitted Electron adapter, including its real module boundaries.
const fs=require('node:fs'),vm=require('node:vm'),assert=require('node:assert/strict'),path=require('node:path')
const platform=process.argv[2], res=path.resolve(process.argv[3])
const archive=fs.readFileSync(path.join(res,'app.asar'))
const header=JSON.parse(archive.subarray(16,16+archive.readUInt32LE(12)))
const file=header.files.out.files.main.files['main.js']
const start=8+archive.readUInt32LE(4)+Number(file.offset)
const main=archive.subarray(start,start+file.size).toString()
if(platform==='win32'){
 for(const name of ['pair-prelogin.exe','pair-install.exe']){
  const pe=fs.readFileSync(path.join(res,name))
  assert.equal(pe.subarray(0,2).toString(),'MZ')
  const offset=pe.readUInt32LE(60)
  assert.equal(pe.readUInt32LE(offset),0x4550)
  assert.equal(pe.readUInt16LE(offset+4),0x8664)
 }
 const overlay=main.slice(main.indexOf('const pairPrelogin='),main.indexOf('})({});')+7)
 const api=vm.runInNewContext(overlay+';pairPrelogin',{require:id=>id==='electron'?{app:{getPath:()=>res}}:require(id)})
 assert.equal(api.isOptIn(),false)
 assert.equal(fs.existsSync(path.join(res,'prelogin.json')),false)
 assert.equal(main.match(/pairPrelogin\.setOptIn\(/g)?.length,1)
 assert.match(main,/await pairPrelogin.awaitWorkerRelease\(\);\s+ensureBrokerCrashHandler\(\);\s+\w+\.start\(\);/)
 assert.match(main,/await pairPrelogin.awaitWorkerRelease\(\);\s+(?:\w+\.)?startIdle\(/)
 assert.ok(main.includes('pairPrelogin.setOptIn(item.checked)'))
}
for(const value of [undefined,'0']){
 const env=value===undefined?{}:{PAIR_NATIVE_BASALT:value,PAIR_BASALT_DETECT:value}
 vm.runInNewContext(main.split('\n')[0],{process:{env}})
 assert.equal(env.PAIR_NATIVE_BASALT,value??'1')
 assert.equal(env.PAIR_BASALT_DETECT,value??'1')
}
const from=main.indexOf('const {startIdle,endIdle,idleMenu}=')
const to=main.indexOf('},require);',from)
assert(from>0&&to>from)
const script=main.slice(from,to+11)+'\n;({startIdle,endIdle,idleMenu})'
for(const missing of [false,true]){
 const tmp=fs.mkdtempSync(path.join(require('node:os').tmpdir(),'pair-check-'))
 try{
 const handlers={}
 const electron={app:{getPath:()=>tmp},dialog:{},ipcMain:{handle(name,fn){handlers[name]=fn},removeHandler(){}},powerMonitor:{getSystemIdleTime:()=>100}}
 const noop=()=>{}
 const ctx={console,process:{platform,resourcesPath:res,pid:1},getModularSupervisor:()=>({ready:false}),getModularBridgeState:()=>({getWorkloads:()=>[]}),EngineManagerNames:['strata','ollama'],idleSeconds:()=>100,idleSource:()=>'',watchInput:noop,sample$1:async()=>({gpu:0,mib:0}),setInterval:()=>1,clearInterval:noop,setTimeout,clearTimeout,require:id=>{
 if(id==='electron')return electron
 if(id==='node:child_process')return {execFile:noop}
 if(id.endsWith('basalt.cjs')){
 if(missing)throw Object.assign(new Error('missing module'),{code:'MODULE_NOT_FOUND'})
 // Run actual controller and menu without touching real GPU, home or network.
 const c={module:{exports:{}},process:ctx.process,require:k=>k==='./cap-probe.cjs'?require(path.resolve(res,'cap-probe.cjs')):k==='node:os'?{homedir:()=>tmp}:k==='node:child_process'?{execFile:noop}:require(k),clearInterval,setInterval:()=>1}
 vm.runInNewContext(fs.readFileSync(id,'utf8'),c)
 return c.module.exports
 }
 return require(id)
 }}
 const api=vm.runInNewContext(script,ctx)
 api.startIdle(noop)
 const menu=api.idleMenu()
 const choice=menu[0].submenu.find(x=>x.label==='Follow display power')
 assert.equal(choice.checked,false)
 if(platform==='win32') assert.equal(fs.readFileSync(path.join(res,'pair-display.exe')).subarray(0,2).toString(),'MZ')
 assert.ok(main.includes('const strataVersion = "2.9.0";'))
 assert(menu.length)
 assert.equal(menu.some(x=>x.label?.startsWith('Basalt ·')), false)
 assert.equal(typeof handlers['pair:basalt'],'function')
 assert.equal(handlers['pair:basalt']({senderFrame:{url:'https://example.org'},sender:{}},'start'),undefined)
 const frame={url:'file:///ui/index.html'}
 const reply=handlers['pair:basalt']({senderFrame:frame,sender:{mainFrame:frame}},'status')
 Promise.resolve(reply).then(row=>assert.equal(row.state,missing?'unavailable':'checking'))
 api.endIdle()
 console.log('PASS',platform,missing?'missing companion':'packaged tray startup')
 }finally{fs.rmSync(tmp,{force:true,recursive:true})}
}
function asset(d){
 const pos=archive.readUInt32LE(4)+8+Number(d.offset)
 return archive.subarray(pos,pos+d.size).toString()
}
const out=header.files.out.files
assert(asset(out.preload.files['index.js']).includes('pair:basalt'))
const assets=out.ui.files.assets.files
const renderer=asset(assets[Object.keys(assets).find(n=>/^main-.*\.js$/.test(n))])
if(platform==='linux')assert.ok(renderer.includes('Follow display power'))
const begin=renderer.indexOf('const PairBasaltCard=')
assert(begin>0&&renderer.includes('jsxRuntimeExports.jsx(PairBasaltCard,{local:isLocal,remote:basalt})'))
const h=(type,props)=>({type,props})
let state={state:'ready'}
const fake={window:{pairBasalt:()=>{}},reactExports:{useState:()=>[state,()=>{}],useEffect:()=>{}},jsxRuntimeExports:{jsx:h,jsxs:h},Flex:'Flex',Text:'Text',Button:'Button',Switch:'Switch'}
const render=vm.runInNewContext(renderer.slice(begin,renderer.indexOf('function NodeCardDetails(',begin))+';PairBasaltCard',fake)
assert.equal(render({local:true}).props.children[0].props.checked,true)
assert.equal(render({local:false,remote:'ready'}).props.children[0].props.disabled,true)
assert.equal(render({local:true,details:true}).type,'section')
state={state:'setup'}
assert.equal(render({local:true}).props.children,'Set up Basalt')
console.log('PASS packaged Basalt card, setup, peer state, settings')
for(const status of ['unsupported','checking','unavailable']){
 state={state:status}
 assert.equal(render({local:true}),null)
 assert.equal(render({local:true,details:true}),null)
 assert.equal(render({local:false,remote:status}),null)
}
console.log('PASS no unsupported Basalt control or settings')
