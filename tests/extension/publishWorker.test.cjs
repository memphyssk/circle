/* Only the Chrome APIs and native port are fixtures. The shipped worker
   handles commands, validates sender/frame, and grants the final permit. */
'use strict';
const {test} = require('node:test');
const assert = require('node:assert/strict');
const fs=require('node:fs'), path=require('node:path'), vm=require('node:vm');
const crypto=require('node:crypto');
const source=file=>fs.readFileSync(path.join(__dirname,'../../Extension',file),'utf8');
const token=()=>crypto.randomBytes(16).toString('hex');
const event=()=>{ const listeners=[]; return {addListener:fn=>listeners.push(fn),emit:(...args)=>listeners.forEach(f=>f(...args))}; };
const tick=()=>new Promise(resolve=>setImmediate(resolve));
const storage=data=>({get:async k=>({[k]:structuredClone(data[k])}),set:async value=>Object.assign(data,structuredClone(value)),
  remove:async k=>delete data[k],setAccessLevel:async()=>{}});
async function start(site='x',format='image',sourceLink=false,alreadyOpen=false,retry=false,referral,judgment=false,lateLoad=false) {
  const installation=crypto.randomUUID(),id=token(),isX=site==='x';
  const account=isX?'https://x.com/owner':'https://www.linkedin.com/in/owner/';
  const home=isX?'https://x.com/home':'https://www.linkedin.com/feed/';
  const profile=sourceLink || format==='thread' ? account : isX?'https://x.com/peer':'https://www.linkedin.com/in/peer/';
  const activity=home+'update/urn:li:activity:1234567890/';
  const post=format==='image';
  const outreach=['message','invitation','reaction'].includes(format);
  const url=outreach&&format!=='reaction'?profile:post?home:isX?profile+'/status/4444444444':activity;
  const urn=n=>activity+'?commentUrn='+encodeURIComponent('urn:li:comment:(activity:1234567890,'+n+')');
  const receipt=isX?account+'/status/1234567890':activity;
  const tab={id:1,windowId:3,active:true,incognito:false,status:'complete',url:alreadyOpen?url:home};
  const identity={account};
  const key='circle.tab.'+site, slots={'circle.window':tab.windowId,[key]:{id:tab.id,windowId:tab.windowId}};
  const local={installation,keepOpen:{linkedin:false,x:false}};
  const sent=[], timers=new Map();
  const native={onMessage:event(),onDisconnect:event(),postMessage:o=>sent.push(structuredClone(o))};
  const runtime={id:'circle',getManifest:()=>JSON.parse(source('manifest.json')),
    onMessage:event(),onStartup:event(),onInstalled:event(),connectNative:()=>native};
  const sender={id:runtime.id,tab,frameId:0,documentId:crypto.randomUUID(),url};
  let finish, submittedOn, armed=0;
  const tabs={onUpdated:event(),onActivated:event(),onRemoved:event(),
    get:async()=>({...tab}),query:async()=>[{...tab}],update:async(id,p)=>Object.assign(tab,p),
    sendMessage:async(id,m)=>{
      if(m.op==='run')return new Promise(done=>{finish=done;submittedOn=tab.url;});
      if(m.op==='deliveryEvidence')return {candidates:[],links:[]};
      if(m.op==='cancel')return true;
      if(m.op==='identity' && armed && !--armed){tab.status='loading';}
      return {...identity};
    }};
  const chrome={runtime,tabs,storage:{session:storage(slots),local:storage(local)},
    alarms:{onAlarm:event(),create:async()=>{}},windows:{onCreated:event()}};
  const sandbox=vm.createContext({chrome,atob,crypto,URL,TextEncoder,
    setTimeout:(fn,delay)=>{timers.set(fn,delay);return fn;},clearTimeout:fn=>timers.delete(fn),
    importScripts:f=>vm.runInContext(source(f),sandbox,{filename:f})});
  vm.runInContext(source('worker.js'),sandbox,{filename:'worker.js'});
  await tick();
  const send=msg=>native.onMessage.emit(msg);
  send({type:'welcome'});
  await tick();
  const base={account,installation,id,deadline:Date.now()+100000};
  if(post)send({...base,type:'attachment',count:1,index:0,chunk:'YWJj'});
  const payload=post?{kind:'post',body:'My test post.',imageSHA256:'a'.repeat(64),
    altText:'A plant',audience:isX?'default':'public'}:
    {kind:format==='reply'?'reply':'comment',profile,author:profile===account?account:'Peer',
      targetText:'Approved parent text.',body:sourceLink?'https://example.org/article':'A relevant comment.',
      ...(format==='thread'?{thread:true}:{}),...(format==='reply'?{commentURL:urn(81)}:{})};
  if(outreach)Object.assign(payload,{kind:format,judgment:true,body:format==='reaction'?'Support':'A specific question.',
     targetText:format==='reaction'?'Their public story':''});
  if(referral)Object.assign(payload,{judgment:true,referral,body:'Ask @'+referral.name+' about queues.'});
  if(judgment)payload.judgment=true;
  if(retry)Object.assign(payload,{reconcile:true,judgment:true,...(retry==='verifyOnly'?{verifyOnly:true}:{})});
  armed=lateLoad?2:0;
  send({...base,type:'execute',agentic:true,approved:Date.now()-50,url,...payload});
  await tick();
  if(!retry&&!lateLoad)assert.ok(finish,JSON.stringify(sent));
  const emit=(msg,source={})=>new Promise(resolve=>runtime.onMessage.emit(
    {id,...msg},structuredClone({...sender,...source}),v=>resolve(structuredClone(v))));
  const permit=src=>emit({op:'permit'},src);
  const option={id:1,action:'type',label:'Enter the approved text'};
  const page={step:1,format,site,summary:'The composer is open',history:[],options:[option]};
  const step=(patch={},src)=>emit({op:'publishStep',page:{...page,...patch}},src);
  const observations=()=>sent.filter(p=>p.type==='observePublish');
  const answer=(patch={})=>send({type:'publishDecision',id:observations().at(-1).id,installation,job:id,
    target:1,action:'type',...patch});
  const end=async(patch={})=>{
    finish({id,account,status:'confirmed',reason:'Verified',url:receipt,
      receipt:post?'':isX?url:urn(82),...patch});
    await tick();
    return sent.find(packet=>packet.id===id);
  };
  return {permit,step,observations,answer,end,dispatched:()=>submittedOn,tab,identity,slots,key,id,installation,option,send,tabs,timers,native,url,home,sent};
}
const submit={id:7,action:'submit',label:'Publish this verified draft'};
for(const changed of [false,true])test('LinkedIn rechecks identity after loading restarts before dispatch · '+changed,async()=>{
  const h=await start('linkedin','comment',true,true,false,undefined,true,true);
  assert.equal(h.dispatched(),undefined);
  const next=[...h.timers].find(([,delay])=>delay===350);
  assert.ok(next,JSON.stringify(h.sent));
  h.tab.status='complete';
  if(changed)h.identity.account='https://www.linkedin.com/in/different/';
  next[0]();await tick();
  assert.equal(h.dispatched(),changed?undefined:h.url);
  if(changed)assert.ok(h.sent.some(row=>/account changed/i.test(row.reason)));
});
for(const site of ['x','linkedin']) test(site+' publishing requires a real decision and a single-use submit',async()=>{
  const h=await start(site);
  assert.equal(await h.permit(),false);
  const first=h.step({extra:'hidden',options:[{...h.option,html:'not forwarded'}]});
  await tick();
  const [o]=h.observations();
  assert.match(o.id,/^[a-f0-9]{32}$/);
  assert.equal(o.job,h.id);
  assert.equal(o.installation,h.installation);
  assert.equal(o.page.site,site);
  assert.deepEqual(o.page.options,[h.option]);
  assert.equal(o.page.extra,undefined);
  assert.equal(await h.step(),false);
  assert.equal(await h.permit(),false);
  h.answer({job:token()}); h.answer({id:token()}); h.answer({installation:crypto.randomUUID()});
  h.answer();
  assert.deepEqual(await first,{action:'type',target:1});
  assert.equal(await h.permit(),false);
  assert.equal(await h.step(),false);
  const final=h.step({step:2,history:['type · Enter the approved text'],options:[submit]});
  await tick();
  assert.notEqual(o.id,h.observations()[1].id);
  h.answer({id:o.id});
  h.answer({action:'submit',target:7});
  assert.deepEqual(await final,{action:'submit',target:7});
  assert.equal(await h.step({step:3,history:['a','b']}),false);
  assert.equal(await h.permit({documentId:crypto.randomUUID()}),false);
  assert.deepEqual(await Promise.all([h.permit(),h.permit()]),[true,false]);
  assert.equal(await h.permit(),false);
  assert.equal((await h.end()).status,'confirmed');
});
test('publishing rejects invalid frame, post scope, sequence and observation data',async()=>{
  const h=await start();
  for(const src of [{frameId:2},{id:'other'},{url:'https://x.com/other'},
      ...[{incognito:true},{id:42},{active:false},{windowId:10},{url:'https://x.com/other'}].map(t=>({tab:{...h.tab,...t}}))]){
    assert.equal(await h.step({},src),false);
  }
  for(const patch of [{site:'linkedin'},{format:'poll'},{step:2},{history:['extra']},{summary:' '},
    {summary:'x'.repeat(1801)},{options:[]},{options:[h.option,h.option]},{options:[{...submit,id:101}]},
    {options:[{...submit,action:'delete'}]},{options:[{...submit,label:'x'.repeat(241)}]}]){
    assert.equal(await h.step(patch),false);
  }
  assert.equal(h.observations().length,0);
  assert.equal((await h.end()).status,'error');
});
for (const mode of ['stop','explained stop','error','invalid pair','changed account','changed lease','pause','navigation','timeout','disconnect']){
  test('publishing stops on '+mode,async()=>{
    const h=await start();
    const p=h.step({options:[submit]});
    await tick();
    const decision={action:'submit',target:7};
    if(mode==='stop')Object.assign(decision,{action:'stop',target:0});
    if(mode==='explained stop')Object.assign(decision,{action:'stop',target:0,error:'The draft has changed.'});
    if(mode==='error')decision.error='Writer unavailable.';
    if(mode==='invalid pair')decision.target=3;
    if(mode==='changed account')h.identity.account='https://x.com/other';
    if(mode==='changed lease')h.slots[h.key].id=4;
    if(mode==='pause')h.send({type:'pause'});
    if(mode==='navigation')h.tabs.onUpdated.emit(h.tab.id,{status:'loading'},h.tab);
    if(mode==='disconnect')h.native.onDisconnect.emit();
    if(mode==='timeout')for(const [fn,n] of h.timers)if(n===55000)fn();
    h.answer(decision);
    const response=await p;
    assert.equal(response.action,'stop');
    if(mode==='stop')assert.deepEqual(response,{action:'stop',target:0});
    if(decision.error)assert.equal(response.error,decision.error);
    if(mode==='timeout')assert.match(response.error,/did not respond in time/);
    assert.equal(await h.permit(),false);
    assert.equal(await h.step(),false);
    if(mode!=='disconnect')assert.equal((await h.end()).status,'error');
  });
}
test('permit rechecks the approved actor after the submit decision',async()=>{
  const h=await start();
  const final=h.step({options:[submit]});
  await tick();
  h.answer({action:'submit',target:7});
  assert.equal((await final).action,'submit');
  h.identity.account='https://x.com/other';
  assert.equal(await h.permit(),false);
  assert.equal((await h.end()).status,'error');
});
for(const [site,format,source] of [
  ['x','comment'],['x','comment',true],['x','thread'],
  ['linkedin','comment'],['linkedin','comment',true],['linkedin','reply']
])test(site+' agent can open and respond to the approved '+format+(source?' source URL':''),async()=>{
  const h=await start(site,format,source);
  assert.equal(h.tab.url,h.url);
  assert.notEqual(h.url,h.home);
  assert.equal(await h.step({format:'image'}),false);
  assert.equal(await h.step({format:format==='comment'?'thread':'comment'}),false);
  assert.equal(await h.step({options:[{...h.option,action:'attach'}]}),false);
  assert.equal(await h.step({},{url:h.home,tab:{...h.tab,url:h.home}}),false);
  assert.equal(h.observations().length,0);
  const open={id:6,action:'open',label:'Open the reply control on the original post'};
  const history=[];
  for(const choice of [open,h.option,submit]){
    const turn=h.step({step:history.length+1,history:[...history],options:[choice]});
    await tick();
    assert.equal(h.observations().at(-1).page.format,format);
    assert.equal(await h.permit(),false);
    h.answer({action:choice.action,target:choice.id});
    assert.deepEqual(await turn,{action:choice.action,target:choice.id});
    history.push(choice.action+' · '+choice.label);
    assert.equal(h.tab.url,h.url);
  }
  assert.equal(await h.permit(),true);
  assert.equal(await h.permit(),false);
  const result=await h.end();
  assert.equal(result.status,'confirmed');
  if(site==='linkedin'){
    assert.equal(result.url,h.url);
    assert.equal(new URL(result.receipt).searchParams.get('commentUrn'),'urn:li:comment:(activity:1234567890,82)');
  }else assert.equal(result.receipt,h.url);
  const logs=h.sent.filter(x=>x.type==='liveLog');
  assert.ok(logs.some(x=>x.event==='click' && x.action==='permit' && x.page==='post'));
  assert.ok(logs.some(x=>x.event==='result' && x.status==='done' && x.page==='post'));
  assert.ok(!JSON.stringify(logs).includes('https://'));
});
test('agentic verification delegates parent receipt semantics to the agent',async()=>{
  for(const [site,format,source] of [['x','thread'],['linkedin','reply'],['linkedin','comment'],['linkedin','comment',true]]){
    const h=await start(site,format,source);
    const decision=h.step({options:[submit]});
    await tick();
    h.answer({action:'submit',target:7});
    assert.equal((await decision).action,'submit');
    assert.equal(await h.permit(),true);
    const result=await h.end({receipt:source?'':h.home});
    assert.equal(result.status,'confirmed');
    assert.equal(result.receipt,source?'':h.home);
  }
});
for(const site of ['x','linkedin'])test(site+' response stays on an already-open post and blocks a changed parent',async()=>{
  const h=await start(site,'comment',false,true);
  assert.equal(h.url,h.tab.url);
  const decision=h.step({options:[{id:2,action:'open',label:'Use the reply control on this post'}]});
  await tick();
  assert.equal(h.observations().at(-1).page.format,'comment');
  h.tab.url=h.url.replace(/\d{10}/,'9999999999');
  h.answer({action:'open',target:2});
  assert.equal((await decision).action,'stop');
  assert.equal(await h.permit(),false);
  assert.equal((await h.end()).status,'error');
});
for(const format of ['message','invitation','reaction'])test('verification agent owns final LinkedIn '+format+' decision',async()=>{
  const h=await start('linkedin',format);
  const draft=format==='reaction'?'Support':'A specific question.';
  const displayed=format==='invitation'?'Invitation pending':draft;
  const evidence=JSON.stringify({draft,own:[],enteredByCircle:true});
  const decision=h.step({options:[submit],evidence});
  await tick();
  assert.equal(h.observations().at(-1).page.evidence,evidence);
  h.answer({action:'submit',target:7});
  assert.equal((await decision).action,'submit');
  assert.equal(await h.permit(),true);
  const original=h.tabs.sendMessage;
  h.tabs.sendMessage=async(id,m)=>m.op==='deliveryEvidence'?
    {candidates:[{url:h.url,text:displayed,detail:'Visible on the approved target',receipt:''}],links:[]}:original(id,m);
  const pending=await h.end({status:'submitted',url:'',receipt:''});
  assert.equal(pending,undefined);
  for(const [fn,ms] of h.timers)if(ms===700)fn();
  await tick();
  const verification=h.observations().at(-1).page;
  assert.equal(verification.phase,'verify');
  assert.equal(verification.options.some(o=>o.action==='submit'),false);
  assert.equal(JSON.parse(verification.evidence).candidates[0].text,displayed);
  h.answer({action:'confirm',target:1});
  await tick();
  const result=h.sent.find(packet=>packet.id===h.id);
  assert.equal(result.status,'confirmed');
  assert.equal(result.url,h.url);
});

