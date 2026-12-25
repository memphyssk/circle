/* Simulate both managed tabs, the relay and navigation choices. No browser
   session, provider traffic, real page data or live model is needed. */
'use strict';
const {test}=require('node:test');
const assert=require('node:assert/strict');
const fs=require('node:fs');
const path=require('node:path');
const vm=require('node:vm');
const crypto=require('node:crypto');
const source=name=>fs.readFileSync(path.join(__dirname,'../../Extension',name),'utf8');
const account={linkedin:'https://www.linkedin.com/in/owner/',x:'https://x.com/owner'};
const url={linkedin:'https://www.linkedin.com/feed/',x:'https://x.com/home'};
const installation=crypto.randomUUID();
const id=()=>crypto.randomBytes(16).toString('hex');
const tick=()=>new Promise(resolve=>setImmediate(resolve));
const event=()=>({addListener(fn){this.fn=fn;}});
const storage=data=>({setAccessLevel:async()=>{},get:async k=>({[k]:structuredClone(data[k])}),
  set:async v=>Object.assign(data,structuredClone(v)),remove:async k=>{delete data[k];}});

async function fixture(linkedin=account.linkedin) {
  const state={},session={'circle.window':15},messages=[],visited=[],runs=[];
  const timers=new Map();
  let time=Date.now(),timer=0;
  Object.keys(account).forEach((site,n)=>{
    const tab={windowId:15,id:n+1,url:url[site],status:'complete',incognito:false,active:n===0};
    state[n+1]={tab,actor:account[site],stamp:id(),surface:'ready',site};
    session['circle.tab.'+site]={id:tab.id,windowId:tab.windowId,target:tab.url};
  });
  const pages=[],opened=[];
  const result={state,runs,visited,messages,pages,opened,plan(page){
    if(page.goal!=='feed')return {action:'stop',target:0};
    const home=new URL(url[page.site]).pathname;
    if(page.path.replace(/\/$/,'')===home.replace(/\/$/,''))return {action:'scan',target:0};
    const link=page.controls.find(c=>c.region==='navigation' && c.path===home);
    return link?{action:'open',target:link.id}:{action:'home',target:0};
  }};
  const port={onMessage:event(),onDisconnect:event(),postMessage(packet){
    messages.push(structuredClone(packet));
    if(packet.type!=='observePage')return;
    const page=structuredClone(packet.page);
    pages.push(page);
    const decision=result.plan(page);
    if(decision)queueMicrotask(()=>port.onMessage.fn({type:'pageDecision',installation,id:packet.id,...decision}));
  }};
  const chrome={
    runtime:{id:'circle',onMessage:event(),onInstalled:event(),onStartup:event(),connectNative:()=>port,getManifest:()=>({version:'test'})},
    alarms:{onAlarm:event(),create:async()=>{}},
    storage:{local:storage({installation,keepOpen:{linkedin:true,x:true}}),session:storage(session)},
    tabs:{
      onUpdated:event(),onActivated:event(),
      get:async k=>({...state[k].tab}),
      query:async()=>Object.values(state).map(x=>{result.onGet?.(x);return {...x.tab};}),
      update:async(k,patch)=>{
        const cur=state[k];
        if(patch.active) for(const entry of Object.values(state))entry.tab.active=false;
        if(patch.url){visited.push(patch.url);cur.stamp=id();}
        Object.assign(cur.tab,patch);
        if(patch.url) result.navigated?.(cur);
        return {...cur.tab};
      },
      sendMessage:async(k,m,opts)=>{
        assert.equal(opts.frameId,0);
        const cur=state[k];
        if(m.op==='identity'||m.op==='discover'){
          if(cur.lag>0){cur.lag--;return {account:''};}
          return cur.probe||{account:cur.actor};
        }
        if(m.op==='feedSurface')return {state:cur.surface,document:cur.stamp};
        if(m.op==='observePage'){
          const current=new URL(cur.tab.url).pathname;
          const controls=cur.noLink?[]:[{role:'link',region:'navigation',label:'Home',id:7,path:new URL(url[cur.site]).pathname}];
          if(cur.link)controls.push({role:'link',region:'main',label:'Read more',id:13,path:cur.link});
          if(m.goal==='feed' && current==='/feed/' && cur.sort){
            const label='Sort by: '+cur.sort+(cur.menu?' (current, expanded)':' (current)');
            controls.push({role:'button',region:'feed',label,id:8,path:'',box:'4,10,140,26'});
            if(cur.menu)controls.push({role:'button',region:'feed',label:'Most recent',id:9,path:'',box:'4,36,140,26'});
          }
          cur.token=id();
          return {path:current,controls,token:cur.token,blocked:cur.surface!=='ready',signedIn:true,imageSafe:cur.safe===true,
            summary:current.includes('recent-activity')?'My recent activity':'Navigation and network timeline'};
        }
        if(m.op==='pageAction'){
          if(m.action!=='open' || m.token!==cur.token)return {ok:false};
          if(cur.link && m.target===13){
            opened.push(m.target);
            return {ok:true,region:'main',path:cur.link};
          }
          if(cur.sort && (m.target===8 || m.target===9 && cur.menu)){
            cur.menu=m.target===8;
            if(!cur.menu)cur.sort='Most recent';
            opened.push(m.target);
            return {ok:true,region:'feed'};
          }
          if(cur.noLink || m.target!==7)return {ok:false};
          opened.push(m.target);
          return {ok:true,region:'navigation',path:new URL(url[cur.site]).pathname};
        }
        assert.equal(m.op,'run');
        if (m.cmd.source==='metrics') {
          runs.push(k);
          if(result.onMetric)result.onMetric(cur);
          return {id:m.cmd.id,account:m.cmd.account,status:'ok',reason:'complete',
            items:[{id:m.cmd.url,url:m.cmd.url,author:'Owner',profile:m.cmd.account,text:'Example',
              kind:'own',date:new Date(time-86400000).toISOString(),public:true,impressions:9}]};
        }
        assert.equal(m.cmd.feed.guided,true);
        runs.push(k);
        const item={kind:'own',id:m.cmd.id,author:'Owner',profile:m.cmd.account,text:'Example',
          url:k===1?url.linkedin+'update/urn:li:activity:7654321/':account.x+'/status/7654321',date:'',public:true};
        const packet={id:m.cmd.id,account:m.cmd.account,items:[item],status:'ok',reason:'complete',
          scan:{lane:m.cmd.feed.lane,batches:2,seen:3,known:1,partial:false,stop:'end of feed',elapsedMs:711,
             returned:1,fresh:1,skipped:2,unexpected:'private'}};
        const progress=(fields={},sender={})=>new Promise(resolve=>{
          const msg={op:'feedProgress',id:m.cmd.id,step:1,view:m.cmd.feed.lane,batches:40,seen:35,
            fresh:22,known:13,stalled:0,idle:0,loading:false,...fields};
          chrome.runtime.onMessage.fn(msg,{id:chrome.runtime.id,frameId:0,tab:{...cur.tab},url:cur.tab.url,...sender},resolve);
        });
        await result.read?.(cur,packet,progress);
        return packet;
      }
    }};
  const ctx=vm.createContext({chrome,atob,crypto,URL,TextEncoder,
    Date:class extends Date {static now(){return time;}},
    setTimeout(fn,delay){timers.set(++timer,{fn,due:time+delay});return timer;},
    clearTimeout(k){timers.delete(k);},
    importScripts:name=>vm.runInContext(source(name),ctx,{filename:name})});
  vm.runInContext(source('worker.js'),ctx,{filename:'worker.js'});
  await tick();
  const native=async packet=>{port.onMessage.fn(packet);await tick();};
  await native({type:'navigator',installation,enabled:true,...account}); // ignored before welcome
  await native({type:'welcome'});
  await native({type:'navigator',installation,enabled:true,...account,linkedin});
  result.disableAgent=()=>native({type:'navigator',installation,enabled:false});
  result.scan=async (site,lane='home',options={})=>{
    const token=id();
    if (options.measure) await native({type:'read',source:'metrics',id:token,url:account.x+'/status/123456',account:account.x,installation,
      limit:1,deadline:time+25000,since:0});
    else await native({type:'read',source:'feed',id:token,url:url[site],account:account[site],installation,
      limit:500,deadline:time+90000,since:0,feed:{deep:true,known:[],lane,...options}});
    for(let i=0;i<100;i++){
      const packet=messages.find(p=>p.id===token);
      if(packet)return packet;
      const [key,t]=[...timers].sort((a,b)=>a[1].due-b[1].due)[0]||[];
      assert.ok(t,'worker lost the job');
      time=t.due;timers.delete(key);t.fn();await tick();
    }
    assert.fail('scan did not terminate');
  };
  return result;
}

