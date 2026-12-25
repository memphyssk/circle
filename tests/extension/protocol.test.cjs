/* Run with Node 20+ using node --test tests/extension/protocol.test.cjs */
const {test} = require('node:test');
const assert = require('node:assert/strict');
const crypto = require('node:crypto');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const source = name => fs.readFileSync(path.join(__dirname,'../../Extension',name),'utf8');
require('../../Extension/protocol.js');
const {origin, profile, activity, validate, route, itemOK} = CircleBridge;
const installation = '7842ead4-7128-4775-8789-72c60405dbdb';
const account = origin + '/in/alex/';
const id = 'a'.repeat(32);
const post = origin + '/feed/update/urn:li:activity:1234567890/';
function example() {
  return {type:'execute', id, installation, account, kind:'comment', url:post,
    targetText:'We went to work.', author:'Jamie', body:'How did it go?', deadline:Date.now()+60000};
}
test('manifest and native allowlist agree', () => {
  const m = JSON.parse(source('manifest.json'));
  const hash = crypto.createHash('sha256').update(Buffer.from(m.key,'base64')).digest('hex');
  const id = Array.from(hash.slice(0,32), x => 'abcdefghijklmnop'[parseInt(x,16)]).join('');
  assert.equal(id,'jjodpeaohgfhmjdmkfeijagdakdegppi');
  assert.equal(m.incognito,'not_allowed');
  assert.deepEqual(m.host_permissions, [origin + '/*', 'https://x.com/*', 'https://www.reddit.com/*']);
  assert.deepEqual(m.content_scripts.flatMap(s=>s.matches),m.host_permissions);
  assert.deepEqual(m.content_scripts[0].matches, [origin + '/*']);
  assert.deepEqual(m.content_scripts[1].matches, ['https://x.com/*']);
  assert.deepEqual(m.content_scripts[1].js, ['protocol.js','feed.js','navigator.js','x.js']);
  assert.equal(m.content_scripts[1].world, 'ISOLATED');
  assert.deepEqual(m.content_scripts[2],{
    matches:['https://www.reddit.com/*'],include_globs:['https://www.reddit.com/search*','https://www.reddit.com/r/*/comments/*'],
    js:['reddit.js'],run_at:'document_idle',world:'ISOLATED'
  });
  assert.deepEqual(m.optional_host_permissions,['<all_urls>']);
  assert.deepEqual(m.permissions.slice().sort(),['activeTab','alarms','debugger','nativeMessaging','storage']);
});
test('canonical identities and activity links reject off-site or ambiguous destinations', () => {
  assert.equal(profile('/in/Alex/?trk=nav'),account);
  assert.equal(activity('urn:li:activity:1234567890'),post);
  assert.equal(activity('/posts/alex_work-activity-1234567890-yyy'),post);
  assert.equal(activity('urn:li:fsd_update:(urn:li:activity:1234567890,abc)'),post);
  assert.equal(activity('/feed/update/urn%3Ali%3Afsd_update%3A(urn%3Ali%3Aactivity%3A1234567890,abc)'),post);
  for (const bad of ['https://www.linkedin.com@not.example/in/alex/', 'https://spoof.invalid/in/alex/',
    'http://www.linkedin.com/in/alex/', 'https://www.linkedin.com.evil/in/alex/', '/in/alex%2Fbob/',
    '/in/alex/recent-activity/', 'https://x@www.linkedin.com/in/alex/', '/in/me/']) assert.equal(profile(bad),null);
  for (const url of [post+'?foo',post+'#bar','urn:li:activity:1234567890',origin+'/messaging/',origin+'/feed/']) {
    assert.equal(route({...example(),url}),null);
  }
});
test('reject stale, unpaired and incomplete approval, never downgrade media', () => {
  const valid = example();
  assert.ok(validate(valid,installation));
  for (const diff of [{id:'123'}, {body:'   '}, {deadline:Date.now()-1}, {installation:'other'},
    {account:'Alex'}, {author:''}, {targetText:''}, {body:'@Alex Want to weigh in?'}, {kind:'like'}]) {
    assert.equal(validate({...valid,...diff},installation),false);
  }
  const pub = {...valid, kind:'post', url:origin+'/feed/',altText:'A drawing.',imageSHA256:'a'.repeat(64)};
  assert.ok(validate(pub,installation));
  for (const diff of [{altText:''}, {imageSHA256:''}, {body:'https://example.org'}, {audience:'AnyoneElse'}]) {
    assert.equal(validate({...pub,...diff},installation),false);
  }
});
test('a recommended member is separate from the reply destination and always matches one approved inline mention',()=>{
  const text=name=>'Ask (@'+name+'), who measured the queue saturation point.';
  const li={...example(),profile:origin+'/in/jamie/',approved:Date.now()-1,agentic:true,judgment:true,
    referral:{name:'Pat Quinn',profile:origin+'/in/pat/'},body:text('Pat Quinn')};
  const nested={...li,kind:'reply',commentURL:post+'?commentUrn='+encodeURIComponent('urn:li:comment:(activity:1234567890,123)')};
  const x={...li,account:'https://x.com/alex',url:'https://x.com/jamie/status/123456',profile:'https://x.com/jamie',
    referral:{name:'pat_q',profile:'https://x.com/pat_q'},body:text('pat_q')};
  for (const [site,cmd] of [[CircleBridge,li],[CircleBridge,nested],[CircleX,x]]) {
    const {name,profile}=cmd.referral;
    assert.equal(site.validate(cmd,installation),true);
    for(const diff of [
      {referral:null},{referral:[cmd.referral]},{referral:{name,profile,other:'Extra'}},
      {referral:{name,profile:cmd.account}},{referral:{name,profile:cmd.profile}},{referral:{name,profile:profile+'?other'}},
      {referral:{name:'Other',profile}},{referral:undefined},{body:'Ask '+name},{body:text(name+'x')},
      {body:cmd.body+' @other'},{body:cmd.body+' ＠other'},{body:'name@'+name},{body:'@'+name+' @'+name},
      {agentic:undefined},{judgment:false},{approved:undefined},{author:cmd.account},{profile:undefined},
      {kind:'post'},{kind:'message'},{thread:true},{mentionURL:profile,mentionName:name},{mentions:[]},
      {publish:{}},{imageSHA256:'a'.repeat(64)},{altText:'A picture.'},
      {type:'read',kind:undefined,agentic:undefined,source:'profile',url:cmd.profile,limit:10,since:0}
    ]) assert.equal(site.validate({...cmd,...diff},installation),false,JSON.stringify(diff));
  }
  assert.equal(validate({...li,commentURL:nested.commentURL},installation),false);
  assert.equal(CircleX.validate({...x,referral:{...x.referral,profile:'https://x.com/wrong'}},installation),false);
  assert.equal(CircleX.validate({...x,body:text('Pat_Q'),referral:{...x.referral,name:'Pat_Q'}},installation),false);
  assert.equal(CircleX.validate({...x,body:'@pat_q '+'z'.repeat(273)},installation),true);
  assert.equal(CircleX.validate({...x,body:'@pat_q '+'z'.repeat(274)},installation),false);
  assert.equal(CircleX.validate({...x,body:x.body+' https://example.com'},installation),false);
});
test('read targets are constrained by purpose and account', () => {
  const read = {...example(),type:'read',limit:50,since:0};
  for (const [source,url] of [['feed',origin+'/feed/'],['notifications',origin+'/notifications/'],
    ['own',account+'recent-activity/all/'],['profile',origin+'/in/jamie/']]) {
    assert.equal(validate({...read,source,url},installation),true);
  }
  assert.equal(validate({...read,source:'own',url:origin+'/in/bob/recent-activity/all/'},installation),false);
  assert.equal(itemOK({id:'i', url:'https://other.invalid/',author:'Jamie',profile:'',
    kind:'post',date:'',text:'Hi'}) || false,false);
});

