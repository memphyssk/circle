/* Local HTML only. Exercise the actual isolated-script handler and permit
   check without a real browser account, network requests or native bridge. */
'use strict';
const {test, before, after, beforeEach, afterEach} = require('node:test');
const assert = require('node:assert/strict');
const path = require('node:path');
const {chromium} = require('playwright');
const ext = path.join(__dirname, '../../Extension');
const origin = 'https://www.linkedin.com';
const account = origin + '/in/alex/';
const profile = origin + '/in/jamie/';
const url = origin + '/feed/update/urn:li:activity:1234567890/';
const parent = 'urn:li:comment:(activity:1234567890,338888)';
const child = 'urn:li:comment:(activity:1234567890,339999)';
const commentURL = url + '?commentUrn=' + encodeURIComponent(parent);
const cmd = {type:'execute', account, profile, author:'Jamie', url,
  installation:'fixture', id:'1'.repeat(32)};
const reply = {...cmd, kind:'reply', commentURL, targetText:'Why test this?',
  body:'The original issue was the color contrast.'};
const reaction = {...cmd, kind:'reaction', body:'Like', targetText:'Our accessibility checklist.'};
const nested = `<section class="comments-comment-item" data-urn="${child}">
  <a class="comments-post-meta__profile-link" href="/in/alex/">Alex</a>
  <p class="comments-comment-item__main-content">${reply.body}</p></section>`;
const replyBox = `<div class="comments-comment-box" hidden id="nested">
  <a href="/in/alex/">Alex</a><textarea></textarea><button type="submit">Reply</button></div>`;
let browser, context, page;
before(async () => {
  browser = await chromium.launch({executablePath:process.env.CHROMIUM_PATH || undefined,
    headless:true, args:['--disable-gpu','--disable-background-networking']});
});
after(async () => { await browser?.close(); });
beforeEach(async () => {
  context = await browser.newContext({offline:true, serviceWorkers:'block'});
  page = await context.newPage();
});
afterEach(async () => { await context.close(); });

