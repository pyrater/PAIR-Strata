// Exercise dashboard rendering with missing timings, filtered nodes and escaped labels.
const fs=require('node:fs'),vm=require('node:vm'),assert=require('node:assert/strict')
const src=fs.readFileSync('webui/app.js','utf8')
const html=fs.readFileSync('webui/index.html','utf8')
const elements={}
const $=id=>{
 assert.ok(html.includes('id='+id),'Missing '+id)
 return elements[id]??={value:'',setAttribute(){},replaceChildren(){},add(){}}
}
const ctx={$,names:new Map([['a','<Test>'],['b','Other']]),lastSnapshot:null,setInterval(){},esc:v=>String(v).replaceAll('<','&lt;')}
vm.createContext(ctx)
vm.runInContext(src.slice(src.indexOf('let powerRules=')),ctx)
ctx.data={now:10000,step:300,span:3600,rows:{9900:{a:{ID:'a',Requests:1,Decode:25,Decodes:1},b:{ID:'b',Requests:2,Decode:125,Decodes:2}}}}
vm.runInContext('perfData=data;drawPerformance()',ctx)
const out=()=>$('perfResults').innerHTML
assert.match(out(),/50 <small>tok/);assert.match(out(),/&lt;Test/);assert.doesNotMatch(out(),/NaN|undefined|<Test>/)
$('perfNode').value='a';ctx.drawPerformance()
assert.match(out(),/25 <small>tok/);assert.doesNotMatch(out(),/Other/)
ctx.data.rows={};ctx.drawPerformance()
assert.match($('perfResults').textContent,/No history/)
console.log('PASS Performance filtering, weighted averages, empty data and escaping')
$('perfNode').value=''
ctx.data.rows={
 9300:{a:{ID:'a',Samples:1,GPU:22,VRAM:68,Paused:3},idle:{ID:'idle',Samples:1,GPU:10,VRAM:12}},
 9600:{'a#basalt':{ID:'a#basalt',Requests:8,Decodes:1,Decode:58},b:{ID:'b',Requests:2}},
 9900:{a:{ID:'a',Paused:2},poppy:{ID:'poppy',Paused:5}}
}
const original=JSON.stringify(ctx.data.rows)
const workers=()=>Array.from(out().matchAll(/data-worker="([^"]+)"/g),m=>m[1])
const row=id=>out().split('<tr>').find(s=>s.includes('data-worker="'+id+'"')).split('</tr>')[0]
ctx.drawPerformance()
assert.deepEqual(workers(),['a#basalt','b'])
assert.match(row('a#basalt'),/<td>5<\/td><td><button/)
assert.match(out(),/Peak 16 %/)
assert.match(out(),/Peak 40 %/)
assert.equal(JSON.stringify(ctx.data.rows),original)
// A second active engine keeps its own counters. Display host pauses just once.
ctx.data.rows[9900].a.Requests=3
ctx.data.rows[9900].failed={ID:'failed',Requests:0,Failures:1}
ctx.data.rows[9900].retry={ID:'retry',Requests:0,Retries:1}
ctx.drawPerformance()
assert.deepEqual(workers().sort(),['a','a#basalt','b','failed','retry'])
assert.match(row('a'),/<td>5<\/td><td><button/)
assert.match(row('a#basalt'),/<td>—<\/td><td><button/)
$('perfNode').value='a#basalt'
ctx.drawPerformance()
assert.deepEqual(workers(),['a#basalt'])
assert.match(out(),/Completed<\/small><strong>8 /)
assert.match(out(),/Peak 22 %/)
assert.match(out(),/Peak 68 %/)
assert.match(row('a#basalt'),/<td>5<\/td><td><button/)
$('perfNode').value=''
ctx.data.rows={9900:{a:{ID:'a',Paused:39,Requests:0}}}
ctx.drawPerformance()
assert.match(out(),/No request activity/)
assert.doesNotMatch(out(),/<table>|data-worker=/)
$('perfNode').value='a'
ctx.drawPerformance()
assert.match(out(),/Paused ~39 min/)
assert.doesNotMatch(out(),/<table>/)
console.log('PASS Host telemetry, Basalt filtering, pause attribution and zero-completion errors')
assert.match(out(),/data-worker="a"/)
assert.match(out(),/class="clearHistory"[^>]*aria-label="Remove history for [^"]+"><svg/)
assert.doesNotMatch(out(),/>Remove<\/button>/)
let sent
ctx.request=async q=>{sent=q}
ctx.loadPerformance=async()=>{}
const click=()=>$('perfResults').onclick({target:{closest:()=>({dataset:{worker:'a'}})}})
;(async()=>{
 ctx.confirm=()=>false
 await click()
 assert.equal(sent,undefined)
 ctx.confirm=()=>true
 await click()
 assert.deepEqual({...sent},{action:'clear-history',node:'a',confirm:'a'})
})()
ctx.icon=()=>''
vm.runInContext(src.slice(src.indexOf('function basaltFold'),src.indexOf('function syncBasalt')),ctx)
const fold=State=>ctx.basaltFold({hostUuid:'a',identityVerification:'pinned'},{basalt:{a:{State,Remote:true,Model:'<bad>'}}})
assert.equal(fold('unsupported'),'')
assert.match(fold('ready'),/Stop Basalt/)
assert.match(fold('off'),/Start Basalt/)
assert.doesNotMatch(fold('starting'),/<bad>/)
const editFold=(State,Remote=true)=>ctx.basaltFold({hostUuid:'a',identityVerification:'pinned'},{basalt:{a:{State,Remote,UpdatePhase:'idle',Preset:{Vision:'dynamic',Running:2,Context:131072}}}})
assert.match(editFold('ready'),/Apply &amp; restart/)
assert.match(editFold('off'),/Save preset/)
assert.doesNotMatch(editFold('ready',false),/applyPreset/)
assert.match(editFold('ready'),/value="dynamic" selected/)
