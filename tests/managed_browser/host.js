/* For the Chromium headless-shell smoke test only. The worker and content scripts
   run verbatim. This is the Chrome transport, not an extension or a browser plugin. */
(() => {
  const ID = 'jjodpeaohgfhmjdmkfeijagdakdegppi';
  const base = 'chrome-extension://' + ID + '/';
  const event = () => {
    const listeners = [];
    return {addListener(f){listeners.push(f)},fire(...args){return listeners.map(f=>f(...args))}};
  };
  const retain = name => ({
    async get(keys){
      const db = JSON.parse(localStorage[name] || '{}');
      if(!keys)return db;
      if(typeof keys==='string')keys=[keys];
      return Array.isArray(keys) ? Object.fromEntries(keys.filter(k=>k in db).map(k=>[k,db[k]])) : {...keys,...db};
    },
    async set(v){localStorage[name]=JSON.stringify({...JSON.parse(localStorage[name]||'{}'), ...v})},
    async remove(key){const db = JSON.parse(localStorage[name]||'{}');for(const k of [key].flat()) delete db[k];localStorage[name]=JSON.stringify(db)},
    async setAccessLevel(){}
  });
  const tabs=JSON.parse(localStorage.tabs||JSON.stringify(initialTabs));
  const save=()=>localStorage.tabs=JSON.stringify(tabs);
  const eventlog=JSON.parse(localStorage.eventlog||'[]');
  function eventLog(...args){
    eventlog.push(args);
    localStorage.eventlog=JSON.stringify(eventlog);
  }
  window.sim = {tabs, online:true, messages:[], eventlog, close(id) {
    const index=tabs.findIndex(t=>t.id===id);
    if(index<0) throw Error('missing tab');
    eventLog('remove',id);
    const [gone]=tabs.splice(index,1);save();
    const rem=tabs.filter(t=>t.windowId===gone.windowId);
    if(gone.active && rem.length)rem[0].active=true;
    save();
    chrome.tabs.onRemoved.fire(id,{windowId:gone.windowId,isWindowClosing:rem.length===0});
  },async navigate(id,url){
    const t=tabs.find(tab=>tab.id===id);eventLog('navigate',id,url);
    t.pendingUrl=url;t.status='loading';t.discarded=false;save();
    chrome.tabs.onUpdated.fire(id,{status:'loading'},{...t});
    const destination=await openPage(id,url);
    if(!tabs.includes(t))return;
    t.url=destination;delete t.pendingUrl;save();
    chrome.tabs.onUpdated.fire(id,{url:t.url},{...t});
    t.status='complete';save();
    chrome.tabs.onUpdated.fire(id,{status:'complete'},{...t});
  },native(packet){
    if(packet.type==='navigator')sim.port.enabled=packet.enabled;
    sim.port.onMessage.fire({installation:sim.messages.find(m=>m.type==='hello').installation,...packet});
  }};
  window.importScripts = (...paths) => {
    for (const path of paths) if (!loadedScripts.includes(path)) throw Error('missing import '+path);
  };
  // The model is replaced by a deterministic policy. It sees only the
  // serialized page observation, never the DOM, tab IDs or fixture state.
  function decide(page) {
    const {site,path,controls,goal}=page;
    const open=control=>({action:'open',target:control.id});
    if (goal==='continueFeed') return {action:'done',target:0};
    if (goal==='feed') {
      const onNetwork=site==='linkedin'?/^\/feed\/?$/:/^\/home\/?$/;
      if (!onNetwork.test(path)) {
        const home=controls.find(c=>c.region==='navigation' && c.label==='Home' && onNetwork.test(c.path));
        return home?open(home):{action:'home',target:0};
      }
      const views=controls.filter(c=>c.region==='feed');
      if (/Requested view: Most recent/i.test(page.summary)) {
        const recent=views.find(c=>/^(most )?recent$/i.test(c.label));
        const sort=views.find(c=>/^sort by: (top|most relevant)/i.test(c.label));
        if (recent || sort) return open(recent || sort);
      }
      if (/Requested view: Following/i.test(page.summary)) {
        const following=views.find(c=>/^following$/i.test(c.label));
        if (following) return open(following);
      }
      return {action:'scan',target:0};
    }
    if (page.goal!=='identity') {
      return {action:page.summary.includes('Destination reached')?'done':'target',target:0};
    }
    const profile=controls.find(c=>c.path && /^(view )?profile$/i.test(c.label));
    if (site==='linkedin' && /^\/feed\/?$/.test(path)) {
      // Explore a byline first. Viewing it cannot pair that author as us.
      const byline=controls.find(c=>c.label==='Someone Else');
      if (!page.history.length && byline) return open(byline);
      if (profile) return open(profile);
      const menu=controls.find(c=>/my space/i.test(c.label));
      if (menu) return open(menu);
    }
    if (site==='linkedin' && path==='/in/someone-else/') return {action:'back',target:0};
    if (site==='x' && /^\/home\/?$/.test(path) && profile) return open(profile);
    if (site==='linkedin' ? /^\/in\/[^/]+\/?$/i.test(path) : /^\/[a-z\d_]+\/?$/i.test(path))
      return {action:'done',target:0};
    return {action:'wait',target:0};
  }
  const onMessage=event();
  window.chrome={};window.chrome.runtime={
    id:ID,getURL:path=>base+path,getManifest:()=>({version:versionTag}),
    connectNative(host){
      if(host!=='com.circle.bridge')throw Error('bad host');
      const p=sim.port={onMessage:event(),onDisconnect:event(),postMessage(packet){
        sim.messages.push(packet);
        if(packet.type==='hello'&&!p.welcomed&&sim.online){
          p.welcomed=true;
          setTimeout(()=>p.onMessage.fire({type:'welcome'}),0);
        }
        if (simulateModel && packet.type==='hello' && packet.linkedInState && !p.enabled) {
          p.enabled=true;
          setTimeout(()=>p.onMessage.fire({type:'navigator',installation:packet.installation,enabled:true}),0);
        }
        if (simulateModel && packet.type==='observePage') {
          const decision=decide(packet.page);
          const {site,goal,path,controls}=packet.page;
          eventLog('decision',site,goal,path,decision.action,controls.find(c=>c.id===decision.target)?.label||'');
          const answer={type:'pageDecision',installation:packet.installation,id:packet.id,...decision};
          setTimeout(()=>{
            // Neither stale decisions nor a different installation gets to
            // redirect, stop or complete a pending observation.
            p.onMessage.fire({...answer,id:'00000000000000000000000000000000',action:'stop',target:0});
            p.onMessage.fire({...answer,installation:'unrelated-installation',action:'stop',target:0});
            p.onMessage.fire(answer);
          },15);
        }
      },disconnect(){this.onDisconnect.fire()}};
      if(!sim.online)setTimeout(()=>p.onDisconnect.fire(),0);
      return p;
    },
    onStartup:event(),onInstalled:event(),onMessage,
  };
  window.deliver = (packet,sender={url:base+'popup.html',origin:base.slice(0,-1),id:ID})=>new Promise((resolve,reject)=>{
    const wait=onMessage.fire(packet,sender,resolve);
    if(!wait.includes(true))resolve(undefined);
    setTimeout(()=>reject(Error('response timeout')),window.deliveryFixture?27000:5100);
  });
  window.chrome.tabs={
    onCreated:event(),onActivated:event(),onUpdated:event(),onRemoved:event(),onReplaced:event(),
    async query(q={}){
      return tabs.filter(t=>(!q.active||t.active)&&(!q.windowId||q.windowId===t.windowId)&&(!q.url||[q.url].flat().some(u=>t.url?.startsWith(u.replace(/\*$/,''))))).map(t=>({...t}));
    },
    async get(id){const t=tabs.find(t=>t.id===id);if(!t)throw Error('no tab');return {...t}},
    async create(params){
      const id=Number(localStorage.next||100);localStorage.next=id+1;
      const t={id,windowId:1,incognito:false,active:true,status:'loading', ...params};
      if(t.active)tabs.filter(q=>q.windowId===t.windowId).forEach(t=>t.active=false);
      tabs.push(t);save();
      this.onCreated.fire({...t});void sim.navigate(id,t.url);return {...t};
    },
    async update(id,params){
      eventLog('update',id,params);
      const t=tabs.find(t=>t.id===id);
      if(params.active)tabs.filter(q=>q.windowId===t.windowId).forEach(t=>t.active=false);
      const {url,...props}=params;
      Object.assign(t,props);save();
      if(params.active)this.onActivated.fire({tabId:id,windowId:t.windowId});
      if(url)void sim.navigate(id,url);
      return {...t};
    },
    async sendMessage(id,m,opts){
      if(opts && opts.frameId!==undefined && opts.frameId!==0)throw Error('Expected top frame');
      if(!['identity','discover','run','cancel','observePage','pageAction','checkImage','feedSurface','deliveryEvidence'].includes(m.op))throw Error('Unexpected request '+m.op);
      if(m.op==='deliveryEvidence'){
        if(!simulateModel || id<100 || !m.cmd.reconcile && !window.deliveryFixture)throw Error('Unexpected delivery check');
        eventLog(m.op,id);
      }
      if(m.op==='observePage'||m.op==='pageAction'){
        if(!simulateModel || id<100)throw Error('Unexpected page navigation request');
        eventLog(m.op,id,m.action,m.target);
      }
      if(m.op==='run'){
        eventLog('run',id,m.cmd.source,m.managed);
        if(m.cmd.type!=='read' && !(window.deliveryFixture && m.cmd.type==='execute' && m.managed && id>=100 && m.cmd.account==='https://x.com/circle_reader'))throw Error('Read-only test');
      }
      return await askPage(id,m);
    },
    async captureVisibleTab(windowId,options){
      const t=tabs.find(t=>t.active&&t.windowId===windowId);
      if(!allowVision || windowId===1 || !(t?.id>=100))throw Error('Out of scope capture');
      eventLog('capture',t.id);
      return await capturePage(t.id,options);
    },
    async reload(id){eventLog('reload',id);const t=await this.get(id);void sim.navigate(id,t.url)},
    async remove(id){sim.close(id)}
  };
  function wins(params={}){return [...new Set(tabs.map(t=>t.windowId))].map(id=>({
      id,incognito:false,type:'normal',focused:id===1,
      ...(params.populate?{tabs:tabs.filter(t=>t.windowId===id).map(t=>({...t}))}:{})
  }))}
  window.chrome.windows={onCreated:event(),onFocusChanged:event(),onRemoved:event(),getAll:async(params)=>wins(params),getLastFocused:async()=>wins()[0],
      get:async (id,params)=>wins(params).find(w=>w.id===id),
      create:async (params)=>{
        const id=Math.max(...wins().map(t=>t.id))+1;
        eventLog('window',id,params);
        const t=await chrome.tabs.create({windowId:id,url:params.url,active:true});
        const win=wins({populate:true}).find(w=>w.id===id);chrome.windows.onCreated.fire(win);
        return win;
      },
      update:async (id,params)=>{eventLog('focus',id,params);return wins().find(w=>w.id===id)}};
  window.chrome.storage={local:retain('circleLocal'),session:retain('circleSession'),onChanged:event()};
  window.chrome.permissions={contains:async options=>allowVision||!options.origins?.includes('<all_urls>'),onRemoved:event(),onAdded:event()};
  if(allowVision)void chrome.storage.local.set({visionEnabled:true});
  window.chrome.alarms={onAlarm:event(),create:async()=>{},get:async()=>undefined};
  window.addEventListener('unhandledrejection',event=>console.error('unhandled',String(event.reason)));
})();
