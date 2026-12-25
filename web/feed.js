(() => {
 "use strict";
 const pages = {posts:"Posts", trends:"Trends", discover:"Discover", coverage:"Coverage", options:"Settings"};
 const windows = ["1h","6h","24h","7d","30d","90d"];
 const count = n => Number.isFinite(n) ? n.toLocaleString("en-US") : "0";
 const plural = (n,word) => count(n)+" "+word+(n===1?"":"s");
 const asList = rows => Array.isArray(rows) ? rows : [];
 const dayStamp = date => /^\d{4}-\d{2}-\d{2}$/.test(date);
 const posted = p => Date.parse(dayStamp(p.Date)?p.Date+"T00:00":p.Date) || p.Seen || 0;
 const lanes = new Map([["relevant","Most relevant"],["recent","Most recent"],["home","Home"],
  ["forYou","For you"],["following","Following"],["profile","Profile"]]);
 const name = p => p.Author || p.Name || "Unknown author";
 const info = p => p.Insight || {};
 const subjects = p => [...asList(info(p).Topics),...asList(p.Topics)];
 const available = p => !!(p.Analyzed || info(p).Summary);
 const clean = () => ({site:"",scope:"",query:"",sort:"mix",limit:20,topic:"",alert:"",author:""});
 let ui, alertID, alertTimer, saving = false;

 // Keep network URLs and external articles separate. Never load a third-party
 // image, script or iframe into this privileged web view.
 function link(url,label,site) {
  try {
   const u = new URL(url);
   if(u.protocol!=="https:" || u.username || u.password || u.port) return "";
   if(site && u.hostname!==(site==="x"?"x.com":"www.linkedin.com")) return "";
   return ext(u.href,label || u.hostname);
  } catch { return ""; }
 }
 function control(action,label,value="",on,cls="") {
  return `<button type="button" class="${cls}" data-feed="${action}" data-value="${esc(value)}"${on===undefined?"":` aria-pressed="${!!on}"`}>${esc(label)}</button>`;
 }
 function menu(key,label,items) {
  return `<select aria-label="${label}" data-filter="${key}">${Object.entries(items).map(([v,t])=>`<option value="${v}"${v===ui[key]?" selected":""}>${t}</option>`).join("")}</select>`;
 }
 function blank(title,detail,action="") {
  return `<section class="fd-blank"><h3>${esc(title)}</h3><p class="sub">${esc(detail)}</p>${action}</section>`;
 }
 // The network values cover the full archive, independent of the recent post list.
 function networkSummary(state,f) {
  if(!state.Live || !f.Networks) return "";
  return `<div class="fd-networks">${["linkedin","x"].map(site=>{
   const a=socialAccount(state.Config||{},site), n=f.Networks[site]||{};
   const unavailable=!a.canScan || !a.active || a.mismatch;
   const problem=!a.canScan?a.hint:a.mismatch?"The current profile differs from your paired account.":
     !a.saved&&!a.active?"Pair "+a.name+" to scan this feed.":a.hint||a.status;
   const stats=[plural(n.Total,"post"),count(n.Today)+" today",count(n.Analyzed)+" analyzed",count(n.Pending)+" pending"];
   if(n.Retrying) stats.push(count(n.Retrying)+" awaiting retry"+(n.NextRetry>Date.now()?" from "+when(n.NextRetry):""));
   // A good second view must not hide a failure in the first. Keep
   // older attempts in Coverage, and show only the latest per view here.
   const views=(site==="x"?["following","forYou"]:["relevant","recent"])
     .map(lane=>asList(f.Scans).find(s=>s.Site===site && s.Lane===lane)).filter(Boolean);
   const incomplete=views.filter(s=>s.Partial||s.Failed);
   const partial=n.Partial||incomplete.length>0;
   const latest=views.find(s=>s.When===n.LastScan);
   const last=n.LastScan?`${latest?lanes.get(latest.Lane)+" · ":""}${when(n.LastScan)} · ${count(n.LastNew)} new${latest?.Carried?" · "+count(latest.Carried)+" carried forward":""}`:"No scans yet";
   const sampled=latest && !partial && views.every(s=>s.Window>0 && (s.Covered||s.Seen)>=s.Window &&
     s.Actual===s.Lane && ["post window reached","continued window reached"].includes(s.Stop));
   const samples=sampled?"Verified links · "+views.map(s=>lanes.get(s.Lane)+" "+count(s.Covered||s.Seen)+"/"+count(s.Window)).join(" · "):"";
   const status=unavailable?problem:incomplete.length&&!n.Partial?
     "Incomplete view · "+incomplete.map(s=>lanes.get(s.Lane)).join(", "):samples||n.Status||"";
   const retry=n.RetryKey && n.RetryBatch && !state.Paused && f.Enabled && !a.mismatch ?
     `<button type="button" class="btn flat" data-feed="analysis-retry" data-value="${site}" data-batch="${esc(n.RetryKey)}" title="Queue previously collected posts for another OpenAI analysis. Uses your plan or API. No browser scan.">Retry analysis for ${plural(n.RetryBatch,"post")}</button>`:"";
   const action=!unavailable && !state.Paused && state.Config?.NavigatorEnabled===false?btn("accounts","Connect OpenAI","settings","","astra"):
     unavailable?btn("accounts",a.saved||a.visible?"Check account":"Set up","settings","",site):
     `<button type="button" class="btn" data-feed="site-scan" data-value="${site}" title="Ask the agent to scan only the ${a.name} network feed." ${f.Active||state.Paused?"disabled":""}>${icon("refresh")}${partial?"Retry":"Scan"} ${a.name}</button>`;
   return `<section class="fd-site" data-network="${site}" aria-label="${a.name} feed">
    <div class="row"><button type="button" class="fd-site-title flex" data-feed="show-site" data-value="${site}" title="Show ${a.name} posts">${badge(site==="x")}${a.name} ${icon("arrow")}</button>${action}</div>
    <div class="fd-breakdown">${stats.join(" · ")}</div>
    <div class="fd-scan-time">${esc(last)}${partial?' <span class="fd-hot">Partial</span>':""}</div>
    ${status?`<p class="fd-last${unavailable||partial?" issue":""}">${esc(status)}</p>`:""}
    ${retry}
   </section>`;
  }).join("")}</div>`;
 }
 function sync(state,f) {
  const c=state.Config||{}, paired=c.Connected||c.XConnected;
  const supported=socialAccount(c,"linkedin").canScan;
  const ready=!!(state.Live && paired && supported && !state.Paused);
  const stateText=!state.Live?"Demo workspace":state.Paused?"Agent paused":f.Active?"Scanning feeds":ready && c.NavigatorEnabled===false?"OpenAI needed for navigation":c.Bridge&&!supported?"Update Circle Bridge":!paired||!supported?"Waiting for Chrome":f.LastScan?"Last scan · "+when(f.LastScan):"Ready for first scan";
  const scan=(deep,label)=>`<button type="button" title="${deep?"Ask the agent to read the LinkedIn network feed by Top and Most recent, plus both X timelines. Follow-up profile visits may be visible.":"Check the main LinkedIn feed and both X timelines."}" class="btn ${deep?"primary":""}" data-feed="scan" data-value="${deep?"deep":"quick"}" ${f.Active?"disabled":""}>${icon(deep?"feed":"refresh")}${label}</button>`;
  const controls=ready && c.NavigatorEnabled===false?btn("accounts","Connect OpenAI","settings","","astra"):ready?scan(false,"Quick scan")+scan(true,"Deep scan"):
    !state.Live?"":state.Paused?btn("pause","Resume agent","play"):btn("accounts","Check accounts","settings","",c.XAccount&&!c.Account?"x":"linkedin");
  const totals=[["New today",f.Today],["Posts collected",f.Total],["Analyzed",f.Analyzed],["Pending",f.Pending]];
  const status=f.Status || (!state.Live?"Scans run in your personal workspace.":!ready?"":f.Pending?plural(f.Pending,"post")+" awaiting analysis.":"");
  const schedule=c.Auto?"Every 30 min · 7 AM–11 PM":"Scheduled scans off";
  return `<section class="fd-sync">
   <div class="row"><div><h2 class="flex"><span class="pin ${ready?"":"off"}"></span>${esc(stateText)}</h2>
   ${status?`<p class="sub" role="status">${esc(status)}</p>`:""}</div><div class="flex">${controls}</div></div>
   <div class="fd-counts">${totals.map(([label,n])=>`<div><strong>${count(n)}</strong><span>${label}</span></div>`).join("")}</div>
   ${networkSummary(state,f)}
   </section>
   ${state.Live?`<div class="fd-note">${icon("spark")}${!f.Enabled?"Deep analysis is off.":!c.AI?"Connect OpenAI to analyze posts.":"Deep analysis uses your OpenAI plan or API. No daily spending cap."}
    ${!c.AI&&f.Enabled?btn("accounts","Connect OpenAI","","flat","openai"):ui.page==="options"?"":control("routine",schedule,"",undefined,"link")}</div>`:""}`;
 }
 function draft(p,state) {
  const c=state.Config || {}, x=p.Site==="x";
  const review=state.Cards.find(card=>card.Kind==="comment" && (inReview(card)||verifiedDelivery(card)) && card.URL===p.URL && card.EvidenceID===p.ID);
  if(review) return control("review",verifiedDelivery(review)?"View result":review.Status==="review"?"Review draft":"View in Review",review.ID,undefined,"btn");
  if(!p.CanReply || !p.ID || !p.Author || !p.Public || !p.Text || state.Paused || !p.Profile) return "";
  if(state.People.some(person=>person.Muted && (x?person.XProfile:person.Profile)===p.Profile)) return "";
  if(x) {
   if(!/^https:\/\/x\.com\/[A-Za-z0-9_]{1,15}\/status\/\d+$/.test(p.URL) || !p.URL.startsWith(p.Profile+"/status/") || p.Profile===c.XAccount || (state.Live&&!c.XAccount)) return "";
  } else if(p.Site!=="linkedin" || !/^https:\/\/www\.linkedin\.com\/feed\/update\/urn:li:activity:\d{6,22}\/$/.test(p.URL) || p.Profile===c.Account || (state.Live&&!c.Account)) return "";
  return btn(x?"suggestX":"suggest",x?"Draft X reply":"Draft a comment","studio","",p.ID);
 }
 function evidence(p) {
  const metrics=[["likes",p.Likes],["comments",p.Comments],["shares",p.Shares],["views",p.Views]].filter(([,n])=>n>0);
  const links=asList(p.Links).map(url=>link(url)).filter(Boolean);
  return `<div class="fd-evidence">
    <p dir="auto">${esc(p.Text)}</p>
    ${p.Media||p.Caption?`<p class="sub">${esc([p.Media,p.Caption].filter(Boolean).join(" · "))}</p>`:""}
    ${links.length?`<div class="flex wrap">${links.join("")}</div>`:""}
    ${p.Rate>0?`<span class="fd-pace" title="New likes, comments and shares since the last observation">${icon("impact")} +${count(Math.round(p.Rate*10)/10)} interactions per hour</span>`:""}
    ${metrics.length?`<div class="fd-metrics">${metrics.map(([label,n])=>`<span><b>${count(n)}</b> ${label}</span>`).join("")}</div>`:""}
   </div>`;
 }
 function details(p) {
  const i=info(p);
  const rows=[["Point of view",i.Opinion],["Intent",i.Intent],["Event",i.Event],["Tone",i.Sentiment],["Expertise",i.Expertise],
    ["Media analysis",i.Media],["Related reading",i.Article],["Suggested angle",i.Opportunity&&i.Angle]];
  if(available(p)) rows.push(["Urgency",count(i.Urgency)+"/100"]);
  if(i.Confidence) rows.push(["Confidence",count(i.Confidence)+"%"]);
  if(p.Seen) rows.push(["First seen",when(p.Seen)]);
  if(p.Analyzed) rows.push(["Analyzed",when(p.Analyzed)]);
  return `<dl>${rows.filter(([,v])=>v).map(([label,v])=>`<dt>${label}</dt><dd>${esc(v)}</dd>`).join("")}</dl>`;
 }
 function post(p,n,state) {
  const i=info(p),open=ui.open.has(p.ID),topics=asList(i.Topics);
  const stamp=!Date.parse(p.Date)?(p.Seen?"Seen "+when(p.Seen):"Undated"):dayStamp(p.Date)?
   new Date(posted(p)).toLocaleDateString("en-US",{month:"short",day:"numeric",year:"numeric"}):when(posted(p));
  const tier=p.Star?"Tier 1":p.Connected?"In network":"";
  const status=!available(p)?p.Status||"Awaiting analysis":/unavailable/i.test(p.Status)?p.Status:"";
  const why=i.Opportunity || i.Angle;
  const author=link(p.Profile,name(p),p.Site)||esc(name(p));
  return `<article class="fd-post${open?" expanded":""}">
   <div class="row fd-author">${avatar(name(p),n)}<div class="grow">
    <h3 class="flex wrap">${author}${tier?`<span class="fd-tier">${p.Star?icon("star"):""}${tier}</span>`:""}</h3>
    <div class="fd-byline">${badge(p.Site==="x")}${channelName(p.Site)} · ${esc(stamp)}${p.Public?"":" · Limited visibility"}</div>
   </div>${link(p.URL,"Original",p.Site)}</div>
   ${evidence(p)}
   ${i.Summary||why?`<section class="fd-insight"><h4 class="flex">${icon("spark")} AI analysis${i.Urgency>=85 && i.Confidence>=75 && i.Opportunity?'<span class="fd-hot">High priority</span>':""}</h4>
    ${i.Summary?`<p>${esc(i.Summary)}</p>`:""}
    ${why?`<p><b>${i.Opportunity?"Opportunity":"Angle"}</b> · ${esc(why)}</p>`:""}</section>`:""}
   ${status?`<p class="fd-status sub">${esc(status)}</p>`:""}
   ${topics.length?`<div class="fd-topics">${topics.map(t=>control("topic",t,t)).join("")}</div>`:""}
   ${open?details(p):""}
   <div class="row fd-foot">${control("detail",open?"Show less":"Full post & details",p.ID,open,"link")}
    ${draft(p,state)}</div>
  </article>`;
 }
 function posts(state,f) {
  const all=asList(f.Posts), q=ui.query.toLowerCase().trim();
  const key=t=>String(t).toLowerCase().replace(/ and /g," ").replace(/[^\p{L}\p{N}.]/gu,"");
  const scoped=all.filter(p=>{
   const i=info(p);
   if(ui.site && p.Site!==ui.site || ui.author && p.Profile!==ui.author || ui.alert && p.ID!==ui.alert)return false;
   if(ui.topic && !subjects(p).some(t=>key(t)===key(ui.topic)) && !key(p.Text).includes(key(ui.topic))) return false;
   if(ui.scope==="star"&&!p.Star || ui.scope==="network"&&!p.Connected || ui.scope==="new"&&p.Connected ||
     ui.scope==="opportunity"&&!i.Opportunity || ui.scope==="media"&&!p.Media&&!p.Caption&&!asList(p.Links).length ||
     ui.scope==="pending"&&available(p)) return false;
   return !q||[p.Text,p.Author,p.Caption,p.Profile,p.Topics,...Object.values(i)].some(v=>String(v||"").toLowerCase().includes(q));
  });
  const score={
   recent:posted,
   priority:p=>info(p).Urgency||0,
   rate:p=>p.Rate||0,
   comments:p=>p.Comments||0,
   seen:p=>p.Seen||0
  }[ui.sort]||posted;
  scoped.sort((a,b)=>score(b)-score(a)||posted(b)-posted(a));
  // Interleave the two newest-first lists. A burst on X should never hide
  // the newest LinkedIn post, even when it is several hours older.
  let shown=scoped.slice(0,ui.limit);
  if(ui.sort==="mix" && !ui.site && scoped.length>1) {
   const newest=scoped[0].Site;
   const primary=scoped.filter(p=>p.Site===newest), secondary=scoped.filter(p=>p.Site!==newest);
   shown=[];
   for(let i=0;shown.length<Math.min(scoped.length,ui.limit);i++){
    if(primary[i])shown.push(primary[i]);
    if(secondary[i]&&shown.length<ui.limit)shown.push(secondary[i]);
   }
  }
  const filtered=ui.site||ui.scope||q||ui.topic||ui.alert||ui.author;
  const clear=control("reset","Clear filters","",undefined,"link");
  const context=ui.topic?`Topic · ${esc(ui.topic)}`:ui.alert?"Alerted post":ui.author?"Author · "+esc(all.find(p=>p.Profile===ui.author)?.Author||ui.author):"";
  const matches=filtered?`${count(scoped.length)} ${scoped.length===1?"match":"matches"} in `:"";
  const scopeLabel=filtered?matches+count(all.length)+" recent posts":plural(all.length,"recent post");
  const label=`${shown.length<scoped.length?"Showing "+count(shown.length)+" of ":""}${scopeLabel} · ${count(f.Total)} collected in the encrypted 12-month archive`;
  const samples=(!ui.site||ui.site==="linkedin")&&!ui.alert&&!ui.topic&&!ui.scope&&!ui.author?
   asList(f.Previews).filter(p=>!q || [p.Author,p.Profile,p.Text].some(v=>String(v||"").toLowerCase().includes(q))):[];
  const reading=samples.length?`<details class="fd-post" ${ui.site==="linkedin"&&!shown.length?"open":""}>
   <summary><strong>LinkedIn · ${plural(samples.length,"read-only excerpt")}</strong></summary>
   <p class="sub">LinkedIn showed the author and text without a verified post link. Circle keeps these excerpts separate from automated replies and recommendations.</p>
   ${samples.slice(0,ui.limit).map(p=>`<article class="fd-post"><h3>${link(p.Profile,p.Author,"linkedin")||esc(p.Author)}</h3>
   <small class="fd-byline">Seen ${esc(new Date(p.Seen).toLocaleString())}</small><p>${esc(p.Text)}</p></article>`).join("")}
   ${samples.length>ui.limit?control("more","Show more excerpts","",undefined,"btn fd-more"):""}</details>`:"";
  return `<div class="row fd-range"><span>${context?`<strong>${context}</strong><br>`:""}${label}</span>${filtered?clear:""}</div>
   ${reading}
   ${shown.map((p,n)=>post(p,n,state)).join("")||(reading?"":
     filtered?blank("No matching posts","Try a different search or clear the filters."):
     blank(f.Active?"Scan in progress":"No posts here yet",state.Live?"Newly collected LinkedIn and X posts will appear here.":"Your personal workspace collects posts from connected accounts."))}
   ${scoped.length>shown.length?control("more","Show more posts","",undefined,"btn fd-more"):""}`;
 }
 function stream(state,f) {
  return `<div class="fd-filters">
   <input type="search" aria-label="Search recent posts" value="${esc(ui.query)}" placeholder="Search posts, people or topics">
   ${menu("site","Network",{"":"Both networks",linkedin:"LinkedIn",x:"X"})}
   ${menu("scope","Filter posts",{"":"All posts",star:"Tier 1",network:"In network",new:"Outside network",opportunity:"Opportunities",media:"Media or links",pending:"Unanalyzed"})}
   ${menu("sort","Sort posts",{mix:"Network mix",recent:"Latest posts",seen:"Latest scans",priority:"Most urgent",rate:"Fastest rising",comments:"Most comments"})}
   </div><div id="fd-results">${posts(state,f)}</div>`;
 }
 function trends(f) {
  const rows=asList(f.Trends).filter(t=>t.Window===ui.window);
  const max=Math.max(1,...rows.map(t=>t.Authors));
  return `<div class="row fd-window"><h3>Topic momentum</h3><div class="fd-tabs" role="group" aria-label="Time window">${windows.map(w=>control("window",w,w,w===ui.window)).join("")}</div></div>
   <p class="sub">Two or more authors discussed each story. Growing stories gained authors and a larger share of the sample over the previous period. Select a story to see recent posts.</p>
   ${rows.length?`<div class="fd-table">
    <div class="fd-trend fd-label"><span>Topic</span><span>Authors</span><span>Prior authors</span><span>Posts</span></div>
    ${rows.map(t=>`<button class="fd-trend" data-feed="topic" data-value="${esc(t.Topic)}">
     <strong>${esc(t.Topic)} <small>${t.Growing?"Growing · +"+count(t.Authors-t.BeforeAuthors):"Active · Building a baseline"}</small><span class="fd-bar"><span style="width:${Math.round(100*t.Authors/max)}%"></span></span></strong>
     <b>${count(t.Authors)}</b><span>${t.PriorSample?count(t.BeforeAuthors):"–"}</span><span>${count(t.Posts)}</span>${icon("arrow")}</button>`).join("")}</div>`:
    blank("No trends for this window","Choose a longer window or try again after the next scan.")}`;
 }
 function discover(f) {
  const people=asList(f.Discover), authors=new Set(asList(f.Posts).map(p=>p.Profile));
  return `<h3>People beyond your network</h3><p class="sub">Authors and commenters seen in the last 90 days without a known connection or follow. Deep scans can visit up to three recurring profiles per day. Those visits may be visible.</p>
   ${people.length?`<div class="fd-table">${people.map((p,n)=>`<div class="fd-person flex">${avatar(name(p),n)}
    <div class="grow"><h3 class="flex">${badge(p.Site==="x")}${esc(name(p))} ${p.Star?icon("star"):""}</h3>
    <p>${esc(p.Reason)}</p><small>${plural(p.Count,"appearance")}</small></div>
    <div class="fd-person-actions">${p.Profile&&authors.has(p.Profile)?control("author","See posts",p.Profile,undefined,"link"):""}${link(p.Profile,"Profile",p.Site)}</div>
    </div>`).join("")}</div>`:blank("No new authors yet","Circle will surface people from outside your known network as it reads more posts.")}`;
 }
 function stopText(r) {
  const reason=String(r.Stop||"").trim();
  const labels=new Map([
   ["time limit","This pass reached its reading time limit."],
   ["item limit","This pass reached its entry limit."],
   ["size limit","This pass reached its data limit."],
   ["batch limit","This pass reached its scroll limit."],
   ["known or older posts","Recent batches contained only older or previously seen posts."],
   ["post window reached","Reached the target number of distinct post links."],
   ["continued window reached","Reached the target across passes. Repeated links count once."],
   ["end of feed","Reached the end of the available feed."],
   ["scroll stalled","The page stopped loading more posts."],
   ["no new entries","No more entries loaded."],
   ["agent finished","The agent finished the scan."],
   ["agent stopped","The agent stopped this scan."],
   ["agent unavailable","Waiting for a new navigation decision."],
   ["lane changed","The site switched feed views during the scan."]
  ]);
  const raw=reason.replace(/^Lane unavailable · /,"");
  const missing=raw.startsWith("Missing post links. ");
  const detail=raw.replace(/^Missing post links\. /,"");
  const fallback=detail.startsWith("lane fallback, ");
  const stop=fallback?detail.slice("lane fallback, ".length):detail;
  return (fallback||raw!==reason?"The requested view was unavailable. ":"")+
    (missing&&!r.Unlinked?"Some entries are read-only excerpts without verified post links. ":"")+(labels.get(stop)||stop)+
    (r.Unlinked?" "+count(r.Unlinked)+" without verified links. "+count(Math.min(40,r.Unlinked))+" saved for reading only.":"");
 }
 function duration(ms){
  return ms>0 ? (ms<1000 ? count(ms)+" ms" : count(Math.round(ms/100)/10)+" s") : "";
 }
 function scanRow(r) {
  const key=JSON.stringify([r.Site,r.When,r.Lane]);
  const open=ui.openScans.has(key);
  const title=lanes.get(r.Lane)||r.Lane;
  const actual=lanes.get(r.Actual)||r.Actual;
  const stopped=r.Failed || (r.Partial&&!r.Batches&&!r.Seen&&!r.Code);
  const label=stopped?"Stopped":r.Partial?"Partial":"";
  // A 0.14.0 archive has no timing or eligibility fields. Zero in those
  // imported records is missing data, not evidence that the site was empty.
  const detailed=!!(r.Code||r.Version||r.Tab||r.ElapsedMs||r.Returned||r.Actual);
  const origin=r.Scheduled?"Scheduled":r.RecoveryCheck?"Recovery check":"";
  const meta=[r.Deep?"Deep":"Quick",origin,when(r.When),duration(r.ElapsedMs)].filter(Boolean);
  const facts=[
   ["Requested view",title],["Visible view",actual],["Tab state",r.Tab],
   ["Total time",duration(r.ElapsedMs)],["Reading time",duration(r.ReadMs)],
   ["Reading batches",r.Batches?count(r.Batches):""],
   ["Verified links / target",r.Window?count(r.Covered||r.Seen)+" / "+count(r.Window):""],
   ["Adaptive depth",r.Adaptive?"Up to 120 · "+count(Math.max(0,r.Seen-80))+" extra links":""],
   ["Carried forward",r.Carried?plural(r.Carried,"archived post"):""],
   ["Added to sample",r.Carried?plural(r.Covered-r.Carried,"distinct link"):""],
   ["Unlinked excerpts",r.Unlinked?count(r.Unlinked):""],
   ["Entries returned",count(r.Returned)],["Eligible posts",count(r.Eligible)],["Newly archived",count(r.New)],
   ["Unseen post links",count(r.Fresh)],["Post links omitted",count(r.Skipped)],
   ["Stop code",r.Code],["Bridge version",r.Version]
  ].filter(([,v])=>v);
  return `<div class="fd-scan"><div><strong class="flex">${badge(r.Site==="x")}${channelName(r.Site)} · ${esc(title)}</strong>
   <small>${esc(meta.join(" · "))}</small></div><span>${count(r.Batches)}</span><span>${count(r.Seen)}</span><b>${count(r.New)}</b><span>${count(r.Known)}</span>
   <div class="fd-stop"><p class="sub">${label?`<span class="fd-hot">${label}</span> `:""}${r.Resumed?'<span class="fd-resumed">Resumed</span> ':""}${esc(stopText(r))}</p>
   ${detailed?`<button type="button" class="link" data-feed="scan-details" data-value="${esc(key)}" aria-expanded="${open}">${open?"Hide details":"Scan details"}</button>`:""}</div>
   ${detailed&&open?`<div class="fd-explain"><dl>${facts.map(([k,v])=>`<div><dt>${esc(k)}</dt><dd>${esc(v)}</dd></div>`).join("")}</dl>
    <p class="sub">Returned entries can include replies and your own posts. Eligible posts passed the archive checks, including posts already saved.</p></div>`:""}
  </div>`;
 }
 function coverage(state,f) {
  const scans=asList(f.Scans);
  const allowCopy=state.Live&&typeof f.Diagnostics==="string"&&f.Diagnostics.trim().length>0;
  return `<div class="row fd-cover-head"><h3>Recent scans</h3><div class="flex wrap">
   ${allowCopy?control("diagnostics","Copy diagnostics","",undefined,"btn"):""}${btn("go","Activity","activity","","activity")}</div></div>
   ${allowCopy?`<div id="fd-report" role="status"><p class="sub">Copy scan results and bridge status to your clipboard. Copying stays local.</p></div>`:""}
   <p class="sub">Each view is a sample. Quick scans aim for 12 LinkedIn or 40 X post links. Deep scans aim for 24 or 80. With a clear X analysis queue, Circle can read up to 120 when at least 10 of the last 20 links are new. A view can end sooner at familiar posts or the end of the feed. Excerpts without links never count toward the target.</p>
   <p class="sub">The summary uses the latest result for each view. Earlier attempts keep their original status. Seen counts links in that pass. Open Scan details for links carried forward.</p>
   <p class="sub">The Posts tab displays up to 400 recent items per network. Trends use the encrypted archive.</p>
   ${state.Jobs?.length?`<p class="fd-note">${icon("clock")} Working · ${esc(state.Jobs.join(", "))}</p>`:""}
   ${scans.length?`<div class="fd-table">
    <div class="fd-scan fd-label"><span>Source</span><span>Batches</span><span>Seen</span><span>New</span><span>Known</span></div>
    ${scans.map(scanRow).join("")}</div>`:
    blank("No scans recorded","Completed and partial scans will appear here.")}`;
 }
 async function copyDiagnostics(root,state,f) {
  // The Mac builds the allowlisted report. Never serialize the workspace,
  // raw scan rows, account configuration, or post objects to the clipboard.
  const text=f.Diagnostics;
  if(!state.Live || typeof text!=="string" || !text.trim())return;
  try {
   await navigator.clipboard.writeText(text);
   window.toast("Scan diagnostics copied.");
  } catch {
   const section=root.querySelector("#fd-report");
   if(!section?.isConnected)return;
   section.replaceChildren();
   const label=document.createElement("label"), area=document.createElement("textarea");
   label.textContent="Press ⌘C to copy the selected scan diagnostics.";
   area.readOnly=true;
   area.rows=5;
   area.value=text;
   label.append(area);
   section.append(label);
   area.focus();
   area.select();
  }
 }
 function reporting(f){
  const report=f.Reporting||{}, enabled=!!report.Enabled;
  return `<details class="fd-remote" ${ui.reportingOpen?"open":""}>
   <summary>Remote diagnostics <span>${enabled?"On":"Off · Optional"}</span></summary>
   <div class="fd-receiver">
   <p class="sub">Send stage and error codes, counts, versions and elapsed times for future scans to your own Railway receiver. Reports exclude scan history, posts, people, screenshots and credentials. Hosting may cost money.</p>
   ${enabled?`<p class="fd-origin">${esc(report.URL||"")}</p>
    <p class="sub" role="status">${esc(report.Status||"Awaiting the next scan.")}${report.Last?" · "+esc(when(report.Last)):""}</p>
    ${control("report-off","Disable and delete token","",undefined,"btn")}`:
    `<div class="fd-remote-inputs">
     <label>Receiver URL<input id="fd-origin" type="url" autocomplete="off" spellcheck="false" autocapitalize="off" placeholder="https://name.up.railway.app"></label>
     <label>Receiver token<input id="fd-token" type="password" autocomplete="off" spellcheck="false" autocapitalize="off" placeholder="Paste your receiver token"></label>
    </div>
    ${control("report-on","Enable remote diagnostics","",undefined,"btn")}`}
   </div>
  </details>`;
 }
 async function configureReceiver(root,state,f,clear) {
  if(saving||!state.Live||clear!==!!f.Reporting?.Enabled)return;
  const panel=root.querySelector(".fd-remote");
  if(!panel?.isConnected)return;
  const button=panel.querySelector("button");
  const token=panel.querySelector("#fd-token");
  let origin;
  if(!clear){
   const url=panel.querySelector("#fd-origin"), raw=url.value.trim();
   try{
    const parsed=new URL(raw);
    if(parsed.protocol!=="https:"||!/^https:\/\/[a-z\d](?:[a-z\d-]{0,61}[a-z\d])?\.up\.railway\.app\/?$/i.test(raw))throw Error();
    origin=parsed.origin;
   }catch{
    url.focus();
    window.toast("Use your Railway receiver’s address, such as https://name.up.railway.app.");
    return;
   }
   if(token.value.trim().length<32||token.value.trim().length>256){
    token.focus();
    window.toast("Enter a receiver token of 32 to 256 characters.");
    return;
   }
  }
  saving=true;
  button.disabled=true;
  ui.reportingOpen=true;
  try {
   // Read the password only when enabling. Clear the DOM immediately, even
   // while the Mac is waiting for the receiver. Never add it to view state.
   const completion=window.act("feedReporting",clear?{Clear:true}:{URL:origin,Secret:token.value.trim()});
   if(token)token.value="";
   if(await completion)window.toast(clear?"Remote diagnostics disabled. Token deleted.":"Remote diagnostics enabled for future scans.");
  } finally {
   if(token)token.value="";
   button.disabled=false;
   saving=false;
  }
 }
 function options(state,f) {
  const toggle=(key,label,text)=>`<label class="fd-option">
    <span><strong>${label}</strong><span class="sub">${text}</span></span>
    <input type="checkbox" role="switch" aria-label="${label}" data-option="${key}" ${f[key]?"checked":""} ${state.Live?"":"disabled"}></label>`;
  return `<h3>Feed preferences</h3><p class="sub">These settings apply to both quick and deep scans across LinkedIn and X. ${state.Live?"Switches save automatically.":"Switch to your personal workspace to change them."}</p>
   ${state.Live?`<div class="fd-table fd-routine"><div><strong>Daily scans · ${state.Config?.Auto?"On":"Off"}</strong>
    <p class="sub">Every 30 minutes from 7 AM to 11 PM local time, with a deep scan every 4 hours while Circle runs. Requires the matching version of Circle Bridge.</p></div>
    ${control("routine","Daily routine","",undefined,"link")}</div>`:""}
   <div class="fd-table">
    ${toggle("Enabled","Deep analysis","Send posts to OpenAI to identify viewpoints, conversations and new topics. API charges may apply without a daily spending cap. Deep scans can visit up to three recurring profiles per day. These visits may be visible.")}
    ${toggle("External","Read links and media","Include linked public articles, images, captions and available video frames in the analysis.")}
    ${toggle("Alerts","Mac alerts","Notify me about high-priority opportunities on posts from the past six hours. Circle may prepare a reply if there’s room on the daily review list.")}
   </div>
   ${state.Live?reporting(f):""}`;
 }

 function render(root,state) {
  const f=state.Feed||{}, key=JSON.stringify([state.Live,state.Config?.Account,state.Config?.XAccount]);
  if(!ui || ui.key!==key) ui={key,page:"posts",window:"24h",open:new Set(),openScans:new Set(),...clean()};
  if(alertID) {
   Object.assign(ui,clean(),{page:"posts"});
   if(asList(f.Posts).some(p=>p.ID===alertID)) ui.alert=alertID;
   else ui.sort="priority";
   alertID="";
  }
  const contents={posts:()=>stream(state,f),trends:()=>trends(f),discover:()=>discover(f),coverage:()=>coverage(state,f),options:()=>options(state,f)};
  root.innerHTML=`<div class="fd-page">${sync(state,f)}
   <div class="fd-tabs fd-pages" role="group" aria-label="Feed views">${Object.entries(pages).map(([k,v])=>control("page",v,k,k===ui.page)).join("")}</div>
   <section id="fd-content">${contents[ui.page]()}</section></div>`;
  const receiver=root.querySelector(".fd-remote");
  if(receiver)receiver.ontoggle=()=>{
   if(!receiver.isConnected)return;
   ui.reportingOpen=receiver.open;
   const token=receiver.querySelector("#fd-token");
   if(!receiver.open&&token)token.value="";
  };
  const update=()=>root.querySelector("#fd-results").innerHTML=posts(state,f);
  const redraw=()=>render(root,state);
  root.oninput=e=>{
   if(e.target.type!=="search") return;
   ui.query=e.target.value;
   ui.limit=20;
   update();
  };
  root.onchange=async e=>{
   const target=e.target;
   if(target.dataset.filter) {
    ui[target.dataset.filter]=target.value;
    ui.limit=20;
    update();
   } else if(target.dataset.option && !saving && state.Live) {
    const changed={...f,[target.dataset.option]:target.checked};
    saving=true;
    root.querySelectorAll("[data-option]").forEach(node=>node.disabled=true);
    try {
     if(!await window.act("feedOptions",{Auto:!!changed.Enabled,Enabled:!!changed.Alerts,Allow:!!changed.External}))target.checked=!target.checked;
    } finally {
     saving=false;
     if(root.isConnected)redraw();
    }
   }
  };
  root.onclick=async e=>{
   const b=e.target.closest("[data-feed]");
   if(!b || b.disabled)return;
   const value=b.dataset.value;
   switch(b.dataset.feed) {
    case "scan-details":
     if(ui.openScans.has(value))ui.openScans.delete(value);else ui.openScans.add(value);
     break;
    case "diagnostics":await copyDiagnostics(root,state,f);return;
    case "report-on":case "report-off":
     await configureReceiver(root,state,f,b.dataset.feed==="report-off");return;
    case "show-site":Object.assign(ui,clean(),{site:value,page:"posts"});main.scrollTop=0;break;
    case "review":window.reviewCard(value);return;
    case "routine":window.showRoutineSettings();return;
    case "page":ui.page=value;break;
    case "window":ui.window=value;break;
    case "topic":Object.assign(ui,clean(),{page:"posts",topic:value});main.scrollTop=0;break;
    case "author":Object.assign(ui,clean(),{page:"posts",author:value});main.scrollTop=0;break;
    case "reset":Object.assign(ui,clean());break;
    case "detail":if(ui.open.has(value))ui.open.delete(value);else ui.open.add(value);update();return;
    case "more":ui.limit+=20;update();return;
    case "analysis-retry":{
     const network=f.Networks?.[value];
     if(saving||!state.Live||state.Paused||!f.Enabled||!["linkedin","x"].includes(value)||
        !network?.RetryKey||network.RetryKey!==b.dataset.batch)return;
     saving=true;
     b.disabled=true;
     try { await window.act("feedRetry",{Site:value,ID:network.RetryKey}); }
     finally { saving=false; if(root.isConnected)redraw(); }
     return;
    }
    case "site-scan":
    case "scan":
     if(saving||f.Active||!state.Live||state.Paused)return;
     const params={Allow:value==="deep"};
     if(b.dataset.feed==="site-scan") {
      if(!["linkedin","x"].includes(value))return;
      const a=socialAccount(state.Config||{},value);
      if(!a.canScan || !a.active || a.mismatch)return;
      params.Site=value;
      params.Allow=true;
     }
     saving=true;
     root.querySelectorAll("[data-feed=scan],[data-feed=site-scan]").forEach(node=>node.disabled=true);
     try { await window.act("feedScan",params); }
     finally {
      saving=false;
      if(root.isConnected)redraw();
     }
     return;
   }
   redraw();
  };
 }
 window.renderFeed=render;
 window.openFeedAlert=()=>{
  // Native notifications can arrive after a cold start without the original ID.
  document.getElementById("fd-alert")?.remove();
  alertID=alertID || "*";
  window.go("feed");
 };
 window.showFeedAlert=data=>{
  if(!data || !data.title || !data.body)return;
  const alert=document.createElement("button");
  alert.type="button";alert.id="fd-alert";alert.setAttribute("aria-live","polite");
  const title=document.createElement("strong"),message=document.createElement("span");
  title.textContent=data.title;message.textContent=data.body;
  alert.append(title,message);
  alert.onclick=()=>{
   alert.remove();
   if(!s.Live)return;
   alertID=data.id;
   window.openFeedAlert();
  };
  clearTimeout(alertTimer);
  document.getElementById("fd-alert")?.remove();
  document.body.append(alert);
  alertTimer=setTimeout(()=>alert.remove(),9000);
 };
})();
