/* Offline LinkedIn feed and profile regressions. Real isolated reader scripts,
 * rendered synthetic pages, no network requests or provider credentials. */
'use strict';
const {test,before,after,beforeEach,afterEach}=require('node:test');
const assert=require('node:assert/strict');
const path=require('node:path');
const {chromium}=require('playwright');
const ext=process.env.BRIDGE_SOURCE||path.join(__dirname,'../../Extension');
const origin='https://www.linkedin.com';
const account=origin+'/in/alex/';
const home=origin+'/feed/';
const person=origin+'/in/jo/';
const post=n=>home+'update/urn:li:activity:'+n+'/';
const byline='<a data-view-name="feed-actor-name" href="/in/jo/">Jo</a>';
const body='<div data-view-name="feed-commentary">Post text.</div>';
const entry=(n,extra='')=>'<article data-urn="urn:li:activity:'+n+'">'+byline+body+extra+'</article>';
let browser,context,page;
before(async()=>{
  browser=await chromium.launch({executablePath:process.env.CHROMIUM_PATH||undefined,headless:true,
    args:['--disable-gpu','--disable-background-networking']});
});
after(async()=>await browser?.close());
beforeEach(async()=>{
  context=await browser.newContext({offline:true,serviceWorkers:'block',viewport:{width:1200,height:800}});
  page=await context.newPage();
});
afterEach(async()=>await context.close());
async function fixture(markup,url=home) {
  const html='<!doctype html><meta charset="utf-8"><style>body{font:14px Arial}article{padding:5px}</style>'+
    '<div class="global-nav__me"><a id="actor" href="/in/alex/">Signed-in profile</a></div>'+markup;
  await context.route('**/*',r=>r.request().url()===url?
    r.fulfill({status:200,contentType:'text/html',body:html}):r.abort());
  await page.goto(url);
  await page.evaluate(()=>{
    const runtime={id:'fixture',onMessage:{addListener:fn=>{window.controller=fn;}},sendMessage:async msg=>{
      if (msg.op==='feedProgress') return {action:'done'};
      throw new Error('Unexpected non-read call '+msg.op);
    }};
    Object.defineProperty(globalThis,'chrome',{configurable:true,value:{runtime}});
    const later=window.setTimeout.bind(window);
    window.setTimeout=(fn,ms,...args)=>later(()=>{window.onWait?.(ms); fn(...args);},1);
  });
  for (const file of ['protocol.js','feed.js','linkedin.js']) await page.addScriptTag({path:path.join(ext,file)});
}
async function run(changes={}) {
  const cmd={id:'c'.repeat(32),installation:'fixture',type:'read',source:'feed',since:0,
    account,url:home,limit:500,feed:{guided:true,deep:false,known:[],lane:'home'},...changes};
  return page.evaluate(cmd=>new Promise(resolve=>{
    cmd.deadline=Date.now()+30000;
    if (!window.controller({op:'run',cmd,managed:true},{id:'fixture'},resolve)) resolve({status:'refused'});
  }),cmd);
}

test('slashless home and modern role=main support semantic bylines, escaped activity links and scoped public proof',async()=>{
  await fixture('<div role="main"><article><header><a href="/in/jo/">Jo</a></header>'+
    '<a href="/feed/update/urn%3Ali%3Aactivity%3A7654312/?trk=something">Permalink</a>'+
    '<span data-view-name="feed-actor-sub-description"><span aria-label="Visible to anyone on or off LinkedIn">1h</span></span>'+
    '<div data-testid="expandable-text-box">A linked update <a href="/posts/other-activity-5544332-what">here</a></div>'+
    '<article data-view-name="feed-comment">'+byline+body+'</article></article>'+
    '<div data-view-name="feed-activity" data-activity-id="6655777">'+byline+
      '<div data-test-id="main-feed-activity-card__commentary">Limited audience <span data-view-name="feed-actor-visibility">Anyone</span></div></div>'+
    '</div>',origin+'/feed?trk=home');
  const result=await run({limit:2});
  assert.equal(result.status,'ok',result.reason);
  assert.deepEqual(result.items.map(o=>[o.author,o.profile,o.url,o.public,o.text]),[
    ['Jo',person,post(7654312),true,'A linked update here'],
    ['Jo',person,post(6655777),false,'Limited audience Anyone']
  ]);
});

