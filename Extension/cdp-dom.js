'use strict';

// Serialized into a fresh isolated CDP world. Keep all dependencies inside
// this function. Only fixed labels, counts and flags may cross the boundary.
globalThis.CircleDOMProbe = function () {
  const active = document.activeElement;
  const ready = document.readyState;
  const summary = {
    ready:ready==='complete'||ready==='interactive'?ready:'loading', visible:document.visibilityState==='visible',
    buttons:0, links:0, forms:0, dialogs:0, busy:0, errors:0, focus:'none', editors:[]
  };
  if (window!==window.top || !document.documentElement) return summary;
  const button = 'button,[role="button"],input:is([type="submit"],[type="button"],[type="reset"])';
  const link = 'a[href],[role="link"]';
  const candidate = 'textarea,[contenteditable]:not([contenteditable="false" i]),[role="textbox"][aria-multiline="true"]';
  const fields = 'input,select,[role="textbox"],[role="combobox"],[role="searchbox"]';
  const matches = (el,selector) => Element.prototype.matches.call(el,selector);
  const attr = (el,key) => Element.prototype.getAttribute.call(el,key);
  const focused = active && Element.prototype.closest.call(active,candidate);
  if (active && active!==document.body && active!==document.documentElement) {
    summary.focus = matches(active,button)?'button':matches(active,link)?'link':
      matches(active,fields) && !focused?'field':focused?'editor':'other';
  }

  // Consistent bounds even on a long, continuously growing timeline.
  const candidates = new Set(focused?[focused]:[]);
  const walker = document.createTreeWalker(document.documentElement,NodeFilter.SHOW_ELEMENT);
  for (let i=0;i<20000;i++) {
    const el = walker.nextNode();
    if (!el) break;
    if (matches(el,button)) summary.buttons++;
    if (matches(el,link)) summary.links++;
    if (matches(el,'form,[role="form"]')) summary.forms++;
    if (matches(el,'dialog[open],[role="dialog"],[role="alertdialog"]')) summary.dialogs++;
    if (attr(el,'aria-busy')==='true') summary.busy++;
    if (matches(el,'[role="alert"],[aria-invalid="true"]')) summary.errors++;
    if (candidates.size<32 && matches(el,candidate)) candidates.add(el);
  }

  // Ignore authentication and payment fields, including multiline custom
  // widgets. Never open subframes, inspect input values or follow links.
  const sensitive = /password|passphrase|passcode|secret|credential|private.?key|security.?code|token|payment|credit|debit|card.?(?:number|holder|expir|code|pin)|cc.?num|bank|account|routing|iban|recovery|seed.?phrase|verification|one.?time|sign.?in|log.?in|email|telephone|phone|address|authenticat|\b(otp|cvv|cvc|pin|ssn|2fa|mfa|cc|expiry)\b/i;
  const hints = ['id','class','name','aria-label','placeholder','data-placeholder','data-testid'];
  function eligible(el) {
    if (!(el instanceof HTMLElement) || matches(el,'input,select,form,[disabled],[readonly],[aria-multiline="false"],[aria-readonly="true"]')) return false;
    if (el.parentElement?.closest(candidate) || el.closest('[hidden],[inert],[aria-hidden="true"],[role="search"],[aria-disabled="true"]')) return false;
    if (el.hasAttribute('contenteditable') && !el.isContentEditable) return false;
    if (matches(el,'[autocomplete]:not([autocomplete="off" i],[autocomplete="on" i]),[inputmode]:not([inputmode="text" i])')) return false;
    if (el.maxLength>=0 && el.maxLength<=24) return false;
    const rect=el.getBoundingClientRect();
    if (!rect.width || !rect.height) return false;
    let parent=el;
    for (let depth=0;parent && depth<64;depth++,parent=parent.parentElement) {
      const css=getComputedStyle(parent);
      if (css.opacity==='0' || css.visibility!=='visible' || css.webkitTextSecurity && css.webkitTextSecurity!=='none') return false;
      if (depth<6 && hints.some(key=>sensitive.test((attr(parent,key)||'').slice(0,256).replace(/[_-]|([a-z])(?=[A-Z])/g,'$1 ')))) return false;
    }
    if (parent) return false;
    const labels = (attr(el,'aria-labelledby')||'').slice(0,256).split(/\s+/).slice(0,4)
      .map(id=>id && document.getElementById(id));
    labels.push(el.closest('label'),el.labels?.[0]);
    for (const label of labels) {
      if (!label) continue;
      const text = document.createTreeWalker(label,NodeFilter.SHOW_TEXT);
      for (let i=0;i<8;i++) {
        const node=text.nextNode();
        if (!node) break;
        if (!el.contains(node) && sensitive.test(node.data.slice(0,256))) return false;
      }
    }
    return true;
  }
  function inspect(el) {
    const area=el instanceof HTMLTextAreaElement;
    const result={kind:area?'textarea':el.isContentEditable?'contenteditable':'textbox',
      focused:el===focused,characters:0,innerCharacters:0,blocks:0,leaves:0,images:0,hidden:0,duplicates:0};
    const repeated=new Set();
    let remaining=512,units=32768;
    if (!area) {
      // Bound the entire subtree before asking innerText for a second
      // reading. Clipped or transparent descendants can appear there.
      const all=document.createTreeWalker(el,NodeFilter.SHOW_ELEMENT|NodeFilter.SHOW_TEXT);
      let n;
      while ((n=all.nextNode())) {
        if (--remaining<0) return;
        if (n.nodeType===Node.TEXT_NODE) {
          if ((units-=n.length)<0) return;
        } else if (matches(n,'input,textarea,select,iframe,form,[autocomplete],[inputmode="numeric"]')) return;
      }
    }
    function read(node,depth) {
      // Skip overly deep or large editors rather than present partial counts.
      if (depth>40) return undefined;
      if (node.nodeType===Node.TEXT_NODE) {
        if (node.length && repeated.has(node.data)) result.duplicates++;
        repeated.add(node.data);
        return node.data;
      }
      if (node.nodeType!==Node.ELEMENT_NODE) return null;
      const style=getComputedStyle(node);
      // clip-path also applies to static inline elements. innerText can
      // include these labels even though the entire painted area is gone.
      const clipped=style.clipPath==='inset(50%)' || style.contentVisibility==='hidden' ||
        ((style.position==='absolute' || style.position==='fixed') &&
          /^rect\(([^,]+), \1, \1, \1\)$/.test(style.clip));
      if (matches(node,'[hidden],[inert],style,script,.public-DraftEditorPlaceholder-root,[contenteditable="false"]:is([role="tooltip"],[role="status"],[role="alert"])') ||
          style.display==='none' || style.visibility!=='visible' || style.opacity==='0' || clipped) {
        result.hidden++;
        return null;
      }
      if (matches(node,'[data-block="true"],p,li')) result.blocks++;
      if (matches(node,'[data-text="true"]')) result.leaves++;
      if (node.tagName==='IMG') {
        result.images++;
        const alt=node.alt || node.getAttribute('aria-label') || '';
        if ((units-=alt.length)<0) return undefined;
        if (alt && matches(node,'[aria-hidden="true"],[role="presentation"]') &&
            [node.previousSibling,node.nextSibling].some(s=>s?.nodeType===Node.ELEMENT_NODE &&
              matches(s,'[data-text="true"]') && s.childNodes.length===1 && s.firstChild.nodeValue===alt && s.getClientRects().length)) {
          result.duplicates++;
          return null;
        }
        return alt;
      }
      if (node.tagName==='BR') return node.parentNode.childNodes.length===1?'':'\n';
      const lines=[];
      let inline='';
      for (const child of node.childNodes) {
        const text=read(child,depth+1);
        if (text===undefined) return undefined;
        if (text===null) continue;
        if (child.nodeType===Node.ELEMENT_NODE && matches(child,'[data-block="true"],div,p,li')) {
          if (inline) lines.push(inline);
          lines.push(text);
          inline='';
        } else inline+=text;
      }
      if (inline) lines.push(inline);
      return lines.join('\n');
    }
    if (area && el.textLength>units) return;
    const value=area?el.value:read(el,0);
    if (value==null || value.length>32768 || /^\s*(?:\d[ -]?){3,24}\s*$/.test(value)) return;
    result.characters=value.length;
    result.innerCharacters=area?value.length:el.innerText.length;
    if (result.innerCharacters>32768) return;
    return result;
  }
  for (const el of candidates) {
    if (!eligible(el)) continue;
    const item=inspect(el);
    if (item) summary.editors.push(item);
    if (summary.editors.length===6) break;
  }
  return summary;
};
