import json,struct,pathlib,glob,re,os
def load(fn):
 b=pathlib.Path(fn).read_bytes()
 root=json.loads(b[16:16+struct.unpack_from('<I',b,12)[0]])
 base=8+struct.unpack_from('<I',b,4)[0]
 def walk(r,p=''):
  for n,d in r['files'].items():
   if 'files'in d: yield from walk(d,p+n+'/')
   elif 'offset'in d:
    i=int(d['offset'])+base
    yield p+n,(d,b[i:i+d['size']])
 return root,dict(walk(root))
import subprocess,shutil,hashlib,zipfile
P=pathlib.Path
sha=lambda b:hashlib.sha256(b).hexdigest()
def replace(s,a,b):
 assert s.count(a)==1,a
 return s.replace(a,b)
def settings_ui(bundle,src):
 # Rebuild the Omarchy settings panel from the same TSX used in the source build.
 start=bundle.index('function AutoPauseSettings() {')
 end=bundle.index('\n}',start)+2
 old=bundle[start:end]
 for symbol in ('Stack','Text','Flex','StartupToggle','Button','reactExports','pairIdleSettings'):
  assert re.search(r'\b'+symbol+r'\b',old),symbol
 source=(src/'desktop/src/ui/components/ServiceSettings/ServiceSettings.tsx').read_text()
 panel=source[source.index('function AutoPauseSettings() {'):]
 panel=panel.replace('function AutoPauseSettings() {','function AutoPauseSettings() {\n const {useState,useRef,useEffect,useCallback}=reactExports;')
 js=subprocess.check_output(['node','-e',"""const ts=require('typescript');process.stdout.write(ts.transpileModule(require('fs').readFileSync(0,'utf8'),{fileName:'settings.tsx',compilerOptions:{jsx:ts.JsxEmit.React,jsxFactory:'reactExports.createElement',jsxFragmentFactory:'reactExports.Fragment',module:ts.ModuleKind.ESNext,target:ts.ScriptTarget.ES2022}}).outputText)"""],input=panel.encode()).decode()
 assert 'Follow display power' in js
 return bundle[:start]+js+bundle[end:]

def windows_prelogin(bundle, source):
 # The base ASAR predates the connector and tray overlays. Fail the build on
 # anchor drift rather than shipping a worker with an ungated desktop.
 code=subprocess.check_output(['node','-e',"""const ts=require('typescript');process.stdout.write(ts.transpileModule(require('fs').readFileSync(process.argv[1],'utf8'),{compilerOptions:{module:ts.ModuleKind.CommonJS,target:ts.ScriptTarget.ES2022}}).outputText)""",source]).decode()
 anchor='const initializeConnector = async () => {'
 launch,=re.findall(r'ensureBrokerCrashHandler\(\);\s+\w+\.start\(\);',bundle[bundle.index(anchor):])
 bundle=replace(bundle,launch,'await pairPrelogin.awaitWorkerRelease();\n    '+launch)
 # The app can continue into tray initialization after a connector failure.
 tray,=re.findall(r'\b(?:\w+\.)?startIdle\(\(\) => this.setupContextMenu\(\)\);',bundle)
 bundle=replace(bundle,tray,'await pairPrelogin.awaitWorkerRelease();\n      '+tray)
 overview,=re.findall(r'\{\s*label: "Overview",\s*click: \(\) => this.showOrCreateMainWindow\(\)',bundle)
 bundle=replace(bundle,overview,'{label:"Pre-login worker",type:"checkbox",checked:pairPrelogin.isOptIn(),click:item=>{pairPrelogin.setOptIn(item.checked);this.setupContextMenu()}},\n      '+overview)
 return 'const pairPrelogin=((exports)=>{\n'+code+'\nreturn exports;})({});\n'+bundle

def build_prelogin(source, target, version='2.9.1'):
 subprocess.run(['go','build','-trimpath','-buildvcs=false',f'-ldflags=-s -w -X main.Version={version}','-o',str(target.absolute()),'.'],
                cwd=source,check=True,env={**os.environ,'GOOS':'windows','GOARCH':'amd64','CGO_ENABLED':'0'})

