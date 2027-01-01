// Run only from TestExplorerBrowser, against its disposable local dashboard.
const {chromium}=require('playwright'),assert=require('node:assert/strict');
(async()=>{
 const base=process.argv[2];assert.match(base,/^http:\/\/127\.0\.0\.1:\d+$/);
 const browser=await chromium.launch({executablePath:process.env.CHROME_BIN||'/opt/google/chrome/chrome',args:['--disable-background-networking']});
 try{
 const p=await browser.newPage(),errors=[],calls=[];p.setDefaultTimeout(6000);
 await p.route('**/*',r=>new URL(r.request().url()).origin===base?r.continue():r.abort());
 p.on('pageerror',e=>errors.push(e.message));p.on('request',r=>{if(r.url().includes('/explorer/api/'))calls.push(r.url())});
 await p.goto(base);await p.fill('#key','a'.repeat(42));await p.click('#login button');await p.click('#perfTab');assert.equal(calls.length,0);
 const view=name=>p.locator('#exNav').getByRole('button',{name,exact:true}).click();
 assert.deepEqual(await p.locator('#exNav button').allTextContents(),['Overview','Nodes','Clients','Request History','Request Inspector','Routing','Logging Settings']);
 const click=name=>p.getByRole('button',{name,exact:true}).click();
 const fits=async()=>assert.ok(await p.locator('#perfPage').evaluate(n=>n.scrollWidth<=n.clientWidth+1),'Performance overflows');
 const shot=async name=>{if(process.env.PAIR_UI_SHOTS)await p.screenshot({path:process.env.PAIR_UI_SHOTS+'/'+name+'.png'})};
 // Deliberately mixed host/engine counters. Only intercept the legacy chart feed.
 await p.route(base+'/pair-ui/performance?*',route=>route.fulfill({json:{now:10000,span:3600,step:300,rows:{9900:{
  host:{ID:'host',Requests:2,Samples:1,GPU:53,VRAM:47},'host#basalt':{ID:'host#basalt',Requests:5},
  idle:{ID:'idle',Samples:1,GPU:11},failed:{ID:'failed',Failures:1}
 }}}}));
 await p.click('#perfRefresh');await p.waitForSelector('#perfResults [data-worker="failed"]');
 assert.deepEqual(await p.locator('#perfNode option').evaluateAll(ns=>ns.map(n=>n.value).sort()),['','failed','host','idle']);
 await view('Nodes');await p.waitForSelector('#perfNode');assert.equal(await p.locator('#exMachines button').count(),4);
 await p.locator('#exMachines button').filter({hasText:'host'}).click();assert.equal(await p.inputValue('#perfNode'),'host');
 assert.match(await p.innerText('#perfResults'),/Peak 53 %/);assert.equal((await p.locator('.perfStats strong').first().innerText()).trim(),'7');
 assert.deepEqual(await p.locator('#perfResults [data-worker]').evaluateAll(ns=>ns.map(n=>n.dataset.worker).sort()),['host','host#basalt']);
 await p.selectOption('#perfNode','idle');assert.match(await p.innerText('#perfResults'),/No request activity/);
 await view('Overview');assert.equal(await p.inputValue('#perfNode'),'idle');assert.equal(calls.length,0);
 await view('Request History');await p.waitForSelector('#exRows summary');assert.equal(await p.locator('#exRows summary').count(),25);assert.ok(!calls.some(x=>x.includes('requests/')));
 await p.click('#exNext');await p.waitForFunction(()=>document.querySelector('#exPage').textContent==='26–26 of 26');
 const byDuration=()=>p.waitForResponse(r=>r.url().includes('/search?')&&r.request().postDataJSON().sort==='duration').then(r=>r.json());
 const first=byDuration(),sorted=p.waitForRequest(r=>r.url().includes('/search?')&&r.postDataJSON().sort==='duration');
 await p.click('#exSort [data-key=duration]');assert.equal((await sorted).postDataJSON().order,'desc');
 await p.waitForFunction(()=>document.querySelector('#exPage').textContent==='1–25 of 26');await fits();await shot('history');
 if(require('node:fs').existsSync('explorer_metrics.go')){
  const next=byDuration();await p.click('#exNext');
  const rows=[...(await first).requests,...(await next).requests];assert.equal(new Set(rows.map(x=>x.id)).size,26);
  assert.ok(rows.every((x,i)=>!i||rows[i-1].duration>=x.duration),'global duration order');
  await p.fill('#exWorker','absent-node');await p.click('#exSearch');await p.getByText('No matching requests').waitFor();await p.fill('#exWorker','');
 }
 await p.fill('#exText','needle-05');await p.click('#exSearch');await p.waitForFunction(()=>document.querySelector('#exPage').textContent==='1–1 of 1');
 await p.click('#exRows summary');await p.waitForSelector('#exRows pre');assert.match(await p.innerText('#exRows'),/<img src=x/);assert.equal(await p.locator('#exRows img').count(),0);
 await p.getByText('Response · raw',{exact:true}).click();assert.match(await p.innerText('#exRows details details[open] pre'),/data: .*<img src=x/);
 await click('Inspect request');await p.locator('#exBody dl').first().waitFor();assert.match(await p.innerText('#exBody'),/needle-05/);
 await click('Back to history');await p.click('#exRows summary');await p.waitForSelector('#exRows pre');
 const download=p.waitForEvent('download');await p.click('#exExport');const d=await download;assert.equal(JSON.parse(require('node:fs').readFileSync(await d.path())).count,26);
 p.once('dialog',d=>d.dismiss());await p.getByText('Replay request',{exact:true}).click();assert.ok(!calls.some(x=>x.endsWith('/replay')));
 p.once('dialog',d=>d.accept());await p.getByText('Replay request',{exact:true}).click();await p.getByText('Replay · HTTP 200').waitFor();
 await p.setViewportSize({width:390,height:844});p.once('dialog',d=>d.accept());await p.getByText('Delete request',{exact:true}).click();await p.getByText('No matching requests').waitFor();assert.deepEqual(errors,[]);
 await view('Routing');await p.getByText('Route decisions',{exact:true}).waitFor();await fits();
 await p.click('#exReset');await p.locator('#exRows summary').first().waitFor();await fits();await shot('mobile');
 await view('Request Inspector');await fits();
 // Exercise a large structured exchange and a bodyless preview independently of the Go seed.
 await p.route(base+'/pair-ui/explorer/api/requests/fixture-*',route=>{
  const full=route.request().url().endsWith('full');
  return route.fulfill({json:{id:full?'fixture-full':'fixture-debug',requestedModel:'alias-a',actualModel:'actual-b',queueWait:0,cached:0,contextCapacity:131072,attempts:[{worker:'first',error:'timeout'}],
   ...(full?{request:JSON.stringify({messages:[{role:'system',content:'S'.repeat(80000)+'-end'},{role:'tool',content:'tool output'}]}),response:'data: {"choices":[{"delta":{"content":"Hello"}}]}\n\ndata: {"choices":[{"delta":{"content":" world"}}]}\n\n'}:{requestPreview:'debug only'})}})
 });
 await p.getByLabel('Request ID',{exact:true}).fill('fixture-full');await click('Inspect');await p.getByText('Hello world',{exact:true}).waitFor();
 for(const text of ['alias-a','actual-b','timeout','tool output','0 s'])assert.ok((await p.innerText('#exBody')).includes(text));
 assert.equal((await p.locator('#exBody pre').first().textContent()).length,80004);await fits();
 await p.getByLabel('Request ID',{exact:true}).fill('fixture-debug');await click('Inspect');await p.getByText('Request · preview').click();await p.getByText('debug only').waitFor();
 assert.ok(await p.getByRole('button',{name:'Replay request'}).isDisabled());
 console.log('PASS isolated browser: host grouping, lazy history, paging, sort POST, search, 80K inspector, hostile raw, preview, export, replay cancel/confirm, routing and mobile deletion');
 // TestExplorerBrowser starts Node in the gateway source directory. Each lane
 // can exercise its own API before integration; merged builds exercise both.
 const has=require('node:fs').existsSync;
 if(has('explorer_clients.go'))await clientControls(p,view,click,fits);
 if(has('explorer_policy.go'))await loggingControls(p,view,click,fits,shot);
 assert.deepEqual(errors,[])
 }finally{await browser.close()}
})().catch(e=>{console.error(e);process.exitCode=1})

