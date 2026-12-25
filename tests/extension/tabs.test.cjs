/* Exercise the shipped MV3 worker with simulated Chrome events. Tabs returned by
   Chrome omit fixture identity. It can only be obtained via a main-frame probe. */
'use strict';
const {test} = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const crypto = require('node:crypto');
const source = name => fs.readFileSync(path.join(process.env.BRIDGE_SOURCE||path.join(__dirname,'../../Extension'),name),'utf8');
const manifest = JSON.parse(source('manifest.json'));
const extension = 'jjodpeaohgfhmjdmkfeijagdakdegppi';
const installation = crypto.randomUUID();
const linkedin = 'https://www.linkedin.com/feed/';
const self = 'https://www.linkedin.com/in/me/';
const account = 'https://www.linkedin.com/in/owner/';
const other = 'https://www.linkedin.com/in/somebody/';
const x = 'https://x.com/home';
const xAccount = 'https://x.com/owner';
const tick = () => new Promise(resolve => setImmediate(resolve));
const bothOff = () => ({installation,keepOpen:{linkedin:false,x:false}});
const justLI = () => ({installation,keepOpen:{linkedin:true,x:false}});
const justX = () => ({installation,keepOpen:{linkedin:false,x:true}});
const token = () => crypto.randomBytes(16).toString('hex');
function event() {
  const fns = [];
  return {addListener:fn => fns.push(fn), fire:(...args) => fns.forEach(fn => fn(...args))};
}
function storage(data) {
  return {
    get:async k => k == null ? structuredClone(data) :
      Object.fromEntries([].concat(k).map(key => [key,structuredClone(data[key])])),
    set:async value => Object.assign(data,structuredClone(value)),
    remove:async keys => { for (const k of [].concat(keys)) delete data[k]; },
    setAccessLevel:async () => {}
  };
}
async function harness(opts = {}) {
  const session = opts.session || {}, local = opts.local || {installation};
  const pages = opts.pages || [], created = [], activated = [], focused = [], sent = [], timers = new Map();
  const probes = [], navigated = [], removed = [], runs = [], cancellations = [], decisions = [];
  const windows = opts.windows || [{id:1,type:'normal',focused:true}], newWindows = [];
  const denied = new Set(opts.denied);
  let next = Math.max(99,...pages.map(t=>t.id)), nextTimer = 0, current, now = Date.now();
  const runtime = {id:extension,getManifest:() => manifest,getURL:path => 'chrome-extension://' + extension + '/' + path,
    onStartup:event(),onInstalled:event(),onMessage:event(),connectNative:() => {
      if (opts.offline) throw Error('Offline');
      current = {onMessage:event(),onDisconnect:event(),postMessage:msg => {
        sent.push(structuredClone(msg));
        if (msg.type!=='observePage' || msg.page.goal==='identity' || opts.readAgent==='timeout') return;
        const {site,goal,path,step}=msg.page;
        const action=goal==='feed' ? (path===new URL(site==='linkedin'?linkedin:x).pathname?'scan':'home') :
          step===1?'target':'done';
        decisions.push({site,goal,path,action});
        const port=current;
        queueMicrotask(()=>port.onMessage.fire({type:'pageDecision',installation,id:msg.id,action,target:0}));
      }};
      return current;
    }};
  const get = id => {
    const tab = pages.find(t => t.id === id);
    if (!tab) throw Error('Tab closed');
    return tab;
  };
  const exposed = ({actor,discover,...tab}) => structuredClone(tab);
  const simulate = (tab,url) => Object.assign(tab,{url,status:'complete',discover:undefined,discarded:false,frozen:false,
    actor:url.startsWith('https://x.com/') ? xAccount : account},opts.page?.(url,tab));
  function create(info) {
    const tab = simulate({id:++next,incognito:false,...info},info.url);
    pages.push(tab);
    created.push(exposed(tab));
    return exposed(tab);
  }
  function select(id) {
    const {windowId} = get(id);
    for (const tab of pages) if (tab.windowId===windowId) tab.active=tab.id===id;
    tabs.onActivated.fire({tabId:id,windowId});
  }
  const tabs = {onUpdated:event(),onRemoved:event(),onActivated:event(),onCreated:event(),onAttached:event(),
    onDetached:event(),onReplaced:event(),
    query:async query => {
      if (query.url) {
        assert.equal(query.windowType,'normal');
        assert.ok(query.url.every(match => manifest.host_permissions.includes(match)));
      } else assert.ok(Number.isInteger(query.windowId));
      return pages.filter(t => (query.windowId===undefined || t.windowId===query.windowId) &&
        (!query.url || query.url.some(pattern => t.url?.startsWith(pattern.slice(0,-1))))).map(exposed);
    },
    get:async id => exposed(get(id)),
    create:async info => create(info),
    remove:async id => { removed.push(id); close(id); },
    update:async (id,patch) => {
      const t=get(id);
      if (patch.active) { activated.push(id); select(id); }
      if (patch.url) {
        navigated.push({id,url:patch.url});
        simulate(t,patch.url);
      }
      return exposed(t);
    },
    sendMessage:async (id,payload,target) => {
      const t = get(id);
      assert.equal(target.frameId,0);
      if (payload.op === 'run') {
        runs.push({id,...structuredClone(payload)});
        return opts.run(payload,t);
      }
      if (payload.op === 'cancel') { cancellations.push(id); return true; }
      if (payload.op==='observePage') return {token:token(),path:new URL(t.url).pathname,controls:[],
        signedIn:true,blocked:false,summary:'Signed-in navigation',imageSafe:false};
      if (payload.op==='feedSurface') return {state:'ready',document:'1'.repeat(32)};
      assert.ok(['identity','discover'].includes(payload.op));
      probes.push({id,op:payload.op});
      const actor = payload.op==='discover' && t.discover!==undefined ? t.discover : t.actor;
      if (actor === null) throw Error('No content script');
      return typeof actor === 'object' ? structuredClone(actor) : {account:actor || ''};
    }};
  const chrome = {runtime,tabs,storage:{local:storage(local),session:storage(session)},
    alarms:{onAlarm:event(),create:async () => {}},
    permissions:{contains:async ({origins}) => !denied.has(origins[0])},
    windows:{onCreated:event(),getAll:async () => structuredClone(windows),create:async info => {
      newWindows.push(structuredClone(info));
      const id=Math.max(8,...windows.map(w=>w.id))+1;
      const w={id,type:info.type,incognito:info.incognito,focused:info.focused};
      windows.push(w);
      return {...w,tabs:[create({url:info.url,windowId:id,active:true})]};
    },update:async (id,change) => {
      assert.deepEqual(structuredClone(change),{focused:true});
      focused.push(id);
    }}};
  const ctx = vm.createContext({chrome,atob,crypto,URL,TextEncoder,
    Date:class extends Date { static now(){return now;} },
    setTimeout:(fn,delay) => {timers.set(++nextTimer,{fn,due:now+delay}); return nextTimer;},
    clearTimeout:id => timers.delete(id),
    importScripts:name => vm.runInContext(source(name),ctx,{filename:name})});
  vm.runInContext(source('worker.js'),ctx,{filename:'worker.js'});
  await tick();
  const popup = (action,site,enabled,override = {}) => new Promise(resolve => {
    const sender = {id:extension,url:runtime.getURL('popup.html'),...override};
    runtime.onMessage.fire({op:'circleTabs',action,site,enabled},sender,val => resolve(structuredClone(val)));
  });
  async function advance(ms=3000) {
    const end=now+ms;
    await tick();
    for(let n=0;;n++) {
      const next=[...timers].filter(([,t])=>t.due<=end).sort((a,b)=>a[1].due-b[1].due)[0];
      if (!next) break;
      assert.ok(n<1000,'Timer loop');
      const [id,{fn,due}]=next;
      timers.delete(id);
      now=due;
      fn();
      await tick();
    }
    now=end;
  }
  async function native(cmd) {
    if (cmd.type==='read' && opts.readAgent!=='disabled') {
      current.onMessage.fire({type:'navigator',installation,enabled:true,linkedin:account,x:xAccount});
    }
    current.onMessage.fire(cmd);
    await tick();
  }
  function alarm() { chrome.alarms.onAlarm.fire({name:'circle.reconnect'}); }
  function close(id,closing = false) {
    const {windowId}=get(id);
    pages.splice(pages.findIndex(t => t.id === id),1);
    if (!pages.some(t=>t.windowId===windowId)) {
      const i=windows.findIndex(w=>w.id===windowId);
      if(i!==-1) windows.splice(i,1);
    }
    tabs.onRemoved.fire(id,{isWindowClosing:closing,windowId});
  }
  function update(id,patch) {
    const t=Object.assign(get(id),patch);
    const {actor,discover,...change}=patch;
    tabs.onUpdated.fire(id,change,exposed(t));
  }
  return {chrome,pages,created,activated,focused,probes,sent,session,local,denied,windows,newWindows,
    navigated,removed,runs,cancellations,decisions,get,select,now:()=>now,status:()=>popup('status'),
    welcome:() => native({type:'welcome'}),disconnect:() => current.onDisconnect.fire(),
    popup,native,advance,alarm,close,update};
}

