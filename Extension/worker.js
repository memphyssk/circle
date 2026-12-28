/* MV3 relay. Scheduling, account pairing and approval live on the Mac.
   No browser credentials or generic commands cross this boundary. */
'use strict';
importScripts('protocol.js');
importScripts('navigator-worker.js');
importScripts('reddit-worker.js');
// No browser page or native command can open a debugger session.
if (chrome.debugger && chrome.runtime.onConnect) {
  importScripts('cdp-dom.js','cdp-events.js','cdp-worker.js');
}
const B = CircleBridge;
const X = CircleX;
const HOST = 'com.circle.bridge';
let port, installation, active, attachment, connecting = false, probeVersion = 0;
let welcomed = false, focusing = false;
const sites = ['linkedin','x'];
const service = site => site === 'linkedin' ? B : X;
const home = site => site === 'linkedin' ? B.origin + '/feed/' : X.origin + '/home';
function isFeed(site, url) {
  const parsed = service(site).url(url);
  return parsed && parsed.pathname.replace(/\/$/,'') === (site === 'linkedin' ? '/feed' : '/home');
}
const sleep = n => new Promise(resolve => setTimeout(resolve, n));
const requestError = reason => { throw new Error(reason); };
const normalReason = e => B.clip(e?.message, 200) || 'Bridge interrupted. Check the Mac app.';

// Choose the protocol from the agent's current service context. Account text
// is evidence, not a native identity verdict.
function provider(account, site) {
  // Service selection comes from the agent's task context. Account text is
  // evidence and may be empty or unfamiliar while the page is being read.
	if (site === 'linkedin') return B;
	if (site === 'x') return X;
  if (account && B.profile(account) === account) return B;
  if (account && X.profile(account) === account) return X;
  return null;
}
function matchesTab(job, raw) {
  if (typeof raw !== 'string' || !raw.startsWith(job.api.origin + '/')) return false;
  return !!job.api.url(raw);
}

async function pairID() {
  await chrome.storage.local.setAccessLevel({accessLevel:'TRUSTED_CONTEXTS'});
  const data = await chrome.storage.local.get('installation');
  if (data.installation) return data.installation;
  const fresh = crypto.randomUUID();
  await chrome.storage.local.set({ installation: fresh });
  return fresh;
}
function post(channel, packet) {
  if (!channel || channel !== port) return;
  try { channel.postMessage(packet); } catch { invalidate(channel); }
}

// Browser progress is local to the current native connection. Never queue
// events for another job or send the account, URL, selectors or page text.
// In particular, a failed diagnostic write must not interrupt a real send.
function logPage(job,raw) {
  const parsed=job.api.url(raw);
  if (!parsed) return 'other';
  if (loginPath(job.site,raw)) return 'login';
  if (job.engagement && matchesTab(job,raw)) return 'engagement';
  if (isFeed(job.site,raw)) return job.site==='x'?'home':'feed';
  const p=parsed.pathname.toLowerCase().replace(/\/$/,'');
  if (p==='/notifications') return 'notifications';
  if (p==='/search' || p.startsWith('/search/')) return 'search';
  if (p.startsWith('/compose/')) return 'composer';
  if (job.site==='x') {
    if (X.status(raw)) return 'post';
    if (/^\/[^/]+\/with_replies$/.test(p)) return 'replies';
    if (/^\/[^/]+\/followers$/.test(p)) return 'followers';
    if (/^\/[^/]+\/following$/.test(p)) return 'following';
  } else {
    if (B.activity(raw)) return 'post';
    if (/^\/in\/[^/]+\/recent-activity(?:\/|$)/.test(p)) return 'own';
  }
  const profile=job.api.profile(raw);
  return profile ? (job.ownPosts ? 'own' : 'profile') : 'other';
}
function liveLog(job,event,action,status,url,metrics={}) {
  try {
    if (!job || !job.managed || job!==active || !welcomed || !port || !installation ||
        job.channel!==port || !job.slot || job.slot.id!==job.tabId || job.slot.windowId!==job.windowId ||
        (job.cancelled && event!=='result')) return false;
    const packet={type:'liveLog',installation,site:job.site,event,action,status,page:logPage(job,url||job.route)};
    if (job.ownerSource && matchesTab(job,url||job.route)) packet.page=job.ownerSource;
    if (metrics.issue && event==='result') packet.issue=B.clip(metrics.issue,220);
    if (job.kind==='post' && ['action','click','tool'].includes(event)) packet.page='composer';
    if (metrics.count!==undefined) packet.count=metrics.count;
    if (metrics.pixels!==undefined) packet.pixels=metrics.pixels;
    if (metrics.step!==undefined) packet.step=metrics.step;
    port.postMessage(packet);
    return true;
  } catch { return false; }
}
const contentEvents=new Map([
  ['scroll',['scrollDown','scrollUp','scrollTo']],
  ['batch',['read']],
  ['click',['submit']],
  ['tool',['upload','type','focus','inspect','open','deduplicate','attach','close','wait']]
]);
function contentLog(job,m,sender) {
  const tab=sender.tab;
  if (!job?.managed || !job.dispatched || job.cancelled || job.id!==m.id || job.channel!==port ||
      sender.id!==chrome.runtime.id || sender.frameId!==0 || !tab || tab.id!==job.tabId ||
      tab.windowId!==job.windowId || tab.incognito || tab.discarded || tab.frozen ||
      sender.url!==tab.url || !matchesTab(job,sender.url) || Date.now()>=job.deadline ||
      (job.guide?.document && job.guide.document!==sender.documentId)) return false;
  const {event,action,status,count,pixels}=m;
  if (!contentEvents.get(event)?.includes(action) ||
      !['start','done','info','blocked','failed','unknown'].includes(status) ||
      (count!==undefined && (!Number.isSafeInteger(count) || count<0 || count>1000000)) ||
      (pixels!==undefined && (event!=='scroll' || !Number.isSafeInteger(pixels) || Math.abs(pixels)>1000000)) ||
      (event==='batch' && job.write)) return false;
  if (sender.documentId) job.logDocument=sender.documentId;
  const now=Date.now();
  const rate=job.logRate ??= {from:now,n:0,last:new Map()};
  if (now-rate.from>=1000) {rate.from=now;rate.n=0;}
  const key=event+'|'+action+'|'+status;
  if (event==='click') {
    // Click meaning is owned by the agent. Record the transition so the
    // native side can ask for fresh evidence after any selected control.
    job.unlocked=true;
  }
  else if (rate.n>=20 || rate.last.has(key) && now-rate.last.get(key)<60) return false;
  rate.last.set(key,now);
  rate.n++;
  return liveLog(job,event,action,status,sender.url,{count,pixels});
}
function eligible(tab, site) {
  return tab && !tab.incognito && Number.isInteger(tab.id) && tab.id >= 0 &&
    tab.url?.startsWith(service(site).origin + '/');
}
async function observe(tab, site) {
  if (tab.discarded || tab.frozen) return {tab, state:'sleeping'};
  const api = service(site);
  const path = api.url(tab.url)?.pathname || '';
  if (/^\/(?:authwall|login|uas\/login|checkpoint|i\/flow\/login)(?:\/|$)/i.test(path)) {
    return {tab, state:'signedOut'};
  }
  let timer;
  try {
    const probe = await Promise.race([
      chrome.tabs.sendMessage(tab.id, {op:'identity'}, {frameId:0}),
      new Promise(resolve => { timer = setTimeout(resolve, 2000); })
    ]);
    if (typeof probe?.account==='string') return {tab,state:'ready',account:probe.account};
  } catch { /* An already-open tab may need a reload after installing Circle. */ }
  finally { globalThis.clearTimeout?.(timer); }
  return {tab, state:tab.status === 'loading' ? 'loading' : 'unavailable'};
}
let observedIDs = new Set();
async function identities() {
  // The initial greeting must not probe personal tabs before the Mac
  // acknowledges the port. Only resume a verified Circle session.
  const room=await workspace();
  const result={};
  await Promise.all(sites.map(async site=>{
    const tab=room?.[site]?.tab;
    result[site]=eligible(tab,site) ? await observe(tab,site) : report('missing');
  }));
  return result;
}
async function preferences() {
  const {keepOpen} = await chrome.storage.local.get('keepOpen');
  return {linkedin:keepOpen?.linkedin !== false, x:keepOpen?.x !== false};
}
function announce(view, keep) {
  if (!port || !installation || active) return;
  const {linkedin,x} = view;
  // Negotiate extended fields after the Mac acknowledges the first greeting.
  post(port, {type:'hello', account:linkedin.account || '', ...(x.account ? {xAccount:x.account} : {}),
    installation, version:chrome.runtime.getManifest().version, redditReader:true,
    ...(welcomed ? {linkedInState:linkedin.state, xState:x.state,
      linkedInKeep:keep.linkedin, xKeep:keep.x} : {})});
}
async function hello(afterFeed=false) {
  if (!port || !installation || active) return;
  if (welcomed) { await control({action:'probe',afterFeed},port).catch(()=>{}); return; }
  const channel = port;
  const version = ++probeVersion;
  try {
    const [view,keep] = await Promise.all([identities(),preferences()]);
    if (version === probeVersion && channel === port) announce(view,keep);
  } catch { /* A transient browser API failure will be retried on the next check. */ }
}
function invalidate(channel) {
  if (port !== channel) return;
  PageAgent.reset();
  welcomed = false;
  port = null;
  attachment = null;
  cancel();
}
async function connect() {
  if (port || connecting) return;
  connecting = true;
  try {
    if (!installation) installation = await pairID();
    const channel = chrome.runtime.connectNative(HOST);
    port = channel;
    channel.onDisconnect.addListener(() => {
      void chrome.runtime.lastError;
      invalidate(channel);
    });
    channel.onMessage.addListener(cmd => { if (channel === port) void receive(cmd, channel); });
    await hello();
  } catch { /* Missing relay / Mac app offline. The reconnect alarm will try later. */ }
  finally { connecting = false; }
}
// Launching Chrome from Circle can happen well after the worker started.
// Coalesce page events and cap automatic native retries during navigation.
let reconnect, lastRetry = 0;
function reconnectSoon() {
  if (port || reconnect) return;
  reconnect = setTimeout(() => {
    reconnect = null;
    if (!port) {
      lastRetry = Date.now();
      void connect();
    }
  },Math.max(300,lastRetry + 5000 - Date.now()));
}

