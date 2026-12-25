// Every URL is served locally in a temporary, offline Chromium context.
'use strict';
const {test,before,after,beforeEach,afterEach} = require('node:test');
const assert = require('node:assert/strict');
const path = require('node:path');
const {chromium} = require('playwright');
const ext = path.join(__dirname, '../../Extension');
const profile = 'https://www.linkedin.com/in/jamie/';
const account = 'https://www.linkedin.com/in/alex/';
const cmd = {type:'execute', author:'Jamie Kim', url:profile, account, profile, id:'a'.repeat(32),
  installation:'fixture',body:'I liked your talk on open source. Could we stay in touch?'};
let browser, context, page;
before(async () => {
  browser = await chromium.launch({executablePath:process.env.CHROMIUM_PATH || undefined,
    headless:true,args:['--disable-gpu','--disable-background-networking']});
});
after(async () => browser?.close());
beforeEach(async () => {
  context = await browser.newContext({offline:true,serviceWorkers:'block'});
  page = await context.newPage();
  const html = `<!doctype html><meta charset="utf-8">
    <style>[contenteditable]{padding:8px;border:1px solid grey}</style>
    <div class="global-nav__me"><a id="me" href="/in/alex/">My profile</a></div>
    <main><section class="pv-top-card">
      <h1>Jamie Kim</h1><span class="dist-value">2nd</span>
      <button id="invite" aria-haspopup="dialog" aria-label="Invite Jamie Kim to connect">Connect</button>
      <button id="message" aria-label="Message Jamie Kim">Message</button>
    </section></main>
    <div role="dialog" hidden>
      <h2>Personalize your invitation</h2>
      <a id="target" href="/in/jamie/">Jamie Kim</a>
      <button id="note">Add a note</button><button id="without">Send without a note</button>
      <div id="fields" hidden><textarea id="custom-message" maxlength="200"></textarea>
        <button id="send-invite" aria-label="Send invitation">Send</button>
      </div>
    </div>
    <div class="msg-overlay-conversation-bubble" hidden>
      <div class="msg-overlay-bubble-header"><h2><a id="who" href="/in/jamie/">Jamie Kim</a></h2></div>
      <div role="log" class="msg-s-message-list"></div>
      <form class="msg-form" onsubmit="return false">
        <div contenteditable="true" class="msg-form__contenteditable"></div>
        <button type="submit" class="msg-form__send-button">Send</button>
      </form>
    </div>`;
  await context.route('**/*', route => route.request().url() === profile ?
    route.fulfill({status:200,contentType:'text/html',body:html}) : route.abort());
  await page.goto(profile);
  await page.evaluate(({body}) => {
    const q = s => document.querySelector(s);
    const modal = q('[role=dialog]'), bubble = q('.msg-overlay-conversation-bubble');
    window.track = {open:0, permits:0, sent:[], without:0, begins:0, more:0, follow:0};
    window.addEventRow = (value, seconds, id='previous', author='jamie', status='sent') => {
      const event = document.createElement('div');
      event.dataset.messageId = id;
      event.dataset.status = status;
      event.innerHTML = '<a class="msg-s-message-group__profile-link">Sender</a><time></time><p class="msg-s-event-listitem__body"></p>';
      event.querySelector('time').dateTime = new Date(Date.now()+seconds*1000).toISOString();
      event.querySelector('a').href = '/in/'+author+'/';
      event.querySelector('p').innerText = value;
      q('[role=log]').append(event);
    };
    q('#invite').onclick = () => {track.open++;modal.hidden = false;};
    q('#note').onclick = () => {q('#fields').hidden = false;};
    window.markPending = () => {
      modal.hidden = true;
      const state=q('#more') || q('#invite');
      state.textContent = 'Pending';
      state.setAttribute('aria-label','Withdraw invitation sent to Jamie Kim');
      window.afterSubmit?.();
    };
    q('#without').onclick = () => {track.without++;markPending();};
    q('#send-invite').onclick = () => {
      track.sent.push(q('textarea').value);
      markPending();
    };
    q('#message').onclick = () => {track.open++;bubble.hidden = false;};
    q('.msg-form__send-button').onclick = () => {
      const field = q('[contenteditable]');
      track.sent.push(field.innerText);
      addEventRow(field.innerText,0,'new','alex');
      field.innerText = '';
      window.afterSubmit?.();
    };
    const stub = {id:'fixture', onMessage:{addListener:fn => { window.bridge = fn; }},
      sendMessage:async packet => {
        if (packet.op === 'beginConnect') {
          track.begins++;
          window.beforeConnect?.();
          return !window.refuse;
        }
        if (packet.op !== 'permit') return false;
        track.permits++;
        window.beforeSubmit?.();
        return !window.refuse;
      }};
    Object.defineProperty(globalThis,'chrome',{configurable:true,value:{runtime:stub}});
    window.approvedBody = body;
  }, cmd);
  for (const file of ['protocol.js','outreach.js','linkedin.js']) {
    await page.addScriptTag({path:path.join(ext,file)});
  }
});
afterEach(async () => context.close());

