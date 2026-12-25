/* Offline LinkedIn identity fixtures. All pages are synthetic and use an
   isolated test transport. No credentials or live browser writes. */
'use strict';
const {test,before,after,beforeEach,afterEach} = require('node:test');
const assert = require('node:assert/strict');
const path = require('node:path');
const {chromium} = require('playwright');
const ext = path.join(__dirname,'../../Extension');
const base='https://www.linkedin.com';
const account=base+'/in/alex/';
const feed=base+'/feed/';
const id='c'.repeat(32);
const owner={id,installation:'fixture',account,type:'read',since:0,limit:1,source:'owner',url:account};
const header='<section data-view-name="profile-top-card"><h1>Alex Wu</h1><p class="text-body-medium break-words">Product leader</p>';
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
async function fixture(url,body) {
  await context.route('**/*',route=>route.request().url()===url ?
    route.fulfill({status:200,contentType:'text/html; charset=utf-8',body:'<!doctype html><main>'+body+'</main>'}):route.abort());
  await page.goto(url);
  await page.evaluate(()=>{
    const runtime={id:'fixture',onMessage:{addListener:fn=>{window.bridge=fn;}},
      sendMessage:()=>{throw Error('Unexpected write attempt.');}};
    Object.defineProperty(globalThis,'chrome',{configurable:true,value:{runtime}});
  });
  for (const file of ['protocol.js','linkedin.js']) await page.addScriptTag({path:path.join(ext,file)});
}
async function request(m,sender={id:'fixture'}) {
  return page.evaluate(({m,sender})=>new Promise(resolve=>{
    if (m.cmd) m.cmd.deadline=Date.now()+60000;
    if (!bridge(m,sender,resolve)) resolve({status:'refused'});
  }),{m,sender});
}
const probe=()=>request({op:'identity'});
const discover=()=>request({op:'discover'});
const memberNav='<nav><a href="/mynetwork/">My network</a><a href="/notifications/">Notifications</a></nav>';
test('discovery can open the account menu and wait for a rendered self link in a portal',async()=>{
  await fixture(feed,memberNav+'<article><button aria-haspopup="menu">Me</button></article>');
  await page.evaluate(()=>{
    document.querySelector('nav').insertAdjacentHTML('beforeend',
      '<button aria-controls="panel" aria-expanded="false">Me</button>');
    window.clicks=[];
    document.addEventListener('click',event=>clicks.push(event.target.outerHTML));
    document.querySelector('nav button').onclick=event=>{
      event.target.setAttribute('aria-expanded','true');
      setTimeout(()=>document.body.insertAdjacentHTML('beforeend',
        '<div id="panel" role="menu"><a style="display:contents" href="/in/AleX/?trk=nav"><span>View Profile</span></a></div>'),90);
    };
  });
  assert.equal((await probe()).account,'');
  assert.equal((await request({op:'discover'},{id:'fixture',tab:{id:5}})).status,'refused');
  assert.equal(await page.evaluate(()=>clicks.length),0);
  const [a,b]=await Promise.all([discover(),discover()]);
  assert.equal(a.account,account);
  assert.equal(b.account,account);
  assert.equal(a.signedIn,true);
  assert.equal((await probe()).account,account);
  assert.equal(await page.evaluate(()=>clicks.length),1);
  await page.evaluate(()=>document.querySelector('#panel').insertAdjacentHTML('beforeend','<a href="/in/riley/">Other</a>'));
  assert.equal((await discover()).conflict,true);
  assert.equal((await probe()).account,'');
});
test('a profile heading is only a hint with private navigation, never an identity on its own',async()=>{
  await fixture(account,header+'</section><nav><a href="/notifications/">Notifications</a></nav>');
  assert.equal((await discover()).signedIn,false);
  assert.equal((await discover()).profileHint,undefined);
  await page.evaluate(()=>document.querySelector('nav').insertAdjacentHTML('beforeend','<a href="/messaging/">Messaging</a>'));
  assert.deepEqual(await discover(),{account:'',signedIn:true,profileHint:account,interrupted:false});
  assert.equal((await probe()).account,'');
  await page.evaluate(()=>document.querySelector('nav').insertAdjacentHTML('beforeend',
    '<a aria-label="View my profile" href="/in/other/">My profile</a>'));
  assert.equal((await discover()).profileHint,undefined);
  assert.equal((await discover()).account,base+'/in/other/');
});
test('discovery never clicks a lookalike link, form, post button or hidden control',async()=>{
  await fixture(feed,memberNav+'<nav><a role="button" aria-haspopup="menu" href="/in/other/">Me</a>'+
    '<form><button aria-haspopup="menu">Me</button></form><button hidden aria-label="Me" aria-haspopup="menu">Me</button></nav>'+
    '<article><nav><button aria-haspopup="menu">Me</button></nav></article>'+
    '<div style="opacity:0" class="global-nav__me"><a href="/in/other/">Not displayed</a></div>');
  await page.evaluate(()=>{window.clicks=0;document.onclick=event=>{event.preventDefault();window.clicks++;};});
  assert.equal((await discover()).account,'');
  assert.equal(await page.evaluate(()=>window.clicks),0);
  await page.evaluate(()=>document.querySelector('nav').insertAdjacentHTML('beforeend','<button aria-haspopup="menu">Me</button><input type="password">'));
  const login=await discover();
  assert.equal(login.signedOut,true);
  assert.equal(login.signedIn,false);
  assert.equal(await page.evaluate(()=>window.clicks),0);
});
test('a clickable top-card heading and private controls support background profile reading',async()=>{
  await fixture(account,'<section data-view-name="profile-top-card">'+
    '<button><h2>Alex Wu</h2></button><p>Builds developer tools</p>'+
    '<button data-view-name="profile-top-card-add-section">Add section</button></section>');
  await page.evaluate(()=>Object.defineProperty(document,'hidden',{value:true}));
  assert.equal((await probe()).account,account);
  assert.equal((await request({op:'run',cmd:owner})).status,'paused');
  const result=await request({op:'run',cmd:owner,managed:true});
  assert.equal(result.status,'ok',result.reason);
  assert.equal(result.items[0]?.text,'Name: Alex Wu\nHeadline: Builds developer tools');
});
test('a classless member card and a display-contents main can identify an owner',async()=>{
  await fixture(account,'<section><button><h2>Alex Wu</h2></button><p>Builds developer tools</p>'+
    '<button aria-label="Edit intro">Edit</button></section><section><h2>About</h2>Experiments.</section>');
  await page.evaluate(()=>document.querySelector('main').style.display='contents');
  assert.equal((await probe()).account,account);
  const result=await request({op:'run',cmd:owner,managed:true});
  assert.equal(result.status,'ok',result.reason);
  assert.equal(result.items[0]?.text,'Name: Alex Wu\nHeadline: Builds developer tools\nAbout: Experiments.');
});
test('private nav can expose profile hints even when routes use subpages or data markers',async()=>{
  await fixture(account,'<nav><a href="/mynetwork/grow/">My network</a>'+
    '<button data-view-name="nav-my-network">Invitations</button></nav>'+header+'</section>');
  assert.equal((await discover()).signedIn,false);
  await page.evaluate(()=>document.querySelector('nav button').dataset.viewName='nav-notifications');
  assert.equal((await discover()).profileHint,account);
  await page.evaluate(()=>document.querySelector('nav button').style.display='none');
  assert.equal((await discover()).profileHint,undefined);
});
test('a managed writing scan accepts a verified activity reference and rejects conflicting or quoted IDs',async()=>{
  const url=account+'recent-activity/posts/';
  const article=(body,id,more='')=>'<article><a data-view-name="feed-actor-name" style="display:contents" href="/in/Alex/"><span>Alex Wu</span></a>'+
    '<div data-view-name="feed-commentary">'+body+'</div>'+
    '<a href="/analytics/post-summary/urn%3Ali%3Aactivity%3A'+id+'/">View analytics</a>'+more+'</article>';
  await fixture(url,article('Conflicting','123456','<a href="/feed/update/urn:li:activity:654321/">Other</a>')+
    article('Quoted','123457','<div data-view-name="feed-mini-update">Different post</div>')+
    article('Author’s own words','123458'));
  await page.evaluate(()=>Object.defineProperty(document,'hidden',{value:true}));
  const result=await request({op:'run',cmd:{...owner,url,source:'own'},managed:true,ownerProof:id});
  assert.equal(result.status,'ok',result.reason);
  assert.deepEqual(result.items.map(x=>[x.kind,x.url,x.text]),[['own',base+'/feed/update/urn:li:activity:123458/','Author’s own words']]);
});
test('managed background reads distinguish failed verification from user intervention',async()=>{
  await fixture(account,header+'</section>');
  await page.evaluate(()=>Object.defineProperty(document,'hidden',{value:true}));
  const failed=await request({op:'run',cmd:owner,managed:true});
  assert.equal(failed.status,'error',failed.reason);
  assert.match(failed.reason,/Cannot verify/);
  await page.evaluate(()=>dispatchEvent(new PointerEvent('pointerdown')));
  const reading=request({op:'run',cmd:owner,managed:true,ownerProof:id});
  await page.waitForTimeout(120);
  await page.mouse.click(100,300);
  const result=await reading;
  assert.equal(result.status,'paused',result.reason);
  assert.equal(result.items.length,0);
  assert.equal((await discover()).interrupted,true);
});
test('managed:true never lifts visibility or identity checks for writes',async()=>{
  await fixture(feed,'<a href="/in/alex/" aria-label="View my profile">Me</a>');
  await page.evaluate(()=>Object.defineProperty(document,'hidden',{value:true}));
  const cmd={id,installation:'fixture',account,type:'execute',kind:'post',approved:Date.now(),url:feed,
    body:'No one will see this.',altText:'A poster.',imageSHA256:'a'.repeat(64)};
  const result=await request({op:'run',cmd,managed:true,ownerProof:id});
  assert.equal(result.status,'error');
  assert.match(result.reason,/no longer supervised/);
});
test('owner-only controls verify a redirected profile, never a link contributed in About',async()=>{
  await fixture(base+'/in/Alex?trk=nav',header+'</section>'+
    '<section id="about"><a href="/in/Alex/edit/intro/">Learn more</a></section>');
  assert.equal((await probe()).account,'');
  await page.evaluate(()=>document.querySelector('section').insertAdjacentHTML('beforeend',
    '<a aria-label="Edit intro" href="/in/Alex/edit/intro/">Edit</a>'));
  assert.equal((await probe()).account,account);
  await page.evaluate(()=>document.querySelector('a').href='/in/someone/edit/intro/');
  assert.equal((await probe()).account,'');
});
test('modern owner profile plus a different Me identity creates a conflict',async()=>{
  await fixture(account,header.replace('<h1>','<div role="heading" aria-level="1">').replace('</h1>','</div>')+
    '<button aria-label="Edit intro">Edit</button></section><a data-view-name="nav-settings__view-profile" href="/in/different">Me</a>');
  const state=await probe();
  assert.equal(state.conflict,true);
  assert.equal(state.account,'');
  assert.equal((await request({op:'run',cmd:owner,ownerProof:id})).status,'paused');
});
test('analytics card and composer avatar are eligible self links, post links and logins are not',async()=>{
  await fixture(feed,'<article><a aria-label="View my profile" href="/in/foreign/">Post</a></article>'+
    '<aside><a href="/in/Alex/"><h2>Alex Wu</h2></a><a href="/analytics/profile-views/">Profile viewers</a></aside>');
  assert.equal((await probe()).account,account);
  await page.evaluate(()=>document.querySelector('aside').remove());
  assert.equal((await probe()).account,'');
  await page.evaluate(()=>document.querySelector('main').insertAdjacentHTML('afterbegin',
    '<div class="share-box-feed-entry__top-bar"><a href="/in/ALEX">Avatar</a></div>'));
  assert.equal((await probe()).account,account);
  await page.evaluate(()=>document.querySelector('main').insertAdjacentHTML('afterbegin','<input type="password">'));
  assert.equal((await probe()).signedOut,true);
  assert.equal((await probe()).account,'');
});
test('visible profile can only be read with a valid worker attestation when its self link is absent',async()=>{
  await fixture(base+'/in/%41lex?trk=me',header+'</section>');
  assert.equal((await probe()).account,'');
  for(const proof of [null,'b'.repeat(32)]) {
    const res=await request({op:'run',cmd:owner,ownerProof:proof});
    assert.notEqual(res.status,'ok');
    assert.equal(res.items.length,0);
  }
  const msg={op:'run',cmd:owner,ownerProof:id};
  assert.equal((await request(msg,{id:'fixture',tab:{id:5}})).status,'refused');
  const res=await request(msg);
  assert.equal(res.status,'ok',res.reason);
  assert.equal(res.items[0].profile,account);
  assert.equal(res.items[0].text,'Name: Alex Wu\nHeadline: Product leader');
});
test('attestation cannot read another profile, feed or write to a contact',async()=>{
  const other=base+'/in/other/';
  await fixture(other,header+'</section>');
  const direct={id,installation:'fixture',account,type:'execute',kind:'message',approved:Date.now(),
    profile:other,url:other,author:'Someone',body:'This should never be sent.'};
  for (const cmd of [owner,{...owner,source:'profile',url:other},{...owner,source:'feed',url:feed},direct]) {
    const res=await request({op:'run',cmd,ownerProof:id});
    assert.notEqual(res.status,'ok');
    assert.match(res.reason,/Tab changed|Cannot verify/);
  }
});
test('redirect normalization only accepts the owner profile and own activity routes',async()=>{
  await fixture(feed,'');
  const cases=[
    [account,'owner',true],[base+'/in/ALeX','owner',true],[base+'/in/%41lex/?trk=nav','owner',true],
    [base+'/in/me/','owner',false],[base+'/in/other/','owner',false],
    [account+'recent-activity/','own',true],[account+'recent-activity/all','own',true],
    [base+'/in/Alex/recent-activity/posts/?source=home','own',true],
    [account+'recent-activity/comments/','own',false],[account+'recent-activity/posts/','owner',false],
    [account+'recent-activity/posts/','profile',false],['https://x.com/in/alex/','owner',false],
    [base+'/in/alex%2Frecent-activity/','owner',false]
  ];
  for (const [url,source,ok] of cases)
    assert.equal(await page.evaluate(p=>CircleBridge.ownerRoute(...p),[url,source,account]),ok,url);
});

