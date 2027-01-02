// Run only from TestExplorerBrowser, against its disposable local dashboard.
const {chromium}=require('playwright'),assert=require('node:assert/strict');
(async()=>{
 const base=process.argv[2];assert.match(base,/^http:\/\/127\.0\.0\.1:\d+$/);
 const browser=await chromium.launch({executablePath:process.env.CHROME_BIN||'/opt/google/chrome/chrome',args:['--disable-background-networking']});
 try{
 const p=await browser.newPage({locale:'en-US'}),errors=[],calls=[];p.setDefaultTimeout(15000);
 await p.route('**/*',r=>new URL(r.request().url()).origin===base?r.continue():r.abort());
 p.on('pageerror',e=>errors.push(e.message));p.on('request',r=>{if(r.url().includes('/explorer/api/'))calls.push(r.url())});
 await p.goto(base);await p.fill('#key','a'.repeat(42));await p.click('#login button');await p.click('#perfTab');assert.equal(calls.length,0);
 const view=name=>p.locator('#exNav').getByRole('button',{name,exact:true}).click();
 assert.deepEqual(await p.locator('#exNav button').allTextContents(),['Overview','Clients','Request History','Request Inspector','Routing','Logging Settings']);
 assert.equal(await p.locator('#nodes').count(),1);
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
 await p.selectOption('#perfNode','host');assert.equal(await p.inputValue('#perfNode'),'host');
 assert.match(await p.innerText('#perfResults'),/Peak 53 %/);assert.equal((await p.locator('.perfStats strong').first().innerText()).trim(),'7');
 assert.deepEqual(await p.locator('#perfResults [data-worker]').evaluateAll(ns=>ns.map(n=>n.dataset.worker).sort()),['host','host#basalt']);
 const clear=p.waitForRequest(r=>r.url().endsWith('/manage')&&r.postDataJSON().action==='clear-history');
 p.once('dialog',d=>d.accept());await p.click('#perfResults [data-worker="host#basalt"]');
 const deletion=await clear;assert.equal(deletion.postDataJSON().node,'host#basalt');assert.equal(deletion.postDataJSON().confirm,'host#basalt');
 assert.ok((await deletion.response()).ok());await p.waitForSelector('#perfResults [data-worker="host"]');
 await p.selectOption('#perfNode','idle');assert.match(await p.innerText('#perfResults'),/No request activity/);
 await view('Overview');assert.equal(await p.inputValue('#perfNode'),'idle');assert.equal(calls.length,0);
 let release;const hold=new Promise(resolve=>{release=resolve});
 await p.route('**/explorer/api/search?*',async route=>{await hold;await route.continue()},{times:1});
 await view('Request History');await p.getByText('Reading history…',{exact:true}).waitFor();release();
 await p.waitForSelector('#exRows summary');assert.equal(await p.locator('#exRows summary').count(),25);assert.ok(!calls.some(x=>x.includes('requests/')));
 await p.click('#exNext');await p.waitForFunction(()=>document.querySelector('#exPage').textContent==='26–26 of 26');
 await p.click('#exRows summary');await click('Inspect request');await p.locator('#exBody dl').first().waitFor();await click('Back to history');
 await p.waitForFunction(()=>document.querySelector('#exPage').textContent==='26–26 of 26');
 assert.ok(await p.locator('#exRows summary').evaluate(n=>n===document.activeElement));
 await p.click('#exStats summary');await p.selectOption('#exGroup','model');await p.waitForSelector('#exTotals table');
 await p.click('#exStats summary');await p.waitForSelector('#exRows summary');
 const byDuration=()=>p.waitForResponse(r=>r.url().includes('/search?')&&r.request().postDataJSON().sort==='duration').then(r=>r.json());
 const first=byDuration(),sorted=p.waitForRequest(r=>r.url().includes('/search?')&&r.postDataJSON().sort==='duration');
 await p.click('#exSort [data-key=duration]');assert.equal((await sorted).postDataJSON().order,'desc');
 await p.waitForFunction(()=>document.querySelector('#exPage').textContent==='1–25 of 26');await fits();await shot('history');
 {
  const next=byDuration();await p.click('#exNext');
  const rows=[...(await first).requests,...(await next).requests];assert.equal(new Set(rows.map(x=>x.id)).size,26);
  assert.ok(rows.every((x,i)=>!i||rows[i-1].duration>=x.duration),'global duration order');
  await p.click('#exAdvanced summary');await p.fill('#exWorker','absent-node');await p.click('#exSearch');await p.getByText('No matching requests').waitFor();await p.click('#exChips button');
  await p.click('#exAdvanced summary');
 }
 await p.fill('#exText','needle-00');await p.click('#exSearch');await p.waitForFunction(()=>document.querySelector('#exPage').textContent==='1–1 of 1');
 const captured=p.waitForResponse(r=>r.url().includes('/api/requests/'));await p.click('#exRows summary');
 const large=await (await captured).json();assert.equal(large.input,80000);assert.equal(large.cached,64000);assert.equal(large.contextCapacity,131072);
 await click('Inspect request');await p.getByText('large reply',{exact:true}).waitFor();
 assert.equal(await p.locator('#exBody pre').first().textContent(),'needle-00');
 assert.equal(await p.locator('#exBody details[open]').count(),0);
 await p.getByText('Technical details',{exact:true}).click();
 for(const [key,label] of [['ttfb','TTFB · since capture'],['first','TTFT · since proxy dispatch']])assert.equal((await p.innerText('#exBody')).includes(label),large[key]!=null,label);
 await p.getByText('Other messages & tools',{exact:true}).click();
 assert.equal(await p.locator('#exBody details pre').first().textContent(),'word'.repeat(80000));
 for(const text of ['Tool calls','sample_lookup','sample result','actual-large','needle-00'])assert.ok((await p.innerText('#exBody')).includes(text),text);
 await click('Back to history');await p.locator('#exRows summary').first().waitFor();
 assert.equal(await p.inputValue('#exText'),'needle-00');assert.match(await p.innerText('#exSort'),/Duration ↓/);
 assert.match(await p.innerText('#exRows'),/80,000/);
 await p.fill('#exText','needle-05');const refreshed=p.waitForResponse(r=>r.url().includes('/search?')&&r.request().postDataJSON().text==='needle-05');await p.click('#exSearch');await refreshed;await p.waitForFunction(()=>document.querySelector('#exPage').textContent==='1–1 of 1');
 await p.click('#exRows summary');await p.waitForSelector('#exRows pre');assert.match(await p.innerText('#exRows'),/<img src=x/);assert.equal(await p.locator('#exRows img').count(),0);
 await p.getByText('Response · raw',{exact:true}).click();assert.match(await p.innerText('#exRows details details[open] pre'),/data: .*<img src=x/);
 await click('Inspect request');await p.locator('#exBody dl').first().waitFor();assert.match(await p.innerText('#exBody'),/needle-05/);
 await click('Back to history');await p.click('#exRows summary');await p.waitForSelector('#exRows pre');
 const download=p.waitForEvent('download');await p.click('#exExport');const d=await download;assert.equal(JSON.parse(require('node:fs').readFileSync(await d.path())).count,26);
 p.once('dialog',d=>d.dismiss());await p.getByText('Replay request',{exact:true}).click();assert.ok(!calls.some(x=>x.endsWith('/replay')));
 p.once('dialog',d=>d.accept());await p.getByText('Replay request',{exact:true}).click();await p.getByText('Replay · HTTP 200').waitFor();
 await p.setViewportSize({width:390,height:844});p.once('dialog',d=>d.accept());await p.getByText('Delete request',{exact:true}).click();await p.getByText('No matching requests').waitFor();assert.deepEqual(errors,[]);
 await view('Routing');await p.getByText('Route decisions',{exact:true}).waitFor();await fits();
 await p.click('#exChips button');await p.locator('#exRows summary').first().waitFor();await fits();await shot('mobile');
 await view('Request Inspector');await fits();
 // Exercise a large structured exchange and a bodyless preview independently of the Go seed.
 await p.route(base+'/pair-ui/explorer/api/requests/fixture-*',route=>{
  const chat=route.request().url().endsWith('chat');
  if(chat||route.request().url().endsWith('compact'))return route.fulfill({json:{id:chat?'fixture-chat':'fixture-compact',level:'detailed',client:'192.0.2.14',clientId:'192.0.2.14',sourceIP:'192.0.2.14',source:'API',keyName:'test-key',userName:'test-user',appId:'test-app',worker:'studio',engine:'strata',model:'sample-model',actualModel:'sample-model',requestedModel:'sample-model',status:'Completed',at:1798847400,first:0.21,duration:10,input:825,output:120,decode:12.3,retries:0,routeReason:'facade selection',...(chat?{level:'full',request:JSON.stringify({messages:[{role:'system',content:'Private context'},{role:'user',content:'First question'},{role:'user',content:'What does time to first token mean?'}]}),response:JSON.stringify({choices:[{message:{role:'assistant',content:'It’s the wait before the model starts answering.'}}]})}:{})}});
  const full=route.request().url().endsWith('full');
  return route.fulfill({json:{id:full?'fixture-full':'fixture-debug',requestedModel:'alias-a',actualModel:'actual-b',queueWait:0,cached:0,contextCapacity:131072,method:'GET',path:'/v1/models',attempts:[{worker:'first',error:'timeout',duration:1,durationSource:'timings.total_ms'}],
   ...(full?{request:JSON.stringify({messages:[{role:'system',content:'S'.repeat(80000)+'-end'},{role:'tool',content:'tool output'}]}),response:'data: {"choices":[{"delta":{"content":"Hello"}}]}\n\ndata: {"choices":[{"delta":{"content":" world"}}]}\n\n'}:{requestPreview:'debug only'})}})
 });
 await p.getByLabel('Request ID',{exact:true}).fill('fixture-full');await click('Inspect');await p.getByText('Hello world',{exact:true}).waitFor();
 await p.getByText('Technical details',{exact:true}).click();await p.getByText('Other messages & tools',{exact:true}).click();
 assert.ok(await p.getByRole('button',{name:'Replay request'}).isDisabled());
 for(const text of ['alias-a','actual-b','timeout','tool output','0 s','Total elapsed · all attempts'])assert.ok((await p.innerText('#exBody')).includes(text));
 assert.equal((await p.locator('#exBody details pre').first().textContent()).length,80004);await fits();
 await p.getByLabel('Request ID',{exact:true}).fill('fixture-debug');await click('Inspect');await p.getByText('Request · preview').click();await p.getByText('debug only').waitFor();
 assert.ok(await p.getByRole('button',{name:'Replay request'}).isDisabled());
 await p.getByLabel('Request ID',{exact:true}).fill('fixture-compact');await click('Inspect');await p.getByText(/Detailed logging saved metrics/).waitFor();
 const visible=await p.innerText('#exBody');
 for(const key of ['192.0.2.14','sample-model'])assert.equal(visible.split(key).length,2);
 assert.doesNotMatch(visible,/test-key|test-user|test-app|Authenticated user|Key name|App · unverified|Retries|—|Attempt 1|facade selection/);
 for(const width of [390,1440]){await p.setViewportSize({width,height:850});await fits();await shot('compact-'+width)}
 await p.getByText('Technical details',{exact:true}).click();await p.getByText('Metadata · JSON',{exact:true}).click();assert.match(await p.innerText('#exBody'),/test-key/);
 await p.getByLabel('Request ID',{exact:true}).fill('fixture-chat');await click('Inspect');await p.getByText('What does time to first token mean?',{exact:true}).waitFor();
 const text=await p.innerText('#exBody');assert.doesNotMatch(text,/First question|Private context/);assert.match(text,/model starts answering/);
 await fits();await shot('chat-1440');await p.setViewportSize({width:390,height:844});await fits();await shot('chat-390');
 console.log('PASS compact details, host grouping, lazy history, paging, sort POST, search, 80K inspector, hostile raw, preview, export, replay, routing and deletion');
 await clientControls(p,view,click,fits);
 await loggingControls(p,view,click,fits,shot);
 await populated(p,view,fits,shot);
 assert.deepEqual(errors,[])
 }finally{await browser.close()}
})().catch(e=>{console.error(e);process.exitCode=1})

