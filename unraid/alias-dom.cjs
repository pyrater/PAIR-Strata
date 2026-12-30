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

// Exercise the same delegated handlers after Icarus replaces its node cards.
{
 const src=fs.readFileSync('webui/app.js','utf8')
 const root=$('nodes')
 window.icon=()=>'<svg></svg>'
 window.esc=window.eval(src.split("\n").find(l=>l.startsWith("const esc="))+"esc")
 window.eval(src.slice(src.indexOf('function capabilityRows'),src.indexOf('function render(data)')))
 const after=window.bindCapabilityHelp(root)
 const tip=window.document.querySelector('.capHelp')
 function renderCaps(){
 const key=window.document.activeElement?.dataset.capId
 root.innerHTML=window.capabilityRows({Caps:[{Engine:'strata',Model:'m',Vision:1,Tools:0,Thinking:1,JSON:-1,Audio:1}]},'worker')
 after(key)
 }
 renderCaps()
 for(const [i,word] of ['images','function call','reasoning','video clips','JSON schema','recording'].entries()){
 const badge=root.querySelectorAll('.ability')[i]
 badge.dispatchEvent(new window.Event('pointerover',{bubbles:true}))
 assert(!tip.hidden && tip.textContent.includes(word))
 assert(badge.getAttribute('aria-label').includes(word))
 badge.focus()
 renderCaps()
 assert(!tip.hidden && window.document.activeElement.dataset.capId===badge.dataset.capId)
 window.document.dispatchEvent(new window.KeyboardEvent('keydown',{key:'Escape'}))
 assert(tip.hidden)
 }
 const requests=[]
 const savedRequest=window.request
 window.request=async q=>{requests.push(q);return {id:'1:Vision:123'}}
 window.cardNotice=()=>{}
 const row={Engine:'strata',Model:'q',Vision:0,Tools:0,Thinking:-1,Testable:true}
 root.innerHTML=window.capabilityRows({Probe:'idle',Caps:[{...row,Model:'m'},row]},'node')
 root.querySelectorAll('.capLine')[1].querySelector('button').click()
 root.querySelectorAll('.capLine')[0].querySelector('button').click()
 assert.deepEqual(JSON.parse(JSON.stringify(requests)),[{action:'test-capability',node:'node',confirm:'node',engine:'strata',model:'q',mode:'Vision'}])
 assert.equal(root.querySelector('.disabled').tagName,'SPAN')
 assert(!window.capabilityRows({Probe:'idle',Caps:[{...row,Testable:undefined}]},'old').includes('<button'))
 window.request=savedRequest
 console.log('PASS capability hover, focus, refresh and dismissal')
}