async function verifyChoice(h,action,path='') {
  const view=h.observations().at(-1).page;
  const choice=view.options.find(o=>o.action===action);
  assert.ok(choice,JSON.stringify(view));
  h.answer({target:choice.id,action,path});
  await tick();
  for(const [fn,ms] of h.timers)if(ms===400){h.timers.delete(fn);fn();}
  await tick();
}
for(const site of ['linkedin','x'])test(site+' verification can explore on both sides of submit without moving the approved composer',async()=>{
  const h=await start(site,'comment',false,false,true);
  assert.equal(h.dispatched(),undefined);
  assert.equal(h.observations().at(-1).page.phase,'reconcile');
  const path='/unfamiliar-layout/results/?keywords=research&sort=latest';
  await verifyChoice(h,'navigate',path);
  assert.equal(h.tab.url,new URL(h.home).origin+path);
  assert.equal(h.dispatched(),undefined);
  assert.equal(await h.permit(),false);
  assert.ok(h.observations().at(-1).page.history[0].includes(path));
  await verifyChoice(h,'proceed');
  assert.equal(h.dispatched(),h.url);
  assert.equal(h.tab.url,h.url);
  const evidence=JSON.stringify({draft:'A relevant comment.',own:[],enteredByCircle:true});
  const decision=h.step({options:[submit],evidence});
  await tick();
  h.answer({action:'submit',target:7});
  assert.equal((await decision).action,'submit');
  assert.equal(await h.permit(),true);
  assert.equal(await h.permit(),false);
  await h.end({status:'submitted',url:'',receipt:''});
  for(const [fn,ms] of h.timers)if(ms===700)fn();
  await tick();
  assert.equal(h.observations().at(-1).page.phase,'verify');
  const next=site==='x'?'/owner/with_replies':'/in/owner/recent-activity/comments/';
  await verifyChoice(h,'navigate',next);
  assert.equal(h.tab.url,new URL(h.home).origin+next);
  const page=h.observations().at(-1).page;
  assert.equal(page.phase,'verify');
  assert.equal(page.options.some(o=>['proceed','submit','type'].includes(o.action)),false);
  await verifyChoice(h,'back');
  assert.equal(h.tab.url,h.url);
  const messages=h.sent.filter(m=>m.type==='liveLog');
  assert.equal(JSON.stringify(messages).includes('keywords='),false);
  if(site==='x')assert.ok(messages.some(m=>m.page==='replies'&&m.event==='navigate'));
  assert.equal(messages.filter(m=>m.action==='permit').length,1);
  h.answer({action:'stop',target:0});
  await tick();
  assert.equal(h.sent.find(m=>m.id===h.id).status,'unknown');
});
test('a verification decision cannot leave the paired service or redirect a submission',async()=>{
  const h=await start('x','comment',false,false,true);
  await verifyChoice(h,'navigate','//other.invalid/status/12345');
  assert.equal(h.tab.url,h.url);
  assert.equal(h.dispatched(),undefined);
  assert.equal(h.sent.find(m=>m.id===h.id).status,'error');
  assert.equal(await h.permit(),false);
});
test('a verification search can keep exploring beyond sixteen turns with rolling history',async()=>{
  const h=await start('x','comment',false,false,true);
  for(let turn=1;turn<=20;turn++){
    await verifyChoice(h,'navigate','/directory/results?page='+turn);
    const page=h.observations().at(-1).page;
    assert.equal(page.step,turn+1);
    assert.equal(page.history.length,Math.min(15,turn));
  }
  assert.ok(h.observations().at(-1).page.history[0].includes('page=6'));
  assert.equal(h.dispatched(),undefined);
  await verifyChoice(h,'proceed');
  assert.equal(h.dispatched(),h.url);
  await h.end({status:'error',url:'',receipt:''});
});

