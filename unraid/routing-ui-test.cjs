const fs=require('node:fs'),vm=require('node:vm'),assert=require('node:assert/strict')
const src=fs.readFileSync('webui/app.js','utf8'), html=fs.readFileSync('webui/index.html','utf8')
const elements={}, $=id=>elements[id]??=( {replaceChildren(){},showModal(){this.open=true},close(){this.open=false}} )
let policy={mode:'smart',order:[]}
const context={$,section:'routing',routeRows:[],routeEpoch:0,lastSnapshot:null,lastNodes:[],priorityRows:()=>[],loadPower(){},loadAliases(){},
 request:async q=>q.action==='routing'?policy:(policy=q)}
vm.runInNewContext(src.slice(src.indexOf('const routeMode='),src.indexOf('function priorityRows(')),context)
;(async()=>{
 await $('routeReload').onclick()
 assert.equal($('cacheAware').checked,true)
 for(const [mode,name,pick] of [['smart','Best Performance',1],['preferred','Load Balance',1],['fixed','Failover',1],['automatic','NVIDIA Default',0],['smart','Best Performance',0]]){
  assert(html.includes('<option value='+mode+'>'+name+'</option>'))
  if(mode==='smart'&&!pick)$('cacheAware').checked=false
  Object.assign($('routeMode'),{value:mode,selectedOptions:[{text:name}]})
  $('routeMode').onchange()
  assert.equal($('cachePref').hidden,mode!=='smart')
  $('routeInfo').onclick()
  assert($('routePreview').open)
  assert.equal($('previewTitle').textContent,name)
  assert($('previewRows').innerHTML.includes('demoPick'+(mode==='fixed'?' demoBoth':'')+'"><span></span><div>Worker '+'ABC'[pick]))
  assert.equal(($('previewLinks').innerHTML.match(/demoPacket/g)||[]).length,2)
  assert.equal(($('previewInput').innerHTML.match(/class=demoInput/g)||[]).length,2)
  assert($('previewLinks').innerHTML.includes('demoPacket'))
  $('previewClose').onclick()
  assert(!$('routePreview').open)
 }
 await $('routeSave').onclick()
 assert.equal(policy.cacheAware,false)
 await $('routeReload').onclick()
 assert.equal($('cacheAware').checked,false)
 console.log('PASS four routing previews, cache switch, save and reload')
})().catch(e=>{console.error(e);process.exitCode=1})
