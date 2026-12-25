(() => {
 "use strict";
 const add = (p,tag,c,label) => {
  const e=document.createElement(tag);
  if(c)e.className=c;
  if(label!=null)e.textContent=label;
  p.append(e);
  return e;
 };
 const btn=(p,label,action,cls="btn")=>{
  const e=add(p,"button",cls,label);
  e.type="button";
  e.onclick=async()=>{
   e.disabled=true;
   try{await action()}catch(err){window.toast(err?.message||"Circle couldn’t finish this step.")}
   finally{e.disabled=false}
  };
  return e;
 };
 const date=ms=>new Date(ms).toLocaleString("en-US",{month:"short",day:"numeric",hour:"numeric",minute:"2-digit"});
 window.renderWatch=(parent,s,ui)=>{
  const o=s.Overnight, b=s.Backup;
  if(!s.Live||!o||!b?.Enabled)return;
  const {section,note,toggle,button,actions}=ui;
  const active=o.Enabled&&!b.Paused&&!b.Conflict&&!s.Paused;
  const status=o.Loading?"Syncing":o.Pending?"Stopping":!o.Enabled?"Off":!active?"Paused":o.Message?"Needs attention":o.Checked?"Running":"Starting";
  const box=section(parent,"day","Overnight reading",status,status==="Running");
  note(box,"Every 30 minutes, Railway checks TechCrunch, VentureBeat and Hacker News while your Mac sleeps. The cloud job expires seven days after its last sync with Circle.");
  const on=toggle(box,"Read public news","Turning this off removes the cloud reading list at the next successful sync.",o.Enabled,o.Loading);
  const channels=toggle(box,"Include subscriptions","Share up to 20 YouTube and substack.com feed addresses. Custom domains and Reddit stay in your workspace.",o.Channels,o.Loading||!o.Enabled);
  const personal=toggle(box,"Match my interests","Send weighted word hashes from your recent public posts and starred contact notes. The service can infer matching words. Full notes stay in your Circle workspace.",o.Private,o.Loading||!o.Enabled);
  on.onchange=()=>{channels.disabled=personal.disabled=!on.checked};
  if(o.Checked)note(box,"Last check · "+date(o.Checked)+" · "+(o.Feeds-o.Failed)+" of "+o.Feeds+" feeds reached"+(o.Failed?" · "+o.Failed+" will retry":""));
  if(o.Message)note(box,o.Message);
  const row=actions(box);
  button(row,"Save reading settings",()=>window.act("overnightOptions",{Enabled:on.checked,Allow:channels.checked,Auto:personal.checked}),"primary").disabled=o.Loading;
  if(active||o.Pending)button(row,"Sync now",()=>window.act("overnightRefresh")).disabled=o.Loading;
 };
 let expanded=false,editorOpen=false,work=null;
 window.renderOvernight=(parent,s)=>{
  const o=s.Overnight;
  if(!s.Live||!o)return;
  const list=o.Stories||[],ready=!!o.Edition?.Body;
  if(!ready&&!list.length)return;
  const box=add(parent,"div","br-today");
  if(ready)btn(box,"Review Substack draft",()=>{editorOpen=true;window.go("sources")},"br-link");
  if(!list.length)return;
  const d=add(box,"details","br-list");
  add(d,"summary","","Overnight reading · "+list.length+" picks");
  d.open=expanded;
  d.ontoggle=()=>{if(d.isConnected)expanded=d.open};
  const wrap=add(d,"div","br-articles");
  for(const item of list){
   const row=add(wrap,"div","br-row");
   const text=add(row,"div","br-story");
   add(text,"small",null,item.source+" · "+date(item.published));
   btn(text,item.title,()=>window.circle.openExternal(item.url),"br-source");
   btn(row,"Draft post",()=>window.makePost(item));
  }
 };
 function copy(input){
  input.focus();input.select();
  if(document.execCommand("copy"))window.toast("Copied");
  else window.toast("Press ⌘C to copy the selected text.");
 }
 window.renderNewsletter=(parent,s)=>{
  const o=s.Overnight;
  if(!s.Live||!o)return;
  const n=o.Edition||{};
  const d=add(parent,"details","br-edition");
  add(d,"summary",null,"Substack newsletter · "+(o.Writing?"Preparing…":n.Body?"Review draft":o.Weekly?"Weekly":"Create a draft"));
  d.open=editorOpen;
  d.ontoggle=()=>{if(d.isConnected)editorOpen=d.open};
  const area=add(d,"div","br-body");
  add(area,"p","sub","Build an edition from two to six of your public posts from the past seven days. Copy it into Substack when you’re ready to publish.");
  const label=add(area,"label","br-switch");
  const weekly=add(label,"input");weekly.type="checkbox";weekly.checked=!!o.Weekly;
  add(label,"span",null,"Prepare a draft each week while Circle is running");
  weekly.onchange=async()=>{editorOpen=true;if(!await window.act("editionAuto",{Enabled:weekly.checked}))weekly.checked=!weekly.checked};
  if(o.EditionMessage)add(area,"p","sub",o.EditionMessage);
  if(!n.Body){
   work=null;
   if(!s.Config?.AI)add(area,"small",null,"Connect OpenAI to write an original essay. Without a writer, Circle collects excerpts with links.");
   const row=add(area,"div","br-buttons");
   btn(row,o.Writing?"Writing…":"Prepare draft",()=>{editorOpen=true;return window.act("editionCreate")},"btn primary").disabled=o.Writing||s.Paused;
   return;
  }
  const key=n.Created+"-"+n.Rev;
  if(work?.key!==key)work={key,title:n.Title,body:n.Body};
  add(area,"small",null,(n.Extracts?"Excerpts":"Newsletter")+" · "+n.Posts+" posts · "+date(n.Created));
  const title=add(area,"input");title.setAttribute("aria-label","Newsletter title");title.value=work.title;title.maxLength=160;
  const body=add(area,"textarea");body.setAttribute("aria-label","Newsletter body");body.value=work.body;body.rows=14;body.maxLength=24000;
  const row=add(area,"div","br-buttons");
  const save=btn(row,"Save edits",async()=>{editorOpen=true;await window.act("editionSave",{Rev:n.Rev,Title:title.value,Body:body.value})},"btn primary");
  save.disabled=work.title===n.Title&&work.body===n.Body;
  title.oninput=body.oninput=()=>{work={key,title:title.value,body:body.value};save.disabled=title.value===n.Title&&body.value===n.Body};
  btn(row,"Copy title",()=>copy(title));btn(row,"Copy body",()=>copy(body));
  btn(row,"Save text file",()=>window.circle.saveFile("Circle-newsletter.txt",title.value+"\n\n"+body.value+"\n"));
  btn(row,"Open Substack",()=>window.circle.openExternal("https://substack.com/home"));
  btn(row,"Clear draft",async()=>{if(window.confirm("Clear this draft and any unsaved edits?"))await window.act("editionClear",{Rev:n.Rev})});
 };
})();
