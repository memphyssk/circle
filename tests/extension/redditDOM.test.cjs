/* Public-page fixtures only. No Chrome account, external resources or writes. */
'use strict';
const {test,before,after,beforeEach,afterEach}=require('node:test');
const assert=require('node:assert/strict');
const path=require('node:path');
const {chromium}=require('playwright');
const origin='https://www.reddit.com';
const query='test coverage';
const search=origin+'/search/?q=test+coverage&type=posts&sort=new&t=week';
const now=Date.now()-30000, iso=new Date(now).toISOString();
const url=origin+'/r/quality/comments/abc123/';
const link=(id='abc123')=>'/r/Quality/comments/'+id+'/how_do_you_review_ai_code/';
const preview=(id,attrs='',date=iso)=>`<article ${attrs}><h2><a href="${link(id)}?track=abc">How do you review AI code?</a></h2>
 <time datetime="${date}">recently</time><div data-testid="post-body"><p>Which rules work in practice?</p>
 <span hidden>private text</span></div><a href="${link(id)}">12 comments</a></article>`;
const post=(attrs='')=>`<shreddit-post permalink="${link()}" id="t3_abc123" created-timestamp="${iso}" comment-count="10" ${attrs}>
 <h1 slot="title">A public question</h1><div slot="text-body"><p>Which tests really help?</p></div></shreddit-post>`;
const reply=(text,attrs='parentid="t3_abc123"')=>`<shreddit-comment ${attrs}><span>Private handle</span><div slot="comment"><p>${text}</p></div></shreddit-comment>`;
let browser,page,ctx;
before(async()=>{browser=await chromium.launch({executablePath:process.env.CHROMIUM_PATH,headless:true,args:['--disable-gpu','--disable-background-networking']})});
after(async()=>await browser?.close());
beforeEach(async()=>{ctx=await browser.newContext({offline:true,serviceWorkers:'block'});page=await ctx.newPage()});
afterEach(async()=>await ctx.close());

