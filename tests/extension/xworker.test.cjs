/* Real protocol.js + MV3 worker, fixture Chrome APIs. No live tabs or credentials. */
'use strict';
const {test} = require('node:test');
const assert = require('node:assert/strict');
const crypto = require('node:crypto');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const source = file => fs.readFileSync(path.join(__dirname,'../../Extension',file),'utf8');
const manifest = JSON.parse(source('manifest.json'));
require('../../Extension/protocol.js');
const X = CircleX;
const installation = crypto.randomUUID();
const owner = 'https://x.com/owner';
const other = 'https://x.com/other';
const profile = 'https://x.com/engineer_2';
const status = profile + '/status/4884000000000000040';
const home = 'https://x.com/home';
const published = owner + '/status/4884000000000000041';
const replied = owner + '/status/4884000000000000042';
const linkedIn = 'https://www.linkedin.com/in/alex/';
const liFeed = 'https://www.linkedin.com/feed/';
const now = Date.now();
const token = () => crypto.randomBytes(16).toString('hex');
const message = () => ({installation, id:token(),account:owner, deadline:now+120000});
const read = (source,url) => ({...message(),type:'read',source,url,limit:500,since:0});
const post = () => ({...message(),type:'execute',kind:'post',url:home,body:'What has actually changed?',
  imageSHA256:'a'.repeat(64),audience:'default',altText:'A desk with a small green plant.',approved:now-350});
const comment = () => ({...message(),type:'execute',kind:'comment',url:status,profile,author:'Jordan',
  targetText:'I shipped an update.',body:'How did the beta go?',approved:now-350});
const link = () => ({...comment(),url:published,profile:owner,author:owner,
  targetText:post().body,body:'https://example.org/news?id=42'});
const continuation = () => ({...link(),thread:true,body:'The next part of the story.'});
const frame = ({account,id,deadline}) => ({installation,account,id,deadline,type:'attachment',count:1,index:0,chunk:'YWJj'});
const item = (kind, author=profile) => ({kind, id:'x:example',author:'Jordan',profile:author,
  url:['following','follower','profile'].includes(kind) ? author : author+'/status/4884000000000000040',
  text:'I shipped an update.',public:['post','notification','own'].includes(kind),date:''});

test('X identity and status normalization reject offsite, reserved and confusing routes',()=>{
  assert.equal(X.profile('/EnGineer_2/?context=profile'),profile);
  assert.equal(X.status('/Engineer_2/status/4884000000000000040?s=20'),status);
  assert.equal(X.status(status+'#anchor'),status);
  for (const bad of ['http://x.com/owner','https://x.com@evil.invalid/owner',
    'https://user@x.com/owner','https://x.com.evil.invalid/owner','https://x.com:4321/owner',
    'https://twitter.com/owner','https://www.x.com/owner','https://x.com/owner\\bad',
    '//x.com/owner','/name-with-dash','/a.b','/one%2Ftwo','/a%40b','/é','/１２','/i','/HoMe',
    '/notifications','/compose','/login','/account','/messages','/1234567890123456',liFeed]) {
    assert.equal(X.profile(bad),null,bad);
    assert.equal(X.status(bad+'/status/121'),null,bad);
  }
  for (const bad of [status+'/photo/1',status.replace('status','statuses'),profile+'/status/12.2',
    profile+'/status/12345678901234567890123',status+'/analytics']) assert.equal(X.status(bad),null,bad);
});

test('X view measurement only accepts one canonical owned public status',()=>{
  const cmd={...read('metrics',published),limit:1};
  assert.ok(X.validate(cmd,installation,now));
  for (const diff of [{url:status},{url:published+'/analytics'},{url:published+'?x'},{limit:2},{since:1},{url:owner}])
    assert.equal(X.validate({...cmd,...diff},installation,now),false);
  const own={...item('own',owner),url:published,id:published,impressions:0,date:new Date(now).toISOString()};
  assert.ok(X.itemOK(own,cmd));
  for (const diff of [{profile:other},{public:false},{url:replied,id:replied},{id:replied},{impressions:undefined},{date:''}])
    assert.equal(X.itemOK({...own,...diff},cmd),false);
});
test('X reads are bound to exactly one account and source route',()=>{
  for (const [src,url] of [['feed',home],['notifications','https://x.com/notifications'],
    ['following',owner+'/following'],['followers',owner+'/followers'],['own',owner],['profile',profile]]) {
    const cmd=read(src,url);
    assert.equal(X.route(cmd),url);
    assert.ok(X.validate(cmd,installation,now));
    assert.equal(CircleBridge.validate(cmd,installation,now),false);
    for (const bad of [{url:liFeed},{url:url+'/'},{url:url+'?x'},{url:url+'#test'},{url:status},
      {account:linkedIn},{source:'messages'},{id:'12'},{installation:'other'}, {since:now+1},
      {limit:0},{limit:501},{kind:'post'},{deadline:now-1}]) {
      assert.equal(X.validate({...cmd,...bad},installation,now),false,src+' '+JSON.stringify(bad));
    }
  }
  for (const src of ['following','followers','own']) {
    assert.equal(X.validate(read(src,other+(src==='own'?'':'/'+src)),installation,now),false);
  }
  assert.equal(X.validate(read('profile',owner),installation,now),false);
});