async function run(kind,opts={}) {
  const result = await page.evaluate(command => new Promise(resolve => {
    command.approved ??= Date.now()-200;
    command.deadline = Date.now()+30000;
    if (!window.bridge({op:'run',cmd:command},{id:'fixture'},resolve)) resolve({status:'refused'});
  }), {...cmd,kind,...opts});
  const activity = await page.evaluate(() => window.track);
  if(kind!=='connect')assert.equal(activity.without,0,'Never use Send without a note for a noted invitation');
  return {result,...activity};
}

for (const kind of ['message','invitation']) {
  test(kind+' requires the approved profile, exact text, one permit and verified outcome',async () => {
    if (kind === 'message') await page.evaluate(() => addEventRow('Some previous conversation.',-10));
    const {result,permits,sent} = await run(kind);
    assert.equal(result.status,'confirmed',result.reason);
    assert.equal(result.url,profile);
    assert.equal(permits,1);
    assert.deepEqual(sent,[cmd.body]);
  });
  test(kind+' rechecks the visible member after the permit', async () => {
    await page.evaluate(() => {window.beforeSubmit=()=>{document.querySelector('h1').innerText='Jamie Lee';};});
    const {result,permits,sent} = await run(kind);
    assert.equal(result.status,'error',result.reason);
    assert.equal(permits,1);
    assert.deepEqual(sent,[]);
  });
  test(kind+' cannot run on a different signed-in profile', async () => {
    await page.evaluate(() => {document.querySelector('#me').href='/in/sam/';});
    const {result,open,permits,sent} = await run(kind);
    assert.equal(result.status,'error');
    assert.equal(open+permits+sent.length,0);
  });
  test(kind+' marks an interrupted receipt unknown without a second click', async () => {
    await page.evaluate(() => {window.afterSubmit=()=>{document.querySelector('#me').href='/in/sam/';};});
    const {result,permits,sent} = await run(kind);
    assert.equal(result.status,'unknown',result.reason);
    assert.equal(permits,1);
    assert.deepEqual(sent,[cmd.body]);
  });
}
for (const [issue,mutate] of [
  ['unverified one-click Connect',()=>document.querySelector('#invite').removeAttribute('aria-haspopup')],
  ['existing connection',()=>{document.querySelector('.dist-value').innerText='1st';}],
  ['pending invite',()=>{document.querySelector('#invite').innerText='Pending';}],
  ['unrelated dialog',()=>{document.querySelector('#target').href='/in/other/';}],
  ['no note offered',()=>document.querySelector('#note').remove()],
  ['pre-existing note',()=>{document.querySelector('textarea').value='Existing draft';}],
  ['conflicting Send label',()=>{document.querySelector('#send-invite').setAttribute('aria-label','Send without a note');}],
  ['truncated note',()=>{document.querySelector('textarea').maxLength=8;}],
  ['note changed before click',()=>{window.beforeSubmit=()=>{document.querySelector('textarea').value='Wrong!';};}],
  ['recipient changed before click',()=>{window.beforeSubmit=()=>{document.querySelector('#target').href='/in/sam/';};}],
  ['permit refused',()=>{window.refuse=true;}]
]) {
  test('invitation blocked on '+issue,async () => {
    await page.evaluate(mutate);
    const {result,sent} = await run('invitation');
    assert.equal(result.status,'error',result.reason);
    assert.deepEqual(sent,[]);
  });
}
for (const [issue,mutate] of [
  ['duplicate',()=>addEventRow(approvedBody,-10)],
  ['unknown timestamp',()=>{addEventRow('Hello',-10);document.querySelector('time').remove();}],
  ['newer reply',()=>addEventRow('Incoming',5)],
  ['unread history',()=>{document.querySelector('[role=log]').dataset.unread='true';}],
  ['other participant in history',()=>addEventRow('Another participant',-10,'old','sam')],
  ['late loading prior message',()=>document.querySelector('#message').addEventListener('click',()=>setTimeout(()=>addEventRow('Incoming',0),60))],
  ['pre-existing draft',()=>{document.querySelector('[contenteditable]').innerText='Do not erase';}],
  ['group',()=>{document.querySelector('.msg-overlay-conversation-bubble').dataset.isGroup='true';}],
  ['extra linked participant',()=>document.querySelector('h2 a, #who').insertAdjacentHTML('afterend','<a href="/in/sam/">Sam</a>')],
  ['wrong profile with same name',()=>{document.querySelector('#who').href='/in/other/';}],
  ['thread change',()=>{window.beforeSubmit=()=>addEventRow('Wait!',0);}],
  ['recipient change',()=>{window.beforeSubmit=()=>{document.querySelector('#who').href='/in/other/';};}],
  ['wrong sender',()=>{window.beforeSubmit=()=>{document.querySelector('#me').href='/in/other/';};}],
  ['changed text',()=>{window.beforeSubmit=()=>{document.querySelector('[contenteditable]').innerText='Other text';};}]
]) {
  test('message blocked on '+issue,async () => {
    await page.evaluate(mutate);
    const {result,sent} = await run('message');
    assert.equal(result.status,'error',result.reason);
    assert.deepEqual(sent,[]);
    assert.ok(!JSON.stringify(result).includes('Incoming'));
  });
}
test('an invitation requires a nonempty note within the exact length limit',async () => {
  for (const body of ['', 'x'.repeat(201)]) {
    const {result,open} = await run('invitation',{body});
    assert.equal(result.status,'refused');
    assert.equal(open,0);
  }
});
test('a new message with a mismatched sender never counts as confirmed',async () => {
  await page.evaluate(() => {
    window.afterSubmit=()=>{
      document.querySelector('[role=log] a').href='/in/sam/';
      // End the receipt window without making the offline suite wait 7.5 seconds.
      const start = Date.now();
      let ticks = 0;
      Date.now = () => start + 1000*ticks++;
    };
  });
  const {result,sent} = await run('message');
  assert.equal(result.status,'unknown',result.reason);
  assert.deepEqual(sent,[cmd.body]);
});
test('an invitation needs a profile receipt even after a successful-looking click',async () => {
  await page.evaluate(() => {
    window.afterSubmit=()=>{
      document.querySelector('#invite').remove();
      const start = Date.now();
      let ticks = 0;
      Date.now = () => start + 1000*ticks++;
    };
  });
  const {result,sent} = await run('invitation');
  assert.equal(result.status,'unknown',result.reason);
  assert.deepEqual(sent,[cmd.body]);
});

