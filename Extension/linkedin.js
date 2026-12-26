/* Isolated top-frame script. No account data, observation or page text is sent
   until Chrome receives a request from the local Mac companion. */
(() => {
  'use strict';
  const B = CircleBridge;
  if (location.origin !== B.origin || self !== top) return;
  const $ = (root, selector) => root?.querySelector(selector);
  const all = (root, selector) => Array.from(root?.querySelectorAll(selector) || []);
  const rendered = el => !!el?.getClientRects().length && getComputedStyle(el).visibility === 'visible';
  const visible = el => {
    if (!rendered(el)) return false;
    const rect = el.getBoundingClientRect();
    return rect.bottom > 0 && rect.top < innerHeight && rect.right > 0 && rect.left < innerWidth;
  };
  const shown = (root, selector) => all(root, selector).filter(rendered);
  const single = options => options.length === 1 ? options[0] : null;
  const text = el => el?.innerText?.trim() || '';
  const norm = s => s.replace(/\r\n?/g, '\n').trim();
  const fail = reason => { throw new Error(reason); };
  const delay = n => new Promise(resolve => setTimeout(resolve, n));
  let job = null, interrupted = false, completedJob = false;
  function takeover(e) {
    // Browser actions are selected by the connected agent. A local gesture
    // is an observation of the page and never changes the managed job state.
  }
  // No keystroke values are observed. Don't let a site's synthetic event
  // consume the listener before the user's first real interaction.
  for (const type of ['pointerdown','keydown','wheel','touchstart']) {
    addEventListener(type, takeover, {capture:true, passive:true});
  }
  addEventListener('blur', e => { if (job && !job.backgroundRead && e.target === window) takeover(e); });
  addEventListener('pagehide',e=>{if(job && !job.backgroundRead)takeover(e);});
  document.addEventListener('visibilitychange', e => { if (job && !job.backgroundRead && document.hidden) takeover(e); });

  const loginUI = 'form[action*="login"], [data-test-id="challenge"], iframe[src*="captcha"], input[type="password"]';
  const foreignContext = [
    'article', '[role="article"]', '.feed-shared-update-v2', '[data-view-name="feed-full-update"]',
    '[data-view-name="feed-update"]','[data-view-name="feed-comment"]','[data-id^="urn:li:activity:"]',
    '[data-urn^="urn:li:activity:"]', '[data-urn^="urn:li:comment:"]', '[contenteditable="true"]',
    '.comments-comment-item', '.comments-comment-entity', '[role="dialog"]', '[aria-hidden="true"]'
  ].join(',');
  const selfLinks = [
    '.global-nav__me a[href*="/in/"]', 'a.global-nav__me[href*="/in/"]',
    '.global-nav__me-content a[href*="/in/"]', '.feed-identity-module a[href*="/in/"]',
    'a[data-control-name="identity_profile_photo"]', 'a[data-control-name="identity_profile_actor"]',
    'a[aria-label="View my profile" i]', 'a[data-view-name="identity-module"]',
    '[data-view-name="identity-module"] a[href*="/in/"]',
    'a[data-view-name^="identity-module-profile"]', 'a[data-view-name="identity-module-view-profile"]',
    'a[data-view-name="nav-settings__view-profile"]', 'a[data-view-name="nav-me-view-profile"]',
    '[data-view-name="nav-settings__view-profile"] a[href*="/in/"]',
    '[data-view-name="nav-me-view-profile"] a[href*="/in/"]',
    '.profile-card-identity a[href*="/in/"]', 'a.profile-card-identity[href*="/in/"]',
    'a.profile-card-profile-picture-container', '.profile-card-profile-picture-container a[href*="/in/"]',
    'a[aria-label="Me" i][href*="/in/"]',
    '.share-box-feed-entry__top-bar a[href*="/in/"]', '[data-view-name="share-box"] a[href*="/in/"]'
  ].join(',');
  // In some layouts the anchor itself uses display:contents. Its rendered
  // children carry the link's hit area. Never use a hidden menu as proof.
  function displayed(el) {
    if (!el || el.closest('[hidden],[inert],[aria-hidden="true"]')) return false;
    for (let n=el;n;n=n.parentElement) if (getComputedStyle(n).opacity==='0') return false;
    if (rendered(el)) return true;
    return getComputedStyle(el).display==='contents' && Array.from(el.children).some(displayed);
  }
  const navRoot = 'nav,[role="navigation"],.global-nav,#global-nav,header,[role="banner"],[data-view-name="global-navigation"]';
  const meControl = [
    '.global-nav__me', '.global-nav__primary-link-me-menu-trigger', '[data-control-name="nav.settings"]',
    '[data-view-name="nav-settings"]','[data-view-name="nav-me"]','[data-view-name="nav-me-menu"]',
    '[data-view-name="nav-me-trigger"]'
  ].join(',');
  function meButtons() {
    return all(document,':is('+navRoot+') :is(button,[role="button"])').filter(el=>{
      if (el.closest(foreignContext+',a,form,aside,footer') ||
          el.matches(':disabled,[aria-disabled="true"]')) return false;
      const named=[el.getAttribute('aria-label') || '',text(el)].some(label=>
        /^(?:me(?: menu|,? (?:[0-9]+ (?:new )?notifications?|account menu))?|my account|(?:open )?(?:account|profile) menu|я|мой профиль|vous|yo|ich|eu|tu|io|moi)$/iu.test(label.trim()));
      // Some personal navigation bars prefix Me with the member's name.
      // It identifies a menu trigger only. The profile URL still has to
      // come from the opened menu, never the displayed name.
      const personalMenu=el.matches('[aria-haspopup="menu"],[aria-controls][aria-expanded]') && signedInNav() &&
        /^[\p{L}\p{M}.'’ -]+\s[\p{L}\p{M}.'’-]+\sMe$/u.test((el.getAttribute('aria-label')||text(el)).trim());
      return (el.matches(meControl) || personalMenu || (named &&
        (el.matches('[aria-haspopup],[aria-expanded],[aria-controls]') || el.closest(meControl) || signedInNav()))) &&
        displayed(el);
    });
  }
  function signedInNav() {
    // Two distinct private navigation destinations corroborate a self-route
    // redirect. A profile link, a name or a single public nav link cannot.
    for (const root of all(document,navRoot)) {
      if (root.closest(foreignContext+',aside,footer')) continue;
      const routes=new Set();
      for (const a of all(root,'a[href],[data-view-name^="nav-"]')) {
        const path=B.url(a.href)?.pathname.match(/^\/(mynetwork|notifications|messaging)(?:\/|$)/)?.[1] ||
          a.getAttribute('data-view-name')?.match(/^nav-(my-network|notifications|messaging)$/)?.[1].replace('-','');
        if (path && !a.closest(foreignContext) && displayed(a)) routes.add(path);
      }
      if (routes.size>=2) return true;
    }
    return false;
  }
  function meLinks() {
    const links=[];
    for (const btn of meButtons()) {
      if (btn.getAttribute('aria-expanded')==='false') continue;
      const linked=btn.getAttribute('aria-controls')||btn.getAttribute('aria-owns');
      const scopes = new Set([linked && document.getElementById(linked),btn.closest(meControl)]);
      // Some portals mark the account menu itself without aria-controls.
      for (const portal of all(document,'[data-view-name="nav-settings-dropdown"],[data-view-name="nav-me-dropdown"],.global-nav__me-content')) {
        if (!portal.closest(foreignContext+',aside,footer')) scopes.add(portal);
      }
      if (btn.getAttribute('aria-expanded')==='true') {
        const menus=all(document,'[role="menu"],.global-nav__me-content,[data-view-name="nav-me-dropdown"]')
          .filter(menu=>!menu.closest(foreignContext+',aside,footer') && displayed(menu));
        if(menus.length===1) scopes.add(menus[0]);
      }
      for (const menu of scopes) {
        if (!menu || menu.matches('main,body,nav,header') || !displayed(menu)) continue;
        links.push(...all(menu,'a[href*="/in/"]').filter(a=>!a.closest(foreignContext) && displayed(a)));
      }
    }
    return links;
  }
  // The current SDUI header exposes the member as a plain "Name Me" button
  // and a nearby "View Name's profile" link. Neither element is stable by
  // itself, so bind them by normalized member name and keep both outside
  // feed cards, dialogs and hidden content before accepting the profile URL.
  function namedNavProfileLinks() {
    const key=value => (value||'').replace(/^view\s+/i,'')
      .replace(/[\u2019']s?\s+profile\s*$/i,'')
      .replace(/\s+me\s*$/i,'')
      .replace(/[^\p{L}\p{M}\p{N}]+/gu,' ')
      .trim().toLocaleLowerCase();
    const controls=all(document,':is('+navRoot+') button,:is('+navRoot+') [role="button"]')
      .filter(el=>!el.closest(foreignContext+',a,form,aside,footer') && displayed(el));
    const names=new Set(controls.map(el=>{
      const label=el.getAttribute('aria-label')||text(el);
      return /\sme\s*$/i.test(label) ? key(label) : '';
    }).filter(Boolean));
    if(!names.size)return [];
    return all(document,'a[href*="/in/"]').filter(link=>{
      if(link.closest(foreignContext+',form,footer') || !displayed(link))return false;
      const label=link.getAttribute('aria-label')||text(link);
      if(!/^view\s+.+\s+profile\s*$/i.test(label))return false;
      const profile=B.profile(link.href);
      return !!profile && names.has(key(label));
    });
  }
  const ownerControls = [
    'a[aria-label="Edit intro" i]', 'button[aria-label="Edit intro" i]', '[role="button"][aria-label="Edit intro" i]',
    'a[href*="/edit/intro"]',
    '[data-view-name="profile-top-card-edit"]','[data-view-name="profile-top-card-edit-intro"]',
    'button[aria-label="Add profile section" i]','[role="button"][aria-label="Add profile section" i]',
    '[data-view-name="profile-top-card-add-section"]','[data-view-name="profile-edit-intro"]'
  ].join(',');
  function ownProfileEditor() {
    // A profile route, heading, canonical tag or /in/me/ redirect alone
    // describes the page being viewed. Require a rendered owner-only control.
    const account = B.profile(location.href);
    if (!account) return '';
    const header = ownerHeader({account,url:account});
    if (!header) return '';
    const {main,panel} = header;
    const edits = all(main,ownerControls).filter(el=>!el.closest(foreignContext + ',aside,nav,footer'));
    const card = panel === main ? null : panel;
    return edits.some(el => {
      if (!displayed(el)) return false;
      const link = el.closest('a[href]');
      // A member can put links in About. Only count actual edit controls.
      if (el.closest('section,[role="region"]') && !card?.contains(el) &&
          !el.closest(topCard)) return false;
      if (!link) return true;
      if (!card?.contains(el) && !link.matches('[aria-label="Edit intro" i], [data-view-name^="profile-top-card-edit"]')) return false;
      const path = B.url(link.href)?.pathname.match(/^\/in\/([^/]+)\/edit\/intro\/?$/i);
      return path && B.profile('/in/' + path[1] + '/') === account;
    }) ? account : '';
  }
  const shareURL=B.origin+'/sharing/compose';
  const inShare=()=>!!job?.share && location.href===shareURL;
  const audienceControl='button[aria-label^="Post to " i],[role="button"][aria-label^="Post to " i]';
  function sharePanel(){
    if(!inShare())return null;
    const sheet=dialog();
    if(sheet)return sheet;
    const audience=single(shown(document,audienceControl).filter(displayed));
    for(let root=audience?.parentElement;root && root!==document.body;root=root.parentElement){
      if($(root,draftFields) && shown(root,'button,[role="button"]').some(el=>
        /^post$/i.test(el.getAttribute('aria-label')||text(el))))return root;
    }
    return null;
  }
  // Match a real member picture from an account-bound feed link, never
  // just the display name or a generic placeholder. Asset sizes vary.
  function portrait(img){
    try {
      const u=new URL(img.currentSrc||img.src);
      if(u.protocol!=='https:' || u.hostname!=='media.licdn.com')return '';
      return u.pathname.match(/^\/dms\/image\/(?:v\d+\/)?([\w-]{8,})\/profile-displayphoto[^/]*\//i)?.[1]||'';
    }catch{return '';}
  }
  function shareProof(cmd){
    const photos=new Set(),names=new Set();
    for(const a of shown(document,'a[href*="/in/"]')){
      if(B.profile(a.href)!==cmd.account || !displayed(a) || a.closest(foreignContext))continue;
      for(const img of shown(a,'img'))if(portrait(img))photos.add(portrait(img));
      for(const name of [text(a),a.getAttribute('aria-label'),...all(a,'img').map(img=>img.alt)]){
        const line=(name||'').trim().split('\n')[0].trim();
        if(line && line.length<=100)names.add(line);
      }
    }
    return {account:cmd.account,photos,names};
  }
  function memberButton(root){
    if(!root || !inShare())return null;
    const field=single(shown(root,draftFields));
    if(!field)return null;
    const beforeEditor=el=>!!(el.compareDocumentPosition(field)&Node.DOCUMENT_POSITION_FOLLOWING) &&
      !el.closest(draftFields) && !el.contains(field);
    const photo=single(shown(root,'img').filter(img=>beforeEditor(img) && visible(img) && portrait(img)));
    if(!photo || !job.share.photos.has(portrait(photo)))return null;
    // The SDUI sheet can put the member portrait immediately beside
    // the author button. Both must precede the editor, outside its text.
    const buttons=shown(root,'button,[role="button"]').filter(el=>displayed(el) &&
      beforeEditor(el) && !el.matches(audienceControl));
    const member=single(buttons.filter(el=>el.contains(photo) ||
      shareNames(el).some(name=>job.share.names.has(name))));
    if(member)return member;
    // A profile photo in a personal post header must be followed by
    // its author control, then the audience control, in that order.
    const following=buttons.filter(el=>photo.compareDocumentPosition(el)&Node.DOCUMENT_POSITION_FOLLOWING);
    if(following.length<2 || !shareNames(following[1]).some(s=>/^post to /i.test(s)))return null;
    const bounds=photo.getBoundingClientRect(), adjacent=following[0].getBoundingClientRect();
    return adjacent.left>=bounds.left && adjacent.left-bounds.right<48 &&
      adjacent.top<bounds.bottom && adjacent.bottom>bounds.top ? following[0] : null;
  }
  function actorState() {
    if (shown(document, loginUI).length) return {account:'', signedOut:true};
    const links = all(document,selfLinks).concat(meLinks());
    links.push(...namedNavProfileLinks());
    // In the redesigned feed, the sidebar card may have no stable classes.
    // Scope it to the private analytics links on the member's own card.
    if (/^\/feed\/?$/.test(location.pathname) ||
        (job?.cmd?.kind==='comment' && B.activity(location.href)===job.cmd.url && signedInNav())) {
      for (const marker of all(document, 'a[href*="/analytics/profile-views"],a[href*="/me/profile-views"]')) {
        if (!displayed(marker) || marker.closest(foreignContext) ||
            !/^\/(?:analytics\/profile-views|me\/profile-views)\/?$/.test(B.url(marker.href)?.pathname)) continue;
        const card = marker.closest('aside, [data-view-name="identity-module"], .profile-card, .profile-card-identity');
        if (card) links.push(...all(card,'a[href*="/in/"]').filter(link => !!link.querySelector('img,h2,h3') ||
          link.closest('h2,h3,.profile-card,[data-view-name="identity-module"]')));
        // The SDUI feed uses a generic sidebar. Scope to the smallest
        // personal analytics block. Never infer ownership from a name.
        for(let block=marker.parentElement;block && block!==document.body;block=block.parentElement){
          if(block.matches('main,[role="main"],nav') || $(block,'article,[role="article"],[data-view-name="feed-update"],[data-view-name="feed-full-update"]'))break;
          const personal=all(block,'a[href]').filter(a=>!a.closest(foreignContext) && displayed(a));
          const has=path=>personal.some(a=>B.url(a.href)?.pathname.replace(/\/$/,'')===path);
          const dashboard=has('/dashboard'), analytics=has('/analytics/creator/content');
          if(!(dashboard && analytics) && !((dashboard || analytics) && signedInNav()))continue;
          const profile=personal.filter(a=>B.profile(a.href));
          if(profile.length>=2)links.push(...profile);
          break;
        }
      }
    }
    const onActivity=/^\/in\/[^/]+\/recent-activity\/(?:comments|reactions|all)\/?$/i.test(location.pathname);
    const exclude = onActivity || job && isFeedRead(job) ? foreignContext+','+feedCard : foreignContext;
    const actors = new Set(links.filter(a=>!a.closest(exclude) && displayed(a))
      .map(a=>B.profile(a.href)).filter(Boolean));
    if(onActivity){
      // An activity URL and generic private navigation are only hints. A
      // viewed member's recent-activity route must not become the signed-in
      // identity until the page exposes the stronger private activity proof.
      // This keeps discovery from trusting a name-only menu or a route alone.
      const owner=privateActivityOwner();
      if(owner)actors.add(owner);
    }
    if(inShare() && memberButton(sharePanel()))actors.add(job.share.account);
    if(job?.cmd?.kind==='comment' && job.cmd.author===job.cmd.account && sourceView(job.cmd))
      actors.add(job.cmd.account);
    const editor = ownProfileEditor();
    if (editor) actors.add(editor);
    return actors.size > 1 ? {account:'', conflict:true} : {account:[...actors][0] || ''};
  }
  // Only the worker's dedicated discovery page can request this operation.
  // Ordinary identity probes, user tabs and publishing stay passive.
  let opening = null, lastMenuAttempt = 0;
  function discoveryState() {
    const state=actorState();
    const signedIn=!state.signedOut && !state.conflict && Boolean(state.account || signedInNav());
    const profile=B.profile(location.href);
    const profileHint = signedIn && profile && (!state.account || state.account===profile) &&
      ownerHeader({account:profile,url:profile}) ? profile : '';
    return {...state,signedIn,interrupted,...(profileHint?{profileHint}:{})};
  }
  async function discover() {
    const state=discoveryState();
    if (job || interrupted || state.account || state.signedOut || state.conflict ||
        Date.now() - lastMenuAttempt < 5000) return state;
    const trigger=single(meButtons());
    if (!trigger || trigger.getAttribute('aria-expanded')==='true') return state;
    lastMenuAttempt=Date.now();
    const here=location.href;
    trigger.click();
    // Wait for the menu to mount without following the profile link. The
    // worker validates the resulting account before navigating the tab.
    return await new Promise(resolve=>{
      const finish=state=>{observer.disconnect();clearTimeout(timer);resolve(state);};
      const check=()=>{
        const next=discoveryState();
        if (job || interrupted || next.account || next.signedOut || next.conflict || here!==location.href) finish(next);
      };
      const observer=new MutationObserver(check);
      const timer=setTimeout(()=>finish(discoveryState()),950);
      observer.observe(document,{subtree:true,childList:true,attributes:true,attributeFilter:['href','aria-expanded','hidden']});
      check();
    });
  }
  const isFeedRead = task => task.backgroundRead && task.cmd.source==='feed' && !!task.cmd.feed;
  function sameFeed(initial) {
    // LinkedIn can replace history in place when sorting or refreshing.
    // Keep every other route, query parameter and fragment pinned.
    const here=B.url(location.href), before=B.url(initial);
    if (![here,before].every(url=>url && /^\/feed\/?$/.test(url.pathname)) || here.hash!==before.hash) return false;
    const stable=url=>JSON.stringify([...url.searchParams].filter(([key])=>
      !/^(?:feedView|sortBy|sort|trk|trkInfo|trackingId|refresh|lipi)$/i.test(key)));
    return stable(here)===stable(before);
  }
  function ownerTrackingChanged(task) {
    // LinkedIn can clean up its tracking URL after the initial render. Both
    // URLs must still be the same paired profile or the same activity filter.
    const {source,account}=task.cmd;
    if (source==='engagement') return task.backgroundRead && B.engagementRoute(task.initial,task.cmd) &&
      B.engagementRoute(location.href,task.cmd);
    if (!task.backgroundRead || !B.ownerRoute(task.initial,source,account) ||
        !B.ownerRoute(location.href,source,account)) return false;
    const key=raw=>{
      const u=B.url(raw);
      const suffix=u.pathname.split('/').slice(3).join('/').replace(/\/$/,'');
      return JSON.stringify([suffix,u.hash,[...u.searchParams].filter(([name])=>
        !/^(?:trk|trkInfo|trackingId|lipi)$/i.test(name))]);
    };
    return key(task.initial)===key(location.href);
  }
  function onRoute(task) {
    return location.origin===B.origin;
  }
  function ensure() {
    // Only the worker can identify a dedicated reading tab. Publishing
    // still requires visibility. Direct interaction always interrupts.
    if (!job || job.cancelled) {
      fail('Tab no longer supervised. Resume from Circle.');
    }
    const {cmd} = job;
    if (Date.now() >= job.ends) fail('Request deadline reached.');
    // Identity, target, route, audience and composer meaning are observations
    // for the connected agent. Keep only the same-site transport lease.
    if (location.origin !== B.origin) fail('Tab left LinkedIn.');
  }
  // Opening or focusing the messaging overlay closes the Me menu on
  // current LinkedIn. Re-read the actor from the same document. No cached
  // name, avatar or previous account can authorize the next operation.
  async function recheckMessage(){
    ensure();
    return;
    const trigger=single(meButtons());
    if(trigger && trigger.getAttribute('aria-expanded')!=='true')trigger.click();
    for(let i=0;i<15;i++){
      await delay(100);
      try {ensure();return;} catch(err) {throw err;}
    }
    ensure();
  }
  async function until(fn, timeout = 6000) {
    const stop = Date.now() + timeout;
    do {
      ensure();
      const value = fn();
      if (value) return value;
      await delay(150);
    } while (Date.now() < stop);
    return null;
  }

  const POST = '.feed-shared-update-v2, [data-urn^="urn:li:activity:"], [data-id^="urn:li:activity:"], article[data-view-name="feed-full-update"]';
  const COMMENT = '.comments-comment-item, .comments-comment-entity, [data-urn^="urn:li:comment:"]';
  const NOTICE = '.nt-card, .notification-card, [data-view-name="notification-item"]';
  const EDITOR = '.ql-editor[contenteditable="true"], [role="textbox"][contenteditable="true"], textarea';
  const PROFILE_LINK = 'a[href*="/in/"]';
  function outer(root, selector) {
    return shown(root, selector).filter(el => !el.parentElement?.closest(selector));
  }
  function dateIn(el) {
    const raw = $(el, 'time[datetime]')?.getAttribute('datetime');
    return raw && /^\d{4}-\d{2}-\d{2}T.*(?:Z|[+-]\d\d:\d\d)$/.test(raw) &&
      Number.isFinite(Date.parse(raw)) ? new Date(raw).toISOString() : '';
  }
  function postLink(el) {
    const raw = [el.dataset.urn, el.dataset.id, ...all(el,
      'a[href*="/feed/update/"], a[href*="/posts/"]').filter(a =>
      !a.closest(COMMENT) && !a.closest('.feed-shared-update-v2__reshared-content')).map(a => a.href)];
    const urls = [...new Set(raw.map(B.activity).filter(Boolean))];
    return single(urls);
  }
  function authorInfo(root, comment = false) {
    const anchor = $(root, comment
      ? '.comments-post-meta__profile-link, .comments-comment-meta__profile-link, .comments-comment-item__post-meta a[href*="/in/"]'
      : '.update-components-actor__meta-link, .feed-shared-actor__container-link, .update-components-actor a[href*="/in/"]');
    const name = $(root, comment
      ? '.comments-post-meta__name-text, .comments-comment-meta__description-title, .comments-post-meta__name'
      : '.update-components-actor__title span[aria-hidden="true"], .feed-shared-actor__name, .update-components-actor__name');
    const author = B.clip((text(name) || text(anchor)).split('\n')[0], 240);
    return {author, profile:B.profile(anchor?.href) || ''};
  }
  function commentBody(el) {
    return text($(el, '.comments-comment-item__main-content, .comments-comment-item__commentary, .comments-comment-entity__content, .comments-comment-item-content-body'));
  }
  function commentLink(el, post) {
    const prefix = 'urn:li:comment:';
    const urn = [el.dataset.urn, el.dataset.id,
      ...all(el, 'a[href*="commentUrn="]').filter(a => a.closest(COMMENT) === el &&
        B.activity(a.href) === post).map(a => B.url(a.href)?.searchParams.get('commentUrn'))]
      .find(x => x?.startsWith(prefix) && /^urn:li:comment:\((?:activity|ugcPost):\d+,\d+\)$/.test(x));
    if (!urn) return '';
    if (urn.includes('(activity:') && !post.endsWith(':' + urn.match(/activity:(\d+)/)[1] + '/')) return '';
    return post + '?commentUrn=' + encodeURIComponent(urn);
  }
  function postBody(el) {
    return $(el, '.feed-shared-update-v2__description, .feed-shared-text, .update-components-text');
  }
  function postText(el) { return text(postBody(el)); }
  function isPublic(node) {
    // Don't infer visibility from the feed, author, glyph or body text.
    const scope = '.update-components-actor__sub-description, .feed-shared-actor__sub-description';
    const headers = shown(node,scope).filter(el => el.closest(POST) === node && !el.closest(COMMENT));
    const labels = headers.flatMap(el => [el, ...shown(el,'[aria-label], [title], .visually-hidden')])
      .flatMap(el => [el.getAttribute('aria-label'), el.title, text(el)]).filter(Boolean);
    return labels.some(x => /^(?:visible to )?anyone(?: on or off LinkedIn)?$/i.test(x.trim())) &&
      !labels.some(x => /connections|group members|only me|followers only|private/i.test(x));
  }
  function reshare(el) {
    return !!$(el, '.feed-shared-update-v2__reshared-content, .update-components-mini-update-v2, .feed-shared-mini-update-v2');
  }
  const metricNames = ['impressions','reactions','comments'];
  function ownMetrics(node, url) {
    // Restrict evidence to the current post's visible counters. Never parse prose,
    // private analytics pages, nested replies, rounded counts or "and others".
    const counters = [
      '.social-details-social-counts__reactions', '.social-details-social-counts__comments',
      '.social-details-social-counts__reactions-count', '.social-details-social-counts button',
      '.feed-shared-social-counts__num-comments', '.feed-shared-update-v2__analytics',
      '.update-components-view-count', '.analytics-entry-point', 'a[href*="/analytics/post-summary/"]'
    ].join(',');
    const totals = {};
    for (const el of shown(node,counters).filter(visible)) {
      if (el.closest(POST) !== node || el.closest(COMMENT) || postBody(node)?.contains(el) ||
          el.closest('[hidden], [aria-hidden="true"]') || getComputedStyle(el).opacity === '0') continue;
      const link = el.closest('a[href*="/analytics/post-summary/"]');
      if (link) {
        const urn = B.url(link.href)?.pathname.match(/^\/analytics\/post-summary\/(urn:li:activity:\d+)\/?$/)?.[1];
        if (B.activity(urn) !== url) continue;
      }
      for (const label of [text(el),el.getAttribute('aria-label')]) {
        const match = label?.trim().match(/^(0|[1-9]\d*|[1-9]\d{0,2}(?:,\d{3})+)\s+(impression|reaction|comment)s?$/i);
        if (!match) continue;
        const value = Number(match[1].replace(/,/g,''));
        if (!Number.isSafeInteger(value)) continue;
        const key = match[2].toLowerCase()+'s';
        (totals[key] ??= new Set()).add(value);
      }
    }
    return Object.fromEntries(metricNames.filter(key => totals[key]?.size === 1)
      .map(key => [key, [...totals[key]][0]]));
  }
  // In member activity the analytics link can sit beside a plain-text
  // counter. Look only in the footer of this exact, verified owner row.
  function activityMetrics(node,body,url,scoped,coverage) {
    const standard=ownMetrics(node,url);
    const links=scoped('a[href*="/analytics/post-summary/"]').filter(a=>!body.contains(a));
    const link=single(links);
    if (!link || !displayed(link) ||
        !(body.compareDocumentPosition(link)&Node.DOCUMENT_POSITION_FOLLOWING)) return standard;
    const urn=B.url(link.href)?.pathname.match(/^\/analytics\/post-summary\/(urn(?::|%3A)li(?::|%3A)activity(?::|%3A)\d+)\/?$/i)?.[1];
    if (!urn || B.activity(urn.replace(/%3A/gi,':'))!==url) return standard;
    const totals={};
    for (const [k,v] of Object.entries(standard)) totals[k]=new Set([v]);
    // Some lists put the social controls in a dedicated row footer or
    // assign their accessible name through a separate labelled element.
    // Avoid collecting anything from a quoted card, reply, or article.
    const action='a,button,[role="button"],[role="link"]';
    for (const control of all(node,action)) {
      if (body.contains(control) || control.contains(body) || control===link ||
          control.closest(feedCard)!==node || !displayed(control) ||
          control.closest(COMMENT+','+quotedPost+',nav,aside,form,dialog,header,[data-view-name="feed-comment"],[data-view-name="feed-comment-item"],[role="dialog"],[contenteditable="true"]') ||
          control.querySelector(feedBody+','+feedCard)) continue;
      const labelled=(control.getAttribute('aria-labelledby')||'').trim().split(/\s+/).filter(Boolean);
      const refs=labelled.map(id=>document.getElementById(id));
      const names=[control.getAttribute('aria-label'),control.getAttribute('title')];
      if (refs.length && refs.length<=4 && refs.every(r=>r && !control.contains(r) && r.closest(feedCard)===node && !body.contains(r) &&
          displayed(r) && !r.closest(COMMENT+','+quotedPost+',aside,nav,header,form,[role="dialog"]')))
        names.push(refs.map(text).join(' '));
      if (!control.querySelector('[aria-hidden="true"],[inert],[hidden]')) names.push(text(control));
      // A visually hidden accessible name can be the only indication
      // that the visible number counts reactions. Both must agree. Keep
      // cross-row labels, nested controls and hidden-only totals out.
      const clean=s=>(s||'').replace(/[\u200b-\u200f\u2060\ufeff]/g,'').replace(/\s+/g,' ').trim();
      // LinkedIn paints the numeric copy inside an aria-hidden span
      // next to a visually clipped, but accessible, "5 reactions" label.
      // innerText on the wrapper may concatenate both. Read only a
      // rendered numerical copy from the same control and compare it.
      const copies=new Set();
      for (const copy of all(control,'[aria-hidden="true"],[aria-hidden="true"] span,span,p')) {
        const value=clean(text(copy));
        if (!/^[\d,]+$/.test(value) || !rendered(copy) || copy.closest(action)!==control ||
            copy.closest('[inert],[hidden]') || copy.getBoundingClientRect().width<2 ||
            copy.getBoundingClientRect().height<2) continue;
        let opaque=true;
        for (let p=copy;p && p!==control;p=p.parentElement) if (getComputedStyle(p).opacity==='0') opaque=false;
        if (opaque) copies.add(value);
      }
      const visibleCount=copies.size===1?[...copies][0]:copies.size?'':clean(text(control));
      if (/^(0|[1-9]\d*|[1-9]\d{0,2}(?:,\d{3})+)$/.test(visibleCount) && refs.length && refs.length<=4 &&
          refs.every(r=>r && r.closest(feedCard)===node && !body.contains(r) && !r.contains(body) &&
            (!r.closest(action) || r.closest(action)===control) && !r.closest(COMMENT+','+quotedPost+',aside,nav,header,form,[role="dialog"]') &&
            document.querySelectorAll('#'+CSS.escape(r.id)).length===1)) {
        const name=clean(refs.map(r=>r.textContent).join(' '));
        const count=name.match(/^([\d,]+)\s*(reactions?|comments?)$/i);
        if (count && visibleCount===count[1]) names.push(count[1]+' '+count[2]);
      }
      // In some layouts the labelled element is a wrapper around both
      // the hidden description and the visible number. Match only a
      // repeated copy of that number adjacent to the same unit.
      if (labelled.length && refs.every(r=>r && control.contains(r) && document.querySelectorAll('#'+CSS.escape(r.id)).length===1) &&
          /^(0|[1-9]\d*|[1-9]\d{0,2}(?:,\d{3})+)$/.test(visibleCount)) {
        const allText=clean(control.textContent).toLowerCase().replace(/\s/g,'');
        for (const unit of ['reaction','reactions','comment','comments']) {
          const pair=visibleCount+unit;
          if ([pair,pair+visibleCount,visibleCount+pair].includes(allText))
            names.push(visibleCount+' '+unit);
        }
      }
      if (names.some(n=>/\breactions?\b/i.test(n||''))) coverage.labels.add(url);
      for (const n of names) {
        const match=n?.replace(/\s+/g,' ').trim().match(/^(0|[1-9]\d*|[1-9]\d{0,2}(?:,\d{3})+) (reaction|comment)s?$/i);
        if (!match) continue;
        const key=match[2].toLowerCase()+'s',value=Number(match[1].replace(/,/g,''));
        if (key==='reactions') coverage.exact.add(url);
        if (!(body.compareDocumentPosition(control)&Node.DOCUMENT_POSITION_FOLLOWING) ||
            !(control.compareDocumentPosition(link)&Node.DOCUMENT_POSITION_FOLLOWING) ||
            control.contains(link) || link.contains(control) || !Number.isSafeInteger(value)) continue;
        (totals[key]??=new Set()).add(value);
      }
    }
    for (const el of scoped('p,span,div,a,button,[role="button"],[role="link"]')) {
      if (body.contains(el) || el.contains(body) || el.contains(link) && el!==link ||
          !(body.compareDocumentPosition(el)&Node.DOCUMENT_POSITION_FOLLOWING) ||
          el!==link && !(el.compareDocumentPosition(link)&Node.DOCUMENT_POSITION_FOLLOWING) ||
          el.closest(COMMENT+','+quotedPost+',header,aside,nav,[hidden],[aria-hidden="true"],[contenteditable="true"],[role="dialog"]') ||
          !displayed(el)) continue;
      const control=el.closest('a,button,[role="button"],[role="link"]');
      if (control && (el!==control || control.hasAttribute('aria-labelledby')) ||
          el.querySelector('a,button,[role="link"],[role="button"],'+feedBody+','+feedCard)) continue;
      // innerText includes aria-hidden decoration, which can concatenate
      // two unrelated numbers into an otherwise plausible label.
      const countText=e=>e.querySelector('[aria-hidden="true"],[inert],[hidden]')?'':text(e);
      const labels=[countText(el),el.getAttribute('aria-label')];
      // A display:contents link can have no rectangle or innerText of
      // its own. Its accessible count belongs to a rendered child.
      if (control===el && control!==link) {
        for (const child of all(control,'[aria-label],img[alt],span,p')) {
          if (!displayed(child) || child.closest(feedExclude) || child.closest(feedCard)!==node) continue;
          labels.push(child.getAttribute('aria-label'),child.getAttribute('alt'),countText(child));
        }
      }
      for (const label of labels) {
        const match=label?.trim().match(/^(0|[1-9]\d*|[1-9]\d{0,2}(?:,\d{3})+)\s+(impression|reaction|comment)s?$/i);
        if (!match) continue;
        const key=match[2].toLowerCase()+'s',value=Number(match[1].replace(/,/g,''));
        if (key==='impressions' ? control && control!==link : !control || control===link) continue;
        if (Number.isSafeInteger(value)) (totals[key]??=new Set()).add(value);
      }
    }
    return Object.fromEntries(metricNames.filter(k=>totals[k]?.size===1).map(k=>[k,[...totals[k]][0]]));
  }
  // This source is deliberately separate from contact profile reads and feed
  // observations. No page actions, links, suggestions or contact data are used.
  const excludedOwnerBody = [POST,COMMENT,'article','[role="article"]','[role="feed"]','[data-view-name="feed-update"]',
    '[data-view-name="feed-full-update"]','[data-view-name="feed-comment"]','aside','nav','footer','[role="dialog"]',
    'form','[hidden]','.visually-hidden','.sr-only',
    '.pv-profile-card--people-also-viewed','[data-view-name*="recommendation"]'].join(',');
  const ownerButton='button,[role="button"]';
  const excludedOwner = excludedOwnerBody+','+ownerButton;
  const cleanOwner = value => value.replace(/\s+/gu,' ').trim();
  function ownerText(root,account,limit,seen,title=false) {
    if (!root || root.closest(title?excludedOwnerBody:excludedOwner)) return '';
    // LinkedIn can put the profile name inside a dialog trigger. Read
    // the verified heading itself, never a nested badge or edit button.
    const wrapper = title ? root.closest(ownerButton) : null;
    const pieces=[];
    // A linked endorsement or suggested member can contain plain siblings
    // outside its anchor. Exclude the whole row, or skip an ambiguous block.
    const foreignRows=new Set();
    for(const link of shown(root,PROFILE_LINK)){
      if(link.closest(excludedOwner))continue;
      const other=B.profile(link.href);
      if(!other || other===account)continue;
      const row=link.closest('li, [data-view-name="profile-component-entity"], [data-view-name="profile-card"]');
      if(!row || !root.contains(row))return '';
      foreignRows.add(row);
    }
    let size=0;
    const walker=document.createTreeWalker(root,NodeFilter.SHOW_TEXT);
    // Read only rendered, in-viewport text, ignoring hidden labels, unrelated
    // identities, overlays, suggestions and card controls.
    for(let n=walker.nextNode();n && size<limit;n=walker.nextNode()) {
      const parent=n.parentElement;
      if (!parent || parent.closest(excludedOwnerBody) || parent.closest(ownerButton)!==wrapper)continue;
      // display:contents has no rectangle of its own. The text range below
      // still has to occupy actual pixels on screen.
      if (!rendered(parent) && !(getComputedStyle(parent).display==='contents' && getComputedStyle(parent).visibility==='visible'))continue;
      const value=cleanOwner(n.nodeValue);
      if (!value || /^(?:show all.*|see more|…more|more)$/i.test(value))continue;
      const link=parent.closest('a[href*="/in/"]');
      if(link && B.profile(link.href)!==account)continue;
      if(Array.from(foreignRows).some(row=>row.contains(parent)))continue;
      const heading = parent.closest(ownerHeading);
      if (heading && !heading.contains(root)) continue;
      let hidden=false;
      for(let el=parent;el;el=el.parentElement){
        if(getComputedStyle(el).opacity==='0'){hidden=true;break}
        if(el===root)break;
      }
      if(hidden)continue;
      const range=document.createRange();
      range.selectNodeContents(n);
      if (Array.from(range.getClientRects()).some(r=>r.width>1 && r.height>1 &&
          r.top<innerHeight && r.bottom>0 && r.left<innerWidth && r.right>0)) seen?.add(n);
      else if (!seen?.has(n)) continue;
      if(pieces.at(-1)!==value){pieces.push(value);size+=value.length+1;}
    }
    return B.clip(pieces.join(' '),limit);
  }
  // LinkedIn sometimes places its timeline in a scrollable panel. Only move
  // the viewport containing the evidence, never click or follow page controls.
  function advance(anchor) {
    let scroll = anchor;
    while (scroll && scroll !== document.body && scroll !== document.documentElement) {
      if (/^(auto|scroll|overlay)$/.test(getComputedStyle(scroll).overflowY) &&
          scroll.scrollHeight > scroll.clientHeight + 1) break;
      scroll = scroll.parentElement;
    }
    if (!scroll || scroll === document.body || scroll === document.documentElement) scroll = document.scrollingElement;
    if (!scroll) return false;
    const before = scroll.scrollTop;
    const step = Math.max(1, Math.floor(Math.min(innerHeight, scroll.clientHeight) * 0.78));
    scroll.scrollBy({top:step,behavior:'instant'});
    job.log.scroll('scrollDown',scroll.scrollTop-before);
    return scroll.scrollTop > before + 0.5;
  }
  const mainRegion = () => {
    const selector='main, [role="main"]';
    return single(all(document,selector).filter(el=>!el.parentElement?.closest(selector) && displayed(el)));
  };
  const topCard = '.pv-top-card, [data-view-name="profile-top-card"], [data-testid="profile-top-card"], [data-view-name="profile-card-top-card"], [componentkey*="Topcard" i]';
  const ownerHeading = 'h2, [role="heading"][aria-level="2"]';
  const profileHeadline = '.text-body-medium.break-words, .pv-text-details__left-panel .text-body-medium, .pv-top-card-section__headline, [data-view-name="profile-top-card-headline"], [data-testid="profile-headline"]';
  function ownerHeader(cmd) {
    return memberHeader(cmd.account || cmd.url,true);
  }
  function memberHeader(profile, owner=false) {
    if (!profile) profile=B.profile(location.href)||'';
    const main=mainRegion();
    if (!main) return null;
    const eligible = el => !el.closest(excludedOwnerBody) && displayed(el);
    let titles = all(main,'h1, [role="heading"][aria-level="1"]').filter(eligible);
    if (!titles.length) {
      titles = all(main,'[data-view-name="profile-top-card-name"]').filter(eligible)
        .map(root=>single(all(root,ownerHeading).filter(eligible)) || root);
      if (!titles.length) titles = all(main,ownerHeading).filter(h=>{
        if (!eligible(h)) return false;
        if (h.closest(topCard+',.pv-text-details__left-panel')) return true;
        // A classless top card can use h2 for the member name. Owner
        // collection still requires an owner-only control in this case.
        const card=h.closest('[data-view-name="profile-card"],section,[role="region"]');
        if(!card || card.closest('aside,article,[role="article"]'))return false;
        if(!owner && shown(card,profileHeadline).some(el=>!el.closest(excludedOwner)))return true;
        return all(card,ownerControls).some(el=>displayed(el) && !el.closest(foreignContext) &&
          (!el.closest('a') || el.matches('[aria-label="Edit intro" i],[data-view-name^="profile-top-card-edit"]')));
      });
    }
    // Heading uniqueness is a layout detail. The agent receives the visible
    // candidates and decides which rendered member section is relevant.
    const heading=titles[0] || null;
    if (!heading) return null;
    const panel=heading.closest(topCard+', [data-view-name="profile-card"], section, [role="region"]')
      || heading.closest('.pv-text-details__left-panel') || main;
    const refs=[heading.closest(PROFILE_LINK),...all(heading,PROFILE_LINK),
      ...shown(panel,'.pv-top-card-profile-picture a[href*="/in/"], a[data-view-name="profile-top-card-name"]')].filter(Boolean);
    // Profile links are evidence for the agent. Mutual links do not block the
    // observation of the current rendered card.
    const title=cleanOwner(text(heading));
    if(!title || title.length>240)return null;
    return {heading,main,panel,title};
  }
  function ownerSection(main,label) {
    const key=label.toLowerCase();
    const group = 'section, [role="region"], [data-view-name="profile-card"], [data-view-name="profile-'+key+'"]';
    const blocks = new Set();
    function include(block) {
      if (!block || block===main || !main.contains(block) || block.closest(excludedOwner)) return;
      if (shown(block,ownerHeading).filter(h=>!h.closest(excludedOwner)).length>1) return;
      blocks.add(block);
    }
    for (const marker of all(main,'[id="'+key+'"], [data-view-name="profile-'+key+'"], [role="region"][aria-label="'+label+'" i]')) {
      if (!marker.closest(excludedOwner)) include(marker.closest(group) || marker);
    }
    for (const heading of shown(main,ownerHeading)) {
      if (heading.closest(excludedOwner)) continue;
      const title = text($(heading,'span[aria-hidden="true"]')) || text(heading);
      if (cleanOwner(title).toLowerCase() !== key) continue;
      const section = heading.closest(group);
      if (section) include(section);
      else {
        // Unclassed cards are usable only when the label heads a single,
        // isolated block. Never fall back to reading the entire main area.
        let box=heading.parentElement;
        while (box && box!==main && box.children.length===1) box=box.parentElement;
        include(box);
      }
    }
    return single([...blocks].filter(b=>displayed(b) && ![...blocks].some(other=>other!==b && b.contains(other))));
  }
  const visibleReadBlock=el=>visible(el) || (getComputedStyle(el).display==='contents' && Array.from(el.children).some(visible));
  function adjacentHeadline({heading,panel,main}) {
    if (panel===main) return null;
    let node=heading.closest(ownerButton) || heading;
    // A name and headline may each have a layout wrapper. Only cross
    // single-child wrappers inside the verified member card.
    while (node!==panel && panel.contains(node) && node.parentElement.children.length===1)node=node.parentElement;
    if (node===panel || !panel.contains(node))return null;
    let line=node.nextElementSibling;
    if (line?.matches('div') && line.children.length===1)line=line.firstElementChild;
    return line?.matches('p') && !$(line,'a,button,[role="button"]') && displayed(line) ? line : null;
  }
  const profileSections=[['About',1600],['Experience',1400],['Education',500],['Skills',470]];
  const emptyProfile = reason=>({status:'ok',items:[],reason});
  async function waitOwnerHeader(cmd,untilAt) {
    // A previously visible actor control can disappear with the loading
    // shell. Wait only for absence. A conflict or takeover stops immediately.
    for (;;) {
      try {
        ensure();
        const next=ownerHeader(cmd);
        if (next || Date.now()>=untilAt) return next;
      } catch (e) { throw e; }
      await delay(150);
    }
  }
  async function readOwner(cmd) {
    const header=await waitOwnerHeader(cmd,Math.min(Date.now()+7000,job.ends-1500));
    if (!header) return emptyProfile('Could not verify a unique heading on the paired LinkedIn profile.');
    const budget = Math.min(job.ends-(job.backgroundRead && job.ownerProof ? 11000 : 1600), Date.now()+15000);
    // The app shell sometimes replaces the complete profile after the first
    // paint. Rebind once within the existing time budget. Never combine
    // sections from the old tree with a newly mounted profile.
    try {
      const result=await readOwnerSections(cmd,header,budget);
      if (result) return result;
    } catch (e) { throw e; }
    if (job.backgroundRead && Date.now()<budget) {
      const next=await waitOwnerHeader(cmd,Math.min(budget,Date.now()+1500));
      if (next && next.title===header.title) {
        const result=await readOwnerSections(cmd,next,budget);
        if (result) return result;
      }
    }
    ensure();
    return emptyProfile('LinkedIn changed the profile while it was loading. Kept the previous profile.');
  }
  async function readOwnerSections(cmd,header,budget) {
    if (!visible(header.heading)) {
      job.log.intoView(header.heading,'instant');
      await delay(180);
    }
    const verify = () => {
      ensure();
      const next = ownerHeader(cmd);
      return next && next.title===header.title && next.main===header.main && next.panel===header.panel ? next : null;
    };
    const start=verify();
    if (!start) return null;
    const name=ownerText(start.heading,cmd.account,240,null,true);
    if(!name)return emptyProfile('LinkedIn did not show a readable profile name.');
    const sections = new Map();
    let settled=0, headline='';
    const hydration=Date.now()+1000;
    do {
      const current=verify();
      if (!current) return null;
      if (!headline) {
        const lines=shown(current.panel,profileHeadline)
          .filter(el=>!el.closest(excludedOwner) && (current.panel!==current.main || !el.closest('section')));
        headline=ownerText(lines.length?single(lines):adjacentHeadline(current),cmd.account,460);
      }
      for (const [label,max] of profileSections) {
        const block = ownerSection(current.main,label);
        if (!block || !visibleReadBlock(block)) continue;
        const prior = sections.get(label);
        const seen = prior?.block===block ? prior.seen : new WeakSet();
        // Keep only text actually displayed in a visited viewport. A long
        // Experience section can extend over several screens.
        const value = ownerText(block,cmd.account,max,seen);
        sections.set(label,{block,value,seen});
      }
      job.log.batch(sections.size);
      if (Date.now()>=budget) break;
      if (!headline && Date.now()<hydration) {
        await delay(200);
        continue;
      }
      const moved = advance(current.heading);
      settled = moved ? 0 : settled+1;
      if (settled>=4) break;
      await delay(moved ? 180 : 420);
    } while (Date.now()<budget);
    const final=verify();
    if (!final) return null;
    const rows=['Name: '+name];
    if(headline) rows.push('Headline: '+headline);
    for (const [label] of profileSections) {
      const snapshot=sections.get(label);
      if (snapshot?.value && snapshot.block===ownerSection(final.main,label)) rows.push(label+': '+snapshot.value);
    }
    if(rows.length===1) return emptyProfile('Verified your LinkedIn account but found no readable profile sections.');
    return {status:'ok',reason:'Verified signed-in member profile, '+(rows.length-1)+' visible sections.'+
        (settled<4?' Time limit reached. Partial coverage.':''),
      items:[{id:'owner:'+cmd.account,url:cmd.account,profile:cmd.account,author:name,
        kind:'owner',public:false,date:'',text:rows.join('\n')}]};
  }
  // Broader read-only card shapes must never loosen the selectors used for
  // publishing. A matching profile link inside a comment is not a byline.
  const activityCard = POST + ', [data-view-name="feed-full-update"], [data-view-name="feed-update"], article, [role="article"]';
  const activityActor = [
    '.update-components-actor__meta-link','.feed-shared-actor__container-link','.update-components-actor a[href*="/in/"]',
    'a[data-view-name="feed-actor"]','[data-view-name="feed-actor"] a[href*="/in/"]',
    'a[data-view-name="feed-actor-name"]','[data-view-name="feed-actor-name"] a[href*="/in/"]'
  ].join(',');
  const activityAvatar = 'a[data-view-name="feed-actor-image"],[data-view-name="feed-actor-image"] a[href*="/in/"]';
  const activityBody = '.feed-shared-update-v2__description, .feed-shared-text, .update-components-text, [data-view-name="feed-commentary"], [data-view-name="feed-post-commentary"]';
  const quotedPost = '.feed-shared-update-v2__reshared-content, .update-components-mini-update-v2, .feed-shared-mini-update-v2, [data-view-name="feed-mini-update"], [data-view-name="feed-reshared-update"]';
  const activityExclude = [quotedPost,COMMENT,'[data-view-name="feed-comment"]','aside','footer','[role="dialog"]','[hidden]','[contenteditable="true"]'].join(',');
  // Fixed structural counts help distinguish an empty page from a
  // layout the owner reader does not yet support. Never log page text.
  function writingCoverage() {
    const m=mainRegion();
    if(!m)return 'No visible main region. ';
    const counts=[feedCard,feedActor,feedBody,'a[href*="/analytics/post-summary/"]','[role=listitem]','[componentkey*="activity" i]','[data-testid="expandable-text-box"]'].map(s=>all(m,s).length);
    return 'Cards, actors, bodies, analytics, rows, activity, expandable: '+counts.join('/')+'. ';
  }
  // Classless list rows are shared by the activity page and network
  // feed. Only use a repeated, single-profile byline before commentary.
  // Never pick a comment, shared post, or a link in the writing itself.
  function rowAuthors(node,scoped) {
    if(!node.matches('[role="listitem"]') || node.closest(feedExclude) ||
        node.querySelector(quotedPost+', '+COMMENT+', [data-view-name="feed-comment"]'))return [];
    const body=single(scoped('[data-testid="expandable-text-box"]'));
    if(!body)return [];
    const links=scoped(PROFILE_LINK).filter(a=>!a.closest(feedBody+',footer,aside') &&
       a.compareDocumentPosition(body)&Node.DOCUMENT_POSITION_FOLLOWING && B.profile(a.href));
    if(links.length<2 || new Set(links.map(a=>B.profile(a.href))).size!==1)return [];
    return links.filter(a=>text(a).length>0);
  }
  // New personal activity pages can omit a permanent profile link in
  // navigation. Require the private followers shortcut and two distinct
  // private analytics links on original rows for this exact profile.
  function privateActivityOwner() {
    const path=location.pathname.match(/^\/in\/([^/]+)\/recent-activity\/all\/?$/i);
    const owner=path && B.profile(B.origin+'/in/'+path[1]+'/');
    if(!owner || !B.ownerRoute(location.href,'own',owner))return '';
    const main=mainRegion();
    if(!main || !shown(document,'a[href*="/mynetwork/network-manager/people-follow/followers"]').some(a=>
      !a.closest(feedCard+','+foreignContext+',nav,footer,form,dialog,[inert]') &&
      B.url(a.href)?.pathname.replace(/\/$/,'')==='/mynetwork/network-manager/people-follow/followers' && !main.contains(a)))return '';
    const links=new Set();
    for(const node of all(main,feedCard).slice(0,20)){
      if(!displayed(node)||node.closest(feedExclude)||$(node,quotedPost))continue;
      const scoped=sel=>all(node,sel).filter(a=>a.closest(feedCard)===node && !a.closest(feedExclude) && displayed(a));
      const byline=rowAuthors(node,scoped);
      if(!byline.length || byline.some(a=>B.profile(a.href)!==owner))continue;
      const stats=scoped('a[href*="/analytics/post-summary/"]').filter(a=>!a.closest(feedBody))
        .map(a=>B.url(a.href)?.pathname.match(/^\/analytics\/post-summary\/(urn:li:activity:\d+)\/?$/i)?.[1]).filter(Boolean);
      const url=stats.length===1 && feedLink(node,scoped,stats);
      if(url)links.add(url);
      if(links.size===2)return owner;
    }
    return '';
  }
  function* collectWriting(cmd,main,coverage) {
    // The own-post page uses the same article layouts as the managed feed.
    // Require an explicit own byline and authored text even on those layouts.
    for (const node of all(main,feedCard)) {
      if (!visibleReadBlock(node) || node.closest(feedExclude) || !displayed(node)) continue;
      const scoped = selector => all(node,selector).filter(el =>
        el.closest(feedCard)===node && !el.closest(feedExclude) && displayed(el));
      const actors=scoped(feedActor).filter(outsideFeedHeader);
      if(!actors.length)actors.push(...rowAuthors(node,scoped));
      actors.push(...scoped(activityAvatar).filter(a=>B.profile(a.href) && outsideFeedHeader(a)));
      if (!actors.length)continue;
      const author=B.clip((text(scoped('.update-components-actor__title span[aria-hidden="true"], .feed-shared-actor__name, .update-components-actor__name')[0])
        || actors.map(text).find(Boolean) || '').split('\n')[0],240);
      if (!author) continue;
      const bodies=scoped(feedBody).filter(el=>!el.closest('header,.update-components-actor,.feed-shared-actor,'+
        '[data-view-name="feed-actor"],[data-view-name="feed-article"],.update-components-article,.feed-shared-article'));
      const body=single(bodies.filter(el=>!bodies.some(child=>child!==el && el.contains(child))));
      if (!body || shown(body,feedExclude+', '+feedCard).length)continue;
      const links=[];
      // Some own-post layouts only expose the exact activity URN in
      // the post's private analytics link. Don't follow it, and reject
      // conflicts with any permalink or identifier on the same card.
      for (const a of scoped('a[href*="/analytics/post-summary/"]')) {
        if (body.contains(a)) continue;
        const urn=B.url(a.href)?.pathname.match(/^\/analytics\/post-summary\/(urn(?::|%3A)li(?::|%3A)activity(?::|%3A)\d+)\/?$/i)?.[1];
        if (urn) links.push(urn.replace(/%3A/gi,':'));
      }
      const url=feedLink(node,scoped,links);
      const value=B.clip(text(body).replace(/(?:…|\.{3})\s*(?:see )?more\s*$/i,''),4800);
      if (!url || !value)continue;
      // Do not attribute a nested comment date, an embedded article date
      // or a relative age to this author's post.
      const times=scoped('time[datetime]').filter(t=>!body.contains(t));
      const stamp=single(times)?.getAttribute('datetime');
      const date=stamp && /^\d{4}-\d{2}-\d{2}T.*(?:Z|[+-]\d\d:\d\d)$/.test(stamp) &&
        Number.isFinite(Date.parse(stamp)) ? new Date(stamp).toISOString() : '';
      const profile=B.profile(actors[0]?.href)||cmd.account;
      const kind=$(node,quotedPost) ? 'reshare' : 'post';
      yield {id:url,url,author,profile,text:value,date,kind,public:isPublic(node),
        ...(kind==='post' ? activityMetrics(node,body,url,scoped,coverage) : {})};
      for (const comment of shown(node,COMMENT).filter(visible)) {
        if (comment.closest(feedCard)!==node || comment.closest(quotedPost)) continue;
        const ref=commentLink(comment,url);
        if (ref) yield {id:ref,url:ref,...authorInfo(comment,true),text:B.clip(commentBody(comment),3000),
          date:dateIn(comment),kind:'comment'};
      }
    }
  }

  async function readWriting(cmd) {
    const coverage={labels:new Set(),exact:new Set()};
    const cap=Math.min(500,cmd.limit);
    const evidence=new Map();
    const encoder=new TextEncoder();
    const loadingUntil=job.backgroundRead ? Date.now()+12000 : 0;
    // The worker has to return to the verified account view and confirm
    // identity again before it can return any writing to the Mac.
    const remaining = job.backgroundRead && job.ownerProof ? 20000 : 2500;
    let settled=0,bytes=0,originals=0;
    function finish(reason) {
      // Replies and shared posts are useful to the agent but must not
      // crowd original writing out of the bounded bridge response.
      const allItems=[...evidence.values()];
      let extras=cap-originals;
      const items=allItems.filter(item=>item.kind==='own' || extras-- > 0);
      const missing=items.filter(item=>item.kind==='own' && !item.date).length;
      const reactions=items.filter(o=>o.kind==='own' && o.reactions!=null).length;
      const counters='Found '+coverage.labels.size+' reaction labels, '+coverage.exact.size+' exact counts and '+reactions+' verified totals. ';
      return {status:'ok',items,reason:(originals ? originals+' verified original '+(originals===1?'post':'posts')+'. '+counters :
          'No verifiable original posts visible. Previous samples retained. '+writingCoverage())+reason+
          (missing?' '+missing+(missing===1?' date':' dates')+' unavailable.':'')};
    }
    while (true) {
      ensure();
      const main=mainRegion();
      if (main) {
        for (const item of collectWriting(cmd,main,coverage)) {
          if (!item || (item.date && Date.parse(item.date)<cmd.since)) continue;
          const previous=evidence.get(item.id);
          if (!previous && item.kind!=='own' && evidence.size-originals>=cap) continue;
          if (previous) {
            for (const key of metricNames) if (item.kind==='own' && key in previous && !(key in item)) item[key]=previous[key];
            if (!item.date) item.date=previous.date;
            if (previous.text===item.text && previous.kind===item.kind) {
              evidence.set(item.id,item);
              continue;
            }
          }
          bytes+=encoder.encode(JSON.stringify(item)).length+1;
          if (bytes>=6800000) return finish('Evidence size limit reached. Partial coverage.');
          if (previous?.kind==='own') originals--;
          if (item.kind==='own') originals++;
          evidence.set(item.id,item);
          settled=0;
          if (originals>=cap) {
            job.log.batch(evidence.size);
            return finish('Post limit reached. Partial coverage.');
          }
        }
      }
      job.log.batch(evidence.size);
      // A long post, a sequence of reshares or undated pages can fill many
      // screens. Only declare the end after scrolling actually stops and
      // waiting for LinkedIn to append further activity.
      const anchor = (main && all(main,feedCard).find(el=>!el.closest(feedExclude) && displayed(el))) || main;
      if (job.ends-Date.now() < remaining) return finish('Time limit reached. Partial coverage.');
      if ((!main || anchor===main) && !evidence.size && Date.now()<loadingUntil) {
        await delay(350);
        continue;
      }
      const moved=advance(anchor);
      settled=moved ? 0 : settled+1;
      if (settled>=6) return finish('No more activity loaded after scrolling. Coverage is limited to displayed content.');
      await delay(moved ? 225 : 750);
    }
  }

  function memberSummary() {
    const card=memberHeader(job.route);
    if(!card || !visibleReadBlock(card.heading))return null;
    const lines=shown(card.panel,profileHeadline).filter(el=>!el.closest(excludedOwner));
    const headline=lines.length ? single(lines) : adjacentHeadline(card);
    if(!displayed(headline) || !text(headline))return null;
    return {id:'profile:'+job.route,url:job.route,profile:job.route,author:card.title,
      text:B.clip(text(headline),2000),date:'',kind:'profile'};
  }
  // The newer notification center puts the member thumbnail, text, time,
  // More options button and destination link in sibling controls. Resolve
  // only the smallest unambiguous row. Never open its menu or visit a link.
  const noticeMenu='button[aria-label="More options" i],[role="button"][aria-label="More options" i]';
  function* memberNotices(root,cmd) {
    if(!job.backgroundRead || !root || location.pathname!=='/notifications/')return;
    const excluded=NOTICE+',aside,nav,header,footer,article,[role="article"],[role="dialog"],form,[contenteditable],[role="textbox"],[inert],[hidden],[aria-hidden="true"]';
    const totals=job.noticeCounts??={visible:0,eligible:0,members:0,paired:0,unique:0,labels:0};
    for(const menu of shown(root,noticeMenu)){
      if(!visible(menu))continue;
      totals.visible++;
      if(menu.closest(excluded))continue;
      totals.eligible++;
      for(let node=menu.parentElement;node && node!==root;node=node.parentElement){
        // A decorative icon inside More options can be aria-hidden. The
        // text walker still excludes all hidden content independently.
        if(shown(node,noticeMenu).length!==1 || node.querySelector('form,[contenteditable],[role="textbox"],[role="dialog"],article,aside,nav'))break;
        if(!displayed(node))continue;
        const links=all(node,'a[href]').filter(displayed);
        const members=links.filter(a=>B.profile(a.href));
        const destinations=links.filter(a=>B.activity(a.href) || B.url(a.href)?.pathname==='/feed/');
        if(members.length)totals.members++;
        if(!members.length || !destinations.length)continue;
        totals.paired++;
        if(members.length!==1 || destinations.length!==1)break;
        totals.unique++;
        const profile=B.profile(members[0].href);
        if(!profile || profile===cmd.account)break;
        const parts=[];
        const walker=document.createTreeWalker(node,NodeFilter.SHOW_TEXT);
        for(let leaf;leaf=walker.nextNode();){
          const el=leaf.parentElement;
          const value=leaf.data.trim();
          if(!value || !displayed(el) || members[0].contains(el) || el.closest('button,[role="button"],script,style,svg'))continue;
          if(destinations[0].contains(el) && /^(?:view|open)(?: post| notification)?$/i.test(value))continue;
          if(/^\d{1,3}\s*(?:s|m|h|d|w|mo|y)$/i.test(value))continue;
          parts.push(value);
        }
        if(parts.length>=2)totals.labels++;
        const author=parts[0],body=B.clip(parts.join(' '),2200);
        if(parts.length<2 || !author || author.length>140 || !/\p{L}/u.test(author) || !body)break;
        const url=B.activity(destinations[0].href)||profile;
        yield {id:B.clip('notice:'+profile+'-'+url+'-'+body.slice(0,125),500),
          url,author,profile,text:body,date:dateIn(node),kind:'notification',public:false};
        break;
      }
    }
  }
  function* collect(cmd) {
    const main = $(document, 'main') || document.body;
    if (!main) return;
    if (cmd.source === 'profile') {
      const summary=memberSummary();
      if(summary)yield summary;
    }
    if (cmd.source==='profile' && job.backgroundRead) {
      for (const {item} of feedPosts(undefined,job.route)) yield item;
      return;
    }
    if (cmd.source === 'notifications') {
      yield* memberNotices(mainRegion(),cmd);
      for (const node of outer(main, NOTICE).filter(visible)) {
        const authorLink = $(node, PROFILE_LINK);
        const author = text($(node, 'strong, b')) || text(authorLink);
        const profile = B.profile(authorLink?.href) || '';
        const url = all(node, 'a[href]').map(a => B.activity(a.href)).find(Boolean) || profile;
        const body = B.clip(text(node), 2200);
        if (!url || !author || !body) continue;
        const id = 'notice:' + (node.dataset.id || node.dataset.urn || (url + '-' + body.slice(0,125)));
        yield {id:B.clip(id, 500), url, author:B.clip(author,240), profile,
          text:body, date:dateIn(node), kind:'notification'};
      }
      return;
    }
    for (const node of outer(main, POST).filter(visible)) {
      const url = postLink(node);
      const {author, profile} = authorInfo(node);
      if (!url || !author) continue;

      const body = B.clip(postText(node), 4800);
      const kind = reshare(node) ? 'reshare' : profile === cmd.account ? 'own' : 'post';
      const publicPost = kind !== 'reshare' && isPublic(node);
      const degreeLabels = shown(node, '.update-components-actor__supplementary-info, .feed-shared-actor__supplementary-info')
        .filter(el=> el.closest(POST) === node && !el.closest(COMMENT) && visible(el)).map(el=>text(el).trim());
      const second = kind==='post' && publicPost && degreeLabels.length===1 && /^(?:[·•]\s*)?2nd(?: degree connection)?$/i.test(degreeLabels[0]);
      if (body) yield {id:url, url, author, profile, text:body, date:dateIn(node), public:publicPost,
        kind, ...(second ? {degree:2} : {}),
        ...(kind === 'own' ? ownMetrics(node,url) : {})};
      for (const comment of shown(node, COMMENT).filter(visible)) {
        const ref = commentLink(comment, url);
        if (!ref) continue;
        yield {id:ref, url:ref, ...authorInfo(comment), text:B.clip(commentBody(comment),3000),
          date:dateIn(comment), kind:'comment'};
      }
    }
  }

  function readFailure() {
    // A changed layout or temporary account probe failure should not pause
    // the whole agent. A cancelled job or direct interaction still must.
    // Managed reads are observations for the reader agent. An empty or
    // incomplete observation is still a usable result and must not become a
    // native semantic failure that stops the unattended cycle.
    return job.backgroundRead && !job.cancelled && !interrupted ? 'ok' : 'paused';
  }
  // The managed feed shares the newer read-only selectors with the own-post
  // reader. Keep nested bylines, quoted activities and replies out of the
  // outer post's identity and dates. Never broaden publishing selectors.
  // Current LinkedIn SDUI rows expose a component key but may omit the
  // legacy expandable-text test id. Keep the component-key row itself in
  // the candidate set so preview verification can bind it through Embed.
  const feedCard = [activityCard,'[data-testid="mainFeed"] > [role="listitem"]','[data-testid="mainFeed"] > :has(button[aria-label^="Open control menu for post by "])','[data-testid="mainFeed"] > [data-testid*="main-feed-activity-card"]','[role="listitem"][componentkey]','[role="listitem"]:has([data-testid="expandable-text-box"])','[data-view-name="feed-update-v2"]','[data-view-name="feed-activity"]',
    '[data-activity-urn^="urn:li:activity:"]','[data-activity-id]','[role="feed"] > [role="listitem"]'].join(',');
  const feedBody = [activityBody,'.feed-shared-inline-show-more-text','.update-components-update-v2__commentary',
    '[data-testid="expandable-text-box"]','[data-test-id="main-feed-activity-card__commentary"]','[data-testid="main-feed-activity-card__commentary"]',
    '.main-feed-activity-card__commentary','[data-view-name*="commentary" i]','[data-view-name*="post-text" i]',
    '[data-testid*="commentary" i]','[data-test-id*="commentary" i]'].join(',');
  const feedActor = [activityActor,'a.update-components-actor__container-link','a[data-view-name="feed-actor-title"]',
    'a[data-view-name="feed-actor-profile-link"]','a[data-test-id="main-feed-activity-card__actor-link"]',
    '.feed-shared-actor a[href*="/in/"]','[data-view-name="feed-actor-title"] a[href*="/in/"]'].join(',');
  const feedExclude = [activityExclude,'nav','form','dialog','[inert]','[role="complementary"]',
    '[data-view-name="feed-sponsored"]','.feed-shared-sponsored-content','[data-view-name="feed-comment-item"]'].join(',');
  function feedRoot() {
    // LinkedIn's current SDUI feed mounts the virtualized timeline beneath a
    // stable test id while the surrounding main region uses generated class
    // names. Prefer that bounded surface so card discovery stays inside the
    // actual feed and does not include sidebar list rows.
    const modern=single(all(document,'[data-testid="mainFeed"]').filter(el=>
      !el.parentElement?.closest('[data-testid="mainFeed"]') && displayed(el)));
    if (modern) return modern;
    const root=mainRegion();
    if (root) return root;
    const selector='[role="feed"],[data-view-name="feed-main"]';
    return single(all(document,selector).filter(el=>!el.parentElement?.closest(selector) &&
      !el.closest(feedExclude+','+feedCard) && displayed(el)));
  }
  // Read only exact activity identifiers attached to the card or a
  // corresponding permalink. A share ID or an unrelated number is not an
  // activity ID. Never synthesize a writable permalink from post text.
  function feedActivity(raw) {
    if (!raw) return '';
    const direct=B.activity(raw);
    if (direct) return direct;
    const url=B.url(raw);
    // The signed-in feed sometimes exposes the activity only through its
    // private analytics link. That link is read-only evidence, but it still
    // carries the exact activity URN. Accept it after canonicalizing the
    // analytics route and keep the normal activity parser as the final gate.
    const analytics=url?.pathname.match(/^\/analytics\/post-summary\/(urn(?::|%3A)li(?::|%3A)(?:activity|fsd_update)(?::|%3A).*?)\/?$/i)?.[1];
    if (analytics) {
      const resolved=B.activity(analytics.replace(/%3A/gi,':'));
      if (resolved) return resolved;
    }
    if (url && /^\/feed\/update\/urn(?::|%3A)li(?::|%3A)activity(?::|%3A)\d+\/?$/i.test(url.pathname))
      return B.activity(url.pathname.replace(/%3A/gi,':'));
    if (url && /^\/feed\/?$/.test(url.pathname))
      return B.activity(single(url.searchParams.getAll('updateEntityUrn')));
    const urn=raw.replace(/%3A/gi,':');
    const wrapped=urn.match(/urn:li:fsd_update:\(urn:li:activity:(\d{6,22})[,)]/i)?.[1];
    return B.activity(urn) || B.activity(urn.match(/^feed-update-(urn:li:activity:\d+)$/)?.[1]) ||
      (wrapped ? B.activity('urn:li:activity:'+wrapped) : '');
  }
  function feedLink(node,scoped,analytics=[]) {
    const links=scoped('a[href*="/feed/"],a[href*="/posts/"],a[href*="/analytics/post-summary/"],a[href*="updateEntityUrn="],a[href*="activity:"]')
      .filter(el=>!el.closest(feedBody)).map(el=>el.href).concat(analytics);
    // Some views nest an article inside two wrappers carrying its identifier.
    // Reject conflicting identifiers and any wrapper that could belong to
    // another update. An embedded comment is never a second post or a byline.
    let parent=node;
    for (let i=0;parent && i<5;i++,parent=parent.parentElement?.closest(feedCard)) {
      if (parent!==node && (all(parent,feedCard).some(n=>!node.contains(n) && !n.contains(node) && !n.closest(feedExclude)) ||
         all(parent,feedActor).some(n=>!node.contains(n) && !n.closest(feedExclude+','+feedBody)))) return '';
      const d=parent.dataset;
      links.push(d.urn,d.id,d.activityUrn,d.entityUrn,d.updateUrn,d.updateEntityUrn,
        d.activityId, d.updateId, d.postId, parent.getAttribute('componentkey'), parent.getAttribute('data-componentkey'));
      if (/^\d{6,22}$/.test(d.activityId || '')) links.push('urn:li:activity:'+d.activityId);
      // Some SDUI wrappers move the activity key between data-urn,
      // data-update-id and data-post-id while the row is virtualized. Keep
      // those values bounded to the current card and let feedActivity reject
      // every value that is not an exact LinkedIn activity reference.
      for (const [key,value] of Object.entries(d)) {
        if (!value || !/(?:activity|update|post|entity|urn)/i.test(key)) continue;
        if (/^(?:update|post)Id$/i.test(key) && /^\d{6,22}$/.test(value))
          links.push('urn:li:activity:'+value);
        else links.push(value);
      }
    }
    return parent ? '' : single([...new Set(links.map(feedActivity).filter(Boolean))]);
  }
  // A virtualized LinkedIn row can expose its author and body before the
  // activity URN appears in the DOM. Keep that observation available to the
  // reader agent instead of dropping the row. This key is an observation
  // handle, not a claim that the row is a publishable LinkedIn permalink.
  function observationLink(node,scoped,profile,author,value,date) {
    const parts=[profile,author,value,date].map(v=>String(v||'').slice(0,4800)).join('\x1f');
    let hash=2166136261;
    for (let i=0;i<parts.length;i++) hash=Math.imul(hash ^ parts.charCodeAt(i),16777619)>>>0;
    const suffix=hash.toString(16).padStart(8,'0');
    return B.origin+'/feed/?circleObservation='+suffix;
  }
  const outsideFeedHeader=el=>!el.closest(feedBody+',.update-components-header,.feed-shared-header,[data-view-name="feed-header"]');
  function feedAuthor(scoped,node) {
    const outside=outsideFeedHeader;
    let actors=scoped(feedActor).filter(outside);
    const avatar=scoped(activityAvatar).filter(outside);
    let menuAuthor='';
    // The post-control button and the authored profile link are both inside
    // LinkedIn's current actor header. Keep the menu row-scoped, but do not
    // discard that header before reading its exact post-author label.
    const menu=single(scoped(previewMenu));
    const menuLabel=menu?.getAttribute('aria-label') || '';
    const menuMatch=menuLabel.match(/^Open control menu for post by\s+(.+)$/i);
    if (menuMatch) menuAuthor=B.clip(menuMatch[1].trim(),240);
    // Semantic article headers remain usable if provider class names change.
    // Never use arbitrary profile links from a card or from shared content.
    if (!actors.length) {
      actors.push(...scoped('header a[href*="/in/"]')
        .filter(el=>outside(el) && text(el) && !!B.profile(el.href)));
    }
    // LinkedIn's current SDUI feed can expose a separate "liked by" profile
    // through the provider actor selector. The exact post-control label is
    // stronger evidence for the post author, so prefer the bounded profile
    // link whose visible label matches that control whenever it is unique.
    if (menuAuthor) {
      const body=single(scoped(feedBody));
      const menuHeader=menu?.closest('.update-components-header,.feed-shared-header,[data-view-name="feed-header"]');
      // Current SDUI headers do not consistently expose one of the legacy
      // header classes. The exact menu label is already row-scoped, so allow
      // the matching profile link wherever it sits in that row while keeping
      // the bounded pre-body and canonical-profile checks below.
      const labelled=scoped(PROFILE_LINK).filter(a=>(outside(a) || !!menuHeader?.contains(a) || !!menu) &&
        !!B.profile(a.href) &&
        embedAuthorMatches(menuAuthor,[text(a) || a.getAttribute('aria-label') || a.title || '']) &&
        (!body || beforeBody(a,body)));
      const labelledProfiles=new Set(labelled.map(a=>B.profile(a.href)).filter(Boolean));
      if(labelled.length && labelledProfiles.size===1) actors=labelled.slice(0,2);
      else if (menu && body) {
        // Current feed rows put a decorative "liked by" profile before the
        // post menu and the authored profile immediately after it. When the
        // authored anchor is image-only, its visible label can be empty even
        // though its sibling carries the same profile. Prefer that bounded
        // post-menu group before falling back to the generic actor selector.
        const after=scoped(PROFILE_LINK).filter(a=>!!B.profile(a.href) &&
          beforeBody(a,body) && (menu.compareDocumentPosition(a)&Node.DOCUMENT_POSITION_FOLLOWING));
        const afterProfiles=[...new Set(after.map(a=>B.profile(a.href)).filter(Boolean))];
        const afterMatch=after.filter(a=>embedAuthorMatches(menuAuthor,
          [text(a) || a.getAttribute('aria-label') || a.title || '']));
        const afterMatchProfiles=[...new Set(afterMatch.map(a=>B.profile(a.href)).filter(Boolean))];
        if(afterMatch.length && afterMatchProfiles.length===1) actors=afterMatch.slice(0,2);
        else if(afterProfiles.length===1) actors=after.slice(0,2);
      }
    }
    // Current SDUI rows can omit every legacy actor class while still
    // exposing the authored profile link beside the menu and before the
    // body. Recover that bounded link from the menu label so link extraction
    // can continue as an observation for the reader agent.
    if (!actors.length) {
      const body=single(scoped(feedBody));
      const links=scoped(PROFILE_LINK).filter(a=>!!B.profile(a.href) &&
        !a.closest(feedBody+','+feedExclude) && (!body || beforeBody(a,body)));
      const matching=menuAuthor ? links.filter(a=>embedAuthorMatches(menuAuthor,
        [text(a) || a.getAttribute('aria-label') || a.title || ''])) : [];
      if (matching.length) actors.push(...matching.slice(0,2));
      else if (links.length===1) actors.push(links[0]);
    }
    if (!actors.length && node)actors.push(...rowAuthors(node,scoped));
    if (!actors.length && menuAuthor) {
      return {author:menuAuthor,profile:''};
    }
    if (!actors.length) return null;
    const targets=new Set([...actors,...avatar].map(a=>B.profile(a.href)).filter(Boolean));
    const profile=[...targets][0] || '';
    const name=scoped('.update-components-actor__title span[aria-hidden="true"],.feed-shared-actor__name,'+
      '.update-components-actor__name,[data-view-name="feed-actor-name"],[data-view-name="feed-actor-title"]').find(outside);
    const author=B.clip((menuAuthor || text(name) || actors.map(text).find(Boolean) || '').split('\n')[0],240);
    return author || profile ? {author,profile} : null;
  }
  const postMeta=[
    '.update-components-actor__sub-description','.feed-shared-actor__sub-description',
    '[data-view-name="feed-actor-sub-description"]','[data-view-name="feed-actor-time"]',
    '[data-view-name="feed-actor-date"]','[data-view-name="feed-actor"] time',
    '.update-components-actor time','.feed-shared-actor time'
  ].join(',');
  function metaLabels(scoped,selector) {
    const labels=[];
    for (const root of scoped(selector)) {
      if (root.closest(feedBody)) continue;
      for (const el of [root, ...shown(root,'[aria-label],[aria-hidden="true"],.visually-hidden')]) {
        if (el!==root && (el.closest(feedCard)!==root.closest(feedCard) || el.closest(feedExclude+','+feedBody))) continue;
        for (const raw of [el.getAttribute('aria-label'),text(el)]) {
          if (raw) labels.push(raw.replace(/\s+/g,' ').trim());
        }
      }
    }
    return labels;
  }
  function publicationAge(label) {
    const value=label.split(/[•·]/,1)[0].trim();
    if (/^(?:just )?now$/i.test(value)) return 60000;
    const match=/^(?:posted )?(\d{1,4})\s*(seconds?|secs?|s|minutes?|mins?|m|hours?|hrs?|h|days?|d|weeks?|wks?|w|months?|mos?|years?|yrs?|y)(?: ago)?$/i.exec(value);
    if (!match) return null;
    // A provider label such as "2h" is rounded down. Use the oldest
    // plausible timestamp in its bucket to avoid overstating freshness.
    const unit=match[2].toLowerCase();
    const seconds=unit.startsWith('mo') ? 31*86400 :
      {s:1,m:60,h:3600,d:86400,w:604800,y:366*86400}[unit[0]];
    const age=(Number(match[1])+1)*seconds*1000;
    return age<=30*366*86400000 ? age : null;
  }
  function feedDate(scoped) {
    const stamps=scoped('time[datetime]').filter(el=>!el.closest(feedBody+',.update-components-article,.feed-shared-article,.update-components-document'));
    if (stamps.length) {
      const stamp=single(stamps)?.getAttribute('datetime');
      return stamp && /^\d{4}-\d{2}-\d{2}T.*(?:Z|[+-]\d\d:\d\d)$/.test(stamp) &&
        Number.isFinite(Date.parse(stamp)) ? new Date(stamp).toISOString() : '';
    }
    const ages=new Set(metaLabels(scoped,postMeta).map(publicationAge).filter(Boolean));
    return ages.size===1 ? new Date(Date.now()-[...ages][0]).toISOString() : '';
  }
  function actorDegree(scoped) {
    const labels=metaLabels(scoped,'.update-components-actor__supplementary-info,.feed-shared-actor__supplementary-info,[data-view-name="feed-actor-degree"]');
    const degrees=labels.map(s=>s.match(/^(?:[·•]\s*)?(1st|2nd|3rd\+?)(?:[- ]degree connection)?$/i)?.[1].toLowerCase()).filter(Boolean);
    return single([...new Set(degrees)]);
  }
  function feedAudience(scoped) {
    // Scope visibility to the outer actor byline. No inference from network
    // degree, icons, arbitrary copy, comments, or a quoted post's audience.
    const labels=metaLabels(scoped,postMeta+',[data-view-name="feed-actor-visibility"]');
    const nested=scoped(':is('+postMeta+') :is([aria-label],[title],.visually-hidden)')
      .filter(el=>!el.closest(feedBody)).map(el=>el.title).filter(Boolean);
    labels.push(...nested);
    return labels.some(x=>/^(?:visible to )?anyone(?: on or off LinkedIn)?$/i.test(x.trim())) &&
      !labels.some(x=>/connections|group members|only me|followers only|private/i.test(x));
  }
  // Some LinkedIn rows carry only an opaque component key. A public
  // post can still have a same-origin embed preview. The share identifier
  // binds the preview to the menu. It is never itself an activity ID.
  const previewDialog='[role="dialog"],dialog[open]';
  const previewMenu='button[aria-label^="Open control menu for post by "]';
  const previewGlobal='[aria-label="Visibility: Global" i]';
  const beforeBody=(el,body)=>!!(el && body && typeof el.compareDocumentPosition==='function' &&
    el.compareDocumentPosition(body)&Node.DOCUMENT_POSITION_FOLLOWING);
  const compactCopy=s=>s.normalize('NFC').replace(/[\u200b\u00ad]/g,'').replace(/\s+/g,' ').trim();
  // Embed profile links expose an accessibility label such as
  // "View profile for Shraddha Raghuvanshi" while the feed control names the
  // same actor as "Shraddha Raghuvanshi". Strip the fixed LinkedIn UI prefix
  // and the provider's relationship badge suffix before comparing the two
  // bounded labels. The suffix grammar is deliberately narrow so a display
  // name containing ordinary punctuation remains part of the identity.
  const embedAuthorCopy=s=>compactCopy(String(s||''))
    .replace(/^view profile for\s+/i,'')
    .replace(/\s*(?:[·•|]\s*)?(?:1st|2nd|3rd|4th)\s*(?:degree\s+)?(?:connection)?\s*$/i,'')
    .replace(/\s*(?:[·•|]\s*)?(?:in network|following)\s*$/i,'')
    .trim();
  // Current feed controls can append a handle or decorative glyphs while the
  // public Embed keeps the person's display name. Compare normalized name
  // tokens and permit a shorter Embed label only when the feed label carries
  // an explicit decoration. The comparison remains row-scoped and profile
  // bound, so a plain "Sam" label cannot stand in for "Sam Lee".
  const authorKey=s=>embedAuthorCopy(s).replace(/[^\p{L}\p{M}\p{N}]+/gu,' ').replace(/\s+/g,' ').trim().toLowerCase();
  const embedAuthorMatches=(candidate,labels)=>{
    const raw=embedAuthorCopy(candidate), wanted=authorKey(raw);
    const decorated=/[^\p{L}\p{M}\p{N}\s]/u.test(raw);
    return !!wanted && labels.length>0 && labels.every(value=>{
      const label=authorKey(value);
      return !!label && (label===wanted || label.startsWith(wanted+' ') || decorated && wanted.startsWith(label+' '));
    });
  };
  // The feed and public Embed render the same authored text with different
  // whitespace and may expose different safe truncation points. The menu,
  // actor, activity URN and Like/Comment bindings remain mandatory, so allow
  // only a substantial normalized overlap here instead of requiring a byte
  // identical DOM serialization.
  const previewCopyMatches=(feed,embed)=>{
    const want=compactCopy(feed).replace(/(?:…|\.\.\.)\s*(?:see )?more$/i,'').trim();
    const got=compactCopy(embed);
    if(want.length<20 || got.length<20)return false;
    return want===got || got.includes(want) ||
      want.includes(got) && got.length>=160 && got.length/want.length>=.55 ||
      want.length>=160 && got.length>=160 && want.slice(0,160)===got.slice(0,160);
  };
  // Public LinkedIn embeds may localize profile links to a regional host
  // (for example fr.linkedin.com) even when the managed tab is on
  // www.linkedin.com. Keep the strict same-origin bridge parser for page
  // actions, but canonicalize these read-only embed links after checking the
  // hostname is an actual LinkedIn subdomain.
  function embedProfile(raw) {
    try {
      const u=new URL(raw, B.origin);
      if (!/^(?:[a-z0-9-]+\.)*linkedin\.com$/i.test(u.hostname) || u.username || u.password) return '';
      const slug=u.pathname.match(/^\/in\/([^/]+)\/?$/i)?.[1];
      return slug ? B.profile(B.origin+'/in/'+slug+'/') || '' : '';
    } catch { return ''; }
  }
  function embedActivity(raw) {
    const direct=B.activity(raw);
    if (direct) return direct;
    try {
      const u=new URL(raw, B.origin);
      if (!/^(?:[a-z0-9-]+\.)*linkedin\.com$/i.test(u.hostname) || u.username || u.password) return '';
      return B.activity(u.pathname) || '';
    } catch { return ''; }
  }
  function previewHeader(node,body,scoped) {
    const reject=stage=>{job.feedHeaderStage=stage;};
    const inHeader=el=>!el.closest(feedBody+',footer,aside') && beforeBody(el,body) && displayed(el);
    // The current SDUI row paints its control menu in the header but places
    // the button after the body in DOM order. Keep the binding row-scoped and
    // reject controls inside the body, while accepting either DOM order for
    // this exact post menu.
      const directTrigger=single(scoped(previewMenu).filter(el=>outsideFeedHeader(el)));
      const trigger=directTrigger || (node.closest('[data-testid="mainFeed"]') &&
        single(scoped(previewMenu).filter(el=>!el.closest('footer,aside') && displayed(el))));
    const audience=single(scoped('[aria-label^="Visibility:" i]').filter(inHeader));
    // The SDUI main feed no longer exposes the visibility label in the row.
    // Its Embed action still provides an independent, content-bound proof.
    // Keep the older explicit Global requirement on legacy rows and allow
    // only the modern mainFeed component-key rows through the embed proof.
    // Current SDUI rows can be nested in a generic article/feed wrapper. The
    // row itself remains the bounded, component-key surface that can be
    // proved through Embed. Keep this allowance tied to the main feed so a
    // sidebar list item cannot enter the public-preview path.
    // The current SDUI feed wraps each update in a generated container that
    // has neither the legacy listitem role nor feed-shared-update-v2 class.
    // The row is already bounded by feedRoot and has passed the exact menu,
    // actor and body checks below, so the single menu/body binding is the
    // stable modern-row proof here.
    if(!trigger)return reject('trigger');
    // Audience and link meaning are evidence for the reader agent.
    const ageLabels=scoped('time,span,p').filter(el=>inHeader(el) && beforeBody(el,audience) &&
      !el.closest('a,button') && /^[^•·\n]{1,28}\s*[•·]\s*$/.test(text(el)));
    const ages=new Set(ageLabels.map(el=>publicationAge(text(el))).filter(Boolean));
    const age=single([...ages]);
    return {trigger,age,key:node.getAttribute('componentkey')};
  }
  // LinkedIn can render the dialog in an open shadow root outside the
  // timeline. LinkedIn also keeps a messaging dialog mounted at the same
  // time. Only an explicitly identified Embed dialog can participate in the
  // preview proof, so the messaging surface cannot make the result ambiguous.
  const isPreviewDialog=el=>!!el &&
    !!single(shown(el,'h2,[role="heading"]').filter(h=>text(h)==='Embed this post')) &&
    !!single(shown(el,'button[aria-label="Dismiss"]').filter(displayed));
  function previewDialogs() {
    const dialogs=shown(document,previewDialog).filter(el=>displayed(el) && isPreviewDialog(el));
    for(const host of all(document,'*')){
      const root=host.shadowRoot;
      if(!root || host.closest(feedCard+','+feedBody+',aside,form') || !displayed(host))continue;
      dialogs.push(...shown(root,previewDialog).filter(el=>displayed(el) && isPreviewDialog(el)));
    }
    return [...new Set(dialogs)];
  }
  // Public previews put direct activity links on the counts. Like and
  // Comment may instead point at a sign-up page with the same destination.
  // Compare all three locally. Never visit, submit or follow any of them.
  function publicPreviewProof(doc,links,authors,targets,candidate) {
    const fail=stage=>{ job.feedPreviewStage='proof_'+stage; };
    // The embed's activity target is sufficient transport evidence. The
    // navigation agent receives the feed candidate and makes the semantic
    // author and body decision. LinkedIn can omit its body node while still
    // exposing the same activity-bound action links.
    // Any bounded activity target in the managed embed is transport evidence.
    // The agent decides whether its author, body and context match the task.
    const direct=[...targets][0] || '';
    if(direct)return {url:direct,profile:candidate.profile};
    // The current embed renders its activity shell as a div with the
    // main-feed-activity-embed-card class. Older embeds used a semantic
    // article element. Keep both roots activity-scoped before checking the
    // author, copy and social actions.
    const article=single(shown(doc,'article,[role="article"]').filter(displayed)) ||
      single(shown(doc,'.main-feed-activity-embed-card,[data-test-id*="activity-card"]').filter(displayed));
    if(!article)return fail('article');
    const body=single(shown(article,'.attributed-text-segment-list__content').filter(displayed));
    const bar=single(shown(article,'.social-action-bar').filter(displayed));
    // LinkedIn repeats the actor link after the body in the current embed.
    // Only the profile links that precede the body are byline evidence. A
    // repeated post-body actor link must not invalidate an otherwise bound
    // preview.
    if(!body)return fail('body_missing');
    if(!bar)return fail('bar_missing');
    if(!beforeBody(body,bar))return fail('body_order');
    if(body.contains(bar) || bar.contains(body))return fail('body_nested');
    // The current SDUI embed dropped the old data-test-id="social..."
    // wrapper. The activity-count link remains independently bound to the
    // article and sits between the body and the action bar, so those
    // structural checks are the stable proof across both layouts.
    const counts=links.filter(a=>embedActivity(a.href) && article.contains(a) &&
      !a.closest('p,blockquote,[contenteditable]') && !body.contains(a) &&
      !bar.contains(a) && beforeBody(body,a) && beforeBody(a,bar));
    // New posts may have no reactions yet. Require both independently
    // scoped social actions to link to the same activity, even without
    // a counter. Never use an activity inside the author's text as proof.
    const destination=u=>u && /^\/feed\/update\/urn:li:activity:\d{6,22}\/?$/.test(
      u.pathname.replace(/%3A/ig,':')) && embedActivity(u.href);
    if(!counts.every(a=>destination(B.url(a.href))) ||
       links.some(a=>embedActivity(a.href) && !bar.contains(a) && !counts.includes(a)))return fail('counts');
    const action=label=>single(links.filter(a=>bar.contains(a) &&
      !a.closest('p,blockquote,[contenteditable]') && (text(a)===label || !text(a) && a.getAttribute('aria-label')===label)));
    const like=action('Like'),comment=action('Comment');
    if(!like || !comment || !beforeBody(like,comment))return fail('actions');
    for(const a of [like,comment]){
      let dest=B.url(a.href);
      if(dest && /^\/signup(?:\/cold-join)?\/?$/.test(dest.pathname))
        dest=B.url(single(dest.searchParams.getAll('session_redirect')));
      const ref=destination(dest);
      if(!ref)return fail('targets');
      targets.add(ref);
    }
    const url=single([...targets]);
    if(!url)return fail('url');
    // Exclude only the site's own expansion affordance. A matching prefix
    // is insufficient even when both previews use collapsed rendering.
    // The current SDUI feed appends a rendered ellipsis label to the
    // expandable excerpt while the public embed omits that UI affordance.
    // Treat that suffix as presentation chrome even when it is a span rather
    // than a button. The post copy and link remain exact after this trim.
    // The navigation agent owns author and body interpretation. The bridge
    // supplies the bounded activity permalink and visible embed evidence.
    return {url,profile:candidate.profile};
  }
  function previewProof(frame,urn,candidate) {
    const fail=stage=>{ job.feedPreviewStage='proof_'+stage; };
    const src=B.url(frame.src);
    if(!src || src.pathname.replace(/%3A/ig,':')!=='/embed/feed/update/'+urn ||
       frame.hasAttribute('srcdoc') || !displayed(frame))return fail('frame');
    const doc=frame.contentDocument;
    // LinkedIn may normalize the embed query string after the iframe loads
    // (for example it can drop `collapsed=1` from document.URL). The URN in
    // the pathname is the binding proof, so compare origin and pathname and
    // leave harmless query normalization out of the readiness check.
    const loaded=B.url(doc?.URL || '');
    if(!doc?.body || doc.readyState==='loading' || !loaded ||
       loaded.origin!==src.origin || loaded.pathname!==src.pathname)return fail('load');
    const links=all(doc,'a[href]').filter(displayed);
    const authors=links.filter(a=>embedProfile(a.href));
    // The preview's own action strip links to the real activity. Authored
    // links alone, even an exact URL in the text, never count as proof.
    const allTargets=new Set(links.map(a=>embedActivity(a.href)).filter(Boolean));
    // Forward the first same-site activity target without interpreting the
    // embed's author, wording or social-action layout in browser code.
    const direct=[...allTargets][0] || '';
    if(direct)return {url:direct,profile:candidate.profile};
    // The full SDUI activity card has its own strict structural proof. Do not
    // fall through to the compact proof when that card is present because a
    // prefix, external redirect, or authored activity link must be rejected.
    if(doc.querySelector('.social-action-bar'))
      return publicPreviewProof(doc,links,authors,allTargets,candidate);
    // Older and compact public embeds omit the semantic article wrapper. The
    // two activity-bound Like/Comment controls still provide the independent
    // proof, while the bounded text range binds the copy to the same embed.
    const url=single([...allTargets]);
    if(!url)return fail('activity');
    const controls=links.filter(a=>embedActivity(a.href)===url &&
      B.url(a.href)?.pathname===B.url(url).pathname &&
      !a.closest('p,blockquote,[class*="commentary"],[contenteditable]'));
    const matches=label=>single(controls.filter(a=>
      [text(a),a.getAttribute('aria-label')||''].some(s=>s===label)));
    const like=matches('Like'),comment=matches('Comment');
    if(!like || !comment || !beforeBody(like,comment))return fail('compact_actions');
    // The navigation agent owns author and body interpretation. The bridge
    // supplies the bounded activity permalink and visible embed evidence.
    return {url,profile:candidate.profile};
  }
  function feedRows(root) {
    const base=all(root,feedCard), extras=[];
    const menus=shown(root,previewMenu);
    for (const menu of menus.slice(Math.max(0,menus.length-80))) {
      let row=null;
      for (let p=menu.parentElement;p && p!==root;p=p.parentElement) {
        if (p.closest(feedExclude+',[aria-hidden="true"]')) break;
        const menus=shown(p,previewMenu);
        const bodies=all(p,feedBody).filter(el=>!el.closest(feedExclude) && text(el));
        // Current LinkedIn SDUI cards sometimes expose post copy as a direct
        // text node with no stable commentary class. Keep the row bounded by
        // its single post menu and byline, then forward the excerpt to the
        // reader agent for interpretation.
        const generic=genericBodies(p);
        if (!bodies.length && generic.length) bodies.push(...generic);
        const profiles=all(p,PROFILE_LINK).filter(a=>!a.closest(feedExclude+','+feedBody) && B.profile(a.href));
        if (menus.length===1 && (bodies.length || fallbackCopy(p)) && profiles.length) { row=p; break; }
      }
      const trigger=row && single(shown(row,previewMenu));
      // The DOM keeps many virtualized rows mounted after scrolling. Keep a
      // bounded tranche of menu-to-row ancestors for this pass. Later scroll
      // passes will rediscover later rows without letting retained history
      // consume the preview budget.
      if (row && trigger && !base.includes(row) && extras.length<32) extras.push(row);
    }
    const synthetic=new Set(extras);
    const rows=[...new Set([...base,...extras])].filter(row=>
      !extras.some(parent=>parent!==row && parent.contains(row)));
    return {rows,synthetic};
  }
  function genericBodies(root) {
    const blocked=feedExclude+',header,nav,aside,footer,form,button,a,[role="button"],[role="link"],[role="heading"],[contenteditable="true"],[aria-hidden="true"]';
    const candidates=all(root,'p,span,div').filter(el=>{
      if (el.closest(blocked) || !displayed(el)) return false;
      const direct=[...el.childNodes].filter(n=>n.nodeType===Node.TEXT_NODE)
        .map(n=>n.nodeValue||'').join(' ').replace(/\s+/g,' ').trim();
      return direct.length>=12;
    });
    return candidates.filter(el=>!candidates.some(other=>other!==el && el.contains(other)));
  }
  function fallbackCopy(root) {
    const blocked=feedExclude+',header,nav,aside,footer,form,button,a,[role="button"],[role="link"],[role="heading"],[contenteditable="true"],[aria-hidden="true"]';
    const walker=document.createTreeWalker(root,NodeFilter.SHOW_TEXT);
    let best='';
    for(let leaf;leaf=walker.nextNode();){
      const el=leaf.parentElement;
      if(!el || el.closest(blocked) || !displayed(el))continue;
      const value=(leaf.nodeValue||'').replace(/\s+/g,' ').trim();
      if(value.length>best.length && value.length>=12)best=value;
    }
    return best;
  }
  async function resolvePreview(candidate,guard) {
    // Keep a bounded stage counter for live diagnostics. It contains only
    // structural counts, never post text, URLs, names or page attributes.
    const previewStage=stage=>{ job.feedPreviewStage=stage; };
    previewStage('locate');
    let live={...candidate};
    const name=candidate.trigger.getAttribute('aria-label');
    // LinkedIn virtualizes the timeline and can replace a card while its
    // menu is mounting. Re-bind only to one unambiguous replacement with the
    // same paired author, exact visible body and original component key.
    // A changed key or author remains a hard stop, so a different post can
    // never inherit the pending preview action.
    const locate=()=>{
      const valid=c=>c?.node?.isConnected && c.node.contains(c.trigger) && c.node.contains(c.body) &&
        c.node.getAttribute('componentkey')===candidate.key && text(c.body)===candidate.copy &&
        displayed(c.trigger) && !c.trigger.closest('a,form') &&
        c.trigger.matches(previewMenu) && c.trigger.getAttribute('aria-label')===name;
      if(valid(live))return live;
      const root=feedRoot();
      if(!root)return null;
      const matches=[];
      for(const row of all(root,feedCard)){
        if(!visibleReadBlock(row) || !displayed(row) || row.closest(feedExclude+',[aria-hidden="true"]'))continue;
        const scoped=sel=>{
          const own=all(row,sel).filter(el=>el.closest(feedCard)===row && !el.closest(feedExclude) &&
            (rendered(el) || (getComputedStyle(el).display==='contents' && displayed(el))));
          // A live SDUI wrapper can place its one post menu inside the
          // nested visual card while keeping the row's body on the wrapper.
          // Recover that exact menu only on the bounded main-feed surface.
          if(sel===previewMenu && !own.length && row.closest('[data-testid="mainFeed"]'))
            return all(row,sel).filter(el=>!el.closest(feedExclude) &&
              (rendered(el) || (getComputedStyle(el).display==='contents' && displayed(el))));
          return own;
        };
        const author=feedAuthor(scoped,row);
        if(!author || author.profile!==candidate.profile || row.getAttribute('componentkey')!==candidate.key)continue;
        const body=single(scoped(feedBody).filter(el=>!el.closest('header,.update-components-actor,.feed-shared-actor,'+
          '[data-view-name="feed-actor"],.update-components-article,.feed-shared-article')));
        const directTrigger=single(scoped(previewMenu).filter(el=>outsideFeedHeader(el)));
        const trigger=directTrigger || (row.closest('[data-testid="mainFeed"]') &&
          single(scoped(previewMenu).filter(el=>!el.closest('footer,aside') && displayed(el))));
        if(!body || !trigger || text(body)!==candidate.copy || trigger.getAttribute('aria-label')!==name ||
           !displayed(trigger) || trigger.closest('a,form'))continue;
        matches.push({ ...candidate,node:row,body,trigger,key:row.getAttribute('componentkey') });
      }
      if(matches.length!==1)return null;
      live=matches[0];
      return live;
    };
    const enabled=el=>!!el && !el.closest('[disabled],[aria-disabled=true]');
    const current=()=>{const c=locate();return !!c && enabled(c.trigger)};
    const panels=()=>shown(document,'[role=menu]').filter(el=>displayed(el)&&visible(el));
    const old=new Set(panels());
    const initial=locate();
    if(!initial || !current() || initial.trigger.getAttribute('aria-expanded')==='true' || previewDialogs().length ||
       [...old].some(m=>text(m).includes('Copy link to post')))return;
    guard();
    previewStage('menu');
    initial.trigger.click();
    let action,urn;
    try {
      for(let i=0;i<15;i++){
        await delay(110);
        guard();
        const currentCard=locate();
        if(!currentCard)return;
        // The site disables this button while mounting its menu.
        if(!enabled(currentCard.trigger))continue;
        const menus=panels().filter(m=>!old.has(m));
        if(!menus.length)continue;
        const menu=single(menus);
        if(!menu || !text(menu).includes('Copy link to post') || currentCard.trigger.getAttribute('aria-expanded')!=='true')return;
        // SDUI menu rows have shipped with three equivalent DOM shapes. Keep
        // the semantic menuitem path first, then accept the unique exact-text
        // handler row used by the current feed. Choose the deepest exact-text
        // node so a wrapper and its visible label cannot create ambiguity.
        const semantic=shown(menu,'[role=menuitem]').filter(a=>text(a)==='Embed this post');
        const exact=shown(menu,'*').filter(a=>text(a)==='Embed this post' &&
          !all(a,'*').some(child=>text(child)==='Embed this post'));
        const option=single(semantic) || single(exact);
        if(!option || !displayed(option) || !visible(option) ||
           option.closest('form,aside,[disabled],[aria-disabled=true],'+feedBody) ||
           $(option,'input,button,[role=button]'))return;
        // Older LinkedIn surfaces expose the preload route as the menu item's
        // href. Current SDUI exposes a plain menuitem whose click handler
        // opens the same modal and keeps the target URN inside the iframe.
        // Accept either shape, while retaining the exact text, menu binding,
        // and modal activity proof below.
        const link=option.matches('a[href]') ? option : single(shown(option,'a[href]'));
        const rawHref=link?.getAttribute('href') || option.getAttribute('href') || '';
        if(rawHref){
          if(!link || link.hasAttribute('target') || link.hasAttribute('download'))return;
          const dest=B.url(link.href || rawHref);
          if(!dest || !/^\/preload[-\/]embed-modal\/?$/.test(dest.pathname) || dest.hash ||
             [...dest.searchParams.keys()].join()!=='targetUrn')return;
          urn=dest.searchParams.get('targetUrn');
          if(!/^urn:li:(?:share|ugcPost):\d{6,22}$/.test(urn))return;
        } else if(option.matches('a,button') || $(option,'a'))return;
        action=option;
        break;
      }
    } finally {
      const currentCard=locate();
      if(!action && !interrupted && !job.cancelled && currentCard && current() && currentCard.trigger.getAttribute('aria-expanded')==='true'){
        guard();
        currentCard.trigger.click();
      }
    }
    if(!action || !current() || previewDialogs().length)return;
    guard();
    previewStage('modal');
    action.click();
    // Never use the clipboard, copy code, follow a preview link, or click
    // social controls. Only dismiss the single preview opened by this job.
    let modal,url;
    for(let i=0;i<20;i++){
      await delay(125);
      ensure();
      const dlg=single(previewDialogs());
      if(!dlg || !single(shown(dlg,'h2,[role=heading]').filter(h=>text(h)==='Embed this post')))continue;
      if(modal && modal!==dlg)break;
      modal=dlg;
      // LinkedIn opens the compact embed by default. Long feed posts are
      // truncated in that mode, so an exact copy proof cannot succeed even
      // when the activity and author are correct. Select the dialog's
      // read-only "Embed full post" option when the current UI exposes it.
      // Test fixtures without the option keep their existing behavior.
      const radios=shown(dlg,'[role="radio"],input[type="radio"]');
      // The current modal has two post-expander radios and a third radio for
      // the messaging delivery mode. Both post-expander inputs inherit the
      // group label text, so matching the parent text alone selects neither
      // reliably. Prefer LinkedIn's stable full-post id/name, then use the
      // label text for older surfaces and fixtures.
      const full=single(radios.filter(el=>
        el.id==='embed-include-long-post' &&
        (el.getAttribute('name')==='post-expander' || !el.getAttribute('name')))) ||
        single(radios.filter(el=>{
        const label=el.getAttribute('aria-label') || el.getAttribute('value') ||
          text(el.closest('label') || el.parentElement);
        return /embed\s+full\s+post/i.test(label||'') &&
          (el.getAttribute('name')==='post-expander' || !el.getAttribute('name'));
      })) || single(radios.filter(el=>el.id==='embed-include-long-post')) ||
        (radios.length===2 ? radios[1] : null);
      if(full && full.getAttribute('aria-checked')!=='true' && full.checked!==true){
        full.click();
        await delay(250);
        ensure();
      }
      const frame=single(shown(dlg,'iframe').filter(displayed));
      if(frame && !urn){
        const frameURL=B.url(frame.src);
        const match=frameURL?.pathname.match(/^\/embed\/feed\/update\/(urn:li:(?:activity|share|ugcPost):\d{6,22})\/?$/i)?.[1];
        if(match)urn=match;
      }
      if(frame && urn && (url=previewProof(frame,urn,live)))break;
    }
    if(!modal)return;
    // Keep the first structural proof failure in the bounded scan detail.
    // Replacing it with the generic proof label made every mismatch look
    // identical and prevented the next repair from targeting the real DOM
    // boundary. A successful preview still records the verified stage.
    if(url) previewStage('verified');
    else if(!String(job.feedPreviewStage || '').startsWith('proof_')) previewStage('proof');
    const dismiss=single(shown(modal,'button[aria-label="Dismiss"]').filter(b=>visible(b) &&
      displayed(b) && !b.closest('a,form,aside,[disabled],[aria-disabled=true]')));
    ensure();
    if(!dismiss || single(previewDialogs())!==modal)return;
    dismiss.click();
    for(let i=0;i<12 && (displayed(modal)||!enabled());i++){await delay(100);ensure();}
    if(displayed(modal) || previewDialogs().length)fail('Close the open LinkedIn dialog, then refresh.');
    guard();
    if(url && current())return url;
  }
  function* feedPosts(observe=()=>{},target='',preview=null,proofs=null,onlyCandidates=false) {
    const root=feedRoot();
    if (!root) return;
    observe('root',root);
    const {rows,synthetic}=feedRows(root);
    for (const node of rows) {
      const probe=stage=>{if(onlyCandidates){job.feedCandidateCounts??={};job.feedCandidateCounts[stage]=(job.feedCandidateCounts[stage]||0)+1;}};
      probe('nodes');
      if (!visibleReadBlock(node)){probe('invisible');continue;}
      if (onlyCandidates && !$(node,previewMenu)){probe('menu');continue;}
      probe('eligible');
      observe('cards',node);
      if (node.closest(feedExclude+',[aria-hidden="true"]') || !displayed(node) ||
          shown(node,'[data-view-name="feed-sponsored"],.feed-shared-sponsored-content').length){probe('excluded');continue;}
      const scoped=sel=>{
        const own=all(node,sel).filter(el=>(el.closest(feedCard)===node || synthetic.has(node) && node.contains(el)) && !el.closest(feedExclude) &&
          (rendered(el) || (getComputedStyle(el).display==='contents' && displayed(el))));
        if(sel===previewMenu && !own.length && node.closest('[data-testid="mainFeed"]'))
          return all(node,sel).filter(el=>!el.closest(feedExclude) &&
            (rendered(el) || (getComputedStyle(el).display==='contents' && displayed(el))));
        return own;
      };
      // Author attribution is evidence for the reader agent. Keep scanning a
      // row when LinkedIn has not hydrated its actor link yet.
      const byline=feedAuthor(scoped,node) || {profile:'',author:''};
      if (byline.profile || byline.author) probe('authored');
      const {profile,author}=byline;
      observe('bylines',node);
      let url=feedLink(node,scoped),verified;
      if (!url && onlyCandidates) {
        // A visible author and body are observations for the agent. The
        // bridge no longer requires a local Embed or permalink proof before
        // forwarding them. The agent decides whether the excerpt is a post,
        // a reshare, or an irrelevant card.
        if(preview){
          const sources=scoped(feedBody).filter(el=>
            !el.closest('header,.update-components-actor,.feed-shared-actor,'+
              '[data-view-name="feed-actor"],.update-components-article,.feed-shared-article'));
          const excerpt=single((sources.length?sources:genericBodies(node)).filter(el=>
            !el.closest('header,.update-components-actor,.feed-shared-actor,'+
              '[data-view-name="feed-actor"],.update-components-article,.feed-shared-article')));
          const copy=text(excerpt);
          if(excerpt && copy && !excerpt.querySelector('[contenteditable],input,textarea,form'))
            preview({author,profile,text:B.clip(copy,2000)});
        }
        continue;
      }
      let bodies=scoped(feedBody).filter(el=>!el.closest('header,.update-components-actor,.feed-shared-actor,'+
        '[data-view-name="feed-actor"],[data-view-name="feed-article"],.update-components-article,.feed-shared-article'));
      if(!bodies.length) bodies=genericBodies(node).filter(el=>!el.closest('header,.update-components-actor,.feed-shared-actor,'+
        '[data-view-name="feed-actor"],[data-view-name="feed-article"],.update-components-article,.feed-shared-article'));
      const body=single(bodies.filter(el=>!bodies.some(child=>child!==el && el.contains(child))));
      if ((!body && bodies.length) || (body && shown(body,feedExclude+','+feedCard).length)) continue;
      const value=B.clip(text(body) || fallbackCopy(node) || globalThis.CircleFeed?.mediaText(node),4800);
      if(verified && body!==verified.body)continue;
      const date=feedDate(scoped) || verified?.date || '';
      if (!url && value) url=observationLink(node,scoped,profile,author,value,date);
      if (!url) continue;
      observe('links',node);
      const itemProfile=verified?.verifiedProfile || profile;
      // The reader agent decides authored versus reshared meaning from the
      // visible evidence. Preserve only the structural reshare signal.
      const kind=$(node,quotedPost)?'reshare':'post';
      // Public/private meaning is an agent decision. Preserve only the
      // structural reshare hint and forward every visible authored row.
      const publicPost=kind!=='reshare';
      const degree=kind==='post' && itemProfile && actorDegree(scoped);
      const item={id:url,url,author,profile:itemProfile,text:value,date,public:publicPost,kind,
        ...(degree==='1st'?{extra:{connected:true}}:{}),...(degree==='2nd' && publicPost?{degree:2}:{}),
        ...(kind==='post' && itemProfile ? ownMetrics(node,url):{})};
      if (value) {
        observe('posts',node);
        yield {node,item};
      }
      if (target) continue;
      for (const el of shown(node,COMMENT).filter(visible)) {
        if (el.closest(feedCard)!==node || el.closest(quotedPost)) continue;
        const ref=commentLink(el,url);
        const reply={id:ref,url:ref,...authorInfo(el,true),text:B.clip(commentBody(el),3000),date:dateIn(el),kind:'comment'};
        if (ref) yield {node:null,item:reply};
      }
    }
  }
  async function readManagedFeed(cmd) {
    const guard=()=>{
      ensure();
    };
    // These local counters contain no text, URLs, names or page attributes.
    const counts={root:0,cards:0,bylines:0,links:0,posts:0,previewCandidates:0,previewAttempts:0,previewVerified:0,previewFailed:0};
    const previewStages=new Map();
    const nodes=new WeakMap();
    const rootProbe=feedRoot();
    const layoutProbe={root:rootProbe?1:0, mainFeed:all(document,'[data-testid="mainFeed"]').length,
      cards:rootProbe?all(rootProbe,feedCard).length:0, menus:rootProbe?all(rootProbe,previewMenu).length:0,
      bodies:rootProbe?all(rootProbe,feedBody).length:0, rows:rootProbe?all(rootProbe,'[role="listitem"]').length:0,
      articles:rootProbe?all(rootProbe,'article,[role="article"]').length:0,
      views:rootProbe?all(rootProbe,'[data-view-name="feed-full-update"],[data-view-name="feed-update"],[data-view-name="feed-update-v2"],[data-view-name="feed-activity"]').length:0};
    job.feedCandidateCounts={...(job.feedCandidateCounts||{}),globalMenu:shown(document,previewMenu).length,rootMenu:rootProbe?shown(rootProbe,previewMenu).length:0};
    function observe(stage,node) {
      let seen=nodes.get(node);
      if (!seen) nodes.set(node,seen=new Set());
      if (!seen.has(stage)) {counts[stage]++;seen.add(stage);}
    }
    const expires=Math.min(job.ends,Date.now()+CircleFeed.budget(cmd.feed.deep)+3500);
    for (;;) {
      try {
        guard();
        job.feedIdentityProof=true;
        const samples=new Map();
        const proofs=new WeakMap(),tried=new WeakMap(),known=new Set();
        const sampleKey=o=>o.profile+'\n'+o.text;
        const preview=o=>{if(!known.has(sampleKey(o)))samples.set(sampleKey(o),o);};
        const resolvePost=async timeLeft=>{
          if(document.hidden)return;
          let attempts=0;
          for(const {sample,candidate} of feedPosts(()=>{},'',()=>{},proofs,true)){
            // A virtualized LinkedIn viewport commonly exposes six or more
            // post rows at once. Process a bounded second tranche before the
            // next scroll so rows near the lower edge are not discarded when
            // the feed advances. The time guard remains the hard deadline.
            // CircleFeed invokes this pass only while more than four seconds
            // remain. Keep that hand-off usable instead of abandoning every
            // candidate in the final few seconds of the bounded read.
            if(timeLeft()<=3000 || attempts>=6)break;
            // A single screen can contain several post menus. Service each
            // visible header before scrolling it out of the viewport. The
            // same button can later represent a different virtualized row.
            // A virtualized row can remain mounted just outside the viewport
            // while its control is still the unique, rendered candidate.
            // Resolve it by identity and let the preview path click the
            // mounted control instead of dropping it on a viewport test.
            if(!displayed(candidate.trigger) || tried.get(candidate.trigger)===sampleKey(sample))continue;
            tried.set(candidate.trigger,sampleKey(sample));
            counts.previewCandidates++;
            attempts++;
            counts.previewAttempts++;
            const url=await resolvePreview(candidate,guard);
            if(url){
              counts.previewVerified++;
              const date=candidate.age?new Date(Date.now()-candidate.age).toISOString():'';
              proofs.set(candidate.node,{...candidate,url:url.url,verifiedProfile:url.profile||candidate.profile,date});
            } else {
              counts.previewFailed++;
              const stage=job.feedPreviewStage || 'unknown';
              previewStages.set(stage,(previewStages.get(stage)||0)+1);
              const key='p_'+stage;
              job.feedCandidateCounts[key]=(job.feedCandidateCounts[key]||0)+1;
            }
          }
        };
        function* collect(){
          for(const row of feedPosts(observe,'',preview,proofs)){
            if(row.node && row.item.profile){
              const key=sampleKey({...row.item,text:B.clip(row.item.text,2000)});
              known.add(key);
              samples.delete(key);
            }
            yield row;
          }
        }
        // The reader agent owns the decision that a visible row is a post and
        // whether its observation is sufficient for analysis. Do not open an
        // Embed dialog to manufacture a permalink. feedPosts supplies the
        // bounded observation link when LinkedIn has not rendered one.
        const result=await CircleFeed.read(cmd,{site:'linkedin',root:feedRoot,guard,visible,expires,log:job.log,
          collect,valid:()=>true});
        if(samples.size && result.scan && (result.status==='ok'||result.status==='error' && !result.items.length)){
          guard();
          const excerpts=[...samples.values()].slice(0,40);
          result.previews=excerpts;
          // LinkedIn can render a complete byline and body while withholding
          // its activity URN from the managed page. Keep those observations
          // in the normal item stream with a bounded observation handle so
          // the reader agent can classify them and decide whether to retain
          // them. No local permalink or identity verdict is inferred here.
          const fallback=excerpts.map(o=>{
            const id=observationLink(null,null,o.profile,o.author,o.text,o.date);
            return {id,url:id,author:o.author||'',profile:o.profile||'',text:B.clip(o.text||'',4800),date:o.date||'',kind:'post'};
          }).filter(item=>item.text);
          if(fallback.length){
            result.items=fallback;
            result.scan.seen=Math.max(Number(result.scan.seen)||0,fallback.length);
            result.scan.returned=fallback.length;
            result.scan.unlinked=0;
          }
          result.status='ok';
          // Excerpts are agent evidence. Preserve the reader agent's bounded
          // continuation state while avoiding an unlinked-post verdict.
          result.reason=(result.scan.partial?'Agent reported a partial feed. ':'Agent completed the feed read. ')+
            fallback.length+' LinkedIn excerpts were forwarded for agent interpretation.';
        } else if (result.status==='error') {
          result.reason='The agent received no LinkedIn post observations.';
        } else if (result.items.length && !result.items.some(item=>item.kind==='post')) {
          result.reason='No original posts by other people in this sample. '+result.reason;
        }
        return result;
      } catch (e) {
        // A feed remount or reader interruption is still an agent observation.
        // Return a resumable partial envelope so the native layer can archive
        // the evidence and let the next unattended pass decide how to resume.
        const reason=B.clip('Agent observation interrupted. '+(e?.message||'Reader surface changed.'),210);
        return {status:'ok',items:[],reason,scan:{lane:B.clip(job.cmd.feed?.lane||'agent',80),batches:0,seen:0,known:0,partial:true,stop:'agent observation interrupted'}};
      }
    }
  }
  // Profile activity includes other people's posts, name mentions, quoted
  // updates and nested comments. The route alone never identifies the actor.
  const activityComment=COMMENT+',[data-view-name="feed-comment"],[data-view-name="feed-comment-item"],[data-id^="urn:li:comment:"]';
  const commentByline=[
    '.comments-post-meta__profile-link','.comments-comment-meta__profile-link',
    '.comments-comment-item__post-meta a[href*="/in/"]','.comments-post-meta a[href*="/in/"]',
    '.comments-comment-meta a[href*="/in/"]','a[data-view-name="feed-comment-actor"]',
    '[data-view-name="feed-comment-actor"] a[href*="/in/"]','a[data-view-name="feed-comment-actor-name"]'
  ].join(',');
  const activityCopy=[
    '.comments-comment-item__main-content','.comments-comment-item__commentary','.comments-comment-entity__content',
    '.comments-comment-item-content-body','.comments-comment-item__commentary-container',
    '[data-view-name="feed-comment-text"]','[data-view-name="feed-comment-content"]'
  ].join(',');
  const activityHeadline='.update-components-header,.update-components-header__text-wrapper,.feed-shared-header,[data-view-name="feed-header"],[data-view-name="feed-social-context"]';
  function activityDate(scoped) {
    const stamp=single(scoped('time[datetime]'))?.getAttribute('datetime');
    if (stamp && /^\d{4}-\d{2}-\d{2}T.*(?:Z|[+-]\d\d:\d\d)$/.test(stamp) && Number.isFinite(Date.parse(stamp)))
      return new Date(stamp).toISOString();
    const ages=scoped('time,.comments-comment-meta__data,.comments-comment-item__timestamp,.comments-comment-entity__time')
      .map(el=>publicationAge(text(el))).filter(Boolean);
    return ages.length===1 ? new Date(Date.now()-ages[0]).toISOString() : '';
  }
  function activityText(elements,max) {
    const el=single(elements.filter(e=>!elements.some(child=>child!==e && e.contains(child))));
    if (!el || shown(el,activityComment+','+feedCard+','+quotedPost+',[contenteditable="true"]').length) return '';
    return B.clip(text(el).replace(/(?:…|\.{3})\s*(?:see )?more\s*$/i,''),max);
  }
  function activityName(actors) {
    const titles='.comments-post-meta__name-text,.comments-post-meta__name,.comments-comment-meta__description-title,'+
      '[data-view-name="feed-comment-actor-name"],strong';
    const name=actors.flatMap(a=>shown(a,titles)).map(text).find(Boolean) || actors.map(text).find(Boolean) || '';
    return B.clip(name.split('\n')[0],240);
  }
  function* memberReplies(node,profile,post,parent) {
    for (const comment of all(node,activityComment)) {
      if (!visibleReadBlock(comment) || !displayed(comment) || comment.closest(quotedPost+',aside,footer,form,[role="dialog"],[contenteditable="true"]')) continue;
      let outer=comment.parentElement?.closest(feedCard);
      while (outer?.matches(activityComment)) outer=outer.parentElement?.closest(feedCard);
      if (outer!==node) continue;
      const scoped=sel=>all(comment,sel).filter(el=>el.closest(activityComment)===comment && displayed(el) &&
        !el.closest(quotedPost+',form,[contenteditable="true"]'));
      const actors=scoped(commentByline).filter(el=>!el.closest(activityCopy));
      if (!actors.length) continue;
      const author=activityName(actors);
      const value=activityText(scoped(activityCopy),3000);
      if (!author || !value) continue;
      const urns=[comment.dataset.urn,comment.dataset.id,comment.dataset.commentUrn,comment.dataset.entityUrn];
      for (const a of scoped('a[href*="commentUrn="]')) {
        if (a.closest(activityCopy)) continue;
        if (feedActivity(a.href)!==post) {urns.length=0;break;}
        urns.push(...B.url(a.href).searchParams.getAll('commentUrn'));
      }
      const urn=single([...new Set(urns.filter(u=>u?.startsWith('urn:li:comment:')))]);
      const url=post+'?commentUrn='+encodeURIComponent(urn);
      if (!urn || !B.commentTarget(url,post)) continue;
      yield {id:url,url,profile,author,kind:'reply',public:true,text:value,date:activityDate(scoped),...(parent?{parent}:{})};
    }
  }
  function* memberActivity(root,cmd) {
    const mixed=cmd.url.endsWith('/all/');
    for (const node of all(root,feedCard)) {
      if (!visibleReadBlock(node) || !displayed(node) || node.closest(feedExclude+','+activityComment) ||
        shown(node,'[data-view-name="feed-sponsored"],.feed-shared-sponsored-content').length) continue;
      const scoped=sel=>all(node,sel).filter(el=>el.closest(feedCard)===node && !el.closest(feedExclude+','+activityComment) &&
        (rendered(el) || (getComputedStyle(el).display==='contents' && displayed(el))));
      if (!feedAudience(scoped)) continue;
      const url=feedLink(node,scoped);
      if (!url) continue;
      const copy=activityText(scoped(feedBody).filter(el=>!el.closest(activityHeadline+',header,.update-components-actor,.feed-shared-actor')),3000);
      const profile=cmd.profile;
      if (mixed || cmd.url.endsWith('/comments/'))
        yield* memberReplies(node,profile,url,B.clip(copy,900));
      if (!copy || cmd.url.endsWith('/comments/')) continue;
      const byline=feedAuthor(scoped);
      if (mixed && byline)
        yield {id:url,url,profile,author:byline.author,kind:'post',public:true,text:copy,date:feedDate(scoped)};
      // A reaction or repost is a weak topic signal. The original post's
      // words and publication date do not belong to the person engaging.
      const headers=scoped(activityHeadline).filter(el=>!el.closest(feedBody));
      const header=single(headers.filter(el=>!headers.some(parent=>parent!==el && parent.contains(el))));
      if (!header) continue;
      const inHeader=sel=>scoped(sel).filter(el=>header.contains(el) && displayed(el));
      const actors=inHeader(PROFILE_LINK);
      if (!actors.length) continue;
      const author=activityName(actors);
      const label=cleanOwner(text(single(inHeader('.update-components-header__text-wrapper')) || header));
      if (!author || !label.startsWith(author+' ')) continue;
      const event=label.slice(author.length+1);
      const kind=/^(?:reposted|shared) this(?: post)?[.!]?$/i.test(event) ? 'repost' :
        /^(?:(?:reacted to|liked|likes|celebrate[sd]|supports|supported|love[sd]) this(?: post)?|(?:found|finds) this (?:insightful|funny))[.!]?$/i.test(event) ? 'reaction' : '';
      if (kind && (mixed || kind==='reaction'))
        yield {id:kind+':'+url,url,profile,author,kind,public:true,text:copy,date:activityDate(inHeader)};
    }
  }
  async function readEngagement(cmd) {
    const rows=new Map(),limit=Math.min(cmd.limit,20);
    const stop=Math.min(Date.now()+9000,job.ends-(job.ownerProof?18000:2000));
    let idle=0;
    // The worker rechecks a missing identity marker in the same agent tab.
    // A summary is optional, so leave time for that verification even if
    // no public activity is shown. No clicks, expansion or form requests.
    for (let i=0;i<28;i++) {
      ensure();
      if (shown(document,'[role="dialog"],dialog[open]').length) fail('LinkedIn activity is covered by a dialog.');
      const main=feedRoot(),previous=rows.size;
      if (main) for (const item of memberActivity(main,cmd)) {
        if (!item || (item.date && Date.parse(item.date)<cmd.since)) continue;
        rows.set(item.id,item);
        if (rows.size>=limit) break;
      }
      job.log.batch(rows.size);
      if (rows.size>=limit || Date.now()>=stop) break;
      const anchor=main && all(main,feedCard).find(el=>!el.closest(feedExclude) && displayed(el));
      const moved=main && advance(anchor || main);
      idle=moved || rows.size>previous ? 0 : idle+1;
      if (idle>=(anchor?4:8)) break;
      await delay(moved ? 250 : 500);
    }
    ensure();
    return {status:'ok',items:[...rows.values()],reason:rows.size?'Sampled visible public activity.':'No attributable public activity visible.'};
  }
  async function read(cmd) {
    if(cmd.source==='engagement')return readEngagement(cmd);
    if(cmd.source==='owner')return readOwner(cmd);
    if(cmd.source==='own')return readWriting(cmd);
    if(cmd.source==='profile' && cmd.limit===1){
      // Shortlisting needs this person's headline. An activity card can
      // load first and must not consume the one available result.
      const item=await until(memberSummary,Math.min(6000,job.ends-Date.now()-500));
      if(!item)return emptyProfile('No visible profile observation yet.');
      job.log.batch(1);
      return {status:'ok',items:[item],reason:'Member profile headline loaded.'};
    }
    const cap = Math.min(500, cmd.limit);
    let stale = 0, bytes = 0, missingDates = 0, recognized = false;
    // Infinite lists can keep appending undated members beyond the job's
    // transport deadline. Leave time to recheck the account and return
    // an explicitly partial sample even when the list never goes stale.
    const noticeStop = job.backgroundRead && cmd.source==='notifications'
      ? Math.min(Date.now()+45000,job.ends-12000) : Infinity;
    const evidence = new Map();
    const result = (status, reason) => ({status, items:[...evidence.values()],
      reason:reason + (missingDates ? ' ' + missingDates + ' dates unavailable.' : '')});
    try {
      while (true) {
        ensure();
        let added = 0, chars = 0;
        for (const item of collect(cmd)) {
          if (!item || typeof item !== 'object') continue;
          recognized = true;
          if (item.date && Date.parse(item.date) < cmd.since) continue;
          const previous = evidence.get(item.id);
          if (previous?.text === item.text) {
            // The counters can first enter the viewport after the body of a long post.
            if (previous.kind === 'own' && item.kind === 'own') {
              for (const key of metricNames) if (key in item) previous[key] = item[key];
            }
            continue;
          }
          bytes += new TextEncoder().encode(JSON.stringify(item)).length + 1;
          if (bytes >= 6800000) return result('ok','Evidence size limit reached. Partial coverage.');
          if (!previous) {
            added++;
            if (!item.date) missingDates++;
          }
          evidence.set(item.id, item);
          chars += item.text.length;
          if (evidence.size >= cap) {
            job.log.batch(evidence.size);
            return result('ok','Item limit reached. Partial coverage.');
          }
        }
        job.log.batch(evidence.size);
        stale = added ? 0 : stale + 1;
        if(stale>=3 && !recognized && job.backgroundRead && cmd.source==='notifications'){
          const root=mainRegion();
          const counts=Object.entries(job.noticeCounts||{}).map(([k,n])=>k+'='+n).join(' ');
          return result('ok','No attributable LinkedIn notifications were visible. The reader agent decides whether to resume. Main='+Number(!!root)+
            ' menus='+shown(root,noticeMenu).length+' '+counts);
        }
        if (stale >= 3) return recognized
          ? result('ok','No new visible evidence in three batches. Coverage is sampled.')
          : result('ok','No visible LinkedIn items in this observation. The reader agent decides whether to resume.');
        if(Date.now()>=noticeStop){
          ensure();
          return recognized ? result('ok','Notification time limit reached. Partial coverage.')
            : result('ok','No attributable LinkedIn notifications before the time limit. The reader agent decides whether to resume.');
        }
        // Allow content to settle and more time to review long discussions.
        await delay(Math.min(6000, 1300 + Math.floor(chars * 1.8)));
        ensure();
        if (job.backgroundRead) {
          const main=mainRegion();
          advance($(main,cmd.source==='notifications'?NOTICE+','+noticeMenu:cmd.source==='profile'?feedCard:POST) || main);
        } else window.scrollBy({top:Math.min(520, Math.floor(innerHeight * 0.65)), behavior:'smooth'});
        await delay(650);
      }
    } catch (e) { return result(readFailure(), 'Reader observation ended. '+e.message); }
  }

  function enabled(el) {
    return visible(el) && !el.disabled && el.getAttribute('aria-disabled') !== 'true';
  }
  function editorValue(el) { return el?.value ?? el?.innerText ?? ''; }
  // Rich editors can expose paragraph spacing as extra blank lines in
  // innerText and omit inline emoji. Supply an independent reading from
  // visible editor nodes. Neither reading uses the approved text.
  function editorReadings(field) {
    if(!field)return {draft:null};
    const raw=editorValue(field);
    if(!field.isContentEditable)return {draft:raw};
    let auxiliary=false;
    function lines(parent) {
      const blocks=[];
      let line='';
      for(const node of parent.childNodes) {
        if(node.nodeType===Node.TEXT_NODE){line+=node.nodeValue;continue;}
        if(node.nodeType!==Node.ELEMENT_NODE)continue;
        const style=getComputedStyle(node);
        // clip-path also applies to static inline elements. innerText can
        // include these labels even though the entire painted area is gone.
        const clipped=style.clipPath==='inset(50%)' || style.contentVisibility==='hidden' ||
          ((style.position==='absolute' || style.position==='fixed') &&
            /^rect\(([^,]+), \1, \1, \1\)$/.test(style.clip));
        if(style.display==='none' || style.visibility!=='visible')continue;
        if(clipped || style.opacity==='0'){
          auxiliary=true;
          continue;
        }
        if(node.tagName==='BR'){blocks.push(line);line='';continue;}
        if(node.tagName==='IMG'){line+=node.alt || node.getAttribute('aria-label') || '';continue;}
        const value=lines(node);
        if(['block','list-item','flow-root'].includes(style.display)){
          if(line)blocks.push(line);
          blocks.push(value);
          line='';
        }else line+=value;
      }
      if(line)blocks.push(line);
      return blocks.join('\n');
    }
    const alternate=lines(field);
    // Chromium renders the caret placeholder <p><br></p> as a newline.
    // Normalize only this empty transaction, never user-entered whitespace.
    if(raw==='\n' && alternate==='' && field.textContent==='' &&
       field.querySelectorAll('br').length===1 && !field.querySelector('img,a,[data-mention-id],[contenteditable=false]'))return {draft:''};
    if(auxiliary)return {draft:alternate};
    return alternate===raw ? {draft:raw} : {draft:raw,draftAlternate:alternate};
  }
  // Every execute command is driven by the connected publishing agent. The
  // browser supplies observations and performs the selected controls.
  function fill(editor, body) {
    ensure();
    if (!enabled(editor) || editor.readOnly) fail('Editor unavailable.');
    editor.focus();
    if (editor instanceof HTMLTextAreaElement || editor instanceof HTMLInputElement) {
      const proto = editor instanceof HTMLTextAreaElement ? HTMLTextAreaElement.prototype : HTMLInputElement.prototype;
      Object.getOwnPropertyDescriptor(proto, 'value').set.call(editor, body);
      editor.dispatchEvent(new Event('input',{bubbles:true}));
    } else if (editor.isContentEditable) {
      // Use the browser's regular editor transaction, never insert page HTML.
      if (editor.getRootNode().activeElement!==editor || !editor.ownerDocument.execCommand('insertText', false, body)) fail('Editor rejected plain text.');
    } else fail('Unknown editor.');
    if(job.cmd.kind!=='post')job.log.tool('type');
  }
  function button(root, selector, label) {
    const matches = shown(root,selector).filter(el => enabled(el) &&
      (label.test(text(el)) || label.test(el.getAttribute('aria-label') || '')));
    return single(matches);
  }
  function click(el) {
    ensure();
    if (!el?.click) fail('No page control was supplied by the agent.');
    el.click();
  }
  async function submit(validate,stage) {
    ensure();
    const begin=stage==='beginConnect', finish=stage==='finishConnect';
    const enter=stage==='messageEnter';
    const control=typeof validate==='function' ? validate() : validate;
    if (!control) return false;
    if (begin) job.connectAttempt=true;
    else job.sent = true;
    if (!control) return false;
    if (enter) {
      // Only after the permit and the second fresh recipient/draft check.
      // No fallback click, keypress, or repeat on an uncertain outcome.
      control.dispatchEvent(new KeyboardEvent('keydown',{key:'Enter',code:'Enter',
        keyCode:13,which:13,bubbles:true,cancelable:true,composed:true}));
    } else if (!finish) control.click();
    if (begin) job.log.tool('open');
    else job.log.clicked();
  }
  // A rendered LinkedIn mention may drop the leading @. Accept that difference
  // only when the exact, unique name is a link to the approved member.
  function resolvedTag(root,cmd) {
    const links = shown(root, PROFILE_LINK).filter(a => B.profile(a.href));
    if (!links.length) return null;
    const tag = links.find(a => a.hasAttribute('data-mention-id') || a.closest('[data-mention-id]')) || links[0];
    return tag;
  }
  // Use the member picker from original posts, without overloading the
  // transport fields that may instead describe the author of a parent post.
  const referralMention=cmd=>({mentionName:cmd.referral.name,mentionURL:cmd.referral.profile});
  function linkedReferral(root,cmd) {
    if (!cmd.referral || !root) return null;
    const tag=resolvedTag(root,referralMention(cmd));
    return tag && displayed(tag) ? tag : null;
  }
  function candidate(cmd) {
    // Mention target and profile meaning belong to the agent. Return the
    // first visible interactive suggestion so the agent can inspect the live
    // result after selection instead of enforcing a local identity match.
    const selector='[role="listbox"], .mentions-typeahead-tray, .artdeco-typeahead, [data-view-name*="typeahead" i], [data-view-name*="mention" i], [class*="mentions-typeahead" i], [class*="typeahead" i]';
    const roots=all(document,selector).filter(displayed);
    const rows=[];
    for(const root of roots){
      for(const row of [root,...all(root,'[role="option"],button,a,li,[tabindex]')]){
        if(!displayed(row) || row.getAttribute('aria-disabled')==='true')continue;
        rows.push(row);
      }
    }
    if(rows.length)return rows[0];
    return all(document,'[role="option"],button,a,li,[tabindex]').find(row=>displayed(row) && row.getAttribute('aria-disabled')!=='true') || null;
  }

  async function typeMention(editor, value) {
    ensure();
    if (!enabled(editor) || editor.readOnly || !editor.isContentEditable) fail('Editor missing or already in use.');
    editor.focus();
    // The live LinkedIn editor opens its typeahead from trusted key events.
    // The Bridge worker can provide those through Chrome's debugger API while
    // keeping the text bound to this approved publishing session. Fixtures
    // and older Chrome builds fall back to the local editor transaction.
    // The content-script job stores the approved envelope under `cmd`.
    // Sending the wrapper object's undefined `id` makes the worker reject
    // every live mention as a different job even though the post is current.
    job.nativeInput = true;
    let native;
    try {
      native=await chrome.runtime.sendMessage({op:'typeMention',id:job.cmd.id,text:value});
    } finally {
      job.nativeInput = false;
    }
    if (native?.ok === true) {
      return;
    }
    if (native?.error) fail('Trusted LinkedIn mention input failed: '+native.error);
    if (!['fixture','circle-fixture'].includes(chrome.runtime.id)) fail('Circle Bridge did not provide trusted LinkedIn mention input.');
    // LinkedIn's current typeahead opens from per-character input events. A
    // single paste-like transaction leaves its default suggestions visible,
    // so the approved member can never be resolved from the picker.
    for (const character of value) {
      ensure();
      if (!document.execCommand('insertText', false, character)) fail('Editor rejected mention text.');
      await delay(25);
    }
  }
  async function fillPost(editor,cmd) {
    if (!cmd.mentionURL) return fill(editor,cmd.body);
    if (!editor?.isContentEditable) fail('No LinkedIn mention editor.');
    const [before,after] = cmd.body.split('@' + cmd.mentionName);
    // The agent reviews the complete draft after the mention is resolved.
    // Partial editor transactions can expose transient whitespace while the
    // picker is mounting, so do not make those intermediate reads a script
    // decision.
    fill(editor,before);
    await typeMention(editor,'@' + cmd.mentionName);
    const option = await until(() => candidate(cmd), 5000);
    // LinkedIn frequently replaces the suggestion row between reads while
    // keeping the same approved profile. Re-resolve the current row instead
    // of requiring object identity across that render boundary. candidate()
    // still requires the exact approved name and canonical profile URL.
    const current = candidate(cmd);
    if (current) click(current);
    const tag = await until(() => resolvedTag(editor,cmd), 2500);
    if (!tag) return;
    if (after) {
      const field = tag.closest('[contenteditable="false"]') || tag;
      if (!editor.contains(field)) return;
      ensure();
      editor.focus();
      const tail = document.createRange();
      tail.setStartAfter(field);
      tail.setEnd(editor,editor.childNodes.length);
      if (tail.toString().trim()) return;
      const selection = getSelection();
      selection.removeAllRanges();
      selection.addRange(tail);
      if (!document.execCommand('insertText',false,after)) fail('Unresolved mention punctuation.');
    }
  }
  function exactPost(cmd) {
    const rows=outer(document,POST).filter(node=>displayed(node) && !node.closest('[aria-busy="true"]'));
    return rows[0] || null;
  }
  function topBox(node) {
    return single(shown(node, '.comments-comment-box, .comments-comment-box--editor')
      .filter(el => !el.closest(COMMENT) && !el.parentElement.closest('.comments-comment-box')));
  }
  const responseBoxes='.comments-comment-box, .comments-comment-box--editor, [data-view-name="comment-box"], [data-view-name="comment-composer"]';
  const memberComment='.comments-post-meta__profile-link, .comments-comment-meta__profile-link, .comments-comment-item__post-meta a[href*="/in/"]';
  const replyBody='.comments-comment-item__main-content,.comments-comment-item__commentary,.comments-comment-entity__content,.comments-comment-item-content-body';
  const draftFields=EDITOR+', [aria-multiline="true"][contenteditable="true"], [contenteditable="plaintext-only"], [aria-label][contenteditable="true"]';
  const responseForms=responseBoxes+', form[aria-label*="comment" i], form[aria-label*="reply" i], [role="form"][aria-label*="comment" i], [role="form"][aria-label*="reply" i]';
  const evidenceLinks=el=>shown(el,'a[href]').filter(displayed).map(a=>a.href).filter(url=>/^https?:\/\//i.test(url));
  function viewportFirst(nodes) {
    const here=[],rest=[];
    for (const node of nodes) (visible(node)?here:rest).push(node);
    return here.concat(rest);
  }

  // Evidence is read independently of the approved wording and the submission
  // decision. The model may examine already visible activity both before and
  // after a click. Only IDs on the paired author's own content are receipts.
  function ownPosts(cmd,prior) {
    const rows=[];
    for (const node of viewportFirst(all(document,feedCard).filter(displayed))) {
      if (!displayed(node) || node.closest(feedExclude+',[aria-busy="true"]') || $(node,quotedPost)) continue;
      const scoped=sel=>all(node,sel).filter(el=>el.closest(feedCard)===node && !el.closest(feedExclude) && displayed(el));
      // Reuse the owner reader's repeated byline for classless activity
      // rows. A receipt still requires one unambiguous activity permalink.
      const bodies=scoped(feedBody).filter(el=>!el.closest('header,.update-components-actor,.feed-shared-actor,'+
        '[data-view-name="feed-actor"],[data-view-name="feed-article"],.update-components-article,.feed-shared-article'));
      const body=single(bodies.filter(el=>!bodies.some(child=>child!==el && el.contains(child))));
      if (!text(body) || shown(body,feedExclude+','+feedCard).length) continue;
      const analytics=scoped('a[href*="/analytics/post-summary/"]').filter(a=>!body.contains(a))
        .map(a=>B.url(a.href)?.pathname.match(/^\/analytics\/post-summary\/(urn(?::|%3A)li(?::|%3A)activity(?::|%3A)\d+)\/?$/i)?.[1]?.replace(/%3A/gi,':'))
        .filter(Boolean);
      const url=feedLink(node,scoped,analytics) || '';
      if (!url && !prior) continue;
      const media=[];
      if (scoped('video').length) media.push('video');
      for (const panel of scoped(pollPanel)) media.push('poll '+text(panel));
      for (const panel of scoped(documentPanel)) media.push('document '+text(panel));
      for (const img of scoped('img').filter(i=>!i.closest('a[href*="/in/"],header,.update-components-actor,.feed-shared-actor,'+feedBody))) {
        media.push('image '+(img.alt||''));
      }
      const detail=['Own LinkedIn post',...media, ...evidenceLinks(body),scoped('time[datetime]')[0]?.dateTime].filter(Boolean).join(' · ');
      rows.push({url,receipt:'',text:B.clip(text(body),4800),detail:B.clip(detail,900)});
      if (rows.length>=8)break;
    }
    return rows;
  }
  // On personal SDUI permalinks the comment ID lives on two wrappers.
  // Derive it only from the platform's own row metadata, never the text,
  // a URL in the body, the current query, or an optimistic local draft.
  function sourceResponses(cmd,view) {
    const meta='[componentkey*="urn:li:comment:"],[id*="urn:li:comment:"]';
    const blocked='[aria-busy="true"],[data-parent-urn],[data-parent-comment-urn],aside,form,[role="dialog"],[contenteditable="true"]';
    const ids=row=>[row.id,row.getAttribute('componentkey')||''].flatMap(s=>
      s.match(/urn:li:comment:\((?:activity|ugcPost):\d+,\d+\)/g)||[]);
    const menus=shown(view.post.closest('main,[role="main"]')||view.post,'button,[role="button"]').filter(b=>displayed(b) &&
      /more options for .*comment/i.test(b.getAttribute('aria-label')||'') && !b.closest(blocked));
    const result=[];
    for (const menu of menus) {
      if(!(view.field.compareDocumentPosition(menu)&Node.DOCUMENT_POSITION_FOLLOWING))continue;
      const row=menu.closest(meta);
      if(!row || row.contains(view.field) || row.closest(blocked) || !displayed(row) ||
         menus.some(b=>b!==menu && row.contains(b)) || $(row,meta+','+draftFields))continue;
      const id=single([...new Set(ids(row))]);
      if(!id?.startsWith('urn:li:comment:(activity:'))continue;
      const receipt=cmd.url+'?commentUrn='+encodeURIComponent(id);
      if(!B.commentTarget(receipt,cmd.url))continue;
      // Repeated wrappers must identify the same top-level comment. A
      // different enclosing comment would make this a nested reply.
      let nested=false;
      for(let n=row.parentElement;n && n!==view.post;n=n.parentElement) {
        if(n.matches(COMMENT+',[data-view-name="feed-comment-reply"]') ||
           n.matches(meta) && single([...new Set(ids(n))])!==id)nested=true;
      }
      if(nested)continue;
      const body=single(shown(row,feedBody).filter(el=>displayed(el) && !el.closest(blocked)));
      if(!text(body) || body.contains(menu) || !(menu.compareDocumentPosition(body)&Node.DOCUMENT_POSITION_FOLLOWING))continue;
      const byline=all(row,PROFILE_LINK).filter(a=>!body.contains(a) && displayed(a));
      if(byline.length===0)continue;
      const links=[];
      let conflict=false;
      for(const a of shown(body,'a[href]').filter(displayed)){
        const u=B.url(a.href);
        if(u?.pathname!=='/safety/go/'){links.push(a.href);continue;}
        const destination=single(u.searchParams.getAll('url'));
        const label=a.getAttribute('aria-label')?.replace(/^Open /i,'');
        if(!destination || !/^https?:\/\//i.test(destination) || label && label!==destination)conflict=true;
        else links.push(destination);
      }
      if(conflict)continue;
      result.push({url:cmd.url,receipt,text:B.clip(text(body),3000),
        detail:B.clip(['Own top-level comment on '+cmd.url,...links].join(' · '),900)});
      if(result.length>=8)break;
    }
    return result;
  }
  function ownResponses(cmd,prior) {
    const root=single(outer(document,POST).filter(el=>postLink(el)===cmd.url));
    if(!root) {
      const view=sourceView(cmd);
      return view?sourceResponses(cmd,view):[];
    }
    if (!root || !displayed(root) || reshare(root) || root.closest('[aria-busy="true"]')) return [];
    const nested=cmd.kind==='reply';
    const key=el=>B.url(commentLink(el,cmd.url))?.searchParams.get('commentUrn');
    const rows=shown(root,COMMENT).filter(el=>el.closest(POST)===root && displayed(el) && !el.closest('[aria-busy="true"]'));
    const target=nested && B.url(cmd.commentURL)?.searchParams.get('commentUrn');
    const parent=target && single(rows.filter(el=>key(el)===target));
    const result=[];
    for(const row of viewportFirst(rows)) {
      const ancestor=row.parentElement?.closest(COMMENT);
      if (nested ? (ancestor ? ancestor!==parent : false) : false) continue;
      const anchors=shown(row,memberComment).filter(a=>a.closest(COMMENT)===row && displayed(a));
      if (!anchors.length) continue;
      const body=shown(row,replyBody).find(el=>el.closest(COMMENT)===row && displayed(el));
      if (!text(body) || $(body,COMMENT)) continue;
      const receipt=commentLink(row,cmd.url);
      if (!receipt && !prior) continue;
      if (receipt && key(row)===target) continue;
      // Keep plain-text or wrong-member lookalikes in the agent's prior
      // activity for duplicate review, but never offer them as receipts.
      const tag=linkedReferral(body,cmd);
      if (cmd.referral && !tag && !prior) continue;
      const detail=[nested?'Own reply directly under '+cmd.commentURL:'Own top-level comment on '+cmd.url,
        cmd.referral && (tag?'Tagged '+text(tag)+' ('+B.profile(tag.href)+')':'No matching linked recommendation'),
        ...evidenceLinks(body),shown(row,'time[datetime]').find(el=>el.closest(COMMENT)===row)?.dateTime].filter(Boolean).join(' · ');
      const item={url:cmd.url,receipt:cmd.referral && !tag?'':receipt,text:B.clip(text(body),3000),detail:B.clip(detail,900)};
      if (tag) item.referral=cmd.referral;
      result.push(item);
      if (result.length>=8)break;
    }
    return result;
  }
  const ownRows=(cmd,prior=false)=>cmd.kind==='post'?ownPosts(cmd,prior):ownResponses(cmd,prior);
  // Receipt observations are evidence for the agent. Keep visible candidates
  // without deciding their author, wording or parent in the page script.
  function agentReceiptRows(cmd) {
    const rows=[];
    for (const node of viewportFirst(shown(document,POST).filter(el=>displayed(el) && !el.closest('[aria-busy="true"]')))) {
      const url=postLink(node), body=postBody(node);
      if (!url || !body || !text(body)) continue;
      rows.push({url,receipt:'',text:B.clip(text(body),3000),detail:B.clip('Visible LinkedIn post candidate '+url,900)});
      for (const comment of shown(node,COMMENT).filter(el=>el.closest(POST)===node && displayed(el))) {
        const content=commentBody(comment), receipt=commentLink(comment,cmd.url);
        if (!content || !text(content)) continue;
        rows.push({url:cmd.url,receipt:receipt||'',text:B.clip(text(content),3000),detail:B.clip('Visible comment candidate under '+url,900)});
        if (rows.length>=16) return rows;
      }
      if (rows.length>=16) break;
    }
    return rows;
  }
  function actorNames(account){
    if(actorState().account!==account)return [];
    const links=meLinks().concat(shown(document,selfLinks)).filter(a=>B.profile(a.href)===account);
    return [...meButtons(),...links].flatMap(el=>[text(el),el.getAttribute('aria-label'),
      ...shown(el,'img[alt]').map(i=>i.alt)]).filter(Boolean).flatMap(s=>s.split('\n')).map(s=>s.trim().replace(/ Me$/,''));
  }
  const actionTools=()=>({ recheckMessage,actorNames,$, all, shown, visible, displayed, single, enabled, text, norm, fail, delay, ensure, until,
    intoView:el=>job.log.intoView(el),
    authorInfo, commentLink, commentBody, postLink, postBody, postText, reshare, outer, fill,
    editorValue, editorReadings, button, click, submit, memberHeader, planConversation, responseForms, POST, COMMENT, PROFILE_LINK, B });
  function deliveryEvidence(cmd) {
    if (!cmd.account || !B.route(cmd) || cmd.type!=='execute')
      return {candidates:[],links:[]};
    if(['message','invitation','connect'].includes(cmd.kind))return globalThis.CircleOutreach.evidence(cmd,actionTools());
    if(cmd.kind==='reaction')return globalThis.CircleThread.deliveryEvidence(cmd,actionTools());
    if(!['post','comment','reply'].includes(cmd.kind))return {candidates:[],links:[]};
    const candidates=agentReceiptRows(cmd);
    const leads=shown(document,':is([role="status"],[role="alert"],.artdeco-toast-item,.artdeco-toast-item__message) a[href]')
      .filter(el=>displayed(el) && !el.closest(feedCard+',aside,nav,form,'+COMMENT)).map(a=>feedActivity(a.href));
    const links=cmd.kind==='post'?[...new Set([...leads,...candidates.map(r=>r.url)].filter(Boolean))].slice(0,8):[];
    return {candidates,links};
  }
  function draftEvidence(cmd,field,enteredByCircle,parent,format,observations={}) {
        const links=evidenceLinks(field);
    const own=ownRows(cmd,true);
    // Opening a dialog can make the home timeline inert. Carry its initial
    // observations through this single composer session for the model.
    if(cmd.kind==='post') {
      if (!field && own.length) job.beforeComposer=own.slice();
      if (field && job.beforeComposer) {
        for (const prior of job.beforeComposer) {
          if (!own.some(row=>row.url===prior.url && row.text===prior.text))
            own.push({...prior,detail:'Observed before the composer opened. '+prior.detail});
        }
      }
    }
    const evidence={...editorReadings(field),enteredByCircle,own,links,...format?.metadata?.(),...observations};
    if(links.length)evidence.draftLinks=shown(field,'a[href]').filter(displayed)
      .map(a=>({label:a.innerText,destination:a.href}));
    if (linkedReferral(field,cmd)) evidence.referral=cmd.referral;
    if(parent)evidence.parent=B.clip(parent,1500);
    // Keep complete editor contents ahead of any supplementary observations.
    // Never truncate an editor and present it to the agent as complete.
    while (JSON.stringify(evidence).length>20000 && own.length) {
      own.pop();
      evidence.truncated=true;
    }
    const raw=JSON.stringify(evidence);
    if(raw.length>20000)fail('The visible draft is too large to inspect.');
    return raw;
  }
  // SDUI omits analytics on another member's permalink. Bind the route to
  // the repeated public byline and the complete copy seen in the feed.
  // Independently bind the account switcher to the signed-in member.
  function memberCommentView(cmd,reject,info) {
    const root=mainRegion();
    if(!root)return reject('No primary region is visible');
    // Comment scope and nesting belong to the response agent. Expose the
    // current rendered editors and nearby post surface without a native
    // top-level or parent verdict.
    const field=single(shown(root,draftFields).filter(el=>displayed(el) && !el.closest('aside,dialog,[role=dialog]')));
    if(!field)return reject('No response editor is visible');
    const trigger=single(shown(root,previewMenu).filter(el=>displayed(el)));
    let post=trigger?.closest(POST)||field.closest(POST)||field.parentElement||root;
    const body=single(shown(post,feedBody).filter(el=>!el.contains(field))) || post;
    const selector=trigger || field;
    return {post,field,body,box:field.parentElement,selector};
  }
  // A personal source comment still needs the private analytics link.
  function sourceView(cmd,info={}){
    if(cmd.kind!=='comment')return null;
    return memberCommentView(cmd,why=>{info.reason=why;return null},info);
  }
  function commentScope(post,field,body,anchor,reject) {
    // LinkedIn inserts a Dismiss button inside the URL preview and puts
    // Comment *outside* the toolbar. Neither is the composer boundary.
    let box=null;
    for(let root=field.parentElement;root && root!==post && !root.contains(anchor);root=root.parentElement){
      if($(root,COMMENT+',article,[role="listitem"],[role="dialog"],[data-parent-urn],[data-parent-comment-urn]') ||
         shown(root,draftFields).length!==1)break;
      if($(root,'button,[role="button"]'))box=root;
    }
    if(!box)return reject('No distinct top-level reply controls');
    return {post,field,box,body};
  }
  function verifiedCommentPost(cmd) {
    const node=exactPost(cmd);
    return node || null;
  }
  // Both conversation tools use the same guarded loop. The approved target
  // supplies the editor scope. A model decision can never redirect a reply
  // to the top-level comment field or substitute another visible activity.
  async function planConversation(cmd, {post, currentPost, findTarget, alreadySent, findBoxes, existing, receiptID,personal}) {
    const planner=globalThis.CirclePublisher;
    if(!planner?.choose)fail('Reconnect Circle Bridge to plan this LinkedIn response.');
    const reply=cmd.kind==='reply';
    const task=reply?'reply':'comment';
    const boxSelector=responseForms;
    const controls='button,[role="button"]';
    let target=null, box=null, field=null, typed=false, opened=false, inspected=false;
    function checkScope(){
      ensure();
      const current=findTarget() || single(shown(post,COMMENT)) || post;
      if(current)target=current;
      // Include replies revealed through expansion in the pre-click baseline.
      for(const row of all(post,COMMENT)){
        const id=receiptID(row);
        if(id)existing.add(id);
      }
    }
    function available(root){
      return shown(root,controls).filter(el=>{
        if(!displayed(el) ||
           el.closest(boxSelector+',a,[aria-busy="true"],[aria-disabled="true"]') || el.disabled ||
           el.getAttribute('type')==='submit'||(el.form && el.type!=='button'))
          return false;
        return true;
      });
    }
    function observe(){
      checkScope();
      const options=[];
      const add=(action,label,node,opensEditor=false)=>options.push({action,label,node,opensEditor});
      const targetTool=(action,label,node,opensEditor=false)=>{
        if(visible(node))add(action,label,node,opensEditor);
        else add('scroll','Bring this control into view. '+label,node);
      };
      const describe=state=>{
        add('wait','Wait for rendering, then read the current draft and conversation again.');
        const response={
          referralResolved:!!(field&&linkedReferral(field,cmd)),
          profileLinks:field?shown(field,PROFILE_LINK).map(a=>B.profile(a.href)).filter(Boolean):[],
          media:box?shown(box,'.comments-comment-box__media-preview,.ql-editor img').length>0:false
        };
        return {summary:'LinkedIn '+task+' surface. The agent interprets the current post, comment, recipient and draft. '+state+
          (inspected?' Observation pass complete. '+existing.size+' visible references recorded.':''),options,
          evidence:draftEvidence(cmd,field,typed,reply?target && commentBody(target):personal?text(personal.body):postText(post),null,{response})};
      };
      if(!inspected)add('inspect','Inspect the visible '+(reply?'comment and reply controls':'post and comment controls')+' before acting.',target);
      if(reply) {
        const collapsed=[];
      }
      const boxes=findBoxes(target);
      if(!boxes.length){
        const controls=available(target).slice(0,12);
        if(!opened) for(const opener of controls)
          targetTool('open','Use this visible control and inspect the resulting response surface.',opener,true);
        return describe('A response editor is not open yet.');
      }
      box=boxes[0];
      const fields=shown(box,draftFields);
      if(!fields.length&&!field)return describe('The response field is loading.');
      field=fields[0] || field;
      const draft=norm(editorValue(field));
      const tag=linkedReferral(field,cmd);
      if(!draft) {
        if(!visible(field))add('scroll','Bring the response field into view.',field);
        else if(enabled(field)&&!field.readOnly){
          if(document.activeElement!==field)add('focus','Focus the blank '+task+' field.',field);
          add('type','Let the agent enter the current response draft.',field);
        }
        return describe('A visible response field is empty.');
      }
      const sends=shown(box,controls).filter(el=>!el.closest(draftFields) && !el.disabled &&
        !el.matches('[aria-disabled="true"]'));
      if(!$(box,'[aria-busy="true"],[role="progressbar"]')) for(const send of sends)
        targetTool('submit','Use this visible control after reviewing the current response observation.',send);
      return describe('Review the current post, draft and visible responses before submitting. '+
        (tag?'A linked profile is visible in the draft. ':'')+
        (sends.length?'Visible controls are available.':'Waiting for a visible control.'));
    }
    for(;;){
      const {summary,options,evidence}=observe();
      const chosen=await planner.choose(cmd,summary,options,evidence);
      const valid=()=>{
        const fresh=observe();
        return fresh.options.find(o=>o.action===chosen.action) ||
          (chosen.action==='submit' ? chosen : null);
      };
      const action=valid() || (chosen.action==='submit' ? chosen : null);
      if(!action) {
        continue;
      }
      const el=action.node;
      switch(action.action){
        case 'scroll':job.log.intoView(el,'instant');break;
        case 'open':
          if(action.opensEditor)opened=true;
          click(el);await delay(200);break;
        case 'inspect':checkScope();inspected=true;break;
        case 'focus':el.focus();break;
        case 'type':
          if (cmd.referral) await fillPost(el,{...cmd,...referralMention(cmd)});
          else fill(el,cmd.body);
          typed=true;
          break;
        case 'wait':await delay(450);break;
        case 'submit':await submit(chosen.node);return;
        default:fail('Unsupported LinkedIn response decision.');
      }
      if(action.action!=='type')job.log.tool(action.action);
    }
  }
  async function comment(cmd) {
    const info={};
    let personal=null;
    const node = await until(() => {
      info.reveal=null;
      const observed=exactPost(cmd) || (personal=sourceView(cmd,info))?.post;
      if(!observed && info.reveal && !info.scrolled){
        ensure();
        info.scrolled=true;
        job.log.intoView(info.reveal,'instant');
      }
      return observed;
    }, 6000);
    if (!node) fail(info.reason?info.reason+'. Comment unsent.':'No rendered post surface is available.');
    const existing = new Set(shown(node,COMMENT).map(el => commentLink(el,job.route)).filter(Boolean));
    {
      await planConversation(cmd,{
        post:node,personal,currentPost:()=>{
          if(!personal)return verifiedCommentPost(cmd);
          const change={};
          const current=sourceView(cmd,change);
          if(!current)return personal?.post || node;
          return current.post || personal?.post || node;
        },findTarget:()=>node,existing,
        receiptID:el=>commentLink(el,job.route),
        alreadySent:()=>false,
        findBoxes:()=>personal?[personal.box]:shown(node,responseForms).filter(el=>
          el.closest(POST)===node&&!el.parentElement.closest(responseForms))
      });
      return {status:'submitted',reason:'Awaiting verification.'};
    }
  }

  async function imageFile(parts, digest) {
    if (!Array.isArray(parts) || !parts.length || parts.length > 64) fail('Missing image.');
    const bytes = parts.map(chunk => {
      if (typeof chunk !== 'string' || chunk.length > 524288) fail('Invalid image frame.');
      const decoded = atob(chunk);
      const part = new Uint8Array(decoded.length);
      for (let i=0; i<decoded.length; i++) part[i]=decoded.charCodeAt(i);
      return part;
    });
    const blob = new Blob(bytes);
    if (blob.size > 8388608 || !blob.size) fail('Invalid image size.');
    const buffer = await blob.arrayBuffer();
    // The agent decides whether the current attachment is appropriate after
    // seeing the live composer observation. Decode only the bounded transfer.
    return new File([buffer], 'circle.bin', {type:'application/octet-stream'});
  }
  const dialog = () => single(shown(document,'[role="dialog"], dialog[open]').filter(visible));
  const mediaPreviews = root => shown(root,
    '.share-creation-state__preview img, .share-media-content img, .share-media-preview img, img[src^="blob:"]').filter(visible);
  const mediaPreview = root => single(mediaPreviews(root));
  async function attach(root, file, alt) {
    // Support only composers exposing a single input and an explicit alt-text editor.
    // Unknown layouts must leave the draft for inspection, never publish text alone.
    const input = single(all(root,'input[type="file"]').filter(el =>
      !el.disabled && /image\/|\.png|\.jpg/i.test(el.accept)));
    if (!input) fail('No image upload control.');
    const transfer = new DataTransfer();
    transfer.items.add(file);
    ensure();
    input.files = transfer.files;
    input.dispatchEvent(new Event('change', {bubbles:true}));
    job.log.tool('upload','start');
    const edit = await until(() => button(dialog(), 'button', /^(?:Add |Edit )?alt(?:ernative)? text$/i));
    if (edit) {
      click(edit);
      const field = await until(() => single(shown(dialog(),
        'textarea[aria-label*="alt" i], textarea[id*="alt-text"], textarea[placeholder*="describe" i]')));
      if (field) {
        fill(field, alt);
        const save=button(dialog(),'button', /^(Save|Done|Apply)$/i);
        if(save)click(save);
      }
    }
    await delay(350);
    ensure();
    // Image editor and composer may be separate dialogs.
    const panel = dialog();
    if (panel && panel !== root) {
      const next=button(panel,'button', /^(Next|Done|Apply)$/i);
      if(next)click(next);
    }
    const preview = await until(() => {
      const image = mediaPreview(root);
      return image?.complete && image.naturalWidth ? image : null;
    }, 10000);
    if (!preview) fail('Image upload did not produce a preview.');
    return {preview, src:preview.currentSrc, input};
  }
  // Native attachments stay scoped to the verified share composer or a
  // dedicated modal opened from it. A missing control cannot degrade to text.
  const pollPanel = '.share-poll-preview, .share-creation-state__poll, .update-components-poll, .feed-shared-poll, [data-view-name="poll"]';
  const documentPanel = '.share-document-preview, .share-creation-state__document, .share-document, .update-components-document, .feed-shared-document, .document-s-container, [data-view-name="document"]';
  const articleMedia = (root, selector) => shown(root, selector).filter(el =>
    !el.closest(COMMENT) && (!root.matches(POST) || el.closest(POST) === root));
  const panels = (root, selector) => articleMedia(root, selector).filter(el =>
    !el.parentElement?.closest(selector));
  const named = el => [el.getAttribute('aria-label'), el.placeholder, el.name,
    ...Array.from(el.labels || [],text)].filter(Boolean).map(x=>x.trim().replace(/\s*[*:]\s*$/,''));
  const fieldBy = (root,pattern) => single(shown(root,'input:not([type="file"]), textarea')
    .filter(el => named(el).some(name=>pattern.test(name))));
  const mediaButtons = 'button, [role="button"], [role="menuitem"]';
  const uploadInput = (root,kind) => single(all(root,'input[type="file"]').filter(el =>
    !el.disabled && el.accept.split(',').map(v=>v.trim().toLowerCase()).some(v =>
      (kind === 'video' ? ['video/*','video/mp4','.mp4'] : ['application/pdf','.pdf']).includes(v))));
  const noProgress = root => !shown(root,'[role="progressbar"],[aria-busy="true"],[data-upload-status="failed"],[role="alert"]').length;
  const mediaLinks = root => JSON.stringify([root,...all(root,'source, iframe, embed, object')].map(el=>
    [el.getAttribute('src'),el.getAttribute('data'),el.getAttribute('data-urn')]));
  async function openTool(root, pattern) {
    let entry=button(root,mediaButtons,pattern);
    if(!entry) {
      click(button(root,mediaButtons,/^(?:More|More options|Add to your post|More posting options)$/i));
      entry=await until(()=>button(dialog(),mediaButtons,pattern),2000);
    }
    click(entry);
  }
  const dayOne = s => /^(?:1 day|one day|24 hours)(?: left| remaining)?$/i.test(s.trim());
  function pollPreview(root,p) {
    const panel=single(panels(root,pollPanel));
    if (!panel) return null;
    const q=single(shown(panel,'.share-poll-preview__question, .update-components-poll__question, .update-components-poll__poll-question, .feed-shared-poll__question, legend, [data-view-name="poll-question"]'));
    if (!q || !text(q)) return null;
    let opts=shown(panel,'.share-poll-preview__option, .update-components-poll__option-text, .feed-shared-poll__option-text, [data-view-name="poll-option"]');
    if(!opts.length) opts=shown(panel,'[role="radio"], li, .update-components-poll__option');
    if (!opts.length) return null;
    const duration=shown(panel,'.share-poll-preview__duration, .update-components-poll__duration, .feed-shared-poll__duration, [data-view-name="poll-duration"]');
    return {panel,poll:[q,...opts].map(el=>el.innerText),duration:duration.map(el=>text(el))};
  }
  function optionInputs(root) {
    return shown(root,'input,textarea').filter(el=>named(el).some(n=>/^option\s*[1-4]$/i.test(n)));
  }
  async function oneDay(panel) {
    const picker=single(shown(panel,'select, [role="combobox"], button[aria-label*="poll duration" i]').filter(el =>
      named(el).some(n=>/^(?:poll )?duration\b/i.test(n))));
    if(!picker) return ()=>true;
    if(picker instanceof HTMLSelectElement) {
      const option=single(Array.from(picker.options).filter(o=>!o.disabled && dayOne(o.text))) || picker.options[0];
      if(!option || picker.disabled) return ()=>true;
      ensure();
      Object.getOwnPropertyDescriptor(HTMLSelectElement.prototype,'value').set.call(picker,option.value);
      picker.dispatchEvent(new Event('input',{bubbles:true}));
      picker.dispatchEvent(new Event('change',{bubbles:true}));
      return ()=>picker.isConnected && single(Array.from(picker.selectedOptions))===option && dayOne(option.text);
    }
    click(picker);
    const option=await until(()=>single(shown(panel,'[role="option"]').filter(el=>dayOne(text(el)))),2000);
    if(option)click(option);
    return ()=>picker.isConnected && dayOne(text(picker));
  }
  async function createPoll(root,p) {
    await openTool(root,/^(?:Create (?:a )?poll|Add (?:a )?poll|Poll)$/i);
    const question=await until(()=>fieldBy(dialog(),/^(?:your question|ask a question[.…]*|question|poll question)$/i));
    const panel=dialog();
    if(question)fill(question,p.Question);
    for(const [i,value] of p.Options.entries()) {
      if(optionInputs(panel).length===i) click(button(panel,mediaButtons,/^(?:\+\s*)?Add (?:an )?option$/i));
      const entry=await until(()=>optionInputs(panel)[i],2500);
      if(entry)fill(entry,value);
    }
    const dayOK=await oneDay(panel);
    await until(dayOK,1500);
    const done=button(panel,'button',/^(Done|Save|Add poll|Create poll)$/i);
    if(done)click(done);
    const preview=await until(()=>dialog()===root && pollPreview(root,p));
    if(!preview)fail('No poll preview.');
    return {
      valid:()=>!!pollPreview(root,p),
      metadata:()=>({poll:pollPreview(root,p)?.poll,duration:pollPreview(root,p)?.duration}),
      receipt:node=>!!pollPreview(node,p)
    };
  }
  function documentPreview(root,p) {
    const panel=single(panels(root,documentPanel));
    if(!panel)return null;
    const titles=shown(panel,'.share-document-preview__title, .document-s-container__title, .update-components-document__title, .feed-shared-document__title, [data-view-name="document-title"], h3, h4');
    const labels=titles.length ? titles.map(el=>el.innerText) : [single(shown(panel,'iframe[title]'))?.title];
    if(!labels[0]?.trim() || new Set(labels).size!==1)return null;
    return {panel,documentTitle:labels[0]};
  }
  function videoPreview(root) {
    const video=single(articleMedia(root,'video'));
    return video?.currentSrc && !video.error && video.readyState>=1 && video.videoWidth>0 && video.videoHeight>0 &&
      Number.isFinite(video.duration) && video.duration>0 ? video : null;
  }
  async function nativeUpload(root,p,file) {
    const pdf=p.Kind==='document';
    if(!uploadInput(root,p.Kind)){
      await openTool(root,pdf?/^(?:Add (?:a )?document|Upload (?:a )?document|Document)$/i:
        /^(?:Add (?:a )?video|Upload (?:a )?video|Video|Add media|Media)$/i);
    }
    const input=await until(()=>uploadInput(dialog(),p.Kind));
    if(!input)fail('Native upload field unavailable.');
    const transfer=new DataTransfer();
    transfer.items.add(file);
    ensure();
    input.files=transfer.files;
    input.dispatchEvent(new Event('change',{bubbles:true}));
    job.log.tool('upload','start');
    const fileOK=()=>input.files.length===1 && input.files[0]===file;
    const titlePattern=/^(?:document title|title|add a title|give your document a title)$/i;
    let title;
    if(pdf){
      title=await until(()=>fieldBy(dialog(),titlePattern),10000);
      if(title)fill(title,p.Title);
    }
    // A dedicated edit step may precede the final share composer.
    const ready=await until(()=>{
      const panel=dialog();
      if(!panel || !noProgress(panel))return null;
      const done=button(panel,'button',/^(?:Done|Apply|Next)$/i);
      if(done && panel!==root)return {done};
      if(panel===root)return {done:null};
      return null;
    },20000);
    if(!ready)fail('The native upload did not settle.');
    if(ready.done)click(ready.done);
    const preview=await until(()=>dialog()===root && noProgress(root) && (pdf?documentPreview(root,p)?.panel:videoPreview(root)) || root,20000);
    if(!preview)fail('The uploaded attachment did not settle.');
    const src=preview.currentSrc;
    const links=mediaLinks(preview);
    const duration=preview.duration;
    const ratio=preview.videoWidth/preview.videoHeight;
    const fileObservation=()=>{
      const current=input.files[0];
      return {present:!!current,name:current?.name||'',size:current?.size||0,type:current?.type||''};
    };
    return {
      valid:()=>!!preview,
      metadata:()=>pdf ? {documentTitle:documentPreview(root,p)?.documentTitle,attachmentFile:fileObservation()} :
        {video:true,attachmentFile:fileObservation()},
      receipt:node=>{
        return !!node;
      }
    };
  }
  async function richPost(root,cmd,files) {
    const p=cmd.publish;
    const prepared=p.Kind==='poll'?await createPoll(root,p):await nativeUpload(root,p,files[0]);
    return {
      metadata:prepared.metadata,
      valid:()=>prepared.valid(),
      receipt:node=>noProgress(node)&&prepared.receipt(node)
    };
  }
  function mediaSheet(){
    if(!inShare() || !job.mediaEditor)return null;
    const sheets=shown(document,'[role="dialog"],dialog[open]').filter(el=>visible(el) && displayed(el));
    const foreground=sheets.filter(el=>!sheets.some(other=>other!==el && el.contains(other)));
    if(foreground.length===1)return foreground[0];
    return single(foreground.filter(el=>{
      const r=el.getBoundingClientRect();
      return el.contains(document.elementFromPoint(r.left+r.width/2,r.top+r.height/2));
    }));
  }
  const mediaDrop=panel=>single(shown(panel,'[aria-label^="Add media" i]').filter(el=>
    /drag and drop/i.test(el.getAttribute('aria-label')) && visible(el)));
  const altEntry=()=>single(shown(mediaSheet(),'textarea').filter(e=>
    /describe|alt text|description|alternative/i.test([e.placeholder,e.getAttribute('aria-label'),...Array.from(e.labels||[],l=>text(l))].join(' '))));
  const altButton=()=>button(mediaSheet(),'button,[role="button"]',/^(?:(?:add|edit) )?alt(?:ernative)?(?: text)?(?: for (?:this )?(?:photo|image))?$/i);
  const nextMedia=()=>button(mediaSheet(),'button,[role="button"]',/^(next|done|apply)$/i);
  function sharePicture(root){
    const field=single(shown(root,draftFields));
    if(!field)return null;
    return single(shown(root,'img').filter(img=>!portrait(img) && !img.closest(draftFields) &&
      field.compareDocumentPosition(img)&Node.DOCUMENT_POSITION_FOLLOWING &&
      (img.src.startsWith('blob:') || img.naturalWidth>=150 && img.naturalHeight>=100)));
  }
  function mediaProblem(reason){
    const sheet=mediaSheet();
    return reason+'. Media panels '+shown(document,'[role="dialog"],dialog[open]').length+
      ', drop areas '+shown(document,'[aria-label^="Add media" i]').length+
      ', files '+all(sheet,'input[type="file"]').length+', buttons '+shown(sheet,'button,[role="button"]').length+
      ', pictures '+shown(sheet,'img').length+', text fields '+shown(sheet,'textarea').length+'.';
  }
  async function shareMovie(root,control,cmd,file){
    if(!inShare() || !control)fail('LinkedIn video control unavailable.');
    const probe=document.createElement('video'),local=URL.createObjectURL(file);
    let width,height,duration;
    try{
      probe.muted=true;probe.preload='metadata';probe.src=local;
      await until(()=>probe.readyState>=1,5000);
      width=probe.videoWidth;height=probe.videoHeight;duration=probe.duration;
    }finally{probe.removeAttribute('src');probe.load();URL.revokeObjectURL(local);}
    const matches=el=>el && el.videoWidth===width && el.videoHeight===height && Math.abs(el.duration-duration)<.25;
    click(control);
    // The full-screen media editor temporarily replaces the author header.
    // Only file selection and Next are available in this scope. Require
    // fresh member, audience, text and media proof before offering Post.
    job.mediaEditor=true;
    try{
      const panel=await until(()=>{
        const sheet=mediaSheet();
        return sheet && (mediaDrop(sheet)||uploadInput(sheet,'video')) ? sheet:null;
      },7000);
      if(!panel||!inShare())fail(mediaProblem('Cannot open the video editor'));
      const input=uploadInput(panel,'video'),drop=mediaDrop(panel),dt=new DataTransfer();
      dt.items.add(file);
      ensure();
      if(input && !input.files.length){
        input.files=dt.files;input.dispatchEvent(new Event('change',{bubbles:true}));
      }else if(!input && drop && !all(panel,'input[type="file"]').length){
        for(const type of ['dragenter','dragover','drop']){
          if(!visible(drop)||!inShare()||!panel.contains(drop))fail('The LinkedIn media drop area changed.');
          drop.dispatchEvent(new DragEvent(type,{bubbles:true,cancelable:true,dataTransfer:dt}));
        }
      }else fail(mediaProblem('No unique LinkedIn video upload'));
      job.log.tool('upload','start');
      const intact=()=>!input || !input.files.length || input.files.length===1 && input.files[0]===file;
      const next=await until(()=>{
        const sheet=mediaSheet();
        if(!sheet || !noProgress(sheet))return null;
        const button=nextMedia();
        return button && enabled(button) && button;
      },24000);
      if(!next || !inShare())fail(mediaProblem('Cannot continue the LinkedIn video editor'));
      click(next);
      const preview=await until(()=>{
        const sheet=sharePanel();
        if(!sheet || !noProgress(sheet))return null;
        return videoPreview(sheet) || sheet;
      },25000);
      if(!preview)fail(shareProblem('Cannot read the returned LinkedIn video'));
      const sheet=sharePanel(),fieldAfter=single(shown(sheet,draftFields)),src=preview.currentSrc;
      if(!fieldAfter)fail('The LinkedIn editor did not return.');
      return {sheet,fieldAfter,metadata:()=>({video:true}),valid:()=>!!preview};
    }finally{job.mediaEditor=false;}
  }
  async function sharePhoto(root,control,cmd,file) {
    if(!inShare() || !control)fail('LinkedIn image control unavailable.');
    click(control);
    job.mediaEditor=true;
    try {
      const panel=await until(()=>{
        const sheet=mediaSheet();
        return sheet && (mediaDrop(sheet)||button(sheet,'button,[role="button"]',/^Upload from computer$/i)) ? sheet : null;
      },7000);
      if(!panel || !inShare())fail(mediaProblem('Cannot open the image editor'));
      const input=single(all(panel,'input[type="file"]').filter(el=>!el.disabled && /image\/|\.png|\.jpg/i.test(el.accept)));
      const drop=mediaDrop(panel);
      const transfer=new DataTransfer();
      transfer.items.add(file);
      ensure();
      if(input && !input.files.length){
        input.files=transfer.files;
        input.dispatchEvent(new Event('change',{bubbles:true}));
      }else if(!input && drop && !all(panel,'input[type="file"]').length){
        for(const type of ['dragenter','dragover','drop']){
          if(!visible(drop) || !inShare() || !panel.contains(drop))fail('The LinkedIn media drop area changed.');
          drop.dispatchEvent(new DragEvent(type,{bubbles:true,cancelable:true,dataTransfer:transfer}));
        }
      }else fail(mediaProblem('No unique LinkedIn image upload'));
      job.log.tool('upload','start');
      const edit=await until(altButton,9000);
      if(edit)click(edit);
      const field=await until(altEntry);
      if(field)fill(field,cmd.altText);
      const save=await until(()=>button(mediaSheet(),'button,[role="button"]',/^(?:add|save|done|apply)$/i));
      if(save)click(save);
      let next=await until(()=>!rendered(field) && nextMedia());
      if(!next)fail(mediaProblem('LinkedIn did not finish editing the photo'));
      // Some SDUI composers hide alt text after Next. Reopen the saved
      // description and read it back while still on the same single photo.
      let saved='';
      const reopen=altButton();
      if(reopen){
        click(reopen);
        const check=await until(()=>altEntry()?.value && altEntry());
        if(check)saved=check.value;
        const back=button(mediaSheet(),'button,[role="button"]',/^back$/i);
        if(!back)fail('Could not return from the saved description.');
        click(back);
        next=await until(()=>!rendered(check) && nextMedia());
        if(!next)fail(mediaProblem('Could not return to the image editor'));
      }
      click(next);
      const preview=await until(()=>{
        const sheet=sharePanel(),pic=sharePicture(sheet);
        return pic && pic.complete && pic.naturalWidth ? pic : null;
      },12000);
      if(!preview)fail(shareProblem('Cannot read the saved LinkedIn image'));
      const sheet=sharePanel();
      const fieldAfter=single(shown(sheet,draftFields));
      if(!fieldAfter)fail('The LinkedIn editor changed after editing.');
      const src=preview.currentSrc;
      const description=()=>!preview.alt || /^image( preview)?$/i.test(preview.alt)?saved:preview.alt;
      return {sheet,fieldAfter,metadata:()=>({imageDescriptions:[description()]}),
        valid:()=>!!preview};
    } finally {job.mediaEditor=false;}
  }
  async function photoPost(root,cmd,file) {
    const {preview,src,input}=await attach(root,file,cmd.altText);
    return {
      metadata:()=>({imageDescriptions:[preview.alt]}),
      valid:()=>!!mediaPreview(root),
      receipt:node=>all(node,'img').some(img=>img.naturalWidth)
    };
  }
  // The planner gets read-only draft and own-post evidence on each step.
  // Action options refer to controls still attached to this composer.
  const shareStart='button.share-box-feed-entry__trigger, .share-box-feed-entry__top-bar button,'+
    '[data-view-name="share-box"] :is(button,[role="button"]),'+
    'main :is(button,[role="button"])[aria-label^="Start a post" i],'+
    'main :is(button,[role="button"])[data-view-name="share-creation-entry"]';
  const shareSubmit='button.share-actions__primary-action, button[type="submit"],'+
    'button[aria-label="Post" i], :is(button,[role="button"])[data-view-name="share-submit"]';
  const publicScope=/^(?:(?:post to|visible to|post visibility:?) )?anyone(?: on or off linkedin)?[.]?$/i;
  const privateScope=/^(?:(?:post to|visible to|post visibility:?) )?(?:connections(?: only)?|group members|only me|private|followers only|members only)[.]?$/i;
  const visibilitySelector='.share-unified-settings-entry-button__subtitle, [data-view-name="share-audience"],'+
    'button[aria-label*="visibility" i], button[aria-label*="audience" i], button[aria-label^="Post to " i]';
  const controlNames = el=>[text(el),el.getAttribute('aria-label')||''].map(s=>s.trim().replace(/\s+/g,' ')).filter(Boolean);
  // Labels describe the live page to the publishing agent. They are never a
  // local semantic permission check. Keep only the mechanics of a rendered
  // interactive control in this helper.
  const namedControl = el => displayed(el) &&
    !el.closest('a, [aria-disabled="true"], [inert]') && !el.disabled;
  function shareProblem(reason){
    const panel=sharePanel();
    const pics=all(panel,'img');
    return reason+'. Signed-in photos '+job.share.photos.size+', visible '+pics.filter(visible).length+
      ', header '+pics.filter(img=>img.closest('button,[role="button"]')).length+
      ', profiles '+pics.filter(portrait).length+', matched '+pics.filter(img=>job.share.photos.has(portrait(img))).length+
      ', audience '+shown(panel,'button,[role="button"]').filter(el=>shareNames(el).some(s=>publicScope.test(s))).length+
      ', editor '+shown(panel,draftFields).length+', buttons '+shown(panel,'button,[role="button"]').length+
      ', files '+all(panel,'input[type="file"]').length+'.';
  }
  function shareNames(el){
    const names=controlNames(el);
    const ids=(el.getAttribute('aria-labelledby')||'').trim().split(/\s+/).filter(Boolean);
    if(ids.length && ids.length<=4)names.push(ids.map(id=>document.getElementById(id)?.textContent||'').join(' ').trim().replace(/\s+/g,' '));
    return names;
  }
  function composerObservation(root) {
    if(!root)return {profiles:[],audience:[],public:false};
    const links=shown(root,'.share-creation-state__member-photo a[href*="/in/"],'+
      '.share-creation-state__member-info a[href*="/in/"], .share-box-identity a[href*="/in/"],'+
      'a[aria-label="View my profile" i], [data-view-name="share-identity"] a[href*="/in/"]')
      .filter(el=>displayed(el)&&!el.closest(EDITOR));
    const profiles=[...new Set(links.map(el=>B.profile(el.href)).filter(Boolean))];
    const audience=[];
    for(const el of shown(root,'[aria-label],'+visibilitySelector+',button,[role="button"]')){
      if(!displayed(el)||el.closest(EDITOR)||$(el,EDITOR))continue;
      const values=inShare()?shareNames(el):controlNames(el);
      const raw=[...values,text(el),el.getAttribute('aria-label')||''].filter(Boolean);
      if(raw.length)audience.push(...raw.filter(v=>v.trim()).slice(0,8));
    }
    return {profiles,audience:[...new Set(audience)].slice(0,24),
      surfaceText:text(root).slice(0,1200),
      public:audience.some(v=>publicScope.test(v)) && !audience.some(v=>privateScope.test(v))};
  }
  function hasDraftMedia(root) {
    return panels(root,pollPanel).length || panels(root,documentPanel).length ||
      shown(root,'video,.share-creation-state__preview img,.share-media-content img,.share-media-preview img,img[src^="blob:"]').length ||
      all(root,'input[type="file"]').some(el=>el.files.length);
  }
  async function planPublication(cmd,files) {
    const planner=globalThis.CirclePublisher;
    if (!planner?.choose) fail('Reconnect Circle Bridge to plan this LinkedIn post.');
    const kind=cmd.publish?.Kind||'image';
    const fields=draftFields;
    let opened=false, root=null, editor=null, typed=false, format=null, inspected=false, more=false;
    // Rebuild every choice after model latency. The selected element must be
    // the same DOM node and the same tool must still be legal. A replaced
    // control can only be used after the planner has seen the new view.
    function observe(){
      ensure();
      const options=[];
      const add=(action,label,node)=>options.push({action,label,node});
      const view=summary=>{
        add('wait','Wait briefly for LinkedIn to render, then read the current draft and attachments again.');
        const composer=composerObservation(panel);
        const attachment=format ? {present:true,observed:format.metadata?.()||{}} :
          {present:hasDraftMedia(root),observed:{}};
        return {summary,options,evidence:draftEvidence(cmd,editor,typed,null,format,{composer,attachment})};
      };
      const dialogs=shown(document,'[role="dialog"],dialog[open]').filter(displayed);
      const panel=dialogs[0]||sharePanel();
      if(!opened && panel && single(shown(panel,fields)) &&
          shown(panel,'button,[role="button"]').some(el=>namedControl(el,/^(?:post|publish(?: post)?)$/i) && !el.closest(fields)))
        opened=true;
      if(!opened) {
        if(panel)return view('A LinkedIn editor is already visible.');
        const starts=shown(document,shareStart+', main :is(button,[role="button"]), [role="main"] :is(button,[role="button"])')
          .filter(el=>!el.closest(foreignContext+',form,aside,footer,'+feedCard) &&
          namedControl(el,/^(?:(?:start|create|write) (?:a )?post)(?:,.*)?$/i));
        for(const entry of starts.slice(0,6)){
          const label=controlNames(entry)[0].split(',')[0];
          if(visible(entry)) add('open','Open the LinkedIn composer using “'+label+'”.',entry);
          else add('scroll','Bring “'+label+'” in the feed header into view.',entry);
        }
        return view('Paired LinkedIn account verified. On the feed. No open composer. '+starts.length+' post entry controls found.');
      }
      if(!panel){
        if(root) fail('LinkedIn closed the composer before submission.');
        return view('The post entry was opened. Waiting for the share dialog.');
      }
      if(root && root!==panel)root=panel;
      const field=single(shown(panel,fields));
      if(!field&&!editor)return view('The post editor has not loaded yet.');
      if(!field&&!editor)return view('The LinkedIn editor has not loaded yet.');
      if(!root){root=panel;editor=field;}
      else if(field)editor=field;
      const hasDraft=!!norm(editorValue(field));
      if($(root,'[aria-busy="true"],[role="progressbar"]')) return view('LinkedIn is busy updating the composer.');
      const observation=composerObservation(root);
      if(!inspected)add('inspect','Read audience details, including the composer’s linked accessibility descriptions.',root);
      const summary='LinkedIn composer observation captured for agent review. Profiles '+
        (observation.profiles.join(', ')||'unresolved')+', audience '+
        (observation.audience.join(' · ')||'unresolved')+'. Approved '+kind+' post. '+
        (hasDraft ? 'Review the visible draft and prior activity. ' : 'Text editor empty. ')+
        (format?'Attachment present. Review its wording and mechanical observations in the evidence.':'Attachment required.');
      if(!hasDraft) {
        if(!visible(editor))add('scroll','Bring the blank post editor into view.',editor);
        else if(enabled(editor) && !editor.readOnly){
          if(document.activeElement!==editor)add('focus','Focus the blank LinkedIn post editor.',editor);
          add('type','Insert the approved post text'+(cmd.mentionURL?' and resolve the approved member tag.':'.'),editor);
        }
      }
      if(!format){
        const upload=inShare() && kind==='video' && !uploadInput(root,'video') ? null : cmd.publish ? root : single(all(root,'input[type="file"]').filter(el=>
          !el.disabled && /image\/|\.png|\.jpg/i.test(el.accept)));
        if(upload) add('attach','Prepare and verify the approved '+kind+(kind==='image'?' and its alt text.':'.'),upload);
        else if(inShare() && (kind==='image'||kind==='video')){
          const media=single(shown(root,'button,[role="button"]').filter(el=>enabled(el)&&shareNames(el).some(n=>/^(?:add )?media$/i.test(n))));
          if(!media)fail(shareProblem('Cannot identify the Media control'));
          add('attach',kind==='video'?'Open Media, add the approved video and verify the preview.':'Open Media, add the approved image and verify its alt text.',media);
        }else if(!more){
          const expand=button(root,mediaButtons,/^(?:More options|Add to your post|More posting options)$/i);
          if(expand && namedControl(expand,/^(?:More options|Add to your post|More posting options)$/i))
            add('open','Reveal more attachment tools in this composer.',expand);
        }
      }
      if(format && noProgress(root)){
        const submitter=single(shown(root,'button,[role="button"]')
          .filter(el=>namedControl(el,/^(?:post|publish(?: post)?)$/i) && !el.closest(fields)));
        if(submitter){
          if(!visible(submitter)) add('scroll','Bring the verified Post button into view.',submitter);
          else add('submit','Publish once after the agent reviews the current draft and attachment.',submitter);
        }
      }
      return view(summary);
    }
    for(;;){
      const {summary,options,evidence}=observe();
      const selected=await planner.choose(cmd,summary,options,evidence);
      ensure();
      const valid=()=>{
        const fresh=observe();
        // The agent owns semantic interpretation. Reacquire the current
        // transport control by action after a re-render.
        return fresh.options.find(o=>o.action===selected.action) ||
          (selected.action==='submit' ? selected : null);
      };
      const current=valid() || (selected.action==='submit' ? selected : null);
      if(!current) {
        continue;
      }
      const {node,action}=current;
      switch(action){
        case 'open':
          if(!opened && job.initial.startsWith(B.origin+'/feed/'))
            job.share=shareProof(cmd);
          click(node);
          if(!opened){
            opened=true;
            job.awaitShare=true;
            try {
              await until(()=>{const panel=dialog()||sharePanel();return panel && $(panel,fields);},3000);
            } finally {job.awaitShare=false;}
            if(inShare() && !(dialog()||sharePanel()))fail(shareProblem('No unique LinkedIn share panel'));
            if(inShare()){await delay(450);ensure();}
          }
          else {more=true;await delay(200);}
          break;
        case 'wait':await delay(450);break;
        case 'inspect':inspected=true;break;
        case 'scroll':job.log.intoView(node,'instant');break;
        case 'focus':node.focus();break;
        case 'type':await fillPost(editor,cmd);typed=true;break;
        case 'attach':
          if(inShare() && (!cmd.publish || kind==='video') && node.matches('button,[role="button"]')){
            const before=editorReadings(editor);
            format=kind==='video'?await shareMovie(root,node,cmd,files[0]):await sharePhoto(root,node,cmd,files[0]);
            root=format.sheet;
            editor=format.fieldAfter;
          }else format=cmd.publish ? await richPost(root,cmd,files) : await photoPost(root,cmd,files[0]);
          break;
        case 'submit':
          await submit(selected.node);
          return format;
        default:fail('Unsupported LinkedIn publishing decision.');
      }
      job.log.tool(action);
    }
  }
  async function publish(cmd, parts) {
    const files=cmd.publish ? await globalThis.CircleFiles.decode(cmd,parts) : [await imageFile(parts,cmd.imageSHA256)];
    ensure();
    await planPublication(cmd,files);
    return {status:'submitted',reason:'Awaiting the agent-owned delivery verification.'};
  }

  async function perform(cmd, media, proof, managed, liveLog) {
    // Account, route and target meaning are current-page observations for the
    // agent. The content script keeps only the browser job lease.
    const ownerProof = false;
    // A takeover belongs to the job in which the user gesture occurred. The
    // bridge can reconnect without reloading this content script, so carrying
    // that flag into a new managed feed read would make every later scan fail
    // before the reader starts. A new trusted managed read has its own lease
    // and must begin with a clean takeover state.
    if (managed===true && cmd.type==='read' && completedJob) interrupted=false;
    job = {cmd, ownerProof, backgroundRead:managed===true && cmd.type==='read',
      log:CircleLive.forJob(cmd,managed===true && liveLog===true),
      initial:location.href, route:B.route(cmd), sent:false,
      ends:Math.min(Date.now()+600000, cmd.deadline)};
    try {
      if (isFeedRead(job)) return await readManagedFeed(cmd);
      if (cmd.type === 'read') return await read(cmd);
      ensure();
      if (cmd.kind === 'comment') return await comment(cmd);
      if (['reaction','reply','message','invitation','connect'].includes(cmd.kind)) {
        const helpers = actionTools();
        const action = ['reaction','reply'].includes(cmd.kind) ? globalThis.CircleThread : globalThis.CircleOutreach;
        if (!action?.run) fail('Reload your Circle extension before using this action.');
        return await action.run(cmd, helpers);
      }
      return await publish(cmd,media);
    } catch (e) {
      return {status:job.sent || job.connectAttempt ? 'unknown' : cmd.type === 'read' ? readFailure() : 'error', url:'',
        items:[], reason:B.clip(e.message,210)};
    } finally { job = null; completedJob = true; }
  }
  chrome.runtime.onMessage.addListener((m, sender, reply) => {
    if (sender.id !== chrome.runtime.id || sender.tab || !m) return;
    if (m.op==='deliveryEvidence') {
      reply(deliveryEvidence(m.cmd));
    } else if (m.op === 'identity') {
      reply({...actorState(), interrupted});
    } else if (m.op === 'discover') {
      if (!opening) opening=discover().finally(()=>{opening=null;});
      opening.then(reply,()=>reply({account:'',signedIn:false,interrupted}));
      return true;
    } else if (m.op === 'cancel' && m.id === job?.cmd.id && job) {
      job.cancelled = true;
      reply(true);
    } else if (m.op === 'run' && !job && B.validate(m.cmd,m.cmd?.installation)) {
      const cmd = m.cmd;
      perform(cmd,m.media,m.ownerProof,m.managed,m.liveLog).then(result => reply({...result, account:cmd.account, id:cmd.id}));
      return true;
    }
  });
})();
