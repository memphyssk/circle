/* Offline X page fixtures. All origin requests are intercepted before
   navigation. There is no signed-in browser, provider traffic or real send. */
'use strict';
const {test,before,after,beforeEach,afterEach} = require('node:test');
const assert = require('node:assert/strict');
const path = require('node:path');
const crypto = require('node:crypto');
const {chromium} = require('playwright');
const ext = path.join(__dirname,'../../Extension');
const origin = 'https://x.com';
const account = origin+'/alex';
const profile = origin+'/jamie';
const home = origin+'/home';
const parent = profile+'/status/111';
const ownStatus = account+'/status/222';
const created = account+'/status/333';
const actor = '<a data-testid="AppTabBar_Profile_Link" href="/Alex">Profile</a>';
const header = (who='Jamie') => '<div data-testid="User-Name"><a href="/'+who+'">'+who+'</a><a href="/'+who+'">@'+who+'</a></div>';
const tweet = (user='Jamie',id=111,body='Testing in plain sight.',extra='',date=new Date().toISOString()) =>
  '<article data-testid="tweet">'+header(user)+'<a href="/'+user+'/status/'+id+'"><time datetime="'+date+'">today</time></a>'+
    extra+'<div data-testid="tweetText">'+body+'</div></article>';
const data = {account,id:'f'.repeat(32),installation:'fixture'};
const read = (source='feed',url=home,limit=1) => ({...data,type:'read',source,url,limit,since:Date.parse('2025-01-01')});
const comment = {...data,type:'execute',kind:'comment',url:parent,profile,author:'Jamie',targetText:'Testing in plain sight.',body:'How did that work?'};
let page,browser,context;
before(async()=>{
  browser = await chromium.launch({headless:true,executablePath:process.env.CHROMIUM_PATH||undefined,
    args:['--disable-gpu','--disable-background-networking']});
});
after(async()=>await browser?.close());
beforeEach(async()=>{
  context=await browser.newContext({offline:true,serviceWorkers:'block',viewport:{width:1280,height:1000}});
  page=await context.newPage();
});
afterEach(async()=>await context.close());
async function fixture(url, body, signedIn=actor) {
  const html = '<!doctype html><meta charset="utf-8"><style>body{font:14px Arial}article{padding:5px}' +
    'img{width:50px;height:50px} [contenteditable]{padding:15px}</style>' +
    signedIn+'<main><div data-testid="primaryColumn">'+body+'</div></main>';
  await context.route('**/*', route=>route.request().url()===url ?
    route.fulfill({status:200,contentType:'text/html',body:html}):route.abort());
  await page.goto(url);
  await page.evaluate(()=>{
    window.sends=0;
    window.permits=0;
    const runtime={id:'self',onMessage:{addListener:fn=>{window.controller=fn;}},
      sendMessage:async msg=>{
        if (msg.op==='publishStep' && window.publishPlanner) return window.publishPlanner(msg);
        if (msg.op!=='permit') return false;
        window.permits++;
        window.onPermit?.();
        return !window.block;
      }};
    Object.defineProperty(globalThis,'chrome',{configurable:true,value:{runtime}});
  });
  for (const file of ['protocol.js','x.js']) await page.addScriptTag({path:path.join(ext,file)});
}
async function run(cmd,media,managed=false) {
  return page.evaluate(({cmd,media,managed})=>new Promise(resolve=>{
    cmd.approved=Date.now()-10;
    cmd.deadline=Date.now()+30000;
    if (!window.controller({op:'run',cmd,media,managed},{id:'self'},resolve)) resolve({status:'refused'});
  }),{cmd,media,managed});
}
const check = (op='identity') => page.evaluate(op=>new Promise(resolve=>controller({op},{id:'self'},resolve)),op);
async function stats() {
  return page.evaluate(()=>[window.permits,window.sends]);
}
const empty = '<div data-testid="emptyState">No more results.</div>';
test('identity comes only from the signed-in profile tab',async()=>{
  await fixture(home,tweet());
  const ids=await page.evaluate(()=>{
    const observed=[];
    const probe=()=>controller({op:'identity'},{id:'self'},m=>observed.push(m.account));
    probe();
    document.body.insertAdjacentHTML('afterbegin','<a data-testid="AppTabBar_Profile_Link" href="/Other">Profile</a>');
    probe();
    document.querySelectorAll('[data-testid="AppTabBar_Profile_Link"]').forEach(a=>a.remove());
    probe();
    return observed;
  });
  assert.deepEqual(ids,[account,'','']);
});
test('discovery waits for the account navigation to hydrate without a page reload',async()=>{
  await fixture(home,tweet(),'<header role="banner"><nav></nav></header>');
  const found=await page.evaluate(()=>new Promise(resolve=>{
    controller({op:'discover'},{id:'self'},resolve);
    setTimeout(()=>document.querySelector('nav').insertAdjacentHTML('beforeend',
      '<a aria-label="Profile" href="/Alex?lang=en">Profile</a>'),70);
  }));
  assert.equal(found.account,account);
  assert.equal((await check()).account,account);
  assert.equal((await run(read())).status,'ok');
});
test('account controls can put the profile test ID on a nested icon',async()=>{
  await fixture(home,tweet(),'<a href="/Alex"><span data-testid="AppTabBar_Profile_Link">Account</span></a>');
  assert.equal((await check('discover')).account,account);
});
test('compact active account switcher works without a profile link and excludes switch-to options',async()=>{
  const control='<button data-testid="SideNav_AccountSwitcher_Button"><span>Alex</span><span>@AlEx</span></button>';
  await fixture(home,tweet(),control+'<div role="menu">'+control.replace('@AlEx','@Other')+'</div>');
  assert.equal((await check('discover')).account,account);
  assert.equal((await run(read())).status,'ok');
  await page.evaluate(()=>document.querySelector('button').remove());
  assert.equal((await check()).account,'');
});
test('conflicting account controls block discovery and reads, with no guessing from the URL',async()=>{
  await fixture(account,tweet('Alex'),actor+'<button data-testid="SideNav_AccountSwitcher_Button">'+
    '<span>Another account</span><span>@Jamie</span></button>');
  const r=await check('discover');
  assert.equal(r.account,'');
  assert.equal(r.conflict,true);
  assert.equal((await run(read('own',account),null,true)).status,'error');
});
test('an unrelated page, placeholder, content link or author never becomes the signed-in account',async()=>{
  await fixture(profile,actor+tweet('Jamie')+'<a aria-label="Profile" href="/Jamie">Profile</a>',
    '<a href="#" data-testid="AppTabBar_Profile_Link">Profile</a>'+
    '<div data-testid="SideNav_AccountSwitcher_Button">Ask @Jamie for help</div>');
  assert.equal((await check()).account,'');
  await page.evaluate(()=>document.body.insertAdjacentHTML('afterbegin','<button data-testid="loginButton">Log in</button>'));
  const result=await check('discover');
  assert.equal(result.account,'');
  assert.equal(result.signedOut,true);
});
test('managed background reads scroll the timeline while hidden writes and ordinary jobs remain blocked',async()=>{
  await fixture(account,tweet('Alex',222)+'<div style="height:1060px"></div>'+tweet('Alex',333));
  await page.evaluate(()=>{
    Object.defineProperty(document,'hidden',{value:true});
    const scroll=window.scrollBy.bind(window);
    window.scrollBy=options=>{window.mode=options.behavior;scroll(options);};
  });
  assert.equal((await run(read('own',account))).status,'paused');
  const result=await run(read('own',account,2),null,true);
  assert.equal(result.status,'ok',result.reason);
  assert.deepEqual(result.items.map(x=>x.url),[ownStatus,created]);
  assert.equal(await page.evaluate(()=>window.mode),'instant');
  const hidden=await run(comment,null,true);
  assert.equal(hidden.status,'error');
  assert.match(hidden.reason,/interrupted/);
  assert.deepEqual(await stats(),[0,0]);
});
test('a human still takes over during a managed timeline read',async()=>{
  await fixture(home,tweet());
  await page.evaluate(()=>{window.started=false;const root=document.querySelector('article');
    const rects=root.getClientRects.bind(root);
    root.getClientRects=()=>{window.started=true;return rects();};
  });
  const result=run(read('feed',home,2),null,true);
  await page.waitForFunction(()=>window.started);
  await page.mouse.click(360,450);
  assert.equal((await result).status,'paused');
  assert.deepEqual(await stats(),[0,0]);
});
test('a provider dialog fails one managed read without pausing all work',async()=>{
  await fixture(home,tweet()+'<div role="dialog">X is updating</div>');
  const result=await run(read(),null,true);
  assert.equal(result.status,'error');
  assert.deepEqual(result.items,[]);
  assert.equal((await run(read())).status,'paused');
});
test('timeline reads deduplicate and exclude stale, mismatched, promoted and protected posts',async()=>{
  await fixture(home,tweet('Alex',100,'old','','2020-01-01T00:00:00Z')+tweet()+tweet()+
    tweet('Jamie',112,'Private','<i aria-label="Protected account">Lock</i>')+
    tweet('Alex',113,'Not mine').replace('/Alex/status','/Jamie/status')+
    '<div data-testid="placementTracking">'+tweet('Jamie',115,'promo')+'</div>'+
    tweet('Alex',222,'Local images <img alt="🙂">'));
  const r=await run(read('feed',home,2));
  assert.equal(r.status,'ok',r.reason);
  assert.deepEqual(r.items.map(o=>[o.kind,o.author,o.profile,o.url,o.text,o.public]),[
    ['post','Jamie',profile,parent,comment.targetText,true],
    ['own','Alex',account,ownStatus,'Local images 🙂',true]
  ]);
  assert.deepEqual(await stats(),[0,0]);
});
test('a paired X detail read takes views from just the matching owner permalink',async()=>{
  const metric='<a href="/Alex/status/222/analytics">9 Views</a>';
  await fixture(ownStatus,tweet('Alex',222,'Published.',metric)+tweet('Alex',333,'Other.',metric));
  const result=await run({...read('metrics',ownStatus),since:0},undefined,true);
  assert.equal(result.status,'ok',result.reason);
  assert.deepEqual(result.items.map(o=>[o.url,o.impressions]),[[ownStatus,9]]);
  assert.deepEqual(await stats(),[0,0]);
});
test('own writing samples exclude reshares and other people',async()=>{
  await fixture(account,tweet()+tweet('Alex',222,'My observation.'));
  const r=await run(read('own',account));
  assert.equal(r.items[0].profile,account);
  assert.equal(r.items[0].kind,'own');
});
test('own X metrics come from exact visible counters and a matching analytics link',async()=>{
  await fixture(account,tweet('Alex',222,'A metric.', '<button data-testid="like" aria-label="0 Likes. Like">Like</button>'+
    '<button data-testid="reply" aria-label="15 Replies. Reply">Reply</button>'+
    '<a href="/Alex/status/222/analytics" aria-label="3,202 views. View post analytics">3K</a>')+
    tweet('Alex',223,'I had 23 views.', '<button data-testid="like" aria-label="4K Likes. Like">Likes</button>'+
    '<button data-testid="reply" hidden aria-label="100 Replies. Reply">Reply</button>'+
    '<a href="/Alex/status/222/analytics" aria-label="401 views. View post analytics">401</a>'));
  const r=await run(read('own',account,2));
  assert.equal(r.status,'ok',r.reason);
  assert.deepEqual(r.items.map(o=>[o.impressions,o.reactions,o.comments]),[[3202,0,15],[undefined,undefined,undefined]]);
});
test('status mention or multi-recipient status is not a direct reply',async()=>{
  const h='<a href="/Alex">@Alex</a>';
  await fixture(origin+'/notifications',tweet('Jamie',1,'Hello '+h)+
    tweet('Jamie',2,'Testing','<div>Replying to '+h+' and <a href="/Bob">@Bob</a></div>')+
    tweet('Jamie',3,'Direct answer.','<div>Replying to '+h+'</div>'));
  const r=await run(read('notifications',origin+'/notifications',3));
  assert.equal(r.status,'ok',r.reason);
  assert.deepEqual(r.items.map(o=>o.kind),['post','post','notification']);
});
test('profile signal comes only from exact requested profile',async()=>{
  await fixture(profile,'<div data-testid="UserName"><div>Jamie</div><div>@Jamie</div></div>'+
    '<div data-testid="UserDescription">Building a company.</div>'+tweet('Pat',15)+tweet());
  const r=await run(read('profile',profile,2));
  assert.equal(r.status,'ok',r.reason);
  assert.deepEqual(r.items.map(o=>[o.kind,o.profile,o.text]),[['profile',profile,'Building a company.'],['post',profile,comment.targetText]]);
});
for (const source of ['following','followers']) {
  test(source+' collects only timeline relationships, excluding recommendations and sidebars',async()=>{
    const url=account+'/'+source;
    const cell=who=>'<button data-testid="UserCell"><a href="/'+who+'">'+who+'</a></button>';
    await fixture(url,'<a role="tab" aria-selected="true" href="/Alex/'+source+'">People</a>'+
      '<aside>'+cell('Pat')+'</aside><div aria-label="Timeline: '+source+'">'+cell('Jamie')+
      cell('Alex')+'<h2>Who to follow</h2>'+cell('Blake')+'</div>'+empty);
    const r=await run(read(source,url,5));
    assert.equal(r.status,'ok',r.reason);
    assert.deepEqual(r.items.map(o=>[o.kind,o.author,o.profile,o.public]),
      [[source==='following'?'following':'follower','Jamie',profile,false]]);
  });
}
test('ambiguous profile links and non-matching relationship tabs do not establish a connection',async()=>{
  await fixture(account+'/followers','<a role="tab" aria-selected="true" href="/Alex/following">Following</a>'+
    '<div aria-label="Timeline: followers"><div data-testid="UserCell"><a href="/Pat">Pat</a></div></div>'+empty);
  const r=await run(read('followers',account+'/followers'));
  assert.deepEqual(r.items,[]);
});
test('real user input takes over the X tab',async()=>{
  await fixture(home,tweet());
  await page.mouse.click(360,450);
  const r=await run(read());
  assert.equal(r.status,'paused');
});
test('wrong route and LinkedIn commands cannot act on X',async()=>{
  await fixture(home,tweet());
  assert.equal((await run(comment)).status,'error');
  assert.equal((await run({...read(),account:'https://www.linkedin.com/in/alex/'})).status,'refused');
  assert.deepEqual(await stats(),[0,0]);
});