for(const mode of ['refresh','declined','account change','takeover','unsafe page','ordinary scan','no saved links','other network']){
  test('retry an archived short feed sample · '+mode,async()=>{
    const h=await fixture(),normal=h.plan;
    const site=mode==='other network'?'x':'linkedin',cur=h.state[site==='linkedin'?1:2];
    cur.safe=mode!=='unsafe page';
    const known=[site==='x'?account.x+'/status/7654321':url.linkedin+'update/urn:li:activity:7654321/'];
    const options=mode==='ordinary scan'?{}:{resume:true,resumeSeen:12,known};
    if(options.resume && mode!=='no saved links')options.prior=known;
    const hint=p=>p.summary.includes('choose home once');
    const eligible=['refresh','declined','account change','takeover'].includes(mode);
    h.plan=p=>hint(p)?{action:mode==='declined'?'stop':'home',target:0}:normal(p);
    h.navigated=c=>{
      if(mode==='account change')c.actor='https://www.linkedin.com/in/someone/';
      if(mode==='takeover')c.surface='takeover';
    };
    const result=await h.scan(site,site==='linkedin'?'recent':'following',options);
    assert.equal(h.pages.filter(hint).length,Number(eligible));
    assert.deepEqual(h.visited,eligible && mode!=='declined'?[url.linkedin]:[]);
    assert.ok(h.pages.every(p=>!p.summary.includes('7654321')));
    const stop=['declined','account change','takeover'].includes(mode);
    assert.equal(result.status,stop?'error':'ok',result.reason);
    assert.deepEqual(h.runs,stop?[]:[cur.tab.id]);
    if(mode==='refresh')assert.equal(h.pages.length,2);
  });
}

