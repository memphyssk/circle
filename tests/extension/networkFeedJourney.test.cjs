/* Offline end-to-end read with real worker, page observer, sort controls,
   account adapter and feed reader. The model and Chrome APIs are fixtures. */
'use strict';
const {test}=require('node:test');
const assert=require('node:assert/strict');
const fs=require('node:fs'),path=require('node:path'),vm=require('node:vm'),crypto=require('node:crypto');
const {chromium}=require('playwright');
const ext=process.env.BRIDGE_SOURCE || path.join(__dirname,'../../Extension');
const source=file=>fs.readFileSync(path.join(ext,file),'utf8');
const manifest=JSON.parse(source('manifest.json'));
const origin='https://www.linkedin.com', account=origin+'/in/alex/', home=origin+'/feed/';
const activity=account+'recent-activity/all/';
const installation=crypto.randomUUID();
const nav='<nav><a href="/mynetwork/">Network</a> <a href="/notifications/">Notifications</a> <a href="/feed/">Home</a></nav>';
const event=()=>({addListener(fn){this.fn=fn;}});
const storage=data=>({setAccessLevel:async()=>{},get:async k=>({[k]:structuredClone(data[k])}),
  set:async v=>Object.assign(data,structuredClone(v)),remove:async k=>{delete data[k];}});
