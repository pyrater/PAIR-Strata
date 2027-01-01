// SPDX-License-Identifier: Apache-2.0
'use strict'
const fs=require('node:fs'),os=require('node:os'),path=require('node:path')
const {execFileSync}=require('node:child_process')
const assert=require('node:assert/strict')
const {inspectRuntime}=require('./basalt.cjs')
const {tester,bits}=require('./cap-probe.cjs')
const dir=process.argv[2]||fs.mkdtempSync(path.join(os.tmpdir(),'pair-cap-'))
const weights=path.join(dir,'weight file.gguf'),file=path.join(dir,'saved.json')
const fixtures=JSON.parse(fs.readFileSync(path.join(__dirname,'cap-probe.cjs'),'utf8').split('const fixtures=')[1].split('\n')[0])
async function runtime({engine='strata',model='test-model',flags='',digest='d1',pid=1,rev=1,props={},port=17832}={}){
 const launchText='--model-path "'+weights+'" --api-key secret-text '+flags
 const invoke=async k=>k==='status'?{running:true,healthy:true,pid,port}:{running:true,adopted:false,appliedRevision:rev,revision:rev,settings:{launchText}}
 const read=async(p,u)=>u==='/props'?props:{data:[{id:model,digest,audio_input:true,loaded_at:pid}]}
 return (await inspectRuntime(engine,invoke,read,engine==='basalt'?{port,model,config:{model:weights}}:null))[0]
}
let calls=0
async function send(p,u,opts){
 calls++
 const b=JSON.parse(opts.body),x=b.messages[0].content
 let m
 if(b.tools)m={tool_calls:[{function:{name:'pair_check',arguments:JSON.stringify({code:Number(x.match(/\d+/)[0])})}}]}
 else if(b.response_format)m={content:JSON.stringify({[Object.keys(b.response_format.json_schema.schema.properties)[0]]:17})}
 else if(b.reasoning_effort)m={reasoning_content:'reason'}
 else if(x[1].input_audio)m={content:String((Buffer.from(x[1].input_audio.data,'base64').length-44)/16000)}
 else m={content:fixtures.find(f=>JSON.stringify(x).includes(f[x[1].type==='video_url'?2:1]))[0].join(', ')}
 return {choices:[{message:m}]}
}
async function main(){
 if(process.argv[2]){
  const restored=tester(file).merge([await runtime({pid:99,rev:40,port:19990,flags:'--context 64k --parallel 4 --vram-reserve-mib 1200'})])[0]
  assert.equal(restored.Passed,63);assert.equal(restored.Saved,63);assert.equal(calls,0);return
 }
 try{
  fs.writeFileSync(weights,'first')
  const row=await runtime(),t=tester(file)
  const order=[]
  await t.run([row],()=>true,()=>true,send,'0:Series:1',()=>order.push(t.id.split(':')[1]))
  assert.deepEqual(order,['Vision','Tools','Thinking','Video','JSON','Audio'])
  assert.equal(calls,6);assert.equal(t.merge([row])[0].Saved,63)
  t.merge([])
  const clock=Date.now
  try{Date.now=()=>clock()+365*86400000;assert.equal(t.merge([await runtime({pid:2})])[0].Passed,63)}finally{Date.now=clock}
  execFileSync(process.execPath,[__filename,dir])
  const raw=fs.readFileSync(file,'utf8')
  for(const secret of ['test-model','secret-text',dir,'pair_check','17832'])assert(!raw.includes(secret))
  assert(!JSON.stringify(t.merge([row])).includes(row.scope))
  if(process.platform!=='win32')assert.equal(fs.statSync(file).mode&0o777,0o600)
  const get=async opts=>tester(file).merge([await runtime(opts)])[0]
  assert.equal((await get({engine:'basalt'})).Passed,undefined)
  assert.equal((await get({model:'other'})).Passed,undefined)
  assert.equal(tester(file+'.other').merge([row])[0].Passed,undefined)
  const transient=tester(file)
  const partial=await runtime({digest:null})
  assert.equal(transient.merge([partial])[0].Passed,undefined)
  assert.equal(transient.merge([await runtime({flags:'--tool-call-parser other'})])[0].Passed,61)
  assert.equal(transient.merge([row])[0].Passed,63)
  assert.equal((await get({})).Saved,63)
  assert.equal(fs.readFileSync(file,'utf8'),raw)
  const off=await get({flags:'--vision off'})
  assert.equal(off.Vision,-1);assert.equal(off.Passed,54)
  assert.equal((await get({})).Passed,54)
  fs.writeFileSync(file,raw)
  assert.equal((await get({flags:'--tool-call-parser foo'})).Passed,61)
  fs.writeFileSync(file,raw)
  assert.equal((await get({flags:'--set tool-call-parser=bar'})).Passed,61)
  fs.writeFileSync(file,raw)
  assert.equal((await get({flags:'--thinking off'})).Passed,59)
  fs.writeFileSync(file,raw)
  assert.equal((await get({digest:'d2'})).Passed,undefined)
  fs.writeFileSync(file,raw)
  const other=tester(file)
  await other.run([row],()=>true,()=>true,async()=>{throw Error('timeout')},'0:Tools:123')
  const missed=await get({})
  assert.equal(missed.Passed,61);assert.equal(missed.Failed,2);assert.equal(missed.Tools,0)
  fs.appendFileSync(weights,'different')
  assert.equal((await get({})).Passed,undefined)
  fs.writeFileSync(file,'{broken')
  assert.equal((await get({})).Passed,undefined)
  console.log('PASS six persisted checks, fresh process, one year, pause, worker separation, settings, file replacement, invalid cache and privacy')
 }finally{fs.rmSync(dir,{recursive:true,force:true})}
}
main().catch(e=>{console.error(e);process.exitCode=1})
