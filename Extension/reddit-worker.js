/* Read-only Reddit adapter. Native commands select a search term or one
   canonical post. No tab supplied by the caller or the page can be used. */
'use strict';
const RedditReader = (() => {
  const origin = 'https://www.reddit.com';
  const error = (reason, status='error') => ({status, reason, reddit:[]});
  const rejected = 'Reddit discovery needs a fresh request from the connected Mac.';
  const interrupted = 'Reddit reading stopped because the tab or connection changed.';
  const unavailable = 'Chrome couldn’t read this Reddit page. Check Reddit access in your browser.';
  const ended = 'Reddit did not finish loading in time.';
  const text = (s,n) => typeof s==='string' && s.length<=n*2 &&
    !/[\u0000-\u0008\u000b-\u001f\u007f\u202a-\u202e\u2066-\u2069]/u.test(s) && Array.from(s).length<=n;
  function thread(raw) {
    if (typeof raw!=='string' || raw.length>1600 || !raw.startsWith(origin+'/')) return '';
    const match=raw.slice(origin.length).match(/^\/r\/([a-z0-9][a-z0-9_]{1,20})\/comments\/([a-z0-9]{1,16})(?:\/([^\/?#\s\\]+))?\/?$/i);
    if (!match || /^(?:all$|popular$|friends$|mod$|u_)/i.test(match[1]) ||
        match[3] && (/^(?:\.|\.\.|\.rss)$/i.test(match[3]) || /%2f|%5c/i.test(match[3]))) return '';
    return origin+'/r/'+match[1].toLowerCase()+'/comments/'+match[2].toLowerCase()+'/';
  }
  function community(query) {
    const name = /^subreddit:([a-z0-9][a-z0-9_]{1,20})$/.exec(query)?.[1];
    return name && !/^(?:all$|popular$|friends$|mod$|u_)/.test(name) ? name : '';
  }
  function target(cmd) {
    const query = Object.hasOwn(cmd,'query'), url = Object.hasOwn(cmd,'url');
    if (query===url || Object.keys(cmd).some(k=>!['type','id','deadline','installation','query','url'].includes(k))) return '';
    if (url) return cmd.url && thread(cmd.url)===cmd.url ? cmd.url : '';
    const q=cmd.query;
    if (!text(q,140) || q.trim()!==q || q.length<2 || !/\p{L}/u.test(q) ||
        !community(q) &&
        !/^[\p{L}\p{M}0-9 &+.,'’()?!–—-]+$/u.test(q)) return '';
    const address = new URL('/search/',origin);
    address.searchParams.set('q',q);
    address.searchParams.set('type','posts');
    address.searchParams.set('sort','new');
    address.searchParams.set('t','week');
    return address.href;
  }
  function matches(cmd, raw) {
    // Allow a canonical title slug on Reddit's redirect to the same post.
    if (cmd.url) return thread(raw)===cmd.url;
    if (typeof raw!=='string' || !raw.startsWith(origin+'/')) return false;
    try {
      const u=new URL(raw), p=u.searchParams;
      return /^\/search\/?$/.test(u.pathname) && !u.hash && p.get('q')===cmd.query &&
        p.get('sort')==='new' && p.get('t')==='week' && (!p.has('type') || p.get('type')==='posts') &&
        [...p.keys()].every(k=>['q','sort','type','t'].includes(k) && p.getAll(k).length===1);
    } catch { return false; }
  }
  function project(cmd, packet) {
    if (packet?.status==='closed' && cmd.url) return error('This discussion is unavailable for replies.','closed');
    if (packet?.status==='paused') return error(interrupted,'paused');
    if (packet?.status!=='ok') return error(unavailable);
    const rows=packet.reddit;
    if (!Array.isArray(rows) || rows.length>25 || cmd.url && rows.length!==1) return error(unavailable);
    const reddit=[], seen=new Set(), scope=community(cmd.query);
    for (const row of rows) {
      const {url,title,excerpt,published,comments,replies}=row||{};
      if (!url || thread(url)!==url || (cmd.url && cmd.url!==url) || seen.has(url) ||
          !text(title,240) || !title.trim() || !text(excerpt,1000) ||
          !Number.isSafeInteger(published) || published<=0 || published>Date.now()+60000 ||
          !Number.isSafeInteger(comments) || comments< -1 || comments>1000000 ||
          !Array.isArray(replies) || replies.length>6 || !replies.every(r=>text(r,440))) return error(unavailable);
      seen.add(url);
      if (scope && !url.startsWith(origin+'/r/'+scope+'/comments/')) continue;
      if (Date.now()-published>48*3600000) {
        if (cmd.url) return error('This discussion is outside the two-day window.','closed');
        continue;
      }
      reddit.push({url,title,excerpt,published,comments,replies:cmd.url ? replies : []});
    }
    return {status:'ok',reason:'',reddit};
  }

  // The lease is lost permanently on takeover, even if the user switches
  // back to another tab before the reader responds.
  function surrender(id) {
    const job=active;
    if (!job?.reddit || job.reddit.id!==id) return;
    job.reddit.taken=true;
    cancel();
  }
  chrome.tabs.onActivated.addListener(info=>{
    if (!active?.reddit?.alone) surrender(info.tabId);
  });
  chrome.windows?.onFocusChanged?.addListener(id=>{
    const lease=active?.reddit;
    if (lease?.alone && lease.windowId===id) surrender(lease.id);
  });
  function joined(id,windowId) {
    const lease=active?.reddit;
    if (lease && lease.windowId===windowId && lease.id!==id) surrender(lease.id);
  }
  chrome.tabs.onCreated?.addListener(tab=>joined(tab.id,tab.windowId));
  chrome.tabs.onAttached?.addListener((id,info)=>joined(id,info.newWindowId));
  chrome.tabs.onDetached?.addListener(id=>surrender(id));
  chrome.tabs.onReplaced?.addListener((_,removed)=>surrender(removed));
  chrome.tabs.onRemoved?.addListener(id=>surrender(id));
  chrome.tabs.onUpdated.addListener((id,change,tab)=>{
    const lease=active?.reddit;
    if (lease?.id!==id) return;
    if (tab?.active && !lease.alone || tab?.pinned || tab?.incognito || tab?.windowId!==lease.windowId ||
        (change.url && !matches(lease.cmd,change.url))) surrender(id);
  });

  function owned(lease, tab) {
    return !lease.taken && tab?.id===lease.id && tab.windowId===lease.windowId &&
      !tab.incognito && !tab.pinned && (lease.alone ? tab.active : !tab.active && !tab.highlighted) &&
      (!tab.pendingUrl || matches(lease.cmd,tab.pendingUrl)) &&
      (matches(lease.cmd,tab.url) || ((!tab.url || tab.url==='about:blank') && matches(lease.cmd,tab.pendingUrl)));
  }
  async function dedicated(lease) {
    if (!lease.alone) return await ownWindow(lease.windowId) && !lease.taken;
    const win=await chrome.windows.get(lease.windowId,{populate:true});
    return !lease.taken && win?.id===lease.windowId && win.focused===false && !win.incognito &&
      win.type==='normal' && win.tabs?.length===1 && owned(lease,win.tabs[0]);
  }
  async function close(job) {
    const lease=job.reddit;
    if (!lease || lease.taken) return;
    const tab=await chrome.tabs.get(lease.id).catch(()=>null);
    if (!owned(lease,tab) || !await dedicated(lease)) return;
    job.reddit=null;
    await chrome.tabs.remove(lease.id).catch(()=>{});
  }
  async function read(job,cmd,route) {
    if (chrome.permissions && !await chrome.permissions.contains({origins:[origin+'/*']}))
      return error('Allow Circle Bridge to read www.reddit.com in Chrome.');
    await tabQueue;
    const windows=await regularWindows();
    const room=await workspace();
    check(job);
    if (!windows.length) return error('Open a regular Chrome window for Reddit discovery.');
    // Never use the first or most recently focused personal window. When
    // both account tabs are disabled, the temporary tab gets its own window.
    const win=room || await chrome.windows.create({url:route,focused:false,type:'normal',incognito:false});
    if (!Number.isInteger(win?.id) || win.id<0 || !room && (win.focused || win.incognito || win.type!=='normal'))
      return error(interrupted,'paused');
    const created=room ? await chrome.tabs.create({windowId:room.id,url:route,active:false})
      : win.tabs?.[0] || (await chrome.tabs.query({windowId:win.id}))[0];
    if (!Number.isInteger(created?.id) || created.id<0 || created.windowId!==win.id || created.incognito ||
        room && created.active)
      return error(interrupted,'paused');
    const lease=job.reddit={id:created.id,windowId:win.id,cmd,taken:false,alone:!room};
    let timer;
    const stop=new Promise(resolve=>{
      job.stopReading=()=>resolve(null);
      timer=setTimeout(job.stopReading,Math.max(1,cmd.deadline-Date.now()));
    });
    try {
      let attempts=0;
      for (;;) {
        check(job);
        const tab=await chrome.tabs.get(lease.id);
        if (!owned(lease,tab) || tab.discarded || tab.frozen) return error(interrupted,'paused');
        if (tab.status==='complete' && !tab.pendingUrl) {
          if (!await dedicated(lease)) return error(interrupted,'paused');
          check(job);
          // No account, native credentials, job IDs, or unrelated fields
          // enter the isolated reader. Never use Chrome's execution path.
          const request={type:'circleRedditRead',deadline:cmd.deadline,
            ...(cmd.url ? {url:cmd.url} : {query:cmd.query})};
          const packet=await Promise.race([stop,chrome.tabs.sendMessage(lease.id,request,{frameId:0}).catch(()=>undefined)]);
          check(job);
          if (packet!==undefined) {
            const last=await chrome.tabs.get(lease.id);
            check(job);
            if (!owned(lease,last) || !await dedicated(lease) || last.url!==tab.url || last.status!=='complete' ||
                last.pendingUrl || last.discarded || last.frozen) return error(interrupted,'paused');
            const result=project(cmd,packet);
            if (result.status==='paused') lease.taken=true;
            return result;
          }
          // A newly loaded document can report complete just before its
          // document_idle listener is installed. Retry that handshake only.
          if (++attempts>=3) return error(unavailable);
        }
        await Promise.race([stop,sleep(190)]);
      }
    } finally {
      clearTimeout(timer);
      job.stopReading=null;
    }
  }
  async function receive(cmd,channel) {
    if (!B.isID(cmd.id) || channel!==port) return;
    const send=result=>post(channel,{type:'result',id:cmd.id,installation,...result});
    if (!welcomed || !installation || cmd.installation!==installation ||
        !Number.isSafeInteger(cmd.deadline) || cmd.deadline<=Date.now() ||
        cmd.deadline>Date.now()+120000) return send(error(rejected));
    const route=target(cmd);
    if (!route) return send(error(rejected));
    if (focusing || active) {
      if (active?.id!==cmd.id) send(error('Circle Bridge is busy. Try again shortly.','paused'));
      return;
    }
    const job={id:cmd.id,deadline:cmd.deadline,channel};
    active=job;
    let result;
    try {
      result=await read(job,cmd,route);
    } catch {
      result=error(unavailable);
    } finally {
      await close(job).catch(()=>{});
      active=null;
    }
    if (job.cancelled) result=error(interrupted,'paused');
    else if (Date.now()>=cmd.deadline) result=error(ended);
    send(result);
  }
  return {receive};
})();
