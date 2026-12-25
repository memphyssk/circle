// A suggestion has no authority until the user explicitly saves it.
(() => {
 "use strict";
 const mk=(p,t,c="",text="")=>{const x=document.createElement(t);x.className=c;x.textContent=text;p.append(x);return x};
 const div=(p,c)=>mk(p,"div",c);
 const btn=(p,text,fn,c="btn")=>{const x=mk(p,"button",c,text);x.type="button";x.onclick=fn;return x};
 const help=(p,text)=>mk(p,"p","mem-help",text);
 const date=t=>new Date(t).toLocaleDateString("en-US",{month:"short",day:"numeric",year:"numeric"});
 const when=d=>date(d+"T12:00:00");
 const option=(sel,k,text)=>{mk(sel,"option","",text).value=k};
 let session,requested;
 window.openMemory=id=>{requested=id;window.go("memory")};
 window.renderMemory=(root,s)=>{
  const mem=s.Memory||{},people=mem.People||[],facts=mem.Facts||[],proposals=mem.Candidates||[],kinds=mem.Kinds||[];
  const names=new Map(people.map(p=>[p.ID,p])),labels=new Map(kinds.map(k=>[k.ID,k.Label]));
  const key=JSON.stringify([s.Live,s.Config?.Account,s.Config?.Email]);
  if(session?.key!==key)session={key,filter:"due",query:"",person:"",limit:32};
  const ui=session;
  if(requested!==undefined){ui.person=requested;ui.query="";ui.filter="due";ui.edit=null;requested=undefined}
  const main=document.createElement("section");main.className="mem-page";root.replaceChildren(main);
  const renew=()=>{if(root.isConnected&&session===ui)window.renderMemory(root,s)};
  function focus(id){
   ui.person=id;ui.query="";ui.limit=32;ui.edit=null;
   ui.filter=id&&!facts.some(f=>f.Person===id&&f.Next)?"saved":"due";renew()
  }
  function edit(f,p){
   ui.edit={ID:f.ID||"",Rev:f.Rev||0,Person:p.ID,Identity:p.Identity,Kind:f.Kind||"history",Text:f.Text||"",Topic:f.Topic||"",Date:f.Date||"",Annual:!!f.Annual};
   ui.source=f.Source;renew();root.querySelector("#memory-body")?.focus()
  }
  function ask(action,f,p,extra={}){
   return run(action,{ID:f.ID,Person:p.ID,Identity:p.Identity,Rev:f.Rev||0,Date:f.Next||"",...extra})
  }
  async function run(action,payload){
   if(ui.busy||session!==ui||!root.isConnected)return;
   ui.busy=true;
   try{
    const result=await window.circle.call("memory"+action,{Live:!!s.Live,Memory:payload,Allow:!!payload.Allow});
    if(ui!==session)return;
    if(action==="Save"){
     ui.edit=null;ui.query="";ui.person=payload.Person;ui.filter=payload.Date?"due":"saved";ui.limit=32
    }
    await window.refresh(true);
    if(ui!==session)return;
    if(action==="Draft"&&result)window.reviewCard(result);
    else window.toast(({Save:"Memory saved",Done:payload.Allow?"Reminder updated":"Reopened",Delete:"Memory deleted",Dismiss:"Suggestion dismissed"})[action]||"Saved")
   }catch(e){window.toast(e.message||String(e))}
   finally{ui.busy=false}
  }
  const header=div(main,"mem-line");
  mk(header,"h2","","Personal memory");
  if(people.length&&!ui.edit)btn(header,"Add memory",()=>edit({},names.get(ui.person)||matching[0]||people[0]),"btn primary");
  help(main,"Keep track of goals, wins and plans. Only confirmed memories can become reminders or private drafts.");
  if(!people.length){help(main,"Add a contact in People to start a timeline.");return}
  const scoped=f=>names.has(f.Person)&&(!ui.person||f.Person===ui.person);
  const term=ui.query.trim().toLowerCase();
  const matches=f=>[names.get(f.Person)?.Name,f.Text,f.Topic,f.Source,labels.get(f.Kind),f.Date].join(" ").toLowerCase().includes(term);
  const found=new Set(),count=new Map();
  for(const f of [...facts,...proposals]){
   if(matches(f))found.add(f.Person);
   if(f.Rev)count.set(f.Person,(count.get(f.Person)||0)+1)
  }
  const matching=people.filter(p=>found.has(p.ID)||p.Name.toLowerCase().includes(term));
  function form(){
   const f=ui.edit;
   const pane=div(main,"mem-editor");
   const head=div(pane,"mem-line");
   mk(head,"h3","",f.Rev?"Edit memory":f.ID?"Suggested memory":"New memory");
   btn(head,"Cancel",()=>{ui.edit=null;renew()},"link");
   function field(parent,label,tag,prop){
    const l=mk(parent,"label","mem-field",label);
    const x=mk(l,tag);x.oninput=()=>f[prop]=x.value;return x
   }
   const top=div(pane,"mem-fields");
   const person=field(top,"Contact","select","Person");
   for(const p of f.ID?people.filter(p=>p.ID===f.Person):[...new Set([names.get(f.Person),...matching.slice(0,120)])].filter(Boolean))option(person,p.ID,p.Name);
   person.value=f.Person;person.disabled=!!f.ID;
   person.onchange=()=>{f.Person=person.value;f.Identity=names.get(person.value).Identity};
   const kind=field(top,"Category","select","Kind");
   for(const k of kinds)option(kind,k.ID,k.Label);
   kind.value=f.Kind;
   if(ui.source)help(pane,ui.source);
   const note=field(pane,"Private note","textarea","Text");
   note.id="memory-body";note.value=f.Text;note.rows=3;note.maxLength=480;note.placeholder="What should you remember about this person?";
   const topic=field(pane,"Topic you’re comfortable sharing (optional)","input","Topic");
   topic.value=f.Topic;topic.maxLength=90;topic.placeholder="the accessibility workshop";
   help(pane,"The note stays in Memory. This topic can appear in private drafts. Ideas can use interest topics and general style preferences with your connected writer.");
   const dates=div(pane,"mem-fields");
   const due=field(dates,"Remind me on (optional)","input","Date");
   due.type="date";due.value=f.Date;
   const annual=mk(dates,"label","mem-check");const chk=mk(annual,"input");chk.type="checkbox";chk.checked=f.Annual;annual.append("Repeat yearly");
   chk.onchange=()=>f.Annual=chk.checked;
   const actions=div(pane,"mem-line");
   if(f.ID&&!f.Rev)help(actions,"Saving creates a separate note that survives removal of the source.");
   btn(actions,f.ID&&!f.Rev?"Confirm memory":"Save memory",()=>{
    if(!f.Text.trim())return window.toast("Enter a note first.");
    if(!f.Date&&f.Annual)return window.toast("Choose a date for the yearly reminder.");
    run("Save",{...f})
   },"btn primary")
  }
  if(ui.edit){form();return}
  const find=mk(main,"input","mem-search");find.type="search";find.placeholder="Search names, notes, topics or sources";find.value=ui.query;find.setAttribute("aria-label","Search memory");
  find.oninput=()=>{const pos=find.selectionStart;ui.query=find.value;ui.person="";ui.limit=32;renew();const next=root.querySelector(".mem-search");next.focus();next.setSelectionRange(pos,pos)};
  const layout=div(main,"mem-grid");
  const list=div(layout,"mem-contacts");
  function contact(id,name,num){
   const button=btn(list,name,()=>focus(id),"mem-contact");
   button.setAttribute("aria-pressed",String(ui.person===id));mk(button,"small","",String(num))
  }
  contact("","Everyone",matching.length);
  for(const p of [...new Set([names.get(ui.person),...matching.slice(0,100)])].filter(Boolean))contact(p.ID,(p.Star?"★ ":"")+p.Name,count.get(p.ID)||0);
  if(matching.length>100)help(list,"Search to find more contacts.");
  const body=div(layout,"mem-content");
  const tabs=div(body,"channels mem-tabs");
  const filtered=facts.filter(f=>scoped(f)&&matches(f));
  const groups={due:filtered.filter(f=>f.Next),pending:proposals.filter(f=>scoped(f)&&matches(f)),saved:[...filtered].sort((a,b)=>b.At-a.At)};
  for(const [id,title] of [["due","Reminders"],["pending","Suggestions"],["saved","History"]]){
   const b=btn(tabs,title+" · "+groups[id].length,()=>{ui.filter=id;ui.limit=32;renew()},"mem-tab");
   b.setAttribute("aria-pressed",String(ui.filter===id))
  }
  const review=ui.filter==="pending",items=groups[ui.filter];
  if(review)help(body,"From recent conversations and public posts.");
  if(!items.length){
   help(body,review?"No suggestions match. Add a note directly or check another contact.":ui.filter==="due"?"No matching reminders. Save a date or open Suggestions.":"No saved notes match. Add a memory or review a suggestion.");
   if(!review&&groups.pending.length)btn(body,"Review suggestions",()=>{ui.filter="pending";renew()});
   if(ui.filter==="due"&&groups.saved.length)btn(body,"See history",()=>{ui.filter="saved";renew()})
  }
  for(const f of items.slice(0,ui.limit)){
   const p=names.get(f.Person);
   const card=mk(body,"article","mem-card");
   const top=div(card,"mem-line");
   btn(top,p.Name,()=>focus(p.ID),"link");
   mk(top,"span","mem-label",labels.get(f.Kind));
   if(f.Next||review&&f.Date){
    const d=f.Next||f.Date;
    const title=review?"Suggested date":d===mem.Today?"Today":d<mem.Today?"Overdue":"Upcoming";
    mk(card,"strong","mem-date"+(!review&&d<=mem.Today?" mem-now":""),title+" · "+when(d)+(f.Annual?" · Yearly":""))
   }
   if(f.Done)mk(card,"small","mem-complete","Completed");
   mk(card,"p","mem-text",f.Text);
   if(f.Topic)help(card,"Shared topic · "+f.Topic);
   const stamp=div(card,"mem-row");
   mk(stamp,"small","",f.Source+" · "+date(f.At));
   if(s.Live&&/^https:\/\//.test(f.URL))btn(stamp,"Open source ↗",()=>window.circle.openExternal(f.URL),"link");
   const actions=div(card,"mem-row mem-actions");
   if(review){
    btn(actions,"Review",()=>edit(f,p),"btn primary");
    btn(actions,"Dismiss",()=>ask("Dismiss",f,p),"link")
   }else{
    btn(actions,"Edit",()=>edit(f,p),"link");
    if(f.Next||f.Kind==="commitment"||f.Done)btn(actions,f.Done?"Reopen":f.Annual?"Complete this year":"Mark done",()=>ask("Done",f,p,{Allow:!f.Done}),"link");
    if(f.LastDone)btn(actions,"Undo completion",()=>ask("Done",f,p,{Allow:false}),"link");
    btn(actions,"Delete",()=>{if(confirm("Delete this saved memory and close any pending draft? The original source stays unchanged."))ask("Delete",f,p)},"link");
    if(f.Status==="review")btn(actions,"Review draft",()=>window.reviewCard(f.CardID));
    else if(f.Status)mk(actions,"small","","Card · "+f.Status);
    else if(!f.Done&&p.Channels?.length){
     const outreach=div(card,"mem-row mem-draft");
     const route=mk(outreach,"select");route.setAttribute("aria-label","Private channel for "+p.Name);
     for(const c of p.Channels)option(route,c,c==="email"?"Email":"LinkedIn message");
     btn(outreach,"Draft for review",()=>ask("Draft",f,p,{Channel:route.value}))
    }else if(!f.Done)help(card,p.Muted?"Contact muted.":"Connect Gmail sending or LinkedIn messaging to prepare a private draft.")
   }
  }
  if(items.length>ui.limit)btn(body,"Show more",()=>{ui.limit+=32;renew()})
 };
})();
