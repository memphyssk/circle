/* Exercise both MV3 scripts through their registered Chrome events. No browser,
   LinkedIn, account, or native host is contacted. DOM tests live separately. */
'use strict';
const {test} = require('node:test');
const assert = require('node:assert/strict');
const crypto = require('node:crypto');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const script = f => fs.readFileSync(path.join(__dirname, '../../Extension', f), 'utf8');
const manifest = JSON.parse(script('manifest.json'));
const extension = 'jjodpeaohgfhmjdmkfeijagdakdegppi';
const installation = '7842ead4-7128-4775-8789-72c60405dbdb';
const origin = 'https://www.linkedin.com';
const account = origin + '/in/owner/';
const profile = origin + '/in/contact/';
const other = origin + '/in/someone-else/';
const post = origin + '/feed/update/urn:li:activity:1234567890/';
const anotherPost = post.replace('1234567890','9876543210');
const comment = n => post + '?commentUrn=' + encodeURIComponent('urn:li:comment:(activity:1234567890,'+n+')');
const kinds = ['reaction', 'reply', 'message', 'invitation'];
const start = Date.UTC(2026,11,16,10,15);
const tick = () => new Promise(resolve => setImmediate(resolve));
const token = () => crypto.randomBytes(16).toString('hex');

function command(kind) {
  const message = {type:'execute',kind,id:token(),installation,account,profile,author:'Morgan Lee',
    approved:start - 250,deadline:start + 120000,targetText:''};
  const data = {
    reaction: {url:post, targetText:'We just shipped.',body:'Celebrate'},
    reply: {url:post, commentURL:comment(78), targetText:'How did you test the release?',body:'We tested the checkout flow.'},
    message: {url:profile, body:'Happy birthday!'},
    invitation: {url:profile, body:'I enjoyed your conference talk. Let’s connect.'}
  };
  return {...message,...data[kind]};
}
function event() {
  const listeners = [];
  return {addListener: fn => listeners.push(fn), fire: (...args) => listeners.forEach(fn => fn(...args))};
}

