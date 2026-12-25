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

// Choose the protocol by the approved identity, never by the destination
// supplied in a command. Independent host checks prevent cross-site dispatch.
function provider(account) {
  if (account && B.profile(account) === account) return B;
  if (account && X.profile(account) === account) return X;
  return null;
}
function matchesTab(job, raw) {
  if (typeof raw !== 'string' || !raw.startsWith(job.api.origin + '/')) return false;
  if (job.guide?.shareURL && job.guide.shareURL===raw && job.guide.document) return true;
  if (job.engagement) return job.api.engagementRoute(raw,job.engagement);
  const current = job.api.url(raw);
  if (!current) return false;
  if (job.api === X) {
    // X may redirect handles to their display casing.
    return !current.search && !current.hash &&
      current.origin + current.pathname.replace(/\/$/,'').toLowerCase() === job.route;
  }
  if (job.feed) return isFeed('linkedin',raw);
  if (job.ownerSource) return B.ownerRoute(raw,job.ownerSource,job.account);
  return current.origin + current.pathname === job.route;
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
  return profile ? (profile===job.account && job.ownPosts ? 'own' : 'profile') : 'other';
}
function liveLog(job,event,action,status,url,metrics={}) {
  try {
    if (!job || !job.managed || job!==active || !welcomed || !port || !installation ||
        job.channel!==port || !job.slot || job.slot.id!==job.tabId || job.slot.windowId!==job.windowId ||
        !PageAgent.matchesPair(job.site,job.account) || (job.cancelled && event!=='result')) return false;
    const packet={type:'liveLog',installation,site:job.site,event,action,status,page:logPage(job,url||job.route)};
    if (job.ownerSource && matchesTab(job,url||job.route)) packet.page=job.ownerSource;
    if (metrics.issue && event==='result') packet.issue=metrics.issue;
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
      (job.guide?.document && job.guide.document!==sender.documentId) ||
      (job.write && tab.active!==true) || (job.logDocument && job.logDocument!==sender.documentId)) return false;
  const {event,action,status,count,pixels}=m;
  if (!contentEvents.get(event)?.includes(action) ||
      !['start','done','info','blocked','failed','unknown'].includes(status) ||
      (count!==undefined && (!Number.isSafeInteger(count) || count<0 || count>1000000)) ||
      (pixels!==undefined && (event!=='scroll' || !Number.isSafeInteger(pixels) || Math.abs(pixels)>1000000)) ||
      (event==='batch' && job.write) ||
      (event==='click' ? !job.write || !job.unlocked || job.clickLogged : job.unlocked)) return false;
  if (sender.documentId) job.logDocument=sender.documentId;
  const now=Date.now();
  const rate=job.logRate ??= {from:now,n:0,last:new Map()};
  if (now-rate.from>=1000) {rate.from=now;rate.n=0;}
  const key=event+'|'+action+'|'+status;
  if (event==='click') job.clickLogged=true;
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
    if (probe?.signedOut) return {tab,state:'signedOut'};
    if (probe?.conflict) return {tab,state:'conflict'};
    if (probe?.account && api.profile(probe.account) === probe.account) {
      return {tab, state:'ready', account:probe.account};
    }
    if (probe?.account === '' && tab.status !== 'loading') return {tab,state:'unidentified'};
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
  const temp=active?.reddit;
  if (!tabs.length || tabs.some(t=>t.incognito || t.windowId!==id || t.pinned ||
    !live.some(s=>s.id===t.id) && !(temp && !temp.taken && temp.windowId===id && t.id===temp.id))) return null;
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
  if (job?.feed) {
    if (loginPath(site,current.url) || current.pendingUrl && loginPath(site,current.pendingUrl)) failFeed('login');
    if (!from || current.pendingUrl || current.url!==from) failFeed('changed');
  }
  if (from && (current.pendingUrl || current.url!==from)) requestError('The agent page changed.');
  liveLog(job,'navigate','visit','start',url);
  await chrome.tabs.update(slot.id,{url});
  delete slot.confirmed;
  delete slot.accountLink;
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
const loginPath = (site, url) =>
  /^\/(?:authwall|login|uas\/login|checkpoint|challenge|i\/flow)(?:\/|$)/i.test(service(site).url(url)?.pathname || '');
const report = (state, account='') => ({state,account});
async function inspect(site, slot, tab, discover, feed) {
  if (tab.frozen || tab.discarded) return report('sleeping');
  if (tab.status==='loading' || tab.pendingUrl) return report('loading');
  if (loginPath(site,tab.url)) return report('signedOut');
  const api = service(site);
  let info = await askTab(tab,'identity');
  if (discover && info?.account === '' && !info.conflict && !info.signedOut && !info.interrupted) {
    info = await askTab(tab,'discover') || info;
  }
  if (feed) {
    // Don't erase an observed account swap or takeover if the page also
    // changes URL before the tab status check returns.
    if (info?.interrupted) return report('takeover');
    if (info?.signedOut) return report('signedOut');
    if (info?.conflict || info?.account && info.account!==feed.account) return report('conflict');
  }
  const {tab:current}=await getSlot(site);
  if (current?.id!==slot.id || current.windowId!==slot.windowId || current.incognito ||
      current.url!==tab.url || current.status==='loading' || current.pendingUrl) return report('loading');
  if (info?.signedOut) return report('signedOut');
  if (info?.conflict) return report('conflict');
  if (typeof info?.account !== 'string') return report('noScript');
  if (info.account && api.profile(info.account) === info.account) return report('ready',info.account);
  // A managed timeline must prove its actor on this very document. A
  // profile link or cached slot hint is insufficient before/after a read.
  if (feed && isFeed(site,current.url)) return {...report('unidentified'),signedIn:info.signedIn===true};
  if (!info.interrupted && slot.accountLink && await PageAgent.linkedProfile(site,slot,current)) {
    return report('ready',slot.accountLink);
  }
  // Only for the extension's own fresh /in/me/ navigation. A random open
  // profile, URL, cached account or signed-in navbar alone proves nothing.
  if (site==='linkedin' && slot.target===selfRoute && !info.interrupted &&
      info.signedIn===true && info.profileHint && B.profile(current.url)===info.profileHint &&
      (slot.confirmed ? slot.confirmed===current.url : Date.now()-slot.at < 45000)) {
    if (!slot.confirmed) {
      slot.confirmed = current.url;
      await saveSlot(site,slot);
    }
    return report('ready',info.profileHint);
  }
  return {...report('unidentified'),signedIn:info.signedIn===true};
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
  let view = await inspect(site,slot,tab,!active && !PageAgent.enabled());
  // A post-read hello can arrive between two lanes. Never replace a
  // verified account with 'discovering' while another lane is starting.
  if (restore && ['ready','unidentified'].includes(view.state) &&
      !(view.state==='ready' && !explicit && (cmd.afterFeed || PageAgent.paired(site))) &&
      PageAgent.discover(site,slot,explicit,view.state==='unidentified')) return report('discovering');
  if (!active && PageAgent.enabled() && view.state==='unidentified') view=await inspect(site,slot,tab,true);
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
  if (PageAgent.enabled() && view.state==='unidentified' && !explicit) return view;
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
  const {id, account, deadline, index, count, chunk} = frame;
  if (!B.isID(id) || frame.installation !== installation || !account ||
      !provider(account) || !Number.isSafeInteger(deadline) || deadline <= Date.now() ||
      !Number.isInteger(index) || !Number.isInteger(count) || count < 1 || count > 64 ||
      index < 0 || index >= count || typeof chunk !== 'string' || chunk.length > 524288 ||
      !/^[a-zA-Z0-9+/]+={0,2}$/.test(chunk)) return;
  if (index === 0) attachment = {id, account, deadline, count, parts:[], bytes:0};
  const media = attachment;
  if (!media || media.id !== id || media.deadline !== deadline || account !== media.account ||
      media.count !== count || index !== media.parts.length) { attachment = null; return; }
  try {
    media.bytes += atob(chunk).length;
    if (media.bytes > 12582912) { attachment = null; return; }
    media.parts.push(chunk);
  } catch { attachment = null; }
}

async function claim(cmd) {
  // Persist the single-use token before dispatch. It stays consumed across a worker crash.
  const history = (await chrome.storage.local.get('used')).used || {};
  const now = Date.now();
  for (const [id, expiry] of Object.entries(history)) if (expiry <= now) delete history[id];
  if (history[cmd.id] || Object.keys(history).length >= 512) requestError('Approval spent or unavailable.');
  history[cmd.id] = cmd.deadline;
  await chrome.storage.local.set({used:history});
}

// Model turns are subordinate to one already approved, single-use write.
// Only the observation crosses the native boundary. No DOM references,
// alternate text, click coordinates or unrecognized fields pass through.
const publishingActions = new Set(['connect','open','focus','inspect','type','deduplicate','attach','submit','wait','scroll','close']);
// Derive the task from the Mac's validated envelope. In particular, an
// author link uses a comment on the verified parent, never a new post.
function publishingFormat(api,cmd) {
  if (cmd.type!=='execute' || !Number.isSafeInteger(cmd.approved) || cmd.approved<=0 ||
      cmd.approved>Date.now()+1000 || cmd.approved>=cmd.deadline) return '';
  if (cmd.kind==='post') return cmd.publish?.Kind || 'image';
  if (cmd.kind==='comment') return api===X && cmd.thread===true ? 'thread' : 'comment';
  if (api===X && cmd.kind==='follow') return 'follow';
  if (api===B && ['reply','message','invitation','connect','reaction'].includes(cmd.kind)) return cmd.kind;
  return '';
}
const publishingText = (s,n) => typeof s==='string' && s.length<=n*2 && s.trim().length>0 &&
  Array.from(s).length<=n && !/[\x00-\x08\x0b\x0c\x0e-\x1f\x7f]/.test(s);
function publishObservation(job,page) {
  const guide=job.guide;
  if (!page || page.site!==job.site || page.format!==guide.format ||
      page.step!==guide.step+1 || page.step>16 || !publishingText(page.summary,1800) ||
      !Array.isArray(page.history) || page.history.length!==guide.step ||
      !page.history.every(s=>publishingText(s,180)) || !Array.isArray(page.options) ||
      page.options.length<1 || page.options.length>24) return null;
  const seen=new Set(), options=[];
  for (const o of page.options) {
    if (!o || !Number.isInteger(o.id) || o.id<1 || o.id>100 || seen.has(o.id) ||
        (job.kind!=='post' && o.action==='attach') ||
        (o.action==='deduplicate' && !(guide.judgment && job.site==='x' && job.kind==='comment')) ||
        (o.action==='connect' && (job.kind!=='connect' || guide.beganConnect)) ||
        !publishingActions.has(o.action) || !publishingText(o.label,240)) return null;
    seen.add(o.id);
    options.push({id:o.id,action:o.action,label:o.label});
  }
  if(guide.judgment && !publishingText(page.evidence,22000))return null;
  return {site:job.site,format:guide.format,step:page.step,summary:page.summary,options,history:[...page.history],
    ...(guide.judgment ? {evidence:page.evidence,doubleCheck:page.doubleCheck===true}: {})};
}
function samePublisher(job,sender) {
  const g=job.guide;
  return !!g && !g.stopped && job===active && job.managed && job.write && job.dispatched &&
    job.channel===port && welcomed && installation===g.installation && !job.cancelled &&
    !job.unlocked && Date.now()<job.deadline && sender.url===sender.tab.url &&
    (!g.document || g.document===sender.documentId) &&
    (!g.url || g.url===sender.url) && PageAgent.matchesPair(job.site,job.account);
}
const linkedComposer=job=>job.api===B && ['post','comment','reply'].includes(job.kind);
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
  if (!linkedComposer(job) || !/^@[\p{L}\p{M}\p{N}.'’\-]+(?: [\p{L}\p{M}\p{N}.'’\-]+){0,5}$/u.test(value)) return false;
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
  const pinned=tab=>samePublisher(job,sender) && tab?.id===job.tabId && tab.windowId===job.windowId &&
    tab.active===true && !tab.incognito && !tab.discarded && !tab.frozen && !tab.pendingUrl &&
    tab.url===sender.url && matchesTab(job,tab.url);
  const current=tab=>pinned(tab) && tab.status==='complete';
  const documentId=linkedComposer(job) && job.guide.document || undefined;
  const settle=async()=>{
    let pair=await getSlot(job.site);
    for(let i=0;documentId && i<45 && pinned(pair.tab) && pair.tab.status==='loading';i++){
      await sleep(220);
      pair=await getSlot(job.site);
    }
    return pair;
  };
  const {tab,slot}=await settle();
  if (slot?.id!==job.tabId || !current(tab)) {
    job.guide.failure=pinned(tab) && tab.status==='loading'?'The publishing tab was still loading before the account check.':'The publishing tab changed before the account check.';
    return false;
  }
  let info=await askTab(tab,'identity',null,documentId);
  // The LinkedIn feed can briefly remount its profile after returning
  // from recent activity. Wait only before the very first composer step.
  if (job.api===B && job.kind==='post' && !job.guide.step && isFeed(job.site,tab.url)) {
    for(let i=0;i<4 && info && !info.account && !info.signedOut && !info.conflict && !info.interrupted;i++){
      await sleep(250);
      if(!current((await getSlot(job.site)).tab))return false;
      info=await askTab(tab,'identity',null,documentId);
    }
  }
  if (!info || info.account!==job.account || info.signedOut || info.conflict || info.interrupted) {
    job.guide.failure=!info?'The publishing account check timed out.':
      info.interrupted?'The publishing tab was interrupted.':
      !info.account && !info.conflict && !info.signedOut?'The publishing page no longer shows the paired account.':'The publishing account changed.';
    return false;
  }
  const latest=await settle();
  job.guide.failure='The publishing tab changed after the account check.';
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
    if (!await checkPublisher(job,sender)) requestError(g.failure||'Publishing tab or account changed.');
    const answer=await askPublisher(job,page);
    if (!answer) requestError('The publishing agent did not respond in time.');
    if (answer.error) requestError(typeof answer.error==='string' && B.clip(answer.error,180) || 'Invalid publishing response.');
    // Keep an unexplained model stop distinct from a failed request. The
    // content script may have a more useful, local composer warning.
    if (answer.action==='stop' && answer.target===0) {
      g.stopped=true;
      return {action:'stop',target:0};
    }
    const option=page.options.find(o=>o.id===answer.target && o.action===answer.action);
    if (!option) requestError('The agent did not select a current composer action.');
    if (!await checkPublisher(job,sender)) requestError(g.failure||'Publishing tab or account changed.');
    g.step=page.step;
    g.openShare=job.site==='linkedin' && job.kind==='post' && option.action==='open' &&
      g.document && isFeed('linkedin',g.url) && !g.shareURL;
    // X opens its single-image description editor via same-document
    // navigation. Only an approved attachment can start this round trip.
    g.mediaVisit=option.action==='attach' && job.site==='x' && g.format==='image' &&
      g.document && g.url===home('x') ? 'ready' : '';
    g.connectChosen=option.action==='connect';
    g.submit=option.action==='submit';
    return {action:option.action,target:option.id};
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
  const parsed=job.api.url(url);
  return !!parsed && CircleReadPath(parsed.pathname+parsed.search);
}
async function evidenceTab(job,expected,from) {
  const until=Math.min(job.deadline-250,Date.now()+(job.api===B?20000:9500));
  do {
    check(job);
    const {tab,slot}=await getSlot(job.site);
    if(slot?.id!==job.tabId || tab?.windowId!==job.windowId || !eligible(tab,job.site) || !tab.active ||
       !PageAgent.matchesPair(job.site,job.account) || !welcomed || job.guide.installation!==installation ||
       loginPath(job.site,tab.url)) requestError('The verification tab changed.');
    if(tab.status==='complete' && !tab.pendingUrl && !tab.discarded && !tab.frozen &&
        (!expected || tab.url===expected || (from && tab.url!==from) || (job.api===X && (X.profile(tab.url)===expected || X.status(tab.url)===expected)) ||
          (job.api===B && (B.activity(tab.url)===expected || B.ownerRoute(expected,'own',job.account) && B.ownerRoute(tab.url,'own',job.account))))) {
      if(!evidenceRoute(job,tab.url))requestError('The page is outside this delivery.');
      let info=await askTab(tab,'identity');
      if(job.api===B && info && !info.account && !info.interrupted && !info.signedOut && !info.conflict)
        info=await askTab(tab,'discover') || info;
      if(info?.interrupted || info?.conflict || info?.signedOut || info?.account && info.account!==job.account)
        requestError('The publishing account changed during verification.');
      if(info?.account===job.account) {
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
  if(cmd.kind==='message' && !result.candidates.length && (cmd.verifyOnly || job.unlocked)){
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
  const profileAction=['follow','connect','invitation'].includes(cmd.kind);
  for(const item of result.candidates.slice(0,8)){
    // Candidate semantics belong to the publishing agent. The Bridge only
    // bounds the observation and preserves the fields needed for its review.
    if(!item || !publishingText(item.text,5000))continue;
    // Profile actions have no public publication receipt. Keep only the
    // observation from the approved profile route and discard unrelated
    // receipt-shaped fields before the agent sees the evidence.
    if(profileAction && item.url!==cmd.profile)continue;
    const key=(cmd.kind==='message'?item.detail+' '+item.text:job.api===B && ['comment','reply'].includes(cmd.kind)?item.receipt:item.url)+' '+JSON.stringify(item.referral||null)+' '+item.text;
    if(seen.has(key))continue;
    seen.add(key);
    const row={id:candidates.length+1,url:item.url,receipt:cmd.kind==='post' || profileAction?'':item.receipt,text:item.text,
      detail:B.clip(item.detail,900)};
    if(item.referral && typeof item.referral==='object')
      row.referral={name:B.clip(item.referral.name,240),profile:B.clip(item.referral.profile,2000)};
    if(JSON.stringify([...candidates,row]).length<=17600)candidates.push(row);
  }
  for(const raw of result.links.slice(0,8)){
    const url=job.api===X?X.status(raw):B.activity(raw);
    if(!url || url!==raw || !evidenceRoute(job,url) || url===tab.url || links.includes(url) ||
       job.api===X && !url.startsWith(job.account+'/status/'))continue;
    links.push(url);
  }
  const leads=[];
  if(Array.isArray(result.leads)){
    for(const lead of result.leads.slice(0,8)){
      const current=job.api===X && lead?.url && lead.url===X.status(tab.url) &&
        lead.url.startsWith(job.account+'/status/');
      if(!(current || links.includes(lead?.url)) || !publishingText(lead.text,5000))continue;
      leads.push({url:lead.url,text:B.clip(lead.text,1200),detail:B.clip(lead.detail,500)});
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
    let observed=await visibleEvidence(job,cmd,tab);
    const {candidates,links}=observed;
    const options=[], destinations=new Map();
    function offer(action,label,url=''){
      const id=options.length+1;
      options.push({action,id,label});
      if(url)destinations.set(id,url);
    }
    for(const item of candidates)offer('confirm','Confirm candidate '+item.id+' as the approved publication.');
    for(const [index,url] of links.entries())offer('open','Inspect visible publication link '+(index+1)+'.',url);
    if(cmd.kind==='post'){
      const profile=job.api===X?job.account:job.account+'recent-activity/all/';
      if(!(job.api===X ? X.profile(tab.url)===job.account : B.ownerRoute(tab.url,'own',job.account)))
        offer('profile','Look in my recent public posts.',profile);
    }else if(['comment','reply'].includes(cmd.kind) && (!matchesTab(job,tab.url) || !history.some(x=>x.startsWith('parent')))){
      offer('parent','Reopen the original conversation to check its replies.',job.route);
    }
    const privateThread=['message','invitation','connect','follow'].includes(cmd.kind) && matchesTab(job,tab.url);
    const frame=privateThread?null:await askTab(tab,'observePage','verify');
    if(frame?.token){
      offer('scroll','Scroll down for more posts or replies.');
      offer('scrollUp','Scroll up to earlier items or the conversation parent.');
    }
    offer('wait','Allow the site to display the published result.');
    if(prior && !cmd.verifyOnly)offer('proceed','Continue the approved retry if the action is absent.');
    offer('navigate','Visit a page or search on this site. Set path to a site-relative address, including any query.');
    if(trail.length)offer('back','Return to '+job.api.url(trail.at(-1)).pathname.slice(0,180));
    const evidence=verificationView(job,tab,frame,observed);
    const page={phase,site:job.site,format:job.guide.format,step,history:history.slice(-15),options,evidence,
      doubleCheck: phase!=='' && candidates.length>0,
      summary:(prior?'Before an approved retry. Look for an existing delivery.':'After the submission attempt. Check for an actual delivery.')+
        ' Page: '+logPage(job,tab.url)+'. '+candidates.length+' visible candidate(s). Step '+step+
        '. Delivery time remaining '+Math.ceil((job.deadline-Date.now())/1000)+'s.'};
    const answer=await askPublisher(job,page);
    const selected=options.find(o=>o.id===answer?.target && o.action===answer?.action);
    if(!answer)requestError('The verification agent did not respond before the deadline.');
    if(!selected || answer.error)requestError(answer.error || (prior?
      'The agent could not rule out an earlier delivery. Nothing was sent again.':
      'The verification agent could not confirm publication.'));
    if(selected.action==='confirm'){
      const candidate=candidates.find(c=>c.id===selected.id);
      if(!candidate)requestError('The agent selected an unavailable publication candidate.');
      // The publishing agent owns the semantic decision and its independent
      // second pass. The Bridge returns the exact observation row selected by
      // that agent and keeps only transport, session and one-shot checks here.
      return {status:'confirmed',url:candidate.url,receipt:candidate.receipt,
        reason:prior?'Agent double-checked the previous delivery. No new submission.':'Agent double-checked the publication.'};
    }
    if(selected.action==='proceed'){
      const current=await evidenceTab(job,tab.url);
      const fresh=await visibleEvidence(job,cmd,current);
      if(fresh.candidates.some(c=>!candidates.some(v=>v.url===c.url && v.receipt===c.receipt && v.text===c.text)))
        requestError('New activity appeared during the retry check. Review the conversation.');
      if(!matchesTab(job,tab.url)) {
        await navigate(job.site,job.slot,job.route,job,current.url);
        const returned=await evidenceTab(job,job.route);
        if(!matchesTab(job,returned.url))requestError('Could not return to the approved destination.');
        if(job.api===B && cmd.kind==='post'){
          // LinkedIn can report "complete" before its feed starts a
          // second load. Do this before binding an editing document.
          await sleep(2200);
          const settled=await evidenceTab(job,job.route);
          if(!matchesTab(job,settled.url))requestError('The LinkedIn feed changed during loading.');
        }
      }
      return null;
    }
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
      else expected=destinations.get(selected.id);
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
  const {lane,stop,batches,seen,known,partial}=scan;
  const lanes=site==='x' ? ['home','following','forYou'] : ['home','recent','relevant'];
  if (!lanes.includes(lane) || typeof stop!=='string' || typeof partial!=='boolean' ||
      ![batches,seen,known].every(n=>Number.isSafeInteger(n) && n>=0) || known>seen) return {};
  const safe={lane,stop:B.clip(stop,100),batches,seen,known,partial};
  if(site==='linkedin' && Number.isSafeInteger(scan.unlinked) && scan.unlinked>0 && scan.unlinked<=1000000)
    safe.unlinked=scan.unlinked;
  for (const [k,max] of Object.entries({returned:500,elapsedMs:600000,fresh:seen,skipped:seen})) {
    if (Number.isSafeInteger(scan[k]) && scan[k]>=0 && scan[k]<=max) safe[k]=scan[k];
  }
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
function failFeed(code,reason='') { requestError('[feed.'+code+'] '+feedFailure[code]+(reason?' '+reason:'')); }
async function verifyFeed(job,phase) {
  const initial=phase==='initial', final=phase==='final';
  const until=Math.min(job.deadline-200,Date.now()+(final?5000:initial?10000:20000));
  let issue='loading',dialogUntil=0;
  for (let attempt=0;Date.now()<until;attempt++) {
    if (attempt) await sleep(350);
    check(job);
    const {slot,tab}=await getSlot(job.site);
    if (!slot || slot.id!==job.tabId || slot.windowId!==job.windowId || !eligible(tab,job.site)) failFeed('tab');
    if (loginPath(job.site,tab.url) || tab.pendingUrl && loginPath(job.site,tab.pendingUrl)) failFeed('login');
    if (tab.pendingUrl && !tab.pendingUrl.startsWith(job.api.origin+'/')) failFeed('route');
    if (tab.pendingUrl || tab.status!=='complete' || tab.frozen || tab.discarded) { issue='loading'; continue; }
    // During discovery the agent may visit an intermediate page. Start,
    // progress and final checks still refer to the network feed itself.
    const exploring=phase==='observe' && !isFeed(job.site,job.slot.target) &&
      evidenceRoute(job,tab.url) && evidenceRoute(job,job.slot.target);
    if (!initial && !exploring && !matchesTab(job,tab.url)) {
      if (!final && tab.url===job.previous && attempt<6) { issue='route'; continue; }
      failFeed(final?'changed':'route');
    }
    const surface=await askTab(tab,'feedSurface');
    check(job);
    if (surface?.state==='takeover') failFeed('takeover');
    if (surface?.state==='blocked') failFeed('login');
    if (surface?.state==='unsupported') failFeed('route');
    if (surface?.state==='dialog' && job.site==='x') {
      if (!dialogUntil) dialogUntil=Math.min(until,Date.now()+3000);
      if (Date.now()>=dialogUntil) failFeed('dialog');
      issue='dialog';
      continue;
    }
    if (surface?.state!=='ready' || !B.isID(surface.document)) { issue='script'; continue; }
    if (final && surface.document!==job.feedDocument) failFeed('changed');
    if (surface.document===job.retiredFeedDocument) { issue='loading'; continue; }
    const view=await inspect(job.site,slot,tab,true,job);
    check(job);
    if (view.state==='takeover') failFeed('takeover');
    if (view.state==='signedOut') failFeed('login');
    if (view.state==='conflict' || view.account && view.account!==job.account ||
        !PageAgent.matchesPair(job.site,job.account)) failFeed('account');
    const activity=(initial || exploring) && job.site==='linkedin' && PageAgent.paired(job.site) &&
      view.state==='unidentified' && view.signedIn && B.ownerRoute(tab.url,'own',job.account);
    const virtualizedFeed=job.site==='linkedin' && job.feedIdentityProof===true &&
      view.state==='unidentified' && view.signedIn===true && isFeed(job.site,tab.url) &&
      surface.document===job.feedDocument;
    if (activity || virtualizedFeed || view.state==='ready' && view.account===job.account) {
      // A late menu discovery can outlive its document even at an identical
      // URL. Bind the account evidence to the same top-frame instance.
      const current=await askTab(tab,'feedSurface');
      check(job);
      if (current?.state==='takeover') failFeed('takeover');
      if (current?.state==='blocked') failFeed('login');
      if (current?.state==='dialog' && job.site==='x') failFeed('dialog');
      if (!current) { issue='script'; continue; }
      if (current.state!=='ready' || surface.document!==current.document) failFeed('changed');
      if (phase==='start' && job.feedDocument!==surface.document) failFeed('changed');
      if (initial || phase==='observe') job.navigationDocument=surface.document;
      return tab;
    }
    // A background feed can lose its sidebar after a long scroll. Refresh
    // this leased feed once, before reading. The next document must prove
    // ownership independently. Never navigate after a read or a takeover.
    if ((initial || phase==='observe') && !job.retiredFeedDocument && !job.feedDocument &&
        job.site==='linkedin' && PageAgent.paired(job.site) && isFeed(job.site,tab.url) &&
        view.state==='unidentified' && view.signedIn && attempt>=3 && job.deadline-Date.now()>8000) {
      const current=await askTab(tab,'feedSurface');
      check(job);
      if (current?.state==='takeover') failFeed('takeover');
      if (current?.state==='blocked') failFeed('login');
      if (current?.state!=='ready' || current.document!==surface.document) failFeed('changed');
      job.retiredFeedDocument=surface.document;
      await navigate(job.site,job.slot,home(job.site),job,tab.url);
      return verifyFeed(job,phase);
    }
    issue=view.state==='noScript'?'script':view.state==='unidentified'?'identity':'loading';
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
    if (job.feed) failFeed('agent');
    requestError('Connect the OpenAI writer to let the agent navigate this page.');
  }
  if (job.feed) {
    if (!slot) failFeed('tab');
    job.tabId=slot.id;
    job.windowId=slot.windowId;
    job.slot=slot;
    tab=await verifyFeed(job,'initial');
    // The initial handshake positively proved the paired account on this
    // managed feed document. The content reader may later lose the sidebar
    // marker to virtualization, so carry only this document-bound proof.
    job.feedIdentityProof=true;
  } else {
    if (!eligible(tab,site)) requestError('The agent tab is reconnecting.');
    const view = await inspect(site,slot,tab,true);
    check(job);
    if (view.state!=='ready' || view.account!==job.account) requestError('The agent could not verify the paired account.');
  }
  job.slot=slot;
  job.anchor=site==='linkedin' && slot.target===selfRoute ? selfRoute :
    site==='linkedin' && B.profile(tab.url)===job.account ? job.account : home(site);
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
    if(job.feed && site==='x' && job.plan?.freshHome===true && PageAgent.paired(site) &&
       !job.feedDocument && !job.retiredFeedDocument && job.deadline-Date.now()>12000 &&
       (isFeed(site,tab.url) || X.profile(tab.url) || X.status(tab.url) || X.url(tab.url)?.pathname==='/notifications')){
      // A prior read ended before it reached the timeline. Never reload
      // an editor, dialog or private page. Keep all navigation, identity
      // and takeover checks and let the agent choose the lane on Home.
      const priorDocument=job.navigationDocument;
      const frame=await askTab(tab,'observePage','feed');
      if(frame?.imageSafe===true && !frame.blocked && frame.token && frame.path===X.url(tab.url)?.pathname){
        const current=await verifyFeed(job,'initial');
        const latest=await askTab(current,'feedSurface');
        check(job);
        if(latest?.state==='takeover')failFeed('takeover');
        if(latest?.state==='blocked')failFeed('login');
        if(latest?.state==='dialog')failFeed('dialog');
        if(current.url!==tab.url || latest?.state!=='ready' || latest.document!==priorDocument || latest.document!==job.navigationDocument)failFeed('changed');
        const fresh=await askTab(current,'observePage','feed');
        if(fresh?.imageSafe===true && !fresh.blocked && fresh.token && fresh.path===frame.path){
          job.retiredFeedDocument=latest.document;
          await navigate(site,slot,home(site),job,current.url);
          await verifyFeed(job,'observe');
        }
      }
    }
    if (site==='x' && cmd.source==='metrics') {
      // A single public owner permalink already verified on the profile.
      // No entry points into analytics, no interaction with the composer.
      if (!PageAgent.paired(site) || !PageAgent.matchesPair(site,cmd.account) ||
          !(X.profile(tab.url)===cmd.account || X.status(tab.url)?.startsWith(cmd.account+'/status/')))
        requestError('Expected the paired X profile or one of its posts.');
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
    await PageAgent.read(job,cmd.source);
    if (job.feed) return verifyFeed(job,'start');
  } else {
    // The exact approved post link is the starting point for the publisher.
    if (!matchesTab(job,tab.url)) await navigate(site,slot,job.route,job);
  }
  return tab;
}

// Activity pages can omit the member menu entirely. For a managed profile
// or activity read, re-establish the paired account in the same agent tab
// after capture, before any evidence leaves Chrome. Never used for writes.
async function confirmManagedOwner(job) {
  const slot = job.slot;
  await navigate('linkedin',slot,job.anchor,job);
  const until = Math.min(job.deadline-100,Date.now()+18000);
  while (Date.now()<until) {
    check(job);
    const {tab}=await getSlot(job.site);
    if (tab?.id!==slot.id || !eligible(tab,'linkedin') || tab.windowId!==slot.windowId) return false;
    if (tab.status==='complete' && !tab.pendingUrl) {
      if (loginPath('linkedin',tab.url)) return false;
      const anchor = job.anchor===selfRoute ? !!B.profile(tab.url) :
        job.anchor===job.account ? B.profile(tab.url)===job.account : isFeed('linkedin',tab.url);
      if (anchor) {
        const view=await inspect('linkedin',slot,tab,true);
        check(job);
        if (view.state==='ready') return view.account===job.account;
        if (view.state==='conflict' || view.state==='signedOut') return false;
      }
    }
    await sleep(350);
  }
  return false;
}

// Chrome reports "complete" before the new profile's scripts necessarily
// answer. Use the same text-free, per-document handshake as a feed read.
// The initial account was checked on this tab before navigation. If the
// profile hides the signed-in menu, confirm it again on the original page.
async function profileDocument(job,tab) {
  const page=await askTab(tab,'feedSurface');
  check(job);
  if (!PageAgent.matchesPair(job.site,job.account)) requestError('LinkedIn account changed.');
  if (page?.state==='takeover') {
    job.cancelled=true;
    requestError('The agent tab was taken over. Resume from Circle.');
  }
  if (page?.state==='blocked') requestError('LinkedIn needs sign-in or verification.');
  if (page?.state==='unsupported') requestError('LinkedIn redirected away from the paired profile.');
  return page?.state==='ready' && B.isID(page.document) ? page.document : '';
}

// Keep raw browser messages, names and page text out of the session log.
function profileIssue(result) {
  if (result.status==='ok' && result.items?.length) return '';
  const s=result.reason || '';
  if (/^\[feed\.li\.(?:layout|bylines|permalinks|posts)\]/i.test(s)) return 'layout';
  if (/taken over|supervised|interrupted by user/i.test(s)) return 'takeover';
  if (/sign.in|challenge|requires your attention/i.test(s)) return 'login';
  if (/account changed|different account|conflicting accounts/i.test(s)) return 'account';
  if (/redirected|destination/i.test(s)) return 'route';
  if (/window|tab no longer|reconnecting/i.test(s)) return 'tab';
  if (/changed|interrupted/i.test(s)) return 'changed';
  if (/script|receiving end|connection|respond/i.test(s)) return 'script';
  if (/loading|expired|deadline|timed out/i.test(s)) return 'loading';
  if (/verify|verified after|paired account/i.test(s)) return 'identity';
  if (/navigation stopped/i.test(s)) return 'navigation';
  if (result.status==='ok') return 'empty';
  return 'reader';
}

async function run(job, cmd, media) {
  check(job);
  const isX = job.api === X;
  const network = isX ? 'X' : 'LinkedIn';
  const profileRead=job.ownerSource || (!isX && job.engagement);
  const tab=await prepareManaged(job,cmd);
  const send = payload => chrome.tabs.sendMessage(tab.id, payload, {frameId:0});
  let ready = job.feed, ownerProof = false, nextMenu = 0, waitingFor='', verifiedOwnerTab;
  const start = Date.now();
  while (!ready && Date.now() < start + 20000) {
    check(job);
    const {tab:current}=await getSlot(job.site);
    if (current?.id!==tab.id || (job.write && !current.active) || current.windowId!==job.windowId) requestError('Tab no longer active.');
    if (current.status === 'complete' && !current.pendingUrl) {
      if (current.url===job.previous && !matchesTab(job,current.url) && Date.now()-start<1800) {
        await sleep(250);
        continue;
      }
      if (!matchesTab(job,current.url)) {
        if (job.ownerSource && eligible(current,'linkedin') &&
            !/^\/(?:login|uas\/login|checkpoint|authwall)(?:\/|$)/i.test(B.url(current.url)?.pathname)) {
          return unavailable('LinkedIn redirected away from the paired profile. Circle will retry.');
        }
        requestError('Page changed or needs sign-in.');
      }
      const stamp=profileRead && await profileDocument(job,current);
      if (profileRead && !stamp) {
        if (!waitingFor) liveLog(job,'tool','wait','start',current.url);
        waitingFor='script';
        await sleep(300);
        continue;
      }
      let info = await askTab(current,'identity');
      if (!isX && !profileRead && Date.now()>=nextMenu &&
          info?.account==='' && !info.signedOut && !info.conflict && !info.interrupted) {
        nextMenu=Date.now()+5200;
        info=await askTab(current,'discover') || info;
        check(job);
      }
      if (info?.interrupted) { job.cancelled=true; requestError('The agent tab was taken over. Resume from Circle.'); }
      if (info?.signedOut) requestError(network+' requires sign-in.');
      if (info?.conflict || (info?.account && info.account !== cmd.account)) requestError(network + ' account changed.');
      if (profileRead) {
        if (typeof info?.account!=='string' || (await profileDocument(job,current))!==stamp) {
          if (!waitingFor) liveLog(job,'tool','wait','start',current.url);
          waitingFor=typeof info?.account==='string'?'changed':'script';
          await sleep(300);
          continue;
        }
        // LinkedIn can restart the activity page just as it reports
        // identity. Never carry the previous identity across a reload.
        const seen=(await getSlot(job.site)).tab;
        check(job);
        if (!eligible(seen,job.site) || seen.id!==current.id || seen.windowId!==job.windowId)
          requestError('LinkedIn owner tab changed during verification.');
        if (!matchesTab(job,seen.url) || seen.pendingUrl && !matchesTab(job,seen.pendingUrl))
          requestError('LinkedIn redirected away from the verified owner route.');
        if (seen.pendingUrl || seen.status!=='complete' || seen.url!==current.url) {
          if (!waitingFor) liveLog(job,'tool','wait','start',current.url);
          waitingFor='changed';
          await sleep(350);
          continue;
        }
        verifiedOwnerTab=seen;
        job.ownerDocument=stamp;
        ownerProof = !info.account;
      }
      if (info?.account === cmd.account || ownerProof) {
        // Opening Me on a LinkedIn activity can restart loading while
        // identity is in flight. Inspect that same URL again when settled.
        // Never carry the previous identity across a page transition.
        if (!isX && job.write) {
          const seen=(await getSlot(job.site)).tab;
          check(job);
          if (seen?.id!==current.id || seen.windowId!==job.windowId || !seen.active ||
              seen.url!==current.url || seen.pendingUrl)
            requestError('The Circle window or page changed before dispatch.');
          if (seen.status==='loading') {await sleep(350);continue;}
        }
        ready = true; break;
      }
    }
    await sleep(350);
  }
  if (!ready && profileRead) {
    if (waitingFor==='script') return unavailable('LinkedIn profile scripts did not respond before the deadline.');
    if (waitingFor==='changed') return unavailable('The LinkedIn profile changed during loading.');
    return unavailable('Could not verify the linked profile. Circle will retry discovery.');
  }
  if (!ready) requestError('Could not confirm the ' + network + ' account on this page.');
  const latest=verifiedOwnerTab || (await getSlot(job.site)).tab;
  if (latest?.id!==tab.id || latest.windowId!==job.windowId || !matchesTab(job,latest.url) ||
      latest.pendingUrl || latest.status!=='complete' || job.write && !latest.active)
    requestError('The Circle window or page changed before dispatch.');
  check(job);
  liveLog(job,'page','ready','done',job.route);
  if (job.write) liveLog(job,'action','execute','start',job.route);
  else liveLog(job,'read','read','start',job.route);
  if(job.guide?.judgment && cmd.reconcile===true) {
    const prior=await verifyDelivery(job,cmd,'reconcile');
    if(prior)return prior;
    if(cmd.verifyOnly)requestError('Read-only check ended without a receipt. No new submission.');
    check(job);
  }
  job.dispatched = true;
  // Only release the extraction tool after a fresh scan decision. The
  // extraction destination remains bound to the task during collection.
  const dispatched=job.feed ? {...cmd,feed:{...job.plan,guided:true}} : cmd;
  let result;
  try {
    result=await send({op:'run', cmd:dispatched, media, managed:true,liveLog:true,
      ...(ownerProof ? {ownerProof:job.id} : {})});
  } catch(e) {
    // A site may replace the document immediately after the final click.
    if(!(job.unlocked || job.guide?.beganConnect) || !job.guide?.judgment)throw e;
  } finally {job.dispatched=false;}
  if(job.guide?.judgment && (job.unlocked || job.guide.beganConnect)){
    check(job);
    return verifyDelivery(job,cmd,'verify');
  }
  if (!result || result.id !== job.id || result.account !== job.account ||
      typeof result.reason !== 'string') {
    if (job.feed) failFeed('reader');
    requestError('Invalid response from tab.');
  }
  if (cmd.type === 'read') {
    if (!['ok','paused','error'].includes(result.status) || !Array.isArray(result.items) ||
        result.items.length > Math.min(500, cmd.limit) || !result.items.every(item => job.api.itemOK(item,cmd)) ||
        new TextEncoder().encode(JSON.stringify(result.items)).length > 7 * 1024 * 1024) {
      if (job.feed) failFeed('reader');
      requestError('Invalid or oversized evidence.');
    }
    if (result.status==='ok' && job.feed) {
      await verifyFeed(job,'final');
    } else if (result.status==='ok') {
      check(job);
      const state = await askTab(tab,'identity');
      if (state?.interrupted) {
        job.cancelled=true;
        requestError('The agent tab was taken over. Resume from Circle.');
      }
      if (state?.signedOut || state?.conflict || (state?.account && state.account!==cmd.account)) {
        requestError(network+' account changed.');
      }
      const {tab:current}=await getSlot(job.site);
      if (current?.id!==tab.id || current.incognito || current.status!=='complete' || current.pendingUrl || !matchesTab(job,current.url) ||
          current.windowId!==job.windowId) {
        requestError('The page changed while Circle was reading.');
      }
      check(job);
      if (typeof state?.account!=='string') return unavailable('The account check was interrupted.');
      if (profileRead && await profileDocument(job,current)!==job.ownerDocument)
        return unavailable('The LinkedIn document changed while Circle was reading.');
      if (profileRead && (ownerProof || !state.account)) {
        const verified = await confirmManagedOwner(job);
        if (!verified) return unavailable('The signed-in account could not be verified after reading.');
      } else if (state.account!==cmd.account) {
        return unavailable('The signed-in account could not be verified after reading.');
      }
      check(job);
    }
    const extra={};
    if(result.previews!==undefined && job.feed && !job.legacy && job.site==='linkedin' && result.status==='ok'){
      const rows=result.previews;
      const scan=result.scan;
      const complete=scan?.stop==='post window reached' && scan.seen>=(job.plan.deep?24:12);
      const continued=scan?.stop==='continued window reached' && job.plan.resume && job.plan.prior?.length &&
        scan.seen+job.plan.prior.length>=24;
      const reached=(complete||continued) && scan.partial===false && scan.lane===job.plan.lane &&
        Number.isSafeInteger(scan.unlinked) && rows?.length===Math.min(scan.unlinked,40);
      if((!scan?.partial && !reached) || !Array.isArray(rows) || rows.length>40 || rows.some(o=>
        !o || typeof o.profile!=='string' || o.profile===cmd.account || !o.profile || B.profile(o.profile)!==o.profile ||
        !publishingText(o.author,240) || !publishingText(o.text,2000)))failFeed('reader');
      extra.previews=rows.map(({profile,author,text})=>({profile,author,text}));
      if(new TextEncoder().encode(JSON.stringify(extra)).length>400000)failFeed('reader');
    }
    return {...extra,status:result.status, items:(job.feed || job.engagement) && result.status!=='ok'?[]:result.items, reason:B.clip(result.reason, 240),
      ...(job.feed && !job.legacy ? feedScan(job.site,result.scan) : {})};
  }
  if (!['confirmed','unknown','error'].includes(result.status)) requestError('Unrecognized outcome.');
  if (result.status === 'confirmed' && !job.unlocked) {
    requestError('The publishing permit was not consumed.');
  }
  // Legacy native results still need transport integrity. Agentic publishing
  // never reaches this branch because its receipt is reviewed by the agent.
  // Keep the worker from accepting a successful-looking result for a
  // different destination or an unrelated LinkedIn reply.
  if (result.status === 'confirmed' && !cmd.agentic &&
      ['reaction','reply','message','invitation','connect','follow'].includes(cmd.kind)) {
    const expected = typeof cmd.url === 'string' && cmd.url;
    const receiptOK = cmd.kind !== 'reply' ||
      typeof result.receipt === 'string' && result.receipt &&
      result.receipt !== cmd.commentURL &&
      job.api === B && B.commentTarget(result.receipt, expected) &&
      (() => {
        const prefix=expected+'?commentUrn=';
        const raw=result.receipt.slice(prefix.length);
        const urn=B.url(result.receipt)?.searchParams.get('commentUrn');
        return result.receipt.startsWith(prefix) && !!urn && encodeURIComponent(urn)===raw;
      })();
    if (!expected || result.url !== expected || !receiptOK)
      requestError('The tab returned an inconsistent delivery receipt.');
  }
  if (result.status === 'confirmed' && !cmd.agentic && job.api === X &&
      (cmd.kind === 'post' || cmd.kind === 'comment')) {
    const publication=X.status(result.url);
    const publicationID=publication?.split('/status/')[1] || '';
    const parentID=X.status(cmd.url)?.split('/status/')[1] || '';
    const own=publication && publication===result.url &&
      result.url.startsWith(cmd.account+'/status/') &&
      publicationID && (cmd.kind==='post' || parentID && publicationID!==parentID);
    const parent=cmd.kind==='comment' && result.receipt===cmd.url;
    if (!own || cmd.kind==='comment' && !parent)
      requestError('The tab returned an inconsistent X publication receipt.');
  }
  if (result.status === 'confirmed' && !cmd.agentic && job.api === B && cmd.kind === 'post') {
    const publication=B.activity(result.url);
    if (!publication || publication!==result.url || publication===cmd.url)
      requestError('The tab returned an inconsistent LinkedIn publication receipt.');
  }
  const withReceipt=cmd.kind==='reply' || (cmd.kind==='comment' && (isX || cmd.agentic===true));
  return {status:result.status, reason:B.clip(result.reason, 240), url:result.status === 'confirmed' ? result.url : '',
    receipt:withReceipt && result.status === 'confirmed' ? result.receipt : ''};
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
  const api = provider(cmd.account);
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
  const format=cmd.agentic===true ? publishingFormat(api,cmd) : '';
  if (cmd.agentic===true && (!welcomed || !format)) {
    decline('The publishing agent needs an approved post or response on a managed tab.'); return;
  }
  let media;
  if (cmd.kind === 'post' && cmd.publish?.Kind === 'poll') {
    const pending = attachment;
    attachment = null;
    if (pending?.id===cmd.id) { decline('Unexpected media for an approved poll.'); return; }
    media = [];
  } else if (cmd.kind === 'post') {
    const current = attachment;
    attachment = null;
    if (!current || current.id !== cmd.id || current.account !== cmd.account ||
        current.deadline !== cmd.deadline || current.parts.length !== current.count) {
      decline('Image transfer missing or incomplete.'); return;
    }
    const expected = cmd.publish?.Assets.reduce((sum,x)=>sum+x.Size,0);
    if (cmd.publish ? current.bytes!==expected : current.bytes>8388608) {
      decline('Attachment size differs from the approved package.'); return;
    }
    media = current.parts;
  }
  const feed=cmd.type==='read' && cmd.source==='feed';
  const plan=feed ? cmd.feed || {lane:'home',deep:false,known:[]} : null;
  const job = {id:cmd.id, channel, account:cmd.account, deadline:cmd.deadline, api, route:api.route(cmd),
    engagement:cmd.type==='read' && cmd.source==='engagement' ? cmd : null,
    ownerSource:api === B && cmd.type === 'read' && ['owner','own'].includes(cmd.source) ? cmd.source : '',
    feed,plan,legacy:feed && !cmd.feed,progressStep:0,
    ownPosts:cmd.source==='own',kind:cmd.kind,write:cmd.type === 'execute',managed:welcomed,site:api===X?'x':'linkedin'};
  if (format) job.guide={installation,format,step:0,judgment:cmd.judgment===true};
  active = job;
  try {
    if (cmd.verifyOnly && !(cmd.reconcile && job.guide?.judgment &&
        ['message','post','comment','follow'].includes(cmd.kind))) {
      requestError('Invalid receipt check.');
    }
    if (job.write) await claim(cmd);
    Object.assign(output, await run(job, cmd, media));
  } catch (e) {
    output.status = (cmd.verifyOnly || job.unlocked || job.guide?.beganConnect) ? 'unknown' : job.write || (job.managed && !job.cancelled) ? 'error' : 'paused';
    output.reason = normalReason(e);
  } finally {
    job.guide?.pending?.finish(null);
    const outcome=output.status==='confirmed'||output.status==='ok'?'done':
      output.status==='unknown'?'unknown':output.status==='paused'?'blocked':'failed';
    const issue=job.ownerSource || job.feed ? profileIssue(output) : '';
    liveLog(job,'result',job.write?'execute':'read',issue && outcome==='done'?'info':outcome,job.route,
      issue ? {issue} : job.write || outcome!=='done' ? {} : {count:output.items?.length});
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
    const mentionProblem =
      typeof message.text!=='string' || message.text.length>240 ? 'approved mention text invalid' :
      sender.id!==chrome.runtime.id ? 'sender extension mismatch' :
      sender.frameId!==0 ? 'subframe message' :
      sender.tab?.id!==job.tabId ? `tab mismatch ${sender.tab?.id} != ${job.tabId}` :
      message.id!==job.id ? 'job id mismatch' :
      !job.dispatched ? 'job not dispatched' :
      job.cancelled ? 'job cancelled' :
      job.channel!==port ? 'Bridge channel changed' :
      job.unlocked ? 'approval already consumed' :
      Date.now()>=job.deadline ? 'approval expired' :
      !job.managed ? 'tab is not managed' :
      !job.write ? 'job is read-only' : '';
    if (mentionProblem) {
      reply({ok:false,error:'mention guard v3: '+mentionProblem});
      return;
    }
    void (async()=>{
      for (let i=0;i<24;i++) {
        const tab=await chrome.tabs.get(job.tabId).catch(()=>null);
        const live={...sender,tab,url:tab?.url||sender.url};
        if (tab && tab.windowId===job.windowId && tab.active===true && !tab.incognito &&
            !tab.discarded && !tab.frozen && !tab.pendingUrl && tab.status==='complete' &&
            matchesTab(job,tab.url) && !job.guide.busy && !job.guide.stopped &&
            job===active && PageAgent.matchesPair(job.site,job.account)) {
          return typePublisherText(job,live,message.text);
        }
        await sleep(40);
      }
      return {ok:false,error:'The approved LinkedIn publishing session changed before trusted mention input.'};
    })().then(reply, e=>reply({ok:false,error:B.clip(e?.message,180)||'Trusted LinkedIn mention input failed.'}));
    return true;
  }
  if (sender.id !== chrome.runtime.id || sender.frameId !== 0 ||
      !job || sender.tab?.id !== job.tabId || !matchesTab(job,sender.url) ||
      (job.managed && (sender.tab.windowId!==job.windowId || sender.tab.active!==true || sender.tab.incognito)) ||
      message?.id !== job.id || !job.dispatched ||
      job.cancelled || job.channel !== port || job.unlocked || Date.now() >= job.deadline) {
    if(message?.op==='publishStep' && sender.id===chrome.runtime.id && sender.frameId===0 &&
       job?.guide?.document && job.guide.document===sender.documentId && sender.tab?.id===job.tabId &&
       message.id===job.id && job.api===B && job.kind==='post'){
      reply({action:'stop',target:0,error:job.cancelled?'The LinkedIn composer was interrupted.':
        !matchesTab(job,sender.url)?'The LinkedIn composer is outside the permitted route.':'The LinkedIn composer lost its publishing session.'});
    }else reply(false);
    return;
  }
  if (message.op==='feedProgress') {
    if (!job.feed || job.write || job.progressPending || job.finished || !job.feedDocument ||
        sender.tab.url!==sender.url || !isFeed(job.site,sender.url) ||
        (job.logDocument && job.logDocument!==sender.documentId)) { reply(false); return; }
    job.progressPending=true;
    void PageAgent.progress(job,sender.url,message).then(reply,()=>reply(false))
      .finally(()=>{job.progressPending=false;});
    return true;
  }
  if (message.op==='feedFrame' && job.feed && !job.legacy && job.managed && !job.write && !job.framePending &&
      sender.tab.url===sender.url && isFeed(job.site,sender.url)) {
    job.framePending=true;
    void PageAgent.feedFrame(job,sender.url,message.box)
      .then(frame=>reply(frame ? {frame} : {}),()=>reply({}))
      .finally(()=>{job.framePending=false;});
    return true;
  }
  if (job.guide) {
    const g=job.guide;
    if (g.busy || !samePublisher(job,sender)) {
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
    if (message.op!=='permit' || !g.submit) { reply(false); return; }
    // Consume this choice synchronously. A competing request must never
    // receive a second permit during the final asynchronous actor check.
    g.busy=true;
    void checkPublisher(job,sender).catch(()=>false).then(ok=>{
      g.stopped=true;
      if (ok) job.unlocked=true;
      liveLog(job,'click','permit',ok?'done':'blocked',sender.url);
      reply(ok);
    });
    return true;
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
  if (active?.slot && active.windowId===windowId && active.tabId!==tabId) cancel();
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
      (!active.managed || info.windowId===active.windowId)) cancel();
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
      (change.discarded || change.frozen ||
       (change.status==='loading' || change.url && active.guide.url &&
        (change.url!==active.guide.url || active.guide.mediaVisit==='editing')) &&
       !publishingTransition(active,change,tab))) cancel();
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
