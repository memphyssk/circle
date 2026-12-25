/* Offline X Replies timeline with third-party threads and a public repost.
   Use the extension's isolated reader and protocol without a live account. */
'use strict';
const {test,before,after,beforeEach,afterEach}=require('node:test');
const assert=require('node:assert/strict');
const path=require('node:path');
const {chromium}=require('playwright');
const ext=process.env.BRIDGE_SOURCE || path.join(__dirname,'../../Extension');
const account='https://x.com/alex',profile='https://x.com/sky',url=profile+'/with_replies';
const command={id:'b'.repeat(32),installation:'fixture',account,url,profile,type:'read',source:'engagement',limit:20,since:0};
const head='<div data-testid="UserName"><div>Sky</div><div>@Sky</div></div>'+
  '<nav><a role="tab" aria-selected="false" href="/Sky">Posts</a>'+
  '<a role="tab" aria-selected="true" href="/Sky/with_replies">Replies</a></nav>';
const done='<div data-testid="emptyState">No more statuses.</div>';
const date='2026-01-10T09:00:00.000Z';
const tweet=(who,id,body,extra='')=>'<article data-testid="tweet">'+
  '<div data-testid="User-Name"><a href="/'+who+'">'+who+'</a><a href="/'+who+'">@'+who+'</a></div>'+
  '<a href="/'+who+'/status/'+id+'"><time datetime="'+date+'">Jan 10</time></a>'+extra+
  '<div data-testid="tweetText">'+body+'</div></article>';
const parent=tweet('Rory',1,'The benchmark measured the second request.');
const reply=tweet('Sky',2,'Was the index loaded at startup?',
  '<div>Replying to <a href="/Rory">@Rory</a> and <a href="/Sam">@Sam</a></div>');
const link='<a href="/Sky"><span data-testid="socialContext">Sky reposted</span></a>';
let browser,page,context;
before(async()=>{
  browser=await chromium.launch({executablePath:process.env.CHROMIUM_PATH||undefined,headless:true,
    args:['--disable-gpu','--disable-background-networking']});
});
after(async()=>await browser?.close());
beforeEach(async()=>{
  context=await browser.newContext({offline:true,serviceWorkers:'block',viewport:{width:1100,height:900}});
  page=await context.newPage();
});
afterEach(async()=>await context.close());
async function fixture(markup,at=url,header=head){
  await context.route('**/*',r=>r.request().url()===at?r.fulfill({contentType:'text/html',body:
    '<!doctype html><meta charset="utf-8"><header><nav><a href="/Alex" aria-label="Profile">Profile</a></nav></header>'+
    '<main><div data-testid="primaryColumn">'+header+'<section aria-label="Timeline: Sky’s posts">'+
    markup+'</section></div></main>'}):r.abort());
  await page.goto(at);
  await page.evaluate(()=>{
    window.operations=[];
    document.addEventListener('click',()=>operations.push('click'));
    const runtime={id:'fixture',onMessage:{addListener:f=>{window.controller=f;}},
      sendMessage:async m=>{operations.push(m.op);return false;}};
    Object.defineProperty(globalThis,'chrome',{configurable:true,value:{runtime}});
  });
  for(const file of ['protocol.js','x.js'])await page.addScriptTag({path:path.join(ext,file)});
}
async function run(overrides={},managed=true){
  const result=await page.evaluate(({cmd,managed})=>new Promise(resolve=>{
    cmd.deadline=Date.now()+15000;
    const pending=controller({op:'run',cmd,managed},{id:'fixture'},resolve);
    if(!pending)resolve({status:'refused'});
  }),{cmd:{...command,...overrides},managed});
  assert.deepEqual(await page.evaluate(()=>operations),[]);
  return result;
}

test('X activity recognizes replies to other people and keeps public reposts apart from authored writing',async()=>{
  await fixture(parent+reply+reply+tweet('Sky',3,'Replying to <a href="/Sam">@Sam</a> is optional.')+
    tweet('Casey',4,'Tests on real laptops.',link)+tweet('Casey',5,'Unrelated item')+done,
    'https://x.com/Sky/with_replies/?lang=en');
  const result=await run();
  assert.equal(result.status,'ok',result.reason);
  assert.deepEqual(result.items.map(x=>[x.profile,x.author,x.url,x.kind,x.text,x.date,x.public]),[
    [profile,'Sky',profile+'/status/2','reply','Was the index loaded at startup?',date,true],
    [profile,'Sky',profile+'/status/3','post','Replying to @Sam is optional.',date,true],
    [profile,'Sky','https://x.com/casey/status/4','repost','Tests on real laptops.','',true]
  ]);
  assert.ok(result.items.every(x=>!x.parent));
});

