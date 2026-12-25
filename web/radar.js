(() => {
 "use strict";
 const add=(parent,tag,cls="",text="")=>{
  const e=document.createElement(tag);e.className=cls;e.textContent=text;parent.append(e);return e
 };
 const box=(p,c)=>add(p,"div",c);
 const row=p=>box(p,"br-row");
 const hint=(p,t)=>add(p,"p","br-hint",t);
 const stamp=ms=>ms?new Date(ms).toLocaleDateString("en-US",{day:"numeric",month:"short"}):"";
 const option=(p,v,t)=>{add(p,"option","",t).value=v};
 function button(parent,label,action,cls="btn"){
  const b=add(parent,"button",cls,label);b.type="button";
  b.onclick=async()=>{
   if(b.disabled)return;b.disabled=true;
   try{await action()}catch(e){window.toast(e.message||"Could not update this lead.")}
   finally{b.disabled=false}
  };
  return b
 }
 function modal(title){
  const dlg=document.getElementById("modal");
  dlg.replaceChildren();
  add(dlg,"h2","",title);
  const content=box(dlg,"br-modal");
  if(!dlg.open)dlg.showModal();
  add(dlg,"div","error").setAttribute("role","alert");
  const actions=box(dlg,"actions");
  button(actions,"Cancel",()=>dlg.close());box(actions,"spacer");
  return {dlg,content,actions}
 }
 function field(p,label,placeholder,max,rows=0){
  const node=add(add(p,"label","field",label),rows?"textarea":"input");
  node.placeholder=placeholder;node.maxLength=max;
  if(rows)node.rows=rows;return node
 }
 let ui,target="";
 window.openRadarOffer=id=>{target=id;window.go("radar")};
 window.renderRadar=(root,s)=>{
  const data=s.Radar||{},leads=data.Leads||[],rules=data.Categories||[],people=s.People||[];
  const scope=JSON.stringify([s.Live,s.Config?.Account,s.Config?.XAccount,s.Config?.Email]);
  if(ui?.scope!==scope)ui={scope,selection:"",filter:"active",kind:"",term:"",position:0};
  const u=ui;
  function focus(id=""){u.selection=id;u.filter="active";u.kind="";u.term="";u.position=0}
  if(target){focus(target);target=""}
  const ruleFor=kind=>rules.find(r=>r.ID===kind)||{};
  const draw=()=>{if(root.isConnected&&u===ui)window.renderRadar(root,s)};
  const request=(action,lead,params={})=>window.circle.call("radar"+action,{
   Live:s.Live,Radar:{ID:lead?.ID||"",Rev:lead?.Rev||"",...params}
  });
  async function change(key,lead,params={},notice=""){
   await request(key,lead,params);
   if(key==="Dismiss"||key==="Delete"||key==="Restore")u.selection="";
   await window.refresh(true);
   if(notice)window.toast(notice)
  }
  function newLead(){
   const {dlg,content,actions}=modal("Add a business lead");
   hint(content,"New leads appear on your watchlist.");
   const category=add(add(content,"label","field","Category"),"select");
   for(const x of rules)option(category,x.ID,x.Label);
   if(u.kind)category.value=u.kind;
   const title=field(content,"Lead","Company, project or opportunity",120);
   const text=field(content,"What did you observe?","What sparked your interest?",900,4);
   const link=field(content,"Source link (optional)","https://…",1600);
   const find=field(content,"Find a contact (optional)","Search by name",90);
   const person=add(content,"select");person.setAttribute("aria-label","Related contact");
   const choices=()=>{
    person.replaceChildren();option(person,"","No linked contact");
    const q=find.value.toLowerCase().trim();let count=0;
    for(const p of people){
     if(p.Muted||!p.Name||!p.Name.toLowerCase().includes(q))continue;
     const suffix=p.Profile||p.XProfile||p.Email;
     option(person,p.ID,p.Name+(suffix?" · "+suffix:""));
     if(++count===40)break
    }
   };
   find.oninput=choices;choices();
   button(actions,"Save to watchlist",async()=>{
    const id=await request("Add",null,{Kind:category.value,Title:title.value,Text:text.value,URL:link.value,PersonID:person.value});
    focus(id);u.filter="watch";dlg.close();await window.refresh(true)
   },"btn primary")
  }
  function note(lead){
   const {content,dlg,actions}=modal("Private research notes");
   add(content,"h3","",lead.Title);
   hint(content,"Saving a note adds this lead to your watchlist.");
   const body=field(content,"Notes","What would change your mind?",2000,8);body.value=lead.Note||"";
   button(actions,"Save note",async()=>{
    await request("Note",lead,{Text:body.value});dlg.close();await window.refresh(true)
   },"btn primary")
  }
  function contact(lead,p){
   const {content,dlg,actions}=modal("Ask "+p.Name);
   const person=people.find(c=>c.ID===p.ID);
   hint(content,"Private LinkedIn message · "+(person?.Profile||p.Name));
   const text=field(content,"Question","Draft an exploratory question",650,5);
   text.value="Hi "+p.Name+", "+ruleFor(lead.Kind).Question;
   window.offerPerspective(text,s,"question",()=>({Title:ruleFor(lead.Kind).Question,Summary:lead.Private||lead.Manual?"":lead.Title,Network:""}));
   button(actions,"Add to review",async()=>{
    const id=await request("Draft",lead,{PersonID:p.ID,Body:text.value.trim()});
    await window.refresh(true);dlg.close();window.reviewCard(id)
   },"btn primary")
  }
  const page=document.createElement("section");page.className="br-page";root.replaceChildren(page);
  const heading=box(page,"br-heading"),info=box(heading,"grow");
  add(info,"h2","","Business leads");
  hint(info,(data.Public||0)+" public observations · "+(data.Private||0)+" private observations · Last 30 days");
  button(heading,"Add lead",newLead,"btn primary");
  const preference=box(page,"br-preference");
  hint(preference,data.Personalized?"Ranked with your Ask Me answers."+(data.Excluded?" "+data.Excluded+" excluded by your criteria.":""):"Set your interests and exclusions in Ask Me to personalize the ranking.");
  button(preference,data.Personalized?"Review criteria":"Open Ask Me",()=>window.go("interview"),"link");
  const controls=box(page,"br-controls");
  const tabs=box(controls,"br-tabs");
  for(const [name,title,count] of [["active","Active",leads.length-(data.Hidden||0)],["watch","Watching",data.Watched||0],["hidden","Dismissed",data.Hidden||0]]){
   const b=button(tabs,title+" "+count,()=>{u.filter=name;u.kind="";u.selection="";u.term="";u.position=0;draw()},"br-tab");
   b.setAttribute("aria-pressed",String(name===u.filter))
  }
  const active=leads.filter(l=>u.filter==="hidden"?l.Hidden:!l.Hidden&&(u.filter!=="watch"||l.Watched));
  const choose=add(controls,"select");choose.setAttribute("aria-label","Business category");
  option(choose,"","All categories");
  for(const c of rules)option(choose,c.ID,c.Label+" · "+active.filter(l=>l.Kind===c.ID).length);
  choose.value=u.kind;choose.onchange=()=>{u.kind=choose.value;u.selection="";u.position=0;draw()};
  const grid=box(page,"br-grid"),sidebar=box(grid,"br-index");
  const search=add(sidebar,"input");search.type="search";search.placeholder="Search leads and evidence";search.setAttribute("aria-label",search.placeholder);search.value=u.term;
  const list=box(sidebar,"br-results"),detail=add(grid,"article","br-detail");
  const columns=[];
  function show(lead){
   u.selection=lead?.ID||"";
   detail.replaceChildren();
   for(const {id,b} of columns)b.setAttribute("aria-pressed",String(id===u.selection));
   if(!lead){
    add(detail,"h3","","No matching leads");
    hint(detail,u.term||u.kind?"Try another category or search term.":u.filter==="watch"?"Watch an active lead to keep it here.":u.filter==="hidden"?"Dismissed items appear here while evidence is available.":"Check recent posts and news, import conversations or save an observation of your own.");
    if(u.term||u.kind)button(detail,"Clear filters",()=>{u.kind=u.term="";draw()},"link");
    else if(u.filter==="active")button(detail,"Add a lead",newLead,"btn primary");
    else button(detail,"See active leads",()=>{focus();draw()},"link");
    return
   }
   const category=ruleFor(lead.Kind),head=box(detail,"br-heading");
   add(head,"span","br-label",category.Label);
   const actions=row(head);
   if(lead.Hidden)button(actions,"Restore",()=>change("Restore",lead,{},"Lead restored."),"link");
   else{
    button(actions,lead.Watched?"Unwatch":"Watch",()=>change("Watch",lead,{},lead.Watched?"Removed from watchlist.":"Added to watchlist."),"link");
    button(actions,"Dismiss",()=>change("Dismiss",lead,{},"Moved to Dismissed."),"link");
   }
   add(detail,"h2","br-title",lead.Title);
   if(!lead.Expired){
    const status=row(detail);
    add(status,"strong","br-confidence",lead.Confidence);
    add(status,"small","",lead.Reports+" "+(lead.Reports===1?"item":"items")+" · "+stamp(lead.At));
    const rank=add(detail,"details","br-reason");
    add(rank,"summary","","Review priority · "+lead.Score);
    hint(rank,(lead.Reasons||[]).join("  ·  "));
    add(detail,"h3","","Evidence");
    for(const item of lead.Proof||[]){
     const evidence=box(detail,"br-proof");
     const title=box(evidence,"br-heading");
     add(title,"strong","",[item.Name,item.Source].filter(Boolean).join(" · "));
     add(title,"small","",stamp(item.At));
     add(evidence,"p","",item.Text);
     const links=row(evidence);
     add(links,"small","",item.Cue);
     if(item.URL&&(s.Live||lead.Manual))button(links,"View source ↗",()=>window.circle.openExternal(item.URL),"link");
     if(item.IdeaID&&!lead.Private&&s.Ideas?.Sources?.some(x=>x.ID===item.IdeaID && x.URL===item.URL))button(links,"Find a match",()=>window.openIdeas(item.IdeaID),"link")
    }
    if(!lead.Private&&!lead.Hidden){
     const research=(s.Research?.Items||[]).find(r=>r.Area==="radar"&&r.ID===lead.ID);
     const tools=row(detail);
     button(tools,"Investigate",()=>window.investigate({Area:"radar",ID:lead.ID,Title:lead.Title,Query:lead.Query||""}),"btn primary");
     if(research)button(tools,"Research · "+(research.Status||"history"),()=>window.openResearch(research.Key),"link")
    }
    if(!lead.Hidden){
     add(detail,"h3","","People to ask");
     hint(detail,category.Question);
     if(!lead.Fit?.length)hint(detail,"No current contact with a direct source or topic match.");
     for(const person of lead.Fit||[]){
      const line=box(detail,"br-person"),bio=box(line,"grow");
      add(bio,"strong","",(person.Star?"★ ":"")+person.Name);
      hint(bio,person.Reason);
      const links=row(line);
      button(links,"Context",()=>window.openMemory(person.ID),"link");
      if(person.CanMessage)button(links,"Draft question",()=>contact(lead,person),"btn")
     }
    }
   }else hint(detail,"The source is older than 30 days, unavailable or excluded by your criteria. Your notes are still here.");
   if(lead.Note){add(detail,"h3","","Private notes");add(detail,"p","br-note",lead.Note)}
   const foot=row(detail);
   if(!lead.Hidden)button(foot,lead.Note?"Edit notes":"Add private notes",()=>note(lead),"link");
   if(lead.Manual||lead.Expired)button(foot,"Remove",()=>{if(confirm("Remove this lead and its private notes? Existing drafts and decisions stay."))return change("Delete",lead)},"link br-remove")
  }
  function results(){
   columns.length=0;list.replaceChildren();
   const query=u.term.trim().toLowerCase();
   const visible=active.filter(l=>(!u.kind||l.Kind===u.kind)&&(!query||[l.Title,l.Note,ruleFor(l.Kind).Label,...(l.Proof||[]).map(x=>x.Text+" "+x.Name)].join(" ").toLowerCase().includes(query)));
   for(const lead of visible){
    const b=add(list,"button","br-item");b.type="button";
    const top=box(b,"br-heading");
    add(top,"small","",ruleFor(lead.Kind).Label);
    if(lead.Score)add(top,"span","br-score",lead.Score);
    add(b,"strong","",lead.Title);
    add(b,"small","",[lead.Watched?"★ Watching":"",lead.Manual?"Manual":lead.Private?"Private":"Public",stamp(lead.At)].filter(Boolean).join(" · "));
    columns.push({id:lead.ID,b});
    b.onclick=()=>{show(lead);if(matchMedia("(max-width:860px)").matches)detail.scrollIntoView({block:"start"})}
   }
   if(!visible.length)hint(list,"No leads in this view.");
   const last=visible.find(l=>l.ID===u.selection);
   show(last||visible[0]);
   list.scrollTop=last?u.position:0;
  }
  list.onscroll=()=>{u.position=list.scrollTop};
  search.oninput=()=>{u.term=search.value;u.position=0;results()};
  results()
 };
})();