// Window membership is session-scoped. A matching domain, active tab, saved
// account or even a pre-upgrade tab pair cannot grant window ownership.
// A missing, moved or shared window is abandoned without changing its tabs.
const windowKey = 'circle.window';
const slotKey = site => 'circle.tab.' + site;
const selfRoute = B.origin + '/in/me/';
const cooldown = 300000;
async function sessionValue(key) { return (await chrome.storage.session.get(key))[key]; }
async function workspace() {
  const [id,...slots]=await Promise.all([windowKey,...sites.map(slotKey)].map(sessionValue));
  if (!Number.isInteger(id) || id<0) return null;
  const live=slots.filter(s=>s?.windowId===id && Number.isInteger(s.id) && s.id>=0);
  if (!live.length || new Set(live.map(s=>s.id)).size!==live.length) return null;
  const tabs=await chrome.tabs.query({windowId:id}).catch(()=>[]);
  // Extra tabs are observations for the agent. The managed slot remains the
  // only tab Circle may dispatch into, while user-opened tabs no longer tear
  // down the whole workspace or strand an approved delivery.
  if (!tabs.length || tabs.some(t=>t.incognito || t.windowId!==id)) return null;
  const found={};
  sites.forEach((site,i)=>{
    const slot=slots[i];
    const tab=slot?.windowId===id && tabs.find(t=>t.id===slot.id);
    if (!tab) return;
    found[site]={slot,tab};
    observedIDs.add(slot.id);
  });
  return Object.keys(found).length ? {id,...found} : null;
}
async function getSlot(site) { return (await workspace())?.[site] || {}; }
async function ownWindow(id) { return Number.isInteger(id) && (await workspace())?.id===id; }
async function saveSlot(site, slot) {
  // A slow page observation must not overwrite a newer tab's lease.
  const current=await getSlot(site);
  if (current.slot?.id===slot.id && current.slot.windowId===slot.windowId)
    await chrome.storage.session.set({[slotKey(site)]:slot});
}
async function regularWindows() {
  return (await chrome.windows.getAll({windowTypes:['normal']}))
    .filter(w => !w.incognito && w.type === 'normal' && w.id >= 0);
}
async function createSlot(site, focus, job) {
  const room=await workspace();
  const sibling=room?.[site==='x'?'linkedin':'x'];
  const shared=sibling && !room[site];
  if (!shared && !(await regularWindows()).length && !focus) return;
  if (job) check(job);
  else if (active) return;
  let tab, windowId;
  if (shared) {
    windowId=room.id;
    tab=await chrome.tabs.create({windowId,url:home(site),active:false});
  } else {
    const win=await chrome.windows.create({url:home(site),focused:focus,type:'normal',incognito:false});
    if (!Number.isInteger(win?.id) || win.id<0 || win.incognito || win.type!=='normal') return;
    windowId=win.id;
    const tabs=win.tabs?.length ? win.tabs : await chrome.tabs.query({windowId});
    if (tabs.length!==1) return;
    tab=tabs[0];
  }
  if (!Number.isInteger(tab?.id) || tab.id<0 || tab.windowId!==windowId || tab.incognito || tab.pinned) return;
  const slot={id:tab.id,windowId,at:Date.now(),target:home(site)};
  await chrome.storage.session.set({[windowKey]:windowId,[slotKey(site)]:slot});
  const result=await getSlot(site);
  if (result.slot?.id===tab.id) return result;
}
async function focusTab(id,site) {
  const {tab}=await getSlot(site);
  if (tab?.id!==id || !eligible(tab,site) && !tab.pendingUrl?.startsWith(service(site).origin+'/')) return;
  if (!tab.active) await chrome.tabs.update(id,{active:true});
  if (await ownWindow(tab.windowId)) await chrome.windows.update(tab.windowId,{focused:true});
}
async function navigate(site, slot, url, job, from) {
  const {tab:current}=await getSlot(site);
  if (current?.id!==slot.id || current.windowId !== slot.windowId || !eligible(current,site) ||
      current.pendingUrl && !current.pendingUrl.startsWith(service(site).origin+'/') ||
      !url.startsWith(service(site).origin+'/')) requestError('The agent tab changed.');
  if (job) check(job);
  else if (active) return;
  // The navigation agent owns page and route interpretation. The bridge only
  // keeps this managed tab on the same first-party origin before navigation.
  liveLog(job,'navigate','visit','start',url);
  await chrome.tabs.update(slot.id,{url});
  delete slot.confirmed;
  Object.assign(slot,{target:url,at:Date.now()});
  await saveSlot(site,slot);
}
async function askTab(tab, op, goal, documentId) {
  let timer;
  try {
    return await Promise.race([
      chrome.tabs.sendMessage(tab.id,goal?{op,goal}:{op},documentId?{documentId}:{frameId:0}),
      new Promise(resolve=>{ timer=setTimeout(resolve,op==='discover'?4000:2000); })
    ]);
  } catch { return null; }
  finally { globalThis.clearTimeout?.(timer); }
}
// Existing tabs can outlive an extension reload and keep a page without the
// current content-script listener. This is a transport repair only. It does
// not choose a route, lane, account or feed result for the agent.
async function ensureManagedScript(job, tab) {
  for (let attempt=0; attempt<3; attempt++) {
    check(job);
    const current=(await getSlot(job.site)).tab;
    if (!current || current.id!==tab.id || current.windowId!==job.windowId ||
        !eligible(current,job.site)) requestError('The managed tab changed while reconnecting.');
    if (current.status==='complete' && !current.pendingUrl) {
      const probe=await askTab(current,'identity');
      if (probe && typeof probe==='object') return current;
    }
    if (attempt===0) {
      await chrome.tabs.reload(tab.id);
      delete job.slot.confirmed;
    }
    for (let wait=0; wait<24; wait++) {
      check(job);
      const live=(await getSlot(job.site)).tab;
      if (!live || live.id!==tab.id || live.windowId!==job.windowId || !eligible(live,job.site))
        requestError('The managed tab changed while reconnecting.');
      if (live.status==='complete' && !live.pendingUrl) {
        const probe=await askTab(live,'identity');
        if (probe && typeof probe==='object') return live;
      }
      await sleep(250);
    }
  }
  requestError('The managed page script did not reconnect.');
}
const loginPath = (site, url) =>
  /^\/(?:authwall|login|uas\/login|checkpoint|challenge|i\/flow)(?:\/|$)/i.test(service(site).url(url)?.pathname || '');
const report = (state, account='') => ({state,account});
async function inspect(site, slot, tab, discover, feed) {
  // Every execute job is agent-led. This helper also serves read-only
  // discovery, so the local value simply keeps the observation path open.
  if (tab.frozen || tab.discarded) return report('sleeping');
  if (tab.status==='loading' || tab.pendingUrl) return report('loading');
  const api = service(site);
  let info = await askTab(tab,'identity');
  if (discover && info?.account === '' && !info.conflict && !info.signedOut && !info.interrupted) {
    info = await askTab(tab,'discover') || info;
  }
  const {tab:current}=await getSlot(site);
  if (current?.id!==slot.id || current.windowId!==slot.windowId || current.incognito ||
      current.url!==tab.url || current.status==='loading' || current.pendingUrl) return report('loading');
  return report('ready',typeof info?.account==='string'?info.account:'');
}
async function manageSite(site, cmd, keep) {
  const explicit = cmd.site===site && ['open','check'].includes(cmd.action);
  const focus = explicit && cmd.action==='open';
  const restore = !active && (explicit || keep && cmd.action!=='status');
  if (chrome.permissions && !await chrome.permissions.contains({origins:[service(site).origin+'/*']})) {
    return report('noAccess');
  }
  let {slot,tab} = await getSlot(site);
  if (tab && !eligible(tab,site)) {
    // A provider can redirect to external SSO. Never navigate that window,
    // take over an unrelated page, or produce an endless train of new tabs.
    if ((tab.status==='loading' || tab.pendingUrl) && Date.now()-slot.at < 30000) return report('loading');
    if (!restore || !explicit && slot.replaced) return report('unavailable');
    const replacement = await createSlot(site,focus);
    if (!replacement) return report('unavailable');
    replacement.slot.replaced = Date.now();
    await saveSlot(site,replacement.slot);
    return report('loading');
  }
  if (!tab && restore) {
    const created = await createSlot(site,focus);
    if (created) ({tab,slot}=created);
  }
  if (!tab) return report('missing');
  if (focus && !active) await focusTab(tab.id,site);
  if (PageAgent.busy(site)) return report('discovering');
  // The model gets the initial page before a site adapter opens any menu.
  // It can make several decisions, but every identity still needs evidence.
  let view = await inspect(site,slot,tab,!active);
  // A post-read hello can arrive between two lanes. Never replace a
  // verified account with 'discovering' while another lane is starting.
  if (restore && ['ready','unidentified'].includes(view.state) &&
      !(view.state==='ready' && !explicit && cmd.afterFeed) &&
      PageAgent.discover(site,slot,explicit,view.state==='unidentified')) return report('discovering');
  if (view.state==='ready') {
    if (slot.retryHome || slot.retrySelf || slot.replaced) {
      delete slot.retryHome; delete slot.retrySelf; delete slot.replaced;
      await saveSlot(site,slot);
    }
    return view;
  }
  if (!restore || active || !['unidentified','noScript','sleeping'].includes(view.state)) return view;
  // A stale content script needs a fresh document, not another identity
  // message. One in-place repair per attempt, with a timed retry window.
  // A failed model decision must not trigger an automatic trip to a
  // profile. A missing content script can still be repaired by reloading.
  // An explicit Retry detection must be able to repair an unverified
  // LinkedIn tab even while the read-only navigation agent is connected.
  // The old early return left the stale feed in place, so account checks
  // after a Chrome restart could never reach the first-party /in/me/ route.
  const url = site==='linkedin' && view.state==='unidentified' ? selfRoute : home(site);
  const retryKey = url===selfRoute ? 'retrySelf' : 'retryHome';
  if (slot[retryKey] && Date.now()-slot[retryKey] < (explicit?5000:cooldown)) return view;
  slot[retryKey] = Date.now();
  await navigate(site,slot,url);
  refreshAfterLoad();
  return report('discovering');
}
let hydration, hydrationCycle = 0;
function refreshAfterLoad() {
  const cycle=++hydrationCycle;
  if (hydration) clearTimeout(hydration);
  const delays=[2200,5000,10000];
  const next=()=>{
    if (!delays.length || cycle!==hydrationCycle) return;
    hydration=setTimeout(()=>{
      hydration=null;
      if (active) return;
      void control({action:'probe'}).then(view=>{
        if (view && sites.some(k=>['unidentified','noScript','loading','discovering'].includes(view[k].state))) next();
      },()=>{});
    },delays.shift());
  };
  next();
}
function validControl(cmd) {
  return sites.includes(cmd.site) && (['open','check'].includes(cmd.action) ||
    (cmd.action === 'keep' && typeof cmd.enabled === 'boolean'));
}
let tabQueue = Promise.resolve();
function control(cmd, channel) {
  const task = tabQueue.then(async () => {
    const {action, site} = cmd;
    const keep = await preferences();
    if (channel && channel !== port) return;
    if (action === 'keep') {
      keep[site] = cmd.enabled;
      await chrome.storage.local.set({keepOpen:keep});
    }
    const view = {};
    let error = '';
    if (action==='open' && active) error='Circle is using a tab. Try again when it finishes.';
    focusing = action==='open' && !active;
    try {
      // Only one creator at a time so both sites can share one window.
      for (const key of sites) {
        try {
          const auto = (action==='maintain' || action==='probe' || site===key) && keep[key];
          view[key]=await manageSite(key,cmd,auto);
        } catch (e) {
          error=normalReason(e);
          view[key]=report('unavailable');
        }
      }
    } finally { focusing=false; }
    if (action !== 'status' && (!channel || channel===port)) {
      ++probeVersion;
      announce(view,keep);
    }
    const status = k => ({...view[k],keep:keep[k]});
    return {connected:welcomed, busy:!!active, linkedin:status('linkedin'), x:status('x'), ...(error ? {error} : {})};
  });
  tabQueue = task.catch(() => {});
  return task;
}
let maintenance;
function schedule(delay = 500) {
  if (maintenance) clearTimeout(maintenance);
  maintenance = setTimeout(() => {
    maintenance = null;
    if (active) schedule(5000);
    else void control({action:'maintain'});
  }, delay);
}

