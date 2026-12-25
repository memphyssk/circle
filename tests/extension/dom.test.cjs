/*
 * Offline-only Chromium integration fixtures. Requires Playwright (test only).
 * Optionally set CHROMIUM_PATH to an installed Chromium executable.
 * A local fixture answers every document request, with networking disabled.
 */
'use strict';
const {test,before,after,beforeEach,afterEach} = require('node:test');
const assert = require('node:assert/strict');
const path = require('node:path');
const crypto = require('node:crypto');
const {chromium} = require('playwright');
const ext = path.join(__dirname,'../../Extension');
const base = 'https://www.linkedin.com';
const account = base+'/in/alex/';
const feed = base+'/feed/';
const post = feed+'update/urn:li:activity:1234567890/';
const valid = {id:'a'.repeat(32),installation:'fixture',account};
const html = (body) => `<!doctype html><meta charset="utf-8"><style>
  body{font:15px system-ui} [contenteditable]{padding:6px;border:1px solid grey}
  img{width:24px;height:24px} article{padding:10px}</style>
  <div class="global-nav__me"><a id="actor" href="/in/alex/">Signed-in profile</a></div>
  <main>${body}</main>`;
const article = (id='1234567890', author='Jamie', profile='jamie',body='Progress today.') =>
  `<article data-urn="urn:li:activity:${id}">
    <a class="update-components-actor__meta-link" href="/in/${profile}/">${author}</a>
    <div class="feed-shared-text">${body}</div>
  </article>`;
const comment = {...valid,type:'execute',kind:'comment',url:post,body:'Good result!',
  targetText:'Progress today.',author:'Jamie'};
const read = {...valid,type:'read',source:'feed',url:feed,since:Date.parse('2025-01-01'),limit:2};
let browser,context,page;
before(async()=>{
  browser = await chromium.launch({executablePath:process.env.CHROMIUM_PATH || undefined,
    headless:true,args:['--disable-gpu','--disable-background-networking']});
});
after(async()=>{ await browser?.close(); });
beforeEach(async()=>{
  context = await browser.newContext({offline:true,serviceWorkers:'block'});
  page = await context.newPage();
});
afterEach(async()=>await context.close());

async function fixture(url,content) {
  await context.route('**/*',route => route.request().url() === url
    ? route.fulfill({status:200, contentType:'text/html',body:html(content)})
    : route.abort());
  await page.goto(url);
  await page.evaluate(() => {
    window.submits = 0;
    window.permits = 0;
    // Replace extension messaging exclusively in the synthetic page.
    const stub = {id:'circle-fixture',
      onMessage:{addListener:fn => { window.bridge=fn; }},
      sendMessage:async msg=>{
        if (msg.op !== 'permit') return false;
        window.permits++;
        window.beforeSend?.();
        return window.deny !== true;
      }};
    Object.defineProperty(globalThis,'chrome',{configurable:true,value:{runtime:stub}});
  });
  for (const file of ['protocol.js','linkedin.js']) await page.addScriptTag({path:path.join(ext,file)});
}
async function run(command,media) {
  return page.evaluate(({command,media}) => new Promise(resolve=>{
    command.deadline = Date.now()+30000;
    const pending = window.bridge({op:'run',cmd:command,media},{id:'circle-fixture'},resolve);
    if (!pending) resolve({status:'refused'});
  }), {command,media});
}
async function commentsFixture(mode='ok'){
  await fixture(post, article().replace('</article>',`
    <div class="comments-comment-box">
      <div role="textbox" class="ql-editor" contenteditable="true"></div>
      <button class="comments-comment-box__submit-button">Comment</button>
    </div></article>`));
  await page.evaluate(mode=>{
    const actor = document.querySelector('#actor');
    const target = document.querySelector('article');
    const box = document.querySelector('[role=textbox]');
    document.querySelector('button').onclick=()=>{
      window.submits++;
      if(mode==='missing-receipt'){actor.href='/in/other/';return;}
      target.insertAdjacentHTML('beforeend',`<section class="comments-comment-item"
        data-urn="urn:li:comment:(activity:1234567890,87654321)">
        <a class="comments-post-meta__profile-link" href="/in/alex/">Alex</a>
        <div class="comments-comment-item__main-content"></div></section>`);
      document.querySelector('.comments-comment-item__main-content').innerText=box.innerText;
    };
    if(mode==='account-change') window.beforeSend=()=>{actor.href='/in/other/';};
    if(mode==='target-change') window.beforeSend=()=>{target.dataset.urn='urn:li:activity:1234567899';};
    if(mode==='edited-text') window.beforeSend=()=>{box.innerText='Altered';};
    if(mode==='denied') window.deny=true;
  },mode);
}
test('feed skips old pinned content, deduplicates items and leaves unknown dates blank',async()=>{
  await fixture(feed,article('5321000').replace('</article>','<time datetime="2020-05-01T10:00:00Z">Old</time></article>')
    +article()+article()+article('2345678','Alex','alex','Own words.'));
  const res=await run(read);
  assert.equal(res.status,'ok',res.reason);
  assert.deepEqual(res.items.map(x=>[x.kind,x.date]),[['post',''],['own','']]);
  assert.equal(res.items[0].url,post);
});
test('a recognized feed with only older items completes with no new evidence',async()=>{
  await fixture(feed,article('5321000').replace('</article>','<time datetime="2020-05-01T10:00:00Z">Old</time></article>'));
  const res=await run(read);
  assert.equal(res.status,'ok',res.reason);
  assert.deepEqual(res.items,[]);
});
test('own activity excludes other writers and distinguishes reshares',async()=>{
  const url=account+'recent-activity/all/';
  await fixture(url,article()+article('3456789','Alex','alex','Shared.')
    .replace('</article>','<div class="feed-shared-update-v2__reshared-content">Quote</div></article>')
    +article('4567890','Alex','alex','Own words.'));
  const res=await run({...read,source:'own',url});
  assert.deepEqual(res.items.map(x=>x.kind),['reshare','own']);
});
test('notification and profile evidence have stable destination URLs', async()=>{
  const url=base+'/notifications/';
  await fixture(url,`<div class="nt-card" data-id="17"><a href="/in/jamie/"><strong>Jamie</strong></a> changed jobs.</div>`);
  const result=await run({...read,url,source:'notifications',limit:1});
  assert.equal(result.items[0].kind,'notification');
  assert.equal(result.items[0].url,base+'/in/jamie/');
});
test('profile headline comes from exact profile route',async()=>{
  const url=base+'/in/jamie/';
  await fixture(url,'<h1>Jamie</h1><div class="text-body-medium break-words">Product design</div>');
  const res=await run({...read,url,source:'profile',limit:1});
  assert.equal(res.items[0].profile,url);
  assert.equal(res.items[0].text,'Product design');
});
test('a real user gesture yields the tab and stops reading',async()=>{
  await fixture(feed,article());
  await page.mouse.click(10,200);
  const res=await run(read);
  assert.equal(res.status,'paused');
  assert.equal(await page.evaluate(()=>window.scrollY),0);
});
test('confirm a single approved comment only with matching permalink and body',async()=>{
  await commentsFixture();
  const result=await run(comment);
  assert.equal(result.status,'confirmed',result.reason);
  assert.equal(result.url,post);
  assert.equal(new URL(result.receipt).searchParams.get('commentUrn'),'urn:li:comment:(activity:1234567890,87654321)');
  assert.equal(await page.evaluate(()=>window.submits),1);
});
for (const mode of ['account-change','target-change','edited-text','denied']) {
  test('block comment before submission on '+mode,async()=>{
    await commentsFixture(mode);
    const result=await run(comment);
    assert.equal(result.status,'error',result.reason);
    assert.equal(await page.evaluate(()=>window.submits),0);
    assert.equal(await page.evaluate(()=>window.permits),1);
  });
}
test('lost confirmation is unknown, with no second click',async()=>{
  await commentsFixture('missing-receipt');
  const result=await run(comment);
  assert.equal(result.status,'unknown',result.reason);
  assert.equal(await page.evaluate(()=>window.submits),1);
});
test('LinkedIn agent opens the verified top-level editor, types and checks the new comment ID',async()=>{
  await commentsFixture();
  await page.evaluate(()=>{
    const box=document.querySelector('.comments-comment-box');
    box.hidden=true;
    box.insertAdjacentHTML('beforebegin','<button class="comment-button">Comment</button>');
    document.querySelector('.comment-button').onclick=()=>box.hidden=false;
  });
  await publisher(['inspect','open','focus','type','submit']);
  const result=await run({...comment,agentic:true,profile:base+'/in/jamie/'});
  assert.equal(result.status,'confirmed',result.reason);
  assert.equal(result.url,post);
  assert.equal(new URL(result.receipt).searchParams.get('commentUrn'),'urn:li:comment:(activity:1234567890,87654321)');
  assert.deepEqual(await page.evaluate(()=>[window.permits,window.submits]),[1,1]);
});
test('LinkedIn agent posts an approved source-link comment on the exact signed-in parent',async()=>{
  await commentsFixture();
  await page.evaluate(()=>{const owner=document.querySelector('.update-components-actor__meta-link');owner.href='/in/alex/';owner.innerText='Alex';});
  await publisher(['type','submit']);
  const body='https://example.org/study';
  const result=await run({...comment,agentic:true,author:account,body});
  assert.equal(result.status,'confirmed',result.reason);
  assert.equal(result.url,post);
  assert.equal(await page.locator('.comments-comment-item__main-content').innerText(),body);
  assert.deepEqual(await page.evaluate(()=>[window.permits,window.submits]),[1,1]);
});
for(const mode of ['denied','target-change','account-change','edited-text','stop','change','page','duplicate','missing-receipt']){
  test('LinkedIn agent guards top-level comment against '+mode,async()=>{
    await commentsFixture(mode);
    if(mode==='page')await page.evaluate(()=>document.querySelector('.comments-comment-box')
      .insertAdjacentHTML('afterbegin','<a href="/company/another/">An organization</a>'));
    if(mode==='duplicate')await page.evaluate(()=>document.querySelector('article').insertAdjacentHTML('beforeend',
      '<section class="comments-comment-item"><a class="comments-post-meta__profile-link" href="/in/alex/">Alex</a>'+
      '<div class="comments-comment-item__main-content">Good result!</div></section>'));
    await publisher(['type',mode==='stop'?'stop':'submit'],mode);
    const result=await run({...comment,agentic:true});
    assert.equal(result.status,mode==='missing-receipt'?'unknown':'error',result.reason);
    assert.deepEqual(await page.evaluate(()=>[window.permits,window.submits]),
      [Number(!['stop','change','page','duplicate'].includes(mode)),Number(mode==='missing-receipt')]);
  });
}