const editor='<div role="textbox" data-testid="tweetTextarea_0" contenteditable="true"></div>';
async function replyFixture(mode='ok',own=false,thread=false) {
  const who=own?'Alex':'Jamie';
  const cmd=own?{...comment,profile:account,author:account,url:ownStatus,body:'https://example.org/study'}:comment;
  if(thread) Object.assign(cmd,{thread:true,body:'One more thing. The beta starts on Friday.'});
  const response=tweet('Alex',333,own&&!thread?'<a href="https://t.co/abc" title="'+cmd.body+'">example.org/study</a>':cmd.body);
  await fixture(cmd.url,tweet(who,own?222:111)+(mode==='duplicate'?response:'')+
    '<div id="box"><div>Replying to <a id="replyTo" href="/'+who+'">@'+who+'</a></div>'+editor+
    '<button data-testid="tweetButtonInline">Reply</button></div>');
  await page.evaluate(({mode,response})=>{
    const el=s=>document.querySelector(s);
    window.onPermit=()=>{
      if (mode==='denied') window.block=true;
      if (mode==='identity') el('[data-testid="AppTabBar_Profile_Link"]').href='/Pat';
      if (mode==='author') el('[data-testid="User-Name"] a').textContent='Someone else';
      if (mode==='status') el('time').parentElement.href='/Jamie/status/999';
      if (mode==='target') el('[data-testid="tweetText"]').textContent='Changed original.';
      if (mode==='body') el('[role="textbox"]').textContent='Different reply.';
      if (mode==='person') el('#replyTo').href='/Pat';
      if (mode==='group') el('#replyTo').insertAdjacentHTML('afterend',' and <a href="/Bob">@Bob</a>');
      if (mode==='cancel') window.controller({op:'cancel',id:'f'.repeat(32)},{id:'self'},()=>{});
    };
    el('button').onclick=()=>{
      window.sends++;
      el('#box').remove();
      if (mode==='lost') { el('[data-testid="AppTabBar_Profile_Link"]').remove();return; }
      el('article').insertAdjacentHTML('afterend',response);
      if (mode==='wrong-parent') {
        el('article').insertAdjacentHTML('afterend','<article data-testid="tweet"><div data-testid="tweetText">Someone else</div></article>');
        // Advance the no-receipt timeout without waiting ten seconds.
        const clock=Date.now.bind(Date), start=clock();
        Date.now=()=>start+30*(clock()-start);
      }
    };
  },{mode,response});
  return cmd;
}
test('X does not send a reply without a publishing agent',async()=>{
  const cmd=await replyFixture();
  const result=await run(cmd);
  assert.equal(result.status,'error');
  assert.match(result.reason,/publishing agent/);
  assert.deepEqual(await stats(),[0,0]);
  assert.equal(await page.locator('[role="textbox"]').innerText(),'');
});
async function sendReply(cmd){
  await guide(['type','submit']);
  return run({...cmd,agentic:true},undefined,true);
}
test('verified inline reply binds its new receipt to exact parent',async()=>{
  const r=await sendReply(await replyFixture());
  assert.equal(r.status,'confirmed',r.reason);
  assert.equal(r.url,created);
  assert.equal(r.receipt,parent);
  assert.deepEqual(await stats(),[1,1]);
});
test('source link is permitted only as the approved reply on own post',async()=>{
  const cmd=await replyFixture('ok',true);
  assert.equal((await run({...comment,body:cmd.body})).status,'refused');
  const r=await sendReply(cmd);
  assert.equal(r.status,'confirmed',r.reason);
  assert.equal(r.receipt,ownStatus);
  assert.equal(r.url,created);
  assert.deepEqual(await stats(),[1,1]);
});
test('X thread reply attaches plain text to the owner’s status and records both exact URLs',async()=>{
  const cmd=await replyFixture('ok',true,true);
  const r=await sendReply(cmd);
  assert.equal(r.status,'confirmed',r.reason);
  assert.equal(r.url,created);
  assert.equal(r.receipt,ownStatus);
  assert.equal(await page.locator('article [data-testid="tweetText"]').last().innerText(),cmd.body);
  assert.deepEqual(await stats(),[1,1]);
});
for(const mode of ['duplicate','target','identity','person','body','group','denied','lost','wrong-parent']){
  test('X thread reply stops on '+mode,async()=>{
    const r=await sendReply(await replyFixture(mode,true,true));
    const submitted=mode==='lost'||mode==='wrong-parent';
    assert.equal(r.status,submitted?'unknown':'error',r.reason);
    assert.ok(!r.receipt&&!r.url);
    assert.deepEqual(await stats(),[mode==='duplicate'?0:1,submitted?1:0]);
  });
}
for (const mode of ['denied','identity','author','status','target','body','person','group','cancel']) {
  test('no X reply after changed '+mode+' at the final permission check',async()=>{
    const r=await sendReply(await replyFixture(mode));
    assert.equal(r.status,'error',r.reason);
    assert.deepEqual(await stats(),[1,0]);
  });
}
test('a lost X reply receipt stays unknown with one submission',async()=>{
  const r=await sendReply(await replyFixture('lost'));
  assert.equal(r.status,'unknown',r.reason);
  assert.deepEqual(await stats(),[1,1]);
});

