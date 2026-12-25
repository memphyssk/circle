/* Runs in LinkedIn's isolated top frame, after the Mac has approved a specific
   profile, operation and text. Model observations exclude other people's messages. */
(() => {
  'use strict';
  const CHAT = '.msg-overlay-conversation-bubble, .msg-convo-wrapper, [data-view-name="messaging-conversation"]';
  const DIALOG = '[role="dialog"], dialog[open]';
  const MENU = '[role="menu"], .artdeco-dropdown__content, [data-view-name="profile-overflow-menu"]';
  const OUTSIDE = 'aside, article, [role=article], [role=dialog], [data-view-name*="recommendation"], .pv-profile-card--people-also-viewed';
  const HEADER = '.msg-overlay-bubble-header, .msg-thread__header, .msg-conversation-card, [data-view-name="conversation-header"]';
  const EVENT = '.msg-s-message-list__event, .msg-s-event-listitem, [data-event-urn], [data-message-id]';
  const BODY = '.msg-s-event-listitem__body, .msg-event__content, [data-view-name="message-body"]';
  const COMPOSER = 'form.msg-form, .msg-form, [data-view-name="message-composer"]';
  const INPUT = '.msg-form__contenteditable[contenteditable="true"], [role="textbox"][contenteditable="true"], textarea';
  const RISK = '[aria-busy="true"], [role="progressbar"], [role="alert"], .artdeco-inline-feedback--error';
  const GROUP = '.msg-thread__group, .msg-overlay-bubble-header__group, .msg-compose__recipient, [data-is-group="true"], [aria-label*="group conversation" i], [aria-label*="group chat" i], [aria-label*="participants" i], .msg-form__subject, .msg-inmail-compose';
  const UNREAD = '.msg-s-message-list__unread-count-notice, .msg-s-message-list__unread-marker, [data-unread="true"], [aria-label*="unread message" i]';

  // More can reveal a menu inside the top card or mount it in a portal.
  // An unrelated open dropdown is never a source of connection controls.
  function memberMenu(h,card,trigger,openedMenu) {
    if(!trigger || openedMenu && (openedMenu.card!==card || openedMenu.trigger!==trigger))return null;
    const ids=(trigger.getAttribute('aria-controls')||trigger.getAttribute('aria-owns')||'').split(/\s+/).filter(Boolean);
    const menus=ids.length ? ids.map(id=>document.getElementById(id)).filter(h.displayed) :
      h.shown(document,MENU).filter(el=>h.displayed(el)&&!el.parentElement.closest(MENU));
    return h.single(menus.filter(menu=>{
      if(menu.contains(trigger) || menu.closest(OUTSIDE+', [hidden], [inert], [aria-hidden=true]') ||
        trigger.getAttribute('aria-expanded')==='false')return false;
      const owner=menu.getAttribute('aria-labelledby');
      if(owner && !owner.split(/\s+/).includes(trigger.id))return false;
      return ids.length || owner || openedMenu && !openedMenu.seen.has(menu);
    }));
  }

  // A read-only view of the profile and, when present, its exact private
  // conversation. Peer messages are never included in the model evidence.
  function conversationDocs(h) {
    const docs=[document];
    // Current LinkedIn can host messaging inside a visible open
    // shadow tree. Only traverse same-document, rendered roots.
    for(const root of docs) {
      if(docs.length>=20)break;
      for(const host of root.querySelectorAll('*')){
        if(host.shadowRoot && h.displayed(host))docs.push(host.shadowRoot);
        if(docs.length>=20)break;
      }
    }
    return docs;
  }
  function privateView(cmd,h,openedMenu) {
    const { $,all,shown,visible,displayed,single,enabled,text,editorValue,PROFILE_LINK,B }=h;
    const judgment=cmd.agentic===true&&cmd.judgment===true;
    const label=el=>el.getAttribute('aria-label')?.trim()||'';
    const name=cmd.author;
    if(!name || !cmd.profile || location.origin+location.pathname!==cmd.profile)return null;
    const top=h.memberHeader(cmd.profile);
    const card=top?.panel;
    const invite=cmd.kind==='invitation'||cmd.kind==='connect';
    if(!card || card===top.main || (!invite&&!visible(top.heading)))return null;
    const buttons=(root,selector='button,[role="button"]')=>shown(root,selector)
      .filter(el=>(invite?displayed(el):visible(el))&&!el.closest('a, [inert], [aria-hidden=true]'));
    const available=el=>!el.form && !el.matches(':disabled,[aria-disabled=true]');
    const correct=el=>B.profile(el.href)===cmd.profile;
    const actions=buttons(card).filter(el=>{
      if(el.closest(OUTSIDE+', '+MENU+', [role=menuitem]'))return false;
      const group=el.closest('li,[role=listitem],section,[role=region],[data-view-name="profile-card"]');
      return judgment || !group || group===card || !card.contains(group) || !shown(group,PROFILE_LINK).some(a=>!correct(a));
    });
    const named=(el,words)=>!!(text(el)||label(el))&&[text(el),label(el)].filter(Boolean).every(s=>words.includes(s));
    const pick=(root,words)=>single(buttons(root).filter(el=>enabled(el)&&named(el,words)));
    const dialogs=shown(document,DIALOG);
    const more=invite && !dialogs.length && single(actions.filter(el=>available(el)&&
      named(el,['More','More actions','More options','More actions for '+name,'…','...'])));
    const menu=memberMenu(h,card,more,openedMenu);
    if(menu && shown(menu,RISK).length)return null;
    const items=buttons(menu,'button,[role=button],[role=menuitem],.artdeco-dropdown__item')
      .filter(el=>!$(el,'button,[role=button],[role=menuitem]'));
    const controls=[...actions,...items];
    const pendingControls=controls.filter(el=>[text(el),label(el)].some(s=>/^(pending|invitation (sent|pending)|withdraw invitation)\b/i.test(s)));
    const pending=pendingControls.length>0;
    const connected=controls.some(el=>[text(el),label(el)].some(s=>/^(connected|remove connection|accept|ignore|respond to invitation)\b/i.test(s))) ||
      shown(card,'.dist-value,.distance-badge,.pv-top-card--list-bullet .visually-hidden,[aria-label*="degree connection" i]')
        .some(el=>/\b1st\b/i.test(text(el)+' '+label(el)));
    const view={card,menu,pending,connected,own:[],conversationOpen:false,links:[],draft:null};
    const input=(field,root,words)=>{
      if(!field || !enabled(field) || field.readOnly || field.closest('[inert],[aria-hidden=true]'))return;
      view.field=field;
      view.draft=editorValue(field);
      view.links=shown(field,'a[href]').map(el=>el.href).filter(url=>/^https?:\/\//i.test(url));
      if(view.draft.trim() && field.validity?.valid!==false) {
        view.send=pick(root,words);
        if(!view.send && !invite && cmd.kind==='message' && field.isContentEditable &&
           !shown(root,'button[type="submit"],.msg-form__send-button').length) {
          const hint=single(shown(root,'span,div,p,small,label').filter(el=>
            !field.contains(el) && !el.contains(field) && visible(el) &&
            /^press enter to send$/i.test(text(el)) &&
            !Array.from(el.children).some(child=>text(child)===text(el))));
          if(hint){view.enter=true;view.send=field;}
        }
      }
    };
    if(invite){
      const plain=cmd.kind==='connect';
      if(!dialogs.length){
        const proof=['Pending','Pending invitation','Invitation pending','Invitation sent','Withdraw invitation','Withdraw invitation sent to '+name,
          'Withdraw invitation to '+name,'Invitation sent to '+name,'Pending invitation to '+name];
        if(!connected && pendingControls.some(el=>named(el,proof)))view.own.push({url:cmd.url,receipt:'',text:'Invitation pending',
          detail:plain?'The selected member’s profile shows a pending invitation.':
            'The approved member profile shows a pending invitation. The note is no longer visible.'});
        if(pending || connected || openedMenu && !menu)return view;
        const names=['Invite '+name+' to connect','Connect with '+name];
        const bound=!menu || card.contains(menu) || more.hasAttribute('aria-controls') ||
          more.hasAttribute('aria-owns') || menu.hasAttribute('aria-labelledby');
        const button=single((menu?items:actions).filter(el=>available(el)&&
          named(el,['Connect',...names]) && (bound || names.includes(label(el)))));
        if(button){
          const dialog=button.getAttribute('aria-haspopup')==='dialog' ||
            document.getElementById(button.getAttribute('aria-controls')||'')?.matches(DIALOG);
          if(!visible(button) && (plain || dialog && names.includes(label(button))))view.reveal=button;
          else if(dialog && (plain || names.includes(label(button))))view.open=button;
          // A plain Connect can send instantly. Never offer it as navigation
          // or use it for an invitation that must include a note.
          else if(plain && !dialog){view.connect=button;view.draft='Connect';}
        }
        if(!menu && more && more.getAttribute('aria-expanded')!=='true'){
          if(visible(more))view.more=more;
          else view.reveal??=more;
        }
        return view;
      }
      const root=single(dialogs);
      if(!root || !judgment && (pending || connected) || shown(root,RISK).length)return null;
      const links=shown(root,PROFILE_LINK);
      const context=shown(root,'h1,h2,h3,strong,p,.artdeco-modal__header,.artdeco-modal__content')
        .filter(el=>!el.closest('textarea,[contenteditable]')&&!$(el,'textarea,[contenteditable]')).map(text);
      if(!judgment && (!links.some(el=>text(el)===name) && !context.some(s=>s===name || s.endsWith('invitation to '+name) ||
          s.endsWith('invitation to '+name+'.') || s.includes('invitation to '+name+' by adding a note'))))return null;
      if(!judgment && !context.some(s=>/\binvit(?:e|ation)\b/i.test(s))&&!/invitation/i.test(label(root)))return null;
      view.dialog=root;
      view.observedName=top.title||'';
      view.observedContext=context.slice(0,12);
      if(plain){
        if(shown(root,'textarea, [contenteditable=true], [role=textbox], input:not([type=hidden])').length)return view;
        const words=['Send without a note','Send without note','Send invitation without a note','Send invitation without note'];
        const send=single(buttons(root).filter(el=>!el.matches(':disabled,[aria-disabled=true]')&&named(el,words)));
        if(send && visible(send)){view.send=send;view.draft='Connect';}
        else if(send)view.reveal=send;
        return view;
      }
      const fields=shown(root,'textarea');
      if(!fields.length){
        const add=pick(root,['Add a note','Personalize invite']);
        if(add&&(!add.form||add.type==='button'))view.add=add;
      }else{
        const field=single(fields);
        if(!field?.matches('textarea[name="message"], textarea#custom-message, textarea[aria-label*="note" i]'))return null;
        input(field,root,['Send','Send invitation','Send with note','Send invitation with note']);
      }
      return view;
    }
    if(cmd.kind!=='message')return null;
    const chats=conversationDocs(h).flatMap(d=>shown(d,CHAT)).filter(el=>!el.parentElement?.closest(CHAT));
    const drafts=chats.filter(chat=>shown(chat,'.msg-connections-typeahead__added-recipients').length);
    if(drafts.length) {
      // LinkedIn's New message window can coexist with unrelated existing
      // threads. Require one removable chip AND a profile preview naming
      // the approved member, rechecked before entry and after the permit.
      const chat=single(drafts);
      if(!chat || chat.matches(RISK) || shown(chat,RISK+','+UNREAD+','+EVENT).length)return null;
      const chip=single(shown(chat,'button[aria-label^="Remove "]'));
      const combo=single(shown(chat,'[role="combobox"]'));
      const members=shown(chat,PROFILE_LINK);
      if(!chip || !chip.closest('.msg-connections-typeahead__added-recipients') || !visible(chip) ||
        !combo || (combo.value || '').trim() ||
        (!judgment && (label(chip)!=='Remove '+name || members.length<1 || members.some(el=>!correct(el)) ||
        !members.some(el=>text(el)===name && visible(el)) ||
        shown(chat,'[role="option"][aria-selected="true"], [aria-expanded="true"][role="combobox"]').length)))return null;
      view.chat=chat;view.conversationOpen=true;view.activity=[];
      view.observedName=top.title||'';
      view.observedMembers=members.map(el=>({name:text(el),profile:B.profile(el.href)||''})).slice(0,8);
      view.group=shown(chat,GROUP).length>0;
      const form=single(shown(chat,COMPOSER));
      const field=single(shown(form,INPUT));
      if(!form || !field || !visible(field) ||
        shown(form,'.msg-form__attachment,.msg-form__attachment-preview,.msg-form__preview,[data-mention-id],[data-attachment-id],[contenteditable] img,[contenteditable] [contenteditable=false]').length ||
        all(form,'input[type=file]').some(el=>el.files?.length))return view;
      input(field,form,['Send','Send message','Send message to '+name]);
      return view;
    }
    const matching=judgment ? chats : chats.filter(chat=>shown(chat,HEADER).some(header=>shown(header,PROFILE_LINK).some(correct)));
    if(!matching.length){
      if(dialogs.length)return null;
      // A current top card uses a compose link. A second link under
      // Highlights can look identical. Never derive send authority from
      // either link: the open thread must still prove the recipient.
      const overlays=shown(card,'a[href]').filter(el=>{
        if(!enabled(el) || el.closest(OUTSIDE+', [inert], [aria-hidden=true]') ||
          !named(el,['Message','Message '+name,'Send a message to '+name]) ||
          text(el)!=='Message' || el.hasAttribute('download') ||
          el.target && el.target!=='_self')return false;
        const u=B.url(el.href);
        if(!u || u.origin!==B.origin || u.pathname!=='/messaging/compose/' || u.hash)return false;
        const one=k=>u.searchParams.getAll(k).length===1?u.searchParams.get(k):'';
        const id=one('recipient');
        return /^[a-zA-Z0-9_-]{12,128}$/.test(id) && one('profileUrn')==='urn:li:fsd_profile:'+id &&
          one('screenContext')==='NON_SELF_PROFILE_VIEW' && one('upsellSlot')==='PROFILE_MESSAGE_ACTION' &&
          one('interop')==='msgOverlay';
      });
      view.open=single([...actions.filter(el=>enabled(el)&&!el.form&&
        ['Message '+name,'Send a message to '+name].includes(label(el)) && (!text(el)||text(el)==='Message')),...overlays]);
      return view;
    }
    const chat=single(matching);
    const stop=GROUP+','+RISK+','+UNREAD+',.msg-compose__recipients,.msg-form__recipients,[data-participant-id]';
    if(!chat || chat.matches(RISK) || dialogs.some(el=>!el.contains(chat)))return null;
    const header=single(shown(chat,HEADER));
    if(!header||!visible(header))return null;
    const members=shown(header,PROFILE_LINK);
    const title=$(header,'.msg-overlay-bubble-header__title,.msg-thread__title,h2,h3');
    if(!judgment && (members.some(el=>!correct(el)) || !members.some(el=>text(el)===name) || title&&text(title)!==name ||
       /\b(?:group chat|group conversation|inmail|participants|members|and \d+ others?)\b/i.test(text(header))))return null;
    const listSelector='.msg-s-message-list,[role="log"],[data-view-name="message-list"]';
    const list=single(shown(chat,listSelector).filter(el=>!el.parentElement.closest(listSelector)));
    if(!list)return null;
    view.chat=chat;
    view.conversationOpen=true;
    view.observedName=title&&text(title)||'';
    view.observedMembers=members.map(el=>({name:text(el),profile:B.profile(el.href)||''})).slice(0,8);
    view.group=shown(chat,GROUP).length>0 || /\b(?:group chat|group conversation|inmail|participants|members|and \d+ others?)\b/i.test(text(header));
    const rows=shown(list,EVENT).filter(el=>!el.parentElement.closest(EVENT));
    if(!rows.length&&text(list))return null;
    // Keep only structural state of incoming messages on this machine.
    view.activity=[];
    for (const row of rows.slice().reverse()){
      const marker=row.matches('[data-event-urn],[data-message-id]')?row:$(row,'[data-event-urn],[data-message-id]');
      const id=marker?.dataset.eventUrn||marker?.dataset.messageId||'';
      const when=$(row,'time[datetime]')?.dateTime||'';
      view.activity.push([id,when]);
      const by=shown(row,'a.msg-s-message-group__profile-link,a.msg-s-event-listitem__profile-link,'+
        '[data-view-name="message-sender"] a[href*="/in/"],a[data-view-name="message-sender"]')
        .filter(a=>!a.closest(BODY+', [aria-hidden=true], [inert]'));
      if(!by.length || !id || !Number.isFinite(Date.parse(when)) ||
        !judgment && (row.matches('[data-status="failed"],[data-status="pending"]') ||
        shown(row,'.msg-s-event-listitem__error,[aria-label*="retry" i]').length))continue;
      const sent=/^(sent|delivered|read)$/i.test(row.dataset.status||'')||
        shown(row,'[aria-label],.msg-s-event-listitem__status,.visually-hidden').some(el=>
          !el.closest(BODY)&&/^(sent|delivered|read)$/i.test(label(el)||text(el)));
      const body=single(shown(row,BODY));
      if(!body || !text(body) || !judgment && !sent || view.own.length>=8)continue;
      const links=shown(body,'a[href]').map(a=>a.href).filter(url=>/^https?:\/\//i.test(url));
      view.own.push({url:cmd.url,receipt:'',text:B.clip(text(body),3200),
        detail:B.clip((judgment?'Visible LinkedIn message candidate':'Own sent LinkedIn message')+' · ID '+id+' · '+when+' · '+
          (by.map(a=>B.profile(a.href)||text(a)).join(', ')||'Unknown sender')+' '+links.join(' '),900)});
    }
    const form=single(shown(chat,COMPOSER));
    const field=single(shown(form,INPUT));
    if(!form || shown(form,'.msg-form__attachment,.msg-form__attachment-preview,.msg-form__preview,[data-mention-id],[data-attachment-id],[contenteditable] img,[contenteditable] [contenteditable=false]').length ||
        all(form,'input[type=file]').some(el=>el.files?.length))return view;
    input(field,form,['Send','Send message','Send message to '+name]);
    return view;
  }
  // LinkedIn's current overlay replaces vanity URLs with member IDs after
  // sending. Bind the ID back to the approved member's Message link, then
  // require a two-person title, signed-in owner, sent event and exact body.
  // Never send peer messages, labels or the surrounding conversation.
  function overlayReceipt(cmd,h) {
    const {shown,visible,single,text,B,PROFILE_LINK}=h;
    if(cmd.kind!=='message'||cmd.url!==cmd.profile||location.origin+location.pathname!==cmd.profile)return [];
    const top=h.memberHeader(cmd.profile);
    if(!top?.panel || top.panel===top.main || top.title!==cmd.author)return [];
    const primary=single(shown(top.panel,'a[href]').filter(a=>{
      const u=B.url(a.href),q=u?.searchParams;
      return u?.origin===B.origin && u.pathname==='/messaging/compose/' && !a.closest(OUTSIDE) &&
        text(a)==='Message' && q.get('interop')==='msgOverlay' &&
        q.get('screenContext')==='NON_SELF_PROFILE_VIEW' && q.get('upsellSlot')==='PROFILE_MESSAGE_ACTION' &&
        q.getAll('recipient').length===1 && q.getAll('profileUrn').length===1 &&
        q.get('profileUrn')==='urn:li:fsd_profile:'+q.get('recipient');
    }));
    if(!primary)return [];
    const id=B.url(primary.href).searchParams.get('recipient');
    if(!/^[A-Za-z0-9_-]{12,128}$/.test(id))return [];
    const member=a=>B.url(a.href)?.origin===B.origin && B.url(a.href).pathname.replace(/\/$/,'')==='/in/'+id;
    const docs=conversationDocs(h);
    const chats=docs.flatMap(d=>shown(d,CHAT)).filter(el=>!el.parentElement?.closest(CHAT));
    const chat=single(chats.filter(c=>{
      const a=single(shown(c,'h2 a[href*="/in/"]'));
      return a && member(a) && text(a)===cmd.author && visible(a);
    }));
    if(!chat)return [];
    const excluded=[GROUP,RISK,UNREAD,'[role=combobox]','[data-participant-id]'];
    if(chat.matches(GROUP+','+RISK)||shown(chat,excluded.join(',')).length)return [];
    const prefix='Close your conversation with ';
    const labels=shown(chat,'button,[role=button]').flatMap(b=>[b.getAttribute('aria-label'),b.textContent,b.title])
      .filter(Boolean).map(s=>s.trim().replace(/\s+/g,' '));
    const title=single([...new Set(labels.filter(s=>s.startsWith(prefix)))])?.slice(prefix.length)||'';
    const peer=cmd.author;
    const owner=title.startsWith(peer+' and ')?title.slice(peer.length+5):
        title.endsWith(' and '+peer)?title.slice(0,-peer.length-5):'';
    if(!(owner && owner!==peer && !/ and |,|\bothers?\b/i.test(owner)))return [];
    const signed=h.actorNames(cmd.account);
    if(!signed.includes(owner))return [];
    const list=single(shown(chat,'.msg-s-message-list'));
    if(!list)return [];
    const peers=shown(chat,PROFILE_LINK).filter(a=>!a.closest(BODY)&&!member(a));
    const senders=peers.filter(a=>a.matches('a.msg-s-message-group__profile-link') || a.closest('.msg-s-message-group__name') || text(a)===owner);
    const alias=single([...new Set(senders.map(a=>B.profile(a.href)).filter(Boolean))]);
    if(!(alias && senders.length>0 && peers.every(a=>B.profile(a.href)===alias)))return [];
    const output=[];
    for(const row of shown(list,'[data-event-urn]')){
      const body=single(shown(row,BODY));
      if(!body || text(body)!==cmd.body || !visible(body))continue;
      const event=row.dataset.eventUrn;
      if(!(event && event.length<=512 && !/\s/.test(event)) ||
        row.matches('[data-status="failed"],[data-status="pending"]') ||
        shown(row,'.msg-s-event-listitem__error,[aria-label*="retry" i]').length)continue;
      const group=row.closest('.msg-s-message-list__event') || row;
      const owned=senders.filter(a=>group.contains(a)&&B.profile(a.href)===alias);
      const stamp=shown(group,'time').map(text).find(s=>/\d:\d\d/.test(s));
      const authorSent=Array.from(group.querySelectorAll('span,.visually-hidden')).some(el=>
        !el.closest(BODY) && (el.textContent||'').trim().replace(/\s+/g,' ').startsWith(owner+' sent the following message'));
      if(!owned.length||!stamp||!authorSent)continue;
      output.push({url:cmd.profile,receipt:'',text:text(body),detail:B.clip('Own sent LinkedIn message · ID '+event+' · '+stamp+' · Direct recipient '+cmd.profile,900)});
    }
    return output.length===1?output:[];
  }
  function evidence(cmd,h) {
    const result={candidates:privateView(cmd,h)?.own||[],links:[]};
    if(cmd.kind==='message' && !result.candidates.length && !(cmd.agentic===true&&cmd.judgment===true)) {
      result.candidates=overlayReceipt(cmd,h);
    }
    return result;
  }
  async function guided(cmd,h) {
    const {ensure,fail,delay,fill,click,submit}=h;
    const plain=cmd.kind==='connect',invite=cmd.kind==='invitation'||plain;
    const planner=globalThis.CirclePublisher;
    let enteredByCircle=false,opened=false,added=false,openedMenu=null,attempted=false;
    const observe=()=>{
      ensure();
      const v=privateView(cmd,h,openedMenu);
      if(!v || opened && !invite && !v.conversationOpen || opened && invite && !v.dialog)
        fail('The private conversation or approved recipient changed.');
      const {draft,own,links,pending,connected,conversationOpen}=v;
      const data={draft,own,links,enteredByCircle,pending,connected,conversationOpen,
        observedName:v.observedName||'',observedMembers:v.observedMembers||[],group:v.group===true};
      if(v.field)Object.assign(data,h.editorReadings(v.field));
      if(invite){
        data.expectedProfile=cmd.profile;
        data.expectedName=cmd.author;
        data.controls=[v.open,v.connect,v.more,v.add,v.send].filter(Boolean)
          .map(el=>h.B.clip(el.getAttribute('aria-label')||h.text(el),260));
      }
      const direct=attempted && pending && own.length>0 && !v.dialog;
      if(direct){data.draft='Connect';data.direct=true;}
      else if(attempted && !v.dialog)data.draft=null;
      while(JSON.stringify(data).length>20000&&own.length){own.pop();data.truncated=true;}
      const evidence=JSON.stringify(data);
      if(evidence.length>20000)fail('The visible draft is too large to inspect.');
      const options=[];
      const offer=(action,label,node)=>options.push({action,label,node});
      if(!opened && !attempted){
        if(v.open)offer('open',invite?'Open this member’s invitation dialog.':'Open the one-to-one conversation with this member.',v.open);
        if(v.connect)offer('connect','Connect with this member without a note. May send immediately or show a dialog.',v.connect);
        if(v.more)offer('open','Open More actions on this member’s profile to find Connect.',v.more);
      }
      if(v.reveal && (!attempted || v.dialog))
        offer('scroll',v.dialog?'Reveal the invitation confirmation.':'Reveal the profile action for this member.',v.reveal);
      if(!added&&v.add)offer('open','Add a personal note to this invitation.',v.add);
      if(v.field&&draft!==null&&!draft.trim())offer('type','Enter the approved text in the empty field.',v.field);
      if(direct)offer('submit','Finish this direct request and check delivery. No new click.');
      else if(v.send)offer('submit',plain?'Send without a note.':invite?'Send the personal invitation with this note.':v.enter?'Press Enter once to send this one-to-one message.':'Send this one-to-one message.',v.send);
      offer('wait','Wait for rendering, then read the current draft and conversation again.');
      const summary=invite?(plain?'LinkedIn connection without a note. ':'LinkedIn invitation. ')+
        (pending?'Pending invitation shown. ':connected?'Already connected. ':'')+
        (v.dialog?'Invitation dialog open.':attempted?'Connect already clicked.':v.menu?'More actions menu open.':'On approved profile.') : 'LinkedIn private message. '+
        (conversationOpen?'Current conversation observation. The agent must decide recipient and ownership from the visible evidence.':'On the requested profile route. Conversation not open.');
      return {evidence,options,summary,v,direct,signature:JSON.stringify(v.activity)};
    };
    for(;;){
      const before=observe();
      const chosen=await planner.choose(cmd,before.summary,before.options,before.evidence);
      if(!before.options.includes(chosen))fail('The outreach agent stopped.');
      const fresh=()=>{
        const current=observe();
        return current.evidence===before.evidence && current.signature===before.signature &&
          current.v.card===before.v.card && current.v.menu===before.v.menu && current.v.field===before.v.field &&
          current.v.chat===before.v.chat && current.v.dialog===before.v.dialog &&
          current.options.find(o=>o.action===chosen.action&&o.node===chosen.node&&o.label===chosen.label);
      };
      if(!fresh()){
        if(chosen.action==='submit'||chosen.action==='connect')fail('The private message or invitation changed before submission.');
        continue;
      }
      switch(chosen.action){
        case 'scroll':h.intoView(chosen.node);break;
        case 'open':
          if(chosen.node===before.v.more){
            openedMenu={trigger:chosen.node,card:before.v.card,seen:new Set(h.shown(document,MENU))};
            click(chosen.node);
            await h.until(()=>privateView(cmd,h,openedMenu)?.menu,4000);
            break;
          }
          if(chosen.node===before.v.add)added=true;
          else opened=true;
          click(chosen.node);
          if(!invite){
            await delay(650);
            await h.recheckMessage();
          }
          await h.until(()=>{const v=privateView(cmd,h);return invite?(added?v?.field:v?.dialog):v?.conversationOpen;},4000);
          break;
        case 'connect':
          await submit(()=>fresh()?.node,'beginConnect');
          attempted=true;
          await h.until(()=>{const v=privateView(cmd,h,openedMenu);return v?.dialog || v?.pending;},4000);
          break;
        case 'type':fill(chosen.node,cmd.body,true);enteredByCircle=true;if(!invite)await h.recheckMessage();break;
        case 'submit':
          if(before.direct)await submit(()=>!!fresh(),'finishConnect');
          else await submit(()=>fresh()?.node,before.v.enter?'messageEnter':undefined);
          return {status:'submitted',reason:'Awaiting verification.'};
        case 'wait':await delay(450);break;
        default:fail('Unsupported private action.');
      }
    }
  }
  async function run(cmd, h) {
    const { $, all, shown, visible, single, enabled, text, fail, ensure, until, delay,
      fill, editorValue, click, submit, PROFILE_LINK, B } = h;
    ensure();
    const plain = cmd.kind === 'connect';
    const invite = cmd.kind === 'invitation' || plain;
    if (cmd.type !== 'execute' || (!invite && cmd.kind !== 'message') ||
        plain && (cmd.agentic!==true || cmd.judgment!==true) ||
        !cmd.profile || !cmd.url || !cmd.author || !cmd.body?.trim() ||
        cmd.body.length > (invite ? 200 : 3000) ||
        !Number.isSafeInteger(cmd.approved) || cmd.approved <= 0 || cmd.approved > Date.now()) {
      fail('Check the approved profile, text and approval time.');
    }
    if(cmd.agentic===true && cmd.judgment===true){
      await until(()=>h.memberHeader(cmd.profile),3500);
      return guided(cmd,h);
    }
    const name = cmd.author;
    const label = el => el.getAttribute('aria-label')?.trim() || '';
    const exact = (el, words) => [text(el), label(el)].filter(Boolean).every(x => words.includes(x))
      && !!(text(el) || label(el));
    const openDialogs = () => shown(document, DIALOG);
    const profile = () => {
      if (location.origin + location.pathname !== cmd.profile) return null;
      const heading = single(shown(document, 'main h1').filter(visible));
      if (!heading || text(heading) !== name) return null;
      const card = heading.closest('.pv-top-card, section, [data-view-name="profile-top-card"]');
      if (!card || !card.closest('main')) return null;
      const anchor = heading.closest('a[href*="/in/"]') || $(heading,PROFILE_LINK);
      return !anchor || B.profile(anchor.href) === cmd.profile ? card : null;
    };
    const card = await until(profile, 3500);
    if (!card || openDialogs().length) fail('Cannot verify a single unobstructed member profile.');
    const cardOK = () => profile() === card && !shown(card,RISK).length;
    const actions = () => shown(card,'button').filter(el => visible(el) &&
      !el.closest('aside, [role="menu"], [role="dialog"], article'));
    const ownLink = link => B.profile(link.href) === cmd.profile;
    const sameText = field => editorValue(field).replace(/\r\n?/g,'\n') === cmd.body;
    const confirmed = reason => ({status:'confirmed', reason, url:cmd.url});

    if (invite) {
      const pending = () => actions().some(el => [label(el),text(el)].some(x =>
        /^(pending|invitation (?:sent|pending)|withdraw invitation)\b/i.test(x)));
      const connected = () => actions().some(el => [label(el),text(el)].some(x =>
        /^(connected|remove connection|accept|ignore|respond to invitation)\b/i.test(x))) ||
        shown(card,'.dist-value, .distance-badge, .pv-top-card--list-bullet .visually-hidden, [aria-label*="degree connection" i]')
          .some(el => /\b1st(?:\b|$)/i.test(text(el) + ' ' + label(el)));
      const eligible = () => cardOK() && !pending() && !connected();
      if (!eligible()) fail('This person may already be connected or have a pending invitation.');
      // A generic Connect button can send immediately. Only open an explicit
      // dialog control naming this exact member. Never click a direct invite.
      const opener = single(actions().filter(el => enabled(el) &&
        (el.getAttribute('aria-haspopup') === 'dialog' ||
          (el.getAttribute('aria-controls') && document.getElementById(el.getAttribute('aria-controls'))?.matches(DIALOG))) &&
        (label(el) === 'Invite ' + name + ' to connect' || label(el) === 'Connect with ' + name) &&
        (!text(el) || text(el) === 'Connect') && !el.form));
      if (!opener) fail('No verified invitation dialog control. No invitation sent.');
      click(opener);
      const dialog = () => {
        const root = single(openDialogs());
        if (!root || !eligible() || shown(root,RISK).length) return null;
        const links = shown(root, PROFILE_LINK);
        if (links.some(a => !ownLink(a))) return null;
        // The note itself is never used to establish the recipient.
        const context = shown(root,'h1,h2,h3,strong,p,.artdeco-modal__header,.artdeco-modal__content')
          .filter(el => !el.closest('textarea, [contenteditable]') && !$(el,'textarea, [contenteditable]'))
          .map(text);
        const named = context.some(line => line === name || line.endsWith('invitation to ' + name) ||
          line.endsWith('invitation to ' + name + '.') || line.includes('invitation to ' + name + ' by adding a note'));
        if (!named && !links.some(a => text(a) === name)) return null;
        if (!context.some(t => /\binvit(?:e|ation)\b/i.test(t)) && !/invitation/i.test(label(root))) return null;
        return root;
      };
      const first = await until(() => single(openDialogs()),3500);
      if (!first || dialog() !== first) fail('Cannot confirm the recipient in the invitation dialog.');
      if (!shown(first,'textarea').length) {
        const add = single(shown(first,'button').filter(el =>
          enabled(el) && exact(el,['Add a note','Personalize invite']) && (!el.form || el.type === 'button')));
        if (!add) fail('Personalized notes unavailable. No invitation sent.');
        click(add);
      }
      const field = await until(() => single(shown(dialog(),
        'textarea[name="message"], textarea#custom-message, textarea[aria-label*="note" i]')),3500);
      const root = dialog();
      if (!root || !field || !root.contains(field) || (field.maxLength >= 0 && cmd.body.length > field.maxLength))
        fail('The full approved invitation note does not fit in this dialog.');
      fill(field,cmd.body);
      const validate = () => {
        if (dialog() !== root || single(shown(root,'textarea')) !== field ||
            !enabled(field) || !sameText(field) || field.validity?.valid === false ||
            (field.maxLength >= 0 && cmd.body.length > field.maxLength)) return null;
        return single(shown(root,'button').filter(el => enabled(el) &&
          exact(el,['Send', 'Send invitation', 'Send with note', 'Send invitation with note'])));
      };
      if (!await until(validate, 1800)) fail('Invitation or note changed. No invitation sent.');
      await submit(validate);
      const receipt = await until(() => cardOK() && !openDialogs().length && pending() && !connected(), 7000);
      if (!receipt) fail('Invitation submitted without a verified pending state. Check this profile.');
      return confirmed('The approved note was present at submission. The profile now shows a pending invitation.');
    }

    // Opening a message may mark it as read. This happens only for this
    // already-approved action. Never reuse a pre-existing composer.
    const conversations = () => shown(document, CHAT).filter(el => !el.parentElement.closest(CHAT));
    const existing = new Set(conversations());
    const open = single(actions().filter(el => enabled(el) && !el.form &&
      (label(el) === 'Message ' + name || label(el) === 'Send a message to ' + name) &&
      (!text(el) || text(el) === 'Message')));
    if (!open || !cardOK()) fail('No verified Message control on the approved profile.');
    click(open);
    const current = () => single(conversations().filter(el => !existing.has(el)));
    const chat = await until(current, 4000);
    if (!chat) fail('Expected one new conversation for the approved contact.');
    const sameRecipient = () => {
      if (!cardOK() || current() !== chat || chat.matches(GROUP + ',' + RISK + ',' + UNREAD) ||
          shown(chat,GROUP + ',' + RISK + ',' + UNREAD).length ||
          openDialogs().some(el => !el.contains(chat) && el !== chat)) return false;
      const header = single(shown(chat,HEADER));
      if (!header || !visible(header)) return false;
      const links = shown(header, PROFILE_LINK);
      if (!links.length || links.some(a => !ownLink(a)) || !links.some(a => text(a) === name)) return false;
      const title = $(header, '.msg-overlay-bubble-header__title, .msg-thread__title, h2, h3');
      if (title && text(title) !== name) return false;
      if (/\b(?:group chat|group conversation|inmail|participants|members|and \d+ others?)\b/i.test(text(header))) return false;
      return !shown(chat,'.msg-compose__recipients, .msg-form__recipients, [data-participant-id]').length;
    };
    const listSelector = '.msg-s-message-list, [role="log"], [data-view-name="message-list"]';
    const activeList = () => single(shown(chat,listSelector).filter(el => !el.parentElement.closest(listSelector)));
    const list = await until(activeList, 3500);
    if (!list || !sameRecipient()) fail('Cannot verify a one-to-one conversation with the approved member.');
    const entries = () => shown(list, EVENT).filter(el => !el.parentElement.closest(EVENT));
    const key = el => {
      const entry = el.matches('[data-event-urn], [data-message-id]') ? el : $(el,'[data-event-urn], [data-message-id]');
      return entry?.dataset.eventUrn || entry?.dataset.messageId || '';
    };
    const body = el => text(single(shown(el,BODY)));
    const at = el => {
      const value = $(el,'time[datetime]')?.dateTime || '';
      return /^\d{4}-\d{2}-\d{2}T.*(?:Z|[+-]\d\d:\d\d)$/.test(value) ? Date.parse(value) : NaN;
    };
    const personal = () => activeList() === list && !list.matches(RISK + ',' + UNREAD) &&
      !shown(list,PROFILE_LINK).some(a => !a.closest(BODY) && !ownLink(a) && B.profile(a.href) !== cmd.account);
    const prior = entries();
    const snapshot = prior.map(el => [key(el),body(el),at(el)]);
    if (!personal() || new Set(snapshot.map(row => row[0])).size !== prior.length ||
      prior.some((el,i) => !snapshot[i][0] || !snapshot[i][1] || !Number.isFinite(snapshot[i][2]) ||
      snapshot[i][2] > cmd.approved || snapshot[i][1] === cmd.body) ||
      (prior.length === 0 && (text(list) || $(list,EVENT)))) {
      fail('Conversation contains a duplicate, newer message or unverifiable history. Review it first.');
    }
    const unchanged = () => {
      const now = entries();
      return sameRecipient() && personal() && prior.length === now.length &&
        now.every((el,i) => el === prior[i] && key(el) === snapshot[i][0] &&
          body(el) === snapshot[i][1] && at(el) === snapshot[i][2]) &&
        (now.length || (!text(list) && !$(list,EVENT)));
    };
    // A just-mounted empty conversation can still be waiting for history.
    // A change during this interval invalidates the initial snapshot.
    await delay(400);
    ensure();
    const form = single(shown(chat,COMPOSER));
    const field = single(shown(form,INPUT));
    const plainTextOnly = () => !shown(form,
      '.msg-form__attachment, .msg-form__attachment-preview, .msg-form__preview, [data-mention-id], [data-attachment-id], [contenteditable] img, [contenteditable] a, [contenteditable] [contenteditable=false]').length &&
      !all(form,'input[type=file]').some(el => el.files?.length);
    if (!field || !unchanged() || !plainTextOnly()) fail('The conversation or message composer needs review.');
    fill(field,cmd.body);
    const validate = () => {
      if (!unchanged() || single(shown(chat,COMPOSER)) !== form || single(shown(form,INPUT)) !== field ||
          !enabled(field) || !sameText(field) || !plainTextOnly()) return null;
      return single(shown(form,'button.msg-form__send-button, button[type="submit"]').filter(el =>
        enabled(el) && exact(el,['Send', 'Send message', 'Send message to ' + name])));
    };
    if (!await until(validate, 1700)) fail('Message, profile or thread changed before submission.');
    await submit(validate);
    const sent = await until(() => {
      if (!sameRecipient() || !personal()) return null;
      const fresh = entries().filter(el => !prior.includes(el) && key(el) && !snapshot.some(row => row[0] === key(el)));
      const item = single(fresh.filter(el => body(el) === cmd.body));
      if (!item || !visible(item) || item.matches('[data-status="failed"],[data-status="pending"]') ||
          shown(item,'[aria-busy=true], .msg-s-event-listitem__error, [aria-label*="retry" i]').length) return null;
      const authors = shown(item,'.msg-s-message-group__profile-link, .msg-s-event-listitem__profile-link, a[href*="/in/"]')
        .filter(a => !a.closest(BODY));
      if (!authors.length || authors.some(a => B.profile(a.href) !== cmd.account)) return null;
      return /^(sent|delivered|read)$/i.test(item.dataset.status || '') ||
        shown(item, '[aria-label], .msg-s-event-listitem__status, .visually-hidden')
          .some(el => !el.closest(BODY) && /^(sent|delivered|read)$/i.test(label(el) || text(el)));
    }, 7500);
    if (!sent) fail('Message submitted without verified sender, message ID, text and sent status. Check the thread.');
    return confirmed('Verified the sender, recipient and a new sent message with the approved text.');
  }
  globalThis.CircleOutreach = Object.freeze({run,evidence});
})();