test('X posts and comments honor the conservative weight, approval and body boundaries',()=>{
  assert.equal(X.weight('a\u200d😁'),4);
  assert.equal(X.weight('漢'.repeat(140)),280);
  for (const cmd of [post(),comment()]) {
    assert.ok(X.validate(cmd,installation,now));
    assert.equal(CircleBridge.validate(cmd,installation,now),false);
    assert.ok(X.validate({...cmd,body:'a'.repeat(278)+'🙂'},installation,now));
    for (const diff of [{approved:0},{approved:now+2000},{deadline:now-1},{approved:null},
      {account:linkedIn},{url:liFeed},{body:'a'.repeat(279)+'🙂'},{body:'@handle nice post'},
      {body:'Bit.ly/test'},{body:'Hi www.example.org'},{body:'Hi\u202e!'},{body:' See you'},
      {body:'Hi\tfriend'},{body:'<tag>'},{body:'https://example.org'},{mentionName:'Jordan'}]) {
      assert.equal(X.validate({...cmd,...diff},installation,now),false,JSON.stringify(diff));
    }
  }
  for (const diff of [{imageSHA256:''},{altText:''},{audience:'public'},{url:status},{kind:'reaction'}])
    assert.equal(X.validate({...post(),...diff},installation,now),false);
  for (const diff of [{url:home},{profile:other},{author:''},{targetText:''},{imageSHA256:'a'.repeat(64)}])
    assert.equal(X.validate({...comment(),...diff},installation,now),false);
});

test('Only a URL-only source reply to the paired account may contain a link',()=>{
  assert.ok(X.validate(link(),installation,now));
  for (const diff of [{author:'Owner'},{profile:other},{url:status},{body:'http://example.org'},
    {body:'https://user@example.org'},{body:'https://example.org:443/a'},{body:'https://example.org:2000'},
    {body:'https://example.org https://another.org'},{body:'https://example.org\n'},
    {body:'https://example.local'},{body:'https://127.0.0.1'},{body:'https://localhost'},
    {body:'https://example.org/'+ 'é'.repeat(610)},{body:'Source https://example.org'}])
    assert.equal(X.validate({...link(),...diff},installation,now),false,JSON.stringify(diff));
});

