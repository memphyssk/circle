/* Offline LinkedIn reaction choices. The real content scripts receive
   model decisions through a test worker without signed-in sessions. */
'use strict';
const {test,before,after,beforeEach,afterEach}=require('node:test');
const assert=require('node:assert/strict');
const path=require('node:path');
const {chromium}=require('playwright');
const ext=process.env.BRIDGE_SOURCE || path.join(__dirname,'../../Extension');
const origin='https://www.linkedin.com',url=origin+'/feed/update/urn:li:activity:1234567890/';
const cmd={type:'execute',kind:'reaction',agentic:true,judgment:true,account:origin+'/in/alex/',
  profile:origin+'/in/jo/',url,author:'Jo',targetText:'Which new feature?',id:'3'.repeat(32),installation:'fixture'};
let browser,context,page;
before(async()=>{browser=await chromium.launch({executablePath:process.env.CHROMIUM_PATH||undefined,headless:true,
  args:['--disable-gpu','--disable-background-networking']});});
after(async()=>await browser.close());
beforeEach(async()=>{
  context=await browser.newContext({offline:true,serviceWorkers:'block'});
  page=await context.newPage();
  const html='<div class="global-nav__me"><a id="actor" href="/in/alex/">My profile</a></div>'+
    '<main><article data-urn="urn:li:activity:1234567890">'+
    '<a class="update-components-actor__meta-link" href="/in/jo/">Jo</a>'+
    '<div class="feed-shared-text">Which new feature?</div>'+
    '<button id="main" class="react-button__trigger" aria-label="Reaction button state: no reaction" aria-pressed="false">Like</button>'+
    '<button id="open" type="button" aria-label="Show reactions menu">Options</button>'+
    '<div role="menu" hidden><button>Funny</button><button>Celebrate</button></div>'+
    '<section class="comments-comment-item"><button id="decoy" class="react-button__trigger" aria-pressed="true">Love</button></section>'+
    '</article></main>';
  await context.route('**/*',r=>r.request().url()===url?r.fulfill({contentType:'text/html',body:html}):r.abort());
  await page.goto(url);
  await page.evaluate(()=>{
    const trigger=document.querySelector('#main');
    window.select=name=>{
      trigger.setAttribute('aria-label','Reaction button state: '+name);
      trigger.setAttribute('aria-pressed','true');
      trigger.textContent=name;
    };
    window.clicks=[];window.steps=[];
    document.querySelector('#open').onclick=()=>{document.querySelector('[role=menu]').hidden=false;};
    for(const button of document.querySelectorAll('button:not(#open)'))button.onclick=()=>{
      window.clicks.push(button.innerText);window.select(button.innerText);
    };
    const runtime={id:'fixture',onMessage:{addListener:fn=>{window.controller=fn;}},sendMessage:async msg=>{
      if(msg.op==='permit'){window.onPermit?.();return true;}
      if(msg.op!=='publishStep')return false;
      window.steps.push(msg.page);
      const action=window.sequence.shift()||'stop';
      const option=msg.page.options.find(o=>o.action===action);
      return {action,target:option?.id||0};
    }};
    Object.defineProperty(globalThis,'chrome',{configurable:true,value:{runtime}});
  });
  for (const file of ['protocol.js','thread.js','linkedin.js']) await page.addScriptTag({path:path.join(ext,file)});
});
afterEach(async()=>await context.close());
async function call(body,sequence=null){
  return page.evaluate(({cmd,sequence})=>new Promise(resolve=>{
    window.sequence=sequence;
    cmd.approved=Date.now()-4000;cmd.deadline=Date.now()+30000;
    const pending=controller({op:sequence?'run':'deliveryEvidence',cmd,managed:true},{id:'fixture'},resolve);
    if(!pending)resolve({status:'refused'});
  }),{cmd:{...cmd,body},sequence});
}
const state=()=>page.evaluate(()=>({clicks,steps}));
for(const [name,seq] of [['Like',['submit']],['Celebrate',['open','submit']],['Funny',['wait','open','submit']]]){
  test('agent selects '+name+' on the intended LinkedIn post and verifier reads actual state',async()=>{
    assert.deepEqual(await call(name),{candidates:[],links:[]});
    const result=await call(name,seq);
    assert.equal(result.status,'submitted',result.reason);
    const {steps,clicks}=await state();
    assert.deepEqual(clicks,[name]);
    assert.equal(JSON.parse(steps.at(-1).evidence).draft,name);
    const {candidates}=await call(name==='Like'?'Funny':'Like');
    assert.equal(candidates.length,1);
    assert.equal(candidates[0].text,name);
    assert.equal(candidates[0].url,url);
  });
}
for(const name of ['Funny','Love']){
  test('selected '+name+' is visible to the agent and never toggled or replaced',async()=>{
    await page.evaluate(n=>window.select(n),name);
    const result=await call('Funny',['stop']);
    assert.equal(result.status,'error');
    const {steps,clicks}=await state();
    assert.deepEqual(clicks,[]);
    assert(!steps[0].options.some(o=>o.action==='submit'));
    assert.equal(JSON.parse(steps[0].evidence).own[0].text,name);
  });
}
test('a change during permission invalidates the click and mismatched account invalidates evidence',async()=>{
  await page.evaluate(()=>{window.onPermit=()=>window.select('Funny');});
  const result=await call('Celebrate',['open','submit']);
  assert.equal(result.status,'error',result.reason);
  assert.deepEqual((await state()).clicks,[]);
  await page.evaluate(()=>document.querySelector('#actor').href='/in/pat/');
  assert.deepEqual(await call('Celebrate'),{candidates:[],links:[]});
});
test('a picker reporting an active selection cannot override it via a stale neutral button',async()=>{
  await page.evaluate(()=>document.querySelector('[role=menu] button').setAttribute('aria-pressed','true'));
  const result=await call('Celebrate',['open','stop']);
  assert.equal(result.status,'error',result.reason);
  const {clicks,steps}=await state();
  assert.equal(steps.length,2);
  assert(!steps[1].options.some(o=>o.action==='submit'));
  assert.deepEqual(clicks,[]);
});
