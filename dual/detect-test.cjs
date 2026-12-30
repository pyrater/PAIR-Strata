const {detectBasalt}=require('./basalt.cjs'),assert=require('node:assert/strict')
;(async()=>{
 const probe=rows=>detectBasalt(async(port,path)=>{
 assert.equal(port,18080)
 return path==='/health'?{loaded:true}:{data:rows.map(id=>({id}))}
 })
 assert.equal(await probe(['qwen']), 'qwen')
 assert.equal(await probe(['a','b']), '')
 assert.equal(await probe(['<bad>']), '')
 assert.equal(await detectBasalt(async()=>{throw Error('offline')}),'')
 console.log('PASS read-only detection, identity and ambiguous inventory')
})()