async function fixture(name, html) {
  const markup = `<!doctype html><meta charset="utf-8">
    <div class="global-nav__me"><a id="actor" href="/in/alex/">My profile</a></div>
    <main><article data-urn="urn:li:activity:1234567890">
      <a class="update-components-actor__meta-link" href="/in/${name.toLowerCase()}/">${name}</a>
      <div class="feed-shared-text">${reaction.targetText}</div>
      ${html}
    </article></main>`;
  await context.route('**/*', route => route.request().url() === url
    ? route.fulfill({status:200, contentType:'text/html', body:markup}) : route.abort());
  await page.goto(url);
  await page.evaluate(() => {
    window.counts = {permits:0, submits:0, wrong:0};
    // Shorten polling in tests that intentionally omit receipts or editors.
    const start = Date.now();
    const clock = Date.now.bind(Date);
    Date.now = () => start + 20 * (clock() - start);
    Object.defineProperty(window,'chrome',{configurable:true,value:{runtime:{
      id:'fixture', onMessage:{addListener:handler => { window.bridge = handler; }},
      sendMessage:async message => {
        if (message.op !== 'permit') return false;
        window.counts.permits++;
        window.beforeSend?.();
        return !window.deny;
      }
    }}});
  });
  for (const file of ['protocol.js', 'thread.js', 'linkedin.js']) {
    await page.addScriptTag({path:path.join(ext, file)});
  }
}
async function run(command, status, submits, permits) {
  const result = await page.evaluate(command => new Promise(resolve => {
    command.deadline = Date.now()+60000;
    const started = window.bridge({op:'run',cmd:command}, {id:'fixture'}, resolve);
    if (!started) resolve({status:'refused'});
  }), command);
  assert.equal(result.status, status, result.reason || JSON.stringify(result));
  assert.deepEqual(await page.evaluate(() => window.counts), {permits, submits, wrong:0});
  if (status === 'confirmed') assert.equal(result.url, url);
  return result;
}
async function thread(mode='ok') {
  await fixture('Alex', `<div class="comments-comment-box" id="top">
      <textarea></textarea><button type="submit">Comment</button></div>
    <section class="comments-comment-item" data-urn="${parent}" id="target">
      <a class="comments-post-meta__profile-link" href="/in/jamie/">Jamie</a>
      <p class="comments-comment-item__main-content">${reply.targetText}</p>
      <button type="button" id="open">Reply</button>${replyBox}
    </section>`);
  await page.evaluate(({mode,nested}) => {
    const find = s => document.querySelector(s);
    const target = find('#target');
    const box = find('#nested');
    find('#open').onclick = () => { if (mode !== 'missing-box') box.hidden = false; };
    find('#top button').onclick = () => window.counts.wrong++;
    find('#nested button').onclick = () => {
      window.counts.submits++;
      const loc = mode === 'misplaced' ? find('article') : target;
      loc.insertAdjacentHTML('beforeend', nested);
      if (mode === 'missing-receipt') loc.lastElementChild.removeAttribute('data-urn');
      if (mode === 'wrong-text') loc.lastElementChild.querySelector('p').innerText = 'Changed';
      if (mode === 'rollback') setTimeout(() => loc.lastElementChild.remove(), 50);
      if (mode === 'wrong-nesting') loc.lastElementChild.dataset.parentCommentUrn='urn:li:comment:(activity:1234567890,332222)';
    };
    const addReply = () => target.insertAdjacentHTML('beforeend', nested);
    if (mode === 'existing') addReply();
    if (mode === 'hidden-existing') {
      addReply();
      target.lastElementChild.hidden = true;
      target.lastElementChild.querySelector('p').innerText = 'I already answered.';
    }
    if (mode === 'different-owner') find('.update-components-actor__meta-link').href = '/in/new-owner/';
    if (mode === 'manual-draft') find('#nested textarea').value = 'Manual draft.';
    if (mode === 'hidden-replies') target.insertAdjacentHTML('beforeend','<button>Show 2 replies</button>');
    window.beforeSend = () => {
      if (mode === 'already-replied') addReply();
      if (mode === 'wrong-profile') find('#target a').href = '/in/different-jamie/';
      if (mode === 'wrong-parent') find('article').dataset.urn = 'urn:li:activity:9999999999';
      if (mode === 'wrong-comment') target.dataset.urn = 'urn:li:comment:(activity:1234567890,222222)';
      if (mode === 'account-swap') find('#actor').href = '/in/not-alex/';
      if (mode === 'edited') find('#target p').innerText = 'New question?';
      if (mode === 'altered-draft') find('#nested textarea').value += ' unexpected';
      if (mode === 'denied') window.deny = true;
    };
  }, {mode,nested});
}
test('verified reply is attached to the exact comment, never the post composer', async () => {
  await thread();
  const result = await run(reply, 'confirmed', 1, 1);
  assert.equal(new URL(result.receipt).searchParams.get('commentUrn'), child);
  assert.equal(await page.locator('#top textarea').inputValue(), '');
});
async function replyAgent(sequence,mode=''){
  await page.evaluate(({sequence,mode})=>{
    window.steps=[];
    globalThis.CirclePublisher={choose:async(cmd,summary,options)=>{
      const step=sequence[window.steps.length];
      const offered=options.map(o=>o.action);
      window.steps.push({step,summary,offered});
      if(step==='stop')throw Error('The reply planner stopped.');
      const selected=options.find(o=>o.action===step);
      if(!selected)throw Error('Missing '+step+' among '+offered+'. '+summary);
      if(mode==='stale'&&step==='submit')document.querySelector('#target p').innerText='Changed during a model call.';
      return selected;
    }};
  },{sequence,mode});
}
test('LinkedIn reply agent can expand verified threads, inspect the recipient, then open a reply on that exact comment',async()=>{
  await thread('hidden-replies');
  await page.evaluate(()=>{
    const target=document.querySelector('#target');
    target.hidden=true;
    target.insertAdjacentHTML('beforebegin','<button id="load">Show more comments</button>');
    const load=document.querySelector('#load');
    load.onclick=()=>{target.hidden=false;load.remove();};
    const more=target.lastElementChild;
    more.onclick=()=>more.remove();
  });
  await replyAgent(['open','inspect','open','open','focus','type','submit']);
  const result=await run({...reply,agentic:true},'confirmed',1,1);
  assert.equal(new URL(result.receipt).searchParams.get('commentUrn'),child);
  assert.equal(await page.locator('#top textarea').inputValue(),'');
  assert.equal(await page.evaluate(()=>window.steps.length),7);
});
test('LinkedIn reply agent uses an already open nested editor without clicking Reply twice',async()=>{
  await thread();
  await page.evaluate(()=>document.getElementById('nested').hidden=false);
  await replyAgent(['type','submit']);
  await run({...reply,agentic:true},'confirmed',1,1);
  assert.deepEqual(await page.evaluate(()=>window.steps.map(s=>s.step)),['type','submit']);
});
for(const mode of ['stale','stop','manual-draft','hidden-existing','wrong-profile','wrong-comment','already-replied','wrong-nesting','rollback']){
  test('LinkedIn reply agent guards against '+mode,async()=>{
    await thread(mode);
    await replyAgent(['open','type',mode==='stop'?'stop':'submit'],mode);
    const sent=['wrong-nesting','rollback'].includes(mode);
    await run({...reply,agentic:true},sent?'unknown':'error',Number(sent),
      Number(!['stale','stop','manual-draft','hidden-existing'].includes(mode)));
    assert.equal(await page.locator('#top textarea').inputValue(),'');
  });
}
for (const mode of ['existing','hidden-existing','different-owner','manual-draft','hidden-replies','missing-box']) {
  test('reply stops before requesting a permit on '+mode, async () => {
    await thread(mode);
    await run(reply, 'error', 0, 0);
  });
}
for (const mode of ['already-replied','wrong-profile','wrong-parent','wrong-comment',
  'account-swap','edited','altered-draft','denied']) {
  test('revalidate nested reply after the permit on '+mode, async () => {
    await thread(mode);
    await run(reply, 'error', 0, 1);
  });
}
for (const mode of ['misplaced','missing-receipt','wrong-text','wrong-nesting','rollback']) {
  test('reply stays unknown without a new, exact, nested receipt on '+mode, async () => {
    await thread(mode);
    await run(reply, 'unknown', 1, 1);
  });
}