function cancel() {
  const job = active;
  if (!job) return;
  job.cancelled = true;
  job.guide?.pending?.finish(null);
  job.stopReading?.();
  if (job.tabId != null) chrome.tabs.sendMessage(job.tabId,
    {op:'cancel', id:job.id}, {frameId:0}).catch(() => {});
}
function check(job) {
  if (job.cancelled || job !== active || job.channel !== port) requestError('Session interrupted.');
  if (Date.now() >= job.deadline) requestError('Request expired.');
}

function addFrame(frame) {
  const {id, deadline, index, count, chunk} = frame;
  if (!B.isID(id) || frame.installation !== installation ||
      !Number.isSafeInteger(deadline) || deadline <= Date.now() ||
      !Number.isInteger(index) || !Number.isInteger(count) || count < 1 || count > 64 ||
      index < 0 || index >= count || typeof chunk !== 'string' || chunk.length > 524288 ||
      !/^[a-zA-Z0-9+/]+={0,2}$/.test(chunk)) return;
  if (index === 0) attachment = {id, deadline, count, parts:[], bytes:0};
  const media = attachment;
  if (!media || index !== media.parts.length) { attachment = null; return; }
  try {
    media.bytes += atob(chunk).length;
    if (media.bytes > 12582912) { attachment = null; return; }
    media.parts.push(chunk);
  } catch { attachment = null; }
}

// Model turns are subordinate to one already approved, single-use write.
// Only the observation crosses the native boundary. No DOM references,
// alternate text, click coordinates or unrecognized fields pass through.
// Derive the task from the Mac's validated envelope. In particular, an
// author link uses a comment on the verified parent, never a new post.
function publishingFormat(api,cmd) {
  // Approval meaning is decided by the publishing agent from the live page.
  // Keep only the execute envelope and provider action vocabulary needed to
  // construct the browser transport request.
  if (cmd.type!=='execute') return '';
  return typeof cmd.kind==='string' && cmd.kind.trim() ? cmd.kind.trim().slice(0,80) : 'agent';
}
const publishingText = (s,n) => typeof s==='string' && s.length<=n*2 && s.trim().length>0 &&
  Array.from(s).length<=n && !/[\x00-\x08\x0b\x0c\x0e-\x1f\x7f]/.test(s);
const publishingField = (s,n) => typeof s==='string' && s.length<=n*2 &&
  Array.from(s).length<=n && !/[\x00-\x08\x0b\x0c\x0e-\x1f\x7f]/.test(s);
function publishObservation(job,page) {
  const guide=job.guide;
  if (!page || !publishingText(page.site,80) || !publishingText(page.format,80) ||
      !Number.isInteger(page.step) || page.step<1 || !publishingField(page.summary,1800) ||
      !Array.isArray(page.history) ||
      !page.history.every(s=>publishingField(s,180)) || !Array.isArray(page.options) ||
      page.options.length>24) return null;
  const seen=new Set(), options=[];
  for (const o of page.options) {
    if (!o || !Number.isInteger(o.id) || o.id<1 || o.id>100 || seen.has(o.id) ||
        !publishingField(o.action,80) || !publishingField(o.label,240)) return null;
    seen.add(o.id);
    options.push({id:o.id,action:o.action,label:o.label});
  }
  if(!publishingText(page.evidence,22000))return null;
  return {site:job.site,format:guide.format,phase:page.phase,step:page.step,summary:page.summary,options,history:[...page.history],
    evidence:page.evidence};
}
function publisherSession(job,sender) {
  const g=job.guide;
  return !!g && !g.stopped && job===active && job.managed && job.write && job.dispatched &&
    job.channel===port && welcomed && installation===g.installation && !job.cancelled &&
    Date.now()<job.deadline && sender.url===sender.tab.url &&
    matchesTab(job,sender.url);
}
// The publishing agent owns the action vocabulary. This helper only keeps
// LinkedIn's share-sheet transition alive for any executable browser task.
const linkedComposer=job=>job.api===B && job.write;
function publisherKey(character) {
  if (character === ' ') return {key:' ',code:'Space',text:' ',unmodifiedText:' ',windowsVirtualKeyCode:32,nativeVirtualKeyCode:32,modifiers:0};
  if (character === '@') return {key:'@',code:'Digit2',text:'@',unmodifiedText:'2',windowsVirtualKeyCode:50,nativeVirtualKeyCode:50,modifiers:8};
  if (/^[A-Za-z]$/.test(character)) {
    const upper=character.toUpperCase(), lower=character.toLowerCase(), code='Key'+upper;
    return {key:character,code,text:character,unmodifiedText:lower,
      windowsVirtualKeyCode:upper.charCodeAt(0),nativeVirtualKeyCode:upper.charCodeAt(0),modifiers:character===upper?8:0};
  }
  return null;
}
async function typePublisherText(job,sender,value) {
  // Mention wording and recipient interpretation belong to the agent. The
  // debugger is only a text transport for a bounded value selected by it.
  if (!job || typeof value!=='string') return false;
  const target={tabId:sender.tab.id};
  let attached=false;
  try {
    await chrome.debugger.attach(target,'1.3');
    attached=true;
    for (const character of Array.from(value)) {
      check(job);
      const event=publisherKey(character);
      if (event) {
        await chrome.debugger.sendCommand(target,'Input.dispatchKeyEvent',{type:'keyDown',...event});
        await chrome.debugger.sendCommand(target,'Input.dispatchKeyEvent',{type:'keyUp',...event});
      } else {
        await chrome.debugger.sendCommand(target,'Input.insertText',{text:character});
      }
      await sleep(20);
    }
    return {ok:true};
  } catch (e) {
    return {ok:false,error:B.clip(e?.message,180)||'Chrome rejected the debugger input session.'};
  } finally {
    if (attached) await chrome.debugger.detach(target).catch(()=>{});
  }
}
async function checkPublisher(job,sender) {
  const pinned=tab=>publisherSession(job,sender) && tab?.id===job.tabId && tab.windowId===job.windowId &&
    tab.active===true && !tab.incognito && !tab.discarded && !tab.frozen && !tab.pendingUrl &&
    tab.status!=='loading';
  const current=tab=>pinned(tab) && tab.status==='complete';
  const settle=async()=>{
    let pair=await getSlot(job.site);
    for(let i=0;i<45 && pinned(pair.tab) && pair.tab.status==='loading';i++){
      await sleep(220);
      pair=await getSlot(job.site);
    }
    return pair;
  };
  const {tab,slot}=await settle();
  if (slot?.id!==job.tabId || !current(tab)) {
    job.guide.failure='The managed publishing tab is unavailable.';
    return false;
  }
  const latest=await settle();
  job.guide.failure='The managed publishing tab is unavailable.';
  return latest.slot?.id===job.tabId && current(latest.tab);
}
function publishDecision(cmd,channel) {
  const job=active, pending=job?.guide?.pending;
  if (!pending || !welcomed || port!==channel || job.channel!==channel ||
      cmd.installation!==installation || cmd.job!==job.id || cmd.id!==pending.id) return;
  pending.finish(cmd);
}
function askPublisher(job,page) {
  const g=job.guide, id=crypto.randomUUID().replace(/-/g,'');
  return new Promise(resolve=>{
    // Leave enough time for a streamed ChatGPT plan decision after the
    // desktop's publishing model window. A shorter Bridge timer can turn a
    // healthy slow response into a false delivery failure.
    const timer=setTimeout(()=>finish(null),Math.max(1,Math.min(55000,job.deadline-Date.now())));
    function finish(answer) {
      if (g.pending?.id!==id) return;
      clearTimeout(timer);
      g.pending=null;
      resolve(answer);
    }
    g.pending={id,finish};
    post(job.channel,{type:'observePublish',id,job:job.id,installation,page});
  });
}
async function guidePublishing(job,sender,page) {
  const g=job.guide;
  g.busy=true;
  g.document=sender.documentId;
  g.url=sender.url;
  try {
    if (!await checkPublisher(job,sender)) requestError(g.failure||'Publishing tab is unavailable.');
    const answer=await askPublisher(job,page);
    if (!answer) requestError('The publishing agent did not respond in time.');
    if (answer.error) requestError(typeof answer.error==='string' && B.clip(answer.error,180) || 'Invalid publishing response.');
    // Keep an unexplained model stop distinct from a failed request. The
    // content script may have a more useful, local composer warning.
    if (answer.action==='stop' && answer.target===0) {
      g.stopped=true;
      return {action:'stop',target:0};
    }
    // The agent owns the action and target. The content script reports a
    // stale or unavailable control when it applies this choice to the page.
    if (!await checkPublisher(job,sender)) requestError(g.failure||'Publishing tab is unavailable.');
    if (answer.action==='navigate') {
      if (!job.route || !job.route.startsWith(job.api.origin+'/')) requestError('The approved destination route is unavailable.');
      await navigate(job.site,job.slot,job.route,job,sender.url);
      return {action:'navigate',target:answer.target};
    }
    g.step=page.step;
    g.openShare=job.site==='linkedin' && job.kind==='post' && answer.action==='open' &&
      g.document && isFeed('linkedin',g.url) && !g.shareURL;
    // X opens its single-image description editor via same-document
    // navigation. Only an approved attachment can start this round trip.
    g.mediaVisit=answer.action==='attach' && job.site==='x' && g.format==='image' &&
      g.document && g.url===home('x') ? 'ready' : '';
    g.connectChosen=answer.action==='connect';
    g.submit=answer.action==='submit';
    return {action:answer.action,target:answer.target};
  } catch (e) {
    g.stopped=true;
    return {action:'stop',target:0,error:normalReason(e)};
  } finally { g.busy=false; }
}

