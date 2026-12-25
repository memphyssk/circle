/* Offline Chromium with real profile reader, action choices and evidence.
   The signed-in page, model choices and one-click permit are simulated. */
'use strict';
const {test,before,after,beforeEach,afterEach}=require('node:test');
const assert=require('node:assert/strict');
const path=require('node:path');
const {chromium}=require('playwright');
const ext=process.env.BRIDGE_SOURCE || path.join(__dirname,'../../Extension');
const account='https://x.com/alex',profile='https://x.com/sky';
const base={id:'a'.repeat(32),installation:'fixture',account,url:profile};
const follow={...base,type:'execute',agentic:true,judgment:true,kind:'follow',body:'Follow',author:'Sky',profile,targetText:''};
const header='<div data-testid="UserName"><div>Sky</div><div>@Sky</div></div>'+
  '<div data-testid="UserProfessionalCategory">Research engineer</div>'+
  '<div data-testid="UserDescription">Faster inference on laptops.</div>';
const action='<button aria-label="Follow @Sky" data-testid="9812-follow" id="target">Follow</button>';
const active='<button aria-label="Following @Sky" data-testid="9812-unfollow" id="target">Following</button>';
const tracked=html=>'<div data-testid="placementTracking">'+html+'</div>';
const recommendation='<div data-testid="UserCell"><a href="/elsewhere">Sam</a>'+
  '<button data-testid="223-follow" aria-label="Follow @Elsewhere">Follow</button></div>';
const post='<article data-testid="tweet"><div data-testid="User-Name"><a href="/Sky">Sky</a></div>'+
  '<a href="/sky/status/12121"><time datetime="2026-01-10T09:00:00Z">Jan 10</time></a>'+
  '<div data-testid="tweetText">Our quantization benchmarks.</div></article>';
let browser,context,page;
before(async()=>{
  browser=await chromium.launch({executablePath:process.env.CHROMIUM_PATH||undefined,headless:true,
    args:['--disable-gpu','--disable-background-networking']});
});
after(async()=>await browser.close());
beforeEach(async()=>{
  context=await browser.newContext({offline:true,serviceWorkers:'block'});
  page=await context.newPage();
});
afterEach(async()=>await context.close());
async function fixture(markup=action+header+recommendation,url='https://x.com/Sky') {
  await context.route('**/*',r=>r.request().url()===url?r.fulfill({contentType:'text/html',
    body:'<!doctype html><meta charset="utf-8"><header><nav><a href="/alex" aria-label="Profile">Profile</a></nav></header>'+
      '<main><div data-testid="primaryColumn">'+markup+'</div></main>'}):r.abort());
  await page.goto(url);
  await page.evaluate(()=>{
    window.stats={steps:[],permits:0,clicks:[]};
    document.addEventListener('click',e=>stats.clicks.push(e.target.id));
    const runtime={id:'fixture',onMessage:{addListener:fn=>{window.controller=fn;}},sendMessage:async msg=>{
      if(msg.op==='permit'){stats.permits++;return window.permit?.()??true;}
      if(msg.op!=='publishStep')return false;
      stats.steps.push(msg.page);
      window.onStep?.();
      const action=window.choices.shift()||'stop';
      return {action,target:msg.page.options.find(o=>o.action===action)?.id||0};
    }};
    Object.defineProperty(globalThis,'chrome',{configurable:true,value:{runtime}});
  });
  for(const file of ['protocol.js','x.js'])await page.addScriptTag({path:path.join(ext,file)});
}
async function request(op,cmd,choices=[],managed=true) {
  return page.evaluate(({op,cmd,choices,managed})=>new Promise(resolve=>{
    window.choices=choices;
    cmd.approved=Date.now()-4000;
    cmd.deadline=Date.now()+30000;
    const pending=controller({op,cmd,managed},{id:'fixture'},resolve);
    if(!pending)resolve({status:'refused'});
  }),{op,cmd,choices,managed});
}
const run=(choices=['submit'],cmd=follow)=>request('run',cmd,choices);
const evidence=()=>request('deliveryEvidence',follow);
const stats=()=>page.evaluate(()=>window.stats);
const prospect=()=>run([],{...base,type:'read',source:'profile',limit:1,since:0});