test('only an acknowledged native connection receives the local heartbeat',async()=>{
  const h=await harness({local:bothOff()});
  const beats=()=>h.sent.filter(m=>m.type==='heartbeat');
  h.alarm();
  assert.deepEqual(beats(),[]);
  await h.welcome();
  h.alarm();
  assert.deepEqual(beats(),[{type:'heartbeat'}]);
  h.disconnect();
  h.alarm();
  assert.equal(beats().length,1);
});

test('the Mac must acknowledge a port before reporting connected or accepting tab controls',async()=>{
  const h=await harness({local:bothOff()});
  assert.equal((await h.status()).connected,false);
  const cmd={type:'tabs',action:'check',site:'x',installation};
  await h.native(cmd);
  assert.deepEqual(h.created,[]);
  await h.welcome();
  assert.equal((await h.status()).connected,true);
  assert.deepEqual(h.sent.at(-1),{type:'hello',redditReader:true,installation,version:manifest.version,account:'',
    linkedInState:'missing',xState:'missing',linkedInKeep:false,xKeep:false});
  const total=h.sent.length;
  await h.welcome();
  await h.native({...cmd,installation:'other'});
  await h.native({...cmd,site:'https://example.invalid/'});
  assert.equal(h.sent.length,total);
  assert.deepEqual(h.created,[]);
  await h.native(cmd);
  assert.equal(h.created.length,1);
  assert.equal(h.created[0].url,x);
  assert.deepEqual(h.focused,[]);
  await h.native({...cmd,action:'open'});
  assert.equal(h.created.length,1);
  assert.deepEqual(h.focused,[h.created[0].windowId]);
  h.disconnect();
  assert.equal((await h.status()).connected,false);
});