async function mediaFixture(){
  await fixture(feed,`<button class="share-box-feed-entry__trigger">Start a post</button>
    <div role="dialog" hidden>
      <a aria-label="View my profile" href="/in/alex/">Alex</a>
      <div aria-label="Post to Anyone">Public</div>
      <div role="textbox" contenteditable="true"></div>
      <input type="file" accept="image/png,image/jpeg">
      <button id="alt">Add alt text</button>
      <div id="options" hidden><textarea aria-label="Alternative description"></textarea>
        <button id="save">Save</button></div>
      <button class="share-actions__primary-action">Post</button>
    </div>`);
  const part=await page.evaluate(()=>{
    const find=selector=>document.querySelector(selector);
    const dlg=find('[role=dialog]');
    find('button').onclick=()=>dlg.hidden=false;
    const input=find('input');
    const image=new Image();
    input.onchange=()=>{
      image.src=URL.createObjectURL(input.files[0]);
      dlg.append(image);
    };
    find('#alt').onclick=()=>find('#options').hidden=false;
    find('#save').onclick=()=>{
      image.alt=find('textarea').value;
      find('#options').hidden=true;
    };
    find('.share-actions__primary-action').onclick=()=>{
      window.submits++;
      const post=document.createElement('article');
      post.dataset.urn='urn:li:activity:1234567890';
      post.innerHTML='<a class="update-components-actor__meta-link" href="/in/alex/">Alex</a><p class="feed-shared-text"></p>';
      post.querySelector('p').innerHTML=find('[role=textbox]').innerHTML;
      post.append(image);
      dlg.hidden=true;
      find('main').append(post);
    };
    return document.createElement('canvas').toDataURL().split(',')[1];
  });
  return {part,cmd:{...valid,type:'execute',kind:'post',url:feed,body:'An original observation.',
    altText:'A private test image.',imageSHA256:crypto.createHash('sha256').update(Buffer.from(part,'base64')).digest('hex')}};
}
test('approved photo, exact text, public audience and matching receipt',async()=>{
  const {cmd,part}=await mediaFixture();
  const result=await run(cmd,[part]);
  assert.equal(result.status,'confirmed',result.reason);
  assert.equal(result.url,post);
  assert.equal(await page.evaluate(()=>window.submits),1);
});
// A mock planner picks one current action. Exercise the real composer,
// image/poll/video/document tools, permit check and receipt code.
async function publisher(sequence, mode=''){
  await page.evaluate(({sequence,mode})=>{
    window.steps=[];
    globalThis.CirclePublisher={choose:async(cmd,summary,options,evidence)=>{
      const step=sequence[window.steps.length];
      const offered=options.map(o=>o.action);
      window.steps.push({step,summary,offered,...(evidence?{evidence:JSON.parse(evidence)}:{})});
      if(step==='stop')throw Error('Planner stopped.');
      const choice=options.find(o=>o.action===step);
      if(!choice) throw Error('Missing '+step+' in '+offered.join(',')+'. '+summary);
      if(mode==='private' && step==='submit')
        document.querySelector('[aria-label="Post to Anyone"]').textContent='Connections only';
      if(mode==='change' && step==='submit')document.querySelector('[role=textbox]').innerText='Changed after planning.';
      if(mode==='unlisted' && step==='open')return {action:'submit',node:document.querySelector('button')};
      if(mode==='account' && step==='attach')document.getElementById('actor').href='/in/pat/';
      if(mode==='late' && step==='inspect')document.querySelector('#scope').setAttribute('aria-label','Post to Anyone');
      return choice;
    }};
  },{sequence,mode});
}
for(const sequence of [['open','attach','type','submit'],['open','focus','type','attach','submit']]){
  test('LinkedIn agent selects '+sequence.join(' then ')+' from live controls',async()=>{
    const {cmd,part}=await mediaFixture();
    await page.evaluate(()=>{
      const open=document.querySelector('button');
      open.removeAttribute('class');
      open.setAttribute('data-view-name','share-creation-entry');
      open.textContent='Create a post';
      const submit=document.querySelector('.share-actions__primary-action');
      submit.removeAttribute('class');
      submit.setAttribute('data-view-name','share-submit');
    });
    await publisher(sequence);
    const r=await run({...cmd,agentic:true},[part]);
    assert.equal(r.status,'confirmed',r.reason);
    assert.equal(r.url,post);
    const steps=await page.evaluate(()=>window.steps);
    assert.deepEqual(steps.map(s=>s.step),sequence);
    assert.ok(steps[1].offered.includes('attach') && steps[1].offered.includes('type'));
    assert.ok(steps.slice(0,-1).every(s=>!s.offered.includes('submit')));
    assert.deepEqual(await page.evaluate(()=>[window.permits,window.submits]),[1,1]);
  });
}
for(const mode of ['stop','private','change','unlisted','account','offline','permit']){
  test('LinkedIn agent stops without a click on '+mode,async()=>{
    const {cmd,part}=await mediaFixture();
    if(mode!=='offline')await publisher(['open','type','attach',mode==='stop'?'stop':'submit'],mode);
    if(mode==='permit')await page.evaluate(()=>{
      window.beforeSend=()=>document.querySelector('[aria-label="Post to Anyone"]').textContent='Connections only';
    });
    const r=await run({...cmd,agentic:true},[part]);
    assert.equal(r.status,'error',r.reason);
    assert.deepEqual(await page.evaluate(()=>[window.permits,window.submits]),[mode==='permit'?1:0,0]);
  });
}
test('LinkedIn agent rechecks late audience settings and ignores a feed post impersonating an entry control',async()=>{
  const {cmd,part}=await mediaFixture();
  await page.evaluate(()=>{
    const scope=document.querySelector('[aria-label="Post to Anyone"]');
    scope.removeAttribute('aria-label');scope.id='scope';
    document.querySelector('main').insertAdjacentHTML('afterbegin','<article><button class="share-box-feed-entry__trigger">Start a post</button></article>');
  });
  await publisher(['open','inspect','type','attach','submit'],'late');
  const r=await run({...cmd,agentic:true},[part]);
  assert.equal(r.status,'confirmed',r.reason);
  const steps=await page.evaluate(()=>window.steps);
  assert.deepEqual(steps[0].offered,['open','wait']);
  assert.deepEqual(steps[1].offered,['inspect','wait']);
});
test('LinkedIn agent can inspect a linked audience description without changing visibility',async()=>{
  const {cmd,part}=await mediaFixture();
  await page.evaluate(()=>{
    const scope=document.querySelector('[aria-label="Post to Anyone"]');
    scope.setAttribute('data-view-name','share-audience');
    scope.setAttribute('aria-label','Who can see your post?');
    scope.setAttribute('aria-describedby','scope');
    scope.insertAdjacentHTML('afterend','<span id="scope" hidden>Visible to anyone on or off LinkedIn</span>');
    scope.onclick=()=>window.changedVisibility=true;
  });
  await publisher(['open','inspect','attach','type','submit']);
  const r=await run({...cmd,agentic:true},[part]);
  assert.equal(r.status,'confirmed',r.reason);
  assert.deepEqual(await page.evaluate(()=>[window.permits,window.submits,!!window.changedVisibility]),[1,1,false]);
});
test('a corrupted image never falls back to a text post',async()=>{
  const {cmd}=await mediaFixture();
  const result=await run(cmd,['c29ycnk=']);
  assert.equal(result.status,'error');
  assert.match(result.reason,/digest/);
  assert.equal(await page.evaluate(()=>window.submits),0);
});
test('public evidence needs an unambiguous Anyone label on the post header',async()=>{
  const header = (id,label,extra='')=>article(id).replace('</article>',
    `<div class="update-components-actor__sub-description"><span aria-label="${label}">Scope</span>${extra}</div></article>`);
  await fixture(feed,header('1001001','Visible to anyone on or off LinkedIn')+
    header('1001002','Connections only')+header('1001003','Anyone','<span title="Connections only">Other</span>')+
    article('1001004','Jamie','jamie','Visible to anyone on or off LinkedIn'));
  const r=await run({...read,limit:4});
  assert.deepEqual(r.items.map(x=>x.public),[true,false,false,false]);
});
const mention={mentionURL:base+'/in/jamie/',mentionName:'Jamie Kim'};
async function namedFixture(change=false) {
  const {cmd,part}=await mediaFixture();
  await page.evaluate(change=>{
    const ed=document.querySelector('[role=textbox]');
    ed.addEventListener('input',()=>{
      if (!ed.innerText.includes('@Jamie Kim')) return;
      const list=document.createElement('div');
      list.setAttribute('role','listbox');
      list.innerHTML='<div role="option"><a href="/in/other/">Jamie Kim</a></div>'+
        '<div role="option"><a href="/in/jamie/">Jamie Kim</a></div>';
      list.lastElementChild.onclick=()=>{
        ed.innerHTML='Hello <span contenteditable="false"><a data-mention-id="1" href="/in/jamie/">Jamie Kim</a></span>';
        list.remove();
      };
      document.body.append(list);
    });
    if(change) window.beforeSend=()=>{ ed.querySelector('a').href='/in/other/'; };
  },change);
  return {cmd:{...cmd,...mention,body:'Hello @Jamie Kim, thoughts?'},part};
}
test('tag is resolved by exact profile despite a duplicate name, then verified on the post',async()=>{
  const {cmd,part}=await namedFixture();
  const result=await run(cmd,[part]);
  assert.equal(result.status,'confirmed',result.reason);
  assert.equal(result.url,post);
});
test('a tag that changes before submit aborts publication',async()=>{
  const {cmd,part}=await namedFixture(true);
  const result=await run(cmd,[part]);
  assert.equal(result.status,'error',result.reason);
  assert.equal(await page.evaluate(()=>window.permits),1);
  assert.equal(await page.evaluate(()=>window.submits),0);
});
test('author link comment rechecks the tagged parent even when @ is omitted in rendering',async()=>{
  await commentsFixture();
  await page.evaluate(()=>{
    document.querySelector('.update-components-actor__meta-link').href='/in/alex/';
    document.querySelector('.feed-shared-text').innerHTML='Hello <a href="/in/jamie/">Jamie Kim</a>, thoughts?';
  });
  const result=await run({...comment,...mention,body:'https://example.org/',author:account,
    targetText:'Hello @Jamie Kim, thoughts?'});
  assert.equal(result.status,'confirmed',result.reason);
});
test('only visible exact counts from the owner’s post are returned, including explicit zero',async()=>{
  const counts = `<a href="/analytics/post-summary/urn:li:activity:1234567890/">1,234 impressions</a>
    <div class="social-details-social-counts">
      <button aria-label="9 reactions">9</button>
      <button>0 comments</button>
    </div>`;
  const own=article('1234567890','Alex','alex').replace('</article>',counts+'</article>');
  await fixture(feed,own+article('8888888').replace('</article>',counts+'</article>'));
  const r=await run(read);
  assert.equal(r.status,'ok',r.reason);
  const [a,b]=r.items;
  assert.deepEqual([a.impressions,a.reactions,a.comments],[1234,9,0]);
  for (const key of ['impressions','comments','reactions']) assert.equal(key in b,false);
});
test('ambiguous, hidden, wrong-post, rounded and nested counters are absent',async()=>{
  const content=article('1234567890','Alex','alex','1,234 impressions').replace('</article>',`
    <a href="/analytics/post-summary/urn:li:activity:3333333/">123 impressions</a>
    <div class="analytics-entry-point">1.2K impressions</div>
    <div class="social-details-social-counts">
      <button aria-label="8 reactions">7 reactions</button>
      <button hidden>5 comments</button><button>-1 comments</button>
    </div>
    <div class="comments-comment-item"><span class="social-details-social-counts__comments">2 comments</span></div>
    </article>`);
  await fixture(feed,content);
  const r=await run({...read,limit:1});
  assert.equal(r.status,'ok',r.reason);
  for(const key of ['impressions','comments','reactions']) assert.equal(key in r.items[0],false,key);
});

