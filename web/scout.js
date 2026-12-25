(() => {
 "use strict";
 const build=(parent,tag,cls="",label="")=>{
  const node=document.createElement(tag);
  node.className=cls;node.textContent=label||"";parent.append(node);return node;
 };
 const div=(p,cls)=>build(p,"div",cls);
 const hint=(p,text)=>build(p,"p","scout-help",text);
 const btn=(p,text,fn,cls="btn")=>{
  const node=build(p,"button",cls,text);node.type="button";node.onclick=fn;return node
 };
 const stamp=t=>new Date(t).toLocaleDateString("en-US",{month:"short",day:"numeric",year:"numeric"});
 const labels={new:"New",discussed:"Public discussion",introduced:"Introduction requested",invited:"Invitation sent",followed:"Following",connected:"Connected",met:"Prior conversation",welcomed:"Followed up"};
 const actions={watch:"Added to watchlist",unwatch:"Removed from watchlist",hold:"Held for 14 days",skip:"Skipped",restore:"Restored",met:"Conversation recorded",connected:"Connection recorded",discuss:"Public discussion",connect:"Invitation",follow:"Follow",introduce:"Introduction request",welcome:"Private follow-up"};
 const names={discuss:"Draft a comment",connect:"Draft invitation",follow:"Review follow",introduce:"Ask for an introduction",welcome:"Draft a follow-up"};
 const lenses=[["Influence","People drawing responses"],["Emerging","Voices to explore"],["Commercial","Hiring, launches or demand"],["Connector","Community activity"]];
 let ui,focus;
 function growthPanel(page,s,state){
  const g=s.Scout.Growth,c=s.Config||{};
  const box=build(page,"fieldset","scout-growth");
  box.setAttribute("aria-label","Network growth");
  const header=div(box,"scout-line");
  build(header,"h2","","Network growth");
  const run=btn(header,"Find matches",()=>request(true),"btn primary");
  hint(box,"Circle looks for relevant job titles and shared topics on LinkedIn. On X, it looks for people whose posts closely match your interests.");
  const settings={LinkedIn:g.LinkedIn,X:g.X,LinkedInLimit:g.LinkedInLimit,XLimit:g.XLimit,Note:g.Note};
  async function request(find){
   if(state!==ui||state.growthBusy||!box.isConnected)return;
   state.growthBusy=box.disabled=true;
   try{
    if(find)await window.circle.call("networkGrowth",{Live:true});
    else await window.circle.call("scoutGrowth",{Live:s.Live,Scout:settings});
    if(state===ui)window.toast(find?"Looking for matches…":"Network growth saved");
   }catch(error){if(state===ui)window.toast(error.message||String(error))}
   finally{
    state.growthBusy=false;
    await window.refresh(true);
    if(box.isConnected)box.disabled=false;
   }
  }
  box.disabled=!!state.growthBusy;
  const choices=[["auto","Automatic"],["review","Review first"],["off","Off"]];
  const limits=max=>Array.from({length:max},(_,i)=>[i+1,(i+1)+" / day"]);
  function select(parent,label,key,list){
   const field=build(parent,"select");
   field.setAttribute("aria-label",label);
   for(const [value,title] of list)build(field,"option","",title).value=value;
   field.value=settings[key];
   field.onchange=()=>{
    settings[key]=key.endsWith("Limit")?Number(field.value):field.value;
    request(false)
   };
   return field
  }
  const grid=div(box,"growth-grid");
  let enabled=false,available=false,atLimit=false;
  for(const [network,action,account,connected,write,max] of [["LinkedIn","invitations",c.Account,c.Connected,c.Write,20],["X","follows",c.XAccount,c.XConnected,c.XWrite,5]]){
   const off=settings[network]==="off",count=g[network+"Today"]||0;
   const row=div(grid,"growth-row");
   const title=div(row,"growth-title");
   build(title,"strong","",network+" "+action);
   const blocked=!account?"Pair "+network:connected===false?"Check "+network:!write?"Enable actions":"";
   if(blocked)btn(title,blocked,()=>!account||connected===false?window.openAccounts(network.toLowerCase()):window.showRoutineSettings(network),"link");
   else build(title,"small","",count+" of "+settings[network+"Limit"]+" used today");
   select(row,network+" "+action,network,choices);
   select(row,network+" daily limit",network+"Limit",limits(max)).disabled=off;
   if(!off)enabled=true;
   if(!off&&!blocked){
    if(count<settings[network+"Limit"])available=true;
    else atLimit=true;
   }
  }
  const foot=div(box,"scout-line growth-foot");
  const label=build(foot,"label");
  const note=build(label,"input");
  note.type="checkbox";note.checked=settings.Note;note.disabled=settings.LinkedIn==="off";
  label.append("Allow a LinkedIn note");
  note.onchange=()=>{settings.Note=note.checked;request(false)};
  build(foot,"small","","Automatic skips review. Each network has its own limit, separate from the 20 regular cards.");
  const reason=s.Paused?"Agent paused":!enabled?"Network growth is off":s.Jobs?.includes("networkGrowth")?"Looking for matches…":
   !available&&atLimit?"Network growth limit reached":s.Jobs?.length?"Waiting for the current task to finish":"";
  const setup=available&&!reason&&c.NavigatorEnabled===false;
  if(setup)btn(foot,"Check Chrome and OpenAI",()=>window.openAccounts("openai"),"link");
  run.disabled=!!reason||!available||setup;
  const status=[reason,g.LastRun?"Last check "+when(g.LastRun):"",g.Status].filter(Boolean).join(" · ");
  if(status)build(box,"p","growth-status",status).setAttribute("role","status")
 }
 window.openScoutOffer=id=>{focus=id;window.go("scout")};
 window.renderScout=(root,s)=>{
  const data=s.Scout||{},rows=data.Rows||[];
  const key=JSON.stringify([s.Live,s.Config?.Account,s.Config?.XAccount]);
  if(ui?.key!==key)ui={key,tab:"all",lane:"",query:"",limit:20};
  const state=ui;
  const held=r=>r.Skip||r.Held>Date.now();
  if(focus!==undefined){
   const r=rows.find(r=>r.ID===focus);
   state.tab=r&&held(r)?"held":"all";state.query=state.lane="";state.pinned=state.open=focus;focus=undefined
  }
  const page=document.createElement("section");page.className="scout";root.replaceChildren(page);
  const refresh=()=>{if(root.isConnected&&state===ui)window.renderScout(root,s)};
  async function call(method,r,action,params={}){
   if(state!==ui||ui.busy||!page.isConnected)return;
   const payload=r?{ID:r.ID,Fingerprint:r.Fingerprint,Rev:r.Rev,Action:action}:params;
   ui.busy=true;
   try{
    const id=await window.circle.call("scout"+method,{Live:s.Live,Allow:action==="connected"||action==="met",Scout:payload});
    if(ui!==state)return;
    if(r&&["skip","hold","restore","unwatch"].includes(action)){state.open=undefined;state.pinned=""}
    await window.refresh(true);
    if(ui!==state)return;
    if(method==="Draft"&&id)window.reviewCard(id);
    else window.toast(actions[action]||"Discover settings saved")
   }catch(error){window.toast(error.message||String(error));refresh()}
   finally{state.busy=false}
  }
  function update(r,action){
   if(r.Status&&["review","approved"].includes(r.Status)&&["skip","hold","met","connected"].includes(action)&&!confirm("Changing this stage will close the pending Discover card. Continue?"))return;
   call("Update",r,action)
  }
  function external(p,link,label){
   if(s.Live&&/^https:\/\//i.test(link))btn(p,label+" ↗",()=>window.circle.openExternal(link),"link")
  }
  if(s.Live&&data.Growth)growthPanel(page,s,state);
  const header=div(page,"scout-line");
  build(header,"h2","","People to get to know");
  const mode=build(header,"select","scout-mode");
  mode.setAttribute("aria-label","Discover activity");
  build(mode,"option","","Daily suggestions").value="daily";build(mode,"option","","Monitor only").value="monitor";
  mode.value=data.Mode||"daily";
  mode.onchange=()=>call("Options",null,"",{Mode:mode.value});
  hint(page,!s.Live?"Explore fictional public discussions. Demo approvals are simulated.":data.Mode==="monitor"?"Daily suggestions are off. Network growth runs independently.":data.Auto?"The daily routine can add one extra conversation draft for review.":"Run a daily brief for a conversation draft. Network growth runs independently.");
  function reset(){state.pinned="";state.open=undefined;state.limit=20}
  const tabs=[["all","Explore"],["watch","Watchlist"],["progress","In progress"],["held","On hold & skipped"]];
  const within=(r,k)=>k==="held"?held(r):!held(r)&&(k==="watch"?r.Watch:k==="progress"?r.Stage!=="new"||r.CardID:r.Active||r.Watch);
  const counts=div(page,"scout-counts");
  for(const [lane,caption] of lenses){
   const b=btn(counts,"",()=>{state.lane=state.lane===lane?"":lane;state.tab="all";state.query="";reset();refresh()},"scout-lens");
   b.setAttribute("aria-pressed",String(state.lane===lane));
   const top=div(b,"scout-line");build(top,"span","",lane);build(top,"strong","",String(rows.filter(r=>r.Lane===lane&&r.Active&&!held(r)).length));
   build(b,"small","",caption)
  }
  const rail=div(page,"scout-line scout-rail");
  const nav=div(rail,"channels");
  for(const [value,title] of tabs){
   const b=btn(nav,title,()=>{state.tab=value;state.lane=state.query="";reset();refresh()},"scout-tab");
   b.setAttribute("aria-pressed",String(state.tab===value))
  }
  const find=build(rail,"input");find.type="search";find.value=state.query;find.placeholder="Search people and topics";find.setAttribute("aria-label",find.placeholder);
  find.oninput=()=>{
   state.query=find.value;const pos=find.selectionStart;reset();refresh();
   const target=root.querySelector(".scout-rail input");target.focus();target.setSelectionRange(pos,pos)
  };
  const q=state.query.trim().toLowerCase();
  const results=rows.filter(r=>within(r,state.tab)&&(!state.lane||r.Lane===state.lane)&&[r.Name,r.Topic,r.Network,r.Profile,r.BridgeName,r.Reason,...(r.Evidence||[]).map(e=>e.Text)].join(" ").toLowerCase().includes(q));
  if(state.pinned)results.sort((a,b)=>Number(b.ID===state.pinned)-Number(a.ID===state.pinned));
  if(state.open===undefined)state.open=results[0]?.ID;
  function source(parent,e){
   const wrap=div(parent,"scout-source");
   const line=div(wrap,"scout-line");
   build(line,"small","",e.Channel+" · "+e.Kind+" · "+stamp(e.At));
   external(line,e.URL,"Open source");
   build(wrap,"p","",e.Text)
  }
  function card(r){
   const box=build(page,"article","scout-box");
   const open=state.open===r.ID;
   const head=btn(box,"",()=>{state.open=open?"":r.ID;refresh()},"scout-person");
   head.setAttribute("aria-expanded",String(open));
   build(head,"span","avatar c"+(Math.max(0,lenses.findIndex(x=>x[0]===r.Lane))+1),r.Name.split(/\s+/).slice(0,2).map(w=>w[0]).join(""));
   const title=div(head,"grow");
   build(title,"strong","",r.Name+(r.Watch?"  ★":""));
   build(title,"small","",[r.Network==="x"?"X":"LinkedIn",r.Second?"2nd degree":"",r.Topic,r.Lane].filter(Boolean).join(" · "));
   build(head,"span","scout-state",r.Skip?"Skipped":held(r)?"Until "+stamp(r.Held):labels[r.Stage]);
   build(head,"span","scout-caret",open?"−":"+");
   if(!open)return;
   const content=div(box,"scout-body");
   const line=div(content,"scout-line");
   if(r.Active)build(line,"h3","","Why this person");
   external(line,r.Profile,"Profile");
   if(r.Reason)build(content,"p","scout-reason",[r.Reason,r.Match].filter(Boolean).join(" "));
   const proof=r.Evidence||[];
   if(proof.length)source(content,proof[0]);
   if(proof.length>1||r.News){
    const extra=build(content,"details","scout-extra");
    build(extra,"summary","","More evidence"+(r.News?" and related news":""));
    for(const e of proof.slice(1))source(extra,e);
    if(r.News){source(extra,r.News)}
   }
   if(r.BridgeName){
    const path=div(content,"scout-path");
    build(path,"strong","","Possible introduction via "+r.BridgeName);
    hint(path,r.BridgeWhy);
    external(path,r.BridgeURL,"View exchange")
   }
   if(r.Block)hint(content,r.Block);
   const review=div(content,"scout-row scout-review");
   if(["review","unknown","partial","failed"].includes(r.Status))btn(review,"Review in Today",()=>window.reviewCard(r.CardID),"btn primary");
   else if(r.Status)btn(review,"Check Activity",()=>window.go("activity"));
   const options=r.Choices||[];
   for(const action of ["discuss","welcome","connect","follow","introduce"]){
    if(!options.includes(action))continue;
    const label=action==="discuss"&&(r.Network==="x"||proof[0]?.Kind==="comment")?"Draft a reply":names[action];
    btn(review,label,()=>call("Draft",r,action),review.children.length?"btn":"btn primary")
   }
   if(!held(r)&&r.Active&&r.Topic&&window.investigate){
    btn(review,"Research topic",()=>window.investigate({Area:"scout",ID:r.ID,Title:r.Topic,Query:r.Topic+" recent industry developments"}))
   }
   const research=(s.Research?.Items||[]).find(item=>item.Area==="scout"&&item.ID===r.ID);
   if(research){
    const block=build(content,"details","scout-extra");
    build(block,"summary","","Topic research · "+(research.Status||"Ready"));
    helpResearch(block,research)
   }
   const controls=div(content,"scout-row scout-controls");
   if(held(r))btn(controls,"Restore",()=>update(r,"restore"),"link");
   else{
    btn(controls,r.Watch?"Remove from watchlist":"Watch",()=>update(r,r.Watch?"unwatch":"watch"),"link");
    btn(controls,"Hold 14 days",()=>update(r,"hold"),"link");
    btn(controls,"Skip",()=>update(r,"skip"),"link");
    if(r.Active&&r.Network!=="x"){
     if(["new","introduced"].includes(r.Stage)&&r.Second)btn(controls,"We’ve spoken",()=>update(r,"met"),"link");
     if(!["connected","welcomed"].includes(r.Stage))btn(controls,"Already connected",()=>update(r,"connected"),"link")
    }
   }
   if(r.Events?.length){
    const trace=build(content,"details","scout-extra");
    build(trace,"summary","","History · "+r.Events.length);
    for(const e of r.Events)hint(trace,[stamp(e.At),actions[e.Action],e.Status].filter(Boolean).join(" · "))
   }
  }
  function helpResearch(block,research){
   hint(block,[research.Provider,research.At?stamp(research.At):""].filter(Boolean).join(" · "));
   if(research.Summary)build(block,"p","",research.Summary);
   for(const src of research.Sources||[]){const row=div(block,"scout-row");external(row,src.URL,src.Title||"Source")}
  }
  if(!results.length){
   const empty=div(page,"scout-empty");
   hint(empty,rows.length?"No matching people. Change your search or choose another view.":"Refresh public posts through your connected LinkedIn or X account. New authors appear here when Circle finds dated, attributable discussions.");
   if(rows.length)btn(empty,"Show all",()=>{state.query=state.lane="";state.tab="all";reset();refresh()});
   else if(s.Live)btn(empty,"Open Settings",()=>window.go("settings"))
  }
  for(const r of results.slice(0,state.limit))card(r);
  if(results.length>state.limit)btn(page,"Show more",()=>{state.limit+=20;refresh()});
  const foot=build(page,"details","scout-extra");
  build(foot,"summary","","How Discover chooses people");
  hint(foot,"The four groups alternate. They describe observed discussions over 30 days. Influence counts distinct public responders. Emerging means less visible in this sample. Commercial looks for explicit hiring, launch or demand signals. Connectors host events or participate in multiple authors’ conversations.");
  hint(foot,"Your Ask Me preferences guide the ranking. Network growth evaluates LinkedIn invitations and X follows separately from conversation suggestions.");
  btn(foot,data.Ready?"Review my interests":"Open Ask Me",()=>window.go("interview"),"link")
 };
})();