async function worker() {
  // Mock only Chrome APIs. The worker and protocol execute unchanged.
  const local = {installation,keepOpen:{linkedin:false,x:false}}, output = [], navigated = [];
  const page = {id:1,windowId:3,url:origin+'/feed/',status:'complete',incognito:false,active:true};
  const session = {'circle.window':3,'circle.tab.linkedin':{id:page.id,windowId:3,target:page.url}};
  const storage = data => ({
    get:async k=>Object.fromEntries((k===null?Object.keys(data):[].concat(k)).map(key=>[key,structuredClone(data[key])])),
    set:async v=>Object.assign(data,structuredClone(v)),
    remove:async k=>{for(const key of [].concat(k))delete data[key];}, setAccessLevel:async()=>{}
  });
  const listener = {addListener(){}};
  const port = {onMessage:listener, onDisconnect:listener,postMessage:x=>output.push(x)};
  const chrome = {runtime:{connectNative:()=>port,getManifest:()=>({version:'1'}),
      onStartup:listener,onMessage:listener,onInstalled:listener},
    storage:{local:storage(local),session:storage(session)},
    windows:{getAll:async()=>[{id:page.windowId,type:'normal',incognito:false}]},
    tabs:{onActivated:listener,onUpdated:listener,query:async({windowId})=>windowId===3?[{...page}]:[],
      get:async id=>{assert.equal(id,page.id);return {...page};},
      sendMessage:async()=>({account}),
      update:async (id,desc)=>{assert.equal(id,page.id);navigated.push(desc.url);throw Error('Synthetic interrupted page');}},
    alarms:{create(){},onAlarm:listener}};
  const ctx=vm.createContext({chrome,atob,crypto,URL,TextEncoder,importScripts:()=>{},
    setTimeout:(fn,n)=>setTimeout(fn,n).unref(),clearTimeout});
  vm.runInContext(source('protocol.js'),ctx);
  vm.runInContext(source('navigator-worker.js'),ctx);
  vm.runInContext(source('worker.js'),ctx);
  await new Promise(resolve=>setImmediate(resolve));
  await ctx.receive({type:'welcome'},port);
  await new Promise(resolve=>setImmediate(resolve));
  return {navigated,local,output,send:cmd=>ctx.receive(cmd,port),media:()=>vm.runInContext('attachment',ctx)};
}
test('worker spends an approval before dispatch, repeated IDs cannot navigate a second time',async()=>{
  const w = await worker();
  const cmd = example();
  await w.send(cmd);
  assert.equal(w.local.used[id],cmd.deadline);
  await w.send(cmd);
  assert.deepEqual(w.navigated,[post]);
  assert.match(w.output.filter(x=>x.type==='result').at(-1).reason,/spent/);
});
test('media refuses bad sequence, changed account, expiry and incomplete transfer',async()=>{
  const w=await worker();
  const frame={...example(),type:'attachment',chunk:'YWJj',index:0,count:3};
  await w.send(frame); assert.equal(w.media().bytes,3);
  await w.send({...frame,index:2}); assert.equal(w.media(),null);
  await w.send(frame); await w.send({...frame,index:1,account:origin+'/in/bob/'});
  assert.equal(w.media(),null);
  await w.send({...frame,deadline:0}); assert.equal(w.media(),null);
  await w.send(frame);
  await w.send({...example(),kind:'post',url:origin+'/feed/',altText:'A bicycle.',imageSHA256:'b'.repeat(64)});
  assert.equal(w.navigated.length,0);
  assert.match(w.output.filter(x=>x.type==='result').at(-1).reason,/incomplete/);
});

