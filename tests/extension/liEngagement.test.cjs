/* Rendered, offline third-party LinkedIn activity. The reader can observe
 * the managed page and scroll. It may not click, message or submit. */
'use strict';
const {test,before,after,beforeEach,afterEach}=require('node:test');
const assert=require('node:assert/strict');
const path=require('node:path');
const {chromium}=require('playwright');
const ext=path.join(__dirname,'../../Extension');
const origin='https://www.linkedin.com',account=origin+'/in/alex/',profile=origin+'/in/nora/';
const home=profile+'recent-activity/';
const post=n=>origin+'/feed/update/urn:li:activity:'+n+'/';
const comment=(n,i)=>post(n)+'?commentUrn='+encodeURIComponent('urn:li:comment:(activity:'+n+','+i+')');
const card=(n,content,person='jo',visibility='Anyone',header='')=>
  '<article data-urn="urn:li:activity:'+n+'">'+header+
  '<a data-view-name="feed-actor-name" href="/in/'+person+'/">'+(person==='jo'?'Jo':'Nora')+'</a>'+
  '<span data-view-name="feed-actor-sub-description"><span aria-label="'+visibility+'">1h</span></span>'+
  '<div class="update-components-text">Comparison '+n+'</div>'+content+'</article>';
const row=(n,i,author,words,extra='')=>
  '<section class="comments-comment-entity" data-urn="urn:li:comment:(activity:'+n+','+i+')">'+
  '<a class="comments-post-meta__profile-link" href="/in/'+author.toLowerCase()+'/">'+author+'</a>'+
  '<p class="comments-comment-item__main-content">'+words+'</p>'+extra+'</section>';
const heading=(phrase,name='Nora')=>'<div class="update-components-header"><a href="/in/'+name.toLowerCase()+
  '/">'+name+'</a> '+phrase+'</div>';
let browser,context,page;
before(async()=>{browser=await chromium.launch({executablePath:process.env.CHROMIUM_PATH||undefined,
  headless:true,args:['--disable-gpu','--disable-background-networking']})});
after(async()=>await browser?.close());
beforeEach(async()=>{
  context=await browser.newContext({offline:true,serviceWorkers:'block',viewport:{width:1200,height:900}});
  page=await context.newPage();
});
afterEach(async()=>await context.close());
async function fixture(tab,body,actor=true){
  const url=home+tab+'/';
  const html='<!doctype html><meta charset="utf-8"><style>body{font:14px Arial}article{padding:6px}</style>'+
    (actor?'<nav class="global-nav__me"><a id="actor" href="/in/alex/">Signed in</a></nav>':'')+
    '<main>'+body+'</main>';
  await context.route('**/*',r=>r.request().url()===url?
    r.fulfill({status:200,contentType:'text/html',body:html}):r.abort());
  await page.goto(url);
  await page.evaluate(()=>{
    window.actions=[];
    document.addEventListener('click',()=>actions.push('click'));
    const runtime={id:'fixture',onMessage:{addListener:f=>window.controller=f},sendMessage:async m=>actions.push(m.op)};
    Object.defineProperty(globalThis,'chrome',{configurable:true,value:{runtime}});
    const later=window.setTimeout.bind(window);
    window.setTimeout=(fn,ms,...args)=>later(()=>{window.onWait?.();fn(...args)},2);
  });
  for (const file of ['protocol.js','feed.js','linkedin.js']) await page.addScriptTag({path:path.join(ext,file)});
  return async(changes={},managed=true,proof=false)=>{
    const cmd={id:'c'.repeat(32),installation:'fixture',type:'read',source:'engagement',since:0,
      account,url,profile,limit:20,...changes};
    const output=await page.evaluate(({cmd,managed,proof})=>new Promise(resolve=>{
      cmd.deadline=Date.now()+95000;
      const packet={op:'run',cmd,managed,ownerProof:proof?cmd.id:undefined};
      if(!controller(packet,{id:'fixture'},resolve))resolve({status:'refused'});
    }),{cmd,managed,proof});
    assert.deepEqual(await page.evaluate(()=>actions),[]);
    return output;
  };
}

test('matches a nested reply on an unrelated public post with its own date and public parent',async()=>{
  const run=await fixture('comments',card(1111111,
    row(1111111,31,'Jo','Not Nora',row(1111111,32,'Nora','Was the cache warm?',
    '<time datetime="2026-01-02T03:04:05Z">Jan</time>'))+
    row(1111111,33,'Nora','Cold reads matter.',row(1111111,34,'Jo','Not her answer.'))));
  const result=await run();
  assert.equal(result.status,'ok',result.reason);
  assert.deepEqual(result.items.map(i=>[i.url,i.kind,i.profile,i.author,i.text,i.parent,i.public,i.date]),[
    [comment(1111111,32),'reply',profile,'Nora','Was the cache warm?','Comparison 1111111',true,'2026-01-02T03:04:05.000Z'],
    [comment(1111111,33),'reply',profile,'Nora','Cold reads matter.','Comparison 1111111',true,'']
  ]);
});

test('modern comment byline and permalink can be separate from the text',async()=>{
  const run=await fixture('comments',card(1111112,'<article data-view-name="feed-comment">'+
    '<a data-view-name="feed-comment-actor" href="/in/nora/?trk=byline">Nora</a>'+
    '<a href="'+comment(1111112,12)+'">Permalink</a>'+
    '<div data-view-name="feed-comment-text">Was P99 reported?</div></article>'));
  const result=await run();
  assert.equal(result.status,'ok',result.reason);
  assert.deepEqual(result.items.map(i=>[i.url,i.text]),[[comment(1111112,12),'Was P99 reported?']]);
});

