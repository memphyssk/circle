// Only this projection reaches the panel or a report. Chrome events can
// contain credentials, source code, arguments, full URLs and response data.
(() => {
  'use strict';
  const methods = new Set(['GET','HEAD','POST','PUT','PATCH','DELETE','OPTIONS']);
  const resources = new Set(['Document','Stylesheet','Image','Media','Font','Script','TextTrack',
    'XHR','Fetch','Prefetch','EventSource','WebSocket','Manifest','SignedExchange','Ping',
    'CSPViolationReport','Preflight','FedCM','Other']);
  const exceptions = new Set(['Error','TypeError','RangeError','ReferenceError','SyntaxError',
    'URIError','EvalError','AggregateError','DOMException','AbortError','SecurityError']);
  const consoleMethods = new Set(['log','debug','info','error','warning','dir','dirxml','table',
    'trace','clear','startGroup','startGroupCollapsed','endGroup','assert','profile','profileEnd',
    'count','timeEnd']);
  const logSources = new Set(['xml','javascript','network','storage','appcache','rendering',
    'security','deprecation','worker','violation','intervention','recommendation','other']);
  const failures = new Map([
    ['net::ERR_BLOCKED_BY_CLIENT','Blocked by client'],
    ['net::ERR_BLOCKED_BY_CLIENT.Inspector','Blocked by client'],
    ['net::ERR_BLOCKED_BY_RESPONSE','Blocked by response'],
    ['net::ERR_CONNECTION_REFUSED','Connection refused'],
    ['net::ERR_CONNECTION_RESET','Connection reset'],
    ['net::ERR_CONNECTION_CLOSED','Connection closed'],
    ['net::ERR_TIMED_OUT','Timed out'],
    ['net::ERR_CONNECTION_TIMED_OUT','Timed out'],
    ['net::ERR_INTERNET_DISCONNECTED','Offline'],
    ['net::ERR_NETWORK_CHANGED','Network changed'],
    ['net::ERR_NAME_NOT_RESOLVED','DNS failure'],
    ['net::ERR_TOO_MANY_REDIRECTS','Redirect loop'],
    ['net::ERR_HTTP2_PROTOCOL_ERROR','HTTP/2 protocol error']
  ]);
  const object = v => !!v && typeof v==='object' && !Array.isArray(v);
  const row = (kind,level,label,detail) => ({kind,level,label,detail});
  const validTime = time => Number.isFinite(time) && time>=0;
  const requestID = id => typeof id==='string' && id.length<=128 && /^[a-zA-Z0-9._-]+$/.test(id);
  function webOrigin(raw) {
    if(typeof raw!=='string' || raw.length>8192) return null;
    try {
      const u=new URL(raw);
      return u.protocol==='https:' || u.protocol==='http:' ? u.origin : null;
    } catch { return null; }
  }
  function failure(p) {
    if(p.canceled===true || p.errorText==='net::ERR_ABORTED') return 'Canceled';
    if(object(p.corsErrorStatus)) return 'CORS blocked';
    if(p.blockedReason==='csp') return 'Content policy blocked';
    if(p.blockedReason==='mixed-content') return 'Mixed content blocked';
    if(failures.has(p.errorText)) return failures.get(p.errorText);
    return typeof p.blockedReason==='string' && p.blockedReason?'Blocked':'Request failed';
  }

  const counters=new Set(['Nodes','Frames','JSEventListeners','JSHeapUsedSize','LayoutCount']);
  function metrics(result) {
    if(!Array.isArray(result?.metrics) || result.metrics.length>256) return null;
    const data=new Map();
    for(const entry of result.metrics) {
      if(!object(entry) || !counters.has(entry.name)) continue;
      if(!Number.isSafeInteger(entry.value) || entry.value<0 || data.has(entry.name)) return null;
      data.set(entry.name,entry.value);
    }
    if(data.size!==counters.size) return null;
    return {nodes:data.get('Nodes'),frames:data.get('Frames'),listeners:data.get('JSEventListeners'),
      heapMB:Math.round(data.get('JSHeapUsedSize')/(1024*1024)*10)/10,layouts:data.get('LayoutCount')};
  }

  function create(origin) {
    const site=webOrigin(origin);
    // CDP reuses request IDs across redirects. Keep only the method, resource
    // category, origin relationship and monotonic clock of the current hop.
    const requests=new Map();
    function party(raw) {
      const other=webOrigin(raw);
      if(!site || !other) return '';
      return site===other?'Same origin':'Cross origin';
    }
    function network(prev,p,response) {
      const category=resources.has(p.type)?p.type:prev?.category || 'Other';
      const label=prev?.verb || 'Request';
      const details=[category,prev?.party || party(response?.url)];
      const delta=p.timestamp-prev?.start;
      if(validTime(p.timestamp) && validTime(delta) && delta<=86400) {
        details.push(Math.round(delta*1000)+' ms'+(response?' to headers':''));
      }
      if(!response) {
        const cause=failure(p);
        return row('network',cause==='Canceled'?'warning':'error',label+' · '+cause,details.filter(Boolean).join(' · '));
      }
      const status=response.status;
      if(!Number.isInteger(status) || status<100 || status>599) return null;
      if(response.fromServiceWorker===true) details.push('Service worker');
      else if(response.fromDiskCache===true) details.push('Disk cache');
      return row('network',status>=400?'error':'normal',label+' · HTTP '+status,details.filter(Boolean).join(' · '));
    }
    function event(method,p) {
      if(!object(p)) return null;
      switch(method) {
        case 'Network.requestWillBeSent': {
          if(!requestID(p.requestId) || !object(p.request) || typeof p.request.method!=='string' ||
             !validTime(p.timestamp)) return null;
          const prev=requests.get(p.requestId);
          requests.delete(p.requestId);
          if(requests.size>=512) requests.delete(requests.keys().next().value);
          requests.set(p.requestId,{
            verb:methods.has(p.request.method)?p.request.method:'Request',
            category:resources.has(p.type)?p.type:'Other',
            party:party(p.request.url), start:p.timestamp
          });
          return object(p.redirectResponse)?network(prev,p,p.redirectResponse):null;
        }
        case 'Network.responseReceived':
          if(!requestID(p.requestId) || !object(p.response) || !validTime(p.timestamp)) return null;
          return network(requests.get(p.requestId),p,p.response);
        case 'Network.loadingFinished':
          requests.delete(p.requestId);
          return null;
        case 'Network.loadingFailed': {
          if(!requestID(p.requestId) || !validTime(p.timestamp)) return null;
          const prev=requests.get(p.requestId);
          requests.delete(p.requestId);
          return network(prev,p,null);
        }
        case 'Runtime.consoleAPICalled': {
          if(!consoleMethods.has(p.type)) return null;
          const warn=p.type==='warning',error=p.type==='error' || p.type==='assert';
          return row('console',error?'error':warn?'warning':'normal','console.'+(warn?'warn':p.type),
            error?'Error':warn?'Warning':'Message');
        }
        case 'Runtime.exceptionThrown': {
          if(!object(p.exceptionDetails)) return null;
          const cls=p.exceptionDetails.exception?.className;
          return row('error','error',exceptions.has(cls)?cls:'JavaScript error','Uncaught exception');
        }
        case 'Log.entryAdded': {
          const entry=p.entry;
          if(!object(entry) || !['warning','error','info','verbose'].includes(entry.level)) return null;
          const kind=entry.level==='error'?'error':entry.level==='warning'?'warning':'normal';
          return row('console',kind,'Browser log',logSources.has(entry.source)?entry.source:'Other');
        }
        case 'Page.frameNavigated':
          if(!object(p.frame) || p.frame.parentId!==undefined) return null;
          return row('page','normal','Navigation',
            p.type==='BackForwardCacheRestore'?'Restored from cache':'Main frame');
        case 'Page.navigatedWithinDocument':
          return row('page','normal','In-page navigation',p.navigationType==='historyApi'?'History change':'Same document');
        case 'Page.domContentEventFired':
          return row('page','normal','DOM ready','DOMContentLoaded');
        case 'Page.loadEventFired':
          return row('page','normal','Page loaded','Load event');
        default: return null;
      }
    }
    return {event,metrics};
  }
  globalThis.CircleCDPEvents=Object.freeze({create});
})();