test('LinkedIn evidence accepts a numeric second degree only on public posts',()=>{
  const item={id:'abc',author:'Jamie',profile:origin+'/in/jamie/',url:post,
    kind:'post',date:'',public:true,text:'Release notes',degree:2};
  assert.ok(itemOK(item));
  for(const diff of [{degree:1},{degree:'2'},{degree:3},{kind:'comment'},{kind:'own'},
    {kind:'notification'},{kind:'reshare'},{public:false},{public:undefined}]){
    assert.equal(itemOK({...item,...diff}),false,JSON.stringify(diff));
  }
});
test('a LinkedIn comment cannot use the X thread flag',()=>{
  assert.equal(validate({...example(),thread:true},installation),false);
});

// Minimal container fixtures exercise the bridge's signature and digest checks.
// Browser playback and rendering are separate integration tests.
const digest = bytes => crypto.createHash('sha256').update(bytes).digest('hex');
const pngHeader = suffix => Buffer.concat([
  Buffer.from('89504e470d0a1a0a0000000d494844520000040000000400','hex'), Buffer.from(suffix)
]);
const samples = {
  gallery:[pngHeader('slide-one'),pngHeader('slide-two')],
  document:[Buffer.from('%PDF-1.7\n1 0 obj\n<< >>\nendobj\n%%EOF\n')],
  video:[Buffer.from('000000106674797069736f6d00000001000000086d6f6f76000000086d646174','hex')],
  poll:[]
};
function publication(kind,x=false,assets=samples[kind]) {
  const ext={document:'pdf',gallery:'png',video:'mp4'}[kind];
  const publish={Kind:kind,Title:'Launch checklist',FormatRev:4,
    Assets:assets.map((data,i)=>({Name:'file-'+i+'.'+ext,Hash:digest(data),Size:data.length,Alt:'Panel '+i}))};
  if(kind==='poll') Object.assign(publish,{Question:'Which test would you run first?',Options:['Regression','Smoke']});
  return {type:'execute',kind:'post',url:x?'https://x.com/home':origin+'/feed/',
    account:x?'https://x.com/owner':account,installation,id,approved:Date.now()-1000,deadline:Date.now()+90000,
    audience:x?'default':'public',body:'We are ready. Which test would you run first?',
    altText:'Launch checklist',imageSHA256:digest(Buffer.concat(assets)),publish};
}
const encoded=bytes=>bytes.toString('base64');
const withPublish=(cmd,patch)=>({...cmd,publish:{...cmd.publish,...patch}});

