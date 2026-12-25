/* Offline content → worker live log. No signed-in profile or real site. */
'use strict';
const {test,before,after,beforeEach,afterEach}=require('node:test');
const assert=require('node:assert/strict');
const path=require('node:path');
const crypto=require('node:crypto');
const {chromium}=require('playwright');
const ext=path.join(__dirname,'../../Extension');
const base={linkedin:'https://www.linkedin.com/feed/',x:'https://x.com/home'};
const owner={linkedin:'https://www.linkedin.com/in/alex/',x:'https://x.com/alex'};
const actor={
  linkedin:'<div class="global-nav__me"><a href="/in/alex/">Signed-in profile</a></div>',
  x:'<a data-testid="AppTabBar_Profile_Link" href="/Alex">Profile</a>'
};
const id='c'.repeat(32);
let browser,context,page;
before(async()=>{browser=await chromium.launch({executablePath:process.env.CHROMIUM_PATH||undefined,headless:true,
  args:['--disable-gpu','--disable-background-networking']});});
after(async()=>await browser.close());
beforeEach(async()=>{
  context=await browser.newContext({offline:true,serviceWorkers:'block',viewport:{width:1200,height:800}});
  page=await context.newPage();
});
afterEach(async()=>await context.close());
async function fixture(site,body) {
  const html='<!doctype html><meta charset="utf-8"><style>body{font:14px Arial}article{padding:5px}img{width:50px;height:50px}[contenteditable]{padding:15px}</style>'+
    actor[site]+'<main><div data-testid="primaryColumn">'+body+'</div></main>';
  await context.route('**/*',r=>r.request().url()===base[site]?
    r.fulfill({status:200,contentType:'text/html',body:html}):r.abort());
  await page.goto(base[site]);
  await page.evaluate(()=>{
    window.events=[];
    window.sequence=[];
    const runtime={id:'fixture',onMessage:{addListener:fn=>{window.controller=fn;}},sendMessage:msg=>{
      if(msg.op==='feedProgress')return {action:'done'};
      if(msg.op==='liveLog'){
        events.push(msg);
        sequence.push(msg.event+' '+msg.action);
        if(window.failLog==='throw')throw Error('Host closed');
        if(window.failLog==='reject')return Promise.reject(Error('Host closed'));
        return new Promise(()=>{}); // No logger acknowledgement is required.
      }
      if(msg.op==='publishStep'){
        const option=msg.page.options.find(o=>o.action===['type','attach','submit'][msg.page.step-1]);
        return {action:option.action,target:option.id};
      }
      if(msg.op==='permit'){sequence.push('permit');return window.allow===true;}
      return false;
    }};
    Object.defineProperty(globalThis,'chrome',{configurable:true,value:{runtime}});
    // Simulate real elapsed time while keeping feed stalls inexpensive.
    const later=window.setTimeout.bind(window);
    let elapsed=0;
    const clock=Date.now.bind(Date);
    Date.now=()=>clock()+elapsed;
    window.setTimeout=(fn,ms,...args)=>ms>=2000?later(fn,ms,...args):
      later(()=>{elapsed+=ms;fn(...args);},1);
  });
  for(const file of ['protocol.js','feed.js',site+'.js'])await page.addScriptTag({path:path.join(ext,file)});
}
async function run(site,overrides={},media,liveLog=true,managed=true){
  const cmd={id,installation:'fixture',type:'read',source:'feed',since:0,limit:500,feed:{guided:true,deep:false,lane:'home',known:[]},
    account:owner[site],url:base[site],...overrides};
  return page.evaluate(({cmd,media,liveLog,managed})=>new Promise(resolve=>{
    cmd.approved=Date.now()-1;cmd.deadline=Date.now()+60000;
    if(!controller({op:'run',cmd,media,managed,liveLog},{id:'fixture'},resolve))resolve({status:'refused'});
  }),{cmd,media,liveLog,managed});
}
async function packets(){
  const events=await page.evaluate(()=>window.events);
  for(const row of events){
    assert.equal(row.op,'liveLog');assert.equal(row.id,id);
    assert.ok(Object.keys(row).every(k=>['id','op','event','action','status','pixels','count'].includes(k)));
    assert.doesNotMatch(JSON.stringify(row),/https|Alex|Jamie|private|secret|fixture/i);
  }
  return events;
}
const post=(n,site)=>site==='linkedin'?'<article data-urn="urn:li:activity:'+n+'">'+
  '<a class="update-components-actor__meta-link" href="/in/jamie/">Jamie</a>'+
  '<div class="feed-shared-text">private phrase</div></article>':
  '<article data-testid="tweet"><div data-testid="User-Name"><a href="/Jamie">Jamie</a><a href="/jamie">@Jamie</a></div>'+
  '<a href="/Jamie/status/'+n+'"><time datetime="'+new Date().toISOString()+'">today</time></a>'+
  '<div data-testid="tweetText">private phrase</div></article>';
