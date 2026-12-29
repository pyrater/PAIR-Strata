const assert=require('node:assert/strict'),fs=require('node:fs'),vm=require('node:vm')
const ts=require('./desktop/node_modules/typescript')
const text=fs.readFileSync('desktop/src/electron/updater/index.ts','utf8')
const src=ts.transpileModule(text+'\nexport {newest,verify}',{compilerOptions:{target:ts.ScriptTarget.ES2022,module:ts.ModuleKind.CommonJS}}).outputText
const api={}
const mods={'electron':{},'@/shared/constants/strata-version':{strataVersion:'2.3.0'},'./update-notification':{}}
vm.runInNewContext(src,{exports:api,require:k=>mods[k]||require(k)})
const rel=v=>({tag_name:'omarchy-v'+v,assets:[{name:'PAIR-Strata-Omarchy-x86_64-'+v+'.zip',digest:'sha256:'+'a'.repeat(64)}]})
assert.equal(api.newest([rel('2.8.0'),rel('2.10.0'),{...rel('9.0.0'),draft:true},{...rel('7.0.0'),prerelease:true},{tag_name:'windows-v9.0.0'},{tag_name:'unraid-v8.0.0'}]).version,'2.10.0')
assert.equal(api.newest([]),undefined)
assert.throws(()=>api.newest([{...rel('2.4.0'),assets:[]}]))
async function test(){await assert.rejects(api.verify('update-test.cjs','bad'));await api.verify('update-test.cjs',require('node:crypto').createHash('sha256').update(fs.readFileSync('update-test.cjs')).digest('hex'));console.log('PASS version ordering, private channel filtering and digest verification')}
test().catch(e=>{console.error(e);process.exitCode=1})
