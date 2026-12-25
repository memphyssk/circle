/* Offline virtualized timeline. Every scroll removes the preceding batch,
   so missing the first encounter with a permalink cannot be repaired later. */
'use strict';
const {test,before,after,beforeEach,afterEach}=require('node:test');
const assert=require('node:assert/strict');
const path=require('node:path');
const {chromium}=require('playwright');
const ext=path.join(__dirname,'../../Extension');
require('../../Extension/protocol.js');

let browser,ctx,page;
before(async()=>{
  browser=await chromium.launch({executablePath:process.env.CHROMIUM_PATH||undefined,headless:true,
    args:['--disable-gpu','--disable-background-networking']});
});
after(async()=>await browser.close());
beforeEach(async()=>{
  ctx=await browser.newContext({offline:true,serviceWorkers:'block',viewport:{width:1200,height:800}});
  page=await ctx.newPage();
});
afterEach(async()=>await ctx.close());

const origin='https://x.com';
const url=origin+'/home';
const status=id=>origin+'/jamie/status/'+id;
const known=Array.from({length:470},(_,i)=>20000+i);
const base={type:'read',source:'feed',id:'a'.repeat(32),installation:'fixture',since:0,
  account:origin+'/alex',url,limit:500};
const command=(opts={})=>({...base,feed:{guided:true,deep:true,known:known.map(status),lane:'following',
  resume:true,resumeSeen:391,...opts}});

async function fixture(rows,opts={}) {
  const html='<!doctype html><meta charset="UTF-8"><style>body{font:12px Arial}</style>'+
    '<a id="actor" data-testid="AppTabBar_Profile_Link" href="/Alex">Profile</a>'+
    '<main><div data-testid="primaryColumn"><button role="tab" aria-selected="true">Following</button>'+
    '<section></section></div></main>';
  await ctx.route('**/*',r=>r.request().url()===url?r.fulfill({status:200,contentType:'text/html',body:html}):r.abort());
  await page.goto(url);
  await page.evaluate(({rows,opts})=>{
    window.progress=[];
    const runtime={id:'fixture',onMessage:{addListener:fn=>{window.controller=fn;}},sendMessage:msg=>{
      if(msg.op!=='feedProgress')throw new Error('No frame requests expected');
      window.progress.push(msg);
      if(window.decide)return window.decide(msg);
      return {action:msg.batches===48?'scan':'done'};
    }};
    Object.defineProperty(globalThis,'chrome',{configurable:true,value:{runtime}});
    const date=new Date(Date.now()-(opts.stale?2:0)*86400000).toISOString();
    const out=document.querySelector('section');
    let index=0,now=Date.now();
    function draw(){
      if (opts.changeAccountAt && index>=opts.changeAccountAt) document.querySelector('#actor').href='/sam';
      out.innerHTML=rows.slice(index,index+8).map(id=>
        '<article data-testid="tweet"><div data-testid="User-Name"><a href="/Jamie">Jamie</a>'+
        '<a href="/jamie">@Jamie</a></div><a href="/Jamie/status/'+id+'"><time datetime="'+date+'">day</time></a>'+
        '<div data-testid="tweetText">Test content '+id+'</div><button data-testid="like" aria-label="7 Likes">7</button></article>'
      ).join('');
      index+=8;
    }
    draw();
    document.scrollingElement.scrollBy=()=>{if(index<rows.length)draw();};
    Date.now=()=>now;
    // Deterministic clock, including the 200-second ceiling.
    window.setTimeout=(fn,ms)=>{
      if(ms>2000)return; // The fixture resolves every checkpoint immediately.
      now+=opts.jump||ms;queueMicrotask(fn);
    };
  },{rows,opts});
  for (const file of ['protocol.js','feed.js','x.js']) await page.addScriptTag({path:path.join(ext,file)});
}

async function run(cmd=command()){
  return page.evaluate(cmd=>new Promise(resolve=>{
    cmd.deadline=Date.now()+240000;
    cmd.since=Date.now()-86400000;
    if(!controller({op:'run',cmd,managed:true},{id:'fixture'},resolve))resolve({status:'refused'});
  }),cmd);
}

