/* Run the X content script and publication protocol in offline Chromium.
   The worker and the model are fixtures. No request can leave the browser. */
'use strict';
const {test,before,after,beforeEach,afterEach}=require('node:test');
const assert=require('node:assert/strict');
const path=require('node:path');
const crypto=require('node:crypto');
const {chromium}=require('playwright');
const ext=process.env.BRIDGE_SOURCE || path.join(__dirname,'../../Extension');
const home='https://x.com/home',account='https://x.com/alex',profile='https://x.com/jo';
const parent=profile+'/status/111',link=account+'/status/222',source='https://example.org/study';
const common={type:'execute',id:'f'.repeat(32),installation:'fixture',account,agentic:true,judgment:true};
const reply={...common,kind:'comment',url:parent,profile,author:'Jo',targetText:'Which measure?',body:'I would check conversion.'};
const referralReply={...reply,body:'I would ask @ops_dev about conversion.',
  referral:{name:'ops_dev',profile:'https://x.com/ops_dev'}};
const post={...common,kind:'post',url:home,body:'Where should we start?',audience:'default',altText:'Polling',
  imageSHA256:crypto.createHash('sha256').digest('hex'),
  publish:{Kind:'poll',FormatRev:1,Question:'Where should we start?',Options:['Scope','Cost']}};
const tweet=(who='alex',id='222',body=reply.body,extra='')=>'<article data-testid="tweet">'+
  '<div data-testid="User-Name"><a href="/'+who+'">'+who+'</a></div>'+
  '<a href="/'+who+'/status/'+id+'"><time datetime="'+new Date().toISOString()+'">now</time></a>'+
  '<div data-testid="tweetText">'+body+'</div>'+extra+'</article>';