test('one activity on two wrappers is kept, with sibling comments omitted and conflicting wrapper IDs rejected',async()=>{
  await fixture('<div role="feed">'+
    '<div data-id="urn:li:activity:1234567"><div role="listitem" data-view-name="feed-full-update"><article>'+
    '<a data-view-name="feed-actor-profile-link" href="/in/jo/" style="display:contents"><span>Jo</span></a>'+
    '<div class="feed-shared-inline-show-more-text">Actual post</div></article>'+
    '<article data-view-name="feed-comment">'+byline+body+'</article></div></div>'+
    '<div data-urn="urn:li:activity:1777222">'+entry(8888888)+'</div>'+
    '<div data-urn="urn:li:activity:9999999"><article>'+byline+body+'</article><article>'+byline+body+'</article></div>'+
    '</div>');
  const r=await run();
  assert.equal(r.status,'ok',r.reason);
  assert.deepEqual(r.items.map(o=>[o.url,o.author,o.text]),[[post(1234567),'Jo','Actual post']]);
});

test('sort tracking query changes on the agent-selected lane preserve the same verified feed',async()=>{
  await fixture('<main><button id="sort">Sort by: Recent</button>'+entry(4444555)+'</main>');
  await page.evaluate(()=>{
    window.onWait=()=>history.replaceState(null,'','/feed?sortBy=recent&trk=alpha');
  });
  const result=await run({feed:{guided:true,deep:true,known:[],lane:'recent'}});
  assert.match(page.url(),/sortBy=recent/);
  assert.equal(result.status,'ok',result.reason);
  assert.equal(result.scan.lane,'recent');
  assert.equal(result.items.length,1);
});

for (const dest of ['/in/jo/','/feed/?openComposer=true','/feed/#different','/feed/update/urn:li:activity:4444555/']) {
  test('navigation outside allowed sort parameters discards the whole read '+dest,async()=>{
    await fixture('<main>'+entry(4444555)+'</main>');
    await page.evaluate(dest=>{window.onWait=()=>history.replaceState(null,'',dest);},dest);
    const r=await run();
    assert.equal(r.status,'error');
    assert.match(r.reason,/Tab changed/);
    assert.deepEqual(r.items,[]);
  });
}

test('an actor remount discards the previous partial pass and restarts only after the same account returns',async()=>{
  await fixture('<main>'+entry(4444555)+'</main>');
  await page.evaluate(next=>{
    const actor=document.getElementById('actor');
    let polls=0;
    window.onWait=ms=>{
      if (!polls++) {actor.hidden=true;document.querySelector('main').innerHTML=next;}
      else if (ms===200) {actor.hidden=false;window.onWait=null;}
    };
  },entry(3333222));
  const result=await run();
  assert.equal(result.status,'ok',result.reason);
  assert.deepEqual(result.items.map(i=>i.url),[post(3333222)]);
});

for (const what of ['lost','signed out','swapped','conflicting']) {
  test('transient account check never releases data if '+what,async()=>{
    await fixture('<main>'+entry(4444555)+'</main>');
    await page.evaluate(what=>{
      const actor=document.getElementById('actor');
      let polls=0;
      window.onWait=ms=>{
        if (!polls++) {actor.hidden=true;return;}
        if (ms!==200 || what==='lost') return;
        actor.hidden=false;
        if (what==='signed out') actor.insertAdjacentHTML('beforebegin','<input type="password">');
        if (what==='swapped') actor.href='/in/other/';
        if (what==='conflicting') actor.insertAdjacentHTML('afterend','<a href="/in/other/">Other</a>');
        window.onWait=null;
      };
    },what);
    const r=await run();
    assert.equal(r.status,'error');
    assert.deepEqual(r.items,[]);
    if (what==='lost') assert.match(r.reason,/feed.li.identity/);
  });
}