test('agent starts on an already verified feed, including tracking query changes and slow controls',async()=>{
  const h=await fixture();
  h.state[1].tab.url='https://www.linkedin.com/feed?trk=home';
  h.state[1].lag=3;
  h.read=(cur,packet)=>{
    if(cur.site==='linkedin')cur.tab.url=url.linkedin+'?feedView=recent';
    cur.lag=3;
  };
  for (const site of ['linkedin','x','x','linkedin']) {
    const r=await h.scan(site);
    assert.equal(r.status,'ok',r.reason);
    assert.equal(r.items.length,1);
    assert.deepEqual(r.scan,{lane:'home',batches:2,seen:3,known:1,partial:false,
      stop:'end of feed',returned:1,elapsedMs:711,fresh:1,skipped:2});
    const hello=h.messages.at(-1);
    assert.equal(hello.account,account.linkedin);
    assert.equal(hello.xAccount,account.x);
    assert.equal(hello.linkedInState,'ready');
    assert.equal(hello.xState,'ready');
  }
  assert.deepEqual(h.runs,[1,2,2,1]);
  assert.deepEqual(h.visited,[]);
  assert.deepEqual(h.pages.map(p=>[p.site,p.goal]),[
    ['linkedin','feed'],['x','feed'],['x','feed'],['linkedin','feed']
  ]);
});

// An earlier read can leave the managed tab on personal activity. That
// page sometimes has a signed-in shell but no readable account control.
async function fromActivity(filter='all',pairing) {
  const h=await fixture(pairing);
  h.state[1].tab.url=account.linkedin+'recent-activity/'+filter+'/';
  h.state[1].probe={account:'',signedIn:true};
  h.navigated=cur=>{delete cur.probe;};
  return h;
}

for(const [filter,lane] of [['all','relevant'],['posts','recent']]){
  test('LinkedIn '+lane+' scan leaves paired '+filter+' activity and reads only the network feed',async()=>{
    const h=await fromActivity(filter),reads=[];
    h.read=cur=>reads.push(cur.tab.url);
    const r=await h.scan('linkedin',lane);
    assert.equal(r.status,'ok',r.reason);
    assert.equal(r.scan.lane,lane);
    assert.deepEqual(h.visited,[url.linkedin]);
    assert.deepEqual(reads,[url.linkedin]);
    assert.deepEqual(h.opened,[7]);
    assert.deepEqual(h.pages.map(p=>[p.goal,p.path]),[
      ['feed','/in/owner/recent-activity/'+filter+'/'],['feed','/feed/']
    ]);
    assert.match(h.pages[0].summary,lane==='recent'?/most recent/i:/most relevant/i);
  });
}