const target=tweet('jo','111',reply.targetText);
const box='<div id="reply"><textarea aria-label="Write a reply"></textarea><button>Send reply</button></div>';
let page,context,browser;
before(async()=>{
  browser=await chromium.launch({executablePath:process.env.CHROMIUM_PATH||undefined,headless:true,
    args:['--disable-gpu','--disable-background-networking']});
});
after(async()=>await browser?.close());
beforeEach(async()=>{
  context=await browser.newContext({offline:true,serviceWorkers:'block'});
  page=await context.newPage();
});
afterEach(async()=>await context.close());
async function fixture(markup,url=parent) {
  await context.route('**/*',r=>r.request().url()===url?r.fulfill({contentType:'text/html',
    body:'<!doctype html><meta charset="utf-8"><header><nav><a href="/alex" aria-label="Profile">Profile</a></nav></header>'+
      '<div role="main">'+markup+'</div>'}):r.abort());
  await page.goto(url);
  await page.evaluate(()=>{
    window.steps=[];
    window.clicks=0;
    window.insertions=0;
    document.addEventListener('input',e=>{if(e.target.matches('textarea'))window.insertions++;});
    document.addEventListener('click',e=>{if(e.target.matches('button')&&/^(Send reply|Post now)$/.test(e.target.innerText))window.clicks++;});
    const runtime={id:'fixture',onMessage:{addListener:fn=>{window.controller=fn;}},
      sendMessage:async msg=>{
        if(msg.op==='permit'){window.onPermit?.();return true;}
        if(msg.op!=='publishStep')return false;
        window.steps.push(msg.page);
        const action=window.sequence.shift()||'stop';
        if(typeof action==='object')return action;
        const option=msg.page.options.find(o=>o.action===action);
        return {action,target:option?.id||0};
      }};
    Object.defineProperty(globalThis,'chrome',{configurable:true,value:{runtime}});
  });
  for (const file of ['protocol.js','x.js']) await page.addScriptTag({path:path.join(ext,file)});
}
async function request(op,cmd,sequence=[]) {
  return page.evaluate(({op,cmd,sequence})=>new Promise(resolve=>{
    window.sequence=sequence;
    cmd.approved=Date.now()-4000;
    cmd.deadline=Date.now()+30000;
    const expects=controller({op,cmd,managed:true},{id:'fixture'},resolve);
    if(!expects)resolve({status:'refused'});
  }),{op,cmd,sequence});
}
const run=(sequence,cmd=reply)=>request('run',cmd,sequence);
const evidence=(cmd=reply)=>request('deliveryEvidence',cmd);
const state=()=>page.evaluate(()=>({clicks,insertions,steps}));
test('X referral preserves the approved handle without changing the original reply destination',async()=>{
  await fixture(target+box.replace('<textarea','Replying to <a href="/jo">@jo</a><textarea'));
  const result=await run(['type','submit'],referralReply);
  const {steps,clicks,insertions}=await state();
  assert.equal(result.status,'submitted',result.reason);
  assert.deepEqual([clicks,insertions],[1,1]);
  assert.equal(JSON.parse(steps[0].evidence).referral,undefined);
  const data=JSON.parse(steps.at(-1).evidence);
  assert.equal(data.draft,referralReply.body);
  assert.deepEqual(data.referral,referralReply.referral);
  assert.match(steps.at(-1).summary,/Status page https:\/\/x\.com\/jo\/status\/111/);
});
test('X referral rejects unapproved, mixed or extra mentions before touching the editor',async()=>{
  await fixture(target+box);
  for(const cmd of [
    {...reply,body:referralReply.body},
    {...referralReply,referral:{name:'ops_dev',profile:'https://x.com/other'}},
    {...referralReply,body:referralReply.body+' @other'},
    {...referralReply,body:referralReply.body+' ＠other'},
    {...referralReply,mentionURL:referralReply.referral.profile,mentionName:'ops_dev'}
  ])assert.equal((await run(['type','submit'],cmd)).status,'refused');
  assert.deepEqual(await state(),{clicks:0,insertions:0,steps:[]});
});
for (const saved of [true,false]) {
  test('X gives the agent an unapproved mention in a '+(saved?'saved':'site-modified')+' reply draft',async()=>{
    await fixture(target+box.replace('<textarea','Replying to <a href="/jo">@jo</a><textarea'));
    await page.locator('textarea').evaluate((field,saved)=>{
      if (saved) field.value='Ask @other about conversion.';
      else field.oninput=()=>{field.value+=' ＠other';};
    },saved);
    const result=await run(saved?['stop']:['type','stop']);
    assert.equal(result.status,'error',result.reason);
    assert.match(result.reason,/model declined|no reason for stopping/i);
    const {clicks,insertions}=await state();
    assert.deepEqual([clicks,insertions],[0,saved?0:1]);
  });
}
for(const replacement of ['@ops_dev2','@ops_dev @other','@ops_dev ＠other','ops_dev']){
  test('X referral blocks the changed draft '+replacement+' before the final click',async()=>{
    await fixture(target+box);
    await page.evaluate(value=>{window.onPermit=()=>{
      const field=document.querySelector('textarea');
      field.value=field.value.replace('@ops_dev',value);
    };},replacement);
    const result=await run(['type','submit'],referralReply);
    assert.equal(result.status,'error',result.reason);
    assert.equal((await state()).clicks,0);
  });
}
for(const path of ['/Ops_Dev','/other','https://example.org/ops_dev']){
  test('X gives the agent saved draft link evidence for '+path,async()=>{
    const draft=referralReply.body.replace('@ops_dev','@<a href="'+path+'">ops_dev</a>');
    await fixture(target+box.replace('<textarea aria-label="Write a reply"></textarea>',
      '<div role="textbox" aria-label="Write a reply" contenteditable="true">'+draft+'</div>'));
    const result=await run(['stop'],referralReply);
    assert.equal(result.status,'error',result.reason);
    assert.match(result.reason,/model declined|no reason for stopping/i);
    assert.equal((await state()).clicks,0);
  });
}
test('X referral evidence requires a linked mention in the published reply itself',async()=>{
  const body=referralReply.body.replace('@ops_dev','<a href="/Ops_Dev">@Ops_Dev</a>');
  await fixture(target+tweet('alex',222,body,'<a href="/ops_dev">@ops_dev</a>'));
  const {candidates}=await evidence(referralReply);
  assert.equal(candidates.length,1);
  assert.equal(candidates[0].receipt,parent);
  assert.equal(candidates[0].url,link);
  assert.deepEqual(candidates[0].referral,referralReply.referral);
  assert.match(candidates[0].detail,/Tagged @ops_dev \(https:\/\/x\.com\/ops_dev\)/);
  for(const markup of ['<a href="/other">@ops_dev</a>','@ops_dev','<a href="/ops_dev">@ops_dev</a> @other']){
    await page.locator('[data-testid="tweetText"]').last().evaluate((el,s)=>el.innerHTML=s,
      referralReply.body.replace('@ops_dev',markup));
    const result=await evidence(referralReply);
    assert.deepEqual(result.candidates,[]);
    assert.equal(result.leads[0].url,link);
    assert.equal(result.leads[0].referral,undefined);
    assert.match(result.leads[0].detail,/Referral link unconfirmed/);
    assert.doesNotMatch(result.leads[0].detail,/Tagged @/);
  }
});
for(const [name,choice,reason] of [
  ['bare stop','stop','Waiting for the Reply button to become enabled.'],
  ['Mac explanation',{action:'stop',target:0,error:'The draft has changed.'},'The draft has changed.'],
  ['agent timeout',{action:'stop',target:0,error:'The publishing agent did not respond in time.'},'The publishing agent did not respond in time.']
])test('X reply surfaces the right reason on step 3 for '+name,async()=>{
  await fixture(target+box);
  await page.locator('button').evaluate(n=>n.disabled=true);
  const result=await run(['focus','type',choice]);
  const {steps,clicks,insertions}=await state();
  assert.equal(steps.length,3);
  assert.equal(result.status,'error');
  assert.equal(result.reason,reason);
  assert.deepEqual([clicks,insertions],[0,1]);
});
test('X step 3 can decline an available submit without a click',async()=>{
  await fixture(target+box);
  const result=await run(['focus','type','stop']);
  const {steps,clicks}=await state();
  assert.deepEqual(steps[2].options.map(o=>o.action),['inspect','submit','wait']);
  assert.match(result.reason,/no reason for stopping at step 3.*inspect, submit, wait/);
  assert.equal(result.status,'error');
  assert.equal(clicks,0);
});
test('X step 3 inspection separates the reply heading, signed-in avatar and nearby links before one submit',async()=>{
  const context='<a href="/elsewhere">@elsewhere</a>';
  const fields='<a href="/alex" aria-label="Profile @alex"><img alt="" /></a>Replying to <a href="/jo">@jo</a>';
  await fixture(target+context+box.replace('<textarea',fields+'<textarea'));
  const result=await run(['focus','type','inspect','submit']);
  const {steps,clicks,insertions}=await state();
  assert.equal(result.status,'submitted',result.reason);
  assert.deepEqual([clicks,insertions],[1,1]);
  assert.equal(steps.length,4);
  const data=i=>JSON.parse(steps[i].summary.split('Page data: ')[1]);
  assert.equal(data(2).field,undefined);
  const info=data(3);
  assert.equal(info.field,'Write a reply');
  assert.equal(info.buttonState,'enabled');
  assert.equal(info.signedInAvatar,account);
  assert.equal(info.formLinks,profile);
  assert.match(info.nearby,/@elsewhere/);
  assert.match(info.form,/Replying to @jo/);
  assert.equal(JSON.parse(steps[3].evidence).draft,reply.body);
});
test('a visible duplicate goes to the model before a reply decision',async()=>{
  await fixture(target+tweet()+box);
  const r=await run(['stop']);
  assert.equal(r.status,'error',r.reason);
  const {clicks,steps,insertions}=await state();
  assert.equal(steps.length,1);
  const data=JSON.parse(steps[0].evidence);
  assert.equal(data.own[0].text,reply.body);
  assert.equal(data.own[0].receipt,parent);
  assert.equal(clicks+insertions,0);
});
for (const action of ['stop','submit']) {
  test('agent can '+action+' on the same saved draft with different displayed spacing',async()=>{
    await fixture(target+box);
    const draft='I would  check conversion.';
    await page.locator('textarea').evaluate((e,s)=>{e.value=s;},draft);
    const r=await run([action],{...reply,retry:true});
    const {steps,clicks,insertions}=await state();
    assert.equal(r.status,action==='submit'?'submitted':'error',r.reason);
    assert.equal(insertions,0);
    assert.equal(clicks,action==='submit'?1:0);
    assert(!steps[0].options.some(o=>o.action==='type'));
    assert(steps[0].options.some(o=>o.action==='submit'));
    const data=JSON.parse(steps[0].evidence);
    assert.equal(data.draft,draft);
    assert.equal(data.insertions,0);
    assert.equal(data.enteredByCircle,false);
  });
}
test('model sees a site-modified draft on the next step and can decline it',async()=>{
  await fixture(target+box);
  await page.evaluate(()=>document.querySelector('textarea').oninput=e=>{e.target.value='Changed by the site.';});
  const result=await run(['type','stop']);
  const {steps,clicks,insertions}=await state();
  assert.equal(result.status,'error',result.reason);
  assert.equal(steps.length,2);
  const data=JSON.parse(steps[1].evidence);
  assert.equal(data.draft,'Changed by the site.');
  assert.equal(data.enteredByCircle,true);
  assert.equal(clicks,0);
  assert.equal(insertions,1);
});
test('X distinguishes an unavailable editor from an empty draft',async()=>{
  await fixture(target);
  await run(['stop']);
  const {steps,clicks}=await state();
  assert.equal(JSON.parse(steps[0].evidence).draft,null);
  assert.equal(clicks,0);
});
test('X re-reads visible Draft.js blocks after a wait without retyping or replacing the draft with approval text',async()=>{
  const field='<div contenteditable="true" role="textbox" aria-label="Write a reply"><br></div>';
  await fixture(target+box.replace('<textarea aria-label="Write a reply"></textarea>',field));
  const cmd={...reply,body:'Cost dropped 12%.\n\nSecond  run 🤓'};
  await page.evaluate(()=>{
    const el=document.querySelector('[role=textbox]');
    el.oninput=()=>{el.innerHTML='<div data-block="true"><span>Cost dropped 1</span></div>';};
    const send=chrome.runtime.sendMessage;
    chrome.runtime.sendMessage=msg=>{
      if (msg.op==='publishStep' && msg.page.step===2) setTimeout(()=>{
        el.innerHTML='<div data-block="true">Cost <span>dropp</span>ed 12%.</div>'+
          '<div data-block="true"><br></div><div data-block="true">'+
          'Second&nbsp; run <span hidden>Wrong</span><img alt="🤓"></div>';
      },50);
      return send(msg);
    };
  });
  const result=await run(['type','wait','submit'],cmd);
  const {steps,clicks}=await state();
  assert.equal(result.status,'submitted',result.reason);
  assert.equal(clicks,1);
  assert.equal(steps.length,3);
  assert.equal(JSON.parse(steps[0].evidence).draft,'');
  assert.equal(JSON.parse(steps[1].evidence).draft,'Cost dropped 1');
  assert(steps[1].options.some(o=>o.action==='wait'));
  const data=JSON.parse(steps[2].evidence);
  assert.equal(data.draft,'Cost dropped 12%.\n\nSecond\u00a0 run 🤓');
  assert.equal(data.draftAlternate,await page.locator('[role=textbox]').innerText());
  assert.equal(data.enteredByCircle,true);
});
test('X keeps the source comment label and link destination separate for agent review',async()=>{
  const own=account+'/status/111';
  const editor='<div contenteditable="true" role="textbox" aria-label="Write a reply">'+
    '<div data-block="true"><a href="https://t.co/short" title="'+source+'">example.org/st…</a></div></div>';
  await fixture(tweet('alex',111,'Study notes')+box.replace('<textarea aria-label="Write a reply"></textarea>',editor),own);
  const cmd={...reply,url:own,profile:account,author:account,targetText:'Study notes',body:source};
  const result=await run(['submit'],cmd);
  const {steps,clicks}=await state();
  assert.equal(result.status,'submitted',result.reason);
  assert.equal(clicks,1);
  const data=JSON.parse(steps[0].evidence);
  assert.equal(data.draft,'example.org/st…');
  assert.deepEqual(data.draftLinks,[{label:'example.org/st…',destination:'https://t.co/short',expanded:source}]);
});
test('X lets the model read a restored thread entry with nested paragraphs and an image emoji',async()=>{
  const own=account+'/status/111';
  const editor='<div contenteditable="true" role="textbox" aria-label="Write a reply">'+
    '<p>Part two</p><p><br></p><p>Delta <img alt="📈"><br>12%</p></div>';
  await fixture(tweet('alex',111,'Part one')+box.replace('<textarea aria-label="Write a reply"></textarea>',editor),own);
  const cmd={...reply,url:own,profile:account,author:account,targetText:'Part one',thread:true,
    body:'Part two\n\nDelta 📈\n21%'};
  const result=await run(['stop'],cmd);
  const {steps,clicks}=await state();
  assert.equal(result.status,'error');
  assert.equal(clicks,0);
  assert.equal(steps.length,1);
  const data=JSON.parse(steps[0].evidence);
  assert.equal(data.draft,'Part two\n\nDelta 📈\n12%');
  assert.equal(data.enteredByCircle,false);
  assert(steps[0].options.some(o=>o.action==='submit'));
  assert(!steps[0].options.some(o=>o.action==='type'));
});
test('a stale decision cannot click after the draft changes while waiting for permission',async()=>{
  await fixture(target+box);
  await page.evaluate(()=>{window.onPermit=()=>{document.querySelector('textarea').value='Something else.';};});
  const result=await run(['type','submit']);
  assert.equal(result.status,'error',result.reason);
  assert.equal((await state()).clicks,0);
});
test('the click waits for independent verification, which can read the original and the displayed reply',async()=>{
  await fixture(target+box);
  assert.deepEqual(await evidence(),{candidates:[],links:[]});
  const result=await run(['type','submit']);
  assert.equal(result.status,'submitted',result.reason);
  assert.equal((await state()).clicks,1);
  assert.deepEqual(await evidence(),{candidates:[],links:[]});
  await page.evaluate(html=>document.querySelector('#reply').outerHTML=html,tweet('alex',222,
    '<a href="https://t.co/x" title="'+source+'">example.org/study</a>'));
  const {candidates,links}=await evidence();
  assert.equal(candidates.length,1);
  assert.equal(candidates[0].text,source);
  assert.equal(candidates[0].url,link);
  assert.equal(candidates[0].receipt,parent);
  assert(links.includes(link));
});
test('a visible status from an unrelated thread is only a lead, and account mismatch yields no evidence',async()=>{
  await fixture(target+tweet('jo',123,'Wrong parent')+tweet());
  const {candidates,links,leads}=await evidence();
  assert.deepEqual(candidates,[]);
  assert.deepEqual(links,[link]);
  assert.equal(leads[0].text,reply.body);
  assert.equal(leads[0].url,link);
  await page.evaluate(()=>document.querySelector('header a').href='/other');
  assert.deepEqual(await evidence(),{candidates:[],links:[]});
});
for (const path of ['/Alex/with_replies','/search?q=from%3Aalex%20conversion&f=live','/an_unfamiliar/view']) {
  test('agent can inspect leads on '+path+' then obtain a receipt on the chosen permalink',async()=>{
    await fixture(target+tweet()+tweet('alex',333,'A different reply.'),'https://x.com'+path);
    const seen=await evidence();
    assert.deepEqual(seen.candidates,[]);
    assert.deepEqual(seen.links,[link,account+'/status/333']);
    assert.deepEqual(seen.leads.map(row=>[row.url,row.text]),[[link,reply.body],[account+'/status/333','A different reply.']]);
    assert.match(seen.leads[0].detail,/Published .*Parent unconfirmed/);
    await page.evaluate(url=>history.pushState({},'',url),seen.leads[0].url);
    const {candidates}=await evidence();
    assert.deepEqual(candidates.map(row=>[row.url,row.receipt]),[[link,parent]]);
    assert.equal((await state()).clicks,0);
  });
}
test('a continuation can be found through the author’s Replies tab without mistaking the preceding status for it',async()=>{
  const thread={...reply,thread:true,profile:account,author:account,url:account+'/status/111'};
  const child=tweet().replace('<article','<article data-in-reply-to-status-id="111"');
  await fixture(tweet('alex',111,'A thread begins')+child,account+'/with_replies');
  const overview=await evidence(thread);
  assert.deepEqual(overview.links,[link]);
  assert.equal(overview.leads[0].text,reply.body);
  assert.deepEqual(overview.candidates,[]);
  await page.evaluate(url=>history.pushState({},'',url),link);
  assert.equal((await evidence(thread)).candidates[0].receipt,thread.url);
  await page.evaluate(()=>document.querySelector('article:last-child').setAttribute('data-in-reply-to-status-id','112'));
  const other=await evidence(thread);
  assert.deepEqual(other.candidates,[]);
  assert.match(other.leads[0].detail,/Reply to status ID 112/);
});
test('a truncated matching reply is a lead only, even beneath the approved parent',async()=>{
  const truncated=tweet('alex',222,'I would check…','<button data-testid="tweet-text-show-more-link">Show more</button>');
  await fixture(target+truncated);
  const {leads,candidates}=await evidence();
  assert.deepEqual(candidates,[]);
  assert.equal(leads[0].text,'I would check…');
  assert.match(leads[0].detail,/Incomplete/);
});
test('quoted, promoted, protected or conflicting authorship cannot create own leads',async()=>{
  const quote=tweet('jo',444,'Jo quoted Alex','<div data-testid="quoteTweet">'+tweet()+'</div>');
  const mismatch=tweet().replace('href="/alex"','href="/jo"');
  const promoted='<div data-testid="placementTracking">'+tweet()+'</div>';
  const locked=tweet('alex',222,reply.body,'<div data-testid="icon-lock">Private</div>');
  await fixture(quote+promoted+locked+mismatch,account+'/with_replies');
  assert.deepEqual(await evidence(),{candidates:[],links:[]});
});
test('an unrelated section after the conversation is never evidence of a direct reply',async()=>{
  await fixture('<section>'+target+'</section><section>'+tweet()+'</section>');
  assert.deepEqual((await evidence()).candidates,[]);
  await page.evaluate(html=>document.querySelector('[role=main]').innerHTML=html,target+'<h2>Discover more</h2>'+tweet());
  assert.deepEqual((await evidence()).candidates,[]);
});
test('a conflicting parent author or a timestamp link in a post body cannot attest to the parent',async()=>{
  await fixture(target.replace('href="/jo"','href="/other"')+tweet());
  assert.deepEqual((await evidence()).candidates,[]);
  const embedded=tweet('jo',444,'Linked <a href="'+parent+'"><time>now</time></a>');
  await page.evaluate(html=>document.querySelector('[role=main]').innerHTML=html,embedded+tweet());
  assert.deepEqual((await evidence()).candidates,[]);
});
test('scrolling changes leads even when X keeps earlier statuses in the document',async()=>{
  const statuses=Array.from({length:14},(_,n)=>tweet('alex',300+n,'Own status '+n)).join('');
  await fixture('<style>article{height:250px}</style>'+statuses,account+'/with_replies');
  const first=await evidence();
  assert.equal(first.leads[0].text,'Own status 0');
  assert.equal(first.leads.length,8);
  await page.evaluate(()=>scrollTo(0,document.documentElement.scrollHeight));
  const last=await evidence();
  assert(last.leads.some(row=>row.text==='Own status 13'));
  assert.deepEqual(last.candidates,[]);
});
test('profile can supply a View link, then a status page can prove its parent',async()=>{
  await fixture('<div role="alert"><a href="'+link+'">View</a></div>',account);
  assert.deepEqual(await evidence(),{candidates:[],links:[link]});
  await page.evaluate(({link,html})=>{
    history.pushState({},'',link);
    document.querySelector('[role=main]').innerHTML=html;
  },{link,html:target+tweet()});
  const {candidates}=await evidence();
  assert.equal(candidates[0].url,link);
  assert.equal(candidates[0].receipt,parent);
});
test('original composer gives the model both existing posts and the actual draft, with no automatic receipt',async()=>{
  const existing=tweet('alex',222,post.body);
  await fixture('<div id="panel"><textarea aria-label="Compose a new post"></textarea>'+
    '<button data-testid="addPollButton">Add poll</button><button>Post now</button></div>'+existing,home);
  await page.evaluate(()=>{
    const fields='<input name="choice1" type="text"><input name="choice2" type="text">'+
      ['day','hour','minute'].map((u,i)=>'<select name="'+u+'"><option>'+(i?0:1)+'</option></select>').join('');
    document.querySelector('button').onclick=e=>e.target.insertAdjacentHTML('afterend',fields);
    document.querySelector('textarea').oninput=e=>{e.target.value='Where should  we start?';};
  });
  const result=await run(['type','attach','submit'],post);
  const {steps,clicks}=await state();
  assert.equal(result.status,'submitted',result.reason);
  assert.equal(clicks,1);
  assert.equal(JSON.parse(steps[0].evidence).own[0].text,post.body);
  const data=JSON.parse(steps.at(-1).evidence);
  assert.equal(data.draft,'Where should  we start?');
  assert.equal(data.insertions,1);
  assert.match(steps.at(-1).summary,/wording\.visible with wording\.approved/);
  assert.deepEqual(data.poll,[data.draft,...post.publish.Options]);
  const {candidates}=await evidence(post);
  assert.equal(candidates[0].url,link);
  assert.equal(candidates[0].receipt,'');
});
test('a late visible reply invalidates a decision made before that evidence appeared',async()=>{
  await fixture(target+box);
  await page.evaluate(html=>{window.onPermit=()=>document.querySelector('#reply').insertAdjacentHTML('afterend',html);},tweet());
  const result=await run(['type','submit']);
  assert.equal(result.status,'error',result.reason);
  assert.equal((await state()).clicks,0);
  assert.equal((await evidence()).candidates[0].url,link);
});
test('verification reports rendered media and wording independently from the approved card',async()=>{
  const text='Read the figures first. <span style="display:none">Hidden</span> Growth was 7%.';
  await fixture(tweet('alex',222,text,'<div data-testid="tweetPhoto"><img alt="Quarterly trend"></div>'),account);
  const {candidates}=await evidence(post);
  assert.equal(candidates.length,1);
  assert.equal(candidates[0].text,'Read the figures first.  Growth was 7%.');
  assert.match(candidates[0].detail,/Quarterly trend/);
});