// Navigation can explore any readable address on the paired service.
// A destination is never a receipt. Only fresh candidate evidence can
// complete a delivery. Going back uses this task's own history only.
function evidenceRoute(job,url) {
  if(typeof url!=='string' || !url.startsWith(job.api.origin+'/'))return false;
  return !!job.api.url(url) && url.length<=4000;
}
async function evidenceTab(job,expected,from) {
  const until=Math.min(job.deadline-250,Date.now()+(job.api===B?20000:9500));
  do {
    check(job);
    const {tab,slot}=await getSlot(job.site);
    if(slot?.id!==job.tabId || tab?.windowId!==job.windowId || !eligible(tab,job.site) || !tab.active ||
       !welcomed || job.guide.installation!==installation ||
       !job.api.url(tab.url)) requestError('The verification tab changed.');
    if(tab.status==='complete' && !tab.pendingUrl && !tab.discarded && !tab.frozen) {
      if(!evidenceRoute(job,tab.url))requestError('The page is outside this delivery.');
      // Identity, audience and relationship state are evidence for the
      // verification agent. The worker keeps only the managed tab lease.
      {
        const after=await getSlot(job.site);
        check(job);
        if(after.slot?.id===job.tabId && after.tab?.url===tab.url && after.tab.active &&
           after.tab.status==='complete' && !after.tab.pendingUrl)return tab;
      }
    }
    await sleep(220);
  } while(Date.now()<until);
  requestError('Could not inspect the signed-in account after navigation.');
}
async function visibleEvidence(job,cmd,tab) {
  let timer, result;
  try {
    result=await Promise.race([
      chrome.tabs.sendMessage(tab.id,{op:'deliveryEvidence',cmd},{frameId:0}),
      new Promise(resolve=>{timer=setTimeout(resolve,3000);})
    ]);
  } finally {clearTimeout(timer);}
  if(!Array.isArray(result?.candidates)||!Array.isArray(result?.links))requestError('Could not read the delivery page.');
  // The new conversation overlay can finish mounting after the
  // profile is ready. Allow it to settle without another action.
  if(cmd.kind==='message' && !result.candidates.length && job.unlocked){
    for(let i=0;i<6 && !result.candidates.length;i++){
      await sleep(900);
      check(job);
      const current=await evidenceTab(job,tab.url);
      if(current.url!==tab.url)requestError('The verification page changed.');
      result=await chrome.tabs.sendMessage(tab.id,{op:'deliveryEvidence',cmd},{frameId:0});
      if(!Array.isArray(result?.candidates)||!Array.isArray(result?.links))requestError('Delivery unavailable.');
    }
  }
  const candidates=[],links=[],seen=new Set();
  for(const item of result.candidates.slice(0,8)){
    // Candidate semantics belong to the publishing agent. The Bridge only
    // bounds the observation and preserves the fields needed for its review.
    if(!item || typeof item!=='object')continue;
    // Profile actions have no public publication receipt. Preserve conflicting
    // profile observations so the agent can make the identity decision.
    const key=String(item.receipt||item.url||item.detail||'')+' '+JSON.stringify(item.referral||null)+' '+String(item.text||'');
    if(seen.has(key))continue;
    seen.add(key);
    const row={id:candidates.length+1,url:B.clip(item.url,4000),receipt:B.clip(item.receipt,4000),text:B.clip(item.text,5000),
      detail:B.clip(item.detail,900)};
    if(item.referral && typeof item.referral==='object')
      row.referral={name:B.clip(item.referral.name,240),profile:B.clip(item.referral.profile,2000)};
    if(JSON.stringify([...candidates,row]).length<=17600)candidates.push(row);
  }
  for(const raw of result.links.slice(0,8)){
    const url=typeof raw==='string'?raw:'';
    if(!evidenceRoute(job,url) || url===tab.url || links.includes(url))continue;
    links.push(url);
  }
  const leads=[];
  if(Array.isArray(result.leads)){
    for(const lead of result.leads.slice(0,8)){
      const current=lead?.url && lead.url===tab.url;
      if(!(current || links.includes(lead?.url)) || !evidenceRoute(job,lead?.url))continue;
      leads.push({url:B.clip(lead.url,4000),text:B.clip(lead.text,1200),detail:B.clip(lead.detail,500)});
    }
  }
  return {candidates,links,leads};
}
// Preserve full receipt text first. Fit visible links, authored previews and
// a viewport excerpt into the observation, dropping only supplementary data.
// Only the worker can turn a chosen path into an address on this service.
function verificationView(job,tab,frame,{candidates,links,leads}) {
  const page=job.api.url(tab.url).pathname;
  const view={page,candidates,links,leads:[]};
  const fits=()=>JSON.stringify(view).length<=22000;
  for(const item of leads){
    view.leads.push(item);
    if(JSON.stringify(view).length>18500) {view.leads.pop();break;}
  }
  if(frame?.token && !frame.blocked && page===frame.path && Array.isArray(frame.controls)){
    const navigation=view.navigation={summary:B.clip(frame.summary,1400),controls:[]};
    if(!fits())navigation.summary='';
    const seen=new Set();
    for(const item of frame.controls){
      if(!CircleReadPath(item?.path) || seen.has(item.path))continue;
      seen.add(item.path);
      navigation.controls.push({label:B.clip(item.label,110),path:item.path});
      if(!fits())navigation.controls.pop();
    }
  }
  return JSON.stringify(view);
}
async function verifyDelivery(job,cmd,phase) {
  const prior=phase==='reconcile', history=[],trail=[];
  let expected='',from='';
  // Give the website a chance to paint the response before the first read.
  if(!prior)await sleep(700);
  for(let step=1;Date.now()<job.deadline;step++){
    const tab=await evidenceTab(job,expected,from);
    expected=from='';
    // Profile actions can arrive from an older persisted command shape that
    // omitted profile while the approved brief still carries the exact
    // destination. Restore that agent-visible field from the brief so the
    // verifier receives relationship evidence instead of publication tools.
    // The extension keeps the approved format in guide.format. Older
    // persisted commands may omit kind, so use the task guide first and the
    // command fields only as a fallback for profile evidence.
    // Persisted jobs and provider envelopes have used both lower-case action
    // names and display-case labels. Normalize the task before selecting the
    // agent evidence surface so a profile retry never falls into publication
    // verification merely because its label casing changed.
    const taskFormat=String(job.guide?.format || job.format || cmd.kind || '').trim().toLowerCase();
    const profileTask=(taskFormat==='follow' || taskFormat==='connect' || taskFormat==='invitation');
    const profileTarget=profileTask && (typeof cmd.profile==='string' && cmd.profile || cmd.url || '');
    const evidenceCmd=profileTask && !cmd.profile ? {...cmd,profile:profileTarget}:cmd;
    let observed=await visibleEvidence(job,evidenceCmd,tab);
    const {candidates,links}=observed;
    const options=[], destinations=new Map();
    const tabPath=job.api.url(tab.url)?.pathname || '';
    const profilePath=job.api.url(profileTarget)?.pathname || '';
    const onApprovedProfile=profileTask && tabPath===profilePath;
    function offer(action,label,url=''){
      const id=options.length+1;
      options.push({action,id,label});
      if(url)destinations.set(id,url);
    }
    for(const item of candidates)offer('confirm','Confirm candidate '+item.id+' as the approved publication.');
    if(profileTask) {
      if(!onApprovedProfile)
        offer('profile','Open the exact approved profile and inspect its current relationship state.',profileTarget);
      else if(!candidates.length)
        offer('wait','Allow the approved profile relationship control to finish rendering.');
    } else {
      for(const [index,url] of links.entries())offer('open','Inspect visible publication link '+(index+1)+'.',url);
    }
    // The publishing agent decides whether to inspect a profile, parent
    // conversation, search result or any other useful first-party page.
    // Every verification phase receives a live page observation. The agent
    // decides whether it is a post, reply, profile action or private thread.
    const frame=await askTab(tab,'observePage','verify');
    if(frame?.token && !profileTask){
      offer('scroll','Scroll down for more posts or replies.');
      offer('scrollUp','Scroll up to earlier items or the conversation parent.');
    }
    if(!profileTask) offer('wait','Allow the site to display the published result.');
    if(prior)offer('proceed','Continue the approved retry if the action is absent.');
    if(!profileTask){
      offer('navigate','Visit a page or search on this site. Set path to a site-relative address, including any query.');
      if(trail.length)offer('back','Return to '+job.api.url(trail.at(-1)).pathname.slice(0,180));
    }
    const evidence=profileTask
      ? verificationView(job,tab,null,{candidates,links:[],leads:[]})
      : verificationView(job,tab,frame,observed);
    const page={phase,site:job.site,format:job.guide.format,step,history:history.slice(-15),options,evidence,
      summary:(prior?'Before an approved retry. Look for an existing delivery.':'After the submission attempt. Check for an actual delivery.')+
        ' Page: '+logPage(job,tab.url)+'. '+candidates.length+' visible candidate(s). Step '+step+
        '. Delivery time remaining '+Math.ceil((job.deadline-Date.now())/1000)+'s.'};
    const answer=await askPublisher(job,page);
    const selected=answer;
    if(!answer)requestError('The verification agent did not respond before the deadline.');
    if(answer.error)requestError(answer.error || (prior?
      'The agent could not rule out an earlier delivery. Nothing was sent again.':
      'The verification agent could not confirm publication.'));
    if(selected.action==='confirm'){
      const candidate=candidates.find(c=>c.id===selected.target);
      if(!candidate)requestError('The agent selected an unavailable publication candidate.');
      // The publishing agent owns the semantic decision and its independent
      // second pass. The Bridge returns the exact observation row selected by
      // that agent and keeps only transport, session and one-shot checks here.
      const reason=profileTask
        ? 'Agent confirmed the profile relationship state.'
        : prior
          ? 'Agent double-checked the previous delivery. No new submission.'
          : 'Agent double-checked the publication.';
      return {status:'confirmed',url:candidate.url,receipt:candidate.receipt,reason};
    }
    if(selected.action==='proceed') return null;
    const entry=selected.action+' on '+job.api.url(tab.url).pathname.slice(0,88)+
      ' · '+candidates.length+' candidates, '+observed.leads.length+' leads';
    if(selected.action==='scroll' || selected.action==='scrollUp'){
      const action=selected.action==='scroll'?'scrollDown':'scrollUp';
      const result=await chrome.tabs.sendMessage(tab.id,{op:'pageAction',token:frame.token,action,target:0,liveLog:true},{frameId:0});
      liveLog(job,'scroll',action,!result?.ok?'blocked':result.pixels===0?'info':'done',tab.url);
      history.push(entry+(!result?.ok?' · page changed':result.pixels===0?' · no movement':''));
      await sleep(500);
      continue;
    } else if(selected.action==='wait')await sleep(1300);
    else {
      if(selected.action==='navigate'){
        if(!CircleReadPath(answer.path))requestError('The verification agent supplied an invalid page address.');
        expected=job.api.origin+answer.path;
      }else if(selected.action==='back')expected=trail.pop();
      else expected=destinations.get(selected.target);
      if(!expected || !evidenceRoute(job,expected))requestError('This destination is outside the current service.');
      from=tab.url;
      if(from!==expected && selected.action!=='back')trail.push(from);
      await navigate(job.site,job.slot,expected,job,from);
      await sleep(400);
    }
    // Future turns only see this history and the current view. Remember
    // which permalink or search the model picked to distinguish similar leads.
    // Do not copy browser-supplied query strings into the trail sent to the Mac.
    const destination=selected.action==='navigate'?answer.path:
      expected?job.api.url(expected).pathname:'';
    history.push(B.clip(entry+(destination?' → '+destination:''),180));
  }
  requestError('The delivery deadline passed during verification.');
}

