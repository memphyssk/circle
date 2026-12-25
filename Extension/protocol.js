/* Shared by the isolated-world reader and MV3 worker. No page-to-extension API. */
// Navigation is an address on the current service. Keep the site in the
// worker, never in the model's output. No catalog of known page layouts.
globalThis.CircleReadPath = function CircleReadPath(path) {
  if(typeof path!=='string' || path.length>2000 || !/^\/(?!\/)/.test(path) ||
     /[\s\\#\x00-\x1f\x7f]/u.test(path))return false;
  const [route]=path.split('?',1);
  if(/%2f|%5c|%3f|%23|%25/i.test(route))return false;
  try {
    const raw=decodeURIComponent(route);
    if(/[\x00-\x1f\x7f-\x9f\\]/u.test(raw) || /(?:^|\/)\.{1,2}(?:\/|$)/.test(raw) ||
       /^\/(?:account|auth|authwall|chat|download|login|logout|uas|checkpoint|challenge|signup|oauth|settings|messaging|messages|i\/flow|i\/api|i\/authorize|i\/chat|i\/oauth|i\/oauth2|i\/redirect|i\/settings|in\/[^\/]+\/edit|intent|compose|share|redir|redirect|safety\/go|voyager|api)(?:\/|$)/i.test(raw))return false;
    const parsed=new URL(path,'https://circle.invalid');
    if(parsed.origin!=='https://circle.invalid' || parsed.pathname.length>500 ||
       /[\x00-\x1f\x7f-\x9f\\]/u.test(decodeURIComponent(parsed.search)))return false;
    for (const key of parsed.searchParams.keys()) {
      if(/^(?:url|redirect|redirect_uri|redirect_url|next|return|return_to|continue|target|token|access_token|auth|password|session|code|csrf|action)$/i.test(key))return false;
    }
    return true;
  } catch {return false;}
};

// Only a managed command explicitly requested by the worker can produce
// progress. Neither the approval nor a page string is copied into the log.
(() => {
  'use strict';
  const quiet=()=>{};
  const off=Object.freeze({batch:quiet,scroll:quiet,tool:quiet,clicked:quiet,
    intoView:(el,behavior='auto')=>el.scrollIntoView({block:'center',behavior})});
  const tools=new Set(['type','focus','inspect','open','deduplicate','attach','close','wait','upload']);
  function forJob(cmd,enabled) {
    if(enabled!==true || !/^[a-f0-9]{32}$/.test(cmd?.id))return off;
    const id=cmd.id,deadline=cmd.deadline;
    let start=0, bursts=0, clicked=false, total=0;
    const recent=new Map();
    function emit(event,action,status,quantity) {
      try {
        const now=Date.now();
        if(clicked || now>=deadline)return;
        if(event==='click')clicked=true;
        else {
          if(now-start>=1000){start=now;bursts=0;}
          const tag=event+' '+action+' '+status;
          if(bursts>=18 || recent.has(tag) && now-recent.get(tag)<65)return;
          recent.set(tag,now);
          ++bursts;
        }
        const packet={op:'liveLog',id,event,action,status};
        if(Number.isFinite(quantity)){
          if(event==='scroll')packet.pixels=Math.max(-1000000,Math.min(1000000,Math.round(quantity)));
          if(event==='batch')packet.count=Math.min(1000000,Math.max(0,Math.floor(quantity)));
        }
        // Native host disconnects, suspension or a closed tab cannot hold
        // up a scan or change the result of a publishing attempt.
        chrome.runtime.sendMessage(packet)?.catch?.(quiet);
      }catch{}
    }
    const scroll=(action,delta)=>{
      if(['scrollUp','scrollDown','scrollTo'].includes(action) && Number.isFinite(delta))
        emit('scroll',action,Math.round(delta)===0?'info':'done',delta);
    };
    return {
      batch(size){
        if (!Number.isSafeInteger(size) || size<0)return;
        emit('batch','read','done',Math.max(0,size-total));
        total=Math.max(total,size);
      },
      scroll,
      intoView(el,behavior='auto'){
        let before;
        try{before=el.getBoundingClientRect().top;}catch{}
        el.scrollIntoView({block:'center',behavior});
        try{scroll('scrollTo',before-el.getBoundingClientRect().top);}catch{}
      },
      tool(action,status='done'){
        if(tools.has(action) && ['done','start','info','failed','blocked'].includes(status))
          emit('tool',action,status);
      },
      clicked(){emit('click','submit','done');}
    };
  }
  globalThis.CircleLive=Object.freeze({forJob});
})();

// A choice is scoped to one observation. Keep DOM nodes and media in Chrome.
// The Mac receives displayed text to judge drafts and prior publications.
(() => {
  'use strict';
  const jobs=new WeakMap();
  const clean=(value,n)=>Array.from(String(value||'').replace(/[\x00-\x1f\x7f\s]+/g,' ').trim()).slice(0,n).join('');
  const allowed=new Set(['connect','open','focus','inspect','type','deduplicate','attach','submit','scroll','close','wait']);
  function fail(reason){throw Error(reason);}
  async function choose(cmd,summary,options,evidence,problem=''){
    if(cmd?.agentic!==true || !['post','comment','reply','reaction','message','invitation','connect','follow'].includes(cmd.kind) || cmd.type!=='execute' ||
       !Array.isArray(options) || !options.length || options.length>24) fail('No eligible publishing controls.');
    const state=jobs.get(cmd)||{history:[]};
    jobs.set(cmd,state);
    if(state.pending || state.done || state.history.length>=16) fail('Publishing stopped at the step limit.');
    if(Date.now()>=cmd.deadline) fail('The publishing decision timed out.');
    const page={site:cmd.account.startsWith('https://x.com/')?'x':'linkedin',format:cmd.kind==='post'?(cmd.publish?.Kind||'image'):(cmd.thread===true?'thread':cmd.kind),
      step:state.history.length+1,history:[...state.history],summary:clean(summary,1800),
      options:options.map(({action,label},i)=>({id:i+1,action,label:clean(label,240)}))};
    if(cmd.judgment===true){
      if(typeof evidence!=='string' || Array.from(evidence).length>22000 || !evidence.startsWith('{'))
        fail('Missing publishing observation.');
      const data=JSON.parse(evidence);
      if(!Object.hasOwn(data,'draft') || !Array.isArray(data.own))fail('Incomplete publishing observation.');
      page.evidence=evidence;
    }
    if(!page.summary || page.options.some(o=>!o.label || !allowed.has(o.action))) fail('Invalid publishing controls.');
    state.pending=true;
    let timer,reply;
    try {
      reply=await Promise.race([
        chrome.runtime.sendMessage({op:'publishStep',id:cmd.id,page}),
        new Promise(resolve=>{timer=setTimeout(()=>resolve(null),Math.min(27000,cmd.deadline-Date.now()));})
      ]);
    } catch {
      state.done=true;
      fail('Chrome lost the publishing connection.');
    } finally {clearTimeout(timer);state.pending=false;}
    if(!reply || reply.error || reply.action==='stop' || Date.now()>=cmd.deadline) {
      state.done=true;
      if(reply?.error)fail(clean(reply.error,180)||'Invalid publishing response.');
      if(reply===null || Date.now()>=cmd.deadline)fail('The publishing decision timed out.');
      if(reply?.action==='stop' && reply.target===0)
        fail(problem || 'The agent gave no reason for stopping at step '+page.step+'. The available actions were '+
          page.options.map(o=>o.action).join(', ')+'.');
      fail('Chrome could not accept this publishing step.');
    }
    const index=page.options.findIndex(o=>o.id===reply.target && o.action===reply.action);
    if(index<0){state.done=true;fail('The publishing agent selected an unavailable control.');}
    const selected=page.options[index];
    state.history.push(clean(selected.action+' · '+selected.label,180));
    if(selected.action==='submit')state.done=true;
    return options[index];
  }
  globalThis.CirclePublisher=Object.freeze({choose});
})();

(() => {
  'use strict';
  const origin = 'https://www.linkedin.com';
  function url(raw) {
    if (typeof raw !== 'string' || !raw || raw.length > 2000 ||
        /[\s\\\x00-\x1f]/.test(raw)) return null;
    try {
      const parsed = new URL(raw, origin);
      return parsed.origin === origin && !parsed.username && !parsed.password ? parsed : null;
    } catch { return null; }
  }

  function profile(raw) {
    const slug = url(raw)?.pathname.match(/^\/in\/([^/]+)\/?$/i)?.[1];
    if (!slug) return null;
    try {
      const decoded = decodeURIComponent(slug).normalize('NFC').toLowerCase();
      if (!/^[\p{L}\p{M}\p{N}_.-]{1,160}$/u.test(decoded) || decoded === 'me') return null;
      return origin + '/in/' + encodeURIComponent(decoded) + '/';
    } catch { return null; }
  }

  function activity(raw) {
    if (typeof raw !== 'string') return null;
    const path = url(raw)?.pathname;
    // LinkedIn's current feed rows often expose an fsd_update wrapper around
    // the same public activity URN. Accept that wrapper only on LinkedIn
    // values or same-origin paths, then keep one canonical public URL.
    const source = raw.startsWith('urn:li:') ? raw : path || '';
    const id = source.match(/^urn(?::|%3A)li(?::|%3A)activity(?::|%3A)(\d{6,22})$/i)?.[1] ||
      source.match(/^urn(?::|%3A)li(?::|%3A)fsd_update(?::|%3A)\(urn(?::|%3A)li(?::|%3A)activity(?::|%3A)(\d{6,22})[,)]/i)?.[1] ||
      path?.match(/^\/feed\/update\/urn(?::|%3A)li(?::|%3A)activity(?::|%3A)(\d{6,22})\/?$/i)?.[1] ||
      path?.match(/^\/feed\/update\/urn(?::|%3A)li(?::|%3A)fsd_update(?::|%3A)\(urn(?::|%3A)li(?::|%3A)activity(?::|%3A)(\d{6,22})[,)]/i)?.[1] ||
      path?.match(/^\/posts\/[^/]*[-_]activity-(\d{6,22})(?:-[^/]+)?\/?$/)?.[1];
    return id ? origin + '/feed/update/urn:li:activity:' + id + '/' : null;
  }

  const clip = (value, limit) => typeof value === 'string'
    ? value.replace(/[\u0000-\u0008\u000B-\u001F]/g, ' ').trim().slice(0, limit) : '';
  function resumeOK(f) {
    if(f.adaptive!==undefined && (f.adaptive!==true || f.deep!==true || f.resume ||
       !['following','forYou'].includes(f.lane)))return false;
    if(f.prior!==undefined){
      const max=['relevant','recent'].includes(f.lane)?24:80;
      if(f.resume!==true || !Array.isArray(f.known) || !Array.isArray(f.prior) ||
         !f.prior.length || f.prior.length>=max || new Set(f.prior).size!==f.prior.length ||
         !f.prior.every(link=>f.known.includes(link)))return false;
    }
    return (f.resume===undefined || typeof f.resume==='boolean') &&
      (!f.resume || f.deep===true) &&
      (f.resumeSeen===undefined || (Number.isSafeInteger(f.resumeSeen) &&
        f.resumeSeen>=0 && f.resumeSeen<=100000));
  }
  globalThis.CircleBridge = Object.freeze({ origin, url, profile, activity, clip, resumeOK });
})();

(() => {
  'use strict';
  const { origin, url, profile, activity } = CircleBridge;
  const isID = x => typeof x === 'string' && /^[a-f0-9]{32}$/.test(x);
  const frames = new Set(['feed', 'notifications', 'profile', 'own', 'owner', 'engagement']);
  // These observations are private writer context for a single person. A
  // reaction or repost refers to somebody else's content, never their words.
  function engagementRead(cmd) {
    return cmd.type==='read' && !cmd.kind && !cmd.body && !cmd.publish && !cmd.imageSHA256 &&
      !cmd.targetText && !cmd.mentionURL && !cmd.approved && cmd.limit<=50;
  }
  function engagementItem(item,cmd) {
    return !!item && item.profile===cmd.profile && item.public===true &&
      isText(item.id,500) && isText(item.author,240) && isText(item.text,5000) &&
      (item.parent===undefined || item.kind==='reply' && (item.parent==='' || isText(item.parent,1500))) &&
      (item.date==='' || typeof item.date==='string' && /^\d{4}-\d{2}-\d{2}T.*(?:Z|[+-]\d{2}:\d{2})$/.test(item.date) &&
        Number.isFinite(Date.parse(item.date))) &&
      Object.keys(item).every(k=>['id','url','author','profile','text','date','kind','public','parent'].includes(k));
  }
  function engagementRoute(raw,cmd) {
    if (cmd?.type!=='read' || cmd.source!=='engagement' || !route(cmd)) return false;
    const u=url(raw);
    if (!u || !raw.startsWith(origin+'/') || u.hash) return false;
    const match=u.pathname.match(/^\/in\/([^/]+)\/recent-activity\/(comments|reactions|all)\/?$/i);
    return !!match && profile('/in/'+match[1]+'/')===cmd.profile &&
      cmd.url===cmd.profile+'recent-activity/'+match[2].toLowerCase()+'/';
  }
  // Only for the browser's final destination after LinkedIn redirects. Keep
  // the command itself canonical and never infer identity from this result.
  function ownerRoute(raw, source, account) {
    const u = url(raw);
    if (!u || !raw.startsWith(origin + '/') || !account || profile(account) !== account) return false;
    if (source === 'owner') return profile(raw) === account;
    const slug = u.pathname.match(/^\/in\/([^/]+)\/recent-activity(?:\/(?:all|posts))?\/?$/i)?.[1];
    return source === 'own' && !!slug && profile('/in/' + slug + '/') === account;
  }
  function route(cmd) {
    const expected = profile(cmd.account);
    if (!expected || expected !== cmd.account) return null;
    let allowed;
    if (cmd.type === 'read' && frames.has(cmd.source)) {
      if (cmd.source==='engagement') {
        if (!cmd.profile || cmd.profile===expected || profile(cmd.profile)!==cmd.profile) return null;
        return ['comments','reactions','all'].some(part=>cmd.url===cmd.profile+'recent-activity/'+part+'/') ? cmd.url : null;
      }
      if (cmd.source === 'profile') allowed = [profile(cmd.url)];
      if (cmd.source === 'owner' && cmd.url===expected) allowed = [expected];
      if (cmd.source === 'feed') allowed = [origin + '/feed/'];
      if (cmd.source === 'notifications') allowed = [origin + '/notifications/'];
      if (cmd.source === 'own') allowed = ['all/', 'posts/', ''].map(part =>
        expected + 'recent-activity/' + part);
    } else if (cmd.type === 'execute') {
      if (['comment','reply','reaction'].includes(cmd.kind)) allowed = [activity(cmd.url)];
      if (['message','invitation','connect'].includes(cmd.kind) && cmd.profile === cmd.url && cmd.profile !== expected)
        allowed = [profile(cmd.profile)];
      if (cmd.kind === 'post') allowed = [origin + '/feed/'];
    }
    const input = url(cmd.url);
    if (!allowed || !input || !cmd.url.startsWith(origin + '/') ||
        input.search || input.hash) return null;
    return allowed.find(v => v && (cmd.url === v || cmd.url + '/' === v)) || null;
  }

  const isText = (t, max) => typeof t === 'string' && t.trim().length > 0 &&
    t.length <= max && !/[\x00-\x08\x0b-\x1f]/.test(t);
  function commentTarget(raw, parent) {
    const u = url(raw);
    if (!u || !raw.startsWith(parent+'?commentUrn=') || u.hash || u.search.includes('&') ||
        u.origin + u.pathname !== parent) return false;
    const urn = u.searchParams.get('commentUrn');
    const match = /^urn:li:comment:\((activity|ugcPost):(\d{6,22}),\d{1,22}\)$/.exec(urn);
    return !!match && (match[1] === 'ugcPost' || parent.endsWith(':'+match[2]+'/'));
  }
  // This is an inline recommendation, never the reply destination. Mirror
  // exactMention on the Mac and keep the original post/link contract separate.
  function referralMatches(cmd, value) {
    const name=cmd?.referral?.name;
    if (!name || typeof value!=='string' || value.includes('＠') || value.split('@').length!==2) return false;
    const [before,after]=value.split('@'+name);
    return after!==undefined && (!before || /[\s([“‘]$/u.test(before)) &&
      (!after || /^[\s,.:;!?—–\])”]/u.test(after));
  }
  function validReferral(cmd, canonical, now) {
    const r=cmd.referral;
    return !!r && typeof r==='object' && !Array.isArray(r) && Object.keys(r).length===2 &&
      cmd.type==='execute' && cmd.agentic===true && cmd.judgment===true &&
      Number.isSafeInteger(cmd.approved) && cmd.approved>0 && cmd.approved<=now+1000 && cmd.approved<cmd.deadline &&
      !['thread','mentionURL','mentionName','mentions','imageSHA256','publish','altText'].some(k=>k in cmd) &&
      (cmd.kind==='reply' || !('commentURL' in cmd)) &&
      cmd.author!==cmd.account && !!cmd.profile && canonical(cmd.profile)===cmd.profile && cmd.profile!==cmd.account &&
      !!r.profile && canonical(r.profile)===r.profile && r.profile!==cmd.account && r.profile!==cmd.profile &&
      isText(r.name,160) && r.name===r.name.trim() && !/[@＠\x00-\x1f\x7f]|https?:\/\/|www\./iu.test(r.name) &&
      referralMatches(cmd,cmd.body);
  }
  // Agentic commands carry the sealed approval as an agent brief. The
  // protocol keeps only transport shape, bounded text and same-site routing.
  // Account, exact wording, recipient, audience, media meaning and receipt
  // consistency are decided from the live observation by the agent.
  function agenticExecute(cmd, installation, now) {
    if (!cmd || cmd.type!=='execute' || cmd.agentic!==true ||
        !['post','comment','reply','reaction','message','invitation','connect'].includes(cmd.kind) ||
        !isID(cmd.id) || !installation || cmd.installation!==installation ||
        !route(cmd) || !Number.isSafeInteger(cmd.deadline) || cmd.deadline<=now ||
        !Number.isSafeInteger(cmd.approved) || cmd.approved<=0 || cmd.approved>now+1000 ||
        cmd.approved>=cmd.deadline) return false;
    // Attachment meaning and integrity are part of the agent's page
    // observation. The bridge only carries the bounded transfer envelope.
    if (cmd.kind==='post') return isText(cmd.body,3000) && isText(cmd.altText||'',300);
    if (cmd.kind==='reaction') return isText(cmd.body,32) && isText(cmd.author||'',240) && isText(cmd.profile||'',2000);
    if (cmd.kind==='connect') return isText(cmd.body||'',32) && isText(cmd.author||'',240) && isText(cmd.profile||'',2000);
    return isText(cmd.body||'',3000) && isText(cmd.author||'',240) &&
      isText(cmd.profile||'',2000) && isText(cmd.targetText||'',5000);
  }
  function validate(cmd, installation, now = Date.now()) {
    if (cmd?.type==='execute') {
      if (cmd.agentic!==true || cmd.judgment!==true) return false;
      return agenticExecute(cmd,installation,now);
    }
    if (cmd?.referral!==undefined && (!['comment','reply'].includes(cmd.kind) || !validReferral(cmd,profile,now))) return false;
    if (cmd?.source==='engagement' && !engagementRead(cmd)) return false;
    if (cmd?.retry!==undefined) return false;
    if (cmd?.agentic && ['message','invitation','reaction'].includes(cmd.kind) && cmd.judgment!==true)return false;
    if (cmd?.agentic!==undefined && (cmd.agentic!==true || cmd.type!=='execute' || !['post','comment','reply','reaction','message','invitation','connect'].includes(cmd.kind))) return false;
    if (cmd?.feed !== undefined) {
      const f=cmd.feed;
      if (cmd.type!=='read' || cmd.source!=='feed' || !f || typeof f.deep!=='boolean' ||
          !CircleBridge.resumeOK(f) || !['home','relevant','recent'].includes(f.lane) || !Array.isArray(f.known) || f.known.length>4000 ||
          !f.known.every(raw=>typeof raw==='string' && raw.length<=128 && activity(raw)===raw)) return false;
    }
    if(cmd?.publish !== undefined && !globalThis.CircleFiles.check(cmd,false,now)) return false;
    if (!cmd || cmd.thread !== undefined || !isID(cmd.id) || !installation || cmd.installation !== installation ||
        !route(cmd) || !Number.isSafeInteger(cmd.deadline) || cmd.deadline <= now) return false;
    if (cmd.type === 'read') {
      if(cmd.source==='owner' && (cmd.limit!==1 || cmd.kind || cmd.body ||
          cmd.imageSHA256 || cmd.profile && cmd.profile!==cmd.account))return false;
      return Number.isSafeInteger(cmd.limit) && cmd.limit > 0 &&
        Number.isSafeInteger(cmd.since) && cmd.since >= 0 && cmd.since <= now;
    }
    const limits = {connect:7, invitation:200, message:3000, reply:1250, reaction:16};
    if (Object.hasOwn(limits,cmd.kind)) {
      if (!isText(cmd.author,240) || cmd.author !== cmd.author.trim() ||
          !cmd.profile || cmd.profile === cmd.account || profile(cmd.profile) !== cmd.profile ||
          !isText(cmd.body,limits[cmd.kind]) || cmd.body !== cmd.body.trim() ||
          cmd.mentionURL || cmd.mentionName || cmd.mentions?.length || cmd.imageSHA256) return false;
      if (cmd.approved != null && (!Number.isSafeInteger(cmd.approved) || cmd.approved <= 0 ||
          cmd.approved > now+1000 || cmd.approved >= cmd.deadline)) return false;
      if (cmd.kind === 'connect') return cmd.agentic===true && cmd.judgment===true &&
        cmd.body==='Connect' && !cmd.targetText && !cmd.publish && !cmd.altText && !cmd.commentURL &&
        Number.isSafeInteger(cmd.approved) && cmd.profile===cmd.url;
      if (cmd.kind === 'message' || cmd.kind === 'invitation') return Number.isSafeInteger(cmd.approved) && cmd.profile === cmd.url;
      if (!isText(cmd.targetText,5000)) return false;
      if (cmd.kind === 'reaction') return ['Like','Celebrate','Support','Love','Insightful','Funny'].includes(cmd.body);
      return commentTarget(cmd.commentURL, cmd.url) && (!!cmd.referral || !/[@＠]/u.test(cmd.body));
    }
    if (!isText(cmd.body, cmd.kind === 'post' ? 3000 : 1250) ||
        cmd.body !== cmd.body.trim() || cmd.mentions?.length) return false;
    if (cmd.mentionURL || cmd.mentionName) {
      // On the author link comment these fields describe the published parent.
      const ownerPost = cmd.kind === 'post' ? cmd.body : cmd.targetText;
      const name = cmd.mentionName;
      if ((cmd.kind === 'comment' && cmd.author !== cmd.account) ||
          !isText(name,160) || name !== name.trim() || /[@\n]/.test(name) ||
          !cmd.mentionURL || profile(cmd.mentionURL) !== cmd.mentionURL ||
          cmd.mentionURL === cmd.account || !isText(ownerPost,3000) ||
          ownerPost.split('@').length !== 2 || !ownerPost.includes('@'+name) ||
          // The approved @ token must be unique. The person's display name
          // may also appear as ordinary prose elsewhere in the post.
          ownerPost.split('@'+name).length !== 2) return false;
      const [before,after] = ownerPost.split('@'+name);
      if ((before && !/\s$/.test(before)) || /^[\p{L}\p{N}_]/u.test(after)) return false;
    } else if (cmd.kind === 'post' && cmd.body.includes('@')) return false;
    if (cmd.kind === 'comment') return isText(cmd.targetText, 5000) && isText(cmd.author, 240)
      && (!!cmd.referral || !/[@＠]/u.test(cmd.body));
    return cmd.kind === 'post' && isText(cmd.altText, 300) &&
      !/https?:\/\/|www\./i.test(cmd.body + '\n' + cmd.altText) &&
      /^[a-f0-9]{64}$/.test(cmd.imageSHA256) &&
      (!cmd.audience || ['public', 'Public', 'Anyone'].includes(cmd.audience));
  }

  const kinds = new Set(['post', 'own', 'profile', 'notification', 'comment', 'reshare']);
  function itemOK(item,cmd) {
    if (cmd?.source==='engagement') {
      if (!engagementRoute(cmd.url,cmd) || !engagementItem(item,cmd)) return false;
      const post=activity(item.url);
      if (!post) return false;
      if (item.kind==='reply') return !cmd.url.endsWith('/reactions/') && commentTarget(item.url,post);
      if (item.url!==post || cmd.url.endsWith('/comments/')) return false;
      return item.kind==='reaction' || cmd.url.endsWith('/all/') && ['post','repost'].includes(item.kind);
    }
    if(cmd?.source==='owner'||item?.kind==='owner'){
      return !!(cmd?.type==='read' && cmd.source==='owner' && item?.kind==='owner' && profile(cmd.account)===cmd.account &&
        cmd.url===cmd.account && item.profile===cmd.account && item.url===cmd.account && item.id==='owner:'+cmd.account &&
        item.public===false && item.date==='' && isText(item.author,240) && isText(item.text,5000) &&
        item.text.startsWith('Name: '+item.author+'\n') && !['degree','comments','reactions','impressions'].some(k=>k in item));
    }
    if(item?.kind==='own' && cmd && (item.profile!==cmd.account || activity(item.url)!==item.url))return false;
    return item && isText(item.id, 500) && url(item.url) && item.url.startsWith(origin + '/') &&
      isText(item.author, 240) && (!item.profile || profile(item.profile) === item.profile) &&
      isText(item.text, 5000) && kinds.has(item.kind) && (!('degree' in item) || item.kind==='post' && item.public===true && item.degree===2) &&
      ['impressions','reactions','comments'].every(key => !(key in item) ||
        (item.kind === 'own' && Number.isSafeInteger(item[key]) && item[key] >= 0)) &&
      (item.date === '' || (typeof item.date === 'string' && Number.isFinite(Date.parse(item.date))));
  }
  globalThis.CircleBridge = Object.freeze({ ...CircleBridge, isID, validate, route, ownerRoute, itemOK, commentTarget,
    engagementRoute, engagementRead, engagementItem, referralMatches, validReferral });
})();

// X commands have a separate origin, account namespace, targets and evidence.
// Only DOM links are canonicalized. Mac commands must already be canonical.
(() => {
  'use strict';
  const {isID, clip} = CircleBridge;
  const origin = 'https://x.com';
  const reserved = new Set(('about account accounts ads api business communities compose download ' +
    'explore followers following hashtag help home i intent jobs lists login logout media messages ' +
    'notifications privacy search settings share signup status statuses tos verified').split(' '));
  function url(raw) {
    if (typeof raw !== 'string' || !raw || raw.length > 2000 || /[\s\\\x00-\x1f]/.test(raw) ||
        !(raw.startsWith(origin + '/') || (raw.startsWith('/') && !raw.startsWith('//')))) return null;
    try {
      const parsed = new URL(raw, origin);
      return parsed.origin === origin && !parsed.username && !parsed.password ? parsed : null;
    } catch { return null; }
  }
  function profile(raw) {
    const handle = url(raw)?.pathname.match(/^\/([a-zA-Z0-9_]{1,15})\/?$/)?.[1]?.toLowerCase();
    return handle && !reserved.has(handle) ? origin + '/' + handle : null;
  }
  function status(raw) {
    const match = url(raw)?.pathname.match(/^(\/[a-zA-Z0-9_]{1,15})\/status\/(\d{1,22})\/?$/);
    const user = match && profile(match[1]);
    return user ? user + '/status/' + match[2] : null;
  }
  function route(cmd) {
    const expected = profile(cmd?.account);
    if (!expected || expected !== cmd.account || typeof cmd.url !== 'string') return null;
    let path;
    if (cmd.type === 'read') {
      switch (cmd.source) {
        case 'feed': path = origin + '/home'; break;
        case 'notifications': path = origin + '/notifications'; break;
        case 'own': path = expected; break;
        case 'metrics':
          if (cmd.limit===1 && cmd.since===0 && cmd.url.startsWith(expected+'/status/')) path=status(cmd.url);
          break;
        case 'following': case 'followers': path = expected + '/' + cmd.source; break;
        case 'profile': if (cmd.url !== expected) path = profile(cmd.url); break;
        case 'engagement':
          if (cmd.profile && cmd.profile!==expected && profile(cmd.profile)===cmd.profile) path=cmd.profile+'/with_replies';
          break;
      }
    } else if (cmd.type === 'execute') {
      if (cmd.kind === 'post') path = origin + '/home';
      if (cmd.kind === 'follow' && cmd.profile===cmd.url && cmd.profile!==expected) path=profile(cmd.url);
      if (cmd.kind === 'comment' && cmd.profile && profile(cmd.profile) === cmd.profile &&
          cmd.url.startsWith(cmd.profile + '/status/')) path = status(cmd.url);
    }
    return path && path === cmd.url ? path : null;
  }
  function engagementRoute(raw,cmd) {
    if (cmd?.type!=='read' || cmd.source!=='engagement' || !route(cmd)) return false;
    const u=url(raw);
    return !!u && raw.startsWith(origin+'/') && !u.hash &&
      u.origin+u.pathname.replace(/\/$/,'').toLowerCase()===cmd.url;
  }
  // Match the Mac's conservative estimate. The site's own composer is final.
  function weight(value) {
    let n = 0;
    for (const ch of value) {
      const cp = ch.codePointAt(0);
      n += cp <= 4351 || (cp >= 8192 && cp <= 8205) ||
        (cp >= 8208 && cp <= 8223) || (cp >= 8242 && cp <= 8247) ? 1 : 2;
    }
    return n;
  }
  const isText = (s, n) => typeof s === 'string' && s.trim().length > 0 &&
    s.length <= n * 2 && Array.from(s).length <= n && !/[\x00-\x08\x0b-\x1f]/.test(s);
  const plain = s => isText(s, 280) && s === s.trim() && weight(s) <= 280 &&
    !/(?:[@＠]|(?:https?|ftp):|www\.|[\p{L}\p{N}-]+\.[\p{L}]{2,}|[<>]|[\x00-\x09\x0b-\x1f\x7f]|\p{Cf})/iu.test(s.replace(/\u200d/g,''));
  function link(s) {
    if (typeof s !== 'string' || !/^https:\/\/[^/:?#\s]+(?:[/?#][^\s]*)?$/u.test(s) ||
        /[@\\<>"'\x00-\x1f\x7f\p{Cf}]/u.test(s) || new TextEncoder().encode(s).length > 1225) return false;
    try {
      const u = new URL(s);
      const host = u.hostname.replace(/\.$/,'');
      return u.protocol === 'https:' && !u.username && !u.password && !u.port &&
        host.includes('.') && !/\.(?:local|localhost)$/.test(host) && !/^[\d.]+$/.test(host);
    } catch { return false; }
  }
  function validate(cmd, installation, now = Date.now()) {
    if (cmd?.type==='execute') {
      if (cmd.agentic!==true || cmd.judgment!==true) return false;
      if (!cmd || !isID(cmd.id) || !installation || cmd.installation!==installation ||
          !route(cmd) || !Number.isSafeInteger(cmd.deadline) || cmd.deadline<=now ||
          !Number.isSafeInteger(cmd.approved) || cmd.approved<=0 || cmd.approved>now+1000 ||
          cmd.approved>=cmd.deadline || !['post','comment','follow'].includes(cmd.kind)) return false;
      if (cmd.kind==='post') return isText(cmd.body,3000) && isText(cmd.altText||'',300);
      return isText(cmd.body||'',3000) && isText(cmd.author||'',240) &&
        isText(cmd.profile||'',2000) && isText(cmd.targetText||'',5000);
    }
    if (cmd?.referral!==undefined && (cmd.kind!=='comment' || !CircleBridge.validReferral(cmd,profile,now) ||
        cmd.referral.profile!==origin+'/'+cmd.referral.name)) return false;
    if (cmd?.source==='engagement' && !CircleBridge.engagementRead(cmd)) return false;
    if (cmd?.retry!==undefined && (cmd.retry!==true || cmd.agentic!==true || cmd.kind!=='comment')) return false;
    if (cmd?.agentic!==undefined && (cmd.agentic!==true || cmd.type!=='execute' || !['post','comment','follow'].includes(cmd.kind))) return false;
    if (cmd?.feed !== undefined) {
      const f=cmd.feed;
      if (cmd.type!=='read' || cmd.source!=='feed' || !f || typeof f.deep!=='boolean' ||
          !CircleBridge.resumeOK(f) || !['home','following','forYou'].includes(f.lane) || !Array.isArray(f.known) || f.known.length>4000 ||
          !f.known.every(raw=>typeof raw==='string' && raw.length<=128 && status(raw)===raw)) return false;
    }
    if(cmd?.publish !== undefined && !globalThis.CircleFiles.check(cmd,true,now)) return false;
    if (!cmd || (cmd.thread !== undefined && (cmd.type !== "execute" || cmd.kind !== "comment")) || !isID(cmd.id) || !installation || cmd.installation !== installation ||
        !route(cmd) || !Number.isSafeInteger(cmd.deadline) || cmd.deadline <= now) return false;
    if (cmd.type === 'read') {
      return !cmd.kind && Number.isSafeInteger(cmd.limit) && cmd.limit > 0 && cmd.limit <= 500 &&
        Number.isSafeInteger(cmd.since) && cmd.since >= 0 && cmd.since <= now;
    }
    if (!Number.isSafeInteger(cmd.approved) || cmd.approved <= 0 || cmd.approved > now+1000 ||
        cmd.approved >= cmd.deadline || cmd.mentionURL || cmd.mentionName || cmd.mentions?.length) return false;
    if (cmd.kind === 'post') {
      return cmd.audience === 'default' && plain(cmd.body) && isText(cmd.altText, 300) &&
        typeof cmd.imageSHA256 === 'string' && /^[a-f0-9]{64}$/.test(cmd.imageSHA256);
    }
    if (cmd.kind==='follow') return cmd.agentic===true && cmd.judgment===true && cmd.body==='Follow' &&
      isText(cmd.author,240) && cmd.author===cmd.author.trim() && !cmd.targetText &&
      !cmd.publish && !cmd.imageSHA256 && !cmd.altText && !cmd.commentURL;
    if (cmd.imageSHA256 || cmd.altText || !isText(cmd.author,240) || !isText(cmd.targetText,5000)) return false;
    if (cmd.thread !== undefined) return cmd.kind==="comment" && cmd.thread === true && cmd.profile === cmd.account && cmd.author === cmd.account && plain(cmd.body);
    if (cmd.profile === cmd.account && cmd.author === cmd.account) return link(cmd.body);
    // Keep the entire approved handle in the character budget. Only the
    // validated @ is exempt from the ordinary plain-text rule.
    return cmd.profile !== cmd.account && cmd.author !== cmd.account &&
      plain(cmd.referral ? cmd.body.replace('@','A') : cmd.body);
  }
  const kinds = new Set(['post','own','notification','profile','following','follower']);
  const sourceKinds = new Map([
    ['feed',['post','own']], ['notifications',['notification','post','own']],
    ['following',['following']], ['followers',['follower']], ['own',['own']], ['metrics',['own']],
    ['profile',['profile','post']]
  ]);
  function itemOK(item, cmd) {
    if (cmd?.source==='engagement') {
      if (!engagementRoute(cmd.url,cmd) || !CircleBridge.engagementItem(item,cmd) ||
          !item.url || status(item.url)!==item.url) return false;
      const authored=item.url.startsWith(cmd.profile+'/status/');
      return item.kind==='repost' ? !authored : authored && ['post','reply'].includes(item.kind);
    }
    if (!item || !isText(item.id,500) || !isText(item.author,240) || !isText(item.text,5000) ||
        !kinds.has(item.kind) || !item.profile || profile(item.profile) !== item.profile ||
        typeof item.public !== 'boolean' || typeof item.url !== 'string' ||
        !(item.date === '' || (typeof item.date === 'string' &&
          /^\d{4}-\d{2}-\d{2}T.*(?:Z|[+-]\d{2}:\d{2})$/.test(item.date) && Number.isFinite(Date.parse(item.date))))) return false;
    if (['profile','following','follower'].includes(item.kind)) {
      if (item.url !== item.profile || item.public) return false;
    } else if ((!item.public && item.kind !== 'own') || !item.url.startsWith(item.profile + '/status/') ||
        status(item.url) !== item.url) return false;
    if (cmd && (!sourceKinds.get(cmd.source)?.includes(item.kind) ||
        (item.kind === 'own') !== (item.profile === cmd.account) ||
        (cmd.source==='metrics' && (!route(cmd) || item.url!==cmd.url || item.id!==item.url || !item.date || !item.public || item.impressions==null)) ||
        (cmd.source === 'profile' && item.profile !== cmd.url))) return false;
    return ['impressions','reactions','comments'].every(k => !(k in item) ||
      (item.kind === 'own' && Number.isSafeInteger(item[k]) && item[k] >= 0));
  }
  globalThis.CircleX = Object.freeze({origin,url,profile,status,route,validate,itemOK,weight,isID,clip,engagementRoute,
    referralMatches:CircleBridge.referralMatches});
})();

// The worker checks the manifest. The isolated content script also hashes
// the exact bytes before creating any File or changing a composer.
(() => {
  'use strict';
  const sha = v => typeof v === 'string' && /^[a-f0-9]{64}$/.test(v);
  const text = (v,n) => typeof v==='string' && v.length>0 && v.trim()===v &&
    Array.from(v).length<=n && !/[\u0000-\u001f\u007f]/u.test(v);
  const noBytes = 'e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855';
  function check(cmd,x,now=Date.now()) {
    const p=cmd.publish;
    if (!Number.isSafeInteger(cmd.deadline) || cmd.deadline<=now || !p || cmd.type!=='execute' || cmd.kind!=='post' || !Number.isSafeInteger(cmd.approved) ||
        cmd.approved<=0 || cmd.approved>now+1000 || cmd.approved>=cmd.deadline ||
        cmd.mentionURL || cmd.mentionName || !Number.isSafeInteger(p.FormatRev) || p.FormatRev<1 ||
        !sha(cmd.imageSHA256) || typeof cmd.body!=='string') return false;
    const a=p.Assets;
    if (p.Kind==='poll') {
      return (a==null || (Array.isArray(a)&&a.length===0)) && cmd.imageSHA256===noBytes &&
        text(p.Question,140) && (!x||cmd.body.includes(p.Question)) && Array.isArray(p.Options) &&
        p.Options.length>=2 && p.Options.length<=4 && p.Options.every(v=>text(v,25)) &&
        new Set(p.Options.map(v=>v.toLowerCase())).size===p.Options.length;
    }
    if (!Array.isArray(a)||!text(p.Title,140)||p.Question||p.Options?.length) return false;
    if (p.Kind==='gallery' ? !x || a.length<2 || a.length>4 :
        a.length!==1 || !(p.Kind==='video' || (!x && p.Kind==='document'))) return false;
    const ext={gallery:'.png',document:'.pdf',video:'.mp4'}[p.Kind];
    return a.every(v=>v&&typeof v.Name==='string'&&/^[a-z0-9_-]{1,110}\.(png|pdf|mp4)$/i.test(v.Name)
      && v.Name.endsWith(ext) && v.Data===undefined && Number.isSafeInteger(v.Size) && v.Size>=12
      && (p.Kind!=='gallery'||v.Size<=5242880) && sha(v.Hash) && text(v.Alt,300))
      && a.reduce((s,v)=>s+v.Size,0)<=12582912;
  }
  const hash = async bytes => Array.from(new Uint8Array(await crypto.subtle.digest('SHA-256',bytes)),
    x=>x.toString(16).padStart(2,'0')).join('');
  function validBytes(data,kind) {
    if(kind==='gallery') {
      const view=new DataView(data.buffer,data.byteOffset,data.byteLength);
      return data.length>=24 && data.slice(0,8).join(',')==='137,80,78,71,13,10,26,10' &&
        view.getUint32(16)===1024 && view.getUint32(20)===1024;
    }
    const decoder=new TextDecoder();
    if(kind==='document')return decoder.decode(data.slice(0,5))==='%PDF-'&&decoder.decode(data.slice(-64)).trimEnd().endsWith('%%EOF');
    return decoder.decode(data.slice(4,8))==='ftyp' && ['mdat','moov'].every(name=>{
      let at=0;
      while((at=data.indexOf(109,at))>=0) {
        if(data[at+1]===name.charCodeAt(1)&&data[at+2]===name.charCodeAt(2)&&data[at+3]===name.charCodeAt(3))return true;
        at++;
      }
      return false;
    });
  }
  async function decode(cmd,media) {
    const x=cmd.account?.startsWith('https://x.com/');
    const stop=()=>{throw Error('Media did not match the approved package. Nothing was submitted.')};
    if(!check(cmd,x,Date.now()) || cmd.deadline<=Date.now())stop();
    if(cmd.publish.Kind==='poll'){
      if(media!=null&&(!Array.isArray(media)||media.length))stop();
      return [];
    }
    if(!Array.isArray(media)||!media.length||media.length>64)stop();
    const assets=cmd.publish.Assets, bytes=new Uint8Array(assets.reduce((n,a)=>n+a.Size,0));
    let offset=0;
    for(const chunk of media) {
      if(typeof chunk!=='string'||chunk.length>524288)stop();
      const block=atob(chunk);
      if(!block.length||offset+block.length>bytes.length)stop();
      for(let i=0;i<block.length;i++)bytes[offset++]=block.charCodeAt(i);
    }
    if(offset!==bytes.length||await hash(bytes)!==cmd.imageSHA256)stop();
    offset=0;
    const result=[];
    for(const v of assets) {
      const data=bytes.subarray(offset,offset+v.Size);
      if(await hash(data)!==v.Hash || !validBytes(data,cmd.publish.Kind))stop();
      const type={gallery:'image/png',video:'video/mp4',document:'application/pdf'}[cmd.publish.Kind];
      result.push(new File([data],v.Name,{type}));
      offset+=v.Size;
    }
    return result;
  }
  globalThis.CircleFiles=Object.freeze({check,decode});
})();
