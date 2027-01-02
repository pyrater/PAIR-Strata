'use strict';
const $=id=>document.getElementById(id), hist=new Map(),colors=['#168ae7','#0cae92','#ca69de','#d63884'];
let signedIn=false,busy=false;
const refreshCapabilityHelp=bindCapabilityHelp($('nodes'));
const esc=v=>String(v??'').replace(/[&<>"']/g,c=>'&#'+c.charCodeAt(0)+';');
const list=v=>(v||[]).map(esc).join(' · ');
const names=new Map(),strataChecks=new Map();
$('hint').textContent=location.protocol==='http:'?'HTTP is unencrypted. Use only on a trusted private network.':'';
fetch('/style.css',{redirect:'error'}).then(async r=>{
 if(!r.ok||!r.headers.get('Content-Type')?.startsWith('text/css'))return;
 const style=document.createElement('style');style.textContent=await r.text();document.head.append(style)
}).catch(()=>{});
const icon=d=>'<svg aria-hidden="true" viewBox="0 0 24 24"><path d="'+d+'"/></svg>';
const monitor=icon('M2 4h20v14H2zM12 18v3M7 21h10'),server=icon('M3 3h18v7H3zM3 14h18v7H3zM6 6.5h2M6 17.5h2');
$('refresh').innerHTML=icon('M20 9a8.5 8.5 0 1 0 0 6M20 3v6h-6');
$('endpoints').innerHTML=icon('M22 12a10 10 0 1 1-20 0 10 10 0 1 1 20 0M2 12h20M12 2q-9 10 0 20 9-10 0-20')+'Endpoints';
$('filtericon').innerHTML=icon('M2 4h20l-8 9v8l-4-2v-6z');
$('endpoints').onclick=()=>$('dialog').showModal();
$('close').onclick=()=>$('dialog').close();
let lastNodes=[],prefs={},lastSnapshot=null,selectedEngine='',firstJobs=true;
const arrivals=new Map(),engineCache=new Map(),pendingStatus=new Set(),seenJobs=new Set();
try{prefs=JSON.parse(localStorage.getItem('pair.layout.15')||'{}')}catch{}
function savePrefs(){try{localStorage.setItem('pair.layout.15',JSON.stringify(prefs))}catch{}}
document.body.classList.toggle('still',!!prefs.still);
function gpuReadings(g,valid){
 if(!valid||!g)return [null,null];
 const u=g.utilization_percent??(g.idleMeasured?0:null),m=g.vram_used_bytes??(g.emptyMeasured?0:null),t=g.vram_bytes;
 return [Number.isFinite(u)&&u>=0&&u<=100?u:null,Number.isFinite(m)&&m>=0&&Number.isFinite(t)&&t>0&&m<=t?100*m/t:null]
}
function jobInfo(j){
 if(j.waiting){
 const v=j.waiting,clock=n=>Math.floor(n/60)+':'+String(n%60).padStart(2,'0');
 const secs=Math.min(v.Seconds,Math.max(0,Math.floor((Date.now()-v.Since)/1000)));
 return '<small class="jobRates queueRate">'+esc('Queue #'+v.Position+' · '+clock(secs)+' / '+clock(v.Seconds))+'<br>'+esc(v.Compatible+' compatible · '+v.Paused+' paused')+'</small><button class="cancelJob">Cancel job</button>'
 }
 const stats=j.stats;
 const parts=[];
 if(stats){
 if(stats.Input||stats.Output)parts.push(stats.Input+' in · '+stats.Output+' out');
 if(stats.First>0)parts.push('First '+pretty(stats.First,2)+' s');
 if(stats.Prefill>0)parts.push('Prefill '+pretty(stats.Prefill)+' t/s');
 if(stats.Decode>0)parts.push('Decode '+pretty(stats.Decode)+' t/s');
 if(stats.Retries)parts.push(stats.Retries+' retries');
 if(stats.Affinity)parts.push('Cache affinity');
 if(stats.Seconds>0)parts.push(pretty(stats.Seconds,2)+' s total')
 }
 return (parts.length?'<small class="jobRates">'+esc(parts.join(' · '))+'</small>':'')+(j.cancellable&&jobActive(j)?'<button class="cancelJob">Cancel job</button>':'')
}
function radial(info){
 const g=info.GPUs?.[0],m=info.memory,old=info.msSince>30000;
 const vals=g?gpuReadings(g,info.telemetryValid):[info.cpu?info.cpu.utilization_percent||0:null,m?.total_bytes?100*(m.used_bytes||0)/m.total_bytes:null];
 const title=vals.map((v,i)=>(g?['GPU','VRAM']:['CPU','RAM'])[i]+' '+(old||v==null?'—':Math.round(v)+'%')).join(' · ');
 return '<div class=device title="'+esc(title)+'"><svg class=dial role=img aria-label="'+esc(title)+'" viewBox="0 0 64 64">'+vals.map((v,i)=>{
 const color=colors[(g?0:2)+i],r=i?13:25,p=old||v==null?0:Math.min(100,Math.max(0,v));
 return '<circle cx="32" cy="32" r="'+r+'" style="stroke:'+color+'19;stroke-width:11"/><circle cx="32" cy="32" r="'+r+'" pathLength="100" style="stroke:'+color+'80;stroke-width:11;stroke-dasharray:'+p+' 100"/><circle cx="32" cy="32" r="'+(r+5.4)+'" pathLength="100" style="stroke:'+color+';stroke-width:1;stroke-dasharray:'+p+' 100;opacity:.86"/>'
 }).join('')+'</svg></div>'
}
function jobCard(j,i){
 const worker=names.get(j.scheduledOn)||j.scheduledOn,origin=j.requestIP?(j.requestHost?j.requestHost+' ('+j.requestIP+')':j.requestIP):String(j.id||'').startsWith('gw-')?'':names.get(j.originatedFrom)||j.originatedFrom;
 const done=!jobActive(j),stamp=done&&j.completedAt?['Completed',j.completedAt]:j.startedAt?['Started',j.startedAt]:['Submitted',j.createdAt];
 const action=({running:'Running on',completed:'Ran on',queued:'Queued for',cancelled:'Cancelled',failed:'Failed'})[j.state]||j.state;
 const color=j.state==='queued'?'#ae7e0b':j.state==='running'?'#0773c7':j.state==='failed'?'#c85942':'transparent';
 return '<div tabindex="0" class="job '+(!done?'active':j.state==='failed'?'fail':'')+'" style="--route:'+color+'" data-job="'+i+'"><div class=row><span class=modelglyph>'+icon('M5 5h14M4 10h16M6 15h12M4 20h16')+'</span><strong title="'+esc(j.model)+'">'+esc(j.model||j.engine)+'</strong></div><div class=source title="'+esc(origin||'Client unavailable')+'">'+esc(origin?'Requested from '+origin:j.engine+' · '+j.state)+'</div><div class=where>'+esc(j.waiting?'Waiting for '+j.waiting.Need+' worker':worker?action+' '+worker:done?j.state:'Waiting for assignment')+'</div><time title="'+esc(new Date(toMS(stamp[1])).toLocaleString())+'">'+(stamp[0]==='Completed'&&j.state!=='completed'?'Ended':stamp[0])+' at '+new Date(toMS(stamp[1])).toLocaleTimeString()+'</time>'+jobInfo(j)+'</div>'
}
function recordJobs(){
 const now=Date.now();
 for(const j of lastJobs){
 if(!j.scheduledOn)continue;
 const key=jobKey(j)+j.scheduledOn;
 if(!firstJobs&&!seenJobs.has(key)&&!jobActive(j)&&Date.now()-toMS(j.createdAt)<30000)arrivals.set(j.scheduledOn,now+1100);
 seenJobs.add(key)
 }
 if(seenJobs.size>700){seenJobs.clear();firstJobs=true}else firstJobs=false;
}
function nodeIsActive(n,jobs){return jobs.some(j=>jobActive(j)&&j.scheduledOn&&(j.scheduledOn===n.hostUuid||j.scheduledOn===n.id))}
function engineButton(n,e,label,loaded,available){
 const pinned=n.identityVerification==='pinned',s=pinned&&engineCache.get(n.hostUuid)?.find(x=>x.engine===e);
 const missing=s&&!s.installed&&!s.running&&!s.starting;
 const on=s?(s.enabled||s.running||s.starting):loaded;
 let hint=s?(s.starting?'Starting':s.running?'Running':s.installed?'Installed':'Not detected'):loaded?'Loaded':available?'Models advertised':'Status unknown';
 if(s?.manual_off)hint=on?'Stop incomplete':'Manually off';
 if(s?.user_service)hint+=' · systemd user service';
 const install=missing&&e!=='strata';
 const tag=pinned?'button':'span';
 return '<'+tag+' class="engine '+(install?'install':on?'on':s?'off':'unknown')+'" title="'+label+' · '+hint+(pinned?' · Manage':'')+'" data-engine="'+esc(e)+'" aria-label="'+label+' · '+hint+'">'+(install?icon('M12 3v12M7 10l5 5 5-5M3 15v5h18v-5'):'<i class=switch></i>')+label+'</'+tag+'>'
}
async function syncEngines(n){
 if(n.identityVerification!=='pinned'||!n.hostUuid||panel?.node===n.hostUuid||pendingStatus.has(n.hostUuid)||working||!signedIn)return;
 pendingStatus.add(n.hostUuid);
 try{const r=await request({action:'status',node:n.hostUuid},10000);if(panel?.node!==n.hostUuid){engineCache.set(n.hostUuid,engineRows(r));updateControls(n)}}
 catch{if(panel?.node!==n.hostUuid){engineCache.delete(n.hostUuid);updateControls(n)}}finally{pendingStatus.delete(n.hostUuid)}
}
function updateControls(n){
 const a=workerCards.get(n.hostUuid);if(!a)return;
 for(const b of a.querySelectorAll('button.engine[data-engine]')){
 const e=b.dataset.engine;
 const t=document.createElement('template');t.innerHTML=engineButton(n,e,esc(b.textContent),!!n.loadedByEngine?.[e]?.length,!!n.modelsByEngine?.[e]?.length);
 const x=t.content.firstChild;
 b.className=x.className;b.innerHTML=x.innerHTML;b.title=x.title;b.setAttribute('aria-label',x.getAttribute('aria-label'))
 }
 queueLines()
}
let section='cluster',serviceInfo,clusterSignature='';
function preferences(){
 hidePerformance();
 $('overview').hidden=$('chat').hidden=true;$('settingsPage').hidden=false;
 for(const id of ['overviewTab','chatTab','prefs'])$(id).setAttribute('aria-pressed',String(id==='prefs'));
 showSection(section)
}
function showSection(id){
 section=id;
 for(const k of ['cluster','routing','service']){
 $(k+'Pane').hidden=k!==id;$(k+'Tab').setAttribute('aria-pressed',String(k===id))
 }
 $('settingNote').textContent='';
 if(id==='routing')loadRouting();else if(id==='cluster')clusterView(true);else{
 $('motion').checked=!prefs.still;$('past').checked=!!prefs.past;$('allgraphs').checked=!!prefs.all;
 testService()
 }
}
$('clusterTab').onclick=()=>showSection('cluster');$('serviceTab').onclick=()=>showSection('service');
$('motion').onchange=e=>{prefs.still=!e.target.checked;document.body.classList.toggle('still',prefs.still);savePrefs();queueLines()};
$('past').onchange=e=>{prefs.past=e.target.checked;savePrefs();queueLines()};
$('allgraphs').onchange=e=>{prefs.all=e.target.checked;prefs.charts={};savePrefs();collapsed.clear();expanded.clear();update()};
$('reloadNodes').onclick=async()=>{await update();lastNodes.forEach(syncEngines);$('settingNote').textContent=$('stamp').textContent};
function clusterView(force=false){
 if($('settingsPage').hidden||section!=='cluster')return;
 const local=lastNodes.find(n=>n.identityVerification==='local'),members=lastSnapshot?.members||[];
 const me=members.find(m=>m.nodeUuid===local?.hostUuid||m.ipAddress==='127.0.0.1');
 const peers=lastNodes.filter(n=>n.identityVerification==='pinned').map(n=>({name:n.name,ip:n.ipAddress,id:n.hostUuid,online:true}));
 for(const m of members)if(m!==me&&m.state==='member'&&!peers.some(p=>p.id===m.nodeUuid))peers.push({name:m.name,ip:m.ipAddress,id:m.nodeUuid,online:false});
 $('hostIP').textContent=local?.ipAddress||location.hostname;$('pairPort').textContent=me?.port||14321;
 $('joined').textContent=me?.joinedAt?new Date(toMS(me.joinedAt)).toLocaleDateString(undefined,{dateStyle:'medium'}):peers.length?'Paired':'No membership reported';
 $('leave').disabled=!me&&!peers.length;
 const sig=JSON.stringify(peers);if(!force&&sig===clusterSignature)return;clusterSignature=sig;
 $('peerList').innerHTML=peers.map(p=>'<div class="settingCard peer"><div><strong>'+esc(p.name)+'</strong><small>'+esc(p.ip)+(p.online?'':' · Offline')+'</small></div><details class=more><summary aria-label="Actions for '+esc(p.name)+'">•••</summary><div><button '+(p.online?'':'disabled')+'>Edit node</button><button class=danger>Remove from cluster</button></div></details></div>').join('')||'<p>No paired desktops.</p>';
 $('peerList').querySelectorAll('.more').forEach((el,i)=>{
 const p=peers[i], [edit,remove]=el.querySelectorAll('button');
 edit.onclick=()=>{el.open=false;const n=lastNodes.find(x=>x.hostUuid===p.id&&x.identityVerification==='pinned');if(n){switchTab(false);if(panel?.node!==p.id)settings(n);workerCards.get(p.id)?.scrollIntoView({block:'start'})}};
 remove.onclick=()=>{el.open=false;membership(p)}
 })
}
document.addEventListener('click',ev=>document.querySelectorAll('.more[open]').forEach(d=>{if(!d.contains(ev.target))d.open=false}));
$('leave').onclick=()=>membership(null);
async function membership(peer){
 const word=peer?peer.name:'LEAVE';
 if(!word||prompt((peer?'Remove '+peer.name+' ('+peer.ip+') from the cluster?':'Disconnect this gateway from every paired node?')+' Pairing will be required to reconnect. Type '+word+' to confirm.')!==word)return;
 const note=$('settingNote');note.textContent='Updating cluster…';
 try{
 const r=await request(peer?{action:'remove',node:peer.id,confirm:peer.id}:{action:'leave',confirm:'LEAVE'},30000);
 note.textContent=(peer?r?.removed:r?.left)?'Cluster updated.':'No change confirmed. Refresh the cluster to verify.';await update()
 }catch(e){note.textContent=e.message}
}
async function testService(level){
 if($('testService').disabled)return;
 const msg=$('testResult');msg.textContent='Checking PAIR broker and Strata proxy…';
 $('testService').disabled=$('level').disabled=true;
 try{
 const start=performance.now(),r=await request(level?{action:'log-level',level}:{action:'service'},9000);
 serviceInfo=r;$('level').value=r.level;$('coreVer').textContent='v'+r.version;
 $('serviceState').textContent=r.proxy.ready?'Running':'Starting';
 msg.textContent='Broker responded in '+Math.round(performance.now()-start)+' ms · '+(r.proxy.ready?'Strata proxy on port '+r.proxy.port:'Waiting for Strata proxy');
 $('versions').innerHTML=Object.entries(r.components).map(([k,v])=>'<div>'+esc(k)+'<span>v'+esc(v)+'</span></div>').join('');
 $('saveReport').disabled=false
 }catch(e){msg.textContent=e.message;$('serviceState').textContent='Unavailable';if(serviceInfo)$('level').value=serviceInfo.level}
 finally{$('testService').disabled=$('level').disabled=false}
}
$('level').onchange=e=>testService(e.target.value);$('testService').onclick=()=>testService();
$('saveReport').onclick=()=>{const a=document.createElement('a');a.href=URL.createObjectURL(new Blob([JSON.stringify({checkedAt:new Date(),service:serviceInfo,paired:$('paired').textContent},null,2)],{type:'application/json'}));a.download='pair-service.json';a.click();setTimeout(()=>URL.revokeObjectURL(a.href),1000)};
async function inviteDesktop(address,name=address){
 const r=await request({action:'invite',address},45000);
 const state=r?.state,reason=r?.reason;
 if(state==='paired'){
  note.textContent='Paired with '+name;body.textContent='Waiting for verified discovery.';update();return
 }
 if(state==='rejected'&&reason==='already-clustered'){
  note.textContent=name+' declined because it already belongs to a cluster. Check Settings → Cluster on both devices before changing membership.';return
 }
 if(state==='failed'){
  note.textContent='Pairing failed before a PIN was issued. '+(reason?reason+'. ':'')+'Check PAIR on '+address+' and TCP port 14321. See the pair-core log for the initial exchange error.';return
 }
 if(state&&state!=='pending'){
  note.textContent='Invitation '+state+' by '+name+(reason?' ('+reason+')':'')+'. No PIN issued.';return
 }
 if(typeof r?.pin!=='string'||!/^\d{6}$/.test(r.pin)){
  note.textContent='No valid PIN received from PAIR. Check cluster membership and the pair-core log before retrying.';return
 }
 note.textContent='Invitation pending · '+address;
 body.textContent='Accept the invitation on '+name+' and enter PIN '+r.pin+'.'
}
function addNode(){
 openPane('Add node');modal.classList.add('inviteBox');
 $('done').textContent='×';$('done').setAttribute('aria-label','Close');
 body.innerHTML='<form id=pairForm><label for=address>IP address</label><div><input id=address placeholder="192.168.1.100" required autocomplete=off list=nearby><datalist id=nearby></datalist><button id=invite class=primary disabled>Invite</button></div></form>';
 const field=$('address'),invite=$('invite');
 for(const n of lastNodes.filter(n=>n.identityVerification==='unverified'))$('nearby').append(new Option(n.name,n.ipAddress));
 field.oninput=()=>{
 const ip=field.value.trim(),oct=ip.split('.');
 const valid=oct.length===4&&oct.every(x=>/^([1-9][0-9]{0,2}|0)$/.test(x)&&Number(x)<=255);
 const known=lastNodes.find(n=>n.ipAddress===ip);
 invite.disabled=!valid||!!(known&&known.identityVerification!=='unverified');
 note.textContent=valid&&invite.disabled?'This address is already in the cluster.':''
 };
 $('pairForm').onsubmit=ev=>{
 ev.preventDefault();if(invite.disabled)return;
 const address=field.value.trim();
 run(()=>inviteDesktop(address))
 };
 field.focus()
}
$('add').onclick=addNode;$('prefs').onclick=preferences;
$('overview').querySelector('main').addEventListener('scroll',queueLines,{passive:true});
setInterval(()=>{if(!document.hidden&&signedIn&&!$('overview').hidden)lastNodes.forEach(syncEngines)},30000);

const collapsed=new Set(),expanded=new Set();
let lastJobs=[],plots=[];
function draw(canvas,series){
 const w=canvas.clientWidth,h=canvas.clientHeight;
 if(!w||!h)return;
 const d=Math.min(2,devicePixelRatio||1);
 canvas.width=w*d;canvas.height=h*d;
 const c=canvas.getContext('2d');c.scale(d,d);
 c.strokeStyle='#ffffff10';c.lineWidth=1;
 for(let i=1;i<4;i++){c.beginPath();c.moveTo(0,h*i/4);c.lineTo(w,h*i/4);c.stroke()}
 colors.forEach((color,j)=>{
 const gradient=c.createLinearGradient(0,0,0,h);gradient.addColorStop(0,color+'31');gradient.addColorStop(1,color+'02');
 c.strokeStyle=color;c.fillStyle=gradient;c.lineWidth=1.8;c.lineJoin='round';
 let start=null,x,y;
 function end(){if(start===null)return;c.stroke();c.lineTo(x,h);c.lineTo(start,h);c.closePath();c.fill();c.save();c.fillStyle=color;c.beginPath();c.arc(x,y,2.5,0,7);c.fill();c.restore();start=null}
 series.forEach((a,i)=>{if(a[j]==null){end();return}
 x=w-4-(series.length-1-i)*(w-8)/Math.max(10,series.length-1);y=4+(h-8)*(1-Math.min(100,Math.max(0,a[j]))/100);
 if(start===null){c.beginPath();c.moveTo(x,y);start=x}else c.lineTo(x,y)});
 end()
 })
}
function redraw(){document.querySelectorAll('canvas').forEach((c,i)=>draw(c,plots[i]))}
window.addEventListener('resize',redraw);
let workerCards=new Map(),visibleJobs=[],hoverJob=-1,animationFrame=0;
const jobActive=j=>['running','queued','pending','started','streaming'].includes(j.state);
const groups=['Active','Completed','Failed','Cancelled'];
function groupOf(j){return jobActive(j)?'Active':j.state==='completed'?'Completed':['cancelled','canceled'].includes(j.state)?'Cancelled':'Failed'}
const jobFilter=$('jobFilter'),choices=$('choices');
const enabledGroups=new Set((Array.isArray(prefs.filters)?prefs.filters:groups).filter(s=>groups.includes(s)));
choices.innerHTML=groups.map((s,i)=>'<label><input type=checkbox value="'+s+'" '+(enabledGroups.has(s)?'checked':'')+'><span>'+s+'</span><small id=num'+i+'></small></label>').join('');
function filterMenu(open,focus=false){
 choices.hidden=!open;jobFilter.setAttribute('aria-expanded',String(open));
 if(open&&focus)choices.querySelector('input').focus()
}
jobFilter.onclick=e=>filterMenu(choices.hidden,e.detail===0);
document.addEventListener('pointerdown',e=>{if(!e.target.closest('.jobPicker'))filterMenu(false)});
document.addEventListener('focusin',e=>{if(!e.target.closest('.jobPicker'))filterMenu(false)});
document.addEventListener('keydown',e=>{
 if(!choices.hidden&&e.key==='Escape'){filterMenu(false);jobFilter.focus()}
 if(!choices.hidden&&['ArrowUp','ArrowDown'].includes(e.key)){
  const inputs=[...choices.querySelectorAll('input')];e.preventDefault();inputs[(inputs.indexOf(document.activeElement)+(e.key==='ArrowUp'?3:1))%4].focus()
 }
});
choices.onchange=e=>{
 const cb=e.target;if(cb.checked)enabledGroups.add(cb.value);else enabledGroups.delete(cb.value);
 prefs.filters=[...enabledGroups];savePrefs();$('jobs').scrollTop=0;showJobs()
};
function countGroups(){
 const totals=[0,0,0,0];
 for(const j of lastJobs)totals[groups.indexOf(groupOf(j))]++;
 totals.forEach((v,i)=>$('num'+i).textContent='('+v+')');
 jobFilter.classList.toggle('partial',enabledGroups.size<4)
}
function showJobs(){
 countGroups();recordJobs();
 visibleJobs=lastJobs.filter(j=>enabledGroups.has(groupOf(j))).sort((a,b)=>Number(jobActive(b))-Number(jobActive(a)));
 const markup=visibleJobs.map(jobCard).join('')||'<div class=empty>'+(enabledGroups.size?'No jobs to show':'Select a job state to display')+'</div>';
 if($('jobs')._markup!==markup){
  $('jobs').innerHTML=markup;$('jobs')._markup=markup;hoverJob=-1;
  $('jobs').querySelectorAll('.job').forEach((el,i)=>{
   const cancel=el.querySelector('.cancelJob'),job=visibleJobs[i];
   if(cancel)cancel.onclick=async()=>{
    if(!confirm('Cancel this request for '+job.model+'?'))return;
    cancel.disabled=true;
    try{await request({action:'cancel-job',node:job.id,confirm:job.id},8000);await update()}
    catch(err){cardNotice(err.message);cancel.disabled=false}
   };
   el.onmouseenter=el.onfocus=()=>{hoverJob=i;queueLines()};
   el.onmouseleave=el.onblur=()=>{hoverJob=-1;queueLines()};
  })
 }
 queueLines();
}
function queueLines(){cancelAnimationFrame(animationFrame);animationFrame=requestAnimationFrame(drawLines)}
function drawLines(){
 const svg=$('routes'),box=svg.getBoundingClientRect();
 if($('overview').hidden){svg.replaceChildren();svg._markup='';return}
 const jobs=$('jobs').getBoundingClientRect(),all=$('jobs').querySelectorAll('.job');
 for(const a of new Set(workerCards.values())){
 a.classList.remove('routeLit');
 const keys=[...workerCards.entries()].filter(([k,el])=>el===a).map(([k])=>k);
 a.classList.toggle('receiving',lastJobs.some(j=>jobActive(j)&&keys.includes(j.scheduledOn)));
 a.classList.toggle('arrival',keys.some(k=>arrivals.get(k)>Date.now()))
 }
 if(!box.width){svg.replaceChildren();svg._markup='';return}
 let html='',recent=0;
 all.forEach((el,i)=>{
 const j=visibleJobs[i],node=workerCards.get(j.scheduledOn),hover=i===hoverJob;
 if(!node)return;
 const rect=el.getBoundingClientRect();
 if(rect.top+13<jobs.top||rect.top+13>jobs.bottom)return;
 if(!jobActive(j)&&!hover&&(!prefs.past||recent++>=3))return;
 const end=node.querySelector('.device').getBoundingClientRect();if(end.bottom<box.top||end.top>box.bottom)return;
 const x=rect.right-box.left,y=rect.top+14-box.top,b=node.getBoundingClientRect().left-box.left,t=end.top+end.height/2-box.top,mid=(x+b)/2;
 if(b<=x)return;
 const path='M '+x+' '+y+' C '+mid+' '+y+' '+mid+' '+t+' '+b+' '+t;
 const color=j.state==='failed'?'#fa957b':j.state==='queued'?'#d6af70':'#52adff';
 if(hover||j.state==='running')node.classList.add('routeLit');
 html+='<g opacity="'+(hoverJob>=0&&!hover ? 0.2 : 1)+'"><path class="wire '+(hover||jobActive(j)?'busy':'')+'" d="'+path+'" style="stroke:'+color+'"/><circle cx="'+x+'" cy="'+y+'" r="2.5" fill="'+color+'"/><circle cx="'+b+'" cy="'+t+'" r="3" fill="'+color+'"/>';
 if(j.state==='running'&&!prefs.still)html+='<path class="pulse" d="'+path+'" pathLength="100" style="animation-delay:-'+(i%5)*.31+'s"/>';
 html+='</g>'
 });
 if(svg._markup!==html){svg.innerHTML=html;svg._markup=html}
}
$('jobs').addEventListener('scroll',queueLines,{passive:true});
window.addEventListener('resize',queueLines);
new ResizeObserver(queueLines).observe($('overview'));

const resumeRequests=new Map();
const updateRequests=new Map();
async function updateDesktop(n,btn){
 const target=btn.dataset.version;
 if(!confirm('Update PAIR on '+n.name+' to v'+target+'? PAIR will download and verify the release, wait for active requests to finish, then restart on that PC.'))return;
 btn.disabled=true;btn.textContent='Requesting…';
 updateRequests.set(n.hostUuid,{target,until:Date.now()+26000});
 try{await request({action:'desktop-update',node:n.hostUuid,confirm:n.hostUuid,mode:target},8000);cardNotice('Update requested for '+n.name)}
 catch(e){updateRequests.delete(n.hostUuid);btn.disabled=false;btn.textContent='Update';cardNotice(e.message)}
}
function pairVersionBadge(data,n){
 const local=n.identityVerification==='local',target=local?data.version:(data.desktopVersion||data.version);
 const value=local?target:n.identityVerification==='pinned'?data.basalt?.[n.hostUuid]?.PairVersion:null;
 const valid=v=>typeof v==='string'&&/^[0-9]{1,6}\.[0-9]{1,6}\.[0-9]{1,6}$/.test(v);
 if(!valid(value))return '<span class="pairVersion unknown" title="No recent version report. Desktop reporting starts with PAIR 2.6.3.">PAIR unknown</span>';
 const cmp=(a,b)=>{const x=a.split('.').map(Number),y=b.split('.').map(Number);return x[0]-y[0]||x[1]-y[1]||x[2]-y[2]};
 const peer=local?null:data.basalt?.[n.hostUuid];
 const latest=valid(peer?.LatestVersion)&&cmp(peer.LatestVersion,value)>0?peer.LatestVersion:valid(target)&&cmp(target,value)>0?target:null;
 const phase=peer?.UpdatePhase;
 const states={checking:'Checking…',downloading:'Downloading…',waiting:'Waiting for jobs',installing:'Restarting…',failed:'Update failed',busy:'Updater busy',changed:'Release changed',timeout:'Update timed out'};
 const label=local?'Icarus gateway':latest?'Available target v'+latest:!valid(target)?'Desktop version':cmp(value,target)>0?'Newer than desktop target '+target:'Matches desktop target '+target;
 const badge='<span class="pairVersion" title="'+esc(label)+'">v'+esc(value)+'</span>';
 if(local)return badge;
 const queued=updateRequests.get(n.hostUuid);
 if(queued&&(queued.until<Date.now()||value===queued.target||phase!=='idle'))updateRequests.delete(n.hostUuid);
 if(updateRequests.has(n.hostUuid))return badge+'<span class="pairVersion">Queued…</span>';
 if(['checking','downloading','waiting','installing'].includes(phase))return badge+'<span class="pairVersion">'+states[phase]+'</span>';
 const failure=Object.hasOwn(states,phase)?'<span class="pairVersion behind" title="Check Settings → Service on the desktop">'+states[phase]+'</span>':'';
 if(!latest)return badge+failure;
 if(!peer?.UpdateSession||n.offline)return badge+failure+'<span class="pairVersion behind" title="Remote updates require PAIR 2.6.4 or later. Use Settings → Service on that PC.">Update locally</span>';
 const disabled=['benchmark','starting'].includes(peer.State);
 return badge+failure+'<button type="button" class="desktopUpdate" data-version="'+latest+'" title="Update PAIR to v'+latest+'" '+(disabled?'disabled':'')+'>Update</button>';
}
function speedLine(data,n){
 const v=data.basalt?.[n.hostUuid]?.State==="ready"?data.workerSpeeds?.[n.hostUuid+"#basalt"]:(data.workerSpeeds?.[n.hostUuid]||data.workerSpeeds?.[n.id]);
 const fmt=x=>Number.isFinite(x)&&x>0?x.toFixed(1):'—';
 const suffix=data.basalt?.[n.hostUuid]?.State==='ready'?'#basalt':'';
 const result=data.workerResults?.[n.hostUuid+suffix]||data.workerResults?.[n.id+suffix];
 const last=result&&result.status!=='Completed'?'<small class="routeResult" title="Last result · '+esc(new Date(result.at*1000).toLocaleTimeString())+'">'+esc(result.status+(result.worker?' '+workerTitle(result.worker):''))+'</small>':'';
 return '<div class="nodeRates" title="Icarus · last '+(v?.n||0)+' timed requests since gateway start · '+(v?.p||0)+' prefill and '+(v?.d||0)+' decode samples"><span>Avg prefill <b>'+fmt(v?.prefill)+'</b></span><span>Avg decode <b>'+fmt(v?.decode)+'</b></span> tok/s'+last+'</div>'
}
function resumeButton(data,n){
 const v=data.workerPauses?.[n.hostUuid],session=v?.progress?.session;
 if(n.identityVerification!=='pinned'||v?.state!=='paused'||!session||v.age>25)return '';
 const q=resumeRequests.get(n.hostUuid);
 const pending=q?.session===session&&Date.now()<q.until;
 return '<button class="resumeNow" data-session="'+esc(session)+'" '+(pending?'disabled':'')+'>'+(pending?'Resume requested…':'Resume now')+'</button>'
}
async function resumeWorker(n,btn){
 const session=btn.dataset.session;
 btn.disabled=true;btn.textContent='Requesting…';
 resumeRequests.set(n.hostUuid,{session,until:Date.now()+18000});
 try{await request({action:'resume',node:n.hostUuid,confirm:session},8000);btn.textContent='Resume requested…'}
 catch(e){resumeRequests.delete(n.hostUuid);btn.disabled=false;btn.textContent='Resume now';alert(e.message)}
}
function pauseLabel(state){
 if(!state)return '';
 if(state.state==='resuming')return 'Resuming';
 const why=state.reason==='gpu'?'GPU in use':state.reason==='pc'?'PC in use':'Waiting for idle';
 return (state.state==='draining'?'Draining':'Paused')+' · '+why
}
function pauseClock(n){return Math.floor(n/60)+':'+String(n%60).padStart(2,'0')}
function countdownView(v,age){
 const p=v.progress;
 if(!p||v.state!=='paused')return {label:pauseLabel(v)};
 if(age>25)return {label:'Paused · awaiting update'};
 if(p.mode==='manual')return {label:'Paused · manual'};
 if(p.mode==='unknown')return {label:'Paused · readings unavailable'};
 if(p.mode==='checking')return {label:'Paused · checking GPU'};
 if(p.mode==='busy')return {label:'Paused · '+p.trigger+' active'};
 if(p.mode!=='idle'||!(p.total>0))return {label:pauseLabel(v)};
 const left=Math.max(0,p.remaining-Math.floor(age)),elapsed=p.total-left;
 return {label:left?'Resume in '+pauseClock(left):'Waiting for worker',timer:pauseClock(elapsed)+' / '+pauseClock(p.total),percent:Math.round(100*elapsed/p.total)};
}
function pauseBadge(data,id){
 const v=data?.workerPauses?.[id];
 if(!v)return '';
 const p=v.progress;
 if(!p)return '<span class="workerPause">'+esc(pauseLabel(v))+'</span>';
 const age=Math.max(0,(v.age||0)+(performance.now()-(data.receivedAt??performance.now()))/1000);
 const view=countdownView(v,age);
 const detail=[];
 if(p.limit)detail.push('GPU '+(p.gpu>=0?p.gpu+'%':'—')+' / '+p.limit+'%');
 if(p.threshold)detail.push('VRAM '+(p.mib>=0?p.mib:'—')+' / '+p.threshold+' MiB');
 if(p.trigger!=='none')detail.push('Last reset · '+p.trigger);
 return '<span class="workerPause livePause '+(v.state==='resuming'?'waking':'')+'" data-worker-id="'+esc(id)+'"><b>'+esc(view.label)+'</b>'+
 (view.timer?'<progress max="100" value="'+view.percent+'" aria-label="Idle time"></progress><span>'+view.timer+'</span>':'')+
 '<small>'+esc(age>25?'Waiting for fresh readings':detail.join(' · '))+'</small></span>'
}
setInterval(()=>{
 if(document.hidden||!lastSnapshot)return;
 for(const badge of document.querySelectorAll('#nodes .livePause')){
 const id=badge.dataset.workerId,v=lastSnapshot.workerPauses?.[id];
 if(!v)continue;
 const view=countdownView(v,(v.age||0)+(performance.now()-lastSnapshot.receivedAt)/1000);
 badge.querySelector('b').textContent=view.label;
 const bar=badge.querySelector('progress');
 if(bar&&view.timer){bar.value=view.percent;bar.nextElementSibling.textContent=view.timer}
 if(!view.timer&&bar){bar.nextElementSibling.remove();bar.remove()}
 if(view.label.includes('awaiting update'))badge.querySelector('small').textContent='Waiting for fresh readings'
 }
},1000);
// Only group for display. Never use a discovery claim to promote, modify or
// remove a trusted identity. Look at the whole snapshot so order cannot matter.
function cardNodes(records){
 const trusted=records.filter(n=>['local','pinned'].includes(n.identityVerification));
 return records.filter(n=>{
 if(n.identityVerification!=='unverified'||!n.ipAddress)return true;
 const same=trusted.filter(t=>t.ipAddress===n.ipAddress);
 if(same.length!==1)return true;
 const t=same[0];
 if(t.hostUuid&&n.hostUuid)return t.hostUuid!==n.hostUuid;
 return !n.name||!t.name||n.name.trim().toLowerCase()!==t.name.trim().toLowerCase()
 })
}
function cardCapabilities(data,n,peer){
 if(n.identityVerification!=='pinned'||!n.hostUuid)return '';
 if(peer?.Caps?.length)return capabilityRows(peer,n.hostUuid);
 const last=data.previousCaps?.[n.hostUuid];
 if(!Array.isArray(last))return '';
 const Caps=last.filter(c=>{
  if(c.Engine==='basalt'&&peer?.Model)return c.Model===peer.Model;
  const loaded=n.loadedByEngine?.[c.Engine];
  return !loaded?.length||loaded.includes(c.Model)
 });
 return capabilityRows({Caps,previous:true},n.hostUuid)
}
function capabilityRows(peer,worker=''){
 const explain={
 Video:'Understands video clips in a prompt. Image support alone does not confirm this.',
 Vision:'Understands images sent with a prompt, such as photos and screenshots.',
 Tools:'Can request a function call. Your app decides whether to run it.',
 Thinking:'Supports a reasoning step before generating the answer.',
 JSON:'Can format its answer to match a JSON schema supplied by your app.',
 Audio:'Can process audio sent with a prompt, such as a voice recording.'
 };
 const meaning={
 advertised:'The model advertises this capability. The running engine has not confirmed it.',
 unsupported:'Unavailable on this model.',
 unconfirmed:'The latest test did not confirm this feature. Retry when idle.',
 enabled:'The worker reports this feature is on.',
 disabled:'This feature is off for this model. PAIR skips it for requests that need it.',
 unknown:'The worker hasn’t confirmed support.'
 };
 if(!peer||!Array.isArray(peer.Caps))return '';
 const kinds=[
 ['Vision','Vision','M2 12Q12 -2 22 12Q12 26 2 12Z M15 12a3 3 0 1 1-6 0a3 3 0 1 1 6 0'],
 ['Tools','Tools','M14 4a6 6 0 0 0-6 8L3 17a3 3 0 0 0 4 4l5-6a6 6 0 0 0 8-6l-4 3-4-4 3-4Z'],
 ['Thinking','Thinking','M9 18v-2a7 7 0 1 1 6 0v2zM10 21h4'],
 ['Video','Video','M2 6h13v12H2z M15 10l7-4v12l-7-4Z'],
 ['JSON','JSON schema','M9 3H7v7l-3 2 3 2v7h2M15 3h2v7l3 2-3 2v7h-2'],
 ['Audio','Audio input','M3 10v4m4-8v12m5-16v20m5-16v12m4-8v4']
 ];
 if(!peer.Caps.length)return '';
 const pending=capabilityRows.pending??=new Map();
 const job=pending.get(worker)
 if(job&&(job.until<Date.now()||job.id&&(job.id===peer.ProbeID||job.key==='Series'&&peer.ProbeID?.split(':')[2]===job.id.split(':')[2])))pending.delete(worker)
 const wait=pending.get(worker),busy=peer.Probe==='testing'||!!wait;
 return peer.Caps.map((c,index)=>{
 const label=c.Engine+' · '+c.Model;
 const eligible=[];
 const details=kinds.filter(([k])=>k!=="Audio"||c.Audio===1||c.Audio===-1).map(([key,title,path])=>{
 const bit={Vision:1,Tools:2,Thinking:4,Video:8,JSON:16,Audio:32}[key];
 const status=c[key]===-1?'disabled':c.Failed&bit?'unconfirmed':c[key]===1?'enabled':c.Unsupported&bit?'unsupported':c.Advertised&bit?'advertised':'unknown';
 const available=!!peer.Probe&&c.Testable&&c[key]!==-1&&!(c.Unsupported&bit);
 if(available)eligible.push(key);
 const selected=!peer.previous&&(wait?wait.engine===c.Engine&&wait.model===c.Model&&(wait.key==='Series'?eligible[0]===key:wait.key===key):peer.ProbeID?.startsWith(index+':'+key+':'));
 const result=selected?(wait?'Waiting for idle worker':({testing:'Testing',done:'Passed',incomplete:'Inconclusive',busy:'Interrupted'})[peer.Probe]):'';
 const hint=peer.previous?' Last reported on this worker. Waiting for live model data before testing.':!available?(c.Testable===undefined?' Update this worker to 2.8.3 to test.':' Testing is unavailable for this feature.'):busy?' Wait for the current check to finish.':' Click to test '+title+' only on this model.';
 const heading=title+' · '+(result||status),description=explain[key]+' '+(status==='enabled'&&c.Passed&bit?'Verified by a local test on this worker.':meaning[status])+(key==='Tools'&&!c.Tools&&!(c.Unsupported&bit)&&['strata','basalt'].includes(c.Engine)?' Eligible as a fallback when no confirmed tool worker is free.':'')+(status==='unconfirmed'&&c[key]===1?' The engine still reports this feature as enabled.':'')+(c.Saved&bit?' Saved on this PC until the model or relevant settings change.':(c.Series||peer.PairVersion==='2.8.4'||peer.PairVersion==='2.8.5'||peer.PairVersion==='2.8.6')&&((c.Passed|c.Failed)&bit)?' Result kept in memory only.':'')+hint;
 const id=esc(JSON.stringify([worker,c.Engine,c.Model,key]));
 const tag=available?'button':'span';
 const attrs=available?'type="button" aria-busy="'+!!(selected&&busy)+'" aria-disabled="'+busy+'"':'role="img"';
 return '<'+tag+' class="ability '+status+(selected&&busy?' checking':'')+'" tabindex="0" '+attrs+' data-cap-id="'+id+'" data-heading="'+esc(heading)+'" data-help="'+esc(description)+'" aria-label="'+esc(heading+'. '+description+' '+label)+'">'+icon(path)+'</'+tag+'>'
 }).join('');
 const all=c.Series&&eligible.length?'<button type="button" class="ability capAll" aria-disabled="'+busy+'" data-cap-id="'+esc(JSON.stringify([worker,c.Engine,c.Model,'Series']))+'" data-heading="Test all" data-help="Test available features on this model from left to right, one at a time. Disabled features are skipped." aria-label="Test all available capabilities on '+esc(label)+'">T</button>':'';
 const formatContext=n=>Number.isInteger(n)&&n>0?(n%1024===0?n/1024+'K':n.toLocaleString()):'Unknown';
 const context=formatContext(c.Context);
 const contextHelp='Configured context · '+context+(c.NativeContext?' · Native maximum · '+formatContext(c.NativeContext):'')+'. Includes the prompt, chat history and reply.';
 return '<div class=capLine>'+(peer.previous?'<span class=previous title="Last reported capabilities. Current model availability is unconfirmed.">Last known</span>':'')+'<span class=capModel title="'+esc(label)+'">'+esc(label)+'</span><span class=capSet>'+details+all+'</span><span class=capLimit title="'+esc(contextHelp)+'">'+esc(context)+' ctx</span><span class=capLimit title="Concurrent slots · How many requests PAIR can send to this model at the same time.">'+esc(c.Slots)+' slot'+(c.Slots===1?'':'s')+'</span>'+'</div>'
 }).join('')
}

function bindCapabilityHelp(root){
 const tip=document.createElement('div'),heading=document.createElement('strong'),body=document.createElement('div');
 tip.className='capHelp';tip.hidden=true;tip.setAttribute('role','tooltip');
 tip.append(heading,body);document.body.append(tip);
 let current=null,dismissed=null;
 function show(target){
   current=target;
   if(!target||target.dataset.capId===dismissed){tip.hidden=true;return}
   dismissed=null;
   heading.textContent=target.dataset.heading;
   heading.className=target.classList.contains('enabled')?'enabled':'';
   body.textContent=target.dataset.help;
   tip.hidden=false;
   const r=target.getBoundingClientRect(),w=tip.offsetWidth,h=tip.offsetHeight;
   const left=Math.min(document.documentElement.clientWidth-w-8,r.left+(r.width-w)/2);
   const top=r.top>=h+9?r.top-h-8:Math.min(r.bottom+8,innerHeight-h-8);
   tip.style.left=Math.max(8,left)+'px';tip.style.top=Math.max(8,top)+'px';
 }
 const badge=el=>el?.closest?.('[data-cap-id]');
 root.addEventListener('click',async e=>{
   const btn=badge(e.target);
   if(!btn||btn.tagName!=='BUTTON')return;
   e.stopPropagation();
   const [worker,engine,model,key]=JSON.parse(btn.dataset.capId);
   const pending=capabilityRows.pending;
   if(btn.getAttribute('aria-disabled')==='true'||pending.has(worker))return;
   const job={engine,model,key,until:Date.now()+30000};
   pending.set(worker,job);
   const active=key==='Series'?btn.closest('.capSet').querySelector('button.ability:not(.capAll)'):btn;
   active.classList.add('checking');active.setAttribute('aria-busy','true');
   try{
    const reply=await request({action:'test-capability',node:worker,confirm:worker,engine,model,mode:key},8000);
    job.id=reply.id;
   }catch(err){
    if(pending.get(worker)===job)pending.delete(worker);
    active.classList.remove('checking');active.removeAttribute('aria-busy');cardNotice(err.message)
   }
 });
 function sync(){
   const target=root.querySelector('.ability:hover')||badge(document.activeElement);
   if(!target)dismissed=null;
   show(target)
 }
 root.addEventListener('pointerover',e=>{const b=badge(e.target);if(b)show(b)});
 root.addEventListener('pointerout',e=>{if(badge(e.target)&&badge(e.target)!==badge(e.relatedTarget))sync()});
 root.addEventListener('focusin',e=>{const b=badge(e.target);if(b)show(b)});
 root.addEventListener('focusout',()=>queueMicrotask(sync));
 document.addEventListener('keydown',e=>{if(e.key==='Escape'&&current){dismissed=current.dataset.capId;tip.hidden=true}});
 window.addEventListener('resize',sync);
 window.addEventListener('scroll',sync,true);
 return function afterRefresh(key){
   if(key)Array.from(root.querySelectorAll('.ability')).find(el=>el.dataset.capId===key)?.focus({preventScroll:true});
   sync();requestAnimationFrameSafe()
 }
 function requestAnimationFrameSafe(){if(window.requestAnimationFrame)window.requestAnimationFrame(sync)}
}

function render(data){
 plots=[];
 const nodes=cardNodes(data.nodes||[]),members=data.members||[],jobs=data.jobs||[],targets=[...(data.targets||[])];
 for(const [id,b] of Object.entries(data.basalt||{}))if(b.State==='ready'&&b.Model)targets.push({id,host:'Basalt',models:[b.Model]});
 const priorities=new Map(priorityRows(cardPolicy||{},nodes,data).map((r,i)=>[r.id,i]));
 const rank=n=>n.identityVerification==='pinned'?(priorities.get(n.hostUuid)??9999):10000;
 if(cardPolicy)nodes.sort((a,b)=>rank(a)-rank(b));
 const verified=new Set(),keep=new Set();names.clear();
 for(const n of nodes)if(['local','pinned'].includes(n.identityVerification)){
 if(n.hostUuid)verified.add(n.hostUuid);
 for(const id of [n.hostUuid,n.id])if(id)names.set(id,n.name)
 }
 data.receivedAt??=performance.now();lastSnapshot=data;lastNodes=nodes;const missing=members.filter(m=>!verified.has(m.nodeUuid));
 $('count').textContent=nodes.length+missing.length;
 $('paired').textContent=nodes.filter(n=>n.identityVerification==='pinned').length+' paired';
 $('status').textContent=data.ready?'Gateway ready':'Gateway starting';
 $('led').style.background=data.ready?'var(--green)':'#ffd28a';
 $('stamp').textContent='Updated '+new Date().toLocaleTimeString();
 const unavailable=['nodes','targets','jobs','members'].filter(k=>!data[k]);
 $('message').textContent=unavailable.length?'Unavailable: '+unavailable.join(', '):'';
 workerCards.clear();const ids=[];management=data.management;
 const tmp=document.createElement('template');tmp.innerHTML=nodes.map(n=>{
 const info=n.info||{},cpu=info.cpu,ram=info.memory,valid=info.telemetryValid&&info.msSince<=30000;
 const local=n.identityVerification==='local',badge=local?'Local':n.identityVerification==='pinned'?'Paired':'Unverified';
 const id=JSON.stringify([n.identityVerification,n.discoveryRecordId||n.hostUuid||n.ipAddress]);ids.push(id);
 if(!expanded.has(id)){
 const pick=prefs.charts?.[id]??(prefs.all||nodeIsActive(n,jobs)||!!n.loadedByEngine?.strata?.length);
 if(!pick)collapsed.add(id);expanded.add(id)
 }
 const models=n.modelsByEngine||{},loaded=n.loadedByEngine||{};
 const gpu=info.GPUs?.map(g=>g.name).join(' / ')||(local?'Routing gateway':'');
 let html='<article class="'+(local?'local':'remote')+'"><div class="row identity">'+radial(info)+'<div class=info><div class=row><strong class=name>'+esc(n.name||n.ipAddress)+'</strong><span class="badge '+(badge==='Unverified'?'':'ok')+'">'+badge+'</span>'+pairVersionBadge(data,n)+(n.identityVerification==='pinned'?pauseBadge(data,n.hostUuid):'')+'<span class=ip>'+esc(n.ipAddress)+'</span>'+(gpu?'<span class=gpu>'+esc(gpu)+'</span>':'')+'</div><div class=engines>';
 const labels={ollama:'Ollama',lmstudio:'LM Studio',llamacpp:'llama.cpp',strata:'Strata'};
 let count=0;
 for(const e of new Set([...Object.keys(labels),...Object.keys(models),...Object.keys(loaded)])){
 if(e==='basalt')continue;
 const active=loaded[e]?.length>0,available=models[e]?.length>0,label=esc(Object.hasOwn(labels,e)?labels[e]:e);
 if(n.identityVerification==='pinned'&&e==='strata'&&['starting','ready','benchmark'].includes(data.basalt?.[n.hostUuid]?.State))html+='<span class="engine off" title="Stop Basalt first">Strata</span>';else html+=engineButton(n,e,label,active,available);
 count+=new Set([...(models[e]||[]),...(loaded[e]||[])]).size;
 }
 const bs=n.identityVerification==='pinned'&&data.basalt?.[n.hostUuid];
 if(bs&&bs.State!=='unsupported'){
 const ready=bs.State==='ready',allow=n.identityVerification==='pinned'&&bs.Remote&&['ready','off'].includes(bs.State)&&!data.workerPauses?.[n.hostUuid];
 const hint=!bs.Remote?'Set up Basalt on this worker’s local node card':bs.Model||bs.State;
 html+='<button class="engine bsToggle '+(ready?'on':'off')+'" '+(allow?'':'disabled')+' title="'+esc(hint)+'" aria-label="Basalt · '+esc(bs.State)+'"><i class=switch></i>Basalt'+(['ready','off'].includes(bs.State)?'':' · '+esc(bs.State))+'</button>'
 }
 html+=(count?'<button class=inventory title="Model inventory" aria-label="Model inventory">'+stack+count+'</button>':'')+resumeButton(data,n)+'</div>'+(n.identityVerification==='pinned'?cardCapabilities(data,n,bs)+speedLine(data,n):'')+'</div><div class=controls><button class=icon aria-label="Toggle performance charts" aria-expanded="'+!collapsed.has(id)+'" title="Toggle performance charts">'+icon('M4 19v-5M10 19V5M16 19V9M22 19V3')+'</button><button class=manage title="Settings" aria-label="Settings for '+esc(n.name)+'">'+gear+'</button></div></div><div class=charts '+(collapsed.has(id)?'hidden':'')+'>';
 if(!cpu&&!ram&&!info.GPUs?.length)html+='<p class=muted>Waiting for hardware data</p>';
 else for(const [index,g] of (info.GPUs?.length?info.GPUs:[null]).entries()){
 const key=id+index;
 const values=[...gpuReadings(g,valid),cpu&&info.msSince<=30000?cpu.utilization_percent||0:null,ram?.total_bytes&&info.msSince<=30000?100*(ram.used_bytes||0)/ram.total_bytes:null];
 const series=(hist.get(key)||[]).concat([values]).slice(-60);hist.set(key,series);keep.add(key);plots.push(series);
 const gb=v=>((v||0)/1073741824).toFixed(1);
 html+='<div class=chart><div class=plot><canvas aria-label="Recent utilization from 0 to 100 percent"></canvas><span class=scale>100%</span></div><div class=legend>';
 ['Usage','VRAM','CPU','Memory'].forEach((label,j)=>{
 if(j<2&&!g)return;
 if(j===0||j===2){const title=esc(j===0?g.name:cpu?.name||'System');html+='<div class=label title="'+title+'">'+title+'</div>'}
 let value=values[j]==null?'—':j===1?gb(g.vram_used_bytes)+' / '+gb(g.vram_bytes)+' GiB':j===3?gb(ram.used_bytes)+' / '+gb(ram.total_bytes)+' GiB':values[j]+'%';
 html+='<div class=metric><i class=dot style="background:'+colors[j]+'"></i>'+label+'<b>'+value+'</b></div>'});
 html+='</div></div>'+(info.msSince>30000?'<small class=warn>Stale hardware sample</small>':g&&!valid?'<small>GPU readings unavailable</small>':'');
 }
 return html+'</div></article>'
 }).join('')+missing.map(m=>'<article><strong>'+esc(m.name)+'</strong> '+pairVersionBadge(data,{hostUuid:m.nodeUuid,identityVerification:'pinned',offline:true})+' '+pauseBadge(data,m.nodeUuid)+' <small>'+esc(m.ipAddress)+' · '+esc(m.state)+' · No verified discovery match</small></article>').join('')||'<article>No nodes reported yet.</article>';
 const focusKey=document.activeElement?.dataset?.capId;
 const root=$('nodes'),idx=panel?nodes.findIndex(n=>n.identityVerification===panel.verification&&n.hostUuid===panel.node):-1;
 if(idx<0){closePanel();root.replaceChildren(tmp.content)}
 else{
 const old=panel.parentNode,items=Array.from(tmp.content.children),fresh=items[idx];
 for(const item of Array.from(root.children))if(item!==old)item.remove();
 old.querySelector('.identity').replaceWith(fresh.querySelector('.identity'));
 old.querySelector('.charts').replaceWith(fresh.querySelector('.charts'));
 old.querySelector('.manage').setAttribute('aria-expanded','true');old.querySelector('.icon').setAttribute('aria-expanded','false');
 syncBasalt(nodes[idx],panel);
 old.before(...items.slice(0,idx));old.after(...items.slice(idx+1))
 }
 refreshCapabilityHelp(focusKey);
 document.querySelectorAll('article .icon').forEach((button,i)=>{
 const a=button.closest('article'),details=a.querySelector('details'),charts=a.querySelector('.charts'),id=ids[i];
 const n=nodes[i];
 bindCard(a,n,priorities);
 const bsBtn=a.querySelector('.bsToggle');
 if(bsBtn)bsBtn.onclick=async()=>{
 const mode=data.basalt[n.hostUuid].State==='ready'?'stop':'start';
 bsBtn.disabled=true;
 try{await request({action:'basalt',node:n.hostUuid,confirm:n.hostUuid,mode},6000);cardNotice('Basalt '+mode+' requested · check worker status')}catch(e){cardNotice(e.message)}
 };
 const update=a.querySelector('.desktopUpdate');
 if(update)update.onclick=e=>{e.stopPropagation();updateDesktop(n,update)};
 const resume=a.querySelector('.resumeNow');
 if(resume)resume.onclick=e=>{e.stopPropagation();resumeWorker(n,resume)};
 if(['local','pinned'].includes(n.identityVerification)){
 for(const key of [n.id,n.hostUuid])if(key)workerCards.set(key,a);
 }
 button.onclick=()=>{if(a.classList.contains("editing")){if(panel.busy||panel.dirty&&!confirm("Discard unsaved settings?"))return;closePanel();charts.hidden=true}queueLines();charts.hidden=!charts.hidden;button.setAttribute('aria-expanded',String(!charts.hidden));prefs.charts??={};prefs.charts[id]=!charts.hidden;savePrefs();if(charts.hidden)collapsed.add(id);else{collapsed.delete(id);redraw()}};
 const inv=a.querySelector('.inventory'),btn=a.querySelector('.manage');
 if(inv)inv.onclick=()=>inventory(nodes[i]);
 if(btn)btn.onclick=()=>n.identityVerification==='local'?gatewayPanel(n):settings(n);
 a.querySelectorAll('button.engine[data-engine]').forEach(b=>b.onclick=()=>quickControl(n,b.dataset.engine));
 if(!engineCache.has(n.hostUuid)&&n.identityVerification==='pinned')syncEngines(n);
 });
 for(const k of hist.keys())if(!keep.has(k))hist.delete(k);
 redraw();
 $('targets').innerHTML='<p>OpenAI-compatible base URL</p><code>'+esc(location.origin)+'/v1</code><hr><strong>Strata and Basalt inventory</strong>'+(targets.map(t=>'<p>'+esc(names.get(t.id)||t.host||t.ip||t.id)+'<br><small>'+(list(t.models)||'No models advertised')+'</small></p>').join('')||'<p>No targets reported</p>');
 lastJobs=jobs.sort((a,b)=>b.createdAt-a.createdAt);showJobs();updateChatData(nodes,targets);clusterView();
}
async function update(){
 if(!signedIn||busy||dragCard||cardSaving)return;
 busy=true;$('refresh').disabled=true;
 try{
 const r=await fetch('/pair-ui/overview',{headers:{'X-Pair-WebUI':'1'},redirect:'error',signal:AbortSignal.timeout(9000)});
 if(r.status===401){
  signedIn=false;
  if($('login').hidden)location.reload();
  return
 }
 if(!r.ok)throw Error('Gateway returned '+r.status);
 const data=await r.json();
 const epoch=cardEpoch;
 const cfg=await request({action:'routing'},4000).catch(()=>null);
 if(dragCard||cardSaving||epoch!==cardEpoch)return;
 cardPolicy=cfg;
 $('login').hidden=true;$('panel').hidden=$('lock').hidden=false;render(data)
 }catch(e){$('message').textContent='Refresh failed. '+e.message;$('status').textContent='Disconnected';$("led").style.background='#ffd28a';if(!$('login').hidden)signedIn=false}
 finally{busy=false;$('refresh').disabled=false}
}
async function account(action,body){
 const reply=await fetch('/pair-ui/'+action,{method:'POST',headers:{'Content-Type':'application/json','X-Pair-WebUI':'1'},body:JSON.stringify(body),redirect:'error',signal:AbortSignal.timeout(12000)});
 if(!reply.ok){
  const data=await reply.json().catch(()=>null);
  throw Error(data?.error?.message||'WebUI returned '+reply.status)
 }
}
$('login').onsubmit=async e=>{
 e.preventDefault();if(busy)return;
 busy=true;$('login').inert=true;
 try{
  const remember=$('remember').checked;
  await account('login',{password:$('key').value,remember});
  $('key').value='';$('rememberChange').checked=remember;
  signedIn=true;
 }catch(e){$('message').textContent=e.message}
 finally{busy=false;$('login').inert=false}
 if(signedIn)await update()
};
$('passwordForm').onsubmit=async e=>{
 e.preventDefault();
 const form=$('passwordForm'),note=$('passwordNote');
 if($('newKey').value!==$('confirmKey').value){note.textContent='Passwords do not match.';return}
 form.inert=true;note.textContent='Saving…';
 try{
  const remember=$('rememberChange').checked;
  await account('password',{password:$('currentKey').value,newPassword:$('newKey').value,remember});
  form.reset();$('rememberChange').checked=remember;
  note.textContent='Password saved. Other browsers have been signed out.'+(remember?' This browser will stay signed in for 30 days.':'')
 }catch(e){note.textContent=e.message}finally{form.inert=false}
};
$('lock').onclick=async()=>{
 $('lock').disabled=true;
 try{await account('logout',{});signedIn=false;location.reload()}
 catch(e){$('message').textContent='Lock failed. '+e.message;$('lock').disabled=false}
};
$('refresh').onclick=update;
setInterval(()=>{if(!document.hidden)update()},5000);
// Restore an existing browser cookie only after all UI state is initialized.
queueMicrotask(()=>{signedIn=true;update()});
setInterval(()=>{if(!document.hidden&&(current?.running||lastJobs.some(jobActive)||!$('overview').hidden))pollJobs()},1150);
const gear=icon('M10 2h4l1 3 3 1 2-1 2 4-2 2v2l2 2-2 4-3-1-2 1-1 3h-4l-1-3-3-1-2 1-2-4 2-2v-2L2 9l2-4 3 1 2-1zM16 12a4 4 0 1 1-8 0 4 4 0 1 1 8 0');
const stack=icon('M2 7l10-5 10 5-10 5zM2 12l10 5 10-5M2 17l10 5 10-5');
let management=false,working=false;
const modal=$('manager'),body=$('body'),note=$('note');
$('done').onclick=()=>modal.close();
modal.oncancel=e=>{if(working)e.preventDefault()};
modal.onclose=()=>{modal.classList.remove('inviteBox');$('done').textContent='Close';body.replaceChildren();note.textContent=''};
function openPane(title){$('title').textContent=title;note.textContent='';body.replaceChildren();if(!modal.open)modal.showModal()}
function inventory(n){
 openPane(n.name+' · Model inventory');
 const items=[],models=n.modelsByEngine||{},loaded=n.loadedByEngine||{};
 const engines=[...new Set([...Object.keys(models),...Object.keys(loaded)])];
 for(const engine of engines)for(const name of new Set([...(models[engine]||[]),...(loaded[engine]||[])])){
 const parts=name.split('/'),short=parts.pop();items.push({engine,name,short,path:parts.join('/'),active:!!loaded[engine]?.includes(name)})
 }
 items.sort((a,b)=>Number(b.active)-Number(a.active)||a.short.localeCompare(b.short));
 body.innerHTML='<div class=row><input type=search id=search placeholder="Search models…" aria-label="Search models"><select id=source aria-label="Engine"><option value="">All engines</option>'+engines.map(e=>'<option>'+esc(e)+'</option>').join('')+'</select><select id=state aria-label="Status"><option>All states</option><option>Loaded</option><option>Advertised</option></select></div><div class=scroll id=items></div>';
 function filter(){
 const q=$('search').value.toLowerCase(),e=$('source').value,k=$('state').selectedIndex;
 const rows=items.filter(m=>m.name.toLowerCase().includes(q)&&(!e||m.engine===e)&&(!k||m.active===(k===1)));
 note.textContent=rows.length+' of '+items.length+' entries · '+items.filter(m=>m.active).length+' loaded';
 $('items').innerHTML=rows.map(m=>'<div class=item><strong title="'+esc(m.name)+'">'+esc(m.short)+'</strong><span class="badge '+(m.active?'ok':'neutral')+'">'+(m.active?'Loaded':'Advertised')+'</span><small>'+esc(m.engine)+(m.path?' · '+esc(m.path)+'/':'')+'</small></div>').join('')||'<div class=empty>No matching models</div>'
 }
 $('search').oninput=$('source').onchange=$('state').onchange=filter;filter();$('search').focus()
}
async function request(q,timeout){
 const r=await fetch('/pair-ui/manage',{method:'POST',redirect:'error',headers:{'Content-Type':'application/json','X-Pair-WebUI':'1'},signal:timeout?AbortSignal.timeout(timeout):undefined,body:JSON.stringify(q)});
 const x=await r.json().catch(()=>{throw Error('Invalid management response (HTTP '+r.status+'). Check the gateway and WebUI versions.')});
 if(r.status===401)throw Error('Sign in with your password or admin key.');
 if(!r.ok)throw Error(x.error?.message||'Operation failed');
 return x
}
async function run(fn){
 if(working)return;
 working=true;$('done').disabled=true;body.inert=true;note.textContent='Contacting PAIR…';
 try{await fn()}catch(e){note.textContent=e.message}
 finally{working=false;$('done').disabled=false;body.inert=false}
}
let panel=null;
function closePanel(){
 if(!panel)return;
 const a=panel.parentNode;
 a.classList.remove('editing');a.querySelector('.manage').setAttribute('aria-expanded','false');
 a.querySelector('.icon').setAttribute('aria-expanded',String(!a.querySelector('.charts').hidden));
 panel.observer.disconnect();panel.remove();panel=null;redraw();queueLines()
}
function gatewayPanel(n){
 if(panel?.busy||panel?.dirty&&!confirm('Discard unsaved settings?'))return;
 if(panel?.node===n.hostUuid)return closePanel();
 const p=openInline(n);
 p.innerHTML='<div class=section><h4>Routing gateway</h4><div class=gatewayPrefs><p>'+esc(location.origin)+'/v1</p><p>Inference runs on paired desktops. Configure each engine from its desktop card.</p><label class=prefs><input type=checkbox> Animate routes and node activity</label><label class=prefs><input type=checkbox> Show recent completed routes</label></div></div>';
 const [motion,past]=p.querySelectorAll('input');
 motion.checked=!prefs.still;past.checked=!!prefs.past;
 motion.onchange=()=>{prefs.still=!motion.checked;document.body.classList.toggle('still',prefs.still);savePrefs();queueLines()};
 past.onchange=()=>{prefs.past=past.checked;savePrefs();queueLines()}
}
function openInline(n){
 if(panel?.node===n.hostUuid)return panel;
 closePanel();
 const a=workerCards.get(n.hostUuid),p=document.createElement('section');
 p.className='inline';p.node=n.hostUuid;p.verification=n.identityVerification;
 p.innerHTML='<div class=feedback><small role=status></small><button>Retry</button></div><div class=folds></div><div class=row><button class=right>Reload status</button></div>';
 a.classList.add('editing');a.append(p);panel=p;
 a.querySelector('.manage').setAttribute('aria-expanded','true');a.querySelector('.icon').setAttribute('aria-expanded','false');
 p.querySelector('.feedback button').onclick=p.querySelector('.right').onclick=()=>{if(!p.dirty||confirm('Discard unsaved edits and reload?'))loadPanel(n,p)};
 requestAnimationFrame(()=>{if(p.isConnected&&a.getBoundingClientRect().top>innerHeight-250)a.scrollIntoView({block:'start'})});
 p.observer=new ResizeObserver(queueLines);p.observer.observe(p);
 return p
}
async function busyPanel(p,fn){
 if(p.busy)return;
 p.busy=true;p.inert=true;
 const info=p.querySelector('[role=status]');info.textContent='Contacting PAIR…';
 try{await fn(info)}catch(e){info.className='problem';p.querySelector('.feedback button').hidden=false;info.textContent=e.message}finally{p.busy=false;p.inert=false;queueLines()}
}
function verifyStopped(s,title){
 if(!s || s.running!==false || s.enabled!==false || s.starting || s.awaiting_model || s.healthy)
 throw Error(title+' shutdown not confirmed. Reload status before retrying.');
}
function quickControl(n,engine){
 const state=engineCache.get(n.hostUuid)?.find(e=>e.engine===engine);
 if(!state||state.starting||(!state.installed&&engine==='strata'))return settings(n,engine);
 const action=state.running||state.enabled?'stop':state.installed?'start':'install';
 operate(n,engine,action,state.display_name||engine)
}
function operate(n,engine,action,title,model=''){
 if(panel?.busy){panel.scrollIntoView({block:'nearest'});return}
 const label=action[0].toUpperCase()+action.slice(1).replaceAll('-',' ');
 if(panel?.dirty&&!confirm('Discard unsaved edits before continuing?'))return;
 if(action!=='check-updates'&&!confirm(label+' '+title+' '+model+' on '+n.name+' ('+n.ipAddress+')? This may download files or interrupt jobs.'))return;
 const p=openInline(n);p.loadID=(p.loadID||0)+1;
 busyPanel(p,async info=>{
 const start=Date.now(),tick=()=>info.textContent=label+' · '+title+' on '+n.name+' · '+Math.floor((Date.now()-start)/1000)+'s elapsed…';
 tick();const timer=setInterval(tick,1000);
 try{await request({node:n.hostUuid,engine,action,model})}finally{clearInterval(timer)}
 if(!await populateEngines(n,p,engine))return;
 const fresh=engineCache.get(n.hostUuid)?.find(e=>e.engine===engine);
 if(action==='stop')verifyStopped(fresh,title);
 info.textContent=label+' completed · '+title
 })
}
function settings(n,engine=''){
 if(n.identityVerification==='pinned'){
 if(panel?.busy){panel.scrollIntoView({block:'nearest'});return}
 if(panel?.dirty&&!confirm('Discard unsaved settings?'))return;
 if(panel?.node===n.hostUuid&&!engine)return closePanel();
 return loadPanel(n,openInline(n),engine)
 }
 openPane(n.name+' · Pair');
 note.textContent='Unverified · '+n.ipAddress;
 body.innerHTML='<p>Confirm this address belongs to the intended computer. Accept the invitation and enter the PIN in PAIR on that desktop once.</p><button id=invite class=primary>Send invitation</button>';
 $('invite').onclick=()=>run(()=>inviteDesktop(n.ipAddress,n.name))
}
const engineLabels={ollama:'Ollama',lmstudio:'LM Studio',llamacpp:'llama.cpp',strata:'Strata'};
function engineRows(res){
 const rows=res?.engines??res;
 if(Array.isArray(rows))return rows.filter(e=>e&&typeof e.engine==='string');
 if(rows&&typeof rows==='object')return Object.entries(rows).filter(([key,v])=>[...Object.keys(engineLabels),'vllm'].includes(key)&&v&&typeof v==='object').map(([engine,v])=>({...v,engine}));
 return []
}
function loadPanel(n,p,focus=''){
 if(p.busy)return;
 const info=p.querySelector('[role=status]');
 p.querySelector('.feedback button').hidden=true;info.className='';info.textContent='Checking engines on '+n.name+'…';
 populateEngines(n,p,focus).then(ok=>{if(ok)info.textContent=''}).catch(err=>{
 p.querySelector('.feedback button').hidden=false;info.className='problem';info.textContent=err.name==='TimeoutError'?'No response from '+n.name+'. Check PAIR on the desktop, then retry.':err.message
 })
}
function basaltFold(n,data){
 const bs=n.identityVerification==='pinned'&&data?.basalt?.[n.hostUuid];
 if(!bs||bs.State==='unsupported')return '';
 const on=bs.State==='ready',allow=bs.Remote&&['ready','off'].includes(bs.State)&&!data.workerPauses?.[n.hostUuid];
 const preset=bs.Remote&&bs.Preset,canEdit=allow&&preset&&bs.Probe!=='testing'&&bs.UpdatePhase==='idle'&&preset.Status!=='applying';
 const feedback=({applying:'Applying…',applied:'Preset saved',restored:'Previous preset restored',rejected:'Change declined', 'restore-failed':'Restore failed · check the worker'})[preset?.Status]||'';
 const editor=preset?'<fieldset class="presetEditor" '+(canEdit?'':'disabled')+'><label>Vision<select name="vision">'+[['keep','Keep current'],['off','Off'],['dynamic','Dynamic'],['cpu','CPU'],['0','GPU 0']].map(([v,title])=>'<option value="'+v+'" '+(v===preset.Vision?'selected':'')+'>'+title+'</option>').join('')+'</select></label>'+
 '<label>Context tokens<input name="ctx" type=number min=1024 max=1048576 placeholder="Keep current" value="'+esc(preset.Context||'')+'"></label>'+
 '<label>Concurrent requests<input name="running" type=number min=1 max=64 placeholder="Keep current" value="'+esc(preset.Running||'')+'"></label>'+
 '<button type="button" class="applyPreset">'+(on?'Apply &amp; restart':'Save preset')+'</button></fieldset><div class="presetNote" role="status">'+esc(feedback)+'</div><small>Vision needs a compatible model with a projector. Dynamic frees GPU cache between images. Test the eye after restart.</small>':'Configure the preset and run benchmarks on the worker’s local Basalt card.';
 const trial=(bs.Results||[]).find(x=>x.Engine.toLowerCase()==='basalt');
 return '<div class=foldhead><button class=expand data-key=basalt aria-expanded=false>'+icon('M5 9l7 7 7-7')+'Basalt</button><button class="power '+(on?'on':'')+'" aria-label="'+(on?'Stop':'Start')+' Basalt" '+(allow?'':'disabled')+'><i class=switch></i></button></div>'+
 '<div class=inside hidden><div class=section><h4>Models</h4><div class=modelrows>'+esc(bs.Model||'No active model reported')+'</div></div>'+
 '<div class=section><h4>Settings</h4><div class=modelrows>'+esc(bs.State)+' · '+(bs.Remote?'Managed preset':'Remote control unavailable')+'<br>'+editor+'</div></div>'+
 (trial?'<div class=section><h4>Last benchmark</h4><div class=modelrows>'+esc(trial.Model)+' · Prefill '+pretty(trial.Prefill)+' · Decode '+pretty(trial.Decode)+' tok/s</div></div>':'')+'</div>'
}
function syncBasalt(n,p,open=false){
 const folds=p.querySelector('.folds'),html=basaltFold(n,lastSnapshot);
 let el=folds.querySelector('.basaltFold');
 if(!html){el?.remove();return}
 if(el?.markup===html)return;
 if(!el){el=document.createElement('section');el.className='fold basaltFold';folds.append(el)}
 else open=!el.lastChild.hidden;
 el.innerHTML=el.markup=html;
 const button=el.querySelector('.expand'),inside=el.lastChild;
 button.onclick=()=>{inside.hidden=!inside.hidden;button.setAttribute('aria-expanded',String(!inside.hidden))};
 if(open)button.click();
 el.querySelector('.power').onclick=()=>p.parentNode.querySelector('.bsToggle')?.click()
 const apply=el.querySelector('.applyPreset')
 if(!apply)return
 const bs=lastSnapshot.basalt[n.hostUuid],preset=bs.Preset,fields=el.querySelector('.presetEditor'),note=el.querySelector('.presetNote')
 apply.onclick=async()=>{
  if(fields.disabled||!Array.from(fields.querySelectorAll('input')).every(x=>x.reportValidity()))return
  const get=k=>fields.querySelector('[name="'+k+'"]').value
  const change={Revision:preset.Revision,Vision:get('vision')===preset.Vision?'keep':get('vision'),Context:Number(get('ctx')),Running:Number(get('running'))}
  if(change.Context===preset.Context)change.Context=0
  if(change.Running===preset.Running)change.Running=0
  if(!change.Context&&!change.Running&&change.Vision==='keep'){note.textContent='No changes';return}
  if(bs.State==='ready'&&!confirm('Apply these settings and restart the managed Basalt model on '+n.name+' when idle?'))return
  fields.disabled=true
  try{
   await request({action:'basalt-preset',node:n.hostUuid,confirm:n.hostUuid,mode:bs.State,preset:change},8000)
   note.textContent='Waiting for worker confirmation…'
   setTimeout(()=>{if(el.isConnected&&fields.isConnected&&fields.disabled){fields.disabled=false;note.textContent='No confirmation yet. Reload status before retrying.'}},30000)
  }catch(e){fields.disabled=false;note.textContent=e.message}
 }
}
async function populateEngines(n,p,focus){
 const node=n.hostUuid,id=p.loadID=(p.loadID||0)+1;
 const open=()=>Array.from(p.querySelectorAll('.expand[aria-expanded=true]'),b=>b.dataset.key);
 const selected=focus?[focus]:open();
 const labels=engineLabels;
 function draw(states,opened){
 const folds=p.querySelector('.folds');folds.replaceChildren();p.dirty=false;
 const order=Object.keys(labels);
 const all=order.map(engine=>states.find(e=>e.engine===engine)||{engine,unknown:true}).concat(states.filter(e=>!order.includes(e.engine)));
 for(const e of all){
 if(e.engine==="basalt")continue;
 const engine=e.engine,title=e.display_name||labels[engine]||engine,el=document.createElement('section');
 const present=e.installed||e.running||e.starting,on=e.running||e.enabled||e.starting;
 const action=present?(on?'stop':'start'):'install';
 el.className='fold';folds.append(el);
 el.innerHTML='<div class=foldhead><button class=expand aria-expanded=false>'+icon('M5 9l7 7 7-7')+esc(title)+'</button></div><div class=inside hidden></div>';
 const head=el.firstChild,expand=head.firstChild,inside=el.lastChild;
 expand.dataset.key=engine;
 if(present&&e.port&&n.ipAddress){
 const copy=document.createElement('button');copy.className='copyAddr';copy.title='Copy '+title+' server address';copy.setAttribute('aria-label',copy.title);
 copy.innerHTML=icon('M8 8h12v12H8zM4 15V4h11');
 copy.onclick=async()=>{const address=n.ipAddress+':'+e.port;
 try{await navigator.clipboard.writeText(address);copy.title='Copied '+address}catch{prompt('Copy server address',address)}
 };head.append(copy)
 }
 if(e.unknown){head.insertAdjacentHTML('beforeend','<small>Unavailable</small>')}
 else if(present||engine!=='strata'){
 const b=document.createElement('button');b.className=present?'power '+(on?'on':''):'primary';b.disabled=!!e.starting;
 b.title=(e.starting?'Starting':action)+' '+title;b.setAttribute('aria-label',b.title);
 b.innerHTML=present?'<i class=switch></i>':'Install';b.onclick=()=>operate(n,engine,action,title);
 if(e.user_service)head.insertAdjacentHTML('beforeend','<small>systemd · user service</small>');
 if(!on&&e.manual_off)head.insertAdjacentHTML('beforeend','<small>Manually off</small>');
 if(!on&&e.manual_off===false&&present&&lastSnapshot?.workerPauses?.[node]){
 const keep=document.createElement('button');keep.textContent='Keep off';keep.onclick=()=>operate(n,engine,'stop',title);head.append(keep)
 }
 head.append(b)
 }else head.insertAdjacentHTML('beforeend','<small>CLI missing</small>');
 expand.onclick=()=>{
 inside.hidden=!inside.hidden;expand.setAttribute('aria-expanded',String(!inside.hidden));
 if(inside.hidden||inside.childElementCount)return;
 if(e.unknown){
 inside.innerHTML='<div class=section><h4>Models</h4><div class=modelrows><small>Waiting for engine status</small></div></div><div class=section><h4>Settings</h4><div class=editor></div></div>';
 const editor=inside.querySelector('.editor');
 if(p.readyForRead)configure(n,engine,editor,p);
 else unavailable(editor,'Checking the desktop connection…',()=>loadPanel(n,p));return
 }
 if(!present){inside.innerHTML='<p>'+(engine==='strata'?'Check the Strata CLI installation on this desktop.':'This engine is not installed.')+'</p>';return}
 const source=lastNodes.find(x=>x.hostUuid===node)||n,loaded=source.loadedByEngine?.[engine]||[],models=new Set([...loaded,...(source.modelsByEngine?.[engine]||[])]);
 inside.innerHTML='<div class=section><h4>Models</h4><div class=modelrows></div><div class=row></div></div><div class=section><h4>Settings</h4><div class=editor></div></div><div class="row actions"></div>';
 const rows=inside.querySelector('.modelrows'),tools=inside.querySelector('.row'),actions=inside.querySelector('.actions');
 rows.innerHTML=Array.from(models,m=>'<div class=modelrow><i class=dot style="background:'+(loaded.includes(m)?'var(--green)':'#888')+'"></i>'+esc(m)+'</div>').join('')||(e.running?'<small>No models reported</small>':'<small>Start engine to see models</small>');
 function add(container,label,fn){const b=document.createElement('button');b.textContent=label;b.onclick=fn;container.append(b)}
 if(engine==='ollama'&&e.running){
 const input=document.createElement('input');input.placeholder='Model ID';input.required=true;tools.append(input);
 for(const [label,act] of [['Add model','pull-model'],['Load','load-model'],['Unload','unload-model']])add(tools,label,()=>{if(input.reportValidity()&&input.value.trim())operate(n,engine,act,title,input.value.trim())})
 }else if(engine==='strata')tools.innerHTML='<small>Choose the Strata model in the launch arguments below.</small>';
 const status=document.createElement('small');status.textContent=(e.starting?'Starting':e.awaiting_model?'Awaiting model':e.running?(e.healthy?'Running':'Unhealthy'):'Stopped')+(e.update?' · Available '+e.update.latestVersion+(e.update.installType==='managed'?'':' · Update on desktop'):'');actions.append(status);
 if(engine!=='strata'){add(actions,'Check updates',()=>operate(n,engine,'check-updates',title));if(e.update?.installType==='managed')add(actions,'Update',()=>operate(n,engine,'update',title))}
 const editor=inside.querySelector('.editor');configure(n,engine,editor,p);
 if(e.update?.latestVersion){
 const box=document.createElement('div');box.className='updateBox';
 const msg=document.createElement('div');msg.textContent=title+' '+e.update.latestVersion+' available'+(e.update.currentVersion?' · '+e.update.currentVersion+' installed':'');box.append(msg);
 if(/^https:\/\//i.test(e.update.releaseUrl||'')){const a=document.createElement('a');a.href=e.update.releaseUrl;a.target='_blank';a.rel='noopener noreferrer';a.textContent='Update details ↗';box.append(a)}
 inside.prepend(box)
 }
 };
 if(opened.includes(engine))expand.click()
 }
 syncBasalt(n,p,opened.includes("basalt"));
 }
 p.readyForRead=false;draw([],selected);
 try{
 const res=await request({node,action:'status'},15000);
 if(panel!==p||id!==p.loadID)return false;
 const states=engineRows(res);
 if(!states.length)throw Error('No engine status returned by '+n.name+'. Check that PAIR is running.');
 p.readyForRead=true;engineCache.set(node,states);updateControls(n);draw(states,open());return true
 }catch(err){
 if(panel!==p||id!==p.loadID)return false;
 p.readyForRead=true;engineCache.delete(node);updateControls(n);draw([],open());throw err
 }
}
function unavailable(editor,reason,retry){
 editor.innerHTML='<small class=problem></small><div class=ports><label>Server port<input disabled placeholder="—"></label><label>Proxy port<input disabled placeholder="—"></label></div><label>Engine arguments<textarea rows=3 disabled></textarea></label><div class=row><button>Refresh</button><button disabled>Apply</button></div>';
 editor.querySelector('small').textContent=reason;editor.querySelector('button').onclick=retry
}
async function configure(n,engine,editor,panelEl){
 editor.textContent='Reading settings…';
 const node=n.hostUuid,read=()=>request({node,engine,action:'get-settings'},15000);
 let s;
 const refresh=()=>{if(editor.dataset.dirty&&!confirm('Discard unsaved settings for this engine?'))return;delete editor.dataset.dirty;panelEl.dirty=!!panelEl.querySelector('[data-dirty]');configure(n,engine,editor,panelEl)};
 try{s=await read();if(!s?.settings)throw Error(s?.reason||'No settings returned. Reconnect the desktop and refresh.')}
 catch(err){unavailable(editor,err.message,refresh);return}
 if(!editor.isConnected)return;
 editor.innerHTML='<div class=ports><label>Server port<input required type=number min=1 max=65535></label><label>Proxy port<input required type=number min=1 max=65535></label></div><label>Engine arguments<textarea rows=5 spellcheck=false></textarea></label><div class=row><small></small><button>Refresh</button><button class=primary title="Preview and confirm before applying">Apply</button></div>';
 const [server,proxy,launch,reload,apply]=editor.querySelectorAll('input,textarea,button');
 reload.onclick=refresh;server.value=s.settings.serverPort;proxy.value=s.settings.proxyPort;launch.value=s.settings.launchText||'';
 editor.querySelector('small').textContent=(!s.editable?'Read only · ':'')+'Revision '+s.revision+' · '+s.phase+' '+(s.error||s.reason||'');
 editor.oninput=()=>{editor.dataset.dirty='1';panelEl.dirty=true};
 for(const field of [server,proxy,launch,apply])field.disabled=!s.editable||s.phase==='applying';
 apply.onclick=()=>{
 if(!server.reportValidity()||!proxy.reportValidity())return;
 busyPanel(panelEl,async note=>{
 const q={node,engine,revision:s.revision,settings:{...s.settings,serverPort:Number(server.value),proxyPort:Number(proxy.value),launchText:launch.value}};
 const p=await request({...q,action:'preview-settings'});
 if(p.conflict||Object.keys(p.errors||{}).length)throw Error(p.conflict?'Port conflict. Review your launch arguments.':Object.values(p.errors).join(' · '));
 if(!confirm('Apply '+engine+' settings to '+n.name+'?\nServer port '+p.settings.serverPort+' · Proxy port '+p.settings.proxyPort+'\nRestart engine: '+p.restart+' · Rebind proxy: '+p.rebind)){note.textContent='No changes applied';return}
 const receipt=await request({...q,action:'apply-settings',requestID:Array.from(crypto.getRandomValues(new Uint8Array(16)),x=>x.toString(16).padStart(2,'0')).join('')});
 apply.disabled=true;
 for(let i=0;i<20;i++){await new Promise(resolve=>setTimeout(resolve,1000));const v=await read();if(v.revision>=receipt.revision&&v.phase!=='applying'){await configure(n,engine,editor,panelEl);delete editor.dataset.dirty;panelEl.dirty=!!panelEl.querySelector('[data-dirty]');note.textContent='Settings refreshed · '+v.phase;return}}
 note.textContent='Change accepted. Reopen configuration to check the final result.'
 })
}

}
// Browser chat uses the same scoped session as the dashboard.
let current=null,historyTurns=[],chatInventory=[],apiModels=[],polling=false;
const toMS=v=>Number(v)<1e11?Number(v)*1000:Number(v);
const jobKey=j=>JSON.stringify([j.originatedFrom,j.engine,j.runId,j.id,j.createdAt,j.model]);
const sec=v=>(v/1000).toFixed(2)+' s';
const chatHeaders=()=>({'X-Pair-WebUI':'1'});
$('chaturl').textContent=location.host+'/v1';
function switchTab(chat){
 hidePerformance();
 $('settingsPage').hidden=true;$('prefs').setAttribute('aria-pressed','false');
 $('overview').hidden=chat;$('chat').hidden=!chat;
 $('overviewTab').setAttribute('aria-pressed',String(!chat));$('chatTab').setAttribute('aria-pressed',String(chat));
 if(chat){refreshModels();$('prompt').focus();scrollDown()}else{redraw();queueLines();update()}
}
$('viewroute').onclick=()=>{if(!enabledGroups.has('Active'))choices.querySelector('input').click();showJobs();switchTab(false)};
$('chatTab').onclick=()=>switchTab(true);$('overviewTab').onclick=()=>switchTab(false);
$('refresh').onclick=()=>{update();if(!$('chat').hidden)refreshModels()};
function updateChatData(nodes,targets){
 const local=nodes.find(n=>n.identityVerification==='local');
 $('router').textContent=(local?.name||'Icarus')+'  /  Strata + Basalt';
 chatInventory=[...targets.flatMap(t=>t.models||[]),...nodes.filter(n=>n.identityVerification==='pinned').flatMap(n=>[...(n.loadedByEngine?.strata||[]),...(n.modelsByEngine?.strata||[])])];
 populate();if(current)matchWorker(current)
}
function populate(){
 const sel=$('modelSelect'),old=sel.value;
 const models=[...new Set([...apiModels,...chatInventory].filter(x=>typeof x==='string'&&x))];
 if(old&&(current?.running||historyTurns.length)&&!models.includes(old))models.push(old);
 if(sel.dataset.options!==JSON.stringify(models)){
 sel.dataset.options=JSON.stringify(models);sel.replaceChildren();
 for(const id of models)sel.add(new Option(id,id));
 if(!models.length)sel.add(new Option('No models advertised',''));
 if(models.includes(old))sel.value=old
 }
 sel.title=sel.value;
 $('submit').disabled=!sel.value&&!current?.running;
}
async function refreshModels(){
 try{
 const r=await fetch('/pair-ui/v1/models',{headers:chatHeaders(),cache:'no-store',redirect:'error',signal:AbortSignal.timeout(10000)});
 if(!r.ok)throw Error('Models endpoint returned '+r.status);
 const j=await r.json();apiModels=(j.data||[]).map(m=>m.id);populate();
 }catch(e){if(!chatInventory.length)$('sendstatus').textContent=e.message}
}
async function pollJobs(){
 if(polling||busy||!signedIn)return;
 polling=true;
 try{
 const r=await fetch('/pair-ui/overview',{headers:chatHeaders(),cache:'no-store',redirect:'error',signal:AbortSignal.timeout(6000)});
 if(!r.ok)return;
 const d=await r.json();
 if(d.jobs){lastJobs=d.jobs.sort((a,b)=>b.createdAt-a.createdAt);showJobs();if(current)matchWorker(current)}
 }catch{}finally{polling=false}
}
function matchWorker(c){
 if(c!==current)return;
 let id=c.direct,proof='Confirmed by PAIR proxy';
 if(!id){
 const rows=lastJobs.filter(j=>j.engine==='strata'&&j.model===c.model&&!c.baseline.has(jobKey(j))&&toMS(j.createdAt)>=c.at-3500&&toMS(j.createdAt)<=(c.until||Date.now())+1500);
 if(rows.length>1)c.ambiguous=true;
 if(c.ambiguous){id='';proof='Overlapping jobs · check Overview'}
 else if(rows.length===1){id=rows[0].scheduledOn;proof=id?'Matched by model and time':'Waiting for assignment'}
 else if(c.inferred){id=c.inferred;proof='Matched by model and time'}
 else proof=c.running?'Waiting for job data':'No matching job reported';
 c.inferred=id;
 }
 c.worker=id?(names.get(id)||id)+(c.direct&&c.engine?' · '+c.engine:''):'';
 $('worker').textContent=c.worker||(c.running&&!c.ambiguous?'Routing…':'Unconfirmed');
 $('routebox').classList.toggle('on',c.running&&!!id);$('proof').textContent=proof;
 metrics(c)
}
function welcome(){
 $('messages').innerHTML='<div class=welcome>'+icon('M21 11a9 9 0 0 1-9 9 10 10 0 0 1-4-1l-6 2 2-6a9 9 0 1 1 17-4z')+'<h2>Test a model</h2><p>Choose a model above and send a prompt. PAIR selects a worker and streams the reply here.</p><div class=row><button>Quick check</button><button>Longer response</button></div></div>';
 const prompts=['Reply with exactly: PAIR is ready.','Explain how a jet engine works in about 250 words. Include an example of how a turbofan differs from a turbojet.'];
 $('messages').querySelectorAll('button').forEach((b,i)=>b.onclick=()=>{$('prompt').value=prompts[i];fitPrompt();$('prompt').focus()})
}
function reset(){
 if(current?.running)return;
 historyTurns=[];current=null;welcome();$('prompt').value='';fitPrompt();
 for(const k of ['elapsed','ttft','outputs','inputs','speed','prefill','average'])$(k).textContent='—';
 $('worker').textContent='Waiting for a request';$('proof').textContent='Automatic worker selection';
 $('preBasis').textContent=$('basis').textContent='Waiting';$('sendstatus').textContent='';$('sendstatus').className='';
}
$('newchat').onclick=reset;
$('modelSelect').onchange=()=>{$('modelSelect').title=$('modelSelect').value;reset()};
welcome();
function scrollDown(){const m=$('messages');m.scrollTop=m.scrollHeight}
function tokenRates(c){
 const t=c.timing||{},u=c.usage||{};
 const positive=x=>Number.isFinite(x)&&x>0;
 const rate=(n,ms)=>positive(n)&&positive(ms)?n*1000/ms:null;
 const count=u.completion_tokens??t.predicted_n;
 const cached=u.prompt_tokens_details?.cached_tokens??t.cache_n??0;
 const fresh=t.prompt_n??(u.prompt_tokens-cached);
 let pre=[t.prompt_per_second,t.prefill_per_second,t.prefill_tps,rate(fresh,t.prompt_ms??t.prefill_ms)].find(positive);
 let dec=[t.predicted_per_second,t.decode_per_second,t.decode_tps,rate(t.predicted_n??count,t.predicted_ms??t.decode_ms)].find(positive);
 let preNote=pre?'Engine timing':fresh===0?'No fresh tokens':'Timing unavailable',decNote=dec?'Engine timing':'Timing unavailable';
 if(!pre&&c.first&&c.streamed&&positive(fresh)){
 pre=rate(fresh,c.first-c.start);
 if(pre)preNote='≈ Includes wait'
 }
 if(!dec&&c.streamed&&count>1&&c.last>c.first){
 dec=rate(count-1,c.last-c.first);if(dec)decNote='≈ Stream timing'
 }
 return {pre,dec,preNote,decNote,count}
}
function metrics(c){
 if(current!==c)return;
 const elapsed=(c.end??performance.now())-c.start;
 const {pre,dec,preNote,decNote,count}=tokenRates(c);
 const display=(v,n)=>v?(n.startsWith('≈')?'≈ ':'')+v.toFixed(1):'—';
 $('prefill').textContent=display(pre,preNote);$('speed').textContent=display(dec,decNote);
 $('preBasis').textContent=preNote.replace('≈ ','');$('basis').textContent=decNote.replace('≈ ','');
 const avg=(count??(c.chars||0)/4)*1000/elapsed;
 $('average').textContent=avg>0&&Number.isFinite(avg)?(count==null?'≈ ':'')+avg.toFixed(1)+' tok/s':'—';
 $('ttft').textContent=c.first?sec(c.first-c.start):'—';$('elapsed').textContent=sec(elapsed);
 $('outputs').textContent=count??(c.chars?'≈ '+Math.ceil(c.chars/4):'—');
 $('inputs').textContent=c.usage?.prompt_tokens??c.timing?.prompt_n??'—';
 c.meta.textContent=[c.worker?c.worker+(c.direct?'':' (job match)'):c.ambiguous?'Worker unconfirmed':'',pre?'Prefill '+$('prefill').textContent+' tok/s':'',dec?'Decode '+$('speed').textContent+' tok/s':'',sec(elapsed)].filter(Boolean).join('  ·  ')
}
function chunk(c,v){
 if(v.error)throw Error(v.error.message||String(v.error));
 if(v.usage)c.usage={...c.usage,...v.usage};
 for(const t of [v.usage?.timings,v.timings])if(t)c.timing={...c.timing,...t};
 const choice=v.choices?.[0],delta=choice?.delta||choice?.message||{};
 if(choice?.finish_reason)c.finish=choice.finish_reason;
 const thought=delta.reasoning_content||delta.reasoning||'',text=delta.content||choice?.text||'';
 if(!text&&!thought)return;
 const m=$('messages'),bottom=m.scrollHeight-m.clientHeight-m.scrollTop<90;
 c.last=performance.now();if(!c.first){c.first=c.last;c.text.textContent='';$('sendstatus').textContent=''}
 if(typeof thought==='string'&&thought){c.details.hidden=false;c.think.append(thought);c.chars+=thought.length}
 if(typeof text==='string'&&text){c.answer+=text;c.text.append(text);c.chars+=text.length}
 if(bottom)scrollDown();
}
async function stream(c){
 const payload={model:c.model,messages:[...historyTurns,{role:'user',content:c.prompt}],temperature:Number($('temp').value),stream:true,stream_options:{include_usage:true}};
 const limit=$('limit').valueAsNumber;
 if(limit>0)payload.max_tokens=limit;
 if(c.effort)payload.reasoning_effort=c.effort;
 async function send(){return fetch('/pair-ui/v1/chat/completions',{method:'POST',headers:{...chatHeaders(),'Content-Type':'application/json','X-Pair-Trace':'1'},body:JSON.stringify(payload),signal:c.ctrl.signal,redirect:'error'})}
 let r=await send();
 if(!r.ok){
 const err=await r.text();
 if([400,422].includes(r.status)&&/stream_options|include_usage/i.test(err)){delete payload.stream_options;r=await send()}
 else throw Error('HTTP '+r.status+' · '+err.slice(0,650))
 }
 if(!r.ok)throw Error('HTTP '+r.status+' · '+(await r.text()).slice(0,650));
 c.engine=r.headers.get('X-Pair-Engine');const worker=r.headers.get('X-Pair-Served-By');
 if(worker){try{c.direct=decodeURIComponent(worker)}catch{c.direct=worker}matchWorker(c)}
 if((r.headers.get('Content-Type')||'').includes('application/json')){chunk(c,await r.json());return}
 c.streamed=true;const reader=r.body.getReader(),decoder=new TextDecoder();let buffer='',done=false;
 function line(s){
 s=s.trim();if(!s||s.startsWith(':')||/^(event|id|retry):/.test(s))return;
 if(s.startsWith('data:'))s=s.slice(5).trim();
 if(s==='[DONE]'){done=true;return}
 if(s)chunk(c,JSON.parse(s))
 }
 try{
 while(!done){
 const part=await reader.read();buffer+=decoder.decode(part.value,{stream:!part.done});
 const lines=buffer.split(/\r?\n/);buffer=lines.pop();
 for(const s of lines){line(s);if(done)break}
 if(part.done){if(buffer.trim())line(buffer);break}
 }
 }finally{reader.cancel().catch(()=>{})}
 if(!done&&!c.finish)throw Error('Stream ended before a completion marker.')
}
function fitPrompt(){
 const el=$('prompt');el.style.height='auto';el.style.height=Math.min(160,Math.max(34,el.scrollHeight))+'px'
}
$('prompt').oninput=fitPrompt;
$('prompt').onkeydown=e=>{if(e.key==='Enter'&&!e.shiftKey&&!e.isComposing){e.preventDefault();if(!current?.running)$('compose').requestSubmit()}};
$('compose').onsubmit=async e=>{
 e.preventDefault();
 if(current?.running){current.ctrl.abort();return}
 const prompt=$('prompt').value.trim(),model=$('modelSelect').value;
 if(!prompt||!model)return;
 for(const k of ['limit','temp'])if(!$(k).value||!$(k).reportValidity()){$('sendstatus').textContent='Check generation settings';return}
 const box=$('messages');box.querySelector('.welcome')?.remove();
 box.insertAdjacentHTML('beforeend','<div class="bubble user text" style="white-space:pre-wrap"></div><div class=bubble><div class=tag></div><details hidden><summary>Reasoning</summary><div class=think></div></details><div class=text>Waiting for first output…</div><small class=meta></small></div>');
 const reply=box.lastElementChild;reply.previousElementSibling.textContent=prompt;reply.querySelector('.tag').textContent=model+' · Thinking requested: '+$('effort').selectedOptions[0].textContent;
 if(current)current.running=false;
 const c=current={ctrl:new AbortController(),running:true,model,prompt,effort:$('effort').value,at:Date.now(),start:performance.now(),baseline:new Set(lastJobs.map(jobKey)),chars:0,answer:'',text:reply.querySelector('.text'),details:reply.querySelector('details'),think:reply.querySelector('.think'),meta:reply.querySelector('.meta')};
 $('prompt').value='';fitPrompt();$('submit').textContent='Stop';$('submit').classList.add('cancel');$('sendstatus').textContent='';$('sendstatus').className='';
 for(const k of ['modelSelect','newchat','limit','temp','effort'])$(k).disabled=true;
 matchWorker(c);scrollDown();const timer=setInterval(()=>metrics(c),250);
 try{
 await stream(c);
 if(c.answer)historyTurns.push({role:'user',content:prompt},{role:'assistant',content:c.answer});
 else c.text.textContent='No answer text returned. Check the model and generation settings.';
 $('sendstatus').textContent=c.finish==='length'?'Token limit reached':'';
 }catch(err){
 const stopped=c.ctrl.signal.aborted;
 if(!c.first)c.text.textContent=stopped?'Stopped.':'No response.';
 $('sendstatus').textContent=stopped?'':err.message;$('sendstatus').className=stopped?'':'error';
 }finally{
 c.end=performance.now();c.until=Date.now();c.running=false;clearInterval(timer);metrics(c);matchWorker(c);
 $('submit').textContent='Send';$('submit').classList.remove('cancel');
 for(const k of ['modelSelect','newchat','limit','temp','effort'])$(k).disabled=false;
 pollJobs();setTimeout(pollJobs,1300);
 }
}

let routeRows=[],routeEpoch=0,routeDrag=-1;
const routeMode=$('routeMode'),routeList=$('routeList'),routeSave=$('routeSave');
const modeGuide={
 smart:{help:'Estimates which worker will finish first using model speed, prompt size and current load. Your order breaks ties.'},
 preferred:{help:'Sends each request to the least busy eligible worker. Your order breaks ties.',rows:['2 active jobs','Idle','Idle'],picks:[1,2],why:'B and C are idle. B wins the tie by priority. Once B takes request 1, C has the lowest load and gets request 2.'},
 fixed:{help:'Tries eligible workers in your saved order. With task routing on, occupied slots wait or use the next compatible worker.',rows:['#1 · Offline','#2 · Available','#3 · Idle'],picks:[1,1],why:'A is offline. Both requests go to B, the first available worker. Request 2 may queue while C stays idle.'},
 automatic:{help:'Uses NVIDIA’s built-in scheduler and ignores your saved order.',rows:['Eligible','Eligible','Eligible'],picks:[0,2],why:'In this example NVIDIA’s scheduler sends request 1 to A and request 2 to C. Your saved priority order is ignored.'}
};
const cacheBox=$('cacheAware'), preview=$('routePreview');
function demoFor(mode,cache){
 if(mode!=='smart')return modeGuide[mode];
 return cache
  ?{rows:['6.2 s','3.1 s · Warm','8.5 s'],picks:[1,0],why:'B may reuse earlier messages for request 1. For the new chat, A is now expected to finish first.'}
  :{rows:['6.2 s','7.4 s','8.5 s'],picks:[0,1],why:'With cache preference off, A has the shortest estimate for request 1. B can finish request 2 sooner than waiting on A.'}
}
$('routeInfo').onclick=()=>{
 const mode=routeMode.value, {rows,picks,why}=demoFor(mode,cacheBox.checked);
 $('previewTitle').textContent=routeMode.selectedOptions[0].text;
 $('previewWhy').textContent=why;
 $('previewMetric').textContent={smart:'First estimate',preferred:'Initial load',fixed:'Saved order',automatic:'NVIDIA scheduler'}[mode];
 $('previewInput').innerHTML=['Follow-up','New chat'].map((label,i)=>'<div class=demoInput>Request '+(i+1)+'<small>'+label+'</small></div>').join('');
 $('previewRows').innerHTML=rows.map((s,i)=>'<div class="demoNode'+(i===picks[0]?' demoPick':'')+(i===picks[1]?(i===picks[0]?' demoBoth':' demoSecond'):'')+'"><span></span><div>Worker '+'ABC'[i]+'<small>'+s+'</small></div></div>').join('');
 $('previewLinks').innerHTML=picks.map((worker,i)=>{
  const y=45+i*90,end=30+worker*60+(picks[0]===picks[1]?(i?10:-10):0),d='M0 '+y+' C48 '+y+' 52 '+end+' 100 '+end,c=i?' second':'';
  return '<path class="demoRoute'+c+'" d="'+d+'"/><path class="demoPacket'+c+'" pathLength="100" d="'+d+'"/>'
 }).join('');
 preview.showModal();
};
$('previewClose').onclick=()=>preview.close();
preview.onclick=e=>{if(e.target===preview)preview.close()};
const taskDefaults={Enabled:true,Queue:true,Preserve:true,Keepalive:true,Seconds:600,Limit:50};
function taskSettings(init){
 const out={};
 for(const [k,v] of Object.entries(taskDefaults)){
  const field=$('task'+k),prop=typeof v==='boolean'?'checked':'value';
  if(init)field[prop]=init[k]??v;
  field.onchange=()=>routeNote('Unsaved changes');
  out[k]=prop==='checked'?!!field.checked:Number(field.value)
 }
 return out
}
cacheBox.onchange=()=>routeNote('Unsaved changes');
$('routingTab').onclick=()=>showSection('routing');
$('routeReload').onclick=loadRouting;
routeMode.onchange=()=>{drawRouting();routeNote('Unsaved changes')};
function routeNote(text){if(section==='routing')$('settingNote').textContent=text}
async function loadRouting(){
 const epoch=++routeEpoch;
 $('routeInfo').disabled=cacheBox.disabled=routeSave.disabled=routeMode.disabled=true;
 routeList.textContent='Loading workers…';routeNote('');
 try{
 const cfg=await request({action:'routing'},8000);
 if(epoch!==routeEpoch)return;
 routeRows=priorityRows(cfg,lastNodes,lastSnapshot);
 taskSettings(cfg.tasks||{});void loadAliases(epoch);loadPower(epoch);cacheBox.checked=cfg.cacheAware!==false;cacheBox.disabled=false;routeMode.value=cfg.mode;routeMode.disabled=false;drawRouting()
 }catch(e){routeList.textContent='';routeNote(e.message)}
}
function moveWorker(i,j,focus){
 if(i<0||j<0||i>=routeRows.length||j>=routeRows.length||i===j)return;
 routeRows.splice(j,0,routeRows.splice(i,1)[0]);drawRouting();routeNote('Unsaved changes');
 if(focus)routeList.children[j].focus()
}
function drawRouting(){
 const mode=routeMode.value,auto=mode==='automatic';
 $('routeHelp').textContent=modeGuide[mode].help;
 $('cachePref').hidden=mode!=='smart';
 $('routeInfo').disabled=false;
 routeSave.disabled=mode==='fixed'&&!routeRows.length;
 routeList.replaceChildren();
 if(!routeRows.length)routeList.textContent='No paired workers found. Reload after discovery.';
 routeRows.forEach((r,i)=>{
 const row=document.createElement('div');row.className='routeRow';row.tabIndex=-1;row.draggable=!auto;
 row.innerHTML=(auto?'':'<span aria-hidden="true">⠿</span><b>'+(i+1)+'</b>')+'<div><strong>'+esc(r.name||r.id)+'</strong><small>'+esc([r.ip,r.status].filter(Boolean).join(' · '))+'</small></div>';
 if(!auto){
 for(const step of [-1,1]){
 const b=document.createElement('button');b.textContent=step<0?'↑':'↓';b.setAttribute('aria-label','Move '+(r.name||r.id)+(step<0?' up':' down'));
 b.disabled=!routeRows[i+step];b.onclick=()=>moveWorker(i,i+step,true);row.append(b)
 }
 row.ondragstart=e=>{routeDrag=i;e.dataTransfer.setData('text/plain',String(i));e.dataTransfer.effectAllowed='move'};
 row.ondragover=e=>{if(routeDrag>=0){e.preventDefault();row.classList.add('over')}};
 row.ondragleave=()=>row.classList.remove('over');
 row.ondragend=()=>{routeDrag=-1;row.classList.remove('over')};
 row.ondrop=e=>{e.preventDefault();row.classList.remove('over');moveWorker(routeDrag,i);routeDrag=-1}
 }
 routeList.append(row)
 })
}
routeSave.onclick=async()=>{
 const epoch=++routeEpoch;
 cacheBox.disabled=routeSave.disabled=routeMode.disabled=routeList.inert=true;routeNote('Saving…');
 try{
 cardPolicy=await request({action:'save-routing',mode:routeMode.value,tasks:taskSettings(),cacheAware:cacheBox.checked,order:routeRows.map(r=>r.id)},8000);cardEpoch++;if(lastSnapshot)render(lastSnapshot);
 if(epoch===routeEpoch)routeNote('Saved. New requests use this routing policy.')
 }catch(e){if(epoch===routeEpoch)routeNote(e.message)}
 finally{routeList.inert=false;if(epoch===routeEpoch)cacheBox.disabled=routeMode.disabled=routeSave.disabled=false}
};

function priorityRows(cfg,lastNodes,lastSnapshot){
 const rows=new Map(),order=cfg.order||[];
 const local=lastNodes.find(n=>n.identityVerification==='local')?.hostUuid;
 for(const m of lastSnapshot?.members||[])if(m.state==='member'&&m.nodeUuid&&m.nodeUuid!==local&&m.ipAddress!=='127.0.0.1')
 rows.set(m.nodeUuid,{id:m.nodeUuid,name:m.name,ip:m.ipAddress,status:pauseLabel(lastSnapshot?.workerPauses?.[m.nodeUuid])||'Offline'});
 for(const n of lastNodes)if(n.identityVerification==='pinned'&&n.hostUuid)
 rows.set(n.hostUuid,{id:n.hostUuid,name:n.name,ip:n.ipAddress,status:pauseLabel(lastSnapshot?.workerPauses?.[n.hostUuid])||(nodeIsActive(n,lastSnapshot?.jobs||[])?'Busy':'Paired')});
 for(const id of order)if(!rows.has(id)&&id!==local)rows.set(id,{id,name:id,ip:'',status:'Unavailable'});
 function rank(r){
 const i=order.indexOf(r.id),j=['joegaming','megandesktop','poppy'].indexOf((r.name||'').toLowerCase());
 return i>=0?i:order.length+(j<0?3:j)
 }
 return [...rows.values()].sort((a,b)=>rank(a)-rank(b));
}
let cardPolicy=null,cardSaving=false,dragCard=null,cardEpoch=0,noticeTimer,dragFrame;
function cardNotice(text){
 clearTimeout(noticeTimer);$('priorityNotice').textContent=text;
 noticeTimer=setTimeout(()=>$('priorityNotice').textContent='',4000)
}
function bindCard(a,n,priorities){
 delete a.dataset.worker;a.classList.remove('reorderable');
 if(!cardPolicy||cardPolicy.mode==='automatic'||n.identityVerification!=='pinned'||!n.hostUuid)return;
 a.dataset.worker=n.hostUuid;a.classList.add('reorderable');
 const handle=document.createElement('button'),header=a.querySelector('.identity');
 handle.className='orderGrip';handle.title='Drag to change routing priority or use the up and down arrow keys';
 handle.setAttribute('aria-label','Move '+n.name+' in routing order');
 handle.innerHTML='<span aria-hidden="true">⠿</span>'+(1+priorities.get(n.hostUuid));
 a.querySelector('.name').before(handle);
 handle.onkeydown=e=>{
 if(!['ArrowUp','ArrowDown'].includes(e.key))return;
 e.preventDefault();
 const cards=[...$('nodes').querySelectorAll('article[data-worker]')];
 const target=cards[cards.indexOf(a)+(e.key==='ArrowUp'?-1:1)];
 if(target)saveCardOrder(a,target,true)
 };
 header.onpointerdown=e=>{
 if(cardSaving||dragCard||!e.isPrimary||e.button!==0||e.target.closest('button:not(.orderGrip),input,select,a,textarea')||
 (e.pointerType==='touch'&&!handle.contains(e.target)))return;
 dragCard={a,header,id:e.pointerId,x:e.clientX,y:e.clientY};
 };
}
function clearTarget(d){d.target?.classList.remove('dropBefore','dropAfter');d.target=null}
function dragOver(){
 const d=dragCard;if(!d?.moving)return;
 const main=$('overview').querySelector('main'),rect=main.getBoundingClientRect();
 if(d.cy<rect.top+34)main.scrollTop-=12;else if(d.cy>rect.bottom-34)main.scrollTop+=12;
 const target=document.elementFromPoint(d.cx,d.cy)?.closest('#nodes article[data-worker]');
 if(target!==d.target){
 clearTarget(d);
 if(target&&target!==d.a){
 d.target=target;
 target.classList.add(d.a.compareDocumentPosition(target)&4?'dropAfter':'dropBefore')
 }
 }
 dragFrame=requestAnimationFrame(dragOver)
}
window.addEventListener('pointermove',e=>{
 const d=dragCard;if(!d||d.id!==e.pointerId)return;
 d.cx=e.clientX;d.cy=e.clientY;
 if(d.moving||Math.hypot(d.cx-d.x,d.cy-d.y)<5)return;
 d.moving=true;d.header.setPointerCapture(d.id);d.a.classList.add('moving');dragOver()
});
function endCardDrag(e){
 const d=dragCard;if(!d||(e.pointerId!=null&&e.pointerId!==d.id))return;
 const target=d.moving&&e.type==='pointerup'&&document.elementFromPoint(e.clientX,e.clientY)?.closest('#nodes article[data-worker]');
 dragCard=null;cancelAnimationFrame(dragFrame);clearTarget(d);d.a.classList.remove('moving');
 if(target&&target!==d.a)saveCardOrder(d.a,target,false)
}
for(const event of ['pointerup','pointercancel','blur'])window.addEventListener(event,endCardDrag);
window.addEventListener('keydown',e=>{if(e.key==='Escape')endCardDrag(e)});
async function saveCardOrder(source,target,keyboard){
 if(cardSaving||!cardPolicy||cardPolicy.mode==='automatic')return;
 const id=source.dataset.worker,order=priorityRows(cardPolicy,lastNodes,lastSnapshot).map(r=>r.id);
 const from=order.indexOf(id),to=order.indexOf(target.dataset.worker);
 if(from<0||to<0||from===to)return;
 order.splice(to,0,order.splice(from,1)[0]);
 cardSaving=true;cardEpoch++;
 cardNotice('Saving routing order…');
 try{
 const latest=await request({action:'routing'},6000);
 if(latest.mode!==cardPolicy.mode||JSON.stringify(latest.order)!==JSON.stringify(cardPolicy.order)){
 cardPolicy=latest;render(lastSnapshot);cardNotice('Routing changed elsewhere. Review the new order and retry.');return
 }
 cardPolicy=await request({action:'save-routing',mode:latest.mode,cacheAware:latest.cacheAware,order},8000);
 render(lastSnapshot);
 const card=workerCards.get(id);card?.scrollIntoView({block:'nearest'});
 if(keyboard)card?.querySelector('.orderGrip')?.focus();
 cardNotice('Routing saved · '+(names.get(id)||id)+' is now #'+(to+1));
 }catch(err){cardNotice('Could not confirm routing change. '+err.message)}
 finally{cardSaving=false;cardEpoch++}
}

// Request Explorer start
function installExplorer(){
 const panel=$('exPanel'),note=$('exNote'),list=$('exRows'),usage=$('exUsage'),range=$('exRange'),group=$('exGroup');
 const body=$('exBody'),nav=$('exNav'),inputs=[...panel.querySelectorAll('#exQuery input,#exAdvanced input')];
 const manage=$('exManage'),mobileSort=$('exOrder'),status=$('exStatus');
 let clientSort='tokens',descending=true,returnRow='',clientLabel='';
 let epoch=0,offset=0,timer,ctrl,view='overview',selected='',sort='at',order='desc';
 const columns={at:'Time',client:'Client',worker:'Node',input:'Input',output:'Output',decode:'Tok/s',duration:'Duration',status:'Status'};
 function stamp(t){
  if(!t)return el('span','—');
  const date=new Date(t*1000),n=el('span',date.toLocaleTimeString(undefined,{hourCycle:'h23'}));
  n.append(el('small',date.toLocaleDateString(undefined,{month:'short',day:'numeric'})));n.title=when(t);return n
 }
 const when=t=>t?new Date(t*1000).toLocaleString():'—';
 function button(label,fn){const b=el('button',label);b.onclick=fn;return b}
 function tools(){const bar=el('div');bar.className='exTools';return bar}
 function field(label,type='text'){
  const n=el('input');n.type=type;n.placeholder=label;n.setAttribute('aria-label',label);n.autocomplete='off';return n
 }
 function reset(){for(const input of inputs)input.value='';status.value=clientLabel=''}
 $('exClient').oninput=()=>{clientLabel=''};
 function chips(){
  const target=$('exChips');target.replaceChildren();
  for(const input of [...inputs,status]){
   if(!input.value)continue;
   const value=input===status?status.selectedOptions[0].text:input===$('exClient')&&clientLabel?clientLabel:input.value;
   const label=(input===$('exClient')&&clientLabel?'Client':input.getAttribute('aria-label'))+': '+value;
   const chip=button(label+' ×',()=>{input.value='';if(input===$('exClient'))clientLabel='';load(0);$('exText').focus()});
   chip.title=label;chip.setAttribute('aria-label','Remove '+label);target.append(chip)
  }
 }
 function openView(name,start=0){
  view=name;panel.hidden=view==='overview';$('exWorkers').hidden=!panel.hidden;
  manage.hidden=view!=='clients';if(manage.hidden)manage.open=false;
  $('exOptions').hidden=view==='inspect';
  $('exQuery').hidden=$('exAdvanced').hidden=$('exStats').hidden=!['history','routing'].includes(view);
  $('exStats').open=view==='routing';
  for(const b of nav.children)b.setAttribute('aria-pressed',b.dataset.view===view);
  $('exHistory').hidden=!['history','routing'].includes(view);
  $('exToolbar').hidden=['settings','inspect'].includes(view);group.hidden=view!=='history';
  $('perfPage').scrollTop=0;load(start)
 }
 for(const b of nav.children)b.onclick=()=>openView(b.dataset.view);
 panel.close=()=>{selected=returnRow='';reset();openView('overview')};
 for(const [key,label] of Object.entries(columns)){
  const b=button(label,()=>{order=sort===key&&order==='desc'?'asc':'desc';sort=key;load(0)});
  b.dataset.key=key;$('exSort').append(b);
  for(const dir of ['desc','asc'])mobileSort.add(new Option('Sort: '+label+(dir==='desc'?' ↓':' ↑'),key+':'+dir))
 }
 mobileSort.onchange=()=>{[sort,order]=mobileSort.value.split(':');load(0)};
 const limit=25;
 function el(tag,text){const n=document.createElement(tag);n.textContent=text??'';return n}
 function clear(){
  epoch++;ctrl?.abort();clearTimeout(timer);list.replaceChildren();usage.replaceChildren();body.replaceChildren();
  $('exAdmin').replaceChildren();$('exTotals').replaceChildren();$('exChips').replaceChildren();
  note.textContent=$('exPage').textContent=$('exHealth').textContent='';$('exNext').disabled=$('exPrev').disabled=true;
 }
 async function api(path,body){
  const options={redirect:'error',cache:'no-store',signal:ctrl.signal,headers:{'X-Pair-WebUI':'1'}};
  if(body){options.method='POST';options.headers['Content-Type']='application/json';options.body=JSON.stringify(body)}
  const res=await fetch('/pair-ui/explorer/api/'+path,options);
  if(!res.ok)throw Error('History unavailable · HTTP '+res.status);
  return path.startsWith('export?')?res.blob():res.json()
 }
 function showUsage(data){
  const table=el('table'),thead=el('thead'),head=el('tr');thead.append(head);table.append(thead);
  for(const label of [view==='routing'?'Node':group.selectedOptions[0].text,'Requests','Errors','Retries','Prefill','Decode','Avg duration','TTFT','Input','Output','Cached',...(data.group==='node'?['Availability now']:[])])head.append(el('th',label));
  for(const v of data.rows){
   const tr=el('tr');tr.append(el('th',v.key));
   for(const x of [v.requests,v.errors,v.stats?v.retries:null,v.prefill||null,v.decode||null,v.avgDuration||null,v.avgTTFT||null,v.input||null,v.output||null,v.cacheSamples?v.cached:null])tr.append(el('td',pretty(x,3)));
   if(data.group==='node')tr.append(el('td',v.availability||'—'));
   table.append(tr)
  }
  $('exTotals').replaceChildren(data.rows.length?table:el('p','No reported samples'))
 }
 function diagnostics(target,r){
  const seconds=n=>n==null?null:pretty(n,4)+' s';
  const tech=el('details');tech.className='exTech';tech.append(el('summary','Technical details'));
  function fields(parent,values,title){
   const dl=el('dl');
   for(const [label,value] of Object.entries(values)){
    if(value==null||value===''||value==='—')continue;
    const pair=el('div');pair.append(el('dt',label),el('dd',value));dl.append(pair)
   }
   if(!dl.childElementCount)return;
   if(title)parent.append(el('h3',title));parent.append(dl)
  }
  const model=r.actualModel||r.model||r.requestedModel;
  const client=r.client||r.sourceIP||r.clientId||r.source;
  const node=id=>id?workerTitle(id):null;
  const retries=r.retries>0?r.retries:null;
  const flags=['redacted','truncated','incomplete'].filter(k=>r[k]);
  const head=el('div');head.className='exFacts';target.append(head);
  fields(head,{Client:client,Node:node(r.worker),Engine:r.engine,Status:r.status,Started:when(r.at)});
  if(model){const m=el('div');m.append(el('small',r.actualModel?'Model':r.model?'Recorded model':'Requested model'),el('span',model));head.append(m)}
  if(r.requestedModel&&r.requestedModel!==model)head.append(el('small','Requested: '+r.requestedModel));
  if(r.purpose)head.append(el('p',r.purpose));
  for(const warning of [r.errorDetail,retries&&'Retries: '+retries,...flags])if(warning)head.append(el('strong',warning));
  fields(head,{Duration:seconds(r.duration),'First token':seconds(r.first),'Queue wait':seconds(r.queueWait),'Input tokens':pretty(r.input),'Output tokens':pretty(r.output),Cached:pretty(r.cached),'Prefill · tok/s':pretty(r.prefill,2),'Decode · tok/s':pretty(r.decode,2)});
  fields(tech,{'Request ID':r.id,Finished:when(r.endAt),Endpoint:[r.method,r.path].filter(Boolean).join(' '),Trace:r.trace,Capture:r.level,Source:r.source!==client?r.source:null,'Peer IP':r.sourceIP!==client?r.sourceIP:null,'Context capacity':pretty(r.contextCapacity),'TTFB · since capture':seconds(r.ttfb),'TTFT · since proxy dispatch':seconds(r.first),'Request bytes':pretty(r.requestBytes),'Response bytes':pretty(r.responseBytes)});
  fields(tech,{'Requested node':node(r.requestedWorker),Route:r.route,Reason:r.routeReason,Affinity:r.affinity==null?null:r.affinity?'Yes':'No','Retried from':r.retriedFrom?.map(node).join(', '),'Model source':r.actualModelSource,'Context source':r.contextSource,'Queue source':r.queueSource},'Routing');
  for(const [i,a] of (r.attempts||[]).entries())fields(tech,{Node:node(a.worker),Status:a.status,Reason:a.reason,Error:a.error,'Total elapsed · all attempts':seconds(a.duration),'Duration source':a.durationSource},'Attempt '+(i+1));
  return tech
 }
 function conversation(target,request,response){
  function parse(s){try{return JSON.parse(s)}catch{return null}}
  function turn(role,value){
   if(value==null||value==='')return;
   target.append(el('b',role),el('pre',typeof value==='string'?value:JSON.stringify(value,null,2)))
  }
  function message(m){
   if(!m)return;
   turn([m.role==='assistant'||!m.role?'Assistant':m.role,m.name,m.tool_call_id].filter(Boolean).join(' · '),m.content);
   turn('Tool calls',m.tool_calls||m.function_call)
  }
  const req=parse(request),res=parse(response);
  const main=target,history=el('details'),messages=Array.isArray(req?.messages)?req.messages:[];
  history.append(el('summary','Other messages & tools'));
  const last=messages.findLastIndex(m=>m?.role==='user');
  target=history;
  turn('System',req?.system||req?.instructions);turn('Tools',req?.tools);
  messages.forEach((m,i)=>{if(i!==last)message(m)});
  target=main;
  turn('Input',req?.prompt??req?.input);
  if(last>=0){turn('Prompt',messages[last].content);turn('Tool calls',messages[last].tool_calls||messages[last].function_call)}
  const beforeReply=main.childElementCount;
  if(Array.isArray(res?.choices))for(const c of res.choices){message(c?.message);turn('Assistant',c?.text)}
  turn('Assistant',res?.output??res?.content);
  // Accumulate streamed deltas by choice and tool index, never one DOM node per token.
  if(!res&&response){
   const streams=new Map();
   for(const line of response.split(/\r?\n/)){
    if(!line.startsWith('data:'))continue;
    const event=parse(line.slice(5));if(!Array.isArray(event?.choices))continue;
    for(const c of event.choices){
     if(!c)continue;
     const index=c.index??0,d=c.delta||{};
     if(!streams.has(index))streams.set(index,{text:[],calls:new Map()});
     const stream=streams.get(index);stream.text.push(d.content??c.text??'');
     if(Array.isArray(d.tool_calls))for(const call of d.tool_calls){
      const key=call?.index??0,fn=call?.function;if(!fn)continue;
      if(!stream.calls.has(key))stream.calls.set(key,[]);
      stream.calls.get(key).push(fn.name||'',fn.arguments||'')
     }
    }
   }
   for(const stream of streams.values()){
    turn('Assistant · stream',stream.text.join(''));
    for(const parts of stream.calls.values())turn('Tool call',parts.join(''))
   }
  }
  if(response&&main.childElementCount===beforeReply)main.append(el('small','See Response · raw for the recorded reply.'));
  if(history.childElementCount>1)main.append(history)
 }
 function exchange(r){
  const entry=el('details'),summary=el('summary'),content=el('div');
  const line=el('span');line.className='exGrid';
  function pair(title,sub){
   const cell=el('span',title||'—');if(sub)cell.append(el('small',sub));cell.title=[title,sub].filter(Boolean).join(' · ');return cell
  }
  const duration=pair(!r.duration?'—':r.duration<0.001?'<1 ms':pretty(r.duration,3)+' s',r.duration>=10?'Slow':'');
  if(r.duration>=10)duration.className='slow';
  const failure=/^HTTP \d{3}$|^Timed out$|^Cancelled$/.test(r.status)?r.status:'Error';
  const badge=el('span',r.incomplete?'Incomplete':!r.status?'—':r.ok?'OK':failure);
  badge.title=r.status||'';
  badge.className='outcome '+(r.incomplete?'partial':!r.status?'':r.ok?'success':'failure');
  // The list endpoint serializes unreported counters as zero, unlike detail.
  line.append(stamp(r.at),pair(r.client||r.source,r.actualModel||r.model||r.requestedModel),pair(r.worker&&workerTitle(r.worker),r.engine),el('span',pretty(r.input||null)),el('span',pretty(r.output||null)),el('span',pretty(r.decode||null,2)),duration,badge);
  Array.from(line.children).forEach((cell,i)=>cell.dataset.label=Object.values(columns)[i]);
  summary.dataset.id=r.id;summary.append(line);
  if(view==='routing')summary.append(el('small',[r.source,r.trace,r.purpose,r.route,r.retries?'Retries: '+r.retries:null].filter(Boolean).join(' · ')));
  entry.append(summary,content);
  entry.ontoggle=()=>{content.replaceChildren();if(entry.open){selected=r.id;detail(content,r.id)}};
  return entry
 }
 async function detail(content,id){
   const marker=el('p','Loading exchange…');content.append(marker);
   try{
    const {request,response,requestPreview,responsePreview,...r}=await api('requests/'+encodeURIComponent(id));
    if(!marker.isConnected)return;
    const bar=tools();content.replaceChildren(bar);
    if(view!=='inspect')bar.append(button('Inspect request',()=>{selected=id;openView('inspect');body.querySelector('input')?.focus()}));
    if(r.trace)bar.append(button('Show trace',()=>{reset();$('exTrace').value=r.trace;openView('history')}));
    const tech=diagnostics(content,r);
    if(request||response){
     try{conversation(content,request,response)}catch{content.append(el('p','Unrecognized conversation format. See raw bodies.'))}
    }else if(!requestPreview&&!responsePreview){
     content.append(el('p',r.level==='detailed'?'Detailed logging saved metrics only. No prompt or reply was recorded.':'No prompt or reply is available for this request.'))
    }
    for(const [label,value] of [['Request · preview',requestPreview],['Response · preview',responsePreview],['Request · raw',request],['Response · raw',response],['Metadata · JSON',JSON.stringify(r,null,2)]]){
     if(!value)continue;
     if(label.endsWith('preview')){content.append(el('b',label),el('pre',value));continue}
     const raw=el('details');raw.append(el('summary',label),el('pre',value));
     if(label==='Metadata · JSON')tech.append(raw);else content.append(raw)
    }
    content.append(tech);
    for(const action of ['replay','delete']){
     const b=el('button',action==='delete'?'Delete request':'Replay request');bar.append(b);
     if(action==='delete')b.className='danger';else b.disabled=!!(r.method!=='POST'||!['/v1/chat/completions','/v1/completions','/v1/embeddings','/v1/responses','/v1/messages'].includes(r.path)||r.incomplete||r.truncated||r.redacted||!request);
     b.onclick=async()=>{
      if(!confirm((action==='delete'?'Permanently delete this exchange?':'Send this request again through normal routing? This uses inference. No tools will run.')+'\n'+r.id))return;
      b.disabled=true;
      try{const reply=await api(action,{id:r.id,confirm:r.id});if(!b.isConnected)return;
       if(action==='delete'){selected='';openView(view==='inspect'?'history':view)}else content.prepend(el('b','Replay · HTTP '+reply.status),el('pre',reply.response))
      }catch(e){bar.append(el('strong',e.message))}finally{b.disabled=false}
     }
    }
   }catch(e){if(marker.isConnected)marker.textContent=e.message;else content.append(el('strong',e.message))}

 }
 async function save(path,payload){
  const body=view==='clients'?$('exAdmin'):$('exBody');
  const ticket=epoch;note.textContent='Saving…';body.inert=true;
  try{
   await api(path,payload);
   if(ticket!==epoch)return;
   body.inert=false;await load(0);
   if(epoch===ticket+1&&!note.textContent)note.textContent='Saved.'
  }catch(e){if(ticket===epoch){body.inert=false;note.textContent='Could not save. Check the values and refresh before retrying. '+e.message}}
 }
 function settings(policy){
  const level=el('select'),days=field('Retention days','number'),bar=tools();
  level.setAttribute('aria-label','Logging level');
  const modes={off:'Off · no new usage',basic:'Basic · aggregate only',detailed:'Detailed · metadata only',debug:'Debug · content previews',full:'Full Trace · complete bodies'};
  for(const [key,label] of Object.entries(modes))level.add(new Option(label,key));
  level.value=policy.level;days.min=0;days.max=106751;days.required=true;days.value=policy.retentionDays;
  const apply=button('Save settings',()=>{
   if(!days.reportValidity()||!level.value)return;
   const retentionDays=days.valueAsNumber,full=level.value==='full';
   if(full&&!confirm('Store full requests and responses locally? Prompts, tool data and replies can contain sensitive information. Authorized administrators can view and export them.'))return;
   if(retentionDays&&retentionDays!==policy.retentionDays&&!confirm('Permanently delete stored exchanges older than '+retentionDays+' days now and automatically in future? This cannot be undone.'))return;
   save('settings',{level:level.value,retentionDays,confirmFull:full})
  });
  level.disabled=days.disabled=apply.disabled=policy.locked;
  const retention=el('label','Retention · days');retention.append(days);
  bar.append(level,retention,apply);
  body.append(el('h3','Local capture & storage'),el('p',policy.locked?'Locked off by the gateway.':'Current: '+modes[policy.level]),bar,
   el('p','0 keeps exchanges until manually deleted. Changing capture level alone does not erase older records. Worker charts have separate 30-day retention.'),
   el('p','Debug previews and Full Trace may contain private content. Use Detailed for diagnostics without bodies.'))
 }
 function clients(rows,admin){
  const table=el('table'),head=el('thead'),labels=el('tr'),aliases=new Map(admin.aliases.map(a=>[a.clientId,a.name]));
  const body=$('exAdmin'),items=el('tbody'),total=rows.reduce((sum,v)=>sum+(v.tokens||0),0);
  head.append(labels);table.append(head,items);table.setAttribute('aria-label','Client usage');
  const fields={key:'Client',sourceIP:'Source',share:'Token share',tokens:'Tokens',requests:'Requests',errors:'Errors',lastActive:'Last active',trend:'Trend',action:''};
  const records=new Map(),picker=el('select');picker.setAttribute('aria-label','Sort clients');
  picker.onchange=()=>{const [key,dir]=picker.value.split(':');clientSort=key;descending=dir==='desc';rank()};
  function rank(){
   const sign=descending?-1:1;
   picker.value=clientSort+':'+(descending?'desc':'asc');
   const missing=value=>value==null||value===''||(!value&&['tokens','lastActive'].includes(clientSort));
   rows.sort((a,b)=>{
    const x=a[clientSort],y=b[clientSort];
    if(missing(x)||missing(y))return Number(missing(x))-Number(missing(y));
    return sign*(typeof x==='string'?x.localeCompare(y,undefined,{numeric:true}):x-y)
   });
   rows.forEach((v,i)=>{const tr=records.get(v);tr.querySelector('em').textContent=i+1;items.append(tr)});
   for(const b of labels.querySelectorAll('button')){
    const key=b.dataset.key,active=key===clientSort;
    b.textContent=fields[key]+(active?(descending?' ↓':' ↑'):'');
    b.parentElement.setAttribute('aria-sort',active?(descending?'descending':'ascending'):'none')
   }
  }
  for(const [key,label] of Object.entries(fields)){
   const th=el('th');labels.append(th);
   if(['share','trend','action'].includes(key)){th.textContent=label;continue}
   const b=button(label,()=>{descending=clientSort===key?!descending:!['key','sourceIP'].includes(key);clientSort=key;rank()});
   b.dataset.key=key;th.append(b);
   for(const dir of ['desc','asc'])picker.add(new Option('Sort: '+label+(dir==='desc'?' ↓':' ↑'),key+':'+dir))
  }
  const id=field('Client ID for alias'),name=field('Friendly name');
  function edit(clientId){manage.open=true;id.value=clientId;name.value=aliases.get(clientId)||'';name.focus()}
  for(const v of rows){
   const tr=el('tr'),who=el('th'),activity=el('td'),action=el('td'),identity=el('details'),title=el('summary');
   records.set(v,tr);identity.className='identity';title.append(el('em'),el('b',v.key));title.title=v.key;
   identity.append(title,el('code',v.clientId||'—'));who.append(identity);
   for(const [label,value] of Object.entries({'Client':v.key,'Peer IP':v.sourceIP,'Key':v.keyName,'App · unverified':v.appId,'User':v.userName,'Input':pretty(v.input||null),'Output':pretty(v.output||null),'Decode · tok/s':pretty(v.decode||null,2),'Avg · s':pretty(v.avgDuration||null,3)}))identity.append(el('div',label+': '+(value||'—')));
   if(v.clientId){
    identity.append(button('Alias',()=>edit(v.clientId)));
    action.append(button('History',()=>{reset();$('exClient').value=v.clientId;clientLabel=v.key;openView('history')}))
   }
   const share=el('td','—'),last=el('td');last.append(stamp(v.lastActive));
   if(total&&v.tokens){
    const meter=el('span'),pct=v.tokens/total*100;meter.className='share';meter.style.setProperty('--share',pct+'%');
    share.replaceChildren(meter,el('span',pct<0.1?'<0.1%':pretty(pct,1)+'%'))
   }
   const buckets=(v.trend||[]).slice(-24),peak=Math.max(1,...buckets.map(x=>x.requests));
   if(buckets.length){
    const trend=el('details'),spark=el('summary');spark.setAttribute('aria-label','Activity for '+v.key);trend.append(spark);
    for(const x of buckets){
     const bar=el('i');bar.style.height=Math.max(2,24*x.requests/peak)+'px';
     bar.title=when(x.at)+' · '+pretty(x.requests)+' requests · '+pretty(x.tokens)+' tokens';spark.append(bar);trend.append(el('div',bar.title))
    }
    activity.append(trend)
   }else activity.textContent='—';
   const errors=el('td',pretty(v.errors));if(v.errors)errors.className='failed';
   tr.append(who,el('td',v.sourceIP||'—'),share,el('td',pretty(v.tokens||null)),el('td',pretty(v.requests)),errors,last,activity,action);
   Array.from(tr.children).forEach((cell,i)=>cell.dataset.label=Object.values(fields)[i])
  }
  rank();
  if(rows.length)usage.append(picker);
  usage.append(rows.length?table:el('p','No client activity in this range.'));
  if(rows.length)usage.append(el('p','Share of reported tokens · Expand names for details or trends for the last 24 recorded buckets. A dash means no reported value.'));
  const alias=tools();alias.append(id,name,button('Save alias',()=>{
   if(!id.value.trim())return id.focus();
   if(!name.value.trim()&&!confirm('Remove alias for '+id.value.trim()+'?'))return;
   save('clients',{action:'alias',clientId:id.value.trim(),name:name.value.trim()})
  }));
  body.append(el('h3','Client aliases'),alias,el('p','Leave the name empty to remove an alias. An IP identifies a peer, not a person.'));
  for(const [clientId,label] of aliases)body.append(button(label+' · '+clientId,()=>edit(clientId)));
  const keys=tools(),label=field('Key name'),secret=field('Generated inference key','password');secret.autocomplete='new-password';
  keys.append(label,secret,button('Add key',()=>{
   if(!label.value.trim())return label.focus();
   const key=secret.value;secret.value='';
   if(!/^[!-~]{32,256}$/.test(key)){note.textContent='Use a generated key of 32–256 printable ASCII characters without spaces.';return}
   save('clients',{action:'addKey',name:label.value.trim(),key})
  }));
  body.append(el('h3','Named inference keys'),el('p','Inference only. Supply a unique, randomly generated token (32–256 printable ASCII characters, no spaces). Keep your own copy; it cannot be shown again.'),keys);
  for(const k of admin.keys){
   const row=tools();row.append(el('b',k.name),button('Revoke',()=>{
    if(confirm('Revoke inference access for '+k.name+'?'))save('clients',{action:'revokeKey',id:k.id})
   }));body.append(row)
  }
 }
 async function load(start){
  body.inert=$('exAdmin').inert=false;
  clear();if(panel.hidden||!signedIn)return;
  const ticket=epoch;ctrl=new AbortController();
  if(view==='inspect'){
   const id=field('Request ID'),bar=tools(),result=el('div');id.value=selected;
   const inspect=()=>{selected=id.value.trim();load(offset)};
   id.onkeydown=e=>{if(e.key==='Enter')inspect()};
   bar.append(id,button('Inspect',inspect),button('Back to history',()=>{returnRow=selected;openView('history',offset)}));
   body.append(bar,result);if(selected)await detail(result,selected);else result.append(el('p','Expand a request in History or enter its ID.'));return
  }
  for(const b of $('exSort').children){
   const key=b.dataset.key;b.textContent=columns[key]+(sort===key?(order==='asc'?' ↑':' ↓'):'');
   b.setAttribute('aria-label',columns[key]+(sort===key?(order==='asc'?', ascending':', descending'):''))
  }
  mobileSort.value=sort+':'+order;if(!$('exHistory').hidden)chips();
  offset=start;note.textContent='Reading history…';
  const query=new URLSearchParams({range:range.value,offset,limit,status:$('exStatus').value});
  const filters={trace:$('exTrace').value,text:$('exText').value,clientId:$('exClient').value,worker:$('exWorker').value,model:$('exModel').value,sort,order};
  try{
   const h=await api('health').catch(()=>null);if(ticket!==epoch)return;
   $('exHealth').textContent=h?[!h.enabled?'Capture off':h.loaded?'Capture on':'Storage unavailable or loading',h.records+' stored',pretty(h.diskBytes/1048576,2)+' MiB',h.pending+' queued',h.dropped+' dropped',h.pressureDrops+' pressure losses',h.writeFailures+' write failures',h.badRecords+' unreadable',h.incomplete+' incomplete'].join(' · '):'Storage health unavailable';
   if(view==='settings'){
    const policy=await api('settings');if(ticket===epoch){note.textContent='';settings(policy)}return
   }
   const statsPath='usage?range='+range.value+'&group='+(view==='clients'?'client':view==='routing'?'node':group.value);
   if(view==='clients'){
    // Key revocation must still work when capture or usage storage is unavailable.
    const [stats,admin]=await Promise.all([api(statsPath).catch(()=>null),api('clients')]);
    if(ticket===epoch){
     note.textContent=stats?'':'Usage unavailable. Client management remains available.';
     clients(stats?.rows||[],admin);if(!stats)usage.replaceChildren()
    }
    return
   }
   const [data,stats]=await Promise.all([api('search?'+query,filters),api(statsPath)]);
   if(ticket!==epoch)return;showUsage(stats);
   if(view==='routing')body.append(el('h3','Route decisions'),el('p','Expand a request for the requested target, selected engine, queue time and attempt log. Availability is current; counts cover the selected range.'));
   if(!data.requests.length&&offset&&data.total)return load(0);
   list.replaceChildren(...data.requests.map(exchange));note.textContent=data.total?'':'No matching requests';
   if(returnRow){
    const row=Array.from(list.children).find(n=>n.firstChild.dataset.id===returnRow);
    row?.firstChild.focus();returnRow=''
   }
   $('exPage').textContent=data.total?`${offset+1}–${offset+data.requests.length} of ${data.total}`:'0 requests';
   $('exPrev').disabled=!offset;$('exNext').disabled=offset+limit>=data.total
  }catch(e){if(ticket===epoch)note.textContent=e.message}
  if(ticket===epoch&&range.value==='live'&&!$('exHistory').hidden)timer=setTimeout(function tick(){
   if(document.hidden||list.querySelector('details[open]')||offset||inputs.includes(document.activeElement))timer=setTimeout(tick,10000);else load(0)
  },10000)
 }
 $('exReset').onclick=()=>{reset();load(0)};
 range.onchange=group.onchange=$('exSearch').onclick=$('exRefresh').onclick=$('exStatus').onchange=()=>load(0);
 for(const input of inputs)input.onkeydown=e=>{if(e.key==='Enter')load(0)};
 $('exNext').onclick=()=>load(offset+limit);$('exPrev').onclick=()=>load(Math.max(0,offset-limit));
 $('exExport').onclick=async()=>{
  try{const blob=await api('export?range='+range.value),a=el('a');a.href=URL.createObjectURL(blob);a.download='pair-history.json';a.click();setTimeout(()=>URL.revokeObjectURL(a.href),30000)}catch(e){note.textContent=e.message}
 }
}
if(typeof document!=='undefined'&&$('exPanel'))installExplorer();
// Request Explorer end
let powerRules={},powerEpoch=0;
async function loadPower(epoch){
 const v=++powerEpoch;
 $('wakeNode').replaceChildren();
 $('wakeNote').textContent='Loading…';
 $('wakeSave').disabled=$('wakeNow').disabled=true;
 try{
 const cfg=await request({action:'power'},6000);
 if(v!==powerEpoch||epoch!==routeEpoch)return;
 powerRules=cfg;
 for(const r of routeRows)if(lastSnapshot?.members?.some(m=>m.nodeUuid===r.id&&m.state==='member'))
 $('wakeNode').add(new Option(r.name||r.id,r.id));
 showPower()
 }catch(e){$('wakeNote').textContent=e.message}
}
function showPower(){
 const id=$('wakeNode').value,r=powerRules[id];
 $('wakeMac').value=r?.MAC||'';$('wakeModels').value=(r?.Models||[]).join(', ');$('wakeAuto').checked=!!r?.Auto;
 $('wakeNote').textContent=id?'':'No paired workers found';
 $('wakeSave').disabled=!id;
 $('wakeNow').disabled=!r?.MAC||!!lastSnapshot?.workerPauses?.[id]||lastNodes.some(n=>n.hostUuid===id)
}
$('wakeNode').onchange=showPower;
for(const k of ['wakeMac','wakeModels','wakeAuto'])$(k).oninput=()=>{$('wakeNow').disabled=true;$('wakeNote').textContent='Unsaved changes'};
async function changePower(send){
 const node=$('wakeNode').value;
 if(!node)return;
 const epoch=++powerEpoch;
 const controls=['wakeNow','wakeSave','wakeNode','wakeMac','wakeModels','wakeAuto'];
 controls.forEach(id=>$(id).disabled=true);
 try{
 const data=await request(send?{action:'wake',node}:{action:'save-power',node,address:$('wakeMac').value.trim(),model:$('wakeModels').value.trim(),auto:$('wakeAuto').checked},8000);
 if(epoch!==powerEpoch)return;
 if(!send)powerRules=data;
 showPower();$('wakeNote').textContent=send?'Wake requested. Repeated packets are suppressed for three minutes.':'Power settings saved.'
 }catch(e){$('wakeNote').textContent=e.message}
 finally{controls.filter(id=>id!=='wakeNow').forEach(id=>$(id).disabled=false)}
}
$('wakeSave').onclick=()=>changePower(false);
$('wakeNow').onclick=()=>changePower(true);

let perfData,perfEpoch=0,clearingHistory=false;
$('perfResults').onclick=async e=>{
 const b=e.target.closest('button.clearHistory');
 if(!b||clearingHistory)return;
 const id=b.dataset.worker;
 if(!id)return;
 const scope=id.endsWith('#basalt')?'Host GPU and pause history will be kept.':'This includes host GPU and pause history.';
 if(!confirm('Permanently remove all retained performance history for '+workerTitle(id)+'?\n'+id+'\n\nThis clears up to 30 days across all time ranges. '+scope+' It cannot be undone. Pairing and routing stay unchanged. Active workers can reappear with new samples.'))return;
 clearingHistory=true;b.disabled=true;
 try{await request({action:'clear-history',node:id,confirm:id},30000);perfData=null;$('perfResults').replaceChildren();await loadPerformance()}
 catch(err){$('perfStatus').textContent=err.message}
 finally{clearingHistory=false;b.disabled=false}
};
function hidePerformance(){$('exPanel').close?.();$('perfPage').hidden=true;$('perfTab').setAttribute('aria-pressed','false');perfEpoch++}
$('perfTab').onclick=()=>{
 for(const k of ['overview','settingsPage','chat'])$(k).hidden=true;
 for(const k of ['prefs','overviewTab','chatTab'])$(k).setAttribute('aria-pressed','false');
 $('perfPage').hidden=false;$('perfTab').setAttribute('aria-pressed','true');loadPerformance()
};
function perfHost(id){return id.endsWith('#basalt')?id.slice(0,-7):id}
function workerTitle(id){if(id.endsWith('#basalt'))return workerTitle(perfHost(id))+' · Basalt';return names.get(id)||lastSnapshot?.members?.find(m=>m.nodeUuid===id)?.name||id}
async function loadPerformance(){
 const epoch=++perfEpoch;
 $('perfStatus').textContent='Loading history…';
 try{
 const r=await fetch('/pair-ui/performance?range='+$('perfRange').value,{headers:{'X-Pair-WebUI':'1'},redirect:'error',signal:AbortSignal.timeout(12000)});
 if(!r.ok)throw Error('History unavailable · HTTP '+r.status);
 const data=await r.json();if(epoch!==perfEpoch)return;
 perfData=data;
 const pick=$('perfNode'),old=perfHost(pick.value);
 pick.replaceChildren(new Option('All workers',''));
 // One selector entry per host UUID. Never merge unrelated hosts by display name.
 const ids=new Set(Object.values(data.rows).flatMap(v=>Object.keys(v).map(perfHost)));
 for(const id of ids)pick.add(new Option(workerTitle(id),id));
 if(ids.has(old))pick.value=old;
 drawPerformance()
 }catch(e){if(epoch===perfEpoch){perfData=null;$('perfStatus').textContent=e.message;$('perfResults').replaceChildren()}}
}
$('perfRange').onchange=$('perfRefresh').onclick=loadPerformance;
$('perfNode').onchange=drawPerformance;
setInterval(()=>{if(signedIn&&!document.hidden&&!$('perfPage').hidden)loadPerformance()},30000);
function perfSum(rows){
 const out={};
 for(const row of rows)for(const [k,v] of Object.entries(row))if(typeof v==='number'&&k!=='At')out[k]=(out[k]||0)+v;
 return out
}
function mean(v,k,count){return v[count]?v[k]/v[count]:null}
function pretty(n,d=1){return n==null?'—':n.toLocaleString(undefined,{maximumFractionDigits:d})}
function trend(title,unit,series,k,count,color){
 const {now,span,step}=perfData;
 const vals=series.map(([at,v])=>[+at,count?mean(v,k,count):v[k]]).filter(x=>x[1]!=null);
 const peak=Math.max(1,...vals.map(x=>x[1]));
 const label=t=>new Date(t*1000).toLocaleString(undefined,span>86400?{month:'short',day:'numeric',hour:'2-digit'}:{hour:'2-digit',minute:'2-digit'});
 const bars=vals.map(([t,n])=>{
 const x=Math.max(0,600*(t-now+span)/span),height=100*n/peak;
 return '<rect x="'+x+'" y="'+(105-height)+'" width="'+Math.max(1,600*step/span-2)+'" height="'+Math.max(.8,height)+'" rx="1" fill="'+color+'"><title>'+esc(label(t)+' · '+pretty(n)+' '+unit)+'</title></rect>'
 }).join('');
 return '<section><div><b>'+title+'</b><small>'+(bars?'Peak '+pretty(Math.max(...vals.map(x=>x[1])))+' '+unit:'No samples')+'</small></div><svg viewBox="0 0 600 110" preserveAspectRatio="none" aria-label="'+title+'"><path d="M0 5H600M0 55H600M0 105H600" stroke="#383838"/>'+bars+'</svg><div><small>'+esc(label(now-span))+'</small><small>Now</small></div></section>'
}
function showBenchmarks(){
 const results=[];
 for(const [id,b] of Object.entries(lastSnapshot?.basalt||{})){
 const trials=b.Results||[];
 const best=trials.length===2?[...trials].sort((x,y)=>x.Seconds-y.Seconds)[0]:null;
 for(const x of trials)results.push('<tr><th>'+esc(workerTitle(id))+'</th><td>'+esc(x.Engine)+(x===best?' · fastest':'')+'</td><td>'+esc(x.Model)+'</td><td>'+pretty(x.Prefill||null)+'</td><td>'+pretty(x.Decode||null)+'</td><td>'+pretty(x.Seconds,2)+'</td><td>'+esc(new Date(x.At*1000).toLocaleString())+'</td></tr>')
 }
 $('benchmarks').innerHTML='<h3>Latest engine comparison</h3>'+(results.length?'<div class=perfTable><table><thead><tr><th>Worker</th><th>Engine</th><th>Model</th><th>Prefill t/s</th><th>Decode t/s</th><th>Elapsed (s)</th><th>Tested</th></tr></thead><tbody>'+results.join('')+'</tbody></table></div>':'<p>To compare, start managed Strata and choose Basalt → Benchmark both engines in the desktop tray. Results appear while the worker is connected.</p>')
}
function historyButton(key){
 return '<button type="button" title="Remove worker history" class="clearHistory" data-worker="'+esc(key)+'" aria-label="Remove history for '+esc(workerTitle(key))+'"><svg aria-hidden="true" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><path d="M3 6h18M9 6V3h6v3M5 6l1 15h12l1-15M10 10v7m4-7v7"/></svg></button>'
}
function drawPerformance(){
 if(typeof document!=='undefined')showBenchmarks();
 if(!perfData)return;
 const id=$('perfNode').value,host=perfHost(id),group=new Map(),series=[],pauses=new Map();
 for(const [at,items] of Object.entries(perfData.rows)){
  // Aggregate a selected machine across engines; keep exact engine drill-down separate.
  const rows=Object.values(items).filter(v=>!id||(id===host?perfHost(v.ID)===host:v.ID===id));
  for(const v of rows){
   if(!group.has(v.ID))group.set(v.ID,[]);
   group.get(v.ID).push(v)
  }
  // Basalt shares the host's hardware, but its request counters are independent.
  if(id!==host&&items[host]){
   const {GPU,VRAM,Samples,Paused}=items[host];
   rows.push({ID:host,GPU,VRAM,Samples,Paused})
  }
  for(const v of rows)if(v.Paused)pauses.set(v.ID,(pauses.get(v.ID)||0)+v.Paused);
  if(rows.length)series.push([at,perfSum(rows)]);
 }
 const total=perfSum(series.map(x=>x[1]));
 $('perfStatus').textContent='Updated '+new Date(perfData.now*1000).toLocaleTimeString()+' · '+perfData.step/60+' min intervals · 30-day retention';
 if(!series.length){$('perfResults').textContent='No history yet. Run a chat through Icarus to collect timings.';return}
 const stats=[['Completed',total.Requests||0],['Avg prefill',mean(total,'Prefill','Prefills'),'tok/s'],['Avg decode',mean(total,'Decode','Decodes'),'tok/s'],['First output',mean(total,'First','Streams'),'s'],['Output tokens',total.Usage?total.Output:null]];
 const tile=stats.map(([label,n,unit])=>'<section><small>'+label+'</small><strong>'+pretty(n,2)+' <small>'+(unit||'')+'</small></strong></section>').join('');
 const charts=[['Prefill','tok/s','Prefill','Prefills','#57b4ff'],['Decode','tok/s','Decode','Decodes','#94ce32'],['GPU utilization','%','GPU','Samples','#b58cf6'],['VRAM used','%','VRAM','Samples','#32c8b1']].map(([label,u,k,c,color])=>trend(label,u,series,k,c,color)).join('');
 // Keep telemetry in the charts even when a machine served no requests.
 const active=new Map();
 for(const [key,values] of group){
  const v=perfSum(values);
  if(v.Requests||v.Retries||v.Failures)active.set(key,v)
 }
 const rows=[...active].map(([key,v])=>{
 const machine=perfHost(key);
 const paused=key!==machine&&active.has(machine)?null:pauses.get(machine)||0;
 return '<tr><th>'+esc(workerTitle(key))+'</th>'+[v.Requests,mean(v,'Prefill','Prefills'),mean(v,'Decode','Decodes'),mean(v,'First','Streams'),v.Usage?v.Input:null,v.Usage?v.Output:null,v.Affinity,v.CacheReports?v.Cached:null,v.Retries,v.Failures,paused].map(n=>'<td>'+pretty(n,2)+'</td>').join('')+'<td>'+historyButton(key)+'</td></tr>'
 }).join('');
 const empty='<p>No request activity in this time range.'+(id?' Paused ~'+pretty(pauses.get(host)||0)+' min. '+historyButton(id):' Select a worker to view its pause history.')+'</p>';
 const table=rows?'<table><thead><tr>'+['Worker','Done','Prefill t/s','Decode t/s','First (s)','Input','Output','Affinity','Cached tokens','Retries','Incomplete','Paused ~min','History'].map(x=>'<th>'+x+'</th>').join('')+'</tr></thead><tbody>'+rows+'</tbody></table>':empty;
 $('perfResults').innerHTML='<div class=perfStats>'+tile+'</div><div class=perfPlots>'+charts+'</div><h3>Worker breakdown</h3><div class=perfTable>'+table+'</div><p>Affinity counts matching conversation routes. Cached tokens and speeds use engine reports. First output measures streaming requests. Retries are grouped under the final worker. Incomplete counts unreadable or interrupted observed responses. GPU and pause samples are taken once a minute. Pause time appears once per machine, on the base row when both engines are listed. Dashes indicate missing data.</p>'
}

// Model aliases
let catalogRevision='',catalogSaving=false;
const aliasEngines={auto:'Automatic',strata:'Strata',basalt:'Basalt',ollama:'Ollama',lmstudio:'LM Studio',llamacpp:'llama.cpp',vllm:'vLLM',custom:'Custom · local'};
function aliasRow(name='',rule={}){
 const row=document.createElement('fieldset');
 row.innerHTML='<label>Alias after pair/<input name=alias maxlength=64 placeholder=fast required pattern="[A-Za-z0-9._\\-]+"></label><label>Engine<select name=engine></select></label><label class=modelField>Exact model ID<input name=model list=knownModels maxlength=512 required></label><label>Worker<select name=worker></select></label><label hidden>Loopback port<input name=port type=number min=1024 max=65535></label><button type="button" title="Remove model alias" aria-label="Remove model alias" class=removeAlias><svg aria-hidden="true" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><path d="M3 6h18M9 6V3h6v3M5 6l1 15h12l1-15M10 10v7m4-7v7"/></svg></button>';
 const {alias,model,engine,worker,port}=row.elements;
 alias.value=name;model.value=rule.Model||'';
 for(const [v,label] of Object.entries(aliasEngines))engine.add(new Option(label,v));
 engine.value=rule.Engine||'auto';
 worker.add(new Option('Any eligible worker',''));
 for(const r of routeRows)worker.add(new Option(r.name||r.id,r.id));
 if(rule.Worker&&!routeRows.some(r=>r.id===rule.Worker))worker.add(new Option(rule.Worker+' · offline',rule.Worker));
 worker.value=rule.Worker||'';port.value=rule.LocalPort||'';
 engine.onchange=()=>{
 const custom=engine.value==='custom';
 worker.parentNode.hidden=worker.disabled=port.required=custom;
 port.parentNode.hidden=port.disabled=!custom
 };
 engine.onchange();
 row.querySelector('button').onclick=()=>{
  const label=alias.value.trim()?'pair/'+alias.value.trim():'this alias';
  if(confirm('Remove '+label+' from the list? Save aliases to apply the change.'))row.remove()
 };
 $('aliases').append(row);return alias
}
async function loadAliases(epoch){
 const note=$('aliasNote');
 $('addAlias').disabled=$('saveAliases').disabled=true;
 note.textContent='Loading aliases…';
 try{
 const cfg=await request({action:'catalog'},6000);
 if(epoch!==routeEpoch)return;
 $('aliases').replaceChildren();$('knownModels').replaceChildren();
 if(!cfg.enabled){note.textContent='Set PAIR_UNIFIED=1 on Icarus and restart the container to enable aliases.';return}
 catalogRevision=cfg.revision;
 const ids=new Set();
 for(const n of lastNodes)for(const a of Object.values(n.modelsByEngine||{}))if(Array.isArray(a))a.forEach(id=>ids.add(id));
 for(const id of ids)$('knownModels').append(new Option(id,id));
 for(const [name,d] of Object.entries(cfg.rules))aliasRow(name,d);
 $('addAlias').disabled=$('saveAliases').disabled=false;note.textContent=''
 }catch(err){if(epoch===routeEpoch)note.textContent=err.message}
}
$('addAlias').onclick=()=>aliasRow().focus();
$('saveAliases').onclick=async()=>{
 if(catalogSaving)return;
 const rules=Object.create(null),note=$('aliasNote'),epoch=routeEpoch;
 for(const row of $('aliases').children){
 for(const field of row.elements)if(!field.reportValidity())return;
 const {alias,model,engine,worker,port}=row.elements;
 if(Object.hasOwn(rules,alias.value)){note.textContent='Choose a unique alias.';alias.focus();return}
 rules[alias.value]={Engine:engine.value,Model:model.value,Worker:worker.disabled?'':worker.value,LocalPort:port.disabled?0:Number(port.value)}
 }
 catalogSaving=true;$('aliasPanel').inert=true;
 try{
 const cfg=await request({action:'save-catalog',catalog:rules,confirm:catalogRevision},8000);
 if(epoch===routeEpoch){catalogRevision=cfg.revision;note.textContent='Model aliases saved.'}
 }catch(err){note.textContent=err.message}finally{catalogSaving=false;$('aliasPanel').inert=false}
};
