/* Offline Chromium pages for the bounded model navigator. No account or network. */
'use strict';
const {test,before,after,beforeEach,afterEach}=require('node:test');
const assert=require('node:assert/strict');
const path=require('node:path');
const {chromium}=require('playwright');
const li='https://www.linkedin.com', x='https://x.com';
const nav='<a href="/mynetwork/">Network</a> <a href="/notifications/">Notifications</a> ';
const xNav='<a href="/home">Home</a> <a href="/notifications">Notifications</a> ';
const who={id:'fixture',url:'chrome-extension://fixture/worker.js'};
let browser,ctx,page;
before(async()=>{browser=await chromium.launch({executablePath:process.env.CHROMIUM_PATH||undefined,headless:true,
  args:['--disable-gpu','--disable-background-networking']});});
after(async()=>browser.close());
beforeEach(async()=>{
  ctx=await browser.newContext({offline:true,serviceWorkers:'block'});
  page=await ctx.newPage();
});
afterEach(async()=>ctx.close());
async function fixture(url,body) {
  await ctx.route('**/*',route=>route.request().url().split('#')[0]===url.split('#')[0] ?
    route.fulfill({status:200,contentType:'text/html; charset=utf-8',body:'<!doctype html><body>'+body+'</body>'}):route.abort());
  await page.goto(url);
  await page.evaluate(()=>{
    const runtime={id:'fixture',onMessage:{addListener:fn=>{window.bridge=fn;}}};
    Object.defineProperty(globalThis,'chrome',{value:{runtime},configurable:true});
    window.clicks=[];
    document.addEventListener('click',e=>clicks.push(e.target.tagName));
  });
  const ext=process.env.BRIDGE_SOURCE||path.join(__dirname,'../../Extension');
  for (const file of ['protocol.js','navigator.js']) await page.addScriptTag({path:path.join(ext,file)});
}
function request(message,sender=who) {
  return page.evaluate(({message,sender})=>{
    let result=null;
    bridge(message,sender,v=>{result=v;});
    return result;
  },{message,sender});
}
const observe=()=>request({op:'observePage'});
const open=(frame,id)=>request({op:'pageAction',token:frame.token,action:'open',target:id});
test('unknown menu label exposes a fresh account link without executing the link',async()=>{
  await fixture(li+'/feed/?token=PRIVATE#private','<nav>'+nav+
    '<button aria-haspopup="menu" aria-expanded="false">Workspace ribbon</button></nav><main><h1>My feed</h1></main>');
  await page.evaluate(()=>document.querySelector('button').onclick=e=>{
    e.target.setAttribute('aria-expanded','true');
    document.body.insertAdjacentHTML('beforeend','<section role="menu"><a href="/in/AleX/?trk=SECRET#frag">View Profile</a></section>');
  });
  const a=await observe();
  assert.equal(a.blocked,false);
  assert.equal(a.path,'/feed/');
  assert.equal(a.signedIn,true);
  assert.match(a.summary,/Heading · My feed/);
  const control=a.controls.find(c=>c.role==='button');
  assert.equal(control.region,'navigation');
  assert.equal(control.label,'Workspace ribbon');
  assert.match(control.box,/^\d+,\d+,\d+,\d+$/);
  assert.deepEqual(await open(a,control.id),{ok:true,region:'navigation'});
  assert.deepEqual(await open(a,control.id),{ok:false});
  const b=await observe();
  const link=b.controls.find(c=>c.region==='account');
  assert.equal(link.role,'link');
  assert.equal(link.path,'/in/AleX/');
  assert.doesNotMatch(JSON.stringify(b),/SECRET|frag|PRIVATE/);
  assert.deepEqual(await open(b,link.id),{ok:true,path:'/in/AleX/',region:'account'});
  assert.deepEqual(await page.evaluate(()=>clicks),['BUTTON']);
  assert.equal(page.url(),li+'/feed/?token=PRIVATE#private');
});
test('X treats primary Profile as self, ignoring tweets and switcher rows',async()=>{
  await fixture(x+'/home','<nav>'+xNav+'<a href="/Alex_1?source=nav">Profile</a></nav>'+
    '<main><article><header><nav><a href="/notme">Profile</a><button aria-haspopup="menu">Me</button></nav></header>'+
    '<a href="/alex_1/status/11223344?tracking=SECRET">Read my post</a></article></main>'+
    '<div role="menu"><a href="/someone_else">Profile</a></div>');
  const frame=await observe();
  assert.equal(frame.signedIn,true);
  assert.deepEqual(frame.controls.filter(c=>c.region==='account').map(c=>c.path),['/Alex_1']);
  assert.equal(frame.controls.some(c=>c.role==='button'),false);
  assert.ok(frame.controls.some(c=>c.path==='/alex_1/status/11223344' && c.region==='main'));
  assert.deepEqual(await open(frame,1),{ok:true,path:'/Alex_1',region:'account'});
  assert.deepEqual(await page.evaluate(()=>clicks),[]);
});
test('summary includes viewport text, breadcrumbs and activity while excluding forms, hidden text and URL parameters',async()=>{
  await fixture(li+'/in/alex/','<nav aria-label="Breadcrumb"><a href="/feed/">Home</a> / Alex</nav>'+
    '<main><h1>Alex Wu</h1><p>My work in education</p><p style="opacity:0">HIDDEN</p>'+
    '<a href="/in/alex/recent-activity/posts/?source=PRIVATE">Activity</a>'+
    '<form><label>PRIVATE</label><textarea>INPUT</textarea><button>SUBMIT</button></form>'+
    '<input value="INPUT"><div contenteditable>EDITOR</div><div role="textbox">TEXTBOX</div>'+
    '<p>https://x.com/profile?source=PRIVATE#SECRET</p>'+
    '<div style="height:1200px"></div><h2>OFFSCREEN</h2></main>');
  const f=await observe();
  assert.match(f.summary,/Breadcrumb · Home/);
  assert.match(f.summary,/Heading · Alex Wu/);
  assert.match(f.summary,/My work in education/);
  assert.doesNotMatch(JSON.stringify(f),/PRIVATE|HIDDEN|SECRET|INPUT|SUBMIT|EDITOR|TEXTBOX|OFFSCREEN/);
  assert.ok(f.controls.some(c=>c.path==='/in/alex/recent-activity/posts/'));
});
test('outbound, encoded, composer, login, write controls and arbitrary buttons are unavailable',async()=>{
  await fixture(x+'/home','<header><nav>'+xNav+
    '<a href="//other.invalid/home">Evil</a><a href="/me%2Fstatus">Path</a><a href="/logout">Logout</a>'+
    '<a href="/compose/post">Post</a><a href="/i/flow/login">Login</a><a href="/settings">Settings</a>'+
    '<button aria-haspopup="menu">Publish</button><button aria-haspopup="menu">Send</button>'+
    '<button>Arbitrary</button></nav></header><main><button aria-haspopup="menu">Menu</button></main>');
  const f=await observe();
  assert.deepEqual(f.controls.map(c=>c.path),['/home','/notifications']);
  for (const action of ['click','write','type','navigate','javascript']) {
    assert.deepEqual(await request({op:'pageAction',token:(await observe()).token,action,target:1}),{ok:false});
  }
  assert.deepEqual(await page.evaluate(()=>clicks),[]);
});
test('an arbitrary already open menu cannot claim account ownership',async()=>{
  await fixture(li+'/feed/','<nav>'+nav+'</nav><div role="menu"><a href="/in/fake/">View Profile</a></div>');
  assert.equal((await observe()).controls.some(c=>c.region==='account'),false);
});
test('conflicting own links are blocked',async()=>{
  await fixture(x+'/home','<nav>'+xNav+'<a href="/one">Profile</a><a href="/two">My profile</a></nav>');
  assert.equal((await observe()).blocked,true);
});
test('only worker messages can read or move the page',async()=>{
  await fixture(x+'/home','<nav>'+xNav+'</nav>');
  for (const sender of [{id:'other'},{id:'fixture',tab:{id:5}},{id:'fixture',url:'chrome-extension://fixture/popup.html'}]) {
    assert.equal(await request({op:'observePage'},sender),null);
    assert.equal(await request({op:'pageAction',token:(await observe()).token,action:'open',target:1},sender),null);
  }
  assert.deepEqual(await page.evaluate(()=>clicks),[]);
});
test('credentials, challenge pages, and private text produce no partial frame',async()=>{
  await fixture(li+'/feed/','<nav>'+nav+'</nav><main></main>');
  for (const html of ['<input type="password">','<input autocomplete="one-time-code">',
      '<h2>Verify your identity</h2>','<p>Authorization: Bearer abcdef1234</p>','<span>sk-1234567890abcdef</span>']) {
    await page.evaluate(value=>document.querySelector('main').innerHTML=value,html);
    assert.deepEqual(await observe(),{path:'',summary:'',controls:[],token:'',blocked:true,signedIn:false,imageSafe:false});
  }
  await page.evaluate(()=>{document.querySelector('main').replaceChildren();history.replaceState(null,'','/checkpoint/');});
  assert.equal((await observe()).blocked,true);
});
test('empty X search and composer have safe pixels; drafts, queries and dialogs stay out of captures',async()=>{
  await fixture(x+'/home','<header><nav>'+xNav+'</nav></header><main>'+
    '<form><input type="search" placeholder="Search"><textarea placeholder="Compose"></textarea></form>'+
    '<div data-testid="tweetTextarea_0"><div contenteditable="true" role="textbox" aria-label="Post text">'+
    '<div class="public-DraftEditorPlaceholder-root">What’s happening?</div><div><br></div></div></div></main>');
  assert.equal((await observe()).imageSafe,true);
  for (const selector of ['input','textarea','[contenteditable]']) {
    await page.evaluate(sel=>{
      const field=document.querySelector(sel);
      if (field.isContentEditable) field.textContent='SECRET DRAFT';
      else field.value='SECRET DRAFT';
    },selector);
    const frame=await observe();
    assert.equal(frame.blocked,false,selector);
    assert.equal(frame.imageSafe,false,selector);
    assert.doesNotMatch(JSON.stringify(frame),/SECRET DRAFT/);
    await page.evaluate(sel=>{
      const field=document.querySelector(sel);
      if (field.isContentEditable) field.replaceChildren(document.createElement('br'));
      else field.value='';
    },selector);
  }
  assert.equal((await observe()).imageSafe,true);
  await page.evaluate(()=>document.body.insertAdjacentHTML('beforeend','<div role="dialog">Private details</div>'));
  const modal=await observe();
  assert.equal(modal.imageSafe,false);
  assert.doesNotMatch(modal.summary,/Private details/);
});
test('checkImage rechecks privacy, screenshot context and the exact unspent token',async()=>{
  await fixture(x+'/home','<nav>'+xNav+'</nav><main><input type="search"><p>Loaded</p></main>');
  const check=frame=>request({op:'checkImage',token:frame.token});
  const first=await observe();
  assert.deepEqual(await check(first),{ok:true});
  assert.deepEqual(await check({token:'forged'}),{ok:false});
  await page.evaluate(()=>document.querySelector('input').value='Private');
  assert.deepEqual(await check(first),{ok:false});
  const draft=await observe();
  await page.evaluate(()=>document.querySelector('input').value='');
  assert.deepEqual(await check(draft),{ok:false});
  const second=await observe();
  await page.evaluate(()=>document.querySelector('p').textContent='Changed');
  assert.deepEqual(await check(second),{ok:false});
  const final=await observe();
  assert.deepEqual(await check(final),{ok:true});
  assert.deepEqual(await open(final,1),{ok:true,path:'/home',region:'navigation'});
  assert.deepEqual(await check(final),{ok:false});
});
test('fresh token cannot be applied to a replaced, retargeted or moved node, URL or new observation',async()=>{
  await fixture(x+'/home','<nav>'+xNav+'<a id="self" href="/alex">Profile</a></nav>');
  let frame=await observe();
  await page.evaluate(()=>document.querySelector('#self').replaceWith(document.querySelector('#self').cloneNode(true)));
  assert.deepEqual(await open(frame,1),{ok:false});
  frame=await observe();
  await page.evaluate(()=>document.querySelector('#self').href='/alex?trk=changed');
  assert.deepEqual(await open(frame,1),{ok:false});
  frame=await observe();
  await page.evaluate(()=>document.querySelector('#self').style.marginLeft='30px');
  assert.deepEqual(await open(frame,1),{ok:false});
  frame=await observe();
  await page.evaluate(()=>history.replaceState(null,'','/home?q=1'));
  assert.deepEqual(await open(frame,1),{ok:false});
  frame=await observe();
  await observe();
  assert.deepEqual(await open(frame,1),{ok:false});
  frame=await observe();
  await page.evaluate(()=>document.body.insertAdjacentHTML('afterbegin','<input type="password">'));
  assert.deepEqual(await open(frame,1),{ok:false});
});
test('trusted interaction blocks even a current action; synthetic activity does not',async()=>{
  await fixture(x+'/home','<nav>'+xNav+'</nav>');
  await page.evaluate(()=>dispatchEvent(new PointerEvent('pointerdown')));
  const frame=await observe();
  assert.equal(frame.blocked,false);
  await page.mouse.click(100,300);
  assert.deepEqual(await open(frame,1),{ok:false});
  assert.equal((await observe()).blocked,true);
});
test('scrolling is bounded to the nearest visible viewport and consumes the snapshot',async()=>{
  await fixture(x+'/home','<main style="overflow-y:auto;height:200px"><p>Visible</p><div style="height:2200px"></div></main>');
  const frame=await observe();
  const move={op:'pageAction',token:frame.token,action:'scrollDown',target:0};
  assert.deepEqual(await request(move),{ok:true});
  assert.deepEqual(await request(move),{ok:false});
  assert.equal(await page.evaluate(()=>document.querySelector('main').scrollTop),150);
  assert.deepEqual(await request({...move,token:(await observe()).token,action:'scrollUp'}),{ok:true});
  assert.equal(await page.evaluate(()=>document.querySelector('main').scrollTop),0);
});
test('bounds and priority survive a dense page',async()=>{
  await fixture(x+'/home','<main>'+Array.from({length:110},(_,i)=>
    '<a href="/name'+i+'" aria-label="'+('Label '.repeat(60))+'">#</a> ').join('')+
    '<span style="font-size:4px">'+('Example '.repeat(820))+'</span></main>'+
    '<nav>'+xNav+'<a href="/alex">Profile</a></nav>');
  const frame=await observe();
  assert.equal(frame.controls.length,80);
  assert.equal(frame.controls[0].region,'account');
  assert.ok(frame.summary.length<=6000);
  assert.ok(frame.controls.every((c,i)=>c.id===i+1 && c.role.length<=32 && c.path.length<=500 &&
    c.label.length<=200 && c.box.length<=64 && c.region.length<=80));
});