const judgment={agentic:true,judgment:true};
async function simulate(sequence){
  await page.evaluate(sequence=>{
    const runtime=chrome.runtime,send=runtime.sendMessage;
    window.track.pages=[];
    runtime.sendMessage=msg=>{
      if(msg.op!=='publishStep')return send(msg);
      const step=sequence[track.pages.length];
      track.pages.push({evidence:JSON.parse(msg.page.evidence),page:msg.page});
      if(step==='stop')return {action:'stop',target:0};
      const next=msg.page.options.find(o=>o.action===step);
      if(!next)throw Error('Missing fixture action '+step);
      return {action:next.action,target:next.id};
    };
  },sequence);
}
async function receipt(kind){
  return page.evaluate(cmd=>{
    let result;
    window.bridge({op:'deliveryEvidence',cmd},{id:'fixture'},value=>result=value);
    return result;
  },{...cmd,kind,...judgment,...(kind==='connect'?{body:'Connect'}:{})});
}
test('agent selects a personal invitation note and reads its pending state',async()=>{
  await simulate(['open','open','type','submit']);
  const r=await run('invitation',judgment);
  assert.equal(r.result.status,'submitted',r.result.reason);
  assert.deepEqual(r.sent,[cmd.body]);
  assert.equal(r.pages.at(-1).evidence.draft,cmd.body);
  const e=await receipt('invitation');
  assert.equal(e.candidates[0].text,'Invitation pending');
  assert.equal(e.candidates[0].url,profile);
  assert.equal(e.candidates[0].receipt,'');
  assert.ok(!JSON.stringify(e).includes(cmd.body));
});
test('agent sees prior own LinkedIn messages without peer text and can reuse an existing draft',async()=>{
  await page.evaluate(()=>{
    addEventRow('Peer private words',-11,'peer');
    addEventRow(approvedBody,-10,'prior','alex');
    document.querySelector('[contenteditable]').innerText=approvedBody.replace('liked your','liked  your');
  });
  assert.deepEqual(await receipt('message'),{candidates:[],links:[]});
  await simulate(['open','submit']);
  const r=await run('message',judgment);
  assert.equal(r.result.status,'submitted',r.result.reason);
  assert.equal(r.sent.length,1);
  assert.equal(r.pages[1].evidence.enteredByCircle,false);
  assert.equal(r.pages[1].evidence.own.length,1);
  assert.match(r.pages[1].evidence.own[0].detail,/prior/);
  const e=await receipt('message');
  assert.equal(e.candidates.length,2);
  assert.match(e.candidates[0].detail,/new/);
  assert.match(e.candidates[0].detail,/T\d\d:/);
  assert.ok(!JSON.stringify([e,r.pages]).includes('Peer private words'));
});
test('agent-operated message transmits current composer text but no incoming content',async()=>{
  await page.evaluate(()=>addEventRow('Peer private words',-15));
  await simulate(['open','type','submit']);
  const r=await run('message',judgment);
  assert.equal(r.result.status,'submitted',r.result.reason);
  assert.equal(r.pages.at(-1).evidence.draft,cmd.body);
  assert.ok(r.pages.at(-1).evidence.enteredByCircle);
  await page.evaluate(()=>document.querySelector('[data-message-id=new]').dataset.status='failed');
  assert.deepEqual(await receipt('message'),{candidates:[],links:[]});
});
for(const [kind,issue,mutate] of [
  ['message','group',()=>document.querySelector('.msg-overlay-conversation-bubble').dataset.isGroup='true'],
  ['message','changed draft',()=>{window.beforeSubmit=()=>document.querySelector('[contenteditable]').innerText='Changed after the decision';}],
  ['message','changed recipient',()=>{window.beforeSubmit=()=>document.querySelector('#who').href='/in/pat/';}],
  ['invitation','one-click invitation',()=>document.querySelector('#invite').removeAttribute('aria-haspopup')],
  ['invitation','changed note',()=>{window.beforeSubmit=()=>document.querySelector('textarea').value='Wrong!';}],
  ['invitation','changed recipient',()=>{window.beforeSubmit=()=>document.querySelector('#target').href='/in/pat/';}]
])test('agent-operated '+kind+' stops on '+issue,async()=>{
  await page.evaluate(mutate);
  await simulate(kind==='message'?['open','type','submit']:['open','open','type','submit']);
  const r=await run(kind,judgment);
  assert.equal(r.result.status,'error',r.result.reason);
  assert.deepEqual(r.sent,[]);
  if(issue==='one-click invitation')assert.equal(r.open,0);
});
test('agent sees a pending invitation and can decline it',async()=>{
  await page.evaluate(()=>document.querySelector('#invite').innerText='Pending');
  await simulate(['stop']);
  const r=await run('invitation',judgment);
  assert.equal(r.pages[0].evidence.pending,true);
  assert.equal(r.open,0);
  assert.equal(r.sent.length,0);
});

