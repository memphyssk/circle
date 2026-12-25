// Ideas are review requests. Delivery always goes through the normal card flow.
(() => {
  "use strict";
  const add = (parent, type, cls = "", text = "") => {
    const node = document.createElement(type);
    node.className = cls;
    node.textContent = text || "";
    parent.append(node);
    return node;
  };
  const div = (parent, cls) => add(parent, "div", cls);
  const button = (parent, title, fn, cls = "btn") => {
    const b = add(parent, "button", cls, title);
    b.type = "button";
    b.onclick = fn;
    return b;
  };
  const channel = c => ({message:"Private LinkedIn message", email:"Email", x:"X", linkedin:"LinkedIn"})[c] || c;
  const stamp = date => new Date(date).toLocaleString("en-US", {month:"short",day:"numeric",hour:"numeric",minute:"2-digit"});
  const examples = [
    ["Ask for an opinion", "Find a surprising claim on X. Ask a connection with relevant experience what the author might have overlooked."],
    ["Offer practical help", "Look for useful research that could help a founder in my network solve a problem they mentioned recently."],
    ["Reconnect", "Find a recent post that gives me a natural reason to catch up with a contact I haven’t spoken to in a while."]
  ];
  let workspace, requestedSource;

  window.openIdeas = sourceID => {
    requestedSource = sourceID || "";
    window.go("ideas");
  };

  window.renderIdeas = (root, s) => {
    const data = s.Ideas || {}, people = data.People || [], sources = data.Sources || [], cards = data.Cards || [];
    const account = JSON.stringify([s.Live, s.Config?.Account, s.Config?.XAccount]);
    const writer = !!(s.Live && data.Writer);
    if (workspace?.account !== account) {
      workspace = {account, source:"", person:"", route:"", open:"", query:"", edited:false};
    }
    const ui = workspace;
    if (!ui.edited) {
      ui.goal = data.Goal || "";
      ui.daily = !!data.Daily;
    }
    if (requestedSource !== undefined) {
      ui.source = requestedSource;
      ui.person = ui.route = ui.open = ui.query = "";
      requestedSource = undefined;
    }
    const item = sources.find(x => x.ID === ui.source);
    const recipient = people.find(x => x.ID === ui.person);
    const redraw = () => { if (workspace === ui && root.isConnected) window.renderIdeas(root, s); };
    const page = document.createElement("section");
    page.className = "ideas-page";
    root.replaceChildren(page);

    const intro = div(page, "id-head");
    add(intro, "h2", "", "Who would find this useful?");
    add(intro, "span", "id-badge", writer ? "Connected writer" : "Local matching");
    add(page, "p", "id-caption", "Circle matches a public post or article with someone’s interests and drafts a private message or email.");

    const panel = div(page, "id-plan");
    const head = div(panel, "id-line");
    add(head, "h3", "", "Find a match");
    const reset = button(head, "Clear filters", () => {
      ui.source = ui.person = ui.route = ui.open = ui.query = "";
      redraw();
    }, "link");

    const filters = div(panel, "id-filters");
    function filterButton(key, title, label) {
      const b = button(filters, "", () => {
        ui.open = ui.open === key ? "" : key;
        ui.query = "";
        redraw();
        root.querySelector(ui.open ? "#idea-search" : "#idea-" + key)?.focus();
      }, "id-pick");
      b.id = "idea-" + key;
      b.setAttribute("aria-expanded", String(ui.open === key));
      b.setAttribute("aria-controls", "idea-options");
      add(b, "small", "", title);
      add(b, "span", "one", label).title = label;
      add(b, "i", "", "⌄").setAttribute("aria-hidden", "true");
    }
    filterButton("source", "Source", item?.Title || item?.Text || (ui.source ? "Source unavailable" : "Any public source"));
    filterButton("person", "Recipient", recipient?.Name || (ui.person ? "Contact unavailable" : "Anyone relevant"));
    const routeWrap = add(filters, "label", "id-route");
    add(routeWrap, "small", "", "Send via");
    const route = add(routeWrap, "select");
    route.setAttribute("aria-label", "Send via");
    for (const [key, title] of [["", "Best available"], ["message", "LinkedIn message"], ["email", "Email"]]) {
      add(route, "option", "", title).value = key;
    }
    route.value = ui.route;
    route.onchange = () => {
      ui.route = route.value;
      update();
      if (ui.open) listOptions();
    };

    const options = div(panel, "id-options");
    options.id = "idea-options";
    options.hidden = !ui.open;
    const choosingSource = ui.open === "source";
    function choose(id) {
      const key = ui.open;
      ui[key] = id;
      ui.open = ui.query = "";
      redraw();
      root.querySelector("#idea-" + key)?.focus();
    }
    let results;
    function listOptions() {
      results.replaceChildren();
      const all = choosingSource ? sources : people;
      const q = ui.query.trim().toLowerCase();
      const filtered = all.filter(x => (choosingSource ? [x.Title,x.Text,x.Channel,x.URL] : [x.Name,x.Context,...(x.Channels || []).map(channel)]).join(" ").toLowerCase().includes(q));
      const any = button(results, choosingSource ? "Any public source" : "Anyone relevant", () => choose(""), "id-option");
      any.setAttribute("aria-pressed", String(!ui[ui.open]));
      for (const row of filtered.slice(0,60)) {
        const b = button(results, "", () => choose(row.ID), "id-option");
        b.setAttribute("aria-pressed", String(row.ID === ui[ui.open]));
        const top = div(b, "id-line");
        add(top, "strong", "", choosingSource ? row.Title || row.Text : row.Name);
        add(top, "small", "", choosingSource ? channel(row.Channel) : (row.Channels || []).map(channel).join(" · "));
        const note = choosingSource ? row.Text : row.Context;
        if (note && note !== row.Title) add(b, "span", "id-hint", note);
      }
      if (!filtered.length) add(results, "p", "id-hint", "No matches. Try another name or topic.");
      if (filtered.length > 60) add(results, "p", "id-hint", "Showing 60 of " + filtered.length + ". Refine your search for more results.");
    }
    if (ui.open) {
      const row = div(options, "id-line");
      const search = add(row, "input");
      search.id = "idea-search";
      search.type = "search";
      search.placeholder = choosingSource ? "Search titles, posts or channels" : "Search names, roles or interests";
      search.setAttribute("aria-label", choosingSource ? "Search sources" : "Search recipients");
      search.value = ui.query;
      search.oninput = () => { ui.query = search.value; listOptions(); };
      const close = () => choose(ui[ui.open]);
      options.onkeydown = e => {
        if (e.key === "Escape") {e.preventDefault(); close();}
      };
      button(row, "Close", close, "link");
      results = div(options, "id-results");
      listOptions();
    }

    if (item || recipient) {
      const context = div(panel, "id-context");
      if (item) {
        const row = div(context, "id-line");
        add(row, "strong", "", [channel(item.Channel),item.Title].filter(Boolean).join(" · "));
        if (s.Live && /^https:\/\//i.test(item.URL)) {
          button(row, "View source ↗", () => window.circle.openExternal(item.URL), "link");
        }
        if (item.Text && item.Text !== item.Title) add(context, "p", "id-hint", item.Text);
      }
      if (recipient) {
        add(context, "strong", "", recipient.Name + " · " + (recipient.Channels || []).map(channel).join(" or "));
        if (recipient.Context) add(context, "p", "id-hint", recipient.Context);
      }
    }

    const goal = div(panel, "id-goal");
    const goalHeader = div(goal, "id-line");
    add(goalHeader, "label", "", "Your goal (optional)").htmlFor = "idea-goal";
    const counter = add(goalHeader, "small");
    const input = add(goal, "textarea");
    input.rows = 2;
    input.id = "idea-goal";
    input.maxLength = 600;
    input.value = ui.goal;
    input.placeholder = "What kind of conversation would you like to start?";
    input.disabled = !writer;
    input.oninput = () => {ui.goal = input.value; ui.edited = true; update();};
    window.offerPerspective(input,s,"conversation",()=>({Title:item?.Title||"",Summary:item?.Text||"",OtherID:recipient?.ID||""}));
    if (writer) {
      const chips = div(goal, "id-chips");
      for (const [label, text] of examples) {
        button(chips, label, () => {
          ui.goal = input.value = text;
          ui.edited = true;
          update();
          input.focus();
        }, "id-chip").title = text;
      }
    } else {
      const hint = add(goal, "p", "id-hint", s.Live ? "Connect a writer for custom goals. Local matching uses shared interests. " : "Demo uses local matches. A connected writer can follow a custom goal in your personal workspace.");
      if (s.Live) button(hint, "Open Settings", () => window.go("settings"), "link");
      const examplesBox = add(goal, "details", "id-examples");
      add(examplesBox, "summary", "", "Example goals");
      for (const [,text] of examples) add(examplesBox, "p", "id-hint", text);
    }

    const privacy = writer
      ? "Your AI writer can receive your goal, public source excerpts, contact names, roles, recent public interests, saved notes, confirmed opinions, style preferences and writing samples."
      : "This search runs in your Circle workspace. With a writer connected, your goal, public source excerpts, contact names, roles, recent public interests, saved notes, confirmed opinions, style preferences and writing samples may go to that provider.";
    add(panel, "p", "id-hint id-privacy", privacy);
    const problem = add(panel, "p", "error");
    problem.setAttribute("role", "status");
    const actions = div(panel, "id-actions");
    add(actions, "span", "id-hint", "Up to 2 drafts per run from your 20 regular daily slots.");
    async function submit(method) {
      if (ui.sending || workspace !== ui || !root.isConnected) return;
      const defaults = method === "ideaOptions";
      const params = defaults ? {Text:ui.goal.trim(), Allow:ui.daily}
        : {Text:writer ? ui.goal.trim() : "", ID:ui.source, OtherID:ui.person, Kind:ui.route};
      ui.sending = true;
      update();
      try {
        const ok = await window.act(method, params);
        if (ok && workspace === ui) {
          if (defaults && ui.goal.trim() === params.Text && ui.daily === params.Allow) {
            ui.edited = false;
            ui.goal = params.Text;
          }
          window.toast(defaults ? "Idea defaults saved" : "Checking for matches. Review drafts in Today.");
        }
      } finally {
        ui.sending = false;
        if (workspace === ui) ui.update?.();
      }
    }
    const plan = button(actions, "Find opportunities", () => submit("ideaPlan"), "btn primary");
    const prefs = div(panel, "id-prefs");
    prefs.hidden = !s.Live;
    const setting = div(prefs, "id-setting");
    const dailyLabel = add(setting, "label");
    const daily = add(dailyLabel, "input");
    daily.type = "checkbox";
    daily.checked = ui.daily;
    dailyLabel.append("Find opportunities in my daily brief");
    daily.onchange = () => {ui.daily = daily.checked; ui.edited = true; update();};
    add(setting, "p", "id-hint", "Requires the daily routine. Only the goal and this setting are saved.");
    const save = button(prefs, "Save defaults", () => submit("ideaOptions"));

    function update() {
      const changed = ui.goal.trim() !== (data.Goal || "") || ui.daily !== !!data.Daily;
      reset.hidden = !(ui.source || ui.person || ui.route || ui.open);
      counter.textContent = writer ? ui.goal.length + " / 600" : "";
      let why = "";
      if (s.Paused) why = "Resume the agent to look for opportunities.";
      else if (ui.source && !item) why = "The selected source is no longer available. Choose another or clear filters.";
      else if (ui.person && !recipient) why = "This contact is no longer available. Choose another or clear filters.";
      else if (!sources.length) why = "Refresh your public feeds to find sources for a match.";
      else if (!people.length) why = "Add contacts with interests and an email or LinkedIn profile in People.";
      else if (ui.route && !(recipient ? [recipient] : people).some(p => p.Channels?.includes(ui.route))) {
        why = "No match for that delivery option. Change the recipient or choose Best available.";
      }
      problem.hidden = !why;
      problem.textContent = why;
      plan.disabled = !!(why || data.Busy || ui.sending);
      plan.textContent = data.Busy ? "Finding matches…" : "Find opportunities";
      daily.disabled = !s.Live || !!ui.sending || !!data.Busy;
      save.disabled = !s.Live || !changed || !!ui.sending || !!data.Busy;
      input.disabled = !writer || !!ui.sending;
    }
    ui.update = update;
    update();
    const bar = div(page, "id-line id-history");
    add(bar, "h3", "", "Suggested conversations");
    add(bar, "small", "", data.Busy ? "Finding matches…" : data.Last ? "Last checked " + stamp(data.Last) : "");
    if (data.Info) add(page, "p", "id-hint", data.Info);
    if (!cards.length && !data.Info) add(page, "p", "id-hint", "Run a search to see who might benefit from a source and why.");
    for (const c of cards) {
      const card = add(page, "article", "id-result");
      const first = div(card, "id-line");
      add(first, "strong", "", [c.Name,channel(c.Channel)].filter(Boolean).join(" · "));
      if (c.Status === "review") button(first, "Review", () => window.reviewCard(c.ID));
      else add(first, "span", "id-status", c.Status);
      if (c.Title) add(card, "h3", "", c.Title);
      if (c.Reason) add(card, "p", "", c.Reason);
      if (c.Scenario || c.Source) add(card, "p", "id-hint", [c.Scenario,c.Source].filter(Boolean).join(" · "));
    }
  };
})();