const verifiedCard=header+'<button aria-label="Edit intro">Edit</button></section>';
function managedOwner(){
  return request({op:'run',cmd:owner,managed:true});
}
test('a late owner control is verified before reading the hydrated card',async()=>{
  await fixture(account,header+'</section>');
  assert.equal((await probe()).account,'');
  await page.evaluate(()=>setTimeout(()=>{
    document.querySelector('section').insertAdjacentHTML('beforeend','<button aria-label="Edit intro">Edit</button>');
  },240));
  const result=await managedOwner();
  assert.equal(result.status,'ok',result.reason);
  assert.equal(result.items[0]?.text,'Name: Alex Wu\nHeadline: Product leader');
});
test('managed reader uses visible text in display-contents headings, nested headlines and sections',async()=>{
  await fixture(account,'<section data-view-name="profile-top-card">'+
    '<div><button><h2><span style="display:contents">Alex Wu</span></h2></button></div>'+
    '<div><p><span style="display:contents">Builds developer tools</span></p></div>'+
    '<button aria-label="Edit intro">Edit</button></section>'+
    '<div role="region" aria-label="About" style="display:contents"><h2>About</h2>'+
    '<span style="display:contents">Independent research</span><p hidden>Private</p></div>'+
    '<article><h1>Another member</h1><section><h2>Education</h2>Post content</section></article>');
  assert.equal((await probe()).account,account);
  const result=await managedOwner();
  assert.equal(result.status,'ok',result.reason);
  assert.equal(result.items[0]?.text,'Name: Alex Wu\nHeadline: Builds developer tools\nAbout: Independent research');
});
test('a same-member SPA remount drops provisional text and reads the new main from scratch',async()=>{
  await fixture(account,verifiedCard+'<section><h2>About</h2>Old context</section>');
  await page.evaluate(card=>{
    setTimeout(()=>{
      document.querySelector('main').remove();
      setTimeout(()=>document.body.insertAdjacentHTML('beforeend','<main>'+
        card.replace('Product leader','Founder')+'<section><h2>Experience</h2>New team</section></main>'),330);
    },100);
  },verifiedCard);
  const result=await managedOwner();
  assert.equal(result.status,'ok',result.reason);
  assert.equal(result.items[0]?.text,'Name: Alex Wu\nHeadline: Founder\nExperience: New team');
});
test('a managed owner scan tolerates cleanup of tracking parameters on the same profile',async()=>{
  await fixture(base+'/in/Alex?trk=nav&trackingId=test',verifiedCard);
  await page.evaluate(()=>setTimeout(()=>history.replaceState(null,'','/in/alex/'),100));
  const result=await managedOwner();
  assert.equal(result.status,'ok',result.reason);
  assert.equal(result.items[0]?.profile,account);
});
for (const [mode,destination] of [['new member','/in/other/'],['other query','/in/alex/?view=other'],['new surface','/in/alex/recent-activity/posts/']]){
  test('a managed owner read rejects navigation to '+mode,async()=>{
    await fixture(account,verifiedCard);
    await page.evaluate(destination=>setTimeout(()=>history.replaceState(null,'',destination),100),destination);
    const result=await managedOwner();
    assert.equal(result.status,'error',result.reason);
    assert.deepEqual(result.items,[]);
    assert.match(result.reason,/Tab changed/);
  });
}
for(const mode of ['changed title','conflicting identity']){
  test('a remounted main cannot authorize a '+mode,async()=>{
    await fixture(account,verifiedCard);
    await page.evaluate(({mode,card})=>setTimeout(()=>{
      const body=mode==='changed title'?card.replace('Alex Wu','Bob'):
        card+'<a data-view-name="nav-me-view-profile" href="/in/other/">Other</a>';
      document.querySelector('main').outerHTML='<main>'+body+'</main>';
    },100),{mode,card:verifiedCard});
    const result=await managedOwner();
    assert.deepEqual(result.items,[]);
    assert.match(result.reason,/changed/);
  });
}
test('authored timeline verifies modern feed cards and rejects ambiguous activity IDs and bylines',async()=>{
  const url=account+'recent-activity/posts/';
  const article=(id,body,extra='')=>'<div data-view-name="feed-update-v2" style="display:contents" data-activity-id="'+id+'">'+
    '<a data-view-name="feed-actor-profile-link" href="/in/Alex/">Alex Wu</a>'+
    '<div class="feed-shared-inline-show-more-text">'+body+'</div>'+extra+'</div>';
  await fixture(url,article('133321','Foreign','<a data-view-name="feed-actor-name" href="/in/other/">Other</a>')+
    article('133322','Conflicting','<a href="/analytics/post-summary/urn%3Ali%3Aactivity%3A987656/">Analytics</a>')+
    article('133325','Only a reaction').replace(/(<a [^>]+>Alex Wu<\/a>)/,'<div data-view-name="feed-header">$1</div>')+
    article('133323','Original text'));
  const result=await request({op:'run',cmd:{...owner,url,source:'own'},managed:true,ownerProof:id});
  assert.equal(result.status,'ok',result.reason);
  assert.deepEqual(result.items.map(x=>[x.kind,x.url,x.text]),[['own',base+'/feed/update/urn:li:activity:133323/','Original text']]);
});

