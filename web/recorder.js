(() => {
  "use strict";
  // A separate modal keeps the parent interview or review card intact. No
  // microphone samples enter the DOM, the Go agent, settings or diagnostics.
  let active, language = "en";
  const valid = input => input.isConnected && !input.disabled && !input.readOnly &&
    (!input.closest("dialog") || input.closest("dialog").open);
  const scope = () => JSON.stringify([s.Live, s.Config?.Account, s.Config?.XAccount, s.Config?.Email]);

  function record(input) {
    if (active || !valid(input)) return;
    const source = input.value, account = scope();
    const start = input.selectionStart, end = input.selectionEnd;
    const replace = end > start;
    const prefix = replace ? source.slice(0, start) : source;
    const suffix = replace ? source.slice(end) : "";
    const dialog = document.createElement("dialog");
    dialog.id = "cv-recorder";
    dialog.setAttribute("aria-labelledby","cv-heading");
    dialog.innerHTML = `
      <div class="row"><h2 id="cv-heading">Voice answer</h2>
        <span class="cv-timer" aria-label="Recording time"></span></div>
      <div class="cv-indicator"><i></i><strong role="status"></strong>
        <span class="spacer"></span><small></small></div>
      <textarea rows="6" aria-label="Transcript" placeholder="Your words will appear here…" readonly></textarea>
      <div class="cv-caption"><span class="cv-guide"></span><span class="cv-limit"></span></div>
      <div class="cv-error" role="alert"></div>
      <div class="actions">
        <button type="button" class="btn cv-cancel">Cancel</button>
        <div class="spacer"></div>
        <button type="button" class="link cv-fallback" hidden>Mac Dictation</button>
        <button type="button" class="btn cv-more" hidden>Record more</button>
        <button type="button" class="btn primary cv-stop" disabled>Stop</button>
        <button type="button" class="btn primary cv-use" hidden></button>
      </div>`;
    const get = selector => dialog.querySelector(selector);
    const preview = get("textarea"), status = get("strong"), engine = get("small");
    const guide = get(".cv-guide"), limit = get(".cv-limit"), problem = get(".cv-error");
    const stop = get(".cv-stop"), use = get(".cv-use"), more = get(".cv-more");
    const fallback = get(".cv-fallback"), clock = get(".cv-timer");
    use.textContent = replace ? "Replace selection" : input.id==="feedback" ? "Use direction" : "Insert text";
    let ticket, timer, began, prior, sequence = 0;
    const stillHere = () => valid(input) && scope() === account && input.value === source;
    function leave() {
      if (active?.dialog !== dialog) return;
      clearTimeout(timer);
      if (ticket) window.circle.voice("cancel", ticket).catch(()=>{});
      ticket = null;
      active = null;
      preview.value = "";
      dialog.close();
      dialog.remove();
    }
    active = {dialog, stillHere, leave};
    function composed() {
      const phrase = preview.value.trim();
      const gap = !replace && prefix && !/\s$/.test(prefix) ? " " : "";
      return prefix + gap + phrase + suffix;
    }
    function check() {
      const extra = input.maxLength >= 0 ? composed().length - input.maxLength : 0;
      limit.textContent = extra > 0 ? extra + " characters over" : "";
      use.disabled = !preview.value.trim() || extra > 0 || !stillHere();
    }
    function ready(error = "") {
      clearTimeout(timer);
      ticket = null;
      dialog.dataset.phase = "done";
      const hasText = !!preview.value.trim();
      status.textContent = hasText ? "Edit your transcript" : "Recording stopped";
      engine.textContent = "";
      problem.textContent = error;
      fallback.hidden = !error || !window.circle.dictate;
      guide.textContent = hasText ? (replace ? "Replace the selected text." : "Insert at the end of your answer.") : "";
      stop.hidden = true;
      more.hidden = use.hidden = false;
      more.textContent = hasText ? "Record more" : "Try again";
      preview.readOnly = false;
      check();
      if (hasText) preview.focus();
    }
    async function request(action) {
      const id = ticket, order = ++sequence;
      clearTimeout(timer);
      try {
        const result = await window.circle.voice(action, id, language);
        if (id !== ticket || order !== sequence) return;
        if (!stillHere() || result.phase === "closed") return leave();
        const text = result.text || "";
        preview.value = prior + (prior && text ? " " : "") + text;
        preview.scrollTop = preview.scrollHeight;
        if (result.phase === "done") return ready(result.error);
        dialog.dataset.phase = result.phase;
        stop.disabled = result.phase !== "recording";
        if (result.phase === "recording") {
          began ||= Date.now();
          const seconds = Math.min(55,Math.floor((Date.now() - began) / 1000));
          clock.textContent = "0:" + String(seconds).padStart(2, "0") + " / 0:55";
          status.textContent = "Listening";
          engine.textContent = result.local ? "On this Mac" : "Apple Speech";
          guide.textContent = "Speak naturally. You can edit or add more after stopping.";
        } else if (result.phase === "finishing") {
          status.textContent = "Finishing transcript…";
        }
        timer = setTimeout(() => request("status"), 250);
      } catch {
        if (id !== ticket || order !== sequence) return;
        window.circle.voice("cancel", id).catch(()=>{});
        ready("The recorder could not connect. Try again or use Mac Dictation.");
      }
    }
    function begin() {
      if (ticket || !stillHere()) return;
      ticket = Array.from(crypto.getRandomValues(new Uint32Array(4)), n=>n.toString(16)).join("-");
      prior = preview.value.trim();
      began = 0;
      stop.disabled = true;
      stop.hidden = false;
      more.hidden = use.hidden = fallback.hidden = true;
      preview.readOnly = true;
      clock.textContent = problem.textContent = engine.textContent = "";
      status.textContent = "Getting the microphone ready…";
      guide.textContent = "Apple Speech transcribes on this Mac when available, otherwise through Apple.";
      request("start");
    }
    stop.onclick = () => {
      if (stop.disabled || !ticket) return;
      stop.disabled = true;
      request("stop");
    };
    more.onclick = begin;
    get(".cv-cancel").onclick = leave;
    dialog.oncancel = leave;
    dialog.onclose = leave;
    dialog.onkeydown = event => event.stopPropagation();
    preview.oninput = check;
    fallback.onclick = async () => {
      // Keep fallback dictation in the preview to preserve Cancel semantics.
      preview.focus();
      preview.setSelectionRange(preview.value.length,preview.value.length);
      try {
        if (await window.circle.dictate()) return;
      } catch {}
      problem.textContent = "Enable Dictation in System Settings → Keyboard and use your Mac’s Dictation shortcut.";
    };
    use.onclick = () => {
      check();
      if (ticket || use.disabled) return;
      const next = composed();
      leave();
      input.value = next;
      input.focus();
      const position = next.length - suffix.length;
      input.setSelectionRange(position,position);
      input.dispatchEvent(new Event("input",{bubbles:true}));
    };
    document.body.append(dialog);
    dialog.showModal();
    begin();
  }

  // Register only prose editors. Settings secrets, imports, exact quotes and
  // diagnostic reports do not offer recording. Each render creates fresh fields.
  const eligible = [
    ".iv-field textarea", ".am-compose textarea", ".fm-field textarea", "#idea-goal",
    "[data-opinion]", "[data-goal=Focus]", ".mem-field textarea", "#rl-text",
    ".ag-notes textarea", ".ag-guest textarea", ".cs-field textarea.cs-input",
    "#modal textarea:not(#samples,#comment)", "#modal input#title"
  ].join(",");
  const attached = new WeakSet();
  function attach(input) {
    if (!window.circle?.voice || attached.has(input) || input.readOnly || input.disabled || input.closest("#backup-setup")) return;
    const label = input.closest("label");
    if (label?.textContent.trim().startsWith("Exact ")) return;
    attached.add(input);
    const controls = document.createElement("span");
    controls.className = "cv-controls";
    const button = document.createElement("button");
    button.type = "button";
    button.className = "cv-record";
    const answer = input.id.startsWith("iv-");
    button.title = "Record up to 55 seconds with Apple Speech. You can add more after stopping.";
    button.innerHTML = icon("voice");
    button.append(answer ? "Record answer" : input.id==="feedback" ? "Record direction" : "Record");
    button.setAttribute("aria-haspopup","dialog");
    button.onclick = () => record(input);
    controls.append(button);
    if (!navigator.language.toLowerCase().startsWith("en")) {
      const locale = document.createElement("select");
      locale.setAttribute("aria-label","Spoken language");
      locale.append(new Option("English","en"), new Option("Mac language","system"));
      locale.value = language;
      locale.onchange = () => {
        language = locale.value;
        document.querySelectorAll(".cv-controls select").forEach(s=>s.value=language);
      };
      controls.append(locale);
    }
    (label || input).after(controls);
  }
  const observer = new MutationObserver(records => {
    if (active && !active.stillHere()) active.leave();
    if (!window.circle?.voice) return;
    for (const change of records) for (const el of change.addedNodes) {
      if (el.nodeType !== Node.ELEMENT_NODE || !el.isConnected) continue;
      if (el.matches(eligible)) attach(el);
      el.querySelectorAll(eligible).forEach(attach);
    }
  });
  for (const id of ["view","modal"]) {
    const root = document.getElementById(id);
    observer.observe(root, {childList:true, subtree:true, attributes:true, attributeFilter:["open"]});
  }
  window.addEventListener("pagehide",()=>active?.leave());
  window.addEventListener("circle-event",event=>{
    if (["navigate","fatal"].includes(event.detail?.event)) active?.leave();
  });
})();
