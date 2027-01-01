# SPDX-License-Identifier: Apache-2.0
# No release downloads. Exercise the legacy bundle adapter and reuse-path build.
from package import P, build_prelogin, windows_prelogin
import os, subprocess, tempfile

root = P(__file__).resolve().parents[1]
os.environ['NODE_PATH'] = str(root/'windows/desktop/node_modules')
source = root/'windows/desktop/src/electron/prelogin.ts'
fixture = '''
const initializeConnector = async () => {
    ensureBrokerCrashHandler();
    supervisor2.start();
};
class Tray {
  async init() { startIdle(() => this.setupContextMenu()); }
  setupContextMenu() { return [{label: "Overview", click: () => this.showOrCreateMainWindow()}] }
}
'''
run = '''
const assert=require('node:assert/strict'),fs=require('node:fs');
const marker=process.env.PROFILE+'/prelogin-owner.json';
let started=0,idle=0;
const supervisor2={start(){started++}},ensureBrokerCrashHandler=()=>{},startIdle=()=>idle++;
(async()=>{
 const tray=new Tray();
 assert.equal(tray.setupContextMenu()[0].checked,false);
 await initializeConnector();await tray.init();assert.equal(started,1);assert.equal(idle,1);
 assert.equal(fs.existsSync(process.env.PROFILE+'/prelogin-handoff.json'),false);
 tray.setupContextMenu()[0].click({checked:true});assert.equal(tray.setupContextMenu()[0].checked,true);
 fs.writeFileSync(marker,'not clearance');
 const pending=Promise.all([initializeConnector(),tray.init()]);
 assert.equal(started,1);assert.equal(idle,1);
 fs.unlinkSync(marker);await pending;assert.equal(started,2);assert.equal(idle,2);
})().catch(e=>{console.error(e);process.exitCode=1});
'''
with tempfile.TemporaryDirectory() as tmp:
    worker=P(tmp)/'pair-prelogin.exe'
    build_prelogin(root/'windows/prelogin',worker)
    assert worker.read_bytes()[:2]==b'MZ'
    js=windows_prelogin(fixture,source)
    harness="const load=require;((require)=>{\n"+js+run+"\n})(id=>id==='electron'?{app:{getPath:()=>process.env.PROFILE}}:load(id));"
    subprocess.run(['node'],input=harness.encode(),env={**os.environ,'PROFILE':tmp},check=True)
    print('PASS package worker build, opt-out, checkbox, connector and tray release gates')