test('LinkedIn notification rows pair the visible name with a single member without treating it as public content',async()=>{
  const url=base+'/notifications/';
  const row=(profile,more='',extra='')=>'<div><a href="/in/'+profile+'/"><span>Member photo</span></a>'+
    '<div><span>Jamie Lane</span> <span>reposted an article</span></div><div>2h</div>'+extra+
    '<button aria-label="More options"><svg aria-hidden="true"></svg></button><a href="/feed/'+more+'">View</a></div>';
  await fixture(url,memberNav+'<div class="global-nav__me"><a href="'+account+'">Me</a></div>'+
    row('jamie')+row('ambiguous','','<a href="/in/someone/">Different person</a>')+
    '<aside>'+row('suggestion')+'</aside><form>'+row('other')+'</form>');
  const r=await request({op:'run',managed:true,cmd:{...owner,source:'notifications',limit:1,url}});
  assert.equal(r.status,'ok',r.reason);
  assert.equal(r.items.length,1);
  assert.equal(r.items[0].kind,'notification');
  assert.equal(r.items[0].author,'Jamie Lane');
  assert.equal(r.items[0].profile,base+'/in/jamie/');
  assert.equal(r.items[0].url,base+'/in/jamie/');
  assert.equal(r.items[0].date,'');
  assert.ok(!r.items[0].public);
  assert.equal(r.items[0].text,'Jamie Lane reposted an article');
});

