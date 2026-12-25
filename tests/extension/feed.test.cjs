/* Synthetic offline Chrome fixture for managed-feed scans on both platforms. */
'use strict';
const {test,before,after,beforeEach,afterEach} = require('node:test');
const assert = require('node:assert/strict');
const path = require('node:path');
const {chromium} = require('playwright');
const ext = path.join(__dirname,'../../Extension');
const x='https://x.com', li='https://www.linkedin.com';
const url={linkedin:li+'/feed/',x:x+'/home'};
const account={linkedin:li+'/in/alex/',x:x+'/alex'};
const actor={
  linkedin:'<div class="global-nav__me"><a id="actor" href="/in/alex/">Signed-in profile</a></div>',
  x:'<a id="actor" data-testid="AppTabBar_Profile_Link" href="/Alex">Profile</a>'
};
const linked=(id,extra='',body='Notes from the field.')=>'<article data-urn="urn:li:activity:'+id+'">'+
  '<a class="update-components-actor__meta-link" href="/in/jamie/">Jamie</a>'+
  '<div class="feed-shared-text">'+body+'</div>'+extra+'</article>';
const tweet=(id,extra='',body='Testing.')=>'<article data-testid="tweet">'+
  '<div data-testid="User-Name"><a href="/Jamie">Jamie</a><a href="/jamie">@Jamie</a></div>'+
  '<a href="/Jamie/status/'+id+'"><time datetime="'+new Date().toISOString()+'">today</time></a>'+
  (body ? '<div data-testid="tweetText">'+body+'</div>' : '')+extra+'</article>';
const status=id=>x+'/jamie/status/'+id;
let browser,context,page,site;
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
async function fixture(provider,body) {
  site=provider;
  const html='<!doctype html><meta charset="utf-8"><style>body{font:14px Arial}article{padding:5px}img{width:64px;height:64px}</style>'+
    actor[site]+'<main><div data-testid="primaryColumn">'+body+'</div></main>';
  await context.route('**/*',r=>r.request().url()===url[site]?
    r.fulfill({status:200,contentType:'text/html',body:html}):r.abort());
  await page.goto(url[site]);
  await page.evaluate(()=>{
    window.sent=[];
    window.workerFrame=document.createElement('canvas').toDataURL('image/jpeg');
    const runtime={id:'fixture',onMessage:{addListener:fn=>{window.controller=fn;}},sendMessage:async msg=>{
      window.sent.push(msg);
      if (msg.op==='feedProgress') return window.continueFeed ? window.continueFeed(msg) : {action:'done'};
      if (msg.op==='feedFrame') return {frame:window.workerFrame};
      throw new Error('Unexpected non-read call');
    }};
    Object.defineProperty(globalThis,'chrome',{configurable:true,value:{runtime}});
    // Keep retries and lazy-load windows deterministic, without real sleeps.
    const later=window.setTimeout.bind(window);
    window.setTimeout=(fn,ms,...args)=>later(()=>{window.onWait?.(ms); fn(...args);},1);
  });
  for (const file of ['protocol.js','feed.js','navigator.js',site+'.js']) await page.addScriptTag({path:path.join(ext,file)});
}
async function run(limit=500,feed={},lifetime=30000) {
  const cmd={id:'c'.repeat(32),installation:'fixture',type:'read',source:'feed',since:0,
    account:account[site],url:url[site],limit,feed:{guided:true,deep:true,known:[],lane:'home',...feed}};
  return page.evaluate(({cmd,lifetime})=>new Promise(resolve=>{
    cmd.approved=Date.now()-1; cmd.deadline=Date.now()+lifetime;
    if (!window.controller({op:'run',cmd,managed:true},{id:'fixture'},resolve)) resolve({status:'refused'});
  }),{cmd,lifetime});
}

