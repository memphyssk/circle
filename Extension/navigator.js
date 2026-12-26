/* Read-only observations for the agent window. Expose visible text, links
   and controls across the site. The worker performs all link and address
   navigation. No page command, arbitrary click, input or submit API. */
(() => {
  'use strict';
  const origin=location.origin, li=origin==='https://www.linkedin.com';
  if (self!==top || (!li && origin!=='https://x.com')) return;
  const api=li ? globalThis.CircleBridge : globalThis.CircleX;
  const all=(root,selector)=>Array.from(root.querySelectorAll(selector));
  const nav='nav,[role="navigation"],[role="menubar"],header,[role="banner"],#global-nav,.global-nav';
  const menu='[role="menu"],[role="listbox"],[data-view-name="nav-settings-dropdown"],[data-view-name="nav-me-dropdown"],.global-nav__me-content';
  const content='article,[role="article"],[role="feed"],[data-testid="tweet"],[data-testid="UserCell"],'+
    '[data-view-name^="feed-"],.feed-shared-update-v2,[data-urn^="urn:li:activity:"],'+
    '[data-id^="urn:li:activity:"],[data-urn^="urn:li:comment:"],.comments-comment-item,.comments-comment-entity';
  const excluded='form,input,textarea,select,option,[contenteditable]:not([contenteditable="false"]),'+
    '[role="textbox"],[role="searchbox"],[role="combobox"],script,style,noscript,template,code,pre,iframe,canvas,'+
    '[hidden],[inert],[aria-hidden="true"]';
  const modal='[role="dialog"],[role="alertdialog"],dialog,[aria-modal="true"]';
  const heading='h1,h2,h3,h4,[role="heading"]';
  const privateUI='input[type="password" i],input[autocomplete*="password" i],input[autocomplete*="one-time-code" i],'+
    'input[name*="password" i],input[name*="otp" i],input[name*="captcha" i],iframe[src*="captcha" i],'+
    'iframe[src*="challenge" i],[data-sitekey],[data-test-id="challenge"],[data-testid="loginButton"],'+
    'form[action*="login" i],form[action*="challenge" i],[data-testid*="twoFactor" i],#captcha';
  const secret=/(?:\bbearer\s+\S+|-----BEGIN [\w ]*PRIVATE KEY|\bsk-[a-zA-Z0-9_-]{12,}|\beyJ[\w-]+\.[\w-]+\.[\w-]+|\b(?:api[_ -]?key|(?:access|refresh)[_ -]?token|password|passcode|secret|session(?:id)?|authorization|cookie|token)\s*[:=]\s*\S+|\b(?:verification|security|sign.in|login) code(?: is|:)?\s*\d{4,}|https?:\/\/\S+:\S+@)/i;
  const challenge=/^(?:(?:sign|log) in(?:\b|$)|please (?:sign|log) in\b|security (?:verification|check|challenge)|(?:verify|confirm) (?:your identity|you are human|you're human|your account)|(?:enter|send) (?:your |the |a )?(?:verification|security|authentication|one.time) code|(?:two.factor|two.step) (?:authentication|verification)|captcha\b|unusual (?:activity|traffic))/i;
  let snapshot=null, opening=null;
  function takeover(e) {
    // User gestures are observations for the browser agent. Clear stale
    // control bindings, then let the next agent turn reobserve the live page.
    if (e.isTrusted) { snapshot=null; opening=null; }
  }
  for (const type of ['pointerdown','keydown','wheel','touchstart','dragstart','pagehide']) {
    addEventListener(type,takeover,{capture:true,passive:true});
  }
  for (const type of ['popstate','hashchange']) addEventListener(type,()=>{snapshot=null;opening=null;});
  const blocked=()=>({path:'',summary:'',controls:[],token:'',blocked:true,signedIn:false,imageSafe:false});
  const denied=()=>({ok:false});
  const trim=s=>(s || '').replace(/[\s\u0000-\u001f\u007f\u202a-\u202e\u2066-\u2069]+/gu,' ').trim();
  function safeText(raw,max) {
    const value=trim(raw)
      .replace(/((?:https?:\/\/|\/)[^\s?#]*)[?#]\S+/gi,'$1')
      .replace(/\b[\w.-]+\.[a-z]{2,}(?:\/[^\s?#]*)?[?#]\S+/gi,'[link]')
      .replace(/[?#][\w.-]+=\S+/gi,'');
    if (secret.test(value)) throw Error('Private page');
    return value.replace(/[a-z0-9_-]{36,}/gi,'[redacted]').slice(0,max);
  }
  // Use one site-relative read policy for unknown layouts and familiar ones
  // alike. Keep functional link parameters (search terms, filters, comment
  // IDs) while discarding attribution and fragments. The page address itself
  // is reported without its query, which can include private session data.
  const tracking=/^(?:utm_.+|trk(?:Info)?|tracking(?:Id)?|source|ref(?:_src|_url)?|s|t|src)$/i;
  function pathFor(raw) {
    if (!raw || typeof raw!=='string' || raw.length>4096 || raw.startsWith('#') ||
        /[\\\0-\x20]/.test(raw) || /(?:^|\/)\.{1,2}(?:\/|[?#]|$)/.test(raw) ||
        /%(?:2f|5c|2e|25|3f|23)/i.test(raw.split(/[?#]/)[0])) return '';
    try {
      const url=new URL(raw,location.href);
      if (url.origin!==origin || url.protocol!=='https:' || url.username || url.password ||
          url.pathname.length>500 || secret.test(decodeURIComponent(url.pathname))) return '';
      for (const key of [...url.searchParams.keys()]) {
        if (tracking.test(key)) url.searchParams.delete(key);
      }
      const path=url.pathname+url.search;
      if (secret.test(decodeURIComponent(url.search)) || !CircleReadPath(path)) return '';
      return path;
    } catch { return ''; }
  }
  // Use clipped viewport rectangles for both observation and control binding.
  function clipped(rect,el) {
    let l=Math.max(0,rect.left), t=Math.max(0,rect.top), r=Math.min(innerWidth,rect.right), b=Math.min(innerHeight,rect.bottom);
    if (l>=r || t>=b) return null;
    for (let p=el;p;p=p.parentElement) {
      const css=getComputedStyle(p);
      if (css.display==='none' || css.visibility!=='visible' || Number(css.opacity)===0) return null;
      if (p!==el && css.display!=='contents' && (css.overflowX!=='visible' || css.overflowY!=='visible')) {
        const box=p.getBoundingClientRect();
        if (css.overflowX!=='visible') { l=Math.max(l,box.left); r=Math.min(r,box.right); }
        if (css.overflowY!=='visible') { t=Math.max(t,box.top); b=Math.min(b,box.bottom); }
        if (l>=r || t>=b) return null;
      }
    }
    return {x:l,y:t,w:r-l,h:b-t};
  }
  function rectangle(el) {
    if (!el?.isConnected || el.closest('[hidden],[inert],[aria-hidden="true"]')) return null;
    const rect=clipped(el.getBoundingClientRect(),el);
    if (rect || getComputedStyle(el).display!=='contents') return rect;
    for (const child of el.children) {
      const childBox=rectangle(child);
      if (childBox) return childBox;
    }
    return null;
  }
  const visible=el=>!!rectangle(el);
  function pieces(root,max) {
    const walker=document.createTreeWalker(root,NodeFilter.SHOW_TEXT);
    const range=document.createRange(), parts=[];
    let size=0,count=0;
    for (let n=walker.nextNode();n && size<max && ++count<=3000;n=walker.nextNode()) {
      const el=n.parentElement;
      if (!el || el.closest(excluded)) continue;
      const value=trim(n.nodeValue);
      if (!value) continue;
      range.selectNodeContents(n);
      if (!clipped(range.getBoundingClientRect(),el)) continue;
      const part=safeText(value,Math.min(max-size,600));
      if (!part) continue;
      const landmark=el.closest(heading);
      parts.push({el,value:part,landmark});
      size+=part.length+1;
    }
    return parts;
  }
  function nameOf(el) {
    const refs=trim(el.getAttribute('aria-labelledby')).split(' ').slice(0,4)
      .map(id=>id && document.getElementById(id)).filter(node=>node && visible(node) && !node.closest(excluded));
    const text=root=>pieces(root,200).map(p=>p.value).join(' ');
    const icon=Array.from(el.querySelectorAll('img[alt]')).find(img=>!img.closest(excluded)&&visible(img));
    return safeText(el.getAttribute('aria-label') || refs.map(text).join(' ') || text(el) ||
      el.getAttribute('title') || icon?.alt || '',200);
  }
  function isPrivate() {
    if (!document.body || !pathFor(location.pathname)) return true;
    if (all(document,privateUI).some(visible)) return true;
    return all(document,heading+', [role="alert"], '+modal).some(el=>
      !el.closest(content) && visible(el) && challenge.test(nameOf(el)));
  }
  function imageSafe() {
    // Screenshots include more than the text snapshot. Inspect only whether
    // a field is empty; never copy values, filenames or draft text. Empty
    // search boxes and composer placeholders are normal timeline chrome.
    if (all(document,modal+',code,pre').some(visible)) return false;
    for (const field of all(document,'input,textarea,select,[contenteditable="true"],[contenteditable=""],'+
        '[role="textbox"],[role="searchbox"],[role="combobox"]')) {
      if (field.matches('input[type="file"]') && field.files?.length) return false;
      if (!visible(field)) continue;
      if (field.matches('input,textarea')) {
        if (field.matches('input:is([type="submit"],[type="button"],[type="reset"],[type="checkbox"],[type="radio"],[type="range"])')) continue;
        if (field.value!=='') return false;
      } else if (field.matches('select')) {
        if (field.selectedIndex>0) return false;
      } else {
        if (field.querySelector('img,video,audio,canvas,iframe')) return false;
        const nodes=document.createTreeWalker(field,NodeFilter.SHOW_TEXT);
        for (let n=nodes.nextNode();n;n=nodes.nextNode()) {
          if (n.parentElement.closest('[hidden],[aria-hidden="true"],.public-DraftEditorPlaceholder-root')) continue;
          if (/[^\s\u200b-\u200f\ufeff]/u.test(n.nodeValue)) return false;
        }
      }
    }
    return true;
  }
  function globalNav(el) {
    if (el.closest(content+',aside,footer,'+modal+','+menu)) return null;
    const root=el.closest(nav);
    if (root?.closest('main,[role="main"]') && !root.matches('nav,[role="navigation"],[role="menubar"]')) return null;
    return root;
  }
  function reveal(el,label) {
    if (!el || !visible(el) || el.matches('[hidden],[inert]') ||
        !label || typeof el.click!=='function') return '';
    if (globalNav(el)) return 'navigation';
    if (el.closest(menu)) return 'menu';
    return el.closest('aside,[role="complementary"]') ? 'aside' : 'main';
  }
  function accountMenus() {
    const roots=new Set();
    if (!li) return roots; // The X switcher lists other accounts.
    const options=all(document,menu).filter(el=>visible(el) && !el.closest(content+',aside,footer,'+modal));
    for (const btn of all(document,'[aria-expanded="true"][aria-controls]')) {
      if (!globalNav(btn)) continue;
      const panel=document.getElementById(btn.getAttribute('aria-controls'));
      if (panel && visible(panel) && !panel.matches('main,nav,header,body') && !panel.closest(content+',aside,footer,'+modal)) roots.add(panel);
    }
    if (opening && opening.href===location.href && opening.expires>Date.now() && opening.trigger.isConnected &&
        opening.trigger.getAttribute('aria-expanded')!=='false') {
      const linked=opening.trigger.getAttribute('aria-controls');
      const panel=linked && document.getElementById(linked);
      const fresh=options.filter(el=>!opening.before.has(el));
      if (panel && fresh.includes(panel)) roots.add(panel);
      else if (fresh.length===1) roots.add(fresh[0]);
    }
    return roots;
  }
  // The agent sees every visible control with its live label and geometry.
  // No local code classifies a control as a feed, sort, refresh or timeline
  // choice. The page adapter only reports what is currently rendered.
  function scan(feed=false) {
    const roots=accountMenus(), routes=new Set(), candidates=new Set(), entries=[];
    const isMenuItem=el=>Array.from(roots).some(root=>root.contains(el));
    const view='';
    const nodes=new Set(all(document,'a[href],button,[role="button"],[role="tab"]').slice(0,2500));
    for (const el of nodes) {
      // Overlay controls are live page evidence too. Expose visible Close,
      // Dismiss and Cancel choices so the browser agent can clear a blocking
      // dialog instead of receiving an observation with no possible action.
      if (el.closest(excluded) || el.matches('[hidden],[inert]')) continue;
      const rect=rectangle(el);
      if (!rect) continue;
      const inMenu=isMenuItem(el), siteNav=globalNav(el);
      const box=[rect.x,rect.y,rect.w,rect.h].map(Math.round).join(',');
      let region=el.closest(modal)?'dialog':siteNav?'navigation':el.closest('aside,[role="complementary"]')?'aside':'main';
      const role=el.matches('a[href]')?'link':el.getAttribute('role')==='tab'?'tab':'button';
      const raw=el.getAttribute('href') || '';
      const label=nameOf(el);
      let path='';
      if (role==='link') {
        if (siteNav) {
          let local='';
          try { const u=new URL(el.href); if (u.origin===origin) local=u.pathname; } catch {}
          const match=local.match(li?/^\/(mynetwork|notifications|messaging)(?:\/|$)/:/^\/(home|notifications|messages|i\/bookmarks)(?:\/|$)/);
          if (match) routes.add(match[1]);
        }
        path=pathFor(raw);
        if (!path || pathFor(el.href)!==path || el.hasAttribute('download')) continue;
        const profile=api?.profile(path);
        if (profile && (siteNav || inMenu) && !el.closest(content+',aside,footer,'+modal)) {
          region='account';
          candidates.add(profile);
        }
        // A feed task can investigate the same links as any other task.
        // Links inside posts remain ordinary links, never account evidence.
      } else {
        region=reveal(el,label);
        if (!region) continue;
      }
      const state=JSON.stringify(['aria-expanded','aria-controls','aria-haspopup','role','type','aria-checked','aria-selected','aria-current','aria-describedby','aria-owns']
        .map(key=>el.getAttribute(key)));
      entries.push({el,raw,rect,state,scope:siteNav || el.closest(menu) || el.parentElement,
        public:{role,label:label || path.slice(0,200),path,region,box}});
    }
    entries.sort((a,b)=>a.public.region.localeCompare(b.public.region));
    const options=entries.slice(0,80);
    options.forEach((v,i)=>{v.public.id=i+1;});
    return {options,feed,view,signedIn:true,
      context:JSON.stringify([[...routes].sort(),[...candidates],innerWidth,innerHeight,scrollX,scrollY,view])};
  }
  function summarize(view) {
    const rows=['Viewport '+innerWidth+' × '+innerHeight];
    if (view) rows.push(view);
    let last=null;
    for (const {el,landmark,value} of pieces(document.body,6000)) {
      const source=landmark || el.closest('[aria-label*="breadcrumb" i],'+menu+','+nav+',main,[role="main"],aside,article,[role="article"]') || document.body;
      const prefix=landmark?'Heading':source.matches('[aria-label*="breadcrumb" i]')?'Breadcrumb':
        source.matches(menu)?'Menu':source.matches(nav)?'Navigation':source.matches('aside')?'Aside':
        source.matches('article,[role="article"]')?'Post':'Main';
      if (source===last) rows[rows.length-1]+=' '+value;
      else rows.push(prefix+' · '+value);
      last=source;
    }
    return rows.join('\n').slice(0,6000);
  }
  function observe(feed) {
    snapshot=null;
    if (isPrivate()) return blocked();
    const current=scan(feed);
    if (!current) return blocked();
    const summary=summarize(current.view);
    if (secret.test(summary)) return blocked();
    const token=crypto.randomUUID();
    snapshot={...current,href:location.href,expires:Date.now()+90000,token,summary,imageSafe:imageSafe()};
    return {path:location.pathname,summary,controls:current.options.map(entry=>entry.public),token,
      blocked:false,signedIn:current.signedIn,imageSafe:snapshot.imageSafe};
  }
  // Screenshots keep only the current privacy check. The agent decides whether
  // the current pixels resolve its question, without a stale snapshot binding.
  function checkImage(token) {
    if (isPrivate() || !imageSafe()) return denied();
    return {ok:true};
  }
  function scrollTarget(el) {
    for (let n=el;n && n!==document.body;n=n.parentElement) {
      if (/^(?:auto|scroll|overlay)$/.test(getComputedStyle(n).overflowY) && n.scrollHeight>n.clientHeight+1) return n;
    }
    return document.scrollingElement;
  }
  // A read of one observed affordance. Only bring back currently displayed
  // context, even when the element points at a hidden description or form.
  function inspect(entry,fresh) {
    const {el}=entry, c=entry.public;
    const detail=[c.role+' '+c.label.slice(0,68)];
    for (const attr of ['aria-current','aria-expanded','aria-checked','aria-selected','aria-haspopup']) {
      const state=el.getAttribute(attr);
      if (state && /^(?:true|false|menu|listbox|page|step|location)$/i.test(state))
        detail.push(attr.slice(5)+' '+state);
    }
    const visibleText=node=>visible(node) && !node.closest(excluded+','+modal) ?
      safeText(pieces(node,90).map(p=>p.value).join(' '),90) : '';
    const description=trim(el.getAttribute('aria-describedby')).split(' ').slice(0,3)
      .map(id=>id && document.getElementById(id)).filter(Boolean).map(visibleText).filter(Boolean);
    const text=visibleText(el);
    if (text && !c.label.includes(text)) detail.push(text);
    if (description.length) detail.push(description.join(' '));
    const list=el.closest('[role="tablist"],[role="group"],'+menu+','+nav);
    if (list) {
      const group=safeText(list.getAttribute('aria-label'),50);
      if (group) detail.push(group);
    }
    const other=fresh.options.filter(o=>o.el!==el && (list?list.contains(o.el):o.scope===entry.scope))
      .map(o=>o.public.label.slice(0,30)).slice(0,3);
    if (other.length) detail.push('Near '+other.join(', '));
    return {ok:true,detail:safeText(detail.join(' · '),216)};
  }
  function act(msg) {
    const old=snapshot;
    // The agent owns target meaning. Re-scan the live page for the requested
    // action and never reject it because an earlier observation was replaced.
    snapshot=null;
    if (isPrivate()) return denied();
    const fresh=scan(old?.feed || msg.feed===true);
    const id=msg.target ?? 0;
    if (!Number.isInteger(id) || id<0 || id>80) return denied();
    const entry=fresh.options[id-1];
    if (msg.action==='inspect' && entry) return inspect(entry,fresh);
    if (msg.action==='scrollUp' || msg.action==='scrollDown') {
      const scroller=scrollTarget(entry?.el || all(document,'main,[role="main"]').find(visible));
      if (!scroller) return denied();
      const direction=msg.action==='scrollUp'?-1:1;
      const before=scroller.scrollTop;
      // An untargeted return to LinkedIn's feed picker must work even
      // after the preceding scan has scrolled hundreds of screens.
      const top=direction*Math.ceil(Math.min(scroller.clientHeight,innerHeight)*0.75);
      scroller.scrollBy({top,behavior:'instant'});
      const moved=scroller.scrollTop-before;
      if(msg.liveLog===true && Number.isFinite(moved))
        return {ok:true,pixels:Math.max(-1000000,Math.min(1000000,Math.round(moved)))};
      return {ok:true};
    }
    // Every non-scroll, non-inspection action is an agent-selected click or
    // link activation. The adapter does not maintain a semantic action list.
    if (!entry) return denied();
    const {role,path,region}=entry.public;
    if (role==='link') return {ok:true,path,region};
    const {el,rect}=entry;
    const hit=document.elementFromPoint(rect.x+rect.w/2,rect.y+rect.h/2);
    if (!hit || !el.contains(hit)) return denied();
    if (!visible(el) || typeof el.click!=='function') return denied();
    opening={trigger:el,href:location.href,expires:Date.now()+90000,before:new Set(all(document,menu).filter(visible))};
    el.click();
    return {ok:true,region};
  }
  // A local, text-free preflight for verified feed scans. Do not spend or
  // replace a pending model token, and detect reloads even at identical URLs.
  const documentStamp=crypto.randomUUID().replace(/-/g,'');
  function feedSurface() {
    if (!document.body) return {state:'loading'};
    if (!pathFor(location.pathname)) return {state:'unsupported'};
    if (isPrivate()) return {state:'blocked'};
    if (location.origin==='https://x.com' && all(document,modal).some(visible)) return {state:'dialog'};
    return {state:'ready',document:documentStamp};
  }
  chrome.runtime.onMessage.addListener((message,sender,reply)=>{
    if (!message || sender?.id!==chrome.runtime.id || sender.tab ||
        (sender.url && sender.url!=='chrome-extension://'+chrome.runtime.id+'/worker.js')) return;
    if (message.op==='run' || message.op==='cancel') { snapshot=null; opening=null; return; }
    if (message.op==='feedSurface') {
      try { reply(feedSurface()); } catch { reply({state:'blocked'}); }
      return;
    }
    if (!['observePage','pageAction','checkImage'].includes(message.op)) return;
    const observing=message.op==='observePage';
    try { reply(observing?observe(message.goal==='feed'):message.op==='checkImage'?checkImage(message.token):act(message)); }
    catch { snapshot=null; reply(observing?blocked():denied()); }
  });
})();