const event = () => {
  const listeners=[];
  return {addListener:f=>listeners.push(f),fire:(...v)=>listeners.forEach(f=>f(...v))};
};
const tick = () => new Promise(resolve=>setImmediate(resolve));
const storage = data => ({
  get:async k=>Object.fromEntries((k===null?Object.keys(data):[].concat(k)).map(key=>[key,structuredClone(data[key])])),
  set:async v=>Object.assign(data,structuredClone(v)),
  remove:async k=>{for(const key of [].concat(k))delete data[key];}, setAccessLevel:async()=>{}
});
async function harness(options={}) {
  const local=options.local || {installation,keepOpen:{linkedin:false,x:false}};
  const windowId=3;
  const session={'circle.window':windowId,'circle.tab.linkedin':{id:1,windowId,target:liFeed},
    'circle.tab.x':{id:91,windowId,target:home}};
  const pages=[
    {id:1,windowId,url:liFeed,active:true,incognito:false,status:'complete'},
    {id:91,windowId,url:home,active:false,incognito:false,status:'complete'},
    ...(options.personal || [])
  ];
  const packets=[],navigated=[],removed=[],runs=[],permits=[],probed=[];
  const decisions=[];
  const channel={onMessage:event(),onDisconnect:event(),postMessage:p=>{
    packets.push(structuredClone(p));
    if(p.type!=='observePage')return;
    const {goal,path,step}=p.page;
    const action=goal==='feed'?(path==='/home'?'scan':'home'):
      goal==='identity'||step>1?'done':'target';
    decisions.push({goal,path,action});
    queueMicrotask(()=>channel.onMessage.fire({type:'pageDecision',installation,id:p.id,action,target:0}));
  }};
  const runtime={id:'fixture',onMessage:event(),onStartup:event(),onInstalled:event(),
    getManifest:()=>manifest,connectNative:()=>channel};
  const tabs={onActivated:event(),onUpdated:event(),onRemoved:event(),
    query:async query=>{
      assert.equal(query.windowId,windowId);
      return structuredClone(pages.filter(t=>t.windowId===query.windowId));
    },
    get:async id=>{
      const t=pages.find(t=>t.id===id);
      if(!t)throw Error('Closed');
      return {...t};
    },
    update:async (id,patch)=>{
      const tab=pages.find(t=>t.id===id);
      assert.equal(tab.windowId,windowId);
      if(patch.active) {
        for(const t of pages)if(t.windowId===windowId)t.active=id===t.id;
        tabs.onActivated.fire({tabId:id,windowId});
      }
      if(patch.url) {
        navigated.push({id,url:patch.url});
        tab.url=options.url || patch.url;
      }
      return {...tab};
    },
    remove:async id=>{removed.push(id);},
    sendMessage:async (id,data,target)=>{
      assert.equal(target.frameId,0);
      if (data.op==='identity') {
        probed.push(id);
        if(id===1)return options.linkedin || {account:linkedIn};
        assert.equal(id,91);
        return options.x || {account:navigated.length && options.actor || owner};
      }
      if (data.op==='cancel') return;
      if (data.op==='feedSurface') return {state:'ready',document:'1'.repeat(32)};
      if (data.op==='observePage') return {token:token(),path:new URL((await tabs.get(id)).url).pathname,
        controls:[],signedIn:true,blocked:false,summary:'Signed-in navigation',imageSafe:false};
      assert.equal(id,91);
      assert.equal(data.op,'run');
      const packet=structuredClone(data);
      runs.push(packet);
      const cmd=packet.cmd;
      const result={id:cmd.id,account:cmd.account,reason:'Fixture'};
      if (cmd.type==='read') return {...result,status:'ok',items:options.items || []};
      const tab=await tabs.get(id);
      const permit = (sender={}) => runtime.onMessage.fire({op:'permit',id:cmd.id},
        {id:runtime.id,frameId:0,url:tab.url,tab,...sender},accepted=>permits.push(accepted));
      if (options.gate) options.gate({permit,tabs,channel});
      else permit();
      return {...result,status:'confirmed',url:cmd.kind==='comment'?replied:published,
        receipt:cmd.kind==='comment'?cmd.url:'',...options.result};
    }};
  const chrome={tabs,runtime,storage:{local:storage(local),session:storage(session)},
    windows:{getAll:async()=>[{id:windowId,type:'normal',incognito:false}]},
    alarms:{create(){},onAlarm:event()}};
  const context=vm.createContext({chrome,atob,crypto,URL,TextEncoder,
    // The fixture renders a selected page synchronously on tabs.update.
    setTimeout:(fn,n)=>n===600?queueMicrotask(fn):setTimeout(fn,n).unref(),clearTimeout,
    importScripts:file=>vm.runInContext(source(file),context,{filename:file})});
  vm.runInContext(source('worker.js'),context,{filename:'worker.js'});
  await tick();
  if(!options.noWelcome){
    channel.onMessage.fire({type:'welcome'});
    await tick();
  }
  async function send(cmd) {
    const start=packets.length;
    if(cmd.type==='read') channel.onMessage.fire({type:'navigator',installation,enabled:true,x:owner,linkedin:linkedIn});
    channel.onMessage.fire(structuredClone(cmd));
    await tick();
    const result=packets.slice(start).filter(p=>p.type==='result' && p.id===cmd.id);
    assert.equal(result.length,cmd.type==='attachment'?0:1);
    return result[0];
  }
  return {packets,navigated,removed,runs,permits,probed,send,tabs,pages,local,channel,decisions};
}