async function postFixture(mode='ok') {
  const body='Our most reliable deployment was the diagram.';
  const altText='A perfectly deployed flowchart.';
  const response=tweet('Alex',333,body,'<div data-testid="tweetPhoto"></div>');
  await fixture(home,'<div id="box"><button data-testid="tweetAudienceSelector">Everyone</button>'+
    editor+'<input type="file" accept="image/png,image/jpeg"><div data-testid="attachments"></div>'+
    '<button id="alt" aria-label="Add description">+ALT</button><button data-testid="tweetButtonInline">Post</button></div>'+
    '<div role="dialog" hidden><textarea aria-label="Description"></textarea><button id="done">Done</button></div>');
  const png=await page.evaluate(({mode,response})=>{
    const find=s=>document.querySelector(s);
    const pic=new Image();
    const input=find('input');
    input.onchange=()=>{
      pic.src=URL.createObjectURL(input.files[0]);
      find('[data-testid="attachments"]').append(pic);
    };
    const descriptionPanel=find('[role="dialog"]');
    find('#alt').onclick=()=>{descriptionPanel.hidden=false};
    find('#done').onclick=()=>{
      pic.alt=find('textarea').value;
      descriptionPanel.hidden=true;
    };
    window.onPermit=()=>{
      if (mode==='alt') pic.alt='Different artwork.';
      if (mode==='image') pic.remove();
      if (mode==='audience') find('[data-testid="tweetAudienceSelector"]').textContent='Community';
      if (mode==='body') find('[role="textbox"]').textContent='Changed draft.';
      if (mode==='profile') find('[data-testid="AppTabBar_Profile_Link"]').href='/Other';
      if (mode==='denied') window.block=true;
    };
    find('[data-testid="tweetButtonInline"]').onclick=()=>{
      window.sends++;
      find('#box').remove();
      if (mode==='lost') { find('[data-testid="AppTabBar_Profile_Link"]').remove();return; }
      const show=()=>{
        find('main [data-testid="primaryColumn"]').insertAdjacentHTML('afterbegin',response);
        find('[data-testid="tweetPhoto"]').append(pic.style.opacity==='0'?pic.parentElement:pic);
      };
      if (mode==='toast') {
        find('main').insertAdjacentHTML('afterend','<div data-testid="toast"><a href="/Alex/status/333">View</a></div>');
        find('[data-testid="toast"] a').onclick=e=>{
          e.preventDefault();
          history.pushState({},'','/Alex/status/333');
          show();
        };
      } else show();
    };
    return document.createElement('canvas').toDataURL().split(',')[1];
  },{mode,response});
  return {media:[png],cmd:{...data,type:'execute',kind:'post',url:home,body,altText,audience:'default',
    imageSHA256:crypto.createHash('sha256').update(Buffer.from(png,'base64')).digest('hex')}};
}
for(const variant of ['media','wrapper','wrong-route','changed-account'])test('X media screen and painted preview '+variant,async()=>{
  const {cmd,media}=await postFixture();
  await page.evaluate(variant=>{
    const root=document.querySelector('[data-testid="attachments"]');
    root.removeAttribute('data-testid');
    root.setAttribute('aria-label','Media');
    const input=document.querySelector('input[type=file]');
    const handler=input.onchange;
    const previous=document.querySelector('#alt');
    const open=previous.onclick;
    const edit=document.createElement('a');
    edit.href='/compose/post/media';
    edit.setAttribute('aria-label','Add description');
    edit.innerText='+ALT';
    previous.replaceWith(edit);
    input.onchange=()=>{
      root.dataset.testid='attachments';
      handler();
      root.removeAttribute('data-testid');
      const pic=root.querySelector('img');
      const layer=document.createElement('div');
      layer.style.cssText='width:80px;height:80px;background-image:url("'+pic.src+'")';
      pic.style.opacity='0';
      root.append(layer);
      window.savedPicture=pic;
    };
    const field=document.querySelector('textarea');
    field.removeAttribute('aria-label');
    const label=document.createElement('label');
    label.textContent='Description';
    field.before(label);
    label.append(field);
    edit.onclick=e=>{
      e.preventDefault();
      history.pushState({},'',variant==='wrong-route'?'/compose/other':edit.href);
      open();
      if(variant==='changed-account')document.querySelector('[data-testid="AppTabBar_Profile_Link"]').href='/other';
    };
    const save=document.querySelector('#done'),done=save.onclick;
    const panel=field.closest('[role="dialog"]');
    panel.setAttribute('aria-label','Edit image description');
    panel.setAttribute('role','group');
    save.innerText='Save';
    save.onclick=()=>{
      done();history.pushState({},'','/home');
      if(variant==='wrapper'){
        root.setAttribute('aria-label',savedPicture.alt);
        savedPicture.alt='';
      }else savedPicture.style.opacity='1';
    };
  },variant);
  const result=await run(cmd,media);
  if(variant==='media'||variant==='wrapper'){
    assert.equal(result.status,'confirmed',result.reason);
    assert.deepEqual(await stats(),[1,1]);
  }else{
    assert.equal(result.status,'error',result.reason);
    assert.deepEqual(await stats(),[0,0]);
  }
});
for (const mode of ['ok','toast']) {
  test('X post verifies account, exact body, artwork and permalink via '+mode,async()=>{
    const {cmd,media}=await postFixture(mode);
    const r=await run(cmd,media);
    assert.equal(r.status,'confirmed',r.reason);
    assert.equal(r.url,created);
    assert.deepEqual(await stats(),[1,1]);
  });
}
// Realistic controls can have different visible and accessible names. These
// fixtures exercise the whole path, including the final single-use permit.
async function audienceFixture(html) {
  const data = await postFixture();
  await page.evaluate(html=>{
    document.querySelector('[data-testid="tweetAudienceSelector"]').outerHTML=html;
    for (const control of document.querySelectorAll('#box .aud')) {
      control.onclick=()=>{window.changedAudience=true};
    }
  },html);
  return data;
}
for(const [name,html] of [
  ['explicit destination','<button class="aud" aria-label="Post to Everyone">Everyone</button>'],
  ['voice label','<button class="aud" aria-label="Choose audience. Everyone"></button>'],
  ['community picker','<button class="aud" aria-label="Choose community">Everyone</button>'],
  ['separate idle picker','<button class="aud" data-testid="tweetAudienceSelector">Everyone</button><button class="aud" aria-label="Choose community"><svg></svg></button>'],
  ['collapsed community toolbar','<button class="aud" aria-haspopup="menu" aria-expanded="false" aria-label="Choose community"><svg></svg></button><button>Everyone can reply</button>'],
  ['public label and picker','<button class="aud" data-testid="audienceSelector" aria-label="Choose audience">Public</button>'],
  ['default account with reply control','<button data-testid="replySettings">Everyone can reply</button>']
])test('X public composer accepts '+name+' without changing audience',async()=>{
  const {cmd,media}=await audienceFixture(html);
  const result=await run(cmd,media,true);
  assert.equal(result.status,'confirmed',result.reason);
  assert.deepEqual(await stats(),[1,1]);
  assert.equal(result.url,created);
  assert.equal(await page.evaluate(()=>!!window.changedAudience),false);
});
for(const [name,html,why] of [
  ['conflicting text','<button data-testid="audienceSelector" aria-label="Choose audience: Everyone">Community</button>',/audience|community/i],
  ['conflicting accessible name','<button data-testid="tweetAudienceSelector" aria-label="Subscribers only">Everyone</button>',/audience|subscribers/i],
  ['unknown audience','<button aria-label="Choose audience">Friends</button>',/audience/i],
  ['named community','<button aria-label="Choose community">Build club</button>',/community/i],
  ['active community','<button aria-pressed="true" aria-label="Choose community">Everyone</button>',/community/i],
  ['expanded selector','<button aria-expanded="true" aria-label="Choose audience">Everyone</button>',/audience/i],
  ['hidden selection','<button aria-label="Choose community"><img alt="Group" src="data:image/gif;base64,R0lGODlhAQABAIAAAAAAAP///ywAAAAAAQABAAACAUwAOw=="></button>',/community/i],
  ['reply setting alone cannot resolve an unknown selector','<button aria-label="Choose audience"></button><button>Everyone can reply</button>',/audience/i],
  ['another destination','<button>Post to Robotics</button><button>Everyone can reply</button>',/destination|audience/i],
  ['busy composer','<div aria-busy="true">Uploading</div>',/busy/i],
  ['scheduled draft','<div data-testid="scheduleIndicator">Tomorrow</div>',/schedul/i],
  ['unexpected second post','<div data-testid="tweetTextarea_1">Second</div>',/thread|second/i]
])test('X preflight explains '+name+' before writing any text',async()=>{
  const {cmd,media}=await audienceFixture(html);
  const r=await run(cmd,media,true);
  assert.equal(r.status,'error',r.reason);
  assert.match(r.reason,/^X preflight: /);
  assert.match(r.reason,why);
  assert.deepEqual(await stats(),[0,0]);
  assert.equal(await page.evaluate(()=>document.querySelector('[role="textbox"]').textContent),'');
});
test('X will not switch audience when a separate community is selected at click time',async()=>{
  const {cmd,media}=await audienceFixture('<button data-testid="tweetAudienceSelector">Everyone</button><button aria-label="Choose community"></button>');
  await page.evaluate(()=>{window.onPermit=()=>document.querySelector('[aria-label="Choose community"]').textContent='Local club'});
  const r=await run(cmd,media,true);
  assert.equal(r.status,'error');
  assert.deepEqual(await stats(),[1,0]);
});
async function guide(sequence,change='') {
  await page.evaluate(({sequence,change})=>{
    window.steps=[];
    window.publishPlanner=({page})=>{
      window.steps.push(page);
      const action=sequence[page.step-1]||'stop';
      const chosen=page.options.find(o=>o.action===action);
      if(change==='account' && action==='submit')document.querySelector('[data-testid="AppTabBar_Profile_Link"]').href='/Different';
      if(change==='text' && action==='submit')document.querySelector('[role="textbox"]').innerText='Changed text';
      if(change==='audience' && action==='submit')document.querySelector('[data-testid="tweetAudienceSelector"]').textContent='Friends';
      if(change==='offline')return null;
      return {action,target:chosen?.id||0};
    };
  },{sequence,change});
}
for(const sequence of [['type','attach','submit'],['attach','type','submit'],['wait','focus','type','attach','submit']]){
  test('X publishing follows model decisions '+sequence.join(' then '),async()=>{
    const {cmd,media}=await audienceFixture('<button aria-label="Choose community"><svg></svg></button><button>Everyone can reply</button>');
    await page.evaluate(()=>{
      const box=document.querySelector('[role="textbox"]');
      box.removeAttribute('data-testid');
      box.setAttribute('aria-label','Post text');
      document.querySelector('[data-testid="tweetButtonInline"]').removeAttribute('data-testid');
    });
    await guide(sequence);
    const result=await run({...cmd,agentic:true},media,true);
    assert.equal(result.status,'confirmed',result.reason);
    assert.deepEqual(await stats(),[1,1]);
    const steps=await page.evaluate(()=>window.steps);
    assert.equal(steps.length,sequence.length);
    for (const [i,step] of steps.entries()){
      assert.equal(step.step,i+1);
      assert.equal(step.history.length,i);
      assert.equal(step.site,'x');
      assert(!JSON.stringify(step).includes(cmd.body));
      assert.equal(step.options.some(o=>o.action==='submit'),i===sequence.length-1);
      if(!i)assert(['type','attach'].every(a=>step.options.some(o=>o.action===a)));
    }
  });
}
for(const change of ['account','text','audience','offline','stop','early submit']){
  test('X publishing agent fails closed on '+change,async()=>{
    const {cmd,media}=await postFixture();
    await guide(change==='stop'?['stop']:change==='early submit'?['submit']:['type','attach','submit'],change);
    const result=await run({...cmd,agentic:true},media,true);
    assert.equal(result.status,'error',result.reason);
    assert.deepEqual(await stats(),[0,0]);
  });
}
test('A selected community cannot be overridden by a separate public label',async()=>{
  const {cmd,media}=await audienceFixture('<button data-testid="tweetAudienceSelector">Everyone</button>'+
    '<button aria-label="Choose community" data-community-id="777" aria-valuetext="Members only"><svg></svg></button>');
  await guide(['type','attach','submit']);
  const result=await run({...cmd,agentic:true},media,true);
  assert.equal(result.status,'error',result.reason);
  const options=await page.evaluate(()=>window.steps[0].options.map(o=>o.action));
  assert(!options.some(a=>['type','attach','submit'].includes(a)));
  assert.deepEqual(await stats(),[0,0]);
});
for (const selected of ['Everyone','Private']){
  test('X audience inspection reads '+selected+' and never changes the selection',async()=>{
    const {cmd,media}=await audienceFixture('<button id="aud" aria-haspopup="menu" aria-controls="pop" aria-label="Choose audience"></button>');
    await page.evaluate(selected=>{
      const toggle=document.querySelector('#aud');
      let menu;
      window.selections=0;
      toggle.onclick=()=>{
        if(menu){menu.remove();toggle.setAttribute('aria-expanded','false');return;}
        menu=document.createElement('div');menu.id='pop';menu.role='menu';
        const opt=document.createElement('button');opt.role='menuitemradio';opt.setAttribute('aria-checked','true');
        opt.textContent=selected;opt.onclick=()=>window.selections++;
        menu.append(opt);document.body.append(menu);toggle.setAttribute('aria-expanded','true');
      };
    },selected);
    await guide(['inspect','close','attach','type','submit']);
    const result=await run({...cmd,agentic:true},media,true);
    assert.equal(result.status,selected==='Everyone'?'confirmed':'error',result.reason);
    assert.deepEqual(await stats(),selected==='Everyone'?[1,1]:[0,0]);
    assert.equal(await page.evaluate(()=>window.selections),0);
  });
}
test('no text-only fallback if X artwork digest mismatches',async()=>{
  const {cmd}=await postFixture();
  const r=await run(cmd,['ZGF0YQ==']);
  assert.equal(r.status,'error',r.reason);
  assert.deepEqual(await stats(),[0,0]);
});
for (const mode of ['alt','image','audience','profile','body','denied']) {
  test('block X post on changed '+mode+' at single-use permission',async()=>{
    const {cmd,media}=await postFixture(mode);
    const r=await run(cmd,media);
    assert.equal(r.status,'error',r.reason);
    assert.deepEqual(await stats(),[1,0]);
  });
}
test('no second click after losing an X post receipt',async()=>{
  const {cmd,media}=await postFixture('lost');
  const r=await run(cmd,media);
  assert.equal(r.status,'unknown',r.reason);
  assert.deepEqual(await stats(),[1,1]);
});