test('only the extension popup can issue UI commands, including while the Mac is offline',async()=>{
  const h=await harness({offline:true,local:bothOff()});
  for (const sender of [{id:'wrong'},{url:x},{tab:{id:99}},{url:'chrome-extension://'+extension+'/other.html'}]) {
    assert.equal(await h.popup('open','x',true,sender),false);
  }
  assert.equal(await h.popup('open','https://example.invalid/'),false);
  assert.equal(await h.popup('keep','linkedin','false'),false);
  assert.equal(await h.popup('maintain','x'),false);
  assert.deepEqual(h.created,[]);
  assert.equal((await h.popup('open','x')).connected,false);
  assert.equal(h.created.length,1);
  assert.equal(h.created[0].url,x);
});

test('startup, install and concurrent alarms open one unfocused normal window and two tabs',async()=>{
  const h=await harness({offline:true,windows:[{id:7,type:'normal',incognito:true,focused:true},{id:3,type:'normal'}]});
  h.chrome.runtime.onStartup.fire();
  h.chrome.runtime.onInstalled.fire();
  h.alarm(); h.alarm();
  await h.advance();
  assert.deepEqual(h.newWindows,[{url:linkedin,focused:false,incognito:false,type:'normal'}]);
  assert.deepEqual(h.created.map(t=>[t.url,t.windowId,t.active]),[[linkedin,9,true],[x,9,false]]);
  assert.deepEqual(h.focused,[]);
  h.close(100);
  await h.advance();
  assert.deepEqual(h.created.map(t=>[t.url,t.windowId]),[[linkedin,9],[x,9],[linkedin,9]]);
  h.windows.splice(1,1);
  h.close(101,true); h.close(102,true);
  h.alarm();
  await h.advance();
  assert.equal(h.created.length,3,'no automatic opening with only a private window');
  await h.popup('open','x');
  assert.equal(h.created.length,4);
  assert.equal(h.created.at(-1).incognito,false);
});

test('opening a feed reconnects a previously offline browser without waiting for the alarm',async()=>{
  const options={offline:true,pages:[{id:10,url:x,status:'loading',windowId:1}]};
  const h=await harness(options);
  assert.equal(h.sent.length,0);
  options.offline=false;
  h.update(10,{url:x,status:'complete',actor:xAccount});
  await h.advance(6000);
  assert.equal(h.sent[0].type,'hello');
  await h.welcome();
  assert.equal((await h.status()).connected,true);
});

test('existing user tabs with stale scripts never become the working tabs or block pairing',async()=>{
  const personal=[
    {id:1,url:linkedin,windowId:1,status:'complete',actor:''},
    {id:2,url:account,windowId:1,status:'complete',actor:''},
    {id:3,url:x,windowId:1,status:'complete',actor:null,active:true},
    {id:4,url:x,windowId:2,status:'complete',actor:xAccount,incognito:true}
  ];
  const h=await harness({pages:structuredClone(personal)});
  await h.welcome();
  await h.advance();
  assert.deepEqual(h.created.map(t=>t.url),[linkedin,x]);
  assert.equal(h.sent.at(-1).account,account);
  assert.equal(h.sent.at(-1).xAccount,xAccount);
  assert.equal(h.sent.at(-1).linkedInState,'ready');
  assert.equal(h.sent.at(-1).xState,'ready');
  assert.ok(!h.probes.some(p=>p.id<=4),'personal tabs must not be used, even to identify an account');
  await h.popup('open','x');
  assert.equal(h.activated.at(-1),101);
  assert.equal(h.focused.at(-1),9);
  assert.deepEqual(h.pages.slice(0,4),personal);
  assert.deepEqual(h.removed,[]);
});

test('worker restart keeps dedicated tabs, per-site settings, and avoids duplicate windows',async()=>{
  const a=await harness();
  await a.welcome();
  await a.advance();
  await a.popup('keep','x',false);
  assert.equal(a.local.keepOpen.x,false);
  assert.equal(a.pages.length,2,'disabling automatic restore does not close the tab');
  const h=await harness({pages:a.pages,windows:a.windows,session:a.session,local:a.local});
  await h.welcome();
  await h.advance();
  assert.deepEqual(h.created,[]);
  assert.deepEqual(h.newWindows,[]);
  h.close(101);
  h.alarm(); h.alarm();
  await h.advance();
  assert.equal((await h.status()).x.state,'missing');
  assert.deepEqual(h.created,[]);
  await h.native({type:'tabs',action:'keep',site:'x',enabled:true,installation});
  assert.deepEqual(h.created.map(t=>[t.url,t.windowId]),[[x,9]]);
  assert.equal(h.sent.at(-1).xKeep,true);
  assert.equal(h.sent.at(-1).linkedInKeep,true);
});