const plain={...judgment,body:'Connect'};
async function moveConnectToMenu(portal=false) {
  await page.evaluate(portal=>{
    const card=document.querySelector('main section');
    const invite=document.querySelector('#invite');
    card.insertAdjacentHTML('beforeend','<button id="follow">Follow</button>'+
      '<button id="more" aria-label="More actions" aria-expanded="false">…</button>');
    const more=card.querySelector('#more');
    card.querySelector('#follow').onclick=()=>track.follow++;
    const menu=document.createElement('div');
    menu.hidden=true;
    menu.id='choices';
    menu.setAttribute('role','menu');
    invite.setAttribute('role','menuitem');
    menu.append(invite);
    if(portal)more.setAttribute('aria-controls',menu.id);
    (portal?document.body:card).append(menu);
    more.onclick=()=>{
      track.more++;
      more.setAttribute('aria-expanded','true');
      menu.hidden=false;
    };
    invite.addEventListener('click',()=>{menu.hidden=true;more.setAttribute('aria-expanded','false');});
  },portal);
}
for (const source of ['top card','More menu','More portal']) {
  test('agent can choose Connect from the '+source+' and send without a note',async()=>{
    if(source!=='top card')await moveConnectToMenu(source==='More portal');
    await simulate(source==='top card'?['open','submit']:['open','open','submit']);
    const r=await run('connect',plain);
    assert.equal(r.result.status,'submitted',r.result.reason);
    if(source!=='top card'){
      assert.equal(r.more,1);
      assert.match(r.pages[0].page.options[0].label,/More/);
      assert.match(r.pages[1].page.summary,/menu open/);
    }
    assert.equal(r.pages.at(-1).evidence.draft,'Connect');
    assert.equal(r.pages.at(-1).evidence.direct,undefined);
    assert.ok(!r.pages.flatMap(p=>p.page.options).some(o=>o.action==='type'||/follow/i.test(o.label)));
    assert.deepEqual([r.begins,r.permits,r.open,r.without,r.follow,r.sent],[0,1,1,1,0,[]]);
    const e=await receipt('connect');
    assert.equal(e.candidates[0].url,profile);
    assert.equal(e.candidates[0].text,'Invitation pending');
  });
}
test('a noted invitation remains a separate choice after opening More',async()=>{
  await moveConnectToMenu(true);
  await simulate(['open','open','open','type','submit']);
  const r=await run('invitation',judgment);
  assert.equal(r.result.status,'submitted',r.result.reason);
  assert.deepEqual([r.more,r.open,r.begins,r.without,r.sent],[1,1,0,0,[cmd.body]]);
  assert.equal(r.pages.at(-1).evidence.draft,cmd.body);
});
test('Connect can send in one click and the final submit just acknowledges the new Pending state',async()=>{
  await page.evaluate(()=>{
    const invite=document.querySelector('#invite');
    invite.removeAttribute('aria-haspopup');
    invite.removeAttribute('aria-label');
    invite.onclick=()=>{track.open++;markPending();};
  });
  await simulate(['connect','submit']);
  const r=await run('connect',plain);
  assert.equal(r.result.status,'submitted',r.result.reason);
  assert.deepEqual([r.begins,r.permits,r.open,r.without,r.sent],[1,1,1,0,[]]);
  assert.deepEqual(r.pages.map(p=>p.evidence.draft),['Connect','Connect']);
  assert.deepEqual(r.pages.map(p=>p.evidence.direct),[undefined,true]);
  assert.ok(r.pages[1].evidence.pending);
  assert.match(r.pages[1].page.options[0].label,/No new click/);
  assert.equal((await receipt('connect')).candidates[0].text,'Invitation pending');
});
test('a plain Connect under More can open a dialog and wait for a separate no-note choice',async()=>{
  await moveConnectToMenu(true);
  await page.evaluate(()=>document.querySelector('#invite').removeAttribute('aria-haspopup'));
  await simulate(['open','connect','submit']);
  const r=await run('connect',plain);
  assert.equal(r.result.status,'submitted',r.result.reason);
  assert.deepEqual([r.more,r.begins,r.permits,r.open,r.without,r.follow],[1,1,1,1,1,0]);
  assert.deepEqual(r.pages.map(p=>p.evidence.draft),[null,'Connect','Connect']);
  assert.equal(r.pages[2].evidence.direct,undefined);
  assert.equal(r.pages[2].evidence.pending,false);
});
test('agent can decline to send after Connect opens a dialog',async()=>{
  await page.evaluate(()=>document.querySelector('#invite').removeAttribute('aria-haspopup'));
  await simulate(['connect','stop']);
  const r=await run('connect',plain);
  assert.deepEqual([r.begins,r.permits,r.open,r.without,r.sent],[1,0,1,0,[]]);
  assert.notEqual(r.result.status,'submitted');
  assert.equal((await receipt('connect')).candidates.length,0);
});
for (const [issue,mutate] of [
  ['denied begin',()=>{window.refuse=true;}],
  ['member changed before Connect',()=>{window.beforeConnect=()=>document.querySelector('h1').innerText='Pat';}],
  ['Pending appeared before Connect',()=>{window.beforeConnect=()=>window.markPending();}],
  ['target changed before Connect',()=>{window.beforeConnect=()=>document.querySelector('#invite').setAttribute('aria-label','Invite Pat to connect');}]
])test('no instant connection on '+issue,async()=>{
  await page.evaluate(()=>document.querySelector('#invite').removeAttribute('aria-haspopup'));
  await page.evaluate(mutate);
  await simulate(['connect']);
  const r=await run('connect',plain);
  assert.equal(r.result.status,'error',r.result.reason);
  assert.deepEqual([r.begins,r.permits,r.open,r.without],[1,0,0,0]);
});
for(const [issue,mutate] of [
  ['already pending',()=>document.querySelector('h1').insertAdjacentHTML('afterend','<button disabled>Pending</button>')],
  ['already connected',()=>document.querySelector('.dist-value').innerText='1st'],
  ['unrelated member',()=>document.querySelector('#invite').setAttribute('aria-label','Invite Pat to connect')],
  ['suggested member',()=>document.querySelector('#invite').outerHTML='<section><a href="/in/pat/">Pat</a><button>Connect</button></section>'],
  ['unrelated menu',()=>document.querySelector('#invite').outerHTML='<div role="menu"><button>Connect</button></div>']
])test('agent sees no Connect option for '+issue,async()=>{
  await page.evaluate(mutate);
  await simulate(['stop']);
  const r=await run('connect',plain);
  assert.deepEqual(r.pages[0].page.options.map(o=>o.action),['wait']);
  assert.deepEqual([r.begins,r.permits,r.open,r.without],[0,0,0,0]);
});
for(const [issue,mutate] of [
  ['different dialog recipient',()=>{window.beforeSubmit=()=>document.querySelector('#target').href='/in/pat/';}],
  ['existing note',()=>{window.beforeSubmit=()=>document.querySelector('#fields').hidden=false;}],
  ['denied permit',()=>{window.refuse=true;}],
  ['account change',()=>{window.beforeSubmit=()=>document.querySelector('#me').href='/in/pat/';}]
])test('no Send without a note on '+issue,async()=>{
  await page.evaluate(mutate);
  await simulate(['open','submit']);
  const r=await run('connect',plain);
  assert.equal(r.result.status,'error',r.result.reason);
  assert.deepEqual([r.begins,r.permits,r.open,r.without],[0,1,1,0]);
});
test('unsupported connection commands cannot enter manual or note handling',async()=>{
  for (const opts of [{body:'Connect'},{...judgment,body:'Note'},{...plain,judgment:false},{...plain,profile:account}]) {
    const r=await run('connect',opts);
    assert.equal(r.result.status,'refused');
    assert.deepEqual([r.begins,r.permits,r.open,r.without],[0,0,0,0]);
  }
});
test('profile read and connection use the same second-level headline card on the requested route',async()=>{
  await page.evaluate(()=>{
    document.querySelector('main section').removeAttribute('class');
    document.querySelector('h1').outerHTML='<h2>Jamie Kim</h2>';
    document.querySelector('main').insertAdjacentHTML('beforeend','<article data-urn="urn:li:activity:56781234">'+
      '<a data-view-name="feed-actor-name" href="/in/jamie/">Jamie Kim</a><p data-view-name="feed-commentary">An unrelated post</p></article>');
    setTimeout(()=>document.querySelector('main h2').insertAdjacentHTML('afterend',
      '<p data-testid="profile-headline">Climate robotics founder</p>'),100);
  });
  const result=await page.evaluate(cmd=>new Promise(resolve=>{
    if(!window.bridge({op:'run',managed:true,cmd:{...cmd,type:'read',kind:undefined,source:'profile',limit:1,since:0,deadline:Date.now()+25000}},
      {id:'fixture'},resolve))resolve({status:'refused'});
  }),cmd);
  assert.equal(result.status,'ok',result.reason);
  assert.deepEqual(result.items.map(o=>[o.author,o.text,o.profile]),[['Jamie Kim','Climate robotics founder',profile]]);
  await simulate(['open','submit']);
  const r=await run('connect',plain);
  assert.equal(r.result.status,'submitted',r.result.reason);
  assert.equal(r.without,1);
});
test('agent can reveal a connection control below the fold before opening it',async()=>{
  await page.evaluate(()=>{
    document.querySelector('#invite').style.cssText='display:block;margin-top:1100px';
    document.querySelector('#without').style.cssText='display:block;margin-top:1100px';
  });
  await simulate(['scroll','open','scroll','submit']);
  const r=await run('connect',plain);
  assert.equal(r.result.status,'submitted',r.result.reason);
  assert.equal(r.pages[0].evidence.name,cmd.author);
  assert.equal(r.pages[0].evidence.profile,cmd.profile);
  assert.deepEqual(r.pages[1].evidence.controls,['Invite Jamie Kim to connect']);
  assert.equal(r.without,1);
});
test('a different member’s pending invitation is never a receipt',async()=>{
  await page.evaluate(()=>{
    markPending();
    document.querySelector('#invite').setAttribute('aria-label','Withdraw invitation sent to Pat');
  });
  assert.deepEqual(await receipt('connect'),{candidates:[],links:[]});
});

