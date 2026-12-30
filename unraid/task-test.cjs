const vm=require('node:vm'),fs=require('node:fs'),assert=require('node:assert/strict')
const src=fs.readFileSync('webui/app.js','utf8')
const ctx={icon:p=>'<svg>'+p+'</svg>',esc:v=>String(v).replaceAll('<','&lt;')}
vm.runInNewContext(src.slice(src.indexOf('function capabilityRows'),src.indexOf('function render(data)'))+src.slice(src.indexOf('function jobInfo'),src.indexOf('function radial')),ctx)
const html=ctx.capabilityRows({Caps:[{Model:'<bad>',Engine:'strata',Vision:1,Tools:-1,Context:131072,Slots:1}]})
for(const s of ['Vision · enabled','Tools · disabled','Audio input · unknown','128K ctx','&lt;bad>'])assert(html.includes(s),s)
assert(!html.includes('<bad>'));assert.equal(ctx.capabilityRows(null),'')
assert.match(ctx.jobInfo({waiting:{Since:Date.now(),Seconds:600,Position:2,Compatible:1,Paused:1}}),/Queue #2 .*10:00.*1 compatible.*1 paused.*Cancel job/)
console.log('PASS per-model badges, tri-state labels and waiting job controls')