test('One native installation reports both managed accounts even with only LinkedIn selected',async()=>{
  const w=await harness();
  assert.deepEqual(w.packets[0],{type:'hello',redditReader:true,account:linkedIn,xAccount:owner,installation,version:manifest.version});
  assert.equal(w.pages.find(t=>t.active).id,1);
  w.pages.push({id:3,windowId:5,url:profile});
  w.tabs.onActivated.fire({tabId:3,windowId:5});
  await tick();
  assert.equal(w.packets.at(-1).xAccount,owner);
  w.pages.splice(0,1);
  w.tabs.onRemoved.fire(1,{windowId:3});
  w.channel.onMessage.fire({type:'tabs',action:'keep',installation,site:'linkedin',enabled:false});
  await tick();
  assert.equal(w.packets.at(-1).account,'');
  assert.equal(w.packets.at(-1).xAccount,owner);
  assert.ok(!w.probed.includes(3));
});

test('Ambiguous managed X identity leaves LinkedIn paired and blocks both X reads and writes',async()=>{
  const w=await harness({x:{account:'',conflict:true}});
  assert.equal(w.packets[0].account,linkedIn);
  assert.ok(!w.packets[0].xAccount);
  assert.equal((await w.send(comment())).status,'error');
  assert.equal((await w.send(read('feed',home))).status,'error');
  assert.equal(w.navigated.length,0);
  assert.equal(w.runs.length,0);
});

test('A managed LinkedIn identity conflict leaves the X session usable',async()=>{
  const w=await harness({linkedin:{account:'',conflict:true}});
  assert.equal(w.packets[0].account,'');
  assert.equal(w.packets[0].xAccount,owner);
  assert.equal((await w.send({...read('feed',liFeed),account:linkedIn})).status,'error');
  assert.equal(w.navigated.length,0);
  assert.equal((await w.send(comment())).status,'confirmed');
  assert.equal(w.navigated.length,1);
});

test('Ignore personal pages, incognito and identities reported on the wrong site',async()=>{
  const personal=[{id:7,url:home,windowId:8,incognito:true},{id:8,url:home,windowId:4,frozen:true},
    {id:9,url:home,windowId:4,discarded:true},{id:10,url:home,windowId:4},{id:11,url:liFeed,windowId:4}];
  const w=await harness({personal,x:{account:linkedIn},linkedin:{account:owner}});
  assert.deepEqual([...new Set(w.probed)].sort((a,b)=>a-b),[1,91]);
  assert.ok(!w.packets[0].xAccount);
  assert.equal(w.packets[0].account,'');
});

test('A personal account cannot substitute for a different managed X account',async()=>{
  const personal=[{id:2,windowId:5,url:home,active:true,status:'complete',incognito:false}];
  const w=await harness({personal,x:{account:other}});
  assert.equal(w.packets[0].xAccount,other);
  for(const cmd of [comment(),read('feed',home)]){
    assert.equal((await w.send(cmd)).status,'error');
  }
  assert.equal(w.probed.includes(2),false);
  assert.deepEqual(w.pages.filter(t=>t.windowId===5),personal);
  assert.deepEqual(w.navigated,[]);
  assert.deepEqual(w.runs,[]);
  assert.deepEqual(w.permits,[]);
});

test('The native welcome is required before any reads, writes or navigation',async()=>{
  const w=await harness({noWelcome:true});
  for(const cmd of [comment(),read('feed',home)])assert.equal((await w.send(cmd)).status,'error');
  assert.deepEqual(w.runs,[]);
  assert.deepEqual(w.navigated,[]);
  assert.deepEqual(w.removed,[]);
  assert.equal(w.local.used,undefined);
});

for (const [source,url,observed] of [
  ['feed',home,[item('post'),item('own',owner)]],
  ['notifications','https://x.com/notifications',[item('post'),item('notification')]],
  ['following',owner+'/following',[item('following')]],
  ['followers',owner+'/followers',[item('follower')]],
  ['own',owner,[item('own',owner)]],
  ['profile',profile,[item('profile'),item('post')]]
]) {
  test('X '+source+' admits only expected evidence and reuses its managed reader tab',async()=>{
    const w=await harness({items:observed}), result=await w.send(read(source,url));
    assert.equal(result.status,'ok',result.reason);
    assert.deepEqual(result.items,observed);
    assert.deepEqual(w.decisions[0],{goal:source,path:'/home',action:source==='feed'?'scan':'target'});
    assert.deepEqual(w.navigated,source==='feed'?[]:[{id:91,url}]);
    assert.deepEqual(w.removed,[]);
    assert.deepEqual(w.permits,[]);
    assert.equal(w.local.used,undefined);
  });
}
test('X reads reject wrong-source, unrelated or malformed evidence',async()=>{
  const invalid=[item('following'),item('notification'),item('own',profile),item('post',owner),
    ...[{text:''},{url:liFeed},{profile:other},{url:status+'?query'},{date:'yesterday'},{comments:1},{public:false}]
      .map(x=>({...item('post'),...x}))];
  for (const observation of invalid) {
    const w=await harness({items:[observation]});
    const result=await w.send(read('feed',home));
    assert.equal(result.status,'error');
    assert.equal(w.runs.length,1);
    assert.deepEqual(result.items,[]);
    assert.deepEqual(w.removed,[]);
  }
});

