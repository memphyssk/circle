/* Exercise the shipped worker against offline Chrome API fixtures. Use a real
   Chromium OffscreenCanvas and simulated 2x viewport to verify crop pixels. */
'use strict';
const {test,before,after}=require('node:test');
const assert=require('node:assert/strict');
const fs=require('node:fs');
const path=require('node:path');
const {chromium}=require('playwright');
const source=['protocol.js','navigator-worker.js','worker.js']
  .map(name=>fs.readFileSync(path.join(__dirname,'../../Extension',name),'utf8')).join('\n');
let browser;
before(async()=>{
  browser=await chromium.launch({executablePath:process.env.CHROMIUM_PATH||undefined,headless:true,
    args:['--disable-gpu','--disable-background-networking']});
});
after(async()=>await browser?.close());

async function run(site,mode) {
  const page=await browser.newPage({offline:true});
  try {
    // The worker allocates a fresh request ID for every model decision.
    // Give Chromium a secure context without making a network request.
    await page.route('https://circle.test/',route=>route.fulfill({contentType:'text/html',body:'<!doctype html>'}));
    await page.goto('https://circle.test/');
    return await page.evaluate(async({source,site,mode})=>{
      const event=()=>({addListener(fn){this.fn=fn;}});
      const storage=data=>({setAccessLevel:async()=>{},get:async k=>({[k]:structuredClone(data[k])}),
        set:async v=>Object.assign(data,structuredClone(v)),remove:async k=>{delete data[k];}});
      const x=site==='x', account=x?'https://x.com/owner':'https://www.linkedin.com/in/owner/';
      const url=x?'https://x.com/home':'https://www.linkedin.com/feed/';
      const tab={windowId:7,id:11,url,active:true,status:'complete',incognito:false};
      const session={'circle.window':tab.windowId,['circle.tab.'+site]:{id:tab.id,windowId:tab.windowId,target:url}};
      const installation='test-id',id='a'.repeat(32);
      const local={installation,visionEnabled:mode!=='off',keepOpen:{linkedin:false,x:false}};
      const port={onMessage:event(),onDisconnect:event(),postMessage(m){
        if(m.type==='result')result=m;
        if(m.type==='observePage'&&m.page.goal==='feed'){
          decisions.push(m.page.path);
          queueMicrotask(()=>port.onMessage.fn({type:'pageDecision',installation,id:m.id,action:'scan',target:0}));
        }
      }};
      const runtime={id:'circle',getManifest:()=>({version:'1'}),connectNative:()=>port,
        onStartup:event(),onInstalled:event(),onMessage:event()};
      const decisions=[];
      let actor=account,captures=0,tokens=0,reads=0,reply,result;
      const box={x:120,y:150,width:480,height:240,viewportWidth:800,viewportHeight:600};
      if(mode==='viewport')box.viewportHeight=900;
      if(mode==='bounds')box.x=500;
      if(mode==='fraction')box.x=127.2;
      const sender={id:runtime.id,tab:{...tab},frameId:mode==='subframe'?1:0,url};
      if(mode==='foreign')sender.tab.id=4;
      if(mode==='background')sender.tab.active=false;
      const request=()=>new Promise(resolve=>runtime.onMessage.fn({op:'feedFrame',id:mode==='wrong-id'?'b'.repeat(32):id,box},sender,resolve));
      const tabs={onActivated:event(),onUpdated:event(),get:async()=>({...tab}),
        query:async query=>mode==='mixed' && query.windowId ? [{...tab},{id:12,windowId:7}] : [{...tab}],
        update:async (_,patch)=>({...Object.assign(tab,patch)}),
        async sendMessage(_,payload,target) {
          if(target.frameId!==0) throw Error('Wrong frame');
          if(payload.op==='identity')return {account:actor};
          if(payload.op==='feedSurface')return {state:'ready',document:'1'.repeat(32)};
          if(payload.op==='observePage')return {imageSafe:reads>0 && mode!=='private',token:'snapshot',
            path:new URL(tab.url).pathname,summary:'Viewport 800 × 600\nSample',blocked:false,signedIn:true,controls:[]};
          if(payload.op==='checkImage'){
            tokens++;
            return {ok:payload.token==='snapshot' && mode!=='token' && !(mode==='changed' && captures)};
          }
          if(payload.op!=='run')return;
          reads++;
          if(mode==='disable-during-read')await worker({type:'navigator',installation,enabled:false});
          if(mode==='unpaired')actor='';
          reply=await request();
          return {id,account,status:'ok',items:[],reason:'done',scan:{
            lane:x?'forYou':'recent',stop:'end of feed',batches:9,seen:14,known:3,partial:mode==='invalid'?42:false,
            unexpected:'no forwarding',frame:'discard'}};
        },
        async captureVisibleTab(windowId) {
          if(windowId!==tab.windowId) throw Error('Wrong window');
          captures++;
          if(mode==='revoke')local.visionEnabled=false;
          if(mode==='switch')actor=account+'other';
          if(mode==='navigate')tab.url=account;
          if(mode==='interrupt')await worker({type:'pause'});
          const canvas=document.createElement('canvas');
          canvas.width=1600; canvas.height=1200;
          const g=canvas.getContext('2d');
          g.fillStyle='red';g.fillRect(0,0,1600,1200);
          g.fillStyle='lime';g.fillRect(240,300,960,480);
          return canvas.toDataURL('image/jpeg');
        }};
      const chrome={runtime,tabs,storage:{local:storage(local),session:storage(session)},
        alarms:{onAlarm:event(),create:async()=>{}},
        permissions:{contains:async({origins})=>origins[0]!=='<all_urls>' || mode!=='denied'}};
      const worker=new Function('chrome','importScripts',source+'\nreturn cmd=>receive(cmd,port);')(chrome,()=>{});
      await new Promise(resolve=>setTimeout(resolve,0));
      await worker({type:'welcome'});
      await worker({type:'navigator',installation,enabled:mode!=='disabled',[site]:account});
      await worker({type:'read',id,installation,url,account,source:'feed',since:0,limit:500,deadline:Date.now()+60000,
        ...(mode==='legacy'?{}:{feed:{deep:true,lane:'home',known:[]}})});
      const out={result,captures,tokens,decisions,reads,size:reply?.frame?.length || 0,late:await request()};
      if(reply?.frame) {
        const image=new Image();
        image.src=reply.frame;
        await image.decode();
        const canvas=new OffscreenCanvas(image.width,image.height);
        const g=canvas.getContext('2d'); g.drawImage(image,0,0);
        out.dimensions=[image.width,image.height];
        out.colors=[[8,8],[630,312]].map(pt=>[...g.getImageData(...pt,1,1).data]);
      }
      return out;
    },{source,site,mode});
  } finally { await page.close(); }
}