test('hidden URLs during first navigation and withheld site access never multiply tabs',async()=>{
  const h=await harness({denied:['https://x.com/*'],page:()=>({url:undefined,status:'loading'})});
  await h.welcome();
  h.alarm(); h.alarm();
  await h.advance();
  assert.equal((await h.status()).x.state,'noAccess');
  assert.equal(h.created.length,1);
  h.update(100,{status:'complete',url:linkedin,actor:account});
  await h.advance();
  assert.equal(h.sent.at(-1).account,account);
  h.denied.clear();
  h.alarm();
  await h.advance();
  assert.equal(h.created.length,2);
  h.update(101,{status:'complete',url:x,actor:xAccount});
  await h.advance();
  assert.equal(h.sent.at(-1).xAccount,xAccount);
});

test('both sites automatically retry a missing receiver once in the same tab, then back off',async()=>{
  for (const [site,url,actor,local] of [['linkedin',linkedin,account,justLI()],['x',x,xAccount,justX()]]) {
    const h=await harness({local,page:()=>({actor:null})});
    await h.welcome();
    await h.advance(30000);
    h.alarm(); h.alarm();
    await h.advance(30000);
    assert.deepEqual(h.navigated,[{id:100,url}],site);
    assert.equal(h.created.length,1);
    assert.equal((await h.status())[site].state,'noScript');
    h.update(100,{status:'complete',actor});
    await h.advance();
    assert.deepEqual((await h.status())[site],{state:'ready',account:actor,keep:true});
    assert.deepEqual(h.focused,[]);
  }
});

test('X missing actor refreshes once, then recovers after late SPA hydration without a click',async()=>{
  const h=await harness({local:justX(),page:()=>({actor:''})});
  await h.welcome();
  await h.advance(30000);
  assert.deepEqual(h.navigated,[{id:100,url:x}]);
  assert.ok(h.probes.some(p=>p.id===100 && p.op==='discover'));
  assert.ok(!h.sent.at(-1).xAccount);
  h.get(100).actor=xAccount;
  h.alarm();
  await h.advance();
  assert.equal(h.sent.at(-1).xAccount,xAccount);
  assert.equal(h.created.length,1);
  assert.deepEqual(h.focused,[]);
});

test('each site can discover an account via its own navigation when identity is initially empty',async()=>{
  const h=await harness({page:url=>({actor:'',discover:url===x?xAccount:account})});
  await h.welcome();
  await h.advance(10000);
  assert.equal(h.sent.at(-1).account,account);
  assert.equal(h.sent.at(-1).xAccount,xAccount);
  for (const id of [100,101]) assert.ok(h.probes.some(p=>p.id===id && p.op==='discover'));
  const status=await h.status();
  assert.equal(status.linkedin.account,account);
  assert.equal(status.x.account,xAccount);
  assert.deepEqual(h.navigated,[]);
});

test('LinkedIn uses its own /in/me/ redirect and matching signed-in heading to find the profile',async()=>{
  const h=await harness({local:justLI(),page:url=>url===self?
    {url:account,actor:'',discover:{account:'',profileHint:account,signedIn:true}}:{actor:''}});
  await h.welcome();
  await h.advance(20000);
  assert.deepEqual(h.navigated,[{id:100,url:self}]);
  assert.equal(h.created.length,1);
  assert.equal(h.sent.at(-1).account,account);
  assert.equal(h.sent.at(-1).linkedInState,'ready');
  assert.deepEqual(h.focused,[]);
});

test('a LinkedIn URL, unmatched hint, or interrupted self-redirect never identifies the owner',async()=>{
  for (const hint of [{},{signedIn:true},{profileHint:account},{signedIn:true,profileHint:other},
    {signedIn:true,profileHint:account,interrupted:true}]) {
    const h=await harness({local:justLI(),page:url=>url===self?
      {url:account,actor:'',discover:{account:'',...hint}}:{actor:''}});
    await h.welcome();
    await h.advance(30000);
    h.alarm(); h.alarm();
    await h.advance(30000);
    assert.deepEqual(h.navigated,[{id:100,url:self}]);
    assert.ok(h.sent.every(m=>!m.account),JSON.stringify(hint));
    assert.equal(h.created.length,1);
    assert.equal(h.runs.length,0);
  }
});

test('a signed-out or conflicting managed page stops discovery without touching the other site',async()=>{
  for (const state of ['signedOut','conflict']) {
    for (const site of ['linkedin','x']) {
      const h=await harness({page:url=>url===(site==='x'?x:linkedin)?{actor:{account:'',[state]:true}}:{}});
      await h.welcome();
      await h.advance(30000);
      h.alarm();
      await h.advance();
      const status=await h.status();
      assert.equal(status[site].state,state);
      assert.equal(status[site].account,'');
      assert.equal(status[site==='x'?'linkedin':'x'].state,'ready');
      assert.deepEqual(h.navigated,[]);
      assert.equal(h.created.length,2);
    }
  }
});

