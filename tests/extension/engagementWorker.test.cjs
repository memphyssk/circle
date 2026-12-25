// Exercise the shipped worker and navigation planner with a mock browser,
// native relay and model. No request touches a real account.
'use strict';
const {test}=require('node:test');
const assert=require('node:assert/strict');
const fs=require('node:fs'),path=require('node:path'),vm=require('node:vm'),crypto=require('node:crypto');
const source=file=>fs.readFileSync(path.join(__dirname,'../../Extension',file),'utf8');
require('../../Extension/protocol.js');
const event=()=>{const callbacks=[];return {addListener:f=>callbacks.push(f),emit:p=>callbacks.forEach(f=>f(p))};};
const storage=data=>({get:async k=>({[k]:structuredClone(data[k])}),set:async d=>Object.assign(data,structuredClone(d)),
  remove:async k=>delete data[k],setAccessLevel:async()=>{}});
const tick=()=>new Promise(resolve=>setImmediate(resolve));
const post='https://www.linkedin.com/feed/update/urn:li:activity:1234567890/';
const comment=post+'?commentUrn='+encodeURIComponent('urn:li:comment:(activity:1234567890,77)');
const make=(site,view='comments')=>{
  const x=site==='x',account=x?'https://x.com/owner':'https://www.linkedin.com/in/owner/';
  const profile=x?'https://x.com/peer':'https://www.linkedin.com/in/peer/';
  const url=profile+(x?'/with_replies':'recent-activity/'+view+'/');
  return {type:'read',source:'engagement',id:'a'.repeat(32),installation:crypto.randomUUID(),
    account,profile,url,limit:20,since:0,deadline:Date.now()+95000};
};
function reply(cmd){
  const url=cmd.profile.startsWith('https://x.com')?cmd.profile+'/status/234341':comment;
  return {id:url,kind:'reply',profile:cmd.profile,url,public:true,author:'Jamie',date:'',
    text:'How many cache misses did you measure?',parent:'Timing the new release.'};
}

for(const site of ['linkedin','x']){
  test(site+' engagement is read-only and scoped to another public profile',()=>{
    const cmd=make(site), api=site==='x'?CircleX:CircleBridge, item=reply(cmd);
    assert.ok(api.validate(cmd,cmd.installation));
    assert.equal(api.route(cmd),cmd.url);
    assert.ok(api.engagementRoute(cmd.url.replace('peer','Peer')+'?trk=abc',cmd));
    assert.ok(!api.engagementRoute(cmd.url.replace('peer','another'),cmd));
    assert.ok(!api.engagementRoute(cmd.profile,cmd));
    assert.ok(api.itemOK(item,cmd));
    for(const diff of [{profile:cmd.account,url:cmd.url.replace('peer','owner')},{profile:''},{profile:cmd.account},
      {url:cmd.url+'?trk=abc'},{url:cmd.profile},{url:cmd.url.replace('peer','someone')},{since:undefined},
      {type:'execute'},{limit:51},{kind:'comment'},{body:'Publish'},{feed:{}},{installation:'changed'}]){
      assert.equal(api.validate({...cmd,...diff},cmd.installation),false,JSON.stringify(diff));
    }
    for(const diff of [{public:false},{profile:cmd.account},{kind:'notification'},{kind:'own'},{url:cmd.profile},
      {url:site==='x'?cmd.account+'/status/123':post},{impressions:30},{parent:'a'.repeat(1501)},{date:'yesterday'}]){
      assert.equal(api.itemOK({...item,...diff},cmd),false,JSON.stringify(diff));
    }
    assert.equal(api.itemOK(item,{...cmd,source:'feed'}),false);
  });
}
test('LinkedIn replies stay distinct from reactions and mixed activity',()=>{
  const comments=make('linkedin'), reactions=make('linkedin','reactions'), all=make('linkedin','all');
  const signal={...reply(comments),url:post,kind:'reaction'};
  delete signal.parent;
  assert.equal(CircleBridge.itemOK(signal,comments),false);
  assert.ok(CircleBridge.itemOK(signal,reactions));
  assert.equal(CircleBridge.itemOK(reply(comments),reactions),false);
  assert.equal(CircleBridge.itemOK({...signal,kind:'post'},reactions),false);
  assert.equal(CircleBridge.itemOK({...reply(comments),url:comment.replace('1234567890','9876543210')},comments),false);
  assert.ok(CircleBridge.itemOK({...signal,kind:'repost'},all));
  assert.ok(CircleBridge.itemOK(reply(all),all));
  assert.ok(CircleBridge.itemOK({...signal,kind:'post'},all));
});
test('An X repost references a third party, never a status attributed to the member',()=>{
  const cmd=make('x');
  const item={...reply(cmd),kind:'repost',url:'https://x.com/author/status/1234'};
  delete item.parent;
  assert.ok(CircleX.itemOK(item,cmd));
  assert.equal(CircleX.itemOK({...item,kind:'post'},cmd),false);
  assert.equal(CircleX.itemOK({...item,url:cmd.profile+'/status/1234'},cmd),false);
});

