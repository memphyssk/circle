(() => {
  "use strict";
  const esc = v => String(v ?? "").replace(/[&<>"']/g, ch=>({"&":"&amp;","<":"&lt;",">":"&gt;",'"':"&quot;","'":"&#39;"}[ch]));
  const date = at => at?new Date(at).toLocaleDateString("en-US",{month:"short",day:"numeric",year:"numeric"}):"";
  const groups = [
    ["Writers",["voice","expert","bridge","project"]],
    ["Engagement",["up","down","untapped"]],
    ["Topics",["early","gap"]],
    ["Employers",["moves","orggap"]]
  ];
  const names={voice:"Rising voice",expert:"Emerging expertise",bridge:"Topic bridge",project:"New project",up:"More engagement",down:"Less engagement",untapped:"Shared interest",early:"Ahead of the news",gap:"Writing gap",moves:"Employer changes",orggap:"Outreach gap"};
  const help=[
    "Rising voices add two or more posting days to an existing baseline. Expertise candidates write on a subject on three or more days and cover it on at least half their posting days. Bridges write separately on topics with distinct audiences of writers. These patterns suggest whom to ask for a perspective.",
    "Compare days with incoming messages and direct responses across sources observed in both windows. Group chats and undated replies stay out. A change of two days qualifies. Shared interests come from your public writing and a contact’s posts when no direct exchange appears in 90 days.",
    "Early discussions require two authors at least six hours ahead of a matching story in the loaded sample. Writing gaps require three authors discussing a subject absent from your recorded public posts over 28 days. A shared subject can include different stories.",
    "Employer changes require two contacts whose listed company changed to the same destination across LinkedIn exports within 180 days. Dates show when Circle detected a change. An outreach gap means at least half of three or more contacts have no recorded exchange in 90 days."
  ];
  const missing=[
    "Check your feed to collect dated public posts. Rising voices need activity in both periods.",
    "Circle needs dated incoming activity to compare changes. Shared interests also require your public posts.",
    "Refresh industry news, your public posts and your feed to compare the timing and subjects.",
    "Import Connections from LinkedIn and repeat with a later export to compare employers."
  ];
  const action=(key,value,title,cls="btn")=>`<button class="${cls}" data-a="${key}" data-val="${esc(value)}">${esc(title)}</button>`;
  let pending="";
  const sessions=new Map();
  window.openIntelOffer=id=>{pending=id;window.go("intel")};
  window.renderIntel=(root,s)=>{
    const v=s.Intel||{},rows=v.Signals||[], people=new Map((s.People||[]).map(p=>[p.ID,p]));
    const u=sessions.get(s.Live)||{tab:0,kind:"",open:new Set(),q:""};
    sessions.set(s.Live,u);
    const target=pending;
    if(target){
      pending="";
      const r=rows.find(r=>r.ID===target);
      if(r){u.tab=groups.findIndex(g=>g[1].includes(r.Kind));u.kind=r.Kind;u.open.add(r.ID);u.q=""}
    }
    const all=groups[u.tab][1],filtered=rows.filter(r=>all.includes(r.Kind));
    const count=kind=>filtered.filter(r=>!kind||r.Kind===kind).length;
    const pick=(cmd,key,text,selected)=>`<button data-intel="${cmd}" data-key="${key}" aria-pressed="${selected}">${esc(text)}</button>`;
    const evidence=e=>{
      const contact=people.get(e.Person);
      const url=s.Live&&/^https:\/\//.test(e.URL)?action("url",e.URL,"Open source ↗","link"):"";
      const who=contact?action("person",contact.ID,contact.Name,"link"):esc(e.Name);
      return `<li><div class="in-line">${who}<small>${esc([e.Source,date(e.At)].filter(Boolean).join(" · "))}</small>${url}</div>${e.Text?`<p>${esc(e.Text)}</p>`:""}</li>`;
    };
    const card=r=>{
      const person=people.get(r.Person),proof=r.Proof||[],post=proof.find(e=>e.Item&&e.Person===r.Person);
      const canReply=post&&(!s.Live||(post.Source==="X"?s.Config?.XAccount:s.Config?.Account));
      const delta=r.Current-r.Previous;
      const evidenceOpen=u.open.has(r.ID);
      const button=(key,title,cls="btn")=>`<button data-intel="${key}" data-key="${r.ID}" class="${cls}">${title}</button>`;
      const metric=r.Metric?`<div class="in-metric"><small>${esc(r.Metric)}</small>
        <strong>${r.Previous} → ${r.Current}</strong>
        <span>${delta>0?"+":""}${delta} days</span></div>`:"";
      return `<article class="in-card" data-row="${r.ID}">
        <div class="in-line"><span class="in-kind ${r.Kind==="down"||r.Kind.endsWith("gap")?"in-quiet":""}">${esc(names[r.Kind])}</span>
          <small>${date(Math.max(0,...proof.map(p=>p.At)))}</small>
        </div>
        <div class="in-body"><div>
          <h3>${person?.Star?"★ ":""}${esc(r.Title)}</h3><p>${esc(r.Detail)}</p>
        </div>${metric}</div>
        <details data-proof="${r.ID}" ${evidenceOpen?"open":""}><summary>Evidence · ${proof.length} ${proof.length===1?"example":"examples"}</summary>
          <ul>${proof.map(evidence).join("")}</ul>
        </details>
        <div class="in-line">
          ${canReply?action(post.Source==="X"?"suggestX":"suggest",post.Item,"Draft comment"):""}
          ${["early","gap"].includes(r.Kind)?button("angle","Draft a post"):""}
          ${person?.Profile?action("outreach",r.Person,"Write a message"):""}
          ${person?action("person",r.Person,"Contact","link"):""}
          ${person&&!person.Star?action("star",r.Person,"☆ Tier 1","link"):""}
          ${button("snooze","Hide for 14 days","in-snooze")}
        </div>
      </article>`;
    };
    const empty=()=>`<div class="in-empty"><strong>${u.q?"No matches for this search":"No current matches"}</strong><p>${u.q?"Try another name or topic.":esc(missing[u.tab])}</p>
       ${u.q?"":action("go",u.tab===3?"settings":"activity",u.tab===3?"Open settings":"Check sources")}</div>`;
    const list=()=>{
      const query=u.q.toLowerCase().trim();
      const result=filtered.filter(r=>(!u.kind||r.Kind===u.kind)&&[r.Title,r.Detail,...(r.Proof||[]).map(p=>p.Name)].join(" ").toLowerCase().includes(query));
      return result.map(card).join("")||empty();
    };
    const stat=(v,text)=>`<div><b>${v||0}</b><span>${text}</span></div>`;
    const coverage=(label,arr)=>`<div><span>${label}</span><b>${arr?.[1]||"–"} → ${arr?.[0]||"–"}</b></div>`;
    root.innerHTML=`<section class="in-panel">
      <div class="in-head"><div class="in-line"><strong>Observed in your network</strong><small>Past 28 days</small></div>
       <div class="in-stats">${stat(v.Authors,"writers")}${stat(v.Posts,"public posts")}${stat(v.Own,"your posts")}
        ${coverage("Posting days",v.WritingDays)}${coverage("Incoming days",v.IncomingDays)}</div>
       <small>Previous 14 days → latest 14 days. A dash means no observations.</small>
      </div>
      <div class="in-line in-nav"><div class="channels">${groups.map(([name,kinds],i)=>pick("tab",i,name+" · "+rows.filter(r=>kinds.includes(r.Kind)).length,u.tab===i)).join("")}</div>
      ${v.Snoozed?`<button class="link" data-intel="reset">Restore hidden · ${v.Snoozed}</button>`:""}</div>
      <div class="in-filters">${["",...all].map(k=>pick("kind",k,(names[k]||"All")+" "+count(k),u.kind===k)).join("")}
       <input type="search" placeholder="Find a person or topic" aria-label="Search intelligence" value="${esc(u.q)}" data-search></div>
      <details class="in-method"><summary>How Circle found these patterns</summary>
       <p>${esc(help[u.tab])}</p>
       <p>${v.People||0} unmuted contacts · ${v.Connected||0} with exchanges in 90 days · ${v.Imports||0} imported contacts · ${v.News||0} loaded stories in 14 days · ${v.Excluded||0} undated or future public posts skipped.</p>
       <p>Each day is a 24-hour interval counted back from now. Results use retained observations. Gaps in imports or feed coverage can change comparisons. Up to 12 results are shown per category.</p>
      </details>
      <div class="in-list">${list()}</div></section>`;
    const reset=()=>window.renderIntel(root,s);
    root.oninput=e=>{if(e.target.matches("[data-search]")){u.q=e.target.value;root.querySelector(".in-list").innerHTML=list()}};
    root.onclick=e=>{
      const ctrl=e.target.closest("[data-intel]");
      if(!ctrl){
        const detail=e.target.closest("[data-proof] > summary")?.parentElement;
        if(detail){if(detail.open)u.open.delete(detail.dataset.proof);else u.open.add(detail.dataset.proof)}
        return;
      }
      const {intel:cmd,key}=ctrl.dataset;
      if(cmd==="tab"){u.tab=Number(key);u.kind=u.q="";reset();return}
      if(cmd==="kind"){u.kind=key;reset();return}
      if(cmd==="reset"){window.act("intelReset");return}
      const r=rows.find(v=>v.ID===key);if(!r)return;
      if(cmd==="snooze"){window.act("intelSnooze",{ID:r.ID});return}
      if(cmd==="angle"){
        const article=r.Kind==="early"?r.Proof[2]:null;
        window.makePost({title:r.Topic,summary:article?.Text||"Explore a practical question on "+r.Topic+".",source:article?.Source||"Network topic",url:article?.URL||""});
      }
    };
    if(target){
      const node=[...root.querySelectorAll("[data-row]")].find(n=>n.dataset.row===target);
      if(node){node.classList.add("in-focus");node.scrollIntoView({block:"center"})}
    }
  };
})();
