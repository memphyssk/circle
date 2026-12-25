/* Private data enters this view only through properties and textContent. */
(() => {
  "use strict";
  let selected = "accounts";
  window.showAccountSettings = () => { selected = "accounts"; };
  window.openSettingsSection = key => {
    if (!["accounts","routine","cloud","mac"].includes(key)) return;
    selected = key;
    window.go("settings");
  };
  window.showRoutineSettings = site => {
    window.openSettingsSection("routine");
    if (!site) return;
    const field = document.getElementById("cs-write-" + site);
    if (!field) return;
    field.closest("details").open = true;
    field.scrollIntoView({block:"center"});
  };
  function bridgeStatus(config) {
    const current = config.CircleVersion;
    const installed = config.Version;
    const outdated = !!(config.Bridge && installed && installed !== current);
    const newer = outdated && /^[0-9]+\.[0-9]+\.[0-9]+$/.test(installed) &&
      installed.localeCompare(current, "en", {numeric:true}) > 0;
    return {outdated, newer, canControl: !!config.Bridge && !outdated};
  }
  // A Chrome status event redraws Settings. Preserve only recent, unsent
  // choices for this exact profile in this same native connection.
  const pairingEdits = new Map();
  // Pairing is persistent. Chrome’s latest observation is independent and
  // can change while Circle navigates its own tab. Share this distinction
  // across Accounts, Ask Me, Today, Activity and Studio.
  window.socialAccount = (config, key) => {
    const x = key === "x", name = x ? "X" : "LinkedIn";
    const saved = x ? config.XAccount : config.Account;
    const visible = x ? config.XObserved : config.Observed;
    const active = x ? config.XConnected : config.Connected;
    const mismatch = !!(saved && visible && saved !== visible);
    const state = x ? config.XState : config.LinkedInState;
    const keep = x ? config.XKeep : config.LinkedInKeep;
    const {outdated, newer, canControl} = bridgeStatus(config);
    const domain = x ? "x.com" : "www.linkedin.com";
    const reports = {
      missing: keep ? ["Waiting for tab", "Circle opens its own tab when a regular Chrome window is available."] :
        ["Tab closed", "Turn on Keep tab open to let Circle restore its tab automatically."],
      loading: ["Loading tab", ""],
      sleeping: ["Tab asleep", keep ? "Circle will try to wake its tab." : "Check now to wake Circle’s tab."],
      discovering: ["Finding profile", "Circle is checking the signed-in account in its " + name + " tab."],
      unavailable: ["Tab unavailable", "Circle couldn’t reach its " + name + " tab. Retry detection to check again."],
      noAccess: ["Site access needed", "In Chrome, open Extensions → Manage Extensions → Circle Bridge → Details and allow access to " + domain + "."],
      noScript: ["Bridge didn’t load", "Circle Bridge didn’t respond on " + domain + ". Check its site access in Chrome, then retry detection."],
      unidentified: ["Profile unverified", "Circle reached " + name + " but couldn’t confirm the signed-in account."],
      signedOut: ["Sign-in needed", "Finish signing in or verifying your account in Circle’s " + name + " tab."],
      conflict: ["Multiple profiles", "Circle found conflicting account details. Confirm the active account in " + name + " before retrying."],
      ready: ["Profile detected", ""]
    };
    const [label, hint] = !canControl ? [
      newer ? "Update Circle" : outdated ? "Update extension" : config.BridgeUnavailable ? "Bridge unavailable" : "Waiting for Chrome",
      outdated ? "See Accounts to match the Circle and Bridge versions." : "Start Chrome with Circle Bridge enabled."
    ] : Object.hasOwn(reports, state) ? reports[state] : ["Checking Chrome", ""];
    const attention = ["noScript","noAccess","signedOut","conflict","unidentified","unavailable"].includes(state);
    const status = active ? "Connected" : mismatch ? "Profile mismatch" : visible ?
      saved ? "Paired · verify in Accounts" : "Ready to pair" :
      saved ? "Paired · " + label[0].toLowerCase() + label.slice(1) : config.Bridge ? label : "Not paired";
    return {key, name, saved, visible, active, state, keep, status, mismatch, label, hint, canControl, attention, canScan: canControl && !!config.Version};
  };
  function checkedAt(seconds) {
    if (!seconds) return "";
    const time = new Date(seconds * 1000);
    const options = {hour:"numeric", minute:"2-digit", second:"2-digit"};
    if (time.toDateString() !== new Date().toDateString()) Object.assign(options, {month:"short",day:"numeric"});
    return "Checked " + time.toLocaleString("en-US", options);
  }
  const icons = {
    chrome: '<circle cx="12" cy="12" r="9"/><circle cx="12" cy="12" r="3.6"/><path d="M12 8.4h8M9 14 5 6.5m10.5 6.6-4.1 7.7"/>',
    linkedin: '<rect x="3" y="3" width="18" height="18" rx="4"/><path d="M8 11v6m0-9v.2M12 11v6m0-3.5c0-3 5-4 5 .4V17"/>',
    x: '<path d="M4 4h5l11 16h-5zM4 20l6.8-7.5M13.2 11.5 20 4"/>',
    mail: '<rect x="3" y="5" width="18" height="14" rx="3"/><path d="m4 7 8 6 8-6"/>',
    day: '<circle cx="12" cy="12" r="4"/><path d="M12 2v3m0 14v3M2 12h3m14 0h3M5 5l2 2m10 10 2 2M5 19l2-2M17 7l2-2"/>',
    pen: '<path d="M5 15 16 4q1-1 2 0l2 2q1 1 0 2L9 19l-5 1ZM14 6l4 4"/>',
    mac: '<rect x="3" y="4" width="18" height="13" rx="2"/><path d="M8 21h8m-4-4v4"/>',
    lock: '<rect x="5" y="10" width="14" height="11" rx="2"/><path d="M8 10V7a4 4 0 0 1 8 0v3m-4 4v3"/>',
    demo: '<path d="M4 5h16M8 5v5l-4 8q-1 2 2 2h12q3 0 2-2l-4-8V5M7 14h10"/>'
  };

  function node(parent, tag, klass, text) {
    const child = document.createElement(tag);
    if (klass) child.className = "cs-" + klass;
    if (text !== undefined) child.textContent = text;
    parent.append(child);
    return child;
  }
  function section(parent, glyph, title, status = "", active = false) {
    const panel = node(parent, "section", "panel");
    const header = node(panel, "div", "heading");
    const icon = node(header, "span", "icon");
    icon.setAttribute("aria-hidden", "true");
    icon.innerHTML = '<svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round">' + icons[glyph] + '</svg>';
    node(header, "h3", "title", title);
    if (status) node(header, "span", active ? "ok" : "state", status);
    return panel;
  }
  const note = (parent, text) => node(parent, "p", "note", text);
  const actions = parent => node(parent, "div", "actions");
  function navigatorInfo(parent, config, paused, authBusy) {
    const box = node(parent, "div", "navigator");
    const enabled = !!config.NavigatorEnabled && !paused;
    const heading = node(box, "div", "heading");
    node(heading, "strong", "label", "AI navigation");
    node(heading, "span", enabled ? "ok" : "state", paused ? "Paused" : authBusy ? "Checking OpenAI account" : enabled ? "On" : "OpenAI needed");
    if (!enabled && !paused && !authBusy) {
      button(heading, "OpenAI settings", () => window.openAccounts("astra"));
    }
    note(box, config.DeviceBrowser ? "Apple Intelligence on this Mac can read feeds and handle approved LinkedIn messages, X replies, and standard X image posts using text. Connect OpenAI for screenshot analysis, writing, invitations and other publishing formats." : "The agent can browse X and LinkedIn. Posts and replies require approval. Discover controls automatic connection requests and follows. Each decision uses your OpenAI plan, credits or API billing.");
    if(config.DeviceWriter)note(box,"In Review, open Adjust → Rewrite on Mac to preview wording for standard posts and comments. Only saved revisions go to your workspace.");
    note(box, "To check delivery it can inspect posts, your X Replies tab and your own messages in the approved LinkedIn conversation. Screenshots are optional. Manage “Allow AI screenshots” in Chrome’s Circle Bridge popup.");
    const site = config.NavigatorSite === "linkedin" ? "LinkedIn" : config.NavigatorSite === "x" ? "X" : "";
    const step = config.NavigatorStep;
    if (!config.NavigatorStatus && !site) return;
    const progress = node(box, "div", "navigation-progress");
    progress.setAttribute("role","status");
    if (site) {
      const parts = [site];
      if (Number.isInteger(step) && step > 0) {
        const verify=config.NavigatorVerifying;
        parts.push("Step " + step + (config.NavigatorFeedProgress ? " of 6" : config.NavigatorPublishing && !verify ? " of 16" : ""), verify ? "Verifying delivery" : config.NavigatorPublishing ? "Publishing" : config.NavigatorVision ? "Text and screenshot" : "Text and controls");
      }
      node(progress, "strong", "", parts.join(" · "));
    }
    if (config.NavigatorStatus) node(progress, "span", "", config.NavigatorStatus);
  }
  function button(parent, text, action, kind = "") {
    const b = node(parent, "button", "button", text);
    b.type = "button";
    if (kind) b.classList.add("cs-" + kind);
    b.addEventListener("click", async () => {
      if (b.disabled) return;
      b.disabled = true;
      try { await action(); }
      catch (err) { window.toast(err?.message || "This action is unavailable."); }
      finally { b.disabled = false; }
    });
    return b;
  }
  function field(parent, label, placeholder, type = "text") {
    const row = node(parent, "label", "field");
    node(row, "span", "label", label);
    const input = node(row, type === "textarea" ? "textarea" : "input", "input");
    if (type !== "textarea") input.type = type;
    input.autocomplete = type === "password" ? "new-password" : "off";
    input.spellcheck = false;
    input.placeholder = placeholder;
    return input;
  }
  function toggle(parent, title, detail, checked, disabled = false) {
    const label = node(parent, "label", "toggle");
    const words = node(label, "div", "words");
    node(words, "span", "label", title);
    if (detail) note(words, detail);
    const input = node(label, "input", "switch");
    input.type = "checkbox";
    input.setAttribute("role", "switch");
    input.setAttribute("aria-label", title);
    input.checked = !!checked;
    input.disabled = !!disabled;
    return input;
  }

  window.renderSettings = async function renderSettings(root, s) {
    const page = node(root, "div", "page");
    const config = s.Config || {};
    const jobs = s.Jobs || [];
    const host = window.circle || {};
    async function apply(method, params = {}, message = "") {
      const result = await window.act(method, params);
      if (result === false || result == null) return;
      if (message) window.toast(message);
      if (page.isConnected && typeof window.refresh === "function") await window.refresh(true);
    }

    if (!s.Live) {
      selected = "accounts";
      pairingEdits.clear();
      const card = section(page, "demo", "Demo workspace", s.Config?.WorkspaceURL ? "Online sample data" : "Local only", true);
      note(card, "Try out approvals, revise a post or star someone. Circle uses fictional people and simulated outcomes here. Your personal workspace stays separate.");
      const row = actions(card);
      button(row, "Use personal workspace", () => apply("workspace"), "primary");
      button(row, "Reset demo", () => {
        if (window.confirm("Restore the sample people and posts? Your changes in this demo will be discarded.")) return apply("resetDemo", {}, "Demo restored.");
      });
      const intro = section(page, "lock", "When you switch");
      note(intro, "You choose whether to pair Chrome, connect Gmail or sign in to OpenAI. Existing connections and saved settings are available again when you return to your personal workspace.");
      return;
    }

    const bar = node(page, "div", "bar");
    const tabs = node(bar, "div", "tabs");
    tabs.setAttribute("role", "group");
    tabs.setAttribute("aria-label", "Settings sections");
    const panels = {};
    const tabButtons = {};
    function select(name) {
      selected = name;
      for (const [id, container] of Object.entries(panels)) {
        container.hidden = id !== name;
        tabButtons[id].setAttribute("aria-pressed", String(id === name));
      }
    }
    for (const [key, label] of [["accounts","Accounts"], ["routine","Daily routine"], ["cloud","Cloud"], ["mac","This Mac"]]) {
      panels[key] = node(page, "div", "pane");
      tabButtons[key] = button(tabs, label, () => select(key), "tab");
    }
    select(selected);
    button(bar, s.Paused ? "Resume agent" : "Pause agent", () => apply("pause"), s.Paused ? "primary" : "");
    if (s.Paused) {
      const warning = node(page, "p", "warning", "Paused. Scheduled checks and new sends are on hold.");
      bar.after(warning);
    }

    const c = config;
    const growth = s.Scout?.Growth;
    function growthHint(site) {
      if (growth?.[site] !== "auto") return "";
      const limit = growth[site+"Limit"];
      const action = site === "X" ? "follow up to " + limit + (limit === 1 ? " person" : " people") + " on X" :
        "send up to " + limit + " LinkedIn invitation" + (limit === 1 ? "" : "s") + (growth.Note ? " with an optional note" : "");
      return " Discover can " + action + " per day without review.";
    }
    const accounts = panels.accounts;
    // Both sites share one extension and native host. Pairing and write
    // access are deliberately separate for each signed-in identity.
    const bridgeVersion = c.CircleVersion;
    const {outdated, newer, canControl} = bridgeStatus(c);
    const versionLabel = bridgeVersion ? "Circle " + bridgeVersion + " · " : "";
    const bridgeLabel = versionLabel + (c.Bridge ? "Bridge " + c.Version :
      c.BridgeUnavailable ? "Unavailable" : c.Registered ? "Waiting for Chrome" : "Setup needed");
    const chrome = section(accounts, "chrome", "Chrome bridge",
      bridgeLabel, canControl);
    if (c.BridgeUnavailable) {
      node(chrome,"p","warning","Circle couldn’t start its browser connection. Quit any other copies of Circle, then relaunch the app.");
    } else if (!canControl) {
      if (outdated) node(chrome,"p","warning",newer
        ? "Update Circle on your Mac to " + c.Version + " to match Circle Bridge."
        : "Update Circle Bridge to " + bridgeVersion + " to let Circle manage its own tabs.");
      const steps = node(chrome, "ol", "steps");
      if (!c.Registered && !c.Bridge) node(steps,"li",null,"Choose Register bridge below to link this Mac to Chrome.");
      if (newer) node(steps,"li",null,"Quit Circle, replace the app in Applications, then reopen it.");
      else if (outdated) node(steps,"li",null,"Replace the contents of the existing extension folder with the new files, then reload Circle Bridge at chrome://extensions.");
      else node(steps,"li",null,"If Circle Bridge is missing, choose Show extension or unzip Circle-Bridge-" + bridgeVersion + ". In chrome://extensions, enable Developer mode and use Load unpacked to select the folder with manifest.json.");
      node(steps,"li",null,"Circle finds each signed-in profile in its own tab. Confirm any new accounts below.");
    } else {
      note(chrome,"Circle uses a separate Chrome window for LinkedIn and X. Discussions uses temporary background tabs to read public Reddit pages.");
      navigatorInfo(chrome, c, s.Paused, s.Astra?.Busy);
    }
    const bridge = actions(chrome);
    button(bridge, "Show extension", async () => {
      if (!host.openExtensionFolder) return window.toast("Open Circle on your Mac to reveal its extension.");
      await host.openExtensionFolder();
    });
    button(bridge, c.Registered || c.Bridge ? "Repair bridge" : "Register bridge",
      () => apply("install", {}, "Bridge registered. Open Circle Bridge in Chrome."));
    button(bridge, "Refresh status", () => window.refresh(true));

    const networks = node(accounts, "div", "networks");
    function accountPanel(x) {
      const key = x ? "x" : "linkedin";
      const {name:site, visible:signed, saved, active:connected, mismatch, state, label, hint, attention} = window.socialAccount(c,key);
      const write = x ? c.XWrite : c.Write;
      const automatic = growthHint(site);
      const card = section(networks, key, site+" account", connected ? write ? automatic ? "Live actions" : "Live approvals" : "Read only" :
        mismatch ? "Profile mismatch" : saved ? "Paired" : signed ? "Ready to pair" : "Not paired", connected);
      card.dataset.site = key;
      const status = node(card,"div","tab-status");
      status.setAttribute("role","status");
      node(status, "span", canControl && state === "ready" ? "seen" : canControl && attention ? "attention" : "unseen", label);
      if (canControl && c.LastProbe) node(status,"span","time",checkedAt(c.LastProbe));
      if (hint && canControl) note(card, hint);
      if (saved && signed === saved && !connected) note(card, "This is a new installation of Circle Bridge. Confirm this profile again to link it to Chrome.");
      if (connected) {
        const d = s.Interview || {};
        const current = d.Network === key;
        const reading = current && ["readingProfile", "readingPosts", "analyzing"].includes(d.Stage);
        const ready = current ? d.DeepAt : x && d.XReading?.Summary;
        note(card, reading && d.Detail ? d.Detail : ready ? "Your writing profile is available in Ask Me." :
          "Circle reads your original posts automatically after pairing.");
        button(actions(card), ready ? "View writing profile" : "View profile progress", () => window.go("interview"));
      }
      if (saved) node(card, "p", "identity", "Paired · " + saved);
      if (signed && signed !== saved && !connected) node(card, "p", "identity", "Detected · " + signed);
      if (mismatch) node(card, "p", "warning", "Return to the paired profile in Chrome. Circle cannot act for this other account.");
      const controls = actions(card);
      let keep;
      async function command(Action, Enabled = false) {
        // A successful send precedes the tab report. Leave the switch at
        // the requested value until Chrome sends its changed event.
        if (page.contains(document.activeElement)) document.activeElement.blur();
        status.querySelector(".cs-pending")?.remove();
        const pending = node(status, "span", "pending", Action === "keep" ? "Saving…" : "Checking…");
        function reset() {
          pending.remove();
          if (keep?.disabled) {
            keep.checked = !!(x ? c.XKeep : c.LinkedInKeep);
            keep.disabled = false;
          }
        }
        try {
          await host.call("browserTab", {Live:true,Site:key,Action,Enabled});
        } catch (error) {
          reset();
          window.toast(error?.message || "Chrome didn’t receive this request.");
          if (page.isConnected) await window.refresh(true);
          return;
        }
        setTimeout(() => {
          if (!pending.isConnected) return;
          reset();
          if (accounts.hidden) return;
          window.toast("Waiting for Circle Bridge to report its tab status.");
          window.refresh();
        }, 12000);
      }
      const signIn = canControl && state === "signedOut";
      const openLabel = signIn ? "Sign in to " + site : canControl ? "Show tab" : saved || signed ? "Open Chrome" : "Connect " + site;
      if (!outdated && !c.BridgeUnavailable && state !== "noAccess") button(controls, openLabel, async () => {
        if (canControl) return command("open");
        if (!host.openChrome) return window.toast("Use the Circle Mac app to open Chrome.");
        await host.call("install", {Live:true});
        try { await host.openChrome(key); }
        finally { if (page.isConnected) await window.refresh(true); }
      }, signIn || !canControl && !saved && !signed ? "primary" : "");
      if (canControl) {
        const retry = attention && !signIn && state !== "noAccess";
        button(controls, retry ? "Retry detection" : "Check now", () => command("check"), retry ? "primary" : "");
        keep = toggle(card, "Keep tab open", "Restore this tab if it closes.", x ? c.XKeep : c.LinkedInKeep);
        keep.setAttribute("aria-label", "Keep " + site + " tab open");
        keep.onchange = () => {
          keep.disabled = true;
          void command("keep",keep.checked);
        };
      }
      if (!connected && !mismatch && signed) {
        const previous = pairingEdits.get(key);
        const edited = c.BridgeSession && previous?.session === c.BridgeSession && previous.signed === signed &&
          previous.saved === saved && previous.expires > Date.now() ? previous : null;
        if (!edited) pairingEdits.delete(key);
        const live = toggle(card,"Enable "+(automatic?"live ":"approved ")+site+" actions",(x?
          "Approve each X post or reply in Today." :
          "Approve posts, comments, replies, reactions and private messages in Today.")+automatic,edited?.live ?? true);
        const schedule = toggle(card,x?"Include X in daily checks":"Prepare a daily brief",
          "After 8 AM while Circle is running. This setting applies to all connected accounts.",
          edited?.schedule ?? ((x?c.Account:c.XAccount) ? !!c.Auto : true));
        note(card, "Circle uses your profile and posts with OpenAI to learn your writing style.");
        button(actions(card), x?"Pair X account":"Pair this profile", () => {
          pairingEdits.delete(key);
          return apply(x?"pairX":"pair", {Account:signed,Write:live.checked,Auto:schedule.checked},
            site + " paired. Follow the profile scan in Ask Me.");
        }, "primary");
        live.onchange = schedule.onchange = () => {
          pairingEdits.set(key,{session:c.BridgeSession,signed,saved,expires:Date.now()+120000,
            live:live.checked,schedule:schedule.checked});
        };
      } else pairingEdits.delete(key);
      if (connected) note(card, write ?
        "Circle can carry out approved "+site+" actions."+automatic :
        "Enable live actions in Daily routine to publish.");
      if (saved) {
        const row = actions(card);
        if (x && connected) {
          for (const source of ["following","followers"]) {
            button(row, "Import " + source, () => apply("readX", {Source:source}, "Checking X " + source + ". See Activity for coverage."))
              .disabled = !!s.Paused || jobs.length > 0;
          }
        }
        button(row, "Unpair "+site, () => {
          if (window.confirm("Unpair "+site+"? Circle will clear its approvals, imported observations and writing samples. Saved contacts remain.")) return apply(x?"unlinkX":"unlink");
        }, "danger");
      }
    }
    accountPanel(false);
    accountPanel(true);
    window.renderTelegram?.(accounts,s);
    window.renderThreads?.(accounts,s);

    const signingIn = jobs.includes("connect");
    const gmail = section(accounts, "mail", "Gmail or Google Workspace",
      signingIn ? "Signing in" : c.Email ? c.CanSend ? "Read and send" : "Read only" : "Not connected", !!c.Email);
    gmail.id = "gmail-settings";
    if (c.Email) node(gmail, "p", "identity", c.Email);
    if (signingIn) note(gmail, "Complete Google sign-in in your browser. Refresh status here when you’re done.");
    const details = node(gmail, "details", "details");
    details.open = !c.Email && !signingIn;
    node(details, "summary", null, c.Email ? "Reconnect or change access" : "Set up Google sign-in");
    note(details, "Use a Google Cloud OAuth client of type Desktop app. Complete sign-in in the browser. Circle never asks for your Google password.");
    const id = field(details, "OAuth client ID", "…apps.googleusercontent.com");
    id.value = c.ClientID || "";
    const secret = field(details, "Client secret", "Enter the desktop client secret if issued", "password");
    const send = toggle(details, "Request Gmail sending access", "Include email replies in Today.", c.Email?c.CanSend:true);
    const connect = button(actions(details), c.Email ? "Reconnect Google" : "Connect Google", async () => {
      if (!id.value.trim()) { id.focus(); return window.toast("Enter your desktop OAuth client ID first."); }
      const params = {ClientID: id.value.trim(), Secret: secret.value.trim(), Send: send.checked};
      secret.value = "";
      await apply("connect", params);
    }, "primary");
    connect.disabled = !!s.Paused || signingIn;
    if (c.Email || signingIn) {
      const row = actions(gmail);
      button(row, "Refresh status", () => window.refresh(true));
      if (c.Email) button(row, "Disconnect Gmail", () => {
        if (window.confirm("Disconnect Gmail? Circle will remove saved access and clear the email cards’ thread contents. Contacts stay saved. You can also revoke access in your Google account.")) return apply("disconnectMail");
      }, "danger");
    }
    window.renderAstra(accounts,s);
    note(accounts, s.Config?.WorkspaceURL ? "Your online workspace stores connected service credentials encrypted. Chrome sign-ins stay on this Mac." : "Circle encrypts saved credentials on this Mac. The encryption key lives in macOS Keychain.");

    const routine = panels.routine;
    const day = section(routine, "day", "Daily review");
    const defaults=s.Review?.Plan||{Minutes:5,Time:"09:00",Mode:"custom",Goal:""};
    const row=node(day,"div","review-options");
    const time=field(row,"Briefing time","","time");
    time.id="review-time";time.value=defaults.Time;
    const reviewSelect=(title,id,list,current)=>{
      const label=node(row,"label","field");
      node(label,"span","label",title);
      const input=node(label,"select","input");input.id=id;
      for(const [k,v] of list)node(input,"option",null,v).value=k;
      input.value=String(current);
      return input;
    };
    const minutes=reviewSelect("Time budget","review-minutes",[1,2,3,4,5].map(m=>[m,m+" min · "+(m*4)+" cards"]),defaults.Minutes);
    const mode=reviewSelect("Planning","review-mode",[["full","Autonomous"],["focused","Focused"],["custom","Keep individual settings"]],defaults.Mode);
    const detail=node(day,"p","note");
    const modeHint=()=>{detail.textContent=({full:"Circle finds discussions and drafts follow-ups across platforms for review.",focused:"Keep scheduled posts and routine account checks. Pause extra discussion searches, idea generation and follow-ups.",custom:"Keep the planner, ideas and discussion settings you selected separately."})[mode.value]};
    mode.onchange=modeHint;modeHint();
    const goal=field(day,"Objective","Grow reach and start useful conversations.","textarea");
    goal.value=defaults.Goal||"";goal.maxLength=Math.max(600,goal.value.length);goal.id="review-goal";
    note(day,(c.WorkspaceURL?"Scheduled checks and Telegram briefings follow your online workspace’s time zone. ":"Telegram uses your local briefing time while Circle is running. ")+"Allow about 15 seconds per decision. Manual drafts can fill any of the 20 regular daily slots.");
    const auto = toggle(day, "Run daily checks", "Daily preparation starts at or after 8 AM local time. While Circle runs, it scans feeds every 30 minutes from 7 AM to 11 PM, with a deep scan every 4 hours. Daily checks include starred profiles.", c.Auto);
    if (growth) {
      note(day, "Network growth runs independently of daily checks and planning mode. Discover has separate daily limits of up to 20 LinkedIn invitations and 5 X follows.");
      button(actions(day), "Manage network growth", () => window.go("scout"));
    }
    const advanced=node(routine,"details","advanced");
    node(advanced,"summary","","Publishing, frequency and writing");
    const delivery=section(advanced,"day","Accounts and timing");
    const write = toggle(delivery, "Allow live LinkedIn actions",
      c.Connected || c.Write ? "Turning this off clears pending LinkedIn approvals."+growthHint("LinkedIn") : "Pair a verified LinkedIn account first.", c.Write, !c.Connected && !c.Write);
    const xWrite = toggle(delivery, "Allow live X actions",
      c.XConnected || c.XWrite ? "Turning this off clears pending X approvals."+growthHint("X") : "Pair a verified X account first.", c.XWrite, !c.XConnected && !c.XWrite);
    write.id="cs-write-LinkedIn";xWrite.id="cs-write-X";
    function volumeControl(id,label,min,value,disabled) {
      const row = node(delivery,"div","volume");
      const countLabel = node(row,"label","label",label);
      const count = node(row,"select","count");
      count.id=id;
      countLabel.htmlFor=id;
      for (let n=min; n<=4; n++) node(count,"option",null,n===0?"Off":String(n)).value=String(n);
      count.value=String(value);
      if (disabled) count.selectedOptions[0].textContent="Off";
      count.disabled=disabled;
      return count;
    }
    const count = volumeControl("cs-volume","LinkedIn posts per day",1,c.Posts||1,!c.Account && !!c.XAccount);
    const xCount = volumeControl("cs-xvolume","X posts per day",0,c.XAccount ? c.XPosts??1 : 0,!c.XAccount);
    const freq = node(delivery,"div","volume");
    const freqLabel=node(freq,"label","label","Notification and own-post checks");
    const monitor=node(freq,"select","count");monitor.id="cs-monitor";freqLabel.htmlFor=monitor.id;
    for(const [value,label] of [[0,"Off"],[30,"30 min"],[60,"1 hour"],[120,"2 hours"],[240,"4 hours"]])node(monitor,"option",null,label).value=String(value);
    monitor.value=String(c.MonitorMinutes||0);
    note(delivery, "When daily checks are on, this interval refreshes notifications, your own posts and replies from 8 AM to 9 PM local time. Feed scans run separately.");
    note(delivery, "Posts, replies and other regular actions share 20 daily slots across all accounts. LinkedIn invitations and X follows use their own limits.");

    const writing = section(advanced, "pen", "Writing and images", s.Astra?.Label || "Local drafts", c.AI);
    note(writing, "Public drafts aim for maximum attention with a specific, technical take and a sense of humor. Circle can challenge consensus. With starred contacts, the relationship comes first.");
    const style = field(writing, "Writing preferences", "Add your preferences for tone, examples or phrases to avoid.", "textarea");
    style.maxLength = 1200;
    style.value = c.Style || "";
    window.offerPerspective(style,s,"style");
    note(writing,"A connected writer receives source text, writing examples and edits. It can also personalize replies, including private Gmail text.");
    if(s.GiphyOnly)note(writing,"Circle automatically attaches an existing GIPHY meme. GIPHY receives short searches and media requests. Your connected writer compares public GIPHY frames with the draft. You can change the match before approval.");
    const images = s.GiphyOnly?{checked:false,disabled:true}:toggle(writing, "Generate images with OpenAI", "Requires a separately billed API key in Accounts. Otherwise Circle draws the illustration in your workspace.",c.CloudImages, !c.CanGenerateImages);
    button(actions(routine), "Save routine", async () => {
      if(!time.value){time.focus();return window.toast("Choose a local briefing time.")}
      const params = {Review:{Time:time.value,Minutes:Number(minutes.value),Mode:mode.value,Goal:goal.value.trim()},Posts:Number(count.value), XPosts:Number(xCount.value), Auto:auto.checked, Write:write.checked, XWrite:xWrite.checked,
        Style:style.value.trim(), CloudImages:images.checked && !images.disabled,MonitorMinutes:Number(monitor.value)};
      await apply("options", params, "Daily routine saved.");
    }, "primary");

    if (c.WorkspaceURL) {
      const storage = section(panels.cloud, "lock", "Online workspace", "Connected", true);
      note(storage, c.WorkspaceURL);
      note(storage, "The service stores your contacts, drafts, feed, history and connected service credentials. Scheduled tasks continue when you close Circle. Browser tasks require this Mac and Chrome.");
      note(storage, "Your workspace is already online. The optional export below is separate from Railway volume backups. Check the backup schedule in Railway.");
      note(storage, "The backup option below is an additional encrypted export. Its status is separate from Railway volume backups.");
      note(storage, "Pause the agent here to hold new sends and scheduled checks. Backups are separate from this workspace.");
    }
    window.renderBackup?.(panels.cloud,s,{section,node,note,button,field,actions});
    window.renderWatch?.(panels.cloud,s,{section,node,note,button,field,actions,toggle});
    const system = section(panels.mac, "mac", "App behavior");
    const login = toggle(system, "Open Circle at login", "macOS may ask you to allow this in Login Items.", false, true);
    note(system, "To keep scheduled work running after you close the window, choose Keep Running When Closed from Circle’s menu bar icon. Quitting Circle stops work.");
    window.renderPhone(panels.mac,s);
    const local = section(panels.mac, "lock", "Your workspace");
    note(local, s.Config?.WorkspaceURL ? "Circle stores contacts, tasks, drafts and history in your encrypted online workspace. The demo has separate sample data." : "Circle stores your personal workspace in an encrypted database on this Mac. The demo has its own sample data. Switching to it leaves your saved accounts in place.");
    button(actions(local), "Switch to demo", () => apply("workspace"));
    if (host.getLoginEnabled && host.setLoginEnabled) {
      try {
        login.checked = await host.getLoginEnabled();
        login.disabled = false;
        login.onchange = async () => {
          login.disabled = true;
          const next = login.checked;
          try {
            login.checked = await host.setLoginEnabled(next);
            if (next && !login.checked) window.toast("Check Login Items in System Settings.");
          } catch (error) {
            login.checked = !next;
            window.toast(error.message);
          } finally { login.disabled = false; }
        };
      } catch { note(system, "Check Login Items in System Settings to update this option."); }
    } else note(system, "Login options are available in the Mac app.");
  };
})();