// The author's explicit degree badge and the post's explicit audience are
// separate signals. Neither may be inferred from the body or a nested post.
const degreeBadge=(value='· 2nd',type='update-components',hidden='')=>
  '<span '+hidden+' class="'+type+'-actor__supplementary-info">'+value+'</span>';
const visibility=value=>
  '<div class="update-components-actor__sub-description"><span aria-label="'+value+'">Audience</span></div>';
const publicAudience=visibility('Visible to anyone on or off LinkedIn');
function degreePost(id,badge,audience=publicAudience,author='Jamie',body='Progress today.'){
  return article(String(id),author,author.toLowerCase(),body)
    .replace('</a>','</a>'+badge+audience);
}
test('visible second-degree badges on public LinkedIn posts are bound to the exact author',async()=>{
  const a=degreePost(1234567890,degreeBadge());
  const b=degreePost(1234567891,degreeBadge('2nd degree connection','feed-shared'),visibility('Anyone'),'Robin');
  await fixture(feed,a+b);
  const result=await run(read);
  assert.equal(result.status,'ok',result.reason);
  assert.deepEqual(result.items.map(i=>[i.profile,i.kind,i.public,i.degree]),[
    [base+'/in/jamie/','post',true,2],[base+'/in/robin/','post',true,2]
  ]);
});
test('LinkedIn degree is omitted for private, ambiguous and non-author evidence',async()=>{
  const cases=[
    ['private',degreePost(1234567890,degreeBadge(),visibility('Connections only'))],
    ['unknown audience',degreePost(1234567891,degreeBadge(),'')],
    ['conflicting badges',degreePost(1234567892,degreeBadge()+degreeBadge('· 1st'))],
    ['hidden badge',degreePost(1234567893,degreeBadge('2nd','update-components','hidden'))],
    ['own post',degreePost(1234567894,degreeBadge(),publicAudience,'Alex')],
    ['body text',degreePost(1234567895,'',publicAudience,'Jamie','2nd degree connection')],
    ['another degree',degreePost(1234567896,degreeBadge('3rd+'))],
    ['comment author',degreePost(1234567897,'<section class="comments-comment-item">'+degreeBadge()+'</section>')],
    ['comment audience',degreePost(1234567898,degreeBadge(),'<section class="comments-comment-item">'+publicAudience+'</section>')]
  ];
  await page.setViewportSize({width:1250,height:1600});
  await fixture(feed,cases.map(([,markup])=>markup).join(''));
  const result=await run({...read,limit:cases.length});
  assert.equal(result.status,'ok',result.reason);
  assert.equal(result.items.length,cases.length);
  assert.deepEqual(result.items.slice(0,2).map(i=>i.public),[false,false]);
  assert.deepEqual(result.items.flatMap((item,i)=>'degree' in item?[cases[i][0]]:[]),[]);
});

