/* The public-action planner receives the rendered draft and observed prior
   activity. Chromium is offline. All accounts, pages and decisions are fixtures. */
'use strict';
const {test,before,after,beforeEach,afterEach}=require('node:test');
const assert=require('node:assert/strict');
const path=require('node:path');
const crypto=require('node:crypto');
const {chromium}=require('playwright');
const ext=process.env.BRIDGE_SOURCE || path.join(__dirname,'../../Extension');
const origin='https://www.linkedin.com';
const account=origin+'/in/alex/', profile=origin+'/in/jamie/';
const feed=origin+'/feed/', url=feed+'update/urn:li:activity:1234567890/';
const urn=n=>'urn:li:comment:(activity:1234567890,'+n+')';
const ref=n=>url+'?commentUrn='+encodeURIComponent(urn(n));
const command={type:'execute',id:'1'.repeat(32),installation:'fixture',agentic:true,judgment:true,account,url};
const comment={...command,kind:'comment',profile,author:'Jamie',body:'Good result!',targetText:'Progress today.'};
const reply={...comment,kind:'reply',commentURL:ref(1),targetText:'What changed?'};
const post=(name,body,more='')=>`<article data-urn="urn:li:activity:1234567890">
  <a class="update-components-actor__meta-link" href="/in/${name.toLowerCase()}/">${name}</a>
  <div class="feed-shared-text">${body}</div>${more}</article>`;
const row=(n,name,body,more='')=>`<section class="comments-comment-item" data-urn="${urn(n)}">
  <a class="comments-post-meta__profile-link" href="/in/${name.toLowerCase()}/">${name}</a>
  <div class="comments-comment-item__main-content">${body}</div>${more}</section>`;
const box=(name='Comment',draft='')=>`<div role="form" aria-label="${name}"><textarea>${draft}</textarea>
  <span role="button" id="send">${name}</span></div>`;
let browser,page,context;
before(async()=>{browser=await chromium.launch({executablePath:process.env.CHROMIUM_PATH||undefined,headless:true,
  args:['--disable-gpu','--disable-background-networking']});});
