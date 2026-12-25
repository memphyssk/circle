// Offline popup tests. No real Chrome profile, external pages, native host or sends.
'use strict';
const {test, before, after, beforeEach, afterEach} = require('node:test');
const assert = require('node:assert/strict');
const {pathToFileURL} = require('node:url');
const path = require('node:path');
const {chromium} = require('playwright');
const popup = pathToFileURL(path.resolve(__dirname, '../../Extension/popup.html')).href;
let browser, page;

before(async () => {
  browser = await chromium.launch({executablePath:process.env.CHROMIUM_PATH || undefined,
    headless:true, args:['--disable-gpu','--disable-background-networking']});
});
after(async () => { await browser?.close(); });
beforeEach(async () => {
  page = await browser.newPage({offline:true, viewport:{width:364, height:600}});
  page.setDefaultTimeout(4000);
  await page.addInitScript(() => {
    window.requests = [];
    window.reply = {
      connected:false, busy:false,
      linkedin:{state:'ready', account:'https://www.linkedin.com/in/example/', keep:true},
      x:{state:'missing', account:'', keep:false}
    };
    window.chrome ??= {};
    chrome.runtime = {sendMessage:async request => {
      requests.push(request);
      if (request.action === 'keep') reply[request.site].keep = request.enabled;
      return reply;
    }};
  });
  await page.goto(popup);
  await page.waitForSelector('#mac[data-state="offline"]');
});
afterEach(async () => { await page.close(); });

test('popup distinguishes Mac connectivity, profile detection and pairing', async () => {
  assert.equal(await page.isDisabled('#vision'), true);
  assert.equal(await page.textContent('#mac'), 'Mac app disconnected');
  assert.equal(await page.textContent('#linkedin .state'), 'Profile detected');
  assert.equal(await page.textContent('#linkedin .detail'), 'linkedin.com/in/example');
  assert.equal(await page.textContent('#x .open'), 'Open tab');
  assert.match(await page.textContent('footer'), /Circle → Settings → Accounts/);
  await page.evaluate(() => {
    reply.connected = true;
    reply.busy = true;
    reply.linkedin.account = 'https://www.linkedin.com/in/' + 'a'.repeat(160) + '/';
    reply.x = {state:'ready', account:'https://x.com/test_user', keep:true};
  });
  await page.click('#refresh');
  assert.equal(await page.textContent('#mac'), 'Connected to Mac app');
  assert.equal(await page.textContent('#x .detail'), '@test_user');
  assert.equal(await page.isDisabled('#linkedin .open'), true);
  assert.equal(await page.isDisabled('#x .open'), true);
  assert.equal(await page.evaluate(() => document.body.scrollWidth), 364);
  assert.ok(await page.evaluate(() => document.body.scrollHeight < 600));
});

async function mockVision(options={}) {
  await page.addInitScript(settings => {
    window.chrome ??= {};
    window.granted = settings.granted || false;
    window.saved = {visionEnabled:settings.enabled || false};
    window.calls = [];
    chrome.permissions = {
      contains:async () => granted,
      request:async spec => {
        calls.push(['request',spec,navigator.userActivation.isActive]);
        if (settings.deny) return false;
        return granted = true;
      },
      remove:async spec => {
        calls.push(['remove',spec]);
        if (settings.rejectRemoval) return false;
        granted = false;
        return true;
      }
    };
    chrome.storage = {local:{
      get:async () => saved,
      set:async changes => {
        if (settings.failStorage && changes.visionEnabled) throw Error('unavailable');
        calls.push(['set',changes]);
        Object.assign(saved,changes);
      }
    }};
  },options);
  await page.reload();
  await page.waitForSelector('#vision:enabled');
  await page.waitForSelector('#mac[data-state="offline"]');
}

test('screenshots require explicit authorization, storage opt-in and an active permission', async () => {
  await mockVision();
  assert.equal(await page.isChecked('#vision'), false);
  assert.match(await page.textContent('#vision-hint'), /all sites.*LinkedIn and X tabs to OpenAI/);
  assert.equal(await page.evaluate(() => document.body.scrollWidth), 364);
  assert.ok(await page.evaluate(() => document.body.scrollHeight < 600));
  assert.deepEqual(await page.evaluate(() => calls), []);
  await page.click('#vision');
  await page.waitForSelector('#vision:enabled:checked');
  const all = {origins:['<all_urls>']};
  assert.deepEqual(await page.evaluate(() => calls), [['request',all,true],['set',{visionEnabled:true}]]);
  await page.click('#refresh');
  assert.equal(await page.isChecked('#vision'), true);
  await page.click('#vision');
  await page.waitForSelector('#vision:enabled:not(:checked)');
  assert.deepEqual(await page.evaluate(() => calls.slice(2)), [['set',{visionEnabled:false}],['remove',all]]);
  assert.equal(await page.evaluate(() => saved.visionEnabled || granted), false);
  assert.deepEqual(await page.evaluate(() => requests.filter(r => r.action !== 'status')), []);
});

test('denying the screenshot prompt leaves text navigation available', async () => {
  await mockVision({deny:true});
  await page.click('#vision');
  await page.waitForSelector('#vision:enabled:not(:checked)');
  assert.equal(await page.evaluate(() => saved.visionEnabled || granted), false);
  assert.match(await page.textContent('#vision-status'), /Images are off/);
  await page.click('#x .check');
  assert.equal(await page.evaluate(() => requests.at(-1).action), 'check');
});

