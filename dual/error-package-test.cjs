// SPDX-License-Identifier: Apache-2.0
// Exercise the actual ASAR bridge, supervisor hooks and modal with synthetic RPCs.
const assert = require('node:assert/strict')
const fs = require('node:fs'), path = require('node:path'), vm = require('node:vm')
const archive = fs.readFileSync(process.argv[2])
const out = JSON.parse(archive.subarray(16, 16 + archive.readUInt32LE(12))).files.out.files
function asset(entry) {
  const start = 8 + archive.readUInt32LE(4) + Number(entry.offset)
  return archive.subarray(start, start + entry.size).toString()
}
const main = asset(out.main.files['main.js'])
const assets = out.ui.files.assets.files
const ui = asset(assets[Object.keys(assets).find(n => /^main-.*\.js$/.test(n))])
function section(text, start, end) {
  const i = text.indexOf(start), j = text.indexOf(end, i)
  assert(i >= 0 && j > i, start)
  return text.slice(i, j + end.length)
}
const node = '22222222-2222-4222-8222-222222222222'
const origin = '11111111-1111-4111-8111-111111111111'
const failure = {nodeId:origin, id:`pair-ui:engine-remote-toggle:${node}:strata`, timestamp:100,
  message:`Failed to start strata on ${node}: private detail`}
