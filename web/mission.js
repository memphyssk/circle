(() => {
 "use strict";
 const esc=x=>String(x??"").replace(/[&<>"']/g,ch=>({"&":"&amp;","<":"&lt;",">":"&gt;",'"':"&quot;","'":"&#39;"}[ch]));
 const date=x=>x?new Date(typeof x==="string"?x+"T12:00":x).toLocaleDateString("en-US",{day:"numeric",month:"short"}):"";
 const number=v=>v==null?"–":Number(v).toLocaleString("en-US",{maximumFractionDigits:1});
 const tabs=["Initiatives","Publishing","Results","Experiments","Personality"];
 const tabbar=(cmd,options,idx)=>`<div class="channels">${options.map((s,i)=>`<button data-ms="${cmd}" data-i="${i}" aria-pressed="${i===idx}">${esc(s)}</button>`).join("")}</div>`;
 const button=(cmd,text,i="",cls="btn",off=false)=>`<button type="button" data-ms="${cmd}" data-i="${esc(i)}" class="${cls}" ${off?"disabled":""}>${esc(text)}</button>`;
 const line=(name,value)=>`<div><strong>${number(value)}</strong><small>${esc(name)}</small></div>`;
 const external=(s,url,text)=>s.Live&&/^https:\/\//.test(url)?`<button class="link" data-a="url" data-val="${esc(url)}">${esc(text)} ↗</button>`:"";
 const byWorkspace=new Map();
 let offer="";
 window.openMissionOffer=id=>{offer=id;window.go("mission")};
 window.renderMission=(root,s)=>{
  const v=s.Mission;
  if(!v){root.textContent="Strategy data is unavailable.";return}
  const u=byWorkspace.get(s.Live)||{tab:0,network:0,period:0,edit:"",selected:"",entry:null,form:null};
  byWorkspace.set(s.Live,u);
  if(offer){u.tab=0;u.selected=offer;offer=""}
  const tracks=v.Initiatives||[], portfolio=v.Portfolio?.[u.network], networking=u.network?"x":"";
  const active=tracks.filter(t=>t.State==="active");
  const render=()=>window.renderMission(root,s);
  const settings=u.form||v.Preferences;
  const copy=()=>u.form||(u.form={Voice:[...v.Preferences.Voice],Mix:[...v.Preferences.Mix],Focus:v.Preferences.Focus});
  const networkTabs=()=>tabbar("network",["LinkedIn","X"],u.network);
  const openDraft=story=>{window.makePost(story);if(typeof chooseNetwork==="function")chooseNetwork(networking)};
  const cat=key=>v.CategoryNames[v.Categories.indexOf(key)]||"Unclassified";

  function initiatives(){
   const next=active.find(t=>t.Stage!=="Review");
   const title=!v.Enabled?"Strategy paused":!v.Ready?"Set your direction":next?.Name||"Time to review";
   const detail=!v.Enabled?"Resume to let Circle guide new plans. Existing cards and approvals are unchanged.":!v.Ready?"Complete Ask Me or add a public focus under Personality to start personalized planning.":next?.Direction||next?.Reason||"Review this month’s progress and adjust your priorities.";
   const top=`<section class="ms-hero">
    <div class="ms-row"><span>WEEK OF ${date(v.WeekStart).toUpperCase()}</span><small>${v.Last?"Last plan · "+date(v.Last):"First plan pending"}</small></div>
    <h2>${esc(title)}</h2><p>${esc(detail)}</p>
    <div class="ms-row"><div class="ms-stats">${line("People responding",v.Week.Respondents)}${line("Two-way exchanges",v.Week.Reciprocal)}${line("Public posts",v.Week.Posts)}</div>
    ${!v.Enabled?button("enabled","Resume strategy"):!v.Ready?button("profile","Open Ask Me"):button("plan","Update plan")}</div>
   </section>`;
   const cards=tracks.map(t=>{
    const pct=Math.min(100,Math.round(100*t.Current/t.Target));
    const active=t.State==="active";
    const score=t.Priority>0?"+"+t.Priority:t.Priority;
    const edit=u.edit===t.ID;
    const inputs=u.entry||{Target:t.Target,Focus:t.Direction};
    return `<article data-track="${t.ID}" class="ms-card ${u.selected===t.ID?"ms-selected":""}">
     <div class="ms-row"><h3>${esc(t.Name)}</h3><span class="ms-chip ${active&&v.Enabled?"":"ms-muted"}">${esc(t.Stage)}</span></div>
     <div class="ms-counter"><b>${t.Current} / ${t.Target}</b> ${esc(t.Unit)}</div>
     <div class="ms-track" role="progressbar" aria-label="${esc(t.Name)} monthly progress" aria-valuenow="${pct}" aria-valuemin="0" aria-valuemax="100">
      <i style="width:${pct}%"></i><em style="left:${Math.min(99,100*t.Expected/t.Target)}%"></em>
     </div>
     <div class="ms-row"><small>This week · ${t.Weekly} / ${t.WeekTarget}</small><small>Monthly pace · ${t.Expected} by today</small></div>
     ${t.Direction?`<p><strong>${esc(t.Direction)}</strong></p>`:""}
     <p>${esc(t.Reason)}</p>
     <div class="ms-actions">
      ${active&&v.Enabled?button("action",t.Action,t.ID,"btn primary"):""}
      ${button(edit?"close":"edit",edit?"Close":"Redirect",t.ID,"link")}
      ${button(active?"pause":"resume",active?"Pause":"Resume",t.ID,"link")}
      ${t.State!=="stopped"?button("cancel","Stop",t.ID,"link"):""}
     </div>
     ${edit?`<div class="ms-edit">
      <label>Monthly target<input type="number" data-goal="Target" min="1" max="10000" value="${esc(inputs.Target)}"></label>
      <label>Direction for the planner<textarea data-goal="Focus" maxlength="220" rows="3" placeholder="What should Circle prioritize?">${esc(inputs.Focus)}</textarea></label>
      <small>Used by the planning model.</small>
      ${button("redirect","Save direction",t.ID,"btn primary")}</div>`:""}
     ${active?`<div class="ms-row ms-feedback"><small>Planning priority · ${score}</small>
       <div class="ms-actions">${button("less","Less",t.ID,"ms-chip",t.Priority<=-2)}${button("more","More",t.ID,"ms-chip",t.Priority>=2)}</div></div>`:""}
    </article>`;
   }).join("");
   return top+`<div class="ms-row ms-pad"><h3>Monthly initiatives</h3>${button("enabled",v.Enabled?"Pause strategy":"Resume strategy","","link")}</div>
    <p class="ms-help">The tick marks today’s pace. Targets reset ${date(v.NextMonth)}. Changing a priority affects new planning and card ranking. Stopping a goal leaves existing approvals and daily account settings intact.</p>
    <div class="ms-grid">${cards}</div>
    <h3 class="ms-pad">Recent decisions</h3>
    ${(v.Changes||[]).slice(0,8).map(c=>`<div class="ms-row ms-log"><div><b>${esc(c.Title)}</b><p>${esc(c.Detail)}</p></div><small>${date(c.At)}</small></div>`).join("")||'<p class="ms-help">Planning updates will appear here.</p>'}`;
  }

  function publishing(){
   if(!portfolio)return "";
   const p=portfolio;
   const targets=v.Preferences.Mix;
   const bars=v.Categories.map((c,i)=>{
    const n=p.Counts[i],pct=p.Total?Math.round(100*n/p.Total):0;
    return `<div class="ms-bar"><span>${esc(cat(c))}</span>
     <div class="ms-track"><i style="width:${pct}%"></i><em style="left:${Math.min(99,targets[i])}%"></em></div>
     <span>${p.Total?pct+"%":"–"} / ${targets[i]}%</span>
     <span>${n}${p.Pending[i]?` <small>+${p.Pending[i]} queued</small>`:""}</span><span>${number(p.Median[i])}</span></div>`;
   }).join("");
   const follow=(p.Followups||[]).map((f,i)=>`<article class="ms-card">
    <div class="ms-row"><strong>${esc(f.Topic)}</strong><small>${date(f.Original.At)}</small></div>
    <p>${esc(f.Original.Body)}</p>${external(s,f.Original.URL,"Original post")}
    ${f.Headline?`<p><b>Related story</b> · ${esc(f.Headline)}</p>${external(s,f.URL,"Open story")}`:""}
    <p>${esc(f.Question)}</p>${button("follow","Draft a follow-up",i)}
   </article>`).join("");
   const samples=(p.History||[]).map((o,i)=>`<div class="ms-log"><small>${date(o.At)} · ${o.Rate==null?"No reading":number(o.Rate)+" per 1,000"}</small><p>${esc(o.Body)}</p>
    <div class="ms-row"><label>Category <select data-sample="${i}">${v.Categories.map(c=>`<option value="${c}" ${c===o.Label?"selected":""}>${esc(cat(c))}</option>`).join("")}</select></label>
     ${external(s,o.URL,"Open original")}</div></div>`).join("");
   return `<div class="ms-row"><h3>Publishing mix</h3>${networkTabs()}</div>
    <p class="ms-help">Last 28 days · ${p.Total} observed public posts · ${p.Measured} measured. Each tick marks your target. Rates show median ${networking?"likes per 1,000 views":"reactions per 1,000 impressions"} with at least three readings.</p>
    <div class="ms-table"><div class="ms-bar ms-heading"><span>Category</span><span></span><span>Actual / goal</span><span>Posts</span><span>Rate</span></div>${bars}</div>
    <div class="ms-callout"><b>Next opening · ${esc(cat(p.Next))}</b><p>${esc(p.Hint)}</p>
     <div class="ms-actions">${button("prepare","Start a draft")}${button("mix","Edit targets","","link")}</div></div>
    <h3 class="ms-pad">Develop a previous idea</h3>
    <div class="ms-grid">${follow||'<p class="ms-help">Waiting for a public post at least seven days old with a related headline, or an older topic worth revisiting.</p>'}</div>
    <h3 class="ms-pad">Check your categories</h3><p class="ms-help">These labels use the original format or wording. Correcting one changes the mix and future recommendations.</p>${samples}`;
  }

  function results(){
   const current=u.period?v.Month:v.Week,previous=u.period?v.PreviousMonth:v.PreviousWeek;
   const period=u.period?"month":"week";
   const fields=[["Respondents","Distinct people responding"],["Active","People in contact"],["Repeat","Responded on multiple days"],["Reciprocal","Two-way conversations"],["Replies","Responded within seven days of outreach"],["Reactivated","Reconnected after 30 quiet days"],["TierOne","Tier 1 people in contact"],["NewPeople","First observed correspondents"],["Business","People with opportunity signals"],["Topics","Topics with two or more writers"],["Posts","Observed public posts"],["WritingDays","Public writing days"],["LinkedInImpressions","LinkedIn impressions"],["LIResponses","LinkedIn reactions"],["XViews","X views"],["XResponses","X likes"]];
   const value=(period,key)=>(["LinkedInImpressions","LIResponses"].includes(key)&&!period.LinkedInMeasured||["XViews","XResponses"].includes(key)&&!period.XMeasured)?"–":number(period[key]);
   const log=(v.Reviews||[]).filter(r=>r.Cycle.toLowerCase()===period).map(r=>`<details class="ms-log"><summary>${date(r.Start)} – ${date(r.Through)}</summary><p>${esc(r.Note)}</p>
    <div class="ms-stats">${line("Responding",r.Results.Respondents)}${line("Reactivated",r.Results.Reactivated)}${line("Two-way",r.Results.Reciprocal)}${line("Posts",r.Results.Posts)}</div></details>`).join("");
   return `<div class="ms-row"><h3>Outcomes</h3>${tabbar("period",["Week","Month"],u.period)}</div>
    <div class="ms-callout"><strong>This week’s lesson</strong><p>${esc(v.Lesson)}</p></div>
    <p class="ms-help">Compare the current ${period} since ${date(u.period?v.MonthStart:v.WeekStart)} with the entire previous ${period}. A dash means no paired reading. Totals reflect available data.</p>
    <div class="ms-results ms-heading"><span>Measure</span><span>So far</span><span>Previous</span></div>
    ${fields.map(([key,label])=>`<div class="ms-results"><span>${label}</span><b>${value(current,key)}</b><span>${value(previous,key)}</span></div>`).join("")}
    <details class="ms-log"><summary>How outcomes are counted</summary><p>Each person counts once across connected identities. Incoming messages and direct responses count. Group chats, muted contacts and approximate timestamps stay out. A reactivation needs an earlier exchange followed by at least 30 quiet days and two-way contact this period. A first observed correspondent has no earlier recorded exchange in the available eight-month history. Opportunity signals are requests or announcements in incoming interactions.</p></details>
    <h3 class="ms-pad">Past reviews</h3>${log||'<p class="ms-help">The next daily plan will record the last complete period.</p>'}`;
  }

  function tests(){
   const l=v.Labs[u.network],test=l.Comparison;
   const name=networking?"X":"LinkedIn";
   const body=test.Kind?`<div class="ms-row"><h3>${esc(test.Title)}</h3><span class="ms-chip">${l.Manual?"Manual":"Automatic"} · ${date(test.Start)}</span></div>
    <div class="ms-grid">${test.Arms.map(a=>`<div class="ms-card"><strong>${esc(a.Name)}</strong><h2>${number(a.Median)}</h2><small>${a.Measured} of ${a.Posts} measured</small></div>`).join("")}</div>
    <p>${esc(test.Note)}</p>`:`<p>${l.Paused?"Automatic comparisons are paused.":"Start with an opening-line comparison or let a daily plan choose the next variable once a public post is available."}</p>`;
   return `<div class="ms-row"><h3>Adaptive comparisons</h3>${networkTabs()}</div>
    <p class="ms-help">${name} · median ${networking?"likes per 1,000 views":"reactions per 1,000 impressions"} read around 24–48 hours after publishing. Missing readings stay out of the median.</p>
    ${body}<div class="ms-actions">${l.Manual?"":button("lab",l.Auto?"Pause automatic tests":"Start automatic tests","","btn primary",!l.Auto&&(!v.Enabled||v.Preferences.Voice[7]<50))}${button("brief","Open Briefing","","link")}</div>
    <div class="ms-callout"><strong>How adaptation works</strong><p>With experimentation at 50 or above, daily planning rotates opening line, length and timing. A difference of one per 1,000 after at least three readings on each side guides the next choice. After 28 days the agent can move on with an inconclusive result. Manual tests in Briefing take precedence. Topic and audience differences can influence results.</p></div>`;
  }

  function personality(){
   const h=["Familiar wording","Direct conclusions","Consensus","Gentle humor","Casual","Analytical examples","Minimal promotion","Fewer tests"];
   const k=["Unusual angles","Open questions","Challenge assumptions","Sharp wit","Formal","Personal stories","Stronger promotion","Frequent tests"];
   return `<h3>Editorial direction</h3><p class="ms-help">These settings guide future public drafts.</p>
    <label class="ms-field">Public writing focus<input type="text" maxlength="220" data-focus value="${esc(settings.Focus)}" placeholder="An issue you want your audience to think about"></label>
    <div class="ms-grid">${settings.Voice.map((n,i)=>`<label class="ms-level"><div class="ms-row"><strong>${esc(v.VoiceNames[i])}</strong><output>${n}</output></div>
     <input type="range" min="0" max="100" value="${n}" data-level="${i}"><div class="ms-row"><small>${h[i]}</small><small>${k[i]}</small></div></label>`).join("")}</div>
    <div class="ms-row ms-pad"><h3>Target publishing mix</h3><output data-total>${settings.Mix.reduce((a,b)=>a+b,0)}% of 100%</output></div>
    <div class="ms-grid">${settings.Mix.map((n,i)=>`<label class="ms-row ms-mix">${esc(v.CategoryNames[i])}<input type="number" value="${n}" data-mix="${i}" min="0" max="100"></label>`).join("")}</div>
    <div class="ms-row ms-pad">${button("save","Save preferences","","btn primary")}${button("defaults","Restore proposed values","","link")}</div>`;
  }
  root.innerHTML=`<div class="ms"><div class="ms-top">${tabbar("tab",tabs,u.tab)}</div>${[initiatives,publishing,results,tests,personality][u.tab]()}</div>`;
  window.offerPerspective(root.querySelector("[data-focus]"),s,"focus");
  window.offerPerspective(root.querySelector("[data-goal=Focus]"),s,"goal",()=>({Title:tracks.find(t=>t.ID===u.edit)?.Name||""}));

  root.oninput=e=>{
   const el=e.target,d=el.dataset;
   if(d.level!==undefined){copy().Voice[+d.level]=Number(el.value);el.closest("label").querySelector("output").textContent=el.value}
   if(d.mix!==undefined){copy().Mix[+d.mix]=Number(el.value);root.querySelector("[data-total]").textContent=u.form.Mix.reduce((a,b)=>a+b,0)+"% of 100%"}
   if(d.focus!==undefined)copy().Focus=el.value;
   if(d.goal!==undefined&&u.entry)u.entry[d.goal]=d.goal==="Target"?Number(el.value):el.value;
  };
  const act=(name,data={})=>window.act("mission"+name,{Rev:v.Rev,...data});
  root.onchange=e=>{
   const i=e.target.dataset.sample;
   if(i!==undefined)act("Label",{ID:portfolio.History[i].ID,Kind:e.target.value});
  };
  root.onclick=async e=>{
   const el=e.target.closest("[data-ms]");
   if(!el||el.disabled)return;
   const {ms:cmd,i}=el.dataset,t=tracks.find(m=>m.ID===i);
   if(["tab","network","period"].includes(cmd)){u[cmd]=Number(i);render();if(root.parentElement)root.parentElement.scrollTop=0;return}
   if(cmd==="action"){
    if(t.Card)return window.reviewCard(t.Card);
    if(t.Route==="results"){u.tab=2;return render()}
    return window.go(t.Route);
   }
   if(cmd==="edit"){u.edit=i;u.entry={Target:t.Target,Focus:t.Direction};return render()}
   if(cmd==="close"){u.edit="";u.entry=null;return render()}
   if(cmd==="mix"){u.tab=4;return render()}
   if(cmd==="profile")return window.go("interview");
   if(cmd==="brief")return window.go("strategy");
   if(cmd==="defaults"){u.form={Voice:[90,95,100,75,85,65,20,85],Mix:[25,20,15,15,10,10,5],Focus:settings.Focus};return render()}
   if(cmd==="follow"){
    const f=portfolio.Followups[i];
    return openDraft({title:"Revisiting "+f.Topic,summary:[f.Original.Body,f.Headline,f.Question].filter(Boolean).join("\n"),source:"Earlier public writing",url:s.Live||f.Headline?f.URL:""});
   }
   if(cmd==="prepare")return openDraft({title:v.Preferences.Focus||"",summary:portfolio.Hint,source:"Strategy"});
   el.disabled=true;
   try{
    if(cmd==="plan")await act("Plan");
    if(cmd==="enabled")await act("Enabled",{Allow:!v.Enabled});
    if(cmd==="lab")await act("Lab",{Network:networking,Allow:!v.Labs[u.network].Auto});
    if(cmd==="save"){
     const next=u.form||settings;
     if(next.Mix.reduce((a,b)=>a+b,0)!==100)return window.toast("The seven percentages must total 100%.");
     const old=u.form;u.form=null;
     if(!await act("Preferences",{Mission:next}))u.form=old;else window.toast("Editorial preferences saved.");
    }
    if(["pause","resume","redirect","more","less","cancel"].includes(cmd)){
     const edit=u.entry;
     if(cmd==="redirect"){u.edit="";u.entry=null}
     if(!await act("Track",{ID:i,Kind:cmd,Mission:cmd==="redirect"?edit:{}})&&cmd==="redirect"){u.edit=i;u.entry=edit}
    }
   }finally{el.disabled=false}
  };
  if(u.selected&&u.tab===0){
   const target=[...root.querySelectorAll("[data-track]")].find(el=>el.dataset.track===u.selected);
   if(target)requestAnimationFrame(()=>target.scrollIntoView({block:"nearest"}));
   u.selected="";
  }
 };
})();