const wait=ms=>new Promise(r=>setTimeout(r,ms));
for(const localized of [false,true]) test(localized ?
  'agent inspects an unfamiliar listbox and identifies its selected view to the network feed reader' :
  'network scan from personal activity uses agent choices through to the extracted LinkedIn post',async t=>{
  const browser=await chromium.launch({executablePath:process.env.CHROMIUM_PATH||undefined,headless:true,
    args:['--disable-gpu','--disable-background-networking']});
  t.after(()=>browser.close());
  const ctx=await browser.newContext({offline:true,serviceWorkers:'block'});
  const page=await ctx.newPage();
  const tab={id:7,windowId:3,url:home,incognito:false,status:'complete',active:true};
  const session={'circle.window':3,'circle.tab.linkedin':{id:7,windowId:3,target:home}};
  const local={installation,keepOpen:{linkedin:false,x:false}};
  const calls=[],visits=[],messages=[],reads=[];
  let worker,doc=0;
  await ctx.route('**/*',r=>{
    const url=r.request().url();
    if(url!==home && url!==activity)return r.abort();
    const markup=url===activity?'<main><h1>All activity</h1><article>My post only</article></main>':
      '<div class="global-nav__me"><a id="actor" href="/in/alex/">Signed-in profile</a></div>'+
      '<main>'+(localized ?
        '<button aria-controls="order" aria-haspopup="listbox" aria-describedby="hint" id="sort">Ordenar por relevancia</button>'+
        '<span id="hint">Orden de las publicaciones</span><div role="listbox" id="order" hidden><button role="option">Más recientes</button></div>' :
        '<button id="sort">Sort by: Top</button><div role="menu" hidden><button role="menuitem">Recent</button></div>')+
      '<article data-urn="urn:li:activity:7654321"><a data-view-name="feed-actor-name" href="/in/jo/">Jo</a>'+
      '<div data-view-name="feed-commentary">Network update</div></article></main>';
    return r.fulfill({contentType:'text/html; charset=utf-8',body:'<!doctype html><body>'+nav+markup+'</body>'});
  });
  const runtime={id:'fixture',getManifest:()=>manifest,onStartup:event(),onInstalled:event(),onMessage:event()};
  await page.exposeFunction('bridgeCall',m=>new Promise(resolve=>{
    const sender={id:'fixture',tab:{...tab},frameId:0,url:tab.url,documentId:String(doc)};
    if(!runtime.onMessage.fn(m,sender,resolve)) resolve(false);
  }));
  async function load(url){
    tab.url=url;doc++;
    await page.goto(url);
    await page.evaluate(()=>{
      const handlers=[];
      const runtime={id:'fixture',onMessage:{addListener:fn=>handlers.push(fn)},sendMessage:globalThis.bridgeCall};
      Object.defineProperty(globalThis,'chrome',{value:{runtime},configurable:true});
      globalThis.fromWorker=m=>new Promise(resolve=>{
        const sender={id:'fixture',url:'chrome-extension://fixture/worker.js'};
        let pending=false;
        for(const handle of handlers) if(handle(m,sender,resolve))pending=true;
        if(!pending)resolve(null);
      });
      const sort=document.getElementById('sort'),menu=document.querySelector('[role=menu],[role=listbox]');
      if(sort){
        sort.onclick=()=>{menu.hidden=false;};
        menu.onclick=()=>{sort.textContent=menu.id==='order'?'Ordenar por fecha':'Sort by: Most recent';menu.hidden=true;};
      }
    });
    for(const file of manifest.content_scripts[0].js)await page.addScriptTag({path:path.join(ext,file)});
  }
  await load(home);
  const channel={onMessage:event(),onDisconnect:event(),postMessage(m){
    messages.push(structuredClone(m));
    if(m.type!=='observePage')return;
    const {goal,path:route,controls,summary}=m.page;
    let action='open',selected;
    if(goal==='continueFeed')action='done';
    else if(route.includes('/recent-activity/'))selected=controls.find(c=>c.label==='Home');
    else if(localized){
      if(summary.includes('Ordenar por fecha (current)')){
        action='scan';
        selected=controls.find(c=>c.selected);
      }else{
        if(m.page.step===2)action='inspect';
        if(m.page.step===3)assert.match(m.page.history.at(-1),/Orden de las publicaciones/);
        selected=controls.find(c=>c.label==='Más recientes')||controls.find(c=>c.label.startsWith('Ordenar'));
      }
    }
    else if(summary.includes('Most recent (current)'))action='scan';
    else selected=controls.find(c=>c.label==='Recent')||controls.find(c=>c.label.startsWith('Sort by:'));
    calls.push([goal,route,selected?.label||action]);
    queueMicrotask(()=>worker({type:'pageDecision',installation,id:m.id,action,target:selected?.id||0}));
  }};
  runtime.connectNative=()=>channel;
  const tabs={onActivated:event(),onUpdated:event(),get:async()=>({...tab}),query:async()=>[{...tab}],
    update:async(id,patch)=>{
      if(patch.url){visits.push(patch.url);await load(patch.url);}
      return {...tab};
    },sendMessage:async(id,m)=>{
      if(m.op==='run')reads.push([m.cmd.source,tab.url,m.cmd.feed.guided]);
      return page.evaluate(m=>globalThis.fromWorker(m),m);
    }};
  const chrome={runtime,tabs,storage:{local:storage(local),session:storage(session)},
    alarms:{onAlarm:event(),create:async()=>{}}};
  const env=vm.createContext({chrome,atob,crypto,URL,TextEncoder,setTimeout,clearTimeout,
    importScripts:f=>vm.runInContext(source(f),env,{filename:f})});
  vm.runInContext(source('worker.js'),env,{filename:'worker.js'});
  worker=p=>vm.runInContext('receive',env)(p,channel);
  try{
    for(let i=0;i<100 && !messages.some(m=>m.type==='hello');i++)await wait(10);
    await worker({type:'welcome'});
    await vm.runInContext('tabQueue',env);
    await worker({type:'navigator',installation,enabled:true,linkedin:account});
    await load(activity);
    await worker({type:'read',source:'feed',installation,id:'c'.repeat(32),url:home,account,since:0,
      limit:500,deadline:Date.now()+150000,feed:{deep:true,known:[],lane:'recent'}});
    const result=messages.find(m=>m.type==='result');
    assert.equal(result?.status,'ok',result?.reason+' '+JSON.stringify(calls));
    assert.deepEqual(calls.map(c=>c[2]),localized ? ['Home','Ordenar por relevancia (current)','Ordenar por relevancia (current)',
      'Más recientes','Ordenar por fecha (current)','done'] : ['Home','Sort by: Top (current)','Recent','scan','done']);
    assert.deepEqual(visits,[home]);
    assert.deepEqual(reads,[['feed',home,true]]);
    assert.equal(result.scan.lane,'recent');
    assert.deepEqual(result.items.map(o=>[o.author,o.text]),[['Jo','Network update']]);
    assert.ok(messages.some(p=>p.type==='liveLog'&&p.event==='read'&&p.page==='feed'));
    assert.ok(!messages.some(p=>p.type==='liveLog'&&p.event==='read'&&p.page==='own'));
  } finally {
    await vm.runInContext('tabQueue',env);
    vm.runInContext('clearTimeout(hydration);clearTimeout(maintenance);invalidate(port)',env);
  }
});