test('X reads the agent-selected feed, expands only the safe inline control and samples links, counts, reshares and all visible images',async()=>{
  await fixture('x','<div role="tablist"><a role="tab" href="/home" aria-selected="false">For you</a>'+
    '<a role="tab" id="following" href="/home" aria-selected="true">Following</a></div>'+
    '<button id="banner">Show 5 posts</button>'+tweet(101,
      '<a href="/lee" data-testid="socialContext">Lee reposted</a>'+
      '<div data-testid="tweetPhoto"><img src="https://pbs.twimg.com/media/A.jpg" alt="A new chart"><img src="https://pbs.twimg.com/media/B.png" alt="A diagram"></div>'+
      '<button data-testid="like" aria-label="1,200 Likes. Like">1.2K</button><button data-testid="reply" aria-label="2 Replies. Reply">2</button>'+
      '<button data-testid="retweet" aria-label="7 Reposts. Repost">7</button><a href="/jamie/status/101/analytics" aria-label="20,000 Views.">20K</a>'+
      '<button id="bad">Show 5 posts</button><button id="more" data-testid="tweet-text-show-more-link">Show more</button>'+
      '<div data-testid="quoteTweet"><div data-testid="tweetText"><a href="https://wrong.org/story">No</a></div></div>',
      'Read <a href="https://t.co/a" title="https://techcrunch.com/story">this</a>. <a href="/joe">@joe</a>'));
  await page.evaluate(()=>{
    window.hit=[];
    document.querySelector('#following').onclick=e=>{
      e.preventDefault();
      document.querySelector('[aria-selected="true"]').setAttribute('aria-selected','false');
      e.currentTarget.setAttribute('aria-selected','true'); hit.push('following');
    };
    for (const el of document.querySelectorAll('button')) el.onclick=()=>hit.push(el.id||'bad');
  });
  const result=await run(1,{lane:'following'});
  assert.equal(result.status,'ok',result.reason);
  assert.equal(result.scan.lane,'following');
  assert.deepEqual(await page.evaluate(()=>hit),['more']);
  assert.deepEqual(result.items[0].extra,{
    likes:1200,comments:2,shares:7,views:20000,links:['https://techcrunch.com/story'],
    images:['https://pbs.twimg.com/media/A.jpg','https://pbs.twimg.com/media/B.png'],caption:'A new chart\nA diagram',
    media:'carousel',discussants:[{name:'Lee',profile:x+'/lee'}]
  });
  assert.equal(result.items[0].comments,undefined);
});

test('LinkedIn reads the selected recent sort, accepts modern cards and keeps nested comments and reshare text separate',async()=>{
  await fixture('linkedin','<button id="sort">Sort by: Recent</button><div role="menu" hidden><button role="menuitem">Recent</button></div>'+
    '<article data-view-name="feed-full-update"><a data-view-name="feed-actor" href="/in/lee/">Lee</a>'+
    '<a href="/feed/update/urn:li:activity:7654321/">Yesterday</a>'+
    '<div data-view-name="feed-commentary">Story <a href="/redir/redirect?url=https%3A%2F%2Fventurebeat.com%2Fstory">Article</a>'+
    '<a href="https://example.org/a?token=hidden">Skip</a><a href="https://example.org:9000/private">Skip</a></div>'+
    '<div class="update-components-article"><img src="https://media.licdn.com/abc.jpg?e=2&amp;v=1&amp;t=1" alt="Chart"></div>'+
    '<span class="social-details-social-counts__reactions-count">238</span>'+
    '<div class="social-details-social-counts"><button>6 comments</button><button>2 reposts</button></div>'+
    '<div class="comments-comment-item"><a class="comments-post-meta__profile-link" href="/in/mia/">Mia</a>'+
    '<time datetime="2020-01-01T10:00:00Z">wrong date</time><div class="feed-shared-text">Other opinion</div></div></article>');
  await page.evaluate(()=>{
    const button=document.querySelector('#sort'),menu=document.querySelector('[role=menu]');
    button.onclick=()=>menu.hidden=false;
    menu.onclick=()=>{button.innerText='Sort by: Recent'; menu.hidden=true;};
  });
  const result=await run(1,{lane:'recent'});
  assert.equal(result.status,'ok',result.reason);
  assert.equal(result.scan.lane,'recent');
  assert.equal(result.items[0].date,'');
  assert.equal(result.items[0].author,'Lee');
  assert.deepEqual(result.items[0].extra,{media:'article',likes:238,comments:6,shares:2,
    images:['https://media.licdn.com/abc.jpg?e=2&v=1&t=1'],caption:'Chart',
    links:['https://venturebeat.com/story'],discussants:[{name:'Mia',profile:li+'/in/mia/'}]});
});