// Real PNGs and H.264 content are encoded in the offline fixture. No test
// substitutes the worker's payload decoder or the browser's File objects.
const digest=bytes=>crypto.createHash('sha256').update(bytes).digest('hex');
for (const kind of ['image','gallery','poll']) {
  for (const action of ['submit','stop']) {
    test('X judgment shows actual '+kind+' wording to the agent before '+action,async()=>{
      const {cmd,media}=kind==='image'?await postFixture():await richFixture(kind);
      const wording=kind==='poll' ? 'Coverage' : kind==='gallery' ? 'Slide 2' : cmd.altText;
      const change=action==='stop'?'Site added something else.':wording.replace(' ','  ')+' ';
      await page.evaluate(({wording,change})=>{
        document.addEventListener('input',({target})=>{
          if (target.matches('textarea,input[placeholder]') && target.value===wording)
            target.value=change;
        });
      },{wording,change});
      await guide(['type','attach',action]);
      const r=await run({...cmd,agentic:true,judgment:true},media,true);
      assert.equal(r.status,action==='submit'?'submitted':'error',r.reason);
      const steps=await page.evaluate(()=>window.steps);
      assert.equal(steps.length,3,r.reason);
      const latest=steps.at(-1),data=JSON.parse(latest.evidence);
      assert(latest.options.some(o=>o.action==='submit'));
      assert(latest.options.some(o=>o.action==='wait'));
      assert.equal(data.draft,cmd.body);
      if (kind==='poll') assert.deepEqual(data.poll,[cmd.body,change,'Speed','Clarity']);
      else assert.deepEqual(data.imageDescriptions,kind==='image'?[change]:['Slide 1',change,'Slide 3']);
      assert.deepEqual(await stats(),action==='submit'?[1,1]:[0,0]);
    });
  }
}
for(const [kind,change] of [['image','alt'],['gallery','order'],['poll','choice'],['poll','duration']]){
  test('X judgment rejects stale '+kind+' '+change+' after the agent decision',async()=>{
    const {cmd,media}=kind==='image'?await postFixture(change):await richFixture(kind,change);
    await guide(['type','attach','submit']);
    const r=await run({...cmd,agentic:true,judgment:true},media,true);
    assert.equal(r.status,'error',r.reason);
    assert.deepEqual(await stats(),[1,0]);
  });
}
for (const format of ['gallery','poll','video']) {
  test('publisher agent verifies original X '+format+' before a single click', async()=>{
    const {cmd,media}=await richFixture(format);
    await guide(['type','attach','submit']);
    const r=await run({...cmd,agentic:true},media,true);
    assert.equal(r.status,'confirmed',r.reason);
    assert.deepEqual(await stats(),[1,1]);
  });
}
let videoFixture;
async function richFixture(kind,mode='ok'){
  const question='What matters most?', options=['Coverage','Speed','Clarity'];
  const body=kind==='poll'?question:'A small experiment.';
  const response=tweet('Alex',333,body);
  await fixture(home,'<div id="box"><button data-testid="tweetAudienceSelector">Everyone</button>'+
    editor+'<input type="file" multiple accept="image/png,image/jpeg,video/mp4"><div data-testid="attachments"></div>'+
    '<button data-testid="addPollButton" aria-label="Add poll">Poll</button>'+
    '<button data-testid="tweetButtonInline">Post</button></div>'+
    '<div role="dialog" hidden><textarea aria-label="Description"></textarea><button id="done">Done</button></div>');
  await page.evaluate(({response,kind,mode})=>{
    const find=s=>document.querySelector(s), all=s=>[...document.querySelectorAll(s)];
    const attachments=find('[data-testid="attachments"]');
    const input=find('input[type="file"]');
    find('[data-testid="addPollButton"]').onclick=()=>{
      attachments.innerHTML='<div data-testid="pollDetail"><input placeholder="Choice 1"><input placeholder="Choice 2">'+
        '<button aria-label="Add choice" id="add">+</button>'+
        '<select aria-label="Days"><option value="3">3</option><option value="1">1</option></select>'+
        '<select aria-label="Hours"><option value="0">0</option><option value="5">5</option></select>'+
        '<select aria-label="Minutes"><option value="0">0</option></select></div>';
      if(mode==='nested' || mode==='ambiguous')all('select').forEach((el,i)=>{
        const title=el.getAttribute('aria-label');
        el.removeAttribute('aria-label');
        const label=document.createElement('label');
        label.innerHTML='<div><div><span id="unit'+i+'">'+title+'</span></div></div>';
        el.replaceWith(label);
        label.firstChild.append(el);
        if(i===2)el.setAttribute('aria-labelledby','unit2');
        if(mode==='ambiguous' && i===1)el.setAttribute('aria-label','Minutes');
      });
      find('#add').onclick=()=>find('#add').insertAdjacentHTML('beforebegin','<input placeholder="Choice 3 (optional)">');
    };
    let current;
    input.onchange=()=>{
      if(kind==='video'){
        const movie=document.createElement('video');movie.src=URL.createObjectURL(input.files[0]);
        movie.preload='metadata';movie.width=160;attachments.append(movie);
        if(mode==='progress'){
          attachments.insertAdjacentHTML('beforebegin','<div role="progressbar" aria-valuenow="95">Characters</div>');
          const bar=document.createElement('span');bar.setAttribute('role','progressbar');bar.innerText='Uploading';attachments.append(bar);
          setTimeout(()=>bar.remove(),1000);
        }
        return;
      }
      const files=[...input.files];
      if(mode==='initial-order')files.reverse();
      for(const file of files){
        const pic=new Image(),btn=document.createElement('button');
        pic.src=URL.createObjectURL(file);btn.textContent='+ALT';
        btn.onclick=()=>{
          current=pic;
          find('textarea').value='';
          find('[role="dialog"]').hidden=false;
        };
        attachments.append(pic,btn);
      }
    };
    find('#done').onclick=()=>{
      current.alt=find('textarea').value;
      find('[role="dialog"]').hidden=true;
    };
    window.onPermit=()=>{
      if(mode==='choice')find('[placeholder="Choice 2"]').value='Something else';
      if(mode==='duration')find('[aria-label="Hours"]').value='5';
      if(mode==='audience')find('[data-testid="tweetAudienceSelector"]').textContent='Community';
      if(mode==='order')attachments.prepend(all('img')[1]);
      if(mode==='movie')find('video').remove();
    };
    find('[data-testid="tweetButtonInline"]').onclick=()=>{
      window.sends++;
      const options=all('input[placeholder]').map(v=>v.value);
      window.pollDuration=all('select').map(s=>s.value);
      const photos=all('img'),movie=find('video');
      find('#box').remove();
      find('main [data-testid="primaryColumn"]').insertAdjacentHTML('afterbegin',response);
      const article=find('article');
      if(kind==='poll'){
        if(mode==='receipt')options.reverse();
        const poll=document.createElement('div');poll.dataset.testid='cardPoll';
        for(const name of options){
          const option=document.createElement('div');option.dataset.testid='pollOption';
          option.textContent=name;poll.append(option);
        }
        article.append(poll);
      }else if(kind==='gallery'){
        if(mode==='receipt')photos.reverse();
        for(const photo of photos){
          const wrapper=document.createElement('div');wrapper.dataset.testid='tweetPhoto';
          wrapper.append(photo);article.append(wrapper);
        }
      }else if(mode!=='receipt')article.append(movie);
      if(mode==='receipt'){
        const now=Date.now.bind(Date),start=now();Date.now=()=>start+(now()-start)*30;
      }
    };
  },{response,kind,mode});
  let bytes=[];
  if(kind==='gallery'){
    const png=await page.evaluate(()=>['red','gold','blue'].map(c=>{
      const canvas=document.createElement('canvas');canvas.width=canvas.height=1024;
      const ctx=canvas.getContext('2d');ctx.fillStyle=c;ctx.fillRect(0,0,1024,1024);
      return canvas.toDataURL().split(',')[1];
    }));
    bytes=png.map(raw=>Buffer.from(raw,'base64'));
  }
  if(kind==='video'){
    if(!videoFixture)videoFixture=await page.evaluate(async()=>{
      const canvas=document.createElement('canvas');canvas.width=canvas.height=1024;
      const ctx=canvas.getContext('2d');
      const stream=canvas.captureStream(12);
      const recorder=new MediaRecorder(stream,{mimeType:'video/mp4;codecs=avc1.4D4028'});
      const parts=[];
      const finished=new Promise(resolve=>recorder.onstop=resolve);
      recorder.ondataavailable=e=>parts.push(e.data);
      recorder.start();
      for(let i=0;i<10;i++){
        ctx.fillStyle=i%2?'blue':'red';ctx.fillRect(0,0,1024,1024);
        await new Promise(resolve=>setTimeout(resolve,100));
      }
      recorder.stop();await finished;stream.getTracks().forEach(t=>t.stop());
      const blob=new Blob(parts,{type:'video/mp4'});
      const reader=new FileReader();
      return new Promise(resolve=>{reader.onload=()=>resolve(reader.result.split(',')[1]);reader.readAsDataURL(blob)});
    });
    bytes=[Buffer.from(videoFixture,'base64')];
  }
  const publish={Kind:kind,FormatRev:1,Title:'The experiment',Assets:bytes.map((v,i)=>({
    Name:'slide-'+i+(kind==='video'?'.mp4':'.png'),Alt:'Slide '+(i+1),Hash:digest(v),Size:v.length
  }))};
  if(kind==='poll')Object.assign(publish,{Question:question,Options:options});
  const all=Buffer.concat(bytes),media=[];
  for(let i=0;i<all.length;i+=20003)media.push(all.subarray(i,i+20003).toString('base64'));
  const cmd={...data,type:'execute',kind:'post',url:home,body,altText:'The experiment',audience:'default',imageSHA256:digest(all),publish};
  return {cmd,media};
}
for(const mode of ['nested','ambiguous'])test('X duration labels '+mode,async()=>{
  const {cmd,media}=await richFixture('poll',mode);
  const r=await run(cmd,media);
  if(mode==='nested'){
    assert.equal(r.status,'confirmed',r.reason);
    assert.deepEqual(await page.evaluate(()=>window.pollDuration),['1','0','0']);
  }else{
    assert.equal(r.status,'error',r.reason);
    assert.deepEqual(await stats(),[0,0]);
  }
});
test('X waits until the MP4 upload finishes before accepting a stable video preview',async()=>{
  const {cmd,media}=await richFixture('video','progress');
  const r=await run(cmd,media);
  assert.equal(r.status,'confirmed',r.reason);
  assert.deepEqual(await stats(),[1,1]);
});
for(const [kind,changes] of [['poll',['choice','duration','audience']],['gallery',['order','initial-order']],['video',['movie']]]){
  test('native X '+kind+' verifies its own status',async()=>{
    const {cmd,media}=await richFixture(kind);
    const r=await run(cmd,media);
    assert.equal(r.status,'confirmed',r.reason);
    assert.equal(r.url,created);
    assert.deepEqual(await stats(),[1,1]);
    if(kind==='poll')assert.deepEqual(await page.evaluate(()=>window.pollDuration),['1','0','0']);
  });
  for(const change of changes){
    test('native X '+kind+' rejects changed '+change,async()=>{
      const {cmd,media}=await richFixture(kind,change);
      const r=await run(cmd,media);
      assert.equal(r.status,'error',r.reason);
      assert.deepEqual(await stats(),[change==='initial-order'?0:1,0]);
    });
  }
  test('native X '+kind+' incomplete receipt stays unknown',async()=>{
    const {cmd,media}=await richFixture(kind,'receipt');
    const r=await run(cmd,media);
    assert.equal(r.status,'unknown',r.reason);
    assert.deepEqual(await stats(),[1,1]);
  });
}
test('native X gallery verifies asset hashes before touching the composer',async()=>{
  const {cmd,media}=await richFixture('gallery');
  cmd.publish.Assets[1].Hash='0'.repeat(64);
  assert.equal((await run(cmd,media)).status,'error');
  assert.deepEqual(await stats(),[0,0]);
  assert.equal(await page.locator('[role="textbox"]').innerText(),'');
});