def error_overlay(name,b):
 if name=='out/main/main.js':
  s=b.decode()
  helper=P(__file__).with_name('error-events.cjs').read_text()
  anchor='function emitBridgePush(channel, payload) {'
  s=replace(s,anchor,helper+anchor+'''
  if (channel === "errors:update") payload = pairErrorEvents.snapshot(payload);''')
  anchor='async function handleErrorsGetInitial() {'
  s=replace(s,anchor,anchor+'\n  const previous = pairErrorEvents.current();')
  old='''return parseServiceErrors(result ?? null).filter(
        (error) => !isUpstreamUnreachableError(error)
      );'''
  s=replace(s,old,'return pairErrorEvents.snapshot('+old[7:-1]+', previous);')
  fallback='return getModularBridgeState().getErrors();'
  assert s.count(fallback)==2
  s=s.replace(fallback,'return pairErrorEvents.snapshot(getModularBridgeState().getErrors(), previous);')
  anchor='function handleErrorsClear(id) {'
  s=replace(s,anchor,anchor+'''
  if (Array.isArray(id)) {
    pairErrorEvents.clear(id);
    return null;
  }''')
  anchor='this.latestRemoteStatusRead.set(nodeId, read);'
  s=replace(s,anchor,anchor+'\n    const confirmStart = pairErrorEvents.beforeRead(nodeId);')
  anchor='getModularBridgeState().applyRemoteEngineFacts(nodeId, result);'
  s=replace(s,anchor,anchor+'\n      confirmStart(result?.engines);')
  anchor='async toggleEngineRemote(nodeId, engine, engineType, running) {'
  s=replace(s,anchor,anchor+'\n    const confirmStart = pairErrorEvents.beforeRead(nodeId);')
  anchor='state2.applyRemoteEngineStatusResult(nodeId, engineType, result);'
  s=replace(s,anchor,anchor+'''
      if (!running && engine === "strata" && engineType === "strata") confirmStart([result]);''')
  # This desktop may itself be the target of a different origin's toggle.
  anchor='const result = await this.callProcess("broker", "engine:get-installed");'
  s=replace(s,anchor,'''const target = getModularBridgeState().getSelfId();
      const confirmStart = pairErrorEvents.beforeRead(target);
      '''+anchor)
  anchor='getModularBridgeState().applyEngineManagerList(result);'
  s=replace(s,anchor,anchor+'''
      if (target && target === getModularBridgeState().getSelfId()) confirmStart(obj.engines);''')
  anchor='getModularBridgeState().applyEngineManagerStatus(notification.params);'
  s=replace(s,anchor,anchor+'''
      const target = getModularBridgeState().getSelfId();
      if (target) pairErrorEvents.beforeRead(target)([notification.params]);''')
  subprocess.run(['node','--check'],input=s.encode(),check=True)
  return s.encode()
 if name.startswith('out/ui/assets/main-') and name.endswith('.js') and b'const useErrorsStore =' in b:
  s=b.decode()
  # One dismissal, one push: partial sets would reopen the closing modal.
  s=replace(s,'''if (error.nodeId && error.nodeId !== selfId) return;
      clearError(error.id, error.nodeId);''','clearError([error]);')
  s=replace(s,'matched.forEach(clear);','clearError(matched);')
  s=replace(s,'[clear, dismissedKey, matched, matchedKey]','[clearError, dismissedKey, matched, matchedKey]')
  s=replace(s,'''clearError: (id, nodeId) => {
    set((state) => ({ errors: state.errors.filter((e2) => e2.id !== id || e2.nodeId !== nodeId) }));
    window.pairApi?.errors.clear(id);''','''clearError: (events) => {
    ++pairErrorRevision;
    const keys = new Set(events.map(e => errorDismissalKey([e])));
    set(state => ({ errors: state.errors.filter(e => !keys.has(errorDismissalKey([e]))) }));
    window.pairApi?.errors.clear(events.map(({id, nodeId, timestamp}) => ({id, nodeId, timestamp})));''')
  # Subscribe before fetching. A newer push must also win while the response
  # is in transit from the main process to the renderer.
  anchor='const useErrorsStore = create((set) => ({'
  s=replace(s,anchor,'''let pairErrorRevision = 0;
async function loadPairErrors(set) {
  const revision = ++pairErrorRevision;
  try {
    const errors = await window.pairApi.errors.getInitial();
    if (revision === pairErrorRevision) set({ errors });
  } catch { /* Keep the last snapshot while disconnected. */ }
}
'''+anchor)
  start=s.index('  refresh: () => {',s.index(anchor))
  end=s.index('    unsubs$9.forEach(',start)
  assert 'window.pairApi.errors.onUpdate' in s[start:end] and end-start<800
  s=s[:start]+'''  refresh: () => loadPairErrors(set),
  initialize: async () => {
    if (!window.pairApi) return;
    unsubs$9.push(window.pairApi.errors.onUpdate(errors => {
      ++pairErrorRevision;
      set({ errors });
    }));
    await loadPairErrors(set);
  },
  cleanup: () => {
    ++pairErrorRevision;
'''+s[end:]
  subprocess.run(['node','--check','--input-type=module'],input=s.encode(),check=True)
  return s.encode()
 return b

