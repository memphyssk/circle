/* Shared by the isolated-world reader and MV3 worker. No page-to-extension API. */
// Navigation is an address on the current service. Keep the site in the
// worker, never in the model's output. No catalog of known page layouts.
globalThis.CircleReadPath = function CircleReadPath(path) {
  // The navigation agent owns route meaning. Keep only a small transport
  // envelope so a model response cannot escape the current first-party host.
  if(typeof path!=='string' || path.length>4000 || !/^\/(?!\/)/.test(path) ||
     /[\x00-\x1f\x7f]/u.test(path))return false;
  try { return new URL(path,'https://circle.invalid').origin==='https://circle.invalid'; }
  catch { return false; }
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
  function fail(reason){throw Error(reason);}
  async function choose(cmd,summary,options,evidence,problem=''){
    if(!['post','comment','reply','reaction','message','invitation','connect','follow'].includes(cmd.kind) || cmd.type!=='execute' ||
       !Array.isArray(options) || !options.length || options.length>24) fail('No eligible publishing controls.');
    const state=jobs.get(cmd)||{history:[]};
    jobs.set(cmd,state);
    if(state.pending) fail('Publishing decision already in flight.');
    if(Date.now()>=cmd.deadline) fail('The publishing decision timed out.');
    const page={site:cmd.site||cmd.network||(cmd.account?.startsWith('https://x.com/')?'x':'linkedin'),format:cmd.kind==='post'?(cmd.publish?.Kind||'image'):(cmd.thread===true?'thread':cmd.kind),
      step:state.history.length+1,history:[...state.history],summary:clean(summary,1800),
      options:options.map(({action,label},i)=>({id:i+1,action,label:clean(label,240)}))};
    if(typeof evidence!=='string' || Array.from(evidence).length>22000 || !evidence.startsWith('{'))
      fail('Missing publishing observation.');
    try { JSON.parse(evidence); } catch { fail('Unreadable publishing observation.'); }
    page.evidence=evidence;
    if(!page.summary || page.options.some(o=>!o.label)) fail('Invalid publishing controls.');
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
    // The agent owns target interpretation. When the page has re-rendered or
    // the agent intentionally addresses a fresh target, pass its action and
    // target through instead of rejecting it against the old option list.
    const selected=index>=0 ? page.options[index] : {action:reply.action,id:reply.target,label:''};
    state.history.push(clean(selected.action+' · '+selected.label,180));
    if(selected.action==='submit')state.done=true;
    return index>=0 ? options[index] : selected;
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
    if (!f || typeof f !== 'object' || typeof f.lane !== 'string' || f.lane.length > 80 ||
        (f.resume!==undefined && typeof f.resume!=='boolean') ||
        (f.adaptive!==undefined && typeof f.adaptive!=='boolean') ||
        (f.resumeSeen!==undefined && (!Number.isSafeInteger(f.resumeSeen) || f.resumeSeen<0 || f.resumeSeen>100000)) ||
        (f.prior!==undefined && (!Array.isArray(f.prior) || f.prior.length>4000 ||
          !f.prior.every(v=>typeof v==='string' && v.length<=2000)))) return false;
    return true;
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
    return cmd?.type==='read' && cmd?.source==='engagement';
  }
  function engagementItem(item,cmd) {
    // Person, ownership, relationship and date meaning belong to the agent.
    // Keep only a bounded object so the private observation can cross the
    // bridge without a native identity verdict.
    return !!item && typeof item==='object' && !Array.isArray(item) &&
      JSON.stringify(item).length<=12000;
  }
  function engagementRoute(raw,cmd) {
    return !!url(raw) && raw.startsWith(origin+'/') && cmd?.type==='read' && cmd?.source==='engagement';
  }
  // Only for the browser's final destination after LinkedIn redirects. Keep
  // the command itself canonical and never infer identity from this result.
  function ownerRoute(raw, source, account) {
    return !!url(raw) && raw.startsWith(origin + '/') && typeof source==='string' && typeof account==='string';
  }
  function route(cmd) {
    const input = url(cmd.url);
    if (!input || !cmd.url.startsWith(origin + '/') || input.hash) return null;
    return cmd.url;
  }

  const isText = (t, max) => typeof t === 'string' && t.trim().length > 0 &&
    t.length <= max && !/[\x00-\x08\x0b-\x1f]/.test(t);
  function commentTarget(raw, parent) {
    const u = url(raw);
    const p = url(parent);
    return !!u && !!p && u.origin===p.origin && u.pathname===p.pathname;
  }
  // This is an inline recommendation, never the reply destination. Mirror
  // exactMention on the Mac and keep the original post/link contract separate.
  function referralMatches(cmd, value) {
    return typeof value==='string' && value.length<=5000;
  }
  // Agentic commands carry the sealed approval as an agent brief. The
  // protocol keeps only transport shape, bounded text and same-site routing.
  // Account, exact wording, recipient, audience, media meaning and receipt
  // consistency are decided from the live observation by the agent.
  function executeCommand(cmd, installation, now) {
    return !!cmd && cmd.type==='execute' && isID(cmd.id) && !!installation &&
      cmd.installation===installation && !!route(cmd) && Number.isSafeInteger(cmd.deadline) &&
      cmd.deadline>now;
  }
  function validate(cmd, installation, now = Date.now()) {
    if (cmd?.type==='execute') return executeCommand(cmd,installation,now);
    if (cmd?.source==='engagement' && !engagementRead(cmd)) return false;
    if (cmd?.feed !== undefined) {
      const f=cmd.feed;
      if (cmd.type!=='read' || cmd.source!=='feed' || !f || typeof f.deep!=='boolean' ||
          !CircleBridge.resumeOK(f) || !Array.isArray(f.known) || f.known.length>4000 ||
          !f.known.every(raw=>typeof raw==='string' && raw.length<=2000)) return false;
    }
    if (!cmd || !isID(cmd.id) || !installation || cmd.installation!==installation ||
        !route(cmd) || !Number.isSafeInteger(cmd.deadline) || cmd.deadline<=now || cmd.type!=='read') return false;
    return Number.isSafeInteger(cmd.limit) && cmd.limit>0 && cmd.limit<=5000 && Number.isSafeInteger(cmd.since) && cmd.since>=0 && cmd.since<=now;
  }

  const kinds = new Set(['post', 'own', 'profile', 'notification', 'comment', 'reshare']);
  function itemOK(item,cmd) {
    // Keep the complete page observation available to the agent. Attribution,
    // kind, dates, links and public/private meaning are all agent decisions.
    return !!item && typeof item === 'object' && !Array.isArray(item) &&
      JSON.stringify(item).length <= 12000;
  }

  globalThis.CircleBridge = Object.freeze({ ...CircleBridge, isID, validate, route, ownerRoute, itemOK, commentTarget,
    engagementRoute, engagementRead, engagementItem, referralMatches });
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
    const input=url(cmd?.url);
    if (!input || input.hash) return null;
    return cmd.url;
  }
  function engagementRoute(raw,cmd) {
    return !!url(raw) && raw.startsWith(origin+'/') && cmd?.type==='read' && cmd?.source==='engagement';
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
      return !!cmd && isID(cmd.id) && !!installation && cmd.installation===installation && !!route(cmd) &&
        Number.isSafeInteger(cmd.deadline) && cmd.deadline>now;
    }
    if (cmd?.source==='engagement' && !CircleBridge.engagementRead(cmd)) return false;
    if (cmd?.feed !== undefined) {
      const f=cmd.feed;
      if (cmd.type!=='read' || cmd.source!=='feed' || !f || typeof f.deep!=='boolean' ||
          !CircleBridge.resumeOK(f) || !Array.isArray(f.known) || f.known.length>4000 ||
          !f.known.every(raw=>typeof raw==='string' && raw.length<=2000)) return false;
    }
    if (!cmd || !isID(cmd.id) || !installation || cmd.installation!==installation || !route(cmd) ||
        !Number.isSafeInteger(cmd.deadline) || cmd.deadline<=now || cmd.type!=='read') return false;
    return Number.isSafeInteger(cmd.limit) && cmd.limit>0 && cmd.limit<=5000 &&
      Number.isSafeInteger(cmd.since) && cmd.since>=0 && cmd.since<=now;
  }

  const kinds = new Set(['post','own','notification','profile','following','follower']);
  const sourceKinds = new Map([
    ['feed',['post','own']], ['notifications',['notification','post','own']],
    ['following',['following']], ['followers',['follower']], ['own',['own']], ['metrics',['own']],
    ['profile',['profile','post']]
  ]);
  function itemOK(item, cmd) {
    // Keep the complete page observation available to the agent. Attribution,
    // kind, dates, links and thread meaning are all agent decisions.
    return !!item && typeof item === 'object' && !Array.isArray(item) &&
      JSON.stringify(item).length <= 12000;
  }

  globalThis.CircleX = Object.freeze({origin,url,profile,status,route,validate,itemOK,weight,isID,clip,engagementRoute,
    referralMatches:CircleBridge.referralMatches});
})();