async function clientControls(p,view,click,fits){
 const saved=()=>p.getByText('Saved.',{exact:true}).waitFor();
 await view('Clients');await p.locator('#exUsage i').first().waitFor();await fits();
 await p.locator('#exUsage .identity summary').first().click();await p.locator('#exUsage').getByRole('button',{name:'Alias'}).first().click();
 await p.getByLabel('Friendly name',{exact:true}).fill('Browser fixture');await click('Save alias');await saved();
 await p.locator('#exUsage').getByText('Browser fixture',{exact:true}).waitFor();
 await p.locator('#exUsage').getByRole('button',{name:'History'}).first().click();
 await p.locator('#exRows summary').first().waitFor();assert.ok(await p.inputValue('#exClient'));
 await view('Clients');await p.click('#exManage summary');await p.getByLabel('Key name',{exact:true}).fill('Synthetic');
 const key=require('node:crypto').randomBytes(32).toString('base64url');
 await p.getByLabel('Generated inference key').fill(key);await click('Add key');await saved();
 assert.equal(await p.getByLabel('Generated inference key').inputValue(),'');assert.ok(!(await p.content()).includes(key));
 const auth={Authorization:'Bearer '+key},base=new URL(p.url()).origin;
 const infer=()=>p.request.post(base+'/v1/chat/completions',{headers:auth,data:{model:'synthetic',messages:[{role:'user',content:'client check'}]}});
 assert.equal((await infer()).status(),200);
 assert.equal((await p.request.get(base+'/explorer/api/clients',{headers:auth})).status(),401);
 await p.route('**/explorer/api/usage?*',r=>r.fulfill({status:503,body:''}));
 await p.click('#exRefresh');await p.getByText(/Usage unavailable/).waitFor();
 p.once('dialog',d=>d.accept());await click('Revoke');await p.getByText('Revoke',{exact:true}).waitFor({state:'detached'});
 assert.equal((await infer()).status(),401);
 await p.unroute('**/explorer/api/usage?*');await p.click('#exRefresh');await p.locator('#exUsage i').first().waitFor();assert.equal(await p.getByText('Revoke',{exact:true}).count(),0);
 console.log('PASS loopback client alias, history filter, key add/revoke');
}
// Presentation stress fixtures only; the gateway interactions above use real loopback records.
async function populated(p,view,fits,shot){
 const now=Math.floor(Date.now()/1000);
 const rows=['Atlas editor','Research desk','Nightly indexing','Studio','Build runner','Support assistant','Documentation compiler — '+ 'long-name'.repeat(10),'Lab notebook'].map((key,i)=>({
  key,clientId:'fixture-'+i,sourceIP:'192.0.2.'+(10+i),requests:310-i*37,errors:[0,2,0,1,0,3,0,0][i],
  tokens:[342600,854200,212030,112800,92000,54800,12200,0][i],lastActive:now-45-i*316,
  trend:Array.from({length:12},(_,j)=>({at:now-(12-j)*300,requests:1+(j*7+i*3)%13,tokens:540*j}))
 }));
 const requests=Array.from({length:16},(_,i)=>({id:'sample-'+i,at:now-i*52,client:rows[i%8].key,worker:['North','Forge','West #2'][i%3],
  model:['Qwen 32B','Llama 8B','Mistral Small'][i%3],engine:i%2?'Basalt':'Strata',status:i===2?'HTTP 503':i===4?'Cancelled':'Completed',ok:i!==2&&i!==4,incomplete:i===4,
  input:i?2048+i*35:80000,...(i===2?{}:{output:345+i,decode:42.56-i}),duration:i===1?18.7:0.85+i/3}));
 await p.route('**/explorer/api/usage?*group=client',r=>r.fulfill({json:{rows}}));
 await p.route('**/explorer/api/search?*',r=>r.fulfill({json:{requests,total:requests.length}}));
 await view('Request History');await p.click('#exChips button');await p.selectOption('#exOrder','at:desc');
 for(const width of [1440,1024,390,320]){
  await p.setViewportSize({width,height:850});await view('Clients');await p.waitForSelector('.identity summary');await fits();
  assert.ok(await p.locator('#exUsage').evaluate(n=>n.scrollWidth<=n.clientWidth+1));
  const first=p.locator('.identity summary').first();assert.match(await first.innerText(),/Research desk/);
  assert.equal(await p.locator('#exManage').evaluate(n=>n.open),false);
  assert.ok(await p.locator('.share').first().evaluate(n=>n.offsetWidth>0));
  assert.equal(await p.locator('#exRange option[value=day]').textContent(),'Last 24 hours');
  await shot('synthetic-clients-'+width);
  const longest=p.locator('#exUsage .identity summary').filter({hasText:'Documentation'}).first();
  await longest.click();await fits();assert.ok(await longest.locator('b').evaluate(n=>n.scrollWidth<=n.clientWidth+1));await longest.click();
  await p.locator('#exUsage td summary').first().click();await p.locator('#exUsage td details[open] div').first().waitFor();await fits();
  await p.locator('#exUsage td summary').first().click();
  const sort=key=>width>900?p.click('#exUsage [data-key='+key+']'):p.selectOption('#exUsage select',key+':desc');
  await sort('requests');assert.match(await first.innerText(),/Atlas editor/);
  await sort('tokens');await view('Request History');await p.waitForSelector('#exRows summary');await fits();
  const visible=await p.locator('#exRows>details>summary').evaluateAll(ns=>ns.filter(n=>{
   const r=n.getBoundingClientRect();return r.top>=0&&r.bottom<=Math.min(innerHeight,document.querySelector('#perfPage').getBoundingClientRect().bottom)
  }).length);
  console.log(width,visible,'fully visible requests');assert.ok(visible>=(width>=1024?6:1));
  assert.match(await p.innerText('#exRows .slow'),/Slow/);assert.match(await p.innerText('#exRows .failure'),/503/);
  assert.equal(await p.innerText('#exRows .partial'),'Incomplete');
  assert.equal(await p.locator('#exRows .exGrid').nth(2).locator('span[data-label=Output]').innerText(),'—');
  assert.ok(await p.locator('#exRows [data-label=Input]').first().evaluate(n=>n.scrollWidth<=n.clientWidth));
  await shot('synthetic-history-'+width);
 }
 rows.length=0;await view('Clients');await p.getByText(/No client activity/).waitFor();await fits();
}
async function loggingControls(p,view,click,fits,shot){
 const saved=()=>p.getByText('Saved.',{exact:true}).waitFor();
 await view('Logging Settings');const level=p.getByLabel('Logging level'),days=p.getByLabel('Retention days');
 await level.waitFor();await fits();await shot('settings');assert.deepEqual(await level.locator('option').evaluateAll(ns=>ns.map(n=>n.value)),['off','basic','detailed','debug','full']);
 assert.equal(await days.evaluate(n=>n.labels[0]?.textContent.trim()),'Retention · days');
 await level.selectOption('detailed');await click('Save settings');await saved();assert.equal(await level.inputValue(),'detailed');
 let writes=0;p.on('request',r=>{if(r.url().endsWith('/settings')&&r.method()==='POST')writes++});
 await level.selectOption('full');p.once('dialog',d=>d.dismiss());await click('Save settings');assert.equal(writes,0);
 await days.fill('7');let dialogs=0;const consent=d=>{dialogs++;return dialogs===1?d.accept():d.dismiss()};
 p.on('dialog',consent);await click('Save settings');p.off('dialog',consent);assert.equal(dialogs,2);assert.equal(writes,0);
 const yes=d=>d.accept();p.on('dialog',yes);await click('Save settings');await saved();p.off('dialog',yes);
 assert.equal(writes,1);assert.equal(await level.inputValue(),'full');assert.equal(await days.inputValue(),'7');
 console.log('PASS logging and deletion consent, gateway readback');
}