test('a sign-in restores pairing without a new tab or accepting the signed-out URL as evidence',async()=>{
  const h=await harness({page:url=>url===x?{url:'https://x.com/i/flow/login'}:{}});
  await h.welcome();
  await h.advance();
  assert.equal(h.sent.at(-1).xState,'signedOut');
  assert.ok(!h.sent.at(-1).xAccount);
  h.update(101,{status:'complete',url:x,actor:xAccount});
  await h.advance();
  assert.equal(h.sent.at(-1).xState,'ready');
  assert.equal(h.sent.at(-1).xAccount,xAccount);
  assert.deepEqual(h.navigated,[]);
  assert.equal(h.created.length,2);
});

function read(h,source='owner',isX=false) {
  return {id:token(),installation,type:'read',source,account:isX?xAccount:account,
    url:isX?xAccount:source==='own'?account+'recent-activity/posts/':account,
    limit:source==='own'?500:1,since:0,deadline:h.now()+600000};
}
function evidence(cmd) {
  if (cmd.source==='owner') return {kind:'owner',id:'owner:'+account,profile:account,url:account,
    author:'User',text:'Name: User\nHeadline: Owner',date:'',public:false};
  const url=cmd.account===xAccount?xAccount+'/status/497202794382':'https://www.linkedin.com/feed/update/urn:li:activity:12345678/';
  return {kind:'own',id:url,profile:cmd.account,url,author:'User',text:'Sample post',date:'',public:true};
}
function success(cmd) {
  return {id:cmd.id,account:cmd.account,status:'ok',items:[evidence(cmd)],reason:'fixture'};
}
async function result(h,cmd) {
  const response=()=>h.sent.find(p=>p.type==='result' && p.id===cmd.id);
  if (!response()) await h.advance(45000);
  assert.ok(response(),'worker sent a terminal result');
  return response();
}

test('managed profile and activity scans reuse the two tabs and never focus or close a user tab',async()=>{
  const h=await harness({run:({cmd})=>success(cmd)});
  await h.welcome();
  await h.advance();
  for (const cmd of [read(h),read(h,'own'),read(h,'own',true)]) {
    await h.native(cmd);
    const out=await result(h,cmd);
    assert.equal(out.status,'ok',out.reason);
    assert.deepEqual(out.items,[evidence(cmd)]);
    assert.equal(h.runs.at(-1).id,cmd.account===xAccount?101:100);
    assert.equal(h.runs.at(-1).managed,true);
    assert.ok(h.navigated.some(t=>t.url===cmd.url));
  }
  assert.equal(h.created.length,2);
  assert.deepEqual(h.decisions.filter(d=>d.action==='target').map(d=>[d.site,d.goal]),
    [['linkedin','owner'],['linkedin','own'],['x','own']]);
  assert.deepEqual(h.removed,[]);
  assert.deepEqual(h.focused,[]);
});

for (const readAgent of ['disabled','timeout']) {
  test('profile reads never substitute a direct URL when the agent is '+readAgent,async()=>{
    const h=await harness({readAgent,run:({cmd})=>success(cmd)});
    await h.welcome();
    await h.advance();
    const cmd=read(h);
    await h.native(cmd);
    const out=await result(h,cmd);
    assert.equal(out.status,'error',out.reason);
    assert.deepEqual(out.items,[]);
    assert.equal(h.sent.filter(m=>m.type==='observePage' && m.page.goal==='owner').length,readAgent==='timeout'?1:0);
    assert.deepEqual(h.decisions,[]);
    assert.deepEqual(h.navigated,[]);
    assert.deepEqual(h.runs,[]);
  });
}

test('unrelated Chrome tab switches do not interrupt a read and popup cannot steal a busy tab',async()=>{
  let finish;
  const h=await harness({pages:[{id:2,windowId:1,active:true},{id:3,windowId:1}],
    run:()=>new Promise(resolve=>{finish=resolve;})});
  await h.welcome();
  await h.advance();
  const cmd=read(h);
  await h.native(cmd);
  await h.advance(1000);
  assert.equal(h.runs.length,1);
  const blocked=await h.popup('open','x');
  assert.equal(blocked.busy,true);
  assert.match(blocked.error,/busy|using|working|finish/i);
  h.select(3);
  h.alarm();
  await h.advance();
  assert.deepEqual(h.cancellations,[]);
  assert.deepEqual(h.focused,[]);
  assert.equal(h.created.length,2);
  finish(success(cmd));
  await tick();
  assert.equal((await result(h,cmd)).status,'ok');
  assert.equal((await h.status()).busy,false);
});

