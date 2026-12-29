const fs=require('fs'),vm=require('vm'),assert=require('node:assert/strict'),ts=require('./desktop/node_modules/typescript'),{EventEmitter}=require('events')
const source=fs.readFileSync('desktop/src/electron/linux-activity.ts','utf8')
const js=ts.transpileModule(source+'\n export {wire}',{compilerOptions:{module:ts.ModuleKind.CommonJS,target:ts.ScriptTarget.ES2022}}).outputText
for(const version of [1,2]){
 const sock=new EventEmitter(),sent=[]
 let t=100000
 sock.write=b=>sent.push(b)
 sock.destroy=()=>sock.emit('close')
 const data={12:'12 (PAIR) S 1',14:'14 (strata serve) S 13',13:'13 (worker) S 12',35:'35 (Hyprland) S 1',41:'41 (game) S 35'}
 const mods={electron:{},'node:net':{createConnection:f=>{assert.equal(f,'/run/user/1001/wayland-1');return sock}},'node:fs':{readFileSync:path=>data[path.split('/')[2]]}}
 const a={}
 vm.runInNewContext(js,{exports:a,require:m=>mods[m]||require(m),process:{env:{WAYLAND_DISPLAY:'wayland-1',XDG_RUNTIME_DIR:'/run/user/1001'},pid:12},Date:{now:()=>t},Buffer,setTimeout,clearTimeout})
 const w=a.wire
 a.watchInput(true)
 sock.emit('connect')
 assert.equal(sent[0].toString('hex'),'0100000001000c00020000000100000000000c0003000000')
 const reply=Buffer.concat([w(2,0,17,'wl_seat',9),w(2,0,53,'ext_idle_notifier_v1',version),w(3,0,882)])
 for(let i=0;i<reply.length;i+=7)sock.emit('data',reply.subarray(i,i+7))
 assert.equal(sent[1].subarray(-32).toString('hex'),'050000000'+version+'00140006000000d0070000040000000100000000000c0007000000')
 sock.emit('data',w(7,0,11))
 assert.equal(a.idleSource(),version===2?'Wayland input':'Wayland idle')
 sock.emit('data',w(6,0));t+=60000
 assert.equal(a.idleSeconds(),62)
 sock.emit('data',w(6,1))
 assert.equal(a.idleSeconds(),0)
 a.watchInput(false);assert.equal(a.idleSource(),'Off')
 const header='# gpu pid type sm mem enc dec jpg ofa fb command\n# Idx PID - % % % % % % MB name\n'
 const res=a.parsePmon(header+'0 14 C 100 90 0 0 0 0 7000 strata\n0 41 C 0 0 0 0 0 0 2304 app')
 assert.equal(res.gpu,0);assert.equal(res.mib,2304)
 assert.equal(a.parsePmon('0 14 C 100 0 0 0 strata').gpu,0)
 assert.equal(a.parsePmon(header+'0 - - - - - - - - - -').mib,0)
 assert.equal(a.parsePmon('0 41 G - - - - unknown').gpu,null)
 assert.equal(a.parsePmon('unsupported').mib,null)
 assert.equal(a.parsePmon('# gpu pid type sm mem enc dec fb command\n0 41 G 57 70 0 0 700 game').mib,700)
 assert.equal(a.parsePmon('# gpu pid type sm mem enc dec fb command\n0 41 G 57 70 0 0 700 game').gpu,57)
 assert.equal(a.computePeak('14, 7000\n41, 1580'),1580)
}
console.log('PASS Wayland v1/v2, VRAM, GPU attribution, idle hold and fallback')