def package(win,reuse=False):
 plat='windows' if win else 'omarchy'
 ext='.exe' if win else ''
 src=P('src')/plat
 version=re.search(r"strataVersion = '([0-9.]+)'",(src/'desktop/src/shared/constants/strata-version.ts').read_text()).group(1)
 assert version=='2.9.1' and f"PairVersion:'{version}'" in P('src/dual/basalt.cjs').read_text()
 if win: assert f'"PairVersion": "{version}"' in (src/'prelogin/basalt.go').read_text()
 old=P('win/PAIR-Strata' if win else 'lin/PAIR-Omarchy')
 root=P('stage')/old.name
 shutil.copytree(old,root,dirs_exist_ok=True)
 if win and not reuse:
  from pair_icon import embed
  embed(root)
 res=(root if win else root/'PAIR')/'resources'
 path=res/'app.asar'
 tree,files=load(path)
 idle=src/'desktop/src/electron/idle-engine.ts'
 js=subprocess.check_output(['node','-e',"""const ts=require('typescript');process.stdout.write(ts.transpileModule(require('fs').readFileSync(process.argv[1],'utf8'),{compilerOptions:{module:ts.ModuleKind.CommonJS,target:ts.ScriptTarget.ES2022}}).outputText)""",idle]).decode()
 card=src/'desktop/src/ui/components/NodeList/BasaltCard.tsx'
 component=subprocess.check_output(['node','-e',"""const ts=require('typescript');process.stdout.write(ts.transpileModule(require('fs').readFileSync(process.argv[1],'utf8'),{fileName:'BasaltCard.tsx',compilerOptions:{jsx:ts.JsxEmit.ReactJSX,module:ts.ModuleKind.CommonJS,target:ts.ScriptTarget.ES2022}}).outputText)""",card]).decode()
 data=bytearray()
 count=0
 for name,(d,b) in files.items():
  if not reuse and name=='out/preload/index.js':
   k='electron.contextBridge.exposeInMainWorld("windowApi", windowApi);'
   b=replace(b.decode(),k,k+'\n    electron.contextBridge.exposeInMainWorld("pairBasalt",action=>electron.ipcRenderer.invoke("pair:basalt",action));').encode()
   subprocess.run(['node','--check'],input=b,check=True)
  if not reuse and name.startswith('out/ui/assets/main-') and name.endswith('.js') and b'icarusBadges' in b:
   s=b.decode()
   wrapper='const PairBasaltCard=(()=>{const exports={};const require=id=>({"react":reactExports,"react/jsx-runtime":jsxRuntimeExports,"@nvidia/foundations-react-core":{Flex,Text,Button,Switch}}[id]);\n'+component+'\nreturn exports.BasaltCard;})();\n'
   s=replace(s,'function NodeCardDetails({ node, pause, speed })',wrapper+'function NodeCardDetails({ node, pause, speed, basalt })')
   s=replace(s,'pause: badges[node.id], speed:', 'pause: badges[node.id], basalt: badges["basalt:"+node.id], speed:')
   s=replace(s,'jsxRuntimeExports.jsx(NodeEnginesInline, { nodeId: node.id }),speed','jsxRuntimeExports.jsx(NodeEnginesInline, { nodeId: node.id }),jsxRuntimeExports.jsx(PairBasaltCard,{local:isLocal,remote:basalt}),speed')
   k='jsxRuntimeExports.jsx(NodeEngineSettings, { nodeId: node.id })'
   s=replace(s,k,'['+k+',jsxRuntimeExports.jsx(PairBasaltCard,{local:isLocal,details:true})]')
   b=s.encode()
   subprocess.run(['node','--check','--input-type=module'],input=b,check=True)
  if not win and name.startswith('out/ui/assets/main-') and name.endswith('.js') and b'function AutoPauseSettings()' in b:
   b=settings_ui(b.decode(),src).encode()
   subprocess.run(['node','--check','--input-type=module'],input=b,check=True)
  if reuse and name=='out/main/main.js':
   s=b.decode()
   start=s.index('mods[id]??loadNodeModule(id)')
   s=s[:s.index('\n',start)]+'\n'+js+s[s.index('\n return exports;',start):]
   b=s.encode()
   subprocess.run(['node','--check'],input=b,check=True)
  if not reuse and name=='out/main/main.js':
   s=b.decode()
   start=s.index('const require=id=>mods[id]??load(id);')
   s=s[:s.index('\n',start)]+'\n'+js+s[s.index('\n return exports;',start):]
   s=replace(s,'((mods,load)=>{','((mods,loadNodeModule)=>{')
   s=replace(s,'mods[id]??load(id)','mods[id]??loadNodeModule(id)')
   if not win:
    s=replace(s,'for (const k of ["ollama", "strata"])','for (const k of ["ollama", "strata", "basalt"])')
    s=replace(s,'state2.sockets.size && /ollama|','state2.sockets.size && /basalt|ollama|')
    a='if (engine === "ollama" && path2.endsWith("/ollama"))'
    s=replace(s,a,'if(engine==="basalt" && /basalt|python/i.test(path2))return "PAIR Basalt";\n'+a)
   assert 'basalt.cjs' in s
   s = '"use strict";process.env.PAIR_NATIVE_BASALT ??= "1";process.env.PAIR_BASALT_DETECT ??= "1";\n' + s
   s=replace(s,"mods[id]??loadNodeModule(id)", 'id==="./updater"?{getUpdateStatus,checkForUpdates,downloadUpdate,quitAndInstallUpdate}:(mods[id]??loadNodeModule(id))')
   b=s.encode()
   subprocess.run(['node','--check'],input=b,check=True)
  if win and name=='out/main/main.js':
   first,body=b.decode().split('\n',1)
   b=(first+'\n'+windows_prelogin(body,idle.with_name('prelogin.ts'))).encode()
   subprocess.run(['node','--check'],input=b,check=True)
  b=error_overlay(name,b)
  base=b'2.8.6' if reuse else b'2.4.1'
  if name.endswith('.js') and base in b:
   count+=1
   b=replace(b,base,version.encode())
  d['offset']=str(len(data))
  d['size']=len(b)
  size=4194304
  d['integrity']=dict(algorithm='SHA256',hash=sha(b),blockSize=size,blocks=[sha(b[i:i+size]) for i in range(0,max(len(b),1),size)])
  data.extend(b)
 assert count==2,count
 raw=json.dumps(tree,separators=(',',':'),ensure_ascii=False).encode()
 pad=(-len(raw))%4
 n=len(raw)+pad
 path.write_bytes(struct.pack('<IIII',4,8+n,4+n,len(raw))+raw+bytes(pad)+data)
 assert all(sha(b)==d['integrity']['hash'] for d,b in load(path)[1].values())
 subprocess.run(['node','src/dual/error-package-test.cjs',path],check=True)
 if win:
  # Build the display listener as a Windows .NET Framework executable.
  compiler=shutil.which('mcs') or shutil.which('csc')
  if not compiler: raise RuntimeError('Install mono-mcs or the .NET Framework C# compiler to package the display listener')
  source=src/'display/DisplayPower.cs'
  subprocess.run([compiler,'-nologo','-optimize+','-target:exe','-out:'+str(res/'pair-display.exe'),str(source)],check=True)
  (res/'idle-source').mkdir(exist_ok=True)
  shutil.copy2(source,res/'idle-source/DisplayPower.cs')
 proxy=res/'cli-bin'/('nvpair-proxy'+ext)
 services=[proxy.parent/('nvpair-'+name+ext) for name in ('proxy','node-info','node-scanner','engine-manager','ui-broker')]
 for f in services+[res/('pair-worker-link'+ext)]+([res/'pair-gpu-sample.exe',res/'pair-install.exe',res/'pair-prelogin.exe'] if win else []):
  if reuse and f.name=='pair-prelogin.exe': build_prelogin(src/'prelogin',f,version)
  elif reuse and f.name=='pair-install.exe':
   subprocess.run(['go','build','-trimpath','-buildvcs=false','-ldflags=-s -w','-o',str(f.absolute()),'.'],
                  cwd=src/'installer',check=True,env={**os.environ,'GOOS':'windows','GOARCH':'amd64','CGO_ENABLED':'0'})
  elif not reuse: shutil.copy2(P('bin')/f.name,f)
  else: assert f.is_file(),f
  f.chmod(0o755)
 manifest=proxy.parent/'manifest.json'
 m=json.loads(manifest.read_text())
 for service in services:
  entry,=[f for f in m['files'] if f['fileName']==service.name]
  entry.update(size=service.stat().st_size,sha256=sha(service.read_bytes()))
 manifest.write_text(json.dumps(m,indent=2)+'\n')
 for a,b in [(src/'desktop/src','src'),(P('src/worker-link'),'worker-link')]+([(src/'probe','probe'),(src/'installer','installer'),(src/'prelogin','prelogin')] if win else []):
  shutil.copytree(a,res/'idle-source'/b,dirs_exist_ok=True)
 shutil.copy2(idle,res/'idle-source')
 shutil.copy2(src/'test.cjs',res/'idle-source')
 shutil.copy2('src/dual/basalt.cjs',res)
 shutil.copy2('src/dual/cap-probe.cjs',res)
 subprocess.run(['node','src/dual/packaged-test.cjs','win32' if win else 'linux',res],check=True)
 shutil.copy2('src/dual/README.md',root/'BASALT.md')
 shutil.copy2('src/dual/example.json',root)
 shutil.copy2('src/tests/UPGRADE.txt',root)
 shutil.copy2("src/tests/TASKS.md",root)
 shutil.copy2(src/'README.txt',root)
 if not win:
  shutil.copy2(src/'install.sh',root)
  (root/'install.sh').chmod(0o755)
 sums=root/('SHA256SUMS.txt' if win else 'SHA256SUMS')
 paths=sorted(p for p in root.rglob('*') if p.is_file() and p!=sums)
 sums.write_text(''.join(sha(p.read_bytes())+'  '+str(p.relative_to(root))+'\n' for p in paths))
 subprocess.run(['sha256sum','--quiet','-c',sums.name],cwd=root,check=True)
 if not win: subprocess.run(['bash','install.sh','--verify'],cwd=root,check=True)
 P('dist').mkdir(exist_ok=True)
 output=P('dist')/('PAIR-Strata-'+('Windows-x64' if win else 'Omarchy-x86_64')+'-'+version+'.zip')
 with zipfile.ZipFile(output,'w',zipfile.ZIP_DEFLATED,compresslevel=2) as z:
  for p in paths+[sums]:z.write(p,p.relative_to(root.parent))
 with zipfile.ZipFile(output) as z:assert z.testzip() is None
 digest=sha(output.read_bytes())+'  '+output.name+'\n'
 P(str(output)+'.sha256').write_text(digest)
 print(digest)
if __name__=='__main__':
 import sys
 for win in (True,False): package(win,'--from-286' in sys.argv)