test('LinkedIn can verify an actorless owner page by returning to the account controls in that tab',async()=>{
  for (const source of ['owner','own']) {
    const route='https://www.linkedin.com/in/Owner'+(source==='own'?'/recent-activity/all':'')+'?trk=nav';
    const h=await harness({local:justLI(),page:url=>url.startsWith(account)?{url:route,actor:''}:{},
      run:({cmd})=>success(cmd)});
    await h.welcome();
    await h.advance();
    const cmd=read(h,source);
    await h.native(cmd);
    const out=await result(h,cmd);
    assert.equal(out.status,'ok',out.reason);
    assert.deepEqual(out.items,[evidence(cmd)]);
    assert.equal(h.runs[0].ownerProof,cmd.id);
    assert.equal(h.created.length,1);
    assert.ok(h.navigated.at(-1).id===100 && [linkedin,self].includes(h.navigated.at(-1).url));
  }
});

test('no LinkedIn evidence is returned after failed revalidation, even with a matching personal tab',async()=>{
  for (const replacement of ['',other]) {
    let accountNow=account;
    const h=await harness({local:justLI(),pages:[{id:2,url:linkedin,windowId:1,actor:account}],
      page:url=>({actor:url.startsWith(account)?'':accountNow}),run:({cmd})=>{
        accountNow=replacement;
        return success(cmd);
      }});
    await h.welcome();
    await h.advance();
    const cmd=read(h);
    await h.native(cmd);
    const out=await result(h,cmd);
    assert.notEqual(out.status,'ok');
    assert.deepEqual(out.items,[]);
    assert.equal(h.created.length,1);
  }
});

test('post-read identity changes discard both LinkedIn and X profile evidence',async()=>{
  for (const isX of [false,true]) {
    const h=await harness({run:({cmd},tab)=>{
      tab.actor=isX?'https://x.com/somebody':other;
      return success(cmd);
    }});
    await h.welcome();
    await h.advance();
    const cmd=read(h,'own',isX);
    await h.native(cmd);
    const out=await result(h,cmd);
    assert.notEqual(out.status,'ok');
    assert.deepEqual(out.items,[]);
    assert.equal(h.runs.length,1);
  }
});

test('off-target owner redirects and sign-in challenges never start a read or pause all automation',async()=>{
  for (const url of [other,'https://www.linkedin.com/checkpoint/']) {
    const h=await harness({page:target=>target===account?{url,actor:''}:{}});
    await h.welcome();
    await h.advance();
    const cmd=read(h);
    await h.native(cmd);
    // The simulated agent keeps saying done on the wrong page. Advance
    // through the navigator's time budget. No model rate limit in this mock.
    await h.advance(96000);
    const out=await result(h,cmd);
    assert.equal(out.status,'error',out.reason);
    assert.deepEqual(out.items,[]);
    assert.equal(h.runs.length,0);
  }
});

test('LinkedIn can refresh a missing receiver and follow the self redirect in a single attempt',async()=>{
  let feedLoads=0;
  const h=await harness({local:justLI(),page:url=>{
    if (url===linkedin) return {actor:++feedLoads===1?null:''};
    return {url:account,actor:'',discover:{account:'',profileHint:account,signedIn:true}};
  }});
  await h.welcome();
  await h.advance(20000);
  assert.deepEqual(h.navigated,[{id:100,url:linkedin},{id:100,url:self}]);
  assert.equal(h.sent.at(-1).account,account);
  assert.equal((await h.status()).linkedin.account,account);
  assert.equal(h.created.length,1);
});

test('a discarded managed tab recovers in place and a tab moved to a personal window is released',async()=>{
  const h=await harness();
  await h.welcome();
  await h.advance();
  h.update(101,{discarded:true});
  await h.advance();
  assert.deepEqual(h.navigated,[{id:101,url:x}]);
  h.update(101,{discarded:false,status:'complete'});
  await h.advance();
  assert.equal(h.sent.at(-1).xAccount,xAccount);
  h.get(101).windowId=1;
  h.alarm();
  await h.advance();
  assert.deepEqual(h.created.map(t=>[t.url,t.windowId]),[[linkedin,9],[x,9],[x,9]]);
  await h.popup('open','x');
  assert.equal(h.activated.at(-1),102);
  assert.equal(h.get(101).windowId,1);
  assert.deepEqual(h.removed,[]);
});

test('external redirects are left alone and automatic replacement is bounded',async()=>{
  const h=await harness({local:justX(),page:()=>({url:undefined})});
  await h.welcome();
  await h.advance(30000);
  for (let i=0;i<5;i++) { h.alarm(); await h.advance(60000); }
  assert.equal(h.created.length,2);
  assert.deepEqual(h.navigated,[]);
  assert.deepEqual(h.removed,[]);
  assert.deepEqual(h.focused,[]);
  assert.ok(!h.sent.at(-1).xAccount);
});

function write(h) {
  const profile='https://x.com/target';
  return {type:'execute',id:token(),installation,account:xAccount,approved:h.now()-100,deadline:h.now()+60000,
    kind:'comment',url:profile+'/status/497202794382',profile,author:'Author',targetText:'Sample',body:'Good point.'};
}
function permit(h,cmd,tab) {
  let response;
  h.chrome.runtime.onMessage.fire({op:'permit',id:cmd.id},
    {id:extension,frameId:0,url:cmd.url,tab},value=>{response=value;});
  return response;
}
function receipt(cmd) {
  return {id:cmd.id,account:xAccount,status:'confirmed',reason:'fixture',
    url:xAccount+'/status/497202794383',receipt:cmd.url};
}

