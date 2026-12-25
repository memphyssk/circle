(()=>{
 "use strict";
 let filter="active",scope="",opened="";
 const nice=ms=>new Date(ms).toLocaleString("en-US",{month:"short",day:"numeric",hour:"numeric",minute:"2-digit"});
 const add=(root,tag,cls,label)=>{
  const e=document.createElement(tag);if(cls)e.className=cls;if(label!=null)e.textContent=label;root.append(e);return e
 };
 const div=(p,c)=>add(p,"div",c), text=(p,t,c="planner-body")=>add(p,"p",c,t);
 const button=(p,t,fn,c="btn",glyph="")=>{
  const b=add(p,"button",c);b.type="button";
  if(glyph)b.innerHTML=icon(glyph);
  add(b,"span","",t);
  b.onclick=async()=>{b.disabled=true;try{await fn()}catch(e){toast(e.message)}finally{if(b.isConnected)b.disabled=false}};
  return b
 };
 const jump=(p,k,t,c="btn")=>button(p,t,()=>go(k),c,k);
 function settings(root,state){
  const x=state.Agent;
  add(root,"h2","","Planning preferences");
  const check=(label,on)=>{
   const row=add(root,"label","planner-choice");
   const el=add(row,"input");el.type="checkbox";el.checked=on;add(row,"span","",label);return el
  };
  const daily=check("Combine opportunities into a daily plan after profile analysis.",x.Daily);
  const challenge=check("Suggest counterarguments for post drafts.",x.Challenges);
  text(root,"With OpenAI connected, planning uses your stated goals, interview answers, feedback, opportunity summaries, research and public drafts. The daily brief can also request a critique of one draft. This uses your selected writer’s quota.");
  const row=div(root,"planner-line");
  button(row,"Cancel",()=>modal.close());
  button(row,"Save preferences",async()=>{if(await act("agentOptions",{Agent:{Daily:daily.checked,Challenges:challenge.checked}}))modal.close()},"btn primary");
 }
 function redirect(x,state){
  modal.replaceChildren();
  add(modal,"h2","","Redirect this initiative");
  text(modal,x.Title);
  const note=add(modal,"textarea");note.maxLength=340;note.rows=4;note.value=x.Note||"";note.placeholder="What should Circle do differently next time?";
  window.offerPerspective(note,state,"goal",()=>({Title:x.Title}));
  const row=div(modal,"planner-line");button(row,"Cancel",()=>modal.close());
  button(row,"Save direction",async()=>{if(!note.value.trim()){note.focus();return}
   if(await act("agentDecide",{ID:x.ID,Kind:"paused",Feedback:note.value})){modal.close();toast("Paused. Your direction will guide the next plan.")}
  },"btn primary");modal.showModal();note.focus()
 }
 function stepTarget(t,state){
  if(t.Area==="today"){
   const v=state.Cards.find(c=>c.ID===t.ID);
   return v?.Rev===t.Rev&&inReview(v)?()=>window.reviewCard(v.ID):null;
  }
  if(t.Area==="research")return state.Research.Items?.some(i=>i.Key===t.ID)?()=>window.openResearch(t.ID):null;
  const v=state.Hub.Items?.find(o=>o.Key===t.Key&&o.ID===t.ID&&o.Area===t.Area);
  return v?()=>window.openOpportunity(v):null
 }
 window.renderAgent=(root,state,brief=false)=>{
  if(scope!==String(state.Live)+state.Interview.Profile){scope=String(state.Live)+state.Interview.Profile;filter="active";opened=""}
  const v=state.Agent,i=state.Interview,m=state.Mission;
  const busy=v.Busy||state.Jobs.includes("daily");
  const page=add(root,"section","planner-page");root.replaceChildren(page);
  const draw=()=>{if(root.isConnected)window.renderAgent(root,s,brief)};
  const head=div(page,"planner-heading"),intro=div(head,"");
  const ready=window.profileAvailable(state);
  add(intro,"h2","",ready?"Your daily plan":"Your writing profile");
  text(intro,ready?(v.Last?"Last planned "+nice(v.Last):"Ready to compare opportunities")+(v.Daily?" · Daily planning on":" · Manual planning"):"Circle learns from your account history before planning your outreach.");
  const controls=div(head,"planner-line");
  if(!brief)window.renderObjectives?.(div(page,"planner-objectives"),state);
  const opts=button(controls,"Preferences",()=>{modal.replaceChildren();settings(modal,state);modal.showModal()},"btn","settings");
  if(!ready){
   const next=window.profileSetup(state), welcome=div(page,"planner-banner");
   const body=div(welcome,"planner-main");
   add(body,"h2","",next.title);
   text(body,next.text);
   const row=div(body,"planner-line");
   button(row,next.label,()=>next.action==="accounts"?window.openAccounts(next.target):next.action==="pause"?act("pause"):go(next.target),"btn primary",next.icon);
   if(next.target!=="interview")jump(row,"interview","View profile progress");
   return
  }
  button(controls,busy?"Planning…":"Plan now",()=>act("agentPlan"),"btn primary","spark").disabled=busy||state.Paused;
  const banner=div(page,"planner-banner");
  const left=div(banner,"planner-main");
  if(state.Live){
   const source=i.Network==="x"?"X":"LinkedIn";
   add(left,"div","planner-label","Writing profile · "+source);
   add(left,"h2","",i.Headline||i.Name||"Your writing profile is ready");
   text(left,i.Reading.Summary);
   if(i.Stage&&i.Stage!=="complete"){
    const current=window.profileSetup(state);
    text(left,current.title+" · "+current.text,"planner-small");
   }
   const meta=div(left,"planner-line");
   jump(meta,"interview","View profile","btn primary");
   add(meta,"span","planner-small","Updated "+nice(i.DeepAt));
   if(i.Next)add(meta,"span","planner-small",i.Count+" optional "+(i.Count===1?"question":"questions"));
  }else{
   add(left,"div","planner-label",i.Next?"Ask Me · "+i.Count+" waiting":"Your profile");
   add(left,"h2","",i.Next||i.Headline||"Your writing profile is ready");
   const meta=div(left,"planner-line");
   jump(meta,"interview",i.Next?"Answer in Ask Me":"View analysis","btn primary");
   add(meta,"span","planner-small",i.Report.Samples+" writing samples · "+(i.Answers||[]).length+" answers");
  }
  if(brief){
   jump(controls,"agent","View plan");
   return;
  }
  const cards=div(page,"planner-metrics");
  const tile=(key,n,t)=>{
   const el=button(cards,t,()=>go(key),"planner-tile",key);add(el,"strong","",n)
  };
  tile("today",state.Cards.filter(inReview).length,"Review queue");
  tile("radar",(state.Radar.Leads||[]).filter(x=>!x.Hidden&&!x.Expired).length,"Business leads");
  tile("scout",(state.Scout.Rows||[]).filter(x=>x.Active&&!x.Skip&&!x.Held).length,"New people");
  tile("research",(state.Research.Items||[]).filter(x=>x.Watch).length,"Searches watched");
  const columns=div(page,"planner-grid");
  const plans=div(columns,"planner-plans"),side=div(columns,"planner-side");
  const tools=div(plans,"planner-heading");
  add(tools,"h3","","Initiatives");
  const tabs=div(tools,"planner-tabs");
  for(const [key,title] of [["active","Active"],["paused","Paused"],["history","History"]]){
   button(tabs,title,()=>{filter=key;draw()},"planner-tab").setAttribute("aria-pressed",String(key===filter));
  }
  const list=(v.Plans||[]).filter(x=>filter==="history"?!["active","paused"].includes(x.Status):x.Status===filter);
  if(!list.length){
   const box=div(plans,"planner-card");
   add(box,"h3","",filter==="active"?"Waiting for a useful connection":"Nothing here yet");
   text(box,filter==="active"?"Circle looks for linked evidence across your discussions, research and contacts. Run a fresh brief to collect signals.":"Initiatives move here when you pause or finish them.");
   if(filter==="active")jump(box,"opportunities","Browse opportunities")
  }
  for(const [idx,x] of list.entries()){
   const article=add(plans,"details","planner-card planner-plan");
   article.open=opened===x.ID||!opened&&idx===0;
   article.ontoggle=()=>{if(article.isConnected&&article.open)opened=x.ID};
   const summary=add(article,"summary");
   add(summary,"small","planner-label",x.Writer+" · "+nice(x.At)+" · "+x.Status);
   add(summary,"h3","",x.Title);if(x.Reason)text(article,x.Reason);
   if(x.Challenge){
    const critic=div(article,"planner-challenge");
    add(critic,"strong","","Another angle");text(critic,x.Challenge)
   }
   if(x.Note)text(article,"Your direction · "+x.Note);
   for(const [n,t] of x.Steps.entries()){
    const step=div(article,"planner-step"),target=stepTarget(t,state);
    add(step,"span","planner-number",String(n+1));const copy=div(step,"");
    add(copy,"div","planner-label",tabsName(t.Area));
    add(copy,"strong","",t.Title);if(t.Instruction)text(copy,t.Instruction);
    const row=div(copy,"planner-line");
    if(t.State||!target||x.Status!=="active")add(row,"small","",t.State||(!target?"Source unavailable":x.Status));
    else{
     button(row,t.Area==="today"?"Review card":"Open "+tabsName(t.Area),target,"link");
     if(t.Area!=="today")button(row,"Mark checked",()=>act("agentStep",{ID:x.ID,OtherID:t.Key}),"link")
    }
   }
   if(x.Measure){const check=div(article,"planner-measure");add(check,"strong","","Watch for");text(check,x.Measure)}
   if(filter!=="history"){
    const row=div(article,"planner-line");
    const set=Kind=>act("agentDecide",{ID:x.ID,Kind});
    button(row,x.Status==="active"?"Pause":"Resume",()=>set(x.Status==="active"?"paused":"active"));
    button(row,"Redirect",()=>redirect(x,state));
    button(row,"Finish",()=>set("reviewed"),"link");button(row,"Dismiss",()=>set("dismissed"),"link");
   }
  }
  add(side,"h3","","This week");
  const metrics=div(side,"planner-card");
  for(const [k,t] of [["Respondents","People responding"],["Reactivated","Reconnected"],["Reciprocal","Two-way exchanges"],["WritingDays","Publishing days"]]){
   const r=div(metrics,"planner-stat");add(r,"span","",t);add(r,"strong","",m.Week?.[k]||0)
  }
  jump(metrics,"mission","View strategy","link");
  const card=div(side,"planner-card");
  add(card,"div","planner-label","Planning tools");
  for(const [k,t] of [["opportunities","Ranked opportunities"],["intel","Network signals"],["ideas","Find an introduction angle"],["impact","Results"]])jump(card,k,t,"link");
 };
 function tabsName(k){return ({today:"Today",memory:"Memory",intel:"Intelligence",research:"Research",trips:"Calendar",mission:"Strategy",radar:"Business Radar",amplify:"Amplify",ideas:"Ideas",scout:"Discover",campaigns:"Campaigns",formats:"Formats"})[k]||k}
 window.reviewCritique=c=>{
  const v=s.Agent?.Reviews?.[c.ID];
  if(!v||v.Rev!==c.Rev)return "";
  const critique=(v.Concern?'<p>'+esc(v.Concern)+'</p>':'')+(v.Counterpoint?'<strong>Counterargument</strong><p>'+esc(v.Counterpoint)+'</p>':'')+(v.Change?'<strong>Try this</strong><p>'+esc(v.Change)+'</p>':'');
  if(!critique)return "";
  return '<details class="planner-review"><summary>' +icon("spark")+'Challenge my draft · '+esc(v.Writer)+'</summary>'+critique+(s.Live&&s.Config?.AI&&s.Interview?.Ready?btn("agentChallenge",s.Agent.Busy?"Reviewing…":"Ask Astra to challenge this version","spark","",c.ID):"")+'</details>';
 };
})();