for(const site of ['linkedin','x'])test(site+' verification carries only the matched recommendation and rechecks the linked member',async()=>{
  const x=site==='x';
  const referral=x?{name:'pat_q',profile:'https://x.com/pat_q'}:{name:'Pat Quinn',profile:'https://www.linkedin.com/in/pat/'};
  const h=await start(site,'comment',false,false,false,referral);
  const draft='Ask '+(x?'@':'')+referral.name+' about queues.';
  const evidence=JSON.stringify({draft,referral,own:[],enteredByCircle:true});
  const decision=h.step({options:[submit],evidence});
  await tick();
  assert.equal(h.observations().at(-1).page.evidence,evidence);
  h.answer({action:'submit',target:7});
  assert.equal((await decision).action,'submit');
  assert.equal(await h.permit(),true);
  const original=h.tabs.sendMessage;
  const item={url:x?'https://x.com/owner/status/1234567890':h.url,
    receipt:x?h.url:h.url+'?commentUrn='+encodeURIComponent('urn:li:comment:(activity:1234567890,82)'),
    text:draft,detail:'Visible on the approved target'};
  const wrong={...referral,profile:referral.profile+'other'};
  let linked=referral;
  h.tabs.sendMessage=async(id,m)=>m.op==='deliveryEvidence'?
    {candidates:[item,{...item,referral:wrong},{...item,referral:linked}],links:[]}:original(id,m);
  await h.end({status:'submitted',url:'',receipt:''});
  for(const [fn,ms] of h.timers)if(ms===700)fn();
  await tick();
  const verification=h.observations().at(-1).page;
  assert.equal(verification.phase,'verify');
  const candidates=JSON.parse(verification.evidence).candidates;
  assert.equal(candidates.length,3);
  assert.deepEqual(candidates[1].referral,wrong);
  assert.deepEqual(candidates[2].referral,linked);
  if(!x)linked=wrong;
  h.answer({action:'confirm',target:1});
  await tick();
  const result=h.sent.find(packet=>packet.id===h.id);
  assert.equal(result.status,'confirmed');
  if(x)assert.equal(result.url,item.url);
  else assert.equal(result.url,item.url);
});