test('X profile read includes the matching member’s professional category, bio and public writing',async()=>{
  await fixture(header+recommendation+'<aside><div data-testid="UserDescription">Not Sky.</div></aside>'+post);
  const result=await run([],{...base,type:'read',source:'profile',limit:2,since:0});
  assert.equal(result.status,'ok',result.reason);
  assert.deepEqual(result.items.map(o=>[o.kind,o.profile,o.text,o.public]),[
    ['profile',profile,'Research engineer\nFaster inference on laptops.',false],
    ['post',profile,'Our quantization benchmarks.',true]
  ]);
});
test('X Discover waits for the profile bio and category when a status arrives first',async()=>{
  await fixture(post+recommendation);
  await page.evaluate(markup=>{
    setTimeout(()=>document.querySelector('article').insertAdjacentHTML('beforebegin',markup),130);
    setTimeout(()=>document.querySelector('[data-testid="UserDescription"]')?.removeAttribute('aria-busy'),300);
    setTimeout(()=>document.querySelector('[data-testid="UserProfessionalCategory"]')?.removeAttribute('aria-busy'),900);
  },action+header.replace(/data-testid="User(Description|ProfessionalCategory)"/g,'aria-busy="true" $&'));
  const r=await prospect();
  assert.equal(r.status,'ok',r.reason);
  assert.deepEqual(r.items.map(o=>[o.kind,o.profile,o.author,o.text,o.public]),[
    ['profile',profile,'Sky','Research engineer\nFaster inference on laptops.',false]
  ]);
  assert.equal(await page.evaluate(()=>window.scrollY),0);
  assert.deepEqual(await stats(),{steps:[],permits:0,clicks:[]});
});
test('X Discover reads a bio without requiring a category or a Follow button, ignoring recommendations',async()=>{
  await fixture(header.replace('UserProfessionalCategory','NotACategory')+
    '<div data-testid="UserCell">'+active+'</div>'+post);
  const r=await prospect();
  assert.equal(r.status,'ok',r.reason);
  assert.deepEqual(r.items.map(o=>o.text),['Faster inference on laptops.']);
});
for(const [mode,markup] of [
  ['category without a bio',header.replace('UserDescription','OtherField')+action],
  ['protected',header+'<span aria-label="Protected account">Lock</span>'+action],
  ['blocked',header+'<button>Unblock @Sky</button>'],
  ['already followed',header+active],
  ['following without a handle',header+'<button>Following</button>'],
  ['pending',header+'<button>Requested</button>']
])test('X Discover skips '+mode+' even when a status is visible',async()=>{
  await fixture(markup+post);
  const r=await prospect();
  assert.equal(r.status,'ok',r.reason);
  assert.deepEqual(r.items,[]);
  assert.equal(await page.evaluate(()=>window.scrollY),0);
  assert.deepEqual(await stats(),{steps:[],permits:0,clicks:[]});
});
test('X Discover skips an existing relationship that loads just after the bio',async()=>{
  await fixture(header+post);
  await page.evaluate(markup=>{setTimeout(()=>document.querySelector('article').insertAdjacentHTML('beforebegin',markup),130);},active);
  const r=await prospect();
  assert.equal(r.status,'ok',r.reason);
  assert.deepEqual(r.items,[]);
});
test('the model can choose Follow only on this profile and the click does not count as verification',async()=>{
  await fixture();
  assert.deepEqual(await evidence(),{candidates:[],links:[]});
  const result=await run();
  assert.equal(result.status,'submitted',result.reason);
  const {steps,permits,clicks}=await stats();
  assert.deepEqual(clicks,['target']);
  assert.equal(permits,1);
  assert.equal(steps.length,1);
  assert.equal(steps[0].format,'follow');
  const data=JSON.parse(steps[0].evidence);
  assert.equal(data.profile,profile);
  assert.equal(data.draft,'Follow');
  assert.deepEqual(data.own,[]);
  assert.match(data.bio,/inference/);
  assert.ok(!JSON.stringify(steps).includes('Elsewhere'));
  assert.deepEqual(await evidence(),{candidates:[],links:[]});
  await page.locator('#target').evaluate((n,markup)=>n.outerHTML=markup,active);
  const receipt=await evidence();
  assert.equal(receipt.candidates.length,1);
  assert.equal(receipt.candidates[0].url,profile);
  assert.equal(receipt.candidates[0].text,'Following');
  assert.equal(receipt.candidates[0].receipt,'');
  assert.deepEqual(receipt.links,[]);
  const retry=await run(['submit'],{...follow,reconcile:true});
  assert.equal(retry.status,'error');
  assert.deepEqual((await stats()).clicks,['target']);
});
test('the model may stop without following, or wait for a profile to hydrate',async()=>{
  await fixture(header);
  await page.evaluate(markup=>{window.onStep=()=>{
    document.querySelector('main [data-testid=primaryColumn]').insertAdjacentHTML('afterbegin',markup);
    window.onStep=null;
  };},action);
  assert.equal((await run(['wait','stop'])).status,'error');
  const {steps,clicks,permits}=await stats();
  assert.equal(steps.length,2);
  assert.ok(!steps[0].options.some(o=>o.action==='submit'));
  assert.ok(steps[1].options.some(o=>o.action==='submit'));
  assert.equal(permits,0);
  assert.deepEqual(clicks,[]);
});
test('the agent can scroll a profile action into view before choosing submit',async()=>{
  await fixture('<div style="height:1300px"></div>'+action+header);
  const r=await run(['scroll','submit']);
  assert.equal(r.status,'submitted',r.reason);
  assert.deepEqual((await stats()).clicks,['target']);
});
test('X tracked header toggle works for both submission and verification',async()=>{
  await fixture(tracked(action)+header+recommendation+post);
  const r=await run();
  assert.equal(r.status,'submitted',r.reason);
  assert.deepEqual((await stats()).clicks,['target']);
  await page.evaluate(html=>document.querySelector('#target').outerHTML=html,active);
  assert.equal((await evidence()).candidates[0].text,'Following');
});
test('a follow back in the profile header works even when the timeline wraps the profile',async()=>{
  await fixture('<section aria-label="Timeline: Sky">'+action.replace('>Follow<','>Follow back<')+
    header+'<div role="tablist">Posts</div>'+recommendation+'</section>');
  const r=await run();
  assert.equal(r.status,'submitted',r.reason);
  assert.deepEqual((await stats()).clicks,['target']);
});
for(const [mode,markup] of [
  ['mismatched header',header.replace('@Sky','@Sky2')+action],
  ['conflicting handle',header.replace('@Sky','@Sky @Alex')+action],
  ['mismatched control',header+action.replace('@Sky','@Sky2')],
  ['protected',header+'<span aria-label="Protected account">Lock</span>'+action],
  ['blocked',header+'<button>Unblock @Sky</button>'+action],
  ['requested',header+'<button>Requested</button>'],
  ['already followed',header+active],
  ['hovering over Following',header+active.replaceAll('Following','Unfollow')],
  ['conflicting control',header+active.replace('>Following<','>Follow<')],
  ['mismatched marker',header+action.replace('9812-follow','9812-unfollow')],
  ['bulk label',header+action.replace('>Follow<','>Follow all<')],
  ['conflicting title',header+action.replace('button ','button title="Cancel request" ')],
  ['pressed toggle',header+action.replace('button ','button aria-pressed="true" ')],
  ['generic follow without member ID',header+'<button>Follow</button>'],
  ['busy',header+'<div aria-busy="true">'+action+'</div>'],
  ['hidden',header+'<div hidden>'+action+'</div>'],
  ['recommendation only',header+recommendation],
  ['sidebar',header+'<aside>'+action+'</aside>'],
  ['suggestion disguised as a profile action',header+'<div data-testid="UserCell">'+action+'</div>'],
  ['post',header+'<article>'+action+'</article>'],
  ['generic follow control below timeline',header+'<div role="tablist">Posts</div>'+action],
  ['ambiguous',header+action+action],
  ['tracked recommendation',header+tracked(action)],
  ['tracked cell',tracked('<div data-testid="UserCell">'+action+'</div>')+header],
  ['tracked anonymous',tracked(action.replace(' @Sky',''))+header],
  ['tracked generic ID',tracked(action.replace('9812-follow','follow'))+header],
  ['tracked conflicting member',tracked(action.replace('@Sky','@Sky2'))+header],
  ['disabled',header+action.replace('button ','button disabled ')]
])test('no follow or unfollow on '+mode,async()=>{
  await fixture(markup);
  const r=await run();
  assert.equal(r.status,'error',r.reason);
  const {permits,clicks,steps}=await stats();
  assert.deepEqual(clicks,[]);
  assert.equal(permits,0);
  assert.ok(!steps.some(s=>s.options.some(o=>o.action==='submit')));
  if(!['already followed','hovering over Following'].includes(mode))assert.deepEqual((await evidence()).candidates,[]);
});
for(const mode of ['viewer','profile','bio','pending','toggle','denied','route','lock'])test('follow rechecks '+mode+' at permit time',async()=>{
  await fixture();
  await page.evaluate(({mode,active})=>{window.permit=()=>{
    const el=css=>document.querySelector(css);
    if(mode==='viewer')el('header a').href='/moved';
    if(mode==='profile')el('[data-testid=UserName]').innerText='Elsewhere @elsewhere';
    if(mode==='bio')el('[data-testid=UserDescription]').innerText='Different speaker';
    if(mode==='pending')el('#target').innerText='Requested';
    if(mode==='toggle')el('#target').outerHTML=active;
    if(mode==='route')history.pushState(null,'','/other');
    if(mode==='lock')el('[data-testid=UserName]').insertAdjacentHTML('beforeend','<span data-testid="icon-lock">Private</span>');
    return mode!=='denied';
  };},{mode,active});
  assert.equal((await run()).status,'error');
  assert.deepEqual((await stats()).clicks,[]);
  assert.equal((await stats()).permits,1);
});
test('a different account, timeline, user cell or another member cannot verify a follow',async()=>{
  await fixture(header+active);
  assert.equal((await evidence()).candidates.length,1);
  await page.evaluate(()=>history.pushState(null,'','/other'));
  assert.equal((await evidence()).candidates.length,0);
  await page.evaluate(()=>{history.pushState(null,'','/sky');document.querySelector('header a').href='/other';});
  assert.equal((await evidence()).candidates.length,0);
  await page.evaluate(()=>{
    document.querySelector('header a').href='/alex';
    const el=document.querySelector('#target');
    el.outerHTML='<div data-testid="UserCell">'+el.outerHTML+'</div>';
  });
  assert.equal((await evidence()).candidates.length,0);
});
test('no follow in personal tabs or with a different target, absent judgment or changed action',async()=>{
  await fixture();
  for(const patch of [{account:profile},{url:'https://x.com/elsewhere'},{profile:'https://x.com/elsewhere'},
      {judgment:false},{agentic:false},{body:'Unfollow'}]){
    const result=await run(['submit'],{...follow,...patch});
    assert.ok(['error','refused'].includes(result.status),result.status);
  }
  assert.equal((await request('run',follow,['submit'],false)).status,'error');
  assert.deepEqual((await stats()).clicks,[]);
  assert.equal((await stats()).permits,0);
});
