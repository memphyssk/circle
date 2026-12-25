// Circle's diagnostic CDP client. The only entry point is the extension
// action popup. Each panel has one tab, origin, private port and deadline.
(() => {
  'use strict';
  const runtime=chrome.runtime, api=chrome.debugger;
  const panelURL=runtime.getURL('cdp.html');
  const duration=15*60*1000;
  const pending=new Map(), sessions=new Map();
  const expression='('+CircleDOMProbe.toString()+')()';
  const suitable='Choose an ordinary HTTP or HTTPS tab. Chrome settings, the Web Store and private tabs cannot be inspected.';
  function targetURL(raw) {
    try {
      const u=new URL(raw);
      if(!['https:','http:'].includes(u.protocol) || u.username || u.password ||
         u.hostname==='chromewebstore.google.com' || (u.hostname==='chrome.google.com' && u.pathname.startsWith('/webstore'))) return null;
      return u;
    } catch {return null;}
  }
  async function open(selection) {
    // Select independently of the popup. Discard a stale tab or origin.
    const [tab]=await chrome.tabs.query({active:true,currentWindow:true});
    const url=targetURL(tab?.url);
    if (!url || tab.incognito || tab.discarded || !Number.isInteger(tab.id) || tab.id<0) return {error:suitable};
    if(tab.id!==selection.tabId || tab.windowId!==selection.windowId || url.origin!==selection.origin)
      return {error:'The selected tab changed. Reopen Circle Bridge from that tab.'};
    if(tab.pendingUrl && targetURL(tab.pendingUrl)?.origin!==url.origin) return {error:'Wait for the page to finish loading.'};
    const current=sessions.get(tab.id);
    if(current) {
      if(current.windowId!=null) await chrome.windows.update(current.windowId,{focused:true});
      return {ok:true};
    }
    const key=crypto.randomUUID();
    // Only the random handshake goes in the new window URL. Consume it once.
    pending.set(key,{tabId:tab.id,originalWindow:tab.windowId,origin:url.origin,host:url.hostname,at:Date.now()});
    const timer=setTimeout(()=>pending.delete(key),10000);
    try {
      await chrome.windows.create({type:'popup',url:panelURL+'#'+key,width:900,height:780,focused:false});
      return {ok:true};
    } catch {
      clearTimeout(timer);
      pending.delete(key);
      return {error:'Chrome could not open the debugger window.'};
    }
  }
  function platform(host) {
    if(host==='x.com' || host==='www.x.com')return 'x';
    if(host==='www.linkedin.com' || host==='linkedin.com')return 'linkedin';
    if(host==='www.reddit.com' || host==='reddit.com')return 'reddit';
    return 'web';
  }
  function report(s,event) {
    const {dom,metrics}=s.view;
    logDebugger({event,site:platform(s.host),requests:s.requests,errors:s.errors,failed:s.failed,
      editors:dom?.editors.length||0,nodes:Math.min(metrics?.nodes||0,10000000)});
  }
  function active(s) {return sessions.get(s.tabId)===s && !s.closed;}
  function send(s) {
    try {s.panel.postMessage(s.view);} catch {finish(s,'Panel closed.');}
  }
  function add(s,row) {
    if(!row || !active(s))return;
    if(row.kind==='network'){
      s.requests=Math.min(10000,s.requests+1);
      if(row.level==='error')s.failed=Math.min(10000,s.failed+1);
    }else if(row.level==='error')s.errors=Math.min(10000,s.errors+1);
    const rows=s.view.events;
    rows.push({at:Date.now(),...row});
    if(rows.length>300)rows.splice(0,rows.length-300);
  }
  function finish(s,message,error=false,detached=false) {
    if(s.closed)return;
    s.closed=true;
    clearTimeout(s.deadline);
    clearInterval(s.tick);
    if(s.logged)report(s,'end');
    s.view.status=error?'error':'ended';
    s.view.message=message;
    // Keep the reservation until a pending attach or detach completes.
    // A canceled attach must never detach a later session on this tab.
    void (async()=>{
      try {
        if(!detached && s.attaching) {
          await s.attaching;
          await api.detach(s.target);
        }
      } catch {} finally {
        if(sessions.get(s.tabId)===s)sessions.delete(s.tabId);
      }
    })();
    send(s);
  }
  function inScope(s,raw) {
    if(!active(s))return false;
    if(targetURL(raw)?.origin===s.origin)return true;
    finish(s,'The tab changed origin. Start a new session on the new page.');
    return false;
  }
  async function command(s,method,params={}) {
    if(!active(s) || Date.now()>=s.view.expires)throw new Error('ended');
    return await api.sendCommand(s.target,method,params);
  }
  async function root(s) {
    const tree=await command(s,'Page.getFrameTree');
    const frame=tree?.frameTree?.frame;
    if(!frame?.id || !inScope(s,frame.url))return null;
    return frame.id;
  }
  async function sample(s) {
    if(s.reading || !active(s) || s.view.status!=='live')return;
    s.reading=true;
    const generation=s.generation;
    try {
      const frameId=await root(s);
      if(!frameId || generation!==s.generation)return;
      s.frameId=frameId;
      if(s.performance) {
        const metrics=await command(s,'Performance.getMetrics').catch(()=>null);
        if(!active(s)||generation!==s.generation)return;
        s.view.metrics=s.project.metrics(metrics);
      }
      if(!s.context) {
        const world=await command(s,'Page.createIsolatedWorld',{frameId,worldName:'Circle diagnostic measurements'});
        if(!active(s)||generation!==s.generation)return;
        s.context=world.executionContextId;
      }
      if(!Number.isInteger(s.context))throw new Error('world unavailable');
      const read=await command(s,'Runtime.evaluate',{contextId:s.context,expression,
        returnByValue:true,silent:true,timeout:850,awaitPromise:false,userGesture:false});
      if(!active(s)||generation!==s.generation)return;
      if(read.exceptionDetails || !Array.isArray(read.result?.value?.editors))throw new Error('measurement unavailable');
      const dom=read.result.value, prev=s.view.dom;
      s.view.dom=dom;
      s.view.message='';
      if(!prev || prev.focus!==dom.focus || JSON.stringify(prev.editors)!==JSON.stringify(dom.editors) ||
        prev.dialogs!==dom.dialogs || prev.busy!==dom.busy || prev.errors!==dom.errors) {
        const editor=dom.editors.find(e=>e.focused) || dom.editors[0];
        const fields=[dom.focus+' focus',dom.editors.length+' editors'];
        if(editor)fields.push(editor.characters+' structured / '+editor.innerCharacters+' rendered');
        if(dom.dialogs)fields.push(dom.dialogs+' dialogs');
        if(dom.busy)fields.push(dom.busy+' busy');
        add(s,{kind:'page',level:'normal',label:prev?'Page state changed':'Page state',detail:fields.join(' · ')});
      }
    } catch {
      if(active(s) && generation===s.generation) {
        s.context=null;
        s.view.dom=null;
        s.view.message='Waiting for the document. Network and console recording continue.';
      }
    } finally {
      s.reading=false;
      if(active(s))send(s);
    }
  }
  async function start(s) {
    const tab=await chrome.tabs.get(s.tabId);
    if(tab.incognito || tab.discarded || !inScope(s,tab.url))return finish(s,suitable,true);
    if(!tab.active || tab.windowId!==s.originalWindow || (tab.pendingUrl && targetURL(tab.pendingUrl)?.origin!==s.origin))
      return finish(s,'The inspected tab changed before the session started.',true);
    s.attaching=api.attach(s.target,'1.3');
    await s.attaching;
    if(!active(s))return;
    await command(s,'Page.enable');
    s.frameId=await root(s);
    if(!s.frameId)return finish(s,'Chrome did not return the top frame.',true);
    s.collect=true;
    await command(s,'Runtime.enable');
    await command(s,'Network.enable',{maxPostDataSize:0});
    await command(s,'Log.enable').catch(()=>{});
    s.performance=await command(s,'Performance.enable').then(()=>true,()=>false);
    if(!active(s))return;
    s.view.status='live';
    s.view.message='';
    s.logged=true;
    report(s,'start');
    send(s);
    void sample(s);
    let ticks=0;
    s.tick=setInterval(()=>{
      if(!active(s))return;
      if(Date.now()>=s.view.expires)return finish(s,'The 15-minute session ended.');
      if(++ticks%2===0)void sample(s);
      if(ticks%10===0)report(s,'sample');
      send(s);
    },1000);
  }
  function clear(s) {
    s.view.events=[];
    s.view.dom=s.view.metrics=null;
    s.requests=s.failed=s.errors=0;
    s.generation++;
    s.project=CircleCDPEvents.create(s.origin);
    send(s);
  }
  runtime.onConnect.addListener(panel=>{
    if(!panel.name?.startsWith('circle-debug:'))return;
    const from=panel.sender;
    const key=panel.name.slice('circle-debug:'.length);
    const grant=pending.get(key);
    if(from?.id!==runtime.id || from.url?.split('#')[0]!==panelURL || from.tab?.incognito ||
       from.frameId!==0 || !grant || Date.now()-grant.at>10000 || sessions.has(grant.tabId)) {
      panel.disconnect();return;
    }
    pending.delete(key);
    const now=Date.now();
    const s={...grant,target:{tabId:grant.tabId},windowId:from.tab?.windowId,panel,
      view:{host:grant.host,status:'starting',message:'Connecting to Chrome…',version:runtime.getManifest().version,
        started:now,expires:now+duration,events:[],dom:null,metrics:null},
      project:CircleCDPEvents.create(grant.origin),closed:false,generation:0,requests:0,errors:0,failed:0};
    sessions.set(s.tabId,s);
    s.deadline=setTimeout(()=>finish(s,'The 15-minute session ended.'),duration);
    panel.onDisconnect.addListener(()=>finish(s,'Panel closed.'));
    panel.onMessage.addListener(choice=>{
      if(choice==='stop')finish(s,'Recording stopped.');
      if(choice==='clear')clear(s);
    });
    send(s);
    void start(s).catch(()=>finish(s,'Chrome could not attach. Check site restrictions or an existing DevTools session, then reopen the panel.',true));
  });
  api.onDetach.addListener(({tabId})=>{
    const s=sessions.get(tabId);
    if(s)finish(s,'Chrome ended this debugging session.',false,true);
  });
  chrome.tabs.onRemoved.addListener(id=>{
    const s=sessions.get(id);
    if(s)finish(s,'The tab closed.');
  });
  chrome.tabs.onUpdated.addListener((id,change)=>{
    const s=sessions.get(id);
    if(s && change.url)inScope(s,change.url);
  });
  api.onEvent.addListener((source,method,params={})=>{
    const s=sessions.get(source.tabId);
    if(!s || !active(s) || source.sessionId || !s.collect)return;
    if(method==='Page.frameNavigated' && params.frame && !params.frame.parentId) {
      if(!inScope(s,params.frame.url))return;
      s.frameId=params.frame.id;
      s.context=null;s.generation++;
      s.view.dom=null;s.view.metrics=null;
    }
    if(method==='Page.navigatedWithinDocument' && (params.frameId!==s.frameId || !inScope(s,params.url)))return;
    if(method==='Runtime.executionContextsCleared') {s.context=null;s.generation++;s.view.dom=null;}
    if(method==='Runtime.executionContextDestroyed' && params.executionContextId===s.context) {s.context=null;s.generation++;}
    const stamp=method==='Log.entryAdded'?params.entry?.timestamp:method.startsWith('Runtime.')?params.timestamp:null;
    if(stamp>0 && stamp<s.view.started)return;
    add(s,s.project.event(method,params));
  });
  globalThis.CircleDebugger=Object.freeze({open});
})();
