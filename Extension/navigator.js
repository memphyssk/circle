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
  let taken=false, snapshot=null, opening=null, sortOpening=null;
  function takeover(e) {
    if (e.isTrusted) { taken=true; snapshot=null; opening=null; sortOpening=null; }
  }
  for (const type of ['pointerdown','keydown','wheel','touchstart','dragstart','pagehide']) {
    addEventListener(type,takeover,{capture:true,passive:true});
  }
  for (const type of ['popstate','hashchange']) addEventListener(type,()=>{snapshot=null;opening=null;sortOpening=null;});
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
      if (!el || el.closest(excluded) || (root===document.body && el.closest(modal))) continue;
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
    if (taken || !document.body || !pathFor(location.pathname)) return true;
    if (all(document,privateUI).some(visible)) return true;
    return all(document,heading+', [role="alert"], '+modal).some(el=>
      !el.closest(content) && visible(el) && challenge.test(nameOf(el)));
  }
  function imageSafe() {
    // Screenshots include more than the text snapshot. Inspect only whether
    // a field is empty; never copy values, filenames or draft text. Empty
    // search boxes and composer placeholders are normal timeline chrome.
    if (taken || all(document,modal+',code,pre').some(visible)) return false;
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
  const personal=/^(?:me|my (?:profile|account|linkedin|page)|profile|(?:open |show )?(?:account|profile|me)(?: switcher)? menu|account|я|мой профиль|профиль|vous|yo|ich|eu|tu|io|moi)$/iu;
  const viewProfile=/^(?:profile|(?:view |open |go to )?(?:my |your )?profile|me|мой профиль|профиль|посмотреть профиль|voir le profil|ver perfil|profil anzeigen)$/iu;
  const forbidden=/\b(?:post|compose|publish|send|submit|share|comment|repost|tweet|reply|follow|unfollow|connect|invite|react|like|message|delete|remove|block|report|save|edit|create|upload|download|buy|subscribe|pay|switch|logout|login|confirm|accept|approve|decline|dismiss|sign (?:out|in)|log (?:out|in))\b/i;
  function globalNav(el) {
    if (el.closest(content+',aside,footer,'+modal+','+menu)) return null;
    const root=el.closest(nav);
    if (root?.closest('main,[role="main"]') && !root.matches('nav,[role="navigation"],[role="menubar"]')) return null;
    return root;
  }
  function reveal(el,label) {
    if (!globalNav(el) || !el.matches('button,[role="button"],[role="tab"]') ||
        el.closest('a,form,[role="link"],[role="menuitem"]') ||
        el.matches('[disabled],:disabled,[aria-disabled="true"],[aria-expanded="true"],[type="submit"],[form],[formaction],[download]') ||
        !label || forbidden.test(label) || typeof el.click!=='function') return '';
    const popup=el.matches('[aria-haspopup="true"],[aria-haspopup="menu"],[aria-expanded="false"],[aria-controls],[role="tab"]');
    const known=el.matches('.global-nav__primary-link-me-menu-trigger,[data-view-name="nav-me-trigger"],[data-testid="SideNav_AccountSwitcher_Button"]');
    if ((popup || known) && personal.test(label)) return 'account';
    // Let the model discover unfamiliar or localized menu names. The
    // accessibility contract must describe a menu, never just a button.
    if (el.matches('[aria-haspopup="menu" i],[aria-haspopup="true" i]') ||
        (popup && /^(?:more|menu|main menu|(?:show |open )?(?:navigation|navigation menu))$/i.test(label))) return 'navigation';
    return '';
  }
  function accountMenus() {
    const roots=new Set();
    if (!li) return roots; // The X switcher lists other accounts.
    const options=all(document,menu).filter(el=>visible(el) && !el.closest(content+',aside,footer,'+modal));
    for (const btn of all(document,'[aria-expanded="true"][aria-controls]')) {
      if (!globalNav(btn) || !personal.test(nameOf(btn))) continue;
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
  // Only a feed observation can offer timeline controls. Collect the visible
  // choices without changing the view or deciding which one to use.
  const sortName=/^(?:sort(?: (?:feed|posts))?(?: by)?|(?:feed|post) (?:sort|order))\s*[:·–-]?\s*(?:top|latest|newest(?: first)?|recommended|(?:most )?(?:relevant|recent))$/i;
  const sortChoice=/^(?:top|latest|newest(?: first)?|recommended|(?:most )?(?:relevant|recent)(?: first)?)$/i;
  const feedView=/^Select feed view:\s*Most (relevant|recent) first$/i;
  const timelineTabs=[/^for you$/i,/^following$/i];
  const updates=/^(?:(?:(?:see|show|view|load) )?(?:\d[\d,]*\+? )?new (?:posts?|updates?|tweets?)|(?:show|load) \d[\d,]*\+? (?:posts?|tweets?))$/i;
  const sortMenu='[role="menu"],[role="listbox"],.artdeco-dropdown__content';
  const homePath=li ? /^\/feed\/?$/ : /^\/home\/?$/;
  const feedContent='article,[role="article"],aside,[role="complementary"],footer,'+
    '[data-testid="tweet"],[data-testid="UserCell"],[data-testid^="tweetTextarea_"],'+
    '.share-box-feed-entry__top-bar,.share-box-feed-entry__wrapper,[data-view-name="share-box"],[data-testid="toolBar"],'+
    '[data-view-name="feed-full-update"],[data-view-name="feed-update"],[data-view-name="feed-update-v2"],'+
    '[data-view-name="feed-activity"],[data-view-name="feed-commentary"],.feed-shared-update-v2,'+
    '[data-activity-id],[data-urn*="urn:li:"],[data-id*="urn:li:"],.comments-comment-item,.comments-comment-entity';
  const feedForeign=feedContent+',[role="listitem"]';
  // The new LinkedIn timeline renders its sort header as a list item.
  // Keep the general list-item exclusion for posts and other controls.
  function orderHeader(el) {
    if(!li || el.closest(feedContent))return false;
    const row=el.closest('[role="listitem"]');
    if(!row || row.hasAttribute('componentkey') || !row.closest('[role=list]') ||
       !row.closest('main,[role=main]') || row.parentElement?.closest('[role=listitem]') ||
       row.querySelector(feedForeign+',form,[data-testid="expandable-text-box"],a[href*="/in/"],'+
         'a[href*="/feed/update/"],a[href*="/posts/"],[aria-label^="Open control menu for post by "]'))return false;
    const triggers=all(row,'button[aria-expanded],[role=button][aria-expanded]').filter(b=>
      !b.closest(sortMenu+',a,form') && feedView.test(nameOf(b)) && visible(b));
    return triggers.length===1 && (el===triggers[0] || !!el.closest(sortMenu));
  }
  // Named buttons support older markup. A semantic tab group or bound
  // select menu also lets the agent interpret the site's own vocabulary.
  // Never treat a generic button, link or arbitrary hover menu as a tab.
  function feedName(el,pattern,semantic=false) {
    if (el.closest(excluded+','+modal+',[disabled],[aria-disabled="true"],[role="link"]') ||
        (el.closest(feedForeign) && !((pattern===feedView || pattern===sortChoice) && orderHeader(el))) ||
        el.matches(':disabled,[type="submit"],[form],[formaction],[download],[target]') ||
        el.querySelector('a[href],input,textarea,select,[contenteditable],[role="textbox"]') ||
        !visible(el) || typeof el.click!=='function') return '';
    const anchor=el.closest('a');
    // X implements its timeline tabs as same-page anchors.
    if (anchor && (li || !el.matches('[role="tab"]') || anchor.href!==location.href ||
        anchor.matches('[target],[download]'))) return '';
    const label=nameOf(el);
    if (!label || label.length>130 || (!semantic && !pattern?.test(label))) return '';
    const visibleName=pieces(el,200).map(p=>p.value).join(' ');
    if (pattern===feedView) {
      const current=label.match(feedView)?.[1];
      if(!current || visibleName && ![label,'Most '+current+' first'].some(n=>n.toLowerCase()===visibleName.toLowerCase()))return '';
      return label;
    }
    if (semantic && (!pattern?.test(label) || visibleName && !pattern.test(visibleName))) {
      if (forbidden.test(label+' '+visibleName) || visibleName.length>120 ||
          el.querySelector('button,[role="button"],[role="tab"],[role="link"],[role="checkbox"]') ||
          el.matches('[aria-pressed],[role="switch"],[popovertarget],[commandfor]')) return '';
      return (visibleName && visibleName.toLowerCase()!==label.toLowerCase() ?
        label+' · '+visibleName : label).slice(0,170);
    }
    if (visibleName && !pattern.test(visibleName)) return '';
    if (visibleName && pattern!==updates &&
        visibleName.toLowerCase().split(' ').at(-1)!==label.toLowerCase().split(' ').at(-1)) return '';
    return label;
  }
  function sortTrigger(el) {
    if (!el.matches('button,[role="button"]') || el.matches('[role="tab"]') || globalNav(el)) return '';
    // A sort picker can be rendered as an ARIA listbox, in a portal or
    // with an explicit reference to the popup. Do not expose a bare menu.
    const semantic=el.matches('[aria-haspopup="listbox" i],[aria-haspopup="menu" i],[aria-haspopup="true" i]') &&
      el.matches('[aria-controls],[aria-owns],[aria-expanded]') &&
      /sort|order|trier|tri par|orden|сортир|сначала|порядок|classifi|ordina|sortier|並べ替|排序|정렬/iu.test(nameOf(el));
    if(feedView.test(nameOf(el)))return feedName(el,feedView);
    return feedName(el,sortName,semantic);
  }
  const activeTab=el=>el.matches('[aria-selected="true"],[aria-current="true"],[aria-current="page"]');
  function semanticTabs(root) {
    const groups=[];
    for (const list of all(root,'[role="tablist"]')) {
      if (!visible(list) || list.closest(feedForeign+','+excluded+','+modal) || list.querySelector('[role="tablist"]')) continue;
      const tabs=all(list,'[role="tab"]').filter(visible);
      if (tabs.length<2 || tabs.length>12 || tabs.filter(activeTab).length!==1) continue;
      const items=tabs.map(el=>({el,label:feedName(el,null,true)}));
      if (items.every(c=>c.label) && new Set(items.map(c=>c.label)).size===items.length) groups.push(items);
    }
    return groups.length===1 ? groups[0] : [];
  }
  function sortPanels() {
    return all(document,sortMenu).filter(el=>visible(el) && !el.closest(excluded+','+modal) &&
      (!el.closest(feedForeign) || orderHeader(el)));
  }
  function sortPanel(trigger) {
    if (trigger.getAttribute('aria-expanded')==='false') return null;
    const panels=sortPanels(), linked=trigger.getAttribute('aria-controls') || trigger.getAttribute('aria-owns');
    if (linked) return panels.find(p=>p.id===linked) || null;
    // A portal is eligible only after this agent opened its trigger and
    // only if one new menu appeared. Never adopt an unrelated open menu.
    if (sortOpening?.trigger!==trigger || sortOpening.href!==location.href ||
        Date.now()>=sortOpening.expires) return null;
    const fresh=panels.filter(p=>!sortOpening.before.has(p));
    return fresh.length===1 ? fresh[0] : null;
  }
  function feedChoices() {
    const choices=new Map();
    const out={choices,view:'Network feed · current view unavailable'};
    if (!homePath.test(location.pathname)) {
      out.view=li && /\/recent-activity(?:\/|$)/.test(location.pathname) ?
        'Personal activity page · network feed elsewhere' : 'Outside network feed';
      return out;
    }
    if (all(document,modal).some(visible)) return out;
    const roots=all(document,'main,[role="main"]').filter(visible);
    // LinkedIn can keep a second, accessibility-only main mounted while the
    // live feed is hydrating. Prefer the one main that owns the feed picker
    // instead of discarding every feed choice during that repaint. The
    // picker remains bounded to a single visible control below.
    const pickerRoots=roots.filter(root=>all(root,'button,[role="button"],[role="tab"]')
      .some(el=>feedView.test(el.getAttribute('aria-label')||'') && visible(el)));
    let root=roots.length===1 ? roots[0] : pickerRoots.length===1 ? pickerRoots[0] : null;
    // LinkedIn's live SDUI can momentarily expose the feed picker through a
    // separate accessibility main while the rest of the feed is mounted in
    // another main. Keep one unique, visible first-party picker as a bounded
    // recovery root during that repaint.
    if (!root && li) {
      const livePickers=all(document,'button,[role="button"],[role="tab"]').filter(el=>
        visible(el) && feedView.test(el.getAttribute('aria-label')||'') &&
        !el.closest(excluded+','+modal+','+sortMenu+','+article,[role="article"],aside,footer));
      if (livePickers.length===1) root=livePickers[0].parentElement;
    }
    if (!root) return out;
    const nodes=all(root,'button,[role="button"],[role="tab"]').slice(0,800)
      .filter(el=>!el.closest(sortMenu));
    function offer(pattern,kind,role='button') {
      const options=nodes.filter(el=>el.matches(role==='tab'?'[role="tab"]':'button:not([role="tab"]),[role="button"]'))
        .map(el=>({el,label:feedName(el,pattern)})).filter(item=>item.label);
      if (options.length!==1) return null;
      const {el,label}=options[0];
      choices.set(el,{role,label,kind});
      return el;
    }
    if (li) {
      const triggers=nodes.map(el=>({el,label:sortTrigger(el)})).filter(c=>c.label);
      let sort=triggers.length===1 ? triggers[0].el : null;
      // Some SDUI rows place the picker under a feed list-item wrapper. The
      // accessible label is still the site's exact sort control, so retain a
      // single visible candidate after the stricter row resolver declines it.
      if (!sort) {
        const loose=all(document,'button,[role="button"]').filter(el=>
          visible(el) && feedView.test(el.getAttribute('aria-label')||'') &&
          !el.closest(excluded+','+modal+','+sortMenu+','+article,[role="article"],aside,footer));
        if (loose.length===1) {
          sort=loose[0];
          if (!nodes.includes(sort)) nodes.push(sort);
          const label=nameOf(sort);
          if (label) choices.set(sort,{role:'button',label,kind:'sort'});
        }
      }
      if (sort) {
        const label=triggers[0]?.label || nameOf(sort);
        choices.set(sort,{role:'button',label,kind:'sort'});
        const panel=sortPanel(sort), expanded=!!panel || sort.getAttribute('aria-expanded')==='true';
        const trigger=choices.get(sort);
        trigger.selected=!expanded;
        trigger.label+=expanded?' (current, expanded)':' (current)';
        out.view='Network feed · '+trigger.label;
        if (panel) {
          const items=all(panel,'[role="menuitem"],[role="menuitemradio"],[role="option"],button,.artdeco-dropdown__item');
          const leaves=items.filter(el=>!items.some(other=>other!==el && el.contains(other)));
          for (const el of leaves) {
            const label=feedName(el,sortChoice,el.matches('[role="option"],[role="menuitemradio"]'));
            if (!label || el.closest(sortMenu)!==panel) continue;
            const selected=el.matches('[aria-selected="true"],[aria-checked="true"]');
            choices.set(el,{role:'button',label:label+(selected?' (selected)':''),kind:'order',scope:panel});
          }
        }
      }
    }
    if (!choices.size) {
      // Preserve the familiar rendering on sites with loose tabs outside
      // a tablist. Unknown labels need the stronger semantic group above.
      const tabs=semanticTabs(root);
      for (const {el,label} of tabs) choices.set(el,{role:'tab',label,kind:'timeline'});
      if (!li && !tabs.length) {
        for (const pattern of timelineTabs) offer(pattern,'timeline','tab');
      }
      const current=Array.from(choices).filter(([el])=>activeTab(el));
      if (current.length===1) {
        const control=current[0][1];
        control.selected=true;
        control.label+=' (selected)';
        out.view='Network feed · '+control.label;
      }
    }
    offer(updates,'refresh');
    return out;
  }
  // The reader can check the selected view while the page re-renders. No
  // direct route or text label can on its own establish a model's choice.
  globalThis.CircleTimeline=Object.freeze({
    selected(){
      if (taken || !homePath.test(location.pathname)) return '';
      const active=Array.from(feedChoices().choices.values()).filter(v=>v.selected);
      return active.length===1 ? active[0].label : '';
    }
  });
  function scan(feed=false) {
    const roots=accountMenus(), routes=new Set(), candidates=new Set(), entries=[];
    const isMenuItem=el=>Array.from(roots).some(root=>root.contains(el));
    const {choices,view}=feed?feedChoices():{choices:new Map(),view:''};
    const nodes=new Set([...choices.keys(),...all(document,'a[href],button,[role="button"],[role="tab"]').slice(0,2500)]);
    for (const el of nodes) {
      if (el.closest(excluded+','+modal) || el.matches('[aria-disabled="true"],[disabled]')) continue;
      const rect=rectangle(el);
      if (!rect) continue;
      const inMenu=isMenuItem(el), siteNav=globalNav(el);
      const box=[rect.x,rect.y,rect.w,rect.h].map(Math.round).join(',');
      let region=siteNav?'navigation':el.closest('aside,[role="complementary"]')?'aside':'main';
      const control=choices.get(el);
      const role=control?.role || (el.matches('a[href]')?'link':el.getAttribute('role')==='tab'?'tab':'button');
      const raw=el.getAttribute('href') || '';
      const label=control?.label || nameOf(el);
      let path='';
      if (control) {
        region='feed';
      } else if (role==='link') {
        if (siteNav) {
          let local='';
          try { const u=new URL(el.href); if (u.origin===origin) local=u.pathname; } catch {}
          const match=local.match(li?/^\/(mynetwork|notifications|messaging)(?:\/|$)/:/^\/(home|notifications|messages|i\/bookmarks)(?:\/|$)/);
          if (match) routes.add(match[1]);
        }
        path=pathFor(raw);
        if (!path || pathFor(el.href)!==path || el.hasAttribute('download')) continue;
        const profile=api?.profile(path);
        const explicit=el.matches(li ? '[data-view-name="nav-me-view-profile"],[data-view-name="nav-settings__view-profile"]' :
          '[data-testid="AppTabBar_Profile_Link" i],[data-testid="SideNav_Profile_Link" i]');
        if (profile && (siteNav || inMenu) && !el.closest(content+',aside,footer,'+modal) &&
            (explicit || viewProfile.test(label))) {
          region='account';
          candidates.add(profile);
        }
        // A feed task can investigate the same links as any other task.
        // Links inside posts remain ordinary links, never account evidence.
      } else {
        if (sortName.test(label) || feedView.test(label) || timelineTabs.some(pattern=>pattern.test(label)) || updates.test(label)) continue;
        region=reveal(el,label);
        if (!region) continue;
      }
      const state=JSON.stringify(['aria-expanded','aria-controls','aria-haspopup','role','type','aria-checked','aria-selected','aria-current','aria-describedby','aria-owns']
        .map(key=>el.getAttribute(key)));
      entries.push({el,raw,rect,state,kind:control?.kind,scope:control?.scope || siteNav || el.closest(menu) || el.parentElement,
        public:{role,label:label || path.slice(0,200),path,region,box,...(control?.selected?{selected:true}:{})}});
    }
    if (candidates.size>1) return null;
    const rank={feed:-1,account:0,navigation:1,main:2,aside:3};
    entries.sort((a,b)=>rank[a.public.region]-rank[b.public.region]);
    const options=entries.slice(0,80);
    options.forEach((v,i)=>{v.public.id=i+1;});
    return {options,feed,view,signedIn:routes.size>=2 || (routes.size>=1 && candidates.size===1),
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
    if (!feed) sortOpening=null;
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
  function sameTarget(a,b) {
    return !!a && !!b && a.el===b.el && a.scope===b.scope && a.raw===b.raw &&
      a.state===b.state && JSON.stringify(a.public)===JSON.stringify(b.public);
  }
  // Capture is asynchronous. Before forwarding pixels require the original
  // clear snapshot, same page and controls, and a fresh privacy check. This
  // preflight does not spend the one-use action token.
  function checkImage(token) {
    const prev=snapshot;
    if (!prev?.imageSafe || prev.token!==token || Date.now()>=prev.expires ||
        location.href!==prev.href || isPrivate() || !imageSafe()) return denied();
    const fresh=scan(prev.feed);
    if (!fresh || fresh.context!==prev.context || fresh.options.length!==prev.options.length ||
        !fresh.options.every((entry,i)=>sameTarget(entry,prev.options[i])) ||
        summarize(fresh.view)!==prev.summary) return denied();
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
    if (!old || msg.token!==old.token) return denied();
    snapshot=null;
    if (Date.now()>=old.expires || location.href!==old.href || isPrivate()) return denied();
    const fresh=scan(old.feed);
    if (!fresh || fresh.context!==old.context) return denied();
    const id=msg.target ?? 0;
    if (!Number.isInteger(id) || id<0 || id>80) return denied();
    const prev=old.options[id-1], entry=fresh.options[id-1];
    if (id && !sameTarget(entry,prev)) return denied();
    if (msg.action==='inspect' && entry) return inspect(entry,fresh);
    if (msg.action==='scrollUp' || msg.action==='scrollDown') {
      const scroller=scrollTarget(entry?.el || all(document,'main,[role="main"]').find(visible));
      if (!scroller) return denied();
      const direction=msg.action==='scrollUp'?-1:1;
      const before=scroller.scrollTop;
      // An untargeted return to LinkedIn's feed picker must work even
      // after the preceding scan has scrolled hundreds of screens.
      const top=li && old.feed && !id && direction<0 && homePath.test(location.pathname)
        ? -before : direction*Math.ceil(Math.min(scroller.clientHeight,innerHeight)*0.75);
      scroller.scrollBy({top,behavior:'instant'});
      const moved=scroller.scrollTop-before;
      if(msg.liveLog===true && Number.isFinite(moved))
        return {ok:true,pixels:Math.max(-1000000,Math.min(1000000,Math.round(moved)))};
      return {ok:true};
    }
    if (msg.action!=='open' || !entry) return denied();
    const {role,path,region}=entry.public;
    if (role==='link') return {ok:true,path,region};
    const {el,rect}=entry;
    const hit=document.elementFromPoint(rect.x+rect.w/2,rect.y+rect.h/2);
    if (!hit || !el.contains(hit)) return denied();
    if (region==='feed' && old.feed && entry.kind) {
      sortOpening=entry.kind==='sort' ? {trigger:el,href:location.href,expires:Date.now()+90000,before:new Set(sortPanels())} : null;
      el.click();
      return {ok:true,region};
    }
    if (!reveal(el,nameOf(el))) return denied();
    opening={trigger:el,href:location.href,expires:Date.now()+90000,before:new Set(all(document,menu).filter(visible))};
    el.click();
    return {ok:true,region};
  }
  // A local, text-free preflight for verified feed scans. Do not spend or
  // replace a pending model token, and detect reloads even at identical URLs.
  const documentStamp=crypto.randomUUID().replace(/-/g,'');
  function feedSurface() {
    if (taken) return {state:'takeover'};
    if (!document.body) return {state:'loading'};
    if (!pathFor(location.pathname)) return {state:'unsupported'};
    if (isPrivate()) return {state:'blocked'};
    if (location.origin==='https://x.com' && all(document,modal).some(visible)) return {state:'dialog'};
    return {state:'ready',document:documentStamp};
  }
  chrome.runtime.onMessage.addListener((message,sender,reply)=>{
    if (!message || sender?.id!==chrome.runtime.id || sender.tab ||
        (sender.url && sender.url!=='chrome-extension://'+chrome.runtime.id+'/worker.js')) return;
    if (message.op==='run' || message.op==='cancel') { snapshot=null; opening=null; sortOpening=null; return; }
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