// A mock model can decline based on what it actually sees. An early
// rejection inside the extension must not make these tests pass.
async function declineOnDetail(detail){
  await page.evaluate(detail=>{
    const previous=window.publishPlanner;
    window.publishPlanner=request=>{
      const decision=previous(request);
      if(!request.page.summary.toLowerCase().includes(detail.toLowerCase()))return decision;
      window.agentStoppedAt=request.page;
      return {action:'stop',target:0};
    };
  },detail);
}
async function checkAgentStop(action){
  const observation=await page.evaluate(()=>window.agentStoppedAt);
  assert.ok(observation,'The agent should see and decline the conflicting details.');
  assert.ok(observation.options.some(o=>o.action===action),'The decision belongs to the agent.');
}
for(const [name,own,thread] of [['ordinary reply',false,false],['source link',true,false],['thread continuation',true,true]]){
  test('X guided reply can proceed without a heading for '+name,async()=>{
    const cmd=await replyFixture('ok',own,thread);
    await page.evaluate(()=>document.querySelector('#replyTo').parentElement.remove());
    await guide(['type','submit']);
    const result=await run({...cmd,agentic:true},undefined,true);
    assert.equal(result.status,'confirmed',result.reason);
    assert.equal(result.url,created);
    assert.equal(result.receipt,cmd.url);
    assert.deepEqual(await stats(),[1,1]);
    const pages=await page.evaluate(()=>window.steps);
    assert.deepEqual(pages.map(p=>p.format),Array(2).fill(thread?'thread':'comment'));
    assert.ok(pages.every(p=>p.summary.includes(cmd.url) && p.summary.includes('Testing in plain sight')));
    assert.ok(pages[0].options.some(o=>o.action==='type'));
    assert.ok(pages[1].options.some(o=>o.action==='submit'));
    assert.ok(!JSON.stringify(pages).includes(cmd.body));
  });
}
for(const [mode,detail] of [
  ['incomplete heading','Replying to'],['mentions in parent','@Lee'],
  ['group label','and 2 others'],['new display name','Jamie Sunshine'],
]){
  test('X guided reply lets the model act on '+mode,async()=>{
    const cmd=await replyFixture();
    await page.evaluate(mode=>{
      const recipient=document.querySelector('#replyTo');
      if(mode==='incomplete heading')recipient.remove();
      if(mode==='mentions in parent'){
        recipient.parentElement.remove();
        document.querySelector('[data-testid="tweetText"]').textContent+=' @Lee';
      }
      if(mode==='group label')recipient.after(' and 2 others');
      if(mode==='new display name')document.querySelector('[data-testid="User-Name"] a').textContent='Jamie Sunshine';
    },mode);
    await guide(['type','submit']);
    const targetText=mode==='mentions in parent'?cmd.targetText+' @Lee':cmd.targetText;
    const result=await run({...cmd,agentic:true,targetText},undefined,true);
    assert.equal(result.status,'confirmed',result.reason);
    assert.deepEqual([result.receipt,result.url],[cmd.url,created]);
    assert.deepEqual(await stats(),[1,1]);
    const pages=await page.evaluate(()=>window.steps);
    assert.equal(pages.length,2);
    assert.ok(pages.every(p=>p.summary.includes(detail) && p.summary.includes(cmd.url)));
    assert.ok(!JSON.stringify(pages).includes(cmd.body));
  });
}
for(const mode of ['split','accessible','outside','collapsed','offscreen','reveal','open','changed selectors']){
  test('X guided reply adapts to '+mode,async()=>{
    const cmd=await replyFixture();
    await page.evaluate(mode=>{
      const recipient=document.querySelector('#replyTo').parentElement;
      const box=document.querySelector('#box'),editor=document.querySelector('[role="textbox"]');
      const button=box.querySelector('button');
      if(mode==='split')recipient.innerHTML='<span>Replying</span><span>to</span><button><span>@</span><span>JaMie</span></button>';
      if(mode==='accessible'){recipient.remove();editor.setAttribute('aria-label','Reply to @Jamie');}
      if(mode==='outside'){
        const wrapper=document.createElement('section');
        box.before(wrapper);wrapper.append(recipient,box);
      }
      if(mode==='changed selectors'){
        editor.removeAttribute('data-testid');editor.setAttribute('aria-label','Post your reply');
        button.removeAttribute('data-testid');
      }
      if(mode==='collapsed'){
        button.hidden=true;recipient.hidden=true;
        editor.onfocus=()=>{button.hidden=false;recipient.hidden=false;};
      }
      if(mode==='offscreen')box.style.marginTop='1500px';
      if(mode==='reveal'||mode==='open'){
        box.hidden=true;
        if(mode==='reveal')window.addEventListener('scroll',()=>{box.hidden=false;});
        const orig=document.querySelector('article');
        if(mode==='reveal')orig.style.height='2100px';
        else{
          const trigger=document.createElement('button');
          trigger.dataset.testid='reply';trigger.textContent='Reply';
          trigger.onclick=()=>{box.hidden=false;};
          orig.append(trigger);
        }
      }
    },mode);
    const pre={collapsed:['focus'],offscreen:['scroll'],reveal:['scroll','scroll'],open:['open']}[mode]||[];
    await guide([...pre,'type','submit']);
    const result=await run({...cmd,agentic:true},undefined,true);
    assert.equal(result.status,'confirmed',result.reason);
    assert.equal(result.receipt,cmd.url);
    assert.deepEqual(await stats(),[1,1]);
  });
}
for(const mode of ['person','group','target','body','identity','author','status','denied','cancel','lost','wrong-parent']){
  test('X guided reply checks the final click and receipt on '+mode,async()=>{
    const cmd=await replyFixture(mode);
    await guide(['type','submit']);
    const result=await run({...cmd,agentic:true},undefined,true);
    const sent=['lost','wrong-parent'].includes(mode);
    assert.equal(result.status,sent?'unknown':'error',result.reason);
    assert.deepEqual(await stats(),[1,sent?1:0]);
    assert.ok(!result.receipt && !result.url);
  });
}
for(const [mode,detail] of [
  ['group','and 2 others'],['hidden group','@Sam'],['outside description','@Nick'],
  ['wrong link',origin+'/other'],['different accessible name','@Bob'],
]){
  test('X guided reply gives the model the option to decline on '+mode,async()=>{
    const cmd=await replyFixture();
    await page.evaluate(mode=>{
      const el=s=>document.querySelector(s),recipient=el('#replyTo'),editor=el('[role="textbox"]');
      if(mode==='group')recipient.insertAdjacentHTML('afterend',' and 2 others');
      if(mode==='outside description'){
        document.body.insertAdjacentHTML('beforeend','<span id="participants" hidden>Reply to @Nick</span>');
        editor.setAttribute('aria-describedby','participants');
      }
      if(mode==='hidden group')el('#box').setAttribute('aria-label','Replying to @Jamie and @Sam');
      if(mode==='wrong link')recipient.href='/Other';
      if(mode==='different accessible name')recipient.setAttribute('aria-label','Reply to @Bob');
    },mode);
    await guide(['type','submit']);
    await declineOnDetail(detail);
    const result=await run({...cmd,agentic:true},undefined,true);
    assert.equal(result.status,'error',result.reason);
    await checkAgentStop('type');
    assert.deepEqual(await stats(),[0,0]);
    assert.equal(await page.locator('[role="textbox"]').innerText(),'');
  });
}
for(const mode of ['unrelated composer','existing draft','another status',
  'duplicate editor','changed heading','early submit','stop','offline','account','text']){
  test('X guided reply never falls back to a script on '+mode,async()=>{
    const cmd=await replyFixture();
    await page.evaluate(mode=>{
      const el=s=>document.querySelector(s),recipient=el('#replyTo'),editor=el('[role="textbox"]');
      if(mode==='unrelated composer'){recipient.parentElement.remove();el('button').textContent='Post';}
      if(mode==='existing draft')editor.textContent='private draft';
      if(mode==='duplicate editor')editor.after(editor.cloneNode(true));
      if(mode==='another status')el('article').insertAdjacentHTML('afterend','<article data-testid="tweet">Other post</article>');
    },mode);
    await guide(mode==='early submit'?['submit']:mode==='stop'?['stop']:['type','submit'],mode);
    if(mode==='changed heading')await page.evaluate(()=>{
      const previous=window.publishPlanner;
      window.publishPlanner=msg=>{
        if(msg.page.step===2)document.querySelector('#replyTo').parentElement.remove();
        return previous(msg);
      };
    });
    const result=await run({...cmd,agentic:true},undefined,true);
    assert.equal(result.status,'error',result.reason);
    assert.deepEqual(await stats(),[0,0]);
  });
}
test('X guided reply inspection expands the post without exposing drafts through accessible labels',async()=>{
  const cmd=await replyFixture();
  const targetText='Context '.repeat(34)+'Details at the end of the post.';
  await page.evaluate(targetText=>{
    document.querySelector('[data-testid="tweetText"]').textContent=targetText;
    document.body.insertAdjacentHTML('beforeend',
      '<aside id="notes"><div contenteditable="true"><span id="private">Other draft text</span></div></aside>'+
      '<textarea id="elsewhere">Unsent message</textarea>'+
      '<span id="info" hidden>Conversation context</span>');
    const field=document.querySelector('[role="textbox"]');
    field.id='replyDraft';
    field.setAttribute('aria-describedby','info private notes elsewhere replyDraft');
  },targetText);
  await guide(['inspect','type','submit']);
  const result=await run({...cmd,agentic:true,targetText},undefined,true);
  assert.equal(result.status,'confirmed',result.reason);
  assert.deepEqual(await stats(),[1,1]);
  const pages=await page.evaluate(()=>window.steps);
  assert.ok(pages.every(p=>p.summary.includes('Conversation context') && p.summary.length<=1800));
  assert.doesNotMatch(pages[0].summary,/Details at the end/);
  assert.match(pages[1].summary,/Details at the end/);
  assert.doesNotMatch(JSON.stringify(pages),/Other draft text|Unsent message/);
  assert.ok(!JSON.stringify(pages).includes(cmd.body));
});
test('X guided reply shows the agent extra participants outside the draft',async()=>{
  const cmd=await replyFixture();
  await page.evaluate(()=>{
    document.querySelector('#replyTo').parentElement.remove();
    document.querySelector('article').insertAdjacentHTML('beforeend','<div>Replying to <a href="/ellen">@Ellen</a></div>');
  });
  await guide(['focus','inspect','type','submit']);
  await declineOnDetail('@Ellen');
  const result=await run({...cmd,agentic:true},undefined,true);
  assert.equal(result.status,'error',result.reason);
  await checkAgentStop('type');
  assert.deepEqual(await stats(),[0,0]);
  assert.equal(await page.locator('[role="textbox"]').innerText(),'');
});