test('the agent can choose Home when the navigation link is missing',async()=>{
  const h=await fromActivity();
  h.state[1].noLink=true;
  const r=await h.scan('linkedin','recent');
  assert.equal(r.status,'ok',r.reason);
  assert.deepEqual(h.opened,[]);
  assert.deepEqual(h.visited,[url.linkedin]);
  assert.deepEqual(h.pages.map(p=>p.path),['/in/owner/recent-activity/all/','/feed/']);
  assert.deepEqual(h.runs,[1]);
});

test('X agent chooses arbitrary public paths, a visible link, a search and multiple Back steps before scan',async()=>{
  const h=await fixture(), x='https://x.com';
  const search='/search?q=from%3Aowner%20is%3Areply&f=live';
  h.navigated=cur=>{cur.link=cur.tab.url===x+'/owner/with_replies' ? '/other/status/98234' : '';};
  const choices=[
    {action:'navigate',target:0,path:'/owner/with_replies'},
    {action:'open',target:13},
    {action:'navigate',target:0,path:search},
    {action:'navigate',target:0,path:'/i/new-view/roundup?year=2026'},
    {action:'back',target:0},
    {action:'back',target:0},
    {action:'back',target:0},
    {action:'back',target:0},
    {action:'scan',target:0}
  ];
  h.plan=page=>choices[page.step-1];
  const result=await h.scan('x');
  assert.equal(result.status,'ok',result.reason);
  assert.deepEqual(h.visited,['/owner/with_replies','/other/status/98234',search,'/i/new-view/roundup?year=2026',
    search,'/other/status/98234','/owner/with_replies','/home'].map(path=>x+path));
  assert.deepEqual(h.opened,[13]);
  assert.deepEqual(h.pages.map(c=>c.step),[1,2,3,4,5,6,7,8,9]);
  assert.ok(h.pages[3].history[2].includes(search));
  assert.deepEqual(h.runs,[2]);
  assert.ok(h.messages.filter(p=>p.type==='liveLog').every(p=>!JSON.stringify(p).includes('from%3A')));
});

test('LinkedIn agent can explore other profiles and return to the timeline without changing the paired reader',async()=>{
  const h=await fixture(), li='https://www.linkedin.com';
  const path='/in/someone/recent-activity/comments/';
  h.plan=page=>page.step===1 ? {action:'navigate',target:0,path} :
    page.step===2 ? {action:'navigate',target:0,path:'/feed/'} : {action:'scan',target:0};
  const result=await h.scan('linkedin');
  assert.equal(result.status,'ok',result.reason);
  assert.deepEqual(h.visited,[li+path,li+'/feed/']);
  assert.deepEqual(h.pages.map(p=>p.path),['/feed/',path,'/feed/']);
  assert.equal(result.items[0].profile,account.linkedin);
  assert.deepEqual(h.runs,[1]);
});

test('a generated navigation step cannot use another site, script, private or mutating path, or a button ID',async()=>{
  for(const path of ['//example.invalid/','https://x.com/home','/i/flow/login','/messages','/compose/post',
       '/settings','/redirect?url=https://example.invalid','/search?token=secret','javascript:alert(1)',
       '/a/%2e%2e/logout','/x%2fother','/home#unsafe','/\\example.invalid','/safe','']){
    const h=await fixture();
    h.plan=page=>page.step===1 ? {action:'navigate',path,target:path==='/safe'?7:0} : {action:'stop',target:0};
    const result=await h.scan('x');
    assert.equal(result.status,'error',path);
    assert.deepEqual(h.visited,[],path);
    assert.deepEqual(h.runs,[],path);
  }
});