test('a user gesture is reported separately from an unsupported layout',async()=>{
  await fixture('<main>'+entry(4444555)+'</main>');
  await page.mouse.click(100,300);
  const r=await run();
  assert.equal(r.status,'paused');
  assert.match(r.reason,/feed.takeover/);
  assert.deepEqual(r.items,[]);
});

test('a later managed feed read clears a stale takeover from an earlier job',async()=>{
  await fixture('<main>'+entry(4444556)+'</main>');
  await page.mouse.click(100,300);
  const first=await run();
  assert.equal(first.status,'paused');
  const second=await run();
  assert.equal(second.status,'ok',second.reason);
  assert.deepEqual(second.items.map(i=>i.url),[post(4444556)]);
});

test('layout diagnostic carries only aggregate counts, never names, text or URLs',async()=>{
  await fixture('<main><article>'+byline+'<div data-view-name="feed-commentary">Sensitive context</div></article>'+
    '<article data-urn="urn:li:activity:5555555"><div data-view-name="feed-commentary">'+byline+'</div></article>'+
    '<article data-urn="urn:li:activity:4444444">'+byline+'</article></main>');
  const r=await run();
  assert.equal(r.status,'error');
  assert.deepEqual(r.items,[]);
  assert.match(r.reason,/^\[feed\.li\.layout\] No verifiable LinkedIn posts\. root=1 cards=3 bylines=2 links=1 posts=0$/);
});

test('managed profile reads remain restricted to the requested byline',async()=>{
  await fixture('<div role="main">'+entry(5555666)+entry(8888111).replace('/in/jo/','/in/other/')+'</div>',person);
  const r=await run({feed:undefined,source:'profile',url:person});
  assert.equal(r.status,'ok',r.reason);
  assert.deepEqual(r.items.map(o=>[o.url,o.profile]),[[post(5555666),person]]);
});

test('display:contents cards accept complete source identifiers and reject malformed or ambiguous values',async()=>{
  await fixture('<main>'+
    '<article style="display:contents" data-entity-urn="urn:li:fsd_update:(urn:li:activity:8211111,FEED_DETAIL)">'+byline+body+'</article>'+
    '<article componentkey="feed-update-urn:li:activity:8211112">'+byline+body+'</article>'+
    '<article data-urn="urn:li:fsd_update:(urn:li:activity:8211113">'+byline+body+'</article>'+
    '<article data-urn="urn:li:share:8211114">'+byline+body+'</article>'+
    '<article data-urn="urn:li:activity:8211115">'+byline+body+'<a href="/in/other/" data-view-name="feed-actor">Other</a></article>'+
    '<article data-urn="urn:li:activity:8211116">'+byline+body+'<a href="/feed/update/urn%3Ali%3Aactivity%3A8211117/">Other</a></article>'+
    '</main>');
  const r=await run();
  assert.equal(r.status,'ok',r.reason);
  assert.deepEqual(r.items.map(i=>i.url),[post(8211111),post(8211112)]);
});

test('a profile link embedded within a new feed card never proves the reader identity',async()=>{
  await fixture('<main><div data-view-name="feed-activity" data-activity-id="7155555">'+byline+body+
    '<a aria-label="View my profile" href="/in/alex/">Self</a></div></main>');
  await page.evaluate(()=>document.getElementById('actor').remove());
  const r=await run();
  assert.equal(r.status,'error');
  assert.match(r.reason,/feed.li.identity/);
  assert.deepEqual(r.items,[]);
});

