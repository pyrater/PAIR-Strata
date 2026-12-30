const assert=require('node:assert/strict')
const {inspectRuntime,capability}=require('./basalt.cjs')
;(async()=>{
 let args='--vision gpu --parallel 2 --context 128k --thinking on --api-key hidden',adopted=false,applied=4
 const invoke=async(method,e)=>{
  assert(['get-settings','status'].includes(method))
  return method==='status'?{running:true,healthy:true,port:17832}:{running:true,adopted,appliedRevision:applied,revision:4,settings:{launchText:args}}
 }
 const query=async(p,route,opts)=>{
  assert.equal(p,17832);assert(!opts.method||route==='/api/show')
  if(route==='/props')return {}
  if(route==='/api/ps')return {models:[{name:'a',context_length:8192}]}
  if(route==='/api/show')return {capabilities:['vision','tools']}
  if(route==='/api/v0/models')return {data:[{id:'idle',state:'not-loaded'},{id:'a',state:'loaded',capabilities:{vision:false}}]}
  return {data:[{id:'a',capabilities:{tools:true,structured_output:true}},{id:'idle',loaded:false}]}
 }
 const inspect=e=>inspectRuntime(e,invoke,query)
 const [row]=await inspect('strata')
 assert.deepEqual(row,{Engine:'strata',Model:'a',Vision:1,Thinking:1,Tools:1,JSON:1,Audio:0,Context:131072,Slots:2})
 assert(!JSON.stringify(row).includes('hidden'))
 args+=' --vision=off';assert.equal((await inspect('strata'))[0].Vision,-1)
 adopted=true;assert.equal((await inspect('strata'))[0].Vision,0)
 adopted=false;applied=3;assert.equal((await inspect('strata'))[0].Vision,0)
 assert.equal((await inspect('ollama'))[0].Vision,1)
 assert.equal((await inspect('lmstudio'))[0].Vision,-1)
 assert.deepEqual(await inspectRuntime('basalt',invoke,query,{model:'wrong',port:17832}),[])
 assert.equal(capability('strata','vision-qwen',{}).Vision,0)
 assert.equal(capability('llamacpp','a',{},'',{modalities:{vision:true}}).Vision,1)
 assert.deepEqual(await inspectRuntime('strata',async()=>({running:false}),query),[])
 console.log('PASS active launch flags, overrides, stopped/adopted/stale models, no settings changes or secrets')
})().catch(e=>{console.error(e);process.exitCode=1})

const poppy={id:'Qwen3.5-9B-Q4_K_M.gguf',context_length:262144,meta:{n_ctx:131072,n_ctx_train:262144}}
const loaded=capability('llamacpp',poppy.id,poppy,'--ctx-size 262144',{total_slots:2})
assert.equal(loaded.Context,131072)
assert.equal(loaded.NativeContext,262144)
assert.equal(loaded.Slots,2)
assert.equal(capability('llamacpp','a',{context_length:262144,meta:{n_ctx_train:262144}}).Context,0)
assert.equal(capability('llamacpp','a',{context_length:262144},'',{default_generation_settings:{n_ctx:65536}}).Context,65536)
assert.equal(capability('ollama','a',{context_length:8192}).Context,8192)
console.log('PASS runtime context takes precedence over training maximum, including two-slot Poppy')
