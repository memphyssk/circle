/* Account picker receives local opaque IDs, display labels and status only. */
(() => {
  "use strict";
  const add = (parent, tag, cls, text) => {
    const child = document.createElement(tag);
    child.className = cls;
    if (text) child.textContent = text;
    parent.append(child);
    return child;
  };
  const note = (parent, text) => add(parent, "p", "cs-note", text);
  const actions = parent => add(parent, "div", "cs-actions");
  const usage = () => window.circle.openExternal("https://chatgpt.com/settings/usage");
  function button(parent, title, action, cls = "", disabled = false) {
    const b = add(parent, "button", "cs-button " + cls, title);
    b.type = "button";
    b.disabled = disabled;
    b.onclick = async () => {
      b.disabled = true;
      try { await action(); }
      catch (e) { window.toast("Could not complete the OpenAI account change."); }
      finally { b.disabled = disabled; }
    };
    return b;
  }
  let detailsOpen = false;
  window.renderAstra = (root, s) => {
    const v = s.Astra;
    if (!s.Live || !v) return;
    const panel = add(root, "section", "cs-panel astra");
    const heading = add(panel, "div", "cs-heading");
    add(heading, "h3", "cs-title", "OpenAI");
    add(heading, "span", v.Enabled && !v.Blocked ? "cs-ok" : "cs-state", v.Label);
    const call = (method, params) => window.act(method, params);
    const command = (parent, title, method, ID = "", cls = "") =>
      button(parent, title, () => call(method, { ID }), cls, v.Busy);
    note(panel, "Use GPT-6.3 Astra for English drafts, replies and revisions. Circle sends writing samples and relevant sources to OpenAI, including for scheduled drafts. You approve posts and messages. Discover can automatically send LinkedIn invitations and follow people on X.");
    if (s.Config?.WorkspaceURL) {
      note(panel, "Continue with ChatGPT to use your plan or credits. This Mac handles sign-in. Your private service stores the grant encrypted and can use it for scheduled work while this Mac is offline.");
    } else note(panel, "Eligible writing uses your ChatGPT plan or credits. Circle checks this account for Astra before switching.");
    if (v.Busy) {
      add(panel, "p", "cs-note astra-progress", "Connecting to OpenAI… Complete any sign-in in your browser.").role = "status";
    } else {
      if (v.Blocked) add(panel, "p", "cs-warning", v.Blocked).role = "alert";
      if (v.Notice && v.Notice !== v.Blocked) note(panel, v.Notice).role = "status";
    }
    const row = actions(panel);
    command(row, "Continue with ChatGPT", "astraLogin", "", "astra-login");
    button(row, "Manage usage", usage, v.Blocked ? "cs-primary" : "");
    if (v.Enabled) command(row, "Use local text", "astraLocal");
    if (v.Accounts?.length) note(panel, "Use a saved account below to reconnect, or continue with ChatGPT to register another account.");
    for (const account of v.Accounts || []) {
      const active = account.ID === v.Active;
      const item = add(panel, "div", "astra-account");
      const info = add(item, "div", "astra-account-info");
      add(info, "strong", "cs-label", account.Name);
      note(info, !account.Connected ? "Signed out" : !account.Granted ? "Plan permission needed" :
        active ? v.Blocked ? "Selected · paused" : "Selected for writing" :
        account.Available ? "Connected" : "Astra access unconfirmed");
      if (account.Granted) command(item, active ? "Recheck access" : "Use this plan", "astraSelect", account.ID);
      command(item, account.Connected ? "Reauthorize" : "Sign in again", "astraLogin", account.ID);
      if (account.Connected) command(item, "Sign out", "astraLogout", account.ID, "cs-danger");
    }
    const details = add(panel, "details", "cs-details");
    details.open = detailsOpen;
    details.ontoggle = () => { if (details.isConnected) detailsOpen = details.open; };
    add(details, "summary", "", v.Key ? "Project API key · saved" : "Use a project API key");
    note(details, "API usage is billed separately by OpenAI. Choosing API writing switches all drafts to this key.");
    const label = add(details, "label", "cs-field");
    add(label, "span", "cs-label", v.Key ? "Replace API key" : "API key");
    const input = add(label, "input", "cs-input");
    input.type = "password";
    input.autocomplete = "new-password";
    input.spellcheck = false;
    input.placeholder = "sk-…";
    input.disabled = v.Busy;
    const save = async method => {
      const Key = input.value.trim();
      if (!Key) { input.focus(); window.toast("Enter a project API key first."); return; }
      input.value = "";
      await call(method, { Key });
    };
    const keys = actions(details);
    button(keys, "Verify and use API writing", () => save("astraKey"), "cs-primary", v.Busy);
    if (!s.GiphyOnly && (v.Plan || !v.Enabled)) button(keys, "Save for images only", () => save("astraImageKey"), "", v.Busy);
    if (v.Key && (v.Plan || !v.Enabled)) command(keys, "Use saved key for writing", "astraAPI");
    if (v.Key) command(keys, "Remove key", "astraRemoveKey", "", "cs-danger");
    button(keys, "Get API key", () => window.circle.openExternal("https://platform.openai.com/api-keys"));
    if (v.Welcome && !document.querySelector(".astra-welcome")) {
      const modal = add(document.body, "dialog", "astra-welcome");
      modal.setAttribute("aria-labelledby", "astra-welcome-title");
      add(modal, "h2", "", "You’re using your ChatGPT plan").id = "astra-welcome-title";
      add(modal, "p", "", v.Account);
      add(modal, "p", "", "Circle uses your plan or credits for eligible drafts and revisions. Review limits and manage access in ChatGPT settings.");
      const footer = actions(modal);
      button(footer, "Manage usage", usage);
      button(footer, "Got it", () => modal.close(), "cs-primary");
      modal.onclose = () => { modal.remove(); call("astraWelcome"); };
      modal.showModal();
    }
  };
})();