async function composeLinks(mode){
  await page.evaluate(mode=>{
    const button=document.querySelector('#message');
    const member='ACoAAFixtureProfile12345';
    const make=(screen,recipient=member)=>{
      const el=document.createElement('a');
      el.textContent='Message';
      el.href='/messaging/compose/?'+new URLSearchParams({profileUrn:'urn:li:fsd_profile:'+member,recipient,upsellSlot:'PROFILE_MESSAGE_ACTION',screenContext:screen,interop:'msgOverlay'});
      el.onclick=e=>{e.preventDefault();button.onclick();};
      return el;
    };
    const primary=make('NON_SELF_PROFILE_VIEW',mode==='wrong'?'ACoAAOtherProfile12345':member);
    if(mode==='twice')button.before(make('NON_SELF_PROFILE_VIEW'));
    if(mode==='extra')primary.href+='&recipient=ACoAAOtherProfile12345';
    const highlights=make('PROFILE_HIGHLIGHTS');
    highlights.onclick=e=>{e.preventDefault();track.wrong=true;};
    button.replaceWith(primary,highlights);
  },mode);
}
test('profile message overlay opens only the member action and verifies the thread', async ()=>{
  await composeLinks('ok');
  await simulate(['open','type','submit']);
  const r=await run('message',judgment);
  assert.equal(r.result.status,'submitted',r.result.reason);
  assert.deepEqual(r.sent,[cmd.body]);
  assert.ok(!r.wrong);
});
for(const mode of ['wrong','extra','twice'])test('rejects ambiguous message overlay '+mode,async()=>{
  await composeLinks(mode);
  await simulate(['stop']);
  const r=await run('message',judgment);
  assert.ok(!r.pages[0].page.options.some(x=>x.action==='open'));
  assert.deepEqual(r.sent,[]);
});