test('an intermediate read loses authority on account change and cannot be scanned as Home',async()=>{
  for (const change of [true,false]){
    const h=await fixture();
    h.plan=page=>page.step===1 ? {action:'navigate',target:0,path:'/owner/with_replies'} : {action:'scan',target:0};
    if(change)h.navigated=cur=>{cur.actor='https://x.com/other';};
    const result=await h.scan('x');
    assert.equal(result.status,'error');
    assert.deepEqual(h.visited,[account.x+'/with_replies']);
    assert.deepEqual(h.runs,[]);
    if(change)assert.match(result.reason,/^\[feed\.account\]/);
  }
});

test('LinkedIn agent selects Most recent on the network feed after leaving personal activity',async()=>{
  const h=await fromActivity(),plan=h.plan,reads=[];
  h.state[1].sort='Top';
  h.plan=page=>{
    const option=page.controls.find(c=>c.region==='feed' && c.label==='Most recent') ||
      page.controls.find(c=>c.region==='feed' && c.label==='Sort by: Top (current)');
    return option?{action:'open',target:option.id}:plan(page);
  };
  h.read=cur=>reads.push([cur.tab.url,cur.sort]);
  const r=await h.scan('linkedin','recent');
  assert.equal(r.status,'ok',r.reason);
  assert.deepEqual(h.opened,[7,8,9]);
  assert.deepEqual(reads,[[url.linkedin,'Most recent']]);
  assert.deepEqual(h.pages.map(p=>p.path),['/in/owner/recent-activity/all/','/feed/','/feed/','/feed/']);
});

for(const [mode,decision] of [['agent stop',{action:'stop',target:0}],['model failure',{error:'offline'}],
  ['timeout',null],['scan on personal activity',{action:'scan',target:0}],['wrong control',{action:'open',target:6}]]){
  test('no automatic navigation or reading after '+mode,async()=>{
    const h=await fromActivity();
    h.plan=()=>decision;
    const r=await h.scan('linkedin','relevant');
    assert.equal(h.pages[0]?.goal,'feed');
    assert.equal(r.status,'error',r.reason);
    assert.deepEqual(h.visited,[]);
    assert.deepEqual(h.runs,[]);
    assert.deepEqual(r.items,[]);
  });
}

test('arrival alone cannot start the feed when the agent stops there',async()=>{
  const h=await fromActivity();
  const plan=h.plan;
  h.plan=page=>page.path==='/feed/'?{action:'stop',target:0}:plan(page);
  const r=await h.scan('linkedin','recent');
  assert.equal(r.status,'error',r.reason);
  assert.deepEqual(h.visited,[url.linkedin]);
  assert.deepEqual(h.runs,[]);
});

test('without an agent, even an open network feed cannot start a scan',async()=>{
  const h=await fixture();
  await h.disableAgent();
  const r=await h.scan('linkedin');
  assert.equal(r.status,'error');
  assert.match(r.reason,/^\[feed\.agent\]/);
  assert.deepEqual(h.runs,[]);
  assert.deepEqual(h.visited,[]);
});

test('LinkedIn feed cannot leave an unpaired, unrelated or interrupted activity page without identity',async()=>{
  const other='https://www.linkedin.com/in/other/';
  for(const mode of ['unpaired','profile','unrelated','account','login','signedOut','takeover','conflict']){
    const h=await fromActivity('all',mode==='unpaired'?'':account.linkedin);
    const cur=h.state[1];
    if(mode==='profile')cur.tab.url=other+'recent-activity/all/';
    if(mode==='unrelated')cur.tab.url='https://www.linkedin.com/notifications/';
    if(mode==='account')cur.probe={account:other};
    if(mode==='login')cur.tab.url='https://www.linkedin.com/login/';
    if(mode==='signedOut')cur.probe={account:'',signedOut:true};
    if(mode==='takeover')cur.surface='takeover';
    if(mode==='conflict')cur.probe={account:'',conflict:true};
    const r=await h.scan('linkedin','relevant');
    assert.equal(r.status,'error',mode);
    assert.deepEqual(h.visited,[],mode);
    assert.deepEqual(h.runs,[],mode);
  }
});