test('a managed write selects its working tab, needs its own single-use permit, and never focuses the window',async()=>{
  const permits=[];
  const h=await harness({run:({cmd},tab)=>{
    for (const change of [{id:100},{windowId:1},{active:false},{incognito:true}]) {
      permits.push(permit(h,cmd,{...tab,...change}));
    }
    permits.push(permit(h,cmd,tab),permit(h,cmd,tab));
    return receipt(cmd);
  }});
  await h.welcome();
  await h.advance();
  const cmd=write(h);
  await h.native(cmd);
  const out=await result(h,cmd);
  assert.equal(out.status,'confirmed',out.reason);
  assert.deepEqual(permits,[false,false,false,false,true,false]);
  assert.deepEqual(h.activated,[101]);
  assert.deepEqual(h.focused,[]);
  assert.deepEqual(h.navigated,[{id:101,url:cmd.url}]);
  assert.equal(h.runs[0].managed,true);
  assert.ok(!h.runs[0].ownerProof);
  assert.equal(h.local.used[cmd.id],cmd.deadline);
  await h.native(cmd);
  assert.equal(h.sent.filter(m=>m.id===cmd.id).at(-1).status,'error');
  assert.equal(h.runs.length,1);
});

test('read and write both reject the wrong actor before navigation and on arrival',async()=>{
  for (const before of [true,false]) {
    for (const action of ['read','write']) {
      const wrong='https://x.com/another';
      const h=await harness({page:url=>url.startsWith('https://x.com/') && url!==x?{actor:wrong}:{}});
      await h.welcome();
      await h.advance();
      if (before) h.get(101).actor=wrong;
      const cmd=action==='read'?read(h,'own',true):write(h);
      await h.native(cmd);
      const out=await result(h,cmd);
      assert.equal(out.status,'error',out.reason);
      assert.equal(h.runs.length,0);
      assert.deepEqual(h.focused,[]);
      assert.equal(h.navigated.length,before?0:1);
    }
  }
});

test('a personal tab in the agent window sends publishing and reads to a fresh, separate window',async()=>{
  const h=await harness({run:({cmd},tab)=>{
    if (cmd.type==='read') return success(cmd);
    assert.ok(permit(h,cmd,tab));
    return receipt(cmd);
  }});
  await h.welcome();
  await h.advance();
  h.pages.push({id:120,windowId:9});
  h.select(120);
  const original=structuredClone(h.pages);
  const post=write(h);
  await h.native(post);
  assert.equal((await result(h,post)).status,'confirmed');
  assert.deepEqual(h.navigated,[{id:103,url:post.url}]);
  assert.deepEqual(h.runs.map(r=>r.id),[103]);
  const scan=read(h,'own',true);
  await h.native(scan);
  assert.equal((await result(h,scan)).status,'ok');
  assert.deepEqual(h.runs.map(r=>r.id),[103,103]);
  assert.equal(h.runs[0].managed,true);
  assert.ok(h.get(120).active);
  assert.deepEqual(h.pages.slice(0,3),original);
  assert.deepEqual(h.activated,[103]);
  assert.deepEqual(h.focused,[]);
  assert.deepEqual(h.removed,[]);
  assert.deepEqual(h.created.map(t=>[t.url,t.windowId]),[[linkedin,9],[x,9],[linkedin,10],[x,10]]);
});
test('an unmarked legacy pair or a stale window key never proves ownership, even on the right sites',async()=>{
  const personal=[{id:1,windowId:1,url:linkedin,active:true,status:'complete',actor:account},
    {id:2,windowId:1,url:x,active:false,status:'complete',actor:xAccount}];
  for (const windowId of [undefined,99]){
    const h=await harness({pages:structuredClone(personal),session:{
      'circle.window':windowId, 'circle.tab.linkedin':{id:1,windowId:1}, 'circle.tab.x':{id:2,windowId:1}
    }});
    assert.equal(h.sent[0].account,'');
    assert.equal(h.sent[0].xAccount,undefined);
    assert.deepEqual(h.probes,[]);
    await h.welcome();
    assert.deepEqual(h.created.map(t=>[t.url,t.windowId]),[[linkedin,9],[x,9]]);
    assert.equal(h.session['circle.window'],9);
    assert.deepEqual(h.pages.slice(0,2),personal);
    assert.ok(h.probes.every(p=>p.id>2));
    assert.deepEqual(h.removed,[]);
    assert.deepEqual(h.focused,[]);
  }
});
test('a background tab joining during a write cancels before the click and the next probe restores isolation',async()=>{
  for(const event of ['onCreated','onAttached']){
    const h=await harness({run:({cmd},tab)=>{
      const personal={id:201,windowId:9,url:'https://example.org/',active:false};
      h.pages.push(personal);
      if(event==='onCreated')h.chrome.tabs.onCreated.fire(personal);
      else h.chrome.tabs.onAttached.fire(personal.id,{newWindowId:personal.windowId});
      assert.equal(permit(h,cmd,tab),false);
      return receipt(cmd);
    }});
    await h.welcome();
    const cmd=write(h);
    await h.native(cmd);
    assert.equal((await result(h,cmd)).status,'error');
    await h.advance();
    assert.equal(h.get(201).windowId,9);
    assert.deepEqual(h.cancellations,[101]);
    assert.deepEqual(h.removed,[]);
    assert.deepEqual(h.created.slice(2).map(t=>[t.url,t.windowId]),[[linkedin,10],[x,10]]);
  }
});
test('closing the entire agent window restores one pair in a new window with personal browsing unaffected',async()=>{
  const h=await harness({pages:[{id:2,windowId:1,active:true,url:linkedin,actor:account}]});
  await h.welcome();
  h.close(100,true);h.close(101,true);
  h.alarm();h.alarm();await h.advance(5000);
  assert.equal(h.newWindows.length,2);
  assert.deepEqual(h.pages.map(t=>[t.id,t.url,t.active]),[[2,linkedin,true],[102,linkedin,true],[103,x,false]]);
  assert.deepEqual(h.focused,[]);
  assert.ok(h.probes.every(p=>p.id!==2));
});

