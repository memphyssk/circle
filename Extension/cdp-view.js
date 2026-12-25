// The view only receives projected diagnostics. It has no debugger access.
(() => {
  'use strict';
  const byID=id=>document.getElementById(id);
  const number=new Intl.NumberFormat('en-US',{maximumFractionDigits:1});
  const fmt=v=>Number.isFinite(v)?number.format(v):'—';
  const stamp=new Intl.DateTimeFormat('en-GB',{hour:'2-digit',minute:'2-digit',second:'2-digit',hourCycle:'h23'});
  const categories={network:'Network',console:'Console',error:'Error',page:'Page'};
  const statuses={starting:'Starting',live:'Live',ended:'Ended',error:'Stopped'};
  const editorType={contenteditable:'Rich text',textarea:'Text area',textbox:'Text box'};
  const isError=e=>e.kind==='error'||e.level==='error';
  function put(el,value) {
    if(el.textContent!==value)el.textContent=value;
  }
  function element(tag,text) {
    const node=document.createElement(tag);
    if(text!=null)node.textContent=text;
    return node;
  }
  function fieldList(container,fields) {
    const targets={};
    for(const [key,name] of Object.entries(fields)){
      const row=element('div');
      targets[key]=element('dd','—');
      row.append(element('dt',name),targets[key]);
      container.append(row);
    }
    return data=>{
      for(const [key,target] of Object.entries(targets)){
        const value=data?.[key];
        put(target,typeof value==='string'?value:fmt(value));
      }
    };
  }
  // An explicit export schema keeps the local hostname, session messages and
  // any future transport state out of the report. Never serialize the view.
  function report(state) {
    const events=state.events.map(({at,kind,level,label,detail})=>({at,kind,level,label,detail}));
    const summary={
      events:events.length,
      errors:events.filter(isError).length,
      warnings:events.filter(e=>e.level==='warning').length,
      recentIssues:events.filter(e=>isError(e)||e.level==='warning').slice(-5).reverse().map(e=>e.label)
    };
    let metrics=null,dom=null;
    if(state.metrics){
      const {nodes,frames,listeners,heapMB,layouts}=state.metrics;
      metrics={nodes,frames,listeners,heapMB,layouts};
    }
    if(state.dom){
      const {ready,visible,buttons,links,forms,dialogs,busy,errors,focus,editors}=state.dom;
      dom={ready,visible,buttons,links,forms,dialogs,busy,errors,focus,
        editors:editors.map(({kind,focused,characters,innerCharacters,blocks,leaves,images,hidden,duplicates})=>
          ({kind,focused,characters,innerCharacters,blocks,leaves,images,hidden,duplicates}))};
    }
    return JSON.stringify({version:state.version,started:state.started,captured:Date.now(),summary,events,metrics,dom},null,2);
  }

  function eventNode(e) {
    const li=element('li');
    li.dataset.level=e.level;
    const time=element('time',stamp.format(e.at));
    time.dateTime=new Date(e.at).toISOString();
    const tag=element('span',categories[e.kind]);
    tag.className='tag '+e.kind;
    const body=element('div');
    body.append(element('strong',e.label));
    if(e.detail)body.append(element('p',e.detail));
    li.append(time,tag,body);
    return li;
  }

  function create({stop,clear}) {
    let state,feedbackTimer;
    const list=byID('events'),picker=byID('editor');
    const filters=Array.from(document.querySelectorAll('[data-filter]'));
    let filter='all';
    const nodes=new Map();
    const heapSamples=[];
    let sampleAt=0;
    const metrics=fieldList(byID('metrics'),{nodes:'DOM nodes',frames:'Frames',listeners:'Listeners',layouts:'Layouts'});
    const dom=fieldList(byID('dom'),{visible:'In view',focus:'Focus',buttons:'Buttons',links:'Links',forms:'Forms',dialogs:'Dialogs',busy:'Busy',errors:'Invalid'});
    const editors=fieldList(byID('measurements'),{characters:'Characters',innerCharacters:'Inner text',blocks:'Blocks',leaves:'Text spans',images:'Images',hidden:'Hidden',duplicates:'Repeated'});
    byID('measurements').title='Characters in the editor reading and inner text, plus counts of text blocks, text spans, images, hidden nodes and repeated text nodes.';
    function feedback(text) {
      const note=byID('feedback');
      note.hidden=false;
      put(note,text);
      clearTimeout(feedbackTimer);
      feedbackTimer=setTimeout(()=>{note.hidden=true;},2800);
    }
    function renderEditor() {
      const options=state.dom?.editors||[];
      const selected=options[picker.selectedIndex];
      picker.hidden=options.length<2;
      byID('measurements').hidden=!selected;
      if(selected){
        put(byID('editor-status'),(editorType[selected.kind]||'Editor')+(selected.focused?' · Focused':' · Unfocused'));
        editors(selected);
      }else{
        put(byID('editor-status'),state.dom?'No visible editors':state.status==='live'||state.status==='starting'?
          'Waiting for the first reading…':'No editor reading');
      }
    }
    function renderStats(){
      const m=state.metrics,obs=state.dom;
      metrics(m);
      put(byID('heap'),fmt(m?.heapMB));
      const now=Date.now();
      if(Number.isFinite(m?.heapMB)&&state.status==='live'&&now-sampleAt>=950){
        sampleAt=now;
        heapSamples.push(m.heapMB);
        if(heapSamples.length>48)heapSamples.shift();
      }
      const high=Math.max(1,...heapSamples);
      const points=heapSamples.map((v,i)=>[143-(heapSamples.length-i-1)*3,40-Math.round(38*v/high)].join(',')).join(' ');
      const line=byID('trend').querySelector('polyline');
      if(line.getAttribute('points')!==points)line.setAttribute('points',points);
      put(byID('ready'),obs?.ready||'');
      dom(obs&&{...obs,visible:obs.visible?'Yes':'No'});
      const options=obs?.editors||[];
      if(picker.options.length!==options.length){
        const index=picker.selectedIndex;
        picker.replaceChildren(...options.map((_,i)=>new Option('Editor '+(i+1))));
        if(options.length)picker.selectedIndex=index>=0&&index<options.length?index:Math.max(0,options.findIndex(e=>e.focused));
      }
      renderEditor();
    }

    function renderEvents(reset=false) {
      const events=state.events;
      const counts={all:events.length,error:0,network:0,console:0,page:0};
      const current=new Set(),dupes=new Map(),rows=[];
      for(let i=events.length-1;i>=0;i--){
        const e=events[i];
        if(e.kind!=='error')counts[e.kind]++;
        if(isError(e))counts.error++;
        if(filter!=='all' && !(filter==='error'?isError(e):filter===e.kind))continue;
        // A busy page can produce identical events within a millisecond.
        const base=JSON.stringify([e.at,e.kind,e.level,e.label,e.detail]);
        const repeat=dupes.get(base)||0;
        dupes.set(base,repeat+1);
        const key=base+repeat;
        current.add(key);
        if(!nodes.has(key))nodes.set(key,eventNode(e));
        rows.push(nodes.get(key));
      }
      for(const b of filters){
        const key=b.dataset.filter;
        put(b.querySelector('span'),String(counts[key]));
        b.setAttribute('aria-pressed',String(key===filter));
        if(key==='error')b.classList.toggle('issues',counts.error>0);
      }
      // Preserve existing rows and the user's reading position. At the top,
      // stay on the newest event even if browser scroll anchoring is active.
      const pinned=reset||list.scrollTop<3;
      for(const [key,node] of nodes){
        if(!current.has(key)){node.remove();nodes.delete(key);}
      }
      let next=list.firstChild;
      for(const row of rows){
        if(row===next)next=next.nextSibling;
        else list.insertBefore(row,next);
      }
      if(pinned)list.scrollTop=0;
      byID('empty').hidden=rows.length>0;
      if(!rows.length){
        const title=state.status==='starting'?'Connecting to Chrome…':
          filter!=='all'?'No '+(filter==='error'?'errors':categories[filter].toLowerCase()+' events'):
          state.status==='live'?'Listening for activity':'No events recorded';
        put(byID('empty-title'),title);
        put(byID('empty-detail'),filter!=='all'?'Choose All to see other events.':
          state.status==='live'?'Return to the inspected tab and reproduce the issue. Events will appear here.':'');
      }
    }
    function render(snapshot) {
      state=snapshot;
      byID('session').dataset.state=state.status;
      put(byID('version'),state.version||'');
      put(byID('status'),statuses[state.status]||'Stopped');
      put(byID('host'),state.host||'');
      const live=state.status==='live';
      const left=Math.max(0,Math.ceil((state.expires-Date.now())/1000));
      put(byID('countdown'),live&&Number.isFinite(left)?String(Math.floor(left/60)).padStart(2,'0')+':'+String(left%60).padStart(2,'0')+' left':'');
      put(byID('message'),state.message||'');
      byID('message').hidden=!state.message;
      byID('stop').disabled=!live&&state.status!=='starting';
      byID('clear').disabled=!state.events.length;
      byID('save').disabled=byID('copy').disabled=!state.events.length&&!state.metrics&&!state.dom;
      renderStats();
      renderEvents();
    }
    for(const b of filters)b.onclick=()=>{
      if(!state)return;
      filter=b.dataset.filter;
      renderEvents(true);
    };
    picker.onchange=renderEditor;
    byID('stop').onclick=()=>stop();
    byID('clear').onclick=()=>{
      heapSamples.length=0;
      clear();
    };
    byID('copy').onclick=async()=>{
      try{
        await navigator.clipboard.writeText(report(state));
        feedback('Report copied.');
      }catch{feedback('Couldn’t copy. Use Save JSON to download the report.');}
    };
    byID('save').onclick=()=>{
      try{
        const file=new Blob([report(state)],{type:'application/json'});
        const a=element('a');
        a.href=URL.createObjectURL(file);
        a.download='Circle-diagnostics-'+new Date().toISOString().slice(0,19).replaceAll(':','-')+'.json';
        a.click();
        setTimeout(()=>URL.revokeObjectURL(a.href),30000);
      }catch{feedback('Couldn’t download the file. Try Copy report.');}
    };
    return {render};
  }
  globalThis.CircleCDPView=Object.freeze({create});
})();
