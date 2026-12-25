/* Worker lifecycle with simulated Chrome messaging. The last test uses a
   real CDP transport to a new offline Chromium page, with no user profile. */
'use strict';
const {test}=require('node:test');
const assert=require('node:assert/strict');
const fs=require('node:fs'),path=require('node:path'),vm=require('node:vm');
const crypto=require('node:crypto');
const {chromium}=require('playwright');
const ext=process.env.BRIDGE_SOURCE || path.resolve(__dirname,'../../Extension');
const source=name=>fs.readFileSync(path.join(ext,name),'utf8');
function signal(){
  const hooks=[];
  return {addListener(f){hooks.push(f)},emit(...args){for(const f of hooks)f(...args)}};
}
const tick=()=>new Promise(r=>setImmediate(r));
async function waitFor(fn){
  for(let i=0;i<200;i++){if(fn())return;await new Promise(r=>setTimeout(r,15));}
  assert.fail('Timed out waiting for an inspector event');
}
async function harness(external=null){
  const logs=[],calls=[],windows=[],sent=[];
  const target={id:7,windowId:3,active:true,incognito:false,url:'https://demo.invalid/page?private=SENTINEL'};
  const extension='chrome-extension://jjodpeaohgfhmjdmkfeijagdakdegppi/';
  const native={onMessage:signal(),onDisconnect:signal(),postMessage:o=>logs.push(structuredClone(o))};
  const runtime={id:'circle',getURL:f=>extension+f,getManifest:()=>JSON.parse(source('manifest.json')),
    onConnect:signal(),onMessage:signal(),onStartup:signal(),onInstalled:signal(),connectNative:()=>native};
  const storage={get:async k=>k==='installation'?{installation:crypto.randomUUID()}:{},set:async()=>{},setAccessLevel:async()=>{}};
  const api={
    onEvent:signal(),onDetach:signal(),
    attach:async (t,v)=>{assert.equal(v,'1.3');assert.equal(t.tabId,target.id);calls.push('attach')},
    detach:async t=>{assert.equal(t.tabId,target.id);calls.push('detach');if(external)await external.detach()},
    async sendCommand(t,m,p){
      assert.equal(t.tabId,target.id);
      calls.push(m);
      if(external)return external.send(m,p);
      if(m==='Page.getFrameTree')return {frameTree:{frame:{url:target.url,id:'F'}}};
      if(m==='Page.createIsolatedWorld')return {executionContextId:9};
      if(m==='Runtime.evaluate') {
        assert.equal(p.contextId,9);assert.equal(p.returnByValue,true);assert.equal(p.userGesture,false);
        assert.ok(!p.expression.includes('SENTINEL'));
        return {result:{value:{ready:'complete',focus:'editor',editors:[],buttons:5}}};
      }
      return {};
    }
  };
  if(external)for(const method of ['Network.requestWillBeSent','Network.responseReceived','Network.loadingFailed','Network.loadingFinished',
    'Page.frameNavigated','Runtime.consoleAPICalled','Runtime.exceptionThrown','Runtime.executionContextsCleared','Log.entryAdded'])
    external.on(method,p=>api.onEvent.emit({tabId:target.id},method,p));
  const chrome={runtime,debugger:api,storage:{session:storage,local:storage},
    alarms:{onAlarm:signal(),create:async()=>{}},
    windows:{onCreated:signal(),create:async item=>{windows.push(item);return {id:32}},update:async()=>{}},
    tabs:{onUpdated:signal(),onActivated:signal(),onRemoved:signal(),get:async()=>({...target}),
      query:async filter=>filter.active?[{...target}]:[]}};
  let deadline,interval;
  const sandbox=vm.createContext({chrome,atob,crypto,URL,TextEncoder,clearTimeout,clearInterval,
    setTimeout:(f,ms)=>{if(ms===900000)deadline=f;return setTimeout(f,ms).unref()},
    setInterval:(f,ms)=>{interval=f;return {dummy:true}},
    importScripts:(...files)=>{for(const f of files)vm.runInContext(source(f),sandbox,{filename:f})}});
  vm.runInContext(source('worker.js'),sandbox,{filename:'worker.js'});
  await tick();
  vm.runInContext('welcomed=true',sandbox);
  function open(sender={},message={op:'debugThisTab',tabId:7,windowId:3,origin:'https://demo.invalid'}){
    return new Promise(resolve=>runtime.onMessage.emit(message,{id:runtime.id,url:extension+'popup.html',...sender},resolve));
  }
  function connect(extra={},url=windows.at(-1)?.url){
    const p={name:'circle-debug:'+new URL(url).hash.slice(1),sender:{id:runtime.id,url:extension+'cdp.html',frameId:0,tab:{id:8,windowId:32},...extra},
      disconnected:false,onMessage:signal(),onDisconnect:signal(),postMessage:v=>sent.push(structuredClone(v)),disconnect(){this.disconnected=true}};
    runtime.onConnect.emit(p);
    return p;
  }
  return {api,native,target,sent,logs,windows,chrome,open,connect,calls,expire:()=>deadline(),sample:()=>{interval();interval();}};
}
test('only the internal action popup can start a session, only on the current ordinary tab',async()=>{
  const h=await harness();
  for(const who of [{id:'foreign'},{tab:{id:4}},{url:'https://x.com/home'},{url:'chrome-extension://other/popup.html'}]){
    assert.equal(await h.open(who),false);
  }
  assert.equal(await h.open({},{op:'debugThisTab',tabId:9}),false);
  for (const diff of [{tabId:9},{windowId:4},{origin:'https://other.invalid'}]) {
    const answer=await h.open({},{op:'debugThisTab',tabId:7,windowId:3,origin:'https://demo.invalid',...diff});
    assert.ok(answer.error);
  }
  h.native.onMessage.emit({type:'debugThisTab',id:'a'.repeat(32)});
  for(const url of ['chrome://settings/','file:///usr','about:blank','https://chromewebstore.google.com/detail/id','https://user:pass@example.com/']){
    h.target.url=url;assert.ok((await h.open()).error);
  }
  h.target.url='https://demo.invalid/';h.target.incognito=true;assert.ok((await h.open()).error);
  assert.deepEqual(h.windows,[]);assert.deepEqual(h.calls,[]);
});
test('one-use connection, redacted events, summary channel, close and explicit stop',async()=>{
  const h=await harness();
  assert.ok((await h.open()).ok);assert.equal(h.windows.length,1);
  assert.equal(h.windows[0].focused,false);
  assert(!h.windows[0].url.includes('SENTINEL'));
  assert(h.connect({url:'https://unrelated.invalid/'}).disconnected);
  assert(h.connect({frameId:5}).disconnected);
  assert.equal(h.calls.length,0);
  const panel=h.connect();
  assert(h.connect().disconnected);
  await tick();
  assert.equal(h.sent.at(-1).status,'live');assert.equal(h.sent.at(-1).dom.buttons,5);
  h.api.onEvent.emit({tabId:100},'Runtime.consoleAPICalled',{type:'error'});
  h.api.onEvent.emit({tabId:7},'Runtime.consoleAPICalled',{type:'error',args:[{value:'SENTINEL'}]});
  h.api.onEvent.emit({tabId:7},'Network.responseReceived',{requestId:'9',type:'Fetch',timestamp:6,response:{url:h.target.url,status:503}});
  panel.onMessage.emit({method:'Runtime.evaluate',expression:'SENTINEL'});
  h.sample();await tick();
  assert.equal(h.sent.at(-1).events.filter(e=>e.label==='console.error').length,1);
  assert(!JSON.stringify(h.sent).includes('SENTINEL'));
  panel.onMessage.emit('stop');await tick();
  assert.equal(h.sent.at(-1).status,'ended');
  assert.equal(h.calls.at(-1),'detach');
  const logs=h.logs.filter(e=>e.type==='cdpLog');
  assert.deepEqual(logs.map(o=>o.event),['start','end']);
  assert.equal(logs.at(-1).failed,1);assert.equal(logs.at(-1).errors,1);
  assert(!JSON.stringify(logs).includes('demo.invalid'));
  panel.onMessage.emit('clear');assert.equal(h.sent.at(-1).events.length,0);
  assert.equal(h.sent.at(-1).dom,null);
  panel.onDisconnect.emit();assert.equal(h.calls.filter(c=>c==='detach').length,1);
});
test('a late attach detaches immediately if the panel already closed',async()=>{
  const h=await harness();
  let resolve;
  h.api.attach=()=>new Promise(done=>{resolve=done;});
  await h.open();const p=h.connect();await tick();
  p.onDisconnect.emit();resolve();await tick();
  assert.deepEqual(h.calls,['detach']);
});
test('no attachment if the user moved to a different site before panel startup',async()=>{
  const h=await harness();await h.open();
  h.target.url='https://other.invalid';
  h.connect();await tick();assert.deepEqual(h.calls,[]);assert.equal(h.sent.at(-1).status,'ended');
});
test('Chrome rejecting an attachment cannot detach another debugger or leak an error',async()=>{
  const h=await harness();h.api.attach=async()=>{throw Error('SENTINEL')};
  await h.open();h.connect();await tick();
  assert.equal(h.sent.at(-1).status,'error');assert(!JSON.stringify(h.sent).includes('SENTINEL'));
  assert.deepEqual(h.calls,[]);
});
for(const condition of ['navigation','close','timeout','cancel','tab close']){
  test('diagnostics stop on '+condition,async()=>{
    const h=await harness();await h.open();const p=h.connect();
    await tick();assert.equal(h.sent.at(-1).status,'live');
    h.api.onEvent.emit({tabId:7},'Page.frameNavigated',{frame:{url:'https://demo.invalid/next',id:'F'}});
    h.api.onEvent.emit({tabId:7},'Page.frameNavigated',{frame:{url:'https://another.invalid/',id:'B',parentId:'F'}});
    assert.equal(h.sent.at(-1).status,'live');
    if(condition==='navigation')h.api.onEvent.emit({tabId:7},'Page.frameNavigated',{frame:{url:'https://other.invalid/',id:'F'}});
    if(condition==='timeout')h.expire();
    if(condition==='cancel')h.api.onDetach.emit({tabId:7},'canceled_by_user');
    if(condition==='close')p.onDisconnect.emit();
    if(condition==='tab close')h.chrome.tabs.onRemoved.emit(7);
    await tick();assert.equal(h.sent.at(-1).status,'ended');
    const before=h.sent.length;
    h.api.onEvent.emit({tabId:7},'Runtime.consoleAPICalled',{type:'error'});h.sample();
    assert.equal(h.sent.length,before);
    assert.equal(h.calls.filter(m=>m==='detach').length,condition==='cancel'?0:1);
  });
}
test('real CDP roundtrip in Chromium with the extension worker and an offline tab',async()=>{
  const browser=await chromium.launch({executablePath:process.env.CHROMIUM_PATH||undefined,headless:true});
  try {
    const context=await browser.newContext({offline:true,serviceWorkers:'block'});
    const tab=await context.newPage();
    await tab.route('**/*',route=>route.fulfill(route.request().url().endsWith('/api')?
     {status:403,body:'BODY_SENTINEL'}:{contentType:'text/html',body:'<main><textarea>TEXT_SENTINEL</textarea><button>Send</button></main>'}));
    await tab.goto('https://demo.invalid/page?SENTINEL');
    const client=await context.newCDPSession(tab);
    const h=await harness(client);
    await h.open();const p=h.connect();
    await waitFor(()=>h.sent.at(-1)?.dom || h.sent.at(-1)?.status==='error');
    assert.equal(h.sent.at(-1).dom.editors[0].characters,13);
    assert.ok(h.sent.at(-1).metrics.nodes>1);
    await tab.evaluate(()=>{console.warn('LOG_SENTINEL');document.querySelector('textarea').value+=' more';return fetch('/api',{method:'POST',body:'POST_SENTINEL'}).then(()=>1)});
    h.sample();
    await waitFor(()=>h.sent.at(-1)?.dom?.editors[0]?.characters===18);
    const all=JSON.stringify(h.sent);
    assert.match(all,/HTTP 403/);assert.match(all,/console.warn/);assert(!all.includes('SENTINEL'));
    assert.equal(await tab.locator('textarea').inputValue(),'TEXT_SENTINEL more');
    await tab.goto('https://second.invalid/');
    await waitFor(()=>h.sent.at(-1)?.status==='ended');
    assert(!JSON.stringify(h.sent).includes('second.invalid'));
    assert.equal(h.calls.at(-1),'detach');p.onDisconnect.emit();
  }finally{await browser.close();}
});