test('uncertain private delivery can never proceed to another send during reconciliation',async()=>{
  const h=await start('linkedin','message',false,true,'verifyOnly');
  for(let i=0;i<6;i++) {
    for(const [fn,ms] of h.timers)if(ms===900){h.timers.delete(fn);fn();}
    await tick();
  }
  const obs=h.observations().at(-1).page;
  assert.equal(obs.phase,'reconcile');
  assert.equal(obs.options.some(o=>['proceed','type','submit'].includes(o.action)),false);
  assert.equal(await h.permit(),false);
  h.answer({action:'proceed',target:1});
  await tick();
  assert.equal(h.dispatched(),undefined);
  assert.equal(h.sent.find(m=>m.id===h.id)?.status,'unknown');
});
test('X receipt-only retry cannot be converted into a new submission',async()=>{
  const h=await start('x','comment',false,false,'verifyOnly');
  const obs=h.observations().at(-1).page;
  assert.equal(obs.phase,'reconcile');
  assert.equal(obs.options.some(o=>['proceed','type','submit','deduplicate'].includes(o.action)),false);
  assert.equal(await h.permit(),false);
  h.answer({action:'proceed',target:1});
  await tick();
  assert.equal(h.dispatched(),undefined);
  assert.equal(h.sent.find(m=>m.id===h.id)?.status,'unknown');
});
for (const mode of ['round trip','no approval','wrong URL','new document','reloaded','other account']) {
  test('X description navigation · '+mode,async()=>{
    const h=await start('x');
    const attach={id:1,action:'attach',label:'Upload the image'};
    const choice=mode==='no approval'?h.option:attach;
    const turn=h.step({options:[choice]});
    await tick();h.answer({action:choice.action});
    assert.equal((await turn).action,choice.action);
    const move=url=>{
      h.tab.url=url;
      h.tabs.onUpdated.emit(h.tab.id,{url,status:'loading'},h.tab);
      h.tabs.onUpdated.emit(h.tab.id,{status:'complete'},h.tab);
    };
    move('https://x.com/compose/post/media'+(mode==='wrong URL'?'?another=true':''));
    assert.equal(await h.permit(),false);
    if(mode==='reloaded')h.tabs.onUpdated.emit(h.tab.id,{status:'loading'},h.tab);
    move(h.home);
    if(mode==='other account')h.identity.account='https://x.com/other';
    const next=h.step({step:2,history:[choice.label],options:[submit]},
      mode==='new document'?{documentId:crypto.randomUUID()}:{});
    await tick();
    if(mode==='round trip'){
      assert.equal(h.observations().length,2);
      h.answer({action:'submit',target:7});
      assert.equal((await next).action,'submit');
      assert.equal(await h.permit(),true);
    }else{
      assert.equal(h.observations().length,1);
      assert.ok([false,'stop'].includes((await next)?.action || false));
    }
    assert.equal(await h.permit(),false);
  });
}