// Simulate React replacing the field, its button or the whole conversation.
// Attach the fixture's handler to the fresh button, as the real SPA would.
async function replaceReply(stage,part='box',change=''){
  await page.evaluate(({stage,part,change})=>{
    const el=s=>document.querySelector(s), field='[role="textbox"]', send='[data-testid="tweetButtonInline"]';
    window.insertions=0;
    document.addEventListener('input',e=>{if(e.target.matches(field))window.insertions++;},true);
    function replace(){
      const handler=el(send).onclick;
      const node=el({box:'#box',button:send,editor:field,parent:'article',conversation:'[data-testid="primaryColumn"]',scope:'#box'}[part]);
      if(part==='scope'){
        const wrapper=document.createElement('section');
        node.before(wrapper);wrapper.append(node);
      }else{
        const replacement=node.cloneNode(true);
        if(change==='delay'){
          const anchor=document.createComment('remounting');
          node.replaceWith(anchor);
          setTimeout(()=>anchor.replaceWith(replacement),250);
          if(replacement.querySelector(send))replacement.querySelector(send).onclick=handler;
          return;
        }
        node.replaceWith(replacement);
        el(send).onclick=handler;
      }
      if(change==='restore'){
        const old=el(field).innerText;
        el(field).textContent='';
        setTimeout(()=>{el(field).textContent=old;},250);
      }
      if(change==='enabling'){
        const fresh=el(send);
        fresh.disabled=true;
        setTimeout(()=>{fresh.disabled=false;},250);
      }
      if(change==='heading delay'){
        const heading=el('#replyTo').parentElement;
        heading.hidden=true;
        setTimeout(()=>{heading.hidden=false;},250);
      }
      if(change==='stronger')el('#box').insertAdjacentHTML('afterbegin','<div>Replying to <a href="/Alex">@Alex</a></div>');
      if(change==='body')el(field).textContent='Different text';
      if(change==='empty')el(field).textContent='';
      if(change==='recipient')el('#replyTo').href='/Mallory';
      if(change==='multiple')el('#replyTo').after(' and @Other');
      if(change==='heading')el('#replyTo').parentElement.remove();
      if(change==='parent')el('time').parentElement.href='/Jamie/status/12345';
      if(change==='original')el('[data-testid="tweetText"]').textContent='A different parent.';
      if(change==='account')el('[data-testid="AppTabBar_Profile_Link"]').href='/Nick';
      if(change==='ambiguous')el('#box').after(el('#box').cloneNode(true));
      if(change==='duplicate')el('article').after(el('article').cloneNode(true));
      if(change==='quote')el('#box').insertAdjacentHTML('beforeend','<section data-testid="quoteTweet">Quote</section>');
      if(change==='button')el(send).innerText='Post';
    }
    if(stage==='permit'){
      const previous=window.onPermit;
      window.onPermit=()=>{previous();replace();};
    }else if(stage==='type'||stage==='submit'){
      const previous=window.publishPlanner;
      window.publishPlanner=request=>{
        const choice=previous(request);
        if(choice.action===stage)replace();
        return choice;
      };
    }else{
      el(field).addEventListener(stage,replace,{once:true});
    }
  },{stage,part,change});
}
for(const [stage,part,change='',kind='normal'] of [
  ['type','box'],['focus','editor'],['focus','box','delay'],['input','scope'],['input','button'],
  ['input','editor'],['input','box','restore'],['input','box','delay'],['input','conversation','','thread'],
  ['submit','box'],['submit','parent'],['submit','conversation','','source'],
  ['submit','box','enabling'],['input','conversation','stronger','source'],['submit','box','heading delay'],
  ['permit','editor'],['permit','button'],['permit','box','delay'],['permit','conversation','','source'],
  ['permit','box','enabling'],['permit','box','heading delay'],
]){
  test(['X can verify a replacement',part,'during',stage,change,kind].filter(Boolean).join(' '),async()=>{
    const cmd=await replyFixture('ok',kind!=='normal',kind==='thread');
    if(kind==='source')await page.evaluate(()=>document.querySelector('#replyTo').parentElement.remove());
    await guide(kind==='source'?['focus','inspect','type','submit']:['type','submit']);
    await replaceReply(stage,part,change);
    const result=await run({...cmd,agentic:true},undefined,true);
    assert.equal(result.status,'confirmed',result.reason);
    assert.deepEqual([result.receipt,result.url],[cmd.url,created]);
    assert.deepEqual(await stats(),[1,1]);
    assert.equal(await page.evaluate(()=>window.insertions),1);
    if(change==='stronger'){
      const pages=await page.evaluate(()=>window.steps);
      assert.doesNotMatch(pages.at(-2).summary,/Replying to/i);
      assert.match(pages.at(-1).summary,/Replying to/i);
    }
  });
}
for(const stage of ['type','focus','input']){
  test('X guided reply asks the model again when a link changes during '+stage,async()=>{
    const cmd=await replyFixture();
    await guide(['type',stage==='input'?'submit':'type','submit']);
    await declineOnDetail(origin+'/mallory');
    await replaceReply(stage,'conversation','recipient');
    const result=await run({...cmd,agentic:true},undefined,true);
    assert.equal(result.status,'error',result.reason);
    await checkAgentStop(stage==='input'?'submit':'type');
    assert.deepEqual(await stats(),[0,0]);
    assert.equal(await page.evaluate(()=>window.insertions),stage==='input'?1:0);
    assert.ok(!result.url && !result.receipt);
  });
}
for(const [stage,change] of [
  ['input','body'],['input','empty'],['input','ambiguous'],
  ['submit','duplicate'],['submit','parent'],['submit','heading'],['submit','button'],
  ['permit','multiple'],['permit','original'],['permit','recipient'],['permit','account'],
  ['permit','body'],['permit','quote'],
]){
  test('X refuses a replacement reply with changed '+change+' during '+stage,async()=>{
    const cmd=await replyFixture();
    await guide(['type','submit']);
    await replaceReply(stage,'conversation',change);
    const result=await run({...cmd,agentic:true},undefined,true);
    assert.equal(result.status,'error',result.reason);
    assert.deepEqual(await stats(),[stage==='permit'?1:0,0]);
    assert.equal(await page.evaluate(()=>window.insertions),1);
    assert.ok(!result.url && !result.receipt);
  });
}
test('X never resubmits after a replacement reply loses its receipt',async()=>{
  const cmd=await replyFixture('lost');
  await guide(['type','submit','submit']);
  await replaceReply('permit','box');
  const result=await run({...cmd,agentic:true},undefined,true);
  assert.equal(result.status,'unknown',result.reason);
  assert.deepEqual(await stats(),[1,1]);
  assert.equal(await page.evaluate(()=>window.insertions),1);
});
for(const mode of ['matching','source','unmanaged','not retrying','wrong draft','wrong parent','wrong recipient','posted']){
  test('X existing reply draft on retry – '+mode,async()=>{
    const cmd=await replyFixture(mode==='posted'?'duplicate':'ok',mode==='source');
    await page.evaluate(({mode,body})=>{
      const el=s=>document.querySelector(s);
      el('[role="textbox"]').textContent=mode==='wrong draft'?'Unsaved personal text':body;
      if(mode==='wrong recipient')el('#replyTo').href='/Mallory';
      if(mode==='wrong parent')el('[data-testid="tweetText"]').textContent='A different post';
      if(mode==='source')el('#replyTo').parentElement.remove();
      window.insertions=0;
      document.addEventListener('input',()=>window.insertions++);
    },{mode,body:cmd.body});
    await guide(mode==='source'?['focus','inspect','submit']:['submit']);
    if(mode==='wrong recipient')await declineOnDetail(origin+'/mallory');
    if(mode==='wrong parent')await declineOnDetail('A different post');
    const result=await run({...cmd,agentic:true,...(mode==='not retrying'?{}:{retry:true})},undefined,mode!=='unmanaged');
    const sent=['matching','source'].includes(mode);
    assert.equal(result.status,sent?'confirmed':'error',result.reason);
    if(mode==='wrong recipient'||mode==='wrong parent')await checkAgentStop('submit');
    assert.deepEqual(await stats(),sent?[1,1]:[0,0]);
    assert.equal(await page.evaluate(()=>window.insertions),0);
    if(sent)assert.deepEqual([result.receipt,result.url],[cmd.url,created]);
  });
}

for(const transient of [true,false])test('managed X feed dialog is left untouched · '+transient,async()=>{
  await fixture(home,tweet()+'<div role="dialog"><button id="leave">Close</button></div>');
  await page.evaluate(transient=>{
    window.touched=0;
    document.querySelector('#leave').onclick=()=>window.touched++;
    window.CircleFeed={read:async(cmd,adapter)=>{
      adapter.guard();
      return {status:'ok',items:[],reason:'clear'};
    }};
    if(transient)setTimeout(()=>document.querySelector('[role=dialog]').remove(),250);
  },transient);
  const r=await run({...read(),feed:{lane:'following',guided:true,deep:false,known:[]}},null,true);
  assert.equal(await page.evaluate(()=>window.touched),0);
  assert.equal(r.status,transient?'ok':'error',r.reason);
  if(!transient)assert.match(r.reason,/\[feed.dialog\]/);
  assert.deepEqual(await stats(),[0,0]);
});
