// SPDX-License-Identifier: Apache-2.0
import {useState,useEffect} from 'react'
import {Button,Flex,Switch,Text} from '@nvidia/foundations-react-core'
type Card = {state:string,alias?:string,detail?:string,results?:string[],busy?:boolean,blocked?:boolean,benchmark?:boolean,configured?:boolean}
type Action='status'|'configure'|'start'|'stop'|'benchmark'|'cancel'|'releases'
export function BasaltCard({local,remote,details=false}:{local:boolean,remote?:string,details?:boolean}){
 const api=(window as any).pairBasalt
 const [row,setRow]=useState<Card>({state:'checking'})
 useEffect(()=>{
   if(!local||!api)return
   let live=true
   const read=()=>{if(!document.hidden)api('status').then((s:Card)=>{if(live)setRow(s)}).catch(()=>{if(live)setRow({state:'unavailable'})})}
   read()
   const timer=setInterval(read,2000)
   return ()=>{live=false;clearInterval(timer)}
 },[local,api])
 if(!local&&!remote)return null
 const state=local?row.state:remote
 if(!state||['unsupported','checking','unavailable'].includes(state))return null
 const ready=state==='ready', setup=state==='setup'
 const hint=local?(row.detail||state):'Manage this worker from Icarus or its local desktop'
 const invoke=(action:Action)=>{if(local&&api)api(action).then(setRow).catch(()=>setRow({state:'unavailable'}))}
 const disabled=!local||row.busy||row.blocked||(!ready&&state!=='off')
 if(details){
   if(!local)return null
   return <section className="no-drag-elements" style={{marginTop:18,background:'#1d1d1d',border:'1px solid #393939',borderRadius:6,padding:16}}>
    <strong>Basalt</strong> · {state}
    <div style={{fontSize:13,color:'#ccc',margin:'8px 0',overflowWrap:'anywhere'}}>{row.alias} {row.detail}</div>
    <Flex wrap="wrap" gap="3">
     <Button size="tiny" kind="secondary" onClick={()=>invoke('releases')}>Downloads</Button>
     <Button size="tiny" kind="secondary" disabled={row.busy||ready||!['setup','off','error'].includes(state||'')} onClick={()=>invoke('configure')}>Choose executable and config</Button>
     <Button size="tiny" kind="secondary" disabled={!row.benchmark&&(disabled||ready)} onClick={()=>invoke(row.benchmark?'cancel':'benchmark')}>{row.benchmark?'Cancel benchmark':'Benchmark both engines'}</Button>
    </Flex>
    {row.results?.map(s=><div key={s} style={{marginTop:8,fontSize:13}}>{s}</div>)}
   </section>
 }
 if(setup&&local)return <Button className="shrink-0 no-drag-elements" size="tiny" kind="secondary" onClick={()=>invoke('configure')} aria-label="Set up Basalt">Set up Basalt</Button>
 return <Flex align="center" gap="2" className="shrink-0 no-drag-elements pair-engines-inline">
  <Switch size="small" checked={ready} disabled={!!disabled} onCheckedChange={()=>invoke(ready?'stop':'start')} title={hint} aria-label={ready?'Stop Basalt':'Start Basalt'}/>
  <Text kind="body/regular/sm"><span title={hint}>Basalt{['ready','off'].includes(state||'')?'':' · '+state}</span></Text>
 </Flex>
}