after(async()=>await browser.close());
beforeEach(async()=>{
  context=await browser.newContext({offline:true,serviceWorkers:'block'});
  page=await context.newPage();
});
afterEach(async()=>await context.close());
async function fixture(where,content){
  const html='<!doctype html><meta charset="utf-8"><style>[contenteditable]{padding:10px}img{width:24px;height:24px}</style>'+
    '<div class="global-nav__me"><a id="actor" href="/in/alex/">My profile</a></div><main>'+content+'</main>';
  await context.route('**/*',r=>r.request().url()===where?r.fulfill({contentType:'text/html',body:html}):r.abort());
  await page.goto(where);
  await page.evaluate(()=>{
    window.events=[];
    window.submits=0;
    window.permits=0;
    document.querySelector('#send')?.addEventListener('click',()=>window.submits++);
    Object.defineProperty(globalThis,'chrome',{configurable:true,value:{runtime:{
      id:'fixture',onMessage:{addListener:fn=>{window.controller=fn;}},
      sendMessage:msg=>{
        if(msg.op!=='permit')return false;
        window.permits++;
        window.onPermit?.();
        return true;
      }
    }}});
  });
  for (const file of ['protocol.js','thread.js','linkedin.js'])await page.addScriptTag({path:path.join(ext,file)});
}
async function run(cmd,steps,media){
  return page.evaluate(async({cmd,steps,media})=>{
    window.CirclePublisher={choose:async(cmd,summary,options,evidence)=>{
      const step=steps[events.length];
      events.push({step,summary,evidence:JSON.parse(evidence),available:options.map(o=>o.action)});
      if(step==='stop')throw Error('The model declined.');
      const selected=options.find(o=>o.action===step);
      if(!selected)throw Error('Expected '+step+' in '+options.map(o=>o.action)+'. '+summary);
      window.onChoice?.(step);
      return selected;
    }};
    cmd.approved=Date.now()-1;
    cmd.deadline=Date.now()+60000;
    const result=await new Promise(resolve=>{
      if(!controller({op:'run',cmd,media,managed:true},{id:'fixture'},resolve))resolve({status:'refused'});
    });
    return {result,events,submits,permits};
  },{cmd,steps,media});
}
async function evidence(cmd){
  return page.evaluate(cmd=>{
    let observed;
    controller({op:'deliveryEvidence',cmd},{id:'fixture'},data=>{observed=data;});
    return observed;
  },cmd);
}
test('LinkedIn exposes a matching existing comment to the model even without a permalink',async()=>{
  await fixture(url,post('Jamie','Progress today.',row(2,'Alex',comment.body).replace(/ data-urn="[^"]+"/,'')+box()));
  const r=await run(comment,['stop']);
  assert.match(r.result.reason,/model declined/);
  assert.equal(r.events[0].evidence.own[0].text,comment.body);
  assert.equal(r.events[0].evidence.own[0].receipt,'');
  assert.equal(r.submits,0);
  assert.equal((await evidence(comment)).candidates.length,0);
});
test('LinkedIn lets the model assess an existing draft and visible author comments',async()=>{
  await fixture(url,post('Jamie','Progress today.',row(2,'Alex',comment.body)+box('Comment','Good  result!')));
  const r=await run(comment,['submit']);
  assert.equal(r.result.status,'submitted',r.result.reason);
  assert.equal(r.result.url,undefined);
  assert.equal(r.events[0].evidence.draft,'Good  result!');
  assert.equal(r.events[0].evidence.enteredByCircle,false);
  assert.equal(r.events[0].evidence.own[0].receipt,ref(2));
  assert.ok(!r.events[0].available.includes('type'));
  assert.equal(r.submits,1);
});
test('LinkedIn presents platform-modified text as observed and can decline it',async()=>{
  await fixture(url,post('Jamie','Progress today.',box()));
  await page.evaluate(()=>document.querySelector('textarea').oninput=e=>{e.target.value='Changed by editor.';});
  const r=await run(comment,['type','stop']);
  assert.equal(r.events[1].evidence.draft,'Changed by editor.');
  assert.equal(r.events[1].evidence.enteredByCircle,true);
  assert.match(r.result.reason,/model declined/);
  assert.equal(r.permits,0);
});
test('LinkedIn keeps unrelated drafts intact when the model declines',async()=>{
  await fixture(url,post('Jamie','Progress today.',box('Comment','Unrelated text')));
  const r=await run(comment,['stop']);
  assert.equal(r.events[0].evidence.draft,'Unrelated text');
  assert.equal(await page.locator('textarea').inputValue(),'Unrelated text');
  assert.equal(r.permits,0);
});
for (const mode of ['after choice','after permit','account change','new response']) {
  test('LinkedIn rejects stale send context on '+mode,async()=>{
    await fixture(url,post('Jamie','Progress today.',box()));
    await page.evaluate(({mode,html})=>{
      const change=()=>{
        if(mode==='account change')document.querySelector('#actor').href='/in/pat/';
        else if(mode==='new response')document.querySelector('article').insertAdjacentHTML('beforeend',html);
        else document.querySelector('textarea').value+=' changed';
      };
      if(mode==='after choice')window.onChoice=action=>{if(action==='submit')change();};
      else window.onPermit=change;
    },{mode,html:row(2,'Alex',comment.body)});
    const r=await run(comment,['type','submit']);
    assert.equal(r.result.status,'error',r.result.reason);
    assert.equal(r.permits,Number(mode!=='after choice'));
    assert.equal(r.submits,0);
  });
}
test('LinkedIn nested replies carry only the approved conversation and own response IDs',async()=>{
  const inner=row(1,'Jamie','What changed?',box('Reply')+row(2,'Alex','Earlier response')+row(3,'Jamie','Their response'));
  await fixture(url,post('Alex','Original',inner+row(4,'Alex','A top-level comment')));
  const r=await run(reply,['type','submit']);
  assert.equal(r.result.status,'submitted',r.result.reason);
  assert.equal(r.submits,1);
  assert.deepEqual(r.events[0].evidence.own.map(o=>o.receipt),[ref(2)]);
  assert.equal(r.events[1].evidence.parent,'What changed?');
  assert.equal(r.events[1].evidence.draft,reply.body);
  await page.evaluate(html=>document.querySelector('section').insertAdjacentHTML('beforeend',html),row(5,'Alex','Rendered differently'));
  const items=(await evidence(reply)).candidates;
  assert.deepEqual(items.map(o=>[o.url,o.receipt,o.text]),[[url,ref(2),'Earlier response'],[url,ref(5),'Rendered differently']]);
  await page.evaluate(()=>document.querySelector('#actor').href='/in/pat/');
  assert.deepEqual(await evidence(reply),{candidates:[],links:[]});
});
test('LinkedIn top-level comment verification includes link destinations and excludes replies',async()=>{
  await fixture(url,post('Jamie','Progress today.',row(2,'Alex','See <a href="https://example.org/study">Source</a>')+
    row(3,'Jamie','Nested',row(4,'Alex','My nested reply'))));
  const result=await evidence(comment);
  assert.equal(result.candidates.length,1);
  assert.equal(result.candidates[0].receipt,ref(2));
  assert.match(result.candidates[0].detail,/example.org\/study/);
});
async function postFixture(open){
  await fixture(feed,post('Alex','Duplicate example')+
    `<span role="button" id="open">Write a post</span><div role="dialog" ${open?'':'hidden'}>
      <a aria-label="View my profile" href="/in/alex/">Alex</a>
      <span aria-label="Post to Anyone">Public</span>
      <div aria-label="Share" contenteditable="true">${open?'Duplicate  example':''}</div>
      <input type="file" accept="image/png"><button id="alt">Add alt text</button>
      <div id="options" hidden><textarea aria-label="Alternative description"></textarea>
      <button id="save">Save</button></div><span role="button" id="send">Publish post</span>
    </div>`);
  const png=await page.evaluate(()=>{
    const find=s=>document.querySelector(s);
    const dlg=find('[role=dialog]'), image=new Image();
    find('#open').onclick=()=>dlg.hidden=false;
    const input=find('input');
    input.onchange=()=>{image.src=URL.createObjectURL(input.files[0]);dlg.append(image);};
    find('#alt').onclick=()=>find('#options').hidden=false;
    find('#save').onclick=()=>{image.alt=find('textarea').value;find('#options').hidden=true;};
    return document.createElement('canvas').toDataURL().split(',')[1];
  });
  const cmd={...command,url:feed,kind:'post',body:'Duplicate example',altText:'A sample.',
    imageSHA256:crypto.createHash('sha256').update(Buffer.from(png,'base64')).digest('hex')};
  return {cmd,png};
}
for(const open of [false,true])test('LinkedIn original post lets the model review visible duplicates with '+(open?'existing':'fresh')+' draft',async()=>{
  const {cmd,png}=await postFixture(open);
  if(!open)await page.evaluate(()=>document.querySelector('#open').addEventListener('click',()=>document.querySelector('article').inert=true));
  const r=await run(cmd,open?['attach','submit']:['open','type','attach','submit'],[png]);
  assert.equal(r.result.status,'submitted',r.result.reason);
  assert.equal(r.submits,1);
  assert.equal(r.events[0].evidence.own[0].text,cmd.body);
  assert.equal(r.events.at(-1).evidence.own[0].text,cmd.body);
  if(!open)assert.match(r.events.at(-1).evidence.own[0].detail,/before the composer/);
  assert.equal(r.events.at(-1).evidence.draft,cmd.body);
  if(open)assert.equal(r.events.at(-1).evidence.draftAlternate,'Duplicate  example');
  assert.equal(r.events.at(-1).evidence.enteredByCircle,!open);
});
test('LinkedIn verification prioritizes newly visible posts after scrolling',async()=>{
  const items=Array.from({length:11},(_,i)=>post('Alex','Item '+i).replace('1234567890',String(1234567890+i)));
  await fixture(account+'recent-activity/posts/','<style>article{height:400px}</style>'+items.join(''));
  const cmd={...command,kind:'post',url:feed};
  assert.equal((await evidence(cmd)).candidates[0].text,'Item 0');
  await page.evaluate(()=>window.scrollTo(0,document.documentElement.scrollHeight));
  const rows=(await evidence(cmd)).candidates;
  assert.ok(rows.some(row=>row.text==='Item 10'));
  assert.equal(rows.length,8);
});
test('LinkedIn own activity exposes only paired posts plus visible publication leads',async()=>{
  await fixture(account+'recent-activity/all/',`<div role="status"><a href="${url}">View post</a></div>
    <article data-urn="urn:li:activity:1234567891"><a data-view-name="feed-actor-name" href="/in/alex/">Alex</a>
    <p data-view-name="feed-commentary">An original observation.</p><img alt="A sample."></article>
    ${post('Jamie','Other profile')}`);
  const e=await evidence({...command,kind:'post',url:feed});
  assert.equal(e.candidates.length,1);
  assert.equal(e.candidates[0].text,'An original observation.');
  assert.match(e.candidates[0].detail,/image A sample/);
  assert.deepEqual(e.links,[url,feed+'update/urn:li:activity:1234567891/']);
});
test('LinkedIn transports JSON evidence through the real composer protocol without truncating the draft',async()=>{
  const existing=Array.from({length:8},(_,i)=>row(10+i,'Alex','Prior response '.repeat(190))).join('');
  await fixture(url,post('Jamie','Progress today.',box()+existing));
  const result=await page.evaluate(async cmd=>{
    let last;
    const runtime=chrome.runtime,permit=runtime.sendMessage;
    runtime.sendMessage=packet=>{
      if(packet.op!=='publishStep')return permit(packet);
      const {evidence,options,step}=packet.page;
      const snapshot=JSON.parse(evidence);
      last={snapshot,length:evidence.length};
      const next=options.find(o=>o.action===(step===1?'type':'submit'));
      return {action:next.action,target:next.id};
    };
    cmd.approved=Date.now()-1;cmd.deadline=Date.now()+60000;
    const outcome=await new Promise(resolve=>{
      if(!controller({op:'run',cmd,managed:true},{id:'fixture'},resolve))resolve({status:'refused'});
    });
    return {outcome,last,submits};
  },{...comment,body:'My “test”\n'+('🙂'.repeat(510))+' — complete.'});
  assert.equal(result.outcome.status,'submitted',result.outcome.reason);
  assert.equal(result.submits,1);
  assert.ok(result.last.length<=20000);
  assert.ok(result.last.snapshot.truncated);
  assert.equal(result.last.snapshot.draft,'My “test”\n'+('🙂'.repeat(510))+' — complete.');
});
const recommendation={name:'Pat Quinn',profile:origin+'/in/pat/'};
const recommend=cmd=>({...cmd,referral:recommendation,body:'Ask @Pat Quinn, who measured queue saturation.'});
const memberTag='<span contenteditable="false"><a data-mention-id="42" href="/in/pat/">Pat Quinn</a></span>';
async function referralFixture(nested){
  const editor=box(nested?'Reply':'Comment').replace('<textarea></textarea>',
    '<div role="textbox" contenteditable="true"></div>');
  await fixture(url,nested?post('Alex','Original',row(1,'Jamie','What changed?',editor)):post('Jamie','Progress today.',editor));
  await page.evaluate(tag=>{
    const ed=document.querySelector('[role=textbox]');
    ed.addEventListener('input',()=>{
      if (!ed.innerText.includes('@Pat Quinn'))return;
      const list=document.createElement('div');
      list.setAttribute('role','listbox');
      list.innerHTML='<div role="option"><a href="/in/other/">Pat Quinn</a></div>'+
        '<div role="option"><a href="/in/pat/">Pat Quinn</a></div>';
      list.lastElementChild.onclick=()=>{
        ed.innerHTML='Ask '+tag;
        list.remove();
      };
      document.body.append(list);
    });
  },memberTag);
}
for (const nested of [false,true]) test('LinkedIn resolves a recommended member by profile for an approved '+(nested?'nested reply':'comment'),async()=>{
  const cmd=recommend(nested?reply:comment);
  await referralFixture(nested);
  const r=await run(cmd,['type','submit']);
  assert.equal(r.result.status,'submitted',r.result.reason);
  assert.equal(r.submits,1);
  assert.equal(r.permits,1);
  assert.equal(r.events[0].evidence.referral,undefined);
  assert.deepEqual(r.events[1].evidence.referral,recommendation);
  assert.deepEqual(r.events[1].evidence.links,[recommendation.profile]);
  assert.equal(r.events[1].evidence.draft,cmd.body.replace('@',''));
  assert.equal(r.events[1].evidence.parent,cmd.targetText);
  await page.evaluate(({nested,html})=>{
    document.querySelector(nested?'section':'article').insertAdjacentHTML('beforeend',html);
  },{nested,html:row(2,'Alex',cmd.body.replace('@Pat Quinn',memberTag))+
      row(3,'Alex',cmd.body)+row(4,'Alex',cmd.body.replace('@Pat Quinn',memberTag.replace('/in/pat/','/in/other/')))});
  const candidates=(await evidence(cmd)).candidates;
  assert.deepEqual(candidates.map(c=>c.receipt),[ref(2)]);
  assert.deepEqual(candidates[0].referral,recommendation);
  assert.match(candidates[0].detail,/Tagged Pat Quinn/);
});
test('LinkedIn resolves the current button-based member picker after incremental typing',async()=>{
  const editor=box('Comment').replace('<textarea></textarea>',
    '<div role="textbox" contenteditable="true"></div>');
  await fixture(url,post('Jamie','Progress today.',editor));
  await page.evaluate(tag=>{
    const ed=document.querySelector('[role=textbox]');
    ed.addEventListener('input',()=>{
      if (!ed.innerText.includes('@Pat Quinn') || document.querySelector('[role=listbox]')) return;
      const list=document.createElement('div');
      list.setAttribute('role','listbox');
      const option=document.createElement('button');
      option.setAttribute('aria-label','Pat Quinn 1st • Product');
      option.innerHTML='<a href="/in/pat/">Pat Quinn 1st • Product</a>';
      option.onclick=()=>{ ed.innerHTML='Ask '+tag; list.remove(); };
      list.append(option);
      document.body.append(list);
    });
  },memberTag);
  const r=await run(recommend(comment),['type','submit']);
  assert.equal(r.result.status,'submitted',r.result.reason);
  assert.equal(r.submits,1);
  assert.equal(r.permits,1);
});
for (const mode of ['unlinked text','wrong member','extra tag','extra unlinked mention','changed after permit','unapproved']) {
  test('LinkedIn gives the agent recommendation evidence for '+mode,async()=>{
    await referralFixture(false);
    await page.evaluate(({mode,tag})=>{
      const ed=document.querySelector('[role=textbox]');
      if(mode==='changed after permit') {
        window.onPermit=()=>ed.querySelector('a').href='/in/impostor/';
        return;
      }
      ed.innerHTML='Ask '+(mode==='unlinked text'?'@Pat Quinn':mode==='wrong member'?tag.replace('/in/pat/','/in/impostor/'):tag)+
        (mode==='extra tag'?tag:mode==='extra unlinked mention'?' and @someone':'')+', who measured queue saturation.';
    },{mode,tag:memberTag});
    const r=await run(mode==='unapproved'?comment:recommend(comment),mode==='changed after permit'?['type','submit']:['stop']);
    assert.equal(r.result.status,'error',r.result.reason);
    if(mode==='changed after permit') {
      assert.match(r.result.reason,/page changed/i);
      assert.equal(r.permits,1);
    } else {
      assert.match(r.result.reason,/model declined/i);
      assert.equal(r.permits,0);
      assert.ok(r.events.at(-1).evidence.draft);
    }
    assert.equal(r.submits,0);
  });
}
test('LinkedIn agent receives rich editor lines and a genuine new reading after wait without a second paste',async()=>{
  const html='<div role="textbox" contenteditable="true"><p>One <i>line</i></p><p><a href="https://example.org/study">Source</a><span hidden>secret</span></p></div>';
  await fixture(url,post('Jamie','Progress today.',box().replace('<textarea></textarea>',html)));
  await page.evaluate(()=>{
    window.onChoice=action=>{
      if(action==='wait')setTimeout(()=>{document.querySelector('[role=textbox]').innerText='Fresh reading.';},50);
    };
  });
  const r=await run(comment,['wait','stop']);
  assert.match(r.result.reason,/model declined/);
  const {draft,draftAlternate,draftLinks}=r.events[0].evidence;
  assert.equal(draft,'One line\n\nSource');
  assert.equal(draftAlternate,'One line\nSource');
  assert.deepEqual(draftLinks,[{label:'Source',destination:'https://example.org/study'}]);
  assert.ok(r.events[0].available.includes('submit'));
  assert.equal(r.events[1].evidence.draft,'Fresh reading.');
  assert.equal(r.permits,0);
  assert.equal(r.submits,0);
});
test('LinkedIn agent sees the image description that was actually retained',async()=>{
  const {cmd,png}=await postFixture(false);
  await page.evaluate(()=>document.querySelector('textarea').oninput=e=>{e.target.value='Description changed by the site.';});
  const r=await run(cmd,['open','type','attach','stop'],[png]);
  assert.match(r.result.reason,/model declined/);
  assert.deepEqual(r.events.at(-1).evidence.imageDescriptions,['Description changed by the site.']);
  assert.ok(r.events.at(-1).available.includes('submit'));
  assert.equal(r.permits,0);
});

test('LinkedIn never sends a transparent duplicate or clipped label as draft wording',async()=>{
  const html='<div role="textbox" contenteditable="true"><p>One  line</p>'+
    '<span style="opacity:0">One  line</span><span style="clip-path:inset(50%)">Send</span>'+
    '<div style="content-visibility:hidden">One  line</div><p>Real edit</p></div>';
  await fixture(url,post('Jamie','Progress today.',box().replace('<textarea></textarea>',html)));
  const r=await run(comment,['stop']);
  assert.equal(r.events[0].evidence.draft,'One  line\nReal edit');
  assert.equal(r.events[0].evidence.draftAlternate,undefined);
  assert.equal(r.submits,0);
});

for(const variant of ['paired','adjacent','wrong member','wrong route','private'])test('LinkedIn share route · '+variant,async()=>{
  const {cmd,png}=await postFixture(false);
  await page.evaluate(variant=>{
    const dlg=document.querySelector('[role=dialog]');
    const pic='https://media.licdn.com/dms/image/v2/realunique123/profile-displayphoto-shrink_100_100/0/1';
    const a=document.querySelector('#actor');
    a.innerHTML='<img src="'+pic+'">';
    const actor=dlg.querySelector('a');
    actor.outerHTML='<button aria-label="Alex"><img src="'+(variant==='wrong member'?pic.replace('realunique','different'):pic)+'"></button>';
    if(variant==='adjacent'){
      const author=dlg.querySelector('button');
      author.before(author.querySelector('img'));author.textContent='Alex';
      a.setAttribute('aria-label','Alex');
    }
    if(variant==='private')dlg.querySelector('span').setAttribute('aria-label','Post to Connections only');
    document.querySelector('#open').onclick=()=>{
      history.pushState({},'',variant==='wrong route'?'/sharing/other':'/sharing/compose');
      dlg.hidden=false;
    };
  },variant);
  const r=await run(cmd,variant==='wrong member'?['open','type','attach','stop']:['open','type','attach','submit'],[png]);
  const expected=['paired','adjacent'].includes(variant)?1:0;
  assert.equal(r.submits,expected,r.result.reason);
  assert.equal(r.permits,expected);
  if(variant==='wrong member')assert.match(r.result.reason,/model declined/i);
});

for(const variant of ['file','drop','readback','changed alt','switched actor'])test('LinkedIn share media · '+variant,async()=>{
  const {cmd,png}=await postFixture(false);
  await page.evaluate(variant=>{
    const dlg=document.querySelector('[role=dialog]');
    const pic='https://media.licdn.com/dms/image/v2/realunique123/profile-displayphoto-shrink_100_100/0/1';
    const a=document.querySelector('#actor');
    a.innerHTML='<img src="'+pic+'">';
    dlg.querySelector('a').outerHTML='<button id="member" aria-label="Alex"><img src="'+pic+'"></button>';
    dlg.querySelector('span').outerHTML='<button>Post to Anyone</button>';
    document.querySelector('#open').onclick=()=>{
      history.pushState({},'','/sharing/compose');
      dlg.hidden=false;a.hidden=true;
    };
    dlg.querySelector('input').remove();
    const media=document.createElement('button');
    media.innerText='Media';dlg.querySelector('#alt').replaceWith(media);
    media.onclick=()=>{
      dlg.hidden=true;
      const panel=document.createElement('div');
      panel.setAttribute('role','dialog');
      panel.innerHTML='<div aria-label="Add media. Drag and drop media files here"><button>Upload from computer</button></div>'+
        (variant==='drop'?'':'<input type="file" accept="image/png,image/jpeg">');
      document.body.append(panel);
      const upload=file=>{
        const img=new Image();img.src=URL.createObjectURL(file);
        if(variant==='readback'||variant==='changed alt'){
          let alt='';
          function edit(){
            panel.innerHTML='<button>Alternative text</button><button id="next">Next</button>';
            panel.querySelector('#next').onclick=()=>{
              dlg.append(img);panel.remove();dlg.hidden=false;
            };
            panel.querySelector('button').onclick=()=>{
              panel.innerHTML='<textarea placeholder="Describe this image"></textarea><button>'+(alt?'Back':'Add')+'</button>';
              const area=panel.querySelector('textarea');
              area.value=alt;
              panel.querySelector('button').onclick=()=>{
                alt=variant==='changed alt'?'Wrong wording':area.value;edit();
              };
            };
          }
          edit();return;
        }
        panel.innerHTML='<button id="edit">ALT</button>';panel.prepend(img);
        panel.querySelector('#edit').onclick=()=>{
          panel.innerHTML='<textarea placeholder="Describe this image"></textarea><button>Save</button>';
          panel.querySelector('button').onclick=()=>{
            img.alt=panel.querySelector('textarea').value;
            panel.innerHTML='<button>Next</button>';
            panel.querySelector('button').onclick=()=>{
              if(variant==='switched actor')dlg.querySelector('#member img').src=pic.replace('realunique','different');
              dlg.append(img);panel.remove();dlg.hidden=false;
            };
          };
        };
      };
      if(variant==='drop'){
        const picker=panel.querySelector('button');
        picker.disabled=true;picker.textContent='Loading';
        panel.ondrop=e=>upload(e.dataTransfer.files[0]);
      }
      else panel.querySelector('input').onchange=e=>upload(e.target.files[0]);
    };
  },variant);
  const r=await run(cmd,['open','type','attach','submit'],[png]);
  const blocked=['switched actor','changed alt'].includes(variant);
  assert.equal(r.submits,blocked?0:1,r.result.reason);
  if(!blocked)assert.deepEqual(r.events.at(-1).evidence.imageDescriptions,[cmd.altText]);
});

test('LinkedIn receipt includes the SDUI member activity with a native permalink',async()=>{
  const entry=(id,second='alex',extra='')=>'<div role="listitem"><h2>Feed post</h2>'+
    '<a href="/in/alex/">Alex</a><a href="/in/'+second+'/">Alex</a>'+
    '<div data-testid="expandable-text-box">My visible example.</div><img alt="A sample.">'+extra+
    '<a href="/analytics/post-summary/urn%3Ali%3Aactivity%3A'+id+'/">View analytics</a></div>';
  await fixture(account+'recent-activity/all/',entry(1234567890)+entry(1234567891,'other')+
    entry(1234567892,'alex','<a href="/feed/update/urn:li:activity:654321/">Other</a>'));
  const r=await evidence({...command,kind:'post',url:feed});
  assert.deepEqual(r.candidates.map(c=>c.url),[url]);
  assert.match(r.candidates[0].detail,/A sample/);
});

for(const variant of ['paired','link preview','changed actor','different author','wrong activity','second editor'])test('LinkedIn SDUI source · '+variant,async()=>{
  const avatar='https://media.licdn.com/dms/image/v2/realunique123/profile-displayphoto-shrink_100_100/0/1';
  const box='<section><div><div><textarea aria-label="Text editor for creating comment"></textarea></div><button>Show Emoji Picker</button></div><button id="send">Comment</button></section>';
  await fixture(url,'<section><a href="/in/alex/"><img src="'+avatar+'"></a>'+
    '<a href="/in/'+(variant==='different author'?'jamie':'alex')+'/">Alex</a>'+
    '<div data-testid="expandable-text-box">Progress today.</div>'+
    '<a aria-label="Switch to different account"><img id="commenter" src="'+avatar+'"></a><button>Comment</button>'+
    '<a href="/analytics/post-summary/urn:li:activity:'+(variant==='wrong activity'?'9999999':'1234567890')+'/">View analytics</a>'+
    box+(variant==='second editor'?box:'')+'</section>');
  if(variant==='changed actor')await page.evaluate(()=>window.onPermit=()=>document.querySelector('#commenter').src='https://media.licdn.com/dms/image/v2/otherperson456/profile-displayphoto-shrink_100_100/0/1');
  if(variant==='link preview')await page.evaluate(()=>document.querySelector('textarea').oninput=e=>e.target.insertAdjacentHTML('afterend','<button>Dismiss</button>'));
  const r=await run({...command,kind:'comment',author:account,body:'Source https://example.org/study',targetText:'Progress today.'},['type','submit']);
  const valid=['paired','link preview'].includes(variant);
  assert.equal(r.submits,valid?1:0,r.result.reason);
  if(valid)assert.equal(r.events.at(-1).evidence.parent,'Progress today.');
});

for(const variant of ['paired','wrong member','unrelated parent','nested','misleading link','no metadata','hidden']){
  test('LinkedIn SDUI receipt · '+variant,async()=>{
    const avatar='https://media.licdn.com/dms/image/v2/realunique123/profile-displayphoto-shrink_100_100/0/1';
    const dest='https://example.org/study';
    const key=variant==='no metadata'?'':variant==='unrelated parent'?urn(2).replace('1234567890','1234567891'):urn(2);
    const outer=variant==='nested'?urn(3):key;
    await fixture(url,'<section><a href="/in/alex/"><img src="'+avatar+'"></a>'+
      '<a href="/in/alex/">Alex</a><div data-testid="expandable-text-box">Progress today.</div>'+
      '<a aria-label="Switch to different account"><img src="'+avatar+'"></a><button>Comment</button>'+
      '<a href="/analytics/post-summary/urn:li:activity:1234567890/">View analytics</a>'+
      '<section><textarea aria-label="Text editor for creating comment"></textarea><button>Show Emoji Picker</button></section>'+
      '<div id="'+outer+'" componentkey="comment-'+outer+'"><div componentkey="item-'+key+'" '+(variant==='hidden'?'hidden':'')+'>'+
      '<a href="/in/alex/"><img src="'+avatar+'"></a><a href="/in/'+(variant==='wrong member'?'jamie':'alex')+'/">Alex Author</a>'+
      '<button aria-label="View more options for Alex’s comment.">More</button>'+
      '<div data-testid="expandable-text-box">The original source<br><a aria-label="Open '+dest+'" '+
      'href="/safety/go/?url='+encodeURIComponent(variant==='misleading link'?dest+'-other':dest)+'">Study</a></div>'+
      '<button>Reply</button></div></div></section>');
    const cmd={...command,kind:'comment',author:account,body:'The original source\n'+dest,targetText:'Progress today.'};
    const r=await evidence(cmd);
    assert.deepEqual(r.candidates.map(c=>c.receipt),variant==='paired'?[ref(2)]:[]);
    if(variant==='paired'){
      assert.ok(r.candidates[0].detail.includes(dest));
      const prior=await run(cmd,['stop']);
      assert.equal(prior.events[0].evidence.own[0].receipt,ref(2));
      assert.equal(prior.submits,0);
    }
  });
}

for(const variant of ['paired','wrong member','changed text','wrong author','switch after permit','receipt']){
  test('SDUI member comment · '+variant,async()=>{
    const avatar='https://media.licdn.com/dms/image/v2/realunique123/profile-displayphoto-shrink_100_100/0/1';
    const other=avatar.replace('realunique123','otherperson456');
    await fixture(url,'<section><a href="/in/jamie/">Jamie</a><a href="/in/'+(variant==='wrong author'?'else':'jamie')+'/">Jamie</a>'+
      '<span aria-label="Visibility: Global">Public</span><button aria-label="Open control menu for post by Jamie">Menu</button>'+
      '<div data-testid="expandable-text-box">Progress today.'+(variant==='changed text'?' Not really.':'')+'</div>'+
      '<a aria-label="Switch to different account"><img id="commenter" aria-hidden="true" src="'+(variant==='wrong member'?other:avatar)+'"></a>'+
      '<button>Comment</button><section><textarea aria-label="Text editor for creating comment"></textarea>'+
      '<button>Show Emoji Picker</button><button id="send">Comment</button></section>'+
      (variant==='receipt'?'<div id="'+urn(2)+'"><a href="/in/alex/">Alex</a><a href="/in/alex/">Alex</a>'+
      '<button aria-label="View more options for Alex’s comment.">More</button><div data-testid="expandable-text-box">Good result!</div></div>':'')+
      '</section>');
    await page.evaluate(({avatar,other,variant})=>{
      document.querySelector('#actor').innerHTML='<img src="'+avatar+'">';
      if(variant==='switch after permit')window.onPermit=()=>document.querySelector('#commenter').src=other;
    },{avatar,other,variant});
    const cmd={...comment,targetText:comment.targetText+'\n… more'};
    if(variant==='receipt')return assert.deepEqual((await evidence(cmd)).candidates.map(c=>c.receipt),[ref(2)]);
    const r=await run(cmd,['type','submit']);
    assert.equal(r.submits,variant==='paired'?1:0,r.result.reason);
    if(variant==='paired')assert.equal(r.events.at(-1).evidence.parent,'Progress today.');
  });
}

let movieClip;
for(const mode of ['upload','wrong identity','changed audience','changed text'])test('LinkedIn SDUI movie · '+mode,async()=>{
  const {cmd}=await postFixture(false);
  if(!movieClip)movieClip=await page.evaluate(async()=>{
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
  const bytes=Buffer.from(movieClip,'base64');
  const hash=crypto.createHash('sha256').update(bytes).digest('hex');
  cmd.publish={Kind:'video',Title:'Test video',FormatRev:1,Assets:[{Name:'movie.mp4',Alt:'Test video',Size:bytes.length,Hash:hash}]};
  cmd.imageSHA256=hash;
  await page.evaluate(mode=>{
    const dlg=document.querySelector('[role=dialog]'),a=document.querySelector('#actor');
    const pic='https://media.licdn.com/dms/image/v2/realunique123/profile-displayphoto-shrink_100_100/0/1';
    a.innerHTML='<img src="'+pic+'">';
    dlg.querySelector('a').outerHTML='<button aria-label="Alex"><img src="'+pic+'"></button>';
    dlg.querySelector('span').outerHTML='<button id="audience">Post to Anyone</button>';
    document.querySelector('#open').onclick=()=>{
      history.pushState({},'','/sharing/compose');dlg.hidden=false;a.hidden=true;
    };
    dlg.querySelector('input').remove();
    const media=dlg.querySelector('#alt');
    media.innerText='Media';
    media.onclick=()=>{
      dlg.hidden=true;
      const panel=document.createElement('div');panel.setAttribute('role','dialog');
      panel.innerHTML='<input type="file" accept="video/mp4"><button>Next</button>';
      document.body.append(panel);
      panel.querySelector('input').onchange=e=>{
        const movie=document.createElement('video');movie.src=URL.createObjectURL(e.target.files[0]);
        movie.preload='metadata';movie.width=160;panel.append(movie);
        panel.querySelector('button').onclick=()=>{
          dlg.append(movie);panel.remove();dlg.hidden=false;
          if(mode==='wrong identity')dlg.querySelector('img').src=pic.replace('realunique','otherunique');
          if(mode==='changed audience')dlg.querySelector('#audience').innerText='Post to Connections only';
          if(mode==='changed text')dlg.querySelector('[contenteditable]').innerText='Replacement text';
        };
      };
    };
  },mode);
  const r=await run(cmd,mode==='changed audience'?['open','type','attach','stop']:['open','type','attach','submit'],[movieClip]);
  assert.equal(r.submits,mode==='upload'?1:0,r.result.reason);
  if(mode==='upload')assert.equal(r.events.at(-1).evidence.video,true);
  else assert.equal(r.permits,0);
  if(mode==='changed audience')assert.match(r.result.reason,/model declined/i);
});