const richField=body=>'<div data-testid="tweetTextarea_0" contenteditable="true" role="textbox" aria-label="Post text" style="white-space:pre-wrap">'+
  '<div data-contents="true">'+body+'</div></div>';
const richBox=body=>target+box.replace('<textarea aria-label="Write a reply"></textarea>',richField(body));
const block=body=>'<div data-block="true"><div class="public-DraftStyleDefault-block">'+body+'</div></div>';
const leaf=body=>'<span data-text="true">'+body+'</span>';

test('X step four uses complete text leaves without labels, invisible twins or a second rendering of one emoji',async()=>{
  const text='First  line.\n\nCPU 🤓🤓';
  await fixture(richBox(block('<br data-text="true">')));
  const html=block(leaf('First  ')+leaf('line.'))+block('<br data-text="true">')+
    block(leaf('CPU ')+leaf('🤓')+leaf('🤓')+'<img aria-hidden="true" alt="🤓">')+
    '<span style="clip:rect(0,0,0,0);height:1px;width:1px;position:absolute;overflow:hidden">Send reply</span>'+
    '<span style="opacity:0">First line.</span>'+
    '<span aria-hidden="true" contenteditable="false">Post your reply</span>';
  await page.evaluate(html=>{
    const el=document.querySelector('[role=textbox]');
    el.oninput=()=>{el.querySelector('[data-contents]').innerHTML=html;};
  },html);
  const result=await run(['focus','type','wait','stop'],{...reply,body:text});
  const {steps,clicks}=await state();
  assert.equal(result.status,'error');
  assert.equal(clicks,0);
  assert.equal(steps.length,4);
  const observations=steps.map(s=>JSON.parse(s.evidence));
  assert.deepEqual(observations.map(o=>o.insertions),[0,0,1,1]);
  for(const obs of observations.slice(2)){
    assert.equal(obs.draftSource,'Draft.js text blocks');
    assert.equal(obs.draft,text);
    assert.equal(obs.draftAlternate,undefined);
    assert.equal(obs.enteredByCircle,true);
  }
  assert.match(steps[3].summary,/wording\.visible with wording\.approved/);
  assert(!steps[3].summary.includes('First  line.'));
});
for (const [label,body,want,source] of [
  ['another editable leaf',leaf(reply.body)+leaf(reply.body),reply.body+reply.body,'Draft.js text blocks'],
  ['unmarked React edit',leaf(reply.body)+' extra',reply.body+' extra','editor DOM'],
  ['image-only emoji',leaf('CPU ')+'<img alt="🤓" aria-hidden="true">','CPU 🤓','editor DOM'],
  ['visible repetition',leaf('CPU 🤓')+'<img alt="🤓">','CPU 🤓🤓','editor DOM'],
  ['emoji beside hidden text','<span data-text="true" hidden>🤓</span><img alt="🤓" aria-hidden="true">','🤓','editor DOM'],
  ['separate emoji after an edit',leaf('🤓')+' extra <img alt="🤓" aria-hidden="true">','🤓 extra 🤓','editor DOM'],
  ['linked words',leaf('Read ')+'<a href="https://example.org/study">'+leaf('the evidence')+'</a>','Read the evidence','Draft.js text blocks'],
  ['unmarked editable text with aria-hidden',leaf(reply.body)+'<span aria-hidden="true"> extra</span>',reply.body+' extra','editor DOM']
])test('X preserves '+label+' in a restored draft',async()=>{
  await fixture(richBox(block(body)));
  await run(['stop']);
  const {steps,clicks}=await state();
  assert.equal(clicks,0);
  assert.equal(steps.length,1);
  const obs=JSON.parse(steps[0].evidence);
  assert.equal(obs.draft,want);
  assert.equal(obs.draftSource,source);
  assert.equal(obs.insertions,0);
  assert.equal(obs.enteredByCircle,false);
  assert(!steps[0].options.some(o=>o.action==='type'));
  if(label==='linked words')assert.deepEqual(obs.draftLinks,[{label:'the evidence',destination:'https://example.org/study'}]);
});