for(const provider of ['x','linkedin']){
  test(provider+' reader reports an unavailable view without clicking a tab, sort, or refresh',async()=>{
    const controls=provider==='x' ? '<button role="tab" aria-selected="true">For you</button>'+
      '<button role="tab" aria-selected="false">Following</button>'+tweet(101) :
      '<button>Sort by: Top</button><div role="menu"><button role="menuitem">Recent</button></div>'+linked(5544332);
    await fixture(provider,'<button>Show 5 posts</button>'+controls);
    await page.evaluate(()=>{window.clicks=0;document.onclick=e=>{clicks++;e.preventDefault();};});
    const result=await run(1,{lane:provider==='x'?'following':'recent'});
    assert.equal(result.status,'ok',result.reason);
    assert.equal(result.scan.lane,provider==='x'?'forYou':'relevant');
    assert.match(result.scan.stop,/lane fallback/);
    assert.equal(result.scan.partial,true);
    assert.equal(await page.evaluate(()=>clicks),0);
  });
}
test('A managed reader cannot start without the agent’s scan decision',async()=>{
  await fixture('x',tweet(101));
  const result=await run(1,{guided:false});
  assert.equal(result.status,'error');
  assert.equal(result.items.length,0);
  assert.match(result.reason,/navigation agent/);
  assert.deepEqual(await page.evaluate(()=>sent),[]);
});

test('Nested LinkedIn panel starts at top and tolerates a delayed lazy loader and repeated IDs',async()=>{
  await fixture('linkedin','<div id="panel" style="height:300px;overflow:auto"><style>article{height:240px}</style>'+
    linked(1234567)+linked(2345678)+linked(3456789)+'</div>');
  await page.evaluate(next=>{
    const panel=document.querySelector('#panel');
    panel.scrollTop=500;
    let polls=0;
    window.continueFeed=()=>({action:'wait'});
    window.onWait=()=>{
      if (panel.scrollTop+panel.clientHeight>=panel.scrollHeight && ++polls===5) panel.insertAdjacentHTML('beforeend',next);
    };
  },linked(3456789)+linked(4567890));
  const result=await run(4,{known:[li+'/feed/update/urn:li:activity:1234567/']});
  assert.equal(result.status,'ok',result.reason);
  assert.deepEqual(result.items.map(it=>it.id.split(':').at(-1)),['1234567/','2345678/','3456789/','4567890/']);
  assert.equal(result.scan.known,1);
  assert.ok(result.scan.batches>=6);
  assert.equal(result.scan.stop,'item limit');
  assert.equal(result.scan.partial,true);
});

test('X stops on sustained overlap but does not miss a fresh post after isolated known entries',async()=>{
  const ids=Array.from({length:80},(_,i)=>200+i);
  await fixture('x','<button role="tab" aria-selected="true">Following</button><style>article{height:180px}</style>'+ids.map(id=>tweet(id)).join(''));
  const r=await run(500,{lane:'following',known:ids.filter(i=>i!==216).map(status)});
  assert.equal(r.status,'ok',r.reason);
  assert.equal(r.scan.stop,'known or older posts');
  assert.ok(r.scan.seen>=41 && r.scan.seen<80);
  assert.equal(r.scan.known,r.scan.seen-1);
  assert.ok(r.items.some(i=>i.id===status(216)));
});

test('Stalled feeds report partial coverage and fallback without interacting with unsafe controls',async()=>{
  await fixture('x','<a role="tab" href="/compose/post">Following</a><form><button>Show 5 posts</button></form>'+
    tweet(111,'<a data-testid="tweet-text-show-more-link" href="/compose/post">Show more</a>'));
  await page.evaluate(()=>{window.clicks=0;document.onclick=e=>{clicks++;e.preventDefault();};});
  const result=await run(500,{lane:'following',deep:false});
  assert.equal(result.status,'ok',result.reason);
  assert.equal(result.scan.lane,'home');
  assert.match(result.scan.stop,/lane fallback.*agent finished/);
  const [request]=await page.evaluate(()=>sent);
  assert.equal(request.op,'feedProgress');
  assert.equal(request.stalled,3);
  assert.equal(result.scan.partial,true);
  assert.equal(await page.evaluate(()=>clicks),0);
});