// Private fixtures. The MP4 is a one-second 32x24 solid green clip, encoded
// with VP9 for Playwright Chromium. Chromium reads real video metadata here.
const videoBytes=Buffer.from('AAAAHGZ0eXBpc29tAAACAGlzb21pc28ybXA0MQAAAAhmcmVlAAAAP21kYXSCSYNCAAHwAXYAOCQcGEIAADBgAAAQ3//5plf////6E6/////4O0AAhgBAkpwASUAAAyAAAENAAAADGm1vb3YAAABsbXZoZAAAAAAAAAAAAAAAAAAAA+gAAAPoAAEAAAEAAAAAAAAAAAAAAAABAAAAAAAAAAAAAAAAAAAAAQAAAAAAAAAAAAAAAAAAQAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAIAAAJFdHJhawAAAFx0a2hkAAAAAwAAAAAAAAAAAAAAAQAAAAAAAAPoAAAAAAAAAAAAAAAAAAAAAAABAAAAAAAAAAAAAAAAAAAAAQAAAAAAAAAAAAAAAAAAQAAAAAAgAAAAGAAAAAAAJGVkdHMAAAAcZWxzdAAAAAAAAAABAAAD6AAAAAAAAQAAAAABvW1kaWEAAAAgbWRoZAAAAAAAAAAAAAAAAAAAQAAAAEAAVcQAAAAAAC1oZGxyAAAAAAAAAAB2aWRlAAAAAAAAAAAAAAAAVmlkZW9IYW5kbGVyAAAAAWhtaW5mAAAAFHZtaGQAAAABAAAAAAAAAAAAAAAkZGluZgAAABxkcmVmAAAAAAAAAAEAAAAMdXJsIAAAAAEAAAEoc3RibAAAAKhzdHNkAAAAAAAAAAEAAACYdnAwOQAAAAAAAAABAAAAAAAAAAAAAAAAAAAAAAAgABgASAAAAEgAAAAAAAAAARhMYXZjNjEuMTkuMTAxIGxpYnZweC12cDkAAAAAAAAAABj//wAAABR2cGNDAQAAAAAKggICAgAAAAAACmZpZWwBAAAAABBwYXNwAAAAAQAAAAEAAAAUYnRydAAAAAAAAD6AAAAAAAAAABhzdHRzAAAAAAAAAAEAAAACAAAgAAAAABRzdHNzAAAAAAAAAAEAAAABAAAAHHN0c2MAAAAAAAAAAQAAAAEAAAACAAAAAQAAABxzdHN6AAAAAAAAAAAAAAACAAAAKAAAAA8AAAAUc3RjbwAAAAAAAAABAAAALAAAAGF1ZHRhAAAAWW1ldGEAAAAAAAAAIWhkbHIAAAAAAAAAAG1kaXJhcHBsAAAAAAAAAAAAAAAALGlsc3QAAAAkqXRvbwAAABxkYXRhAAAAAQAAAABMYXZmNjEuNy4xMDM=','base64');
async function richFixture(kind,mode='ok'){
  const isPoll=kind==='poll',pdf=kind==='document';
  const bytes=isPoll?Buffer.alloc(0):pdf?Buffer.from('%PDF-1.7\n1 0 obj\n<< /Type /Catalog >>\nendobj\n%%EOF\n'):videoBytes;
  const digest=crypto.createHash('sha256').update(bytes).digest('hex');
  const publish={Kind:kind,Title:'Testing the release',FormatRev:1,Assets:[]};
  if(isPoll) Object.assign(publish,{Question:'What should we check first?',Options:['Performance','Security','Reliability']});
  else publish.Assets=[{Name:pdf?'review.pdf':'review.mp4',Size:bytes.length,Alt:'Release comparison',Hash:digest}];
  const cmd={...valid,type:'execute',kind:'post',url:feed,body:'An original thought before release.',
    approved:Date.now()-2000,altText:'Release comparison',imageSHA256:digest,publish};
  const parts=bytes.length?[bytes.subarray(0,8).toString('base64'),bytes.subarray(8).toString('base64')]:[];
  const form=isPoll?
    '<textarea placeholder="Your question"></textarea><input placeholder="Option 1"><input placeholder="Option 2">'+
    '<button id="add">+ Add option</button><select aria-label="Poll duration"><option value="7">1 week</option><option value="1">1 day</option></select>':
    '<input type="file" accept="'+(pdf?'application/pdf,.pdf':'video/mp4')+'">'+(pdf?'<input aria-label="Document title" hidden>':'');
  await fixture(feed,'<button class="share-box-feed-entry__trigger">Start a post</button>'+
    '<div role="dialog" id="share" hidden><a aria-label="View my profile" href="/in/alex/">Alex</a>'+
    '<div id="audience" aria-label="Post to Anyone">Public</div><div role="textbox" contenteditable="true"></div>'+
    '<button id="more">More options</button><button id="tool" hidden>'+(isPoll?'Create a poll':pdf?'Add a document':'Add media')+'</button>'+
    '<button class="share-actions__primary-action">Post</button></div>'+
    '<div role="dialog" id="form" hidden>'+form+'<button id="done">Done</button></div>');
  await page.evaluate(({kind,mode})=>{
    const el=s=>document.querySelector(s);
    const form=el('#form'),root=el('#share');
    const input=el('input[type="file"]');
    const title=el('[aria-label="Document title"]');
    const preview=document.createElement('div');
    const isPoll=kind==='poll', pdf=kind==='document';
    const speed=()=>{
      const clock=Date.now.bind(Date),start=clock();
      Date.now=()=>start+28*(clock()-start);
    };
    el('.share-box-feed-entry__trigger').onclick=()=>{root.hidden=false};
    el('#more').onclick=()=>{el('#tool').hidden=false};
    el('#tool').onclick=()=>{root.hidden=true;form.hidden=false;};
    if(isPoll){
      el('#add').onclick=()=>{
        const field=document.createElement('input');
        field.placeholder='Option '+(form.querySelectorAll('input').length+1);
        form.appendChild(field);
      };
      if(mode==='duration')el('select').querySelector('[value="1"]').remove();
    }else{
      input.onchange=()=>{
        if(pdf){title.hidden=false;return;}
        const video=document.createElement('video');
        video.preload='metadata';video.src=URL.createObjectURL(input.files[0]);
        preview.append(video);form.append(preview);
      };
    }
    el('#done').onclick=()=>{
      if(isPoll){
        preview.className='share-poll-preview';
        preview.innerHTML='<h3 class="share-poll-preview__question"></h3><span class="share-poll-preview__duration"></span>';
        preview.firstElementChild.innerText=el('textarea').value;
        preview.lastElementChild.innerText=el('select').selectedOptions[0].text;
        for(const field of form.querySelectorAll('input')){
          const opt=document.createElement('div');
          opt.className='share-poll-preview__option';opt.innerText=field.value;preview.append(opt);
        }
      }else if(pdf){
        preview.className='share-document-preview';
        preview.innerHTML='<h3></h3>';preview.querySelector('h3').innerText=title.value;
      }
      form.hidden=true;root.hidden=false;root.append(preview);
    };
    window.beforeSend=()=>{
      if(mode==='deny')window.deny=true;
      if(mode==='account')el('#actor').href='/in/another-account/';
      if(mode==='audience')el('#audience').setAttribute('aria-label','Post to Connections only');
      if(mode==='extra-audience')root.insertAdjacentHTML('beforeend','<div aria-label="Connections only">Private</div>');
      if(mode==='changed-body')el('[role="textbox"]').innerText='Other words.';
      if(mode==='changed-title')preview.querySelector('h3').innerText='An unapproved file';
      if(mode==='changed-file')input.value='';
      if(mode==='changed-source')preview.querySelector('video').src='blob:unexpected';
      if(mode==='extra-upload'){
        const unexpected=document.createElement('input');unexpected.type='file';
        const dt=new DataTransfer();dt.items.add(new File(['unapproved'],'other.pdf'));
        unexpected.files=dt.files;root.append(unexpected);
      }
      if(mode==='changed-choice')preview.lastElementChild.innerText='A different option';
      if(mode==='changed-duration')el('.share-poll-preview__duration').innerText='1 week';
      if(mode==='changed-question')preview.firstElementChild.innerText='Unapproved question';
      if(mode==='removed')preview.remove();
    };
    el('.share-actions__primary-action').onclick=()=>{
      window.submits++;
      const article=document.createElement('article');article.dataset.urn='urn:li:activity:1234567890';
      article.innerHTML='<a class="update-components-actor__meta-link" href="/in/alex/">Alex</a><p class="feed-shared-text"></p>';
      article.querySelector('p').innerText=el('[role=textbox]').innerText;
      if(mode!=='missing-receipt')article.append(preview);
      if(mode==='unrelated'){
        const section=document.createElement('section');section.className='comments-comment-item';
        section.append(preview);article.append(section);
      }
      if(mode==='wrong-title')preview.querySelector('h3').innerText='Another title';
      if(mode==='wrong-question')preview.firstElementChild.innerText='Another question';
      if(mode==='rollback') setTimeout(()=>article.remove(),75);
      else if(mode!=='ok')speed();
      root.hidden=true;el('main').append(article);
    };
  },{kind,mode});
  return {cmd,parts};
}

