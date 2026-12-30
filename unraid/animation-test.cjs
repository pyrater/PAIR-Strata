// Exercise real route markup generation with fixed layout measurements.
const vm = require('node:vm'), assert = require('node:assert/strict')
const src = require('node:fs').readFileSync('webui/app.js','utf8')
const rect = {top:0,bottom:1200,width:900,left:0,right:200,height:50}
let writes = 0
const routes = {getBoundingClientRect:()=>rect,set innerHTML(html){ writes++ }}
const nodes = new Map(Array.from({length:4},(_,i)=>[i,{
 classList:{remove(){},toggle(){},add(){}},
 getBoundingClientRect:()=>({...rect,left:350}),
 querySelector:()=>({getBoundingClientRect:()=>({...rect,top:i*120})})
}]))
const jobs = Array.from({length:24},(_,i)=>({state:'running',scheduledOn:i%4}))
const elements = jobs.map((_,i)=>({getBoundingClientRect:()=>({...rect,top:i*45})}))
const ctx = {workerCards:nodes,visibleJobs:jobs,lastJobs:jobs,jobActive:()=>true,
 hoverJob:-1,prefs:{still:false},arrivals:new Map(),
 $:id=>id==='routes'?routes:{getBoundingClientRect:()=>rect,querySelectorAll:()=>elements}}
vm.runInNewContext(src.slice(src.indexOf('function drawLines()'),src.indexOf("$('jobs').addEventListener('scroll'")),ctx)
for (const still of [false,true]) {
 ctx.prefs.still=still
 const before=writes,start=performance.now()
 for(let i=0;i<500;i++)ctx.drawLines()
 assert.equal(writes-before,1)
 assert.equal((routes._markup.match(/class="pulse"/g)||[]).length,still?0:24)
 assert.equal((routes._markup.match(/class="wire/g)||[]).length,24)
 console.log('PASS 24 routes, 500 refreshes, 1 DOM write, still='+still,(performance.now()-start).toFixed(1)+'ms')
}