test('X publication requires intact media for the same account and approval',async()=>{
  const w=await harness();
  const cmd=post();
  assert.equal((await w.send(cmd)).status,'error');
  await w.send({...frame(cmd),account:linkedIn});
  assert.equal((await w.send(cmd)).status,'error');
  await w.send({...frame(cmd),count:2});
  assert.equal((await w.send(cmd)).status,'error');
  assert.equal(w.navigated.length,0);
  await w.send(frame(cmd));
  const result=await w.send(cmd);
  assert.equal(result.status,'confirmed',result.reason);
  assert.equal(result.url,published);
  assert.deepEqual(w.runs,[{op:'run',cmd,managed:true,liveLog:true,media:['YWJj']}]);
  assert.deepEqual(w.permits,[true]);
  assert.deepEqual(w.removed,[]);
  assert.equal(w.local.used[cmd.id],cmd.deadline);
});

for (const build of [comment,link,continuation]) {
  test('X '+build.name+' binds the new receipt, owner and exact parent once across restarts',async()=>{
    const cmd=build(), w=await harness();
    const result=await w.send(cmd);
    assert.equal(result.status,'confirmed',result.reason);
    assert.equal(result.receipt,cmd.url);
    assert.equal(result.url,replied);
    assert.equal((await w.send(cmd)).status,'error');
    assert.equal(w.navigated.length,1);
    const again=await harness({local:w.local});
    assert.equal((await again.send(cmd)).status,'error');
    assert.equal(again.navigated.length,0);
  });
}

test('Grant one X permit only to the assigned origin, live status, frame and tab',async()=>{
  const w=await harness({url:status.replace('engineer_2','Engineer_2'),gate:({permit})=>{
    permit({url:liFeed}); permit({url:status+'?x'}); permit({url:status+'/analytics'});
    permit({url:published}); permit({frameId:1}); permit({tab:{id:2}}); permit(); permit();
  }});
  assert.equal((await w.send(comment())).status,'confirmed');
  assert.deepEqual(w.permits,[false,false,false,false,false,false,true,false]);
});

test('Changed X account, interrupted approval or redirect cannot confirm',async()=>{
  for (const opts of [{actor:other},{url:liFeed},{url:'https://x.com/login'},
    {gate:()=>{}},{gate:({permit,tabs})=>{tabs.onActivated.fire({tabId:7,windowId:3});permit();}}]) {
    const w=await harness(opts);
    assert.equal((await w.send(comment())).status,'error');
    assert.ok(!w.permits.some(Boolean));
  }
});

test('Wrong owner, old status, wrong parent and ambiguous receipts require inspection',async()=>{
  for (const result of [{account:other},{url:status},{url:liFeed},{url:status.replace(profile,owner)},
    {url:replied+'?reply=yes'},{receipt:published},{receipt:''},{id:token()}]) {
    const w=await harness({result}), cmd=comment(), response=await w.send(cmd);
    assert.equal(response.status,'unknown');
    assert.deepEqual(w.permits,[true]);
    assert.ok(!response.receipt && !response.url);
    assert.equal((await w.send(cmd)).status,'error');
  }
});

test('X thread continuations require the explicit flag and a plain approved reply on the paired account',()=>{
  const cmd=continuation();
  assert.ok(X.validate(cmd,installation,now));
  for(const diff of [{thread:false},{thread:undefined},{thread:'true'},{thread:1},
    {approved:0},{body:link().body},{body:'@owner Next'},{body:'A'.repeat(281)},
    {profile,author:'Jordan',url:status},{url:status},{author:'Owner'},{targetText:''},
    {imageSHA256:'a'.repeat(64)},{altText:'Inspected text'}]){
    assert.equal(X.validate({...cmd,...diff},installation,now),false,JSON.stringify(diff));
  }
});
test('the thread flag is specific to X continuation replies',()=>{
  for(const cmd of [post(),read('feed',home),comment(),link()]){
    assert.equal(X.validate({...cmd,thread:true},installation,now),false,cmd.type+' '+cmd.kind);
  }
});
test('X thread source comment follows the last verified continuation, not the opening status',async()=>{
  const child=continuation(), w=await harness();
  const proof=await w.send(child);
  assert.equal(proof.status,'confirmed',proof.reason);
  const terminal=owner+'/status/4884000000000000043';
  const next=await harness({local:w.local,result:{url:terminal}});
  const source={...link(),url:proof.url,targetText:child.body};
  const result=await next.send(source);
  assert.equal(result.status,'confirmed',result.reason);
  assert.equal(result.receipt,replied);
  assert.equal(result.url,terminal);
  assert.equal(next.runs[0].cmd.targetText,child.body);
  assert.equal(next.runs[0].cmd.thread,undefined);
  const mismatch=await harness({result:{url:terminal,receipt:published}});
  const wrong=await mismatch.send({...source,id:token()});
  assert.equal(wrong.status,'unknown');
  assert.ok(!wrong.url&&!wrong.receipt);
});

