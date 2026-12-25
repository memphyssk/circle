/* Exercise the actual MV3 worker with an in-memory Chrome tab, native port
   and model decisions. No profile, account or network is accessed. */
'use strict';
const {test}=require('node:test');
const assert=require('node:assert/strict');
const fs=require('node:fs'),path=require('node:path'),vm=require('node:vm'),crypto=require('node:crypto');
const source=file=>fs.readFileSync(path.join(process.env.BRIDGE_SOURCE || path.join(__dirname,'../../Extension'),file),'utf8');
const tick=()=>new Promise(resolve=>setImmediate(resolve));
const event=()=>{const fns=[];return {addListener:fn=>fns.push(fn),emit:(...args)=>fns.forEach(fn=>fn(...args))};};
const storage=data=>({get:async k=>({[k]:structuredClone(data[k])}),set:async values=>Object.assign(data,structuredClone(values)),
  remove:async k=>delete data[k],setAccessLevel:async()=>{}});
function command(site) {
  const x=site==='x';
  const account=x?'https://x.com/owner':'https://www.linkedin.com/in/owner/';
  const profile=x?'https://x.com/peer':'https://www.linkedin.com/in/peer/';
  return {type:'execute',id:crypto.randomBytes(16).toString('hex'),installation:crypto.randomUUID(),
    kind:x?'follow':'connect',body:x?'Follow':'Connect',agentic:true,judgment:true,author:'Peer',targetText:'',
    approved:Date.now()-4000,deadline:Date.now()+100000,account,profile,url:profile};
}
async function fixture(site,reconcile=false) {
  const cmd=command(site);
  if(reconcile)cmd.reconcile=true;
  const {account,profile,installation,id}=cmd;
  const tab={id:1,windowId:3,active:true,incognito:false,status:'complete',
    url:site==='x'?'https://x.com/home':'https://www.linkedin.com/feed/'};
  const slots={'circle.window':tab.windowId,['circle.tab.'+site]:{id:tab.id,windowId:tab.windowId}};
  const native={onMessage:event(),onDisconnect:event(),postMessage:o=>sent.push(structuredClone(o))};
  const runtime={id:'circle',getManifest:()=>JSON.parse(source('manifest.json')),
    onMessage:event(),onStartup:event(),onInstalled:event(),connectNative:()=>native};
  const sent=[],timers=new Map(),identity={account},history=[];
  const receipt={url:profile,text:site==='x'?'Following':'Invitation pending',receipt:'',detail:'Current profile state'};
  const evidence={candidates:reconcile?[receipt]:[],links:[]};
  let finish,disconnect;
  const tabs={onUpdated:event(),onActivated:event(),onRemoved:event(),get:async()=>({...tab}),
    query:async()=>[{...tab}],update:async(id,p)=>Object.assign(tab,p),
    sendMessage:async(id,m)=>{
      if(m.op==='run')return new Promise((done,fail)=>{assert.equal(finish,undefined);finish=done;disconnect=fail;});
      if(m.op==='deliveryEvidence')return structuredClone(evidence);
      return {...identity};
    }};
  const chrome={runtime,tabs,storage:{session:storage(slots),local:storage({installation,keepOpen:{linkedin:false,x:false}})},
    alarms:{onAlarm:event(),create:async()=>{}},windows:{onCreated:event()}};
  const sandbox=vm.createContext({chrome,atob,crypto,URL,TextEncoder,
    setTimeout:(fn,delay)=>{timers.set(fn,delay);return fn;},clearTimeout:fn=>timers.delete(fn),
    importScripts:f=>vm.runInContext(source(f),sandbox,{filename:f})});
  vm.runInContext(source('worker.js'),sandbox,{filename:'worker.js'});
  await tick();
  const send=message=>native.onMessage.emit(message);
  send({type:'welcome'});
  await tick();
  send(cmd);
  await tick();
  assert.equal(tab.url,profile,JSON.stringify(sent));
  assert.equal(!!finish,!reconcile,JSON.stringify(sent));
  const sender={id:runtime.id,tab,frameId:0,documentId:crypto.randomUUID(),url:profile};
  const emit=(op,patch={},src={})=>new Promise(resolve=>runtime.onMessage.emit(
    {op,id,...patch},structuredClone({...sender,...src}),v=>resolve(structuredClone(v))));
  const begin=src=>emit('beginConnect',{},src),permit=src=>emit('permit',{},src);
  const step=(action,data={})=>emit('publishStep',{page:{format:cmd.kind,site,step:history.length+1,history:[...history],
    options:[{id:2,action,label:'Selected profile control'}],summary:'Current profile',
    evidence:JSON.stringify({draft:cmd.body,profile,own:[],...data})}});
  const last=()=>sent.filter(p=>p.type==='observePublish').at(-1);
  const result=()=>sent.find(p=>p.type==='result' && p.id===id);
  const answer=(action,target)=>send({type:'publishDecision',id:last().id,installation,job:id,action,target});
  async function choose(action,data) {
    const turn=step(action,data);
    await tick();
    const page=last()?.page;
    assert.equal(page?.format,cmd.kind);
    assert.deepEqual(page.history,history);
    assert.equal(JSON.parse(page.evidence).draft,cmd.body);
    assert.equal(await permit(),false);
    answer(action,2);
    assert.deepEqual(await turn,{action,target:2});
    history.push(action+' · Selected profile control');
  }
  async function inspect(candidates=[receipt],lost=false) {
    evidence.candidates=candidates;
    if(lost)disconnect(new Error('Tab closed the message channel before a response.'));
    else finish({id,account,status:'submitted',url:'',receipt:'',reason:'Awaiting verification.'});
    await tick();
    for(const [fn,n] of timers)if(n===700)fn();
    await tick();
    assert.equal(result(),undefined);
    assert.equal(last().page.phase,'verify');
    assert.ok(!last().page.options.some(o=>['submit','connect','proceed'].includes(o.action)));
    return JSON.parse(last().page.evidence).candidates;
  }
  return {cmd,identity,begin,permit,step,choose,answer,last,inspect,receipt,evidence,result,started:()=>!!finish};
}
for(const site of ['linkedin','x']) {
  test(site+' accepts only a paired and approved profile action with agent judgment',()=>{
    const sandbox=vm.createContext({URL,TextEncoder});
    vm.runInContext(source('protocol.js'),sandbox);
    const api=site==='x'?sandbox.CircleX:sandbox.CircleBridge;
    const cmd=command(site);
    assert.equal(api.validate(cmd,cmd.installation),true);
    assert.equal(api.route(cmd),cmd.profile);
    for(const patch of [{installation:'other'},{approved:0},{profile:cmd.account,url:cmd.account},
      {url:cmd.account},{profile:cmd.account},{agentic:undefined},{judgment:false},{targetText:'Reply to this'},
      {author:''},{imageSHA256:'a'.repeat(64)},{body:'Message instead'},{kind:site==='x'?'connect':'follow'}]){
      assert.equal(api.validate({...cmd,...patch},cmd.installation),false,JSON.stringify(patch));
    }
  });
  test(site+' retry can verify an existing profile state without issuing a second command',async()=>{
    const h=await fixture(site,true);
    assert.equal(h.last().page.phase,'reconcile');
    assert.equal(await h.begin(),false);
    assert.equal(await h.permit(),false);
    h.answer('confirm',1);
    await tick();
    assert.equal(h.result().status,'confirmed');
    assert.equal(h.result().url,h.cmd.profile);
    assert.equal(h.started(),false);
  });
  test(site+' requires a fresh, agent-confirmed receipt for the exact member',async()=>{
    const h=await fixture(site);
    assert.equal(await h.begin(),false);
    if(site==='linkedin'){
      await h.choose('open');
      await h.choose('connect');
      assert.equal(await h.begin({documentId:crypto.randomUUID()}),false);
      assert.deepEqual(await Promise.all([h.begin(),h.begin()]),[true,false]);
    }
    assert.equal(await h.step('connect'),false);
    await h.choose('submit');
    assert.equal(await h.begin(),false);
    assert.deepEqual(await Promise.all([h.permit(),h.permit()]),[true,false]);
    const candidates=await h.inspect([{...h.receipt,url:h.cmd.account},{...h.receipt,receipt:h.cmd.account},h.receipt]);
    assert.deepEqual(candidates,[{id:1,...h.receipt}]);
    h.answer('confirm',1);
    await tick();
    assert.equal(h.result().status,'confirmed');
    assert.equal(h.result().url,h.cmd.profile);
    assert.equal(h.result().receipt,'');
  });
  test(site+' keeps the agent-owned profile decision independent of a browser reread',async()=>{
    const h=await fixture(site);
    if(site==='linkedin'){
      await h.choose('connect');
      assert.equal(await h.begin(),true);
    }
    await h.choose('submit',site==='linkedin'?{direct:true,pending:true}:{});
    assert.equal(await h.permit(),true);
    await h.inspect();
    h.evidence.candidates=[];
    h.answer('confirm',1);
    await tick();
    // The browser supplies the observation. The publishing agent owns the
    // semantic decision and the desktop performs its independent second pass.
    // There is no final browser-side equality assertion after the model turn.
    assert.equal(h.result().status,'confirmed');
    assert.equal(h.result().url,h.cmd.profile);
  });
}
test('LinkedIn Connect cannot be acted on until the paired account has been rechecked',async()=>{
  const h=await fixture('linkedin');
  await h.choose('connect');
  assert.equal(await h.permit(),false);
  assert.equal(await h.step('submit'),false);
  h.identity.account=h.cmd.profile;
  assert.equal(await h.begin(),false);
  h.identity.account=h.cmd.account;
  assert.equal(await h.begin(),false);
  assert.equal(await h.permit(),false);
});
test('LinkedIn one-click Connect followed by a lost tab response still goes through verification',async()=>{
  const h=await fixture('linkedin');
  await h.choose('connect');
  assert.equal(await h.begin(),true);
  assert.equal(await h.begin(),false);
  const rows=await h.inspect([h.receipt],true);
  assert.equal(rows[0].text,'Invitation pending');
  assert.equal(await h.permit(),false);
  h.answer('confirm',1);
  await tick();
  assert.equal(h.result().status,'confirmed');
});
