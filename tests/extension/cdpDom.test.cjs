'use strict';
// Exercise the serialized probe through CDP, in an isolated world on an
// offline fixture. No Chrome profile, extension permissions or live website.
const {test,before,beforeEach,afterEach,after}=require('node:test');
const assert=require('node:assert/strict');
const path=require('node:path');
const {chromium}=require('playwright');
require(path.join(process.env.BRIDGE_SOURCE || path.resolve(__dirname,'../../Extension'),'cdp-dom.js'));
const expression='('+globalThis.CircleDOMProbe.toString()+')()';
let browser,context,page,session,contextId;

before(async()=>{
  browser=await chromium.launch({executablePath:process.env.CHROMIUM_PATH||undefined,headless:true,
    args:['--disable-gpu','--disable-background-networking']});
});
after(async()=>await browser?.close());
beforeEach(async()=>{
  context=await browser.newContext({offline:true,serviceWorkers:'block'});
  page=await context.newPage();
  session=await context.newCDPSession(page);
  const {frameTree}=await session.send('Page.getFrameTree');
  const world=await session.send('Page.createIsolatedWorld',{frameId:frameTree.frame.id,worldName:'Circle test'});
  contextId=world.executionContextId;
});
afterEach(async()=>await context.close());
async function inspect(){
  const {result,exceptionDetails}=await session.send('Runtime.evaluate',{contextId,expression,returnByValue:true});
  assert.equal(exceptionDetails,undefined,exceptionDetails?.exception?.description);
  return result.value;
}

test('probe returns fixed counts and categories without page data or mutation',async()=>{
  await page.setContent('<title>PRIVATE APP</title><form><input type=password name=matches value="PRIVATE"><button>PRIVATE</button></form>'+
    '<a href="https://example.test/PRIVATE">PRIVATE</a><div role="button"></div><div role="alert" aria-busy="true">PRIVATE</div>'+
    '<div role="dialog"><textarea id="PRIVATE">hello PRIVATE</textarea></div>');
  await page.locator('textarea').focus();
  await page.evaluate(()=>{
    window.changes=[];
    new MutationObserver(list=>changes.push(list.length)).observe(document,{subtree:true,attributes:true,childList:true,characterData:true});
    for(const event of ['click','input','change','focus','blur','submit','scroll']) document.addEventListener(event,()=>changes.push(event),true);
    // Page scripts must not be able to replace the probe in its isolated world.
    window.CircleDOMProbe=()=>({bad:true});
    window.getComputedStyle=()=>{throw Error('replaced by page')};
  });
  const result=await inspect();
  assert.deepEqual(result,{ready:'complete',visible:true,buttons:2,links:1,forms:1,dialogs:1,busy:1,errors:1,focus:'editor',
    editors:[{kind:'textarea',focused:true,characters:13,innerCharacters:13,blocks:0,leaves:0,images:0,hidden:0,duplicates:0}]});
  assert.deepEqual(await page.evaluate(()=>changes),[]);
  assert.equal(await page.evaluate(()=>document.activeElement.id),'PRIVATE');
});

test('X style editor counts decorated emoji once and distinguishes hidden extra text',async()=>{
  await page.setContent('<div contenteditable="true" role="textbox" data-testid="tweetTextarea_0">'+
    '<div data-block="true"><span data-text="true">hello </span><span data-text="true">🤓</span><img aria-hidden="true" alt="🤓"></div>'+
    '<div data-block="true"><br></div><div data-block="true"><span data-text="true">hello </span></div>'+
    '<div style="opacity:0">HIDDEN CLONE</div><div style="position:absolute;clip:rect(0,0,0,0)">Send reply</div></div>');
  const s=await inspect();
  const raw=await page.locator('[contenteditable]').innerText();
  assert.deepEqual(s.editors,[{kind:'contenteditable',focused:false,characters:'hello 🤓\n\nhello '.length,
    innerCharacters:raw.length,blocks:3,leaves:3,images:1,hidden:2,duplicates:2}]);
  assert.ok(raw.length>s.editors[0].characters);
});