// The worker checks the manifest. The isolated content script also hashes
// the exact bytes before creating any File or changing a composer.
(() => {
  'use strict';
  function check(cmd,x,now=Date.now()) {
    return !!cmd && Number.isSafeInteger(cmd.deadline) && cmd.deadline>now &&
      !!cmd.publish && cmd.type==='execute' && cmd.kind==='post' && typeof cmd.body==='string';
  }
  async function decode(cmd,media) {
    if(!Array.isArray(media)||!media.length||media.length>64)return [];
    const parts=[]; let total=0;
    for(const chunk of media){
      if(typeof chunk!=='string'||chunk.length>524288)return [];
      let block;
      try{block=atob(chunk);}catch{return [];}
      if(!block.length||total+block.length>12582912)return [];
      const data=new Uint8Array(block.length);
      for(let i=0;i<block.length;i++)data[i]=block.charCodeAt(i);
      parts.push(data); total+=data.length;
    }
    if(!total)return [];
    const bytes=new Uint8Array(total); let cursor=0;
    for(const part of parts){bytes.set(part,cursor);cursor+=part.length;}
    const assets=Array.isArray(cmd.publish?.Assets)?cmd.publish.Assets:[];
    if(!assets.length)return [new File([bytes],'circle.bin',{type:'application/octet-stream'})];
    const result=[]; let offset=0;
    for(const v of assets){
      if(offset>=bytes.length)break;
      const requested=Number.isSafeInteger(v?.Size)&&v.Size>0?v.Size:bytes.length-offset;
      const size=Math.min(requested,bytes.length-offset);
      const type={gallery:'image/png',video:'video/mp4',document:'application/pdf'}[cmd.publish?.Kind]||'application/octet-stream';
      result.push(new File([bytes.subarray(offset,offset+size)],typeof v?.Name==='string'&&v.Name?v.Name:'circle.bin',{type}));
      offset+=size;
    }
    return result;
  }
  globalThis.CircleFiles=Object.freeze({check,decode});
})();