for(const [mode,code] of [['activity redirect','route'],['no account','identity'],['wrong account','account']]){
  test('LinkedIn feed after activity rejects '+mode+' before reading',async()=>{
    const h=await fromActivity();
    const activity=h.state[1].tab.url;
    h.navigated=cur=>{
      delete cur.probe;
      if(mode==='activity redirect')cur.tab.url=activity;
      if(mode==='no account')cur.actor='';
      if(mode==='wrong account')cur.actor='https://www.linkedin.com/in/other/';
    };
    const r=await h.scan('linkedin','recent');
    assert.deepEqual(h.visited,[url.linkedin]);
    assert.deepEqual(h.runs,[]);
    assert.equal(r.status,'error');
    assert.ok(r.reason.startsWith('[feed.'+code+']'),r.reason);
    assert.deepEqual(r.items,[]);
  });
}

test('guided routing rejects stale account, login, lease and takeover before dispatch',async()=>{
  for (const [mode,code] of [['interrupted','takeover'],['takeover','takeover'],['blocked','login'],['redirect','login'],
      ['swap','account'],['conflict','account'],['route','route'],['lease','tab'],['identity','identity']]) {
    const h=await fixture();
    h.state[1].tab.url=account.linkedin;
    h.navigated=cur=>{
      if(mode==='interrupted')cur.probe={interrupted:true,account:cur.actor};
      if(mode==='takeover'||mode==='blocked')cur.surface=mode;
      if(mode==='redirect')cur.tab.url='https://www.linkedin.com/checkpoint/challenge';
      if(mode==='swap')cur.actor='https://www.linkedin.com/in/stranger/';
      if(mode==='conflict')cur.probe={account:'',conflict:true};
      if(mode==='identity')cur.actor='';
      if(mode==='route')cur.tab.url='https://www.linkedin.com/messaging/';
      if(mode==='lease')cur.tab.windowId=32;
    };
    const r=await h.scan('linkedin');
    assert.deepEqual(h.runs,[],mode);
    assert.equal(r.status,'error',mode);
    assert.deepEqual(r.items,[]);
    assert.ok(r.reason.startsWith('[feed.'+code+']'),mode+' '+r.reason);
  }
});

for(const action of ['scan','wait','scrollUp','done','stop']){
  test('the managed feed reader can request '+action+' from the agent at a progress checkpoint',async()=>{
    const h=await fixture(),plan=h.plan;
    h.plan=page=>page.goal==='continueFeed'?{action,target:0}:plan(page);
    let response;
    h.read=async (_tab,_packet,progress)=>{response=await progress();};
    await h.scan('linkedin','relevant');
    assert.deepEqual(h.pages.map(p=>[p.goal,p.path]),[['feed','/feed/'],['continueFeed','/feed/']]);
    assert.match(h.pages[1].summary,/\b35\b/);
    assert.match(h.pages[1].summary,/\b22\b/);
    assert.equal(response?.action,action);
    assert.deepEqual(h.visited,[]);
  });
}

test('feed checkpoints are bound to the current job, top frame and live managed tab',async()=>{
  const h=await fixture(),replies=[];
  let late;
  h.read=async (_tab,_packet,progress)=>{
    late=progress;
    replies.push(await progress({id:id()}));
    replies.push(await progress({},{frameId:2}));
    replies.push(await progress({},{url:account.linkedin+'recent-activity/all/'}));
    replies.push(await progress({},{id:'other-extension'}));
    replies.push(await progress({seen:-1}));
  };
  await h.scan('linkedin','relevant');
  replies.push(await late());
  assert.deepEqual(replies,Array(6).fill(false));
  assert.deepEqual(h.pages.map(p=>p.goal),['feed']);
});

test('checkpoint decisions use counts and history, reject repeats and end after done',async()=>{
  const h=await fixture(),plan=h.plan,replies=[];
  h.plan=page=>page.goal==='continueFeed'?{action:page.step===1?'scan':'done',target:0}:plan(page);
  h.read=async (_tab,_packet,progress)=>{
    for(const step of [1,1,2,3]){
      const answer=await progress({step,batches:step*40,seen:step*35,fresh:step*22,known:step*13,
        unexpected:'private payload'});
      replies.push(answer?.action || false);
      await Promise.resolve();
    }
  };
  await h.scan('linkedin','relevant');
  assert.deepEqual(replies,['scan',false,'done',false]);
  const checks=h.pages.filter(p=>p.goal==='continueFeed');
  assert.equal(checks.length,2);
  assert.match(checks[0].summary,/24 distinct verified links/);
  assert.match(checks[1].history[0],/scan/);
  assert.match(checks[1].summary,/\b70\b/);
  assert.match(checks[1].summary,/\b35\b/);
  assert.doesNotMatch(JSON.stringify(checks),/private payload/);
});