const storage = data => ({
  get:async k=>Object.fromEntries((k===null?Object.keys(data):[].concat(k)).map(key=>[key,structuredClone(data[key])])),
  set:async v=>Object.assign(data,structuredClone(v)),
  remove:async k=>{for(const key of [].concat(k))delete data[key];}, setAccessLevel:async()=>{}
});
async function startWorker(options={}) {
  let now = start;
  const packets = [], navigated = [], runs = [], permissions = [], deliveries = [];
  const local = options.storage || {installation,keepOpen:{linkedin:false,x:false}};
  const page = {id:2,windowId:3,url:origin+'/feed/',active:true,incognito:false,status:'complete'};
  const session = {'circle.window':3,'circle.tab.linkedin':{id:2,windowId:3,target:page.url}};
  const decisions = [];
  const port = {onDisconnect:event(), onMessage:event(), postMessage:p => {
    packets.push(structuredClone(p));
    if (p.type!=='observePage') return;
    const {goal,path,step}=p.page;
    const action=goal==='feed' ? (path==='/feed/'?'scan':'home') :
      goal==='identity' || step>1?'done':'target';
    decisions.push({goal,path,action});
    queueMicrotask(()=>port.onMessage.fire({type:'pageDecision',installation,id:p.id,action,target:0}));
  }};
  const runtime = {id:extension, onMessage:event(), onInstalled:event(), onStartup:event(),
    getManifest:() => manifest, connectNative:name => {
      if (name !== 'com.circle.bridge') throw new Error('Unexpected native host.');
      return port;
    }};
  function permit(cmd,tab,changes={}) {
    let answer;
    runtime.onMessage.fire({id:cmd.id,op:'permit',...changes.message},
      {id:extension,frameId:0,url:cmd.url,tab:{...page,id:tab},...changes.sender}, value => {answer=value;});
    permissions.push(answer);
    return answer;
  }
  const tabs = {
    onActivated:event(), onUpdated:event(),
    query:async query => {
      assert.equal(query.windowId,page.windowId);
      return [{...page}];
    },
    update:async (id,params) => {
      assert.equal(id,page.id);
      if (params.url) navigated.push({id,url:params.url});
      Object.assign(page,params,options.tab);
      return {...page};
    },
    get:async id => {
      assert.equal(id,page.id);
      return {...page};
    },
    sendMessage:async (tab, payload, opts) => {
      if (opts.frameId !== 0) throw Error('Wrong content frame.');
      if (payload.op === 'feedSurface') return {state:'ready',document:'1'.repeat(32)};
      if (payload.op === 'observePage') return {token:token(),path:new URL(page.url).pathname,controls:[],
        signedIn:true,blocked:false,summary:'Signed-in navigation',imageSafe:false};
      if (payload.op === 'identity') return {account:navigated.length && options.visible || account};
      if (payload.op === 'cancel') return true;
      if (tab !== 2 || payload.op !== 'run') throw new Error('Unexpected content command.');
      const cmd = structuredClone(payload.cmd);
      runs.push(cmd);
      deliveries.push(structuredClone(payload));
      const auth = changes => permit(cmd,tab,changes);
      if (options.gate) await options.gate({auth, cmd, tabs, port, setTime:t => {now=t;}});
      else auth();
      return {id:cmd.id,account:cmd.account,status:'confirmed',url:cmd.url,reason:'Verified by fixture.',
        receipt:cmd.kind==='reply' ? comment(81) : '',...options.result};
    }
  };
  const chrome = {runtime,tabs,alarms:{create(){},onAlarm:event()},
    windows:{getAll:async()=>[{id:page.windowId,type:'normal',incognito:false}]},
    storage:{local:storage(local),session:storage(session)}};
  const context = vm.createContext({chrome, URL, crypto, atob, TextEncoder,
    // The fixture renders a selected page synchronously on tabs.update.
    setTimeout:(fn,n)=>n===600?queueMicrotask(fn):setTimeout(fn,n).unref(),clearTimeout,
    Date:class extends Date { static now(){return now;} },
    importScripts:file => vm.runInContext(script(file), context, {filename:file})});
  vm.runInContext(script('worker.js'),context,{filename:'worker.js'});
  await tick();
  assert.deepEqual(packets[0],{type:'hello',redditReader:true,account,installation,version:manifest.version});
  port.onMessage.fire({type:'welcome'});
  await tick();
  async function dispatch(cmd) {
    const first = packets.length;
    if (cmd.type==='read') port.onMessage.fire({type:'navigator',installation,enabled:true,linkedin:account});
    port.onMessage.fire(structuredClone(cmd));
    await tick();
    const results = packets.slice(first).filter(p=>p.type==='result' && p.id===cmd.id);
    if(cmd.type==='attachment'){assert.equal(results.length,0);return;}
    assert.equal(results.length,1,'Expected one native result for this request');
    const [result] = results;
    assert.equal(result.account,cmd.account);
    return result;
  }
  return {dispatch, runs, navigated, packets, local, permissions, deliveries, decisions};
}