function unavailable(reason) { return {status:'error', items:[], reason}; }

// Never relay arbitrary properties from a tab as native bridge metadata.
function feedScan(site, scan) {
  if (!scan || typeof scan!=='object' || Array.isArray(scan)) return {};
  // Scan meaning belongs to the reader agent. Keep only a bounded transport
  // projection so an unusual observation is forwarded as evidence instead of
  // being rejected by a native semantic contract.
  const safe={};
  if (scan.lane!==undefined) safe.lane=B.clip(String(scan.lane),80);
  if (scan.stop!==undefined) safe.stop=B.clip(String(scan.stop),100);
  for (const [k,max] of Object.entries({batches:1000000,seen:1000000,known:1000000,returned:500,elapsedMs:1000000,readMs:1000000,fresh:1000000,skipped:1000000})) {
    if (Number.isSafeInteger(scan[k]) && scan[k]>=0 && scan[k]<=max) safe[k]=scan[k];
  }
  safe.partial=scan.partial===true;
  if(site==='linkedin' && Number.isSafeInteger(scan.unlinked) && scan.unlinked>0 && scan.unlinked<=1000000)
    safe.unlinked=scan.unlinked;
  return {scan:safe};
}

// An agent can choose to leave an account's own activity page even if
// it hides the member menu. A reader needs positive evidence on the
// network timeline itself, both before and after the agent-directed scan.
const feedFailure = {
  agent:'Connect the OpenAI writer to let the agent navigate the feed.',
  decision:'The navigation agent did not choose a feed action. No automatic route was used.',
  stopped:'The agent stopped before reading the network feed.',
  dialog:'X has a dialog open. Left it untouched.',
  tab:'The managed tab is no longer available. Check the connection in Accounts.',
  login:'A sign-in or verification screen is open in the managed tab.',
  takeover:'The managed tab was used directly. Reload it when ready, then retry.',
  account:'The active account differs from the paired account or is ambiguous.',
  changed:'The document changed during the scan. No results were accepted.',
  route:'The managed tab did not reach the requested feed.',
  loading:'The managed page did not finish loading. Retry the scan.',
  identity:'The account control did not appear in the managed tab. Retry detection in Accounts.',
  script:'The managed tab did not respond. Reload the tab and check the extension version.',
  reader:'The managed reader returned an invalid or oversized result.',
  timeout:'The scan ran out of time. Retry the scan.'
};
function failFeed(code,reason='') {
  // Keep the rejection semantic with the agent while exposing a bounded
  // diagnostic label in Activity. This is evidence for debugging, never a
  // second local decision about whether the feed itself was valid.
  if (code==='reader' && active && active.site==='linkedin') {
    const issue={
      'response-shape':'reader_response',
      'evidence-shape':'reader_evidence',
      'preview-shape':'reader_preview',
      'preview-size':'reader_preview_size'
    }[reason] || 'reader';
    liveLog(active,'result','read','failed',active.route,{issue});
  }
  requestError('[feed.'+code+'] '+feedFailure[code]+(reason?' ['+reason+']':''));
}
async function verifyFeed(job,phase) {
  const initial=phase==='initial';
  const until=Math.min(job.deadline-200,Date.now()+(phase==='final'?5000:initial?10000:20000));
  let issue='loading';
  for (let attempt=0;Date.now()<until;attempt++) {
    if (attempt) await sleep(350);
    check(job);
    const {slot,tab}=await getSlot(job.site);
    if (!slot || slot.id!==job.tabId || slot.windowId!==job.windowId || !eligible(tab,job.site)) failFeed('tab');
    if (tab.pendingUrl && !tab.pendingUrl.startsWith(job.api.origin+'/')) failFeed('route');
    if (tab.pendingUrl || tab.status!=='complete' || tab.frozen || tab.discarded) { issue='loading'; continue; }
    const surface=await askTab(tab,'feedSurface');
    check(job);
    if (surface?.state==='takeover') failFeed('takeover');
    if (surface?.state!=='ready' || !B.isID(surface.document)) { issue='script'; continue; }
    // The reader agent owns route, lane and identity interpretation. A
    // remounted document is a fresh observation, not a local failure.
    job.feedDocument=surface.document;
    return tab;
  }
  failFeed(Date.now()>=job.deadline-200?'timeout':issue);
}

