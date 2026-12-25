/* Private conversations never enter public draft text. All local actions
   return through the same Mac review ledger. */
(() => {
  "use strict";
  const byWorkspace = new Map();
  const esc = s => String(s ?? "").replace(/[&<>"']/g, c=>({"&":"&amp;","<":"&lt;",">":"&gt;",'"':"&quot;","'":"&#39;"})[c]);
  const stamp = ts => ts ? new Date(ts).toLocaleDateString("en-US",{month:"short",day:"numeric",year:"numeric"}) : "";
  const btn = (cmd,text,id="",cls="",disabled=false)=>`<button type="button" data-rel="${cmd}" data-id="${esc(id)}" class="${cls||'btn'}" ${disabled?'disabled':''}>${esc(text)}</button>`;
  const hint = msg=>`<div class="rl-empty">${esc(msg)}</div>`;
  const mark = name=>`<span class="avatar c0">${esc(name.trim().split(/\s+/).slice(0,2).map(x=>x[0]||'').join('').toUpperCase())}</span>`;
  const source = (s,url)=>s.Live && /^https:\/\//.test(url)?`<button type="button" data-a="url" data-val="${esc(url)}" class="link">Open source ↗</button>`:"";
  const directions={out:"You wrote",in:"They wrote",event:"Event",post:"Public post",update:"Update",promise:"Your reminder"};
  function direction(e){return directions[e.Direction]||"Update"}
  window.renderRelations=(root,s)=>{
    const data=s.Relations||{}, people=data.People||[], signals=data.Signals||[], pairs=data.Pairs||[];
    const saved=new Map((s.People||[]).map(p=>[p.ID,p]));
    const rows=new Map(people.map(p=>[p.ID,p]));
    const ui=byWorkspace.get(s.Live)||{tab:"inbox",filter:"open",id:"",query:"",topic:""};
    byWorkspace.set(s.Live,ui);
    const choose = (pid,display)=>btn("person",display||rows.get(pid)?.Name||"Contact",pid,"link");
    const ctl = (k,label)=>`<button type="button" aria-pressed="${ui.tab===k}" data-rel="tab" data-id="${k}">${label}</button>`;
    const ch = (id,kind,label,detail)=>`<button class="rl-kpi" type="button" data-rel="filter" data-id="${kind}" aria-pressed="${ui.tab==='inbox'&&ui.filter===kind}">
      <span>${label}</span><strong>${id||0}</strong><small>${detail}</small></button>`;
    const status=id=>esc((s.Cards||[]).find(c=>c.ID===id)?.Status || "earlier draft");
    function inbox(){
      const buckets={open:"Needs attention",question:"Awaiting a reply",promise:"Commitments",opportunity:"Opportunities",quiet:"Reconnect",done:"Resolved"};
      const list=signals.filter(e=>ui.filter==="done"?e.Done:!e.Done&&(ui.filter==="open"||ui.filter===e.Kind));
      function item(e){
        const p=saved.get(e.Person);
        if(!p) return "";
        return `<article class="rl-item">
          <div class="row"><div class="flex">${mark(p.Name)}${choose(p.ID,p.Name)}${p.Star?'<span class="rl-star">★</span>':''}
           <span class="rl-tag ${e.Kind}">${esc(e.Label)}</span></div><small>${stamp(e.At)}</small></div>
          <p>${esc(e.Text)}</p>
          <div class="rl-flex"><small>${esc(e.Source)}</small>${source(s,e.URL)}
           ${e.Due?`<strong class="rl-due">Suggested due date · ${esc(e.Due)}</strong>`:""}
           <div class="spacer"></div>
           ${btn("resolve",e.Done?"Reopen":e.Kind==="promise"?"Mark done":"Dismiss",e.ID,"link")}
           ${p.Profile&&!p.Muted&&!e.Done&&(e.Kind!=="question"||e.Source==="LinkedIn")?btn("follow","Draft a message",e.ID):""}
          </div>
        </article>`
      }
      return `<div class="rl-metrics">
        ${ch(data.Open,"promise","Commitments","Yours and theirs")}
        ${ch(data.Opportunities,"opportunity","Opportunities","Past three weeks")}
        ${ch(data.Quiet,"quiet","Quiet contacts","Past their interval")}
        <button type="button" class="rl-kpi" data-rel="tab" data-id="people"><span>Two-way exchanges</span><strong>${data.Mutual||0}</strong><small>Contacts in 90 days</small></button>
      </div>
      ${data.Unanswered?btn("filter","Awaiting a reply · "+data.Unanswered,"question","link"):""}
      <div class="row"><h3>${buckets[ui.filter]} · ${list.length}</h3>
       <select id="rl-filter" aria-label="Filter relationship signals">${Object.entries(buckets).map(([k,v])=>`<option value="${k}" ${ui.filter===k?"selected":""}>${v}</option>`).join("")}</select></div>
      ${list.length?`<div class="rl-list">${list.slice(0,ui.limit||40).map(item).join("")}</div>${list.length>(ui.limit||40)?btn("more","Show more"):""}`:hint(ui.filter==="open"?"There are no open signals. Add a reminder in Timeline or refresh your accounts in Activity.":"There are no matching signals.")}`
    }
    function history(){
      const filtered=people.filter(p=>[p.Name,saved.get(p.ID)?.Profile,saved.get(p.ID)?.Email,saved.get(p.ID)?.XProfile].join(" ").toLowerCase().includes(ui.query.toLowerCase()));
      const person=filtered.find(p=>p.ID===ui.id)||filtered[0];
      const list=filtered.slice(0,80);
      if(person && !list.includes(person))list.unshift(person);
      const sidebar=`<div><input id="rl-search" placeholder="Find a person" aria-label="Find a person" value="${esc(ui.query)}">
      <div class="rl-people">${list.map(p=>`<button type="button" data-rel="select" data-id="${esc(p.ID)}" aria-pressed="${person.ID===p.ID}">
      <span>${p.Star?"★ ":""}${esc(p.Name)}</span><small>${esc(p.Status)} · ${p.In} in / ${p.Out} out</small></button>`).join("")}</div>
      ${filtered.length>80?'<small>Search for people beyond this list.</small>':''}</div>`;
      if(!person)return `<div class="rl-split">${sidebar}${hint("No matching contacts.")}</div>`;
      const p=saved.get(person.ID);
      const events=(person.Timeline||[]).map(e=>`<li>
        <div class="rl-flex"><strong>${esc(direction(e))}</strong><small>${esc(e.Source)}</small><div class="spacer"></div><small>${e.Approx?"Seen ":""}${stamp(e.At)}</small></div>
        <p>${esc(e.Text)}</p>${source(s,e.URL)}${e.Source==="Manual"?btn("remove","Remove entry",e.ID,"link"):""}
      </li>`).join("");
      return `<div class="rl-split">${sidebar}<section data-person="${esc(person.ID)}">
       <div class="rl-summary"><div class="row"><h3>${esc(person.Name)}</h3><span class="rl-tag">${esc(person.Status)}</span></div>
        <p>${person.Last?"Last exchange · "+stamp(person.Last):"No direct exchange observed"}</p>
        <div class="rl-bars"><i style="flex:${person.In}"></i><i style="flex:${person.Out}"></i></div>
        <p>${person.In} incoming · ${person.Out} outgoing in 90 days</p>
        <small>Quiet after ${person.Interval} days without a conversation. A post or event alone does not count.</small></div>
       <details class="rl-add" ${ui.memo?"open":""}><summary>Add a reminder or interaction</summary>
         <div class="rl-flex"><select id="rl-kind" aria-label="Entry type">
          <option value="promise">My reminder</option><option value="in">They wrote</option><option value="out">I wrote</option><option value="event">Meeting</option>
         </select><input type="date" aria-label="Interaction date" id="rl-date" max="${esc(s.Day)}" value="${esc(s.Day)}"></div>
         <textarea maxlength="480" rows="3" id="rl-text" aria-label="Entry text" placeholder="I’ll send the deck tomorrow."></textarea>
         ${btn("save","Save entry",p.ID,"btn primary")}
       </details>
       ${person.Topics?.length?`<p class="sub">Recent topics · ${esc(person.Topics.join(" · "))}</p>`:""}
       <ol class="rl-history">${events||hint("No recent history. Add an interaction or refresh your sources.")}</ol>
      </section></div>`
    }
    function intros(){
      const available=(s.People||[]).filter(p=>p.Profile&&!p.Muted&&p.Profile!==s.Config?.Account);
      const options=available.map(p=>`<option value="${esc(p.ID)}">${esc(p.Name)} · ${esc(p.Profile.split('/').filter(Boolean).pop())}</option>`).join("");
      function pair(v){
        function party(p){
          return `<div class="rl-party"><div class="flex">${mark(p.Name)}${choose(p.ID,p.Name)}</div>
          <div class="rl-flex"><small>${p.Yes?'Permission recorded · '+stamp(p.Yes):p.Ask?'Request · '+status(p.Ask):'Permission needed'}</small>${source(s,p.Evidence)}</div>
          ${p.Introduction?`<small>Introduction · ${status(p.Introduction)}</small>`:""}
          <div class="rl-flex">${!p.Yes&&!p.Ask?btn("ask","Draft request",p.ID):""}
          ${btn("consent",p.Yes?"Withdraw permission":"Record permission",p.ID,"link")}</div>
          </div>`
        }
        return `<article class="rl-intro" data-pair="${esc(v.ID)}">
          <div class="row"><h3>${esc(v.Topic)}</h3>${btn("decline","Dismiss",v.A.ID,"link")}</div>
          <div class="rl-parties">${party(v.A)}${party(v.B)}</div>
          <div class="rl-flex"><small>${v.Manual?"Your selection":"Shared public topic"} · ${Number(!!v.A.Yes)+Number(!!v.B.Yes)} of 2 permissions</small>
          <div class="spacer"></div>${v.A.Introduction?btn("today","Review activity",v.ID):btn("join","Draft both introductions",v.A.ID,"btn primary",!(v.A.Yes&&v.B.Yes))}</div>
        </article>`
      }
      return `<h3>Introductions</h3>
       <p class="sub rl-caption">Permission to share each profile lasts 30 days.</p>
       ${available.length>=2?`<details class="rl-add"><summary>Choose two contacts</summary>
        <div class="rl-flex"><select id="rl-one" aria-label="First contact"><option value="">First contact</option>${options}</select><select id="rl-two" aria-label="Second contact"><option value="">Second contact</option>${options}</select></div>
        <input id="rl-topic" maxlength="90" placeholder="Shared interest" aria-label="Shared interest">${btn("pair","Create introduction")}</details>`:""}
       ${pairs.length?pairs.map(pair).join(""):hint("No suggested pair yet. Add LinkedIn contacts and refresh their public posts, or choose two contacts above.")}`
    }
    function map(){
      const groups=new Map();
      for(const person of people)for(const topic of person.Topics||[]){
        if(!groups.has(topic))groups.set(topic,[]);
        groups.get(topic).push(person);
      }
      if(!groups.size)return hint("Refresh public posts to see where your contacts’ interests overlap.");
      const topics=[...groups].sort((a,b)=>b[1].length-a[1].length||a[0].localeCompare(b[0]));
      if(!groups.has(ui.topic))ui.topic=topics[0][0];
      const selected=groups.get(ui.topic);
      const links=selected.filter(p=>p.Topics.length>1);
      const ranked=[...links,...selected.filter(p=>p.Topics.length===1)];
      const shown=ranked.slice(0,7);
      const box=shown.length*60;
      const lines=shown.map((p,i)=>`<path d="M 0 ${box/2} C 60 ${box/2} 45 ${i*60+30} 100 ${i*60+30}"/>`).join("");
      return `<h3>Shared interests</h3><p class="sub rl-caption">Select a subject to see people who discussed it publicly in the past 90 days. Lines show interests, without implying that anyone knows each other.</p>
      <div class="rl-flex rl-topics">${topics.map(([name,ps])=>`<button type="button" data-id="${esc(name)}" data-rel="topic" aria-pressed="${ui.topic===name}">${esc(name)} · ${ps.length}</button>`).join("")}</div>
      <div class="rl-map">
        <div class="rl-hub"><strong>${esc(ui.topic)}</strong><span>${selected.length} contacts · ${links.length} across topics</span></div>
        <svg preserveAspectRatio="none" viewBox="0 0 100 ${box}" height="${box}" width="100%" aria-hidden="true">${lines}</svg>
        <div>${shown.map(p=>`<button type="button" data-rel="person" data-id="${esc(p.ID)}">${mark(p.Name)}<div class="grow"><strong class="one">${esc(p.Name)}</strong><small class="one">${esc(p.Topics.filter(k=>k!==ui.topic).join(", ")||p.Status)}</small></div>›</button>`).join("")}</div>
      </div>
      ${ranked.length>7?`<div class="rl-flex rl-caption">${ranked.slice(7).map(p=>choose(p.ID)).join("")}</div>`:""}
      <h3>Coverage gaps</h3><p class="sub rl-caption">${people.filter(p=>!p.Topics?.length).length} people have no recent public topic. These subjects have just one observed voice.</p>
      <div class="rl-flex">${topics.filter(([,ps])=>ps.length===1).map(([name])=>btn("topic",name,name)).join("")||'<small>No single-person subjects yet.</small>'}</div>`
    }
    root.innerHTML=`<section class="rl"><div class="rl-head"><h2>Connections</h2><div class="channels">${ctl("inbox","Follow-ups")}${ctl("people","Timeline")}${ctl("pairs","Introductions")}${ctl("map","Map")}</div></div>
      ${people.length?({inbox,people:history,pairs:intros,map})[ui.tab]():hint("Add a contact in People or refresh your accounts in Activity to start tracking relationships.")}</section>`;
    const refresh=()=>window.renderRelations(root,s);
    const el=x=>root.querySelector("#rl-"+x);
    const switchTo=(tab)=>{ui.tab=tab;refresh();if(root.parentElement)root.parentElement.scrollTop=0};
    if(el("filter"))el("filter").onchange=e=>{ui.filter=e.target.value;ui.limit=40;refresh()};
    if(el("search"))el("search").oninput=e=>{
      const pos=e.target.selectionStart;
      ui.query=e.target.value;refresh();el("search").focus();el("search").setSelectionRange(pos,pos)
    };
    const commit=async(method,params,feedback)=>{
      if(!root.isConnected)return;
      if(await window.act("relations"+method,params))window.toast(feedback||"Saved");
    };
    root.onclick=async event=>{
      const control=event.target.closest("[data-rel]");
      if(!control||control.disabled)return;
      const key=control.dataset.id,cmd=control.dataset.rel;
      if(cmd==="tab"){if(key==="inbox")ui.filter="open";return switchTo(key)}
      if(cmd==="filter"){ui.filter=key;ui.limit=40;return switchTo("inbox")}
      if(cmd==="select"||cmd==="person"){ui.id=key;if(cmd==="person")ui.query="";return switchTo("people")}
      if(cmd==="more"){ui.limit=(ui.limit||40)+40;return refresh()}
      if(cmd==="topic"){ui.topic=key;return refresh()}
      if(cmd==="today"){return window.go("activity")}
      if(cmd==="resolve"||cmd==="follow"){
        const e=signals.find(v=>v.ID===key),p=saved.get(e.Person);
        return commit(cmd==="resolve"?"Resolve":"Follow",{ID:key,OtherID:e.Person,Allow:!e.Done,Profile:p.Profile,Name:p.Name},cmd==="follow"?"Draft ready in Today":"Updated")
      }
      if(cmd==="save"){
        const p=saved.get(key),at=el("date").value;
        if(!at||!el("text").value.trim())return window.toast("Choose a date and enter a note.");
        return commit("Memo",{ID:key,Kind:el("kind").value,Text:el("text").value,Profile:p.Profile,XProfile:p.XProfile,Email:p.Email,At:at===s.Day?0:new Date(at+"T12:00:00").getTime()})
      }
      if(cmd==="remove"){if(confirm("Remove this manual entry?"))return commit("Remove",{ID:key});return}
      if(cmd==="pair"){
        const a=saved.get(el("one").value),b=saved.get(el("two").value);
        if(!a||!b||a===b)return window.toast("Choose two different people.");
        return commit("Pair",{ID:a.ID,OtherID:b.ID,Profile:a.Profile,URL:b.Profile,Text:el("topic").value})
      }
      const v=pairs.find(p=>p.ID===control.closest("[data-pair]")?.dataset.pair);
      if(!v)return;
      const p=v.A.ID===key?v.A:v.B;
      const params={ID:v.ID,OtherID:key,At:v.Touched,Rev:v.Rev,Allow:!p.Yes};
      if(cmd==="consent"&&p.Yes&&!confirm("Withdraw permission and clear unsent introduction drafts?"))return;
      if(cmd==="decline"&&!confirm("Dismiss this pair for 30 days and cancel any unsent drafts?"))return;
      return commit(({ask:"Ask",consent:"Consent",decline:"Decline",join:"Join"})[cmd],params,cmd==="ask"||cmd==="join"?"Ready for review in Today":"Permissions updated")
    };
  };
})();