test('X activity attaches parent text only for an explicit readable status link',async()=>{
  const linked=reply.replace('href="/Rory"', 'href="/Rory/status/1"');
  await fixture(parent+tweet('Rory',6,'Near this reply, but unrelated.')+linked+
    tweet('Sam',7,'Protected text','<i aria-label="Protected account">lock</i>')+
    tweet('Sky',8,'A second answer.','<div data-testid="replyingTo"><a href="/Sam/status/7">@Sam</a></div>')+done);
  const result=await run();
  assert.deepEqual(result.items.map(x=>[x.kind,x.parent]),[
    ['reply','The benchmark measured the second request.'],['reply',undefined]]);
});

test('X activity ignores other authors, name collisions, recommendations, protected and quoted material',async()=>{
  await fixture(
    tweet('Pat',12,'Same display name.',link.replace('href="/Sky"','href="/Othersky"'))+
    tweet('Pat',13,'Unlinked display name.','<span data-testid="socialContext">Sky reposted</span>')+
    tweet('Pat',14,'Not a repost.',link.replace('reposted','liked'))+
    tweet('Pat',15,'Quoted context.','<div data-testid="quoteTweet">'+link+'</div>')+
    tweet('Sky',16,'Private','<i data-testid="icon-lock">lock</i>')+
    tweet('Sky',17,'Wrong owner').replace('href="/Sky/status/','href="/Pat/status/')+
    tweet('Alex',18,'The viewer wrote this.')+
    '<div data-testid="placementTracking">'+reply+'</div>'+
    '<aside>'+reply+'</aside><div data-testid="who-to-follow">'+reply+'</div>'+
    tweet('Sky',19,'Visible words only.','<div data-testid="quoteTweet">'+reply+'</div>')+done);
  const result=await run();
  assert.deepEqual(result.items.map(x=>[x.kind,x.text]),[['post','Visible words only.']]);
});

test('X activity never reads an inaccessible member or a different route, owner or tab',async()=>{
  await fixture(reply+done,url,head.replace('</div></div>','</div><i aria-label="Protected account">lock</i></div>'));
  assert.deepEqual((await run()).items,[]);
  await page.evaluate(()=>document.querySelector('[aria-label="Protected account"]').remove());
  assert.equal((await run({account:'https://x.com/other'})).status,'error');
  assert.equal((await run({},false)).status,'paused');
  await page.evaluate(()=>history.replaceState({},'','/Sky/likes'));
  assert.equal((await run()).status,'error');
});

test('X activity waits for the selected profile and scrolls a managed tab for third-party conversations',async()=>{
  await fixture('<div style="height:1320px"></div>'+reply,url,head.replace('@Sky','@Other'));
  await page.evaluate(()=>{
    Object.defineProperty(document,'hidden',{value:true});
    setTimeout(()=>document.querySelector('[data-testid="UserName"]').lastElementChild.innerText='@Sky',130);
  });
  const result=await run({limit:1});
  assert.equal(result.status,'ok',result.reason);
  assert.deepEqual(result.items.map(x=>x.kind),['reply']);
  assert.ok(await page.evaluate(()=>scrollY>0));
});

test('X activity discards earlier observations when the selected tab changes mid-read',async()=>{
  await fixture(reply+'<div style="height:1800px"></div>');
  await page.evaluate(()=>addEventListener('scroll',()=>{
    document.querySelector('[aria-selected="true"]').href='/Sky/media';
  },{once:true}));
  const result=await run();
  assert.equal(result.status,'error');
  assert.deepEqual(result.items,[]);
});

test('X activity keeps a response to a third party when original posts fill the requested sample',async()=>{
  await fixture(tweet('Sky',41,'First original')+tweet('Sky',42,'Second original')+
    tweet('Sky',43,'My objection is the I/O cost.','<div data-testid="replyingTo">Replying to @Rory</div>')+done);
  const result=await run({limit:2});
  assert.deepEqual(result.items.map(x=>[x.kind,x.url]),[
    ['reply',profile+'/status/43'],['post',profile+'/status/41']]);
});