for (const kind of kinds) {
  test(kind+' passes the approved payload to one tab and returns a verified native result',async()=>{
    const cmd=command(kind), w=await startWorker();
    const result=await w.dispatch(cmd);
    assert.deepEqual(w.runs,[cmd]);
    assert.deepEqual(w.navigated,[{id:2,url:cmd.url}]);
    assert.deepEqual(w.permissions,[true]);
    assert.equal(w.local.used[cmd.id],cmd.deadline);
    assert.equal(result.status,'confirmed');
    assert.equal(result.url,cmd.url);
    assert.equal(result.receipt,kind==='reply'?comment(81):'');
    assert.equal(w.packets.at(-1).account,account);
  });
  test(kind+' cannot reuse a token after completion or worker restart',async()=>{
    const cmd=command(kind), w=await startWorker();
    assert.equal((await w.dispatch(cmd)).status,'confirmed');
    assert.equal((await w.dispatch(cmd)).status,'error');
    assert.equal(w.navigated.length,1);
    const second=await startWorker({storage:w.local});
    assert.equal((await second.dispatch(cmd)).status,'error');
    assert.equal(second.navigated.length,0);
  });
  test(kind+' rejects expired and mismatched requests before navigating',async()=>{
    const w=await startWorker();
    const changes = [{deadline:start},{approved:start+60000},{approved:0},{installation:'wrong'},
      {author:''},{profile:account},{url:'https://example.invalid/'},{body:' '},{url:command(kind).url+'?x=1'}];
    if (kind==='reaction') changes.push({body:'Dislike'},{url:profile},{targetText:''});
    if (kind==='message' || kind==='invitation') changes.push({profile:other},{url:other},{approved:null},{approved:undefined});
    if (kind==='invitation') changes.push({body:'x'.repeat(201)});
    if (kind==='reply') changes.push({commentURL:comment(10).replace(post,anotherPost)},
      {commentURL:comment(10)+'&extra=1'},{commentURL:''},{body:'@Other Hello'},{targetText:''});
    for (const diff of changes) {
      const result=await w.dispatch({...command(kind),...diff});
      assert.equal(result.status,'error',JSON.stringify(diff));
    }
    assert.equal(w.navigated.length,0);
    assert.equal(w.local.used,undefined);
  });
  test(kind+' rejects confirmation without a permit and isolates changed identities',async()=>{
    const cmd=command(kind);
    const missing=await startWorker({gate:()=>{}});
    assert.equal((await missing.dispatch(cmd)).status,'error');
    assert.deepEqual(missing.permissions,[]);
    const switched=await startWorker({visible:other});
    assert.equal((await switched.dispatch(cmd)).status,'error');
    assert.equal(switched.runs.length,0);
    for (const result of [{account:other},{id:token()},{url:kind==='reaction'||kind==='reply'?anotherPost:other}]) {
      const w=await startWorker({result});
      const response=await w.dispatch(cmd);
      // Session identity and the one-shot permit remain transport guards.
      // A destination or receipt mismatch is semantic evidence for the
      // agent, so the worker forwards it unchanged.
      assert.equal(response.status, result.account || result.id ? 'unknown' : 'confirmed');
      assert.deepEqual(w.permissions,[true]);
      assert.equal((await w.dispatch(cmd)).status,'error');
      assert.equal(w.navigated.length,1);
    }
  });
}

test('reply receipt meaning is owned by the agent, not the worker', async()=>{
  const cmd=command('reply');
  for (const receipt of ['',post,cmd.commentURL,decodeURIComponent(cmd.commentURL),
    comment(81).replace(post,anotherPost),comment(81).replace('%3A1234567890','%3A8888888888'),
    comment(81)+'#reply',comment(81)+'&other=true']) {
    const w=await startWorker({result:{receipt}});
    const result=await w.dispatch(cmd);
    assert.equal(result.status,'confirmed',receipt);
    assert.equal(result.receipt,receipt);
    assert.equal(w.navigated.length,1);
  }
});

test('only the assigned extension, main frame, route, tab and ID can spend one permit',async()=>{
  const cmd=command('reaction');
  const w=await startWorker({gate:({auth})=>{
    auth({sender:{id:'other'}});
    auth({sender:{frameId:1}});
    auth({sender:{url:anotherPost}});
    auth({sender:{url:'https://example.invalid/'}});
    auth({sender:{tab:{id:77,windowId:3,active:true}}});
    auth({sender:{tab:{id:2,windowId:4,active:true}}});
    auth({sender:{tab:{id:2,windowId:3,active:false}}});
    auth({message:{id:token()}});
    auth();
    auth();
  }});
  assert.equal((await w.dispatch(cmd)).status,'confirmed');
  assert.deepEqual(w.permissions,[false,false,false,false,false,false,false,false,true,false]);
});