test('a managed notification sample is returned before the transport deadline expires',async()=>{
  const url=base+'/notifications/';
  await fixture(url,memberNav+'<div class="global-nav__me"><a href="'+account+'">Me</a></div>'+
    '<div><a href="/in/jamie/">Member photo</a><span>Jamie Lane</span> <span>reposted an article</span>'+
    '<button aria-label="More options">…</button><a href="/feed/">View</a></div>');
  const r=await page.evaluate(cmd=>new Promise(resolve=>{
    cmd.deadline=Date.now()+1200;
    if(!bridge({op:'run',managed:true,cmd},{id:'fixture'},resolve))resolve({status:'refused'});
  }),{...owner,source:'notifications',limit:500,url});
  assert.equal(r.status,'ok',r.reason);
  assert.match(r.reason,/Partial coverage/);
  assert.deepEqual(r.items.map(item=>item.author),['Jamie Lane']);
});

test('LinkedIn personal analytics sidebar needs multiple self links and both private routes',async()=>{
  await fixture(feed,'<section aria-label="Sidebar"><a href="/in/Alex/">Premium</a>'+
    '<a href="/in/alex/">View Alex Wu’s profile</a><a href="/me/profile-views/">Profile viewers</a>'+
    '<a href="/dashboard/">Dashboard</a><a href="/analytics/creator/content/">Post impressions</a></section>');
  assert.equal((await probe()).account,account);
  await page.evaluate(()=>document.querySelector('section a').href='/in/another/');
  assert.equal((await probe()).conflict,true);
  await page.evaluate(()=>document.querySelector('[href="/dashboard/"]').remove());
  assert.equal((await probe()).account,'');
});