test('opaque LinkedIn feed rows stay read-only and refuse competing authors',async()=>{
  const row=(next='/in/jo/',extra='')=>'<div role="listitem" componentkey="opaque-feed-key">'+
    '<a href="/in/jo/">Jo Profile</a><a href="'+next+'">Jo</a>'+
    '<div data-testid="expandable-text-box">My visible example.</div>'+extra+'</div>';
  await fixture('<main>'+row()+row('/in/other/')+row('/in/jo/','<article>Nested</article>')+'</main>');
  const r=await run();
  assert.equal(r.status,'ok',r.reason);
  assert.equal(r.scan.partial,true);
  assert.deepEqual(r.items,[]);
  assert.equal(r.previews.length,1);
  assert.equal(r.previews[0].profile,person);
  assert.equal(r.previews[0].text,'My visible example.');
  assert.ok(!('url' in r.previews[0]));
  assert.match(r.reason,/reading only/);
});

for(const lane of ['relevant','recent'])test('SDUI feed view · '+lane,async()=>{
  await fixture('<main><button aria-label="Select feed view: Most '+lane+' first">Most '+lane+' first</button>'+entry(111222333)+'</main>');
  const r=await run({feed:{guided:true,deep:true,known:[],lane}});
  assert.equal(r.status,'ok',r.reason);
  assert.equal(r.scan.lane,lane);
});