test('LinkedIn style paragraphs, inline links, image alt, BR and edits outside marked leaves',async()=>{
  await page.setContent('<section class="artdeco-card"><div class="ql-editor" contenteditable><p><a href="/detail">FIRST</a> <img alt="🌱"></p>'+
    '<p>second<br>line</p><p><br></p><span>more</span></div></section>');
  const s=await inspect();
  assert.equal(s.editors[0].characters,'FIRST 🌱\nsecond\nline\n\nmore'.length);
  assert.equal(s.editors[0].innerCharacters,(await page.locator('.ql-editor').innerText()).length);
  assert.equal(s.editors[0].blocks,3);
  assert.equal(s.editors[0].images,1);
});

test('sensitive and hidden fields are omitted even when focused',async()=>{
  await page.setContent('<input type=password value="PRIVATE"><input role="textbox" aria-multiline="true" value="PRIVATE">'+
    '<textarea id="ccCvc">PRIVATE</textarea><textarea autocomplete="cc-number">PRIVATE</textarea><textarea name="pin">PRIVATE</textarea>'+
    '<div id="account"><textarea>PRIVATE</textarea></div><label>Credit card<textarea>PRIVATE</textarea></label>'+
    '<div aria-label="one time password" contenteditable="true">PRIVATE</div>'+
    '<div role="textbox" aria-multiline="true" aria-labelledby="n">PRIVATE</div><label id="n">Security code</label>'+
    '<textarea inputmode="numeric">PRIVATE</textarea><textarea>1234 5678 9012 3456</textarea>'+
    '<textarea hidden>PRIVATE</textarea><div style="opacity:0"><textarea>PRIVATE</textarea></div>'+
    '<textarea style="-webkit-text-security:disc">PRIVATE</textarea><textarea readonly>PRIVATE</textarea>'+
    '<div contenteditable><input type=password value="PRIVATE"></div><div contenteditable="false">PRIVATE</div>');
  await page.locator('[name=pin]').focus();
  assert.deepEqual((await inspect()).editors,[]);
  await page.locator('input[type=password]').first().focus();
  const s=await inspect();
  assert.equal(s.focus,'field');
  assert.deepEqual(s.editors,[]);
});
test('probe bounds draft size, DOM depth and editor count, preferring the active editor',async()=>{
  await page.setContent('<textarea>'+'A'.repeat(33000)+'</textarea><div contenteditable>'+'<span>'.repeat(58)+'x'+'</span>'.repeat(58)+'</div>'+
    '<div contenteditable>'+'<i>x</i>'.repeat(260)+'</div><textarea>abc</textarea>'.repeat(14)+
    '<div id="last" tabindex="0" role="textbox" aria-multiline="true">focus</div>');
  await page.locator('#last').focus();
  const s=await inspect();
  assert.equal(s.editors.length,6);
  assert.equal(s.editors[0].kind,'textbox');
  assert.equal(s.editors[0].focused,true);
  assert.deepEqual(s.editors.map(x=>x.characters),[5,3,3,3,3,3]);
});
test('focus outside the editor reports only a fixed category',async()=>{
  await page.setContent('<a href="#">link</a><button>OK</button><input value="PRIVATE"><div tabindex=0>third</div>');
  assert.equal((await inspect()).focus,'none');
  for(const [selector,kind] of [['a','link'],['button','button'],['input','field'],['div','other']]){
    await page.locator(selector).focus();
    assert.equal((await inspect()).focus,kind);
  }
});

test('probe omits clipped inline labels and hidden clones while counting real repetitions',async()=>{
  await page.setContent('<div contenteditable>Hi Hi<span style="clip-path:inset(50%)">Send</span>'+
    '<div style="content-visibility:hidden">Hi</div></div>');
  const {editors:[e]}=await inspect();
  assert.equal(e.characters,5);
  assert.equal(e.hidden,2);
});