test('Visible video supports rendered captions, poster and validated cropped JPEG from worker',async()=>{
  await fixture('x',tweet(102,'<video poster="https://pbs.twimg.com/media/cover.jpg"></video><div data-testid="videoCaption">A question about AI.</div>'));
  await page.evaluate(()=>{
    const video=document.querySelector('video');
    Object.defineProperties(video,{readyState:{value:3},videoWidth:{value:640},videoHeight:{value:320}});
    HTMLCanvasElement.prototype.toDataURL=()=>{throw new Error('tainted');};
  });
  const result=await run(1);
  assert.equal(result.status,'ok',result.reason);
  assert.deepEqual(result.items[0].extra,{media:'video',images:['https://pbs.twimg.com/media/cover.jpg'],
    caption:'A question about AI.',frames:[await page.evaluate(()=>workerFrame)]});
  const messages=await page.evaluate(()=>sent);
  assert.equal(messages.length,1);
  assert.equal(messages[0].op,'feedFrame');
  assert.equal(messages[0].box.viewportWidth,1200);
});

test('Time budget preserves a partial sample, identity changes discard it',async()=>{
  await fixture('x',tweet(112));
  await page.evaluate(()=>{
    const now=Date.now;
    window.onWait=()=>{Date.now=()=>now()+28000;};
  });
  const result=await run();
  assert.equal(result.scan.stop,'time limit');
  assert.equal(result.items.length,1);
  await page.evaluate(()=>{
    window.onWait=()=>{document.querySelector('#actor').href='/another';};
  });
  const lost=await run();
  assert.equal(lost.status,'error');
  assert.equal(lost.items.length,0);
});

test('Image-only posts retain their visible media description without turning it into authored prose',async()=>{
  await fixture('x',tweet(113,'<div data-testid="tweetPhoto"><img src="https://pbs.twimg.com/media/A.jpg" alt="The budget graph"></div>',''));
  const r=await run(1);
  assert.equal(r.status,'ok',r.reason);
  assert.equal(r.items[0].text,'[Image attachment]');
  assert.equal(r.items[0].extra.caption,'The budget graph');
  assert.equal(r.items[0].extra.media,'image');
});

test('Do not ask the worker to capture an obstructed video rectangle',async()=>{
  await fixture('linkedin',linked(9876543,'<div style="position:relative"><video></video><span style="position:absolute;inset:0">Overlay</span></div>'));
  await page.evaluate(()=>{
    const video=document.querySelector('video');
    Object.defineProperties(video,{readyState:{value:3},videoWidth:{value:640},videoHeight:{value:320}});
    HTMLCanvasElement.prototype.toDataURL=()=>{throw new Error('tainted');};
  });
  const result=await run(1);
  assert.equal(result.status,'ok',result.reason);
  assert.equal(result.items[0].extra.media,'video');
  assert.equal(result.items[0].extra.frames,undefined);
  assert.deepEqual(await page.evaluate(()=>sent),[]);
});

test('A provider resetting its selected lane stops the scan without mixing timelines',async()=>{
  await fixture('x','<button role="tab" aria-selected="true">For you</button><button role="tab" aria-selected="false">Following</button>'+tweet(113));
  await page.evaluate(next=>{
    window.onWait=()=>{
      const [old,now]=document.querySelectorAll('button');
      old.setAttribute('aria-selected','false'); now.setAttribute('aria-selected','true');
      document.querySelector('article').outerHTML=next;
    };
  },tweet(114));
  const result=await run(500,{lane:'forYou'});
  assert.equal(result.status,'ok',result.reason);
  assert.equal(result.scan.stop,'lane changed');
  assert.equal(result.scan.partial,true);
  assert.deepEqual(result.items.map(it=>it.id),[status(113)]);
});

test('Frame budget runs out before the feed budget, preserving later text',async()=>{
  const videos=Array.from({length:24},(_,i)=>tweet(300+i,'<video width="140" height="100"></video>'));
  await fixture('x',videos.join('')+tweet(400));
  await page.evaluate(()=>{
    for (const video of document.querySelectorAll('video')) {
      Object.defineProperties(video,{readyState:{value:3},videoWidth:{value:640},videoHeight:{value:320}});
    }
    HTMLCanvasElement.prototype.toDataURL=()=>'data:image/jpeg;base64,/9j/'+'A'.repeat(175000);
  });
  const result=await run(25);
  assert.equal(result.status,'ok',result.reason);
  assert.equal(result.items.length,25);
  assert.equal(result.items.at(-1).id,status(400));
  assert.match(result.reason,/frames omitted/);
  const bytes=result.items.flatMap(it=>it.extra?.frames || []).reduce((n,f)=>n+f.length,0);
  assert.ok(bytes>2500000 && bytes<3300000);
});

