/* All titles, evidence, responses and model text enter the page as text. */
(() => {
  "use strict";
  let draft;
  const add = (root, tag, cls = "", text = "") => {
    const el = document.createElement(tag);
    el.className = cls;
    el.textContent = text;
    root.append(el);
    return el;
  };
  const block = (parent, cls) => add(parent, "div", cls);
  const row = parent => block(parent, "iv-row");
  const split = parent => block(parent, "iv-row iv-split");
  const note = (p, text) => add(p, "p", "iv-note", text);
  const hint = (p, text) => add(p, "span", "iv-badge", text);
  const stamp = ms => new Date(ms).toLocaleDateString("en-US", {month:"short",day:"numeric",year:"numeric"});
  function button(parent, label, fn, cls = "btn") {
    const el = add(parent, "button", cls, label);
    el.type = "button";
    el.onclick = async () => {
      if (el.disabled) return;
      el.disabled = true;
      try { await fn(); }
      catch (e) { window.toast(e?.message || "Could not complete this step."); }
      finally { el.disabled = false; }
    };
    return el;
  }
  function details(parent, label, open = false) {
    const group = add(parent, "details", "iv-group");
    add(group, "summary", "", label);
    group.open = open;
    return group;
  }
  function field(parent, key, title, current, onInput, placeholder, rows = 3, max = 1200) {
    const label = add(parent, "label", "iv-field");
    add(label, "span", "", title);
    const input = add(label, "textarea");
    input.id = "iv-" + key;
    input.rows = rows;
    input.value = current;
    input.placeholder = placeholder;
    input.maxLength = max;
    input.oninput = () => onInput(input.value);
    return input;
  }
  function checkbox(parent, label, checked) {
    const wrap = add(parent, "label", "iv-check");
    const input = add(wrap, "input");
    input.type = "checkbox";
    input.checked = checked;
    wrap.append(label);
    return input;
  }
  function linkedAccounts(parent, c, d) {
    const accounts = block(parent, "iv-accounts");
    const open = site => window.openAccounts ? window.openAccounts(site) : window.go("settings");
    for (const site of ["linkedin", "x"]) {
      const {name, saved, visible, active:connected, state, mismatch, status, hint:help, canControl, attention} = window.socialAccount(c,site);
      const x = site === "x";
      const n = x ? d.XPostCount : d.PostCount;
      const card = block(accounts, "iv-network");
      card.dataset.network = site;
      const header = split(card);
      const brand = add(header, "strong", "iv-brand");
      add(brand, "span", "iv-mark", x ? "𝕏" : "in").setAttribute("aria-hidden", "true");
      brand.append(name);
      add(header, "span", "iv-connection" + (connected ? " ready" : ""), status);
      const who = saved || visible;
      if (who) {
        const handle = who.replace(/^https:\/\/www\.linkedin\.com\/in\//, "linkedin.com/in/")
          .replace(/^https:\/\/x\.com\//, "@").replace(/\/$/, "");
        add(card, "p", "iv-handle", handle).title = who;
      }
      if ((connected || saved) && n > 0) note(card, n.toLocaleString("en-US") + (n === 1 ? " post found" : " posts found"));
      if (connected) continue;
      if (mismatch) note(card, "Chrome shows a different account. Switch back to the paired profile.");
      else if (help && !visible && (saved || c.Bridge)) note(card, help);
      const actions = row(card);
      const setup = saved || (c.Bridge && state && !visible) ? name + " settings" : (visible ? "Pair " : "Connect ") + name;
      button(actions, setup, () => open(site), "link");
      if (canControl && !visible && state && state !== "noAccess") {
        const action = state === "signedOut" ? "open" : "check";
        const check = button(actions, action === "open" ? "Sign in" : attention ? "Retry detection" : "Check now",
          async () => {
            if (await window.act("browserTab", {Site:site,Action:action}) && action === "check") {
              window.toast("Checking " + name + " in Chrome…");
            }
          }, "link");
        check.setAttribute("aria-label", action === "open" ? "Sign in to " + name : attention ? "Retry " + name + " detection" : "Check " + name + " now");
      }
    }
  }

  window.renderInterview = (root, s) => {
    const d = s.Interview;
    if (!d) return;
    const c = s.Config || {};
    const forX = d.Network === "x" || (!d.Network && !c.Account && !c.Connected && (c.XAccount || c.XConnected) && !d.Profile);
    const network = forX ? "X" : "LinkedIn";
    const key = JSON.stringify([s.Live, c.Account, c.XAccount, d.Profile, network]);
    if (draft?.key !== key) draft = {key, edits:{}, open:"", extra:false, showInterview:!s.Live};
    const ui = draft;
    const questions = d.Questions || [], answers = d.Answers || [];
    const page = document.createElement("section");
    page.className = "iv-page";
    root.replaceChildren(page);
    const redraw = () => { if (ui === draft && root.isConnected) window.renderInterview(root, s); };
    const save = (method, values = {}, meta = {}) =>
      window.act(method, {Rev:d.Rev, Interview:values, ...meta});
    const ready = s.Live ? !!(d.DeepAt && d.Reading?.Summary) : d.Ready;
    const stage = d.Stage || (ready ? "complete" : "waiting");
    const active = ["readingProfile", "readingPosts", "analyzing"].includes(stage);
    const canRead = forX ? c.XConnected : c.Connected;
    const hasSource = !!(c.Account || c.XAccount || c.Connected || c.XConnected);
    const evidence = forX ? d.XReady : d.HasProfile || d.HasPosts;
    const writer = d.Writer || c.AI;
    const needsAI = stage === "needsAI" || (!writer && !ready && !active && evidence);
    const title = {
      readingProfile: "Reading your " + network + " profile",
      readingPosts: "Collecting your " + network + " posts",
      analyzing: "Building your profile",
      partial: "Some profile information is missing",
      error: "Profile update interrupted",
      needsAI: "OpenAI access needed"
    };
    const status = (parent, summaryOnly = false) => {
      const area = block(parent, "iv-status");
      area.dataset.stage = s.Paused ? "paused" : stage;
      area.setAttribute("role", "status");
      const heading = s.Paused ? "Profile updates paused" : title[stage] || (needsAI ?
        "OpenAI access needed" : !hasSource ? "Your profile starts with your accounts" :
        !canRead && !evidence ? c.Bridge ? "Checking your accounts" : "Waiting for Chrome" : "Preparing your profile");
      add(area, summaryOnly ? "strong" : "h2", "", heading);
      let help = d.Detail;
      if (s.Paused) help = "Resume the agent to continue reading your accounts.";
      else if (!help && needsAI) help = "Choose an OpenAI account to let Circle build your profile from the material it found.";
      else if (!help && active) help = stage === "analyzing" ? "Your agent is looking for patterns in your voice, subjects and audience." :
        "Circle is reading in its own Chrome window. You can keep browsing.";
      else if (!help && stage === "partial") help = "Circle kept the information it could verify. You can retry the missing pages.";
      else if (!help && stage === "error") help = "Check your account status below and retry the update.";
      else if (!help && !hasSource) help = "Pair LinkedIn or X once. Circle will read your profile and original posts automatically.";
      else if (!help && !canRead && !evidence) help = "Circle will resume once it verifies the paired account in its own Chrome window.";
      if (help) add(area, "p", summaryOnly ? "iv-note" : "", help);
    };
    const head = block(page, "iv-hero");
    const top = split(head);
    add(top, "span", "eyebrow", s.Live ? (ready ? "Your AI profile · " + network : "Automatic profile") : "Fictional demo profile");
    if (ready) {
      add(top, "small", "", "Updated " + stamp(s.Live ? d.DeepAt : d.Analyzed));
      add(head, "h2", "", d.Name || (forX && c.XAccount?.replace(/^https:\/\/x\.com\//,"@")) || "Your writing profile");
      add(head, "p", "", s.Live ? d.Reading.Summary : d.Report.Summary);
      if (s.Live) {
        const traits = [["Writing voice", "Voice"], ["Topics", "Topics"], ["Audience", "Audience"]].filter(([,k])=> d.Reading[k]);
        if (traits.length) {
          const list = add(head, "dl", "iv-traits");
          for (const [label, k] of traits) {
            add(list, "dt", "", label);
            add(list, "dd", "", d.Reading[k]);
          }
        }
        if (s.Paused || stage !== "complete") status(head, true);
      } else {
        const highlights = row(head);
        for (const subject of (d.Report.Subjects || []).slice(0, 2)) hint(highlights, subject);
      }
    } else {
      if (d.LastAttempt) add(top, "small", "", "Last check " + new Date(d.LastAttempt).toLocaleTimeString("en-US",{hour:"numeric",minute:"2-digit"}));
      status(head);
    }
    if (s.Live) {
      linkedAccounts(page, c, d);
      if (!forX && c.XAccount && (d.XReading?.Summary || d.XDetail)) {
        const panel = details(page, "X writing profile", !ready || !d.XReading?.Summary);
        if (d.XDetail) note(panel, d.XDetail);
        if (d.XReading?.Summary) {
          add(panel,"p","",d.XReading.Summary);
          const traits = add(panel,"dl","iv-traits");
          for (const [label, k] of [["Writing voice","Voice"],["Topics","Topics"],["Audience","Audience"]]) {
            if (!d.XReading[k]) continue;
            add(traits,"dt","",label);
            add(traits,"dd","",d.XReading[k]);
          }
        }
        if (!d.Busy && !s.Paused && c.XConnected)
          button(row(panel),"Refresh X from Chrome",()=>window.act("captureOwner",{Network:"x"}));
      }
      if (!ready) {
        const setup = block(page, "iv-setup");
        const posts = forX ? d.XReady || d.XPostCount > 0 : d.HasPosts || d.PostCount > 0;
        const steps = [
          [forX ? "X account" : "LinkedIn profile", forX ? !!(d.XReady || c.XConnected) : d.HasProfile, "readingProfile"],
          ["Original posts", posts, "readingPosts"],
          ["AI profile", false, "analyzing"]
        ];
        for (const [label, ok, step] of steps) {
          const current = !s.Paused && stage === step;
          const line = block(setup, "iv-step");
          add(line, "span", "iv-indicator" + (current ? " working" : ok ? " ready" : ""),
            current ? "" : ok ? "✓" : String(setup.childElementCount)).setAttribute("aria-hidden", "true");
          const detail = block(line, "");
          add(detail, "strong", "", label);
          const waiting = stage === "partial" || stage === "error" ? "Incomplete" : "Waiting";
          add(detail, "small", "", current ? "In progress" : ok ? "Available" :
            step === "analyzing" && needsAI ? "Check OpenAI access" : waiting);
        }
      }
      if (d.Coverage && (d.Coverage !== d.Detail || stage === "complete")) note(page, d.Coverage);
      if (!ready) note(page, "Circle sends your profile and writing samples to your connected AI provider to learn your voice, topics and audience.");
      const actions = row(page);
      if (s.Paused) {
        button(actions, "Resume agent", () => window.act("pause"), "btn primary");
      } else if (!active && !d.Busy) {
        if (needsAI) {
          button(actions, "Open OpenAI settings", () => window.openAccounts ? window.openAccounts("astra") : window.go("settings"), "btn primary");
        } else if (stage === "error" && writer && evidence) {
          button(actions, "Retry analysis", () => window.act("analyzeOwner"), "btn primary");
        }
        if (canRead && (ready || stage === "partial" || stage === "error" || !d.Automatic)) {
          button(actions, ready ? "Refresh from Chrome" : "Retry reading", () => window.act("captureOwner"), actions.childElementCount || ready ? "btn" : "btn primary");
        }
      }
      if (stage === "error" || stage === "partial") button(actions, "View activity", () => window.go("activity"), "link");
      if (!actions.childElementCount) actions.remove();
    }
    if (!ready) return;

    if (!forX && d.Ready) {
      const interview = details(page, "Optional interview", ui.showInterview);
      interview.classList.add("iv-interview");
      interview.addEventListener("input", () => { ui.showInterview = interview.open; });
      interview.ontoggle = () => { if (interview.isConnected) ui.showInterview = interview.open; };
      note(interview, "Your profile is ready. Answer a question only if you’d like to refine the agent’s guidance.");
      const panel = block(interview, "iv-panel");
      const paceBar = split(panel);
      const label = add(paceBar, "label", "iv-pace");
      label.append("In-app prompts");
      const pace = add(label, "select");
      for (const [key, title] of [["one","One per day"],["three","Up to three per day"],["manual","Only when I ask"]]) {
        add(pace, "option", "", title).value = key;
      }
      pace.value = d.Pace;
      pace.onchange = async () => { ui.extra = false; ui.open = ""; if (!await save("interviewPace",{Pace:pace.value})) pace.value = d.Pace; };
      add(paceBar, "span", "iv-counter", answers.length + " saved · " + d.Count + " available");
      const current = questions.find(q => q.ID === ui.open) || ((ui.extra || d.Count) ? questions[0] : null);

      function answerEditor(parent, q, editing) {
        const id = q.ID;
        const key = (editing ? "edit-" : "answer-") + id;
        let entry = ui.edits[key];
        if (!entry || entry.source !== (q.Text || "")) {
          entry = ui.edits[key] = {text:editing ? q.Text : "", scope:editing ? q.Scope : "private", source:q.Text};
        }
        const choices = !editing && q.Choices?.length ? block(parent,"iv-choices") : null;
        const text = field(parent, key, editing ? "Correct your answer" : "Your answer", entry.text,
          value => entry.text = value, "Use your own words or dictate a thought…", 3);
        text.autocomplete = "off";
        window.offerPerspective(text,s,editing?"revisit":"interview",()=>({ID:id,Rev:d.Rev,Network:""}));
        if (choices) for (const option of q.Choices) {
          button(choices, option, () => { entry.text = text.value = option; text.focus(); }, "iv-choice");
        }
        let scope;
        if (q.PublicAllowed) {
          scope = checkbox(parent, "Allow this answer to guide public writing", entry.scope === "public");
          scope.onchange = () => entry.scope = scope.checked ? "public" : "private";
        }
        if (!q.PublicAllowed) note(parent, "Private planning only.");
        const actions = row(parent);
        button(actions, editing ? "Update answer" : "Save answer", async () => {
          if (!text.value.trim()) { text.focus(); return; }
          const values = {Question:q.Text, Text:text.value.trim(), Scope:scope?.checked ? "public" : "private"};
          ui.extra = false;
          ui.open = "";
          if (await save(editing ? "interviewEdit" : "interviewAnswer", values, {ID:id})) {
            delete ui.edits[key];
            window.toast("Saved. Future work will use your updated guidance.");
          }
        }, "btn primary");
        if (editing) {
          button(actions, "Delete answer", async () => {
            if (!window.confirm("Remove this answer from future guidance? Existing drafts stay unchanged.")) return;
            if (await save("interviewDelete", {}, {ID:id})) delete ui.edits[key];
          }, "btn danger");
        } else {
          async function defer(method) {
            ui.extra=false; ui.open="";
            await save(method,{Question:q.Text},{ID:id});
          }
          button(actions, "In a week", () => defer("interviewLater"), "link");
          button(actions, "Skip", () => defer("interviewSkip"), "link");
        }
      }

      if (current) {
        const q = current;
        add(panel, "div", "iv-type", q.Kind + " · " + q.Label);
        add(panel, "h2", "iv-question", q.Text);
        if(q.Reason) note(panel, q.Reason);
        if (q.Kind === "Hypothesis") button(panel, "That assumption is wrong", async () => {
          ui.open = q.ID;
          await save("interviewReject", {Question:q.Text}, {ID:q.ID});
        }, "link");
        if (q.Example) {
          const quote = block(panel, "iv-quote");
          add(quote, "p", "", "“" + q.Example + "”");
          if (q.Link && s.Live) button(quote, "View original post ↗", () => window.circle.openExternal(q.Link), "link");
        }
        answerEditor(panel, q, false);
      } else {
        add(panel, "h3", "", questions.length ? "You’re caught up for today" : "No pending questions");
        note(panel, questions.length ? "Continue now if a question is on your mind." : "New writing and older answers can prompt follow-ups.");
        if (questions.length) button(panel, "Ask another question", () => {ui.extra=true;redraw()}, "btn primary");
      }
      if (questions.length > 1 || d.Skipped) {
        const list = details(panel, "Choose a question");
        for (const q of questions) {
          if (q.ID === current?.ID) continue;
          button(list, q.Label + " · " + q.Text, () => {
            ui.open=q.ID;redraw();root.querySelector(".iv-panel")?.scrollIntoView({block:"start"});
          }, "iv-topic");
        }
        if (d.Skipped) button(list, "Restore skipped or postponed questions", () => save("interviewRestore"), "link");
      }

      const history = details(interview,"Your answers · " + answers.length);
      note(history, "Edits guide future plans and drafts.");
      for (const item of answers) {
        const group = details(history,item.Label + " · " + (item.Scope === "public" ? "Public writing" : "Private") + " · " + stamp(item.At));
        add(group, "p", "iv-note", item.Question);
        answerEditor(group, item, true);
      }
    }

    const proof = details(page, "Profile and writing evidence");
    if ((d.Reading?.Insights || []).length) {
      const insights = details(proof, "What the agent inferred");
      for (const item of d.Reading.Insights) {
        if(!item.Hypothesis) continue;
        add(insights,"p","iv-quote",item.Hypothesis);
        if (item.Sample > 0 && item.Sample <= (d.Samples || []).length) note(insights, "Based on writing example " + item.Sample + ".");
      }
    }
    if (d.Text) add(proof, "p", "iv-quote iv-profile", d.Text);
    const profileURL = forX ? c.XAccount : d.Profile;
    if (s.Live && profileURL) button(proof,"View " + network + " profile ↗",()=>window.circle.openExternal(profileURL),"link");
    if (d.Samples?.length) note(proof, "A selection of the writing Circle found. Longer examples may be shortened.");
    for (const [index, sample] of (d.Samples || []).entries()) {
      const group = details(proof, "Example " + (index+1) + " · " + sample.Text.slice(0,65) + (sample.Text.length>65?"…":""));
      add(group,"p","iv-quote", sample.Text);
      if (s.Live && sample.URL) button(group,"View post ↗",()=>window.circle.openExternal(sample.URL),"link");
    }
    if (s.Live && !forX) {
      const reset=details(page,"Interview data");
      note(reset,"Clear the profile snapshot, answers, question schedule, analysis and agent plans, feedback and critiques. Previously collected posts and existing drafts remain. The next profile refresh can rebuild your profile.");
      button(reset,"Clear interview",async()=>{
        if (window.confirm("Remove this profile snapshot, interview answers and agent plans, feedback and critiques?")) {
          draft=null;
          await save("interviewClear",{}, {Allow:true});
        }
      },"btn danger");
    }
  };
})();