for(const mode of ['composer','frame before event','other route','new document','without open'])test('LinkedIn share transition · '+mode,async()=>{
  const h=await start('linkedin');
  const action=mode==='without open'?'type':'open';
  const first=h.step({options:[{...h.option,action}]});
  await tick();h.answer({action});
  assert.equal((await first).action,action);
  const url='https://www.linkedin.com/sharing/'+(mode==='other route'?'other':'compose');
  h.tab.url=url;
  if(mode!=='frame before event')h.tabs.onUpdated.emit(h.tab.id,{url},h.tab);
  const sender={url:mode==='frame before event'?h.home:url,...(mode==='new document'?{documentId:crypto.randomUUID()}:{})};
  const next=h.step({step:2,history:[action]},sender);
  await tick();
  if(mode==='composer'||mode==='frame before event'){
    assert.equal(h.observations().length,2);
    h.answer();
    assert.equal((await next).action,'type');
  }else if(mode==='new document')assert.equal(await next,false);
  else assert.equal((await next).action,'stop');
  assert.equal(await h.permit(sender),false);
});

for(const variant of ['stable','initial paint','changed after choice'])test('X original receipt · '+variant,async()=>{
  const h=await start('x','image',false,false,false,null,true);
  const evidence=JSON.stringify({draft:'My test post.',own:[],enteredByCircle:true});
  const turn=h.step({options:[submit],evidence});
  await tick();h.answer({action:'submit',target:7});
  assert.equal((await turn).action,'submit');
  assert.equal(await h.permit(),true);
  const ask=h.tabs.sendMessage;
  let reads=0;
  h.tabs.sendMessage=async(id,m)=>{
    if(m.op!=='deliveryEvidence')return ask(id,m);
    reads++;
    const changed=variant==='initial paint'&&reads===1 || variant==='changed after choice'&&reads===3;
    return {candidates:[{url:'https://x.com/owner/status/1234567890',text:'My test post.',detail:changed?'Uploading':'1 image(s) A plant'}],links:[]};
  };
  await h.end({status:'submitted',url:''});
  for(const ms of [700,900]){
    for(const [fn,delay] of h.timers)if(delay===ms){h.timers.delete(fn);fn();}
    await tick();
  }
  const obs=h.observations().at(-1).page;
  assert.equal(obs.phase,'verify');
  assert.equal(obs.options.some(o=>o.action==='confirm'),true);
  h.answer({action:'confirm',target:1});await tick();
  assert.equal(h.sent.find(x=>x.id===h.id).status,'confirmed');
});

