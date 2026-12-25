'use strict';
const {test}=require('node:test');
const assert=require('node:assert/strict');
const path=require('node:path');
const {chromium}=require('playwright');
const source=process.env.BRIDGE_SOURCE || path.resolve(__dirname,'../../Extension');
require(path.join(source,'cdp-events.js'));
const origin='https://private.example.test';
const url=origin+'/secret?token=secret#secret';
const projector=()=>CircleCDPEvents.create(origin);
const start=(id='a.1')=>({requestId:id,type:'Fetch',timestamp:10,request:{
  method:'POST',url,headers:{Authorization:'secret'},postData:'secret'}});
const answer=(id='a.1')=>({requestId:id,type:'Fetch',timestamp:10.15,response:{
  status:403,statusText:'secret',url,headers:{'Set-Cookie':'secret'},remoteIPAddress:'192.0.2.1'}});

test('CDP emits only fixed categories, same-origin relationship, status and timing',()=>{
  const {event}=projector();
  assert.equal(event('Network.requestWillBeSent',start()),null);
  assert.deepEqual(event('Network.responseReceived',answer()),{
    kind:'network',label:'POST · HTTP 403',level:'error',detail:'Fetch · Same origin · 150 ms to headers'});
  assert.equal(event('Network.loadingFinished',{requestId:'a.1'}),null);
  const late=event('Network.responseReceived',answer());
  assert.equal(late.label,'Request · HTTP 403');
  assert.equal(late.detail,'Fetch · Same origin');
  assert.equal(event('Network.responseReceivedExtraInfo',{...answer(),headersText:'secret'}),null);
  assert.equal(event('Network.webSocketFrameReceived',{response:{payloadData:'secret'}}),null);
});

test('CDP follows redirect timing per hop, with no referrer or URL',()=>{
  const {event}=projector();
  event('Network.requestWillBeSent',start());
  const hop=event('Network.requestWillBeSent',{...start(),timestamp:10.08,
    request:{url:origin+'.spoof.org/?secret',method:'GET'},redirectResponse:{status:302,headers:{location:url}}});
  assert.equal(hop.label,'POST · HTTP 302');
  assert.equal(hop.detail,'Fetch · Same origin · 80 ms to headers');
  const result=event('Network.responseReceived',{...answer(),response:{status:204,fromDiskCache:true}});
  assert.equal(result.label,'GET · HTTP 204');
  assert.equal(result.detail,'Fetch · Cross origin · 70 ms to headers · Disk cache');
  assert.equal(result.level,'normal');
});

test('CDP reports network failures without reflecting custom fields or identifiers',()=>{
  const {event}=projector();
  for(const [extras,label] of [
    [{canceled:true},'Canceled'],[{corsErrorStatus:{failedParameter:'secret'}},'CORS blocked'],
    [{blockedReason:'csp'},'Content policy blocked'],[{blockedReason:'secret'},'Blocked'],
    [{errorText:'net::ERR_BLOCKED_BY_CLIENT.Inspector'},'Blocked by client'],
    [{errorText:'net::ERR_TIMED_OUT'},'Timed out'],[{errorText:'net::ERR_TIMED_OUT secret'},'Request failed']
  ]) {
    event('Network.requestWillBeSent',{...start(),type:'secret',request:{method:'secret',url:'data:text/plain,secret'}});
    const r=event('Network.loadingFailed',{requestId:'a.1',type:'secret',timestamp:10.02,...extras});
    assert.deepEqual(r,{kind:'network',level:extras.canceled?'warning':'error',label:'Request · '+label,detail:'Other · 20 ms'});
  }
});

test('CDP limits pending requests and never borrows metadata across inspectors',()=>{
  const {event}=projector();
  for(let i=0;i<513;i++) event('Network.requestWillBeSent',start(String(i)));
  assert.equal(event('Network.responseReceived',answer('0')).label,'Request · HTTP 403');
  assert.equal(event('Network.responseReceived',answer('512')).label,'POST · HTTP 403');
  assert.equal(projector().event('Network.responseReceived',answer('512')).label,'Request · HTTP 403');
});

