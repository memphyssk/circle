/* X runs in the isolated, top-frame Chrome context. Only the extension worker
   can request a read or spend a Mac approval. Never access cookies or page JS. */
(() => {
  'use strict';
  const X = CircleX;
  if (self !== top || location.origin !== X.origin) return;
  const all = (root, css) => [...(root?.querySelectorAll(css) || [])];
  const one = nodes => nodes.length === 1 ? nodes[0] : null;
  const unique = values => one([...new Set(values.filter(Boolean))]);
  const norm = s => (s || '').replace(/\r\n?/g, '\n').replace(/\u00a0/g, ' ').trim();
  const text = el => norm(el?.innerText ?? el?.textContent);
  const rendered = el => !!el?.isConnected && el.getClientRects().length > 0 &&
    getComputedStyle(el).visibility === 'visible' && getComputedStyle(el).opacity !== '0' &&
    !el.closest('[hidden],[inert]');
  const shown = (root, css) => all(root, css).filter(rendered);
  function visible(el) {
    if (!rendered(el)) return false;
    const r = el.getBoundingClientRect();
    return r.width > 0 && r.height > 0 && r.bottom > 0 && r.right > 0 &&
      r.top < innerHeight && r.left < innerWidth;
  }
  const enabled = el => visible(el) && !el.disabled && el.getAttribute('aria-disabled') !== 'true';
  const label = el => norm(el?.getAttribute('aria-label') || text(el));
  const handle = profile => '@' + profile.slice(X.origin.length + 1);
  const fail = message => { throw new Error(message); };
  const wait = ms => new Promise(resolve => setTimeout(resolve, ms));
  const article = 'article[data-testid="tweet"]';
  const editorSelector = '[data-testid="tweetTextarea_0"][contenteditable="true"],[data-testid="tweetTextarea_0"] [contenteditable="true"]';
  const dialog = '[role="dialog"],dialog[open]';
  const submitSelector = '[data-testid="tweetButtonInline"]';
  const buttonSelector = 'button,[role="button"]';
  const primary = () => one(shown(document, ':is(main,[role="main"]) [data-testid="primaryColumn"]')) ||
    one(shown(document, 'main')) || one(shown(document, '[role="main"]'));
  const cell = '[data-testid="UserCell"]';
  const profileControl = '[data-testid="AppTabBar_Profile_Link" i],[data-testid="SideNav_Profile_Link" i]';
  const switcher = '[data-testid="SideNav_AccountSwitcher_Button" i],[data-testid="AccountSwitcher_Button" i]';
  const outsideContent = el => !el.closest('article,main,[role="main"],[role="menu"],' + cell + ',' + dialog);
  let job = null, interrupted = false;
  function probe() {
    // The top-level navigation and active-account control belong to the
    // signed-in viewer. A profile URL, a tweet or a switch-to menu row
    // could refer to someone else, even when viewing the home timeline.
    const empty = {account:'',interrupted};
    if (/^\/(?:login|i\/flow\/login)(?:\/|$)/i.test(location.pathname) ||
        shown(document,'form[action*="login"],input[type="password"]').length) {
      return {...empty,signedOut:true};
    }
    const accounts = new Set();
    const links = new Set();
    for (const control of shown(document,profileControl).filter(outsideContent)) {
      const link = control.closest('a[href]');
      if (link) links.add(link);
      else for (const child of shown(control,'a[href]')) links.add(child);
    }
    // Some layouts omit the test ID or move it down to the icon.
    for (const link of shown(document,'header nav a[href],[role="banner"] a[href],nav[aria-label="Primary" i] a[href]')) {
      if (outsideContent(link) && /^(?:my )?profile$/i.test(label(link))) links.add(link);
    }
    for (const link of links) {
      // An empty or fragment-only href resolves to whatever member happens
      // to be on screen. Require an actual first-party handle destination.
      const raw = link.getAttribute('href');
      if (!raw || raw.startsWith('#')) continue;
      const value = X.profile(raw);
      if (!value || value !== X.profile(link.href)) return empty;
      accounts.add(value);
    }
    // On compact layouts the rendered account switcher can be the sole
    // source. Use exact handle labels, never a partial display-name match,
    // a generic @mention or an entry in the list of other accounts.
    for (const button of shown(document,switcher).filter(outsideContent)) {
      if (button.querySelector('[role="menu"],[role="menuitem"],' + cell + ',' + dialog)) continue;
      const lines = [...text(button).split('\n'),...shown(button,'span,[dir]').map(text)];
      const aria = norm(button.getAttribute('aria-label'));
      const named = /^(?:account menu[, :]+)?(@[a-z0-9_]{1,15})$/i.exec(aria);
      if (named) lines.push(named[1]);
      for (const line of lines) {
        const match = /^@([a-z0-9_]{1,15})$/i.exec(line.trim());
        if (match) {
          const value = X.profile('/'+match[1]);
          if (value) accounts.add(value);
        }
      }
    }
    if (accounts.size > 1) return {...empty,conflict:true};
    if (!accounts.size && shown(document,'[data-testid="loginButton"],a[href="/i/flow/login"]').length) {
      return {...empty,signedOut:true};
    }
    return {account:[...accounts][0] || '',interrupted};
  }
  function discover(reply) {
    // Navigation hydrates separately from the page. A MutationObserver can
    // answer promptly in a background tab even when timers are throttled.
    const initial = probe();
    if (initial.account || initial.signedOut || initial.conflict || initial.interrupted) {
      reply(initial);
      return;
    }
    const finish = value => {
      observer.disconnect();
      clearTimeout(timer);
      reply(value);
    };
    const observer = new MutationObserver(() => {
      const value = probe();
      if (value.account || value.signedOut || value.conflict || value.interrupted) finish(value);
    });
    const timer = setTimeout(() => finish(probe()),1000);
    observer.observe(document,{subtree:true,childList:true,characterData:true,attributes:true,
      attributeFilter:['href','data-testid','aria-label','hidden']});
    return true;
  }
  function takeover(e) {
    if (!e.isTrusted) return;
    interrupted = true;
    if (job) job.cancelled = true;
  }
  for (const type of ['pointerdown','keydown','wheel','touchstart']) {
    addEventListener(type, takeover, {capture:true, passive:true});
  }
  addEventListener('blur', e => { if (job && !job.managedRead && e.target === window) takeover(e); });
  document.addEventListener('visibilitychange', e => { if (job && !job.managedRead && document.hidden) takeover(e); });
  function ensure() {
    if (!job || job.cancelled || interrupted || (document.hidden && !job.managedRead)) fail('X tab interrupted. Check the tab before resuming.');
    if (Date.now() >= job.expires) fail('X request expired.');
    if (job.cmd.agentic!==true && probe().account !== job.cmd.account)
      fail('The active X account observation conflicts.');
    if (location.href !== job.initial && !(job.mediaRoute && location.href===job.mediaRoute) &&
        !(job.sent && job.view && X.status(location.href) === job.view)) fail('X page changed.');
    if (shown(document,'form[action*="login"],input[type="password"],iframe[src*="captcha"]').length) {
      fail('X needs your attention.');
    }
  }
  async function until(fn, ms = 5000) {
    const end = Date.now() + ms;
    do {
      ensure();
      const value = fn();
      if (value) return value;
      await wait(125);
    } while (Date.now() < end);
    return null;
  }
  function click(el) {
    ensure();
    if (!enabled(el)) fail('Missing or ambiguous X control.');
    el.click();
  }
  const blocked = '[aria-label*="protected" i],[aria-label*="private account" i],[data-testid="icon-lock"],[data-testid="protectedIcon"]';
  const restricted = el => shown(el, blocked).length > 0;
  const special = '[data-testid="communityName"],a[href*="/i/communities/"],[data-testid="communityPost"],' +
    '[aria-label*="subscribers only" i],[aria-label*="circle only" i],[data-testid="placementTracking"],[data-testid="promotedIndicator"]';
  const outsideQuote = (el, node) => el.closest(article) === node &&
    !el.closest('div[role="link"],[data-testid="quoteTweet"]');
  const content = (node, css) => shown(node, css).filter(el => outsideQuote(el,node));
  function plain(el, expected = '') {
    if (!el) return '';
    // X renders some emoji as images. Resolve an approved URL only when the
    // displayed link exposes the full destination, never from shortened prose.
    const pieces = n => {
      if (n.nodeType === Node.TEXT_NODE) return n.textContent;
      if (n.nodeType !== Node.ELEMENT_NODE || n.hidden) return '';
      if (expected===null && (n.matches('[inert],script,style') || getComputedStyle(n).display==='none')) return '';
      if (n.tagName === 'BR') return '\n';
      if (n.tagName === 'IMG') return n.alt || '';
      if (n.tagName === 'A' && expected===null) {
        // Prefer a destination actually exposed by the UI. Never infer
        // the expanded address by comparing it to the approval.
        const href=n.href;
        if (/^https:\/\/t\.co\//i.test(href)) {
          const expanded=[n.title,n.getAttribute('aria-label')].find(v=>/^https:\/\/[^\s]+$/i.test(v));
          if (expanded) return expanded;
        } else if (/^https:\/\//i.test(href) && !X.url(href)) return href;
      }
      if (n.tagName === 'A' && expected && expected.startsWith('https://') &&
          (n.href === expected || (/^https:\/\/t\.co\/[a-z0-9]+$/i.test(n.href) &&
          (n.title === expected || n.getAttribute('aria-label') === expected)))) return expected;
      return [...n.childNodes].map(pieces).join('');
    };
    const raw=pieces(el);
    return expected===null ? raw : norm(raw);
  }
  function nameIn(el, profile) {
    const anchor = shown(el,'a[href]').find(a => X.profile(a.href) === profile &&
      text(a) && text(a).toLowerCase() !== handle(profile));
    return X.clip((text(anchor) || text(el)).split('\n')[0], 240);
  }
  function directReply(node, profile) {
    // A mention in the post body never constitutes a reply.
    if (profile === job.cmd.account) return false;
    return content(node, 'a[href]').some(a => {
      if (a.closest('[data-testid="tweetText"],[data-testid="User-Name"]') ||
          X.profile(a.href) !== job.cmd.account || text(a).toLowerCase() !== handle(job.cmd.account)) return false;
      for (let p = a.parentElement; p && p !== node; p = p.parentElement) {
        const s = text(p).toLowerCase().replace(/\s+/g,' ');
        if (s === 'replying to ' + handle(job.cmd.account) && shown(p,'a[href]').length === 1) return true;
        if (s.length > 65) break;
      }
      return false;
    });
  }
  function ownMetrics(node, url) {
    // X exposes precise counts in the action's accessible name. Avoid rounded
    // figures, prose in posts, embedded quotes and links to another status.
    const result = {};
    for (const [key, css, unit] of [
      ['comments','[data-testid="reply"]','repl(?:y|ies)'],
      ['reactions','[data-testid="like"],[data-testid="unlike"]','likes?'],
      ['impressions','a[href*="/analytics"]','views?']
    ]) {
      const el = one(content(node,css).filter(visible));
      if (!el || el.closest('[data-testid="tweetText"],[aria-hidden="true"]')) continue;
      if (key === 'impressions') {
        const path = X.url(el.href)?.pathname;
        if (!path?.endsWith('/analytics') || X.status(path.slice(0,-10)) !== url) continue;
      }
      const match = new RegExp('^(0|[1-9]\\d*|[1-9]\\d{0,2}(?:,\\d{3})+)\\s+' +
        unit + '(?:[.,]|$)','i').exec(label(el));
      if (!match) continue;
      const n = Number(match[1].replace(/,/g,''));
      if (Number.isSafeInteger(n)) result[key] = n;
    }
    return result;
  }
  function readPost(node, expected = '', feed = false, cmd = job.cmd) {
    if (node.parentElement?.closest(article) || node.closest('[data-testid="placementTracking"]') ||
        shown(node, special).length || (!feed && content(node, '[data-testid="tweet-text-show-more-link"]').length)) return null;
    const header = one(content(node, '[data-testid="User-Name"]'));
    const profile = header && unique(shown(header,'a[href]').map(a => X.profile(a.href)));
    const bodies = content(node,'[data-testid="tweetText"]');
    const body = one(bodies);
    const stamp = one(content(node,'a[href] time[datetime]').filter(el => X.status(el.closest('a').href)));
    const url = stamp && X.status(stamp.closest('a').href);
    if (!profile || !url || !url.startsWith(profile + '/status/') || (!body && (!feed || bodies.length))) return null;
    const date = stamp.getAttribute('datetime');
    if (!Number.isFinite(Date.parse(date)) || Date.parse(date) > Date.now()+30000) return null;
    const own = profile === cmd.account;
    const isProtected = restricted(node) || (['own','profile'].includes(cmd.source) &&
      shown(primary(),'[data-testid="UserName"]').some(h => !h.closest(article) && restricted(h)));
    if (isProtected && !own) return null;
    const author = nameIn(header,profile) || handle(profile);
    // Only read-only scans can use a media description or partial text.
    // Publishing evidence uses the complete displayed text.
    const value = feed ? X.clip(plain(body) || CircleFeed.mediaText(node),5000) : plain(body,expected);
    if (!value.trim() || value.length > 5000) return null;
    const kind = own ? 'own' : cmd.source === 'notifications' && directReply(node,profile) ? 'notification' : 'post';
    return {id:url,kind,profile,url,author,text:value,date:new Date(date).toISOString(),public:!isProtected,
      ...(own && cmd.type === 'read' ? ownMetrics(node,url) : {})};
  }
  const timelinePosts = root => shown(root,article).filter(el =>
    !el.parentElement?.closest(article + ',aside,[data-testid="sidebarColumn"],' + dialog));
  function relationshipList(root, cmd) {
    const selected = shown(root,'[role="tab"][aria-selected="true"]');
    if (selected.length && (!one(selected) || X.url(selected[0].closest('a')?.href)?.pathname.toLowerCase() !==
        X.url(cmd.url).pathname)) return null;
    const zones = shown(root,'[aria-label^="Timeline:" i]').filter(el => {
      const s = label(el);
      if (el.closest('aside,[data-testid="sidebarColumn"]') || /suggest|who to follow|recommend|verified/i.test(s)) return false;
      return cmd.source === 'following' ? /: (?:following$|.* follows$|.* is following$)/i.test(s)
        : /followers|users following /i.test(s);
    });
    return one(zones);
  }
  function* people(root, cmd) {
    const list = relationshipList(root,cmd);
    if (!list) return;
    const suggestion = shown(list,'[role="heading"],h2,h3').find(el => /who to follow|recommend|suggest/i.test(text(el)));
    for (const row of shown(list,cell).filter(visible)) {
      if (row.closest('aside,[data-testid="placementTracking"],[data-testid="who-to-follow"]') ||
          (suggestion && suggestion.compareDocumentPosition(row) & Node.DOCUMENT_POSITION_FOLLOWING)) continue;
      const profile = unique(shown(row,'a[href]').map(a => X.profile(a.href)));
      if (!profile || profile === cmd.account) continue;
      const kind = cmd.source === 'following' ? 'following' : 'follower';
      const author = nameIn(row,profile) || handle(profile);
      yield {id:kind + ':' + profile, profile, url:profile, author, text:handle(profile), public:false, kind, date:''};
    }
  }
  // Profile identity comes from the main member header. A byline, hover
  // card, search result or recommendation can refer to an unrelated person.
  const foreignProfile = 'article,aside,nav,form,[role="menu"],[role="listitem"],[role="complementary"],'+
    '[data-testid="sidebarColumn"],[data-testid="who-to-follow"],'+
    '[data-testid="HoverCard"],[aria-hidden="true"],'+cell+','+dialog;
  const outsideProfile = foreignProfile+',[data-testid="placementTracking"]';
  const profileNodes = (root,css) => shown(root,css).filter(el => !el.closest(outsideProfile));
  function memberHeader(root,profile,activity) {
    if (!root || (activity ? !X.engagementRoute(location.href,activity) : X.profile(location.href)!==profile)) return null;
    const head=one(profileNodes(root,'[data-testid="UserName"]'));
    if (!head || head.closest('[aria-busy="true"]')) return null;
    const names=[...text(head).split(/\s+/),...shown(head,'span,[dir],a').map(text)];
    const handles=new Set(names.filter(s=>/^@[a-z0-9_]{1,15}$/i.test(s)).map(s=>s.toLowerCase()));
    if(handles.size!==1 || !handles.has(handle(profile)))return null;
    const locked=profileNodes(root,blocked).length>0 ||
      profileNodes(root,'[data-testid="emptyState"]').some(el=>/\b(?:protected|blocked|suspended)\b/i.test(text(el)));
    let loading=false;
    const field=key=>{
      const el=locked?null:one(profileNodes(root,'[data-testid="'+key+'"]'));
      if(el?.closest('[aria-busy="true"]')){loading=true;return '';}
      return text(el);
    };
    const bio=field('UserDescription');
    const category=field('UserProfessionalCategory');
    const summary=X.clip([category,bio].filter(Boolean).join('\n'),2000);
    return {head,locked,loading,bio,summary,author:nameIn(head,profile) || handle(profile)};
  }
  function memberItem(member,url) {
    return {id:'profile:'+url,profile:url,url,kind:'profile',date:'',public:false,
      author:member.author,text:member.summary || handle(url)};
  }
  // The Replies timeline can contain third-party originals, unrelated
  // recommendations, quotes and the member's own writing. A status byline
  // and its permalink establish authorship. A mention in prose never does.
  const activityNoise='[data-testid="tweetText"],[data-testid="User-Name"],[data-testid="socialContext"],'+
    '[role="group"],button,[role="button"],[aria-hidden="true"]';
  function replyHeading(node) {
    for (const link of content(node,'a[href]')) {
      if (link.closest(activityNoise))continue;
      const status=X.status(link.href);
      const recipient=X.profile(link.href) || status?.split('/status/')[0];
      if (!recipient || text(link).toLowerCase()!==handle(recipient))continue;
      for (let el=link.parentElement;el && el!==node;el=el.parentElement) {
        if (el.querySelector('[data-testid="tweetText"],[data-testid="User-Name"]'))break;
        const heading=text(el).replace(/\s+/g,' ');
        if (heading.length>220)break;
        if (!el.matches('[data-testid="replyingTo" i],[data-testid="tweet-replying-to" i]') &&
            !/^replying to\s*@/i.test(heading))continue;
        const destinations=shown(el,'a[href]').map(a=>X.status(a.href)).filter(Boolean);
        return {url:unique(destinations)};
      }
    }
    // Some compact layouts render the recipient as plain text. Only
    // accept such text in a designated reply heading, never the body.
    if (content(node,'[data-testid="replyingTo" i],[data-testid="tweet-replying-to" i]').some(el=>
      !el.closest(activityNoise) && !el.querySelector('a[href],[data-testid="tweetText"]') &&
      /@[a-z0-9_]{1,15}\b/i.test(text(el))))return {};
    return null;
  }
  function repostBy(node,profile) {
    const marker=one(content(node,'[data-testid="socialContext"]').filter(el=>
      !el.closest('[data-testid="tweetText"],[data-testid="User-Name"],[aria-hidden="true"]')));
    if (!marker || !/\s(?:reposted|retweeted)$/i.test(text(marker)))return false;
    const links=[marker.closest('a[href]'),...shown(marker,'a[href]')].filter(Boolean);
    // A display name can be shared by multiple accounts. Require the
    // member's profile link or their exact handle on the repost itself.
    return links.length ? links.every(a=>X.profile(a.href)===profile) :
      text(marker).replace(/\s+(reposted|retweeted)$/i,'').toLowerCase()===handle(profile);
  }
  function* engagementRows(root,member,cmd) {
    const rows=timelinePosts(root).filter(node=>!node.closest(
      '[data-testid="who-to-follow"],[data-testid="HoverCard"],[aria-hidden="true"],[aria-busy="true"]'));
    const parsed=rows.map(node=>({node,item:readPost(node)})).filter(x=>x.item?.public);
    for (const {node,item} of parsed) {
      if (!visible(node))continue;
      if (item.profile!==cmd.profile) {
        if (repostBy(node,cmd.profile)) {
          // This is the original author's content. Its publication date
          // cannot establish when the member shared it.
          yield {kind:'repost',id:'repost:'+item.url,profile:cmd.profile,author:member.author,
            text:item.text,url:item.url,date:'',public:true};
        }
        continue;
      }
      const heading=replyHeading(node);
      if (heading) {
        item.kind='reply';
        // Merely appearing above a reply on this timeline is not proof
        // of parentage. Use only a linked, readable public status.
        if (heading.url && heading.url!==item.url) {
          const parent=one(parsed.filter(x=>x.item.url===heading.url))?.item;
          if (parent && parent.date<=item.date)item.parent=X.clip(parent.text,1500);
        }
      }
      yield item;
    }
  }
  async function readEngagement(cmd) {
    if (!job.managedRead)fail('X activity needs the managed tab.');
    const items=new Map(),end=Math.min(Date.now()+12000,job.expires-1500);
    // A run of recent originals should not crowd every response out of
    // the sample. Prefer replies if the timeline exceeds the return limit.
    const result=reason=>{
      const rows=[...items.values()];
      if (rows.length>cmd.limit)rows.sort((a,b)=>Number(b.kind==='reply')-Number(a.kind==='reply'));
      return {status:'ok',reason,items:rows.slice(0,cmd.limit)};
    };
    let bound=false,stalled=0;
    for (let batch=0;batch<28;batch++) {
      ensure();
      if (shown(document,dialog).length)fail('X activity was interrupted by a dialog.');
      const root=primary(),member=memberHeader(root,cmd.profile,cmd);
      const selected=shown(root,'[role="tab"][aria-selected="true"]').filter(el=>!el.closest('article,aside'));
      const ready=member && (!selected.length || selected.length===1 &&
        X.engagementRoute(selected[0].closest('a[href]')?.href,cmd));
      if (!ready || member.locked) {
        if (bound)fail('The public X activity page changed.');
        if (member?.locked || batch>=5 || Date.now()>=end)return result('No verifiable public X activity.');
        await wait(300);
        continue;
      }
      bound=true;
      const before=items.size;
      for (const item of engagementRows(root,member,cmd)) {
        if (!X.itemOK(item,cmd) || item.date && Date.parse(item.date)<cmd.since)continue;
        const previous=items.get(item.id);
        if (!previous || item.kind==='reply' && !previous.parent)items.set(item.id,item);
        if (items.size>=2*cmd.limit)break;
      }
      job.log.batch(Math.min(cmd.limit,items.size));
      const full=items.size>=cmd.limit && (items.size>=2*cmd.limit ||
        [...items.values()].filter(x=>x.kind==='reply').length>=Math.ceil(cmd.limit/4));
      if (full || Date.now()>=end || stalled>=3 ||
          profileNodes(root,'[data-testid="emptyState"]').length)break;
      const y=window.scrollY;
      window.scrollBy({top:Math.floor(innerHeight*0.8),behavior:'instant'});
      job.log.scroll('scrollDown',window.scrollY-y);
      stalled=before===items.size && y===window.scrollY ? stalled+1 : 0;
      await wait(420);
    }
    return result(items.size?'Sampled public X activity.':'No visible public X activity.');
  }
  async function readProspect(cmd) {
    // The timeline can appear before the bio. Never spend the single
    // discovery result on a status, a handle or a suggested account.
    const deadline=Math.min(Date.now()+3000,job.expires-300);
    let previous='',readyAt=0;
    const result=await until(()=>{
      if(shown(document,dialog).length)fail('Close the open X dialog, then refresh.');
      const root=primary();
      const member=memberHeader(root,cmd.url);
      if(!member)return null;
      const control=relationshipControl(root,member,cmd.url,true);
      if(control.state==='following' || control.state==='restricted')return {skip:true};
      if(!member.bio)return null;
      // Allow the professional category and relationship control to hydrate.
      if(previous!==member.summary){
        previous=member.summary;
        readyAt=Math.min(Date.now()+300,deadline-125);
      }
      if(member.loading && Date.now()<deadline-150)return null;
      return Date.now()>=readyAt ? {item:memberItem(member,cmd.url)} : null;
    },deadline-Date.now());
    const items=X.itemOK(result?.item,cmd) ? [result.item] : [];
    job.log.batch(items.length);
    return {status:'ok',items,reason:items.length?'X profile bio loaded.':'No eligible X profile bio.'};
  }
  function* collect(cmd) {
    const root = primary();
    if (!root) return;
    if (['following','followers'].includes(cmd.source)) {
      yield* people(root, cmd);
      return;
    }
    if (cmd.source === 'profile') {
      const member=memberHeader(root,cmd.url);
      if (member && visible(member.head)) yield memberItem(member,cmd.url);
      if (member?.locked) return;
    }
    for (const node of timelinePosts(root).filter(visible)) {
      const item = readPost(node);
      if (!item || (cmd.source === 'own' && item.kind !== 'own') ||
          (cmd.source === 'profile' && item.profile !== cmd.url)) continue;
      yield item;
    }
  }
  // A managed reader can lose its page without a human takeover. Mark only
  // actual interruptions as paused so an unrelated account can keep working.
  const readFailure = () => job.managedRead && !job.cancelled && !interrupted ? 'error' : 'paused';
  function* feedPosts() {
    for (const node of timelinePosts(primary()).filter(visible)) {
      const item=readPost(node,'',true);
      if (item && X.itemOK(item,job.cmd)) yield {node,item};
    }
  }
  async function read(cmd) {
    if (cmd.source==='metrics') {
      if (!job.managedRead || !X.route(cmd)) fail('An owner measurement needs a managed tab.');
      let match;
      await until(()=>{
        ensure();
        if (shown(document,dialog+',[role="alertdialog"],[aria-modal="true"]').length) fail('X showed a dialog.');
        match=one(timelinePosts(primary()).filter(visible).map(node=>readPost(node))
          .filter(row=>row && X.itemOK(row,cmd)));
        return !!match;
      },6000);
      ensure();
      return {status:'ok',items:match?[match]:[],reason:match?'Verified the view count on the paired status.':'No visible view count.'};
    }
    if (cmd.source==='engagement')return readEngagement(cmd);
    if(cmd.source==='profile' && cmd.limit===1)return readProspect(cmd);
    if (cmd.source==='feed' && cmd.feed && job.managedRead) {
      // Wait out a transient overlay before starting. Never interact with
      // dialog controls or scroll the content behind them.
      const blocked=()=>shown(document,dialog+',[role="alertdialog"],[aria-modal="true"]').length;
      const untilClear=Math.min(Date.now()+3000,job.expires-2000);
      while(blocked() && Date.now()<untilClear){
        ensure();
        await wait(160);
      }
      const guard=()=>{
        ensure();
        if (blocked()) fail('[feed.dialog] X displayed a dialog. Left it untouched.');
      };
      guard();
      return CircleFeed.read(cmd,{site:'x',root:primary,guard,visible,expires:job.expires,log:job.log,
        collect:feedPosts,valid:X.itemOK});
    }
    const items = new Map();
    const result = (status,reason) => ({status,reason,items:[...items.values()]});
    let idle = 0, bytes = 0, recognized = false;
    // A busy account can have a nearly endless timeline. Leave time in the
    // shared daily run for the other sources and for approved delivery.
    const history = cmd.source === 'own' && cmd.since === 0;
    const maxBatches = history ? 500 : {feed:48, own:36, notifications:24, profile:10, following:80, followers:80}[cmd.source];
    try {
      for (let batch = 0; batch < maxBatches; batch++) {
        if (history && job.expires - Date.now() < 2500 && items.size) return result('ok','Partial X sample. Time limit reached.');
        ensure();
        if (shown(document,dialog).length) fail('Close the open X dialog, then refresh.');
        let seen = 0;
        for (const o of collect(cmd)) {
          if (!X.itemOK(o,cmd)) continue;
          recognized = true;
          if (o.date && Date.parse(o.date) < cmd.since) continue;
          const previous = items.get(o.id);
          if (previous?.text === o.text) {
            if (o.kind === 'own') Object.assign(previous,o);
            continue;
          }
          bytes += new TextEncoder().encode(JSON.stringify(o)).length + 1;
          if (bytes > 6800000) return result('ok','Partial X sample. Size limit reached.');
          if (!items.has(o.id)) seen++;
          items.set(o.id,o);
          if (items.size >= Math.min(500,cmd.limit)) {
            job.log.batch(items.size);
            return result('ok','Partial X sample. Item limit reached.');
          }
        }
        job.log.batch(items.size);
        if (shown(primary(),'[data-testid="emptyState"]').length) return result('ok','No more visible X items.');
        idle = seen ? 0 : idle+1;
        if (idle >= 3 && recognized) return result('ok','Visible X sample completed.');
        if (idle >= 6) return result('error','No verifiable X entries. Check the page layout or privacy settings.');
        await wait(550);
        ensure();
        // Background tabs can suspend the animation frames used for smooth scrolling.
        const before=window.scrollY;
        window.scrollBy({top:Math.min(520, Math.floor(innerHeight*0.65)), behavior:job.managedRead?'instant':'smooth'});
        job.log.scroll('scrollDown',window.scrollY-before);
        await wait(500);
      }
      return result('ok','Partial X sample. Scrolling limit reached.');
    } catch (e) {
      if (job.managedRead) items.clear();
      return result(readFailure(),X.clip(e.message,210));
    }
  }

  function fill(el, value) {
    ensure();
    if (!enabled(el) || el.readOnly || editorValue(el)) fail('X draft is missing or already in use.');
    el.focus();
    if (job.cmd.judgment===true && (document.activeElement!==el || !enabled(el) || editorValue(el)))
      fail('The X field changed while focusing.');
    insertText(el,value);
    if (job.cmd.judgment!==true && editorValue(el) !== value) fail('X editor text differs from the approval.');
  }
  function insertText(el,value) {
    if (el instanceof HTMLTextAreaElement) {
      Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype,'value').set.call(el,value);
      el.dispatchEvent(new Event('input',{bubbles:true}));
    } else if (el.isContentEditable && job.cmd.judgment===true &&
        (el.matches('.public-DraftEditor-content') || el.closest('.DraftEditor-root')) &&
        el.querySelector('[data-block="true"]')) {
      // execCommand splits multiline insertions into separate DOM edits.
      // Draft.js can reconcile a later line into the first block while the
      // earlier edits are still pending. Give its paste handler the whole
      // plain-text fragment once, without touching the system clipboard.
      const data=new DataTransfer();
      data.setData('text/plain',value);
      const paste=new ClipboardEvent('paste',{bubbles:true,cancelable:true,clipboardData:data});
      if(el.dispatchEvent(paste))fail('The X editor did not accept the paste. No second insertion attempted.');
    } else if (!el.isContentEditable || !document.execCommand('insertText',false,value)) {
      fail('X did not accept plain text.');
    }
  }
  // Draft.js puts the editable text in marked leaves, sometimes next to
  // a second, decorative rendering. Use those leaves only when they cover
  // the whole draft. React can temporarily leave real edits outside them.
  // Never look at cmd.body to decide what the editor says.
  function draftReadings(editor) {
    if (editor instanceof HTMLTextAreaElement) return {draft:editor.value,draftSource:'textarea'};
    const blocks=[],placeholders=new Set();
    let hasText=false, covered=true, auxiliary=false;
    function read(node,block=null,leaf=false) {
      if (node.nodeType===Node.TEXT_NODE) {
        const value=node.textContent;
        if(value && block && leaf) {block.push(value);hasText=true;}
        else if(value)covered=false;
        return value;
      }
      if (node.nodeType!==Node.ELEMENT_NODE || node.matches('[hidden],script,style')) return null;
      const style=getComputedStyle(node);
      if (style.display==='none' || style.visibility!=='visible') return null;
      // innerText includes clipped screen-reader labels and transparent
      // clones. A second reading containing those would misrepresent them
      // as part of the draft, even when the primary reading is clean.
      // clip-path also applies to static inline elements. innerText can
      // include these labels even though the entire painted area is gone.
      const clipped=style.clipPath==='inset(50%)' || style.contentVisibility==='hidden' ||
        ((style.position==='absolute' || style.position==='fixed') &&
          /^rect\(([^,]+), \1, \1, \1\)$/.test(style.clip));
      const label=node.matches('[contenteditable="false"]:is([role="tooltip"],[role="status"],[role="alert"],[aria-hidden="true"])') &&
        !node.matches('[data-text="true"],a,img') && !node.querySelector('[data-text="true"],a,img');
      if(node.matches('[inert],.public-DraftEditorPlaceholder-root') || style.opacity==='0' || clipped || label) {
        auxiliary=true;
        return null;
      }
      if(node.matches('[data-block="true"]')) {
        if(block)covered=false;
        block=[];
        blocks.push(block);
      }
      if(node.matches('[data-text="true"]'))leaf=true;
      if (node.tagName==='IMG') {
        // Preserve image-only emoji and repeated emoji. A decorative image
        // paired with its own text leaf represents a single glyph.
        if(node.alt && node.matches('[aria-hidden="true"],[role="presentation"]') &&
            [node.previousSibling,node.nextSibling].some(s=>
              s?.nodeType===Node.ELEMENT_NODE && s.matches('[data-text="true"]') &&
              rendered(s) && s.textContent===node.alt))return null;
        if(node.alt)covered=false;
        return node.alt;
      }
      if (node.tagName==='BR') {
        if(node.parentNode.childNodes.length===1){
          if(block && node.matches('[data-text="true"]'))placeholders.add(block);
          return '';
        }
        covered=false;
        return '\n';
      }
      const lines=[];
      let inline='';
      for (const child of node.childNodes) {
        const value=read(child,block,leaf);
        if (value===null) continue;
        if (child.nodeType===Node.ELEMENT_NODE && child.matches('[data-block="true"],div,p')) {
          if (inline) lines.push(inline);
          lines.push(value);
          inline='';
        } else inline+=value;
      }
      if (inline) lines.push(inline);
      return lines.join('\n');
    }
    const editorText=read(editor)??'';
    const useLeaves=covered && hasText;
    const draft=useLeaves ? blocks.map(parts=>parts.join('')).join('\n') : editorText;
    const result={draft,draftSource:useLeaves?'Draft.js text blocks':'editor DOM'};
    if(!auxiliary) {
      const alternate=editor.innerText;
      // Chromium renders a solitary placeholder <br> as a newline in
      // innerText. There is no editable character in that empty block.
      const emptyBreak=draft==='' && alternate==='\n' && editor.textContent==='' &&
        editor.querySelectorAll('br').length===1 && !editor.querySelector('img,a,[contenteditable="false"]');
      // InnerText counts an extra newline for each Draft.js empty block.
      // Explain only that exact difference using the observed block list.
      // Never collapse arbitrary whitespace or compare against the approval.
      const emptyBlocks=useLeaves && placeholders.size>0 &&
        blocks.map(b=>!b.length && placeholders.has(b)?'\n':b.join('')).join('\n')===alternate;
      if(!emptyBreak && !emptyBlocks && alternate!==draft)result.draftAlternate=alternate;
    }
    return result;
  }
  function editorValue(el) {
    if (job.cmd.judgment===true) return norm(draftReadings(el).draft);
    if (el instanceof HTMLTextAreaElement) return norm(el.value);
    // Draft.js represents paragraphs as distinct blocks, including blank lines.
    const blocks = all(el,'[data-block="true"]');
    return blocks.length ? norm(blocks.map(b => plain(b)).join('\n')) : text(el);
  }
  function composer() {
    const root = primary();
    const editor = one(shown(root, editorSelector).filter(el => !el.closest(article + ',' + dialog)));
    if (!editor) return null;
    for (let p = editor.parentElement; p && p !== root; p = p.parentElement) {
      if (shown(p,article).length) return null;
      if (shown(p,submitSelector).length === 1) return {panel:p,editor};
    }
    return null;
  }
  // The approval names a status, not a particular rendering of the
  // author's name, post text or reply heading. Ignore embedded quotes.
  function statusParent(url) {
    return one(timelinePosts(primary()).filter(node =>
      !node.closest('[data-testid="placementTracking"]') && !shown(node,special).length &&
      content(node,'a[href] time').some(t=>X.status(t.closest('a').href)===url)));
  }
  const audienceControls = '[data-testid="tweetAudienceSelector"],[data-testid="audienceSelector"],' +
    '[aria-label*="audience" i],[aria-label*="choose community" i],[aria-label*="choose a community" i]';
  const wording = s => norm(s).replace(/\s+/g,' ').replace(/[.!]$/,'').trim();
  const publicAudience = s => /^(?:(?:choose (?:an? )?audience|audience|post to)[.:,]?\s+)?(?:everyone|public)$/i.test(s);
  const idleCommunity = s => /^choose (?:a )?community$/i.test(s);
  const idleAudience = s => /^(?:choose (?:an? )?audience|audience)$/i.test(s);
  // The unselected community button is also on the ordinary home composer.
  // Never click it. Inspect the accessible AND visible values independently
  // so a stale aria-label cannot override a selected non-public destination.
  function audienceProblem(panel, proof=null) {
    const unknown = 'X could not verify the audience. Check the audience selector in the home composer.';
    const community = 'X shows a community selection or an open community picker. Check the home composer.';
    if (shown(panel,'[aria-label*="subscribers only" i],[aria-label*="circle only" i]').length)
      return 'X shows a subscribers-only or Circle-only audience.';
    if (shown(panel,special).length) return 'X shows a community or promoted post.';
    if (shown(panel,'[data-testid="scheduleIndicator"]').length) return 'X already has a scheduled post in the composer.';
    const controls = new Set(shown(panel,audienceControls));
    if (proof && (!controls.has(proof.control) || controlSignature(proof.control)!==proof.signature)) return unknown;
    if (shown(panel,'[data-community-id]:not([data-community-id=""])').length) return community;
    for (const n of shown(panel,buttonSelector)) {
      if (n.closest(editorSelector+',[data-testid="attachments"]')) continue;
      for (const value of [wording(n.getAttribute('aria-label')),wording(text(n))]) {
        if (/(?:subscribers only|followers only|circle only|^community$|^replying to )/i.test(value))
          return 'X shows a restricted audience or a reply in the home composer.';
        if (/^post to\b/i.test(value) || idleCommunity(value) || idleAudience(value)) controls.add(n);
      }
    }
    let publicChoice=false, needsPublicChoice=false;
    for (const n of controls) {
      const aria=wording(n.getAttribute('aria-label')), visible=wording(text(n));
      const picker=idleCommunity(aria)||idleCommunity(visible);
      const problem=picker ? community : unknown;
      if(n.matches('[aria-expanded="true"],[aria-pressed="true"],[aria-selected="true"],[aria-checked="true"],[data-state="open"]') ||
         shown(n,'[aria-selected="true"],[aria-pressed="true"],[aria-checked="true"],[data-selected="true"]').length) return problem;
      if (picker && shown(n,'img,[data-testid="communityIcon"]').length) return community;
      const values=[aria,visible,wording(n.getAttribute('aria-valuetext')),wording(n.getAttribute('title'))].filter(Boolean);
      if (values.some(v=>!publicAudience(v) && !idleAudience(v) && !idleCommunity(v))) return problem;
      if (proof?.control===n && proof.signature===controlSignature(n)) {
        publicChoice=true;
        continue;
      }
      if (values.some(publicAudience)) {
        publicChoice=true;
        continue;
      }
      if (!picker || !n.matches(buttonSelector)) return problem;
      // Some accounts have no audience selector at all. In that layout only
      // a clearly collapsed, unselected menu is equivalent to an idle tool.
      if (!n.matches('[aria-expanded="false"][aria-haspopup="menu"],[aria-expanded="false"][aria-haspopup="true"]') &&
          !(idleCommunity(aria) && !visible && shown(n,'svg').length===1 && !n.hasAttribute('title') &&
            !n.hasAttribute('aria-valuetext') && !n.hasAttribute('data-community-id')))
        needsPublicChoice=true;
    }
    if (needsPublicChoice && !publicChoice) return 'The community picker is visible but X did not confirm the default audience.';
    return '';
  }
  const mediaSelector = '[data-testid="attachments"] img,[data-testid="attachment"] img,[data-testid="mediaUpload"] img,'+
    '[aria-label="Media" i] img,[data-testid="tweetPhoto"] img,img[src^="blob:"]';
  // X may render the picture as a CSS background. Its transparent sibling
  // supplies the decoded dimensions. Require
  // the painted URL and loaded image to agree, within the same wrapper.
  function mediaImage(img){
    if(rendered(img))return true;
    if(!img.currentSrc || !rendered(img.parentElement) || getComputedStyle(img).opacity!=='0')return false;
    return [...img.parentElement.children].some(node=>node!==img && rendered(node) &&
      getComputedStyle(node).backgroundImage==='url("'+img.currentSrc+'")');
  }
  const previews = panel => all(panel,mediaSelector).filter(img=>!img.closest(editorSelector+',article,nav') && mediaImage(img));
  const publishedPhotos=node=>all(node,'[data-testid="tweetPhoto"] img').filter(img=>outsideQuote(img,node)&&mediaImage(img));
  // On X's painted preview the wrapper changes its name from "Media" to
  // the saved description. Don't look for labels outside this one picture.
  function imageDescription(img){
    const own=img.alt;
    const wrapper=img.parentElement?.closest('[aria-label]');
    if(!wrapper || !rendered(wrapper) || !one(all(wrapper,'img')) ||
       wrapper.matches('article,main,nav,form,button,a,[role="button"],[role="dialog"]') ||
       wrapper.querySelector(editorSelector+',textarea,article'))return own;
    const name=wrapper.getAttribute('aria-label');
    if(!name.trim() || /^(media|image|photo|preview)$/i.test(name))return own;
    if(own && !/^(media|image|photo)$/i.test(own))return own===name ? own : '';
    return name;
  }
  async function imageFile(chunks, hash) {
    if (!Array.isArray(chunks) || !chunks.length || chunks.length > 64) fail('Missing X artwork.');
    let size = 0;
    const bytes = chunks.map(chunk => {
      if (typeof chunk !== 'string' || chunk.length > 524288) fail('Invalid X image chunk.');
      const raw = atob(chunk);
      size += raw.length;
      if (size > 5242880) fail('X image exceeds the approved size limit.');
      return Uint8Array.from(raw,c => c.charCodeAt(0));
    });
    // The agent reviews the live attachment observation. Decode only the
    // bounded transfer and leave format and meaning to that decision.
    return new File(bytes,'circle.bin',{type:'application/octet-stream'});
  }
  const isDescription = el =>
      /^(?:\+?\s*alt|add (?:image )?description|add alt text|add a description|image description)$/i.test(label(el)) ||
      /^\+\s*alt$/i.test(text(el));
  const mediaPage=X.origin+'/compose/post/media';
  const altControls=panel=>shown(panel,buttonSelector+',a[href]').filter(el=>
    (!el.matches('a')||el.href===mediaPage) && isDescription(el));
  async function describeImage(edit,alt) {
    if(!edit)fail('No unique Add description control on X.');
    ensure();
    if(edit.matches('a')){
      if(edit.href!==mediaPage || edit.target && edit.target!=='_self' || job.initial!==X.origin+'/home')
        fail('Unexpected X image editor destination.');
      job.mediaRoute=mediaPage;
    }
    try {
      click(edit);
      const descriptionPanel=()=>location.href===job.mediaRoute ?
        dialog+',[aria-label="Edit image description" i]' : dialog;
      const field = await until(() => one(shown(document,'textarea')
        .filter(el => el instanceof HTMLTextAreaElement && el.closest(descriptionPanel()) &&
          /alt|description|describe|what.s in this (?:photo|image)/i.test([el.name,el.placeholder,el.getAttribute('aria-label'),el.dataset.testid,
            el.closest('[aria-label="Alt text" i]')?.getAttribute('aria-label'),...Array.from(el.labels||[],l=>text(l))].join(' ')))));
      if (!field) fail('Could not verify an X image description field.');
      fill(field,alt);
      const dlg = field.closest(descriptionPanel());
      const save=await until(() => one(shown(dlg,buttonSelector).filter(el =>
        enabled(el) && /^(?:save|done|apply)$/i.test(label(el)))));
      // Saving the description returns to the composer. The agent still
      // has to inspect the saved wording and approve the actual post.
      if(!save || !rendered(field) || !field.value.trim() || job.cmd.judgment!==true && field.value!==alt)
        fail('X changed the image description before Save.');
      click(save);
      if(!await until(()=>location.href===job.initial && !rendered(dlg)))fail('X did not return from the image description editor.');
    } finally {delete job.mediaRoute;}
  }
  // In agent mode the browser verifies attachment identity and field
  // presence. The agent sees the resulting descriptions in image order.
  const described=(img,alt)=>img && (job.cmd.judgment===true ? !!imageDescription(img).trim() : imageDescription(img)===alt);
  async function attach(panel, file, alt) {
    const input = one(all(panel,'input[type="file"]').filter(el =>
      !el.disabled && /image\/|\.png/i.test(el.accept)));
    if (!input || input.files.length || previews(panel).length) fail('No empty image upload control in the X composer.');
    const dt = new DataTransfer();
    dt.items.add(file);
    ensure();
    input.files = dt.files;
    input.dispatchEvent(new Event('change',{bubbles:true}));
    job.log.tool('upload','start');
    const preview = await until(() => {
      const img = one(previews(panel));
      return img?.complete && img.naturalWidth && img.currentSrc ? img : null;
    },10000);
    if (!preview) fail('No single uploaded X image. Found '+previews(panel).length+' previews, '+all(panel,'img[src^="blob:"]').length+' local images and '+altControls(panel).length+' description controls. The post remains unsent.');
    const src = preview.currentSrc;
    const edit=await until(()=>one(altControls(panel)));
    await describeImage(edit,alt);
    const saved = await until(() => {
      const img = one(previews(panel));
      return !shown(document,dialog).length && described(img,alt) && img.currentSrc === src &&
        img.complete && img.naturalWidth ? img : null;
    },6000);
    if (!saved) {
      const imgs=previews(panel),pic=one(imgs);
      fail('X did not show a saved image description. Previews '+imgs.length+
        ', matching source '+(pic?.currentSrc===src)+', decoded '+!!pic?.naturalWidth+
        ', description '+!!(pic && imageDescription(pic)) + ', dialogs '+shown(document,dialog).length+'.');
    }
    return () => saved === one(previews(panel)) && saved.currentSrc === src && described(saved,alt) &&
      saved.complete && !!saved.naturalWidth && (!input.files.length || (input.files.length === 1 && input.files[0] === file));
  }
  const pollRoot = '[data-testid="pollDetail"],[data-testid="pollEditor"],[data-testid="pollChoices"],[data-testid="removePollButton"],[data-testid="pollOptions"]';
  const pollInput = 'input[data-testid^="pollOption"],input[data-testid^="pollChoice"],input[name^="choice" i],input[placeholder^="choice" i],input[aria-label^="choice" i]';
  const videoSelector = 'video,[data-testid="videoPlayer"],[data-testid="videoComponent"]';
  const hasPoll = panel => shown(panel,pollRoot+','+pollInput).length>0;
  const hasMovie = panel => shown(panel,videoSelector).length>0;
  function reveal(el) {
    ensure();
    if(rendered(el) && !visible(el)) job.log.intoView(el);
    return el;
  }
  // Keep the poll duration fixed. The agent reads the saved choice wording.
  const pollFilled=(el,value)=>job.cmd.judgment===true ? !!el.value.trim() : el.value===value;
  function setControl(el,value) {
    const isSelect=el instanceof HTMLSelectElement;
    if(!enabled(reveal(el)) || el.readOnly || (!isSelect&&el.value)) fail('X poll field unavailable or already in use.');
    const proto=isSelect?HTMLSelectElement.prototype:HTMLInputElement.prototype;
    Object.getOwnPropertyDescriptor(proto,'value').set.call(el,value);
    el.dispatchEvent(new Event('input',{bubbles:true}));
    el.dispatchEvent(new Event('change',{bubbles:true}));
    if(isSelect ? el.value!==value : !pollFilled(el,value))fail('X changed or cleared a poll field.');
  }
  function lengthFields(panel) {
    const fields=shown(panel,'select');
    return ['day','hour','minute'].map(unit=>one(fields.filter(el=>{
      // X can wrap the select and the caption in a single nested label.
      // Reading the wrapper verbatim also reads every option.
      const refs=(el.getAttribute('aria-labelledby')||'').trim().split(/\s+/).filter(Boolean)
        .map(id=>document.getElementById(id)).filter(node=>node && panel.contains(node));
      const labels=new Set([...refs,...Array.from(el.labels||[])]);
      const caption=node=>{
        const copy=node.cloneNode(true);
        for(const child of copy.querySelectorAll('select,option,svg,[aria-hidden="true"]'))child.remove();
        return norm(copy.textContent);
      };
      const id=[el.name,el.id,el.dataset.testid,el.getAttribute('aria-label'),...Array.from(labels,caption)].filter(Boolean);
      const units=['day','hour','minute'].filter(key=>id.some(x=>
        new RegExp('(?:^|duration|length|[\\s_-])'+key+'s?$','i').test(norm(x))));
      return units.length===1 && units[0]===unit;
    })));
  }
  function oneDay(panel) {
    const fields=lengthFields(panel);
    return fields.every((f,i)=>f && !f.disabled && f.value===String(i===0?1:0));
  }
  async function configurePoll(panel,cmd) {
    const {Options,Question}=cmd.publish;
    if(!Question || !cmd.body.includes(Question) || !Array.isArray(Options) || Options.length<2 || Options.length>4)
      fail('The X poll question or choices are missing.');
    const pollToggle=one(shown(panel,buttonSelector).filter(b=>b.dataset.testid==='addPollButton'||/^(?:add (?:a )?poll|poll)$/i.test(label(b))));
    click(reveal(pollToggle));
    const choices=()=>shown(panel,pollInput);
    if(!await until(()=>choices().length>=2,3000))fail('X poll choices unavailable.');
    for(let i=0;i<Options.length;i++){
      if(choices().length===i){
        const add=one(shown(panel,buttonSelector).filter(b=>/^(?:addPollChoice|addPollOption|addPollOptionButton)$/.test(b.dataset.testid)||
          /^add (?:another )?(?:choice|option)$/i.test(label(b))));
        click(reveal(add));
        if(!await until(()=>choices().length===i+1,2000))fail('X did not add a poll choice.');
      }
      const field=choices()[i];
      if(!field||!/^text$/.test(field.type))fail('X poll choice unavailable.');
      setControl(field,Options[i]);
    }
    for(let i=0;i<3;i++){
      const field=lengthFields(panel)[i],wanted=String(i===0?1:0);
      if(!field)fail('Cannot verify the one-day X poll duration. Selects '+shown(panel,'select').length+
        ', identified '+lengthFields(panel).map(f=>f?'1':'0').join('')+'.');
      if(field.value!==wanted)setControl(field,wanted);
    }
    return ()=>!hasMovie(panel)&&!previews(panel).length&&oneDay(panel)&&
      choices().length===Options.length&&choices().every((el,i)=>pollFilled(el,Options[i])&&!el.disabled);
  }
  function upload(panel,files,video){
    const input=one(all(panel,'input[type="file"]').filter(el=>!el.disabled &&
      (video?/video\/|\.mp4/i:/image\/|\.png/i).test(el.accept)));
    if(!input||input.files.length||(!input.multiple&&files.length>1)||hasPoll(panel)||previews(panel).length||hasMovie(panel))
      fail('No matching empty X upload control.');
    const dt=new DataTransfer();
    for(const f of files)dt.items.add(f);
    ensure();
    input.files=dt.files;
    input.dispatchEvent(new Event('change',{bubbles:true}));
    job.log.tool('upload','start');
    return ()=>!input.files.length || (input.files.length===files.length && files.every((f,i)=>input.files[i]===f));
  }
  // Verify the actual decoded pixels in every slot before assigning ordered
  // alt text. X may expose blob previews in a different order from selection.
  async function matchesPNG(img,file) {
    const bitmap=await createImageBitmap(file);
    try{
      const w=bitmap.width,h=bitmap.height;
      if(img.naturalWidth!==w||img.naturalHeight!==h||w*h>5000000)return false;
      const canvas=document.createElement('canvas');canvas.width=w;canvas.height=h;
      const ctx=canvas.getContext('2d',{willReadFrequently:true});
      const pixels=source=>{ctx.clearRect(0,0,w,h);ctx.drawImage(source,0,0);return ctx.getImageData(0,0,w,h).data};
      const a=pixels(bitmap),b=pixels(img);
      for(let j=0;j<a.length;j++)if(a[j]!==b[j])return false;
      return true;
    }catch{return false}
    finally{bitmap.close()}
  }
  async function attachGallery(panel,files,assets) {
    if(files.length<2 || files.length>4 || files.length!==assets.length || files.some(f=>f.type!=='image/png'))
      fail('Expected two to four approved PNGs for X.');
    const intact=upload(panel,files,false);
    const imgs=await until(()=>{
      const v=previews(panel);
      return v.length===files.length&&v.every(p=>p.complete&&p.naturalWidth&&p.currentSrc)?v:null;
    },13000);
    if(!imgs)fail('X gallery failed to load all approved slides.');
    const sources=imgs.map(p=>p.currentSrc);
    const ready=count=>{
      const now=previews(panel);
      return intact()&&!hasPoll(panel)&&!hasMovie(panel)&&now.length===files.length&&now.every((img,i)=>
        img.complete&&img.naturalWidth&&img.currentSrc===sources[i]&&(i>=count||described(img,assets[i].Alt)));
    };
    for(let i=0;i<files.length;i++){
      if(!assets[i].Alt || !await matchesPNG(imgs[i],files[i]))fail('X gallery order or image content could not be verified.');
    }
    for(let i=0;i<files.length;i++){
      if(!ready(i))fail('X gallery changed during editing.');
      const controls=altControls(panel);
      // X may retain each completed ALT button, or remove it after Save.
      const edit=controls.length===files.length?controls[i]:
        controls.length===files.length-i?controls[0]:null;
      if(!edit)fail('Cannot identify individual X image descriptions.');
      await describeImage(reveal(edit),assets[i].Alt);
      if(!await until(()=>!shown(document,dialog).length&&ready(i+1),4500))fail('X did not verify a gallery description.');
    }
    return ()=>ready(files.length);
  }
  function hasVideoMeta(el) {
    return el && el.currentSrc && el.readyState>=1 && !el.error && Number.isFinite(el.duration) &&
      el.duration>0 && el.videoWidth>0 && el.videoHeight>0;
  }
  async function attachMovie(panel,files) {
    if(files.length!==1 || files[0].type!=='video/mp4')fail('X needs one verified MP4.');
    const probe=document.createElement('video');
    probe.muted=true;probe.preload='metadata';
    const local=URL.createObjectURL(files[0]);
    try{
      probe.src=local;
      if(!await until(()=>hasVideoMeta(probe),5000))fail('Unreadable approved video.');
      job.movie={width:probe.videoWidth,height:probe.videoHeight,duration:probe.duration};
    }finally{probe.removeAttribute('src');probe.load();URL.revokeObjectURL(local)}
    const intact=upload(panel,files,true);
    // X paints a local preview while the upload is still pending. Do not
    // latch the first video element or allow the planner to submit early.
    let bound=null,src='',since=0,reason='';
    const problem=()=>{
      if(!intact() || hasPoll(panel))return 'The X upload selection changed.';
      // The character-count ring outside the attachment also has the
      // progressbar role. Only media progress belongs to this upload.
      const uploadBusy=shown(panel,'[data-testid="uploadingMedia"],[aria-busy="true"]').length ||
        shown(panel,'[role="progressbar"]').some(el=>el.closest('[data-testid="attachments"],[data-testid="attachment"],[data-testid="mediaUpload"],[data-testid="videoPlayer"]') ||
          /upload|processing|video/i.test(label(el)));
      if(uploadBusy)return 'X did not finish processing the video.';
      const video=one(shown(panel,'video'));
      if(!hasVideoMeta(video))return 'No unique X video preview with loaded metadata.';
      if(previews(panel).some(img=>!video.poster || img.currentSrc!==video.poster || !video.parentElement.contains(img)))
        return 'Unexpected picture beside the X video.';
      if(video.videoWidth!==job.movie.width || video.videoHeight!==job.movie.height ||
          Math.abs(video.duration-job.movie.duration)>=.25)return 'X video dimensions or duration changed.';
      if(video!==bound || video.currentSrc!==src)return 'X replaced the video preview.';
      return '';
    };
    if(!await until(()=>{
      const el=one(shown(panel,'video'));
      if(el!==bound || el?.currentSrc!==src){bound=el;src=el?.currentSrc;since=0;}
      reason=problem();
      if(reason){since=0;return false;}
      if(!since)since=Date.now();
      return Date.now()-since>=500;
    },35000))fail(reason||'The X video preview did not stabilize.');
    return ()=>{const issue=problem();if(issue)fail(issue);return true;};
  }
  function richReceipt(node,publish){
    const photos=publishedPhotos(node),movies=content(node,videoSelector);
    const polls=content(node,'[data-testid="cardPoll"],[data-testid="poll"],[data-testid="pollResults"],[data-testid="card.wrapper"]');
    if(publish.Kind==='gallery')return !movies.length && !polls.length &&
      photos.length===publish.Assets.length && photos.every((img,i)=>imageDescription(img)===publish.Assets[i].Alt && img.complete && img.naturalWidth);
    if(publish.Kind==='video'){
      const el=one(movies);
      return !photos.length&&!polls.length&&hasVideoMeta(el)&&Math.abs(el.duration-job.movie.duration)<1 &&
        Math.abs(el.videoWidth/el.videoHeight-job.movie.width/job.movie.height)<.03;
    }
    if(publish.Kind==='poll' && !photos.length && !movies.length){
      const root=one(polls.filter(el=>!polls.some(other=>other!==el&&other.contains(el))));
      if(!root)return false;
      const labels=shown(root,'[data-testid^="pollOption"],[role="radio"],[data-testid="pollChoice"],[data-testid="pollResult"],[data-testid^="cardPollOption"],label,[role="button"],button');
      const rows=labels.filter(el=>!labels.some(other=>other!==el&&other.contains(el)));
      return rows.length===publish.Options.length && rows.every((el,i)=>
        text(el)===publish.Options[i] || shown(el,'span').some(span=>text(span)===publish.Options[i]));
    }
    return false;
  }
  async function submit(check,settleMs=0) {
    ensure();
    if (job.sent || !check()) fail('The X draft or target has changed.');
    const allowed = await chrome.runtime.sendMessage({op:'permit',id:job.cmd.id});
    ensure();
    // The permit can arrive while X is rebuilding a reply. Only wait for a
    // verified replacement, then recheck synchronously before the one click.
    if (allowed!==true) fail('X permission refused or the page changed.');
    let control=check();
    if (settleMs && !control) {
      await until(check,settleMs);
      ensure();
      control=check();
    }
    if (!enabled(control)) fail('X permission refused or the page changed.');
    // From here on interruption or a lost receipt must never trigger a retry.
    job.sent = true;
    job.sentAt = Date.now();
    control.click();
    job.log.clicked();
  }
  function newOwn(cmd, old) {
    const matches = [];
    for (const node of timelinePosts(primary()).filter(visible)) {
      const item = readPost(node,cmd.body);
      if (!item || item.profile !== cmd.account || item.url === cmd.url || old.has(item.url) ||
          item.text !== cmd.body || node.closest('[aria-busy="true"]') || Date.parse(item.date) < job.started - 60000) continue;
      if (job.view && item.url !== job.view) continue;
      if (cmd.kind === 'post') {
        if (cmd.publish) {
          if(!richReceipt(node,cmd.publish))continue;
        } else {
          const photo = one(publishedPhotos(node));
          if (!photo || imageDescription(photo) !== cmd.altText || !photo.complete || !photo.naturalWidth) continue;
        }
      } else {
        // Require the inspected parent to still be present directly above its
        // new response. The same text in a different conversation is no receipt.
        const thread = timelinePosts(primary());
        const target = statusParent(cmd.url);
        if (!target || thread.indexOf(target) + 1 !== thread.indexOf(node)) continue;
      }
      matches.push(item.url);
    }
    return one(matches);
  }
  function toastLinks(cmd) {
    return shown(document, '[data-testid="toast"] a[href],[role="alert"] a[href],[role="status"] a[href],[aria-live="polite"] a[href]').filter(a => {
      const url = X.status(a.href);
      return visible(a) && url && url.startsWith(cmd.account+'/status/') && url !== cmd.url &&
        /^view(?: post| reply)?$/i.test(label(a)) && !a.target && !a.download && !a.closest(article);
    });
  }
  // An embedded link in the body is not the article's status URL. Ignore
  // conflicting author headers, including on the apparent parent.
  function evidenceStatus(node) {
    const url=one(content(node,'a[href] time').filter(t=>!t.closest('[data-testid="tweetText"]'))
      .map(t=>X.status(t.closest('a').href)).filter(Boolean));
    if (!url) return null;
    const headers=content(node,'[data-testid="User-Name"]');
    const profile=unique(shown(one(headers),'a[href]').map(a=>X.profile(a.href)));
    if (headers.length && (!profile || !url.startsWith(profile+'/status/'))) return null;
    return {url,profile};
  }
  // Only a conversation can attest to the parent. Profile and search
  // timelines routinely put unrelated statuses next to one another.
  function replyReceipt(cmd,here,link,node,previous,parent) {
    // A reply seen on a profile, search or Replies timeline is only a lead.
    // Require the managed tab to be the exact parent status or the candidate
    // status permalink before binding a receipt to the approved thread.
    const pageStatus=X.status(location.href);
    if (!parent || !pageStatus || pageStatus!==here || (here!==cmd.url && here!==link)) return '';
    const relation=node.getAttribute('data-in-reply-to-status-id');
    if (relation!==null) return relation===cmd.url.split('/').at(-1) ? cmd.url : '';
    const group='section,[role="region"],[role="list"]';
    if (previous!==parent || parent.closest(group)!==node.closest(group)) return '';
    // An intervening heading can start a recommendations stream even
    // inside the same timeline section.
    const divider=shown(primary(),'h1,h2,h3,[role="heading"]').some(el=>
      !el.closest(article) && (parent.compareDocumentPosition(el)&Node.DOCUMENT_POSITION_FOLLOWING) &&
      (node.compareDocumentPosition(el)&Node.DOCUMENT_POSITION_PRECEDING));
    return divider ? '' : cmd.url;
  }
  // X accepts a literal @handle in its composer. On a published reply the
  // handle must actually link to the approved profile inside the reply text.
  function observedReferral(cmd,root,value,published=false) {
    if (!root || !cmd.referral) return null;
    const anchors=all(root,'a[href]').filter(a=>
      !text(a).startsWith('#') || !X.url(a.href)?.pathname.startsWith('/hashtag/'));
    const anchor=one(anchors);
    if (!X.referralMatches(cmd,anchor ? value.toLowerCase() : value)) return null;
    const name=value.match(/@([a-z0-9_]+)/i)?.[1].toLowerCase();
    if (!name || name!==cmd.referral.name || X.profile('/'+name)!==cmd.referral.profile) return null;
    if (!anchors.length && !published) return {name,profile:X.profile('/'+name)};
    if (!rendered(anchor) || X.profile(anchor.href)!==cmd.referral.profile) return null;
    if (text(anchor).toLowerCase()!=='@'+name) {
      // Some renderings leave the @ immediately outside the link.
      const before=document.createRange();
      before.selectNodeContents(root);
      before.setEndBefore(anchor);
      if (text(anchor).toLowerCase()!==name || !before.toString().endsWith('@')) return null;
    }
    return {name,profile:X.profile(anchor.href)};
  }
  // Capture evidence on any page the agent has chosen. Preserve the actual
  // text and permalink of leads even when we cannot establish their parent.
  function ownEvidence(cmd,verifying=false) {
    const agentic=cmd.agentic===true && cmd.judgment===true;
    const own=[], links=new Set(toastLinks(cmd).map(a=>X.status(a.href))), leads=new Map();
    const posts=timelinePosts(primary()), target=cmd.kind==='comment' && statusParent(cmd.url);
    const parent=target && evidenceStatus(target)?.url===cmd.url ? target : null;
    const here=X.status(location.href), rows=posts.map((node,i)=>({node,i,onScreen:verifying && visible(node)}));
    // Virtualized timelines can keep many older entries in the DOM. Make
    // scrolling reveal fresh links while retaining the original DOM order
    // for the parent check and the composer's pre-click snapshot.
    if (verifying) rows.sort((a,b)=>Number(b.onScreen)-Number(a.onScreen));
    for (const {node,i} of rows) {
      if (node.closest('[aria-busy="true"],[data-testid="placementTracking"]') ||
          restricted(node) || shown(node,special).length) continue;
      const {url:link,profile}=evidenceStatus(node) || {};
      if (!link || link===cmd.url || !link.startsWith(X.origin+'/')) continue;
      links.add(link);
      const item=readPost(node,null,false,cmd);
      if (!item || !agentic && (item.profile!==cmd.account || !item.public || item.url!==link)) {
        if (verifying && profile===cmd.account) {
          const excerpt=plain(one(content(node,'[data-testid="tweetText"]')),null);
          if (excerpt) leads.set(link,{url:link,text:X.clip(excerpt,500),detail:'Incomplete status. Inspect the permalink.'});
        }
        continue;
      }
      const photos=publishedPhotos(node);
      const movies=content(node,videoSelector);
      const polls=content(node,'[data-testid="cardPoll"],[data-testid="poll"],[data-testid="pollResults"]');
      // A thread continuation must be verified on a concrete status page.
      // The author's Replies timeline can expose the same child text and
      // relation marker, but it does not prove the parent conversation.
      const parentReceipt=agentic ? '' : (cmd.thread && !X.status(location.href) ? '' :
        replyReceipt(cmd,here,link,node,posts[i-1],parent));
      const referral=cmd.referral && observedReferral(cmd,one(content(node,'[data-testid="tweetText"]')),item.text,true);
      const receipt=agentic ? '' : (verifying && cmd.referral && !referral ? '' : parentReceipt);
      const detail=['Published '+item.date];
      if (cmd.referral) detail.push(referral ? 'Tagged @'+referral.name+' ('+referral.profile+')' : 'Referral link unconfirmed');
      const relation=node.getAttribute('data-in-reply-to-status-id');
      if (parentReceipt) detail.push('Reply below '+parentReceipt);
      else if (/^\d{1,22}$/.test(relation)) detail.push('Reply to status ID '+relation);
      if (photos.length) detail.push(photos.length+' image(s) '+photos.map(imageDescription).join(' | '));
      if (movies.length) detail.push('Video');
      if (polls.length) detail.push('Poll '+text(polls[0]));
      const row={url:link,receipt,text:item.text,detail:X.clip(detail.join('. '),800)};
      if (referral) row.referral=referral;
      own.push(row);
      if (verifying && cmd.kind==='comment' && !receipt) {
        leads.set(link,{url:link,text:item.text,detail:row.detail+(parentReceipt?'':'. Parent unconfirmed.')});
      }
    }
    const urls=[...links].slice(0,8);
    return {own,links:urls,leads:urls.map(url=>leads.get(url)).filter(Boolean)};
  }
  function currentStatusEvidence(cmd) {
    const url=X.status(location.href);
    if (!url || url===cmd.url || !url.startsWith(cmd.account+'/status/')) return null;
    const thread=timelinePosts(primary());
    const parent=cmd.kind==='comment' && statusParent(cmd.url);
    for (const node of thread) {
      if (node.closest('[aria-busy="true"],[data-testid="placementTracking"]') || restricted(node) || shown(node,special).length) continue;
      const item=readPost(node,null,false,cmd);
      if (!item || item.profile!==cmd.account || item.public!==true || item.url!==url) continue;
      if (cmd.kind==='comment') {
        const index=thread.indexOf(node);
        const receipt=replyReceipt(cmd,url,url,node,index>0?thread[index-1]:null,parent);
        const detail=['Published '+item.date];
        if (receipt) detail.push('Reply below '+receipt);
        return {url,receipt:receipt||'',text:item.text,detail:X.clip(detail.join('. '),800)};
      }
      const detail=['Published '+item.date];
      if (content(node,videoSelector).length) detail.push('Video');
      if (publishedPhotos(node).length) detail.push(publishedPhotos(node).length+' image(s)');
      return {url,receipt:cmd.kind==='post'?'':cmd.url,text:item.text,detail:X.clip(detail.join('. '),800)};
    }
    return null;
  }
  function deliveryEvidence(cmd) {
    const empty={candidates:[],links:[]};
    if (cmd?.judgment!==true || cmd.agentic!==true || cmd.type!=='execute' ||
        !X.route(cmd) || interrupted || document.hidden) return empty;
    if (cmd.kind==='follow') {
      const view=followView(cmd);
      if (!view?.node || !visible(view.node))return empty;
      return {candidates:[{url:cmd.profile,receipt:'',text:label(view.node)||view.state||'unknown',
        detail:'Current relationship control for '+handle(cmd.profile)+'.'}],links:[]};
    }
    const {own,links,leads}=ownEvidence(cmd,true);
    // Reply rows remain agent-visible as leads until the same observation
    // proves their approved parent. Only then can a row enter the candidate
    // set. The agent still owns the final receipt decision.
    const candidates=cmd.kind==='comment' && !cmd.agentic ? own.filter(row=>row.receipt===cmd.url) : own;
    const current=currentStatusEvidence(cmd);
    if (current && (cmd.kind!=='comment' || current.receipt===cmd.url) &&
        !candidates.some(row=>row.url===current.url && row.text===current.text)) candidates.push(current);
    // X keeps a first-party “View post” link in the success toast while the
    // profile timeline is still hydrating. Treat that visible provider link as
    // a receipt candidate. It is scoped to the paired account, status route,
    // and exact approved body, so it cannot turn an unrelated link into proof.
    for (const link of toastLinks(cmd)) {
      const url=X.status(link.href);
      if (!url || !url.startsWith(cmd.account+'/status/') || candidates.some(row=>row.url===url)) continue;
      if (cmd.kind==='comment' && X.status(location.href)!==url) continue;
    }
    return leads.length ? {candidates:candidates.slice(0,8),links,leads} : {candidates:candidates.slice(0,8),links};
  }
  function composerEvidence(cmd,box,typed) {
    if (cmd.judgment!==true) return;
    const {own,links}=ownEvidence(cmd);
    const data={draft:null,enteredByCircle:typed,insertions:job.insertions,own:[],links};
    if (box?.editor) {
      const {editor}=box;
      if(cmd.kind==='comment'){
        const target=statusParent(cmd.url);
        const item=target && readPost(target,'',false,cmd);
        if(item?.public && item.url===cmd.url){
          const {form,formLinks,formLabels}=JSON.parse(replyContext(target,box,true));
          data.parent={url:item.url,profile:item.profile,text:Array.from(item.text.trim()).slice(0,500).join(''),
            form,formLinks,formLabels};
        }
      }
      Object.assign(data,draftReadings(editor));
      // Check only the editor. X renders its own "Replying to @..." heading
      // next to this field, independently of any mention in the approved text.
      if (cmd.judgment!==true && !cmd.referral && /[@＠]/u.test(data.draft+(data.draftAlternate||'')))
        fail('The X draft contains an unapproved mention.');
      if (cmd.referral && data.draft.trim()) {
        data.referral=observedReferral(cmd,editor,data.draft);
        if (cmd.judgment!==true && (!data.referral || data.draftAlternate && /[@＠]/u.test(data.draftAlternate) &&
            !X.referralMatches(cmd,data.draftAlternate.toLowerCase()))
          ) fail('The X reply no longer contains exactly the approved referral handle.');
      }
      const anchors=shown(editor,'a[href]');
      if(anchors.length)data.draftLinks=anchors.map(a=>{
        const link={label:a.innerText,destination:a.href};
        if (/^https:\/\/t\.co\//i.test(a.href))
          link.expanded=[a.title,a.getAttribute('aria-label')].find(v=>/^https:\/\/[^\s]+$/i.test(v));
        return link;
      });
    }
    if (box?.panel) {
      if (cmd.publish?.Kind==='poll') {
        // X puts the question in the main editor alongside any caption.
        const choices=shown(box.panel,pollInput).map(el=>el.value);
        if (choices.length) data.poll=[data.draft,...choices];
      }
      const photos=previews(box.panel);
      if (photos.length) data.imageDescriptions=photos.map(imageDescription);
      if (hasMovie(box.panel)) data.video=true;
      data.audience={controls:shown(box.panel,audienceControls).map(controlSignature).slice(0,12),
        observed:audienceProblem(box.panel,null)||''};
      data.attachment={present:!!(photos.length||hasMovie(box.panel)||hasPoll(box.panel)),
        imageDescriptions:photos.map(imageDescription),video:hasMovie(box.panel),
        poll:hasPoll(box.panel),secondDraft:shown(box.panel,'[data-testid="tweetTextarea_1"]').length>0,
        quote:shown(box.panel,'[data-testid="quoteTweet"]').length>0,
        fileInputs:all(box.panel,'input[type="file"]').filter(e=>e.files.length).length,
        duration:lengthFields(box.panel).map(el=>el?.value||''),
        selects:shown(box.panel,'select').map(el=>el.value)};
    }
    for (const row of own) {
      data.own.push(row);
      if (data.own.length>8 || JSON.stringify(data).length>19950) {
        data.own.pop();
        data.truncated=true;
        break;
      }
    }
    const value=JSON.stringify(data);
    if (value.length>20000) fail('The complete X draft could not be shown to the publishing agent.');
    return value;
  }
  const controlSignature=n=>JSON.stringify([wording(text(n)),wording(n.getAttribute('aria-label')),
    n.getAttribute('title'),n.getAttribute('aria-valuetext'),n.getAttribute('data-community-id')]);
  // Resolve only the original post composer in the signed-in Home column.
  // A changed test ID can be replaced by an accessible name, never by an
  // arbitrary textbox or a button on someone else's post.
  function homeBox() {
    const root=primary();
    const candidates=shown(root,editorSelector+',[role="textbox"][contenteditable="true"],textarea').filter(e=>
      !e.closest(article+','+dialog+',aside,nav,[role="search"],[data-testid="attachments"]') &&
      (e.matches(editorSelector) || /^(?:post text|post content|what.s happening(?:\s+now)?\??|(?:write|compose|create) (?:a |your )?(?:new )?post)$/i.test(
        wording(e.getAttribute('aria-label')||e.getAttribute('data-placeholder')||e.placeholder))));
    const editor=one(candidates);
    if(!editor)return null;
    for(let panel=editor.parentElement;panel&&panel!==root;panel=panel.parentElement){
      if(shown(panel,article).length)return null;
      const buttons=shown(panel,buttonSelector).filter(b=>!b.closest('a,nav,'+dialog) &&
        (b.matches(submitSelector) || b.dataset.testid==='tweetButton' ||
         publishButton(b,false)));
      if(buttons.length===1)return {panel,editor,button:buttons[0]};
      if(buttons.length>1)return null;
    }
    return {editor};
  }
  function publishButton(button,reply) {
    const re=reply?/^(?:reply|send reply|post (?:your )?reply)$/i:/^(?:post|publish post|post now)$/i;
    return re.test(wording(label(button))) && (!text(button)||re.test(wording(text(button))));
  }
  const sameBox=(a,b)=>a?.panel===b?.panel && a?.editor===b?.editor && a?.button===b?.button;
  const selectionMenu='[role="menu"],[role="listbox"]';
  function audienceInspector(panel) {
    return one(shown(panel,audienceControls).filter(b=>b.matches(buttonSelector) && enabled(b) &&
      !b.closest('a') && !b.matches('[aria-expanded="true"],[aria-pressed="true"],[aria-selected="true"]') &&
      (b.hasAttribute('aria-haspopup')||b.hasAttribute('aria-controls')) &&
      [wording(b.getAttribute('aria-label')),wording(text(b))].filter(Boolean).every(v=>idleAudience(v)||idleCommunity(v))));
  }
  function audienceReading(menu) {
    const option=one(shown(menu,'[role="menuitemradio"][aria-checked="true"],[role="option"][aria-selected="true"]'));
    if(!option)return false;
    const values=[wording(option.getAttribute('aria-label')),wording(text(option))].filter(Boolean);
    return values.length>0 && values.every(publicAudience);
  }
  async function guidedPost(cmd,file,files,old) {
    const format=cmd.publish?.Kind||'image';
    const judgment=cmd.judgment===true;
    const choose=globalThis.CirclePublisher.choose;
    let bound=null, typed=false, mediaOK=null, proof=null, inspected=false, waits=0;
    let verifiedAudience;
    function checkDraft(box) {
      if(bound && !sameBox(box,bound)) fail('X replaced the approved composer.');
      if(shown(document,dialog+','+selectionMenu).length) fail('Another X window is open.');
      const {editor,panel}=box||{};
      if(!editor)return;
      if(!judgment && editorValue(editor)!==(typed?cmd.body:''))fail('The X editor contains a different draft.');
      if(!panel)return;
      if(!judgment && shown(panel,'[data-testid="tweetTextarea_1"],[data-testid="quoteTweet"]').length)
        fail('X has a second draft or a quote in this composer.');
      if(!judgment && !mediaOK && (previews(panel).length||hasMovie(panel)||hasPoll(panel)||all(panel,'input[type="file"]').some(e=>e.files.length)))
        fail('Existing media in the X composer.');
      if(!judgment && mediaOK && !mediaOK())fail('X changed the approved attachment.');
      if(!judgment)for(const node of timelinePosts(primary())){
        const item=readPost(node,cmd.body);
        if(item?.profile===cmd.account && item.text===cmd.body)fail('A matching X post is already visible.');
      }
    }
    function observe() {
      ensure();
      const box=homeBox();
      checkDraft(box);
      const {editor,panel,button}=box||{};
      const populated=judgment ? !!editor && !!editorValue(editor) : typed;
      const options=[];
      const add=(action,label,node)=>options.push({action,label,node});
      const info=['X Home. Paired signed-in account verified. Approved destination is the unchanged account default.'];
      let problem='';
      if(!editor){
        problem='No unique original post editor is visible.';
        if(scrollY>0)add('scroll','Reveal the home composer at the top of the timeline.');
      }else if(!visible(editor) && !populated){
        add('scroll','Reveal the inline post editor.',editor);
      }else if(!panel){
        problem='The editor is present but composing controls have not appeared yet.';
        if(!bound && document.activeElement!==editor)add('focus','Focus the inline post editor to reveal controls.',editor);
      }else{
        const busy=shown(panel,'[aria-busy="true"]').length>0;
        const fingerprint=JSON.stringify(shown(panel,audienceControls).map(controlSignature));
        if(bound && verifiedAudience!==fingerprint)fail('The X audience controls changed during publishing.');
        problem=busy?'X is still preparing the composer.':judgment?'':audienceProblem(panel,proof);
        if(!bound && !problem)verifiedAudience=fingerprint;
        const controls=shown(panel,buttonSelector).filter(b=>!b.closest('[contenteditable="true"]')).slice(0,12);
        info.push('Visible controls: '+controls.map(b=>X.clip(label(b),60)+(enabled(b)?'':' (disabled or offscreen)')).join(' | '));
        if(!busy && !bound && !inspected && !proof && audienceInspector(panel))
          add('inspect','Read current audience selection without making a change.',audienceInspector(panel));
        if(!problem || judgment){
          info.push('Audience verified for account default. Text '+(populated?(judgment?'present. Compare wording.visible with wording.approved. Check own posts for duplicates':'verified'):'empty')+
            '. Approved '+format+' '+(mediaOK?(judgment?'attached. Check wording.visibleMedia against wording.approvedMedia':'attached and verified'):'needed')+'.');
          if(!populated && !typed && visible(editor) && !editor.matches('[aria-disabled="true"]')){
            add('type','Enter exact approved text in the empty post editor.',editor);
            if(!bound && document.activeElement!==editor)add('focus','Expand the inline editor to expose more tools.',editor);
          }
          const canAttach=format==='poll' ? controls.some(b=>b.dataset.testid==='addPollButton'||/^(?:add (?:a )?poll|poll)$/i.test(label(b))) :
            all(panel,'input[type="file"]').some(f=>!f.disabled);
          if(!mediaOK && canAttach)add('attach','Prepare and verify the approved '+format+' package in this composer.',panel);
          if(populated && mediaOK){
            if(!visible(button))add('scroll','Bring the composer Post button into view.',button);
            else if(enabled(button) && publishButton(button,false))
              add('submit',judgment?'Submit once if the visible draft matches and this has not been posted.':
                'Verified account, audience, text and full media match. Submit this exact post once.',button);
            else problem='The Post button is not ready.';
          }
        }
      }
      if(problem)info.push(problem);
      if(waits<3 || judgment && options.some(o=>o.action==='submit'))
        add('wait','Wait briefly and read the full updated composer.');
      if(!options.length)fail(problem||'The X composer did not become ready.');
      return {box,options,summary:info.join(' '),problem,evidence:composerEvidence(cmd,box,typed)};
    }
    for(let i=0;i<16;i++){
      const before=observe();
      const decision=await choose(cmd,before.summary,before.options,before.evidence,before.problem);
      const after=observe();
      if(decision.action==='wait'){waits++;await wait(600);job.log.tool('wait');continue;}
      const live=after.options.find(o=>o.action===decision.action && o.node===decision.node);
      if(!live || !sameBox(after.box,before.box) || before.summary!==after.summary || before.evidence!==after.evidence) {
        if(decision.action==='submit') fail('The X composer changed before the final click.');
        continue;
      }
      const {editor,panel}=after.box||{};
      switch(live.action){
        case 'scroll':
          if(live.node)job.log.intoView(live.node);
          else {
            const before=window.scrollY;
            window.scrollTo({top:0,behavior:'instant'});
            job.log.scroll('scrollUp',window.scrollY-before);
          }
          break;
        case 'focus':editor.focus();break;
        case 'inspect':{
          inspected=true;
          const picker=live.node, initial=controlSignature(picker);
          const prior=new Set(shown(document,selectionMenu));
          click(picker);
          const menu=await until(()=>one(shown(document,selectionMenu).filter(el=>!prior.has(el)&&
            ((el.id && picker.getAttribute('aria-controls')===el.id) ||
             (!picker.getAttribute('aria-controls') && picker.getAttribute('aria-expanded')==='true')))),2000);
          if(!menu)fail('X did not expose a verifiable audience menu.');
          const marked=audienceReading(menu);
          job.log.tool('inspect');
          const close={action:'close',label:'Close the inspected audience menu without selecting any entry.'};
          const chosen=await choose(cmd,'Paired X home composer. Read-only inspection found '+
            (marked?'one selected public audience.':'no verified default audience. No selection is authorized.'),[close],after.evidence);
          ensure();
          if(chosen!==close||!rendered(menu)||!panel.contains(picker)||!sameBox(homeBox(),after.box)||
            picker.getAttribute('aria-expanded')==='false'||controlSignature(picker)!==initial||marked!==audienceReading(menu))
            fail('The audience picker changed during inspection.');
          click(picker);
          if(!await until(()=>!rendered(menu),1600))fail('The X audience could not be verified.');
          job.log.tool('close');
          if(!marked)fail('The X audience could not be verified.');
          proof={control:picker,signature:initial};
          break;
        }
        case 'type':
          bound=after.box;
          fill(editor,cmd.body);
          job.insertions++;
          typed=true;
          break;
        case 'attach':
          bound=after.box;
          if(format==='poll')mediaOK=await configurePoll(panel,cmd);
          else if(format==='gallery')mediaOK=await attachGallery(panel,files,cmd.publish.Assets);
          else if(format==='video')mediaOK=await attachMovie(panel,files);
          else mediaOK=await attach(panel,file,cmd.altText);
          break;
        case 'submit':{
          for(const a of toastLinks(cmd))old.add(X.status(a.href));
          const validate=()=>{
            const current=observe();
            return sameBox(current.box,bound) && current.summary===after.summary && current.evidence===after.evidence &&
              current.options.find(o=>o.action==='submit' && o.node===live.node)?.node;
          };
          await submit(validate);
          return;
        }
        default:fail('Unsupported X publishing choice.');
      }
      if(live.action!=='inspect')job.log.tool(live.action);
      await wait(120);
    }
    fail('The X publishing agent reached its step limit.');
  }
  // On a status page X may show a collapsed editor, an accessible name,
  // split the recipient over multiple controls, or omit the heading entirely.
  // Never resolve a reply from an arbitrary textbox or an @ in a tweet.
  function replyBox(target) {
    const root=primary();
    const editors=shown(root,editorSelector+',[role="textbox"][contenteditable="true"],textarea').filter(e=>
      !e.closest(article+','+dialog+',aside,nav,[role="search"],[data-testid="attachments"]') &&
      (e.matches(editorSelector) || /^(?:(?:(?:add|post|write|compose|send) (?:your |a )?|your )?reply|reply text|post text|reply to @\w+)$/i.test(
        wording(e.getAttribute('aria-label')||e.getAttribute('data-placeholder')||e.placeholder))));
    if(editors.length>1)fail('More than one X reply editor is open.');
    const editor=one(editors);
    if(!editor)return null;
    const before=timelinePosts(root).filter(n=>n.compareDocumentPosition(editor)&Node.DOCUMENT_POSITION_FOLLOWING);
    if(before.at(-1)!==target){
      // Show the existing conversation to the model even when a different
      // post sits between the target and a reply field.
      if(job.cmd.judgment===true)return null;
      fail('The X reply editor does not follow the approved original.');
    }
    // Include a heading just outside the immediate input/button wrapper.
    let scope=editor, panel, button;
    for(let p=editor.parentElement;p && p!==root;p=p.parentElement){
      if(shown(p,article).length)break;
      scope=p;
      const buttons=shown(p,buttonSelector).filter(b=>!b.closest('a,nav,[contenteditable="true"]') &&
        (b.matches(submitSelector) || b.dataset.testid==='tweetButton' || publishButton(b,true)));
      if(buttons.length>1)fail('More than one X submit control is visible.');
      if(buttons.length===1 && !panel){panel=p;button=buttons[0];}
    }
    return {editor,panel,button,scope};
  }
  // Give the model observations, never a recipient verdict. Keep labels
  // and their link destinations separate and exclude all editable text.
  function replyContext(target,box,expanded) {
    const compact=(s,n)=>Array.from(norm(s).replace(/\s+/g,' ')).slice(0,n).join('');
    const header=content(target,'[data-testid="User-Name"]')[0];
    const body=content(target,'[data-testid="tweetText"]')[0];
    const observation={author:compact(text(header),96)};
    const post=compact(plain(body),expanded?440:225);
    if(!box)return JSON.stringify({...observation,post});
    const {scope,editor,button}=box;
    observation.buttonState=!button?'absent':!visible(button)?'offscreen':enabled(button)?'enabled':'disabled';
    const skip='[contenteditable]:not([contenteditable="false"]),[role="textbox"],textarea,input,script,style,[data-testid="attachments"]';
    const refs=new Set(), labels=new Set(), links=new Set();
    // The signed-in profile photo can be a link right next to the editor.
    // Leave actual text links in place even when replying to our own post.
    function avatar(node){
      if(!node.matches('a[href]') || X.profile(node.href)!==job.cmd.account || text(node) ||
        !node.querySelector('img,[data-testid*="avatar" i]'))return false;
      observation.signedInAvatar=job.cmd.account;
      return true;
    }
    function collect(node){
      for(const key of ['aria-label','title','data-placeholder','placeholder']){
        const value=compact(node.getAttribute(key),120);
        if(value)labels.add(value);
      }
      if(node.matches('a[href]')){
        const href=X.profile(node.href) || X.status(node.href);
        if(href)links.add(href);
      }
      for(const key of ['aria-describedby','aria-labelledby']){
        for(const id of (node.getAttribute(key)||'').split(/\s+/).filter(Boolean))refs.add(id);
      }
    }
    function walk(node){
      if(node.nodeType===Node.TEXT_NODE)return node.textContent;
      if(node.nodeType!==Node.ELEMENT_NODE || !rendered(node))return '';
      if(node===editor){collect(node);return '';}
      if(node.matches(skip) || avatar(node))return '';
      collect(node);
      return [...node.childNodes].map(walk).join(' ');
    }
    observation.form=compact(walk(scope),240);
    const adjacent=[];
    // Nearby links can supply context, but they are outside the form.
    // Keep them separate from the inline heading even after inspection.
    const extra=content(target,'a[href],[aria-label]').filter(n=>
      !n.closest('[data-testid="User-Name"],[data-testid="tweetText"],[role="group"]') &&
      (n.matches('a[href]') && X.profile(n.href) || /@/.test(n.getAttribute('aria-label')||'')));
    const between=shown(primary(),'a[href],[aria-label]').filter(n=>
      !target.contains(n) && !scope.contains(n) && !n.contains(scope) &&
      !n.closest(skip+',aside,nav') &&
      target.compareDocumentPosition(n)&Node.DOCUMENT_POSITION_FOLLOWING &&
      scope.compareDocumentPosition(n)&Node.DOCUMENT_POSITION_PRECEDING);
    for(const n of [...between,...extra].slice(0,8)){
      if(n.closest(skip) || n.querySelector(skip) || avatar(n))continue;
      const href=n.matches('a[href]') && (X.profile(n.href)||X.status(n.href));
      const hint=[href,text(n),n.getAttribute('aria-label'),n.getAttribute('title')].filter(Boolean).join(' ');
      if(hint)adjacent.push(hint);
    }
    for(const id of [...refs].slice(0,12)){
      const n=document.getElementById(id);
      if(!n || n.closest(skip+','+article) || n.querySelector(skip))continue;
      const value=compact(n.textContent,120);
      if(value)labels.add(value);
      collect(n);
    }
    if(links.size)observation.formLinks=compact([...links].join(' '),200);
    if(labels.size)observation.formLabels=compact([...labels].join(' | '),190);
    if(adjacent.length)observation.nearby=compact(adjacent.join(' | '),175);
    if(expanded){
      observation.field=compact(editor.getAttribute('aria-label')||editor.getAttribute('data-placeholder')||editor.tagName,60);
      observation.button=compact(label(button),45);
    }
    observation.post=post;
    // Leave space for the task summary and any specific composer warning.
    for(const key of ['post','nearby','formLabels','formLinks','form','author']){
      const excess=Array.from(JSON.stringify(observation)).length-1450;
      if(excess<=0)break;
      if(observation[key])observation[key]=Array.from(observation[key]).slice(0,-excess).join('');
    }
    return JSON.stringify(observation);
  }
  // Only a contiguous duplicate in a field we filled is repairable. Never
  // reconstruct markup, overwrite saved drafts, or insert the text again.
  function duplicateRange(field,body){
    if(!body || field.readOnly || !enabled(field) || document.activeElement!==field)return null;
    const {draft,draftAlternate}=draftReadings(field);
    if(draft!==body+body || draftAlternate!==undefined)return null;
    if(field instanceof HTMLTextAreaElement)return field;
    if(!field.isContentEditable || field.textContent!==draft ||
       field.querySelector('a,img,br,[contenteditable],[hidden],[inert]'))return null;
    const nodes=document.createTreeWalker(field,NodeFilter.SHOW_TEXT);
    const leaf=nodes.nextNode();
    if(!leaf || nodes.nextNode() || leaf.data!==draft)return null;
    const range=document.createRange();
    range.setStart(leaf,body.length);
    range.setEnd(leaf,draft.length);
    return range;
  }
  function removeSecondCopy(field,body){
    ensure();
    const range=duplicateRange(field,body);
    if(!range)fail('The X draft changed before repair.');
    if(range===field){
      field.setRangeText('',body.length,body.length*2,'end');
      field.dispatchEvent(new InputEvent('input',{bubbles:true,inputType:'deleteContentBackward'}));
    }else{
      const selection=getSelection();
      selection.removeAllRanges();
      selection.addRange(range);
      if(selection.toString()!==body || !document.execCommand('delete'))
        fail('X could not remove the repeated copy.');
    }
  }
  async function guidedReply(cmd,old){
    const judgment=cmd.judgment===true;
    let target=null, inspected=false, typed=false, opened=false, waits=0, scrolled=false;
    let mayResume=cmd.retry===true && job.managed, resumed=false;
    let repaired=false, previousDouble=null;
    const settleMs=1400;
    const choose=globalThis.CirclePublisher.choose;
    // A React replacement can carry the same context. Reacquire the live
    // controls for each step, using the status permalink as the anchor.
    function observe(typing=false){
      ensure();
      if(shown(document,dialog+','+selectionMenu).length)fail('An unrelated X window or menu is open.');
      const current=statusParent(cmd.url);
      if(target && !current)return null;
      target=current;
      const options=[], info=['X account '+handle(cmd.account)+'. Status page '+cmd.url+'.'];
      const add=(action,label,node)=>options.push({action,label,node});
      let problem='';
      if(!judgment)for(const node of timelinePosts(primary())){
        const item=readPost(node,cmd.body);
        if(!item)continue;
        if(item.profile===cmd.account && item.text===cmd.body)fail('A matching X reply is already visible.');
        old.add(item.url);
      }
      const box=target && replyBox(target);
      let double=null;
      if((typing || typed) && !box?.panel)return null;
      if(!target){
        problem='Waiting for the post at the approved link to load.';
      }else{
        info.push('Parent permalink matches.');
        const context=replyContext(target,box,inspected);
        if(!box){
          problem='The inline reply editor is not visible yet.';
          const opener=one(content(target,buttonSelector).filter(b=>!b.closest('a') &&
            (b.dataset.testid==='reply' || judgment && /^reply$/i.test(label(b)))));
          if(!visible(target))add('scroll','Reveal the approved original post.',target);
          else if(opener && !visible(opener))add('scroll','Reveal Reply on this post.',opener);
          else if(!scrolled)add('scroll','Look below the approved original for its inline reply field.',target);
          if(!opened && enabled(opener))add('open','Open Reply on the verified original post.',opener);
        }else{
          const {editor,panel,scope,button}=box;
          const draft=editorValue(editor);
          // A populated field is never overwritten. The model sees each
          // unsent draft, including what X restored from an earlier attempt.
          if(!judgment && mayResume){
            mayResume=false;
            if(draft===cmd.body)typed=resumed=true;
          }
          if(typed && !draft)return null;
          if(!judgment && draft!==(typed?cmd.body:''))fail('The X reply editor contains a different draft.');
          const populated=judgment?!!draft:typed;
          if(!judgment && (shown(scope,'[data-testid="tweetTextarea_1"],[data-testid="quoteTweet"],[data-testid="scheduleIndicator"],'+special).length ||
            previews(scope).length || hasMovie(scope) || hasPoll(scope) || all(scope,'input[type="file"]').some(e=>e.files.length)))
            fail('The X reply includes an unexpected attachment, quote or additional draft.');
          if(!judgment && button && !publishButton(button,true))
            fail('The X composer is not a reply to the approved status.');
          const busy=shown(scope,'[aria-busy="true"]').length>0;
          info.push('Inline reply directly below parent.',judgment && populated?
            (typed?'Circle entered the draft.':'Draft already present.')+' Compare wording.visible with wording.approved.':
            resumed?'Saved draft matches approval.':typed?'Draft matches approval.':'Draft empty.');
          if(busy)problem='X is updating the reply controls.';
          else if(!populated && !visible(editor))add('scroll','Reveal the inline reply editor.',editor);
          else{
            if(document.activeElement!==editor && enabled(editor))
              add('focus','Focus the inline reply field to reveal its controls.',editor);
            if(!inspected)add('inspect','Read more of this post and its inline reply controls.',scope);
            if(!panel)problem='Reply controls have not appeared yet.';
            else if(!populated && enabled(editor))add('type','Enter the approved '+(cmd.thread?'thread continuation':'reply')+' here.',editor);
            else if(judgment && typed && job.insertions===1 && draft===cmd.body+cmd.body){
              if(!repaired && !cmd.referral && duplicateRange(editor,cmd.body)){
                double=editor;
                if(previousDouble===editor)
                  add('deduplicate','Remove the second exact copy only. Recheck the result.',editor);
                else problem='Re-read the apparent repeated reply before correcting it.';
              }else problem='The repeated reply cannot be safely repaired.';
            }
            else if(populated && !visible(button))add('scroll','Reveal the Reply button.',button);
            else if(populated && enabled(button))add('submit','Send the approved text once as a reply to this status.',button);
            else if(populated)problem='Waiting for the Reply button to become enabled.';
          }
        }
        info.push('Page data: '+context);
      }
      if(problem)info.push(problem);
      if(waits<4 || judgment && options.some(o=>o.action==='submit'))
        add('wait','Wait briefly for X to update and re-read the reply.');
      if(!options.length)fail(problem||'The X reply controls did not become ready.');
      return {box,options,double,summary:info.join(' '),problem,evidence:composerEvidence(cmd,box,typed)};
    }
    // A vanished editor or a temporarily empty replacement can settle.
    // A choice from an earlier observation cannot transfer to a changed draft.
    async function settled(expected='',snapshot=null){
      const state=await until(()=>{
        const current=observe(expected==='type');
        return current && (!snapshot || current.summary===snapshot.summary && current.evidence===snapshot.evidence) &&
          (!expected || current.options.some(o=>o.action===expected)) ? current : null;
      },settleMs);
      if(!state)fail(snapshot?'The reply changed after the agent chose Send. Nothing was sent.':'X did not restore the reply editor and draft.');
      return state;
    }
    async function enterReply(snapshot){
      // Focusing a collapsed editor may replace it synchronously. Never
      // run insertText against a detached node or another focused input.
      for(let attempt=0;attempt<3;attempt++){
        const state=await settled('type');
        if(state.summary!==snapshot.summary || state.evidence!==snapshot.evidence)return false;
        const field=state.options.find(o=>o.action==='type')?.node;
        if(!field || field.readOnly || !enabled(field))fail('X could not verify an empty reply editor.');
        if(document.activeElement!==field){field.focus();continue;}
        ensure();
        insertText(field,cmd.body);
        job.insertions++;
        typed=true;
        return true;
      }
      fail('X could not focus the verified reply editor.');
    }
    for(let i=0;i<16;i++){
      const before=await settled();
      const decision=await choose(cmd,before.summary,before.options,before.evidence,before.problem);
      if(decision.action==='wait'){
        previousDouble=before.double;
        waits++;await wait(600);job.log.tool('wait');continue;
      }
      const after=await settled(['type','submit'].includes(decision.action)?decision.action:'',
        decision.action==='submit'?before:null);
      // Only a unique, freshly verified composer operation may transfer to
      // a replacement. Scroll and open remain tied to the original control.
      const inline=['type','inspect','focus','submit'].includes(decision.action);
      const live=one(after.options.filter(o=>o.action===decision.action && (inline || o.node===decision.node)));
      if(!live || before.summary!==after.summary || before.evidence!==after.evidence){
        if(decision.action==='submit')fail('The X reply changed before submission.');
        continue;
      }
      switch(live.action){
        case 'scroll': job.log.intoView(live.node);scrolled=true;break;
        case 'open': opened=true;click(live.node);break;
        case 'focus': live.node.focus();break;
        case 'inspect': inspected=true;break;
        case 'deduplicate':
          repaired=true;
          removeSecondCopy(live.node,cmd.body);
          break;
        case 'type':
          if(!await enterReply(after)){job.log.tool('focus');continue;}
          break;
        case 'submit':
          for(const a of toastLinks(cmd))old.add(X.status(a.href));
          await submit(()=>{
            const live=observe();
            return live?.summary===after.summary && live.evidence===after.evidence &&
              live.options.find(o=>o.action==='submit')?.node;
          },settleMs);
          return;
        default: fail('Unsupported X reply action.');
      }
      job.log.tool(live.action);
      await wait(120);
    }
    fail('The X reply agent reached its step limit.');
  }
  // Follow is a profile action. An independent evidence read looks at the
  // resulting button state. A click, toast or matching tweet is no receipt.
  function followView(cmd) {
    const judgment=cmd.agentic===true&&cmd.judgment===true;
    const unavailable={state:'unavailable'};
    if(!judgment && (cmd.profile!==cmd.url || cmd.profile===cmd.account || cmd.body!=='Follow' ||
        shown(document,dialog+','+selectionMenu).length))return unavailable;
    const root=primary();
    const target=handle(cmd.profile);
    if(judgment){
      const member=memberHeader(root,cmd.profile);
      if(!member)return unavailable;
      const nodes=shown(root,buttonSelector).filter(node=>{
        if(node.closest('article,aside,nav,form,[role="menu"],[role="listitem"],[role="complementary"],[data-testid="sidebarColumn"],[data-testid="who-to-follow"],[data-testid="HoverCard"],[aria-hidden="true"],'+cell+','+dialog))return false;
        return [label(node),norm(node.title),text(node)].some(value=>/\b(?:follow|following|unfollow|requested|pending|connect)\b/i.test(value));
      });
      return {state:'unresolved',nodes, node:one(nodes),author:member.author,bio:member.summary,label:nodes.map(label).join(' · ')};
    }
    const exact=/^(?:following|unfollow)\s+@[a-z0-9_]{1,15}$/i;
    // The verified profile route and an exact handle-specific relationship
    // label are sufficient profile evidence even when X omits the usual
    // UserName wrapper from the header control.
    const direct=one(shown(root,buttonSelector).filter(node=>{
      if(node.closest('article,aside,nav,form,[role="menu"],[role="listitem"],[role="complementary"],[data-testid="sidebarColumn"],[data-testid="who-to-follow"],[data-testid="HoverCard"],[aria-hidden="true"],'+cell+','+dialog))return false;
      return [label(node),norm(node.title),text(node)].some(value=>
        exact.test(value) && value.toLowerCase().endsWith(target));
    }));
    if(direct)return {state:'following',node:direct,author:target,bio:'',label:label(direct)};
    const member=memberHeader(root,cmd.profile);
    if(!member)return unavailable;
    const current=relationshipControl(root,member,cmd.profile);
    if(current.state!=='unavailable')return current;
    // X sometimes renders the header toggle inside a placement wrapper with
    // a generic data-testid. The exact handle in the visible label is still
    // profile-specific evidence, so accept only an unambiguous Following or
    // Unfollow label that names this verified member.
    const matches=shown(root,buttonSelector).filter(node=>{
      if(node.closest('article,aside,nav,form,[role="menu"],[role="listitem"],[role="complementary"],[data-testid="sidebarColumn"],[data-testid="who-to-follow"],[data-testid="HoverCard"],[aria-hidden="true"],'+cell+','+dialog))return false;
      return [label(node),norm(node.title),text(node)].some(value=>
        exact.test(value) && value.toLowerCase().endsWith(target));
    });
    const fallback=one(matches);
    if(fallback)return {state:'following',node:fallback,author:member.author,bio:member.summary,label:label(fallback)};
    return current;
  }
  function relationshipControl(root,member,profile,discovery=false) {
    const unavailable={state:'unavailable'};
    if(member.locked)return {state:'restricted'};
    const target=handle(profile);
    const timeline=shown(root,'[role="tablist"],article,[aria-label^="Timeline:" i]').find(el=>!el.contains(member.head));
    const controls=[];
    for (const node of shown(root,buttonSelector)) {
      if(node.closest(foreignProfile+',a, [data-testid="UserDescription"], [aria-busy="true"]') ||
        (timeline && timeline.compareDocumentPosition(node)&Node.DOCUMENT_POSITION_FOLLOWING)) continue;
      const marker=node.getAttribute('data-testid') || '';
      const words=[label(node),text(node),norm(node.title)].filter(Boolean);
      const named=words.flatMap(s=>s.toLowerCase().match(/@[a-z0-9_]+/g) || []);
      if(named.some(h=>h!==target))continue;
      // X also wraps the real header toggle in placementTracking. Keep
      // excluding recommendations. Require the exact accessible handle
      // before the verified header, outside every timeline or user cell.
      if(node.closest('[data-testid="placementTracking"]') &&
         (!(node.compareDocumentPosition(member.head)&Node.DOCUMENT_POSITION_FOLLOWING) ||
          node.contains(member.head) || !/^\d+-(?:un)?follow$/i.test(marker) ||
          !node.getAttribute('aria-label')?.toLowerCase().endsWith(' '+target)))continue;
      // Disallow a toggle back to Follow and cancellation of an existing
      // request, including the hover label used on a followed account.
      if(/(?:^|-)(?:unblock|blocked|cancelRequest|pending|requested)$/i.test(marker) ||
        words.some(s=>/^(?:unblock|blocked|requested|pending|cancel (?:follow )?request)\b/i.test(s)))return {state:'restricted'};
      // Discovery can skip a probable existing relationship without
      // treating a generic label as proof of a successful follow.
      if(discovery && (/(?:^|-)unfollow$/i.test(marker) ||
        words.some(s=>/^(?:following|unfollow)\b/i.test(s))))return {state:'following'};
      // A generic button with no member handle needs a profile-specific
      // relationship control ID. Never pick an arbitrary "Follow" in main.
      if (!words.length || (!named.length && !/^\d+-(?:un)?follow$/i.test(marker))) continue;
      const following=words.every(s=>/^(?:following|unfollow)(?:\s+@[a-z0-9_]{1,15})?$/i.test(s));
      const follow=words.every(s=>/^follow(?: back)?(?:\s+@[a-z0-9_]{1,15})?$/i.test(s));
      if (!follow && !following) {
        if (/(?:^|-)(?:un)?follow$/i.test(marker)) return unavailable;
        continue;
      }
      if (following && /(?:^|-)follow$/i.test(marker) ||
          follow && (/(?:^|-)unfollow$/i.test(marker) || node.getAttribute('aria-pressed')==='true'))return unavailable;
      controls.push({node,marker,state:following?'following':'follow',label:label(node)});
    }
    if(new Set(controls.map(c=>c.state)).size!==1)return unavailable;
    const control=one(controls.filter(c=>visible(c.node))) || one(controls);
    if (!control)return unavailable;
    return {...control,author:member.author,bio:member.summary};
  }
  async function guidedFollow(cmd) {
    if(!job.managed || cmd.agentic!==true || cmd.judgment!==true || !globalThis.CirclePublisher?.choose)
      fail('Use the Circle agent to follow an X profile.');
    const target=handle(cmd.profile);
    for(let step=0;step<16;step++){
      ensure();
      const view=followView(cmd);
      if(view.state==='restricted' && cmd.judgment!==true)fail('This X profile is protected, blocked or already has a pending request.');
      if(view.state==='following' && cmd.judgment!==true)fail('Already following '+target+' on X.');
      const options=[];
      const controls=view.nodes||[view.node];
      for(const node of controls.filter(Boolean)){
        if(!visible(node))options.push({action:'scroll',label:'Reveal this profile control for agent review.',node});
        else if(enabled(node))options.push({action:'submit',label:'Use this profile control once after reviewing its current state.',node});
      }
      options.push({action:'wait',label:'Allow X to finish loading the profile and observe again.'});
      const evidence=JSON.stringify({profile:cmd.profile,name:view.author,bio:view.bio,state:view.state,
        control:view.label,draft:enabled(view.node)?'Follow':null,own:[]});
      const summary='X profile '+target+'. Signed in as '+handle(cmd.account)+'. '+
        (view.node?'Profile action: '+view.label+'.':'Profile action not yet available.');
      const action=await CirclePublisher.choose(cmd,summary,options,evidence);
      ensure();
      const current=()=>{
        const fresh=followView(cmd);
        return cmd.judgment===true ? (fresh.nodes||[fresh.node]).find(node=>node===view.node || node===action.node) :
          fresh.state==='follow' && fresh.node===view.node && fresh.marker===view.marker &&
          fresh.label===view.label && fresh.author===view.author && fresh.bio===view.bio ? fresh.node : null;
      };
      if(action.action==='submit'){
        await submit(()=>{const node=action.node&&current();return enabled(node) ? node : null;});
        return {status:'submitted',reason:'Awaiting verification of the follow.'};
      }
      if(action.action==='scroll'){
        const node=current();
        if(node)job.log.intoView(node);
      }else if(action.action==='wait')job.log.tool('wait');
      else fail('Unsupported X profile action.');
      await wait(500);
    }
    fail('The agent could not find the X profile action.');
  }
  async function execute(cmd, media) {
    if(cmd.kind==='follow')return guidedFollow(cmd);
    const post = cmd.kind === 'post';
    const format=cmd.publish?.Kind;
    if(cmd.publish && (!post || !['poll','gallery','video'].includes(format)))fail('Unsupported X format.');
    const files=cmd.publish?await globalThis.CircleFiles.decode(cmd,media):null;
    const file = post && !cmd.publish ? await imageFile(media,cmd.imageSHA256) : null;
    ensure();
    if (shown(document,dialog).length) fail('Another X window is open.');
    if(!post){
      if(cmd.agentic!==true)fail('This reply needs the Circle publishing agent. Update Circle and reload Bridge.');
      const previous=new Set();
      await guidedReply(cmd,previous);
      if(cmd.judgment===true)return {status:'submitted',reason:'Awaiting verification.'};
      return await verifyPublication(cmd,previous,false);
    }
    const old = new Set();
    if(cmd.judgment!==true)for (const node of timelinePosts(primary())) {
      const item = readPost(node,cmd.body);
      if (!item) continue;
      old.add(item.url);
      if (item.profile === cmd.account && item.text === cmd.body) fail('A matching X post is already visible.');
    }
    if(cmd.agentic===true){
      await guidedPost(cmd,file,files,old);
      if(cmd.judgment===true)return {status:'submitted',reason:'Awaiting verification.'};
      return await verifyPublication(cmd,old,post);
    }
    const active = await until(() => one(shown(primary(),editorSelector).filter(el => !el.closest(article + ',' + dialog))));
    if (!active) fail('X inline composer unavailable.');
    if (editorValue(active)) fail('The X editor already contains a draft.');
    job.log.intoView(active);
    active.focus();
    const box = await until(composer);
    if (!box || box.editor !== active) fail('X preflight: The editor changed or is ambiguous.');
    let {panel,editor} = box;
    const problem = () => {
      const latest = composer();
      if (latest?.panel !== panel || latest.editor !== editor) return 'The X editor changed while checking the draft.';
      if (shown(document,dialog).length) return 'Another X dialog is open.';
      if (shown(panel,'[aria-busy="true"]').length) return 'The X composer is still busy.';
      if (shown(panel,'[data-testid="tweetTextarea_1"]').length) return 'X already has a second draft in this thread.';
      if (shown(panel,'[data-testid="quoteTweet"]').length) return 'X already has a quoted post in the composer.';
      if (format!=='poll' && hasPoll(panel)) return 'X already has a poll in the composer.';
      if (format!=='video' && hasMovie(panel)) return 'X already has a video in the composer.';
      return audienceProblem(panel);
    };
    // Focus can expand the inline form and replace its wrapper. Rebind the
    // wrapper only while the same empty editor is still in place. Freeze
    // both references before entering content or requesting a click permit.
    let reason='';
    if (!await until(()=>{
      const current=composer();
      if (current?.editor===editor && !editorValue(editor)) panel=current.panel;
      reason=problem();
      return !reason;
    },3500)) fail('X preflight: '+reason);
    if (previews(panel).length||hasMovie(panel)||hasPoll(panel)||all(panel,'input[type="file"]').some(el=>el.files.length))
      fail('Existing media in X draft.');
    fill(editor,cmd.body);
    job.log.tool('type');
    let imageOK=()=>true;
    if(format==='poll'){
      if(files.length)fail('X polls cannot include attachments.');
      imageOK=await configurePoll(panel,cmd);
    }else if(format==='gallery')imageOK=await attachGallery(panel,files,cmd.publish.Assets);
    else if(format==='video')imageOK=await attachMovie(panel,files);
    else imageOK=await attach(panel,file,cmd.altText);
    const validate = () => {
      if (problem() || editorValue(editor) !== cmd.body || !imageOK()) return null;
      const control = one(shown(panel,submitSelector));
      if (!enabled(control) || !/^post$/i.test(label(control))) return null;
      for (const n of timelinePosts(primary())) {
        const item = readPost(n,cmd.body);
        if (item?.profile === cmd.account && item.text === cmd.body) return null;
      }
      return control;
    };
    const submitButton = one(shown(panel,submitSelector));
    if (submitButton && !visible(submitButton)) job.log.intoView(submitButton);
    if (!await until(validate,format==='video'?18000:4000)) fail('The reviewed X submission is no longer ready.');
    for (const a of toastLinks(cmd)) old.add(X.status(a.href));
    await submit(validate);
    return await verifyPublication(cmd,old,post);
  }
  async function verifyPublication(cmd,old,post) {
    const url = await until(() => {
      const status = newOwn(cmd,old);
      if (status) return status;
      // X may show only a View link. Inspect the resulting status itself and
      // require the same author, body and attachment or parent after navigation.
      if (!job.view && Date.now() - job.sentAt >= 800) {
        const link = one(toastLinks(cmd).filter(a => !old.has(X.status(a.href))));
        if (link) {
          job.view = X.status(link.href);
          click(link);
        }
      }
      return null;
    },10000);
    if (!url) fail('X submission has no verified new status. Inspect X before acting again.');
    return {status:'confirmed',url,receipt:post ? '' : cmd.url,reason:'Verified the new X status on the paired account.'};
  }
  async function perform(cmd, media, managed, liveLog) {
    const started = Date.now();
    job = {cmd,started,insertions:0,initial:location.href,expires:Math.min(started+600000,cmd.deadline),sent:false,
      managed:managed===true,managedRead:managed===true && cmd.type==='read',log:CircleLive.forJob(cmd,managed===true && liveLog===true)};
    try {
      ensure();
      if (cmd.type==='read' && cmd.source==='engagement' ? !X.engagementRoute(location.href,cmd) :
          location.search || location.hash || X.origin + location.pathname.replace(/\/$/,'').toLowerCase() !== X.route(cmd)) {
        fail('X route does not match the request.');
      }
      if (cmd.type === 'read') return await read(cmd);
      if (cmd.agentic!==true || cmd.judgment!==true) fail('Circle accepts only agentic publishing actions.');
      return await execute(cmd,media);
    } catch (e) {
      return {status:job.sent ? 'unknown' : cmd.type === 'read' ? readFailure() : 'error',
        url:'',items:[],reason:X.clip(e.message,210) || 'X check interrupted.'};
    } finally {
      job = null;
    }
  }
  chrome.runtime.onMessage.addListener((m,sender,reply) => {
    if (!m || sender.id !== chrome.runtime.id || sender.tab) return;
    if (m.op === 'identity') reply(probe());
    if (m.op === 'deliveryEvidence') reply(deliveryEvidence(m.cmd));
    if (m.op === 'discover') return discover(reply);
    if (m.op === 'cancel' && job && m.id === job.cmd.id) { job.cancelled = true; reply(true); }
    if (m.op === 'run' && !job && X.validate(m.cmd,m.cmd?.installation)) {
      const {cmd} = m;
      perform(cmd,m.media,m.managed,m.liveLog).then(result => reply({...result,id:cmd.id,account:cmd.account}));
      return true;
    }
  });
})();