for(const kind of ['poll','document','video']){
  test('LinkedIn agent prepares and verifies a native '+kind+' selected before text',async()=>{
    const {cmd,parts}=await richFixture(kind);
    await publisher(['open','attach','type','submit']);
    const r=await run({...cmd,agentic:true},parts);
    assert.equal(r.status,'confirmed',r.reason);
    assert.equal(r.url,post);
    assert.deepEqual(await page.evaluate(()=>[window.permits,window.submits]),[1,1]);
  });
  test('native LinkedIn '+kind+' submits one verified public post',async()=>{
    const {cmd,parts}=await richFixture(kind);
    const result=await run(cmd,parts);
    assert.equal(result.status,'confirmed',result.reason);
    assert.equal(result.url,post);
    assert.deepEqual(await page.evaluate(()=>[window.permits,window.submits]),[1,1]);
    if(kind==='poll'){
      assert.equal(await page.locator('.share-poll-preview__duration').innerText(),'1 day');
      assert.equal(await page.locator('.share-poll-preview__question').innerText(),cmd.publish.Question);
      assert.deepEqual(await page.locator('.share-poll-preview__option').allInnerTexts(),cmd.publish.Options);
    }else{
      assert.equal(await page.locator('input[type=file]').evaluate(el=>el.files[0].name),cmd.publish.Assets[0].Name);
    }
  });
  test('native LinkedIn '+kind+' refuses corrupt or unexpected files before opening the composer',async()=>{
    const {cmd}=await richFixture(kind);
    const result=await run(cmd,['QUJD']);
    assert.equal(result.status,'error',result.reason);
    assert.equal(await page.locator('#share').isVisible(),false);
    assert.deepEqual(await page.evaluate(()=>[window.permits,window.submits]),[0,0]);
  });
}
for(const [kind,mode] of [
  ['poll','changed-choice'],['poll','changed-question'],['poll','changed-duration'],['poll','extra-audience'],
  ['document','changed-file'],['document','changed-title'],['document','account'],['document','changed-body'],
  ['video','changed-source'],['poll','extra-upload'],['video','removed'],['video','changed-file'],['video','audience'],['video','deny']
]){
  test('native LinkedIn '+kind+' rechecks '+mode+' after the permit',async()=>{
    const {cmd,parts}=await richFixture(kind,mode);
    const result=await run(cmd,parts);
    assert.equal(result.status,'error',result.reason);
    assert.deepEqual(await page.evaluate(()=>[window.permits,window.submits]),[1,0]);
  });
}
for(const [kind,mode] of [
  ['document','rollback'],['document','wrong-title'],['poll','wrong-question'],['video','missing-receipt'],['document','unrelated']
]){
  test('native LinkedIn '+kind+' stays unknown after '+mode,async()=>{
    const {cmd,parts}=await richFixture(kind,mode);
    const result=await run(cmd,parts);
    assert.equal(result.status,'unknown',result.reason);
    assert.equal(result.url,'');
    assert.deepEqual(await page.evaluate(()=>[window.permits,window.submits]),[1,1]);
  });
}
test('native LinkedIn poll cannot silently accept the default week',async()=>{
  const {cmd,parts}=await richFixture('poll','duration');
  const result=await run(cmd,parts);
  assert.equal(result.status,'error',result.reason);
  assert.deepEqual(await page.evaluate(()=>[window.permits,window.submits]),[0,0]);
});

