/* Live session log. The helper keeps a bounded diagnostic buffer. Reading it
   never refreshes the entire workspace or changes the running agent. */
(() => {
  "use strict";
  const sites = {circle:"Circle", chrome:"Chrome", x:"X", linkedin:"LinkedIn", reddit:"Reddit",
    openai:"OpenAI", gmail:"Gmail", threads:"Threads", telegram:"Telegram", cloud:"Cloud", news:"News"};
  const outcomes = {info:"Info", start:"Started", done:"Done", failed:"Failed", blocked:"Blocked", unknown:"Uncertain"};
  const issues = new Set(["failed","blocked","unknown","error"]);
  const limit = 800;
  const stamp = date => [date.getHours(),date.getMinutes(),date.getSeconds()].map(v=>String(v).padStart(2,"0")).join(":") +
    "." + String(date.getMilliseconds()).padStart(3,"0");
  const clean = value => String(value??"").replace(/[\r\n\t]/g," ").trim();
  const entry = r => {
    const date=new Date(r.When), status=Object.hasOwn(outcomes,r.Status)?r.Status:"info";
    // Only the helper's bounded, public event fields can enter the view or clipboard.
    const source=Object.hasOwn(sites,r.Site)?sites[r.Site]:"Circle";
    const text=[stamp(date),source,r.Tool,r.Page,r.Action,r.Detail,outcomes[status]].map(clean);
    return {id:r.ID, date, site:r.Site, status, text, match:text.join(" ").toLowerCase()};
  };
  function row(item) {
    const [time,source,tool,page,action,detail,status]=item.text;
    const li=document.createElement("li");
    li.className="lg-event";
    li.dataset.status=item.status;
    li.dataset.id=item.id;
    function put(parent,tag,value,cls) {
      const el=document.createElement(tag);
      if(cls)el.className=cls;
      el.textContent=value;
      parent.append(el);
      return el;
    }
    const stamp=put(li,"time",time);
    stamp.dateTime=item.date.toISOString();
    stamp.title=item.date.toLocaleString();
    if(item.date.toDateString()!==new Date().toDateString())
      put(stamp,"small",item.date.toLocaleDateString("en-US",{month:"short",day:"numeric"}));
    put(li,"span",source,"lg-source").dataset.site=item.site;
    const path=put(li,"div",tool||page,"lg-context");
    if (tool && page && page!==tool)put(path,"small",page);
    const event=put(li,"div","","lg-message");
    put(event,"strong",action);
    if(detail)put(event,"small",detail);
    put(li,"span",status,"lg-result");
    return li;
  }
  async function copyLog(items) {
    const text=["Circle · workspace session log", "Time (local)\tSource\tTool\tPage\tAction\tDetails\tStatus",
      ...items.map(r=>r.date.toLocaleDateString()+" "+r.text.join("\t"))].join("\n");
    const area=document.createElement("textarea");
    area.style.cssText="position:fixed;left:-10000px;top:0";
    area.value=text;
    const old=document.activeElement;
    document.body.append(area);
    area.select();
    let copied=false;
    try{copied=document.execCommand("copy")}catch{}
    area.remove();
    old?.focus({preventScroll:true});
    if(!copied){
      try{await navigator.clipboard.writeText(text); copied=true}catch{}
    }
    toast(copied?"Copied "+items.length+(items.length===1?" event.":" events."):"Could not copy the log. Select the events and press ⌘C.");
  }

  let active;
  window.stopLog=()=>{
    active?.stop();
    active=null;
  };
  window.renderLog=(main,state)=>{
    if(active && active.live===state.Live && active.root.isConnected)return;
    window.stopLog();
    const root=document.createElement("section");
    root.className="lg";
    root.setAttribute("aria-label","Live log");
    main.replaceChildren(root);
    main.scrollTop=0;
    let timer,epoch=0,stopped=false,paused=false,clearing=false,failed=false,loaded=false;
    let resize;
    active={root,live:state.Live,stop(){stopped=true;epoch++;clearTimeout(timer);resize?.disconnect()}};
    if(!state.Live){
      root.innerHTML='<div class="lg-empty">'+icon('log')+'<h2>Live log</h2><p>Switch to your personal workspace to see agent and browser events.</p><button class="btn" data-a="go" data-val="settings">Settings</button></div>';
      return;
    }
    root.innerHTML=`
      <div class="lg-title">
        <h2>Live log</h2>
        <span class="lg-state" role="status">Connecting</span>
        <div class="spacer"></div>
        <button class="btn" id="lg-pause" title="Pause the display while the agent continues">${icon("pause")}Pause view</button>
        <button class="btn" id="lg-copy" title="Copy the events that match these filters" disabled>${icon("copy")}Copy log</button>
      </div>
      <div class="lg-tools">
        <label class="lg-search">${icon("find")}<input type="search" aria-label="Search events" placeholder="Search events, tools or pages…" autocomplete="off" spellcheck="false"></label>
        <select id="lg-site" aria-label="Filter by source"><option value="">All sources</option></select>
        <select id="lg-status" aria-label="Filter by status"><option value="">All statuses</option><option value="issues">Issues only</option></select>
      </div>
      <div class="lg-body">
        <div class="lg-labels" aria-hidden="true"><span>Local time</span><span>Source</span><span>Tool / page</span><span>Action</span><span>Status</span></div>
        <div class="lg-scroll" tabindex="0" role="region" aria-label="Session events, oldest first">
          <ol></ol>
          <div class="lg-empty">${icon("log")}<h3></h3><p></p><button class="btn" id="lg-reset">Reset filters</button></div>
        </div>
        <button class="btn primary" id="lg-jump" hidden>Jump to latest</button>
      </div>
      <footer>
        <span id="lg-count"></span><span class="lg-scope">This session only</span>
        <div class="spacer"></div>
        <button id="lg-clear" title="Clear the workspace session log. Activity history stays intact." disabled>Clear log</button>
      </footer>`;
    const get=sel=>root.querySelector(sel);
    const list=get("ol"),scroller=get(".lg-scroll"),blank=get(".lg-empty"),search=get("input"),
      source=get("#lg-site"),status=get("#lg-status"),pauseButton=get("#lg-pause"),
      count=get("#lg-count"),copyButton=get("#lg-copy"),clearButton=get("#lg-clear"),
      reset=get("#lg-reset"),jump=get("#lg-jump"),badge=get(".lg-state");
    for(const [k,v] of Object.entries(sites))source.add(new Option(v,k));
    for(const [k,v] of Object.entries(outcomes))status.add(new Option(v,k));
    let rows=[],filtered=[],cursor=0,following=true,terms=[],unseen=0;
    const matches=r=>(!source.value||source.value===r.site) &&
      (!status.value||(status.value==="issues"?issues.has(r.status):status.value===r.status)) &&
      terms.every(term=>r.match.includes(term));
    function liveStatus() {
      badge.dataset.mode=paused?"paused":failed?"error":loaded?"following":"loading";
      badge.textContent=paused?"View paused":failed?"Reconnecting":loaded?"Streaming":"Connecting";
    }
    function jumpState() {
      if(following)unseen=0;
      jump.hidden=following||!filtered.length;
      jump.textContent=unseen?unseen+" new · Jump to latest":"Jump to latest";
    }
    function bottom(){
      scroller.scrollTop=scroller.scrollHeight;
      following=true;
      jumpState();
    }
    scroller.onscroll=()=>{
      following=scroller.scrollHeight-scroller.clientHeight-scroller.scrollTop<=8;
      jumpState();
    };
    jump.onclick=bottom;
    resize=new ResizeObserver(()=>{if(following&&!paused)bottom()});
    resize.observe(scroller);
    function display() {
      const n=filtered.length;
      copyButton.disabled=!n;
      clearButton.disabled=clearing || !rows.length;
      count.textContent=(n===rows.length?n:n+" of "+rows.length)+(rows.length===1?" event":" events");
      blank.hidden=!!n;
      list.hidden=!n;
      if(!n) {
        const constrained=!!(source.value||status.value||terms.length);
        get(".lg-empty h3").textContent=constrained?"No matching events":failed?"Waiting for Circle":paused?"View paused":loaded?"Waiting for activity":"Opening the log";
        get(".lg-empty p").textContent=constrained?"Change a filter or search for another action.":failed?"The log will reconnect automatically.":paused?"The agent can still work. Resume the view to catch up.":"Page visits, scrolls and agent decisions will appear here.";
        reset.hidden=!constrained;
      }
      jumpState();
    }
    function filter() {
      terms=search.value.toLowerCase().trim().split(/\s+/).filter(Boolean);
      filtered=rows.filter(matches);
      list.replaceChildren(...filtered.map(row));
      display();
      bottom();
    }
    search.oninput=source.onchange=status.onchange=filter;
    reset.onclick=()=>{source.value=status.value=search.value="";filter();search.focus()};
    copyButton.onclick=()=>copyLog(filtered);
    function merge(data) {
      const incoming=(data.Rows||[]).map(entry);
      const replace=data.Reset||cursor===0;
      cursor=data.Last;
      if(replace){
        rows=incoming.slice(-limit);
        filter();
        return;
      }
      if(!incoming.length)return;
      const follow=following;
      const oldBottom=!follow ? scroller.scrollHeight-scroller.scrollTop : 0;
      rows.push(...incoming);
      const additions=incoming.filter(matches);
      if(rows.length>limit){
        rows=rows.slice(-limit);
        while(filtered.length && filtered[0].id<rows[0].id){
          filtered.shift();
          list.firstElementChild?.remove();
        }
      }
      if(!follow)scroller.scrollTop=scroller.scrollHeight-oldBottom;
      const fresh=additions.filter(r=>r.id>=rows[0].id);
      filtered.push(...fresh);
      if(fresh.length)list.append(...fresh.map(row));
      if(!follow)unseen+=fresh.length;
      display();
      if(follow&&fresh.length)bottom();
    }
    function valid(token) {return !stopped && root.isConnected && token===epoch}
    async function poll() {
      const token=epoch;
      if(!valid(token)||paused||clearing)return;
      try{
        const data=await circle.call("logTail",{Live:true,After:cursor});
        if(!valid(token))return;
        if(data?.Live===false){
          // A workspace change can arrive before the full state refresh.
          window.stopLog();
          root.replaceChildren();
          return;
        }
        if(!Number.isSafeInteger(data?.Last) || !Array.isArray(data.Rows??[]))throw Error();
        const recover=failed||!loaded;
        loaded=true;failed=false;
        if(recover){liveStatus();display()}
        if(data.Last!==cursor || (data.Reset && (rows.length||data.Rows?.length)))merge(data);
      }catch{
        if(valid(token)&&!failed){failed=true;liveStatus();display()}
      }finally{
        if(valid(token)&&!paused&&!clearing)timer=setTimeout(poll,600);
      }
    }
    pauseButton.onclick=()=>{
      paused=!paused;
      ++epoch;clearTimeout(timer);
      pauseButton.innerHTML=paused?icon("play")+"Resume view":icon("pause")+"Pause view";
      pauseButton.title=paused?"Resume live updates":"Pause the display while the agent continues";
      liveStatus();display();
      if(!paused){bottom();poll()}
    };
    clearButton.onclick=async()=>{
      if(clearing||!window.confirm("Clear all events in this session? Your Activity history will stay intact."))return;
      clearing=true;
      pauseButton.disabled=clearButton.disabled=true;
      const token=++epoch;
      clearTimeout(timer);
      try{
        await circle.call("clearLog",{Live:true});
        if(!valid(token))return;
        cursor=0;rows=[];filter();
      }catch{if(valid(token))toast("Could not clear this log. Try again.")}
      finally{
        if(valid(token)){
          clearing=false;pauseButton.disabled=false;display();
          if(!paused)poll();
        }
      }
    };
    display();
    poll();
  };
})();