test('pausing, tab takeover or expiry before the final permission blocks confirmation',async()=>{
  for (const interrupt of [
    ({port,cmd})=>port.onMessage.fire({type:'pause',id:cmd.id}),
    ({tabs})=>tabs.onActivated.fire({tabId:16,windowId:3}),
    ({setTime,cmd})=>setTime(cmd.deadline)
  ]) {
    const w=await startWorker({gate:ctx=>{interrupt(ctx);ctx.auth();}});
    assert.equal((await w.dispatch(command('message'))).status,'error');
    assert.deepEqual(w.permissions,[false]);
  }
});


test('worker forwards verified LinkedIn second-degree public posts to native without a write permit',async()=>{
  const item={id:post,author:'Morgan Lee',profile,url:post,kind:'post',date:'',
    text:'What should we test next?',public:true,degree:2};
  for(const patch of [{},{public:false},{degree:3},{kind:'own'}]){
    const w=await startWorker({result:{status:'ok',items:[{...item,...patch}]},gate:()=>{}});
    const cmd={type:'read',id:token(),installation,account,url:origin+'/feed/',source:'feed',since:0,limit:5,deadline:start+120000};
    const result=await w.dispatch(cmd);
    assert.deepEqual(w.decisions,[{goal:'feed',path:'/feed/',action:'scan'}]);
    assert.deepEqual(w.navigated,[]);
    assert.deepEqual(w.permissions,[]);
    if(!Object.keys(patch).length){
      assert.equal(result.status,'ok',result.reason);
      assert.deepEqual(result.items,[item]);
    }else{
      assert.equal(result.status,'error',result.reason);
      assert.deepEqual(result.items,[]);
    }
  }
});

test('LinkedIn preview evidence leaves completion semantics to the reader agent',async()=>{
  const preview={profile:other,author:'Morgan Lee',text:'A visible excerpt.'};
  const w=await startWorker({gate:()=>{},result:{status:'ok',items:[],previews:[preview],scan:{lane:'relevant',stop:'end of feed',seen:1,batches:1,known:0,partial:false}}});
  const cmd={type:'read',id:token(),installation,account,url:origin+'/feed/',source:'feed',since:0,limit:5,
    deadline:start+120000,feed:{deep:true,lane:'relevant',known:[]}};
  const result=await w.dispatch(cmd);
  assert.equal(result.status,'ok',result.reason);
  assert.deepEqual(result.previews,[preview]);
  assert.equal(result.scan.stop,'end of feed');
  assert.deepEqual(w.permissions,[]);
});