test('approved publication kinds and metadata are specific to the destination and revision',()=>{
  for(const x of [false,true]){
    const api=x?CircleX:CircleBridge;
    for(const kind of Object.keys(samples)){
      const cmd=publication(kind,x);
      const supported=kind==='poll'||kind==='video'||(x?kind==='gallery':kind==='document');
      assert.equal(CircleFiles.check(cmd,x),supported,kind);
      assert.equal(api.validate(cmd,installation),supported,kind);
      if(!supported)continue;
      for(const diff of [{publish:null},{publish:{}},{kind:'comment'},{type:'read'},{deadline:0},
        {deadline:undefined},{deadline:Date.now()-1},{approved:0},{approved:Date.now()+100000},
        {approved:undefined},{mentionURL:origin+'/in/demo/'},{mentionName:'Lee'},{imageSHA256:'bad'}]){
        assert.equal(CircleFiles.check({...cmd,...diff},x),false);
        assert.equal(api.validate({...cmd,...diff},installation),false);
      }
      for(const patch of [{Kind:'unknown'},{FormatRev:0},{FormatRev:2.5},{FormatRev:'1'}]){
        assert.equal(api.validate(withPublish(cmd,patch),installation),false);
      }
    }
  }
});

test('poll questions and unique choices are validated with no attachment permitted',async()=>{
  const cmd=publication('poll',true);
  for(const media of [undefined,null,[]]) assert.deepEqual(await CircleFiles.decode(cmd,media),[]);
  for(const media of ['',{},['YWJj']]) await assert.rejects(CircleFiles.decode(cmd,media));
  const malformed=[{Question:''},{Question:'q'.repeat(141)},{Question:'Other question?'},
    {Options:null},{Options:['Yes']},{Options:['Yes','yes']},{Options:['Yes',' No']},
    {Options:['OK','\n']},{Options:['OK','X'.repeat(26)]},{Options:['1','2','3','4','5']},
    {Assets:publication('gallery',true).publish.Assets}];
  for(const patch of malformed){
    const bad=withPublish(cmd,patch);
    assert.equal(CircleX.validate(bad,installation),false);
    await assert.rejects(CircleFiles.decode(bad,[]));
  }
  assert.equal(CircleBridge.validate({...publication('poll'),imageSHA256:digest('a')},installation),false);
  assert.ok(CircleBridge.validate(withPublish(publication('poll'),{Assets:null,Options:['1','2','3','4']}),installation));
});