for(const site of ['linkedin','x'])test(site+' returns a bounded high-DPI crop and only the known scan fields',async()=>{
  const out=await run(site,'ok');
  assert.equal(out.result.status,'ok',out.result.reason);
  assert.deepEqual(out.decisions,[site==='x'?'/home':'/feed/']);
  assert.equal(out.reads,1);
  assert.deepEqual(out.result.scan,{lane:site==='x'?'forYou':'recent',stop:'end of feed',batches:9,seen:14,known:3,partial:false});
  assert.equal(out.captures,1);
  assert.ok(out.tokens>=2 && out.size>0 && out.size<=180000);
  assert.deepEqual(out.dimensions,[640,320]);
  assert.ok(out.colors.every(([r,g,b])=>g>230 && r<15 && b<15));
  assert.equal(out.late,false);
});

for(const site of ['linkedin','x'])test(site+' cannot start collecting if navigation is disabled',async()=>{
  const out=await run(site,'disabled');
  assert.equal(out.result.status,'error');
  assert.equal(out.reads,0);
  assert.deepEqual(out.decisions,[]);
  assert.equal(out.captures,0);
  assert.equal(out.size,0);
});

test('feed captures require a live managed call, foreground lease, identity, exact viewport, clean page and opt-in',async()=>{
  for(const mode of ['legacy','disable-during-read','off','denied','mixed','subframe','background','foreign','wrong-id','bounds',
      'fraction','viewport','private','token','unpaired','changed','revoke','switch','navigate','interrupt']){
    const out=await run('x',mode);
    if(mode!=='mixed'){
      assert.deepEqual(out.decisions,['/home'],mode);
      assert.equal(out.reads,1,mode);
    }
    assert.equal(out.captures,['changed','revoke','switch','navigate','interrupt'].includes(mode)?1:0,mode);
    assert.equal(out.size,0,mode);
    if(mode==='legacy')assert.equal(out.result.scan,undefined);
  }
  assert.equal((await run('linkedin','invalid')).result.scan,undefined);
});
