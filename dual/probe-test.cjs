const assert=require('node:assert/strict'),fs=require('node:fs')
const {tester,challenge}=require('./cap-probe.cjs')
const {capability,inspectRuntime}=require('./basalt.cjs')
;(async()=>{
 const model='qwen4-35b-a3b-gsq-rco-iq3_xxs-abliterated'
 for(const k of ['supports_tools','supports_tool_calling','supports_tool_calls','supports_function_calling','tools_enabled']){
  assert.equal(capability('strata',model,{[k]:true},'',{}).Tools,1)
  assert.equal(capability('strata',model,{[k]:true},'--no-tools',{}).Tools,-1)
 }
 const [row]=await inspectRuntime('strata',async m=>m==='status'?{running:true,port:17832}:{},async(p,path)=>path==='/props'?{}:{data:[{id:model}]})
 assert.equal(row.Advertised,15);assert.equal(row.Tools,0)
 assert(!JSON.stringify(row).includes('17832'))
 const fixtures=JSON.parse(fs.readFileSync('cap-probe.cjs','utf8').split('const fixtures=')[1].split('\n')[0])
 const t=tester()
 let calls=0
 const send=async (port,path,opts,ms)=>{
  calls++;assert.equal(port,17832);assert.equal(path,'/v1/chat/completions');assert(ms<=20000)
  const b=JSON.parse(opts.body),u=b.messages[0].content
  assert.equal(b.model,model)
  let m
  if(b.tools)m={tool_calls:[{function:{name:'pair_check',arguments:JSON.stringify({code:Number(u.match(/\d+/)[0])})}}]}
  else if(b.response_format)m={content:JSON.stringify({[Object.keys(b.response_format.json_schema.schema.properties)[0]]:17})}
  else if(b.reasoning_effort)m={reasoning_content:'thinking'}
  else m={content:fixtures.find(f=>JSON.stringify(u).includes(f[u[1].type==='video_url'?2:1]))[0].join(', ')}
  return {choices:[{message:m}]}
 }
 assert.equal(t.merge([row])[0].Tools,0);assert.equal(calls,0)
 await t.run([row],()=>false,()=>true,send,'0:Vision:1');assert.equal(calls,0)
 await t.run([row],()=>true,()=>false,send,'0:Tools:2');assert.equal(calls,0)
 const other={signature:'another',testPort:12345,Model:'other'}
 for(const bad of ['','probe','0:All:1','9:Tools:2','0:Audio:3'])await t.run([row],()=>true,()=>true,send,bad)
 assert.equal(calls,0)
 for(const [i,k] of ['Vision','Tools','Thinking','Video','JSON'].entries()){
  await t.run([other,row],()=>true,r=>r===row,send,'1:'+k+':123')
  assert.equal(calls,i+1);assert.equal(t.merge([other,row])[1].Passed,(2<<i)-1)
  assert.equal(t.merge([other,row])[0].Passed,undefined)
 }
 const [body,verify]=challenge('Audio')
 const bytes=Buffer.from(body.messages[0].content[1].input_audio.data,'base64')
 assert(verify({content:String((bytes.length-44)/16000)}))
 assert.equal(calls,5);assert.equal(t.phase,'done');assert.equal(t.merge([row])[0].Passed,31)
 t.merge([]);assert.equal(t.merge([row])[0].Tools,1)
 assert.equal(challenge('Tools')[1]({content:'call pair_check'}),false)
 const disabled={signature:'other',testPort:17832,Tools:1,Thinking:-1,JSON:-1,Vision:-1,Video:-1}
 await t.run([disabled],()=>true,()=>true,async()=>{calls++;throw Error('timeout')},'0:Tools:4')
 assert.equal(calls,6);assert.equal(t.merge([disabled])[0].Tools,1);assert.equal(t.phase,'incomplete')
 const series=tester(),order=[]
 await series.run([other,row],()=>true,r=>r===row,send,'1:Series:23',()=>order.push(series.id))
 assert.deepEqual(order,['Vision','Tools','Thinking','Video','JSON'].map(k=>'1:'+k+':23'))
 assert.equal(series.merge([row])[0].Passed,31)
 let count=0
 await series.run([disabled],()=>true,()=>true,async()=>{count++;throw Error('timeout')},'0:Series:33')
 assert.equal(count,1)
 await series.run([row],()=>count===1,()=>true,async()=>{count++;throw Error('busy')},'0:Series:34')
 assert.equal(series.phase,'busy');assert.equal(count,2)
 console.log('PASS local checks, stale model, disabled features, tool aliases, timeout, idle guard and no automatic requests')
})().catch(e=>{console.error(e);process.exitCode=1})