test('compact personal analytics sidebar proves a rendered repeated owner only in private navigation',async()=>{
  const card='<div><a href="/analytics/profile-views">Views</a><a href="/analytics/creator/content">Stats</a>'+
    '<a href="/in/alex/"><span>Alex</span></a><a href="/in/alex/">Profile</a></div>';
  await fixture(feed,card);
  assert.equal((await probe()).account,'');
  await page.evaluate(nav=>document.body.insertAdjacentHTML('beforeend',nav),memberNav);
  assert.equal((await probe()).account,account);
  await page.evaluate(()=>document.querySelector('div a:last-child').href='/in/other/');
  assert.equal((await probe()).conflict,true);
});

test('personal menu with a name only trusts a profile from the open menu',async()=>{
  await fixture(account+'recent-activity/all/',memberNav);
  await page.evaluate(()=>{
    document.querySelector('nav').insertAdjacentHTML('beforeend',
      '<button aria-controls="panel" aria-expanded="false" aria-label="Alex Wu Me"></button>');
    document.querySelector('nav button').onclick=event=>{
      event.target.setAttribute('aria-expanded','true');
      document.body.insertAdjacentHTML('beforeend','<div id="panel" role="menu"><a href="/in/other/">Other</a></div>');
    };
  });
  assert.equal((await probe()).account,'');
  assert.equal((await discover()).account,base+'/in/other/');
});
test('private activity proof requires two own analytics links and private navigation',async()=>{
  const entry=(id)=>'<div role="listitem"><h2>Feed post</h2>'+
    '<a href="/in/alex/">Alex</a><a href="/in/alex/">Alex</a>'+
    '<div data-testid="expandable-text-box">My visible example.</div>'+
    '<a href="/analytics/post-summary/urn:li:activity:'+id+'/">View analytics</a></div>';
  await fixture(account+'recent-activity/all/',memberNav+'<aside><a href="/mynetwork/network-manager/people-follow/followers/">Followers</a></aside>'+
    entry(1234567890)+entry(1234567890));
  await page.evaluate(()=>document.body.prepend(document.querySelector('aside')));
  assert.equal((await probe()).account,'');
  await page.evaluate(()=>document.querySelector('main div:last-child a:last-child').href='/analytics/post-summary/urn:li:activity:1234567891/');
  assert.equal((await probe()).account,account);
  await page.evaluate(()=>document.body.insertAdjacentHTML('beforeend','<a href="/in/other/" aria-label="View my profile">Other</a>'));
  assert.equal((await probe()).conflict,true);
  await page.evaluate(()=>{ document.body.lastElementChild.remove();document.querySelector('aside').remove(); });
  assert.equal((await probe()).account,'');
});
