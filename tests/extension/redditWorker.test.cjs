/* The packaged MV3 worker with fake native messaging and Chrome tabs.
   These fixtures never open user tabs or contact Reddit. */
'use strict';
const {test} = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const crypto = require('node:crypto');
const read = name => fs.readFileSync(path.join(__dirname,'../../Extension',name),'utf8');
const manifest = JSON.parse(read('manifest.json'));
const installation=crypto.randomUUID();
const tick=()=>new Promise(resolve=>setImmediate(resolve));
const event=()=>{
  const fns=[];
  return {addListener:f=>fns.push(f),fire:(...args)=>fns.forEach(f=>f(...args))};
};
const request=(props={query:'C++ build times & CI'})=>({type:'roam',installation,id:crypto.randomBytes(16).toString('hex'),
  deadline:Date.now()+20000,...props});
const url='https://www.reddit.com/r/cpp/comments/1abc/';
const row=(overrides={})=>({url,title:'Is incremental compiling worth it?',excerpt:'Our CI runners are slow.',
  published:Date.now()-600000,comments:6,replies:['Try a native build cache.'],...overrides});
async function harness(opts={}){
  const sent=[],opened=[],removed=[],reads=[],windows=[{type:'normal',id:2,incognito:true},{type:'normal',id:3,incognito:false}];
  const managed={id:44,windowId:4,url:'https://x.com/home',status:'complete',incognito:false,active:true};
  const room={id:4,type:'normal',incognito:false,focused:false};
  const session=opts.solo ? {} : {'circle.window':4,'circle.tab.x':{id:44,windowId:4,target:managed.url}};
  if (!opts.solo) windows.push(room);
  const channel={onMessage:event(),onDisconnect:event(),postMessage:p=>sent.push(structuredClone(p))};
  const runtime={id:'test',onInstalled:event(),onStartup:event(),onMessage:event(),connectNative:()=>channel,getManifest:()=>manifest};
  const storage={local:{setAccessLevel:async()=>{},get:async()=>({installation,keepOpen:{x:false,linkedin:false}})},
    session:{get:async key=>({[key]:structuredClone(session[key])})}};
  let current;
  const tabs={onActivated:event(),onUpdated:event(),onRemoved:event(),onDetached:event(),onReplaced:event(),
    query:async({windowId})=>[...(!opts.solo?[managed]:[]),current].filter(t=>t?.windowId===windowId),
    create:async args=>{
      opened.push(structuredClone(args));
      current={...args,id:123,highlighted:false,pinned:false,incognito:false,status:'complete',...opts.tab};
      if (opts.redirect) current.url=opts.redirect(current.url);
      return {...current};
    },
    get:async id=>{
      if (id===managed.id) return managed;
      assert.equal(id,123);
      return {...current};
    },
    remove:async id=>{removed.push(id);tabs.onRemoved.fire(id,{windowId:current.windowId});current=null;},
    sendMessage:async (id,payload,route)=>{
      if (id===managed.id) return {account:'https://x.com/fixture'};
      reads.push(structuredClone({id,payload,route}));
      if (opts.respond) return opts.respond({tabs,channel,tab:current,runtime,payload,browser:chrome.windows});
      return {status:'ok',reddit:[row()]};
    }};
  const chrome={runtime,tabs,storage,permissions:{contains:async()=>!opts.deny},
    alarms:{onAlarm:event(),create:async()=>{}},windows:{
      getAll:async()=>opts.incognito ? windows.slice(0,1) : windows,
      onFocusChanged:event(),
      create:async info=>{
        assert.ok(opts.solo);
        assert.equal(info.focused,false);
        assert.equal(info.type,'normal');
        assert.equal(info.incognito,false);
        const tab=await tabs.create({url:info.url,active:true,windowId:4});
        return {...room,tabs:[tab]};
      },
      get:async id=>{
        assert.equal(id,4);
        return {...room,tabs:[current]};
      }
    }};
  const ctx=vm.createContext({chrome,crypto,atob,URL,TextEncoder,
    setTimeout:(fn,ms)=>setTimeout(fn,ms).unref(),clearTimeout,
    importScripts:file=>vm.runInContext(read(file),ctx,{filename:file})});
  vm.runInContext(read('worker.js'),ctx,{filename:'worker.js'});
  await tick();
  assert.equal(sent[0].redditReader,true);
  if (!opts.noWelcome) {channel.onMessage.fire({type:'welcome'});await tick();}
  const call=async cmd=>{await ctx.receive(cmd,channel);return sent.find(p=>p.id===cmd.id)};
  return {channel,opened,removed,reads,sent,call};
}

