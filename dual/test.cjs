// SPDX-License-Identifier: Apache-2.0
// Run on Linux with Node 22+. All requests stay on loopback.
const assert=require('node:assert/strict'),fs=require('node:fs'),path=require('node:path'),os=require('node:os'),http=require('node:http')
const {presetView,presetChange,controller,buildConfig,supported}=require('./basalt.cjs')
const tmp=fs.mkdtempSync(path.join(os.tmpdir(),'dual-'))
const exe=path.join(tmp,'basalt'),source=path.join(tmp,'source.json')
process.resourcesPath=tmp;process.env.HOME=tmp;process.env.PATH=tmp+':'+process.env.PATH
const write=(file,b)=>fs.writeFileSync(path.join(tmp,file),b,{mode:0o700})
write('nvidia-smi','#!/bin/sh\necho 8.6\n')
write('pair-worker-link','#!/bin/sh\necho "{}"\n')
write('weights','dummy')
const cfg={version:2,models:[{alias:'test',model:'weights'}],server:{host:'0.0.0.0',port:80}}
const inherited=buildConfig({...cfg,engine:{vision:'dynamic','vision-exe':'ignored','max-context':32768}},tmp)
assert.equal(inherited.models[0].vision,'dynamic')
assert.equal(inherited.models[0]['vision-exe'],undefined)
const base={config:inherited,exe}
const key=presetView(base).Revision
const edit=cmd=>presetChange(base,'ready','preset:'+key+':ready:'+cmd)
for(const bad of ['yes:1024:1','cpu:1:1','0:1024:65','off:0:0:extra','../other:0:0','keep:0:0'])assert(!edit(bad))
assert(!presetChange(base,'off','preset:'+key+':ready:off:0:0'))
const changed=edit('0:131072:2')
assert.equal(changed.config.models[0].vision,0)
assert.equal(changed.config.models[0].model,inherited.models[0].model)
assert.equal(changed.config.models[0]['max-running'],2)
assert.equal(inherited.models[0].vision,'dynamic')
assert(!presetChange(changed,'ready','preset:'+key+':ready:cpu:0:0'))
assert.equal(buildConfig(cfg,tmp).server.host,'127.0.0.1')
assert.equal(buildConfig(cfg,tmp).server.port,17836)
assert(!supported('7.5')&&supported('8.6'))
write('source.json','\uFEFF'+JSON.stringify(cfg))
function handle(req,res){
 res.setHeader('content-type','application/json')
 if(req.url==='/props')return res.end('{}')
 if(req.url==='/health')return res.end('{"loaded":true}')
 if(req.url==='/v1/models')return res.end('{"data":[{"id":"test"}]}')
 let s='';req.on('data',c=>s+=c);req.on('end',()=>{
 if(JSON.parse(s).model!=='test')throw Error('wrong model')
 res.end('{"choices":[{"message":{"content":"test"}}],"timings":{"prompt_per_second":120,"predicted_per_second":95}}')
 })
}
write('basalt','#!/usr/bin/env node\nconst cfg=JSON.parse(require("node:fs").readFileSync(process.argv[4]));if(cfg.models[0].vision==="off")process.exit(1);require("node:http").createServer('+handle.toString()+').listen(cfg.server.port,cfg.server.host)')
const server=http.createServer(handle).listen(0,'127.0.0.1')
let running=true,err='',history=[],paths=[exe,source]
let active=0
const c=controller({app:{getPath:()=>tmp},dialog:{showOpenDialog:async()=>({filePaths:[paths.shift()]}),showMessageBox:async()=>({response:1}),showErrorBox:(_,e)=>{err=e}},
 refresh:()=>{},blocked:()=>false,job:()=>false,link:async s=>{history.push(s);return {active}},sampleBusy:async()=>false,
 invoke:async (cmd,engine)=>{
 if(engine!=="strata")return {running:false}
 if(cmd==='stop'||cmd==='start'){history.push(cmd);running=cmd==='start'}
 return {adopted:false,running,enabled:running,port:server.address().port}
 }})
;(async()=>{
 await c.init();assert.equal((await c.action('status')).state,'setup');await c.action('configure');assert.equal(err,'');assert.equal((await c.action("status")).state,"off")
 const saved=()=>JSON.parse(fs.readFileSync(path.join(tmp,'basalt-pair.json')))
 const update=(mode,vision)=>c.applyPreset('preset:'+presetView(saved()).Revision+':'+mode+':'+vision+':0:0')
 await update('off','dynamic')
 assert.equal(saved().config.models[0].vision,'dynamic');assert(!c.info().running)
 running=false;await c.start()
 active=1;await update('ready','off');assert.equal(saved().config.models[0].vision,'dynamic');assert(c.info().healthy)
 active=0;await update('ready','cpu');assert.equal(saved().config.models[0].vision,'cpu');assert(c.info().healthy)
 await update('ready','off');assert.equal(saved().config.models[0].vision,'cpu');assert(c.info().healthy)
 await c.stop();running=true;history=[]
 console.log('PASS off stays off, drain, busy refusal, restart, rollback, no path injection')
 await c.action('benchmark')
 assert.equal(err,'');assert.equal((await c.action("status")).state,"off");assert.deepEqual(history,['draining','stop','start','ready'])
 const data=JSON.parse(fs.readFileSync(path.join(tmp,'basalt-pair.json')))
 assert.equal(data.results.length,2);assert.equal(data.results[1].Decode,95);assert.ok(!c.info().running&&running)
 running=false;await c.start();assert(c.info().healthy);assert(fs.existsSync(path.join(tmp,'.pair-basalt-live.json')))
 await c.stop();assert(!fs.existsSync(path.join(tmp,'.pair-basalt-live.json')))
 history=[];running=true;write('basalt','#!/bin/sh\nexit 1\n')
 await c.action('benchmark')
 assert(err.includes('failed to load'),err);assert.deepEqual(history,['draining','stop','start','ready'])
 console.log('PASS paired benchmark, managed stop/start, local lease, failed launch restoration')
})().catch(e=>{console.error(e);process.exitCode=1}).finally(()=>{c.close();server.close();fs.rmSync(tmp,{recursive:true,force:true})})
