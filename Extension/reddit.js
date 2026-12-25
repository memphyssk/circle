/* Read-only. The worker creates a background tab for one search or thread.
   No page listeners are installed until a matching extension request arrives. */
(() => {
  'use strict';
  const origin = 'https://www.reddit.com';
  if (window.top !== window || location.origin !== origin) return;

  const post = 'shreddit-post,reddit-search-full-post,search-telemetry-tracker[post-id],'+
    '[data-testid="post-container"],[data-testid="search-post"],[data-testid="search-post-item"],'+
    '.search-result-link,.thing.link,article,[role="article"]';
  const comment = 'shreddit-comment,[data-testid="comment"],.thing.comment,[data-comment-id]';
  const skip = 'nav,aside,header[role="banner"],[role="complementary"],[role="dialog"],dialog,form,textarea,'+
    '[contenteditable="true"],[role="textbox"],shreddit-composer,[data-testid="recommendations"]';
  const title = '[slot="title"],[data-testid="post-title"],.search-title,.title a.title,h1,h2,h3,[role="heading"]';
  const body = '[slot="text-body"],[slot="post-body"],[data-testid="post-body"],[data-testid="post-content"],'+
    '[data-post-click-location="text-body"],.search-result-body,.usertext-body .md,[id^="t3_"][id$="-post-rtjson-content"]';
  const stamp = 'time[datetime],faceplate-timeago[ts],faceplate-timeago[datetime],time[title]';
  const find = (root, css) => [...root.querySelectorAll(css)];
  const clip = (s,limit) => Array.from(String(s||'').replace(/[\u0000-\u0008\u000b-\u001f\u007f\u202a-\u202e\u2066-\u2069]/g,' ').replace(/\s+/g,' ').trim()).slice(0,limit).join('');
  const text = (e,limit=240) => clip(e?.innerText,limit);
  const shown = e => !!e?.isConnected && !e.closest('[hidden],[inert],[aria-hidden="true"]') &&
    (e.getClientRects().length>0 || getComputedStyle(e).display==='contents' &&
      Array.from(e.children).some(a=>a.getClientRects().length)) &&
    getComputedStyle(e).visibility==='visible' && !e.closest('[style*="opacity: 0;"]') &&
    (typeof e.checkVisibility!=='function'||getComputedStyle(e).display==='contents'||e.checkVisibility({opacityProperty:true}));
  const visible = (root,css) => find(root,css).filter(e=>shown(e)&&!e.closest(skip));
  const first = (root,css) => visible(root,css).find(a=>!a.closest(comment));
  const empty = (status,reason='') => ({status,reason,reddit:[]});
  const changed = () => empty('paused','The Reddit tab changed or was taken over.');
  const gated = () => empty('error','Reddit requires attention in Chrome. Check login or access before retrying.');
  const expired = () => empty('error','The Reddit read timed out.');
  const closed = () => empty('closed','This Reddit discussion is unavailable for replies.');

  function canonical(href) {
    if(typeof href!=='string'||!href||href.length>1600||/[\\\s]|%2f|%5c/i.test(href)) return '';
    let u;
    try {u=new URL(href,origin)} catch {return ''}
    if(u.protocol!=='https:'||u.username||u.password||u.port||
        !['www.reddit.com','reddit.com','old.reddit.com'].includes(u.hostname))return '';
    const m=/^\/r\/([a-z0-9][a-z0-9_]{1,20})\/comments\/([a-z0-9]{1,16})(?:\/([^/]+))?\/?$/i.exec(u.pathname);
    if(!m||/^(?:all|popular|friends|mod|u_.*)$/i.test(m[1])||/^\.(?:rss|json)$/i.test(m[3]))return '';
    return origin+'/r/'+m[1].toLowerCase()+'/comments/'+m[2].toLowerCase()+'/';
  }
  function onRoute(cmd) {
    const u=new URL(location.href);
    if(u.origin!==origin||u.hash||u.username||u.password)return false;
    if(typeof cmd.query==='string'&&cmd.url==null){
      return cmd.query.trim() && /^\/search\/?$/.test(u.pathname) && u.searchParams.get('q')===cmd.query &&
        u.searchParams.get('sort')==='new' && u.searchParams.get('t')==='week' &&
        (!u.searchParams.has('type')||u.searchParams.get('type')==='posts') &&
        [...u.searchParams.keys()].every(k=>['q','sort','t','type'].includes(k)&&u.searchParams.getAll(k).length===1);
    }
    return cmd.query==null && !!cmd.url && canonical(u.href)===cmd.url &&
      !u.searchParams.has('comment') && !u.searchParams.has('context');
  }

  function accessDenied() {
    if(find(document,'[role="dialog"],dialog[open],iframe[src*="captcha"],[id="challenge-running"],'+
      'shreddit-content-gate,[data-testid="content-gate"],[data-testid="login-form"],[id="challenge-form"]').some(shown))return true;
    const headings=[document.title,...visible(document,'h1,h2,[role="alert"]').filter(h=>!h.closest(post+','+comment)).slice(0,4).map(e=>text(e))];
    return headings.some(s=>/^(?:log in to (?:continue|reddit)|sign in to continue|you[’']ve been blocked|access denied|blocked by network security|whoa there|just a moment|verify (?:your (?:identity|age)|you(?:'re| are) human)|too many requests|private community|this (?:community|subreddit) (?:is private|has been banned)|mature content|are you over 18)/i.test(s.trim()));
  }
  const marker = '[aria-label="NSFW" i],[aria-label="Locked" i],[aria-label="Promoted" i],'+
    '[aria-label="Archived" i],[data-testid="nsfw-tag"],[data-testid="post-locked"],'+
    '[data-testid="promoted-label"],[slot="nsfw"],.nsfw-stamp,.locked-stamp,.archived-stamp,.promoted-tag';
  function unavailable(e) {
    if (e.closest('shreddit-ad-post,shreddit-ad,.promoted,.over18,.locked,.archived,.removed,.deleted,[data-promoted="true"]'))return true;
    if (['nsfw','over18','over-18','is-nsfw','locked','is-locked','archived','is-archived','removed','is-removed','deleted','is-deleted','promoted','is-promoted','advertiser-category']
      .some(k=>e.hasAttribute(k)&&!/^(?:false|0|null)$/i.test(e.getAttribute(k))))return true;
    if (/^(?:private|premium|employees_only)$/i.test(e.getAttribute('subreddit-type')||''))return true;
    if (visible(e,marker).length)return true;
    return /(?:^|\n)\s*(?:nsfw|18\+|promoted|sponsored|locked|archived|\[removed(?: by reddit)?\]|\[deleted\]|this (?:post|thread) (?:has been |is )(?:removed|locked|archived|deleted)\b[^\n]*)\s*(?:$|\n)/i.test(e.innerText||'');
  }
  function publication(e){
    const t=first(e,stamp);
    const raw=e.getAttribute('created-timestamp')||t?.getAttribute('datetime')||t?.getAttribute('ts')||t?.getAttribute('title')||'';
    if(/^\d{10}$/.test(raw))return Number(raw)*1000;
    if(/^\d{13}$/.test(raw))return Number(raw);
    return Date.parse(raw);
  }
  function count(e){
    const attr=e.getAttribute('comment-count')??e.getAttribute('num-comments')??e.getAttribute('data-comments-count');
    if(/^\d{1,8}$/.test(attr)&&Number(attr)<=1e7)return Number(attr);
    for(const link of visible(e,'[aria-label*="comment" i],.search-comments,.comments,[data-testid="comment-count"],a[href*="/comments/"],button')){
      if(link.closest(comment))continue;
      const m=/(?:^|\s)([\d,]{1,10})\s+comments?\b/i.exec((link.getAttribute('aria-label')||'')+' '+text(link));
      if(m&&/^\d{1,8}$/.test(m[1].replaceAll(',',''))&&Number(m[1].replaceAll(',',''))<=1e7)return Number(m[1].replaceAll(',',''));
    }
    return -1;
  }
  function card(e,target) {
    const explicit=e.getAttribute('permalink')||e.getAttribute('data-permalink');
    const url=canonical(explicit)||target;
    if (!url || (explicit&&canonical(explicit)!==target))return null;
    const id=e.getAttribute('post-id')||e.getAttribute('data-fullname')||e.getAttribute('thingid');
    if (id && id.toLowerCase().replace(/^t3_/,'')!==target.split('/').at(-2))return null;
    const pub=publication(e);
    if(!Number.isFinite(pub)||pub>Date.now()||Date.now()-pub>48*3600*1000)return null;
    const headline=first(e,title);
    const link=visible(e,'a[href*="/comments/"]').find(a=>!a.closest(comment)&&canonical(a.href)===target&&
      !a.closest(body)&&!/^\d*\s*comments?$/i.test(text(a))&&(text(a)||a.getAttribute('title')));
    const name=text(headline)||clip(e.getAttribute('post-title'),240)||text(link)||
      clip(link?.getAttribute('title')||e.getAttribute('title'),240);
    if(!name||/^\[(?:deleted|removed)\]$/i.test(name)||unavailable(e))return null;
    return {url,title:name,excerpt:text(first(e,body),1000),published:pub,comments:count(e),replies:[]};
  }
  function search(main) {
    const results=new Map();
    const links=visible(main,'a[href*="/comments/"]').filter(a=>!a.closest(comment+','+body));
    // Search cards can use a transparent overlay with a hidden accessible
    // label and a separate rendered heading. Bind by permalink in that case.
    const nodes=new Map();
    for(const e of visible(main,post)){
      const url=canonical(e.getAttribute('permalink')||e.getAttribute('data-permalink'));
      if(url&&!e.closest(comment))nodes.set(e,url);
    }
    for(const a of links.slice(0,220)){
      const url=canonical(a.href);
      if(!url)continue;
      let e=a.closest(post);
      // Some layouts use plain wrappers. Take the smallest block containing
      // this headline and its own timestamp. Reject combined result lists.
      if(!e){
        e=a.parentElement;
        for(let i=0;i<7&&e&&e!==main&&!first(e,stamp);i++)e=e.parentElement;
      }
      if(!e||e===main||!main.contains(e)||nodes.has(e)||!shown(e)||e.querySelector('shreddit-post'))continue;
      const ids=new Set(visible(e,'a[href*="/comments/"]').filter(l=>!l.closest(comment+','+body)).map(l=>canonical(l.href)).filter(Boolean));
      if(ids.size===1)nodes.set(e,url);
    }
    for(const [node,url] of nodes){
      if(results.has(url))continue;
      const row=card(node,url);
      if(row)results.set(url,row);
      if(results.size===25)break;
    }
    if(results.size)return {status:'ok',reason:'',reddit:[...results.values()]};
    if(nodes.size||first(main,'[data-testid="no-results"],[data-testid="search-empty-state"]')||
       /(?:^|\n)(?:no results (?:for|found)|we couldn[’']t find any results)/i.test(main.innerText||''))return empty('ok');
    return null;
  }

  function inspect(main,url) {
    // A rendered shreddit-post commonly lives inside an article wrapper.
    // Prefer its own metadata and never substitute another post in the sidebar.
    const candidates=visible(main,post).filter(e=>!e.closest(comment)&&
      (e.matches('shreddit-post')?!e.parentElement?.closest('shreddit-post'):
        !e.querySelector('shreddit-post')&&!e.parentElement?.closest(post)));
    let item=null;
    for(const e of candidates){
      const explicit=e.getAttribute('permalink')||e.getAttribute('data-permalink');
      const anchor=first(e,'a[slot="full-post-link"],a[data-testid="post-title"],h1 a[href],.title a.title');
      const linked=explicit?canonical(explicit):canonical(anchor?.href);
      if(linked ? linked!==url : explicit||anchor||candidates.length!==1||!first(e,'h1,[slot="title"]'))continue;
      if(unavailable(e))return closed();
      const pub=publication(e);
      if(Number.isFinite(pub)&&Date.now()-pub>48*3600000)return closed();
      item=card(e,url);
      if(item)break;
    }
    if(!item)return null;
    const id='t3_'+url.split('/').at(-2);
    for(const e of visible(main,comment).slice(0,80)){
      if(e.parentElement?.closest(comment)||e.closest('shreddit-post,shreddit-ad-post')||unavailable(e))continue;
      const parent=e.getAttribute('parentid')||e.getAttribute('parent-id')||e.getAttribute('postid');
      if(parent&&parent!==id&&parent!==id.slice(3))continue;
      if(!parent&&candidates.length>1)continue;
      const piece=visible(e,'[slot="comment"],[slot="comment-body"],[data-testid="comment-body"],.usertext-body .md,[id$="-comment-rtjson-content"]').find(c=>c.closest(comment)===e);
      const t=text(piece,440);
      if(t&&!item.replies.includes(t))item.replies.push(t);
      if(item.replies.length===6)break;
    }
    return {status:'ok',reason:'',reddit:[item]};
  }

  let busy=false;
  async function read(cmd){
    let interrupted=false;
    const stop=()=>{interrupted=true};
    const events=['pointerdown','keydown','wheel','touchstart','pagehide'];
    events.forEach(k=>window.addEventListener(k,stop,{capture:true,passive:true}));
    try {
      const start=Date.now(),until=Math.min(start+3600,cmd.deadline-80);
      let last='';
      while(Date.now()<until){
        if(interrupted||!onRoute(cmd))return changed();
        if(accessDenied())return gated();
        const main=document.querySelector('main,[role="main"],#main-content')||document.body;
        if(main&&shown(main)){
          const result=cmd.url?inspect(main,cmd.url):search(main);
          if(result){
            if(result.status==='closed')return result;
            const current=JSON.stringify(result.reddit);
            // Allow a little extra time for lazy replies and search timestamps.
            const pending=cmd.url ? result.reddit[0]?.comments>0&&!result.reddit[0]?.replies.length : !result.reddit.length;
            if(last===current&&Date.now()<cmd.deadline&&(!pending||Date.now()-start>=900))return result;
            last=current;
          }else last='';
        }
        await new Promise(ok=>setTimeout(ok,180));
      }
      return Date.now()>=cmd.deadline-80 ? expired() : empty('error','No readable Reddit results appeared.');
    } finally {
      events.forEach(k=>window.removeEventListener(k,stop,true));
    }
  }
  chrome.runtime.onMessage.addListener((cmd,sender,send)=>{
    if(sender?.id!==chrome.runtime.id||sender.tab||cmd?.type!=='circleRedditRead')return false;
    if(!Number.isSafeInteger(cmd.deadline)||cmd.deadline<=Date.now()){send(expired());return false}
    if(busy||!onRoute(cmd)){send(changed());return false}
    busy=true;
    read(cmd).then(send,()=>send(empty('error','Reddit could not be read.'))).finally(()=>{busy=false});
    return true;
  });
})();