test('Reddit search opens a new non-selected regular tab, sends only a search, drops private fields and closes its own tab',async()=>{
  const data=row({secret:'do not send',cookies:'ignored'});
  const w=await harness({respond:()=>({status:'ok',reason:'ignored',reddit:[data,row({url:url.replace('1abc','9abc'),published:Date.now()-50*3600000})]})});
  const cmd=request();
  const out=await w.call(cmd);
  assert.deepEqual(w.opened,[{windowId:4,active:false,
    url:'https://www.reddit.com/search/?q=C%2B%2B+build+times+%26+CI&type=posts&sort=new&t=week'}]);
  assert.deepEqual(w.reads,[{id:123,payload:{type:'circleRedditRead',deadline:cmd.deadline,query:cmd.query},route:{frameId:0}}]);
  const {secret,cookies,...publicRow}=data;
  assert.deepEqual(out,{id:cmd.id,type:'result',installation,status:'ok',reason:'',reddit:[{...publicRow,replies:[]}]});
  assert.deepEqual(w.removed,[123]);
});
test('Reddit inspection accepts only the matching canonical slug and can return top replies',async()=>{
  const w=await harness({redirect:target=>target.replace('cpp','Cpp')+'post_slug_name/'});
  const out=await w.call(request({url}));
  assert.equal(out.status,'ok');
  assert.deepEqual(out.reddit[0].replies,['Try a native build cache.']);
  assert.deepEqual(w.removed,[123]);
  assert.equal(w.reads[0].payload.url,url);
});
test('with neither social tab running, Reddit uses only its own unfocused temporary window',async()=>{
  const w=await harness({solo:true});
  assert.equal((await w.call(request({url}))).status,'ok');
  assert.deepEqual(w.opened,[{windowId:4,active:true,url}]);
  assert.deepEqual(w.removed,[123]);
  const focused=await harness({solo:true,respond:({browser})=>{
    browser.onFocusChanged.fire(4);
    return {status:'ok',reddit:[row()]};
  }});
  assert.equal((await focused.call(request({url}))).status,'paused');
  assert.deepEqual(focused.removed,[]);
});
test('subreddit filters return only the requested community',async()=>{
  const w=await harness({respond:()=>({status:'ok',reddit:[row(),row({url:url.replace('cpp','java')})]})});
  const out=await w.call(request({query:'subreddit:cpp'}));
  assert.match(w.opened[0].url,/q=subreddit%3Acpp&/);
  assert.deepEqual(out.reddit.map(r=>r.url),[url]);
});
test('no arbitrary URL, account, action, private query, ambiguous request or stale authorization reaches Chrome',async()=>{
  const w=await harness();
  for (const props of [{},{query:' '},{query:'subreddit:mod'},{query:'subreddit:foo OR a'},{query:'subreddit:u_example'},
    {query:'someone@example.com'},{query:'https://example.org'},{query:'search',url},{query:'reply',body:'publish'},
    {query:'test',account:'me'},{query:'test',installation:'wrong'},{query:'test',deadline:Date.now()-1},
    {query:'test',deadline:Date.now()+300000},{url:url+'comment/123'},{url:url+'slug/'},{url:url+'?q=one'},
    {url:url.replace('/r/cpp/','/r/all/')},{url:url.replace('www.reddit.com','www.reddit.com.example.org')}]){
    assert.equal((await w.call(request(props))).status,'error',JSON.stringify(props));
  }
  assert.equal(w.opened.length,0);
  for(const opts of [{deny:true},{incognito:true},{noWelcome:true}]){
    const x=await harness(opts);assert.equal((await x.call(request())).status,'error');assert.equal(x.opened.length,0);
  }
});
test('no read or removal after unrelated redirects, private windows or tabs activated during navigation',async()=>{
  for(const opts of [{tab:{active:true}},{tab:{incognito:true}},{tab:{windowId:5}},{tab:{pinned:true}},
    {redirect:()=>url.replace('cpp','python')},{redirect:()=>url+'comment/123'},
    {redirect:()=>'https://www.reddit.com/login/'},{redirect:()=>'https://example.invalid/'}]){
    const w=await harness(opts);
    const out=await w.call(request({url}));
    assert.equal(out.status,'paused');
    assert.equal(w.reads.length,0);
    assert.equal(w.removed.length,0);
  }
});
test('takeover, switch back, pin, navigation or detachment permanently ends the Reddit lease',async()=>{
  for(const alter of [
    ({tabs,tab})=>{tabs.onActivated.fire({tabId:tab.id,windowId:4});tabs.onActivated.fire({tabId:777,windowId:4})},
    ({tabs,tab})=>tabs.onDetached.fire(tab.id,{oldWindowId:4}),
    ({tabs,tab})=>tabs.onUpdated.fire(tab.id,{url:'https://www.reddit.com/login/'},tab),
    ({tab})=>{tab.pinned=true},
    ({tab})=>{tab.url=url.replace('1abc','other')}
  ]){
    const w=await harness({respond:state=>{alter(state);return {status:'ok',reddit:[row()]}}});
    const out=await w.call(request({url}));
    assert.equal(out.status,'paused');
    assert.equal(out.reddit.length,0);
    assert.equal(w.removed.length,0);
  }
});
test('pause and disconnect interrupt a pending read without waiting for a page response',async()=>{
  for(const pause of [true,false]){
    const w=await harness({respond:({channel})=>{
      if(pause) channel.onMessage.fire({type:'pause'});else channel.onDisconnect.fire();
      return new Promise(()=>{});
    }});
    const out=await w.call(request({url}));
    if(pause) {assert.equal(out.status,'paused');assert.deepEqual(out.reddit,[])}
    else assert.equal(out,undefined);
    assert.deepEqual(w.removed,[123]);
  }
});
test('point inspection propagates closed discussions and rejects off-target or oversized output',async()=>{
  for(const [expected,packet] of [
    ['closed',{status:'closed'}],['error',{status:'error',reason:'Private value'}],
    ['error',{status:'ok',reddit:[row({url:url.replace('1abc','1xyz')})]}],
    ['error',{status:'ok',reddit:[row({replies:['a'.repeat(500)]})]}],
    ['error',{status:'ok',reddit:[row({title:'a'.repeat(260)})]}],
    ['error',{status:'ok',reddit:[row({comments:-4})]}],
    ['error',{status:'ok',reddit:[row(),row()]}]
  ]){
    const w=await harness({respond:()=>packet});
    const out=await w.call(request({url}));
    assert.equal(out.status,expected);
    assert.deepEqual(out.reddit,[]);
    assert.notEqual(out.reason,'Private value');
    assert.deepEqual(w.removed,[123]);
  }
});
test('roam has no public runtime command, no permit path, and one in-flight job',async()=>{
  let answer,second,finish;
  const w=await harness({respond:({runtime,channel,tab})=>{
    runtime.onMessage.fire({op:'permit',id:cmd.id},{id:runtime.id,frameId:0,url,tab},v=>{answer=v});
    runtime.onMessage.fire(request(),{id:runtime.id,frameId:0,url,tab},v=>{assert.equal(v,false)});
    second=request();
    channel.onMessage.fire(second);
    return new Promise(resolve=>{finish=resolve});
  }});
  const cmd=request({url}), pending=w.call(cmd);
  await tick();
  assert.equal(answer,false);
  assert.equal(w.sent.find(v=>v.id===second.id).status,'paused');
  finish({status:'ok',reddit:[row()]});
  assert.equal((await pending).status,'ok');
  assert.equal(w.opened.length,1);
});
test('Reddit native commands round trip through the real worker and isolated reader in an offline Chromium fixture',async()=>{
  const {chromium}=require('playwright');
  const browser=await chromium.launch({executablePath:process.env.CHROMIUM_PATH,headless:true,args:['--disable-gpu','--disable-background-networking']});
  try {
    const page=await browser.newPage({offline:true,serviceWorkers:'block'});
    const at=new Date(Date.now()-60000).toISOString();
    const slug=url+'build_times/';
    await page.route('**/*',route=>{
      const target=route.request().url();
      if (!target.startsWith('https://www.reddit.com/search/') && target!==slug) return route.abort();
      const markup=target===slug ?
        '<article><h1>Is this build slow?</h1><time datetime="'+at+'">recent</time></article>'+
        '<div data-testid="comment" parentid="t3_1abc"><p data-testid="comment-body">Check the compiler flags.</p></div>' :
        '<article><h2><a href="'+slug+'">Is this build slow?</a></h2><time datetime="'+at+'">recent</time></article>';
      return route.fulfill({status:200,contentType:'text/html',body:'<!doctype html><main>'+markup+'</main>'});
    });
    const w=await harness({
      redirect:target=>target===url ? slug : target,
      respond:async({tab,payload})=>{
        await page.goto(tab.url);
        await page.evaluate(()=>Object.defineProperty(globalThis,'chrome',{configurable:true,
          value:{runtime:{id:'test',onMessage:{addListener:fn=>{window.nativeMessage=fn}}}}}));
        await page.addScriptTag({path:path.join(__dirname,'../../Extension/reddit.js')});
        return page.evaluate(msg=>new Promise(resolve=>{
          if(!window.nativeMessage(msg,{id:'test'},resolve))resolve({status:'refused'});
        }),payload);
      }
    });
    const first=await w.call(request());
    assert.equal(first.status,'ok');
    assert.equal(first.reddit[0].title,'Is this build slow?');
    const second=await w.call(request({url:first.reddit[0].url}));
    assert.equal(second.status,'ok');
    assert.deepEqual(second.reddit[0].replies,['Check the compiler flags.']);
    assert.equal(w.removed.length,2);
  } finally { await browser.close(); }
});
