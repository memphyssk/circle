/* Threads uses the Mac's review queue and Graph API, independently of Chrome. */
(() => {
  "use strict";
  window.renderThreads = (parent, state) => {
    if (!state.Live) return;
    const cfg = state.Threads || {};
    const add = (root, tag, cls, text) => {
      const el = document.createElement(tag);
      el.className = cls;
      if (text) el.textContent = text;
      root.appendChild(el);
      return el;
    };
    const panel = add(parent, "section", "cs-panel");
    panel.id = "threads-settings";
    const top = add(panel, "div", "cs-heading");
    add(top, "h3", "cs-title", "Threads");
    add(top, "span", cfg.Connected ? "cs-ok" : "cs-state", cfg.Connected ? "@" + cfg.Username : "Not connected");
    add(panel, "p", "cs-note", cfg.Connected ?
      "Publish text from Studio or adapt a draft in Today. Each Threads post has its own approval." :
      "Write text posts for Threads and adapt LinkedIn or X drafts for a separate review.");
    const action = (row, label, handler, type = "") => {
      const b = add(row, "button", "cs-button " + type, label);
      b.type = "button";
      b.onclick = async () => {
        b.disabled = true;
        try { await handler(); } finally { b.disabled = false; }
      };
      return b;
    };
    const verify = async token => {
      const ok = await window.act("threadsConnect", {Secret: token, Auto: cfg.Connected ? cfg.Daily : true});
      if (ok) window.toast("Threads profile verified.");
    };
    if (cfg.Connected) {
      const daily = add(panel, "label", "cs-toggle");
      const words = add(daily, "div", "cs-words");
      add(words, "span", "cs-label", "One Threads draft in the daily brief");
      add(words, "div", "cs-note", state.Config?.Auto ?
        "Uses one of your 20 regular cards when a fresh topic is available." :
        "Run a brief manually or enable automatic briefs in Routine.");
      const check = add(daily, "input", "cs-switch");
      check.type = "checkbox";
      check.checked = !!cfg.Daily;
      check.onchange = async () => {
        check.disabled = true;
        if (!await window.act("threadsDaily", {Auto: check.checked, Name: cfg.Username})) check.checked = !!cfg.Daily;
        check.disabled = false;
      };
      const row = add(panel, "div", "cs-actions");
      action(row, "Write a post", () => window.composeThreads(), "cs-primary");
      action(row, "Test connection", () => verify(""));
      if (cfg.Checked) add(panel, "p", "cs-note", "Account verified " + when(cfg.Checked) + ".");
    }
    const details = add(panel, "details", "cs-details");
    add(details, "summary", "", cfg.Connected ? "Manage connection" : "Connect Threads");
    add(details, "p", "cs-note", "In a Meta app with the Threads use case, add your profile as a tester. Generate a user token with threads_basic and threads_content_publish. Use a long-lived token when available. Circle stores the token in your encrypted workspace.");
    const link = add(details, "button", "link", "Open Meta developer dashboard");
    link.type = "button";
    link.dataset.a = "url";
    link.dataset.val = "https://developers.facebook.com/apps/";
    const field = add(details, "label", "cs-field", "Threads user access token");
    const token = add(field, "input", "cs-input");
    token.type = "password";
    token.autocomplete = "off";
    token.spellcheck = false;
    token.placeholder = cfg.Connected ? "Paste a replacement token" : "Paste your token";
    const row = add(details, "div", "cs-actions");
    action(row, cfg.Connected ? "Verify & replace" : "Verify & connect", async () => {
      const secret = token.value.trim();
      token.value = "";
      if (secret) await verify(secret);
      else token.focus();
    }, "cs-primary");
    if (cfg.Connected) {
      action(row, "Disconnect", () => {
        const ask = add(details, "div", "cs-warning", "Disconnecting closes this account’s pending Threads drafts and approvals.");
        row.hidden = true;
        const buttons = add(ask, "div", "cs-actions");
        action(buttons, "Keep connected", () => { ask.remove(); row.hidden = false; });
        action(buttons, "Disconnect Threads", () => window.act("threadsDisconnect", {Name: cfg.Username}), "cs-danger");
      }, "cs-danger");
    }
  };

  window.threadsWeight = value => {
    let total = 0;
    for (const ch of value) {
      const r = ch.codePointAt(0);
      if (r >= 0x1f000 && r <= 0x1faff) total += 4;
      else if (r >= 0x2300 && r <= 0x27ff || r >= 0x2b00 && r <= 0x2bff ||
               r === 0x200d || r === 0xfe0f || r === 0x20e3) total += 3;
      else total++;
    }
    return total;
  };

  window.threadsLimit = action => {
    const text = $("#body");
    const counter = $("#threads-count");
    const button = modal.querySelector('[data-a="' + action + '"]');
    const update = () => {
      const n = window.threadsWeight(text.value.trim());
      counter.textContent = n + " / 500";
      counter.classList.toggle("over", n > 500);
      button.disabled = !n || n > 500;
    };
    text.addEventListener("input", update);
    update();
  };

  window.composeThreads = () => {
    if (!s.Threads?.Connected) return;
    dialog("New Threads post", '<p class="sub">From @' + esc(s.Threads.Username) + ' · Account default</p>' +
      input("Your text", "body", "", "Write a short observation or question.", 6) +
      '<div class="row x-limit"><small>English text without links or @mentions.</small><output id="threads-count" for="body"></output></div>',
      btn("threadsCompose", "Add to review", "check", "primary", s.Threads.Username));
    window.threadsLimit("threadsCompose");
  };
})();