for(const mode of ['ok','other','group','wrong profile','switch','existing text'])test('shadow compose verifies a sole LinkedIn recipient: '+mode,async()=>{
  await page.evaluate(mode=>{
    const host=document.createElement('div');
    document.body.append(host);
    const root=host.attachShadow({mode:'open'});
    root.innerHTML='<style>[contenteditable]{padding:6px;border:1px solid grey}</style><div class="msg-overlay-conversation-bubble"><div class="msg-connections-typeahead__added-recipients"><button aria-label="Remove Jamie Kim">x</button></div><input role="combobox"><a href="/in/jamie/">Jamie Kim Profile</a><a href="/in/jamie/">Jamie Kim</a><form class="msg-form" onsubmit="return false"><div contenteditable="true" role="textbox"></div><button type="submit">Send</button></form></div>';
    const field=root.querySelector('[contenteditable]');
    const remove=root.querySelector('button');
    if(mode==='other')remove.setAttribute('aria-label','Remove Other');
    if(mode==='wrong profile')root.querySelector('a').href='/in/pat/';
    if(mode==='group')remove.after(remove.cloneNode(true));
    if(mode==='existing text')field.textContent='Other draft';
    if(mode==='switch')window.beforeSubmit=()=>remove.setAttribute('aria-label','Remove Other');
    root.querySelector('button[type=submit]').onclick=()=>track.sent.push(field.innerText);
  },mode);
  await simulate(['type','submit']);
  const r=await run('message',judgment);
  assert.deepEqual(r.sent,mode==='ok'?[cmd.body]:[],r.result.reason);
  if(mode==='ok')assert.equal(r.permits,1);
});

