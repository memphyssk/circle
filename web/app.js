"use strict";
const $=q=>document.querySelector(q), rail=$("#rail"), topbar=$("#top"), main=$("#view"), modal=$("#modal");
const esc=x=>String(x??"").replace(/[&<>"']/g,c=>({"&":"&amp;","<":"&lt;",">":"&gt;",'"':"&quot;","'":"&#39;"}[c]));
const paths={
 find:"M17.5 10a7.5 7.5 0 1 0-15 0 7.5 7.5 0 0 0 15 0M16 16l5 5",
 agent:"M12 3l2.4 6L21 12l-6.6 2.4L12 21l-2.4-6.6L3 12l6.6-3L12 3M4 4h3M5.5 2.5v3",
 interview:"M3 5h18v12H9l-5 4v-4H3V5zM9.5 9a2.5 2.5 0 0 1 5 0c0 1.3-2.5 1.5-2.5 3m0 2v.2",
 radar:"M12 3a9 9 0 1 0 9 9M12 7a5 5 0 1 0 5 5M12 12l8-8M12 11v2",
 scout:"M17 20v-1a5 5 0 0 0-5-5H8a5 5 0 0 0-5 5v1M14 7a4 4 0 1 1-8 0 4 4 0 1 1 8 0m5 0v6m-3-3h6",
 mission:"M5 21V4c5-4 8 4 15 0v10c-6 4-10-4-15 0",
 research:"M17.5 10a7.5 7.5 0 1 1-15 0 7.5 7.5 0 0 1 15 0M16 16l5 5M6 10h8M10 6v8",
 opportunities:"M12 3a9 9 0 1 0 9 9M12 8a4 4 0 1 0 4 4M12 12l9-9m0 0v5m0-5h-5",
 intel:"M3 13h4l2-8 5 15 3-10 2 3h3",
 trips:"M8 7V5a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2M3 7h18v13H3ZM7 7v13m10-13v13",
 memory:"M5 3h14v18l-7-5-7 5zM9 8h6",
 amplify:"M4 9h4l12-5v16L8 15H4zM8 15l2 6H6l-2-6M8 9v6",
 formats:"M3 3h7v7H3ZM14 3h7v7h-7ZM3 14h7v7H3ZM14 14h7v7h-7Z",
 ideas:"M9 18h6m-5 3h4M9 15c0-2-4-3-4-7A7 7 0 0 1 19 8c0 4-4 5-4 7Z",
 voice:"M9 5a3 3 0 0 1 6 0v6a3 3 0 0 1-6 0zM5 11a7 7 0 0 0 14 0M12 18v4m-3 0h6",
 strategy:"M2 6h20v15H2zM8 6V3h8v3M2 11q10 4 20 0M12 12v3",
 relations:"M7 6a3 3 0 1 1-6 0 3 3 0 1 1 6 0m14 1a3 3 0 1 1-6 0 3 3 0 1 1 6 0m-6 11a3 3 0 1 1-6 0 3 3 0 1 1 6 0M7 6l8 1M6 9l4 6m4 0 3-5",
 agenda:"M3 5h18v16H3zM3 10h18M8 3v4m8-4v4m-9 8h3m4 0h3",
 sources:"M4 4a16 16 0 0 1 16 16M4 10a10 10 0 0 1 10 10M7 18a2 2 0 1 1-4 0 2 2 0 1 1 4 0",
 today:"M5 5h14l3 10v4H2v-4z M3 14h5l2 3h4l2-3h5",
 people:"M15 20v-2a5 5 0 0 0-5-5H7a5 5 0 0 0-5 5v2 M12 7a3.5 3.5 0 1 1-7 0 3.5 3.5 0 1 1 7 0 M16 4q6 3.5 0 7m2 3q4 1 4 6",
 feed:"M3 5h18v6H3zM3 15h18M3 19h12",
 topics:"M3 19V9m6 10V4m6 15v-7m6 7V7",
 studio:"M12 5H5q-2 0-2 2v12q0 2 2 2h12q2 0 2-2v-7 M16 4l4 4M9 15l1-4L19 2l4 4-9 9-5 1Z",
 impact:"M3 3v18h18M6 15l5-6 4 3 6-8m-5 0h5v5",
 activity:"M3 11a9 9 0 1 1 2 7M3 5v6h6m3-4v5l4 2",
 log:"M3 5h18v14H3zM6.5 9l3 3-3 3M13 15h4",
 settings:"M10 3h4l.7 2.4 2.2 1.3L19 6l2 3.5-1.6 1.9v2L21 15l-2 3.4-2.1-.6-2.2 1.2-.7 2.4h-4L9.3 19l-2.2-1.2-2.1.6L3 15l1.6-1.6v-2L3 9.5 5 6l2.1.7 2.2-1.3z M15 12a3 3 0 1 1-6 0 3 3 0 1 1 6 0",
 check:"M4 13l5 5L20 6",x:"M6 6l12 12M18 6 6 18",arrow:"M9 5l7 7-7 7",up:"M6 18 18 6M6 6h12v12",plus:"M12 4v16M4 12h16",
 post:"M5 4h14a2 2 0 0 1 2 2v12a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2M3 16l5-5 4 4 3-3 6 6M17 8a1 1 0 1 1-2 0 1 1 0 1 1 2 0",
 pause:"M8 5v14M16 5v14",play:"M6 4v16l13-8z",spark:"M10 4l2.4 6.6L19 13l-6.6 2.4L10 22l-2.4-6.6L1 13l6.6-2.4L10 4zm9-3v6m-3-3h6",
 clock:"M21 12a9 9 0 1 1-18 0 9 9 0 1 1 18 0M12 7v5l3 2",star:"M12 2l3 6.4 7 1-5 5 1.2 7-6.2-3.3L5.8 21l1.2-7-5-5 7-1Z",
 globe:"M21 12a9 9 0 1 1-18 0 9 9 0 1 1 18 0M3 12h18M12 3q-8 9 0 18 8-9 0-18",copy:"M8 8h12v13H8zM15 4H4v12",
 demo:"M9 3v6l-6 10q-.6 2 2 2h14q2.6 0 2-2L15 9V3M7 3h10M6 14h12",
 refresh:"M3 11a9 9 0 0 1 16-4l2 3M21 4v6h-6M21 14a9 9 0 0 1-16 3l-2-3m0 6v-6h6",
}
const icon=n=>n?`<svg class="icon" aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="${paths[n]||paths.arrow}"/></svg>`:"";
const logo='<svg viewBox="0 0 40 40"><rect width="40" height="40" rx="12" fill="#14664e"/><path d="M29 26a11 11 0 1 1-3-15" stroke="#fefdf1" stroke-width="5" stroke-linecap="round" fill="none"/><circle cx="30" cy="16" r="4" fill="#ffb054"/></svg>';
// Stable route keys also serve native menu links and cross-workspace actions.
const tabs={today:"Today",people:"People",intel:"Intelligence",agenda:"Calendar",agent:"Agent",
 opportunities:"Opportunities",roam:"Discussions",studio:"Studio",formats:"Formats",ideas:"Ideas",amplify:"Amplify",
 relations:"Relationships",memory:"Memory",scout:"Discover",radar:"Business Radar",
 feed:"Feed",topics:"Topics",research:"Research",sources:"Sources",strategy:"Briefing",impact:"Impact",
 interview:"Ask Me",mission:"Strategy",activity:"Activity",log:"Log",settings:"Settings"};
const sections={
 today:["today","opportunities","roam","studio","formats","ideas","amplify"],
 people:["people","relations","memory","scout","radar","agenda"],
 intel:["intel","feed","topics","research","sources","strategy","impact"],
 agent:["agent","interview","mission","activity","log"]
};
const localTitles={today:"Approvals",people:"Contacts",intel:"Overview",agent:"Plan"};
const sectionOf=key=>Object.keys(sections).find(k=>sections[k].includes(key))||key;
function sectionShortcut(e){
 if(!e.metaKey||e.shiftKey||e.altKey||e.ctrlKey||!/^[1-4]$/.test(e.key))return false;
 e.preventDefault();go(Object.keys(sections)[Number(e.key)-1]);return true;
}
const routeName=key=>({network:"people",calendar:"agenda",intelligence:"intel"})[key]||key;

// Quick find is a separate dialog so typing or navigating results never acts on
// a draft. Resolve contact IDs against the latest workspace at selection time.
const quickFind=(()=>{
 const box=document.createElement("dialog");
 box.id="switcher";
 box.setAttribute("aria-label","Find tools and people");
 box.innerHTML=`<div class="quick-input">${icon("find")}<input type="text" role="combobox" aria-label="Find tools and people" autocomplete="off" aria-controls="quick-results" aria-expanded="true" aria-autocomplete="list" placeholder="Find a tool or a person…"><button type="button" aria-label="Close search"><kbd>esc</kbd></button></div>
 <div id="quick-results" role="listbox" aria-label="Results"></div>
 <div class="quick-foot"><span>↑ ↓ &nbsp; Navigate</span><span>↵ &nbsp; Open</span><span>⌘1–4 &nbsp; Main screens</span></div>`;
 document.body.append(box);
 const input=box.querySelector("input"),list=box.querySelector("#quick-results");
 const hints={
  today:"review approval queue drafts retry done",people:"people contacts connections tier 1",intel:"analysis signals",agenda:"events meetings trips",
  agent:"my agent planning goals objectives autonomy",interview:"questions writing voice profile",mission:"strategy goals",
  radar:"business leads",scout:"discover new people network growth connect invitation follow",research:"research reports",opportunities:"suggestions outreach",roam:"reddit communities subreddits replies threads discussions search conversations",
  strategy:"briefing market",ideas:"share link email",relations:"follow ups connection health",memory:"notes commitments",
  studio:"compose post write",formats:"content types polls documents video",amplify:"engagement sharing",feed:"scan posts",
  topics:"trends hot",sources:"import archive linkedin youtube substack reddit news subscriptions newsletter weekly draft",impact:"results performance engagement",
  activity:"history deliveries errors",log:"live log actions browser tool page scroll agent events failures diagnostics",settings:"preferences"
 };
 const tools=Object.keys(tabs).map(key=>({key,label:tabs[key],icon:key,
  group:localTitles[key]||((sectionOf(key)!==key)?tabs[sectionOf(key)]:""),keywords:hints[key]}));
 const setup=[
  {key:"accounts",label:"Accounts",keywords:"chrome bridge extension"},
  {key:"routine",label:"Daily routine",keywords:"schedule writing images preparation"},
  {key:"cloud",label:"Cloud",keywords:"backup restore railway diagnostics"},
  {key:"mac",label:"This Mac",keywords:"phone launch login"}
 ].map(item=>({...item,icon:"settings",group:"Settings",setting:true}));
 const accounts=[
  ["linkedin","LinkedIn"],["x","X","twitter"],["threads","Threads"],["telegram","Telegram","bot"],
  ["gmail","Gmail","google workspace"],["openai","OpenAI","astra"]
 ].map(([account,label,keywords])=>({account,label,keywords,group:"Accounts",icon:"settings"}));
 let active=0,results=[];
 function select(i){
  list.children[active]?.setAttribute("aria-selected","false");
  active=i;
  const row=list.children[active];
  if(!row){input.removeAttribute("aria-activedescendant");return}
  row.setAttribute("aria-selected","true");input.setAttribute("aria-activedescendant",row.id);
  row.scrollIntoView({block:"nearest"});
 }
 function draw(){
  const query=input.value.trim().toLowerCase(),words=query.split(/\s+/).filter(Boolean);
  const match=text=>words.every(w=>text.toLowerCase().includes(w));
  const candidates=s.Live?tools.concat(setup,query?accounts:[]):tools;
  results=candidates.filter(t=>match([t.label,t.keywords,t.group].join(" ")));
  if(query){
   const rank=t=>t.label.toLowerCase()===query?0:t.label.toLowerCase().startsWith(query)?1:2;
   results.sort((a,b)=>rank(a)-rank(b));
   // Limit DOM work even for a full LinkedIn archive.
   let shown=0;
   for(const p of s.People){
    if(!match([p.Name,p.Profile,p.Email,p.XProfile,xHandle(p.XProfile),p.Export?.Company,p.Export?.Position].join(" ")))continue;
    results.push({contact:p.ID,label:p.Name||p.Email,group:p.Export?.Company||p.Email||xHandle(p.XProfile)||"Contact",icon:"people"});
    if(++shown===12)break;
   }
  }
  list.innerHTML=results.map((r,i)=>`<div role="option" id="quick-${i}" aria-selected="false" data-index="${i}"${r.key?' data-route="'+r.key+'"':""}>
   ${icon(r.icon)}<span class="one">${esc(r.label)}</span><small class="one">${esc(r.group)}</small></div>`).join("");
  if(!results.length)list.innerHTML='<p class="quick-empty">No matching tools or contacts.</p>';
  list.scrollTop=0;select(0);
 }
 function openResult(i){
  const hit=results[i];if(!hit)return;
  box.close();
  if(hit.account){window.openAccounts(hit.account);return}
  if(hit.setting){window.openSettingsSection(hit.key);return}
  if(hit.key){go(hit.key);return}
  const person=s.People.find(p=>p.ID===hit.contact);
  if(person)contact(person);else toast("Contact no longer available.");
 }
 input.addEventListener("input",draw);
 box.addEventListener("close",()=>{
  if(!box.open){list.replaceChildren();input.value="";results=[]}
 });
 box.addEventListener("click",e=>{
  const row=e.target.closest("[data-index]");
  if(row)openResult(+row.dataset.index);
  else if(e.target.closest("button"))box.close();
 });
 box.addEventListener("keydown",e=>{
  if(e.isComposing||sectionShortcut(e)||e.target!==input)return;
  if(e.key==="Enter"){e.preventDefault();openResult(active)}
  if(["ArrowDown","ArrowUp"].includes(e.key)&&results.length){
   e.preventDefault();select((active+(e.key==="ArrowDown"?1:-1)+results.length)%results.length);
  }
 });
 return {
  open(){if(!workspaceReady||$("dialog[open]"))return;input.value="";box.showModal();draw();input.focus()},
  close(){if(box.open)box.close()}
 };
})();
const kind={post:"LinkedIn post",comment:"Comment",reply:"Reply",message:"Private message",reaction:"Reaction",invitation:"Invitation",connect:"Connect",follow:"Follow",email:"Gmail reply"};
const simpleAction=c=>c.Kind==="connect"||c.Kind==="follow";
const isX=c=>c.Network==="x";
const isThreads=c=>c.Network==="threads";
const fromX=o=>/^https:\/\/x\.com\//.test(o.Profile||o.URL);
const xHandle=url=>url?"@"+url.replace(/^https:\/\/x\.com\//,"").split("/")[0]:"";
const xStatus=o=>fromX(o)&&o.Public&&["post","notification"].includes(o.Kind)&&o.URL.startsWith(o.Profile+"/status/")&&o.Profile!==s.Config?.XAccount;
const actionName=c=>simpleAction(c)?kind[c.Kind]:c.Kind==="discussion"?c.Source+" reply":isThreads(c)?"Threads post":c.Thread?.length?'X thread':(c.Idea||c.Memory||c.Trip)&&c.Kind==="email"?"New email":isX(c)?(c.Kind==="post"?"X post":"X reply"):kind[c.Kind];
const badge=x=>x?'<span class="brandX" aria-hidden="true">X</span>':'<span class="in" aria-hidden="true">in</span>';
const channelName=network=>network==="threads"?"Threads":network==="x"?"X":"LinkedIn";
const defaultNetwork=()=>s.Config?.Account?"":s.Config?.XAccount?"x":s.Threads?.Connected?"threads":"";
const channelTabs=(action,network)=>`<div class="channels" role="group" aria-label="Destination">${(s.Threads?.Connected?["","x","threads"]:["","x"]).map(net=>
 `<button type="button" data-a="${action}" data-val="${net}" aria-pressed="${net===network}">${channelName(net)}</button>`).join("")}</div>`;
// Match the Mac writer's conservative weight for multi-code-point emoji.
// Links belong in the separate first reply and are excluded from this field.
function xWeight(value){
 let total=0;
 for(const ch of value.trim()){
  const n=ch.codePointAt(0);
  total+=n<=4351||(n>=8192&&n<=8205)||(n>=8208&&n<=8223)||(n>=8242&&n<=8247)?1:2;
 }
 return total;
}
let showRest=false,reviewScope="",showBrief=false,pendingDirection=null;
let studioNet=null,peopleFilter="",recentFilter="",pendingDraft=null;
let s={},page="today",filter="review",focusID="",search="",stars=false,reload,seq=0,toastTimer,working=false;
const btn=(a,t,i="",cls="",val="")=>`<button type="button" class="btn ${cls}" data-a="${a}" data-val="${esc(val)}">${icon(i)}${esc(t)}</button>`;
const mini=(a,t,i,val="",cls="")=>`<button type="button" class="bare ${cls}" data-a="${a}" title="${esc(t)}" aria-label="${esc(t)}" data-val="${esc(val)}">${icon(i)}</button>`;
const ext=(u,t="Open source")=>/^https:\/\//.test(u)&&(s.Live||!/^https:\/\/(?:www\.)?(?:x|linkedin)\.com\//.test(u))?`<button class="link" data-a="url" data-val="${esc(u)}">${esc(t)}${icon('up')}</button>`:"";
const initials=name=>name.trim().split(/\s+/).slice(0,2).map(p=>p[0]||"").join("").toUpperCase();
const avatar=(name,n=0)=>`<span class="avatar c${n%6}">${esc(initials(name))}</span>`;
const clock=ms=>ms?new Date(ms).toLocaleTimeString("en-US",{hour:"numeric",minute:"2-digit"}):"Now";
const when=ms=>new Date(ms).toLocaleString("en-US",{month:"short",day:"numeric",hour:"numeric",minute:"2-digit"});
const empty=(title,text,button="")=>`<div class="empty">${icon('check')}<h3>${esc(title)}</h3>${esc(text)}${button}</div>`;
const key=c=>({ID:c.ID,Rev:c.Rev});
const current=()=>s.Cards?.find(c=>c.ID===focusID);
function toast(t){
 if(modal.open&&$("#modal .error")){$("#modal .error").textContent=t;return}
 const el=$("#toast");el.textContent=t;el.hidden=false;clearTimeout(toastTimer);toastTimer=setTimeout(()=>el.hidden=true,4400);
}
const nativeStart=window.__circleNativeStart===true;
let workspaceReady=false,startAttempt=0,openingTimer=0;
function openingIssue(code){
 if(workspaceReady)return;
 clearTimeout(openingTimer);
 main.innerHTML='<section class="boot" role="alert"><div class="start-mark">'+logo+'</div><h2>Circle is waiting for your workspace</h2><p>Check for a Keychain prompt behind this window and close any other copy of Circle.</p><button class="btn primary" type="button" id="retryOpening">Try again</button><small></small></section>';
 main.querySelector("small").textContent=code;
 $("#retryOpening").onclick=()=>requestOpening(true);
}
function applyWorkspace(v,force){
  if(!v||typeof v!=="object"||typeof v.Live!=="boolean")throw new Error("The agent returned an incomplete workspace.");
  for(const k of ["Topics","Cards","Items","News","History","People","Jobs"])v[k]??=[];
  if(s.Live!==undefined&&s.Live!==v.Live){showBrief=false;quickFind.close();focusID="";search="";filter="review";stars=false;peopleFilter="";recentFilter="";studioNet=null;pendingDraft=null}
  if(!v.Live||s.Config?.Account!==v.Config?.Account||s.Config?.XAccount!==v.Config?.XAccount)
   document.getElementById("fd-alert")?.remove();
  // Move on to the next decision after approval. Keep the outstanding
  // submission in Review so its current status is always accessible.
  const prior=current(),updated=prior&&v.Cards.find(c=>c.ID===prior.ID);
  // Reading progress and analysis can update the dashboard every few
  // seconds. Keep the existing player and pending mediaRead for the same
  // review revision. A different card, account or permission redraws it.
  const keepPlayer=!force&&workspaceReady&&s.Day===v.Day&&s.Live===v.Live&&s.Paused===v.Paused&&
    ["Account","XAccount","Write","XWrite","Connected","XConnected"].every(k=>s.Config?.[k]===v.Config?.[k])&&
    ((page==="today"&&prior?.Publish?.Kind==="video"&&main.querySelector("#pubPreview")&&
      JSON.stringify(s.Cards)===JSON.stringify(v.Cards))||
     (page==="formats"&&main.querySelector(".fm-clip")&&
      JSON.stringify(s.Formats?.Items)===JSON.stringify(v.Formats?.Items)&&JSON.stringify(s.Cards)===JSON.stringify(v.Cards)));
  if(updated&&awaitingDelivery(updated)&&prior.Status==="review")focusID="";
  s=v;
  const inspection=modal.open&&modal.querySelector(".draft-check");
  if(inspection&&!matchesDraftCheck(current(),inspection.dataset.key))modal.close();
  if(pendingDirection){
    const p=pendingDirection, draft=s.Cards.find(c=>c.ID===p.ID);
    if(p.Live!==s.Live||p.Day!==s.Day||!draft||draft.Status!=="review"||draft.Rev!==p.Rev){
     if(p.Live===s.Live&&p.Day===s.Day&&draft?.Rev===p.Rev+1&&draft.Feedback===p.Feedback&&page==="today"&&!modal.open)toast("Revision ready for review");
     pendingDirection=null;
    }
  }
  if(studioNet==="threads"&&!s.Threads?.Connected)studioNet=null;
  window.perspectiveWorkspace?.(s);
  window.queuePublications?.(s);
  if(pendingDraft&&page==="today"){
   const created=s.Cards.find(c=>!pendingDraft.known.has(c.ID)&&c.Status==="review"&&c.Kind===pendingDraft.kind&&(c.Network||"")===pendingDraft.network);
   if(created){
    focusID=created.ID;pendingDraft=null;
    if($("#toast").textContent==="Preparing your draft…")$("#toast").hidden=true;
   }
   else if(!s.Jobs.length){
    pendingDraft=null;
    if($("#toast").textContent==="Preparing your draft…")toast("Draft was not created. Open Activity for the reason.");
   }
  }
  chromeUI();
  if(keepPlayer&&(page==="formats"||focusID===prior.ID))return;
  if(page!=="log"&&!force&&(modal.open||document.querySelector("#cv-recorder[open]")||page==="settings"&&main.querySelector(".cs-input:focus")||main.contains(document.activeElement)&&["INPUT","TEXTAREA"].includes(document.activeElement.tagName)))return;
  render();
  workspaceReady=true;
  clearTimeout(openingTimer);
}
// When the native window and the helper are ready, the host supplies a JSON
// string as a WebKit argument. Duplicate or late snapshots never replace edits.
function receiveWorkspace(snapshot){
 if(workspaceReady)return "ready";
 if(!window.circle)return "bridge";
 try{
  applyWorkspace(typeof snapshot==="string"?JSON.parse(snapshot):snapshot,true);
  return "ready";
 }catch(e){openingIssue("Interface W3");return "draw"}
}
window.circleStart=receiveWorkspace;
async function requestOpening(manual=false){
 if(workspaceReady)return;
 const attempt=++startAttempt;
 clearTimeout(openingTimer);
 if(manual&&$("#retryOpening"))$("#retryOpening").disabled=true;
 openingTimer=setTimeout(()=>{if(!workspaceReady&&attempt===startAttempt)openingIssue("Workspace A2")},7000);
 try{
  const snapshot=await (nativeStart?window.circle.initialWorkspace():window.circle.call("state"));
  if(workspaceReady||attempt!==startAttempt)return;
  if(snapshot==null){if(manual)openingIssue("Workspace A1");return}
  if(receiveWorkspace(snapshot)==="ready"&&nativeStart)await window.circle.confirmWorkspace();
 }catch(e){if(!workspaceReady&&attempt===startAttempt)openingIssue("Window W4")}
}
async function refresh(force=false){
 if(!workspaceReady)return;
 const n=++seq;
 try{
  const v=await window.circle.call("state");
  if(n!==seq)return;
  applyWorkspace(v,force);
 }catch(e){toast(e.message)}
}
async function act(method,p={}){
 try{await circle.call(method,{Live:!!s.Live,...p});await refresh(true);return true}
 catch(e){toast(e.message);return false}
}
window.circleHandoff=discussionHandoff;window.go=go;window.reviewCard=id=>{showBrief=false;focusID=id;pendingDraft=null;go("today",s.Cards.some(c=>c.ID===id&&verifiedDelivery(c))?"done":"review")};window.makePost=makePost;
window.refresh=refresh;window.act=act;window.toast=toast;
function go(p,stage){
 p=routeName(p);
 if(!Object.hasOwn(tabs,p))return;
 if(p==="today")filter=stage==="done"?"done":"review";
 quickFind.close();if(page!==p)$("#toast").hidden=true;if(p!=="today")pendingDraft=null;page=p;main.scrollTop=0;chromeUI();render()}
function chromeUI(){
 const n=s.Cards.filter(inReview).length;
 const connected=[s.Config?.Connected?"LinkedIn":"",s.Config?.XConnected?"X":"",s.Threads?.Connected?"Threads":""].filter(Boolean).join(" + ");
 const automatic=s.Config?.Write&&s.Scout?.Growth?.LinkedIn==="auto"||s.Config?.XWrite&&s.Scout?.Growth?.X==="auto";
 const pendingSite=s.Live&&s.Config?.Account&&!s.Config.Connected?"LinkedIn":s.Live&&s.Config?.XAccount&&!s.Config.XConnected?"X":"";
 const pending=pendingSite&&socialAccount(s.Config,pendingSite==="X"?"x":"linkedin");
 const health=s.Paused?"Agent paused":s.Jobs.length?"Working…":!s.Live?"Simulation only":
  !connected?pending?pending.mismatch?"Profile mismatch":pending.visible?"Verify in Accounts":pending.label:"Personal workspace":connected+" ready"+(pendingSite?" · "+pendingSite+" waiting":"");
 const group=sectionOf(page),children=sections[group]||[];
 const nav=(k,i)=>`<button class="nav ${k===group?"current":""}" data-a="go" data-val="${k}"${k===group?' aria-current="page"':""} title="${tabs[k]} (⌘${i==null?",":i+1})">${icon(k)}${tabs[k]}${k==="today"&&n?'<span class="count">'+n+'</span>':""}</button>`;
 rail.innerHTML=`<div class="appname">${logo}Circle</div>
 <button class="quick-link" data-a="jump" aria-keyshortcuts="Meta+k" aria-haspopup="dialog">${icon("find")}Search<kbd>⌘K</kbd></button>
 <nav class="allNav" aria-label="Main screens">${Object.keys(sections).map(nav).join("")}</nav>
 ${s.Live&&s.Jobs.length&&!s.Paused&&page!=="log"?'<button class="health log-shortcut" data-a="go" data-val="log"><span class="pin"></span>Working · View log '+icon("arrow")+'</button>':'<div class="health"><span class="pin '+(s.Paused||pendingSite?'off':'')+'"></span>'+esc(health)+'</div>'}
 <button class="nav" data-a="pause">${icon(s.Paused?'play':'pause')}${s.Paused?"Resume":"Pause"} agent</button>
 ${nav('settings')}`;
 const firstRun=page==="today"&&s.Live&&!s.Total&&!s.Cards.length&&!window.profileAvailable(s);
 const subnav=page==="today"||children.length<2||(firstRun&&!s.Roam?.Available&&!s.Roam?.Items?.length)?"":`<nav aria-label="${tabs[group]} tools" class="tool-nav">${children.map(k=>
  `<button data-a="go" data-val="${k}"${k===page?' aria-current="page"':""}>${localTitles[k]||tabs[k]}${k==="interview"&&window.profileAvailable(s)&&s.Interview.Count?' <span class="count">'+Number(s.Interview.Count)+'</span>':""}</button>`).join("")}</nav>`;
 topbar.innerHTML=`<div class="title-row"><h1>${tabs[group]}</h1><span class="date">${new Date(s.Day+"T12:00").toLocaleDateString('en-US',{weekday:'long',month:'long',day:'numeric'})}</span><div class="spacer"></div>
 ${s.Jobs.length?'<span class="busy one" title="'+esc(s.Jobs.join(' · '))+'">Working…</span>':""}
 ${s.Live? s.Paused?'<span class="mode">Paused</span>':s.Config?.Write||s.Config?.XWrite||s.Config?.CanSend||s.Threads?.Connected?'<button data-a="go" data-val="settings" class="mode live"><span class="pin"></span>'+(automatic?"Live actions":"Live approvals")+'</button>':"":'<button class="mode" data-a="go" data-val="settings">'+icon('demo')+' Demo mode</button>'}
 ${page==="today"&&!firstRun?btn("dayTools",showBrief?"Hide tools":"Brief & tools","day","flat"):""}${page==='today'&&s.Live?btn('daily','Run brief','refresh'):''}${page==='people'?btn('person','Add person','plus','primary'):page==='studio'||page==='today'?btn('new','New post','plus','primary'):''}</div>${subnav}`;
}
function render(){
 if(page==="log")return window.renderLog(main,s);
 window.stopLog?.();
 const oldY=main.scrollTop;
 if(page==="today")today()
 else{main.innerHTML='<div class="panel" id="panel"></div>';let root=$("#panel");const view={feed:window.renderFeed,agent:window.renderAgent,interview:window.renderInterview,mission:window.renderMission,radar:window.renderRadar,scout:window.renderScout,research:window.renderResearch,opportunities:window.renderHub,roam:window.renderRoam,memory:window.renderMemory,formats:window.renderFormats,intel:window.renderIntel,amplify:window.renderAmplify,ideas:window.renderIdeas,settings:window.renderSettings,strategy:window.renderStrategy,relations:window.renderRelations,sources:window.renderSources,agenda:window.renderAgenda}[page];if(view)view(root,s);else root.innerHTML=({topics,people,studio,impact:()=>window.impactView(s),activity})[page]()}
 main.scrollTop=oldY;
}
window.openAccounts=key=>{
 window.showAccountSettings();
 go("settings");
 const selector={linkedin:'[data-site="linkedin"]',x:'[data-site="x"]',openai:'.cs-panel.astra',astra:'.cs-panel.astra',telegram:"#telegram-review",threads:"#threads-settings",gmail:"#gmail-settings"}[key];
 if(selector)main.querySelector(selector)?.scrollIntoView({block:"center"});
};
window.profileAvailable=state=>{
 const d=state.Interview;
 return !!d&&(!state.Live?d.Ready:d.DeepAt>0&&!!d.Reading?.Summary);
};
// One status and one next step for Today, My agent and Studio. Browser
// commands are started by the Mac scheduler, never by redrawing this view.
window.profileSetup=state=>{
 const c=state.Config||{}, d=state.Interview||{};
 const li=socialAccount(c,"linkedin"), x=socialAccount(c,"x");
 const account=d.Network==="x"?x:li.saved||li.active||d.Network==="linkedin"&&li.visible?li:x.saved||x.active?x:
  li.visible?li:x.visible?x:li;
 const {key,name,saved,visible,active,status}=account;
 const progress=(title,text,label="View progress")=>({title,text,label,action:"go",target:"interview",icon:"interview"});
 const setup=(title,text,label,target=key)=>({title,text,label,action:"accounts",target,icon:"settings"});
 if(state.Paused)return {title:"Your agent is paused",text:"Resume to let Circle continue reading your accounts and building your profile.",label:"Resume agent",action:"pause",icon:"play"};
 if(d.Stage==="analyzing")return progress("Building your writing profile",d.Detail||"OpenAI is reviewing your experience, recurring topics and writing style.");
 if(d.Stage==="readingProfile"||d.Stage==="readingPosts"){
  const title=d.Stage==="readingProfile"?"Reading your "+name+" profile":"Reading your "+name+" posts";
  return progress(title,d.Detail||"Circle is reading in its own Chrome window. You can keep browsing.");
 }
 const evidence=key==="x"?d.XReady:d.HasProfile||d.HasPosts;
 if(d.Stage==="needsAI"||(evidence&&!d.Writer&&!c.AI&&!["error","partial"].includes(d.Stage))){
  const blocked=!!state.Astra?.Blocked;
  return setup(blocked?"Check your OpenAI sign-in":"Build your profile with OpenAI",
   blocked?state.Astra.Blocked:"Sign in to OpenAI once. Circle will use your account history to learn your voice and interests automatically.",
   blocked?"Review OpenAI":"Connect OpenAI","openai");
 }
 if(d.Stage==="error"||d.Stage==="partial"){
  return progress(d.Stage==="partial"?"Part of your history is ready":"The profile check needs attention",
   d.Detail||d.Coverage||"See what Circle could read and retry the missing step in Ask Me.","Review progress");
 }
 if(active||evidence||d.Ready)return progress("Preparing your writing profile",
  d.Detail||"Circle will read your "+name+" history automatically and use your own posts to learn how you write.");
 if(status==="Profile mismatch")return setup("Check the "+name+" account",
  "Chrome is signed in to a different account. Circle will wait until the paired account is active.","Review "+name);
 if(visible)return setup("Confirm your "+name+" profile",
  "Circle can see your signed-in profile. Confirm it in Accounts to start the automatic read.","Review "+name);
 if(saved||c.Bridge)return setup(name+" · "+account.label,
  (saved?"Your pairing is saved. ":"")+(account.hint||"Circle checks your profile automatically in its own Chrome window."),name+" settings");
 return setup("Let’s learn how you write",
  "Pair LinkedIn or X in Chrome. Circle will read your available history and build a writing profile with OpenAI.","Set up LinkedIn or X","");
};
function setupButton(next){
 return btn(next.action,next.label,next.icon,"primary",next.target||"");
}
function startPage(){
 const next=window.profileSetup(s), c=s.Config||{};
 const accounts=["linkedin","x"].map(key=>socialAccount(c,key));
 const connected=c.Bridge||accounts.some(a=>a.saved||a.visible||a.active);
 const info=accounts.map(a=>`<button data-a="accounts" data-val="${a.key}" type="button" class="profile-status${a.active?" active":""}">${a.key==="x"?'<span class="brandX">X</span>':badge(false)+'<span>LinkedIn</span>'}${esc(a.status)}</button>`).join("");
 return `<section class="start"><div class="start-head">
 ${connected?`<div class="profile-sites">${info}</div>`:`<div class="start-mark">${logo}</div>`}
 <div role="status"><h2>${esc(next.title)}</h2><p>${esc(next.text)}</p></div>
 <div class="actions">${setupButton(next)}${next.target==="interview"?btn("go","View activity","activity","","activity"):btn("go","View profile progress","interview","","interview")}</div></div>
 <div class="steps">${[["interview","Learn your voice","Circle reads your profile and original posts to understand your experience and style."],["topics","Discover topics","See which stories are gaining attention and who is discussing them."],["check","Review before sending","Review the account, post, image and follow-up link together."]].map(([symbol,title,note])=>`<div>${icon(symbol)}<div><strong>${title}</strong><p class="sub">${note}</p></div></div>`).join("")}</div>
 ${connected?"":btn("tryDemo","Explore fictional examples","demo","flat")}</section>`;
}
// Issues are already part of Review. Only surface unrelated setup alerts.
const setupAlerts=()=>s.Attention?.filter(a=>a.Target!=="today"&&a.ID!=="delivery")||[];
function briefSummary(cards){
 const groups={post:0,comment:0,reply:0,message:0,invitation:0,follow:0,other:0};
 for(const c of cards)if(c.Status==="review"){
  const group=c.Kind==="discussion"?"reply":c.Kind==="email"?"message":c.Kind==="connect"?"invitation":Object.hasOwn(groups,c.Kind)?c.Kind:"other";
  groups[group]++;
 }
 const terms={post:["post","posts"],comment:["comment","comments"],reply:["reply","replies"],message:["message","messages"],invitation:["invitation","invitations"],follow:["follow","follows"],other:["other action","other actions"]};
 const parts=Object.keys(groups).filter(k=>groups[k]).map(k=>groups[k]+" "+terms[k][groups[k]===1?0:1]);
 const issues=cards.filter(deliveryProblem).length,waiting=cards.filter(awaitingDelivery).length,manual=cards.filter(c=>c.Status==="handoff").length;
 if(issues)parts.unshift(issues+" incomplete");
 if(waiting)parts.push(waiting+" in progress");
 if(manual)parts.push(manual+" ready to copy");
 return parts.join(" · ")||"No pending approvals";
}
function todayBrief(){
 if(s.Cards.length && !showBrief)return;
 const alerts=setupAlerts();
 if(!s.Cards.length&&alerts.length){
  const alert=document.createElement("button");
  alert.className="review-alert";alert.dataset.a="attention";alert.textContent=alerts[0].Text+" ↗";
  main.prepend(alert);
 }
 const strategy=document.createElement("div"),overnight=document.createElement("div");
 strategy.className="daily-strategy";overnight.className="daily-overnight";
 const discussions=document.createElement("div");discussions.className="daily-discussions";
 if(showBrief){
   const tools=document.createElement("div");
   tools.className="day-tools";
   tools.innerHTML=sections.today.slice(1).map(k=>btn("go",tabs[k],k,"flat",k)).join("");
   main.prepend(tools,strategy,discussions,overnight);
 }else main.prepend(strategy,discussions,overnight);
 window.renderRoamToday?.(discussions,s);
 window.renderDailyStrategy?.(strategy,s);
 window.renderOvernight?.(overnight,s);
}
function today(){
 syncSelection();
 const all=s.Cards,review=all.filter(inReview),done=all.filter(verifiedDelivery);
 const scope=String(s.Live)+s.Day;
 if(scope!==reviewScope){showRest=false;showBrief=false;reviewScope=scope;filter="review"}
 const ordered=new Map((s.Review?.Order||[]).map((id,i)=>[id,i]));
 const priority=c=>deliveryProblem(c)?-1:c.Status==="review"?ordered.get(c.ID)??999:c.Status==="handoff"?1000:1001;
 let items=filter==="review"?review.sort((a,b)=>priority(a)-priority(b)):done;
 const left=filter==="review"?Math.max(0,items.length-3):0;
 if(left&&!showRest){
   if(items.slice(3).some(c=>c.ID===focusID))showRest=true;
   else items=items.slice(0,3);
 }
 if(s.Live&&!s.Total&&!all.length&&!showBrief){if(window.profileAvailable(s)&&window.renderAgent&&s.Agent){main.innerHTML='<div class="panel" id="panel"></div>';todayBrief();window.renderAgent($("#panel"),s,true)}else{main.innerHTML=startPage();if(s.Attention?.length||s.Roam?.Items?.length||s.Overnight?.Stories?.length||s.Overnight?.Edition?.Body)todayBrief()}return}
 const c=items.find(c=>c.ID===focusID)||items[0],prev=focusID;
 focusID=c?.ID||"";
 const sy=$(".items")?.scrollTop||0,dy=$(".paper")?.scrollTop||0;
 const row=v=>{
 const name=v.Name||"Contact",post=v.Kind==="post",sel=v.ID===focusID,x=isX(v);
 const priorDay=v.Day&&v.Day!==s.Day?" · "+new Date(v.Day+"T12:00").toLocaleDateString("en-US",{month:"short",day:"numeric"}):"";
 const minor=v.Status!=="review"?deliveryStatus(v)+priorDay:v.Kind==="discussion"?v.Name+" · Finish on site":
  v.Scout?.Growth?(x?xHandle(v.Profile):"LinkedIn")+(v.Scout.Topic?" · "+v.Scout.Topic:""):
  isThreads(v)?"Text · "+v.Name:post?(v.GiphyID?"GIPHY":v.GiphyQuery?"Matching GIPHY…":v.Manual?"Preparing media":v.Publish?publicationName(v.Publish.Kind):v.Thread?.length?(v.Thread.length+1)+" posts + image":"Image")+(v.Comment?(x?" + link reply":" + link comment"):""):(x?xHandle(v.Profile):v.Source||"LinkedIn")+" · "+name;
 return `<button data-a="select" data-val="${v.ID}" aria-current="${sel}" class="item ${v.Kind} ${deliveryProblem(v)?"delivery-problem":""} ${x?"x-network":""} ${sel?"active":""}">
 ${post?'<span class="avatar">'+(x?badge(true):icon('post'))+'</span>':avatar(name,Math.max(0,s.People.findIndex(p=>p.Name===name))+1)}
 <div><div class="meta flex">${esc(actionName(v))}${v.Scout?.Automatic?" · Automatic":""}${x&&v.Account?" · "+esc(xHandle(v.Account)):""}${v.Rev>1?" · v"+v.Rev:""}</div>
 <strong>${esc(v.Title)}</strong><span class="minor">${esc(minor)}</span></div>${picked.has(v.ID)?icon("check"):sel?icon('arrow'):""}</button>`
 };
 const label=filter==="review"?review.filter(c=>!awaitingDelivery(c)).length:0;
 const duration=Math.max(1,Math.ceil(label/4))+" min";
 const budget=s.Review?.Plan?.Minutes||5;
 const summary=label?'<button data-a="routineView" class="review-budget" title="Review budget · '+budget+' minutes">'+icon("clock")+duration+'</button>':"";
 const more=left?'<button class="more-queue" data-a="remaining">'+(showRest?'Show top three':'Show '+left+' more')+'</button>':"";
 const alerts=filter==="review"?setupAlerts():[],alert=alerts[0];
 const stage=(name,title,n)=>`<button class="${filter===name?"selected":""}" aria-pressed="${filter===name}" data-a="filter" data-val="${name}">${title} (${n})</button>`;
 const doneView=filter==="done";
 const placeholder=doneView?empty("No verified deliveries yet","Confirmed actions will appear here."):empty("You’re all caught up","New drafts and unfinished deliveries will appear here.",done.length?btn("filter","View verified deliveries","check","","done"):"");
 const growth=s.Scout?.Growth;
 const growthCount=growth&&(growth.LinkedInToday||growth.XToday||s.Config?.Account||s.Config?.XAccount)?
  `<button class="growth-count" data-a="go" data-val="scout" title="View separate daily limits in Discover">LinkedIn invites ${growth.LinkedInToday||0}/${growth.LinkedInLimit} · X follows ${growth.XToday||0}/${growth.XLimit}</button>`:"";
 main.innerHTML=`<div class="review"><section class="queue"><div class="qhead"><div class="row"><h3>Daily review</h3>${summary}</div><div class="row review-count"><span class="small">${s.Total} of 20 ${growthCount?"regular ":""}cards</span>${left&&!showRest?'<span class="top-three">Top three</span>':""}</div>
 ${growthCount}
 <div class="small brief-summary">${doneView?"Verified deliveries today":briefSummary(review)}</div>
 <div class="filter">${stage("review","Review",review.length)}${stage("done","Done",done.length)}</div>${doneView?"":batchHeader()}</div>
 ${alert?`<button class="review-alert" data-a="attention">${esc(alert.Text)}${alerts.length>1?" (+"+(alerts.length-1)+")":""} ↗</button>`:""}<div class="items">${items.map(row).join("")+more}</div></section>
 <section class="focus">${c?detail(c):placeholder}</section></div>`;
 todayBrief();
 for(const [action,hint] of Object.entries({approve:"Approve (⌘↵)",deny:"Deny (⌘⌫)",edit:"Adjust (E)"})){
  const button=main.querySelector('.foot [data-a="'+action+'"]');if(button)button.title=hint;
 }
 $(".items").scrollTop=sy;if(c){if(prev===focusID)$(".paper").scrollTop=dy;$(".item.active")?.scrollIntoView({block:"nearest"});
 window.reviewGiphy?.(document.getElementById("giphyReview"),c,s);
 if(c.Publish)loadPublication(c);else if(c.Kind==="post"&&!c.Manual&&!isThreads(c)&&!(c.GiphyQuery&&!c.GiphyID))circle.call("image",{...key(c),Live:s.Live}).then(src=>{let img=$("#hero");if(img&&img.dataset.id===c.ID)img.src=src}).catch(e=>toast(e.message))}
}
function cardFooter(c,manual){
 if(s.Revising===c.ID)return '<span class="revising" role="status">'+icon("spark")+' Revising your draft…</span>';
 if(deliveryProblem(c))return deliveryFooter(c);
 if(c.Status==="approved")return btn("cancel","Cancel approval");
 if(awaitingDelivery(c))return btn("go","View log","log","","log");
 if(c.Kind==="discussion")return discussionFooter(c);
 if(c.Status!=="review")return btn("go","View activity","activity","","activity");
 if(s.Live&&s.GiphyOnly&&c.Kind==="post"&&!isThreads(c)&&!c.GiphyID&&(c.GiphyQuery||!c.FormatID))return btn("deny","Deny","x")+btn("edit","Adjust","studio")+'<div class="spacer"></div><small role="status">'+esc(giphyStatus(s,c.ID))+'</small>';
 if(c.FormatID)return formatFooter(c);
 const note=!s.Live?"Demo · Nothing will be sent":manual?"Manual action":c.At?"Scheduled for "+clock(c.At):
  c.Kind==="follow"?"Follows on X now":c.Kind==="connect"?"Invites without a note":
  isThreads(c)?"Posts on Threads now":isX(c)?(c.Kind==="post"?"Posts on X now":"Replies on X now"):c.Kind==="reaction"?"Applies on approval":"Sends on approval";
 return btn("deny","Deny","x")+(simpleAction(c)?"":btn("edit","Adjust","studio"))+(manual?"":pickButton(c))+
  '<div class="spacer"></div><small>'+esc(note)+'</small>'+(c.GiphyID&&c.Publish?btn("approve","Approve","check","primary").replace("<button ","<button disabled "):btn(manual?"manual":"approve",manual?"Close card":"Approve","check","primary"));
}
function detail(c){
 const discussion=c.Kind==="discussion",post=c.Kind==="post",email=c.Kind==="email",x=isX(c),threads=isThreads(c),manual=c.Manual||s.Live&&!Object.hasOwn(kind,c.Kind);
 const canEdit=c.Status==="review",issue=deliveryProblem(c),resume=issue&&followupOnly(c),who=(threads?c.Name:x?xHandle(c.Account):c.Account)||(!s.Live?"Demo profile":"Pair "+channelName(c.Network)+" before approving");
 const audience=c.Kind==="connect"?"Without a note":c.Kind==="follow"?"On X":c.Kind==="invitation"?"With a note":discussion?"Public · "+esc(c.Name):x||threads?"Account default":post?icon("globe")+" Public":["comment","reply","reaction"].includes(c.Kind)?"On LinkedIn":email?esc(c.Name):"One to one";
 const timing=issue?"":discussion?"Finish on site":canEdit?c.At?clock(c.At):"On approval":deliveryStatus(c);
 const comment=c.Comment.split(/(https:\/\/[^\s]+)/).map(part=>part.startsWith("https://")?ext(part,part)||esc(part):esc(part)).join("");
 const candidate=(s.Suggestions?.[c.ID]||[]).find(o=>o.Profile===c.MentionURL);
 const profile=c.MentionURL?`<div class="hint">Mentioning ${esc(c.MentionName)} ${ext(c.MentionURL,"View profile")}<div class="sub">${esc(candidate?.Reason||"")}</div></div>`:"";
 const img=post&&!threads&&!(c.GiphyQuery&&!c.GiphyID)?`<img id="hero" class="hero" data-id="${c.ID}" data-a="zoom" alt="${esc(c.Alt)}"/>`:"";
 return `<div class="paper"><div class="paperIn">
 <div class="row card-crumbs"><div class="crumb">${discussion?icon("globe"):email?icon("people"):threads?icon("post"):badge(x)}${esc(actionName(c))} <span class="divide">/</span> ${audience}
 ${c.Scout?.Automatic?" · Automatic":""}${c.Rev>1?" · Revision "+c.Rev:""}</div><div class="crumb">${timing?icon(verifiedDelivery(c)?"check":"clock")+esc(timing):""} ${simpleAction(c)?"":mini("copy","Copy text","copy")}</div></div>
 <h2>${esc(c.Title)}</h2>
 ${issue?deliveryNotice(c):""}
 ${hasDraftCheck(c)?btn("inspectDraft","Inspect draft","find","flat",c.ID+"."+c.Rev):""}
 ${c.Reason?`<div class="why">${icon("spark")}<span>${esc(c.Reason)}</span></div>`:""}
 ${c.ResearchKey&&s.Research?.Items?.some(x=>x.Key===c.ResearchKey)?btn("draftResearch","View research","research","flat",c.ResearchKey):""}
 ${post&&!x&&!threads&&c.MentionURL&&c.TagResearchKey&&s.Research?.Items?.some(r=>r.Key===c.TagResearchKey)?btn("draftResearch","Tag research","people","flat",c.TagResearchKey):""}
 ${c.Idea?`<div class="hint"><strong>${esc(c.Idea.Scenario)}</strong>For ${esc(c.Idea.Name)} · ${ext(c.Idea.URL,"View "+c.Idea.Channel+" source")}${email?"<p>Subject · "+esc(c.Title)+"</p>":""}</div>`:""}
 ${c.Scout?.Growth?growthTarget(c):!post?`<div class="hint"><strong>${esc(c.Name)}${x?" · "+esc(xHandle(c.Profile)):""}</strong>${esc(c.Target)}${c.Profile&&c.Profile!==c.Target?`<div>${ext(c.Profile,x?"View X profile":"View profile")}</div>`:""}</div>`:""}
 ${discussion?"":s.Live||x?`<div class="small wrapText ${x?"x-from":""}">${!s.Live?"Demo · ":""}From ${esc(who)}${c.Manual?" · Preparing media":manual?" · Complete manually":""}${x&&!simpleAction(c)?" · "+xWeight(c.Body)+" / 280":threads?" · "+window.threadsWeight(c.Body)+" / 500":""}</div>`:""}
 ${resume?'<details class="facts published-piece"><summary>Published original</summary>':""}
 ${simpleAction(c)?"":`<div class="postbody ${!post?"short":""}">${esc(c.Body)}</div>`}
 ${referralNotice(c,canEdit&&s.Revising!==c.ID)}
 ${c.PreviousBody&&(c.PreviousBody!==c.Body||c.PreviousComment!==c.Comment)?`<details class="facts"><summary>Compare with previous version</summary><div class="hint">${esc(c.PreviousBody)}${c.PreviousComment?"<br><br>"+esc(c.PreviousComment):""}</div></details>`:""}
 ${profile}${discussion?"":c.Publish||c.Manual?publicationSummary(c):img}
 ${canEdit&&post&&!threads&&!c.FormatID&&s.GiphyOnly&&s.Live?`<details class="facts"><summary>${c.GiphyID?"Change GIPHY meme":"Search GIPHY yourself (optional)"}</summary><div id="giphyReview"></div></details>`:""}${resume?"</details>":""}${threadPreview(c)}
 ${post&&c.Comment?`<div class="authorlink wrapText"><strong>${x?(c.Thread?.length?"Source reply after the thread":"Your first reply on X"):"Your first comment"}</strong>${comment}${c.Status==="confirmed"?ext(c.SourceReceipt||c.ThreadReceipts?.[c.Thread?.length||0],x?"View source reply":"View source comment"):""}</div>`:""}
 ${canEdit&&post&&window.reviewCritique?window.reviewCritique(c):""}
 ${canEdit&&post&&!threads&&!c.FormatID&&!c.Amplify?'<details class="facts"><summary>More draft tools</summary>'+postTools(c)+'</details>':""}
 ${c.Feedback?`<div class="hint"><strong>Your adjustment</strong>${esc(c.Feedback)}</div>`:""}
 ${post&&(!threads||c.Target||c.URL)?`<details class="facts"><summary>${threads?"Background · stays in review":c.Publish||c.Manual?"Source details":"Source &amp; image description"}</summary>${c.Publish||c.Manual?"":esc(c.Alt)}<p>${esc(c.Target)}</p>${ext(c.URL,c.Source||"Open source")}</details>`:c.Scout?.Growth?"":ext(c.URL,c.Kind==="comment"?"Open original post":"Open source")}
 ${!issue&&!canEdit&&(c.Result||c.Permalink)?`<div class="hint">${esc(c.Result)}${ext(c.Permalink,"Open result")}</div>`:""}</div></div>
 <div class="foot" data-card="${esc(c.ID)}" data-revision="${c.Rev}" data-status="${esc(c.Status)}">${cardFooter(c,manual)}</div>`
}

const section=(title,desc)=>`<div class="sectionHead"><h2>${esc(title)}</h2><p class="sub">${esc(desc)}</p></div>`;
let peopleLimit=100;
const connectionTypes={"":"All accounts",archive:"LinkedIn export",x:"All X profiles",following:"Following on X",followers:"X followers",mutual:"Mutual on X"};
function matchContact(p){
 switch(peopleFilter){
  case "archive":return !!p.Export;
  case "x":return !!p.XProfile;
  case "following":return !!p.Following;
  case "followers":return !!p.Follower;
  case "mutual":return p.Following&&p.Follower;
  default:return true;
 }
}
function people(){
 return section("Your network","Star a person for daily Tier 1 checks on LinkedIn and X."+(s.Live&&!s.Config?.AI?" Connect a writer to research people and their professional connections.":""))+
 `<div class="row people-tools"><input id="search" class="search" placeholder="Name, company, role, email or @handle" aria-label="Search people" value="${esc(search)}">
 <select aria-label="Filter connections" id="people-filter">${Object.entries(connectionTypes).map(([v,label])=>`<option value="${v}" ${peopleFilter===v?"selected":""}>${label}</option>`).join("")}</select>
 ${btn("tier","Tier 1 · "+s.People.filter(p=>p.Star).length,"star",stars?"activeToggle":"")}</div>
 ${peopleFilter==="archive"?`<div class="row import-note"><small>${s.ArchiveInfo?.Count||0} saved from LinkedIn exports</small>${btn("go","Open Sources","sources","","sources")}</div>`:peopleFilter?`<div class="row import-note"><small>X relationships reflect the lists Circle could read. Coverage may be partial.</small>
 ${s.Live&&s.Config?.XAccount?`<div class="flex wrap">${btn("readX","Import following","refresh","","following")}${btn("readX","Import followers","refresh","","followers")}</div>`:""}</div>`:""}
 ${window.contactMatches?.(s)||""}
 <div class="group" id="results">${peopleList()}</div>`
}
function peopleList(){
 const profiles=new Set(s.Items.filter(xStatus).map(o=>o.Profile));
 const results=s.People.filter(p=>(!stars||p.Star)&&matchContact(p)&&[p.Name,p.Profile,p.Email,p.XProfile,xHandle(p.XProfile),p.Export?.Company,p.Export?.Position].join(" ").toLowerCase().includes(search.toLowerCase())).sort((a,b)=>Number(b.Star)-Number(a.Star)||a.Name.localeCompare(b.Name));
 return results.slice(0,peopleLimit).map((p,n)=>{
 const direction=p.Following&&p.Follower?"Mutual":p.Following?"Following":p.Follower?"Follows you":"";
 const xLine=p.XProfile?`<span class="x-contact">${badge(true)}${esc(xHandle(p.XProfile))}${direction?" · "+direction:""}</span>`:"";
 return `<div class="line flex person">
 ${avatar(p.Name,n)}<button class="grow" data-a="person" data-val="${p.ID}"><h3 class="one">${esc(p.Name)}</h3>${xLine}${p.Export?`<span class="one exportLine">${esc([p.Export.Position,p.Export.Company].filter(Boolean).join(" · ")||"LinkedIn export")}</span>`:""}<span class="one muted">${esc(p.Note||p.Email||p.Profile)}</span></button>
 ${p.Muted?'<span class="tag subdued">Muted</span>':p.Star?'<span class="tag">Tier 1</span>':""}
 <div class="person-actions">
 ${s.Live&&!p.Muted&&(p.Profile||p.XProfile)?btn("researchPerson","Research person","research","",p.ID):""}
 ${p.Profile&&!p.Muted?btn("outreach","Reach out","people","",p.ID):""}
 ${profiles.has(p.XProfile)?btn("xPosts","X posts","","",p.XProfile):""}
 ${s.Live&&p.Star&&!p.Muted&&p.Profile?btn("profile",p.Checked?"Recheck LinkedIn":"Check LinkedIn","","",p.Profile):""}
 ${s.Live&&p.Star&&!p.Muted&&p.XProfile?btn("xProfile",p.XChecked?"Recheck X":"Check X","","",p.XProfile):""}
 ${s.Live&&p.Star&&!p.Profile&&!p.XProfile?'<small>Profile needed</small>':''}</div>
 ${mini("openMemory","Relationship memory","memory",p.ID)}
 ${mini("star",p.Star?"Remove star":"Add star","star",p.ID,p.Star?"on":"")}
 </div>`}).join("")+(results.length>peopleLimit?`<div class="line row"><small>${peopleLimit} of ${results.length} people</small>${btn("morePeople","Show more")}</div>`:"")||empty("No matches","Add a contact or check the selected filters.")
}
function evidence(o){
 const x=fromX(o);
 const muted=s.People.some(p=>p.Muted&&(x?p.XProfile===o.Profile:p.Profile===o.Profile)&&!!o.Profile);
 const linked=o.Kind==="post"&&o.URL.includes("/feed/update/")?btn("suggest","Draft a comment","studio","",o.ID)+(o.Profile?btn("reaction","React","spark","",o.ID):""):
 o.Kind==="comment"&&o.Profile&&o.Profile!==s.Config?.Account&&s.Items.some(p=>p.Kind==="own"&&p.Profile===s.Config?.Account&&o.URL.startsWith(p.URL+"?"))?btn("reply","Reply","studio","",o.ID):"";
 const action=muted?"":x?(xStatus(o)?btn("suggestX","Draft X reply","studio","",o.ID):""):linked;
 return `<div class="quote ${x?"x-evidence":""}"><div class="row"><strong class="flex">${badge(x)}${esc(o.Author)}${x?" · "+esc(xHandle(o.Profile)):""}</strong><small>${o.Date?esc(new Date(o.Date).toLocaleDateString()):"Undated"}</small></div>${esc(o.Text)}
 <div class="actions">${ext(o.URL,"View original")}${action}${!muted&&s.Ideas?.Sources?.some(v=>v.ID===o.ID)?btn("shareIdea","Find a match","ideas","",o.ID):""}</div></div>`
}
function comparison(t) {
 if(!t.PreviousAuthors)return "Active in the last 24 hours · Building a baseline";
 const delta=t.Now-t.Before;
 return `Growing · ${t.Before} of ${t.PreviousAuthors} authors previously → ${t.Now} of ${t.CurrentAuthors} in 24h (+${delta})`;
}
function topics(){
 const recent=s.Items.filter(o=>!["following","follower"].includes(o.Kind)&&(!recentFilter||(recentFilter==="x")===fromX(o))).slice(-40).reverse();
 return section("Who’s talking about what?","Specific stories discussed by at least two people in the last 24 hours. Growth means more people and a larger share of observed authors than in the previous 24 hours.")+
 `<div class="group">${s.Topics.map(t=>`<details class="line"><summary class="row"><div><h3>${esc(t.Name)}</h3><div class="sub">${comparison(t)}</div></div><div class="flex"><span class="tag">${t.Now} ${t.Now===1?'person':'people'}</span>${icon('arrow')}</div></summary>
 ${[...(t.Evidence||[]),...(t.Undated||[])].slice(0,20).map(evidence).join("")}${btn("angle","Explore in Studio","studio","",t.Name)}</details>`).join("")||empty("No rising stories yet","Recent posts are still available below.")}</div>
 <div class="row recent-tools"><h3>Recent observations</h3>
 <select aria-label="Filter recent observations" id="recent-filter">${[["","All accounts"],["li","LinkedIn"],["x","X"]].map(([k,n])=>`<option value="${k}" ${k===recentFilter?"selected":""}>${n}</option>`).join("")}</select>
 ${s.Live&&s.Config?.Account?btn("read","Check LinkedIn","refresh","","feed"):""}${s.Live&&s.Config?.XAccount?btn("readX","Check X","refresh","","feed"):""}</div>
 <div class="group">${recent.map(evidence).join("")||empty("No observations yet","Collected activity from LinkedIn and X will appear here.")}</div>`
}
function writingProfile(x){
 const site=x?"X":"LinkedIn", key=x?"x":"linkedin", d=s.Interview||{};
 if(!s.Live){
  const voice=x?s.XVoice:s.Voice;
  return `<div class="group"><div class="line row samples-row"><div><h3>${site} writing samples</h3><div class="sub">Fictional examples for the demo workspace</div></div>${btn("samples","Edit samples","studio","",x?"x":"")}</div></div>${window.voiceView({Voice:voice})}`;
 }
 const account=socialAccount(s.Config||{},key), n=Number(x?d.XPostCount:d.PostCount)||0;
 const source=account.saved||account.active||n>0;
 // Each destination has its own profile. The main view prioritizes LinkedIn,
 // but it can carry a separate X reading even while LinkedIn is being read.
 const current=(d.Network||"linkedin")===key;
 const reading=current&&window.profileAvailable(s)?d.Reading:x&&account.saved?d.XReading:null;
 const ready=!!reading?.Summary;
 const title=ready?"Writing profile · "+site:source?"Learning your voice":site+" writing history";
 const next=window.profileSetup(s);
 const summary=ready?reading.Voice||reading.Summary:!source?
  "Circle can learn from your own "+site+" posts when you pair this account.":
  current?next.text:account.active?"Circle will build your "+site+" profile from verified posts.":
  "Your pairing is saved. "+(account.hint||"Circle checks "+site+" automatically in its own Chrome window.");
 const action=ready&&current?btn("go","View profile","interview","","interview"):
  source&&current?setupButton(next):btn("accounts","Review "+site,"settings","",key);
 const extra=ready&&!current?[["Overview",reading.Summary],["Topics",reading.Topics],["Audience",reading.Audience]]
  .filter(([,value])=>value&&value!==summary)
  .map(([label,value])=>`<p><strong>${label}</strong> · ${esc(value)}</p>`).join(""):"";
 return `<section class="cv-voice" aria-label="Writing profile">
  <div class="row"><h3>${esc(title)}</h3><span class="cv-score">${n?n+" "+site+" "+(n===1?"post":"posts"):site+" · "+esc(account.status)}</span></div>
  <p>${esc(summary)}</p>
  ${extra?`<details><summary>View ${site} profile</summary>${extra}</details>`:""}
  <div class="actions">${action}</div></section>`;
}
function studio(){
 const network=studioNet??defaultNetwork(), x=network==="x", site=channelName(network);
 const threads=network==="threads",used=threads?s.Threads?.Posts:x?s.XPosts:s.Posts;
 return section("Writing studio",threads?"Write in English. Only your approved text is published.":"Circle automatically attaches a matching GIPHY meme to your English post. Your source link goes in a follow-up reply or comment.")+
 writerLine()+`<div class="row"><div class="studio-switch">${channelTabs("studioNet",network)}</div>
 <small>${Number(used||0)} of 4 ${site} posts today</small></div>
 ${threads?`<div class="row"><p class="sub">From @${esc(s.Threads.Username)} · Up to 500 characters</p>${btn("threadsText","Write your own","studio")}</div>`:writingProfile(x)}
 <div class="row"><h3>Story ideas</h3>${s.Live?btn("news","Refresh news","refresh"):""}</div><p class="sub">${s.Live?(s.Sources?.Fresh>0?"TechCrunch, VentureBeat, Hacker News and your subscriptions":"TechCrunch, VentureBeat and Hacker News")+" · ranked using public network topics":"Example sources for the offline workspace"}</p>
 <div class="group">${s.News.map((n,i)=>`<div class="line row"><div class="grow"><small>${esc(n.source)} · ${esc(when(n.published))}</small><h3 class="newsTitle">${esc(n.title)}</h3>${ext(n.url,"View source")}</div>${btn("story","Prepare "+site+" post","studio","",i)}</div>`).join("")||empty("No stories yet","Refresh news or start a post from your own idea.")}</div>`
}
function sourceChecks(){
 const sources=[["feed","LinkedIn feed"],["notifications","LinkedIn notifications"],["own","Your LinkedIn posts"],
  ["x.feed","X home timeline"],["x.notifications","X notifications"],["x.own","Your X posts"],["x.following","Following on X"],["x.followers","X followers"],["gmail","Gmail"],["news","Industry news"]];
 return `<h3>Sources</h3><div class="group">${sources.map(([k,label])=>{
  const x=k.startsWith("x."),method=x?"readX":k==="news"||k==="gmail"?k:"read";
  const refresh=btn(method,"Refresh","refresh","",x?k.slice(2):k);
  const site=method.startsWith("read")?socialAccount(s.Config||{},x?"x":"linkedin"):null;
  const active=site?site.active:method==="news"||s.Config?.Email;
  const status=active?s.Last?.[k]?when(s.Last[k]):"No successful check":site?.status||"Not connected";
  const setup=site?btn("accounts",site.saved||site.visible?"Check account":"Set up","settings","",site.key):btn("accounts","Set up Gmail","settings");
  return `<div class="line row">${site?badge(x):""}<strong>${label}</strong><span class="spacer"></span><small>${esc(status)}</small>${active?refresh:setup}</div>`;
 }).join("")}</div>`
}
function activity(){
 const jobs=s.Jobs.length?`<div class="hint">Running · ${esc(s.Jobs.join(', '))}</div>`:''
 const q=s.Cards.filter(inReview);
 const count=n=>Number.isSafeInteger(n)?n.toLocaleString("en-US"):"—";
 const performance=["","x"].map(network=>{
  const x=network==="x", account=x?s.Config?.XAccount:s.Config?.Account;
  if(!account)return "";
  const metrics=s.Items.filter(o=>o.Kind==="own"&&o.Profile===account&&[o.Impressions,o.Comments,o.Reactions].some(Number.isSafeInteger)).sort((a,b)=>b.Seen-a.Seen);
  if(!metrics.length)return "";
  return `<h3 class="flex">${badge(x)}${channelName(network)} post performance</h3>
    <div class="sub">Last visible counts. A dash means unavailable. ${x?"Views":"Impressions"} can include repeat views.</div>
    <div class="group">${metrics.slice(0,20).map(o=>`<div class="line"><strong>${esc(o.Text.slice(0,100))}</strong>
      <p>${x?"Views":"Impressions"} ${count(o.Impressions)} · ${x?"Likes":"Reactions"} ${count(o.Reactions)} · ${x?"Replies":"Comments"} ${count(o.Comments)}</p>
      <div class="row"><small>Last checked ${esc(when(o.Seen))}</small>${ext(o.URL,"View post")}</div></div>`).join("")}</div>`;
 }).join("");
 return section("Activity log",s.Live?"Your workspace records each attempt, change and confirmation.":"Demo decisions are simulated. No accounts or external services are used.")+jobs+
 `<div class="cells">${[["In review",q.length],["In progress",q.filter(awaitingDelivery).length],["Verified today",s.Cards.filter(verifiedDelivery).length]].map(([k,n])=>`<div class="cell"><span class="muted">${k}</span><strong>${n}</strong></div>`).join("")}</div>
 ${performance}${s.Live?sourceChecks():""}
 <div class="row"><h3>History</h3>${btn("filter","Open review","","","review")}</div><div class="group">${s.History.map(x=>`<div class="line flex events"><span class="logTime">${esc(when(x.When))}</span><div class="grow"><strong>${esc(x.Title)}</strong><p class="muted">${esc(x.Detail)}</p>${ext(x.URL,"See reference")}</div></div>`).join("")||empty("No recent events","Your next account check or draft will appear here.")}</div>`
}
function input(label,id,v="",ph="",lines=0){return `<label class="field">${esc(label)}${lines?`<textarea id="${id}" rows="${lines}" placeholder="${esc(ph)}">${esc(v)}</textarea>`:`<input id="${id}" value="${esc(v)}" placeholder="${esc(ph)}">`}</label>`}
function dialog(title,contents,buttons){
 modal.innerHTML=`<div class="row"><h2>${esc(title)}</h2>${mini("close","Close","x")}</div>${contents}<div class="error" role="alert"></div><div class="actions">${btn('close','Cancel')}<div class="spacer"></div>${buttons}</div>`;
 modal.showModal();
}
const val=id=>$("#"+id)?.value||"";
let bind={},source=null;
function reactionField(body="Insightful"){
 return `<label class="field">Reaction<select id="body">${["Like","Celebrate","Support","Love","Insightful","Funny"].map(label=>`<option ${body===label?"selected":""}>${label}</option>`).join("")}</select></label>`
}
function socialDialog(type,id){
 const contact=type==="outreach", x=(contact?s.People:s.Items).find(v=>v.ID===id);
 if(!x)return toast("This source changed. Refresh and try again.");
 bind={ID:id,Profile:x.Profile,Name:contact?x.Name:x.Author,URL:x.URL||"",Summary:x.Text||"",Kind:type};
 const heading=contact?"Reach out to "+x.Name:type==="reaction"?"React to "+x.Author+"’s post":"Reply to "+x.Author;
 let fields=contact?`<label class="field">LinkedIn action<select id="actionKind"><option value="message">Private message</option><option value="invitation">Connection invitation with note</option></select></label>`:"";
 fields+=type==="reaction"?reactionField():input(contact?"Message or invitation note":"Reply","body","","Write in English",5);
 dialog(heading,`<p class="sub wrapText">${esc(x.Profile)}</p>`+(contact?"":`<div class="hint">${esc(x.Text)}</div>`)+fields+
 '<p class="sub" id="outHint">Adds a card to Today.</p>',btn("saveSocial","Add to review","plus","primary"));
 if(type!=="reaction")window.offerPerspective($("#body"),s,contact?"outreach":"reply",()=>({ID:id,Network:""}));
 if(contact){
  const update=()=>{
   const needsNote=val("actionKind")==="invitation";
   $("#body").maxLength=needsNote?200:3000;
   $("#outHint").textContent=needsNote?"Include a note of up to 200 characters. Circle will stop if it cannot attach the note.":"One recipient. Opening a conversation can mark it read.";
  };
  $("#actionKind").onchange=update;update();
 }
}
function discussionFooter(c){
 if(c.Status==="handoff")return btn("handoff","Copy & open thread","copy","primary");
 if(c.Status!=="review")return btn("go","View activity","activity","","activity");
 return btn("deny","Deny","x")+btn("edit","Adjust","studio")+'<div class="spacer"></div><small>You submit on site</small>'+btn("approve","Approve & open","up","primary");
}
function adjust(c){
 if(!c||c.Status!=="review"||s.Revising===c.ID)return;
 bind=key(c);
 const kind=c.Kind,post=kind==="post",reaction=kind==="reaction",ai=s.Live&&s.Config?.AI,mac=canRewriteOnMac(c);
 const prompts=reaction?["Celebrate instead","Use Insightful"]:!ai?["Shorten it","One paragraph","Remove the question"]:
 c.FormatID?["Lead with the result","Use a more playful voice"]:
 post?["Challenge the premise","Make it more personal",...(isThreads(c)||s.GiphyOnly?[]:["Make the image more sarcastic"]),...(s.Config?.XAccount&&!c.Amplify&&!c.Campaign?["Turn this into a three-part X thread"]:[])]:
 ["Make it warmer","Ask one specific question",...((kind==="comment"||kind==="discussion")&&s.Config?.Account?["Turn this into a broader LinkedIn post"]:[])];
 const placeholder=reaction?"Use Celebrate instead.":c.FormatID?"Start with a sharper question. Make the ending more useful.":post?"Take the opposite view, make the visual more playful, and schedule it for 4 pm.":"Ask for their opinion. Keep it casual and skip the sales pitch.";
 dialog("What should change?",
  `<div class="direction-source"><strong>${esc(actionName(c))}</strong> · ${esc(c.Title)}</div>`+
  input("Your direction","feedback","",placeholder,4)+
  '<div class="directions">'+prompts.map(t=>btn("instruction",t,"","",t)).join("")+'</div>'+
  '<div class="sub direction-note">'+(mac?'Rewrite on Mac previews wording with Apple Intelligence. Leave the direction blank for a tighter version in your style. '+(!ai?'Use Revise draft for scheduling or simple edits. ':''):!ai&&!reaction?'Offline changes include shortening, paragraph breaks and scheduling. Connect a writer for broader changes. ':'')+'The revised version returns here for approval.</div>',
  (mac?btn("macPreview","Rewrite on Mac","spark"):"")+btn("revise","Revise draft","spark","primary"));
 const field=$("#feedback");field.maxLength=1500;
 if(pendingDirection?.ID===c.ID&&pendingDirection.Rev===c.Rev)field.value=pendingDirection.Feedback;
 const revise=modal.querySelector("[data-a=revise]");
 const check=()=>{revise.disabled=field.readOnly||!field.value.trim()};
 field.addEventListener("input",check);check();
 if(mac)attachMacRewrite(c,field,revise,check);
 if(!c.Scout&&!c.Amplify&&!c.Memory&&!c.Trip&&!c.FormatID&&!reaction&&kind!=="discussion")window.offerPerspective(field,s,"adjust",()=>({...key(c),Network:c.Network||""}));
 field.focus();
}
async function discussionHandoff(c){
 if(c.Kind!=="discussion"||c.Status!=="handoff"||!s.Cards.some(x=>x.ID===c.ID&&x.Rev===c.Rev&&x.Status==="handoff"&&x.Body===c.Body&&x.URL===c.URL))return;
 const tmp=document.createElement("textarea");
 tmp.value=c.Body;document.body.appendChild(tmp);tmp.select();
 let copied=false;
 try{copied=document.execCommand("copy")}catch{}
 tmp.remove();
 if(!copied){try{await navigator.clipboard.writeText(c.Body);copied=true}catch{}}
 if(!copied){toast("Open Review and copy the approved reply.");return}
 await circle.openExternal(c.URL);
 toast("Reply copied. Paste and submit it on the site.");
}
function chooseNetwork(network){
 const x=network==="x",site=channelName(network),actor=network==="threads"?"@"+s.Threads?.Username:x?xHandle(s.Config?.XAccount):s.Config?.Account;
 modal.querySelectorAll('[data-a="destination"]').forEach(b=>b.setAttribute("aria-pressed",String(b.dataset.val===network)));
 $("#destination-account").textContent=!s.Live?"Demo · "+site:actor?"From "+actor:"Connect "+site+" before approving.";
 $("#destination-note").textContent=network==="threads"?"Text only, up to 500 characters. Source links stay in review. Threads uses your account’s visibility setting.":x?
  "Up to 280 weighted characters. X uses your account’s visibility setting. Any source link goes in your first reply.":
  "A public post. Any source link goes in your first comment.";
 modal.querySelectorAll(".pv-offer").forEach(el=>el.remove());
 const remaining=Math.min(20-Number(s.Total||0),4-Number(network==="x"?s.XPosts:s.Posts));
 const capacity=document.querySelector("#destination-capacity");
 const draft=modal.querySelector('[data-a="draft"]');
 if(capacity){
  capacity.textContent=remaining<=0?`No ${site} post slot remains today. Switch destination or try tomorrow.`:`${remaining} ${site} post slot${remaining===1?"":"s"} available today.`;
  capacity.classList.toggle("error",remaining<=0);
 }
 if(draft)draft.disabled=remaining<=0;
 const title=$("#title"),summary=$("#summary");
 if(remaining>0){
  if(!title.value)window.offerPerspective(title,s,"headline",()=>({Network:network,Title:title.value,Summary:source?.summary||""}));
  window.offerPerspective(summary,s,"angle",()=>({Network:network,Title:title.value,Summary:source?.summary||""}),{append:true,manual:!title.value,watch:[title]});
 }
}
function makePost(n={}){
 source=n;
 dialog("Prepare a post",writerLine()+`<div class="post-destination">${channelTabs("destination","")}
 <div class="sub wrapText" id="destination-account"></div><p id="destination-note" class="sub"></p></div>`+
 (s.Live&&s.Config?.AI&&s.Research?.Daily?'<p class="sub">Circle will research the public topic and source link before drafting.</p>':"")+`<p id="destination-capacity" class="sub"></p>`+input("Public topic or headline","title",n.title,"What’s worth discussing?")+input("Public context","summary",n.summary,"Facts or an opinion you want to share",4)+input("Source URL","url",n.url,"Optional HTTPS URL"),btn("draft","Prepare draft","spark","primary"));
 chooseNetwork(page==="studio"&&studioNet!==null?studioNet:defaultNetwork());
}
function xPosts(profile){
 const posts=s.Items.filter(o=>xStatus(o)&&o.Profile===profile).reverse();
 dialog("X posts from "+xHandle(profile),`<div class="x-thread">${posts.map(evidence).join("")||empty("No posts here","Refresh X to see the latest posts.")}</div>`,"");
}
function contact(p={}){
 bind={ID:p.ID||""}
 dialog(p.ID?"Edit contact":"Add a Tier 1 contact",(p.Export?`<div class="hint"><strong>LinkedIn export</strong>${esc([p.Export.Position,p.Export.Company,p.Export.Date?"Connected "+p.Export.Date:""].filter(Boolean).join(" · "))}</div>`:"")+input("Name","name",p.Name)+input("Email","email",p.Email)+input("LinkedIn profile","profile",p.Profile,"https://www.linkedin.com/in/…/")+input("X handle or profile URL","xprofile",p.XProfile,"@handle or https://x.com/handle")+input("Private note","note",p.Note,"",3)+window.contactOptions(p,s),btn("savePerson","Save contact","check","primary"))
 window.bindContactOptions(p,s)
}
async function submit(method,p){
 const preparing=method==="threadsCompose"||method==="generate"||method==="suggest"||method==="adapt";
 const request=preparing?{known:new Set(s.Cards.map(c=>c.ID)),network:p.Network||"",kind:method==="suggest"?"comment":"post"}:null;
 if(!await act(method,p))return;
 if(method==="revise"&&s.Cards.some(c=>c.ID===p.ID&&c.Rev===p.Rev))pendingDirection={...p,Live:s.Live,Day:s.Day};
 modal.close();
 if(preparing||method==="revise"||method==="edit"){
  filter="review";
  if(preparing){
   pendingDraft=request;
   const ready=s.Cards.find(c=>!request.known.has(c.ID)&&c.Kind===request.kind&&(c.Network||"")===request.network);
   if(ready){focusID=ready.ID;pendingDraft=null}
  }
  go("today");
  if(preparing&&pendingDraft)toast("Preparing your draft…");
  if(!preparing){
   const draft=s.Cards.find(c=>c.ID===p.ID);
   if(draft?.Rev>p.Rev)toast("Revision ready for review");
   else if(s.Revising===p.ID)toast("Revising your draft…");
   else toast("Draft unchanged. Open Adjust to try again.");
  }
 }
}
document.addEventListener("change",e=>{
 if(e.target.id==="people-filter"){peopleLimit=100;peopleFilter=e.target.value;render()}
 if(e.target.id==="recent-filter"){recentFilter=e.target.value;render()}
});
document.addEventListener("input",e=>{if(e.target.id==="search"){peopleLimit=100;search=e.target.value;$("#results").innerHTML=peopleList()}});
document.addEventListener("click",async e=>{
 const b=e.target.closest("[data-a]");if(!b)return;
 if(working){if(b.dataset.a==="go"&&!modal.open)go(b.dataset.val);return}
 const a=b.dataset.a,v=b.dataset.val,c=current();
 // A quick second click can land on the action for a newly selected card.
 if(e.detail>1&&b.closest(".foot"))return;
 working=true;
 try{
 switch(a){
 case "jump":quickFind.open();break;
 case "go":go(v);break;
 case "accounts":window.openAccounts(v);break;
 case "shareIdea":window.openIdeas(v);break;
 case "tryDemo":await act("workspace");break;
 case "reaction":case "reply":case "outreach":socialDialog(a,v);break;
 case "saveSocial":{
  const payload={...bind,Kind:val("actionKind")||bind.Kind,Body:val("body")};
  if(await act("social",payload)){
   modal.close();filter="review";focusID=s.Cards.at(-1)?.ID;go("today");toast("Added for review.");
  }
  break
 }
 case "pause":await act("pause");break;
 case "routineView":window.showRoutineSettings();break;
 case "dayTools":showBrief=!showBrief;chromeUI();today();break;
 case "remaining":showRest=!showRest;if(!showRest)focusID="";today();break;
 case "attention":{
   const t=setupAlerts()[0]?.Target;
   if(t==="feed")go("feed");
   else window.openSettingsSection(t==="cloud"?"cloud":"accounts");
   break
 }
 case "handoff":if(c&&b.closest(".foot")?.dataset.card===c.ID)await discussionHandoff(c);break;
 case "instruction":{
   const f=$("#feedback");if(!f||f.readOnly)break;
   f.value=[f.value.trim(),v].filter(Boolean).join(". ").slice(0,1500);f.dispatchEvent(new Event("input",{bubbles:true}));f.focus();break
 }
 case "filter":pendingDraft=null;focusID="";go("today",v);break;
 case "select":pendingDraft=null;focusID=v;today();$(".paper").scrollTop=0;break;
 case "close":modal.close();break;
 case "zoom":b.classList.toggle("expanded");break;
 case "copy":{
  const tmp=document.createElement("textarea");tmp.value=c.Body;document.body.appendChild(tmp);tmp.select();
  const ok=document.execCommand("copy");tmp.remove();toast(ok?"Text copied":"Select the draft text to copy it.");break}
 case "url":await circle.openExternal(v);break;
 case "approve":case "deny":case "cancel":case "manual":case "reconcile":case "retryDelivery":
  if(!c)break;
  const rendered=b.closest(".foot");
  if(!rendered || rendered.dataset.card!==c.ID || Number(rendered.dataset.revision)!==c.Rev || rendered.dataset.status!==c.Status){
   await refresh(true);toast("This draft changed. Review it again.");break;
  }
  if(a==="retryDelivery"){await retryDelivery(c);break}
  if(a==="reconcile"){
   if(deliveryProblem(c)&&await act(a,key(c)))toast("Dismissed. Details are in Activity.");
   break;
  }
  if(a==="approve"&&c.Kind==="discussion"){
   if(await act("approve",key(c))){
    const updated=s.Cards.find(item=>item.ID===c.ID && item.Rev===c.Rev+1);
    if(updated)await discussionHandoff(updated);
   }
   break
  }
  if(await act(a,key(c)))toast(a==="approve"?(s.Live?"Approval recorded. See Activity for the result.":"Approved in demo. Nothing was sent."):a==="deny"?"Denied. The slot stays counted.":"Review updated.");break;
 case "agentChallenge":if(c&&v===c.ID)await act("agentChallenge",key(c));break;
 case "openFormat":window.openFormat(v);break;
 case "openMemory":window.openMemory(v);break;
 case "inspectDraft":inspectDraft(c,v);break;
 case "edit":
  if(!c||b.closest(".foot")?.dataset.card!==c.ID||Number(b.closest(".foot")?.dataset.revision)!==c.Rev){await refresh(true);toast("Review the current draft first.");break}
  adjust(c);break;
 case "batch":case "pick":case "clearPicks":case "commitBatch":case "removeReferral":case "alternatives":case "pickText":case "newArt":case "thread":case "adapt":case "toThreads":
   await reviewAction(a,v,c);break;
 case "revise":
  if(!val("feedback").trim())toast("Describe the change first.");
  else await submit("revise",{...bind,Feedback:val("feedback")});break;
 case "draftResearch":if(s.Research?.Items?.some(x=>x.Key===v))window.openResearch(v,c?.ID);break;
 case "researchPerson":await window.researchPerson(v);break;
 case "person":contact(s.People.find(p=>p.ID===v));break;
 case "savePerson":await submit("person",{...bind,Email:val("email"),Name:val("name"),Profile:val("profile"),XProfile:val("xprofile"),Note:val("note")});break;
 case "morePeople":peopleLimit+=100;$("#results").innerHTML=peopleList();break;
 case "tier":peopleLimit=100;stars=!stars;render();break;
 case "star":await act("star",{ID:v});break;
 case "threadsText":window.composeThreads();break;
 case "threadsCompose":await submit("threadsCompose",{Network:"threads",Name:v,Body:val("body")});break;
 case "studioNet":studioNet=v;render();break;
 case "destination":chooseNetwork(v);break;
 case "xPosts":xPosts(v);break;
 case "new":makePost();break;
 case "angle":makePost({title:v});break;
 case "story":makePost(s.News[+v]);break;
 case "draft":
 if(!val("title").trim()){toast("Add an idea or headline.");break}
 await submit("generate",{PublicTopic:true,Network:modal.querySelector('[data-a="destination"][aria-pressed="true"]').dataset.val,Title:val("title"),Summary:val("summary"),URL:val("url"),Source:source?.source||"Your brief"});break;
 case "suggest":case "suggestX":await submit("suggest",{ID:v,Network:a==="suggestX"?"x":""});break;
 case "samples":
  if(s.Live)break;
  bind={Network:v};
  dialog(channelName(v)+" writing samples",'<p class="sub">Separate original posts with a blank line. Keep only writing you want the agent to learn from.</p>'+input("Your own posts","samples",v==="x"?s.XSamples:s.Samples,"",12),btn("saveSamples","Save samples","check","primary"));break;
 case "saveSamples":if(!s.Live)await submit("samples",{...bind,Samples:val("samples")});break;
 case "readX":await act("readX",{Source:v});break;
 case "xProfile":await act("readX",{Source:"profile",Profile:v});break;
 case "profile":await act("read",{Source:"profile",Profile:v});break;
 case "read":await act("read",{Source:v});break;
 case "daily":case "news":case "gmail":await act(a);break;
 }
 }catch(err){toast(err.message)}finally{working=false}
});
modal.addEventListener('close',()=>refresh());
window.addEventListener('circle-event',async e=>{
 const {event,data}=e.detail;
 switch(event){
 case "workspaceRestored":
   if(workspaceReady)await refresh();else await requestOpening();
   toast("Reconnected. Check Activity before repeating an action.");
   break;
 case "changed":if(workspaceReady){clearTimeout(reload);reload=setTimeout(()=>refresh(),90)}break;
 case "feedAlert":if(s.Live)window.showFeedAlert(data);break;
 case "navigate":
   if(modal.open)modal.close();
   if(!workspaceReady && Object.hasOwn(tabs,routeName(data))){page=routeName(data);break}
   if(data==="feed")window.openFeedAlert();else go(data);
   break;
 case "togglePause":await act('pause');break;
 case "confirm":await act('confirm',{ID:data.id,Allow:confirm("Google requests your confirmation\n\n"+data.message)});break;
 case "oauth":if(typeof data==="string"&&(data.startsWith("https://accounts.google.com/")||data.startsWith("https://auth.openai.com/")))await circle.openExternal(data);break;
 case "notice":case "fatal":toast(data);break;
 }
});
document.addEventListener("keydown",e=>{
 if(e.defaultPrevented||e.isComposing||!workspaceReady||$("dialog[open]"))return;
 if(e.metaKey&&!e.shiftKey&&!e.altKey&&e.key==="k"){e.preventDefault();quickFind.open();return}
 if(document.activeElement?.isContentEditable||["INPUT","TEXTAREA","SELECT"].includes(document.activeElement.tagName))return;
 if(sectionShortcut(e))return;
 if(page==="today"&&reviewShortcut(e))return;
 if(e.metaKey&&e.key==="n"){e.preventDefault();makePost()}
 if(e.metaKey&&e.key===","){e.preventDefault();go("settings")}
 if(page==="today"&&(e.key==="ArrowDown"||e.key==="ArrowUp")){
 e.preventDefault();
 const list=Array.from(document.querySelectorAll(".queue .item")),i=list.findIndex(v=>v.classList.contains("active"));
 list[i+(e.key==="ArrowDown"?1:-1)]?.click()
 }
});
if(nativeStart){
 // Only ask for a cached copy if the native push has not arrived.
 // The fallback never replays requests, including pending approvals.
 const afterLoad=()=>{
  setTimeout(()=>{if(!workspaceReady)requestOpening()},1500);
 };
 if(document.readyState==="complete")afterLoad();
 else window.addEventListener("load",afterLoad,{once:true});
}else if(window.circle)requestOpening();
else main.innerHTML=empty("Open Circle on your Mac","This interface connects only to the local Circle helper.");
