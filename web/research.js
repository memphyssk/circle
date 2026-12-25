(()=>{
 "use strict";
 let target=null,selected="",draft="",seed="",scope="",workspace,submitting=false,fromCard="",expanded=null;
 const nowScope=()=>JSON.stringify([s.Live,s.Config?.Account,s.Config?.XAccount]);
 const clear=()=>{target=null;selected="";draft="";seed="";fromCard="";expanded=null};
 function reset(){
  if(scope===nowScope())return;
  scope=nowScope();clear();
 }
 window.investigate=x=>{
  reset();
  target=x;draft=x.Query||"";seed=x.URL||"";
  selected=(s.Research?.Items||[]).find(r=>r.ID===x.ID&&r.Area===x.Area)?.Key||"";
  window.go("research");
 };
 window.openResearch=(key,cardID="")=>{
  reset();clear();selected=key;fromCard=cardID;
  window.go("research");
 };
 const add=(root,tag,cls,label)=>{
  const e=document.createElement(tag);if(cls)e.className=cls;if(label)e.textContent=label;root.append(e);return e
 };
 const button=(root,text,fn,cls="btn")=>{
  const b=add(root,"button",cls,text);b.type="button";
  b.onclick=async()=>{b.disabled=true;try{await fn()}catch(e){window.toast(e.message)}finally{if(b.isConnected)b.disabled=false}};
  return b
 };
 const date=at=>new Date(at).toLocaleString("en-US",{month:"short",day:"numeric",hour:"numeric",minute:"2-digit"});
 function webPage(url){
  if(typeof url!=="string"||!/^https:\/\//i.test(url)||/[\s\\]/.test(url))return null;
  try{
   const u=new URL(url);
   return u.protocol==="https:"&&u.hostname&&!u.username&&!u.password?u:null
  }catch{return null}
 }
 const open=url=>{if(webPage(url))return window.circle.openExternal(url)};
 const kindName={person:"Person",activity:"Activity",post:"Post",reply:"Reply",long:"Long read",topic:"Topic"};
 const findings=[
  ["persona","Public profile"],["engagement","Public conversations"],["connection","Professional connections"],
  ["detail","Details"],["opinion","Perspectives"],["counterpoint","Counterpoints"],
  ["precedent","Precedents"],["consequence","Possible consequences"]
 ];
 const sourceCount=n=>n+" source"+(n===1?"":"s");
 const activities={reply:"Their reply",post:"Their post",reaction:"Post they reacted to",repost:"Post they reposted"};
 const activityDate=new Intl.DateTimeFormat("en-US",{month:"short",day:"numeric",year:"numeric"});
 function activityRows(item){
  const rows=[];
  for(const a of item.Activity||[]){
   if(!a||!Object.hasOwn(activities,a.Kind)||typeof a.Text!=="string"||!a.Text.trim())continue;
   const host=webPage(a.URL)?.host;
   const network=host==="x.com"?"X":host==="www.linkedin.com"?"LinkedIn":"";
   if(!network)continue;
   const stamp=a.Date?new Date(/^\d{4}-\d{2}-\d{2}$/.test(a.Date)?a.Date+"T12:00:00":a.Date).getTime():0;
   rows.push({item:a,network,stamp:Number.isFinite(stamp)?stamp:0,order:a.Kind==="reply"?0:a.Kind==="post"?1:2})
  }
  return rows.sort((a,b)=>a.order-b.order||b.stamp-a.stamp)
 }
 function coverage(item,rows){
  const sources=item.Sources?.length,n=rows.length;
  return [sources?sourceCount(sources):"",n?n+" activity "+(n===1?"item":"items"):""].filter(Boolean).join(" · ")
 }
 function conversationPatterns(page,item,rows){
  if(!rows.length||!Array.isArray(item.ActivityInsights))return;
  // A pattern refers to the original activity array, before the display
  // sort and URL checks. Withhold it if any supporting row is unavailable.
  const valid=new Map(rows.map(r=>[r.item,r]));
  let section;
  for(const insight of item.ActivityInsights){
   if(typeof insight?.Text!=="string"||!insight.Text.trim()||!Array.isArray(insight.Rows)||!insight.Rows.length)continue;
   const ids=[...new Set(insight.Rows)];
   if(!ids.every(n=>Number.isSafeInteger(n)&&n>0&&valid.has(item.Activity[n-1])))continue;
   if(!section){
    section=add(page,"section","rs-group rs-patterns");
    add(section,"h3","","Conversation patterns")
   }
   const line=add(section,"p","rs-finding",insight.Text);
   for(const id of ids){
    const {item:a,network,stamp}=valid.get(item.Activity[id-1]);
    line.append(" ");
    const link=button(line,network+" "+a.Kind+" ↗",()=>open(a.URL),"rs-activity-link");
    link.title=(stamp?activityDate.format(stamp)+" · ":"")+a.Text.slice(0,130);
    link.setAttribute("aria-label","Open "+network+" "+a.Kind+" · "+link.title)
   }
  }
 }
 function excerpt(root,cls,text){
  const content=add(root,"div",cls,text);
  if(text.length<=420)return;
  const preview=Array.from(text).slice(0,380).join("").trimEnd()+"…";
  content.textContent=preview;
  const more=button(root,"Show more",()=>{
   const full=more.getAttribute("aria-expanded")==="true";
   content.textContent=full?preview:text;
   more.textContent=full?"Show more":"Show less";
   more.setAttribute("aria-expanded",String(!full))
  },"link rs-extend");
  more.setAttribute("aria-expanded","false")
 }
 function renderActivity(page,item,rows){
  if(!rows.length)return;
  const group=add(page,"details","rs-activity");
  group.open=expanded?.key===item.Key?expanded.open:item.Kind==="activity"||!item.Sources?.length;
  group.ontoggle=()=>{if(group.isConnected)expanded={key:item.Key,open:group.open}};
  const replies=rows.filter(r=>r.item.Kind==="reply").length;
  add(group,"summary","","Recent public activity"+(replies?" · "+replies+(replies===1?" reply":" replies"):""));
  add(group,"p","sub","Circle uses their own words to shape replies and questions. Reactions and reposts only suggest topics.");
  for(const {item:a,network,stamp} of rows){
   const entry=add(group,"div","rs-entry");
   const head=add(entry,"div","rs-entry-head");
   add(head,"strong","",activities[a.Kind]);
   if(stamp){
    const date=add(head,"time","sub",activityDate.format(stamp));
    date.dateTime=new Date(stamp).toISOString()
   }
   const link=button(head,network+" ↗",()=>open(a.URL),"link");
   link.title=a.URL;
   link.setAttribute("aria-label","Open on "+network+" · "+activities[a.Kind]);
   if(a.Kind==="reply"&&typeof a.Parent==="string"&&a.Parent.trim()){
    const parent=add(entry,"div","rs-parent");
    add(parent,"strong","","Replying to");
    excerpt(parent,"",a.Parent)
   }
   excerpt(entry,"rs-entry-text",a.Text)
  }
 }
 function cite(row,sources,number){
  const src=sources[number-1];
  if(!Number.isInteger(number)||!src||!webPage(src.URL))return;
  const a=button(row,"["+number+"]",()=>open(src.URL),"rs-cite");
  a.title=src.Title+" · "+src.URL;
  a.setAttribute("aria-label","Open source "+number+" · "+src.Title)
 }
 function renderFindings(page,item,sources){
  let count=0;
  for(const [kind,label] of findings){
   let group;
   for(const f of item.Findings||[]){
    if(f.Kind!==kind||!f.Text)continue;
    const refs=[...new Set(f.Sources||[])].filter(n=>Number.isInteger(n)&&webPage(sources[n-1]?.URL));
    if(!refs.length)continue;
    if(!group){
     group=add(page,"section","rs-group");
     add(group,"h3","",label)
    }
    const row=add(group,"p","rs-finding",f.Text);
    for(const n of refs){row.append(" ");cite(row,sources,n)}
    count++;
   }
  }
  if(count)return;
  // Results saved by older versions carry inline source numbers.
  for(const paragraph of (item.Summary||"").split("\n").filter(Boolean)){
   const p=add(page,"p","rs-finding");
   for(const piece of paragraph.split(/(\[\d+\])/g)){
    const n=/^\[\d+\]$/.test(piece)?Number(piece.slice(1,-1)):0;
    if(n&&webPage(sources[n-1]?.URL))cite(p,sources,n);
    else p.append(document.createTextNode(piece))
   }
  }
 }
 function blocked(state){
  if(!state.Live)return "Public requests are disabled in demo.";
  if(state.Paused)return "Resume the agent to run a search.";
  if(state.Research.Paid&&!state.Research.Available)return "Select an API project in Settings or return to public indexes.";
  if(submitting||state.Research.Busy||state.Jobs.some(x=>x==="daily"||x==="agentPlan"))return "A check is in progress. Try again when it finishes.";
  return "";
 }
 async function start(Research,fromPeople=false){
  const issue=blocked(s);
  if(issue){window.toast(issue);return}
  const owner=nowScope();
  submitting=true;
  let key;
  try{key=await circle.call("researchRun",{Live:s.Live,Research})}
  finally{submitting=false}
  if(nowScope()!==owner)return;
  reset();clear();selected=key;
  if(fromPeople)window.go("research");
  await window.refresh(true)
 }
 window.researchPerson=async id=>{
  const person=s.People.find(p=>p.ID===id&&id&&!p.Muted&&(p.Profile||p.XProfile));
  if(!person){window.toast("Choose a contact with an active public profile.");return}
  if(!s.Config?.AI){window.openAccounts("openai");window.toast("Connect a writer to research people and their professional connections.");return}
  // Only the saved record ID is needed. Circle resolves the public profile.
  await start({Area:"person",ID:id},true)
 };
 window.renderResearch=(root,state)=>{
  reset();workspace=root;
  const v=state.Research,items=v.Items||[],busy=v.Busy||state.Jobs.includes("daily"),paid=v.Paid;
  const draw=()=>{if(workspace===root&&root.isConnected)window.renderResearch(root,s)};
  const pending=selected&&busy&&!items.some(x=>x.Key===selected);
  const chosen=items.find(x=>x.Key===selected)||(!target&&!pending?items[0]:null);
  const view=add(root,"section","rs-page");
  root.replaceChildren(view);
  const heading=add(view,"div","rs-heading");
  const info=add(heading,"div");
  add(info,"h2","","Research");
  add(info,"p","sub","Explore a topic, follow links across public sites or research a contact from People.");
  const method=add(heading,"span","rs-method",paid?"OpenAI web search":"Public indexes");
  method.title=paid?"Billed to your API project":"Hacker News and GDELT";
  const box=add(view,"section","rs-search");
  if(target){
   const r=add(box,"div","rs-heading");
   add(r,"strong","",target.Title);
   button(r,"Clear",()=>{clear();draw()},"link");
  }
  const form=add(box,"form","rs-controls");
  const line=add(form,"div","rs-form");
  const query=add(line,"input","");query.maxLength=140;query.value=draft;query.placeholder="Public topic, organization or event";query.setAttribute("aria-label","Public search terms");
  query.oninput=()=>{draft=query.value};
  const submit=button(line,busy?"Checking…":"Search",run,"btn primary");
  submit.type="submit";
  submit.disabled=!!blocked(state);
  const url=add(form,"input","rs-url");url.type="url";url.value=seed;url.spellcheck=false;
  url.placeholder="https://…   Optional starting page";url.setAttribute("aria-label","Starting URL");
  url.oninput=()=>{seed=url.value};
  query.onpaste=e=>{
   const value=e.clipboardData?.getData("text/plain").trim();
   if(value&&/^https?:\/\//i.test(value)){
    e.preventDefault();seed=url.value=value;url.focus()
   }
  };
  async function run(){
   let terms=query.value.trim(),link=url.value.trim();
   if(!link&&/^https?:\/\//i.test(terms)){seed=url.value=link=terms;draft=query.value=terms=""}
   if(!terms&&!link){query.focus();return}
   if(link&&!webPage(link)){url.focus();window.toast("Use a public HTTPS page without login details.");return}
   const Research={Area:target?.Area||"manual",Title:target?.Title||"",ID:target?.ID||"",Query:terms};
   if(link)Research.URL=link;
   await start(Research)
  }
  form.onsubmit=e=>e.preventDefault();
  add(box,"p","sub",!state.Live?"Fictional workspace · Public requests are disabled in demo.":paid&&!v.Available?blocked(state):paid?"Your API project pays for web searches. Use public terms and pages only.":"Enter a topic, a public HTTPS page or both. Circle can follow references across domains.");
  const settings=add(box,"details","rs-settings");
  add(settings,"summary","","Search preferences · "+(v.Daily?"Daily research on":"Manual searches only"));
  const check=(label,on)=>{
   const wrap=add(settings,"label","rs-check");const e=add(wrap,"input");e.type="checkbox";e.checked=on;add(wrap,"span","",label);return e
  };
  const auto=check("Research public stories and people’s recent activity before drafting posts and replies. Revisit watched searches and active topics daily.",v.Daily);
  const hosted=check("Use OpenAI web search. Each investigation can run multiple searches billed to your API project.",paid);
  hosted.disabled=!v.Available&&!paid;
  add(settings,"p","sub","Public indexes use Hacker News and GDELT. A connected writer uses your plan or API allowance to plan searches and compare sources. Researching people requires a writer and a public profile.");
  button(settings,"Save preferences",async()=>{if(await act("researchOptions",{Research:{Daily:auto.checked,Paid:hosted.checked}}))toast("Research preferences saved.")});
  if(v.Busy)add(view,"div","rs-running","Checking public sources. You can leave this page.").setAttribute("role","status");
  const grid=add(view,"div","rs-grid"),rail=add(grid,"div","rs-stack"),page=add(grid,"article","rs-article");
  add(rail,"div","eyebrow","Search history · "+items.length);
  if(!items.length)add(rail,"p","sub","Your cited findings will appear here.");
  for(const x of items){
   const b=button(rail,"",()=>{clear();selected=x.Key;draw()},"rs-item");
   b.setAttribute("aria-pressed",String(chosen===x));
   const kind=Object.hasOwn(kindName,x.Kind)?kindName[x.Kind]:"";
   add(b,"small","",(x.Watch?"★  ":"")+(kind?kind+" · ":"")+date(x.Attempt));add(b,"strong","",x.Title);
   add(b,"small","",(coverage(x,activityRows(x))||"No result")+(x.Status==="stale"?" · earlier result":""));
  }
  if(!chosen){
   if(pending){add(page,"h2","","Gathering evidence");return}
   add(page,"h2","",target?"Review the search terms":"Start with a question");
   add(page,"p","sub",target?"Refine the public search terms or add a starting page.":"Choose a person to see their public work and documented connections. You can also investigate an opportunity or watch a public topic.");
   const row=add(page,"div","rs-actions");button(row,"People",()=>go("people"));button(row,"Business Radar",()=>go("radar"));button(row,"Discover",()=>go("scout"));return;
  }
  const x=chosen,sources=x.Sources||[],person=x.Kind==="person"||x.Area==="person",activity=x.Kind==="activity",rows=activityRows(x);
  const background=person||activity||!!x.Profile||x.Activity?.length||(x.Findings||[]).some(f=>["persona","connection","engagement"].includes(f.Kind));
  add(page,"div","eyebrow",background?"Private research · "+(x.Provider||(activity?"Public activity":"Public sources")):x.Provider||"Research");
  add(page,"h2","",x.Title);
  add(page,"p","sub",[x.Query!==x.Title?x.Query:"",coverage(x,rows),x.At?date(x.At):""].filter(Boolean).join(" · "));
  const links=add(page,"div","rs-actions rs-nav");
  if(webPage(x.Profile))button(links,"View profile ↗",()=>open(x.Profile),"link");
  if(webPage(x.URL)&&x.URL!==x.Profile)button(links,"Starting page ↗",()=>open(x.URL),"link");
  const linked=c=>x.Key&&(c.ResearchKey===x.Key||c.TagResearchKey===x.Key);
  const card=state.Cards.find(c=>c.ID===fromCard&&linked(c))||state.Cards.find(linked);
  if(card)button(links,"Back to draft",()=>window.reviewCard(card.ID),"link");
  if(person||activity)button(links,"People",()=>go("people"),"link");
  if(x.Issue)add(page,"p","rs-warn",x.Issue+(x.At?" Showing the last successful check.":""));
  if(x.Pages||x.Queries?.length){
   const history=add(page,"details","rs-settings rs-history"),n=x.Queries?.length||0;
   add(history,"summary","","Search details · "+n+" "+(n===1?"query":"queries")+" · "+(x.Pages||0)+" page "+(x.Pages===1?"attempt":"attempts"));
   if(n){
    const terms=add(history,"ol");
    for(const q of x.Queries)add(terms,"li","",q)
   }
   add(history,"p","sub","Attempts include pages that could not be read or did not contribute evidence.");
  }
  if(sources.length||!rows.length&&!activity)renderFindings(page,x,sources);
  if(person&&!activity)conversationPatterns(page,x,rows);
  renderActivity(page,x,rows);
  if(activity&&!rows.length&&!x.Issue)add(page,"p","sub","No recent public activity is available.");
  if(sources.length)add(page,"div","eyebrow rs-source-label","Sources");
  sources.forEach((src,i)=>{
   const row=add(page,"div","rs-source");
   const u=webPage(src.URL);
   const b=u?button(row,"",()=>open(src.URL),"rs-open"):add(row,"div","rs-open");
   add(b,"strong","","["+(i+1)+"] "+src.Title+(u?" ↗":""));
   if(u){add(b,"small","",u.hostname);b.title=src.URL}
   if(src.Excerpt)add(row,"div","sub",src.Excerpt);
   if(u&&!background)button(row,"Draft from source",()=>makePost({title:src.Title,source:"Research",url:src.URL,summary:src.Excerpt||src.Title}),"link");
  });
  const row=add(page,"div","rs-actions");
  const automated=activity||["post","reply","long"].includes(x.Kind);
  if(!activity&&(x.Watch||(!person&&!automated&&!x.URL&&x.Query)))button(row,x.Watch?"Unwatch":"Watch",()=>act("researchWatch",{ID:x.Key}));
  if(person&&!activity){
   if(state.Live&&state.People.some(p=>p.ID===x.ID&&!p.Muted&&(p.Profile||p.XProfile)))button(row,"Research again",()=>window.researchPerson(x.ID)).disabled=!!blocked(state)
  }else if(!automated){
   button(row,"Search again",()=>{draft=x.Query||"";seed=x.URL||"";target={Area:x.Area,ID:x.ID,Title:x.Title};draw();root.querySelector(".rs-form input").focus()})
  }
  if(x.Area==="radar"||x.Area==="scout")button(row,"Back to lead",()=>window.openOpportunity(x));
  button(row,"Remove",async()=>{if(confirm(x.Watch?"Remove this research and its watch?":"Remove this research?"))await act("researchRemove",{ID:x.Key})},"link");
 };
})();