test('LinkedIn blank paragraph is not a one-character unsent draft', async()=>{
  await page.evaluate(()=>document.querySelector('[contenteditable]').innerHTML='<p><br></p>');
  await simulate(['open','type','submit']);
  const r=await run('message',judgment);
  assert.equal(r.pages[1].evidence.draft,'');
  assert.equal(r.pages[2].evidence.draft,cmd.body);
  assert.deepEqual(r.sent,[cmd.body]);
});

for(const mode of ['enter','loss','deny','changed','ambiguous'])test('single permitted Enter in message composer: '+mode,async()=>{
  await page.evaluate(mode=>{
    const f=document.querySelector('[contenteditable]');
    document.querySelector('.msg-form__send-button').remove();
    const hint=document.createElement('span');
    hint.textContent=mode==='ambiguous'?'Press Enter for a new line':'Press Enter to Send';
    f.after(hint);
    f.onkeydown=e=>{
      if(e.key==='Enter'&&e.keyCode===13){track.sent.push(f.innerText);e.preventDefault();}
    };
    if(mode==='loss')window.beforeSubmit=()=>hint.remove();
    if(mode==='deny')window.refuse=true;
    if(mode==='changed')window.beforeSubmit=()=>document.querySelector('#who').href='/in/pat/';
  },mode);
  await simulate(['open','type','submit']);
  const r=await run('message',judgment);
  assert.deepEqual(r.sent, mode==='enter'?[cmd.body]:[],r.result.reason);
  if(mode==='enter')assert.equal(r.permits,1);
});