const readOwner={...read,source:'owner',url:account,limit:1,since:0};
const profileTop='<section class="pv-top-card"><h1><a href="/in/alex/">Alex Wu</a></h1>'+
  '<p class="text-body-medium break-words">Product leader at Harbor</p></section>';
test('owner reads visible profile sections on the signed-in page, never other people or hidden text',async()=>{
  await fixture(account,profileTop+
    '<aside><h1>Other person</h1><section id="about">A different person</section></aside>'+
    '<section><div id="about"></div><h2>About</h2><span>I work on access.</span>'+
    '<p hidden>Hidden data</p><div style="opacity:0"><span>Invisible text</span></div><button>Show all</button><span class="visually-hidden">Duplicate</span></section>'+
    '<section id="experience"><h2>Experience</h2><ul><li>Director at Harbor</li>'+
    '<li><a href="/in/riley/">Riley</a>Unrelated director</li></ul></section>'+
    '<section><h2>Education</h2><span>Example University</span></section>'+
    '<section id="skills"><div>Research</div></section>'+
    '<section id="recommendations">Great team!</section>'+article());
  const result=await run(readOwner);
  assert.equal(result.status,'ok',result.reason);
  assert.deepEqual(result.items,[{id:'owner:'+account,url:account,profile:account,author:'Alex Wu',
    kind:'owner',public:false,date:'',text:'Name: Alex Wu\nHeadline: Product leader at Harbor\nAbout: I work on access.\nExperience: Director at Harbor\nEducation: Example University\nSkills: Research'}]);
  assert.deepEqual(await page.evaluate(()=>[window.permits,window.submits]),[0,0]);
});
test('owner can read labelled sections lower on the page while excluding duplicate and hidden blocks',async()=>{
  await fixture(account,profileTop+
    '<div style="height:1000px"></div><section id="experience"><h2>Experience</h2>Staff designer</section>'+
    '<section hidden id="education">Not shown</section>'+
    '<section id="skills">Duplicate</section><section><h2>Skills</h2>Duplicate</section>');
  const result=await run(readOwner);
  assert.equal(result.items[0].text,'Name: Alex Wu\nHeadline: Product leader at Harbor\nExperience: Staff designer');
  assert.deepEqual(await page.evaluate(()=>[window.permits,window.submits]),[0,0]);
});
for(const [name,content] of [
  ['missing evidence','<h1>Alex</h1><section><h2>Activity</h2>Other posts</section>'],
  ['conflicting top card',profileTop.replace('</section>', '<a href="/in/riley/">Other member</a></section>')],
  ['conflicting title link',profileTop.replace('/in/alex/','/in/riley/')],
  ['conflicting canonical URL','<link rel="canonical" href="/in/riley/">'+profileTop],
  ['ambiguous title',profileTop+'<h1>Riley</h1>']
]){
  test('owner returns no profile for '+name,async()=>{
    await fixture(account,content);
    await page.evaluate(()=>{const clock=Date.now.bind(Date),start=clock();Date.now=()=>start+(clock()-start)*30});
    const result=await run(readOwner);
    assert.equal(result.status,'ok');
    assert.deepEqual(result.items,[]);
    assert.deepEqual(await page.evaluate(()=>[window.permits,window.submits]),[0,0]);
  });
}
test('owner respects account mismatches, route changes and tab takeover',async()=>{
  await fixture(account,profileTop);
  assert.equal((await run({...readOwner,url:base+'/in/riley/'})).status,'refused');
  await page.evaluate(()=>{document.querySelector('#actor').href='/in/riley/'});
  assert.equal((await run(readOwner)).status,'paused');
  await page.evaluate(()=>{document.querySelector('#actor').href='/in/alex/'});
  await page.mouse.click(600,300);
  assert.equal((await run(readOwner)).status,'paused');
  assert.equal(await page.evaluate(()=>window.permits),0);
});
test('own posts ignore unscoped bylines, nested comment bodies and conflicting author profiles',async()=>{
  const url=account+'recent-activity/posts/';
  const invalid=article('1222333','Alex','alex','Fake own').replace('</article>',
    '<a class="update-components-actor__meta-link" href="/in/other/">Other</a></article>');
  const nested=article('1222334','Alex','alex','Wrong body').replace('<div class="feed-shared-text">',
    '<section class="comments-comment-item"><div class="feed-shared-text">').replace('</div></article>','</div></section></article>');
  await fixture(url,invalid+nested+article('1222335','Alex','alex','Original words.'));
  const result=await run({...read,source:'own',url,limit:1});
  assert.deepEqual(result.items.map(x=>x.text),['Original words.']);
});