function richX(kind='gallery') {
  const sha=data=>crypto.createHash('sha256').update(data).digest('hex');
  const png=i=>Buffer.from('89504e470d0a1a0a0000000d4948445200000400000004000'+i,'hex');
  const files=kind==='poll'?[]:kind==='video'?[Buffer.from('000000106674797069736f6d00000001000000086d6f6f76000000086d646174','hex')]:[png(1),png(2)];
  const cmd={...post(),imageSHA256:sha(Buffer.concat(files)),publish:{Kind:kind,Title:'Our test plan',FormatRev:3,
    Assets:files.map((v,i)=>({Name:'file'+i+(kind==='video'?'.mp4':'.png'),Size:v.length,Hash:sha(v),Alt:'Test '+i}))}};
  if(kind==='poll')Object.assign(cmd.publish,{Question:cmd.body,Options:['Less work','Better tests']});
  const bytes=Buffer.concat(files);
  const frames=[bytes.subarray(0,11),bytes.subarray(11)].filter(b=>b.length).map((b,index)=>({
    ...frame(cmd),chunk:b.toString('base64'),index,count:2
  }));
  return {cmd,frames}
}
for(const kind of ['gallery','video','poll']){
  test('X '+kind+' forwards the exact metadata and ordered bytes once under its own receipt',async()=>{
    const {cmd,frames}=richX(kind),w=await harness();
    for(const m of frames)await w.send(m);
    const result=await w.send(cmd);
    assert.equal(result.status,'confirmed',result.reason);
    assert.equal(result.url,published);
    assert.deepEqual(w.runs,[{op:'run',cmd,managed:true,liveLog:true,media:frames.map(m=>m.chunk)}]);
    assert.deepEqual(w.permits,[true]);
    for(const m of frames)await w.send(m);
    assert.equal((await w.send(cmd)).status,'error');
    assert.equal(w.runs.length,1);
  });
}
test('X poll needs the approved question, zero attached bytes and a current approval',async()=>{
  const w=await harness();
  for(const patch of [{body:'Different text'},{approved:0},{deadline:now-1},{imageSHA256:'f'.repeat(64)}]){
    assert.equal((await w.send({...richX('poll').cmd,...patch})).status,'error');
  }
  const {cmd}=richX('poll');
  await w.send(frame(cmd));
  assert.equal((await w.send(cmd)).status,'error');
  assert.equal(w.local.used,undefined);
  assert.equal(w.navigated.length,0);
});
test('X gallery refuses changed sizes and unsupported packages before navigating',async()=>{
  for(const mutate of [
    p=>p.Assets[0].Size++,p=>p.Assets[0].Size=5242881,p=>p.Assets.pop(),p=>p.Kind='document',
    p=>p.Assets[1].Hash='',p=>p.Assets[0].Data='inline',p=>p.FormatRev=-1
  ]){
    const {cmd,frames}=richX(),w=await harness();
    mutate(cmd.publish);
    for(const m of frames)await w.send(m);
    assert.equal((await w.send(cmd)).status,'error');
    assert.equal(w.navigated.length,0);
    assert.equal(w.local.used,undefined);
  }
});
test('X gallery never confirms a receipt on another profile, network or noncanonical route',async()=>{
  for(const url of [status,liFeed,published+'?via=home','']){
    const {cmd,frames}=richX(),w=await harness({result:{url}});
    for(const m of frames)await w.send(m);
    const result=await w.send(cmd);
    assert.equal(result.status,'unknown');
    assert.ok(!result.url&&!result.receipt);
    assert.deepEqual(w.permits,[true]);
  }
});
