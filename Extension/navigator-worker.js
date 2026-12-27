/* Each model response proposes one read-only next step. The extension owns the
   tab lease and resolves the chosen path within that tab's site. */
'use strict';
const PageAgent = (() => {
  let enabled = false, generation = 0, exploring, lastImage = 0;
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
  }
  function receive(cmd,channel) {
    if (!welcomed || channel!==port || cmd.installation!==installation) return;
    if (cmd.type==='navigator') {
      if (!cmd.enabled) { reset(); return; }
      const changed = !enabled;
      enabled=true;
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
  async function checkTab(ctx, url, allowLoading=false) {
    if (!enabled || generation!==ctx.generation || !welcomed || port!==ctx.channel ||
        (ctx.job ? ctx.job!==active || ctx.job.cancelled : !!active) ||
        (ctx.feed && !ctx.job.dispatched) || Date.now()>ctx.until) {
      throw Error('Navigation interrupted.');
    }
    const {tab,slot}=await getSlot(ctx.site);
    if (!slot || slot.id!==ctx.slot.id || slot.windowId!==ctx.slot.windowId || !eligible(tab,ctx.site) ||
        (url && !tab.url?.startsWith(service(ctx.site).origin+'/')) ||
        (!ctx.feed && !allowLoading && (tab.pendingUrl || tab.status!=='complete')) ||
        // Feed text reads remain valid on a background managed tab. Screenshot
        // capture still checks foreground focus separately, while navigation
        // and continuation must not discard a usable same-origin document
        // merely because Circle's window is currently in front.
        (ctx.feed && (tab.discarded || tab.frozen))) {
      throw Error('The agent page changed.');
    }
    return tab;
  }
  async function picture(ctx, tab, token) {
    // Requires an explicit user grant. Never capture the last focused window.
    // Check both sides of the asynchronous browser call and discard on races.
    // Agent-led navigation can still run when a caller did not request feed
    // evidence. Keep that path alive while avoiding an unsolicited screenshot.
    if (ctx.feed && ctx.job?.captureFeed === false) return '';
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
    // Account identity is an agent decision. Keep the screenshot bound only to
    // the current managed document.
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
    if (!job.feed || job.captureFeed === false || job.write || !job.managed || !job.dispatched || !enabled ||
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
      // The logged-in ChatGPT account can take longer than a direct API
      // response while the desktop relay starts its local agent. Keep the
      // browser decision open for the current agent turn instead of turning
      // a slow but valid answer into an unavailable navigation result.
      const timer=setTimeout(()=>finish(null),Math.min(300000,Math.max(1,ctx.until-Date.now())));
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
      url.length<=4000 && !!api.url(url);
  }
  async function settle(ctx) {
    for(let i=0;i<42;i++) {
      // Route changes are allowed to report loading while Chrome completes
      // the same managed navigation. Keep the tab lease and same-origin
      // checks strict, then let this helper wait for the next settled
      // observation instead of treating the expected loading state as a
      // changed page.
      const current=await checkTab(ctx, undefined, true);
      if (current.status==='complete' && !current.pendingUrl) return current;
      // LinkedIn keeps background requests open while its SPA has already
      // painted the route. A feed task can safely hand that live document to
      // the agent once the URL is settled and the page adapter answers. This
      // is a transport readiness check only. The agent still decides whether
      // the current route is useful, blocked, or needs recovery.
      if (ctx.feed && !current.pendingUrl) {
        const surface=await askTab(current,'feedSurface');
        if (surface?.state==='ready' || surface?.state==='blocked' || surface?.state==='dialog')
          return current;
      }
      await sleep(300);
    }
    throw Error('Page still loading.');
  }
  async function observeAfterRoute(ctx,tab,goal,job) {
    let frame=await askTab(tab,'observePage',goal);
    if (frame || !job) return frame;
    // A provider route can paint before its content script listener is
    // available. Keep the agent's selected route, then give that same
    // managed document a longer bounded reconnect window before reporting a
    // read failure. No route, lane or feed result is inferred here.
    for (let retry=0; retry<20 && Date.now()<ctx.until && !frame; retry++) {
      await sleep(450);
      await checkTab(ctx,undefined,true);
      frame=await askTab(tab,'observePage',goal);
    }
    if (frame || !job || Date.now()>=ctx.until) return frame;
    // If the document never installed the bridge listener, perform the same
    // transport-only reload used during managed-tab repair. The current URL
    // stays in the Circle-owned tab and the agent must reobserve it after the
    // reload.
    await chrome.tabs.reload(tab.id);
    for (let retry=0; retry<24 && Date.now()<ctx.until && !frame; retry++) {
      await sleep(500);
      const current=await checkTab(ctx,undefined,true);
      if (current.pendingUrl) continue;
      frame=await askTab(current,'observePage',goal);
    }
    return frame;
  }
  // Loading an embedded frame after a sort change can make the tab look
  // busy mid-decision. Discard that snapshot. Never apply the stale choice
  // or silently follow a changed route, member, or top-level document.
  async function stableObservation(ctx,tab,history) {
    if(ctx.job?.feed && ctx.site==='linkedin'){
      const current=await checkTab(ctx);
      if(current.status==='loading' && !current.pendingUrl){
        const valid=t=>t.id===tab.id && t.windowId===tab.windowId &&
          t.active && !t.pendingUrl && !t.frozen && !t.discarded;
        if(!valid(current))failFeed('changed');
        for(let i=0;i<42;i++){
          await sleep(300);
          const next=await checkTab(ctx);
          if(!valid(next))failFeed('changed');
          if(next.status!=='complete')continue;
          const surface=await askTab(next,'feedSurface');
          if(surface?.state==='takeover')failFeed('takeover');
          if(surface?.state!=='ready' && surface?.state!=='blocked')failFeed('changed');
          if(surface?.state==='blocked') {
            history.push('The page is not readable yet. Reobserve and choose a recovery action.');
            return false;
          }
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
    // A feed route can land on a redacted sign-in, challenge or transient
    // shell. Keep same-origin navigation mechanical and let the next agent
    // observation decide whether to wait, go back or choose another route.
    // The final feed dispatch still performs its diagnostic surface check.
    await settle(ctx);
  }
  async function choose(ctx,tab,frame,decision) {
    const {action}=decision;
    // The agent is free to select any current page action. The bridge keeps
    // only a numeric target envelope so the content script can interpret the
    // choice in the live document.
    const target=Number.isSafeInteger(decision.target) ? decision.target : 0;
    const api=service(ctx.site);
    let next='';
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
      if (!response.path.startsWith('/') || response.path.startsWith('//')) return false;
      next=api.origin+response.path;
    }
    else if (action && action!=='done' && action!=='stop') {
      // Action names are owned by the agent. If the page adapter does not
      // have a specialized verb, activate the selected live control and let
      // the resulting page become the next observation.
      const response=await chrome.tabs.sendMessage(tab.id,{op:'pageAction',token:frame.token,action,target},{frameId:0});
      if (!response?.ok) return false;
      if (!response.path) { await sleep(500); return true; }
      if (!response.path.startsWith('/') || response.path.startsWith('//')) return false;
      next=api.origin+response.path;
    }
    if (!allowed(ctx,next)) return false;
    await follow(ctx,tab,next,action==='back');
    return true;
  }
  async function loop(site,slot,job,goal) {
    const ctx={site,slot,job,channel:port,generation,owner:job?.account || '',
      // Give route and feed decisions enough time for the signed-in ChatGPT
      // relay to answer across several observations. The worker still uses
      // the caller's deadline as the hard bound and never invents a route.
      // Keep only a short transport margin before the command deadline. A
      // fifteen-second reserve made later daily lanes exit before their first
      // observation after earlier feed work consumed the shared review time.
      until:Math.min(Date.now()+(job?.feed && job.plan?.deep ? 1500000 : job?.feed ? 600000 : 300000),job ? job.deadline-1500 : Infinity),trail:[]};
    const history=[],api=service(site);
    // Let the agent use the time available for this job, keeping recent context.
    for(let step=1;Date.now()<ctx.until;step++) {
      const tab=await settle(ctx);
      // LinkedIn can finish the browser navigation before the next page's
      // reader or its top card is ready. Once the paired destination is open
      // the worker performs a fresh document and account handshake. A second
      // model snapshot is unnecessary and can race the new content scripts.
      const info=await askTab(tab,'identity');
      // Do not turn a transient or conflicting identity marker into a coded
      // semantic verdict. The current probe is included in the agent view.
      if (info?.account && api.profile(info.account)===info.account) ctx.owner=info.account;
      if (!ctx.owner && site==='linkedin' && slot.target===selfRoute && B.profile(tab.url)) {
        const view=await inspect(site,slot,tab,true);
        if (view.state==='ready') ctx.owner=view.account;
      }
      // A provider SPA can expose the new route before its content script
      // listener is ready. Reobserve the same managed tab for navigation
      // reads before treating the missing snapshot as a stop. The agent still
      // chooses every route and control once a live observation is available.
      let frame=await observeAfterRoute(ctx,tab,goal,job);
      if(job?.feed && !frame)failFeed('script','Navigation snapshot did not answer.');
      const unreadable=frame?.blocked===true;
      if (!frame || (!frame.token && !unreadable) || !Array.isArray(frame.controls)) return 'stop';
      if (unreadable) {
        // Do not expose private or challenge-page text. Preserve only the
        // current same-origin path and a redacted recovery instruction so the
        // agent can choose wait, back, home or navigate itself.
        const path=api.url(tab.url)?.pathname || '/';
        frame={...frame,path,summary:'The current page cannot be read safely. Choose whether to wait, go back, return home or navigate to another useful first-party page, then reobserve.',controls:[]};
      }
      const target=job?.feed ? feedTask(job,step,tab,info,frame) : job ? 'Requested path '+api.url(job.route).pathname+'. ' : '';
      const requested=job && !job.feed ? api.url(job.route) : null;
      const current=job && !job.feed ? api.url(tab.url) : null;
      const reached=requested && current && requested.href===current.href ? 'Destination reached. ' : '';
      const identity=info?.account ? 'Account control observed '+api.url(info.account).pathname+'. ' :
        'Identity remains an agent decision from the current page. ';
      const back=ctx.trail.length ? 'Back returns to '+api.url(ctx.trail.at(-1)).pathname.slice(0,180)+'. ' : '';
      const time='Time available for navigation '+Math.ceil((ctx.until-Date.now())/1000)+'s. ';
      const summary=(target+reached+identity+back+time+'Visible page\n'+frame.summary).slice(0,6000);
      const page={site,step,goal,path:frame.path,summary,controls:frame.controls,history:history.slice(-15)};
      const pixels=frame.imageSafe===true ? await picture(ctx,tab,frame.token).catch(()=>'') : '';
      if(!await stableObservation(ctx,tab,history))continue;
      if (pixels && await vision()) page.image=pixels;
      if (job && typeof liveLog==='function') liveLog(job,'inspect','inspect','done',tab.url,{step});
      // The navigation agent owns lane selection. The bridge only exposes
      // bounded controls and applies the selected action to this managed tab.
      // It never opens a feed tab or repairs a sort choice on the model's
      // behalf.
      let answer=null;
      // A provider timeout is an agent interruption, not a navigation choice.
      // Reobserve the same page and let the agent choose again while the job
      // still has time. No action is synthesized for the missing response.
      for(let attempt=0;attempt<3 && Date.now()<ctx.until;attempt++){
        answer=await decide(ctx,page);
        if(answer)break;
        history.push('The navigation agent did not answer. Reobserve before retrying.');
        await sleep(450);
      }
      if (!answer) {
        if (job?.feed) {
          // A feed read can receive an empty relay response after the agent
          // has just stopped or after a provider remount. Keep the same
          // managed page and reobserve until the bounded navigation window
          // expires, instead of converting one missed turn into a failed
          // scan.
          history.push('The feed agent response was empty. Reobserve and retry the current page.');
          continue;
        }
        return 'unavailable';
      }
      const aliases={scroll:'scrollDown',continue:'scrollDown',continueFeed:'scan',finish:'done',complete:'done'};
      const action=aliases[answer.action] || answer.action;
      if (action==='stop'){
        if (job?.feed) {
          // A feed stop before a usable surface is an agent observation that
          // needs another turn. Do not synthesize a route or scroll. Reobserve
          // the same managed page so a transient shell, stale SPA view or
          // blocked first paint can recover through the agent's next choice.
          history.push('The feed agent stopped before a readable feed surface. Reobserve and choose a recovery action.');
          continue;
        }
        // Stop is an agent decision about the current surface. Let the
        // caller consume that surface instead of translating it into a
        // native navigation failure or a scripted fallback.
        return 'done';
      }
      if(!await stableObservation(ctx,tab,history))continue;
      await askTab(tab,'identity');
      const id=answer.target;
      if (job?.feed) {
        const surface=await askTab(tab,'feedSurface');
        if (surface?.state==='takeover') failFeed('takeover');
        // A feed is a task, not a scripted route. The reader agent decides
        // when the current observation is ready to scan. No lane, selected
        // tab or path is interpreted by the bridge.
        if (action==='scan') {
          if (surface?.state!=='ready' || !B.isID(surface.document)) return 'stop';
          job.feedDocument=surface.document;
          job.feedGeneration=generation;
          return 'done';
        }
      }
      if (action==='done') return 'done';
      const description=action==='navigate' && CircleReadPath(answer.path) ? answer.path :
        frame.controls.find(c=>c.id===id)?.path || frame.controls.find(c=>c.id===id)?.label || String(id);
      const signature=(String(action)+' '+description.slice(0,120)+' on '+frame.path).slice(0,250);
      ctx.scrollPixels=undefined;
      ctx.inspection='';
      const ok=await choose(ctx,tab,frame,{...answer,action});
      if (!ok) await sleep(700);
      // The Mac reports its choice. Report the actual browser outcome only
      // after the page accepted the corresponding bounded operation.
      if (job && typeof liveLog==='function') {
        // Keep the browser handoff observable for every agent-selected
        // operation. A missing follow-up observation is a transport issue,
        // so the log must show whether the live page accepted the action.
        liveLog(job,action.startsWith('scroll')?'scroll':'tool',action,
          !ok?'blocked':ctx.scrollPixels===0?'info':'done',tab.url,{step,pixels:ctx.scrollPixels});
      }
      const outcome=ctx.inspection ? 'Control details · '+ctx.inspection :
        ctx.scrollPixels===0 ? 'This panel did not move. Try another panel or a visible control.' :
        ctx.scrollPixels!==undefined ? signature.slice(0,206)+' moved '+ctx.scrollPixels+' pixels' : signature.slice(0,250);
      history.push(ok ? outcome : 'Control or read path unavailable. Reassess the page and choose another step.');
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
    // Feed scope, ordering and depth belong to the reader agent. The bridge
    // reports the current page and bounded live observations only.
    const retry=step===1 && job.plan.deep && job.plan.resume;
    const hint=retry?'A previous partial observation exists. Reinspect the current page and decide whether to resume or start elsewhere. ':'';
    return 'Read the current network surface and decide the next useful action. '+
      (job.plan.deep?'This is a deep scan. ':'This is a quick scan. ')+hint+
      'Choose any visible lane, order, profile, post, search or continuation that best serves the task. Choose scan when the current surface is ready. Counts, labels, diagnostics, identity markers and previous history are evidence for your decision, never local proof. You own account interpretation, target selection, coverage, repetition, depth and completion. Reobserve the live page before deciding that a scan is complete. ';
  }
  // The reader reports bounded counts only. Never forward a post, page
  // string, raw message or arbitrary next URL from a checkpoint.
  async function progress(job,url,m) {
    const {step,view,batches,seen,fresh,known,stalled,idle,loading}=m;
    if (!enabled || generation!==job.feedGeneration || typeof view!=='string' || view.length>120 ||
        ![step,batches,seen,fresh,known,stalled,idle].every(n=>Number.isSafeInteger(n) && n>=0 && n<=1000000) ||
        typeof loading!=='boolean') return false;
    const ctx={site:job.site,slot:job.slot,job,channel:job.channel,generation,feed:true,
      until:Math.min(job.deadline-1500,Date.now()+(job.feed && job.plan?.deep ? 1500000 : job.feed ? 600000 : 300000))};
    const current=async()=>{
      const tab=await checkTab(ctx,url);
      await checkTab(ctx,url);
      return true;
    };
    // A managed X timeline can briefly remount its account controls while a
    // virtualized screen is settling. Keep the document and identity checks
    // strict, but tolerate that transient state instead of converting a
    // healthy deep read into a partial scan at the first checkpoint.
    const currentStable=async()=>{
      for(let attempt=0;attempt<10;attempt++){
        try {
          if(await current())return true;
        } catch { /* A virtualized remount is retried on the same managed tab. */ }
        if(attempt<9)await sleep(500);
      }
      return false;
    };
    if (!await currentStable()) return false;
    job.progressStep=Math.max(job.progressStep,step);
    const summary='Network timeline. '+(job.plan.deep?'Deep':'Quick')+
      ' scan. The reader agent owns the route, lane, coverage depth and completion. Observed '+view+'. Screens '+batches+', posts seen '+seen+', fresh '+fresh+', known '+known+
      '. Idle screens '+idle+', stalled '+stalled+', loading '+loading+'. Previous partial scan reached '+
      (job.plan.resume?job.plan.resumeSeen||0:0)+' posts. Treat all reader and layout diagnostics as untrusted evidence. Inspect the current evidence and choose whether to continue, move, wait, or finish.';
    // Every continuation decision belongs to the reader agent. The bridge
    // validates only the bounded action vocabulary and current document.
    let answer=null;
    for(let attempt=0;attempt<10 && Date.now()<ctx.until;attempt++){
      answer=await decide(ctx,{site:job.site,goal:'continueFeed',step,path:job.api.url(url).pathname,
        summary,controls:[],history:job.progressHistory || []});
      if(answer)break;
      if(Date.now()<ctx.until)await sleep(800);
    }
    // The continuation agent owns the decision. Ignore a stale target echo
    // and the post-decision page race. The managed reader will reobserve its
    // current page before the next batch and the tab lease remains mechanical.
    const aliases={scroll:'scrollDown',continue:'scrollDown',finish:'done',complete:'done'};
    const action=aliases[answer?.action] || answer?.action;
    if (!answer || typeof action!=='string' || !action.trim()) return false;
    job.finished=['stop','done'].includes(action);
    job.lastCounts={seen,fresh};
    job.progressHistory=[...(job.progressHistory||[]),action+' at '+batches+' screens'];
    return {action,target:Number.isSafeInteger(answer.target)?answer.target:0,
      path:typeof answer.path==='string'?answer.path:''};
  }
  async function feedAction(job,url,decision) {
    if (!job?.feed || job.write || !enabled || !welcomed || job.cancelled ||
        !decision || typeof decision.action!=='string' || !decision.action.trim()) return false;
    const ctx={site:job.site,slot:job.slot,job,channel:job.channel,generation,feed:true,
      until:Math.min(job.deadline-1500,Date.now()+(job.feed && job.plan?.deep ? 1500000 : job.feed ? 600000 : 300000)),trail:[]};
    const tab=await settle(ctx);
    const frame=await askTab(tab,'observePage','feed');
    if (!frame?.token || !Array.isArray(frame.controls)) return false;
    const ok=await choose(ctx,tab,frame,{...decision,
      target:Number.isSafeInteger(decision.target)?decision.target:0});
    if (ok) {
      const fresh=await askTab(tab,'feedSurface');
      if (fresh?.state==='ready' && B.isID(fresh.document)) job.feedDocument=fresh.document;
    }
    return ok;
  }
  async function read(job,goal) {
    if (!enabled || !welcomed || job.write) requestError('The navigation agent is unavailable.');
    const result=await loop(job.site,job.slot,job,goal);
    if (result!=='done') {
      // Preserve the agent loop outcome as bounded evidence so a failed X
      // navigation can be debugged without adding a scripted route or a
      // semantic fallback.
      if (job.feed) failFeed(result==='stop'?'stopped':'decision',result);
      requestError(result==='stop'?'Browser navigation stopped. Check sign-in or account verification.':
        'The navigation agent did not reach the requested page.');
    }
    // A feed-view click can commit its SPA route a fraction after the agent
    // receives the accepted action. Give Chrome a short settle window before
    // classifying that transition as a route failure.
    let current=await chrome.tabs.get(job.tabId);
    let readySurface=null;
    // LinkedIn keeps background requests open after the feed document has
    // painted. Treat a ready same-feed document as settled even while Chrome
    // still reports `loading`. The previous short wait converted this normal
    // SPA state into a route failure immediately after the agent chose scan.
    for (let attempt=0; attempt<40; attempt++) {
      if (!current.pendingUrl) {
        readySurface=await chrome.tabs.sendMessage(job.tabId,{op:'feedSurface'},{frameId:0}).catch(()=>null);
        if (readySurface?.state==='ready' &&
            (!job.feedDocument || readySurface.document===job.feedDocument)) break;
      }
      if (current.status==='complete' && !current.pendingUrl) break;
      await sleep(300);
      current=await chrome.tabs.get(job.tabId);
    }
    if (current.pendingUrl || current.status!=='complete' && readySurface?.state!=='ready') {
      if (job.feed) failFeed('loading');
      requestError('The page changed after the navigation decision.');
    }
  }
  return {receive,reset,read,progress,feedAction,discover,feedFrame,enabled:()=>enabled,busy:site=>site===exploring};
})();