test('X rechecks one insertion after a remount without clipped labels or hidden clones in either reading',async()=>{
  const text='First  line.\n\nCPU 🤓';
  await fixture(richBox(block('<br data-text="true">')));
  const html=block(leaf('First  line.'))+block('<br data-text="true">')+block(leaf('CPU 🤓'))+
    '<span style="clip-path:inset(50%)">Send reply</span>'+
    '<div style="content-visibility:hidden">First  line.</div>';
  await page.evaluate(html=>{
    const el=document.querySelector('[role=textbox]');
    el.oninput=()=>{
      const next=el.cloneNode(false);
      next.innerHTML=html;
      el.replaceWith(next);
    };
  },html);
  await run(['focus','type','wait','stop'],{...reply,body:text});
  const {steps,clicks}=await state();
  assert.equal(clicks,0);
  assert.equal(steps.length,4);
  for(const s of steps.slice(2)){
    const o=JSON.parse(s.evidence);
    assert.equal(o.insertions,1);
    assert.equal(o.draft,text);
    assert.equal(o.draftAlternate,undefined);
    assert.ok(!s.options.some(v=>v.action==='type'));
  }
});
for(const rich of [false,true])test('X removes one stable, exact extra copy from its own '+(rich?'editable text':'textarea')+' without retyping',async()=>{
  await fixture(rich?richBox(block('<br data-text="true">')):target+box);
  await page.evaluate(()=>{
    const field=document.querySelector('[role=textbox],textarea');
    field.addEventListener('input',()=>{
      if(field.matches('textarea'))field.value+=field.value;
      else field.innerText=field.innerText.repeat(2);
    },{once:true});
  });
  const result=await run(['type','wait','deduplicate','submit']);
  const {steps,clicks}=await state();
  assert.equal(steps.length,4,result.reason);
  assert.equal(steps[1].options.some(o=>['submit','deduplicate'].includes(o.action)),false);
  assert.equal(steps[2].options.some(o=>o.action==='submit'),false);
  assert.equal(steps[2].options.some(o=>o.action==='deduplicate'),true);
  assert.deepEqual(steps.map(o=>JSON.parse(o.evidence).insertions),[0,1,1,1]);
  assert.equal(JSON.parse(steps[3].evidence).draft,reply.body);
  assert.equal(clicks,1);
  assert.equal(result.status,'submitted',result.reason);
});
test('X never removes an inherited double draft',async()=>{
  await fixture(target+box);
  await page.evaluate(body=>{document.querySelector('textarea').value=body.repeat(2);},reply.body);
  await run(['wait','stop']);
  const {steps,clicks,insertions}=await state();
  assert.ok(steps.every(s=>!s.options.some(o=>['deduplicate','type'].includes(o.action))));
  assert.equal(clicks+insertions,0);
});
test('a placeholder line break is an empty editor in both X readings',async()=>{
  await fixture(richBox(block('<br data-text="true">')));
  await run(['stop']);
  const data=JSON.parse((await state()).steps[0].evidence);
  assert.equal(data.draft,'');
  assert.equal(data.draftAlternate,undefined);
  assert.equal(data.parent.url,parent);
  assert.equal(data.parent.profile,profile);
  assert.equal(data.parent.text,reply.targetText);
});
for(const variant of ['changed','repeated'])test('X never deletes a '+variant+' second copy after the reread',async()=>{
  await fixture(target+box);
  await page.evaluate(variant=>{
    const f=document.querySelector('textarea');
    f.oninput=()=>{
      if(variant==='changed')f.value+=f.value+' more';
      else f.value+=f.value;
    };
  },variant);
  await run(variant==='changed'?['type','wait','stop']:['type','wait','deduplicate','wait','stop']);
  const {steps,clicks}=await state();
  assert.equal(clicks,0);
  assert.equal(JSON.parse(steps.at(-1).evidence).insertions,1);
  assert.equal(steps.at(-1).options.some(o=>o.action==='deduplicate'),false);
});

