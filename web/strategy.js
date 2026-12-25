(() => {
  "use strict";
  const esc = v => String(v ?? "").replace(/[&<>"']/g, x => ({"&":"&amp;", "<":"&lt;", ">":"&gt;", '"':"&quot;", "'":"&#39;"}[x]));
  const date = v => new Date(v).toLocaleDateString("en-US", {month:"short", day:"numeric"});
  const platform = n => n === "threads" ? "Threads" : n === "x" ? "X" : "LinkedIn";
  const tabs = ["Today", "Post history", "Opinions", "Experiments"];
  const switcher = (name, labels, selected) => `<div class="channels">${labels.map((label,i) =>
    `<button data-brief="${name}" data-i="${i}" aria-pressed="${i === selected}">${esc(label)}</button>`).join("")}</div>`;
  const btn = (action, i, label, primary=false) =>
    `<button class="btn${primary?" primary":""}" data-brief="${action}" data-i="${i}">${esc(label)}</button>`;
  const ext = (url, text="View original") => /^https:\/\//.test(url) ?
    `<button class="link" data-a="url" data-val="${esc(url)}">${esc(text)} ↗</button>` : "";
  let tab=0, channel=0, workspace, query="", draft="";

  window.renderStrategy = function(root, s) {
    if (s.Live!==workspace) {
      tab=channel=0; query=draft=""; workspace=s.Live;
    }
    const v=s.Strategy || {};
    const priorities=v.Priorities||[], radar=v.Radar||[], memory=v.Memory||[], forecasts=v.Revisit||[];
    const opinions=v.Opinions||[], proposed=v.Candidates||[];
    const network=channel ? "x" : "";
    const comparisons=(v.Experiments||[]).filter(x=>x.Network===network);
    const source = p => s.Live ? ext(p.URL) : "";
    const header = `<div class="stg-bar">${switcher("tab",tabs,tab)}</div>`;
    const redraw = () => window.renderStrategy(root,s);

    function today(){
      const cards=priorities.slice(0,3).map((p,i)=>`<button class="stg-rank" title="Priority out of 99" data-brief="review" data-i="${i}">
        <b>${p.Score}</b><span class="grow"><strong>${esc(p.Title)}</strong><small>${esc(p.Why)}</small></span>
        <span class="sub">${esc(p.Channel)} &nbsp; ›</span></button>`).join("");
      const topics=radar.map((r,i)=>{
        const counts=[r.Earlier,r.Previous,r.Recent], peak=Math.max(...counts,1);
        return `<article class="stg-card">
          <div class="row"><strong>${esc(r.Topic)}</strong><span class="tag">${r.Rising?"Accelerating":r.Coverage[1]?"Growing":"Active"}</span></div>
          <div class="stg-spark" aria-label="Distinct authors per 24 hours">
            ${counts.map((n,j)=>`<div><i style="height:${Math.round(n/peak*28)+1}px"></i>${r.Coverage[2-j] ? n : "–"}</div>`).join("")}
            <span class="sub">${r.Recent} authors in 24h<br>${r.Coverage[1] && r.Coverage[2] ? "Acceleration "+(r.Acceleration>0?"+":"")+r.Acceleration : "Building a baseline"}</span>
          </div>
          <p>${esc(r.Question)}</p>
          ${ext(r.NewsURL,r.News)}
          <details><summary>See the evidence</summary>
            <p class="sub">Authors sampled, oldest first · ${[...r.Coverage].reverse().join(" / ")}. Acceleration measures the change in growth between periods.</p>
            ${(r.Evidence||[]).map(p=>`<p><b>${esc(p.Author)} · ${date(p.When)}</b><br>${esc(p.Text)} ${source(p)}</p>`).join("")}
          </details>${btn("angle",i,"Draft a counterpoint")}
        </article>`;
      }).join("");
      const followups=forecasts.map((r,i)=>`<div class="stg-card">
        <div class="sub">${platform(r.Post.Network)} · ${r.Days} days ago &nbsp; ${source(r.Post)}</div>
        <p>${esc(r.Post.Body)}</p>${ext(r.StoryURL,r.Story)}
        <div class="stg-buttons">${btn("follow",i,"Revisit this prediction")}</div>
      </div>`).join("");
      return `<section class="stg-lead">
        <div class="eyebrow">Your 30-second brief</div>
        <h2>${esc(v.Headline)}</h2><div>${esc(v.Detail)}</div>
        ${(v.Learning||[]).map(t=>`<p>${esc(t)}</p>`).join("")}
      </section>
      <div class="row"><h3>Review first</h3>${btn("all",0,"Daily review · "+priorities.length)}</div>
      ${cards||'<p class="sub">Your review list is clear.</p>'}
      <h3>Topic radar</h3>
      <p class="sub">Each bar counts distinct public authors across LinkedIn and X in a 24-hour window, oldest first. A dash means no coverage.</p>
      <div class="stg-grid">${topics||'<p>Waiting for two people to start a growing discussion in 24 hours.</p>'}</div>
      ${followups?' <h3>What changed since your prediction?</h3><div class="stg-grid">'+followups+'</div>':""}`;
    }
    function posts(){
      const term=query.trim().toLowerCase();
      return memory.map((p,i)=>{
        const topics=(p.Topics||[]).join(" · ");
        if(![platform(p.Network),topics,p.Body].join(" ").toLowerCase().includes(term))return "";
        return `<article class="stg-card">
          <div class="sub">${platform(p.Network)} · ${date(p.Published)} ${p.Public?"":"· Visibility unverified"} &nbsp; ${source(p)}</div>
          <p>${esc(p.Body)}</p><div class="sub">${esc(topics)}</div>
          ${p.Public?`<div class="stg-buttons"><label>Image humor <select data-humor="${i}">
            ${["","dry","absurd"].map((n,j)=>`<option value="${n}"${(p.Humor||"")===n?" selected":""}>${["Unlabeled","Dry","Absurd"][j]}</option>`).join("")}
          </select></label> ${btn("adapt",i,"New angle")}</div>`:""}
        </article>`;
      }).join("")||'<p class="sub">No matching posts yet.</p>';
    }
    function history(){
      return `<h3>Publishing memory</h3><p class="sub">Search up to a year of your own posts by excerpt, topic or network. Label image humor to compare the results.</p>
        <input type="search" value="${esc(query)}" placeholder="Search posts" aria-label="Search posts" data-find>
        <div class="stg-grid" data-posts>${posts()}</div>`;
    }
    function library(){
      const items=(rows,pending)=>rows.map((o,i)=>`<div class="stg-card">
        <div class="sub">${o.Source?"From your post":"Added by you"} · ${date(o.When)} ${source(o)}</div>
        <p>${esc(o.Text)}</p><div class="stg-buttons">
        ${pending?btn("accept",i,"Confirm opinion",true)+btn("dismiss",i,"Dismiss"):btn("forget",i,"Remove")}
        </div></div>`).join("");
      return `<h3>Opinions for public writing</h3>
        <p class="sub">Saved opinions guide related drafts.</p>
        <textarea rows="3" maxlength="320" placeholder="Write a viewpoint in English" aria-label="Public opinion" data-opinion>${esc(draft)}</textarea>
        ${btn("save",0,"Save opinion",true)}
        ${proposed.length?' <h3>Confirm these suggestions</h3><div class="stg-grid">'+items(proposed,true)+'</div>':""}
        <h3>Confirmed · ${opinions.length}</h3><div class="stg-grid">${items(opinions,false)}</div>`;
    }
    function experiments(){
      const lead=channel?"likes per 1,000 views":"reactions per 1,000 impressions";
      const active=comparisons.find(x=>x.Active);
      return `<div class="row"><h3>Small experiments</h3>${switcher("channel",["LinkedIn","X"],channel)}</div>
        <p class="sub">Median ${lead} per public post. We compare the last eight weeks or the time since a test began, whichever is shorter.</p>
        <p>${active?"Running · "+esc(active.Title)+". Starting another comparison replaces this one.":"Try one variable at a time."}</p>
        <div class="stg-grid">${comparisons.map((x,i)=>`<article class="stg-card">
          <div class="row"><strong>${esc(x.Title)}</strong><span class="sub">${x.Active?"Running":"History"} · ${date(x.Start)}</span></div>
          <div class="stg-arms">${x.Arms.map(a=>`<div>${esc(a.Name)}<strong>${a.Median==null?"–":a.Median.toFixed(1)}</strong><small>${a.Measured} of ${a.Posts} measured</small></div>`).join("")}</div>
          <p>${esc(x.Note)}</p>
          ${x.Kind==="humor"?'<p class="sub">Label dry or absurd images in Post history.</p>':""}
          ${x.Kind==="format"?'<p class="sub">Short means under '+(channel?25:100)+' words.</p>':""}
          ${btn("test",i,x.Active?"Stop test":active?"Switch test":"Start test",x.Active)}
        </article>`).join("")}</div>`;
    }
    root.innerHTML=`<div class="stg">${header}${[today,history,library,experiments][tab]()}</div>`;
    window.offerPerspective(root.querySelector("[data-opinion]"),s,"opinion");
    root.oninput=e=>{
      if(e.target.matches("[data-find]")){query=e.target.value;root.querySelector("[data-posts]").innerHTML=posts();}
      if(e.target.matches("[data-opinion]"))draft=e.target.value;
    };
    root.onchange=e=>{
      if(e.target.matches("[data-humor]")) window.act("strategyHumor",{ID:memory[e.target.dataset.humor].ID,Kind:e.target.value});
    };
    root.onclick=async e=>{
      const b=e.target.closest("[data-brief]");
      if(!b||b.disabled)return;
      const i=Number(b.dataset.i), action=b.dataset.brief;
      if(action==="tab"){tab=i;redraw();return;}
      if(action==="channel"){channel=i;redraw();return;}
      if(action==="all")return window.go("today");
      if(action==="review")return window.reviewCard(priorities[i].ID);
      if(action==="angle"){
        const r=radar[i];
        return window.makePost({title:r.Question.split("?")[0]+"?",summary: [r.Question,r.News].filter(Boolean).join("\n"),url:r.NewsURL,source:"Topic radar"});
      }
      if(action==="follow"){
        const r=forecasts[i];
        return window.makePost({title:"Revisiting my prediction"+(r.Subject?" about "+r.Subject:""),summary:"My earlier post · "+r.Post.Body+"\n"+(r.Story?"New evidence to consider · "+r.Story:"What evidence would change this prediction? Keep the outcome open."),url:r.StoryURL||(s.Live?r.Post.URL:""),source:"Publishing memory"});
      }
      if(action==="adapt"){
        const p=memory[i];
        return window.makePost({title:"Another angle on "+(p.Topics?.[0]||"an earlier post"),summary:"Explore a fresh angle without repeating my earlier post. "+p.Body,url:s.Live?p.URL:"",source:"Publishing memory"});
      }
      b.disabled=true;
      try{
        if(action==="save"){
          const original=draft;
          draft="";
          if(!await window.act("strategyOpinion",{Text:original}))draft=original;
        }
        if(action==="accept"||action==="dismiss")await window.act(action==="accept"?"strategyAccept":"strategyDismiss",{ID:proposed[i].ID,OtherID:proposed[i].Source});
        if(action==="forget")await window.act("strategyForget",{ID:opinions[i].ID});
        if(action==="test")await window.act("strategyExperiment",{Network:network,Kind:comparisons[i].Active?"":comparisons[i].Kind});
      }finally{b.disabled=false;}
    };
  };
})();