async function clientControls(p,view,click,fits){
 const saved=()=>p.getByText('Saved.',{exact:true}).waitFor();
 await view('Clients');await p.locator('#exUsage i').first().waitFor();await fits();
 await p.locator('#exUsage').getByRole('button',{name:'Alias'}).first().click();
 await p.getByLabel('Friendly name',{exact:true}).fill('Browser fixture');await click('Save alias');await saved();
 await p.locator('#exUsage').getByText('Browser fixture',{exact:true}).waitFor();
 await p.locator('#exUsage').getByRole('button',{name:'History'}).first().click();
 await p.locator('#exRows summary').first().waitFor();assert.ok(await p.inputValue('#exClient'));
 await view('Clients');await p.getByLabel('Key name',{exact:true}).fill('Synthetic');
 const key=require('node:crypto').randomBytes(32).toString('base64url');
 await p.getByLabel('Generated inference key').fill(key);await click('Add key');await saved();
 assert.equal(await p.getByLabel('Generated inference key').inputValue(),'');assert.ok(!(await p.content()).includes(key));
 await p.route('**/explorer/api/usage?*',r=>r.fulfill({status:503,body:''}));
 await p.click('#exRefresh');await p.getByText(/Usage unavailable/).waitFor();
 p.once('dialog',d=>d.accept());await click('Revoke');await p.getByText('Revoke',{exact:true}).waitFor({state:'detached'});
 await p.unroute('**/explorer/api/usage?*');await p.click('#exRefresh');await p.locator('#exUsage i').first().waitFor();assert.equal(await p.getByText('Revoke',{exact:true}).count(),0);
 console.log('PASS loopback client alias, history filter, key add/revoke');
}
async function loggingControls(p,view,click,fits,shot){
 const saved=()=>p.getByText('Saved.',{exact:true}).waitFor();
 await view('Logging Settings');const level=p.getByLabel('Logging level'),days=p.getByLabel('Retention days');
 await level.waitFor();await fits();await shot('settings');assert.deepEqual(await level.locator('option').evaluateAll(ns=>ns.map(n=>n.value)),['off','basic','detailed','debug','full']);
 await level.selectOption('detailed');await click('Save settings');await saved();assert.equal(await level.inputValue(),'detailed');
 let writes=0;p.on('request',r=>{if(r.url().endsWith('/settings')&&r.method()==='POST')writes++});
 await level.selectOption('full');p.once('dialog',d=>d.dismiss());await click('Save settings');assert.equal(writes,0);
 await days.fill('7');let dialogs=0;const consent=d=>{dialogs++;return dialogs===1?d.accept():d.dismiss()};
 p.on('dialog',consent);await click('Save settings');p.off('dialog',consent);assert.equal(dialogs,2);assert.equal(writes,0);
 const yes=d=>d.accept();p.on('dialog',yes);await click('Save settings');await saved();p.off('dialog',yes);
 assert.equal(writes,1);assert.equal(await level.inputValue(),'full');assert.equal(await days.inputValue(),'7');
 console.log('PASS logging and deletion consent, gateway readback');
}