async function fixture(body,address=search){
  const doc=`<!doctype html><meta charset="utf-8"><style>shreddit-post,shreddit-comment{display:block}</style><main>${body}</main>`;
  await ctx.route('**/*',route=>route.request().url()===address?route.fulfill({status:200,body:doc,contentType:'text/html'}):route.abort());
  await page.goto(address);
  await page.evaluate(()=>{
    const runtime={id:'fixture',onMessage:{addListener:fn=>{window.readReddit=fn}}};
    Object.defineProperty(globalThis,'chrome',{configurable:true,value:{runtime}});
    window.clicks=0;
    document.addEventListener('click',()=>window.clicks++);
    window.receive=(msg,who)=>new Promise(resolve=>{
      const pending=readReddit({type:'circleRedditRead',deadline:Date.now()+4500,...msg},who,resolve);
      if(!pending)resolve({status:'refused'});
    });
  });
  await page.addScriptTag({path:path.join(__dirname,'../../Extension/reddit.js')});
}
function read(cmd={query},sender={id:'fixture'}){return page.evaluate(([cmd,sender])=>receive(cmd,sender),[cmd,sender])}
test('Reddit cards bind the visible question to the right discussion and timestamp',async()=>{
  await fixture(preview('abc123')+preview('abc123')+preview('abc1234','hidden')+
    preview('bad1','locked')+preview('bad2','nsfw')+preview('bad3','is-promoted="true"')+preview('bad4','archived')+
    preview('bad5','removed')+preview('bad6','subreddit-type="private"')+preview('bad7','',new Date(now-49*3600000).toISOString())+
    preview('bad8','',new Date(now+3600000).toISOString())+preview('bad9','','unknown')+
    preview('bada').replaceAll(link('bada'),'https://evil.invalid/r/example/comments/test/')+
    preview('badb').replaceAll(link('badb'),link('badb')+'fakecomment/')+
    preview('badc').replace('Which rules work in practice?','[deleted]')+
    '<aside>'+preview('badd')+'</aside><section aria-hidden="true">'+preview('bade')+'</section>');
  assert.deepEqual(await read(),{status:'ok',reason:'',reddit:[{url,title:'How do you review AI code?',excerpt:'Which rules work in practice?',published:now,comments:12,replies:[]}]});
  assert.equal(await page.evaluate(()=>clicks),0);
});
test('Reddit search handles a hydrated generic wrapper and a separate post card',async()=>{
  await fixture('<div id="hydrating"></div>');
  await page.evaluate(html=>setTimeout(()=>document.querySelector('main').innerHTML=html,120),`
    <div><span><faceplate-timeago ts="${iso}">2h</faceplate-timeago></span><a href="${link('rel123')}" data-testid="post-title">Search result</a></div>
    ${post('nsfw="false"')}`);
  const rows=(await read()).reddit;
  assert.equal(rows.length,2);
  assert.ok(rows.some(x=>x.url.endsWith('/rel123/')&&x.title==='Search result'&&x.comments===-1));
  assert.ok(rows.some(x=>x.url===url&&x.title==='A public question'&&x.comments===10));
});
test('Reddit thread reader samples only visible replies to the requested public question',async()=>{
  await fixture('<article>'+post()+'</article>'+reply('Useful insight')+reply('Nested reply','parentid="t1_child"')+
    reply('Other thread','parentid="t3_other"')+reply('Hidden','hidden')+reply('[deleted]')+
    reply('Useful insight')+reply('Second idea')+'<form><div contenteditable>Unpublished</div></form>',origin+link());
  assert.deepEqual(await read({url}),{status:'ok',reason:'',reddit:[{url,title:'A public question',excerpt:'Which tests really help?',published:now,comments:10,replies:['Useful insight','Second idea']}]});
  assert.equal((await read({url:url.replace('abc123','bad')})).status,'paused');
  assert.equal(await page.evaluate(()=>clicks),0);
});
test('Reddit inspection refuses a locked post and reacts to a visible challenge',async()=>{
  await fixture('<article>'+post('locked')+'</article>',url);
  assert.equal((await read({url})).status,'closed');
  await page.evaluate(()=>document.body.insertAdjacentHTML('beforeend','<dialog open>Log in required</dialog>'));
  assert.equal((await read({url})).status,'error');
});
test('Reddit readers reject foreign messages, route changes and expired or overlapping reads',async()=>{
  await fixture(preview('abc123'));
  assert.equal((await read({query},{id:'wrong'})).status,'refused');
  assert.equal((await read({query},{id:'fixture',tab:{}})).status,'refused');
  assert.equal((await read({type:'execute',query})).status,'refused');
  assert.equal((await read({query:'other'})).status,'paused');
  assert.equal((await read({query,deadline:0})).status,'error');
  const result=await page.evaluate(async query=>{
    const once=()=>receive({query},{id:'fixture'});
    const a=once(),b=once();
    window.dispatchEvent(new Event('pointerdown'));
    return Promise.all([a,b]);
  },query);
  assert.ok(result.every(r=>r.status==='paused'&&!r.reddit.length));
  await page.evaluate(()=>history.replaceState(null,'','/messages/'));
  assert.equal((await read()).status,'paused');
});
test('Reddit limits search to 25 unique visible discussions and six top-level replies',async()=>{
  await fixture(Array.from({length:35},(_,i)=>preview('a'+i)).join(''));
  assert.equal((await read()).reddit.length,25);
  await page.evaluate(({html,url})=>{history.replaceState(null,'',url);document.querySelector('main').innerHTML=html},
    {html:post()+Array.from({length:8},(_,i)=>reply('Insight '+i+' '+ 'ß'.repeat(900))).join(''),url});
  const result=await read({url});
  assert.equal(result.reddit[0].replies.length,6);
  assert.equal(result.reddit[0].replies[0].length,440);
});
test('Reddit subreddit search and title attributes resolve when rendered date arrives late',async()=>{
  const q='subreddit:Quality';
  const route=search.replace('test+coverage','subreddit%3AQuality');
  await fixture(`<article title="Do you use test doubles?">
    <a href="${link()}">10 comments</a><time>recent</time></article>`,route);
  await page.evaluate(iso=>setTimeout(()=>document.querySelector('time').dateTime=iso,360),iso);
  const rows=(await read({query:q})).reddit;
  assert.equal(rows.length,1);
  assert.equal(rows[0].title,'Do you use test doubles?');
});
test('Reddit skips stale thread details even if the old post stays public',async()=>{
  await fixture(post().replace(iso,new Date(now-72*3600000).toISOString()),url);
  assert.equal((await read({url})).status,'closed');
});
