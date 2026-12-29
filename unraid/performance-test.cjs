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
