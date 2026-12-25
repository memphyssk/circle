'use strict';

const states = {
  missing: ['Tab closed', 'Keep open restores Circle’s tab automatically.'],
  loading: ['Loading', 'Waiting for the page to finish loading…'],
  sleeping: ['Sleeping', 'Circle can wake this tab during a check.'],
  discovering: ['Finding profile', 'Circle is checking the signed-in account.'],
  noAccess: ['Site access needed', 'Allow this site in Chrome’s extension settings for Circle Bridge.'],
  noScript: ['Bridge didn’t load', 'Check Circle Bridge’s site access in Chrome, then retry.'],
  unavailable: ['Tab unavailable', 'Circle couldn’t reach its tab. Retry detection.'],
  unidentified: ['Profile unverified', 'Circle couldn’t confirm the signed-in account.'],
  signedOut: ['Sign-in needed', 'Finish signing in or verifying your account.'],
  conflict: ['Several profiles', 'Confirm the active account before retrying.'],
  ready: ['Profile detected', '']
};
const mac = document.getElementById('mac');
const refresh = document.getElementById('refresh');
const notice = document.getElementById('notice');
const tip = document.getElementById('tip');
const keepTip = tip.textContent;
const views = new Map();
let pending = false;
let snapshot;
let requestNumber = 0;

// Chrome requires a broader grant for unattended tab screenshots. Request
// it only during a user gesture. The grant alone never enables images.
const vision = document.getElementById('vision');
const visionStatus = document.getElementById('vision-status');
const removeVision = document.getElementById('remove-vision');
const screenshotAccess = {origins:['<all_urls>']};
function visionMessage(text) {
  visionStatus.hidden = !text;
  visionStatus.textContent = text;
}
let visionGranted = false;
async function loadVision(message = '') {
  try {
    const [saved, allowed] = await Promise.all([
      chrome.storage.local.get('visionEnabled'), chrome.permissions.contains(screenshotAccess)
    ]);
    visionGranted = allowed === true;
    vision.checked = saved.visionEnabled === true && allowed === true;
    removeVision.hidden = !allowed || vision.checked;
    if (saved.visionEnabled === true && !allowed) {
      await chrome.storage.local.set({visionEnabled:false});
      message = 'Screenshot access was removed. Images are off.';
    }
    if (!removeVision.hidden) message = 'Images are off. Chrome still allows all-sites access.';
    visionMessage(message);
    vision.disabled = removeVision.disabled = false;
  } catch {
    vision.disabled = true;
    visionMessage('Couldn’t check screenshot access. Review Circle Bridge in Chrome’s extension settings.');
  }
}
async function changeVision(enabled) {
  vision.disabled = removeVision.disabled = true;
  let message = '';
  try {
    if (enabled) {
      // permissions.request must be the first async call from the click.
      const granted = await chrome.permissions.request(screenshotAccess);
      if (granted === true && await chrome.permissions.contains(screenshotAccess)) {
        try {
          await chrome.storage.local.set({visionEnabled:true});
        } catch (e) {
          await chrome.permissions.remove(screenshotAccess);
          throw e;
        }
      } else {
        message = 'Images are off. The agent can still use page text and controls.';
      }
    } else {
      // Try both steps even if one fails. Recheck the actual state below.
      const results = await Promise.allSettled([
        chrome.storage.local.set({visionEnabled:false}), chrome.permissions.remove(screenshotAccess)
      ]);
      if (results.some(r => r.status === 'rejected')) message = 'Check screenshot access in Chrome’s extension settings.';
    }
  } catch {
    message = 'Couldn’t save your screenshot preference. Check access in Chrome’s extension settings.';
  }
  await loadVision(message);
}
if (globalThis.chrome?.permissions?.request && chrome.permissions.contains && chrome.permissions.remove &&
    chrome.storage?.local?.get && chrome.storage.local.set) {
  // Chrome can destroy an action popup while showing the permission
  // dialog. Request the first grant in a durable extension tab instead.
  vision.onchange = async () => {
    if (vision.checked && !visionGranted && location.hash!=='#screenshots' && chrome.tabs?.create) {
      vision.checked=false;
      try {
        await chrome.tabs.create({url:chrome.runtime.getURL('popup.html#screenshots')});
      } catch {
        visionMessage('Open the Circle Bridge popup again to retry screenshot setup.');
      }
      return;
    }
    await changeVision(vision.checked);
    if(location.hash==='#screenshots' && vision.checked) visionMessage('Screenshots are on. You can close this tab.');
  };
  if(location.hash==='#screenshots'){
    document.body.classList.add('setup');
    visionMessage('Turn on Allow AI screenshots here, then approve Chrome’s permission request.');
  }
  removeVision.onclick = () => changeVision(false);
  void loadVision(location.hash==='#screenshots' ? visionStatus.textContent : '');
} else {
  document.getElementById('vision-hint').hidden = true;
  visionMessage('Optional screenshots are unavailable in this browser.');
}