test('a permission grant by itself never enables screenshots and can be removed', async () => {
  await mockVision({granted:true});
  assert.equal(await page.isChecked('#vision'),false);
  await page.click('#remove-vision');
  assert.equal(await page.evaluate(() => saved.visionEnabled || granted),false);
  assert.equal(await page.isVisible('#remove-vision'),false);
});

test('a revoked permission clears the previous opt-in without requesting new access', async () => {
  await mockVision({enabled:true});
  assert.equal(await page.isChecked('#vision'),false);
  assert.deepEqual(await page.evaluate(() => calls),[['set',{visionEnabled:false}]]);
});

test('failed permission removal disables capture and keeps the remaining grant visible', async () => {
  await mockVision({granted:true,enabled:true,rejectRemoval:true});
  assert.equal(await page.isChecked('#vision'),true);
  await page.click('#vision');
  await page.waitForSelector('#remove-vision');
  assert.equal(await page.evaluate(() => saved.visionEnabled),false);
  assert.equal(await page.evaluate(() => granted),true);
  assert.match(await page.textContent('#vision-status'),/still allows/);
});

test('a failed storage write releases the unused permission', async () => {
  await mockVision({failStorage:true});
  await page.click('#vision');
  await page.waitForSelector('#vision:enabled:not(:checked)');
  assert.equal(await page.evaluate(() => saved.visionEnabled || granted),false);
  assert.deepEqual(await page.evaluate(() => calls.at(-1)),['remove',{origins:['<all_urls>']}]);
});

test('popup sends only site-specific tab operations and never asks to pair or execute', async () => {
  await page.click('#linkedin input');
  assert.equal(await page.isChecked('#linkedin input'), false);
  await page.click('#x input');
  assert.equal(await page.isChecked('#x input'), true);
  await page.click('#linkedin .check');
  await page.click('#x .open');
  assert.deepEqual(await page.evaluate(() => requests.filter(r => r.action !== 'status')), [
    {op:'circleTabs', action:'keep', site:'linkedin', enabled:false},
    {op:'circleTabs', action:'keep', site:'x', enabled:true},
    {op:'circleTabs', action:'check', site:'linkedin'},
    {op:'circleTabs', action:'open', site:'x'}
  ]);
});

test('popup clears stale profile information after a worker error and can retry', async () => {
  await page.evaluate(() => {
    window.saved = reply;
    window.reply = {error:'<b>Try again</b>'};
  });
  await page.click('#refresh');
  assert.equal(await page.textContent('#notice'), '<b>Try again</b>');
  assert.equal(await page.locator('#notice b').count(), 0);
  assert.doesNotMatch(await page.textContent('#linkedin .detail'), /example/);
  assert.equal(await page.isDisabled('#x input'), true);
  await page.evaluate(() => { window.reply = saved; });
  for (const state of ['loading', 'sleeping', 'unavailable', 'unidentified', 'signedOut', 'conflict', 'discovering', 'noAccess', 'noScript']) {
    await page.evaluate(value => { reply.linkedin.state = value; }, state);
    await page.click('#refresh');
    assert.equal(await page.getAttribute('#linkedin .state', 'data-state'), state);
    assert.doesNotMatch(await page.textContent('#linkedin .detail'), /example/);
    assert.doesNotMatch(await page.textContent('#linkedin'), /Page unreadable|Page visible|View Profile|Reload the feed|Unknown/);
    assert.equal(await page.isDisabled('#linkedin .open'), state === 'noAccess');
  }
});

test('Debug this tab binds the popup selection without forwarding a page path or arguments',async()=>{
  await page.addInitScript(()=>{
    window.chrome??={};
    chrome.tabs={query:async()=>[{id:123,windowId:4,url:'https://demo.invalid/path?secret=private#hidden',active:true}]};
  });
  await page.reload();
  await page.waitForSelector('#mac[data-state="offline"]');
  await page.evaluate(()=>{window.close=()=>{window.closedByCircle=true};});
  await page.click('#debug-tab');
  const msg=await page.evaluate(()=>requests.find(x=>x.op==='debugThisTab'));
  assert.deepEqual(msg,{op:'debugThisTab',tabId:123,windowId:4,origin:'https://demo.invalid'});
});

test('first grant survives a popup closing by using a persistent extension page', async()=>{
  await mockVision();
  await page.evaluate(()=>{
    chrome.tabs={create:async ({url})=>window.created=url};
    chrome.runtime.getURL=path=>path;
  });
  await page.click('#vision');
  assert.equal(await page.evaluate(()=>created),'popup.html#screenshots');
  assert.deepEqual(await page.evaluate(()=>calls),[]);
  await page.goto(popup+'#screenshots');
  await page.reload();
  await page.waitForSelector('body.setup #vision:enabled');
  await page.click('#vision');
  await page.waitForSelector('#vision:checked:enabled');
  assert.ok(await page.evaluate(()=>saved.visionEnabled&&granted));
  assert.match(await page.textContent('#vision-status'),/close this tab/);
});