test('resumed X pass crosses 391 known posts, samples changing counts and ends on later sustained overlap',async()=>{
  await fixture([10000,...known.slice(0,391),10001,...known.slice(391)]);
  const r=await run();
  assert.equal(r.status,'ok',r.reason);
  assert.equal(r.scan.stop,'known or older posts');
  assert.equal(r.scan.partial,false);
  assert.ok(r.scan.seen>393 && r.scan.seen<472);
  assert.equal(r.scan.fresh,2);
  assert.equal(r.scan.returned,r.items.length);
  assert.equal(r.scan.seen,r.scan.skipped+r.scan.returned);
  assert.equal(r.scan.known,r.scan.seen-2);
  assert.ok(r.scan.elapsedMs>0 && r.scan.elapsedMs<=110000);
  assert.deepEqual(r.items.slice(0,2).map(i=>i.url),[status(10000),status(10001)]);
  assert.ok(r.items.slice(2).some(i=>i.url===status(20000) && i.extra.likes===7));
  assert.ok(r.items.length<=66);
  const decisions=await page.evaluate(()=>progress);
  assert.deepEqual(decisions.map(d=>d.step),[1,2]);
  assert.equal(decisions[0].batches,48);
  assert.ok(decisions[0].seen<391 && decisions[1].seen>391);
});

test('ordinary deep scans retain the original known-post stop rule',async()=>{
  await fixture([...known.slice(0,391),10001]);
  const r=await run(command({resume:false}));
  assert.equal(r.status,'ok',r.reason);
  assert.equal(r.scan.stop,'known or older posts');
  assert.equal(r.scan.seen,40);
  assert.equal(r.scan.skipped,0);
  assert.equal(r.scan.fresh,0);
  assert.equal(r.items.length,40);
});

test('new arrivals at the head do not shorten the overlap needed to reach the unfinished section',async()=>{
  const head=Array.from({length:72},(_,i)=>10000+i);
  await fixture([...head,...known.slice(0,100),11000,...known.slice(100,190)]);
  const r=await run(command({resumeSeen:100}));
  assert.equal(r.status,'ok',r.reason);
  assert.ok(r.items.some(i=>i.url===status(11000)));
  assert.equal(r.scan.fresh,head.length+1);
  assert.equal(r.scan.stop,'known or older posts');
});

test('old entries remain outside the lookback even on a resumed scan',async()=>{
  await fixture(known,{stale:true});
  const r=await run();
  assert.equal(r.status,'ok',r.reason);
  assert.equal(r.scan.stop,'known or older posts');
  assert.equal(r.scan.seen,40);
  assert.equal(r.scan.skipped,40);
  assert.equal(r.scan.returned,0);
});

test('new posts displace revisits when item slots run out',async()=>{
  await fixture([...known.slice(0,25),10001,10002,10003,10004]);
  const r=await run({...command(),limit:3});
  assert.equal(r.status,'ok',r.reason);
  assert.equal(r.scan.stop,'item limit');
  assert.equal(r.scan.partial,true);
  assert.equal(r.scan.skipped,25);
  assert.equal(r.scan.returned,3);
  assert.deepEqual(r.items.map(i=>i.url),[10001,10002,10003].map(status));
});

test('resuming respects the deep clock budget and preserves a verified sample',async()=>{
  await fixture([10001,...known],{jump:100000});
  const r=await run();
  assert.equal(r.status,'ok',r.reason);
  assert.equal(r.scan.stop,'time limit');
  assert.equal(r.scan.elapsedMs,200000);
  assert.equal(r.scan.partial,true);
  assert.equal(r.items[0].url,status(10001));
});

test('account changes during resumed scrolling discard all accumulated posts',async()=>{
  await fixture([10001,...known],{changeAccountAt:56});
  const r=await run();
  assert.equal(r.status,'error');
  assert.deepEqual(r.items,[]);
  assert.equal(r.scan,undefined);
});