for(const site of ['linkedin','x'])test(site+' reports real scroll distance, stalls and distinct batch counts with no text',async()=>{
  await fixture(site,'<div id="panel" style="height:300px;overflow:auto"><style>article{height:240px}</style>'+
    [1234567,2345678,3456789].map(n=>post(n,site)).join('')+'</div>');
  await page.evaluate(()=>document.querySelector('#panel').scrollTop=114);
  const result=await run(site);
  assert.equal(result.status,'ok',result.reason);
  const events=await packets();
  assert.ok(events.some(e=>e.action==='scrollUp'&&e.pixels===-114));
  assert.ok(events.some(e=>e.action==='scrollDown'&&e.pixels===228));
  assert.ok(events.some(e=>e.action==='scrollDown'&&e.pixels===0&&e.status==='info'));
  assert.equal(events.filter(e=>e.event==='batch').reduce((n,e)=>n+e.count,0),result.scan.seen);
  assert.ok(result.scan.seen>0);
});
test('X profile batches and scrolls are logged even if the logger rejects',async()=>{
  await fixture('x','<div data-testid="UserName"><a href="/Jamie">Jamie</a> <span>@Jamie</span></div>');
  await page.evaluate(()=>{history.replaceState(null,'','/jamie');window.failLog='reject';});
  const result=await run('x',{url:'https://x.com/jamie',source:'profile',feed:undefined});
  assert.equal(result.status,'ok',result.reason);
  const events=await packets();
  assert.ok(events.some(e=>e.action==='read'&&e.count===1));
  assert.ok(events.some(e=>e.event==='scroll'));
});
test('unmanaged and legacy read commands cannot emit progress',async()=>{
  await fixture('x',post(111,'x'));
  for(const [enabled,managed] of [[false,true],[true,false]]){
    const result=await run('x',{limit:1},undefined,enabled,managed);
    assert.equal(result.status,'ok',result.reason);
  }
  assert.deepEqual(await packets(),[]);
});
test('logger is bounded, ignores invalid actions and survives disconnected worker',async()=>{
  await fixture('x','');
  await page.evaluate(id=>{
    const log=CircleLive.forJob({id,deadline:Date.now()+30000},true);
    window.failLog='throw';
    for(let i=0;i<100;i++)log.scroll('scrollDown',23);
    log.tool('private');log.tool('type','private');
    log.scroll('private',10);log.scroll('scrollUp',Infinity);log.batch(-1);
    log.clicked();log.clicked();log.tool('wait');
  },id);
  assert.deepEqual((await packets()).map(e=>e.action),['scrollDown','submit']);
});
for(const allowed of [true,false])test('agent actions precede the real click and a denied permit never produces a click ('+allowed+')',async()=>{
  await fixture('x','<div id="box"><button data-testid="tweetAudienceSelector">Everyone</button>'+
    '<div role="textbox" data-testid="tweetTextarea_0" contenteditable="true"></div>'+
    '<input type="file" accept="image/png"><div data-testid="attachments"></div>'+
    '<button id="alt" aria-label="Add description">+ALT</button><button data-testid="tweetButtonInline">Post</button></div>'+
    '<div role="dialog" hidden><textarea aria-label="Description"></textarea><button id="done">Done</button></div>');
  const png=await page.evaluate(allowed=>{
    window.allow=allowed;
    const find=s=>document.querySelector(s),pic=new Image(),input=find('input');
    input.onchange=()=>{pic.src=URL.createObjectURL(input.files[0]);find('[data-testid="attachments"]').append(pic);};
    find('#alt').onclick=()=>{find('[role="dialog"]').hidden=false;};
    find('#done').onclick=()=>{pic.alt=find('textarea').value;find('[role="dialog"]').hidden=true;};
    find('[data-testid="tweetButtonInline"]').onclick=()=>{
      window.sequence.push('actual click');
      find('#box').remove();
      document.querySelector('[data-testid="AppTabBar_Profile_Link"]').remove();
    };
    return document.createElement('canvas').toDataURL().split(',')[1];
  },allowed);
  const result=await run('x',{type:'execute',source:undefined,feed:undefined,kind:'post',agentic:true,
    body:'This is a secret.',altText:'A private object.',audience:'default',
    imageSHA256:crypto.createHash('sha256').update(Buffer.from(png,'base64')).digest('hex')},[png]);
  assert.equal(result.status,allowed?'unknown':'error',result.reason);
  const events=await packets();
  assert.ok(events.some(e=>e.action==='upload'&&e.status==='start'));
  assert.deepEqual(await page.evaluate(()=>sequence),
    ['tool type','tool upload','tool attach','permit',...(allowed?['actual click','click submit']:[])]);
});
test('the model navigator returns measured movement on requested managed scrolls only',async()=>{
  await fixture('x','<style>main{overflow-y:auto;height:200px}</style><p>Visible</p><div style="height:2200px"></div>');
  await page.addScriptTag({path:path.join(ext,'navigator.js')});
  const result=await page.evaluate(()=>{
    const request=payload=>{
      let value;
      controller(payload,{id:'fixture',url:'chrome-extension://fixture/worker.js'},response=>{value=response;});
      return value;
    };
    const scroll=(action,liveLog)=>request({op:'pageAction',token:request({op:'observePage'}).token,action,target:0,liveLog});
    return [scroll('scrollDown',true),scroll('scrollUp',true),scroll('scrollUp',true),scroll('scrollDown',false)];
  });
  assert.deepEqual(result,[{ok:true,pixels:150},{ok:true,pixels:-150},{ok:true,pixels:0},{ok:true}]);
});