for(const accepted of [true,false])test('Draft.js paste uses one plain event, '+(accepted?'preserving blank lines':'no fallback insertion when ignored'),async()=>{
  const text='Publishing test 🤓\n\nOne  request.\n\nCheck first.';
  await fixture(richBox(block('<br data-text="true">')));
  await page.evaluate(accept=>{
    const edit=document.querySelector('[role=textbox]');
    edit.classList.add('public-DraftEditor-content');
    window.pastes=[];
    window.directWrites=0;
    edit.oninput=()=>window.directWrites++;
    edit.onpaste=e=>{
      window.pastes.push([e.clipboardData.types,e.clipboardData.getData('text/plain')]);
      if(!accept)return;
      e.preventDefault();
      const contents=edit.querySelector('[data-contents]');
      const blocks=e.clipboardData.getData('text/plain').split('\n').map(line=>{
        const block=contents.firstElementChild.cloneNode(true);
        if(line){
          const leaf=document.createElement('span');
          leaf.dataset.text='true';
          leaf.textContent=line;
          block.firstElementChild.replaceChildren(leaf);
        }
        return block;
      });
      contents.replaceChildren(...blocks);
    };
  },accepted);
  const result=await run(['focus','type','wait','stop'],{...reply,body:text});
  const {steps,clicks}=await state();
  assert.equal(clicks,0);
  assert.deepEqual(await page.evaluate(()=>[pastes,directWrites]),[[[['text/plain'],text]],0]);
  if(!accepted){assert.match(result.reason,/accept/);return;}
  assert.equal(steps.length,4);
  for(const s of steps.slice(2)){
    const o=JSON.parse(s.evidence);
    assert.equal(o.draft,text);
    assert.equal(o.draftAlternate,undefined);
    assert.equal(o.insertions,1);
  }
});
test('block placeholders never remove actual repeated words or extra blank lines',async()=>{
  const html=block(leaf('First last'))+block('<br data-text="true">')+block('<br data-text="true">')+block(leaf('last'));
  await fixture(richBox(html));
  await run(['stop']);
  const obs=JSON.parse((await state()).steps[0].evidence);
  assert.equal(obs.draft,'First last\n\n\nlast');
  assert.equal(obs.draftAlternate,undefined);
});