test('CDP classifies console errors and navigation without reading arguments or stack frames',()=>{
  const {event}=projector();
  const secret={text:'secret',stackTrace:{callFrames:[{url,functionName:'secret'}]},args:[{value:'secret'}]};
  const rows=[
    event('Runtime.consoleAPICalled',{...secret,type:'warning'}),
    event('Runtime.consoleAPICalled',{...secret,type:'error'}),
    event('Runtime.exceptionThrown',{exceptionDetails:{...secret,exception:{className:'TypeError',description:'secret'}}}),
    event('Runtime.exceptionThrown',{exceptionDetails:{...secret,exception:{className:'secret'}}}),
    event('Log.entryAdded',{entry:{...secret,level:'error',source:'secret'}}),
    event('Page.frameNavigated',{frame:{url,id:'secret'}}),
    event('Page.navigatedWithinDocument',{url,frameId:'secret',navigationType:'historyApi'}),
    event('Page.loadEventFired',{timestamp:9})
  ];
  assert.deepEqual(rows.map(r=>r.label),['console.warn','console.error','TypeError','JavaScript error',
    'Browser log','Navigation','In-page navigation','Page loaded']);
  assert.deepEqual(rows.map(r=>r.level),['warning','error','error','error','error','normal','normal','normal']);
  assert.doesNotMatch(JSON.stringify(rows),/secret|private|token|https/i);
  assert.equal(event('Page.frameNavigated',{frame:{parentId:'secret',url}}),null);
  assert.equal(event('Runtime.consoleAPICalled',{type:'__proto__'}),null);
  assert.equal(event('Log.entryAdded',{entry:{level:'secret'}}),null);
});

test('CDP rejects malformed envelopes and invalid HTTP status',()=>{
  const {event}=projector();
  for(const method of ['Network.requestWillBeSent','Network.responseReceived','Network.loadingFailed',
    'Runtime.consoleAPICalled','Runtime.exceptionThrown','Log.entryAdded','Page.frameNavigated']) {
    for(const input of [null,undefined,'secret',4,[],{},{requestId:{},timestamp:Infinity}]) assert.equal(event(method,input),null);
  }
  for(const status of [0,600,200.5,'200',null,NaN]) {
    assert.equal(event('Network.responseReceived',{...answer(),response:{status}}),null);
  }
});

test('CDP Performance only reports finite complete metric sets',()=>{
  const {metrics}=projector();
  const values=Object.entries({Nodes:35,Frames:2,JSEventListeners:6,LayoutCount:9,
    JSHeapUsedSize:1048576*2.5,secret:123456}).map(([name,value])=>({name,value}));
  assert.deepEqual(metrics({metrics:values}),{nodes:35,frames:2,listeners:6,layouts:9,heapMB:2.5});
  for(const candidate of [null,[],values.slice(1),[...values,values[1]],Array(999).fill(values[0]),
      ...[null,-1,Infinity,'10',1.5].map(value=>[{name:'Nodes',value},...values.slice(1)])]) {
    assert.equal(metrics({metrics:candidate}),null);
  }
});

test('CDP real offline Chromium events retain timing and error class without private values',async()=>{
  const browser=await chromium.launch({executablePath:process.env.CHROMIUM_PATH||undefined,headless:true,
    args:['--disable-gpu','--disable-background-networking']});
  try {
    const context=await browser.newContext({offline:true,serviceWorkers:'block'});
    const page=await context.newPage();
    const session=await context.newCDPSession(page);
    const inspect=projector(),rows=[];
    for(const name of ['Network.requestWillBeSent','Network.responseReceived','Network.loadingFinished',
      'Network.loadingFailed','Page.domContentEventFired','Page.loadEventFired','Page.frameNavigated',
      'Runtime.exceptionThrown','Runtime.consoleAPICalled']) {
      session.on(name,params=>{
        const row=inspect.event(name,params);
        if(row) rows.push(row);
      });
    }
    for(const domain of ['Runtime','Network','Page','Performance']) await session.send(domain+'.enable');
    await page.route('**/*',route=>{
      if(route.request().isNavigationRequest()) return route.fulfill({contentType:'text/html',body:
        '<script>console.warn("secret_console");window.done=Promise.allSettled([fetch("/secret_api",{method:"POST",body:"secret_body"}),fetch("/secret_blocked")]);throw new TypeError("secret_message");</script>'});
      if(route.request().url().endsWith('/secret_api')) return route.fulfill({status:403,body:'secret_response'});
      return route.abort('blockedbyclient');
    });
    await page.goto(url);
    await page.evaluate(async()=>{await window.done;});
    const counters=inspect.metrics(await session.send('Performance.getMetrics'));
    assert.ok(counters && counters.nodes>0 && counters.frames>0);
    assert.ok(rows.some(x=>x.label==='POST · HTTP 403' && x.detail.includes('ms to headers')));
    assert.ok(rows.some(x=>x.label==='GET · Blocked by client'));
    assert.ok(rows.some(x=>x.label==='TypeError'));
    assert.ok(rows.some(x=>x.label==='console.warn'));
    assert.ok(rows.some(x=>x.label==='Page loaded'));
    assert.doesNotMatch(JSON.stringify(rows),/secret|private|https|token/i);
  } finally {await browser.close();}
});