test('asset count, size, filename, alt text and raw-data restrictions apply before dispatch',()=>{
  const gallery=publication('gallery',true), doc=publication('document');
  const [a,b]=gallery.publish.Assets,[d]=doc.publish.Assets;
  const galleryOK=Assets=>CircleX.validate(withPublish(gallery,{Assets}),installation);
  const docOK=Assets=>CircleBridge.validate(withPublish(doc,{Assets}),installation);
  for(const value of [null,[],[a],[a,b,a,b,a],[d,b]])assert.equal(galleryOK(value),false);
  for(const patch of [{Name:'../slide.png'},{Name:'wrong.pdf'},{Name:''},{Alt:' '},{Alt:'x'.repeat(301)},
    {Size:11},{Size:12.1},{Size:5242881},{Hash:'z'.repeat(64)},{Data:'embedded'}]){
    assert.equal(galleryOK([{...a,...patch},b]),false,JSON.stringify(patch));
  }
  assert.ok(galleryOK([{...a,Size:5242880},b]));
  assert.equal(galleryOK([a,b,a].map(x=>({...x,Size:4194305}))),false);
  assert.ok(docOK([{...d,Size:12582912}]));
  for(const value of [[],[d,d],[{...d,Size:12582913}]])assert.equal(docOK(value),false);
  for(const patch of [{Title:''},{Title:'a'.repeat(141)},{Question:'Q'},{Options:['Mixed']}])
    assert.equal(validate(withPublish(doc,patch),installation),false);
});

test('decoder binds ordered raw bytes, file boundaries, digest and MIME to approved assets',async()=>{
  for(const [kind,x,mime] of [['gallery',true,'image/png'],['video',true,'video/mp4'],
    ['video',false,'video/mp4'],['document',false,'application/pdf']]){
    const cmd=publication(kind,x), parts=samples[kind], bytes=Buffer.concat(parts);
    // Break frames independently of file boundaries and base64 padding.
    const media=[bytes.subarray(0,7),bytes.subarray(7,19),bytes.subarray(19)].map(encoded);
    const files=await CircleFiles.decode(cmd,media);
    assert.equal(files.length,parts.length);
    for(const [i,f] of files.entries()){
      assert.equal(f.type,mime);
      assert.equal(f.name,cmd.publish.Assets[i].Name);
      assert.deepEqual(Buffer.from(await f.arrayBuffer()),parts[i]);
    }
    const tampered=Buffer.from(bytes);tampered[12]^=1;
    await assert.rejects(CircleFiles.decode(cmd,[encoded(tampered)]));
    const assetChanged=structuredClone(cmd);
    assetChanged.publish.Assets[0].Hash=digest('changed');
    for(const change of [assetChanged,{...cmd,imageSHA256:digest(media.join(''))},{...cmd,deadline:Date.now()-1},
      {...cmd,deadline:undefined},{...cmd,approved:Date.now()+60000}]){
      await assert.rejects(CircleFiles.decode(change,media));
    }
    for(const malformed of [null,[],[''],['!!!!'],[7],Array(65).fill('AAAA'),['A'.repeat(524292)],
      media.slice(1),[...media,'YQ=='],[...media].reverse()])await assert.rejects(CircleFiles.decode(cmd,malformed));
  }
  const gallery=publication('gallery',true);
  gallery.publish.Assets.reverse();
  await assert.rejects(CircleFiles.decode(gallery,samples.gallery.map(encoded)));
});

test('correct hashes alone do not validate the wrong container, PNG dimensions or incomplete files',async()=>{
  for(const [kind,offset] of [['gallery',0],['gallery',18],['gallery',22],['document',0],['document',-2],
    ['video',4],['video',20],['video',28]]){
    const parts=samples[kind].map(b=>Buffer.from(b));
    parts[0][offset<0?parts[0].length+offset:offset]^=1;
    const cmd=publication(kind,kind==='gallery',parts);
    await assert.rejects(CircleFiles.decode(cmd,parts.map(encoded)),/approved package/,kind+' offset '+offset);
  }
});

test('worker streams up to twelve MiB, rejects one byte over and drops the buffered package',async()=>{
  const w=await worker();
  const chunk=Buffer.alloc(384*1024,0x61).toString('base64');
  const frame={...example(),type:'attachment',count:33,chunk};
  for(let index=0;index<32;index++)await w.send({...frame,index});
  assert.equal(w.media().bytes,12*1024*1024);
  assert.equal(w.media().parts.length,32);
  await w.send({...frame,index:32,chunk:'YQ=='});
  assert.equal(w.media(),null);
  assert.deepEqual(w.navigated,[]);
});