const running = {engine:'strata', installed:true, running:true}
const tmp = fs.mkdtempSync(path.join(require('node:os').tmpdir(), 'popup-'))
function desktop() {
  let initial = [], listener, delay, pushes=0
  const state = {getSelfId:()=>origin, applyEngineManagerList(){},applyEngineManagerStatus(){},applyRemoteEngineFacts(){}, beginRemoteEngineOp(){},
    clearPendingRemoteEngineOp(){}, applyRemoteEngineStatusResult(){}, getErrors:()=>initial}
  const electron = {app:{getPath:()=>tmp}, BrowserWindow:{getAllWindows:()=>[]}}
  const env = {require:id=>id==='electron'?electron:require(id), require$$0:electron,
    publishPush:(_, rows)=>{pushes++;listener?.(rows)}, getModularBridgeState:()=>state,
    getModularSupervisor:()=>({hasProcess:()=>true,callProcess:async()=>initial,
      clearError:()=>assert.fail('unsafe id-only clear')}), parseServiceErrors:x=>x,
    isUpstreamUnreachableError:()=>false, objectValue$1:x=>x, log$9:{info(){},warn(){}}, PULL_TIMEOUT_MS:1}
  const bridge = vm.runInNewContext([
    main.includes('const pairErrorEvents =') ? section(main,'const pairErrorEvents =','// end pairErrorEvents') : '',
    ...['function emitBridgePush(', 'async function handleErrorsGetInitial()', 'function handleErrorsClear('].map(s=>section(main,s,'\n}')),
    '({emitBridgePush,handleErrorsGetInitial,handleErrorsClear,brokerReady:true,latestRemoteStatusRead:new Map(),',
    'processes:new Map([["broker",{}]]),refreshManagedEngineModels(){},updateLocalNodeBridgeFromEngineState(){},',
    section(main,'async hydrateEngineManager() {','\n  }')+',',
    section(main,'handleEngineManagerNotification(notification) {','\n  }')+',',
    section(main,'async refreshRemoteEngineStatus(nodeId) {','\n  }')+',',
    section(main,'async toggleEngineRemote(nodeId, engine, engineType, running) {','\n  }'), '})'
  ].join('\n'),env)
  const api=vm.runInNewContext(section(ui,'function createPairApi(', '\n}')+';createPairApi',
    {createEngineApi:()=>({})})({
    invoke:async(channel,payload)=>{
      if (channel==='errors:clear') return bridge.handleErrorsClear(payload)
      assert.equal(channel,'errors:get-initial')
      const rows=await bridge.handleErrorsGetInitial();await delay;return rows
    },
    subscribePush:(_,fn)=>{listener=fn;return ()=>{listener=null}}
  })
  let store
  const renderer = vm.runInNewContext(section(ui,'const MAX_ERRORS = 100;', '\n}));')+'\n'+
    section(ui,'function errorDismissalKey(', '\n}')+'\n'+section(ui,'function ErrorModal(', '\n}')+'\nErrorModal', {
    create:factory=>{store=factory(update=>Object.assign(store,typeof update==='function'?update(store):update));return select=>select(store)},
    window:{pairApi:api},
    useConnectionStore:()=>origin, reactExports:{useState:()=>[null,()=>{}],useMemo:f=>f(),useCallback:f=>f},
    jsxRuntimeExports:{jsx:(_,props)=>props,jsxs:(_,props)=>props},ModalRoot:1,ModalDialog:1,ModalContent:1,
    DialogHeader:1,Stack:1,ErrorBanner:1,Button:1,modalTitle:()=>'',errorTargetNode:e=>e.nodeId
  })
  return {push:rows=>bridge.emitBridgePush('errors:update',rows),initial:rows=>{initial=rows;return store.initialize()},
    expect:rows=>assert.equal(JSON.stringify(store.errors),JSON.stringify(rows)),
    closeHandler:()=>renderer({}).onOpenChange,dismiss:filter=>{pushes=0;renderer({filter}).onOpenChange(false)},store,
    partial:()=>pushes>1,
    hold:()=>{let release;delay=new Promise(resolve=>{release=resolve});return release},
    local:()=>bridge.handleEngineManagerNotification({method:'engine:state-changed',params:running}),
    hydrate:()=>{bridge.callProcess=async()=>({engines:[running]});return bridge.hydrateEngineManager()},
    poll:(engines,target=node)=>{bridge.callProcess=async()=>({engines});return bridge.refreshRemoteEngineStatus(target)},
    start:async()=>{bridge.callProcess=async()=>running;await bridge.toggleEngineRemote(node,'strata','strata',false)}}
}
async function test() {
  let d=desktop()
  await d.initial([])
  await d.poll([running])
  const stale=d.poll([running])
  d.push([failure]);await stale;d.expect([failure])
  await d.poll([running],'33333333-3333-4333-8333-333333333333');d.expect([failure])
  await d.poll([{...running,installed:false}]);d.expect([failure])
  await d.poll([{engine:'ollama',running:true},{...running,running:false,starting:true}]);d.expect([failure])
  const ollama={...failure,id:failure.id.replace('strata','ollama'),message:failure.message.replace('strata','ollama')}
  d.push([failure,ollama]);await d.poll([{...running,engine:'ollama'}]);d.expect([failure])
  d.push([failure,ollama]);d.expect([failure])
  const stop={...failure,timestamp:101,message:`Failed to stop strata on ${node}: timeout`}
  const unrelated={...failure,id:'other'}
  const rows=[failure,stop,unrelated]
  d.push(rows);await d.poll([running]);d.expect([stop,unrelated])
  d.push(rows);d.expect([stop,unrelated])
  const next={...failure,timestamp:102}
  const pending=d.poll([running]);d.push([next]);await pending;d.expect([next])
  await d.start();d.expect([])
  const peer={...unrelated,nodeId:node}
  d.push([peer,unrelated]);d.dismiss({nodeId:node});d.expect([unrelated])
  d.push([]);d.push([peer,stop,unrelated]);d.expect([stop,unrelated]);d.dismiss();d.expect([])
  assert.equal(d.partial(),false,'a partial push reopens the modal during dismissal')
  d.store.cleanup();await d.initial([...rows,peer]);d.expect([])
  d=desktop()
  const fresh={...peer,timestamp:103}
  await d.initial([...rows,peer,next,fresh]);d.expect([fresh])
  d.store.refresh();await new Promise(setImmediate);d.expect([fresh])
  const last={...failure,timestamp:104}
  d=desktop();await d.initial([last]);await d.poll([running]);d.expect([])
  d.push([fresh]);const close=d.closeHandler();d.push([]);close(false)
  d.push([fresh]);d.expect([])
  const newer={...fresh,timestamp:105}
  d.push([newer]);d.expect([newer])
  d.store.refresh();d.push([newer]);await new Promise(setImmediate);d.expect([newer])
  const release=d.hold();d.store.refresh();await new Promise(setImmediate)
  d.push([newer]);release();await new Promise(setImmediate);d.expect([newer])
  const local={...failure,nodeId:node,id:failure.id.replace(node,origin),message:failure.message.replace(node,origin)}
  d.push([local,newer]);d.local();d.expect([newer])
  d.push([{...local,timestamp:106}]);await d.hydrate();d.expect([])
  for(const f of fs.readdirSync(tmp)) assert(!fs.readFileSync(path.join(tmp,f),'utf8').includes('private detail'))
  console.log('PASS packaged error snapshots, stale polls, start, stop, origin, dismissal, reconnect and restart')
}
test().finally(()=>fs.rmSync(tmp,{recursive:true,force:true}))