test('LinkedIn checkpoints keep the bound feed document when the sidebar identity is virtualized',async()=>{
  const h=await fixture();
  h.plan=page=>page.goal==='continueFeed'?{action:'scan',target:0}:{action:'scan',target:0};
  h.read=async (_tab,_packet,progress)=>{
    h.state[1].probe={account:'',signedIn:false};
    const answer=await progress({step:1,batches:40,seen:35,fresh:22,known:13,stalled:0,idle:0,loading:false});
    assert.equal(answer?.action,'scan');
  };
  const result=await h.scan('linkedin','relevant');
  assert.equal(result.status,'ok',result.reason);
  assert.deepEqual(h.visited,[]);
});

test('stale or unverified receipts cannot forward content after scan',async()=>{
  for (const [mode,code] of [['reload','changed'],['swap','account'],['takeover','takeover'],
      ['missing','identity'],['login','login'],['route','changed']]) {
    const h=await fixture();
    h.state[2].tab.url=account.x;
    h.read=cur=>{
      if(mode==='reload')cur.stamp=id();
      if(mode==='swap')cur.actor='https://x.com/other';
      if(mode==='takeover')cur.surface='takeover';
      if(mode==='login')cur.probe={account:'',signedOut:true};
      if(mode==='missing')cur.actor='';
      if(mode==='route')cur.tab.url=account.x+'/status/7654321';
    };
    const r=await h.scan('x');
    assert.deepEqual(h.visited,[url.x]);
    assert.deepEqual(h.runs,[2]);
    assert.equal(r.status,'error',mode);
    assert.ok(r.reason.startsWith('[feed.'+code+']'),mode+' '+r.reason);
    assert.deepEqual(r.items,[]);
  }
});

test('unknown scan properties, invalid stats and failed items stay in Chrome',async()=>{
  const h=await fixture();
  h.read=(_,result)=>{
    Object.assign(result.scan,{returned:501,elapsedMs:-1,skipped:'3',fresh:4});
    result.status='error';
  };
  const r=await h.scan('x');
  assert.equal(r.status,'error');
  assert.deepEqual(r.items,[]);
  assert.deepEqual(r.scan,{lane:'home',batches:2,seen:3,known:1,partial:false,stop:'end of feed'});
});

test('an agent scan cannot identify a feed by an arbitrary button or previous navigation link',async()=>{
  for(const id of [7,8,90]){
    const h=await fixture();
    h.state[1].sort='Top';
    h.plan=()=>({action:'scan',target:id});
    const result=await h.scan('linkedin','recent');
    assert.equal(result.status,'error',id);
    assert.deepEqual(h.runs,[]);
    assert.deepEqual(h.visited,[]);
  }
});
test('read-only exploration can use the task time beyond sixteen decisions',async()=>{
  const h=await fixture();
  h.plan=page=>page.step<=18?{action:'navigate',target:0,path:'/new-view/?page='+page.step}:
    page.step===19?{action:'home',target:0}:{action:'scan',target:0};
  const result=await h.scan('x');
  assert.equal(result.status,'ok',result.reason);
  assert.equal(h.pages.at(-1).step,20);
  assert.equal(h.pages.at(-1).history.length,15);
  assert.deepEqual(h.runs,[2]);
});

for(const variant of ['same page','reloaded','new route','sign out','other account','takeover','still loading','stop']){
  test('LinkedIn loading during a feed choice · '+variant,async()=>{
    const h=await fixture(),cur=h.state[1];
    let fetches=0;
    h.plan=page=>{
      if(page.step>1)return {action:'scan',target:0};
      cur.tab.status='loading';
      h.onGet=record=>{
        if(record!==cur || ++fetches<3 || variant==='still loading')return;
        delete h.onGet;
        cur.tab.status='complete';
        if(variant==='reloaded')cur.stamp=id();
        if(variant==='new route')cur.tab.url+='?other=1';
        if(variant==='sign out')cur.probe={signedOut:true};
        if(variant==='other account')cur.actor='https://www.linkedin.com/in/somebody/';
        if(variant==='takeover')cur.surface='takeover';
      };
      return {action:variant==='stop'?'stop':'home',target:0};
    };
    const r=await h.scan('linkedin','recent');
    assert.deepEqual(h.visited,[],'stale home decision must be discarded');
    assert.equal(r.status,variant==='same page'?'ok':'error',r.reason);
    if(variant==='same page'){
      assert.equal(h.pages.length,2);
      assert.match(h.pages[1].history.at(-1),/Reinspect/);
      assert.deepEqual(h.runs,[1]);
    }else assert.deepEqual(h.runs,[]);
  });
}

