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
 await view('Nodes');await p.waitForSelector('#perfNode');await view('Overview');assert.equal(calls.length,0);
 await view('Request History');await p.waitForSelector('#exRows summary');assert.equal(await p.locator('#exRows summary').count(),25);assert.ok(!calls.some(x=>x.includes('requests/')));
 await p.click('#exNext');await p.waitForFunction(()=>document.querySelector('#exPage').textContent==='26–26 of 26');
 await p.fill('#exText','needle-05');await p.click('#exSearch');await p.waitForFunction(()=>document.querySelector('#exPage').textContent==='1–1 of 1');
 await p.click('#exRows summary');await p.waitForSelector('#exRows pre');assert.match(await p.innerText('#exRows'),/<img src=x/);assert.equal(await p.locator('#exRows img').count(),0);
 const download=p.waitForEvent('download');await p.click('#exExport');const d=await download;assert.equal(JSON.parse(require('node:fs').readFileSync(await d.path())).count,26);
 p.once('dialog',d=>d.dismiss());await p.getByText('Replay request',{exact:true}).click();assert.ok(!calls.some(x=>x.endsWith('/replay')));
 p.once('dialog',d=>d.accept());await p.getByText('Replay request',{exact:true}).click();await p.getByText('Replay · HTTP 200').waitFor();
 await p.setViewportSize({width:390,height:844});p.once('dialog',d=>d.accept());await p.getByText('Delete request',{exact:true}).click();await p.getByText('No matching requests').waitFor();assert.deepEqual(errors,[]);
 console.log('PASS isolated browser: session, lazy usage/list/detail, paging, search, hostile raw, export, replay cancel/confirm and deletion at mobile width')
 }finally{await browser.close()}
})().catch(e=>{console.error(e);process.exitCode=1})