test('no guessed activity on private posts, conflicting identities, stale permalinks or mere mentions',async()=>{
  const run=await fixture('comments',
    card(1122111,row(1122111,1,'Nora','Private'),'jo','Connections only')+
    card(1122112,row(1122112,2,'Jo','<a href="/in/nora/">Nora</a> what do you think?'))+
    card(1122113,row(1122113,3,'Nora','Conflict','<a class="comments-post-meta__profile-link" href="/in/jo/">Jo</a>'))+
    card(1122114,row(1122113,4,'Nora','Wrong parent'))+
    card(1122115,row(1122115,5,'Nora','Conflicting link','<a href="'+comment(1122115,19)+'">Link</a>'))+
    card(1122116,'<div class="update-components-mini-update-v2">'+row(1122116,6,'Nora','Quoted')+'</div>')+
    card(1122117,'<aside>'+row(1122117,7,'Nora','Sidebar')+'</aside>'));
  const result=await run();
  assert.equal(result.status,'ok',result.reason);
  assert.deepEqual(result.items,[]);
});

test('reactions require explicit attribution, and do not inherit the original author or post date',async()=>{
  const run=await fixture('reactions',card(2222221,'<time datetime="2020-01-01T00:00:00Z">Old</time>',
    'jo','Visible to anyone on or off LinkedIn',heading('reacted to this'))+
    card(2222222,'','jo','Anyone',heading('likes this','Sam'))+
    card(2222223,heading('commented on this'))+card(2222224,heading('liked this'),'jo','Connections only')+
    card(2222225,'<button>Like</button><a href="/in/nora/">Nora</a>'));
  const result=await run();
  assert.equal(result.status,'ok',result.reason);
  assert.deepEqual(result.items.map(i=>[i.url,i.kind,i.profile,i.author,i.text,i.date]),[
    [post(2222221),'reaction',profile,'Nora','Comparison 2222221','']
  ]);
});

test('mixed activity separates the subject’s writing from reposts and reactions',async()=>{
  const run=await fixture('all',card(3333331,heading('reposted this'))+
    card(3333332,heading('finds this insightful'))+card(3333333,'','nora')+
    card(3333334,row(3333334,2,'Nora','Is that throughput per core?')));
  const result=await run();
  assert.equal(result.status,'ok',result.reason);
  assert.deepEqual(result.items.map(i=>[i.url,i.kind]),[
    [post(3333331),'repost'],[post(3333332),'reaction'],[post(3333333),'post'],[comment(3333334,2),'reply']
  ]);
});

test('reaction context is limited to the actor and event in a structured heading',async()=>{
  const run=await fixture('reactions',card(3344331,'','jo','Anyone',
    '<div class="update-components-header"><div class="update-components-header__text-wrapper">'+
      '<a href="/in/nora/?trk=like"><strong>Nora</strong></a> celebrated this post</div>'+
      '<time datetime="2026-01-03T00:00:00Z">Yesterday</time></div>')+
    card(3344332,heading('liked this comment'))+card(3344333,heading('found this inaccurate'))+
    card(3344334,heading('likes this'))+card(3344335,heading('and <a href="/in/kai/">Kai</a> liked this')));
  const result=await run();
  assert.equal(result.status,'ok',result.reason);
  assert.deepEqual(result.items.map(i=>[i.url,i.kind,i.author,i.date]),[
    [post(3344331),'reaction','Nora','2026-01-03T00:00:00.000Z'],[post(3344334),'reaction','Nora','']
  ]);
});

test('newly loaded rows are sampled, deduplicated and capped',async()=>{
  const one=card(4444444,row(4444444,44,'Nora','First'));
  const run=await fixture('comments',one);
  await page.evaluate(body=>{window.onWait=()=>{document.querySelector('main').insertAdjacentHTML('beforeend',body);window.onWait=null}},
    one+card(4444445,row(4444445,45,'Nora','Second'))+card(4444446,row(4444446,46,'Nora','Third')));
  const result=await run({limit:2});
  assert.equal(result.status,'ok',result.reason);
  assert.deepEqual(result.items.map(i=>i.text),['First','Second']);
});

test('no results survive a route change after the first batch',async()=>{
  const run=await fixture('comments',card(5555555,row(5555555,55,'Nora','First')));
  await page.evaluate(()=>window.onWait=()=>history.replaceState(null,'','/in/someone/recent-activity/comments/'));
  const result=await run();
  assert.equal(result.status,'error');
  assert.deepEqual(result.items,[]);
});

test('a hidden menu requires a managed tab and owner proof for this exact job',async()=>{
  const run=await fixture('comments',card(6666666,row(6666666,66,'Nora','First')),false);
  assert.equal((await run()).status,'error');
  assert.notEqual((await run({},false,true)).status,'ok');
  assert.equal((await run({},true,true)).items.length,1);
});

test('a self link inside an activity card cannot attest the signed-in account',async()=>{
  const run=await fixture('comments','<div data-view-name="feed-activity" data-activity-id="7155555">'+
    '<a aria-label="View my profile" href="/in/alex/">Self</a></div>'+card(6666667,row(6666667,67,'Nora','First')),false);
  const identity=await page.evaluate(()=>new Promise(resolve=>controller({op:'identity'},{id:'fixture'},resolve)));
  assert.equal(identity.account,'');
  assert.equal((await run()).status,'error');
});