async function run(site,mode){
  const cmd=make(site),{installation,account}=cmd;
  const home=site==='x'?'https://x.com/home':'https://www.linkedin.com/feed/';
  const tab={id:7,windowId:3,url:home,incognito:false,status:'complete',active:true};
  const session={'circle.window':3,['circle.tab.'+site]:{id:7,windowId:3,target:home,at:Date.now()}};
  let time=Date.now(),reads=0;
  const timers=new Map(),sent=[],visited=[];
  const channel={onMessage:event(),onDisconnect:event(),postMessage:o=>{
    sent.push(structuredClone(o));
    if(o.type==='observePage')queueMicrotask(()=>channel.onMessage.emit({type:'pageDecision',id:o.id,
      installation,action:mode==='stop'?'stop':tab.url===home?'target':'done',target:0}));
  }};
  const runtime={id:'circle',onMessage:event(),onStartup:event(),onInstalled:event(),
    getManifest:()=>JSON.parse(source('manifest.json')),connectNative:()=>channel};
  const tabs={onUpdated:event(),onActivated:event(),onRemoved:event(),get:async()=>({...tab}),
    query:async()=>[{...tab}],update:async(id,p)=>{
      assert.equal(id,tab.id);
      if(p.url) {
        visited.push(p.url);
        tab.url=p.url===cmd.url?cmd.url.replace('peer','Peer')+'?trk=feed':p.url;
      }
      return {...tab};
    },sendMessage:async(id,m)=>{
      if(m.op==='identity'||m.op==='discover')return {account: mode==='swap' && reads ?cmd.profile :
        mode==='menu' && tab.url!==home?'':account};
      if(m.op==='observePage')return {path:new URL(tab.url).pathname,signedIn:true,blocked:false,
        token:'abc',controls:[],summary:'Public activity'};
      if(m.op==='feedSurface')return {state:'ready',document:(mode==='reload'&&reads?'b':'c').repeat(32)};
      if(m.op==='run'){
        reads++;
        assert.equal(m.managed,true);
        assert.equal(m.cmd.source,'engagement');
        if(mode==='menu')assert.equal(m.ownerProof,cmd.id);
        if(mode==='depart')tab.url=home;
        const item=reply(m.cmd);
        if(mode==='forged')item.profile=account;
        return {id:m.cmd.id,account,status:mode==='paused'?'paused':'ok',reason:'Read complete.',
          items:mode==='empty'?[]:[item]};
      }
    }};
  const chrome={runtime,tabs,storage:{session:storage(session),local:storage({installation,keepOpen:{linkedin:false,x:false}})},
    windows:{onCreated:event()},alarms:{onAlarm:event(),create:async()=>{}}};
  const env=vm.createContext({chrome,crypto,URL,TextEncoder,atob,Date:class extends Date{static now(){return time;}},
    setTimeout:(f,ms)=>{timers.set(f,time+ms);return f;},clearTimeout:f=>timers.delete(f),
    importScripts:f=>vm.runInContext(source(f),env,{filename:f})});
  vm.runInContext(source('worker.js'),env,{filename:'worker.js'});
  await tick();channel.onMessage.emit({type:'welcome'});await tick();
  channel.onMessage.emit({type:'navigator',installation,enabled:true,[site]:account});
  channel.onMessage.emit(cmd);
  for(let count=0;count<100;count++){
    await tick();
    const result=sent.find(o=>o.type==='result'&&o.id===cmd.id);
    if(result){
      assert.ok(sent.some(o=>o.type==='observePage'&&o.page.goal==='engagement'&&o.page.summary.includes(new URL(cmd.url).pathname)));
      const logs=sent.filter(o=>o.type==='liveLog');
      assert.doesNotMatch(JSON.stringify(logs),/https|peer|Jamie|misses|Timing|trk=feed/);
      if(reads)assert.ok(logs.some(o=>o.event==='read'&&o.page==='engagement'));
      return {result,reads,visited,home,cmd};
    }
    const [next,at]=[...timers].sort((a,b)=>a[1]-b[1])[0]||[];
    if(!next)break;
    time=at;timers.delete(next);next();
  }
  assert.fail('Activity command did not finish.');
}
for (const site of ['linkedin','x']) {
  test(site+' model navigates the managed tab to the selected public activity',async()=>{
    const {result,reads,visited,cmd}=await run(site,'ok');
    assert.equal(result.status,'ok',result.reason);
    assert.deepEqual(result.items,[reply(cmd)]);
    assert.equal(reads,1);
    assert.deepEqual(visited,[cmd.url]);
  });
  test(site+' activity stops cleanly on missing, stale and misattributed evidence',async()=>{
    for (const mode of ['empty','stop','depart','paused','swap','forged']) {
      const {result,reads,visited}=await run(site,mode);
      assert.deepEqual(result.items,[],mode);
      assert.equal(result.status==='ok',mode==='empty',mode);
      assert.equal(reads,mode==='stop'?0:1,mode);
      if(mode==='stop')assert.equal(visited.length,0);
    }
  });
}
test('LinkedIn checks the activity document and reconfirms a hidden paired account',async()=>{
  const r=await run('linkedin','menu');
  assert.equal(r.result.status,'ok',r.result.reason);
  assert.equal(r.visited.at(-1),r.home);
  const stale=await run('linkedin','reload');
  assert.notEqual(stale.result.status,'ok');
  assert.deepEqual(stale.result.items,[]);
});