// Circle always verifies the agent tab before navigating. No user tab or
// previously saved profile can vouch for a managed action.
async function prepareManaged(job,cmd) {
  await tabQueue;
  check(job);
  const site = job.site;
  let {slot,tab} = await getSlot(site);
  if (!slot && (await preferences())[site]) {
    // A closure or a new personal tab can race an approval. Recreate both
    // requested tabs before starting work, never after dispatch.
    const keep=await preferences();
    for (const key of sites) {
      if (!keep[key] || (await getSlot(key)).slot) continue;
      if (chrome.permissions && !await chrome.permissions.contains({origins:[service(key).origin+'/*']})) continue;
      await createSlot(key,false,job);
    }
    const until=Math.min(Date.now()+12000,job.deadline-200);
    do {
      check(job);
      ({slot,tab}=await getSlot(site));
      if (!slot || tab.status==='complete' && !tab.pendingUrl) break;
      await sleep(250);
    } while (Date.now()<until);
  }
  if (!job.write && !PageAgent.enabled()) {
    // Chrome can reconnect the extension port a few seconds after the
    // desktop starts a task. Keep the managed read alive through that
    // mechanical reconnect instead of recording an agent failure before the
    // reader has received its first observation.
    const until=Math.min(job.deadline-200,Date.now()+20000);
    while (!PageAgent.enabled() && Date.now()<until) {
      await sleep(250);
      check(job);
    }
    if (!PageAgent.enabled()) {
      if (job.feed) failFeed('agent');
      requestError('Connect the OpenAI writer to let the agent navigate this page.');
    }
  }
  if (job.feed) {
    if (!slot) failFeed('tab');
    job.tabId=slot.id;
    job.windowId=slot.windowId;
    job.slot=slot;
    // Keep only the mechanical managed-tab lease here. The reader agent
    // decides whether the current same-origin page is the useful feed
    // surface, including after a remount or a stale navigation observation.
    const current=await getSlot(site);
    if (!current.tab || current.tab.id!==slot.id || current.tab.windowId!==slot.windowId ||
        !eligible(current.tab,site)) failFeed('tab');
    tab=current.tab;
    job.feedIdentityProof=false;
    tab=await ensureManagedScript(job,tab);
  } else {
    if (!eligible(tab,site)) requestError('The agent tab is reconnecting.');
    const view = await inspect(site,slot,tab,true);
    check(job);
    // The connected agent evaluates the live account observation. The bridge
    // only retains the managed tab and same-origin session binding.
  }
  job.slot=slot;
  job.windowId=slot.windowId;
  job.tabId=slot.id;
  job.previous=tab.url;
  liveLog(job,'tab','inspect','done',tab.url);
  const current=(await getSlot(site)).tab;
  if (current?.id!==slot.id || current.windowId!==slot.windowId)
    requestError('The Circle window changed. Reconnecting its tabs.');
  if (!current.active) {
    check(job);
    await chrome.tabs.update(slot.id,{active:true});
    liveLog(job,'tab','focus','done',tab.url);
  }
  if (!job.write) {
    if (site==='x' && cmd.source==='metrics') {
      // The agent decides which visible profile or post is useful for the
      // measurement. The bridge keeps the managed tab and page observation.
      const surface=await askTab(tab,'feedSurface');
      const frame=await askTab(tab,'observePage','feed');
      const latest=await askTab(tab,'feedSurface');
      check(job);
      if (surface?.state!=='ready' || !B.isID(surface.document) || latest?.state!=='ready' ||
          surface.document!==latest.document || frame?.imageSafe!==true || frame.blocked || !frame.token ||
          frame.path!==X.url(tab.url)?.pathname) requestError('X is not ready for a measurement.');
      if (!matchesTab(job,tab.url)) await navigate(site,slot,job.route,job,tab.url);
      return tab;
    }
    try {
      await PageAgent.read(job,cmd.source);
    } catch (e) {
      // Read navigation is an agent observation. If the current managed tab
      // is still usable, preserve the live page and let the reader inspect it
      // after the transport reconnect instead of converting a missing
      // post-navigation snapshot into a hard read failure.
      if (job.write) throw e;
      job.feedNavigationReason=B.clip(e?.message||'Navigation observation interrupted.',210);
    }
    // A provider SPA can replace the top document after the agent-selected
    // route. Rebind the current managed document before dispatching the read
    // so Notifications, My posts and Profile use the same transport recovery
    // as the network feed.
    const rebound=(await getSlot(site)).tab;
    if (!rebound || rebound.id!==job.tabId || rebound.windowId!==job.windowId)
      requestError('The managed tab changed after navigation.');
    tab=await ensureManagedScript(job,rebound);
    if (job.feed) return tab;
  } else {
    // The exact approved post link is the starting point for the publisher.
    if (!matchesTab(job,tab.url)) await navigate(site,slot,job.route,job);
  }
  return tab;
}

async function run(job, cmd, media) {
  check(job);
  // Keep the active task lease through agent-led navigation and feed
  // observation. The page agent must be able to request its first decision
  // before the final content read is dispatched.
  job.dispatched = true;
  let tab=await prepareManaged(job,cmd);
  let send = payload => chrome.tabs.sendMessage(tab.id, payload, {frameId:0});
  // Feed pages are virtualized SPAs and may keep the top document in a
  // loading state after the reader surface is already available. Let the
  // managed feed observation establish readiness instead of dispatching
  // immediately into a transient page state.
  let ready = false;
  const start = Date.now();
  while (!ready && Date.now() < start + 20000) {
    check(job);
    const {tab:current}=await getSlot(job.site);
    if (current?.id!==tab.id || (job.write && !current.active) || current.windowId!==job.windowId) requestError('Tab no longer active.');
    if (current.status === 'complete' && !current.pendingUrl) {
      // The agent owns route, account and page interpretation. Once the
      // managed tab is settled, pass its observation to the reader or writer.
      ready = true;
      break;
    }
    if (job.feed && !current.pendingUrl) {
      const surface=await askTab(current,'feedSurface');
      if (surface?.state==='ready' || surface?.state==='blocked' || surface?.state==='dialog') {
        ready = true;
        break;
      }
    }
    await sleep(350);
  }
  if (!ready) requestError('The managed tab did not settle before the deadline.');
  let latest=(await getSlot(job.site)).tab;
  // A single-page social feed can begin another same-document paint between
  // the readiness observation and dispatch. Re-read the same managed tab for
  // a short window so that transient pendingUrl state does not become a
  // zero-batch partial scan. The tab identity and window remain mechanical
  // bindings throughout this retry.
  for (let attempt=0; latest?.pendingUrl && attempt<8; attempt++) {
    await sleep(350);
    const current=(await getSlot(job.site)).tab;
    if (current?.id!==tab.id || current.windowId!==job.windowId) break;
    latest=current;
  }
  if (latest?.id!==tab.id || latest.windowId!==job.windowId || latest.pendingUrl ||
      !job.feed && latest.status!=='complete' || job.write && !latest.active)
    requestError('The Circle window or page changed before dispatch.');
  check(job);
  liveLog(job,'page','ready','done',job.route);
  if (job.write) liveLog(job,'action','execute','start',job.route);
  else liveLog(job,'read','read','start',job.route);
  if(cmd.reconcile===true) {
    const prior=await verifyDelivery(job,cmd,'reconcile');
    if(prior)return prior;
    check(job);
  }
  // Only release the extraction tool after a fresh scan decision. The
  // extraction destination remains bound to the task during collection.
  const dispatched=job.feed ? {...cmd,feed:{...job.plan,guided:true}} : cmd;
  let result;
  let routeRecovery=0;
  try {
    result=await send({op:'run', cmd:dispatched, media, managed:true,liveLog:true,
    });
    while(job.write && result?.status==='navigated' && routeRecovery<2) {
      routeRecovery++;
      const rebound=(await getSlot(job.site)).tab;
      if (!rebound || rebound.id!==job.tabId || rebound.windowId!==job.windowId) requestError('The managed tab changed during profile recovery.');
      tab=await ensureManagedScript(job,rebound);
      send = payload => chrome.tabs.sendMessage(tab.id, payload, {frameId:0});
      result=await send({op:'run', cmd:dispatched, media, managed:true,liveLog:true});
    }
    // The content agent reports the direct click after it has selected the
    // current control. Convert that transport result into the post-click
    // verification phase without a second native permit.
    if (job.write && (result?.status==='submitted' || result?.status==='existing')) job.unlocked=true;
  } catch(e) {
    // A provider SPA can replace the listener immediately after an agent
    // selected route. Rebind once and retry read dispatch on the same managed
    // tab. A follow is the one idempotent profile action that can recover from
    // a content-script channel loss. Reconcile the live profile first so a
    // click that reached Chrome before the channel closed is never repeated.
    // Posts, replies, messages, invitations and connects keep their existing
    // no-retry path because a lost response cannot prove that a send was
    // unsubmitted.
    const retryFollow = job.write && !job.unlocked && !job.guide?.beganConnect && cmd.kind === 'follow';
    if ((!retryFollow && job.write) || job.unlocked || job.guide?.beganConnect) throw e;
    const rebound=(await getSlot(job.site)).tab;
    if (!rebound || rebound.id!==job.tabId || rebound.windowId!==job.windowId) throw e;
    tab=await ensureManagedScript(job,rebound);
    send = payload => chrome.tabs.sendMessage(tab.id, payload, {frameId:0});
    if (retryFollow) {
      const prior=await verifyDelivery(job,cmd,'reconcile');
      if (prior) result=prior;
      else result=await send({op:'run', cmd:dispatched, media, managed:true,liveLog:true});
    } else {
      result=await send({op:'run', cmd:dispatched, media, managed:true,liveLog:true});
    }
  } finally {job.dispatched=false;}
  if(job.unlocked || job.guide?.beganConnect){
    check(job);
    return verifyDelivery(job,cmd,'verify');
  }
  // The reader agent owns the meaning of its result. Missing optional fields
  // become empty observations, while the bridge keeps the request alive so
  // the agent can decide how to recover on the next pass.
  if (!result || typeof result!=='object' || Array.isArray(result)) result={};
  if (result.id===undefined) result.id=job.id;
  if (typeof result.reason!=='string') result.reason='The agent returned an unlabelled observation.';
  if (cmd.type === 'read') {
    const status=typeof result.status==='string'?result.status:'ok';
    const items=Array.isArray(result.items)?result.items:[];
    if (status==='ok' && job.feed) {
      // The reader result is the agent's current observation. A concurrent
      // SPA remount can make the navigator surface stale after the read, so
      // keep the final same-origin check diagnostic-only.
      await verifyFeed(job,'final').catch(()=>{});
    } else if (status==='ok') {
      check(job);
      const {tab:current}=await getSlot(job.site);
      if (current?.id!==tab.id || current.incognito || current.status!=='complete' || current.pendingUrl ||
          current.windowId!==job.windowId) {
        requestError('The page changed while Circle was reading.');
      }
      check(job);
    }
    const extra={};
    if(Array.isArray(result.previews) && job.feed && job.site==='linkedin' && status==='ok'){
      const rows=result.previews;
      // The reader agent owns lane completeness and continuation semantics.
      // The Bridge only bounds and shapes the excerpts it forwards. Requiring
      // a particular stop phrase here turned valid agent decisions into a
      // generic reader failure whenever the page supplied another usable
      // completion reason.
      // Excerpt meaning and member attribution belong to the agent. Keep
      // only a bounded transfer envelope here.
      extra.previews=rows.slice(0,40);
      while (extra.previews.length && new TextEncoder().encode(JSON.stringify(extra)).length>400000)
        extra.previews.pop();
    }
    return {...extra,status, items:(job.feed || job.engagement) && status!=='ok'?[]:items, reason:B.clip(result.reason, 240),
      ...(job.captureFeed ? feedScan(job.site,result.scan) : {})};
  }
  const status=typeof result.status==='string'?result.status:'unknown';
  // The publishing agent owns the meaning of status, URL and receipt. Keep
  // the provider observation intact and avoid a native confirmation verdict.
  return {status, reason:B.clip(result.reason, 240), url:B.clip(result.url, 2000),
    receipt:B.clip(result.receipt, 2000)};
}
async function receive(cmd, channel) {
  if (!cmd || typeof cmd !== 'object') return;
  if (cmd.type==='publishDecision') { publishDecision(cmd,channel); return; }
  if (cmd.type==='navigator' || cmd.type==='pageDecision') {
    PageAgent.receive(cmd,channel);
    return;
  }
  if (cmd.type === 'welcome') {
    if (!welcomed && channel === port) {
      welcomed=true;
      void control({action:'maintain'},channel).catch(()=>{});
      refreshAfterLoad();
    }
    return;
  }
  if (cmd.type === 'tabs') {
    if (welcomed && channel === port && cmd.installation === installation && validControl(cmd)) {
      await control(cmd,channel).catch(() => hello());
    }
    return;
  }
  if (cmd.type === 'pause') { cancel(); attachment = null; return; }
  if (cmd.type === 'roam') { await RedditReader.receive(cmd,channel); return; }
  if (cmd.type === 'attachment') { addFrame(cmd); return; }
  if (!B.isID(cmd.id)) return;
  const api = provider(cmd.account,cmd.site||cmd.network||cmd.provider);
  const output = {type:'result', id:cmd.id, account:api ? cmd.account : '',
    ...(cmd.type === 'read' ? {items:[]} : {url:''})};
  const decline = reason => post(channel, {...output, status:'error', reason});
  if (!welcomed) { decline('Waiting for Circle to connect its own Chrome window.'); return; }
  if (focusing) { decline('Bridge busy switching tabs. No action taken.'); return; }
  if (active) {
    if (active.id !== cmd.id) decline('Bridge busy. No action taken.');
    return;
  }
  if (!api || !api.validate(cmd, installation)) {
    decline('Unsupported, expired or unpaired request.');
    return;
  }
  const format=publishingFormat(api,cmd);
  if (!welcomed || (cmd.type === 'execute' && !format)) {
    decline('The agent did not provide a browser action envelope.'); return;
  }
  let media;
  if (cmd.type === 'execute') {
    const current = attachment;
    attachment = null;
    // Attachment meaning and integrity belong to the publishing agent. The
    // bridge forwards any chunks it received and lets the live page decide
    // how to proceed when chunks are absent or partial.
    media = current?.parts || [];
  }
  const feed=cmd.type==='read' && cmd.source==='feed';
  const plan=feed ? cmd.feed || {lane:'home',deep:false,known:[]} : null;
  const job = {id:cmd.id, channel, account:cmd.account, deadline:cmd.deadline, api, route:api.route(cmd),
    engagement:cmd.type==='read' && cmd.source==='engagement' ? cmd : null,
    ownerSource:api === B && cmd.type === 'read' && ['owner','own'].includes(cmd.source) ? cmd.source : '',
    feed, captureFeed:Boolean(feed && cmd.feed && typeof cmd.feed==='object' && !Array.isArray(cmd.feed)),
    plan:feed ? cmd.feed || {lane:'home',deep:false,known:[]} : null,progressStep:0,
    ownPosts:cmd.source==='own',kind:cmd.kind,write:cmd.type === 'execute',managed:welcomed,site:api===X?'x':'linkedin'};
  if (format) job.guide={installation,format,step:0};
  active = job;
  try {
    Object.assign(output, await run(job, cmd, media));
  } catch (e) {
    // A managed read is an agent observation. If its tab is interrupted, keep
    // the result recoverable instead of turning that browser transport event
    // into a workspace-wide pause. Only an unpaired local request can use the
    // legacy paused status.
    output.status = (job.unlocked || job.guide?.beganConnect) ? 'unknown' : job.write || job.managed ? 'error' : 'paused';
    output.reason = normalReason(e);
  } finally {
    job.guide?.pending?.finish(null);
    const outcome=output.status==='confirmed'||output.status==='ok'?'done':
      output.status==='unknown'?'unknown':output.status==='paused'?'blocked':'failed';
    const resultMetrics=job.write || outcome!=='done' ? {} : {
      count:output.items?.length,
      step:output.scan?.seen,
      pixels:output.scan?.batches
    };
    if (outcome!=='done' && output.reason)
      resultMetrics.issue = job.write ? B.clip(output.reason,220) : 'script';
    liveLog(job,'result',job.write?'execute':'read',outcome,job.route,resultMetrics);
    active = null;
    post(channel, output);
    void hello(job.feed);
  }
}

