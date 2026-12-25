/* Shared managed-tab feed reader. Runs only for an explicit feed plan.
   Site adapters retain ownership of account, route and post attribution. */
(() => {
  'use strict';
  const all = (root,css) => Array.from(root?.querySelectorAll(css) || []);
  const one = a => a.length===1 ? a[0] : null;
  const clip = CircleBridge.clip;
  const text = el => (el?.innerText || '').replace(/\s+/g,' ').trim();
  const label = el => (el?.getAttribute('aria-label') || text(el)).trim();
  const shown = el => !!el?.isConnected && el.getClientRects().length > 0 &&
    !el.closest('[hidden],[inert]') && getComputedStyle(el).visibility==='visible' && getComputedStyle(el).opacity!=='0';
  const wait = ms => new Promise(resolve=>setTimeout(resolve,ms));
  const card = 'article,[role="article"],.feed-shared-update-v2,[data-view-name="feed-full-update"],[data-view-name="feed-update"],[data-urn^="urn:li:activity:"],[data-id^="urn:li:activity:"],'+
    '[data-view-name="feed-update-v2"],[data-view-name="feed-activity"],[data-activity-urn^="urn:li:activity:"],[data-activity-id],[role="feed"] > [role="listitem"],[data-testid="mainFeed"] > :has(button[aria-label^="Open control menu for post by "])';
  const ignore = 'aside,form,dialog,[role="dialog"],[contenteditable="true"],[data-testid="sidebarColumn"]';
  const comment = '.comments-comment-item,.comments-comment-entity,[data-urn^="urn:li:comment:"],[data-view-name="feed-comment"]';
  const quote = '.feed-shared-update-v2__reshared-content,.update-components-mini-update-v2,.feed-shared-mini-update-v2,[data-view-name="feed-mini-update"],[data-view-name="feed-reshared-update"],[data-testid="quoteTweet"]';
  const body = '[data-testid="tweetText"],.feed-shared-update-v2__description,.feed-shared-text,.update-components-text,[data-view-name="feed-commentary"],[data-view-name="feed-post-commentary"],'+
    '[data-testid="expandable-text-box"],.feed-shared-inline-show-more-text,.update-components-update-v2__commentary,[data-test-id="main-feed-activity-card__commentary"]';
  const image = '[data-testid="tweetPhoto"] img,[data-testid="card.layoutLarge.media"] img,[data-testid="card.layoutSmall.media"] img,img[src*="pbs.twimg.com/media/"],.update-components-image img,.feed-shared-image img,.update-components-article img,.update-components-document img,.update-components-carousel img,[data-view-name="feed-image"] img,img[src*="feedshare-shrink"],img[src*="feedshare-image"]';
  const preview = '.update-components-article,.feed-shared-article,[data-view-name="feed-article"],[data-testid="card.wrapper"]';
  const scoped = (node,css) => all(node,css).filter(el => shown(el) && !el.closest([ignore,comment,quote].join(',')) &&
    !el.closest('article[data-testid="tweet"] div[role="link"]:has([data-testid="User-Name"])') &&
    (!el.closest(card) || el.closest(card)===node || !node.contains(el.closest(card))));
  function https(raw) {
    if (!raw || raw.length>2000 || !/^https:\/\//i.test(raw)) return '';
    try {
      const u=new URL(raw);
      if (u.protocol!=='https:' || u.username || u.password || u.port || !u.hostname.includes('.') ||
          /(^|\.)(localhost|local|internal|test|invalid)$|^\d+\.\d+\.\d+\.\d+$/i.test(u.hostname)) return '';
      return u.href.length<=2000 ? u.href : '';
    } catch { return ''; }
  }
  function articleLink(a,item) {
    const safe=https(a.href);
    if (!safe) return '';
    let u=new URL(safe);
    if (/^(www\.)?linkedin\.com$/.test(u.hostname) && u.pathname==='/redir/redirect') {
      const dest=https(u.searchParams.get('url'));
      if (!dest) return '';
      u=new URL(dest);
    }
    if (u.hostname==='t.co') {
      const dest=https(a.title) || https(a.getAttribute('aria-label'));
      if (dest) u=new URL(dest);
    }
    if (/(\.|^)(linkedin\.com|x\.com|twitter\.com)$/.test(u.hostname)) {
      // Keep public article and referenced post links only, never profile,
      // composer, action, analytics or settings links.
      const linked=CircleBridge.activity(u.href) || CircleX.status(u.href);
      if (linked) return linked!==item.url ? linked : '';
      if (!/^(?:www\.)?linkedin\.com$/.test(u.hostname) || !/^\/pulse\//.test(u.pathname)) return '';
    }
    u.hash='';
    if ([...u.searchParams.keys()].some(k=>/^(?:auth|code|credential|token|key|api_key|access_token|password|signature|sig|session|sessionid|x-amz-.+)$/i.test(k))) return '';
    return u.href;
  }
  const compact = (values,limit) => [...new Set(values.filter(Boolean))].slice(0,limit);
  const titleOf = node => scoped(node,'.update-components-article__title,.feed-shared-article__title,.update-components-document__title,[data-testid="card.wrapper"] [data-testid="card.layoutLarge.detail"]')[0];
  function mediaText(node) {
    // Keep an attachment-only post without presenting image descriptions
    // or a publisher's headline as the author's own words.
    if (scoped(node,'video').length) return '[Video attachment]';
    if (titleOf(node)) return '[Shared article or document]';
    return scoped(node,image).length ? '[Image attachment]' : '';
  }
  function metrics(node,extra) {
    const keys = {reaction:'likes',like:'likes',reply:'comments',comment:'comments',
      repost:'shares',retweet:'shares',share:'shares',view:'views',impression:'views'};
    const counts={};
    const controls='.social-details-social-counts button,.social-details-social-counts__reactions-count,.social-details-social-counts__comments,.social-details-social-counts__reposts,.update-components-view-count,' +
      '[data-testid="reply"],[data-testid="like"],[data-testid="unlike"],[data-testid="retweet"],[data-testid="unretweet"],a[href$="/analytics"]';
    for (const el of scoped(node,controls)) {
      if (el.closest(body+', [aria-hidden="true"]')) continue;
      for (const value of [label(el), text(el)]) {
        const match=/^(0|[1-9]\d*|[1-9]\d{0,2}(?:,\d{3})+)\s+(replies|reply|comments?|likes?|reactions?|shares?|views?|impressions?|reposts?|retweets?)(?:[.,]|$)/i.exec(value);
        let key=match && keys[match[2].toLowerCase().replace(/ies$/,'y').replace(/s$/,'')];
        if (!key && el.matches('.social-details-social-counts__reactions-count') && /^(?:\d+|\d{1,3}(?:,\d{3})+)$/.test(value)) key='likes';
        const n=Number((match?.[1] || value).replace(/,/g,''));
        if (key && Number.isSafeInteger(n)) (counts[key]??=new Set()).add(n);
      }
    }
    for (const [k,v] of Object.entries(counts)) if (v.size===1) extra[k]=[...v][0];
  }
  function participants(node,item,isX) {
    const result=[];
    const selectors=isX ?
      'a[href][data-testid="socialContext"],[data-testid="socialContext"] a[href],a[href]:has([data-testid="socialContext"]),[data-testid="quoteTweet"] [data-testid="User-Name"] a[href],div[role="link"] [data-testid="User-Name"] a[href]' :
      '.comments-post-meta__profile-link,.comments-comment-meta__profile-link,.comments-comment-item__post-meta a[href],[data-view-name="feed-comment-actor"] a[href],a[data-view-name="feed-comment-actor"],.update-components-header__text-wrapper a[href],.update-components-mini-update-v2 a.update-components-actor__meta-link,[data-view-name="feed-reshared-update"] a[data-view-name="feed-actor"]';
    for (const a of all(node,selectors)) {
      if (!shown(a) || a.closest(ignore+', '+body)) continue;
      const profile = (isX ? CircleX : CircleBridge).profile(a.href);
      const name = clip((a.innerText || '').split('\n')[0].replace(/\s+(reposted|shared this)$/i,''),240);
      if (profile && name && profile!==item.profile && !result.some(p=>p.profile===profile)) result.push({name,profile});
      if (result.length>=12) break;
    }
    return result;
  }
  function metadata(node,item,isX) {
    const extra={...item.extra}, captions=[];
    const links=compact(scoped(node,'a[href]').filter(a=>a.closest(body+','+preview) ||
      a.matches('a[href^="https://t.co/"],a[href*="/redir/redirect?"]')).map(a=>articleLink(a,item)),5);
    const videos=scoped(node,'video'), photos=scoped(node,image);
    const images=compact([...videos.map(v=>https(v.poster)),...photos.map(img=>https(img.currentSrc || img.src))],6);
    if (links.length) extra.links=links;
    if (images.length) extra.images=images;
    if (videos.length) extra.media='video';
    else if (scoped(node,'.update-components-document,.feed-shared-document,[data-view-name="feed-document"]').length) extra.media='document';
    else if (images.length>1 || scoped(node,'.update-components-carousel,[data-view-name="feed-carousel"]').length) extra.media='carousel';
    else if (links.length && (!images.length || scoped(node,preview).length)) extra.media='article';
    else if (images.length) extra.media='image';
    for (const v of videos) {
      // Only already-rendered captions. Never start, seek, unmute or
      // request external tracks or streams.
      for (const track of Array.from(v.textTracks || [])) {
        if (track.mode!=='showing') continue;
        for (const cue of Array.from(track.activeCues || [])) if (cue.text) captions.push(cue.text);
      }
    }
    for (const el of scoped(node,'figcaption,.vjs-text-track-display,.vjs-text-track-cue,.update-components-video__transcript,[data-testid="videoCaption"],[data-testid="videoCaptions"],[data-view-name="video-transcript"]')) captions.push(text(el));
    captions.push(text(titleOf(node)),...photos.map(img=>img.alt));
    const caption=clip(compact(captions,24).filter(t=>t!==item.text && !/^(?:image|photo|no alternative text description available\.?)$/i.test(t)).join('\n'),3000);
    if (caption) extra.caption=caption;
    const discussants=participants(node,item,isX);
    if (discussants.length) extra.discussants=discussants;
    metrics(node,extra);
    return {extra,video:videos[0]};
  }

  const jpeg = data => typeof data==='string' && data.length<=180000 && /^data:image\/jpeg;base64,\/9j\/[a-zA-Z0-9+/]+=*$/.test(data);
  async function sample(cmd,video,guard) {
    if (video.readyState<2 || video.videoWidth<64 || video.videoHeight<64) return '';
    const r=video.getBoundingClientRect();
    if (r.width<96 || r.height<64 || r.bottom<=0 || r.top>=innerHeight || r.right<=0 || r.left>=innerWidth) return '';
    try {
      const canvas=document.createElement('canvas'), scale=Math.min(1,640/Math.max(video.videoWidth,video.videoHeight));
      canvas.width=Math.round(video.videoWidth*scale);
      canvas.height=Math.round(video.videoHeight*scale);
      canvas.getContext('2d').drawImage(video,0,0,canvas.width,canvas.height);
      const data=canvas.toDataURL('image/jpeg',0.72);
      if (jpeg(data)) return data;
    } catch { /* Cross-origin players may only permit a visible tab crop. */ }
    if (document.hidden || r.left<0 || r.top<0 || r.right>innerWidth || r.bottom>innerHeight) return '';
    const box={x:Math.ceil(r.left),y:Math.ceil(r.top),width:Math.floor(r.width)-1,height:Math.floor(r.height)-1,
      viewportWidth:innerWidth,viewportHeight:innerHeight};
    const clear = () => {
      const rect=video.getBoundingClientRect();
      if (!video.isConnected || ['left','top','width','height'].some(k=>Math.abs(rect[k]-r[k])>1)) return false;
      for (const dx of [0.05,0.5,0.95]) for (const dy of [0.05,0.5,0.95]) {
        if (document.elementFromPoint(rect.left+dx*rect.width,rect.top+dy*rect.height)!==video) return false;
      }
      return true;
    };
    if (!clear()) return '';
    guard();
    try {
      const result=await Promise.race([chrome.runtime.sendMessage({op:'feedFrame',id:cmd.id,box}),wait(1200)]);
      return jpeg(result?.frame) && clear() ? result.frame : '';
    } catch { return ''; }
  }

  function scroller(root) {
    // A feed can be window-scrolled or inside a separate scroll panel.
    // Avoid selecting a post's inner carousel or scrolling comments.
    const first = all(root,card).find(el=>shown(el) && !el.closest(ignore));
    for (let el=first?.parentElement || root; el && el!==document.body && el!==document.documentElement; el=el.parentElement) {
      if (!el.closest(card) && /^(auto|scroll|overlay)$/.test(getComputedStyle(el).overflowY) &&
          el.scrollHeight>el.clientHeight+1 && el.clientHeight>120) return el;
    }
    return document.scrollingElement;
  }
  async function reset(adapter) {
    adapter.guard();
    const host=scroller(adapter.root());
    const moved=host.scrollTop>0 || window.scrollY>0;
    if (window.scrollY>0) {
      const before=window.scrollY;
      window.scrollTo({top:0,behavior:'instant'});
      adapter.log?.scroll('scrollUp',window.scrollY-before);
    }
    if (host.scrollTop>0) {
      const before=host.scrollTop;
      host.scrollTo({top:0,behavior:'instant'});
      adapter.log?.scroll('scrollUp',host.scrollTop-before);
    }
    if (moved) await wait(450);
  }
  const enabled = (el,adapter) => el && adapter.visible(el) && !el.disabled &&
    !el.closest(ignore+',[aria-disabled="true"],[aria-hidden="true"],[disabled],[inert],[hidden]') && !el.hasAttribute('form');
  function choose(adapter,sel,match,root=adapter.root()) {
    return one(all(root,sel).filter(el=> enabled(el,adapter) && !el.closest(card+',a[href],'+comment) &&
      !el.querySelector('a[href],input,textarea') && match.test(label(el))));
  }
  function xTab(adapter,key) {
    const name=key==='following'?/^following$/i:/^for you$/i;
    return one(all(adapter.root(),'[role="tab"]').filter(el=>{
      const a=el.closest('a[href]');
      return enabled(el,adapter) && !el.closest(card) && (!a || a.href===location.href) &&
        !el.querySelector('a[href],input,textarea') && !el.hasAttribute('target') && name.test(label(el));
    }));
  }
  const sortButton=adapter=>choose(adapter,'button,[role="button"]',/^(?:sort by\s*:?\s*(?:top|most relevant|relevant|most recent|recent)|select feed view:\s*most (?:relevant|recent) first)$/i);
  function laneLabel(value) {
    let s=String(value||'').toLowerCase().trim();
    if (!s) return '';
    if (s.includes('(')) s=s.slice(0,s.indexOf('(')).trim();
    s=s.replace(/^sort by\s*:?\s*/,'').replace(/^select feed view:\s*/,'').trim();
    s=s.replace(/\s+first$/,'').trim();
    if (s.includes('relevant') || s==='top') return 'relevant';
    if (s.includes('recent') || s.includes('latest') || s==='newest') return 'recent';
    return '';
  }
  function currentLane(adapter) {
    if (adapter.site==='x') {
      return one(['following','forYou'].filter(key=>xTab(adapter,key)?.getAttribute('aria-selected')==='true')) || 'home';
    }
    const sort=sortButton(adapter);
    const lane=sort && laneLabel(label(sort));
    return lane || laneLabel(globalThis.CircleTimeline?.selected?.()) || 'home';
  }
  // Keep the sequence for a command even if LinkedIn briefly remounts
  // the account controls and its adapter discards one interrupted pass.
  const steps=new WeakMap();
  async function nextSweep(cmd,progress,remaining) {
    const step=(steps.get(cmd)||0)+1;
    if (step>6) return 'limit';
    steps.set(cmd,step);
    let timer;
    try {
      const answer=await Promise.race([
        chrome.runtime.sendMessage({op:'feedProgress',id:cmd.id,step,...progress}),
        new Promise(resolve=>{timer=setTimeout(()=>resolve(null),Math.min(remaining,26000));})
      ]);
      if (['scan','scrollUp','wait','done','stop'].includes(answer?.action)) return answer.action;
    } catch { /* A disconnected worker cannot authorize more scrolling. */ }
    finally { clearTimeout(timer); }
    return '';
  }
  async function expand(adapter,expanded) {
    const selector=adapter.site==='x' ? '[data-testid="tweet-text-show-more-link"]' :
      '.feed-shared-inline-show-more-text__see-more-less-toggle,[data-view-name="feed-commentary"] button,[data-view-name="feed-post-commentary"] button';
    let count=0;
    for (const el of all(adapter.root(),selector)) {
      if (expanded.has(el) || !enabled(el,adapter) || !el.matches('button,[role="button"]') ||
          !el.closest(card) || el.closest('a[href],'+comment+','+quote) || el.querySelector('a[href]') ||
          !/^(?:…|\.{3})?\s*(?:(?:show|see) )?more(?: of (?:this )?post)?$/i.test(label(el))) continue;
      adapter.guard();
      expanded.add(el);
      el.click();
      if (++count>=6) break;
    }
    if (count) { adapter.log?.tool('open'); await wait(240); adapter.guard(); }
  }
  function merge(old,extra) {
    const out={...old,...extra};
    for (const [k,limit] of [['images',6],['links',5],['frames',2]]) {
      if (old?.[k]) out[k]=compact([...old[k],...extra[k] || []],limit);
    }
    if (old?.caption && extra.caption) out.caption=clip(compact([...old.caption.split('\n'),...extra.caption.split('\n')],24).join('\n'),3000);
    if (old?.discussants) out.discussants=[...new Map([...old.discussants,...extra.discussants || []].map(p=>[p.profile,p])).values()].slice(0,12);
    return out;
  }

  // Bound each pass by distinct verified post URLs, never by scroll count
  // or elapsed time. The deadline still interrupts a slow or stalled pass.
  const budget=deep=>deep?200000:120000;
  async function read(cmd,adapter) {
    if (cmd.feed.guided!==true) throw Error('The navigation agent must start the feed scan.');
    const started=Date.now();
    const {deep,known,lane:requested='home'}=cmd.feed;
    const cache=new Set(known), posts=new Set(), items=new Map(), sizes=new Map(), expanded=new WeakSet();
    const revisits=new Map();
    const frames=new Map(), encoder=new TextEncoder(), size=item=>encoder.encode(JSON.stringify(item)).length+1;
    const cap=Math.min(500,cmd.limit), maxBytes=6500000;
    let bytes=0, frameBytes=0, frameLimit=false, batches=0, matches=0, overlap=0, stretch=0, idle=0, stalled=0;
    let logged=0;
    const reportBatch=()=>{
      if (logged<batches) adapter.log?.batch(posts.size);
      logged=batches;
    };
    let metadataOmitted=false, freshCount=0, revisitBytes=0;
    const expires=Math.min(adapter.expires-3500,started+budget(deep));
    const timeLeft=()=>expires-Date.now();
    adapter.guard();
    await reset(adapter);
    // Navigation has already selected the view. Reading must never click
    // a different sort, timeline tab or refresh banner behind the agent.
    // When the site uses unfamiliar labels the navigator can identify
    // the selected tab or sort choice by its meaning. Bind that decision
    // to the same live control before using its lane for history or dates.
    const observed=currentLane(adapter);
    const selected=()=>globalThis.CircleTimeline?.selected() || '';
    const choice=observed==='home' && requested!=='home' && cmd.feed.selectedLabel;
    const inferred=choice && (choice===selected() || laneLabel(choice)===requested && laneLabel(selected())===requested);
    const actual=inferred ? requested : observed;
    const laneChanged=()=>{
      if (actual==='home') return false;
      const visibleLane=currentLane(adapter);
      if (visibleLane!=='home') return visibleLane!==actual;
      // Scrolling can hide the entire tab bar. A different visible
      // selection, however, requires a new navigation decision.
      if (!inferred) return false;
      const live=selected();
      return !!live && live!==choice;
    };
    const fallback=requested!=='home' && requested!==actual;
    // Timelines reorder and virtualize cards. Restart at the top and compare
    // permalinks on every screen. A partial pass's per-view count is only a
    // hint for how long to tolerate overlap, never a scroll offset or cursor.
    const resume=deep && cmd.feed.resume===true && cache.size>0 && !fallback;
    const resumeSeen=Math.min(4000,cmd.feed.resumeSeen || Math.min(500,cache.size));
    const target=(adapter.site==='x'?40:12)*(deep?2:1);
    const adaptive=adapter.site==='x' && cmd.feed.adaptive===true && deep && !resume && !fallback &&
      ['following','forYou'].includes(actual);
    // Measure disjoint blocks of distinct links, even on dense screens.
    // Bonus reads never move the required 80-link checkpoint.
    let goal=target, recentNew=0;
    const extend=()=>adaptive && posts.size===goal && goal<120 && recentNew>=10 && timeLeft()>10000;
    const prior=new Set(resume?cmd.feed.prior:[]);
    const chronological=['following','recent'].includes(actual);
    const boundary=chronological ? (deep?24:12) : (deep?60:30);
    const maxBatches=deep ? 850 : 180;
    // One scan decision covers a block of visible screens, with an earlier
    // decision if the reader encounters sustained overlap or stops moving.
    const block=48;
    let checkpoint=block;
    function finish(stop,partial=false) {
      adapter.guard();
      reportBatch();
      if(adaptive && posts.size>=target && ['time limit','size limit','item limit','batch limit','agent unavailable',
          'agent finished','known or older posts','end of feed'].includes(stop) && !laneChanged()){
        stop='post window reached';
        partial=false;
      }
      // Prioritize newly discovered posts over revisits and secondary rows.
      // The combined result must fit the normal count and payload budgets.
      for (const [id,item] of revisits) {
        if (items.size>=cap) break;
        if (bytes+sizes.get(id)>maxBytes) continue;
        bytes+=sizes.get(id);
        items.set(id,item);
      }
      const represented=new Set([...items.values()].map(item=>item.url).filter(url=>posts.has(url)));
      const empty=!posts.size && !items.size;
      const verifiedEmpty=empty && all(adapter.root(),'[data-testid="emptyState"],.feed-shared-empty-state').some(adapter.visible);
      const error=empty && !verifiedEmpty;
      const notes=[fallback ? 'Requested lane unavailable.' : '',frameLimit?'Additional video frames omitted.':'',
        metadataOmitted?'Some attachments omitted.':''].filter(Boolean).join(' ');
      const reason=error ? 'No verifiable feed entries. Check the page layout or account.' :
        [partial?'Partial feed.':'Feed sample complete.',stop+'.',notes].filter(Boolean).join(' ');
      return {status:error?'error':'ok',reason,items:[...items.values()],
        scan:{lane:actual,batches,seen:posts.size,known:matches,partial:partial || error || fallback,
          returned:items.size,elapsedMs:Math.max(0,Date.now()-started),fresh:freshCount,skipped:posts.size-represented.size,
          stop:(fallback?'lane fallback, ':'')+stop}};
    }
    while (batches<maxBatches) {
      adapter.guard();
      if (timeLeft()<=0) return finish('time limit',true);
      if (laneChanged()) return finish('lane changed',true);
      await expand(adapter,expanded);
      if (adapter.resolvePost && timeLeft()>4000) {
        await adapter.resolvePost(timeLeft);
        adapter.guard();
        if (laneChanged()) return finish('lane changed',true);
      }
      batches++;
      // New arrivals at the top push previously seen posts further down.
      // Count matched permalinks only when estimating the unfinished overlap.
      const priorMatches=matches;
      let discovered=0, fresh=0, familiar=0, changed=0;
      for (const {node,item} of adapter.collect()) {
        const old=items.get(item.id) || revisits.get(item.id);
        const datedOut=item.date && Date.parse(item.date)<cmd.since;
        const first=node && !posts.has(item.url);
        const knownPost=node && cache.has(item.url);
        if (first) {
          if(adaptive && posts.size>=goal)break;
          posts.add(item.url);
          if(adaptive && posts.size>goal-20 && !knownPost && !datedOut &&
             item.kind==='post' && item.profile!==cmd.account)recentNew++;
          discovered++;
          if (knownPost) {
            matches++;
            if (!datedOut) familiar++;
          } else if (!datedOut) {
            fresh++;
            if (item.kind==='post') freshCount++;
          }
        }
        if (datedOut) continue;
        // On repeat deep scans, keep a small sample for changing counts.
        // Skip expensive media work on known posts. Comments and the owner's
        // own posts share this lower-priority pool to avoid filling a batch.
        const secondary=resume && !items.has(item.id) && (knownPost || item.kind!=='post');
        if (secondary && !old) {
          if (revisits.size>=Math.min(64,cap)) continue;
          if (knownPost && (!first || (matches>6 && matches%16!==0))) continue;
        }
        if (node) {
          const {extra,video}=metadata(node,item,adapter.site==='x');
          // Video evidence has its own budget to leave room for several
          // hundred additional text posts when large clips come first.
          if (!secondary && video && adapter.visible(video) && (old?.extra?.frames?.length || 0)<2 && timeLeft()>1250) {
            const previous=frames.get(item.id);
            if (frameBytes>3000000 || bytes>maxBytes-250000) frameLimit=true;
            else if (!previous || Math.abs(previous.time-video.currentTime)>1 || (!previous.ok && batches>previous.batch+1)) {
              const data=await sample(cmd,video,adapter.guard);
              adapter.guard();
              frames.set(item.id,{time:video.currentTime,batch:batches,ok:!!data});
              if (data && !old?.extra?.frames?.includes(data)) {
                extra.frames=[data];
                frameBytes+=data.length;
              }
            }
          }
          if (old?.extra || Object.keys(extra).length) item.extra=merge(old?.extra,extra);
          for (const k of ['comments','reactions','impressions']) if (old && k in old && !(k in item)) item[k]=old[k];
        }
        if (item.extra && !adapter.valid(item,cmd)) {
          // A malformed attachment must not discard a verified post.
          delete item.extra;
          metadataOmitted=true;
        }
        if (!adapter.valid(item,cmd)) continue;
        let length=size(item);
        // A re-render can replace an auxiliary row with a complete post.
        // Never account for or return the same ID in both pools.
        if (!secondary && revisits.delete(item.id)) {
          revisitBytes-=sizes.get(item.id);
          sizes.delete(item.id);
        }
        const previousBytes=sizes.get(item.id) || 0;
        if (secondary) {
          if (revisitBytes-previousBytes+length<=512000) {
            revisitBytes+=length-previousBytes;
            sizes.set(item.id,length);
            revisits.set(item.id,item);
          }
          continue;
        }
        if (bytes-previousBytes+length>maxBytes && item.extra?.frames) {
          frameLimit=true;
          delete item.extra.frames;
          length=size(item);
        }
        if (bytes-previousBytes+length>maxBytes) return finish('size limit',true);
        bytes+=length-previousBytes;
        sizes.set(item.id,length);
        if (!old) changed++;
        items.set(item.id,item);
        if (items.size>=cap) return finish('item limit',true);
      }
      reportBatch();
      const crossing=resume && priorMatches<resumeSeen && familiar>0;
      if (fresh || crossing) { stretch=0; overlap=0; }
      else if (discovered) { stretch++; overlap+=discovered; }
      const overlapReached=stretch>=(chronological?5:10) && overlap>=boundary;
      if (laneChanged()) return finish('lane changed',true);
      if (all(adapter.root(),'[data-testid="emptyState"],.feed-shared-empty-state').some(adapter.visible)) return finish('end of feed');
      if (timeLeft()<=0) return finish('time limit',true);
      // Deep X scans can traverse dense screens very quickly. Preserve
      // the agent's first block decision and any earlier overlap decision.
      // Short partial samples already grow to the full deep target. When
      // the previous pass reached at least that depth, require a further
      // window of known links or a full new sample before stopping here.
      if(adaptive && posts.size===goal && checkpoint===block && batches<block)checkpoint=batches;
      const swept=!deep || adapter.site!=='x' || batches>block || adaptive && checkpoint>block;
      const beyond=!resume || resumeSeen<target || freshCount>=target || matches>=resumeSeen+target;
      if (!fallback && swept && beyond && posts.size>=goal && !overlapReached && batches<checkpoint) {
        if(!extend())return finish('post window reached');
        goal+=20;
        recentNew=0;
        // Inspect the rest of this screen before moving. A dense viewport
        // can contain both the last required link and several bonus links.
        continue;
      }
      if(prior.size && !overlapReached && batches<checkpoint){
        // Only current, returnable original posts can extend the previous
        // archived sample. The server independently checks the saved union.
        const distinct=new Set(prior);
        for(const item of items.values()){
          if(item.kind==='post' && item.profile!==cmd.account && posts.has(item.url))distinct.add(item.url);
        }
        if(distinct.size>=target)return finish('continued window reached');
      }
      idle=discovered || changed ? 0 : idle+1;
      const loading=all(adapter.root(),'[role="progressbar"],[aria-busy="true"],.artdeco-loader').some(adapter.visible);
      adapter.guard();
      if (batches>=checkpoint || overlapReached || stalled>=3 && idle>=3 || idle>=20) {
        const action=await nextSweep(cmd,{view:actual,batches,seen:posts.size,fresh:freshCount,
          known:matches,stalled,idle,loading},timeLeft());
        adapter.guard();
        if (timeLeft()<=0) return finish('time limit',true);
        if (laneChanged()) return finish('lane changed',true);
        if (action==='done') return finish(overlapReached?'known or older posts':'agent finished');
        if (action==='stop') return finish('agent stopped',true);
        if (action==='limit') return finish('batch limit',true);
        if (!action) return finish('agent unavailable',true);
        checkpoint=batches+block;
        stalled=idle=stretch=overlap=0;
        if(adaptive && posts.size===goal && action==='scan')continue;
        if (action==='wait') {
          adapter.log?.tool('wait');
          await wait(Math.min(timeLeft(),1500));
          continue;
        }
        if (action==='scrollUp') {
          const host=scroller(adapter.root()), before=host.scrollTop;
          host.scrollBy({top:-Math.ceil(Math.min(innerHeight,host.clientHeight)*0.75),behavior:'instant'});
          adapter.log?.scroll('scrollUp',host.scrollTop-before);
          await wait(Math.min(timeLeft(),550));
          continue;
        }
      }
      const host=scroller(adapter.root());
      const height=Math.min(innerHeight,host.clientHeight);
      const position=host.scrollTop;
      host.scrollBy({top:Math.max(1,Math.floor(height*0.76)),behavior:'instant'});
      adapter.log?.scroll('scrollDown',host.scrollTop-position);
      stalled=host.scrollTop<=position+1 && !discovered && !changed ? stalled+1 : 0;
      // Avoid paying a full lazy-load delay when the site has already
      // rendered another screen. Keep the longer wait near the loaded edge.
      const buffered=host.scrollHeight-host.scrollTop-host.clientHeight>=height;
      const delay=loading || stalled ? 520 : crossing && !fresh ? 225 : buffered ? 340 : 520;
      await wait(Math.min(timeLeft(),1800,delay+stalled*210+(loading ? 320 : 0)));
    }
    return finish('batch limit',true);
  }
  globalThis.CircleFeed=Object.freeze({read,mediaText,budget});
})();
