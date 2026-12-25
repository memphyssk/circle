/* Worker-level regressions for a model-selected LinkedIn profile. No
   provider traffic, signed-in accounts or actual browser writes. */
'use strict';
const {test}=require('node:test');
const assert=require('node:assert/strict');
const fs=require('node:fs'),path=require('node:path'),vm=require('node:vm'),crypto=require('node:crypto');
const source=file=>fs.readFileSync(path.join(__dirname,'../../Extension',file),'utf8');
const account='https://www.linkedin.com/in/alex/', home='https://www.linkedin.com/feed/';
const storage=state=>({get:async k=>({[k]:structuredClone(state[k])}),set:async d=>Object.assign(state,d),
  remove:async k=>delete state[k],setAccessLevel:async()=>{}});
function event(){const fns=[];return {addListener:f=>fns.push(f),emit:(...a)=>fns.forEach(f=>f(...a))};}
const tick=()=>new Promise(resolve=>setImmediate(resolve));
async function run(mode,sourceType='owner'){
  const dest=sourceType==='owner'?account:account+'recent-activity/posts/';
  const installation=crypto.randomUUID(),id='1'.repeat(32);
  const tab={id:7,windowId:3,url:home,incognito:false,status:'complete',active:true};
  const session={'circle.window':3,'circle.tab.linkedin':{id:7,windowId:3,target:home,at:Date.now()}};
  const local={installation,keepOpen:{linkedin:false,x:false}};
  const packets=[],visits=[];
  let time=Date.now(), launched=false, handshake=0, reads=0, snapshots=0, identity=0, finished=false;
  const timers=new Map();let seq=0;
  const channel={onMessage:event(),onDisconnect:event(),postMessage:msg=>{
    packets.push(structuredClone(msg));
    if(msg.type==='result')finished=true;
    if(msg.type==='observePage'){
      const decision={type:'pageDecision',installation,id:msg.id,action:'open',target:1};
      queueMicrotask(()=>channel.onMessage.emit(decision));
    }
  }};
  const runtime={id:'circle',onMessage:event(),onStartup:event(),onInstalled:event(),
    getManifest:()=>JSON.parse(source('manifest.json')),connectNative:()=>channel};
  const tabs={onUpdated:event(),onActivated:event(),onRemoved:event(),get:async()=>({...tab}),
    query:async()=>[{...tab}],update:async(id,patch)=>{
      if(patch.url){
        visits.push(patch.url);
        tab.url=patch.url===dest?dest+'?trk=nav':patch.url;
        launched=patch.url===dest;
      }
      return {...tab};
    },sendMessage:async(id,m)=>{
      if(m.op==='identity'||m.op==='discover'){
        if(!launched)return {account};
        identity++;
        if(mode==='missing-once'&&identity===1)throw Error('Receiving end does not exist');
        if(mode==='account-swap' || mode==='swap-before-read' && identity>1)return {account:'https://www.linkedin.com/in/other/'};
        if(mode==='missing-menu')return {account:''};
        if(mode==='signed-out')return {account:'',signedOut:true};
        return {account};
      }
      if(m.op==='observePage'){
        snapshots++;
        if(launched)return null; // No second navigation snapshot is available.
        return {path:'/feed/',signedIn:true,blocked:false,summary:'Account',token:'abc',
          controls:[{id:1,path:new URL(dest).pathname,role:'link',region:'account'}]};
      }
      if(m.op==='pageAction')return {ok:true,region:'account',path:new URL(dest).pathname};
      if(m.op==='feedSurface'){
        handshake++;
        if (handshake===2 && ['reload-before-read','swap-before-read','redirect-before-read'].includes(mode)) {
          tab.status='loading';
          tab.pendingUrl=mode==='redirect-before-read'?'https://www.linkedin.com/in/other/':tab.url;
          env.setTimeout(()=>{tab.status='complete';delete tab.pendingUrl;},90);
        }
        if(mode==='blocked')return {state:'blocked'};
        if(mode==='takeover')return {state:'takeover'};
        if(mode==='slow-start'&&handshake<4 || mode==='no-reader')return null;
        return {state:'ready',document:(mode==='reloaded'&&reads?'d':'a').repeat(32)};
      }
      if(m.op==='run'){
        reads++;
        assert.equal(m.managed,true);
        if(mode==='missing-menu')assert.equal(m.ownerProof,m.cmd.id);
        else assert.equal(m.ownerProof,undefined);
        const url='https://www.linkedin.com/feed/update/urn:li:activity:123456789/';
        const item=sourceType==='owner'?{id:'owner:'+account,url:account,profile:account,author:'Alex',
          kind:'owner',date:'',public:false,text:'Name: Alex\nHeadline: Engineer'}:
          {id:url,url,profile:account,author:'Alex',kind:'own',public:true,text:'First launch',date:''};
        return {id:m.cmd.id,account,status:'ok',items:mode==='empty'?[]:[item],reason:'Private profile content'};
      }
    }};
  const chrome={runtime,tabs,storage:{session:storage(session),local:storage(local)},
    windows:{onCreated:event()},alarms:{onAlarm:event(),create:async()=>{}}};
  const env=vm.createContext({chrome,atob,crypto,URL,TextEncoder,
    Date:class extends Date{static now(){return time;}},
    setTimeout:(f,ms)=>{timers.set(++seq,{at:time+ms,f});return seq;},clearTimeout:id=>timers.delete(id),
    importScripts:f=>vm.runInContext(source(f),env,{filename:f})});
  vm.runInContext(source('worker.js'),env,{filename:'worker.js'});
  await tick();
  channel.onMessage.emit({type:'welcome'});
  await tick();
  channel.onMessage.emit({type:'navigator',installation,enabled:true,linkedin:account});
  channel.onMessage.emit({type:'read',source:sourceType,installation,id,account,url:dest,
    deadline:time+150000,since:0,limit:sourceType==='owner'?1:500});
  for(let turn=0;turn<240&&!finished;turn++){
    await tick();
    if(finished)break;
    const next=[...timers].sort((a,b)=>a[1].at-b[1].at)[0];
    if(!next)break;
    time=next[1].at;timers.delete(next[0]);next[1].f();
  }
  const result=packets.find(p=>p.type==='result'&&p.id===id);
  assert.ok(result,'Expected the read to finish');
  const log=packets.filter(p=>p.type==='liveLog');
  assert.doesNotMatch(JSON.stringify(log),/https|alex|Engineer|Private profile|trk=nav/);
  return {result,log,visits,reads,snapshots,handshake};
}
for(const mode of ['reload-before-read','swap-before-read','redirect-before-read']){
  test('LinkedIn owner handoff · '+mode,async()=>{
    const r=await run(mode,'own');
    if(mode==='reload-before-read'){
      assert.equal(r.result.status,'ok',r.result.reason);
      assert.ok(r.handshake>=5);
      assert.equal(r.reads,1);
    }else{
      assert.notEqual(r.result.status,'ok');
      assert.equal(r.reads,0);
    }
  });
}
for(const mode of ['unavailable-snapshot','missing-once','slow-start','missing-menu']){
  for(const source of ['owner','own'])test('LinkedIn '+source+' reaches reader after '+mode,async()=>{
    const r=await run(mode,source);
    assert.equal(r.result.status,'ok',r.result.reason);
    assert.equal(r.result.items.length,1);
    assert.equal(r.reads,1);
    assert.equal(r.snapshots,1);
    assert.ok(r.log.some(row=>row.page===source && row.event==='page' && row.action==='ready'));
    assert.equal(r.log.at(-1).status,'done');
    if(mode==='missing-menu')assert.equal(r.visits.at(-1),home);
    if(mode==='slow-start'||mode==='missing-once')assert.ok(r.log.some(row=>row.action==='wait'));
  });
}
for(const [mode,issue] of Object.entries({'no-reader':'script','account-swap':'account','signed-out':'login',
    blocked:'login',takeover:'takeover',reloaded:'changed',empty:'empty'})){
  test('LinkedIn surfaces '+issue+' without saving unverified owner evidence',async()=>{
    const r=await run(mode);
    assert.equal(r.result.items.length,0);
    assert.equal(r.reads,['reloaded','empty'].includes(mode)?1:0);
    assert.equal(r.log.at(-1).issue,issue,r.result.reason);
    assert.notEqual(r.log.at(-1).status,'done');
  });
}