const observeFeed=()=>request({op:'observePage',goal:'feed'});
const choices=frame=>frame.controls.filter(c=>c.region==='feed');
const openChoice=(frame,pattern)=>open(frame,choices(frame).find(c=>pattern.test(c.label)).id);
test('LinkedIn activity, navigation and post links remain distinguishable on a feed task',async()=>{
  await fixture(li+'/in/alex/recent-activity/all/?trk=PRIVATE','<nav>'+nav+
    '<a href="/feed/?trk=PRIVATE">Home</a></nav><main><h1>All activity</h1>'+
    '<button>Sort by: Top</button><button>Show new posts</button>'+
    '<article><a href="/feed/update/urn:li:activity:654321/">Post</a><a href="/feed/">Fake Home</a></article></main>');
  const frame=await observeFeed();
  assert.match(frame.summary,/Personal activity/);
  assert.equal(frame.path,'/in/alex/recent-activity/all/');
  assert.deepEqual(choices(frame),[]);
  assert.deepEqual(frame.controls.map(c=>[c.label,c.region]),[
    ['Network','navigation'],['Notifications','navigation'],['Home','navigation'],['Post','main'],['Fake Home','main']
  ]);
  const home=frame.controls.find(c=>c.label==='Home');
  assert.deepEqual(await open(frame,home.id),{ok:true,path:'/feed/',region:'navigation'});
  assert.doesNotMatch(JSON.stringify(frame),/PRIVATE/);
  assert.deepEqual(await page.evaluate(()=>clicks),[]);
});
test('the verifier can inspect Replies, status links, searches and new X layout paths on any readable view',async()=>{
  await fixture(x+'/i/new-layout/2027/?q=something#private',
    '<nav>'+xNav+'<a href="/alex">Profile</a></nav>'+
    '<main><a role="tab" href="/alex/with_replies">Replies</a>'+
    '<a href="/search?q=from%3Aalex%20is%3Areply&amp;f=live">Find replies</a>'+
    '<a href="/i/new-layout/2028/?tab=popular&amp;utm_source=PRIVATE">New tab</a>'+
    '<article><a href="/alex/status/123123">Recent</a>'+
    '<a href="/other">Other</a><a href="other-thread">Conversation</a>'+
    '<a href="/search?token=PRIVATE">No private links</a></article></main>');
  const view=()=>request({op:'observePage',goal:'verify'});
  const frame=await view();
  assert.equal(frame.blocked,false);
  assert.equal(frame.path,'/i/new-layout/2027/');
  assert.doesNotMatch(JSON.stringify(frame),/PRIVATE|#private|\?q=something/);
  assert.deepEqual(frame.controls.filter(c=>c.region==='main').map(c=>c.path),[
    '/alex/with_replies','/search?q=from%3Aalex%20is%3Areply&f=live','/i/new-layout/2028/?tab=popular',
    '/alex/status/123123','/other','/i/new-layout/2027/other-thread'
  ]);
  assert.deepEqual(frame.controls.filter(c=>c.region==='account').map(c=>c.path),['/alex']);
  for (const link of frame.controls.filter(c=>c.region==='main')) {
    assert.deepEqual(await open(await view(),link.id),{ok:true,path:link.path,region:'main'});
  }
  assert.deepEqual(await page.evaluate(()=>clicks),[]);
});
test('LinkedIn comment identifiers and search filters survive a link observation while credentials stay out',async()=>{
  await fixture(li+'/search/results/content/?keywords=onboarding',
    '<nav>'+nav+'</nav><main><article>'+
    '<a href="/feed/update/urn:li:activity:7654321/?commentUrn=urn%3Ali%3Acomment%3A%28activity%3A7654321%2C89%29">Comment</a>'+
    '<a href="/search/results/people/?keywords=Ada&amp;network=%5B%22F%22%5D">Contributors</a>'+
    '<a href="/redirect?url=https://other.invalid">Off site</a>'+
    '<a href="/search?access_token=PRIVATE">Session</a>'+
    '<a href="/feed/update/urn:li:activity:7654321/?q=password%3DPRIVATE">Secret</a></article></main>');
  const frame=await observe();
  assert.equal(frame.blocked,false);
  assert.deepEqual(frame.controls.filter(c=>c.region==='main').map(c=>c.path),[
    '/feed/update/urn:li:activity:7654321/?commentUrn=urn%3Ali%3Acomment%3A%28activity%3A7654321%2C89%29',
    '/search/results/people/?keywords=Ada&network=%5B%22F%22%5D'
  ]);
  assert.doesNotMatch(JSON.stringify(frame),/PRIVATE/);
});
test('LinkedIn feed only opens a sort menu, changes order or refreshes after each explicit choice',async()=>{
  await fixture(li+'/feed/','<nav>'+nav+'</nav><main>'+
    '<button id="sort">Sort by: Top</button>'+
    '<div role="menu" hidden><button role="menuitem">Recent</button></div>'+
    '<button>Show 5 new posts</button><article>Example</article></main>');
  await page.evaluate(()=>{
    const sort=document.getElementById('sort'), menu=document.querySelector('[role="menu"]');
    sort.onclick=()=>{menu.hidden=false;};
    menu.onclick=()=>{sort.textContent='Sort by: Most recent';menu.hidden=true;};
  });
  assert.deepEqual(choices(await observe()),[]);
  const a=await observeFeed();
  assert.match(a.summary,/Sort by: Top \(current\)/);
  assert.deepEqual(choices(a).map(c=>c.label),['Sort by: Top (current)','Show 5 new posts']);
  assert.deepEqual(await request({op:'checkImage',token:a.token}),{ok:true});
  assert.deepEqual(await page.evaluate(()=>clicks),[]);
  assert.deepEqual(await openChoice(a,/Sort/),{ok:true,region:'feed'});
  assert.deepEqual(await openChoice(a,/Show/),{ok:false});
  const b=await observeFeed();
  assert.notEqual(a.token,b.token);
  assert.match(b.summary,/current, expanded/);
  assert.deepEqual(await page.evaluate(()=>clicks),['BUTTON']);
  assert.deepEqual(await openChoice(b,/^Recent$/),{ok:true,region:'feed'});
  const c=await observeFeed();
  assert.match(c.summary,/Most recent \(current\)/);
  assert.deepEqual(await openChoice(c,/Show/),{ok:true,region:'feed'});
  assert.deepEqual(await page.evaluate(()=>clicks),['BUTTON','BUTTON','BUTTON']);
});
test('X feed exposes only current same-page timeline tabs and binds every decision to the current selection',async()=>{
  await fixture(x+'/home','<nav>'+xNav+'</nav><main><div role="tablist">'+
    '<a href="/home" role="tab" aria-selected="true">For you</a> '+
    '<a href="/home" role="tab" aria-selected="false">Following</a></div>'+
    '<button>Show 12 posts</button><article><button>Show 3 posts</button></article></main>');
  await page.evaluate(()=>document.querySelector('[role="tablist"]').onclick=e=>{
    e.preventDefault();
    for (const n of document.querySelectorAll('[role="tab"]'))n.setAttribute('aria-selected',String(n===e.target));
  });
  assert.deepEqual(choices(await observe()),[]);
  const a=await observeFeed();
  assert.deepEqual(choices(a).map(c=>[c.role,c.label]),[['tab','For you (selected)'],['tab','Following'],['button','Show 12 posts']]);
  assert.match(a.summary,/For you \(selected\)/);
  assert.deepEqual(await page.evaluate(()=>clicks),[]);
  assert.deepEqual(await openChoice(a,/Following/),{ok:true,region:'feed'});
  const b=await observeFeed();
  assert.match(b.summary,/Following \(selected\)/);
  await page.evaluate(()=>document.querySelector('[aria-selected="true"]').setAttribute('aria-selected','false'));
  assert.deepEqual(await request({op:'checkImage',token:b.token}),{ok:false});
  assert.deepEqual(await openChoice(b,/For you/),{ok:false});
  assert.match((await observeFeed()).summary,/current view unavailable/);
  assert.deepEqual(await page.evaluate(()=>clicks),['A']);
});
test('LinkedIn feed ignores unrelated menus, posts, forms and editor controls',async()=>{
  await fixture(li+'/feed/','<nav>'+nav+'</nav><main>'+
    '<button aria-controls="desired" aria-expanded="true">Sort by: Top</button>'+
    '<div role="menu" id="other"><button role="menuitem">Relevant</button></div>'+
    '<div role="listbox" id="desired"><div role="option">Most recent</div>'+
    '<div role="option">Publish</div><a href="/in/other/" role="option">Top</a></div>'+
    '<textarea>Private draft</textarea><button type="submit">Show 5 posts</button>'+
    '<div role="textbox"><button>Show 3 new posts</button></div>'+
    '<form><button>Show 4 posts</button></form>'+
    '<article><button>Sort by: Recent</button><button>New posts</button></article>'+
    '<button aria-label="Show 7 posts">Send</button>'+
    '<button>Like</button><button>Repost</button><button>Follow</button></main>');
  const f=await observeFeed();
  assert.deepEqual(choices(f).map(c=>c.label),['Sort by: Top (current, expanded)','Most recent']);
  assert.equal(f.imageSafe,false);
  assert.doesNotMatch(JSON.stringify(f),/Private draft/);
  await page.evaluate(()=>document.querySelector('button').setAttribute('aria-controls','other'));
  assert.deepEqual(await openChoice(f,/Most recent/),{ok:false});
  assert.deepEqual(await page.evaluate(()=>clicks),[]);
});
test('X feed rejects false tabs, click overlays, remounted controls and spent observations',async()=>{
  await fixture(x+'/home','<main><a href="/compose/post" role="tab">Following</a>'+
    '<button role="tab" aria-disabled="true">For you</button>'+
    '<aside><button role="tab">Following</button></aside>'+
    '<button id="fresh">Load 3 posts</button></main>');
  const a=await observeFeed();
  assert.deepEqual(choices(a).map(c=>c.label),['Load 3 posts']);
  await page.evaluate(()=>document.querySelector('#fresh').replaceWith(document.querySelector('#fresh').cloneNode(true)));
  assert.deepEqual(await openChoice(a,/Load/),{ok:false});
  const b=await observeFeed();
  await observe();
  assert.deepEqual(await openChoice(b,/Load/),{ok:false});
  const c=await observeFeed();
  await page.evaluate(()=>document.body.insertAdjacentHTML('beforeend','<div style="position:fixed;inset:0;z-index:5"></div>'));
  assert.deepEqual(await openChoice(c,/Load/),{ok:false});
  assert.deepEqual(await page.evaluate(()=>clicks),[]);
});

test('inspection reads only current, displayed accessibility context without activating buttons',async()=>{
  await fixture(li+'/feed/','<nav>'+nav+
    '<button aria-haspopup="menu" aria-describedby="hint private draft">Aurora</button></nav>'+
    '<main><span id="hint">View activity and your profile</span><span id="private" hidden>HIDDEN</span>'+
    '<form><span id="draft">DRAFT</span></form></main>');
  const frame=await observe();
  const control=frame.controls.find(c=>c.label==='Aurora');
  const message={op:'pageAction',token:frame.token,action:'inspect',target:control.id};
  const data=await request(message);
  assert.equal(data.ok,true);
  assert.match(data.detail,/View activity and your profile/);
  assert.doesNotMatch(data.detail,/HIDDEN|DRAFT/);
  assert.deepEqual(await request(message),{ok:false});
  assert.deepEqual(await page.evaluate(()=>clicks),[]);
  const fresh=await observe();
  await page.evaluate(()=>document.querySelector('button').removeAttribute('aria-describedby'));
  assert.deepEqual(await request({...message,token:fresh.token}),{ok:false});
});
test('targeted scrolling moves the chosen panel without scrolling the article or the page',async()=>{
  await fixture(x+'/home','<main><div id="pane" style="overflow:auto;height:160px">'+
    '<a href="/notifications">Updates</a><div style="height:2000px"></div></div>'+
    '<div style="height:2000px"></div></main>');
  const frame=await observe();
  const choice=frame.controls.find(c=>c.label==='Updates');
  const data=await request({op:'pageAction',token:frame.token,action:'scrollDown',target:choice.id,liveLog:true});
  assert.deepEqual(data,{ok:true,pixels:120});
  assert.deepEqual(await page.evaluate(()=>[window.scrollY,document.getElementById('pane').scrollTop]),[0,120]);
});
test('an unfamiliar X timeline uses the visible selected tab and ignores unrelated widgets',async()=>{
  await fixture(x+'/home','<main><div role="tablist" aria-label="Chronologie">'+
    '<button role="tab" aria-selected="true">Pour vous</button><button role="tab" aria-selected="false">Abonnements</button></div>'+
    '<article><div role="tablist"><button role="tab" aria-selected="true">Vote</button><button role="tab">Choice</button></div></article>'+
    '<div role="tablist"><button role="tab" aria-selected="true">Hide</button><button role="tab">Publish</button></div></main>');
  const a=await observeFeed();
  assert.deepEqual(choices(a).map(c=>[c.label,!!c.selected]),[['Pour vous (selected)',true],['Abonnements',false]]);
  assert.equal(await page.evaluate(()=>CircleTimeline.selected()),'Pour vous (selected)');
  await page.evaluate(()=>document.querySelector('[role=tablist]').onclick=e=>{
    for(const n of e.currentTarget.children) n.setAttribute('aria-selected',String(n===e.target));
  });
  assert.deepEqual(await openChoice(a,/Abonnements/),{ok:true,region:'feed'});
  assert.equal(await page.evaluate(()=>CircleTimeline.selected()),'Abonnements (selected)');
  const b=await observeFeed();
  assert.deepEqual(choices(b).map(c=>!!c.selected),[false,true]);
  await page.evaluate(()=>document.querySelector('[role=tablist]').firstChild.setAttribute('aria-selected','true'));
  assert.equal(await page.evaluate(()=>CircleTimeline.selected()),'');
  assert.deepEqual(await openChoice(b,/Pour vous/),{ok:false});
});
test('localized LinkedIn sort exposes only choices in its bound listbox',async()=>{
  await fixture(li+'/feed/','<main><button aria-controls="rank" aria-haspopup="listbox" aria-expanded="true">Ordenar por relevancia</button>'+
    '<div role="listbox" id="rank"><button role="option">Más recientes</button>'+
    '<button role="option" aria-label="New">Post</button><button>Other</button><button role="option" disabled>B</button></div>'+
    '<div role="listbox" id="other"><button role="option">C</button></div></main>');
  const a=await observeFeed();
  assert.deepEqual(choices(a).map(c=>c.label),['Ordenar por relevancia (current, expanded)','Más recientes']);
  assert.equal(await page.evaluate(()=>CircleTimeline.selected()),'');
  assert.deepEqual(await openChoice(a,/Más recientes/),{ok:true,region:'feed'});
  assert.deepEqual(await page.evaluate(()=>clicks),['BUTTON']);
});

test('unrelated listboxes and share widgets are excluded from feed choices',async()=>{
  await fixture(li+'/feed/','<main><button aria-controls="lang" aria-haspopup="listbox">Language</button>'+
    '<div role="listbox" id="lang"><button role="option">English</button></div>'+
    '<div data-view-name="share-box"><button aria-controls="audience" aria-haspopup="listbox">Sort by audience</button>'+
    '<div role="listbox" id="audience"><button role="option">Public</button></div></div></main>');
  const frame=await observeFeed();
  assert.deepEqual(choices(frame),[]);
  assert.deepEqual(await page.evaluate(()=>clicks),[]);
});
test('LinkedIn Select feed view keeps the settings link separate from the current sort',async()=>{
  await fixture(li+'/feed/','<nav>'+nav+'</nav><main>'+
    '<button id="order" aria-label="Select feed view: Most relevant first">Most relevant first</button>'+
    '<div role="menu" hidden><div role="menuitem" aria-checked="true">Most relevant first</div>'+
    '<div role="menuitem">Most recent first</div><a href="/mypreferences/m/settings/preferred-view/">Preferred feed</a></div>'+
    '<article><button aria-label="Select feed view: Most recent first">Most recent first</button></article></main>');
  await page.evaluate(()=>{
    const sort=document.getElementById('order'), menu=document.querySelector('[role=menu]');
    sort.onclick=()=>{menu.hidden=false;};
    menu.onclick=()=>{sort.setAttribute('aria-label','Select feed view: Most recent first');sort.textContent='Most recent first';menu.hidden=true;};
  });
  const a=await observeFeed();
  assert.deepEqual(choices(a).map(c=>c.label),['Select feed view: Most relevant first (current)']);
  assert.deepEqual(await openChoice(a,/Select feed view/),{ok:true,region:'feed'});
  const b=await observeFeed();
  assert.deepEqual(choices(b).map(c=>c.label),['Select feed view: Most relevant first (current, expanded)','Most relevant first (selected)','Most recent first']);
  assert.deepEqual(await openChoice(b,/^Most recent first$/),{ok:true,region:'feed'});
  assert.match((await observeFeed()).summary,/Most recent first \(current\)/);
  await page.evaluate(()=>document.querySelector('#order').textContent='Most relevant first');
  assert.deepEqual(choices(await observeFeed()),[]);
});
test('a LinkedIn feed navigation request returns to the picker after a long scan',async()=>{
  await fixture(li+'/feed/','<nav>'+nav+'</nav><main style="height:14000px">'+
    '<button aria-label="Select feed view: Most relevant first">Most relevant first</button></main>');
  await page.evaluate(()=>window.scrollTo(0,11000));
  const frame=await observeFeed();
  assert.equal(choices(frame).length,0);
  assert.deepEqual(await request({op:'pageAction',token:frame.token,action:'scrollUp',target:0,liveLog:true}),{ok:true,pixels:-11000});
  assert.equal(await page.evaluate(()=>window.scrollY),0);
  assert.equal(choices(await observeFeed()).length,1);
});
test('the LinkedIn ordering list item is separate from controls embedded in cards',async()=>{
  const header='<div role="button" aria-expanded="false" tabindex="0">Select feed view: Most relevant first</div>';
  const list=content=>'<div role="listitem">'+content+'</div>';
  await fixture(li+'/feed/','<nav>'+nav+'</nav><main><div role="list">'+
    list(header)+list(header+'<div data-testid="expandable-text-box">Post body</div>')+
    list('<a href="/in/person/">Author</a>'+header)+list('<article>'+header+'</article>')+
    '<div role="listitem" componentkey="opaque">'+header+'</div></div></main>');
  const response=await observeFeed();
  assert.deepEqual(choices(response).map(c=>c.label),['Select feed view: Most relevant first (current)']);
  await page.evaluate(()=>document.querySelector('[role=listitem]').setAttribute('componentkey','recycled'));
  assert.deepEqual(await openChoice(response,/Select feed view/),{ok:false});
  assert.deepEqual(choices(await observeFeed()),[]);
});