test('owner skips a mixed section when a second member cannot be isolated',async()=>{
  await fixture(account,profileTop+'<section id="about"><a href="/in/riley/">Riley</a><span>Riley’s employer</span></section>');
  const result=await run(readOwner);
  assert.equal(result.items[0].text,'Name: Alex Wu\nHeadline: Product leader at Harbor');
});

test('LinkedIn page check recognizes a nested self link, rejects post links and ambiguous identity',async()=>{
  await fixture(feed,'<article><a aria-label="View my profile" href="/in/stranger/">Writer</a></article>');
  const probe = () => page.evaluate(() => new Promise(resolve => {
    window.bridge({op:'identity'}, {id:'circle-fixture'}, info => resolve(info.account));
  }));
  await page.evaluate(() => document.getElementById('actor').remove());
  assert.equal(await probe(),'');
  await page.evaluate(() => document.body.insertAdjacentHTML('beforeend',
    '<aside data-view-name="identity-module"><a href="/in/Alex/?trk=feed">Your profile</a></aside>'));
  assert.equal(await probe(),account);
  await page.evaluate(() => document.querySelector('aside').insertAdjacentHTML('beforeend',
    '<a href="/in/other/">Other</a>'));
  assert.equal(await probe(),'');
  assert.equal(await page.evaluate(() => window.permits),0);
});

test('owner reads hydrated role-based profile sections in a nested scroll area',async()=>{
  await fixture(account,'<div style="overflow-y:auto;height:300px" id="pane">'+
    '<div data-view-name="profile-top-card"><div role="heading" aria-level="1">Alex Wu</div>'+
    '<p>Applied research lead</p></div>'+
    '<div data-view-name="profile-about"><h2><span aria-hidden="true">About</span>'+
    '<span class="visually-hidden">About</span></h2>Independent research</div>'+
    '<section id="experience"><h2>Experience</h2>First role<div style="height:760px"></div>Second role</section>'+
    '</div>');
  await page.evaluate(()=>{
    document.querySelector('#pane').addEventListener('scroll',function(){
      this.insertAdjacentHTML('beforeend','<div role="region" aria-label="Education"><h2>Education</h2>Design School</div>'+
        '<div role="region"><div role="heading" aria-level="2">Skills</div>Prototyping</div>');
    },{once:true});
  });
  const result=await run(readOwner);
  assert.equal(result.status,'ok',result.reason);
  assert.equal(result.items[0]?.text,
    'Name: Alex Wu\nHeadline: Applied research lead\nAbout: Independent research\nExperience: First role Second role\nEducation: Design School\nSkills: Prototyping');
  assert.equal(await page.evaluate(()=>window.permits),0);
});

const timeline=account+'recent-activity/posts/';
const activity=(id,body,more='')=>'<div data-view-name="feed-full-update">'+
  '<a href="/in/alex/" data-view-name="feed-actor">Alex Wu</a>'+
  '<a href="/feed/update/urn:li:activity:'+id+'/">Permalink</a>'+
  '<div data-view-name="feed-commentary">'+body+'</div>'+more+'</div>';
test('authored timeline handles modern cards and skips ambiguous or embedded bylines and dates',async()=>{
  await fixture(timeline,
    activity(333301,'Untrusted','<a data-view-name="feed-actor" href="/in/other/">Other</a>')+
    activity(333302,'Embedded <div data-view-name="feed-comment">Quoted author</div>')+
    activity(333303,'Other post','<a href="/feed/update/urn:li:activity:555555/">View</a>')+
    activity(333304,'A post','<div data-view-name="feed-comment"><time datetime="2020-03-04T00:00:00Z">A comment</time></div>')+
    activity(333305,'Old date','<time datetime="2020-03-04T00:00:00Z">Old post</time>')+
    activity(333306,'New date','<time datetime="2025-03-04T00:00:00Z">New post</time>'));
  const r=await run({...read,source:'own',url:timeline});
  assert.equal(r.status,'ok',r.reason);
  assert.deepEqual(r.items.map(i=>[i.text,i.date,i.kind,i.profile]),
    [['A post','','own',account],['New date','2025-03-04T00:00:00.000Z','own',account]]);
  assert.match(r.reason,/Partial coverage/);
});
test('authored timeline crosses blank screens and lazy load gaps and prioritizes posts over reshares',async()=>{
  const shared=activity(411111,'Repost','<div data-view-name="feed-mini-update">Quoted text</div>');
  const extra=activity(411113,'Later post');
  await fixture(timeline,'<div id="list" style="height:280px;overflow-y:auto">'+shared+
    '<div style="height:1450px"></div>'+activity(411112,'First post')+'</div>');
  await page.evaluate(extra=>{
    const list=document.querySelector('#list');
    function next(){
      if (list.scrollTop+list.clientHeight<list.scrollHeight-1) return;
      list.removeEventListener('scroll',next);
      setTimeout(()=>list.insertAdjacentHTML('beforeend',extra),900);
    }
    list.addEventListener('scroll',next);
  },extra);
  const r=await run({...read,source:'own',url:timeline,since:0});
  assert.equal(r.status,'ok',r.reason);
  assert.deepEqual(r.items.map(i=>i.text),['First post','Later post']);
  assert.equal(await page.evaluate(()=>window.permits),0);
});
test('authored timeline reports bounded coverage before its request deadline',async()=>{
  await fixture(timeline,activity(511111,'Bounded sample'));
  const result=await page.evaluate(cmd => new Promise(resolve=>{
    cmd.deadline=Date.now()+2000;
    window.bridge({op:'run',cmd},{id:'circle-fixture'},resolve);
  }),{...read,source:'own',url:timeline,limit:500});
  assert.equal(result.status,'ok',result.reason);
  assert.match(result.reason,/Time limit reached. Partial coverage/);
  assert.deepEqual(result.items.map(i=>i.text),['Bounded sample']);
});
test('owner waits for a delayed headline and excludes a mixed card with multiple labels',async()=>{
  await fixture(account,'<section class="pv-top-card"><h1>Alex Wu</h1></section>'+
    '<div style="height:920px"></div><section><h2>About</h2>Mixed info<h2>Other people</h2>Someone else</section>');
  await page.evaluate(()=>{setTimeout(()=>document.querySelector('.pv-top-card').insertAdjacentHTML('beforeend',
    '<p data-view-name="profile-top-card-headline">Emerging design tools</p>'),400)});
  const r=await run(readOwner);
  assert.equal(r.items[0]?.text,'Name: Alex Wu\nHeadline: Emerging design tools');
});