const sha256=bytes=>crypto.createHash('sha256').update(bytes).digest('hex');
function richCommand(kind='document'){
  const data=kind==='poll'?Buffer.alloc(0):kind==='document'?Buffer.from('%PDF-1.7\nTest PDF\n%%EOF'):
    Buffer.from('000000106674797069736f6d00000001000000086d6f6f76000000086d646174','hex');
  const publish={Kind:kind,FormatRev:2,Title:'Quarterly update'};
  if(kind==='poll')Object.assign(publish,{Question:'What should we test?',Options:['Search','Shipping']});
  else publish.Assets=[{Name:kind==='video'?'feature.mp4':'report.pdf',Size:data.length,Alt:'An update.',Hash:sha256(data)}];
  const cmd={type:'execute',kind:'post',id:token(),installation,account,approved:start-500,deadline:start+120000,
    url:origin+'/feed/',audience:'public',body:'A question for the team.',altText:'An update.',imageSHA256:sha256(data),publish};
  const frames=[data.subarray(0,6),data.subarray(6)].filter(b=>b.length).map((b,index)=>({
    type:'attachment',id:cmd.id,installation,account,deadline:cmd.deadline,index,count:2,chunk:b.toString('base64')
  }));
  return {cmd,frames};
}
for(const kind of ['poll','document','video']){
  test('LinkedIn '+kind+' dispatches exactly the approved package and verifies the publication URL',async()=>{
    const {cmd,frames}=richCommand(kind), w=await startWorker({result:{url:post}});
    for(const frame of frames)await w.dispatch(frame);
    const result=await w.dispatch(cmd);
    assert.equal(result.status,'confirmed',result.reason);
    assert.equal(result.url,post);
    assert.deepEqual(w.permissions,[true]);
    assert.deepEqual(w.deliveries,[{op:'run',cmd,managed:true,liveLog:true,media:frames.map(f=>f.chunk)}]);
    assert.equal(w.local.used[cmd.id],cmd.deadline);
    const retry=await startWorker({storage:w.local,result:{url:post}});
    for(const frame of frames)await retry.dispatch(frame);
    assert.equal((await retry.dispatch(cmd)).status,'error');
    assert.equal(retry.navigated.length,0);
  });
}
test('a LinkedIn poll cannot consume an unexpected attachment for the same approval',async()=>{
  const w=await startWorker(),{cmd}=richCommand('poll');
  await w.dispatch({...richCommand().frames[0],id:cmd.id,count:1});
  const result=await w.dispatch(cmd);
  assert.equal(result.status,'error');
  assert.match(result.reason,/unexpected media/i);
  assert.deepEqual(w.navigated,[]);
  assert.equal(w.local.used,undefined);
});
test('LinkedIn package dispatch rejects stale, shortened or oversized frames before claiming',async()=>{
  for(const change of [{chunk:'YQ=='},{chunk:'A'.repeat(524292)},{index:0},{count:65},
      {deadline:start-1},{deadline:start+10000},{account:other},{id:token()}]){
    const w=await startWorker(),{cmd,frames}=richCommand();
    await w.dispatch(frames[0]);await w.dispatch({...frames[1],...change});
    assert.equal((await w.dispatch(cmd)).status,'error');
    assert.deepEqual(w.navigated,[]);
    assert.equal(w.local.used,undefined);
  }
});
test('LinkedIn receipt meaning is owned by the agent, not the worker',async()=>{
  for(const result of [{url:origin+'/feed/'},{url:'https://x.com/me/status/1234'},{url:post+'?via=feed'},
      {url:post,account:other},{url:post,id:token()}]){
    const w=await startWorker({result}),{cmd,frames}=richCommand();
    for(const f of frames)await w.dispatch(f);
    const outcome=await w.dispatch(cmd);
    assert.equal(outcome.status, result.account || result.id ? 'unknown' : 'confirmed');
    if (outcome.status==='confirmed') assert.equal(outcome.url,result.url);
    assert.deepEqual(w.permissions,[true]);
  }
});

test('owner profile travels only through a paired read with zero write permissions',async()=>{
  const row={kind:'owner',id:'owner:'+account,author:'Alex',profile:account,url:account,date:'',public:false,text:'Name: Alex\nHeadline: Design lead'};
  for(const diff of [{},{url:profile},{kind:'profile'},{profile:other},{public:true}]){
    const w=await startWorker({result:{status:'ok',items:[{...row,...diff}]},gate:()=>{}});
    const r=await w.dispatch({type:'read',source:'owner',id:token(),installation,account,url:account,since:0,limit:1,deadline:start+120000});
    const good=!Object.keys(diff).length;
    assert.deepEqual(w.permissions,[]);
    assert.equal(r.status,good?'ok':'error',r.reason);
    assert.deepEqual(r.items,good?[row]:[]);
    assert.deepEqual(w.decisions[0],{goal:'owner',path:'/feed/',action:'target'});
    assert.equal(w.navigated[0].url,account);
  }
});
