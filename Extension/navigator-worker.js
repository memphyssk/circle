/* Each model response proposes one read-only next step. The extension owns the
   tab lease and resolves the chosen path within that tab's site. */
'use strict';
const PageAgent = (() => {
  let enabled = false, generation = 0, exploring, lastImage = 0;
  let expected = {};
  const pending = new Map();
  let paintEpoch=0;
  chrome.tabs.onActivated.addListener(()=>{++paintEpoch;});
  chrome.tabs.onUpdated.addListener((_,change)=>{
    if(change.url || change.status==='loading') ++paintEpoch;
  });
  function reset() {
    enabled=false;
    ++generation;
    for (const resolve of [...pending.values()]) resolve(null);
    expected={};
  }
  function receive(cmd,channel) {
    if (!welcomed || channel!==port || cmd.installation!==installation) return;
    if (cmd.type==='navigator') {
      if (!cmd.enabled) { reset(); return; }
      const changed = !enabled || sites.some(k=>expected[k]!==cmd[k]);
      enabled=true;
      expected={linkedin:cmd.linkedin, x:cmd.x};
      if (changed) schedule(200);
    } else if (cmd.type==='pageDecision') {
      pending.get(cmd.id)?.(cmd.error ? null : cmd);
    }
  }
  async function vision() {
    if (!chrome.tabs.captureVisibleTab || !chrome.permissions?.contains) return false;
    return (await chrome.storage.local.get('visionEnabled')).visionEnabled===true &&
      await chrome.permissions.contains({origins:['<all_urls>']});
  }
  chrome.permissions?.onRemoved?.addListener(removed=>{
    if (removed.origins?.includes('<all_urls>')) {
      void chrome.storage.local.set({visionEnabled:false});
    }
  });
  async function checkTab(ctx, url) {
    if (!enabled || generation!==ctx.generation || !welcomed || port!==ctx.channel ||
        (ctx.job ? ctx.job!==active || ctx.job.cancelled : !!active) ||
        (ctx.feed && !ctx.job.dispatched) || Date.now()>ctx.until) {
      throw Error('Navigation interrupted.');
    }
    const {tab,slot}=await getSlot(ctx.site);
    if (!slot || slot.id!==ctx.slot.id || slot.windowId!==ctx.slot.windowId || !eligible(tab,ctx.site) ||
        loginPath(ctx.site,tab.url) || (url && (tab.url!==url || tab.pendingUrl || tab.status!=='complete')) ||
        (ctx.feed && (!tab.active || tab.discarded || tab.frozen))) {
      if(ctx.job && !ctx.job.write && ctx.site==='linkedin' && ctx.job.route===B.origin+'/notifications/'){
        if(!slot || slot.id!==ctx.slot.id || slot.windowId!==ctx.slot.windowId)throw Error('The notifications tab moved or lost its lease.');
        if(!eligible(tab,ctx.site) || loginPath(ctx.site,tab.url))throw Error('The notifications tab left the signed-in site.');
        throw Error('The notifications page changed during inspection.');
      }
      throw Error('The agent page changed.');
    }
    return tab;
  }
  async function picture(ctx, tab, token) {
    // Requires an explicit user grant. Never capture the last focused window.
    // Check both sides of the asynchronous browser call and discard on races.
    if (!await vision() || !await ownWindow(tab.windowId)) return '';
    if (!tab.active && ctx.feed) return '';
    if (!tab.active) await chrome.tabs.update(tab.id,{active:true});
    await sleep(Math.max(100,lastImage+650-Date.now()));
    const selected=async()=>{
      const same=await checkTab(ctx,tab.url);
      const selection=await chrome.tabs.query({windowId:tab.windowId,active:true});
      return same.active && selection.length===1 && selection[0].id===tab.id &&
        await ownWindow(tab.windowId) && await vision();
    };
    if (ctx.feed && !await feedSafe(ctx,tab,token)) return '';
    if (!await selected()) return '';
    lastImage=Date.now();
    const epoch=paintEpoch;
    const jpeg=await chrome.tabs.captureVisibleTab(tab.windowId,{format:'jpeg',quality:57});
    if (typeof jpeg!=='string' || !jpeg.startsWith('data:image/jpeg;base64,') ||
        jpeg.length>1500000 || !await selected() || epoch!==paintEpoch) return '';
    const safe=await chrome.tabs.sendMessage(tab.id,{op:'checkImage',token},{frameId:0});
    return safe?.ok===true && epoch===paintEpoch ? jpeg : '';
  }
  async function feedSafe(ctx,tab,token) {
    const info=await askTab(tab,'identity');
    if (!info || info.signedOut || info.conflict || info.interrupted || info.account!==ctx.job.account ||
        (expected[ctx.site] && expected[ctx.site]!==ctx.job.account)) return false;
    const safe=await chrome.tabs.sendMessage(tab.id,{op:'checkImage',token},{frameId:0});
    return safe?.ok===true;
  }
  // Only the video crop may leave the service worker. Inset its edges when
  // the screenshot has a fractional number of pixels per CSS pixel.
  async function cropVideo(jpeg,{x,y,width,height,viewportWidth,viewportHeight}) {
    const prefix='data:image/jpeg;base64,';
    const bytes=Uint8Array.from(atob(jpeg.slice(prefix.length)),c=>c.charCodeAt(0));
    const image=await createImageBitmap(new Blob([bytes],{type:'image/jpeg'}));
    try {
      const sx=image.width/viewportWidth, sy=image.height/viewportHeight;
      if (Math.abs(sx-sy)*Math.min(viewportWidth,viewportHeight)>2) return '';
      const left=Math.ceil(sx*x), top=Math.ceil(sy*y);
      const w=Math.floor(sx*(x+width))-left, h=Math.floor(sy*(y+height))-top;
      if (w<1 || h<1) return '';
      const scale=Math.min(1,640/Math.max(w,h));
      const canvas=new OffscreenCanvas(Math.round(w*scale),Math.round(h*scale));
      canvas.getContext('2d').drawImage(image,left,top,w,h,0,0,canvas.width,canvas.height);
      for (const quality of [0.72,0.5]) {
        const blob=await canvas.convertToBlob({type:'image/jpeg',quality});
        if (blob.type!=='image/jpeg' || !blob.size || prefix.length+4*Math.ceil(blob.size/3)>180000) continue;
        const data=new Uint8Array(await blob.arrayBuffer());
        let binary='';
        for (let i=0;i<data.length;i+=8192) binary+=String.fromCharCode(...data.subarray(i,i+8192));
        return prefix+btoa(binary);
      }
      return '';
    } finally { image.close(); }
  }
  async function feedFrame(job,url,box) {
    if (!job.feed || job.write || !job.managed || !job.dispatched || !enabled ||
        job!==active || !matchesTab(job,url) || !isFeed(job.site,url) ||
        !box || typeof OffscreenCanvas==='undefined' || typeof createImageBitmap!=='function') return '';
    const epoch=paintEpoch;
    const ctx={site:job.site,slot:job.slot,job,channel:job.channel,generation,feed:true,
      until:Math.min(job.deadline,Date.now()+1150)};
    const {x,y,width,height,viewportWidth,viewportHeight}=box;
    if (![x,y,width,height,viewportWidth,viewportHeight].every(Number.isSafeInteger) ||
        x<0 || y<0 || width<95 || height<63 || viewportWidth>32768 || viewportHeight>32768 ||
        x+width>viewportWidth || y+height>viewportHeight || !await vision()) return '';
    const tab=await checkTab(ctx,url);
    if (tab.id!==job.tabId || tab.windowId!==job.windowId) return '';
    const frame=await askTab(tab,'observePage');
    if (epoch!==paintEpoch || !frame?.token || frame.blocked || frame.imageSafe!==true ||
        frame.path!==job.api.url(url)?.pathname ||
        frame.summary?.split('\n',1)[0]!=='Viewport '+viewportWidth+' × '+viewportHeight) return '';
    const jpeg=await picture(ctx,tab,frame.token);
    if (!jpeg || epoch!==paintEpoch) return '';
    const crop=await cropVideo(jpeg,box);
    if (!crop || !await feedSafe(ctx,tab,frame.token) || !await ownWindow(tab.windowId) || !await vision()) return '';
    await checkTab(ctx,url);
    return epoch===paintEpoch && generation===ctx.generation && Date.now()<ctx.until &&
      job.dispatched && job===active && !job.cancelled ? crop : '';
  }
  function decide(ctx,page) {
    const id=crypto.randomUUID().replace(/-/g,'');
    return new Promise(resolve=>{
      const timer=setTimeout(()=>finish(null),Math.min(24000,Math.max(1,ctx.until-Date.now())));
      function finish(result) {
        clearTimeout(timer);
        pending.delete(id);
        resolve(result);
      }
      pending.set(id,finish);
      post(ctx.channel,{type:'observePage',id,installation,page});
    });
  }
  function allowed(ctx, url) {
    const api=service(ctx.site);
    return typeof url==='string' && url.startsWith(api.origin+'/') &&
      CircleReadPath(url.slice(api.origin.length)) && !!api.url(url);
  }
  async function settle(ctx) {
    for(let i=0;i<42;i++) {
      const current=await checkTab(ctx);
      if (current.status==='complete' && !current.pendingUrl) return current;
      await sleep(300);
    }
    throw Error('Page still loading.');
  }
  // Loading an embedded frame after a sort change can make the tab look
  // busy mid-decision. Discard that snapshot. Never apply the stale choice
  // or silently follow a changed route, member, or top-level document.
  async function stableObservation(ctx,tab,history) {
    if(ctx.job?.feed && ctx.site==='linkedin'){
      const current=await checkTab(ctx);
      if(current.status==='loading' && current.url===tab.url && !current.pendingUrl){
        const valid=t=>t.id===tab.id && t.windowId===tab.windowId && t.url===tab.url &&
          t.active && !t.pendingUrl && !t.frozen && !t.discarded;
        if(!valid(current))failFeed('changed');
        for(let i=0;i<42;i++){
          await sleep(300);
          const next=await checkTab(ctx);
          if(!valid(next))failFeed('changed');
          if(next.status!=='complete')continue;
          const live=await askTab(next,'identity');
          const surface=await askTab(next,'feedSurface');
          if(surface?.state==='takeover' || live?.interrupted)failFeed('takeover');
          if(surface?.state==='blocked' || live?.signedOut)failFeed('login');
          if(surface?.state!=='ready' || surface.document!==ctx.job.navigationDocument)failFeed('changed');
          if(live?.conflict || live?.account!==ctx.job.account || !PageAgent.matchesPair(ctx.site,ctx.job.account))failFeed('account');
          await checkTab(ctx,tab.url);
          history.push('Loading finished in the same document. Reinspect the controls before making a new choice.');
          return false;
        }
        failFeed('loading');
      }
    }
    await checkTab(ctx,tab.url);
    return true;
  }
  async function follow(ctx,tab,url,back) {
    await checkTab(ctx,tab.url);
    // Keep an agent-only trail. Back never consumes a previous browser
    // session's history, and a second Back goes farther rather than forward.
    if (back) ctx.trail.pop();
    else if (url!==tab.url && allowed(ctx,tab.url)) ctx.trail.push(tab.url);
    await navigate(ctx.site,ctx.slot,url,ctx.job,tab.url);
    await sleep(600);
    if (ctx.job?.feed) await verifyFeed(ctx.job,'observe');
    else await settle(ctx);
  }
  async function choose(ctx,tab,frame,decision) {
    const {action,target}=decision;
    if (!Number.isInteger(target) || target<0 || target!==0 &&
        !['open','inspect','scrollUp','scrollDown'].includes(action)) return false;
    if (action!=='navigate' && decision.path) return false;
    if (ctx.job?.feed && ['target','self'].includes(action)) return false;
    const api=service(ctx.site);
    let next='',accountLink=false;
    if (action==='wait') { await sleep(1200); return true; }
    if (action==='navigate') {
      if (!CircleReadPath(decision.path)) return false;
      next=api.origin+decision.path;
    }
    else if (action==='home') next=home(ctx.site);
    else if (action==='self' && ctx.site==='linkedin') next=selfRoute;
    else if (action==='back') next=ctx.trail.at(-1);
    else if (action==='target' && ctx.job) next=ctx.job.route;
    else if (['open','inspect','scrollUp','scrollDown'].includes(action)) {
      const control=frame.controls.find(c=>c.id===target);
      if ((!control && target) || (action==='open' || action==='inspect') && !control) return false;
      const event={op:'pageAction',token:frame.token,action,target};
      if(action.startsWith('scroll')) event.liveLog=true;
      const response=await chrome.tabs.sendMessage(tab.id,event,{frameId:0});
      if (!response?.ok) return false;
      if (action==='inspect') {
        if (typeof response.detail!=='string' || !response.detail || response.detail.length>216 || response.path)
          return false;
        ctx.inspection=response.detail;
        return true;
      }
      if (action!=='open' && response.path) return false;
      if (event.liveLog && Number.isSafeInteger(response.pixels) && Math.abs(response.pixels)<=1000000)
        ctx.scrollPixels=response.pixels;
      if (!response.path) { await sleep(action==='open'?650:400); return true; }
      if (!control || control.role!=='link' || response.region!==control.region ||
          control.path!==response.path || !response.path.startsWith('/') || response.path.startsWith('//')) return false;
      next=api.origin+response.path;
      const profile=api.profile(next);
      // A chosen link in a post or suggestion is never identity evidence.
      accountLink=!!profile && frame.signedIn===true && control.region==='account';
      if (accountLink && !ctx.job) {
        if (ctx.owner && ctx.owner!==profile) throw Error('Conflicting accounts.');
        ctx.owner=profile;
      }
    }
    if (!allowed(ctx,next)) return false;
    await follow(ctx,tab,next,action==='back');
    if (accountLink && !ctx.job) {
      const current=await checkTab(ctx);
      if (api.profile(current.url)===ctx.owner) {
        ctx.slot.accountLink=ctx.owner;
        await saveSlot(ctx.site,ctx.slot);
      }
    }
    return true;
  }
  // An account link revealed by the model must still be a first-party
  // account control. Recheck signed-in UI at the resulting destination.
  async function linkedProfile(site,slot,tab) {
    if (!slot.accountLink || service(site).profile(tab.url)!==slot.accountLink ||
        service(site).profile(slot.target)!==slot.accountLink) return '';
    const frame=await askTab(tab,'observePage');
    if (!frame?.signedIn || frame.blocked || frame.path!==service(site).url(tab.url)?.pathname) return '';
    return slot.accountLink;
  }
  async function loop(site,slot,job,goal) {
    const ctx={site,slot,job,channel:port,generation,owner:job?.account || '',
      until:Math.min(Date.now()+95000,job ? job.deadline-33000 : Infinity),trail:[]};
    const history=[],api=service(site);
    // Let the agent use the time available for this job, keeping recent context.
    for(let step=1;Date.now()<ctx.until;step++) {
      const tab=await settle(ctx);
      // The notification center replaces its navigation controls while
      // hydrating. Once the exact read destination is open, go straight to
      // the worker's fresh account check instead of recapturing that menu.
      if(job && !job.write && site==='linkedin' && goal==='notifications' &&
          job.route===B.origin+'/notifications/' && matchesTab(job,tab.url))return 'done';
      // LinkedIn can finish the browser navigation before the next page's
      // reader or its top card is ready. Once the paired destination is open
      // the worker performs a fresh document and account handshake. A second
      // model snapshot is unnecessary and can race the new content scripts.
      const info=await askTab(tab,'identity');
      if (job?.feed) {
        if(!info)failFeed('script','Account probe did not answer.');
        if(info.interrupted)failFeed('takeover');
        if(info.signedOut)failFeed('login');
        if(info.conflict || info.account && info.account!==job.account)failFeed('account');
      }
      if (!info || info.signedOut || info.conflict || info.interrupted) return 'stop';
      if (info.account && (job && info.account!==job.account ||
          ctx.owner && info.account!==ctx.owner)) return 'stop';
      if (info.account && api.profile(info.account)===info.account) ctx.owner=info.account;
      if (!ctx.owner && site==='linkedin' && slot.target===selfRoute && B.profile(tab.url)) {
        const view=await inspect(site,slot,tab,true);
        if (view.state==='ready') ctx.owner=view.account;
      }
      const frame=await askTab(tab,'observePage',goal);
      if(job?.feed){
        if(!frame)failFeed('script','Navigation snapshot did not answer.');
        if(frame.blocked)failFeed('stopped','Page privacy check blocked observation.');
        if(frame.path!==api.url(tab.url)?.pathname)failFeed('changed','Page changed during observation.');
        if(!frame.token || !Array.isArray(frame.controls))failFeed('stopped','No valid navigation controls.');
      }
      if (!frame || frame.blocked || !frame.token || !Array.isArray(frame.controls) ||
          frame.path!==api.url(tab.url)?.pathname) return 'stop';
      const target=job?.feed ? feedTask(job,step,tab,info,frame) : job ? 'Requested path '+api.url(job.route).pathname+'. ' : '';
      const reached=job && !job.feed && matchesTab(job,tab.url) ? 'Destination reached. ' : '';
      const identity=info.account ? 'Account control identified '+api.url(info.account).pathname+'. ' :
        expected[site] && api.profile(expected[site]) ? 'Saved profile '+api.url(expected[site]).pathname+' needs verification. ' :
        'No verified identity yet. ';
      const back=ctx.trail.length ? 'Back returns to '+api.url(ctx.trail.at(-1)).pathname.slice(0,180)+'. ' : '';
      const time='Time available for navigation '+Math.ceil((ctx.until-Date.now())/1000)+'s. ';
      const summary=(target+reached+identity+back+time+'Visible page\n'+frame.summary).slice(0,6000);
      const page={site,step,goal,path:frame.path,summary,controls:frame.controls,history:history.slice(-15)};
      const pixels=frame.imageSafe===true && (!job?.feed || info.account===job.account) ? await picture(ctx,tab,frame.token).catch(()=>'') : '';
      if(!await stableObservation(ctx,tab,history))continue;
      if (pixels && await vision()) page.image=pixels;
      if (job && typeof liveLog==='function') liveLog(job,'inspect','inspect','done',tab.url,{step});
      // X exposes stable Following and For you tabs on the managed home
      // timeline. Bind feed reads to those exact visible controls before
      // asking the model for any other navigation. This keeps a slow or
      // unavailable planning response from turning a lane transition into
      // a partial scan when the requested view is already explicit.
      let answer;
      if (job?.feed && site==='x') {
        const requested=job.plan?.lane;
        const laneLabel=value=>{
          let s=String(value||'').toLowerCase().trim();
          if (s.includes('(')) s=s.slice(0,s.indexOf('(')).trim();
          s=s.replace(/\s+selected$/,'').trim();
          if (s==='following') return 'following';
          if (s==='for you' || s==='foryou') return 'forYou';
          return '';
        };
        const feedControls=frame.controls.filter(c=>c.region==='feed' &&
          ['tab','button'].includes(c.role) && !c.path);
        const selected=feedControls.find(c=>c.selected===true && laneLabel(c.label)===requested);
        const targetControl=feedControls.find(c=>laneLabel(c.label)===requested);
        if (targetControl && !selected) {
          const ok=await choose(ctx,tab,frame,{action:'open',target:targetControl.id});
          history.push(ok ? 'Selected the requested X timeline tab.' :
            'The requested X timeline tab was unavailable.');
          if (ok) continue;
        } else if (selected) {
          answer={action:'scan',target:selected.id};
        } else if (['following','forYou'].includes(requested) && matchesTab(job,tab.url)) {
          // X can briefly remount the timeline tab group after a lane switch.
          // Keep the explicit agent request alive for one bounded wait instead
          // of handing a transient empty control set to the planner, which can
          // stop the scan before the reader has started.
          answer={action:'wait',target:0};
        }
      }
      // LinkedIn's feed picker is a bounded two-step state machine. Resolve
      // the requested sort before consulting the general navigation model so
      // a planner response cannot start a scan on the visible default sort.
      // The control snapshot is the only authority for this transition.
      if (job?.feed && site==='linkedin') {
        const requested=job.plan?.lane;
        const laneLabel=value=>{
          let s=String(value||'').toLowerCase().trim();
          if (s.includes('(')) s=s.slice(0,s.indexOf('(')).trim();
          s=s.replace(/^sort by\s*:?\s*/,'').replace(/^select feed view:\s*/,'').trim();
          s=s.replace(/\s+first$/,'').trim();
          if (/relevant|relevan|top|relevanz/.test(s)) return 'relevant';
          if (/recent|latest|newest|fecha|date|neueste/.test(s)) return 'recent';
          return '';
        };
        const controls=frame.controls.filter(c=>!c.path && ['button','tab','menuitem','option'].includes(c.role));
        const trigger=controls.find(c=>/^(?:sort by|select feed view)\b/i.test(c.label));
        const selected=controls.find(c=>c.selected===true && c.region==='feed');
        const current=laneLabel(selected?.label) || laneLabel(trigger?.label);
        const expanded=!!trigger && /expanded\b/i.test(trigger.label);
        const option=controls.find(c=>laneLabel(c.label)===requested &&
          !/^(?:sort by|select feed view)\b/i.test(c.label));
        if (requested && current!==requested) {
          if (expanded && option) answer={action:'open',target:option.id};
          else if (!expanded && trigger) answer={action:'open',target:trigger.id};
          else if (option) answer={action:'open',target:option.id};
        } else if (requested && current===requested && !expanded) {
          answer={action:'scan',target:selected?.id || 0};
        }
      }
      if (!answer) answer=await decide(ctx,page);
      // A LinkedIn feed scan may receive a planner stop while the requested
      // sort is already visibly selected. The stop is safe to recover only
      // when the same bounded feed control still proves the requested lane
      // and the tab is on the managed Home route. Keep the planner in charge
      // everywhere else, but do not turn a transient provider stop into a
      // false partial scan when the exact read-only start state is present.
      if (job?.feed && site==='linkedin' && answer?.action==='stop' &&
          matchesTab(job,tab.url) && !frame.controls.some(c=>c.region==='feed' &&
            /expanded\b/i.test(c.label || ''))) {
        const laneLabel=value=>{
          let s=String(value||'').toLowerCase().trim();
          if (s.includes('(')) s=s.slice(0,s.indexOf('(')).trim();
          s=s.replace(/^sort by\s*:?\s*/,'').replace(/^select feed view:\s*/,'').trim();
          s=s.replace(/\s+first$/,'').trim();
          if (/relevant|relevan|top|relevanz/.test(s)) return 'relevant';
          if (/recent|latest|newest|fecha|date|neueste/.test(s)) return 'recent';
          return '';
        };
        const requested=job.plan?.lane;
        const feedControls=frame.controls.filter(c=>c.region==='feed' &&
          ['button','tab'].includes(c.role) && !c.path);
        const selected=feedControls.find(c=>c.selected===true);
        const current=laneLabel(selected?.label) ||
          laneLabel(feedControls.find(c=>/^(?:sort by|select feed view)\b/i.test(c.label))?.label);
        if (selected && current===requested)
          answer={action:'scan',target:selected.id};
      }
      // A manual brief can request the current home timeline without naming
      // a ranking lane. If the managed page exposes one unambiguous selected
      // feed control, the agent can start a read-only scan from that current
      // view even when the provider decision is unavailable.
      if (!answer && job?.feed && job.plan?.lane==='home') {
        const selected=frame.controls.filter(c=>c.region==='feed' &&
          (c.selected===true || /\(current\)/i.test(c.label || '') ||
           /^select feed view\s*:/i.test(c.label || '') || /^sort by\s*:/i.test(c.label || '')) &&
          ['button','tab'].includes(c.role) && !c.path);
        if (selected.length===1 && !/expanded\b/i.test(selected[0].label || ''))
          answer={action:'scan',target:0};
      }
      if (!answer) return 'unavailable';
      // LinkedIn's feed picker is a two-step control. A model can return a
      // scan action while another sort is still selected. Correct that
      // action through the same bounded control snapshot before a reader is
      // allowed to start. The model still decides when to stop and which
      // non-lane controls to use.
      if (job?.feed && site==='linkedin' && answer.action==='scan') {
        const laneLabel=value=>{
          let s=String(value||'').toLowerCase().trim();
          if (s.includes('(')) s=s.slice(0,s.indexOf('(')).trim();
          s=s.replace(/^sort by\s*:?\s*/,'').replace(/^select feed view:\s*/,'').trim();
          s=s.replace(/\s+first$/,'').trim();
          if (/relevant|relevan|top|relevanz/.test(s)) return 'relevant';
          if (/recent|latest|newest|fecha|date|neueste/.test(s)) return 'recent';
          return '';
        };
        const requested=job.plan?.lane;
        const controls=frame.controls.filter(c=>c.region==='feed' &&
          ['button','tab'].includes(c.role) && !c.path);
        const trigger=controls.find(c=>/^(?:sort by|select feed view)\b/i.test(c.label));
        const selected=controls.find(c=>c.selected===true);
        const current=laneLabel(selected?.label) || laneLabel(trigger?.label);
        const expanded=!!trigger && /expanded\b/i.test(trigger.label);
        const option=controls.find(c=>laneLabel(c.label)===requested &&
          !/^(?:sort by|select feed view)\b/i.test(c.label));
        if (expanded && option) answer={action:'open',target:option.id};
        else if (expanded && current===requested && trigger) answer={action:'open',target:trigger.id};
        else if (!expanded && current!==requested && trigger) answer={action:'open',target:trigger.id};
        else if (!expanded && current!==requested && option) answer={action:'open',target:option.id};
      }
      if (answer.action==='stop'){
        if(job?.feed)failFeed('stopped','Planner stopped on '+(matchesTab(job,tab.url)?'Home':'another page')+
           ' at step '+step+' with '+frame.controls.filter(c=>c.region==='feed').length+' feed controls.');
        return 'stop';
      }
      if(!await stableObservation(ctx,tab,history))continue;
      const live=await askTab(tab,'identity');
      if(job?.feed){
        if(!live)failFeed('script','Final account probe did not answer.');
        if(live.interrupted)failFeed('takeover');
        if(live.signedOut)failFeed('login');
        if(live.conflict || live.account && live.account!==job.account)failFeed('account');
      }
      if (!live || live.interrupted || live.conflict || live.signedOut ||
          (live.account && ctx.owner && live.account!==ctx.owner)) return 'stop';
      const {action,target:id}=answer;
      if (job?.feed) {
        const surface=await askTab(tab,'feedSurface');
        if (surface?.state==='takeover') failFeed('takeover');
        if (surface?.state==='blocked') failFeed('login');
        if (surface?.state!=='ready' || surface.document!==job.navigationDocument) failFeed('changed');
        // A feed is a task, not a requested path. Starting a sweep is
        // a separate model decision after reaching the network timeline.
        if (action==='scan' && matchesTab(job,tab.url)) {
          // A change of SPA sort/tab can leave both the URL and document
          // ID intact. Re-observe the view before handing it to the reader.
          const current=await askTab(tab,'observePage','feed');
          const controls=f=>JSON.stringify(f.controls.filter(c=>c.region==='feed').map(c=>[c.id,c.role,c.label,c.selected]));
          if (!current?.token || current.blocked || current.path!==frame.path || !Array.isArray(current.controls))
            failFeed('stopped','The final view was blocked or changed.');
          if (controls(frame)!==controls(current)) {
            history.push('The visible feed controls changed. Inspect the new view before choosing scan.');
            await sleep(700);
            continue;
          }
          // A model can identify a localized view based on its context.
          // Only the *current* selected affordance can attest to that view.
          // Recheck its label against the document when the reader starts.
          const selected=current.controls.filter(c=>c.region==='feed' && c.selected===true);
          if (id!==0 && (selected.length!==1 || selected[0].id!==id ||
              !['tab','button'].includes(selected[0].role) || selected[0].path)) failFeed('stopped','Selected feed control was ambiguous.');
          job.plan={...job.plan,selectedLabel:id ? selected[0].label : ''};
          job.feedDocument=surface.document;
          job.feedGeneration=generation;
          return 'done';
        }
        if (action==='scan' && !matchesTab(job,tab.url)) {
          // A modal or a soft navigation can leave a detail route on
          // screen with the Home controls still visible underneath it.
          if(site==='x' && !job.recheckRoute && frame.imageSafe===true){
            job.recheckRoute=true;
            history.push('This is not the Home timeline. If safe, select Home and inspect again before scanning.');
            await sleep(600);
            continue;
          }
          failFeed('route','Scan requested away from Home.');
        }
        if (!['open','inspect','wait','back','home','navigate','scrollUp','scrollDown'].includes(action))
          failFeed('stopped','No valid timeline action was selected.');
      }
      if (action==='done') {
        if (!job || matchesTab(job,tab.url)) return 'done';
        history.push('Requested destination is not open yet.');
        await sleep(700);
        continue;
      }
      const chosen=id && frame.controls.find(c=>c.id===id);
      if (id && !chosen) {
        if(job?.feed)failFeed('stopped','Requested control no longer exists.');
        return 'stop';
      }
      const description=action==='navigate' && CircleReadPath(answer.path) ? answer.path :
        chosen ? chosen.path || chosen.label || String(id) : String(id);
      const signature=(String(action)+' '+description.slice(0,120)+' on '+frame.path).slice(0,250);
      ctx.scrollPixels=undefined;
      ctx.inspection='';
      const ok=await choose(ctx,tab,frame,answer);
      if (!ok) await sleep(700);
      // The Mac reports its choice. Report the actual browser outcome only
      // after the page accepted the corresponding bounded operation.
      if (job && typeof liveLog==='function' && ['open','wait','scrollDown','scrollUp'].includes(action)) {
        liveLog(job,action.startsWith('scroll')?'scroll':'tool',action,
          !ok?'blocked':ctx.scrollPixels===0?'info':'done',tab.url,{step,pixels:ctx.scrollPixels});
      }
      const outcome=ctx.inspection ? 'Control details · '+ctx.inspection :
        ctx.scrollPixels===0 ? 'This panel did not move. Try another panel or a visible control.' :
        ctx.scrollPixels!==undefined ? signature.slice(0,206)+' moved '+ctx.scrollPixels+' pixels' : signature.slice(0,250);
      history.push(ok ? outcome : 'Control or read path unavailable. Reassess the page and choose another step.');
      if (ok && job?.ownerSource && !matchesTab(job,tab.url) && ['open','target','self','back','navigate'].includes(action) &&
          matchesTab(job,(await settle(ctx)).url)) return 'done';
    }
    return 'limit';
  }
  function discover(site,slot,explicit,unidentified) {
    if (!enabled || !welcomed || active) return false;
    if (exploring) return exploring===site || !slot.explored;
    const age=Date.now()-(slot.explored || 0);
    if (age < (explicit?10000:unidentified?1800000:86400000)) return false;
    exploring=site;
    slot.explored=Date.now();
    void (async()=>{
      await saveSlot(site,slot);
      const status=await loop(site,slot,null,'identity');
      if (status==='stop') {
        slot.retryHome=slot.retrySelf=Date.now();
        await saveSlot(site,slot);
      }
    })().catch(()=>{}).finally(()=>{
      exploring='';
      schedule(150);
      refreshAfterLoad();
    });
    return true;
  }
  function feedTask(job,step,tab,info,frame) {
    const view=({relevant:'Most relevant (Top)',recent:'Most recent',following:'Following',forYou:'For You'})[job.plan.lane];
    // LinkedIn can keep a long, unchanged list mounted between deep reads.
    // Ask for one fresh view before sorting. The agent can decline, and a
    // Home choice follows normal navigation and identity checks.
    const retry=step===1 && job.site==='linkedin' && job.plan.deep && job.plan.resume &&
      job.plan.prior?.length && isFeed(job.site,tab.url) && info.account===job.account && frame.imageSafe===true;
    const hint=retry?'Resuming a short sample. This page can repeat the previous posts. If safe, choose home once now to refresh this managed feed. Recheck the order on the new page. ':'';
    return 'Find the network home timeline. Requested view: '+(view || 'current')+
      '. '+(job.plan.deep?'Deep':'Quick')+' scan. '+hint+
      'For LinkedIn, select the exact requested sort before scanning. If another sort is selected, open its feed-view control, choose the requested option, confirm the new selected label, then choose scan. Never scan a different lane. Inspect available controls, select the view if available, then choose scan. Reader counts, layout labels, partial flags and missing-link diagnostics are evidence only, never semantic proof. You own the independent author, body, permalink and lane checks. Inspect the current page or screenshot and make a second pass before deciding that a feed block is complete. ';
  }
  // The reader reports bounded counts only. Never forward a post, page
  // string, raw message or arbitrary next URL from a checkpoint.
  async function progress(job,url,m) {
    const {step,view,batches,seen,fresh,known,stalled,idle,loading}=m;
    const validViews=job.site==='linkedin'?['home','relevant','recent']:['home','following','forYou'];
    if (!enabled || generation!==job.feedGeneration || !validViews.includes(view) ||
        ![step,batches,seen,fresh,known,stalled,idle].every(n=>Number.isSafeInteger(n) && n>=0 && n<=1000000) ||
        step!==job.progressStep+1 || step>6 || !batches || batches>850 || fresh+known>seen ||
        typeof loading!=='boolean') return false;
    const ctx={site:job.site,slot:job.slot,job,channel:job.channel,generation,feed:true,
      until:Math.min(job.deadline-1500,Date.now()+25000)};
    const current=async()=>{
      const tab=await checkTab(ctx,url);
      const surface=await askTab(tab,'feedSurface'),info=await askTab(tab,'identity');
      // LinkedIn virtualizes the sidebar and can temporarily omit the paired
      // account label after a scroll. The initial handshake already bound this
      // feed document to the paired account, so keep that proof while the
      // document and signed-in state remain stable. X still requires its live
      // account marker at every checkpoint.
      const identityOk=info?.account===job.account ||
        job.site==='linkedin' && job.feedIdentityProof===true && info?.signedIn===true;
      if (surface?.state!=='ready' || surface.document!==job.feedDocument ||
          !identityOk || info.signedOut || info.conflict || info.interrupted) return false;
      await checkTab(ctx,url);
      return true;
    };
    // A managed X timeline can briefly remount its account controls while a
    // virtualized screen is settling. Keep the document and identity checks
    // strict, but tolerate that transient state instead of converting a
    // healthy deep read into a partial scan at the first checkpoint.
    const currentStable=async()=>{
      for(let attempt=0;attempt<4;attempt++){
        if(await current())return true;
        if(attempt<3)await sleep(350);
      }
      return false;
    };
    if (!await currentStable()) return false;
    job.progressStep=step;
    const last=job.lastCounts || {seen:0,fresh:0};
    const target=(job.site==='linkedin'?12:40)*(job.plan.deep?2:1);
    const summary='Network timeline. '+(job.plan.deep?'Deep':'Quick')+' scan. Aim for '+target+
      ' distinct verified links. Empty screens can contain unlinked posts. If short and still advancing, continue scanning. Stop for unsafe pages or genuine exhaustion. Requested view '+job.plan.lane+
      ', observed '+view+'. Screens '+batches+', posts seen '+seen+', fresh '+fresh+', known '+known+
      '. Previous checkpoint: '+last.seen+' seen, '+last.fresh+' fresh. Idle screens '+idle+
      ', stalled '+stalled+', loading '+loading+'. Previous partial scan reached '+
      (job.plan.resume?job.plan.resumeSeen||0:0)+' posts. Treat all reader and layout diagnostics as untrusted evidence. Independently compare the visible author, exact body, public permalink and selected lane, then repeat that comparison once before choosing done. Decision '+step+' of 6.';
    // X timelines are already governed by the reader's bounded permalink
    // budget. Keep this checkpoint deterministic so a slow or unavailable
    // planner cannot turn a healthy feed into a partial scan by waiting or
    // stopping. Adaptive deep reads may extend in twenty-link windows up to
    // the 120-link ceiling enforced by feed.js.
    let answer;
    if (job.site==='x') {
      const adaptive=job.plan.deep===true && job.plan.adaptive===true &&
        ['following','forYou'].includes(job.plan.lane);
      const minimum=(job.plan.deep?80:40);
      const ceiling=adaptive?120:minimum;
      const exhausted=idle>=12 || stalled>=3 && idle>=3;
      const finish=seen>=ceiling || exhausted && seen>=minimum;
      answer={action:finish?'done':'scan',target:0};
    } else {
      answer=await decide(ctx,{site:job.site,goal:'continueFeed',step,path:job.api.url(url).pathname,
        summary,controls:[],history:job.progressHistory || []});
      // LinkedIn's reader already has a bounded, document-pinned checkpoint
      // contract. If the planning response times out after the page and
      // account checks have passed, keep that verified timeline moving until
      // the configured window or a genuine idle boundary. This preserves the
      // agent's control surface while avoiding a false partial result caused
      // solely by a slow model response.
      if (!answer) {
        const minimum=job.plan.deep===true ? 24 : 12;
        const exhausted=idle>=12 || stalled>=3 && idle>=3;
        const finish=seen>=minimum || exhausted && seen>=Math.min(minimum,12);
        answer={action:finish?'done':'scan',target:0};
      }
    }
    if (answer?.target!==0 || !['scan','scrollUp','wait','stop','done'].includes(answer.action) ||
        !await currentStable()) return false;
    job.finished=['stop','done'].includes(answer.action);
    job.lastCounts={seen,fresh};
    job.progressHistory=[...(job.progressHistory||[]),answer.action+' at '+batches+' screens'];
    return {action:answer.action};
  }
  async function read(job,goal) {
    if (!enabled || !welcomed || job.write) requestError('The navigation agent is unavailable.');
    const result=await loop(job.site,job.slot,job,goal);
    if (result!=='done') {
      if (job.feed) failFeed(result==='stop'?'stopped':'decision');
      requestError(result==='stop'?'Browser navigation stopped. Check sign-in or account verification.':
        'The navigation agent did not reach the requested page.');
    }
    const current=await chrome.tabs.get(job.tabId);
    if (current.status!=='complete' || current.pendingUrl || !matchesTab(job,current.url)) {
      if (job.feed) failFeed('route');
      requestError('The page changed after the navigation decision.');
    }
  }
  return {receive,reset,read,progress,discover,linkedProfile,feedFrame,enabled:()=>enabled,busy:site=>site===exploring,
    paired:site=>!!expected[site],matchesPair:(site,account)=>!expected[site] || expected[site]===account};
})();