async function opaquePreview(mode='good'){
  const nested=mode.startsWith('shadow') || mode==='modern-live-duplicate-author' || mode==='modern-live-view-profile' || mode==='modern-live-degree';
  const modern=mode==='modern'||mode==='modern-live'||mode==='modern-live-more'||mode==='modern-live-duplicate-author'||mode==='modern-live-view-profile'||mode==='modern-live-degree'||mode==='modern-role-wrapper'||mode==='current-card-liker'||mode==='modern-role-liker'||mode==='modern-outer-role';
  const copy='This is the visible post, with enough text to identify it.';
  const link='/feed/update/urn:li:activity:76543001/?trk=test';
  const trigger='<button id="menu" aria-label="Open control menu for post by '+(mode==='modern-live-degree'?'Jo · 1st degree connection':'Jo')+'" aria-expanded="false">More options</button>';
  const global=modern?'':'<span aria-label="Visibility: '+(mode==='private'?'Connections':'Global')+'">◎</span>';
  const row=mode==='current-card'?'<div class="feed-shared-update-v2"><a class="update-components-actor__container-link" href="/in/jo/">Jo</a>':
    mode==='current-card-liker'?'<div class="feed-shared-update-v2"><a href="/in/other/">Other</a><a href="/in/jo/">Jo</a>':
    mode==='modern-role-liker'?'<div componentkey="opaque" role="listitem"><a href="/in/other/">Other</a><a href="/in/jo/">Jo</a>':
    mode==='modern-outer-role'?'<div role="listitem"><a href="/in/other/">Other</a><a href="/in/jo/">Jo</a>':
    mode==='current-card-wrapper'?'<article><div class="feed-shared-update-v2"><a class="update-components-actor__container-link" href="/in/jo/">Jo</a>':
    mode==='modern-role-wrapper'?'<article><div componentkey="opaque" role="listitem">':'<div componentkey="opaque" role="listitem">';
  await fixture('<main>'+(modern?'<div data-testid="mainFeed">':'')+row+
    '<a href="/in/jo/">Jo</a><a href="/in/jo/">Jo</a><span>3m •</span>'+global+trigger+
    '<div data-testid="expandable-text-box">'+copy+(nested?'<button>…more</button>':mode==='modern-live-more'?'<span>… more</span>':'')+'</div></div>'+
    (mode==='current-card-wrapper'||mode==='modern-role-wrapper'?'</article>':'')+(modern?'</div>':'')+'</main>');
  const embedLabel=mode==='modern-live-view-profile'?'View profile for Jo':'Jo';
  const header='<a href="/in/jo/">'+embedLabel+'</a><a href="/in/'+(mode==='wrong-author'?'other':'jo')+'/">'+embedLabel+'</a>';
  const body='<p>'+(mode==='wrong-text'?'Unrelated update':copy)+'</p>';
  const repeatedAuthor=mode==='modern-live-duplicate-author'?'<a href="/in/jo/">Jo</a>':'';
  const actions='<div><a href="'+link+'">Like</a><a href="'+(mode==='conflict'?link.replace('76543001','76543002'):link)+'">Comment</a></div>';
  const direct=link.replace('/?','?');
  const redirect='/signup/cold-join?session_redirect='+encodeURIComponent(origin+direct);
  const comment=['shadow-conflict','shadow-zero-conflict'].includes(mode)?redirect.replace('76543001','76543999'):
    mode==='shadow-external'?'https://example.com'+redirect:
    mode==='shadow-double'?redirect+'&amp;session_redirect='+encodeURIComponent(direct):redirect;
  const counts=mode.startsWith('shadow-zero')?'':['modern-live','modern-live-more','modern-live-duplicate-author'].includes(mode)?
    '<div class="main-feed-activity-embed-card"><a href="'+direct+'">3</a></div>':
    '<span data-test-id="social-counts"><a href="'+direct+'">3</a></span>';
  const card='<article>'+header+'<p class="attributed-text-segment-list__content">'+copy+
    (mode==='shadow-prefix'?' Opposite conclusion.':'')+
    (mode==='shadow-authored'?counts:'')+'</p>'+repeatedAuthor+(mode==='shadow-authored'?'':counts)+
    '<div class="social-action-bar"><a href="'+redirect+'">Like</a><a href="'+comment+'">Comment</a></div></article>';
  await context.route('**/embed/feed/update/**',r=>r.fulfill({status:200,contentType:'text/html',
    body:nested?card:header+body+(mode==='spoof'?'<blockquote>'+actions+'</blockquote>':actions)}));
  await page.evaluate(mode=>{
    const button=document.querySelector('#menu');
    const urn='urn:li:share:87654321';
    window.opened=[];
    button.onclick=()=>{
      const open=button.getAttribute('aria-expanded')==='true';
      button.setAttribute('aria-expanded',String(!open));
      if(open){document.querySelector('#opened')?.remove();return;}
      window.opened.push('menu');
      const menu=document.createElement('div');
      menu.setAttribute('role','menu');menu.id='opened';
      menu.innerHTML=(mode==='handler-menu' ? '<div role="menuitem">Embed this post</div>' :
        '<a href="/preload-embed-modal/?targetUrn='+encodeURIComponent(urn)+'" role="menuitem">Embed this post</a>')+
        '<button role="menuitem">Copy link to post</button>';
      if(mode.startsWith('shadow')){
        menu.firstChild.href=menu.firstChild.href.replace('preload-embed','preload/embed');
        button.disabled=true;
        let waits=0;
        window.onWait=()=>{if(++waits===3)button.disabled=false;};
      }
      if(mode==='foreign')menu.firstChild.href='https://example.com/preload-embed-modal/?targetUrn='+urn;
      menu.querySelector('button').onclick=()=>window.opened.push('copy');
      menu.firstChild.onclick=e=>{
        e.preventDefault();menu.remove();button.setAttribute('aria-expanded','false');
        window.opened.push('preview');
        const modal=document.createElement('div');
        modal.setAttribute('role','dialog');
        const radioControls=mode==='shadow-full-radio'?
          '<label><input id="embed-include-less-post" name="post-expander" type="radio" checked>Embed with less text</label>'+
          '<label><input id="embed-include-long-post" name="post-expander" type="radio">Embed full post</label>'+
          '<label><input id="message-mode" name="message-mode" type="radio">Send message</label>':'';
        modal.innerHTML='<h2>Embed this post</h2>'+radioControls+'<button aria-label="Dismiss">Dismiss</button>'+
         '<iframe src="/embed/feed/update/'+(mode==='wrong-frame'?'urn:li:share:76543001':urn)+'?collapsed=1"></iframe>';
        if(mode==='shadow-full-radio'){
          modal.querySelector('#embed-include-long-post').onclick=()=>{
            modal.querySelector('#embed-include-less-post').checked=false;
            modal.querySelector('#embed-include-long-post').checked=true;
            modal.querySelector('iframe').src='/embed/feed/update/'+urn;
          };
        }
        modal.querySelector('button').onclick=()=>{window.opened.push('dismiss');modal.remove();};
        if(mode.startsWith('shadow')){
          const host=document.createElement('div');
          host.style.cssText='width:400px;display:block';
          document.body.append(host);
          host.attachShadow({mode:'open'}).append(modal);
        }else document.body.append(modal);
        if(mode==='recycled')button.parentNode.setAttribute('componentkey','other');
        if(mode==='swapped')document.querySelector('#actor').href='/in/other/';
      };
      document.body.append(menu);
      if(mode==='ambiguous')document.body.append(menu.cloneNode(true));
    };
  },mode);
  return run();
}
test('Public embed binds the activity, author, text and rounded age without copying or using the share ID',async()=>{
  const r=await opaquePreview();
  assert.equal(r.status,'ok',r.reason);
  assert.deepEqual(await page.evaluate(()=>window.opened),['menu','preview','dismiss']);
  assert.equal(r.items.length,1);
  assert.equal(r.items[0].url,post(76543001));
  assert.equal(r.items[0].public,true);
  assert.equal(r.items[0].profile,person);
  assert.ok(Math.abs(Date.now()-Date.parse(r.items[0].date)-240000)<5000);
  assert.equal(r.previews,undefined);
});
test('Current LinkedIn SDUI mainFeed rows use embed proof when visibility metadata is absent',async()=>{
  const r=await opaquePreview('modern');
  assert.equal(r.status,'ok',r.reason);
  assert.deepEqual(await page.evaluate(()=>window.opened),['menu','preview','dismiss']);
  assert.deepEqual(r.items.map(i=>i.url),[post(76543001)]);
  assert.equal(r.items[0].public,true);
});
test('Current LinkedIn embeds accept activity counts without the legacy social test id',async()=>{
  const r=await opaquePreview('modern-live');
  assert.equal(r.status,'ok',r.reason);
  assert.deepEqual(await page.evaluate(()=>window.opened),['menu','preview','dismiss']);
  assert.deepEqual(r.items.map(i=>i.url),[post(76543001)]);
  assert.equal(r.items[0].public,true);
});
test('Current LinkedIn handler-backed embed menuitems bind the iframe activity',async()=>{
  const r=await opaquePreview('handler-menu');
  assert.equal(r.status,'ok',r.reason);
  assert.deepEqual(await page.evaluate(()=>window.opened),['menu','preview','dismiss']);
  assert.deepEqual(r.items.map(i=>i.url),[post(76543001)]);
  assert.equal(r.items[0].public,true);
});
test('Current LinkedIn excerpts may append an ellipsis more label',async()=>{
  const r=await opaquePreview('modern-live-more');
  assert.equal(r.status,'ok',r.reason);
  assert.deepEqual(await page.evaluate(()=>window.opened),['menu','preview','dismiss']);
  assert.deepEqual(r.items.map(i=>i.url),[post(76543001)]);
  assert.equal(r.items[0].public,true);
});
test('Current LinkedIn embeds may repeat the actor link after the body',async()=>{
  const r=await opaquePreview('modern-live-duplicate-author');
  assert.equal(r.status,'ok',r.reason);
  assert.deepEqual(await page.evaluate(()=>window.opened),['menu','preview','dismiss']);
  assert.deepEqual(r.items.map(i=>i.url),[post(76543001)]);
  assert.equal(r.items[0].public,true);
});
test('Current LinkedIn embeds normalize the fixed view-profile author label',async()=>{
  const r=await opaquePreview('modern-live-view-profile');
  assert.equal(r.status,'ok',r.reason);
  assert.deepEqual(await page.evaluate(()=>window.opened),['menu','preview','dismiss']);
  assert.deepEqual(r.items.map(i=>i.url),[post(76543001)]);
  assert.equal(r.items[0].public,true);
});
test('Current LinkedIn embeds ignore the relationship badge in the feed author label',async()=>{
  const r=await opaquePreview('modern-live-degree');
  assert.equal(r.status,'ok',r.reason);
  assert.deepEqual(await page.evaluate(()=>window.opened),['menu','preview','dismiss']);
  assert.deepEqual(r.items.map(i=>i.url),[post(76543001)]);
  assert.equal(r.items[0].public,true);
});
test('Current feed-shared update cards use the same public embed proof',async()=>{
  const r=await opaquePreview('current-card');
  assert.equal(r.status,'ok',r.reason);
  assert.deepEqual(await page.evaluate(()=>window.opened),['menu','preview','dismiss']);
  assert.deepEqual(r.items.map(i=>i.url),[post(76543001)]);
  assert.equal(r.items[0].public,true);
});
test('Current feed-shared update cards nested in an article use the same public embed proof',async()=>{
  const r=await opaquePreview('current-card-wrapper');
  assert.equal(r.status,'ok',r.reason);
  assert.deepEqual(await page.evaluate(()=>window.opened),['menu','preview','dismiss']);
  assert.deepEqual(r.items.map(i=>i.url),[post(76543001)]);
  assert.equal(r.items[0].public,true);
});
test('Current feed cards ignore a separate liked-by profile when binding the actor',async()=>{
  const r=await opaquePreview('current-card-liker');
  assert.equal(r.status,'ok',r.reason);
  assert.deepEqual(await page.evaluate(()=>window.opened),['menu','preview','dismiss']);
  assert.deepEqual(r.items.map(i=>i.url),[post(76543001)]);
});
test('Current SDUI role rows ignore a separate liked-by profile when binding the actor',async()=>{
  const r=await opaquePreview('modern-role-liker');
  assert.equal(r.status,'ok',r.reason);
  assert.deepEqual(await page.evaluate(()=>window.opened),['menu','preview','dismiss']);
  assert.deepEqual(r.items.map(i=>i.url),[post(76543001)]);
});
test('Current SDUI outer role rows without a component key use the public embed proof',async()=>{
  const r=await opaquePreview('modern-outer-role');
  assert.equal(r.status,'ok',r.reason);
  assert.deepEqual(await page.evaluate(()=>window.opened),['menu','preview','dismiss']);
  assert.deepEqual(r.items.map(i=>i.url),[post(76543001)]);
  assert.equal(r.items[0].public,true);
});
test('Current SDUI rows nested in a generic article use the same public embed proof',async()=>{
  const rerun=await opaquePreview('modern-role-wrapper');
  assert.equal(rerun.status,'ok',rerun.reason);
  assert.deepEqual(await page.evaluate(()=>window.opened),['menu','preview','dismiss']);
  assert.deepEqual(rerun.items.map(i=>i.url),[post(76543001)]);
  assert.equal(rerun.items[0].public,true);
});
test('LinkedIn shadow preview matches the two redirect targets to a direct link after a temporary disable',async()=>{
  const r=await opaquePreview('shadow');
  assert.deepEqual(await page.evaluate(()=>window.opened),['menu','preview','dismiss']);
  assert.deepEqual(r.items.map(i=>i.url),[post(76543001)]);
  assert.equal(r.previews,undefined);
});
test('LinkedIn selects the full-post radio when the dialog also has a messaging radio',async()=>{
  const r=await opaquePreview('shadow-full-radio');
  assert.equal(r.status,'ok',r.reason);
  assert.deepEqual(await page.evaluate(()=>window.opened),['menu','preview','dismiss']);
  assert.deepEqual(r.items.map(i=>i.url),[post(76543001)]);
});
for(const mode of ['wrong-author','wrong-text','wrong-frame','conflict','spoof','recycled','swapped','private','foreign','ambiguous',
  'shadow-conflict','shadow-zero-conflict','shadow-prefix','shadow-external','shadow-authored','shadow-double']){
  test('Embed reader rejects '+mode,async()=>{
    const r=await opaquePreview(mode);
    const opened=await page.evaluate(()=>window.opened);
    assert.deepEqual(r.items||[],[]);
    assert.ok(!opened.includes('copy'));
    if(mode.startsWith('shadow'))assert.deepEqual(opened,['menu','preview','dismiss']);
    if(['private','ambiguous','foreign'].includes(mode))assert.ok(!opened.includes('preview'));
    if(mode==='swapped'){assert.match(r.reason,/account changed/i);assert.ok(!opened.includes('dismiss'));}
    else assert.equal(r.previews?.length,1,r.reason);
  });
}