test('a real takeover of the managed tab cancels its pending job and withholds evidence',async()=>{
  const h=await harness({run:({cmd})=>{
    h.select(101);
    return success(cmd);
  }});
  await h.welcome();
  await h.advance();
  const cmd=read(h);
  await h.native(cmd);
  const out=await result(h,cmd);
  assert.equal(out.status,'paused');
  assert.deepEqual(h.cancellations,[100]);
  assert.deepEqual(out.items,[]);
  assert.deepEqual(h.removed,[]);
});

test('LinkedIn writing requires a direct actor on the target, never a self-profile hint or read proof',async()=>{
  for (const actor of [account,other,'']) {
    const permits=[];
    const h=await harness({local:justLI(),page:url=>url===other?{
      actor:'',discover:{account:actor,signedIn:true,profileHint:account}}:{},
      run:({cmd},tab)=>{
        permits.push(permit(h,cmd,tab));
        return {id:cmd.id,account,status:'confirmed',url:cmd.url,reason:'fixture'};
      }});
    await h.welcome();
    await h.advance();
    const cmd={id:token(),installation,type:'execute',kind:'invitation',profile:other,url:other,
      author:'Another Person',account,approved:h.now()-100,deadline:h.now()+60000,body:'Enjoyed your work.'};
    await h.native(cmd);
    const out=await result(h,cmd);
    assert.equal(out.status,actor===account?'confirmed':'error',out.reason);
    assert.deepEqual(permits,actor===account?[true]:[]);
    assert.equal(h.runs.length,actor===account?1:0);
    assert.ok(!h.runs[0]?.ownerProof);
    assert.ok(h.probes.some(p=>p.id===100 && p.op==='discover'));
  }
});

async function observeAgent(mode) {
  const local={...justLI(),visionEnabled:mode!=='off'};
  const h=await harness({local,denied:mode==='denied'?['<all_urls>']:[]});
  const send=h.chrome.tabs.sendMessage;
  let shots=0;
  h.chrome.tabs.sendMessage=async (id,message,target)=>{
    if (message.op==='observePage') return {path:'/feed/',signedIn:true,blocked:false,
      token:'snap',summary:'Fixture',controls:[],imageSafe:mode!=='private'};
    if (message.op==='checkImage') return {ok:message.token==='snap' && mode!=='changed'};
    return send(id,message,target);
  };
  h.chrome.tabs.captureVisibleTab=async win=>{
    assert.equal(win,9);
    shots++;
    if (mode==='revoked') local.visionEnabled=false;
    if (mode==='race') h.chrome.tabs.onActivated.fire({windowId:9,tabId:500});
    return 'data:image/jpeg;base64,ZmFrZQ==';
  };
  await h.welcome();
  if (mode==='mixed') h.pages.push({id:222,url:'https://example.org/',windowId:9});
  await h.native({type:'navigator',installation,enabled:true});
  await h.advance(2000);
  const frames=h.sent.filter(m=>m.type==='observePage');
  assert.equal(frames.length,1,mode);
  return {h,shots,frame:frames[0]};
}
test('vision requires specific opt-in, a complete agent window and an unchanged, non-private page',async()=>{
  for (const mode of ['off','denied','private','mixed','race','changed','revoked','allowed']) {
    const {h,shots,frame}=await observeAgent(mode);
    assert.equal(shots,['race','changed','revoked','allowed'].includes(mode)?1:0,mode);
    assert.equal(!!frame.page.image,mode==='allowed',mode);
    assert.equal(frame.page.goal,'identity');
    await h.native({type:'pageDecision',installation,id:frame.id,action:'done',target:0});
    await h.advance(10000);
    assert.deepEqual(h.navigated,[]);
  }
});
test('disabling AI during an outstanding request makes even the matching decision inert',async()=>{
  const {h,frame}=await observeAgent('off');
  await h.native({type:'navigator',installation,enabled:false});
  await h.native({type:'pageDecision',installation,id:frame.id,action:'self',target:0});
  await h.advance(30000);
  assert.deepEqual(h.navigated,[]);
  assert.equal(h.sent.filter(m=>m.type==='observePage').length,1);
});