async function reactions(mode='ok') {
  await fixture('Jamie', `<button id="main" class="react-button__trigger" aria-label="Reaction button state: no reaction" aria-pressed="false">Like</button>
    <button id="open" type="button" aria-label="Open reactions menu">Options</button>
    <div id="choices" role="menu" hidden>${['Celebrate','Support','Love','Insightful','Funny']
      .map(s => '<button aria-label="React '+s+'">'+s+'</button>').join('')}</div>
    <section class="comments-comment-item"><button id="decoy" class="react-button__trigger" aria-pressed="false">Like</button></section>`);
  await page.evaluate(mode => {
    const find = s => document.querySelector(s);
    const trigger = find('#main');
    const select = value => {
      trigger.setAttribute('aria-pressed','true');
      trigger.setAttribute('aria-label','Reaction button state: '+value);
      trigger.innerText = value;
    };
    if (mode === 'existing') select('Love');
    if (mode === 'ambiguous') trigger.removeAttribute('aria-pressed');
    if (mode === 'missing') find('#choices button').remove();
    find('#open').onclick = () => { find('#choices').hidden = false; };
    find('#decoy').onclick = () => window.counts.wrong++;
    for (const el of [trigger,...document.querySelectorAll('#choices button')]) {
      el.onclick = () => {
        window.counts.submits++;
        if (mode !== 'no-state') select(mode === 'wrong-state' ? 'Funny' : el.innerText);
        if (mode === 'rollback') setTimeout(() => trigger.setAttribute('aria-pressed','false'),50);
      };
    }
    window.beforeSend = () => {
      if (mode === 'changed-account') find('#actor').href='/in/someone-else/';
      if (mode === 'changed-author') find('.update-components-actor__meta-link').href='/in/another-jamie/';
      if (mode === 'changed-text') find('.feed-shared-text').innerText='Updated.';
      if (mode === 'manual-like') select('Like');
      if (mode === 'changed-choice') find('#choices button').innerText='Funny';
    };
  }, mode);
}
for (const body of ['Like','Celebrate','Support','Love','Insightful','Funny']) {
  test('confirm only the exact selected reaction '+body, async () => {
    await reactions();
    await run({...reaction, body}, 'confirmed', 1, 1);
    assert.equal(await page.locator('#main').innerText(), body);
  });
}
for (const mode of ['existing','ambiguous','missing']) {
  test('no duplicate or fallback reaction on '+mode, async () => {
    await reactions(mode);
    await run({...reaction, body:'Celebrate'}, 'error', 0, 0);
  });
}
for (const mode of ['changed-account','changed-author','changed-text','manual-like','changed-choice']) {
  test('revalidate reaction before clicking on '+mode, async () => {
    await reactions(mode);
    await run({...reaction, body:'Celebrate'}, 'error', 0, 1);
  });
}
for (const mode of ['no-state','wrong-state','rollback']) {
  test('reaction without the approved active selection stays unknown on '+mode, async () => {
    await reactions(mode);
    await run(reaction, 'unknown', 1, 1);
  });
}