test('modern LinkedIn body links count as evidence and post controls cannot switch sort or reload the feed',async()=>{
  await page.setContent('<main><div role="feed"><div role="listitem" data-activity-id="11223344">'+
    '<button>Show 5 posts</button><button>Sort by: Top</button>'+
    '<div data-testid="expandable-text-box"><a href="https://example.org/article">Example</a></div></div></div>'+
    '<div aria-disabled="true"><button>Show 7 posts</button><button>Sort by: Relevant</button></div></main>');
  for(const file of ['protocol.js','feed.js']) await page.addScriptTag({path:path.join(ext,file)});
  const result=await page.evaluate(async()=>{
    let clicks=0;
    document.onclick=()=>clicks++;
    window.setTimeout=fn=>queueMicrotask(fn);
    const id='https://www.linkedin.com/feed/update/urn:li:activity:11223344/';
    const r=await CircleFeed.read({limit:1,since:0,feed:{guided:true,deep:true,lane:'recent',known:[id],resume:true,resumeSeen:10}},{
      site:'linkedin',guard:()=>{},visible:()=>true,expires:Date.now()+60000,valid:()=>true,
      root:()=>document.querySelector('main'),
      collect:()=>[{node:document.querySelector('[role=listitem]'),item:{id,url:id,kind:'post',text:'Example'}}]
    });
    return {r,clicks};
  });
  assert.equal(result.clicks,0);
  assert.equal(result.r.scan.lane,'home');
  assert.equal(result.r.scan.partial,true);
  assert.deepEqual(result.r.items[0].extra.links,['https://example.org/article']);
});

test('both protocols require bounded continuation hints on deep reads',()=>{
  const now=Date.now();
  for(const [api,cmd] of [[CircleX,command()],[CircleBridge,{...base,account:'https://www.linkedin.com/in/alex/',
    url:'https://www.linkedin.com/feed/',feed:{deep:true,known:[],lane:'recent',resume:true,resumeSeen:123}}]]){
    cmd.deadline=now+60000;
    assert.ok(api.validate(cmd,'fixture',now));
    for (const patch of [{resume:1},{resume:'true'},{resume:null},{deep:false},
      {resumeSeen:100001},{resumeSeen:-1},{resumeSeen:42.5},{resumeSeen:'12'},{resumeSeen:null}]) {
      assert.equal(api.validate({...cmd,feed:{...cmd.feed,...patch}},'fixture',now),false);
    }
  }
});

for (const [action,stop,partial] of [
  ['done','agent finished',false],['stop','agent stopped',true],
  ['offline','agent unavailable',true],['unexpected','agent unavailable',true]
]) {
  test('a '+action+' decision at a moving feed checkpoint never reads the next block',async()=>{
    await fixture(Array.from({length:500},(_,i)=>10000+i));
    await page.evaluate(action=>{
      window.decide=()=>action==='offline'?false:{action};
    },action);
    const r=await run(command({known:[],resume:false}));
    assert.equal(r.status,'ok',r.reason);
    assert.equal(r.scan.stop,stop);
    assert.equal(r.scan.partial,partial);
    assert.equal(r.scan.batches,48);
    assert.equal(r.items.length,384);
    assert.deepEqual(await page.evaluate(()=>progress),[{
      op:'feedProgress',id:base.id,step:1,view:'following',batches:48,seen:384,
      fresh:384,known:0,stalled:0,idle:0,loading:false
    }]);
  });
}

test('the agent can continue across a locally detected overlap to find a fresh post',async()=>{
  await fixture([...known.slice(0,40),10001,...known.slice(40,150)]);
  await page.evaluate(()=>{window.decide=msg=>({action:msg.step===1?'scan':'done'});});
  const result=await run(command({resume:false}));
  assert.equal(result.status,'ok',result.reason);
  assert.ok(result.items.some(item=>item.url===status(10001)));
  const [first,second]=await page.evaluate(()=>progress);
  assert.equal(first.known,40);
  assert.equal(first.fresh,0);
  assert.equal(second.fresh,1);
});

test('account swap while the agent thinks invalidates even a done decision',async()=>{
  await fixture([10000,...known]);
  await page.evaluate(()=>{window.decide=()=>{
    document.querySelector('#actor').href='/another';
    return {action:'done'};
  };});
  const r=await run();
  assert.equal(r.status,'error',r.reason);
  assert.deepEqual(r.items,[]);
  assert.equal((await page.evaluate(()=>progress)).length,1);
});
