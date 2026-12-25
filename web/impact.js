// Render only aggregates supplied by the Mac, never raw messages or profile IDs.
(() => {
  "use strict";
  const esc = value => String(value ?? "").replace(/[&<>]/g, c => ({"&":"&amp;", "<":"&lt;", ">":"&gt;"}[c]));
  const count = n => Number.isSafeInteger(n) ? n.toLocaleString("en-US") : "—";
  const decimal = n => Number.isFinite(n) ? n.toLocaleString("en-US", { maximumFractionDigits: 1 }) : "—";
  const pct = (n, d) => d ? Math.round(n * 100 / d) + "%" : "—";
  const date = stamp => new Date(stamp + "T12:00:00").toLocaleDateString("en-US", {month:"short", day:"numeric"});
  const range = period => date(period.From) + " – " + date(period.Through);
  const span = h => ["Midnight – 6 am", "6 am – noon", "Noon – 6 pm", "6 pm – midnight"][h / 6];
  const elapsed = n => n == null ? "—" : n < 1 ? "<1 min" : n < 60 ? Math.round(n) + " min" : decimal(n/60) + " hr";

  function stat(title, value, previous, hint) {
    return `<article class="im-stat"><h3>${title}</h3><strong>${value}</strong>
      <div>${previous === "—" ? "Baseline pending" : "Previous " + previous}</div><p>${hint}</p></article>`;
  }

  function frequency(p) {
    const max = Math.max(1,...p.Frequency.map(v=>v.Rate||0));
    return `<article class="im-block">
      <h3>Publishing frequency</h3>
      <p>Observed engagements per 1,000 impressions</p>
      <table aria-label="Observed engagement by daily post count">
        <thead><tr><th scope="col">Posts/day</th><th scope="col">Days</th><th scope="col" colspan="2">Engagements / 1k</th></tr></thead>
        <tbody>${p.Frequency.map((row,k)=>`
          <tr><th scope="row">${k+1}${k===3?"+":""}</th>
          <td>${row.Days?count(row.Days):"—"}</td>
          <td><div class="im-track" aria-hidden="true"><span style="width:${Math.round(100*row.Rate/max)}%"></span></div></td>
          <td>${decimal(row.Rate)}</td></tr>`).join("")}</tbody>
      </table><p>Grouped by posts seen on each publication day. Only measured posts contribute to the rate.</p></article>`;
  }

  function timing(timing) {
    const rows = timing || [], lead = rows[0];
    const enough = rows.length > 1 && lead.Median - rows[1].Median >= 1;
    return `<article class="im-block im-tip">
      <h3>Timing to test</h3>
      ${enough?`<strong>${span(lead.StartHour)}</strong><p>Posts in this window had the highest median engagement per 1,000 impressions across 56 days.</p>`:
        `<strong>${rows.length>1?"Close results":"Building a baseline"}</strong><p>Compare at least two time windows with posts from three different days each. A close result keeps timing open.</p>`}
      <div class="im-times">${rows.map(w=>`<div><span>${span(w.StartHour)}</span><small>${count(w.Posts)} posts</small><b>${decimal(w.Median)} / 1k</b></div>`).join("")}</div>
      <p>Times are local. When there’s enough evidence, Circle suggests times for new drafts. You can change them before approval.</p>
    </article>`;
  }

  window.impactView = function impactView(s) {
    const r = s.Impact;
    if (!r) return '<div class="empty">Waiting for the next impact report.</div>';
    const p = r.Current, q = r.Previous;
    const measured = (x, k) => x.Measured ? count(x[k]) : "—";
    const decisions = (x, k) => x.Cards ? count(x[k]) : "—";
    const row = (name, format) => `<tr><th scope="row">${name}</th><td>${format(p)}</td><td>${format(q)}</td></tr>`;
    const eligible = r.WeeklyEligible;
    const hasThreads = s.Threads?.Connected || p.ThreadsDrafts || q.ThreadsDrafts;
    const hasLI = !s.Live || s.Config?.Account || (!s.Config?.XAccount && !hasThreads);
    const xStat = (label, key, n) => stat(label,p[n]?count(p[key]):"—",q[n]?count(q[key]):"—",p[n]?count(p[n])+" posts with a visible count":"Waiting for a visible count");
    const hasX = p.XObserved || q.XObserved || s.Config?.XAccount || r.XWeeklyEligible || p.XDrafts || q.XDrafts || p.XReplies || q.XReplies;
    return `<section class="im">
      <header class="im-head">
        <div><h2>Last 28 complete days</h2>
          <p>${range(p)} compared with ${range(q)}</p></div>
        ${s.Live ? '<div class="flex">'+(s.Config?.Account?'<button class="btn" data-a="read" data-val="own">Refresh LinkedIn</button>':'')+(s.Config?.XAccount?'<button class="btn" data-a="readX" data-val="own">Refresh X</button>':'')+'</div>' : '<span class="mode">Fictional results</span>'}
      </header>
      ${r.Adaptive?.length?`<details class="im-method im-learning">
        <summary>What Circle learned · ${count(r.Adaptive.length)} ${r.Adaptive.length===1?"pattern":"patterns"}</summary>
        <p>These observations from up to 56 days of public posts help Circle plan new drafts. They can reflect differences in audience, timing or subject.</p>
        <ul>${r.Adaptive.map(note=>`<li>${esc(note)}</li>`).join("")}</ul>
        <p>For image humor, Circle uses your labels when available and the requested image direction otherwise.</p>
      </details>`:""}
      ${hasX?`<div class="im-info"><strong>${count(p.XMeasured)} of ${count(p.XObserved)} observed X posts measured</strong><span>Visible counts 24 to 48 hours after posting</span></div>
        <div class="im-cards">
          ${xStat("X views","XViews","XViewCount")}
          ${xStat("X likes","XLikes","XLikeCount")}
          ${xStat("Replies received on X","XResponses","XResponseCount")}
        </div>
        ${p.XObserved?`<div class="im-info"><strong>Latest visible counts · ${count(p.XLatestPosts)} of ${count(p.XObserved)} posts</strong>
        <span>${[['views','XLatestViews','XLatestViewCount'],['likes','XLatestLikes','XLatestLikeCount'],['replies','XLatestReplies','XLatestReplyCount']].map(([label,key,n])=>(p[n]?count(p[key]):'–')+' '+label+(p[n]&&p[n]!==p.XObserved?' on '+count(p[n])+' posts':'')).join(' · ')}</span></div>
        <p class="im-pending">Only readings from 24 to 48 hours after posting inform comparisons. ${[p.XWaiting&&count(p.XWaiting)+' awaiting a reading',p.XLate&&count(p.XLate)+' with counts outside that window',p.XMissing&&count(p.XMissing)+' without visible counts'].filter(Boolean).join(' · ')}</p>`:""} `:""}
      ${hasLI && r.RecentLinkedInPosts?`<div class="im-info"><strong>Latest LinkedIn counts · ${count(r.RecentLinkedInPosts)} posts checked in the last day</strong>
        <span>${count(r.RecentLinkedInImpressions)} total impressions · ${r.RecentLinkedInReactionPosts?count(r.RecentLinkedInReactions)+' reactions on '+count(r.RecentLinkedInReactionPosts)+' posts':'Reaction counts unavailable'}</span></div>
        <p class="im-pending">These are cumulative counts. Only posts with an exact time and both counters can inform comparisons.</p>`:""}
      ${hasLI?`<div class="im-info"><strong>${count(p.Measured)} of ${count(p.PostCount)} observed LinkedIn posts measured</strong>
        <span>LinkedIn posts checked on ${count(p.CheckDays)} of 28 days</span></div>
      ${!p.Measured ? '<p class="im-pending">The first reading 24–48 hours after each post needs both impressions and reactions. Daily checks help capture this window. A dash means data is missing.</p>' : ""}
      <div class="im-cards">
        ${stat("Impressions",measured(p,"Impressions"),measured(q,"Impressions"),"Includes repeat views")}
        ${stat("Engagements / 1k",decimal(p.Rate),decimal(q.Rate),"Per 1,000 impressions")}
        ${stat("Distinct commenters",measured(p,"Participants"),measured(q,"Participants"),"Visible profiles only")}
      </div>
      <div class="im-split">${frequency(p)}${timing(r.Timing)}</div>`:""}
      <article class="im-block im-detail">
        <h3>Engagement and review</h3>
        <table aria-label="Impact comparison">
          <thead><tr><th scope="col">Measure</th><th scope="col">${range(p)}</th><th scope="col">${range(q)}</th></tr></thead>
          <tbody>
            ${hasLI?`${row("Measured / observed LinkedIn posts", x=>x.PostCount?count(x.Measured)+" / "+count(x.PostCount):"—")}
            ${row("Reactions", x=>measured(x,"Reactions"))}
            ${row("Observed audience comments", x=>measured(x,"Comments"))}
            ${row("Tagged posts with a response from that person",x=>x.Tagged?count(x.TagResponses)+" / "+count(x.Tagged):"—")}`:""}
            ${row("Days with drafts / days published via Circle",x=>x.Cards?count(x.DraftDays)+" / "+count(x.PublishedDays):"—")}
            ${row("Cards approved on first version",x=>pct(x.FirstVersion,x.Approved))}
            ${row("Median time from draft to first approval",x=>elapsed(x.WaitMinutes))}
            ${row("Cards adjusted",x=>decisions(x,"Edited"))}
            ${row("Cards denied",x=>decisions(x,"Denied"))}
            ${row("Cards left in review",x=>decisions(x,"Unreviewed"))}
            ${row("Incomplete or uncertain deliveries",x=>decisions(x,"Problems"))}
            ${row("Confirmed LinkedIn and email replies",x=>decisions(x,"Replies"))}
            ${hasThreads?row("Threads posts published / drafted", x=>x.ThreadsDrafts?count(x.ThreadsPublished)+" / "+count(x.ThreadsDrafts):"—"):""}
            ${hasX?row("X posts published / drafted", x=>x.XDrafts?count(x.XPublished)+" / "+count(x.XDrafts):"—")+row("Confirmed replies on X",x=>decisions(x,"XReplies")):""}
          </tbody>
        </table>
        ${hasLI?`<p><b>Tier 1 this week</b> · ${eligible?count(r.WeeklyChecked)+" of "+count(eligible)+" starred LinkedIn profiles checked in the past seven days.":"Star a contact with a LinkedIn profile to include them here."}</p>`:""}
        ${hasX?'<p><b>Tier 1 on X</b> · '+(r.XWeeklyEligible?count(r.XWeeklyChecked)+' of '+count(r.XWeeklyEligible)+' starred profiles checked in the past seven days.':'Star an X profile in People to include it here.')+'</p>':''}
      </article>
      <details class="im-method"><summary>How Circle measures results</summary>
        <p>X counts reflect visible counters on your posts and may include your own source replies. The timing chart and engagement totals use LinkedIn. Circle compares X likes per 1,000 views separately when planning drafts. The review totals include all accounts. X delivery counts use confirmed references. Posts are grouped by publication date, excluding today. Each contributes one snapshot between 24 and 48 hours old. Recent posts may still be waiting for a reading. A ranked feed and incomplete checks limit coverage.</p>
        <p>LinkedIn engagements combine reactions and distinct comments seen from other profiles by that snapshot. Your own replies and source comments are excluded. Missing visible comments can lower the count. Unique reach, saves, shares and sends are unavailable here.</p>
        <p>First-version approvals are a share of all approved cards. Waiting time includes time away from Circle. Counts refer to the day a card was drafted. Partial post deliveries count as published only when the parent post was verified.</p>
      </details>
    </section>`;
  };
})();