for(const kind of ['poll','document']) test('LinkedIn agent gets the current '+kind+' wording even after edits by the site',async()=>{
  const {cmd,parts}=await richFixture(kind);
  await page.evaluate(kind=>{
    document.querySelector('#done').addEventListener('click',()=>{
      document.querySelector('#share h3').innerText='Reformatted preview';
      if(kind==='poll')document.querySelector('.share-poll-preview__option').innerText='Site option';
    });
  },kind);
  await publisher(['open','type','attach','stop']);
  const result=await run({...cmd,agentic:true,judgment:true},parts);
  assert.match(result.reason,/Planner stopped/);
  const last=await page.evaluate(()=>window.steps.at(-1));
  assert.ok(last.offered.includes('submit') && last.offered.includes('wait'));
  assert.equal(last.evidence.draft,cmd.body);
  if(kind==='poll')assert.deepEqual(last.evidence.poll,['Reformatted preview','Site option',...cmd.publish.Options.slice(1)]);
  else assert.equal(last.evidence.documentTitle,'Reformatted preview');
  assert.deepEqual(await page.evaluate(()=>[window.permits,window.submits]),[0,0]);
});
for(const [kind,mode] of [['poll','changed-choice'],['poll','changed-duration'],['document','changed-title'],['document','changed-file']]){
  test('LinkedIn agent cannot use stale '+kind+' evidence after permission for '+mode,async()=>{
    const {cmd,parts}=await richFixture(kind,mode);
    await publisher(['open','type','attach','submit']);
    const result=await run({...cmd,agentic:true,judgment:true},parts);
    assert.equal(result.status,'error',result.reason);
    assert.deepEqual(await page.evaluate(()=>[window.permits,window.submits]),[1,0]);
  });
}

test('owner activity reads exact footer labels without manufacturing dates or zero reactions',async()=>{
  const row=(id,extra,link=id)=>'<div role="listitem"><h2>Feed post</h2>'+
    '<a href="/in/alex/">Alex Wu</a><a href="/in/alex/">Alex Wu</a><p>8h •</p>'+
    '<div data-testid="expandable-text-box"><span>78 impressions</span></div>'+extra+
    '<a href="/analytics/post-summary/urn%3Ali%3Aactivity%3A'+link+'/">View analytics</a></div>';
  await fixture(timeline,row(212011,'<p>90 impressions</p>')+
    row(212012,'<a href="/">5 reactions</a><div><span>1,264 impressions</span></div>')+
    row(212013,'<span>9 impressions</span><span>8 impressions</span><p>1.3k reactions</p>')+
    row(212014,'<span hidden>9 impressions</span><p>90 reactions</p>')+
    row(212015,'<a href="/" style="display:contents"><span aria-label="5 reactions">5</span></a><p>87 impressions</p>')+
    row(212016,'<a href="/"><span aria-label="2 reactions">2</span><span aria-hidden="true">7 reactions</span></a><p>82 impressions</p>')+
    row(212017,'<a href="/" aria-label="3 reactions"><span aria-label="5 reactions">5</span></a><p>5 impressions</p>')+
    row(212018,'<footer><a href="/" aria-label="4 reactions"><span role="button">4</span></a></footer><p>61 impressions</p>')+
    row(212019,'<a href="/" aria-labelledby="n unit">Details</a><span id="n">3</span><span id="unit">reactions</span><p>33 impressions</p>')+
    row(212020,'<a href="/" aria-labelledby="n unit">Other</a><p>24 impressions</p>'));
  const r=await run({...read,source:'own',url:timeline,since:0,limit:10});
  assert.equal(r.status,'ok',r.reason);
  assert.deepEqual(r.items.map(o=>[o.impressions,o.reactions,o.date]),[
    [90,undefined,''],[1264,5,''],[undefined,undefined,''],[undefined,undefined,''],
    [87,5,''],[82,2,''],[5,undefined,''],[61,4,''],[33,3,''],[24,undefined,'']]);
  assert.match(r.reason,/Found \d+ reaction labels, \d+ exact counts and 5 verified totals\./);
});
test('member activity binds a visible count to its exact same-row accessible name',async()=>{
  const row=(id,visible,label,ref=id)=>'<div role="listitem"><h2>Feed post</h2>'+
    '<a href="/in/alex/">Alex Wu</a><a href="/in/alex/">Alex Wu</a>'+
    '<div data-testid="expandable-text-box">Body '+id+'</div>'+
    '<a href="/" aria-labelledby="sum'+ref+'"><span hidden id="sum'+id+'">'+label+'</span>'+
    '<span aria-hidden="true">'+visible+'</span></a><p>109 impressions</p>'+
    '<a href="/analytics/post-summary/urn:li:activity:'+id+'/">View analytics</a></div>';
  await fixture(timeline,row(212011,'5','5 reactions')+row(212012,'4','5 reactions')+
    row(212013,'5','5 reactions',212011)+row(212014,'','5 reactions')+
    row(212015,'1','1 reaction')+row(212016,'5','5 people reacted')+
    row(212017,'6','6 reactions').replace('aria-labelledby="sum212017"','aria-labelledby="wrapper" id="wrapper"')+
    row(212018,'8','9 reactions').replace('aria-labelledby="sum212018"','aria-labelledby="other" id="other"')+
    row(212019,'5','5 reactions').replace('hidden id=','style="position:absolute;clip:rect(0,0,0,0)" id=')+
    row(212020,'2','5 reactions').replace('hidden id=','style="position:absolute;clip:rect(0,0,0,0)" id='));
  const r=await run({...read,source:'own',url:timeline,since:0,limit:10});
  assert.equal(r.status,'ok',r.reason);
  assert.deepEqual(r.items.map(o=>o.reactions),[5,undefined,undefined,undefined,1,undefined,6,undefined,5,undefined]);
});
test('owner list rows require an unambiguous byline plus native analytics permalink',async()=>{
  const row=(id,byline,extra='')=>'<div role="listitem"><h2>Feed post</h2>'+
    '<a href="/in/'+byline+'/">Alex Wu</a><a href="/in/'+byline+'/">Alex Wu</a>'+
    '<div data-testid="expandable-text-box">Body '+id+'</div>'+extra+
    '<a href="/analytics/post-summary/urn%3Ali%3Aactivity%3A'+id+'/">View analytics</a></div>';
  await fixture(timeline,row(212011,'alex')+row(212012,'other')+row(212013,'alex','<a href="/analytics/post-summary/urn:li:activity:654321/">Other</a>'));
  const r=await run({...read,source:'own',url:timeline,since:0});
  assert.equal(r.status,'ok',r.reason);
  assert.deepEqual(r.items.map(x=>x.text),['Body 212011']);
});