for(const kind of ['post','comment','reply'])
for(const variant of ['same document','new document','pending URL'])test('LinkedIn '+kind+' loading during choice · '+variant,async()=>{
  const h=kind==='post'?await start('linkedin'):await start('linkedin',kind);
  const first=h.step({options:[submit]});
  await tick();
  const ask=h.tabs.sendMessage;
  let pinned=false;
  h.tabs.sendMessage=async(id,message,options)=>{
    if(message.op==='identity'){
      pinned=!!options.documentId;
      if(pinned && variant==='new document')throw new Error('Document gone');
    }
    return ask(id,message,options);
  };
  if(variant==='pending URL')h.tab.pendingUrl=h.home+'other';
  h.tab.status='loading';
  h.tabs.onUpdated.emit(h.tab.id,{status:'loading'},h.tab);
  h.answer({action:'submit',target:7});await tick();
  h.tab.status='complete';
  for(const [fn,n] of h.timers)if(n===220){h.timers.delete(fn);fn();}
  await tick();
  if(variant==='same document'){
    assert.equal((await first).action,'submit');
    assert.equal(pinned,true);
    assert.equal(await h.permit(),true);
  }else assert.equal((await first).action,'stop');
  assert.equal(await h.permit(),false);
});

for(const format of ['image','comment'])test('LinkedIn uncertain '+format+' cannot be resubmitted',async()=>{
  const h=await start('linkedin',format,false,false,'verifyOnly');
  const obs=h.observations().at(-1).page;
  assert.equal(obs.phase,'reconcile');
  assert.equal(obs.options.some(o=>['proceed','type','submit'].includes(o.action)),false);
  assert.equal(await h.permit(),false);
  h.answer({action:'proceed',target:1});await tick();
  assert.equal(h.dispatched(),undefined);
  assert.equal(h.sent.find(m=>m.id===h.id)?.status,'unknown');
});
