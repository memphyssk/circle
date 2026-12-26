"use strict";
// Queue membership follows the engine's delivery outcome. An approval, an
// attempted send or a closed card is never proof of publication.
const deliveryProblem=c=>["failed","error","unknown","partial"].includes(c.Status);
const awaitingDelivery=c=>["approved","sending","linking"].includes(c.Status);
const inReview=c=>c.Status==="review"||c.Status==="handoff"||deliveryProblem(c)||awaitingDelivery(c);
const verifiedDelivery=c=>c.Status==="confirmed";
const canRetry=c=>s.Live&&deliveryProblem(c)&&c.CanRetry===true;
const followupOnly=c=>c.Kind==="post"&&!!c.Permalink;
const remainingThread=c=>(c.Thread?.length||0)>(c.ThreadReceipts?.length||0);
function deliveryStatus(c){
 switch(c.Status){
  case "approved":return c.At>Date.now()?"Scheduled for "+clock(c.At):"Queued";
  case "sending":return "Sending…";
  case "linking":return "Sending follow-up…";
  case "handoff":return "Ready to copy";
  case "failed":case "error":return "Delivery failed";
  case "unknown":return "Delivery unconfirmed";
  case "partial":return "Follow-up incomplete";
  case "confirmed":return "Verified";
  default:return "";
 }
}
const browserReceiptOnly=c=>c.Status==="unknown" && (isX(c) && c.Kind!=="follow" || !c.Network && c.Kind==="post");
function retryLabel(c){
 if(browserReceiptOnly(c))return !followupOnly(c)&&c.Kind==="post"?"Check published post":isX(c)?"Check reply":"Check link comment";
 if(followupOnly(c))return remainingThread(c)?"Resume thread":isX(c)?"Retry link reply":"Retry link comment";
 if(c.Kind==="post")return "Retry post";
 if(c.Kind==="reply"||c.Kind==="comment"&&isX(c))return "Retry reply";
 if(c.Kind==="comment")return "Retry comment";
 if(c.Kind==="follow")return "Retry follow";
 if(c.Kind==="connect"||c.Kind==="invitation")return "Retry invitation";
 if(c.Kind==="message"||c.Kind==="email")return "Retry send";
 return "Try again";
}
// Only send the reviewed wording and a short sample from the same
// network to this Mac. The native preview cannot approve or publish.
function canRewriteOnMac(c){
 if(!c||!s.Live||!s.Config?.DeviceWriter||s.Revising===c.ID||
    c.Status!=="review"||c.Day!==s.Day||!c.Body||!c.Account||
    !["post","comment"].includes(c.Kind)||!["","x"].includes(c.Network||""))return false;
 if(c.Account!==(isX(c)?s.Config.XAccount:s.Config.Account))return false;
 return !(c.Publish||c.FormatID||c.Idea||c.Trip||c.Referral||c.MentionURL||c.MentionQuestion||
    c.MentionName||c.TagResearchKey||c.Campaign||c.Amplify||c.Scout||c.Memory||c.Manual||
    c.Thread?.length||c.Permalink||c.ApprovedHash||c.Approved||c.ThreadReceipts?.length);
}
function attachMacRewrite(c,field,revise,check){
 const button=modal.querySelector("[data-a=macPreview]"),label=button.innerHTML;
 const original=s.Config.WorkspaceURL;
 function matches(){
  const live=current();
  return canRewriteOnMac(live)&&original===s.Config.WorkspaceURL&&
   ["ID","Rev","Day","Kind","Network","Account","URL","Profile","Body","Alt","Comment","At","Target","EvidenceID"]
    .every(k=>live[k]===c[k]);
 }
 const outdated="This review changed. Open the latest card before editing.";
 button.onclick=async event=>{
  event.stopPropagation();
  if(working||button.disabled||!modal.open||!field.isConnected)return;
  if(!matches()){toast(outdated);return}
  const supplied=field.value.trim();
  const Feedback=supplied||"Tighten this in my voice. Lead with the specific point and keep the meaning.";
  const Samples=Array.from((isX(c)?s.XSamples:s.Samples)||"").slice(0,1600).join("").trim();
  const valid=()=>modal.open&&field.isConnected;
  button.textContent="Writing on Mac…";
  button.disabled=revise.disabled=true;
  field.readOnly=true;
  modal.querySelector(".error").textContent="";
  try{
   const copy=await circle.call("rewriteOnMac",{Live:true,Kind:c.Kind,Network:isX(c)?"x":"linkedin",Text:c.Body,Samples,Feedback});
   if(!valid())return;
   if(!matches()||supplied!==field.value.trim()){toast(outdated);return}
   if(!copy||typeof copy!=="string"||copy===c.Body){toast("Try a more specific direction.");return}
   dialog("Compare wording",
    '<div class="sub">'+(isX(c)?"X":"LinkedIn")+' · Apple Intelligence'+(Samples?' · Style from your posts':' · No writing samples')+'</div>'+
    '<div class="dc-pair mac-wording"><div><strong>Current</strong><p></p></div><div><strong>Suggested</strong><p></p></div></div>'+
    '<div class="sub">Check the facts and tone. Saving changes only the wording on this card. Approval is separate.</div>',
    btn("macBack","Back")+btn("macKeep","Save to Review","check","primary"));
   const [before,after]=modal.querySelectorAll(".mac-wording p");
   before.textContent=c.Body;after.textContent=copy;
   modal.scrollTop=0;
   const save=modal.querySelector("[data-a=macKeep]"),back=modal.querySelector("[data-a=macBack]");
   back.onclick=e=>{
    e.stopPropagation();
    if(!matches()){toast(outdated);return}
    adjust(c);
    const f=modal.querySelector("#feedback");
    f.value=supplied;f.dispatchEvent(new Event("input",{bubbles:true}));
   };
   save.onclick=async e=>{
    e.stopPropagation();
    if(save.disabled||working||!modal.open||!save.isConnected)return;
    if(!matches()){toast(outdated);return}
    save.disabled=back.disabled=true;
    try{
     await circle.call("edit",{Live:true,...key(c),Body:copy,Feedback,Alt:c.Alt||"",Comment:c.Comment||"",At:c.At||0});
     if(modal.open&&save.isConnected){
      modal.close();focusID=c.ID;
      await refresh(true);
      toast("Revision saved for review.");
     }else await refresh(true);
    }catch(error){
     if(modal.open&&save.isConnected){toast(error.message);save.disabled=back.disabled=false}
    }
   };
  }catch(error){if(valid())toast(error.message)}
  finally{
   if(valid()){button.innerHTML=label;button.disabled=field.readOnly=false;check()}
  }
 };
}
function deliveryNotice(c){
 const live=followupOnly(c);
 const completed=1+(c.ThreadReceipts?.length||0);
 const next=live?(remainingThread(c)?"Resume at post "+(completed+1)+" of "+(c.Thread.length+1)+".":"Only the link "+(isX(c)?"reply":"comment")+" remains."):"";
 const reason=s.Astra?.Busy && c.RetryBlocked?.startsWith("Connect an OpenAI writer")
  ?"Circle is checking the OpenAI account. Browser actions will resume when the check finishes.":c.RetryBlocked;
 const blocked=!canRetry(c)&&reason?'<div class="retry-note">'+esc(reason)+'</div>':"";
 const parent=live?ext(c.ThreadReceipts?.at(-1)||c.Permalink,"Open published post"):ext(c.Permalink,"Open result");
 return '<div class="hint delivery-issue" role="status"><strong>'+deliveryStatus(c)+'</strong>'+esc(c.Result)+
  (next&&canRetry(c)?'<div class="retry-note">'+esc(next)+'</div>':"")+blocked+parent+'</div>';
}
function deliveryFooter(c){
 const dismiss=btn("reconcile","Dismiss","x");
 const retry=canRetry(c)?btn("retryDelivery",retryLabel(c),"refresh","primary"):"";
 return dismiss+'<div class="spacer"></div>'+(retry||btn("go","View activity","activity","","activity"));
}
const hasDraftCheck=c=>s.Live&&c&&inReview(c)&&s.DraftChecks?.[c.ID]>0;
const matchesDraftCheck=(c,v)=>hasDraftCheck(c)&&v===c.ID+"."+c.Rev;

