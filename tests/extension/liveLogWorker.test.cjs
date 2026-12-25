/* The actual service worker and its managed-session checks. No external
   traffic, provider account, model inference, or delivery is involved. */
'use strict';
const {test}=require('node:test');
const assert=require('node:assert/strict');
const fs=require('node:fs'),path=require('node:path'),vm=require('node:vm');
const crypto=require('node:crypto');
const source=name=>fs.readFileSync(path.join(__dirname,'../../Extension',name),'utf8');
const event=()=>{const fn=[];return {addListener:f=>fn.push(f),emit:(...args)=>fn.forEach(f=>f(...args))};};
const tick=()=>new Promise(resolve=>setImmediate(resolve));
const storage=data=>({get:async k=>({[k]:structuredClone(data[k])}),set:async o=>Object.assign(data,structuredClone(o)),
  remove:async k=>delete data[k],setAccessLevel:async()=>{}});
const id=()=>crypto.randomBytes(16).toString('hex');
async function fixture(site,mode='feed') {
  const isX=site==='x', installation=crypto.randomUUID();
  const account=isX?'https://x.com/secret_actor':'https://www.linkedin.com/in/secret_actor/';
  const home=isX?'https://x.com/home':'https://www.linkedin.com/feed/';
  const tab={id:91,windowId:31,incognito:false,status:'complete',url:home,active:true};
  const slots={'circle.window':tab.windowId,['circle.tab.'+site]:{id:tab.id,windowId:tab.windowId,target:tab.url}};
  const base={installation,account,id:id(),deadline:Date.now()+100000};
  const cmd={...base,type:'read',source:'feed',since:0,limit:10,url:home,feed:{deep:false,lane:'home',known:[]}};
  const local={installation,keepOpen:{linkedin:false,x:false}};
  const sent=[],identity={account},documentId=crypto.randomUUID();
  let release,request,logOffline=false;
  const native={onMessage:event(),onDisconnect:event(),postMessage:o=>{
    if(o.type==='liveLog'&&logOffline)throw Error('offline telemetry');
    sent.push(structuredClone(o));
  }};
  const runtime={id:'circle',getManifest:()=>JSON.parse(source('manifest.json')),
    onMessage:event(),onStartup:event(),onInstalled:event(),connectNative:()=>native};
  const chrome={runtime,storage:{session:storage(slots),local:storage(local)},
    alarms:{onAlarm:event(),create:async()=>{}},windows:{onCreated:event()},
    tabs:{onUpdated:event(),onActivated:event(),onRemoved:event(),get:async()=>({...tab}),
      query:async()=>[{...tab}],update:async(_,patch)=>Object.assign(tab,patch),
      sendMessage:async(_,m)=>{
        if(m.op==='run'){request=m;return new Promise(done=>{release=done;});}
        if(m.op==='feedSurface')return {state:'ready',document:'1'.repeat(32)};
        if(m.op==='observePage')return {signedIn:true,controls:[],path:new URL(tab.url).pathname,
          summary:'Private page',token:id(),imageSafe:false,blocked:false};
        if(m.op==='pageAction')return {ok:true,...(m.liveLog?{pixels:392}:{})};
        return {...identity};
      }}};
  const sandbox=vm.createContext({chrome,atob,crypto,URL,TextEncoder,clearTimeout,
    setTimeout:(f,ms)=>[400,600].includes(ms)?setTimeout(f,0):setTimeout(f,ms).unref(),
    importScripts:f=>vm.runInContext(source(f),sandbox,{filename:f})});
  vm.runInContext(source('worker.js'),sandbox,{filename:'worker.js'});
  await tick();
  const rec=o=>native.onMessage.emit(o);
  rec({type:'welcome'});
  await tick();
  if(mode==='profile'){
    delete cmd.feed;
    cmd.source='profile';cmd.url='https://x.com/hiddencontact';
  }else if(mode==='write'){
    for (const k of Object.keys(cmd))delete cmd[k];
    Object.assign(cmd,base,{type:'execute',kind:'post',approved:Date.now()-50,body:'My private draft.',
      imageSHA256:'a'.repeat(64),altText:'A private photo',url:home,audience:'default'});
    rec({...base,type:'attachment',count:1,index:0,chunk:'YWJj'});
  }
  if(mode!=='write')rec({type:'navigator',installation,enabled:true,[site]:account});
  rec(cmd);
  if(mode!=='write'){
    const actions=mode==='profile'?['target','done']:mode==='navigate'?['scrollDown','scan']:['scan'];
    for(const action of actions){
      for(let i=0;i<30 && !sent.some(p=>p.type==='observePage'&&!p.used);i++)
        await new Promise(resolve=>setTimeout(resolve,2));
      const observation=sent.find(p=>p.type==='observePage'&&!p.used);
      assert.ok(observation,'Expected the agent to choose '+action);
      assert.equal(observation.page.goal,cmd.source);
      assert.equal(observation.page.path,new URL(tab.url).pathname);
      observation.used=true;
      rec({type:'pageDecision',installation,id:observation.id,action,target:0});
    }
  }
  await tick();
  assert.equal(request?.managed,true);assert.equal(request.liveLog,true);
  const events=()=>sent.filter(p=>p.type==='liveLog');
  const emit=(message,source={})=>{
    let response;
    runtime.onMessage.emit({op:'liveLog',id:cmd.id,...message},
      structuredClone({id:runtime.id,tab,frameId:0,documentId,url:tab.url,...source}),v=>response=v);
    return response;
  };
  const finish=async(result={})=>{
    release({id:cmd.id,account,status:'ok',items:[],reason:'Private page details',...result});await tick();
    return sent.find(p=>p.type==='result'&&p.id===cmd.id);
  };
  return {events,emit,finish,tab,rec,account,installation,native,setOffline(){logOffline=true;}};
}
const scrolling={event:'scroll',action:'scrollDown',status:'done',pixels:427};
for (const site of ['linkedin','x'])test('same-page '+site+' feed streams only coarse milestones, scrolls and batch counts',async()=>{
  const h=await fixture(site);
  assert.deepEqual(h.events().map(p=>p.event),['tab','inspect','page','read']);
  const snapshot=h.events().length;
  assert.equal(h.emit({...scrolling,site:'other',page:'Raw profile',url:'https://example.org/',html:'Private page details'}),true);
  assert.equal(h.emit(scrolling),false);
  assert.equal(h.emit({event:'batch',action:'read',status:'done',count:0}),true);
  assert.deepEqual(h.events()[snapshot],{type:'liveLog',installation:h.installation,site,
    event:'scroll',action:'scrollDown',status:'done',page:site==='x'?'home':'feed',pixels:427});
  assert.equal(h.events().at(-1).count,0);
  assert.equal((await h.finish()).status,'ok');
  assert.equal(h.events().at(-1).event,'result');
  assert.equal(h.events().at(-1).count,0);
  assert.doesNotMatch(JSON.stringify(h.events()),/https:|Private|secret_actor|Raw profile|hiddencontact/);
  assert.equal(h.emit({...scrolling,action:'scrollUp'}),false);
});
test('navigation and model-driven scroll report verified page category and step',async()=>{
  const h=await fixture('x','profile');
  assert.deepEqual(h.events().map(p=>[p.event,p.page]),[['tab','home'],['inspect','home'],['navigate','profile'],
    ['inspect','profile'],['page','profile'],['read','profile']]);
  assert.doesNotMatch(JSON.stringify(h.events()),/hiddencontact|secret_actor/);
  await h.finish();
  const n=await fixture('linkedin','navigate');
  assert.deepEqual(n.events().filter(p=>p.event==='scroll').map(p=>[p.action,p.step,p.status,p.pixels]),[['scrollDown',1,'done',392]]);
  await n.finish();
});
test('only the current managed document can emit typed telemetry and bad updates cannot abort a read',async()=>{
  const h=await fixture('x'),n=h.events().length;
  for(const src of [{frameId:1},{id:'different'},{url:'https://x.com/login'},...[
    {id:65},{windowId:7},{incognito:true},{frozen:true},{url:'https://x.com/other'}].map(t=>({tab:{...h.tab,...t}}))])
    assert.equal(h.emit(scrolling,src),false);
  for(const patch of [{id:id()},{action:'untrusted'},{event:'constructor'},{status:'<img>'},
    {pixels:Infinity},{pixels:-1000001},{pixels:1.75},{count:-1},{count:1000001},{count:'123'},
    {event:'click',action:'submit',pixels:undefined}])
    assert.equal(h.emit({...scrolling,...patch}),false);
  assert.equal(h.events().length,n);
  assert.equal(h.emit(scrolling),true);
  assert.equal(h.emit({...scrolling,action:'scrollUp'},{documentId:crypto.randomUUID()}),false);
  h.setOffline();
  assert.equal(h.emit({...scrolling,action:'scrollTo'}),false);
  assert.equal((await h.finish()).status,'ok');
});
test('a submit click is separate from permission and a verified receipt',async()=>{
  const h=await fixture('x','write');
  const click={event:'click',action:'submit',status:'done'};
  assert.equal(h.emit(click),false);
  assert.equal(h.emit({event:'tool',action:'type',status:'done'}),true);
  assert.equal(h.emit({op:'permit'}),true);
  assert.equal(h.emit(click),true);
  assert.equal(h.emit(click),false);
  assert.equal(h.emit({op:'permit'}),false);
  const result=await h.finish({status:'unknown',reason:'The account may have posted.'});
  assert.equal(result.status,'unknown');
  assert.deepEqual(h.events().slice(-3).map(p=>[p.action,p.status]),[['permit','done'],['submit','done'],['execute','unknown']]);
});
test('disconnect and cancellation discard subsequent progress',async()=>{
  for(const mode of ['pause','disconnect']){
    const h=await fixture('x');
    if(mode==='pause')h.rec({type:'pause'});else h.native.onDisconnect.emit();
    const n=h.events().length;
    assert.equal(h.emit(scrolling),false);
    assert.equal(h.events().length,n);
    await h.finish();
  }
});
