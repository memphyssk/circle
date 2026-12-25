/* The native picker passes the local path to the Mac helper. The
   renderer keeps the preview handle, sample and current checkbox selection. */
(() => {
  "use strict";
  const el = (parent, tag, cls = "", text = "") => {
    const node = document.createElement(tag);
    node.className = cls;
    node.textContent = text;
    parent.append(node);
    return node;
  };
  const help = (parent, text) => el(parent, "p", "sc-help", text);
  const number = n => Number(n || 0).toLocaleString("en-US");
  const displayFile = file => String(file || "").split(/[\\/]/).pop();
  const call = (method, args) => window.circle.call("archive" + method, {Live: true, ...args});
  let current = null;

  function button(v, parent, title, cb, cls = "btn") {
    const b = el(parent, "button", cls, title);
    b.type = "button";
    b.disabled = !!v.busy;
    b.onclick = () => {
      if (current === v && b.isConnected && !v.busy && !b.disabled) cb();
    };
    return b;
  }

  async function run(v, label, task) {
    v.error = "";
    v.busy = label;
    paint(v);
    try {
      await task();
    } catch (error) {
      v.error = error?.message || String(error);
    } finally {
      v.busy = "";
      if (v === current) paint(v);
    }
  }

  function choose(v) {
    return run(v, "Choosing file…", async () => {
      if (typeof window.circle?.pickFile !== "function") {
        throw Error("Open the Circle Mac app to select a local archive.");
      }
      const path = await window.circle.pickFile();
      if (!path || current !== v) return;
      v.busy = "Reading file…";
      paint(v);
      const preview = await call("Preview", {Data: path});
      if (current !== v) return;
      if (!preview?.ID) throw Error("Couldn’t read this export. Choose a LinkedIn ZIP or an extracted CSV.");
      v.preview = preview;
      v.selection = new Set((preview.Groups || []).filter(g => g.Default && g.Count > 0).map(g => g.ID));
      v.showSample = false;
    });
  }

  function cancel(v) {
    return run(v, "Closing preview…", async () => {
      const ID = v.preview.ID;
      v.preview = null;
      v.selection.clear();
      await call("Cancel", {ID});
    });
  }

  function commit(v) {
    const p = v.preview;
    const chosen = (p.Groups || []).filter(g => v.selection.has(g.ID) && g.Count > 0);
    if (!chosen.length) return;
    return run(v, "Importing…", async () => {
      const result = await call("Commit", {ID: p.ID, Text: chosen.map(g => g.ID).join(",")});
      if (current !== v) return;
      v.receipt = {File: p.File, At: Date.now(), ...result};
      v.preview = null;
      v.selection.clear();
      if (window.refresh) await window.refresh(true);
    });
  }

  function showReceipt(v, box, receipt) {
    const wrap = el(box, "div", "ar-receipt");
    const at = new Date(receipt.At).toLocaleString("en-US", {month:"short", day:"numeric", year:"numeric", hour:"numeric", minute:"2-digit"});
    el(wrap, "strong", "", "Last import · " + displayFile(receipt.File));
    el(wrap, "small", "", at);
    const counts = el(wrap, "div", "ar-counts");
    for (const [field, label] of [["New", receipt.New === 1 ? "new contact" : "new contacts"], ["Updated", "updated"], ["Activities", receipt.Activities === 1 ? "activity" : "activities"], ["Skipped", "skipped"], ["Conflicts", receipt.Conflicts === 1 ? "conflict" : "conflicts"]]) {
      const item = el(counts, "span", field === "Conflicts" && receipt.Conflicts ? "ar-warn" : "");
      el(item, "b", "", number(receipt[field]));
      item.append(" " + label);
    }
    if (window.go && (receipt.New || receipt.Updated)) button(v, wrap, "View People", () => window.go("people"), "link");
  }

  function showSample(v, box, samples) {
    const details = el(box, "details", "ar-sample");
    details.open = v.showSample;
    details.ontoggle = () => { if (details.isConnected) v.showSample = details.open; };
    el(details, "summary", "", "Preview connections");
    for (const entry of samples) {
      const line = el(details, "div", "ar-contact");
      el(line, "strong", "", entry.Name || "Unnamed contact");
      el(line, "span", "", entry.Company || "");
      el(line, "span", "", entry.Profile || "");
    }
  }

  function showPreview(v, box) {
    const p = v.preview, groups = p.Groups || [];
    const list = el(box, "fieldset", "ar-groups");
    el(list, "legend", "", "Choose what to import");
    list.disabled = !!v.busy;
    for (const group of groups) {
      const row = el(list, "label", "ar-group");
      const input = el(row, "input");
      input.type = "checkbox";
      input.value = group.ID;
      input.checked = v.selection.has(group.ID);
      input.disabled = !(group.Count > 0);
      input.setAttribute("aria-label", group.Title);
      const text = el(row, "span");
      el(text, "strong", "", group.Title);
      if (group.Detail) el(text, "span", "ar-detail", group.Detail);
      const amount = el(row, "span", "ar-amount");
      el(amount, "strong", "", number(group.Count));
      if (group.Skipped) el(amount, "span", "ar-detail", number(group.Skipped) + " skipped");
      input.onchange = () => {
        if (input.checked) v.selection.add(group.ID);
        else v.selection.delete(group.ID);
        update();
      };
    }
    if (!groups.some(g => g.Count > 0)) help(box, "No supported rows are available. Cancel and choose another export.");
    const matching = el(box, "div", "ar-matching");
    if (groups.some(g => g.ID === "connections")) {
      const totals = el(matching, "div", "ar-counts");
      for (const [field, label] of [["New", "new"], ["Existing", "existing"], ["Conflicts", p.Conflicts === 1 ? "conflict" : "conflicts"]]) {
        const stat = el(totals, "span", field === "Conflicts" && p.Conflicts ? "ar-warn" : "");
        el(stat, "b", "", number(p[field]));
        stat.append(" " + label);
      }
      help(matching, "Circle matches LinkedIn profile URLs or unique emails and skips conflicting records. Names alone never merge people. Your edits and stars stay intact.");
      if (p.Sample?.length) showSample(v, matching, p.Sample);
    }
    if (p.Warnings?.length) {
      const warnings = el(box, "ul", "ar-warnings");
      for (const warning of p.Warnings) el(warnings, "li", "", warning);
    }
    help(box, "Your workspace processes the archive and stores imported records. Your connected writer can use selected public posts and profile details.");
    const foot = el(box, "div", "ar-foot");
    const status = el(foot, "span", "ar-detail");
    status.setAttribute("aria-live", "polite");
    button(v, foot, "Cancel", () => cancel(v));
    const save = button(v, foot, v.busy || "Import selected", () => commit(v), "btn primary");
    function update() {
      matching.hidden = !v.selection.has("connections");
      save.disabled = !!v.busy || !v.selection.size;
      status.textContent = number(v.selection.size) + " of " + number(groups.length) + " selected";
    }
    update();
  }

  function paint(v) {
    const box = v.box;
    box.replaceChildren();
    box.setAttribute("aria-busy", String(!!v.busy));
    const top = el(box, "div", "ar-head");
    el(top, "span", "sc-icon ar-icon", "in").setAttribute("aria-hidden", "true");
    const body = el(top, "div", "ar-title");
    el(body, "h3", "", "LinkedIn archive");
    if (v.preview) {
      help(body, displayFile(v.preview.File) + " · Preview valid for 15 minutes");
      showPreview(v, box);
    } else {
      help(body, v.online ? "Circle parses the ZIP or CSV on this Mac. Preview sends supported records, including any messages, to your online workspace. Only the groups you import are saved." : "Preview an export ZIP or one extracted CSV on your Mac before importing.");
      button(v, top, v.busy || "Choose LinkedIn file", () => choose(v));
      if (v.receipt?.At) showReceipt(v, box, v.receipt);
    }
    if (v.error) el(box, "p", "error", v.error).setAttribute("role", "alert");
  }

  window.renderArchive = (root, s) => {
    current?.box.remove();
    if (!s.Live) {
      current = null;
      return;
    }
    const account = s.Config?.Account || "";
    if (current?.account !== account) current = {account, busy: "", error: "", receipt: null, preview: null};
    current.online = !!s.Config?.WorkspaceURL;
    if ("Archive" in s) current.receipt = s.Archive;
    current.box = el(root, "section", "ar-card");
    current.box.setAttribute("aria-label", "LinkedIn archive");
    paint(current);
  };
})();