test('legacy single-image dispatch retains its eight MiB ceiling',async()=>{
  const w=await worker();
  const cmd={...example(),kind:'post',url:origin+'/feed/',imageSHA256:digest('legacy'),altText:'Test photo'};
  const chunk=Buffer.alloc(384*1024,0x61).toString('base64');
  for(let index=0;index<22;index++)await w.send({...cmd,type:'attachment',index,count:22,chunk});
  assert.ok(w.media().bytes>8*1024*1024);
  await w.send(cmd);
  assert.equal(w.media(),null);
  assert.deepEqual(w.navigated,[]);
  assert.equal(w.local.used,undefined);
  assert.match(w.output.filter(x=>x.type==='result').at(-1).reason,/size/i);
});

test('owner profile read uses the canonical paired account exclusively',()=>{
  const read={type:'read',source:'owner',id,installation,account,url:account,since:0,limit:1,deadline:Date.now()+60000};
  assert.ok(validate(read,installation));
  assert.equal(route(read),account);
  for(const diff of [{url:origin+'/in/other/'},{url:account+'?foo'},{url:account+'recent-activity/posts/'},
    {url:account.slice(0,-1)},{kind:'post'},{body:'Hello'}, {profile:origin+'/in/other/'}]){
    assert.equal(validate({...read,...diff},installation),false,JSON.stringify(diff));
  }
  const row={kind:'owner',id:'owner:'+account,url:account,profile:account,author:'Alex',public:false,date:'',text:'Name: Alex\nHeadline: Research'};
  assert.equal(itemOK(row,read),true);
  assert.equal(itemOK(row,{...read,source:'feed'}),false);
  for(const diff of [{profile:origin+'/in/other/'},{url:post},{author:'Other'},{public:true},{degree:2},{id:'x:cross'},{kind:'profile'},{text:'Wrong'}]){
    assert.equal(itemOK({...row,...diff},read),false,JSON.stringify(diff));
  }
});

test('adaptive feed reads constrain each lane and history to the paired site',()=>{
  const xpost='https://x.com/robin/status/1234567';
  const base={type:'read',source:'feed',id,installation,since:0,limit:500,deadline:Date.now()+60000};
  for (const [api,cmd,other,wrong] of [
    [CircleBridge,{...base,account,url:origin+'/feed/',feed:{deep:true,known:[post],lane:'recent'}},xpost,'following'],
    [CircleX,{...base,account:'https://x.com/alex',url:'https://x.com/home',feed:{deep:false,known:[xpost],lane:'forYou'}},post,'relevant']
  ]){
    assert.ok(api.validate(cmd,installation));
    for (const patch of [{deep:1},{known:[other]},{known:null},{known:[null]},{known:new Array(4001).fill(cmd.feed.known[0])},{lane:wrong}])
      assert.equal(api.validate({...cmd,feed:{...cmd.feed,...patch}},installation),false);
    assert.equal(api.validate({...cmd,source:'notifications',url:api.origin+'/notifications'+(api===CircleX?'':'/')},installation),false);
  }
  assert.equal(validate({...example(),feed:{deep:true,known:[],lane:'home'}},installation),false);
});

test('read paths can be unfamiliar and searchable, without changing service or issuing an action',()=>{
  for(const p of ['/','/new-section/community/items/474','/Maya/with_replies',
      '/search?q=from%3Amaya%20filter%3Areplies&f=live','/in/l%C3%A9o/recent-activity/comments/',
      '/search/results/content/?keywords=solar+power','/collections/timeline?view=detail&sort=recent']){
    assert.equal(CircleReadPath(p),true,p);
  }
  for(const p of [undefined,42,{},'javascript:alert(1)','https://x.com/other','//evil.invalid',
      '/%2fother','/a/../login','/%6cogout','/i/api/follow','/%25%32%66','/login?ref=home',
      '/open?redirec%74_uri=https://evil.invalid','/account','/in/owner/edit/contact-info/',
      '/i/chat','/compose/post','/api/submit','/path#hidden','/search?q=%00text','/search?token=redacted',
      '/search?q=a b','/search?q=%','/x\\redirect','/a?path=%5C','/'+ 'a'.repeat(500)]) {
    assert.equal(CircleReadPath(p),false,String(p));
  }
});