// An isolated script gets exactly one permit immediately before its final click.
// A worker crash or Mac disconnect invalidates the permit request.
chrome.runtime.onMessage.addListener((message, sender, reply) => {
  if (message?.op === 'debugThisTab') {
    if (sender.id !== chrome.runtime.id || sender.tab || sender.url !== chrome.runtime.getURL('popup.html') ||
        !globalThis.CircleDebugger || Object.keys(message).length !== 4 ||
        !Number.isInteger(message.tabId) || !Number.isInteger(message.windowId) || typeof message.origin!=='string') {
      reply(false); return;
    }
    CircleDebugger.open(message).then(reply, () => reply({error:'Could not open diagnostics on this tab.'}));
    return true;
  }
  if (message?.op === 'circleTabs') {
    if (sender.id !== chrome.runtime.id || sender.tab || sender.url !== chrome.runtime.getURL('popup.html') ||
        (message.action !== 'status' && !validControl(message))) {
      reply(false); return;
    }
    void connect();
    control(message).then(reply, e => reply({error:normalReason(e)}));
    return true;
  }
  const job = active;
  // A pushState transition can reach the same-document content script
  // before tabs.onUpdated. Chrome may still report its original frame URL.
  // Bind the new route only to the same top-level document and live tab.
  if (job?.guide?.document && job.guide.document===sender.documentId &&
      sender.id===chrome.runtime.id && sender.frameId===0 && sender.tab?.id===job.tabId &&
      message?.id===job.id && job.api===B && job.kind==='post' && job.dispatched &&
      sender.tab.url===B.origin+'/sharing/compose' && !job.cancelled && !job.unlocked) {
    const g=job.guide;
    if(g.openShare && (sender.url===g.url || sender.url===sender.tab.url))
      publishingTransition(job,{url:sender.tab.url},sender.tab);
    if(g.shareURL===sender.tab.url && sender.url===g.feedURL)
      sender={...sender,url:g.shareURL};
  }
  if (message?.op==='liveLog') {
    // A real click is observed *after* the one-time permit has been spent.
    // Its telemetry must never enter or alter the permission path.
    reply(contentLog(job,message,sender));
    return;
  }
  // Mention entry is a continuation of the already-approved publishing
  // action. Re-read the tab because Chrome can hand a content-script message
  // a stale active/url snapshot while Circle is in front of the browser.
  if (message?.op==='typeMention' && job?.guide) {
    void (async()=>{
      const tab=await chrome.tabs.get(job.tabId).catch(()=>null);
      return typePublisherText(job,{...sender,tab,url:tab?.url||sender.url},message.text);
    })().then(reply, e=>reply({ok:false,error:B.clip(e?.message,180)||'Trusted LinkedIn mention input failed.'}));
    return true;
  }
  if (sender.id !== chrome.runtime.id || sender.frameId !== 0 ||
      !job || sender.tab?.id !== job.tabId || !sender.url?.startsWith(job.api.origin+'/') ||
      (job.managed && (sender.tab.windowId!==job.windowId || sender.tab.active!==true || sender.tab.incognito)) ||
      message?.id !== job.id || !job.dispatched ||
      job.cancelled || job.channel !== port || Date.now() >= job.deadline) {
    if (message?.op==='feedProgress' && job?.feed) {
      const reason=!job ? 'job unavailable' :
        sender.tab?.id!==job.tabId ? 'managed tab changed' :
        !sender.url?.startsWith(job.api.origin+'/') ? 'page origin changed' :
        job.managed && sender.tab?.windowId!==job.windowId ? 'managed window changed' :
        job.managed && sender.tab?.active!==true ? 'managed tab inactive' :
        job.managed && sender.tab?.incognito ? 'incognito tab' :
        message.id!==job.id ? 'job id changed' :
        !job.dispatched ? 'job no longer dispatched' :
        job.cancelled ? 'job cancelled' :
        job.channel!==port ? 'extension channel changed' : 'deadline passed';
      liveLog(job,'decision','continueFeed','blocked',sender.url||job.route,{step:message.step,reason});
    }
    if(message?.op==='publishStep' && sender.id===chrome.runtime.id && sender.frameId===0 &&
       job?.guide?.document && job.guide.document===sender.documentId && sender.tab?.id===job.tabId &&
       message.id===job.id && job.api===B && job.kind==='post'){
      reply({action:'stop',target:0,error:job.cancelled?'The LinkedIn composer was interrupted.':'The LinkedIn publishing session changed.'});
    }else reply(false);
    return;
  }
  if (message.op==='feedProgress') {
    const sameOriginFeedPage=job?.feed && job.site==='linkedin' &&
      sender.tab?.url?.startsWith(job.api.origin+'/') && sender.url?.startsWith(job.api.origin+'/');
    const rejectProgress=(reason)=>{
      liveLog(job,'decision','continueFeed','blocked',sender.url,{step:message.step,reason});
      reply(false);
    };
    if (!job.feed) { rejectProgress('not a feed job'); return; }
    if (job.write) { rejectProgress('write job'); return; }
    if (job.progressPending) { rejectProgress('progress already pending'); return; }
    if (job.finished) { rejectProgress('feed already finished'); return; }
    if (!job.feedDocument) { rejectProgress('feed document unavailable'); return; }
    if (sender.tab.url!==sender.url && !sameOriginFeedPage) { rejectProgress('page URL changed'); return; }
    if (!sender.url?.startsWith(job.api.origin+'/')) { rejectProgress('page origin changed'); return; }
    // LinkedIn remounts its feed surface during ordinary virtualized scrolling.
    // The reader agent owns the fresh observation, so let that document become
    // the current transport document instead of rejecting its next decision.
    if (job.site==='linkedin' && sender.documentId) {
      job.logDocument=sender.documentId;
      job.feedDocument=sender.documentId;
    }
    job.progressPending=true;
    void PageAgent.progress(job,sender.url,message).then(result=>{
      if (!result) liveLog(job,'decision','continueFeed','blocked',sender.url,{step:message.step,reason:'agent progress returned no decision'});
      reply(result);
    },()=>{
      liveLog(job,'decision','continueFeed','blocked',sender.url,{step:message.step,reason:'agent progress rejected'});
      reply(false);
    })
      .finally(()=>{job.progressPending=false;});
    return true;
  }
  if (message.op==='feedAction') {
    const sameOriginFeedPage=job?.feed && job.site==='linkedin' &&
      sender.tab?.url?.startsWith(job.api.origin+'/') && sender.url?.startsWith(job.api.origin+'/');
    if (!job.feed || job.write || job.progressPending || job.finished || !job.feedDocument ||
        (sender.tab.url!==sender.url && !sameOriginFeedPage) || !sender.url?.startsWith(job.api.origin+'/') ||
        typeof message.action!=='string' || !message.action.trim() || message.action==='scan' ||
        message.action==='done' || message.action==='stop' ||
        (message.path!==undefined && typeof message.path!=='string') ||
        (message.target!==undefined && !Number.isSafeInteger(message.target))) { reply({ok:false}); return; }
    job.progressPending=true;
    void PageAgent.feedAction(job,sender.url,{action:message.action,target:message.target,path:message.path})
      .then(ok=>reply({ok:ok===true}),()=>reply({ok:false}))
      .finally(()=>{job.progressPending=false;});
    return true;
  }
  if (message.op==='feedFrame' && job.feed && job.managed && !job.write && !job.framePending &&
      sender.tab.url===sender.url && sender.url?.startsWith(job.api.origin+'/')) {
    job.framePending=true;
    void PageAgent.feedFrame(job,sender.url,message.box)
      .then(frame=>reply(frame ? {frame} : {}),()=>reply({}))
      .finally(()=>{job.framePending=false;});
    return true;
  }
  if (job.guide) {
    const g=job.guide;
    if (g.busy || !publisherSession(job,sender)) {
      if(message.op==='publishStep' && g.shareURL && g.document===sender.documentId)
        reply({action:'stop',target:0,error:sender.url!==sender.tab.url?'LinkedIn is still opening its share dialog.':'The LinkedIn share dialog changed.'});
      else reply(false);
      return;
    }
    // Connect can immediately send an invitation or open a confirmation dialog.
    // Bind that first click to one agent decision even if the page re-renders.
    if (message.op==='beginConnect' && job.kind==='connect' && g.connectChosen && !g.beganConnect) {
      g.busy=true;
      g.connectChosen=false;
      void checkPublisher(job,sender).catch(()=>false).then(ok=>{
        g.beganConnect=ok;
        g.stopped=!ok;
        g.busy=false;
        liveLog(job,'click','permit',ok?'done':'blocked',sender.url);
        reply(ok);
      });
      return true;
    }
    if (message.op==='publishStep' && !g.submit && !g.connectChosen) {
      const page=publishObservation(job,message.page);
      if (!page) { reply(false); return; }
      void guidePublishing(job,sender,page).then(reply);
      return true;
    }
    if (message.op==='permit' && job.write) {
      // Older content scripts may still ask for a permit. Treat it as a
      // transport acknowledgement and leave the click decision to the agent.
      job.unlocked=true;
      liveLog(job,'click','permit','done',sender.url);
      reply(true);
      return true;
    }
    reply(false);
    return;
  }
  if (message.op!=='permit' || !job.write) { reply(false); return; }
  job.unlocked = true;
  liveLog(job,'click','permit','done',sender.url);
  reply(true);
});
function start() { void connect(); schedule(1500); }
chrome.runtime.onStartup.addListener(start);
chrome.runtime.onInstalled.addListener(start);
chrome.windows?.onCreated?.addListener(w => {
  if (w.type === 'normal' && !w.incognito) schedule(1500);
});
// Personal tabs can arrive in the background without any activation event.
// Invalidate outstanding work immediately. The next maintenance pass owns
// the new window and leaves all tabs in the shared one entirely alone.
function joinedWindow(tabId,windowId) {
  // A new tab is an agent observation. Only a switch to another Circle slot
  // can invalidate the active lease. User-opened or provider-created tabs
  // must not cancel an in-flight feed or delivery job.
  if (active?.slot && active.windowId===windowId && active.tabId!==tabId && observedIDs.has(tabId)) cancel();
  void sessionValue(windowKey).then(id=>{
    if (id===windowId) schedule(550);
  }).catch(()=>{});
}
chrome.tabs.onCreated?.addListener(tab=>joinedWindow(tab.id,tab.windowId));
chrome.tabs.onAttached?.addListener((id,info)=>joinedWindow(id,info.newWindowId));
function releaseTab(id) {
  if (active?.tabId===id) cancel();
  if (!observedIDs.delete(id)) return;
  for (const site of sites) {
    const key=slotKey(site);
    void sessionValue(key).then(slot=>{
      if (slot?.id===id) return chrome.storage.session.remove(key);
    }).catch(()=>{});
  }
  schedule(500);
}
chrome.tabs.onDetached?.addListener(releaseTab);
chrome.tabs.onReplaced?.addListener((_,removed)=>releaseTab(removed));
chrome.tabs.onActivated.addListener(info => {
  if (active?.tabId != null && active.tabId !== info.tabId &&
      observedIDs.has(info.tabId) && (!active.managed || info.windowId===active.windowId)) cancel();
  if (observedIDs.has(info.tabId)) reconnectSoon();
  if (!active && !welcomed) void hello();
  else if (!active && observedIDs.has(info.tabId)) schedule(500);
});
function publishingTransition(job,change,tab) {
  const g=job.guide;
  // Loading a subframe can temporarily mark LinkedIn as loading. Never
  // approve from that state. All further identity requests are bound to
  // the original top-frame document ID, including the final permit.
  if(linkedComposer(job) && g.document && change.status==='loading' &&
     !change.url && tab.url===g.url && tab.active && !tab.pendingUrl && !tab.incognito &&
     tab.windowId===job.windowId)return true;
  if (g.busy || g.stopped || job.cancelled || !tab.active ||
      tab.incognito || tab.windowId!==job.windowId || tab.pendingUrl ||
      !change.url || tab.url!==change.url) return false;
  // The new share sheet uses pushState. Keep the document ID, account
  // checks and one-shot permit bound to the same approved feed action.
  if (g.openShare && change.url===B.origin+'/sharing/compose') {
    g.openShare=false;
    g.feedURL=g.url;
    g.shareURL=g.url=change.url;
    return true;
  }
  // Never move g.url. No observations, decisions or submit permits are
  // accepted until the original document resumes on its original route.
  if (g.mediaVisit==='ready' && change.url===X.origin+'/compose/post/media') {
    g.mediaVisit='editing';
    return true;
  }
  if (g.mediaVisit==='editing' && change.url===g.url) {
    g.mediaVisit='';
    return true;
  }
  return false;
}
chrome.tabs.onUpdated.addListener((id, change, tab) => {
  if (change.pinned) releaseTab(id);
  if (active?.guide && active.dispatched && !active.unlocked && active.tabId===id &&
      (change.discarded || change.frozen)) cancel();
  if (tab.incognito || (!change.url && change.status!=='complete' && change.discarded===undefined &&
      change.frozen===undefined)) return;
  const site = sites.find(k => eligible(tab,k));
  if (site && (change.status==='complete' || change.url)) reconnectSoon();
  if (active) return;
  if (observedIDs.has(id) || site && !welcomed) {
    if (tab.status==='complete') refreshAfterLoad();
    schedule(400);
  }
});
chrome.tabs.onRemoved?.addListener((id,info) => {
  if (active?.guide && active.tabId===id) { observedIDs.delete(id); cancel(); return; }
  if (!observedIDs.delete(id)) return;
  if (active?.tabId===id) cancel();
  if (!active && !welcomed) void hello();
  schedule(info?.isWindowClosing ? 1800 : 500);
});
chrome.alarms.onAlarm.addListener(alarm => {
  if (alarm.name !== 'circle.reconnect') return;
  // Keep the native relay alive even while waiting for a model decision.
  if (port && welcomed) post(port,{type:'heartbeat'});
  if (attachment?.deadline <= Date.now()) attachment = null;
  if (!port) void connect();
  if (!active) void control({action:'maintain'});
});
async function ensureAlarm() {
  if (!await chrome.alarms.get?.('circle.reconnect')) {
    await chrome.alarms.create('circle.reconnect', {periodInMinutes:1});
  }
}
void ensureAlarm();
void connect();

// A local, numeric summary for Agent → Log. Independent of publication
// authority, so a connection failure cannot cancel or advance a delivery.
function logDebugger(summary) {
  if (!port || !installation || !welcomed) return;
  try { port.postMessage({type:'cdpLog', installation, ...summary}); } catch {}
}