test('LinkedIn recognizes only actor publication age and explicit first-degree membership, with absolute time taking priority',async()=>{
  const meta=s=>'<div class="update-components-actor__sub-description">'+s+'</div>';
  const badge=s=>'<span class="update-components-actor__supplementary-info">'+s+'</span>';
  await fixture('linkedin',
    linked(2345001,meta('<span aria-hidden="true">2h • Edited •</span><span class="visually-hidden">2 hours ago • Edited • Visible to anyone</span>')+
      badge('<span aria-hidden="true">• 1st</span><span class="visually-hidden">1st degree connection</span>')+
      '<span class="social-details-social-counts__reactions-count">19</span>')+
    linked(2345002,'<div class="feed-shared-actor__sub-description" aria-label="35 minutes ago">Edited</div>'+
      '<span data-view-name="feed-actor-degree" aria-label="1st-degree connection">1st</span>')+
    linked(2345003,meta('4d • Edited')+'<time datetime="2024-12-19T13:00:00Z">2 years ago</time>'+badge('2nd'))+
    linked(2345004,'<div class="comments-comment-item">'+meta('6h •')+badge('1st')+'</div><span aria-label="2 hours ago">Time</span>',
      '1st degree connection '+meta('2h •')+badge('• 1st'))+
    linked(2345005,meta('1 hour ago •')+meta('2w •')+badge('1st')+badge('2nd'))+
    linked(2345006,meta('2 hours of focus • Marketing')+badge('1st in my field')));
  const now=await page.evaluate(()=>{
    const ms=Date.now();
    Date.now=()=>ms;
    return ms;
  });
  const result=await run(6);
  assert.equal(result.status,'ok',result.reason);
  const rows=result.items;
  assert.equal(rows.length,6);
  assert.equal(Date.parse(rows[0].date),now-3*3600000);
  assert.deepEqual(rows[0].extra,{connected:true,likes:19});
  assert.equal(Date.parse(rows[1].date),now-36*60000);
  assert.deepEqual(rows[1].extra,{connected:true});
  assert.equal(rows[2].date,'2024-12-19T13:00:00.000Z');
  for (const row of rows.slice(2)) assert.equal(row.extra?.connected,undefined);
  for (const row of rows.slice(3)) assert.equal(row.date,'');
});

test('A progressing deep sweep can read a new entry at 199 seconds before local timeout',async()=>{
  await fixture('x',tweet(501));
  await page.evaluate(next=>{
    const start=Date.now();
    let elapsed=0;
    Date.now=()=>start+elapsed;
    window.onWait=()=>{
      if (!elapsed) {
        elapsed=199000;
        document.querySelector('article').outerHTML=next;
      } else elapsed=200100;
    };
  },tweet(502));
  const result=await run(500,{deep:true},240000);
  assert.equal(result.status,'ok',result.reason);
  assert.deepEqual(result.items.map(o=>o.url),[status(501),status(502)]);
  assert.equal(result.scan.stop,'time limit');
  assert.equal(result.scan.partial,true);
});

for (const recovery of ['scrollUp','wait']) {
  test('stalled feed uses only the chosen '+recovery+' recovery and then finds a fresh post',async()=>{
    await fixture('x',tweet(101));
    await page.evaluate(({recovery,markup})=>{
      const host=document.scrollingElement;
      window.actions=[];
      let decision=false;
      window.continueFeed=msg=>{
        decision=true;
        actions.push('decide');
        return {action:msg.step===1?recovery:'stop'};
      };
      host.scrollBy=({top})=>{if(top<0)actions.push('scrollUp');};
      window.onWait=ms=>{
        if(!decision)return;
        if(ms===1500)actions.push('wait');
        if(actions.at(-1)===recovery)document.querySelector('article').outerHTML=markup;
      };
    },{recovery,markup:tweet(102)});
    const result=await run(2);
    assert.equal(result.status,'ok',result.reason);
    assert.deepEqual(result.items.map(o=>o.url),[status(101),status(102)]);
    assert.deepEqual(await page.evaluate(()=>actions),['decide',recovery]);
  });
}