test('dashboard connection across the single-use grant with a real CDP page and a downloaded report',async()=>{
  const browser=await chromium.launch({executablePath:process.env.CHROMIUM_PATH||undefined,headless:true});
  try {
    const ctx=await browser.newContext({offline:true,serviceWorkers:'block'});
    const tab=await ctx.newPage();
    await tab.route('**/*',route=>route.fulfill({contentType:'text/html',body:
      '<div contenteditable="true"><div data-block="true"><span data-text="true">HIDDEN_SENTINEL</span><span hidden>LABEL</span></div></div>'}));
    await tab.goto('https://demo.invalid/website?private=SENTINEL');
    const transport=await ctx.newCDPSession(tab);
    const h=await harness(transport);
    await h.open();
    const grant=h.windows[0].url;
    const dashboard=await ctx.newPage();
    dashboard.setDefaultTimeout(5000);
    const errs=[];
    dashboard.on('pageerror',e=>errs.push(e.message));
    let port;
    await dashboard.exposeFunction('openChannel',name=>{
      assert.equal(name,'circle-debug:'+new URL(grant).hash.slice(1));
      port=h.connect();
    });
    await dashboard.exposeFunction('choice',v=>port.onMessage.emit(v));
    await dashboard.addInitScript(()=>{
      window.chrome??={};
      chrome.runtime={
        connect({name}) {
          window.openChannel(name);
          return {onMessage:{addListener:cb=>window.notifyPanel=cb},onDisconnect:{addListener:()=>{}},
            postMessage:msg=>window.choice(msg),disconnect:()=>{}};
        },
        getManifest:()=>({version:'test'})
      };
    });
    const panelURL=require('node:url').pathToFileURL(path.join(ext,'cdp.html')).href;
    await dashboard.goto(panelURL+new URL(grant).hash);
    await waitFor(()=>h.sent.at(-1)?.dom?.editors.length);
    assert.equal(new URL(dashboard.url()).hash,'');
    await tab.evaluate(()=>console.error('LOG_SENTINEL'));
    await tick();h.sample();
    await waitFor(()=>h.sent.at(-1).events.some(e=>e.label==='console.error'));
    const show=()=>dashboard.evaluate(data=>window.notifyPanel(data),h.sent.at(-1));
    await show();
    assert.equal(await dashboard.locator('#status').textContent(),'Live');
    assert.match(await dashboard.locator('#events').innerText(),/console.error/);
    const [download]=await Promise.all([dashboard.waitForEvent('download'),dashboard.click('#save')]);
    const raw=fs.readFileSync(await download.path(),'utf8');
    assert(!raw.includes('SENTINEL'));assert(!raw.includes('demo.invalid'));
    assert.equal(JSON.parse(raw).dom.editors[0].hidden,1);
    assert.equal(JSON.parse(raw).summary.errors,1);
    await dashboard.click('#stop');
    await waitFor(()=>h.sent.at(-1).status==='ended');
    await show();
    assert.equal(await dashboard.locator('#status').textContent(),'Ended');
    assert.equal(h.calls.at(-1),'detach');
    assert.deepEqual(errs,[]);
  } finally {await browser.close();}
});