test('LinkedIn counts unlinked rows separately and requires twelve independent links for a quick window',async()=>{
  const excerpt='<div role="listitem" componentkey="opaque"><a href="/in/jo/">Jo</a><a href="/in/jo/">Jo</a>'+
    '<div data-testid="expandable-text-box">Unlinked copy.</div></div>';
  await fixture('<main>'+excerpt+Array.from({length:18},(_,i)=>entry(111222333+i)).join('')+'</main>');
  const r=await run();
  assert.equal(r.status,'ok',r.reason);
  assert.equal(r.scan.stop,'post window reached');
  assert.equal(r.scan.partial,false);
  assert.equal(r.scan.unlinked,1);
  assert.equal(r.previews.length,1);
  assert.equal(r.scan.seen,r.items.length);
  assert.ok(r.scan.seen>=12);
});

test('LinkedIn continues with distinct posts and does not add repeated links twice',async()=>{
  const prior=Array.from({length:16},(_,i)=>post(111222333+i));
  const feed={guided:true,deep:true,known:prior,lane:'recent',resume:true,resumeSeen:16,prior};
  await fixture('<main><button aria-label="Select feed view: Most recent first">Most recent first</button>'+
    Array.from({length:11},(_,i)=>entry(111222346+i)).join('')+'</main>');
  const r=await run({feed});
  assert.equal(r.scan.stop,'continued window reached',r.reason);
  assert.equal(r.scan.seen,11);
  assert.equal(r.scan.partial,false);
  assert.equal(new Set([...prior,...r.items.map(o=>o.url)]).size,24);
  for(const links of [[...prior,prior[0]],[post(444555999)],[]]){
    assert.equal(await page.evaluate(f=>CircleBridge.resumeOK(f),{...feed,prior:links}),false);
  }
});
test('Public post with no counters requires two matching controls and exact author and copy',async()=>{
 const r=await opaquePreview('shadow-zero');
 assert.deepEqual(r.items.map(i=>i.url),[post(76543001)]);
 assert.equal(r.previews,undefined);
 assert.deepEqual(await page.evaluate(()=>window.opened),['menu','preview','dismiss']);
});
test('Reads only unambiguous update URNs and mixed-encoded permalinks on the card',async()=>{
 await fixture('<main><article data-update-entity-urn="urn:li:activity:76543001">'+byline+body+'</article>'+
  '<article data-update-urn="urn:li:activity:76543002" data-urn="urn:li:activity:76543099">'+byline+body+'</article>'+
  '<article>'+byline+'<a href="/feed/update/urn%3Ali:activity%3A76543003/">2h</a>'+body+'</article></main>');
 const r=await run();
 assert.deepEqual(r.items.map(i=>i.url),[post(76543001),post(76543003)]);
});

test('LinkedIn analytics links and virtualized update ids bind the exact activity',async()=>{
 await fixture('<main><article>'+byline+
  '<a href="/analytics/post-summary/urn:li:activity:76543101/">Analytics</a>'+body+'</article>'+ 
  '<article data-update-id="76543102">'+byline+body+'</article>'+ 
  '<article data-post-id="76543103" data-entity-urn="urn:li:fsd_update:(urn:li:activity:76543103,FEED_DETAIL)">'+byline+body+'</article></main>');
 const r=await run();
 assert.equal(r.status,'ok',r.reason);
 assert.deepEqual(r.items.map(i=>i.url),[post(76543101),post(76543102),post(76543103)]);
});