test('the reader stops on the final block instead of asking the agent a seventh time',async()=>{
  await fixture('linkedin',linked(7778889));
  await page.evaluate(()=>{window.continueFeed=()=>({action:'scan'});});
  const result=await run();
  assert.equal(result.status,'ok',result.reason);
  assert.equal(result.scan.stop,'batch limit');
  assert.equal(result.scan.partial,true);
  assert.deepEqual(await page.evaluate(()=>sent.map(m=>m.step)),[1,2,3,4,5,6]);
});

test('X reader keeps a model-identified view separate across localized tab changes',async()=>{
  await fixture('x','<div role="tablist"><button role="tab" aria-selected="true">Pour vous</button>'+
    '<button role="tab" aria-selected="false">Abonnements</button></div>'+tweet(913));
  await page.evaluate(next=>{
    window.onWait=()=>{
      const [old,now]=document.querySelectorAll('button');
      old.setAttribute('aria-selected','false'); now.setAttribute('aria-selected','true');
      document.querySelector('article').outerHTML=next;
    };
  },tweet(914));
  const result=await run(500,{lane:'forYou',selectedLabel:'Pour vous (selected)'});
  assert.equal(result.status,'ok',result.reason);
  assert.equal(result.scan.lane,'forYou');
  assert.equal(result.scan.stop,'lane changed');
  assert.equal(result.scan.partial,true);
  assert.deepEqual(result.items.map(it=>it.id),[status(913)]);
  const stale=await run(1,{lane:'forYou',selectedLabel:'Pour vous (selected)'});
  assert.equal(stale.scan.lane,'home');
  assert.match(stale.scan.stop,/lane fallback/);
  const uncertain=await run(1,{lane:'following'});
  assert.equal(uncertain.scan.lane,'home');
});

for(const deep of [false,true])test('X '+(deep?'deep':'quick')+' sample closes on distinct verified post links while the feed still moves',async()=>{
  const ids=Array.from({length:110},(_,i)=>200+i);
  await fixture('x','<button role="tab" aria-selected="true">Following</button><style>article{height:240px}</style>'+
    ids.flatMap(id=>[tweet(id),tweet(id)]).join(''));
  await page.evaluate(()=>window.continueFeed=()=>({action:'scan'}));
  const result=await run(500,{deep,lane:'following'});
  assert.equal(result.scan.stop,'post window reached');
  assert.equal(result.scan.partial,false);
  const target=deep?80:40;
  assert.ok(result.scan.seen>=target && result.scan.seen<target+5);
  assert.equal(new Set(result.items.map(o=>o.url)).size,result.scan.seen);
});

for(const [limit,knownAt,knownCount,label] of [[120,60,10,'Following'],[100,80,11,'For you'],[80,60,11,'Following'],[120,0,0,'For you']]){
 test('Adaptive X '+label+' stops at '+limit+' with '+knownCount+' known links from index '+knownAt,async()=>{
  const ids=Array.from({length:150},(_,i)=>200+i);
  await fixture('x','<button role="tab" aria-selected="true">'+label+'</button><style>article{height:310px}</style>'+
    ids.flatMap(id=>[tweet(id),tweet(id)]).join(''));
  await page.evaluate(()=>window.continueFeed=()=>({action:'scan'}));
  const result=await run(500,{deep:true,lane:label==='Following'?'following':'forYou',adaptive:true,
      known:ids.slice(knownAt,knownAt+knownCount).map(status)});
  assert.equal(result.scan.stop,'post window reached',result.reason);
  assert.equal(result.scan.partial,false);
  assert.equal(result.scan.seen,limit);
  assert.deepEqual(result.items.map(o=>o.url),ids.slice(0,limit).map(status));
 });
}
test('An optional X block hitting the item limit preserves the completed sample',async()=>{
 await fixture('x','<button role="tab" aria-selected="true">Following</button><style>article{height:230px}</style>'+
   Array.from({length:150},(_,i)=>tweet(500+i)).join(''));
 await page.evaluate(()=>window.continueFeed=()=>({action:'scan'}));
 const result=await run(88,{deep:true,lane:'following',adaptive:true});
 assert.equal(result.scan.partial,false);
 assert.equal(result.scan.seen,88);
 assert.equal(result.scan.stop,'post window reached');
});