for(const mode of ['ok','hidden label','account','peer','body','other author','group','pending','missing id','duplicate','no time','no sender','no sent label','wrong'])test('shadow receipt binds the approved private message: '+mode,async()=>{
  await composeLinks(mode);
  await page.evaluate(mode=>{
    document.querySelector('#me').textContent=mode==='account'?'Different Owner':'Alex Test';
    const host=document.createElement('div');
    document.body.append(host);
    const root=host.attachShadow({mode:'open'});
    root.innerHTML='<div class="msg-overlay-conversation-bubble"><h2><a href="/in/ACoAAFixtureProfile12345/">Jamie Kim</a></h2><button aria-label="Close your conversation with Jamie Kim and Alex Test">x</button><div class="msg-s-message-list"><div class="msg-s-message-list__event"><a class="msg-s-message-group__profile-link" href="/in/ACoAAFixtureOwner12345/">Alex Test</a><span class="visually-hidden">Alex Test sent the following messages at 2:37 PM</span><time>2:37 PM</time><div data-event-urn="urn:li:msg_message:fixture"><p class="msg-s-event-listitem__body"></p></div></div><div>Incoming private text</div></div></div>';
    const q=s=>root.querySelector(s);
    q('p').textContent=approvedBody;
    if(mode==='hidden label'){q('button').textContent=q('button').ariaLabel;q('button').removeAttribute('aria-label');}
    if(mode==='peer')q('h2 a').href='/in/pat/';
    if(mode==='body')q('p').textContent+=' Extra';
    if(mode==='other author')q('span').textContent='Jamie Kim sent the following messages at 2:37 PM';
    if(mode==='group')q('button').ariaLabel+=' and Pat';
    if(mode==='pending')q('[data-event-urn]').dataset.status='pending';
    if(mode==='missing id')q('[data-event-urn]').removeAttribute('data-event-urn');
    if(mode==='duplicate')q('[data-event-urn]').after(q('[data-event-urn]').cloneNode(true));
    if(mode==='no time')q('time').remove();
    if(mode==='no sender')q('.msg-s-message-group__profile-link').remove();
    if(mode==='no sent label')q('span').remove();
  },mode);
  const e=await receipt('message');
  assert.equal(e.candidates.length,['ok','hidden label'].includes(mode)?1:0);
  assert.ok(!JSON.stringify(e).includes('Incoming private text'));
  if(e.candidates.length){
    assert.equal(e.candidates[0].text,cmd.body);
    assert.ok(e.candidates[0].detail.includes('Direct recipient '+profile));
    assert.deepEqual(e,await receipt('message'));
  }
  assert.equal(await page.evaluate(()=>track.permits),0);
});
