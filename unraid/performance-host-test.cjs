// Exercise the real Performance selector + renderer, including refresh and old selections.
const assert=require('node:assert/strict'),vm=require('node:vm'),fs=require('node:fs');
const src=fs.readFileSync('webui/app.js','utf8');
const elements=new Map();
function $(id){
 if(!elements.has(id))elements.set(id,{value:'',options:[],setAttribute(){},replaceChildren(...items){this.options=items;this.value=items[0]?.value||''},add(option){this.options.push(option)}});
 return elements.get(id)
}
const data={now:10000,step:300,span:3600,rows:{
 9300:{'j#basalt':{ID:'j#basalt',Requests:4,Decode:200,Decodes:4},l:{ID:'l',GPU:5,Samples:1}},
 9600:{j:{ID:'j',GPU:42,VRAM:66,Samples:1,Paused:2},'l#basalt':{ID:'l#basalt',Requests:6},p:{ID:'p',Samples:1,GPU:11}},
 9900:{j:{ID:'j',Requests:1,Decode:100,Decodes:1},'j#basalt':{ID:'j#basalt',Requests:2,Decode:120,Decodes:2}}
}};
const ctx={$,names:new Map([['j','JoeGaming'],['l','LJgaming'],['p','poppy']]),lastSnapshot:null,esc:String,setInterval(){},AbortSignal,Option:class{constructor(text,value){Object.assign(this,{text,value})}},fetch:async()=>({ok:true,json:async()=>data})};
vm.createContext(ctx);vm.runInContext(src.slice(src.indexOf('let powerRules=')),ctx);
const pick=$('perfNode'),out=()=>$('perfResults').innerHTML;
(async()=>{
 const original=JSON.stringify(data);
 pick.value='j#basalt';await ctx.loadPerformance();
 assert.deepEqual(pick.options.map(o=>o.text).sort(),['All workers','JoeGaming','LJgaming','poppy']);
 assert.equal(pick.value,'j');assert.match(out(),/Completed<\/small><strong>7 /);assert.match(out(),/60 <small>tok/);
 assert.match(out(),/Peak 42 %/);assert.match(out(),/Peak 66 %/);assert.doesNotMatch(out(),/LJgaming/);
 assert.match(out(),/data-worker="j#basalt"/);assert.match(out(),/data-worker="j"/);
 pick.value='l';await ctx.loadPerformance();assert.equal(pick.value,'l');assert.match(out(),/Completed<\/small><strong>6 /);assert.match(out(),/Peak 5 %/);
 pick.value='p';pick.onchange();assert.match(out(),/No request activity/);assert.match(out(),/Peak 11 %/);
 pick.value='';pick.onchange();assert.match(out(),/Completed<\/small><strong>13 /);assert.equal(JSON.stringify(data),original);
 data.rows={9900:{'j#basalt':{ID:'j#basalt',Requests:1},x:{ID:'x',Failures:1}}};ctx.names.set('x','JoeGaming');pick.value='j';await ctx.loadPerformance();
 assert.deepEqual(pick.options.map(o=>o.value).sort(),['','j','x']);assert.match(out(),/Completed<\/small><strong>1 /);assert.doesNotMatch(out(),/data-worker="x"/);
 console.log('PASS one option per host, mixed and Basalt-only buckets, refresh, telemetry, distinct IDs, totals');
})().catch(e=>{console.error(e);process.exitCode=1});
