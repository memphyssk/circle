/* Public discussion discovery. Only the user can submit the copied text. */
(() => {
 "use strict";
 const el=(p,tag,c,t)=>{
  const n=document.createElement(tag);
  if(c)n.className=c;
  if(t!=null)n.textContent=t;
  p.append(n);return n;
 };
 const box=(p,c)=>el(p,"div",c);
 const button=(p,t,fn,c="btn")=>{
  const n=el(p,"button",c,t);
  n.type="button";
  n.onclick=async()=>{
   if(n.disabled)return;
   n.disabled=true;
   try{await fn()}catch(e){window.toast(e?.message||"This action is unavailable.")}
   finally{n.disabled=false}
  };
  return n;
 };
 const date=t=>new Date(t).toLocaleString("en-US",{month:"short",day:"numeric",hour:"numeric",minute:"2-digit"});
 const age=t=>{
  const m=Math.floor((Date.now()-t)/60000);
  return m<1?"Just now":m<60?m+"m ago":Math.floor(m/60)+"h ago"
 };
 const count=(n,one,many=one+"s")=>n+" "+(n===1?one:many);
 const reddit=v=>/^r\/[a-z0-9][a-z0-9_]{1,20}$/i.test(v.Community);
 const validLink=v=>{
  if(reddit(v)){
   const m=/^https:\/\/(?:www\.)?reddit\.com\/(r\/[a-z0-9_]+)\/comments\/[a-z0-9]+\/?$/i.exec(v.URL);
   return !!m&&m[1].toLowerCase()===v.Community.toLowerCase()
  }
  return v.Community==="Threads"&&/^https:\/\/(?:www\.)?threads\.(?:com|net)\/@[A-Za-z0-9_.]+\/post\/[A-Za-z0-9_-]+\/?$/.test(v.URL)
 };
 const meta=(p,v,active=false)=>{
  const line=box(p,"rm-meta");
  if(active&&reddit(v))button(line,v.Community,()=>window.circle.openExternal("https://www.reddit.com/"+v.Community+"/"),"rm-place").title="Open community";
  else el(line,"span",reddit(v)?"rm-place":"rm-place rm-thread",v.Community);
  if(v.Published)el(line,"span","",age(v.Published)).title=date(v.Published);
  if(v.Comments>=0)el(line,"span","",count(v.Comments,"comment"));
  return line
 };
 let selected="",options=false,scope="",expanded="";
 const changes=new Map();
 function sync(s){
  const next=JSON.stringify([s.Live,s.Config?.Account,s.Config?.XAccount,s.Threads?.Username]);
  if(next!==scope){
   selected="";options=false;expanded="";changes.clear();scope=next;
  }
  const items=s.Roam?.Items||[];
  for(const [id,local] of changes){
   if(!items.some(v=>v.ID===id&&v.URL===local.url&&v.Reply!==local.text))changes.delete(id)
  }
  return items;
 }
 window.renderRoamToday=(parent,s)=>{
  const items=sync(s);
  if(!s.Live||!items.length)return;
  const line=button(parent,"",()=>window.go("roam"),"rm-jump");
  el(line,"strong",null,count(items.length,"discussion")+" worth joining");
  el(line,"span","one",items[0].Community+" · "+items[0].Title);
  el(line,"span",null,"Review ›")
 };
 function option(p,name,checked,disabled,change){
  const label=el(p,"label","rm-option");
  const input=el(label,"input");input.type="checkbox";input.checked=checked;
  input.disabled=disabled;
  el(label,"span",null,name);
  input.onchange=async()=>{
   input.disabled=true;
   try{if(!await change(input.checked))input.checked=checked}
   finally{input.disabled=disabled}
  }
 }
 function settings(p,s,d){
  const a=box(p,"rm-options");
  option(a,"Scan automatically",!!d.Enabled,false,Enabled=>window.act("roamOptions",{Enabled}));
  el(a,"p","rm-note","Scan every four hours from 8 AM to 10 PM with daily checks on. You can also run a scan with the daily brief.");
  if(!s.Config?.Auto&&d.Enabled){
   button(a,"Enable daily checks in Settings",()=>window.showRoutineSettings(),"link")
  }
  if(d.Mode)el(a,"p","rm-note",d.Mode==="Reddit API"?"Circle searches with your registered Reddit app.":"Circle reads public Reddit discussions in temporary Chrome tabs.");
  if(d.ThreadsReady)el(a,"p","rm-note","Threads search is included automatically.");
  else if(d.ThreadsLimited&&d.Mode)el(a,"p","rm-note","Threads search is temporarily unavailable. Reddit scans continue.");
  if(d.Queries?.length)el(a,"p","rm-note","Recent searches · "+d.Queries.join(" · "));
  if(d.Muted?.length){
   const row=box(a,"rm-line");
   el(row,"strong",null,"Muted");
   for(const name of d.Muted)button(row,"Unmute "+name,()=>window.act("roamUnmute",{Name:name}),"rm-quiet")
  }
 }
 function summary(p,s,d,items){
  const section=el(p,"section","rm-summary");
  const bar=box(section,"rm-line");
  const info=box(bar,"grow");
  el(info,"h2",null,d.Busy?"Finding discussions…":items.length?count(items.length,"discussion")+" worth joining":"Discussion discovery");
  const parts=[];
  if(d.Last)parts.push("Last scan "+date(d.Last));
  if(d.Scanned>0)parts.push(count(d.Scanned,"post")+" read");
  if(d.Communities>0)parts.push(count(d.Communities,"community","communities"));
  if(s.Paused)parts.push("Agent paused");
  else if(!s.Config?.Auto||!d.Enabled)parts.push("Manual scans");
  else if(d.Next&&!d.Busy)parts.push("Next scan "+date(d.Next));
  if(parts.length)el(info,"p","rm-note",parts.join(" · "));
  button(bar,"Settings",()=>{options=!options;window.renderRoam(p.parentElement,s)}).setAttribute("aria-expanded",String(options));
  button(bar,d.Busy?"Scanning…":"Scan now",()=>window.act("roamScan"),"btn primary").disabled=!!(s.Paused||d.Busy||!d.Available);
  if(options)settings(section,s,d);
  const warning=box(p,"rm-notices");warning.setAttribute("role","status");
  if(d.Message)el(warning,"p",null,d.Message);
  if(!d.Available&&!d.Busy){
   if(d.ThreadsLimited)el(warning,"p",null,"Threads search is temporarily unavailable.");
   else button(warning,"Connect Threads",()=>window.openAccounts("threads"),"link");
   el(warning,"span",null,"For Reddit, enable the matching version of Circle Bridge in Chrome and allow access to www.reddit.com.");
   button(warning,"Chrome setup",()=>window.openSettingsSection("accounts"),"link")
  }
  if(!s.Config?.AI){
   button(warning,"Connect OpenAI for drafted replies",()=>window.openAccounts("openai"),"link")
  }
 }
 async function handoff(input,url){
  input.focus();input.select();
  let copied=false;
  try{copied=document.execCommand("copy")}catch{}
  if(!copied){
   try{await navigator.clipboard.writeText(input.value);copied=true}catch{}
  }
  if(!copied){window.toast("Press ⌘C to copy, then choose Open thread.");return}
  window.toast("Copied. Paste your reply in the thread to post it.");
  await window.circle.openExternal(url)
 }
 function detail(p,v,s){
  const head=meta(p,v,true);
  const open=button(head,"Open thread ↗",()=>window.circle.openExternal(v.URL),"link");
  open.disabled=!validLink(v);
  el(p,"h2","rm-title",v.Title);
  if(v.Excerpt&&v.Title!==v.Excerpt){
   const original=v.Title.endsWith("…")?v.Title.slice(0,-1):v.Title;
   const excerpt=v.Community==="Threads"&&v.Excerpt.startsWith(original)?"…"+v.Excerpt.slice(original.length):v.Excerpt;
   const copy=el(p,"p","rm-excerpt",excerpt);
   if(excerpt.length>285){
    copy.classList.add("rm-short");
    const more=button(p,"Show more",()=>{more.textContent=copy.classList.toggle("rm-short")?"Show more":"Show less"},"link")
   }
  }
  if(v.Replies?.length){
   const sample=el(p,"details","rm-sample");sample.open=expanded===v.ID;
   el(sample,"summary",null,count(v.Replies.length,"sampled reply","sampled replies"));
   for(const reply of v.Replies)el(sample,"p",null,reply);
   sample.ontoggle=()=>{if(sample.isConnected)expanded=sample.open?v.ID:""}
  }
  const guide=box(p,"rm-guide");
  for(const [title,text] of [["Why it fits",v.Why],["What to add",v.Gap]]){
   if(!text)continue;
   const line=el(guide,"p");el(line,"strong",null,title+"  ");el(line,"span",null,text);
  }
  if(v.Query)el(guide,"small",null,"Matched “"+v.Query+"”"+(reddit(v)&&!v.Checked?" · Search result only":""));
  if(!guide.childElementCount)guide.remove();
  const keys={ID:v.ID,Rev:v.Rev};
  const card=s.Cards?.find(c=>c.Kind==="discussion"&&c.EvidenceID===v.ID&&c.URL===v.URL);
  if(card){
   el(p,"h3",null,"Your reply");
   el(p,"p","rm-excerpt",card.Body);
   if(card.Status==="review")button(p,"Review in Today",()=>window.reviewCard(card.ID),"btn primary");
   else if(card.Status==="handoff")button(p,"Copy & open approved reply",()=>window.circleHandoff(card),"btn primary");
   else el(p,"p","rm-note","This reply is closed.");
  }else{
   const local=changes.get(v.ID);
   const label=el(p,"label","rm-reply","Your reply");
   const input=el(label,"textarea");
   input.value=local?.text??v.Reply??"";
   input.placeholder="Write a reply…";input.setAttribute("aria-label","Your reply");input.rows=5;
   if(local&&(v.Reply||"")!==local.original){
    const note=box(p,"rm-line rm-note");
    el(note,"span",null,"The suggested reply changed. Your edits are still here.");
    button(note,"Use latest",()=>{input.value=v.Reply||"";note.remove();input.oninput()},"link")
   }
   const actions=box(p,"rm-line rm-actions");
   const save=button(actions,"Save edits",()=>window.act("roamSave",{...keys,Body:input.value.trim()}));
   const copy=button(actions,"Copy & open thread",()=>handoff(input,v.URL),"btn primary");
   function changed(){
    const blank=!input.value.trim();
    save.disabled=blank||input.value.trim()===(v.Reply||"").trim();
    copy.disabled=blank||!validLink(v);
   }
   input.oninput=()=>{
    if(input.value===(v.Reply||""))changes.delete(v.ID);
    else changes.set(v.ID,{url:v.URL,text:input.value,original:local?.original??v.Reply??""});
    changed()
   };
   changed();
   el(p,"p","rm-note","You post the reply yourself after opening the thread.");
  }
  const controls=box(p,"rm-line rm-feedback");
  const useful=button(controls,v.Useful?"✓ Useful":"Useful",()=>window.act("roamUseful",keys),"rm-quiet");
  useful.setAttribute("aria-pressed",String(!!v.Useful));
  button(controls,"Dismiss",()=>window.act("roamDismiss",keys),"rm-quiet");
  if(reddit(v))button(controls,"Mute "+v.Community,()=>window.act("roamMute",{Name:v.Community}),"rm-quiet")
 }
 window.renderRoam=(root,s)=>{
  const rows=sync(s),d=s.Roam;
  root.replaceChildren();
  const p=box(root,"rm-page");
  if(!s.Live||!d){
   el(p,"h2",null,"Discussion discovery");
   el(p,"p","rm-note","Switch to your personal workspace to find public discussions based on your writing and network.");
   button(p,"Open settings",()=>window.go("settings"));return
  }
  summary(p,s,d,rows);
  if(!rows.length){
   const empty=box(p,"rm-empty");
   const title=d.Busy?"Reading public discussions":d.Last?"No fresh matches yet":"Find places to share your expertise";
   el(empty,"h3",null,title);
   el(empty,"p","rm-note",d.Busy?"Circle is checking recent posts for specific questions you could answer.":"Circle picks topics from your posts and network, then searches the last 48 hours for conversations where you can add something useful. No subscription list needed.");
   return
  }
  const chosen=rows.find(x=>x.ID===selected)||rows[0];selected=chosen.ID;
  const grid=box(p,"rm-grid"),list=box(grid,"rm-list"),focus=el(grid,"article","rm-detail");
  const buttons=[];
  for(const [i,v] of rows.entries()){
   const tile=button(list,"",()=>{
    selected=v.ID;
    buttons.forEach(b=>b.setAttribute("aria-pressed",String(b===tile)));
    focus.replaceChildren();detail(focus,v,s)
   },"rm-tile");
   buttons.push(tile);
   tile.setAttribute("aria-pressed",String(chosen.ID===v.ID));
   el(tile,"span","rm-index",String(i+1).padStart(2,"0"));
   const text=box(tile,"rm-story");
   meta(text,v);el(text,"strong",null,v.Title);
   if(v.Useful)el(text,"small",null,"✓ Useful")
  }
  detail(focus,chosen,s)
 };
})();