for (const section of document.querySelectorAll('section')) {
  const site = section.id;
  const name = section.querySelector('h2').textContent;
  section.append(document.getElementById('controls').content.cloneNode(true));
  const keep = section.querySelector('input');
  const open = section.querySelector('.open');
  const check = section.querySelector('.check');
  keep.setAttribute('aria-label', 'Keep ' + name + ' open');
  check.setAttribute('aria-label', 'Check ' + name + ' profile');
  keep.onchange = () => send('keep', site, keep.checked);
  open.onclick = () => send('open', site);
  check.onclick = () => send('check', site);
  views.set(site, {name, keep, open, check, state:section.querySelector('.state'), detail:section.querySelector('.detail')});
}

function render() {
  const online = snapshot?.connected;
  mac.dataset.state = !snapshot ? 'unknown' : online ? 'online' : 'offline';
  const status = !snapshot ? 'Mac connection unknown' : online ? 'Connected to Mac app' : 'Mac app disconnected';
  if (mac.textContent !== status) mac.textContent = status;
  tip.textContent = !snapshot || online ? keepTip : 'Open Circle on your Mac and register the bridge.';
  for (const [site, view] of views) {
    const data = snapshot?.[site];
    const state = data?.state;
    const [label, hint] = Object.hasOwn(states, state) ? states[state] : ['Unknown', 'Refresh to check this tab.'];
    const account = state === 'ready' ? data.account : '';
    view.state.dataset.state = state || '';
    if (view.state.textContent !== label) view.state.textContent = label;
    view.detail.textContent = account ? account.replace(/^https:\/\/www\.linkedin\.com\/in\//, 'linkedin.com/in/')
      .replace(/^https:\/\/x\.com\//, '@').replace(/\/$/, '') : hint;
    view.detail.title = account || '';
    view.keep.checked = data?.keep === true;
    view.open.textContent = state === 'signedOut' ? 'Sign in' : state === 'missing' || !state ? 'Open tab' : 'Show tab';
    view.open.setAttribute('aria-label', state === 'signedOut' ? 'Sign in to ' + view.name : view.open.textContent.replace('tab', view.name + ' tab'));
  }
}

function message(text) {
  notice.hidden = !text;
  if (notice.textContent !== text) notice.textContent = text;
}

function controls() {
  refresh.disabled = pending;
  refresh.setAttribute('aria-busy', String(pending));
  for (const view of views.values()) {
    view.keep.disabled = view.check.disabled = pending || !snapshot;
    view.open.disabled = pending || !snapshot || snapshot.busy || view.state.dataset.state === 'noAccess';
  }
}

async function send(action, site, enabled, background = false) {
  if (pending) return;
  // A slow background probe must never block a click or revert its result.
  const sequence = ++requestNumber;
  if (!background) {
    pending = true;
    controls();
  }
  const request = {op:'circleTabs', action};
  if (site) request.site = site;
  if (action === 'keep') request.enabled = enabled;
  let timeout;
  try {
    const data = await Promise.race([
      chrome.runtime.sendMessage(request),
      new Promise(resolve => { timeout = setTimeout(() => resolve(null), 8000); })
    ]);
    if (sequence !== requestNumber) return;
    snapshot = data?.linkedin && data?.x ? data : null;
    if (data?.error || !snapshot) {
      message(data?.error || 'No response from Circle Bridge. Try refreshing.');
    } else if (snapshot.busy) {
      message('Circle is working in its own window. You can keep browsing.');
    } else {
      message('');
      if (action === 'check') {
        const check = views.get(site).check;
        check.textContent = 'Checking';
        setTimeout(() => { check.textContent = 'Check'; }, 1800);
      }
    }
  } catch {
    if (sequence !== requestNumber) return;
    snapshot = null;
    message('Could not reach Circle Bridge. Reload the extension and try again.');
  } finally {
    clearTimeout(timeout);
    if (sequence === requestNumber) {
      pending = false;
      render();
      controls();
    }
  }
}

refresh.onclick = () => send('status');
void send('status');
async function poll() {
  if (!document.hidden && snapshot) await send('status', null, null, true);
  setTimeout(poll, 4000);
}
setTimeout(poll, 4000);

const debugTab = document.getElementById('debug-tab');
const debugNotice = document.getElementById('debug-notice');
// Capture the user's tab when the popup opens. The worker must independently
// observe the same selection when the user clicks, even across windows.
const selection = (async()=>{
  try {
    const [tab]=await chrome.tabs.query({active:true,currentWindow:true});
    const origin=new URL(tab.url).origin;
    if(!tab.incognito && Number.isInteger(tab.id) && Number.isInteger(tab.windowId) &&
       /^https?:/.test(origin))return {tabId:tab.id,windowId:tab.windowId,origin};
  } catch {}
  return null;
})();
debugTab.onclick = async e => {
  if (!e.isTrusted || debugTab.disabled) return;
  debugTab.disabled = true;
  debugNotice.hidden = true;
  try {
    const pick=await selection;
    const result = pick ? await chrome.runtime.sendMessage({op:'debugThisTab',...pick}) :
      {error:'Choose an ordinary HTTP or HTTPS tab and reopen Circle Bridge.'};
    if (result?.ok) { window.close(); return; }
    debugNotice.textContent = result?.error || 'Reload Circle Bridge and allow the debugger permission.';
  } catch {
    debugNotice.textContent = 'Could not open diagnostics. Reload Circle Bridge and try again.';
  }
  debugTab.disabled = false;
  debugNotice.hidden = false;
};
