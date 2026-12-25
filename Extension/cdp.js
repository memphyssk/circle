(() => {
  'use strict';
  const key=location.hash.slice(1);
  history.replaceState(null,'',location.pathname);
  let live=null, state=null;
  const view=CircleCDPView.create({
    stop(){live?.postMessage('stop');},
    clear(){
      if(live)live.postMessage('clear');
      else if(state){state.events=[];state.metrics=state.dom=null;view.render(state);}
    }
  });
  function disconnected() {
    live=null;
    if(state?.status==='ended' || state?.status==='error')return;
    const now=Date.now();
    state={host:'',version:chrome.runtime.getManifest().version,started:now,expires:now,
      events:[],metrics:null,dom:null,...state,status:'error',
      message:'The session is unavailable. Reopen Debug this tab from Circle Bridge on the page you want to inspect.'};
    view.render(state);
  }
  if(!/^[a-f0-9-]{36}$/.test(key))return disconnected();
  try {
    live=chrome.runtime.connect({name:'circle-debug:'+key});
    live.onMessage.addListener(data=>{state=data;view.render(data);});
    live.onDisconnect.addListener(()=>{void chrome.runtime.lastError;disconnected();});
    window.addEventListener('pagehide',()=>live?.disconnect(),{once:true});
  } catch {disconnected();}
})();
