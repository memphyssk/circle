// The Mac ranks the evidence. This view can record feedback, open a source
// or navigate to a workflow. It has no send, approve or publish command.
(() => {
 "use strict";
 const areas = {
  scout:"Discover", radar:"Business Radar", mission:"Strategy", today:"Today", memory:"Memory", trips:"Calendar", intel:"Intelligence",
  campaigns:"Campaigns", amplify:"Amplify", formats:"Formats", ideas:"Ideas"
 };
 const make = (parent,tag,cls="",text="") => {
  const node=document.createElement(tag);
  node.className=cls;node.textContent=text;
  parent.append(node);return node
 };
 const box=(parent,cls)=>make(parent,"div",cls);
 const p=(parent,text,cls="oh-note")=>make(parent,"p",cls,text);
 const symbol=(parent,name,cls="oh-symbol")=>{
  const n=make(parent,"span",cls);
  // icon() accepts keys from the app's fixed vector icon set only.
  if(typeof icon==="function")n.innerHTML=icon(name==="campaigns"?"spark":name);
  n.setAttribute("aria-hidden","true");return n
 };
 const button=(parent,text,action,cls="btn",glyph="")=>{
  const b=make(parent,"button",cls);
  b.type="button";
  if(glyph)symbol(b,glyph);
  make(b,"span","",text);
  b.onclick=async()=>{
   if(b.disabled)return;
   b.disabled=true;
   try{await action()}catch(e){window.toast(e.message||"Unable to open this opportunity.")}
   finally{b.disabled=false}
  };
  return b
 };
 const date=(ms,withTime=false)=>ms>0?new Date(ms).toLocaleString("en-US",{
  month:"short",day:"numeric",...(withTime?{hour:"numeric",minute:"2-digit"}:{})
 }):"";
 const plus=n=>n>0?"+"+n:String(n);
 const field=(node,title,value,max,placeholder,rows=0)=>{
  const label=make(node,"label","field",title);
  const input=make(label,rows?"textarea":"input");
  if(rows)input.rows=rows;
  input.value=value;input.maxLength=max;input.placeholder=placeholder;
  return input
 };
 let requestedCampaign;
 function open(item){
  const id=item.ID;
  switch(item.Area){
   case "campaigns":requestedCampaign=id;return window.go("opportunities");
   case "mission":return window.openMissionOffer(id);
   case "radar":return window.openRadarOffer(id);
   case "scout":return window.openScoutOffer(id);
   case "trips":return window.openCalendarOffer(id);
   case "memory":return window.openMemory(item.PersonID);
   case "intel":return window.openIntelOffer(id);
   case "amplify":window.openAmplifyOffer(id);return window.go("amplify");
   case "formats":return window.openFormatOffer(id);
   case "today":return window.reviewCard(id);
   case "ideas":return window.openIdeas(id);
  }
 }
 window.openOpportunity=open;
 function settings(data,s,canPlan){
  const dlg=document.getElementById("modal");dlg.replaceChildren();
  make(dlg,"h2","","Opportunity planner");
  const goal=field(dlg,"What should Circle prioritize?",data.Goal||"",800,
   "Find people to meet during my next visit and interesting posts by local founders.",4);
  window.offerPerspective(goal,s,"goal");
  const check=make(dlg,"label","oh-switch");
  const daily=make(check,"input");daily.type="checkbox";daily.checked=!!data.Daily;
  daily.disabled=!canPlan&&!data.Daily;
  make(check,"span","","Include the AI planner in my daily brief");
  p(dlg,"Your connected writer receives your goal, titles and evidence summaries, which may include personal details. It suggests next steps and missing capabilities. When two public channels have fresh evidence, a separate request uses public material, writing style and campaign results to draft new experiments.");
  if(!canPlan)p(dlg,s.Live?"Connect an AI writer in Settings to use the planner.":"Daily AI planning is available in your personal workspace.");
  const explain=make(dlg,"details","oh-how");
  make(explain,"summary","","How ranking works");
  p(explain,"Scores range from 1 to 99. Recent reviews and engagement over 28 days gradually refine priorities. Useful adds 10 points. Snooze lasts 24 hours. Hide lasts up to 56 days. Restore clears all hidden and snoozed items.");
  make(dlg,"div","error").setAttribute("role","alert");
  const row=box(dlg,"actions");
  button(row,"Cancel",()=>dlg.close());
  box(row,"spacer");
  button(row,"Save preferences",async()=>{
   if(await window.act("hubOptions",{Text:goal.value.trim(),Auto:daily.checked})){
    dlg.close();window.toast("Opportunity preferences saved.")
   }
  },"btn primary");
  dlg.showModal();goal.focus()
 }
 function validSource(raw,s){
  try{
   const u=new URL(raw);
   return u.protocol==="https:"&&!u.username&&!u.password&&
    (s.Live||!/(^|\.)(?:linkedin\.com|x\.com)$/i.test(u.hostname))
  }catch{return false}
 }
 let ui;
 window.renderHub=(root,s)=>{
  const scope=JSON.stringify([s.Live,s.Config?.Account,s.Config?.XAccount,s.Config?.Email]);
  if(ui?.scope!==scope)ui={scope,tab:"ranked",area:"",key:"",scroll:0,title:"",why:""};
  const state=ui,data=s.Hub||{},items=(data.Items||[]).slice(0,20),gaps=data.Gaps||[];
  const canPlan=!!(s.Live&&s.Config?.AI);
  if(requestedCampaign){
   const match=items.find(item=>item.ID===requestedCampaign&&item.Campaign);
   requestedCampaign=null;
   if(match)Object.assign(state,{tab:"ranked",area:"campaigns",key:match.Key,scroll:0})
  }
  const planning=s.Jobs?.includes("hubRun")||s.Jobs?.includes("daily");
  const redraw=()=>{if(root.isConnected&&state===ui)window.renderHub(root,s)};
  const page=document.createElement("section");page.className="oh-page";root.replaceChildren(page);
  const head=box(page,"oh-plan");
  symbol(head,"opportunities","oh-focus");
  const focus=box(head,"oh-heading");
  make(focus,"small","eyebrow",data.Goal?"Your focus":"Daily priorities");
  const headline=make(focus,"h2","",data.Goal||"Where to spend your time");
  headline.title=headline.textContent;
  const timing=data.Last?"Last plan "+date(data.Last,true):canPlan?"AI planner ready":"Local ranking";
  p(focus,[timing,data.Daily?"Daily planning on":""].filter(Boolean).join(" · "));
  const actions=box(head,"oh-actions");
  button(actions,"Planner settings",()=>settings(data,s,canPlan),"btn","settings");
  if(canPlan){
   const run=button(actions,planning?"Planning…":"Run planner",()=>window.act("hubRun"),"btn primary","spark");
   run.disabled=!!planning||s.Paused;
   if(s.Paused)run.title="Resume the agent to plan."
  }else if(s.Live){
   button(actions,"Connect AI",()=>window.go("settings"),"link")
  }
  const bar=box(page,"oh-bar");
  const views=box(bar,"oh-views");
  for(const [id,name,count] of [["ranked","Ranked",items.length],["backlog","Private backlog",gaps.length]]){
   const b=button(views,name,()=>{state.tab=id;redraw()},"oh-tab");
   b.setAttribute("aria-pressed",String(state.tab===id));
   make(b,"span","oh-count",count)
  }
  if(state.tab==="backlog"){
   renderBacklog(page,gaps,state,items,s);
   return
  }
  const tools=box(bar,"oh-tools");
  if(data.Hidden>0){
   button(tools,"Restore "+data.Hidden,async()=>{
    if(await window.act("hubRestore"))window.toast("Hidden and snoozed opportunities restored.")
   },"link").title="Restore all hidden and snoozed opportunities"
  }
  const filter=make(tools,"select","oh-select");
  filter.setAttribute("aria-label","Filter opportunities");
  const option=(id,label)=>{make(filter,"option","",label).value=id};
  option("","All areas");option("useful","Useful");
  for(const [key,name] of Object.entries(areas))if(items.some(x=>x.Area===key)||state.area===key)option(key,name);
  filter.value=state.area;
  filter.onchange=()=>{state.area=filter.value;state.scroll=0;state.key="";redraw()};
  const subset=items.filter(x=>!state.area||(state.area==="useful"?x.Useful:x.Area===state.area));
  if(!subset.length){
   const empty=box(page,"empty oh-empty");
   symbol(empty,"opportunities");make(empty,"h3","",state.area?"No matching opportunities":"Waiting for fresh evidence");
   if(state.area){
    p(empty,"Choose another area to see the rest of your list.");
    button(empty,"Show all areas",()=>{state.area="";redraw()})
   }else{
    p(empty,"New conversations, reminders and public posts give Circle a reason to suggest a next step.");
    button(empty,"Open Today",()=>window.go("today"))
   }
   return
  }
  const layout=box(page,"oh-layout");
  const list=box(layout,"oh-list");
  list.setAttribute("role","group");list.setAttribute("aria-label","Opportunities in priority order");
  const detail=make(layout,"article","oh-detail");
  detail.setAttribute("aria-live","polite");
  const rows=[];
  function show(item){
   state.key=item.Key;
   rows.forEach(({btn,key})=>btn.setAttribute("aria-pressed",String(key===item.Key)));
   detail.replaceChildren();
   const top=box(detail,"oh-line");
   const heading=box(top,"oh-label");
   symbol(heading,item.Area,"oh-tile oh-"+item.Area);
   make(heading,"span","",areas[item.Area]);
   if(item.At)make(top,"small","",date(item.At));
   make(detail,"h2","oh-title",item.Title);
   const person=item.PersonID&&(s.People||[]).find(x=>x.ID===item.PersonID);
   if(person&&!item.Title.includes(person.Name)){
    make(detail,"div","oh-person",(person.Star?"★ ":"")+person.Name)
   }
   make(detail,"h4","eyebrow","Evidence");
   p(detail,item.Why,"oh-evidence");
   if(validSource(item.URL,s)){
    const source=button(detail,"Open source",()=>window.circle.openExternal(item.URL),"link oh-link","up");
    source.title=new URL(item.URL).hostname
   }
   const draft=item.Campaign;
   if(draft){
    const links=box(detail,"oh-actions");
    for(const source of draft.Sources||[]){
     if(validSource(source.URL,s)){
      const link=button(links,source.Channel,()=>window.circle.openExternal(source.URL),"link oh-link","up");
      link.title=source.Title
     }
    }
    const card=box(detail,"oh-step");
    make(card,"strong","",draft.Network+" post · "+draft.Objective);
    p(card,draft.Body,"oh-evidence oh-copy");
    p(card,"Image caption · "+draft.Caption);
    p(card,draft.Network==="X"?"First source in your reply":"Both sources in your comment");
    make(detail,"h4","eyebrow","If people respond");
    p(detail,draft.FollowUp,"oh-evidence");
    p(detail,draft.Measure)
   }else if(item.Step){
    const step=box(detail,"oh-step");
    const line=box(step,"oh-label");symbol(line,"spark");make(line,"strong","","Suggested next step");
    p(step,item.Step)
   }
   const queue=async()=>{
    const id=await window.circle.call("hubCampaign",{Live:!!s.Live,ID:item.ID});
    state.area=state.key="";
    await window.refresh(true);
    window.reviewCard(id)
   };
   const launch=button(detail,item.Label||"Open "+areas[item.Area],draft?queue:()=>open(item),"btn primary oh-launch");
   if(draft&&s.Paused){launch.disabled=true;launch.title="Resume Circle to prepare this draft."}
   symbol(launch,"arrow");
   if(draft&&s.Ideas?.Writer&&s.Ideas.People?.length){
    const first=draft.Sources?.[0];
    if(first?.ID)button(detail,"Find someone to ask about this",()=>window.openIdeas(first.ID),"link oh-link","ideas")
   }
   const note=box(detail,"oh-ranking");
   make(note,"strong","","Priority score · "+item.Score);
   if(item.Reason&&item.Reason!==item.Why)p(note,item.Reason);
   const changes=[];
   if(item.Useful)changes.push("Useful +10");
   if(typeof item.Learned==="number"&&item.Learned)changes.push("Past outcomes "+plus(item.Learned));
   if(typeof item.Learned==="string"&&item.Learned)changes.push(item.Learned);
   if(typeof item.Boost==="number"&&item.Boost)changes.push("Planner "+plus(item.Boost));
   if(changes.length)p(note,changes.join(" · "));
   if(!changes.length&&!item.Reason)p(note,"Your feedback and past outcomes help refine the ranking over time.");
   const feedback=box(detail,"oh-actions oh-feedback");
   const respond=kind=>async()=>{
    const ok=await window.act("hubMark",{ID:item.Key,Kind:kind});
    if(ok&&kind!=="useful")window.toast(kind==="hide"?"Hidden. Use Restore to bring it back.":"Snoozed for one day.")
   };
   const useful=button(feedback,"Useful",respond("useful"),"oh-response",item.Useful?"check":"star");
   useful.setAttribute("aria-pressed",String(!!item.Useful));
   button(feedback,"Snooze 1 day",respond("snooze"),"oh-response","clock");
   button(feedback,"Hide",respond("hide"),"oh-response","x")
  }
  for(const item of subset){
   const b=make(list,"button","oh-row");b.type="button";
   make(b,"span","oh-rank",String(items.indexOf(item)+1).padStart(2,"0"));
   const text=make(b,"span","oh-row-text");
   const tag=make(text,"span","oh-meta");
   symbol(tag,item.Area);make(tag,"span","",areas[item.Area]);
   if(item.Useful)make(tag,"span","oh-fav","★ Useful");
   make(text,"strong","",item.Title);
   make(b,"span","oh-score",item.Score).title="Priority score";
   b.onclick=()=>{show(item);if(matchMedia("(max-width: 850px)").matches)detail.scrollIntoView({block:"nearest"})};
   b.onkeydown=e=>{
    if(!["ArrowDown","ArrowUp"].includes(e.key))return;
    const sibling=e.key==="ArrowDown"?b.nextElementSibling:b.previousElementSibling;
    if(sibling){e.preventDefault();sibling.focus();sibling.click()}
   };
   rows.push({btn:b,key:item.Key})
  }
  show(subset.find(x=>x.Key===state.key)||subset[0]);
  list.scrollTop=state.scroll;
  list.onscroll=()=>{state.scroll=list.scrollTop}
 };
 function renderBacklog(page,gaps,state,items,s){
  const layout=box(page,"oh-layout oh-backlog");
  const records=box(layout,"oh-gaps");
  make(records,"h3","","Things Circle could help with");
  p(records,"Keep missing features and workflow ideas here. Nothing on this list creates a task or sends a message.");
  if(!gaps.length){
   const empty=box(records,"oh-empty empty");
   symbol(empty,"ideas");make(empty,"h3","","No ideas saved yet");
   p(empty,"Add a recurring problem you want to solve or run the planner to spot gaps.")
  }
  for(const gap of [...gaps].sort((a,b)=>Number(b.Saved)-Number(a.Saved))){
   const card=make(records,"article","oh-gap");
   const line=box(card,"oh-line");
   make(line,"small","eyebrow",gap.Saved?"Pinned":gap.SourceID?"Planner suggestion":"Your idea");
   const actions=box(line,"oh-actions");
   const pin=button(actions,gap.Saved?"Unpin":"Pin",()=>window.act("hubGap",{ID:gap.Key,Kind:"save"}),"link");
   pin.setAttribute("aria-pressed",String(!!gap.Saved));
   button(actions,"Remove",()=>{
    if(confirm("Remove this idea from your private backlog?"))return window.act("hubGap",{ID:gap.Key,Kind:"remove"})
   },"link oh-remove");
   make(card,"h3","",gap.Title);if(gap.Why)p(card,gap.Why);
   const source=gap.SourceID&&items.find(x=>x.Key===gap.SourceID||x.ID===gap.SourceID);
   if(source)button(card,"Open related opportunity",()=>open(source),"link oh-link","arrow")
  }
  const form=box(layout,"oh-detail oh-add");
  make(form,"h3","","Add a private idea");
  const title=field(form,"Title",state.title,100,"Remember introductions I promised");
  const why=field(form,"Why it matters",state.why,350,"What would make this easier?",4);
  title.oninput=()=>{state.title=title.value};
  why.oninput=()=>{state.why=why.value};
  window.offerPerspective(title,s,"backlog");
  window.offerPerspective(why,s,"benefit",()=>({Title:title.value}),{manual:!title.value,watch:[title]});
  button(form,"Add to backlog",async()=>{
   const Title=title.value.trim(),Note=why.value.trim();
   if(!Title){title.focus();return window.toast("Give your idea a title.")}
   if(await window.act("hubAdd",{Title,Note})){
    state.title=state.why="";
    await window.refresh(true);window.toast("Added to your private backlog.")
   }
  },"btn primary","plus")
 }
})();