// Keep editor text out of ordinary workspace refreshes. Only read it for
// the selected revision, and discard the comparison when the dialog closes.
function inspectDraft(c,v){
 if(!matchesDraftCheck(c,v)){refresh(true);toast("This draft has changed. Open the latest version.");return}
 modal.innerHTML=`<div class="row"><h2>Inspect draft</h2>${mini("close","Close","x")}</div>
  <section class="draft-check">
   <div class="dc-tools"><strong></strong><select aria-label="Agent step" disabled></select>
    <button class="btn flat" type="button" disabled>${icon("refresh")}Refresh</button></div>
   <div class="dc-reading"></div><div class="error" role="alert"></div>
   <div class="dc-tools"><small role="status">Loading editor readings…</small>
    <button class="btn primary" type="button" disabled>${icon("copy")}Copy comparison</button></div>
  </section>`;
 const pane=modal.querySelector(".draft-check"),step=pane.querySelector("select");
 const [reload,copy]=pane.querySelectorAll("button"),label=pane.querySelector("strong");
 const notice=pane.querySelector("small"),body=pane.querySelector(".dc-reading"),error=pane.querySelector(".error");
 pane.dataset.key=v;
 const open=()=>modal.open&&pane.isConnected&&matchesDraftCheck(current(),v);
 const disclosure="Copies the actual draft and editor text for this step.";
 let readings=[],approved="",comparison="";
 function draw(){
  const r=readings[step.selectedIndex];
  const count=r.Insertions===1?" once":r.Insertions>1?" "+r.Insertions+" times":"";
  const typed=r.EnteredByCircle?"Circle entered text"+count:"Circle had not entered text";
  const source=["Draft.js text blocks","editor DOM","textarea"].includes(r.Source)?r.Source:"";
  const status=[typed,r.FreshRead&&"Fresh reading",source].filter(Boolean).join(" · ");
  const decision="Agent decision · "+(r.Action||"Pending");
  body.innerHTML=`<div class="dc-status">${esc(status)}</div>
   <div class="dc-pair"></div><div class="dc-decision"><strong>${esc(decision)}</strong>
   ${r.Reason?`<p>${esc(r.Reason)}</p>`:""}</div>`;
  const lines=[label.textContent+" · Step "+r.Step,status,decision,r.Reason].filter(Boolean);
  function show(title,text){
   const box=document.createElement("div"),value=document.createElement("pre");
   box.innerHTML="<strong>"+title+"</strong>";
   // textContent retains leading newlines and literal markup from the editor.
   value.textContent=text==null?"Editor unavailable":text===""?"Empty":text;
   if(!text)value.className="dc-empty";
   box.append(value);body.querySelector(".dc-pair").append(box);
   lines.push("\n"+title+"\n"+value.textContent);
  }
  show("Approved",approved);
  show("Visible in editor",r.Visible);
  if(typeof r.Alternate==="string")show("Alternate reading",r.Alternate);
  comparison=lines.join("\n");
  notice.textContent=disclosure;
 }
 async function load(){
  if(!open())return;
  reload.disabled=copy.disabled=step.disabled=true;
  error.textContent="";notice.textContent="Loading editor readings…";
  try{
   const data=await circle.call("draftCheck",{...key(c),Live:true});
   if(!open())return;
   if(!Array.isArray(data?.Readings)||!data.Readings.length||typeof data.Approved!=="string")throw new Error();
   label.textContent=(data.Site==="x"?"X":"LinkedIn")+" · "+data.Format;
   readings=data.Readings.slice().reverse();approved=data.Approved;
   step.replaceChildren(...readings.map(r=>new Option("Step "+r.Step)));
   draw();copy.disabled=false;step.disabled=readings.length<2;
  }catch{
   if(!open())return;
   step.replaceChildren();body.replaceChildren();notice.textContent="";
   error.textContent="This comparison is unavailable. Refresh to check again.";
  }finally{reload.disabled=false}
 }
 step.onchange=draw;reload.onclick=load;
 copy.onclick=async()=>{
  if(!open())return;
  const text=comparison,area=document.createElement("textarea");
  area.value=text;area.style.cssText="position:fixed;left:-10000px;top:0";
  pane.append(area);area.select();
  let copied=false;
  try{copied=document.execCommand("copy")}catch{}
  area.remove();copy.focus({preventScroll:true});
  if(!copied){try{await navigator.clipboard.writeText(text);copied=true}catch{}}
  if(open()&&comparison===text)notice.textContent=copied?"Comparison copied. "+disclosure:"Select the text and press ⌘C to copy.";
 };
 modal.addEventListener("close",()=>{if(pane.isConnected&&!modal.open)modal.replaceChildren()},{once:true});
 modal.showModal();load();
}
async function retryDelivery(c){
 if(!canRetry(c))return;
 const inChrome=(c.Network==="x"||!c.Network)&&["post","comment","reply","message","reaction","invitation","connect","follow"].includes(c.Kind);
 const uncertain=!inChrome&&!!c.RetryNeedsCheck;
 if(uncertain&&!confirm("Circle couldn’t verify the previous attempt. Retrying could create a duplicate. "+retryLabel(c)+"?"))return;
 if(await act("retryDelivery",{...key(c),Allow:uncertain})){
  toast(browserReceiptOnly(c)?"Checking for a receipt. A verified post can continue to its approved reply.":inChrome?"The agent will look for the earlier delivery first.":followupOnly(c)?"Follow-up retry requested.":"Retry requested.");
 }
}
const picked=new Map();
let selectionScope="",staged=null;
function syncSelection(){
 const scope=String(s.Live)+s.Day;
 if(scope!==selectionScope){picked.clear();staged=null;selectionScope=scope}
 for(const [id,rev] of picked)if(!s.Cards.some(c=>c.ID===id&&c.Rev===rev&&c.Status==="review"))picked.delete(id);
}
function writerLine(){
 const astra=s.Astra;
 return astra?'<div class="writerLine">'+icon('spark')+esc(astra.Label||"Local templates")+(astra.Plan?ext("https://chatgpt.com/settings/usage","Manage usage"):"")+'</div>':"";
}
function batchHeader(){
 return picked.size?'<div class="batchHead">'+btn('batch','Review '+picked.size+' selected','check','primary')+mini('clearPicks','Clear selection','x')+'</div>':"";
}
function pickButton(c){
 if(s.GiphyOnly&&c.Kind==="post"&&!isThreads(c)&&(!c.GiphyID||c.Publish))return "";
 return '<button class="batchPick" type="button" data-a="pick" data-val="'+esc(c.ID)+'" aria-pressed="'+picked.has(c.ID)+'" title="Select for batch approval (S)">'+icon('check')+(picked.has(c.ID)?"Selected":"Select")+'</button>';
}
function growthTarget(c){
 const who=esc(c.Name)+(isX(c)?" · "+esc(xHandle(c.Profile)):"");
 const evidence=c.Target&&c.Target!==c.Profile?'<details class="facts"><summary>Post behind this match</summary>'+esc(c.Target)+'</details>':"";
 return '<div class="hint"><strong>'+who+'</strong><div class="flex wrap">'+
  ext(c.Profile,isX(c)?"View X profile":"View profile")+ext(c.Scout.URL,"Open source post")+'</div>'+evidence+'</div>';
}
function referralNotice(c,editable=false){
 const r=c.Referral;
 if(!r||!["comment","reply"].includes(c.Kind))return "";
 const link=(url,label)=>/^https:\/\/(?:(?:www\.)?linkedin\.com|x\.com)\/[^\s]+$/.test(url)?ext(url,label):"";
 return `<section class="referral-note" aria-label="Recommendation">
  <div class="referral-head"><strong>${icon("people")} Recommending @${esc(r.Name)}</strong>
   ${editable?btn("removeReferral","Remove recommendation","","flat",c.ID+"."+c.Rev):""}</div>
  <div>${esc(r.Why)}</div>
  <div class="referral-links">${link(r.Profile,"View profile")}${r.Source!==r.Profile?link(r.Source,"View source"):""}</div>
  ${r.Excerpt?`<details class="facts"><summary>Source excerpt</summary>${esc(r.Excerpt)}</details>`:""}
 </section>`;
}
function batchContent(c){
 const context=c.Scout?.Growth?'<p class="wrapText">'+esc(c.Profile)+'</p><p>'+esc(c.Reason)+'</p>':"";
 return context+(simpleAction(c)?"":'<div class="postbody short">'+esc(c.Body)+'</div>')+referralNotice(c);
}
function postTools(c){
 return '<div class="postTools">'+btn('alternatives','3 drafts','copy')+(s.GiphyOnly?'':btn('newArt',s.Live&&s.Config?.CloudImages?'New image · paid API':'New image','refresh'))+btn('adapt','Adapt for '+(isX(c)?'LinkedIn':'X'),'studio')+(s.Threads?.Connected&&!c.Campaign?btn('toThreads','Adapt for Threads','studio'):'')+(isX(c)?btn('thread',c.Thread?.length?'Rethink thread':'Make thread','plus'):'')+'</div>';
}
function threadPreview(c){
 return (c.Thread||[]).map((v,i)=>'<div class="authorlink wrapText"><strong>Thread '+(i+2)+' of '+(c.Thread.length+1)+' · '+xWeight(v)+' / 280</strong>'+esc(v)+ext(c.ThreadReceipts?.[i],"View reply")+'</div>').join("");
}
function reviewShortcut(e){
 if(working||e.repeat||current()?.Status!=="review"||e.shiftKey||e.altKey||e.ctrlKey)return false;
 const op=e.metaKey?({Enter:"approve",Backspace:"deny"})[e.key]:({e:"edit",s:"pick"})[e.key];
 if(!op)return false;
 const button=document.querySelector('.foot [data-a="'+op+'"]');
 if(!button)return false;
 e.preventDefault();button.click();return true;
}
async function reviewAction(a,v,c){
 if(a==="clearPicks"){picked.clear();today();return}
 if(a==="batch"){
  const cards=s.Cards.filter(v=>picked.get(v.ID)===v.Rev&&v.Status==="review");
  if(cards.length!==picked.size||!cards.length){syncSelection();today();toast("A selection changed. Check it again.");return}
  staged={scope:selectionScope,keys:cards.map(key)};
  dialog("Approve "+cards.length+" selected?",'<p class="sub">'+(s.Live?"Each approved card will run at the time shown. Delivery is verified separately for every action.":"Demo approvals are simulated.")+'</p>'+
   cards.map((v,i)=>'<details class="batchDetail"><summary>'+esc(actionName(v))+' · '+esc(clock(v.At))+' · v'+v.Rev+'<strong>'+esc(v.Title)+(v.Referral?' · Recommending @'+esc(v.Referral.Name):'')+'</strong></summary><p>'+(isThreads(v)?esc(v.Name):esc(v.Account)+' → '+esc(v.Name))+'</p>'+batchContent(v)+(v.Kind==="post"&&!isThreads(v)?'<img class="hero" id="reviewPic'+i+'" alt="'+esc(v.Alt)+'"/>':"")+threadPreview(v)+'<div class="wrapText">'+esc(v.Comment)+'</div></details>').join(""),btn('commitBatch',s.Live?'Approve selected':'Simulate approvals','check','primary'));
  cards.forEach((v,i)=>{if(v.Kind==="post"&&!isThreads(v)){
    const pic=$("#reviewPic"+i);circle.call("image",{...key(v),Live:s.Live}).then(src=>pic.src=src).catch(err=>toast(err.message))
  }});
  return;
 }
 if(a==="commitBatch"){
  if(!staged||staged.scope!==String(s.Live)+s.Day){toast("The workspace changed. Review the selection again.");return}
  if(await act("batch",{Selected:staged.keys})){staged=null;picked.clear();modal.close();today();toast(s.Live?"Approvals recorded. See Activity for delivery.":"Selection approved in demo.")}
  return;
 }
 if(!c||c.Status!=="review"||document.querySelector('.foot')?.dataset.card!==c.ID||Number(document.querySelector('.foot')?.dataset.revision)!==c.Rev){toast("Review the current version first.");return}
 if(a==="removeReferral"){
  if(!c.Referral||s.Revising===c.ID||v!==c.ID+"."+c.Rev)return;
  if(await act("removeReferral",key(c)))toast("Recommendation removed. The reply is ready for review.");
  return;
 }
 if(a==="pick"){if(picked.has(c.ID))picked.delete(c.ID);else picked.set(c.ID,c.Rev);today();return}
 if(a==="toThreads"){await submit("adapt",{...key(c),Network:"threads"});return}
 if(a==="adapt"){await submit("adapt",{...key(c),Network:isX(c)?"":"x"});return}
 if(a==="pickText"){
  if(staged?.ID!==c.ID||staged?.Rev!==c.Rev||!staged.options?.[+v]){toast("That post changed. Open the drafts again.");return}
  const body=staged.options[+v];staged=null;
  await submit("edit",{...key(c),Body:body,Alt:c.Alt,Profile:c.MentionURL,Comment:c.Comment,At:c.At,Thread:c.Thread});return
 }
 const target=key(c);
 if(a==="newArt"){
  if(await act("newArt",target))toast("New image ready for review.");return
 }
 const scope=selectionScope;
 toast("Preparing drafts…");
 const result=await circle.call(a,{...target,Live:s.Live});
 if(scope!==selectionScope||current()?.ID!==target.ID||current()?.Rev!==target.Rev||page!=="today"){toast("Review the latest version first.");return}
 $("#toast").hidden=true;
 if(a==="thread"){
   await submit("edit",{...key(c),Body:c.Body,Alt:c.Alt,Comment:c.Comment,At:c.At,Thread:result.Bodies});return;
 }
 staged={...target,options:result.Bodies};
 dialog("Three alternatives",writerLine()+'<p class="sub">Select a new version to return it to review.</p>'+result.Bodies.map((v,i)=>'<div class="optionText"><div class="postbody short">'+esc(v)+'</div>'+btn('pickText','Use draft '+(i+1),'studio','',i)+'</div>').join(""),"");
}
function archiveOverview(panel,state){
 const info=state.ArchiveInfo;
 if(!info)return;
 const block=document.createElement("div");block.className="exportStats";
 const bio=info.Profile||{};
 block.innerHTML='<div class="row"><h3>From your LinkedIn export</h3>'+btn("exportPeople","View "+info.Count+" people","people")+'</div>'+
  '<div class="sub">'+esc([bio.Name,bio.Headline,bio.Industry].filter(Boolean).join(" · "))+'</div>'+
  '<div class="exportOrgs">'+info.Companies.map(x=>btn("exportPeople",x.Name+" · "+x.Count,"","",x.Name)).join("")+'</div>'+
  '<div class="row"><small>'+info.Events+' activities · '+info.Messages+' matched messages</small><div class="flex">'+(info.Messages?btn("go","Timelines","","","relations"):"")+(info.Events?btn("archiveBrowse","Search activity","topics"):"")+'</div></div>';
 panel.append(block);
 block.addEventListener("click",e=>{
  const button=e.target.closest("button");
  if(button?.dataset.a==="exportPeople"){peopleFilter="archive";search=button.dataset.val;stars=false;peopleLimit=100;go("people")}
  if(button?.dataset.a==="archiveBrowse")archiveHistory();
 });
}
function archiveHistory(){
 dialog("LinkedIn activity",'<p class="sub">Writing examples can go to your connected writer. Private messages appear in matched relationship timelines.</p><div class="exportControls"><input class="search" type="search" id="liFind" placeholder="Search text" aria-label="Activity search"><select id="liType" aria-label="Activity type"><option value="">All activity</option><option value="post">Posts</option><option value="comment">Comments</option><option value="reaction">Reactions</option><option value="invitation">Invitations</option></select></div><div id="liHistory"></div>',"");
 const root=$("#liHistory");let cursor=0,request=0,timer;
 async function show(){
  const version=++request;
  try{
   const result=await circle.call("archiveSearch",{Live:true,Text:val("liFind"),Kind:val("liType"),Rev:cursor});
   if(version!==request||!root.isConnected)return;
   const entries=result.Events||[];
   root.innerHTML='<div class="row"><small>'+result.Total+' records</small><div class="flex">'+(cursor>0?'<button class="btn" data-shift="-20">Previous</button>':"")+(cursor+entries.length<result.Total?'<button class="btn" data-shift="20">Next</button>':"")+'</div></div>'+
    entries.map(e=>'<div class="optionText"><strong>'+esc(e.Kind)+' · '+esc(e.At?when(e.At):"Date unknown")+'</strong><small>'+esc(e.Author)+'</small><p class="postbody short">'+esc(e.Text)+'</p>'+ext(e.URL)+(e.Kind==="post"&&e.Text?'<button type="button" class="btn" data-sample="'+esc(e.ID)+'">Use as writing example</button>':"")+'</div>').join("");
  }catch(e){toast(e.message)}
 }
 root.onclick=async e=>{
  const b=e.target.closest("button");
  if(b?.dataset.shift){cursor+=Number(b.dataset.shift);modal.scrollTop=0;await show()}
  if(b?.dataset.sample){
   if(await act("archiveSample",{ID:b.dataset.sample,Allow:true})){b.disabled=true;b.textContent="Saved in Studio"}
  }
 };
 $("#liType").onchange=()=>{cursor=0;show()};
 $("#liFind").oninput=()=>{cursor=0;clearTimeout(timer);timer=setTimeout(show,150)};
 show();
}