test('one rehydration of a signed-in LinkedIn Home still requires fresh actor proof',async()=>{
  for (const mode of ['same','other','missing','stale']) {
    const h=await fixture(), old=h.state[1].stamp;
    h.state[1].probe={account:'',signedIn:true};
    h.navigated=cur=>{
      if (mode!=='missing') delete cur.probe;
      if (mode==='other') cur.actor='https://www.linkedin.com/in/other/';
      if (mode==='stale') cur.stamp=old;
    };
    const r=await h.scan('linkedin');
    assert.deepEqual(h.visited,[url.linkedin],mode+' '+r.reason);
    if (mode==='same') assert.equal(r.status,'ok',r.reason);
    else assert.deepEqual(h.runs,[],mode);
  }
});

for (const mode of ['owner','account change','other profile','draft','dialog']) {
  test('X owner measurement · '+mode,async()=>{
    const h=await fixture(),cur=h.state[2];
    cur.tab.url=mode==='other profile'?'https://x.com/other':account.x;
    cur.safe=mode!=='draft';
    if(mode==='dialog')cur.surface='dialog';
    if(mode==='account change')h.onMetric=c=>{c.actor='https://x.com/other'};
    const result=await h.scan('x','following',{measure:true});
    assert.equal(result.status,mode==='owner'?'ok':'error',result.reason);
    if(mode==='owner')assert.equal(result.items[0].impressions,9);
    assert.deepEqual(h.visited,['owner','account change'].includes(mode)?[account.x+'/status/123456']:[]);
    assert.deepEqual(h.pages,[]);
  });
}

for (const transient of [true,false]) {
  test('X navigation waits for a dialog without interacting · transient='+transient,async()=>{
    const h=await fixture(),cur=h.state[2];
    let reads=0;
    Object.defineProperty(cur,'surface',{get(){ return ++reads<=2 || !transient?'dialog':'ready'; }});
    const result=await h.scan('x','following',{freshHome:true});
    assert.ok(reads>2);
    assert.deepEqual(h.visited,[]);
    if (transient) {
      assert.equal(result.status,'ok',result.reason);
      assert.deepEqual(h.runs,[2]);
    } else {
      assert.match(result.reason,/^\[feed\.dialog\]/);
      assert.deepEqual(h.pages,[]);
      assert.deepEqual(h.runs,[]);
    }
  });
}

for(const mode of ['safe','unsafe','unrequested','takeover','wrong owner','old document','stop']){
  test('X navigation recovery · '+mode,async()=>{
    const h=await fixture(),cur=h.state[2];
    cur.safe=mode!=='unsafe';
    const old=cur.stamp;
    h.navigated=c=>{
      if(mode==='takeover')c.surface='takeover';
      if(mode==='wrong owner')c.actor='https://x.com/other';
      if(mode==='old document')c.stamp=old;
    };
    if(mode==='stop')h.plan=()=>({action:'stop',target:0});
    const result=await h.scan('x','following',mode==='unrequested'?{}:{freshHome:true});
    assert.deepEqual(h.visited,['unsafe','unrequested'].includes(mode)?[]:[url.x]);
    if(['safe','unsafe','unrequested'].includes(mode)){
      assert.equal(result.status,'ok',result.reason);
      assert.deepEqual(h.runs,[2]);
      if(mode==='safe')assert.notEqual(cur.stamp,old);
    }else{
      assert.equal(result.status,'error',result.reason);
      assert.deepEqual(h.runs,[]);
      if(mode==='stop')assert.match(result.reason,/Planner stopped on Home at step 1/);
    }
  });
}
