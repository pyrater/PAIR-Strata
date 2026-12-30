const {JSDOM}=require('jsdom'),fs=require('fs'),assert=require('node:assert/strict')
const window=new JSDOM(fs.readFileSync('webui/index.html','utf8'),{runScripts:'outside-only'}).window
const $=id=>window.document.getElementById(id)
let saved,rev='aaaa'
Object.assign(window,{$,routeRows:[{name:'Worker 1',id:'one'}],routeEpoch:1,lastNodes:[{modelsByEngine:{strata:['model']}}],request:async q=>{
 if(q.action==='save-catalog'){assert.equal(q.confirm,rev);saved=q.catalog;rev='bbbb'}
 return {enabled:true,revision:rev,rules:saved||{fast:{Engine:'strata',Worker:'one',Model:'model'}}}
}})
window.eval(fs.readFileSync('webui/app.js','utf8').split('// Model aliases')[1])
;(async()=>{
 await window.loadAliases(1)
 const rows=$('aliases').children
 assert.equal(rows[0].elements.worker.value,'one')
 $('addAlias').click()
 const f=rows[1].elements
 f.engine.value='custom';f.engine.onchange()
 assert.equal(f.worker.disabled,true)
 f.alias.value='fast';f.model.value='model';f.port.value='18090'
 await $('saveAliases').onclick();assert.equal(saved,undefined)
 f.alias.value='coding';await $('saveAliases').onclick()
 assert.equal(saved.coding.LocalPort,18090)
 await window.loadAliases(1)
 const trash=rows[0].querySelector('button.removeAlias svg')
 assert.ok(trash)
 window.confirm=()=>false;trash.dispatchEvent(new window.MouseEvent('click',{bubbles:true}));assert.equal(rows.length,2)
 window.confirm=msg=>msg.includes('pair/fast')
 rows[0].querySelector('button').click();await $('saveAliases').onclick()
 assert.deepEqual(Object.keys(saved),['coding'])
 console.log('PASS model alias editor, worker selection, duplicates, custom port, save, reload and removal')
})()
