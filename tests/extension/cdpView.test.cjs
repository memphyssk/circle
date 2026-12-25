'use strict';
// Exercise the view with synthetic projected events. No Chrome profile or
// network is needed and the CDP attachment logic is tested separately.
const {test,before,after,beforeEach,afterEach}=require('node:test');
const assert=require('node:assert/strict');
const path=require('node:path');
const {chromium}=require('playwright');
const {pathToFileURL}=require('node:url');
const files=process.env.BRIDGE_SOURCE||path.resolve(__dirname,'../../Extension');
const html=pathToFileURL(path.join(files,'cdp.html')).href;
const fixture={
  host:'x.com',version:'0.37.0',status:'live',message:'',
  metrics:{nodes:1543,frames:2,listeners:144,heapMB:48.6,layouts:63},
  dom:{ready:'complete',visible:true,buttons:14,links:51,forms:2,dialogs:0,busy:0,errors:0,focus:'editor',editors:[
    {kind:'contenteditable',focused:true,characters:182,innerCharacters:183,blocks:3,leaves:4,images:1,hidden:1,duplicates:1},
    {kind:'textarea',focused:false,characters:7,innerCharacters:7,blocks:0,leaves:0,images:0,hidden:0,duplicates:0}
  ]},
  events:[
    {kind:'page',level:'normal',label:'Page loaded',detail:'Load event'},
    {kind:'network',level:'normal',label:'GET · HTTP 200',detail:'Fetch · Same origin · 125 ms to headers'},
    {kind:'console',level:'warning',label:'console.warn',detail:'Warning'},
    {kind:'network',level:'normal',label:'POST · HTTP 204',detail:'XHR · Same origin · 164 ms to headers'},
    {kind:'error',level:'error',label:'TypeError',detail:'Uncaught exception'},
    {kind:'network',level:'error',label:'POST · HTTP 429',detail:'XHR · Cross origin · 320 ms to headers'},
    {kind:'network',level:'normal',label:'GET · HTTP 200',detail:'Image · Cross origin · 75 ms to headers'}
  ]
};
let browser,page;
before(async()=>{
  browser=await chromium.launch({executablePath:process.env.CHROMIUM_PATH||undefined,headless:true,
    args:['--disable-gpu','--disable-background-networking']});
});
after(async()=>browser?.close());
beforeEach(async()=>{
  page=await browser.newPage({offline:true,viewport:{width:880,height:740}});
  page.setDefaultTimeout(4000);
  await page.route('**/cdp.js',route=>route.fulfill({contentType:'text/javascript',body:''}));
  await page.goto(html);
  await page.evaluate(s=>{
    window.stops=0;
    window.clears=0;
    window.panel=CircleCDPView.create({
      stop:()=>stops++,clear:()=>{clears++;state.events=[];panel.render(state);}
    });
    const now=Date.now();
    window.state={...s,started:now-120000,expires:now+780000};
    state.events.forEach((e,i)=>e.at=now-8000+i*1100);
    panel.render(state);
  },fixture);
});
afterEach(async()=>page?.close());
test('single tab measurements, latest events, filters, controls and responsive layout',async()=>{
  assert.equal(await page.textContent('#host'),'x.com');
  assert.match(await page.textContent('#countdown'),/^(13:00|12:59) left$/);
  assert.match(await page.textContent('#events li:first-child'),/Image/);
  assert.match(await page.textContent('#editor-status'),/Focused/);
  assert.match(await page.textContent('#measurements'),/182/);
  assert.equal(await page.textContent('#heap'),'48.6');
  if(process.env.CDP_VIEW_SCREENSHOT)await page.screenshot({path:process.env.CDP_VIEW_SCREENSHOT,fullPage:true});
  await page.selectOption('#editor',{index:1});
  assert.match(await page.textContent('#editor-status'),/Unfocused/);
  for(const [kind,count] of Object.entries({network:4,console:1,error:2,page:1,all:7})){
    await page.click('[data-filter='+kind+']');
    assert.equal(await page.locator('#events li').count(),count);
    assert.equal(await page.getAttribute('[data-filter='+kind+']','aria-pressed'),'true');
  }
  for(const width of [320,420,570,741,880,1200]){
    await page.setViewportSize({width,height:720});
    assert.ok(await page.evaluate(()=>document.body.scrollWidth<=innerWidth),'layout overflow at '+width);
  }
  await page.click('#clear');
  assert.equal(await page.evaluate(()=>clears),1);
  assert.equal(await page.locator('#events li').count(),0);
  assert.equal(await page.isVisible('#empty'),true);
  await page.click('#stop');
  assert.equal(await page.evaluate(()=>stops),1);
});
test('copy and file export include projected data only, regardless of filter',async()=>{
  await page.evaluate(()=>{
    state.host=state.message=state.data='private.invalid';
    state.events[0].url=state.metrics.debug=state.dom.editors[0].text='private.invalid';
    Object.defineProperty(navigator,'clipboard',{value:{writeText:async text=>{window.copied=text;}}});
    panel.render(state);
  });
  await page.click('[data-filter=page]');
  await page.click('#copy');
  const copy=await page.evaluate(()=>window.copied);
  assert.doesNotMatch(copy,/private\.invalid/);
  const obj=JSON.parse(copy);
  assert.equal(obj.events.length,7);
  assert.equal(obj.summary.errors,2);
  assert.equal(obj.summary.warnings,1);
  assert.deepEqual(obj.summary.recentIssues,['POST · HTTP 429','TypeError','console.warn']);
  assert.ok(obj.started<obj.captured);
  const [download]=await Promise.all([page.waitForEvent('download'),page.click('#save')]);
  assert.match(download.suggestedFilename(),/^Circle-diagnostics-.*\.json$/);
  const file=JSON.parse(require('node:fs').readFileSync(await download.path(),'utf8'));
  assert.deepEqual({...file,captured:obj.captured},obj);
});
test('repeated events survive refresh, data stays inert, ending disables stop',async()=>{
  await page.evaluate(()=>{
    state.events=Array(300).fill({...state.events[1],label:'<img src=x>'});
    state.host=state.message='<b>example</b>';
    panel.render(state);
    window.row=document.querySelector('#events li');
    panel.render({...state,events:structuredClone(state.events)});
  });
  assert.equal(await page.locator('#events li').count(),300);
  assert.equal(await page.evaluate(()=>document.querySelector('#events li')===row),true);
  assert.equal(await page.locator('#events img,#session b').count(),0);
  assert.equal(await page.evaluate(()=>document.documentElement.scrollHeight<=innerHeight+1),true);
  await page.evaluate(()=>panel.render({...state,status:'ended',dom:null,metrics:null}));
  assert.equal(await page.isDisabled('#stop'),true);
  assert.equal(await page.isEnabled('#copy'),true);
  assert.equal(await page.isVisible('#measurements'),false);
});
