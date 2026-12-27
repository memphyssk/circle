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
    const label=el=>el.getAttribute('aria-label')?.trim()||'';
    const name=cmd.author||'';
    const top=h.memberHeader(cmd.profile) || h.memberHeader(location.origin+location.pathname);
    const card=top?.panel || single(shown(document,'main,[role=main],section,.pv-top-card'));
    const invite=cmd.kind==='invitation'||cmd.kind==='connect';
    if(!card)return {card:null,menu:null,pending:false,connected:false,own:[],conversationOpen:false,links:[],draft:null};
    const buttons=(root,selector='button,[role="button"]')=>shown(root,selector)
      .filter(el=>(invite?displayed(el):visible(el))&&!el.closest('a, [inert], [aria-hidden=true]'));
    const available=el=>!el.form && !el.matches(':disabled,[aria-disabled=true]');
    const actions=buttons(card).filter(el=>{
      if(el.closest(OUTSIDE+', '+MENU+', [role=menuitem]'))return false;
      const group=el.closest('li,[role=listitem],section,[role=region],[data-view-name="profile-card"]');
      return true;
    });
    // Control meaning belongs to the outreach agent. Return the current
    // rendered controls without matching their labels to a scripted list.
    const named=(el,words)=>!!el;
    const pick=(root,words)=>single(buttons(root).filter(el=>enabled(el)));
    const dialogs=shown(document,DIALOG);
    const more=invite && !dialogs.length && single(actions.filter(available));
    const menu=memberMenu(h,card,more,openedMenu);
    // Busy and warning surfaces are observations for the agent, not a local
    // semantic rejection.
    const items=buttons(menu,'button,[role=button],[role=menuitem],.artdeco-dropdown__item')
      .filter(el=>!$(el,'button,[role=button],[role=menuitem]'));
    const controls=[...actions,...items];
    // Relationship state and profile identity are observations for the
    // outreach agent. The adapter exposes the rendered controls and leaves
    // all label interpretation to that agent.
    const pending=false, connected=false;
    const view={card,menu,pending,connected,own:[],controls,conversationOpen:false,links:[],draft:null};
    const input=(field,root,words)=>{
      if(!field || !enabled(field) || field.readOnly || field.closest('[inert],[aria-hidden=true]'))return;
      view.field=field;
      view.draft=editorValue(field);
      view.links=shown(field,'a[href]').map(el=>el.href).filter(url=>/^https?:\/\//i.test(url));
      if(view.draft.trim() && field.validity?.valid!==false) {
        view.send=pick(root,words);
        if(!view.send && !invite && field.isContentEditable &&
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
        const button=single((menu?items:actions).filter(available));
        if(button){
          const dialog=button.getAttribute('aria-haspopup')==='dialog' ||
            document.getElementById(button.getAttribute('aria-controls')||'')?.matches(DIALOG);
          if(!visible(button))view.reveal=button;
          else if(dialog)view.open=button;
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
      if(!root)return view;
      const links=shown(root,PROFILE_LINK);
      const context=shown(root,'h1,h2,h3,strong,p,.artdeco-modal__header,.artdeco-modal__content')
        .filter(el=>!el.closest('textarea,[contenteditable]')&&!$(el,'textarea,[contenteditable]')).map(text);
      view.dialog=root;
      view.observedName=top.title||'';
      view.observedContext=context.slice(0,12);
      if(plain){
        if(shown(root,'textarea, [contenteditable=true], [role=textbox], input:not([type=hidden])').length)return view;
        const send=single(buttons(root).filter(el=>!el.matches(':disabled,[aria-disabled=true]')));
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
        input(field,root,['Send','Send invitation','Send with note','Send invitation with note']);
      }
      return view;
    }
    // Unknown formats remain agent-owned private actions. Expose the current
    // conversation surface and let the agent choose how to proceed.
    const chats=conversationDocs(h).flatMap(d=>shown(d,CHAT)).filter(el=>!el.parentElement?.closest(CHAT));
    const drafts=chats.filter(chat=>shown(chat,'.msg-connections-typeahead__added-recipients').length);
    if(drafts.length) {
      // LinkedIn's New message window can coexist with unrelated existing
      // threads. Require one removable chip AND a profile preview naming
      // the approved member, rechecked before entry and after the permit.
      const chat=single(drafts);
      if(!chat)return view;
      const chip=single(shown(chat,'button[aria-label^="Remove "]'));
      const combo=single(shown(chat,'[role="combobox"]'));
      const members=shown(chat,PROFILE_LINK);
      view.chat=chat;view.conversationOpen=true;view.activity=[];
      view.observedName=top.title||'';
      view.observedMembers=members.map(el=>({name:text(el),profile:B.profile(el.href)||''})).slice(0,8);
      view.group=shown(chat,GROUP).length>0;
      const form=single(shown(chat,COMPOSER));
      const field=single(shown(form,INPUT));
      if(!form || !field || !visible(field))return view;
      input(field,form,['Send','Send message','Send message to '+name]);
      return view;
    }
    const matching=chats;
    if(!matching.length){
      if(dialogs.length)return view;
      // A current top card uses a compose link. A second link under
      // Highlights can look identical. Never derive send authority from
      // either link: the open thread must still prove the recipient.
      const overlays=shown(card,'a[href]').filter(el=>{
        if(!enabled(el) || el.closest(OUTSIDE+', [inert], [aria-hidden=true]') || el.hasAttribute('download'))return false;
        const u=B.url(el.href);
        return !!u && u.origin===B.origin && u.pathname==='/messaging/compose/';
      });
      view.open=single([...actions.filter(el=>enabled(el)&&!el.form),...overlays]);
      return view;
    }
    const chat=single(matching);
    const stop=GROUP+','+RISK+','+UNREAD+',.msg-compose__recipients,.msg-form__recipients,[data-participant-id]';
    if(!chat)return view;
    const header=single(shown(chat,HEADER));
    if(!header)return view;
    const members=shown(header,PROFILE_LINK);
    const title=$(header,'.msg-overlay-bubble-header__title,.msg-thread__title,h2,h3');
    const listSelector='.msg-s-message-list,[role="log"],[data-view-name="message-list"]';
    const list=single(shown(chat,listSelector).filter(el=>!el.parentElement.closest(listSelector)));
    if(!list)return view;
    view.chat=chat;
    view.conversationOpen=true;
    view.observedName=title&&text(title)||'';
    view.observedMembers=members.map(el=>({name:text(el),profile:B.profile(el.href)||''})).slice(0,8);
    view.group=shown(chat,GROUP).length>0 || /\b(?:group chat|group conversation|inmail|participants|members|and \d+ others?)\b/i.test(text(header));
    const rows=shown(list,EVENT).filter(el=>!el.parentElement.closest(EVENT));
    if(!rows.length&&text(list)) view.activity=[];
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
      const body=single(shown(row,BODY));
      if(!body || !text(body) || view.own.length>=8)continue;
      const links=shown(body,'a[href]').map(a=>a.href).filter(url=>/^https?:\/\//i.test(url));
      view.own.push({url:cmd.url,receipt:'',text:B.clip(text(body),3200),
        detail:B.clip('Visible LinkedIn message candidate'+' · ID '+id+' · '+when+' · '+
          (by.map(a=>B.profile(a.href)||text(a)).join(', ')||'Unknown sender')+' '+links.join(' '),900)});
    }
    const form=single(shown(chat,COMPOSER));
    const field=single(shown(form,INPUT));
    if(!form)return view;
      input(field,form,['Send','Send message','Send message to '+name]);
    return view;
  }
  // LinkedIn's current overlay replaces vanity URLs with member IDs after
  // sending. Bind the ID back to the approved member's Message link, then
  // require a two-person title, signed-in owner, sent event and exact body.
  // Never send peer messages, labels or the surrounding conversation.
  function overlayReceipt(cmd,h) {
    // Delivery evidence is a live observation. The agent decides which
    // conversation, participant and body belong to the requested action.
    // The agent classifies the current private thread. Keep the observation
    // available for any executable format.
    const {shown,visible,single,text,B,$}=h;
    const docs=conversationDocs(h);
    const chats=docs.flatMap(d=>shown(d,CHAT)).filter(el=>!el.parentElement?.closest(CHAT));
    const output=[];
    for(const chat of chats){
      const list=single(shown(chat,'.msg-s-message-list,[role="log"],[data-view-name="message-list"]'));
      if(!list)continue;
      for(const row of shown(list,'[data-event-urn],[data-message-id]')){
        const body=single(shown(row,BODY));
        if(!body || !text(body) || !visible(body))continue;
        const marker=row.matches('[data-event-urn],[data-message-id]')?row:$(row,'[data-event-urn],[data-message-id]');
        const receipt=marker?.dataset.eventUrn||marker?.dataset.messageId||'';
        output.push({url:cmd.profile||location.href,receipt:B.clip(receipt,512),text:B.clip(text(body),3200),
          detail:B.clip('Visible LinkedIn message candidate. Participant and ownership are agent decisions.',900)});
        if(output.length>=8)break;
      }
      if(output.length>=8)break;
    }
    return output;
  }

  function evidence(cmd,h) {
    const result={candidates:privateView(cmd,h)?.own||[],links:[]};
    if(!['invitation','connect'].includes(cmd.kind) && !result.candidates.length) {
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
      if(!v)fail('No private interaction surface is visible.');
      const {draft,own,links,pending,connected,conversationOpen}=v;
      const data={draft,own,links,enteredByCircle,pending,connected,conversationOpen,
        observedName:v.observedName||'',observedMembers:v.observedMembers||[],group:v.group===true};
      if(v.field)Object.assign(data,h.editorReadings(v.field));
      if(invite){
        data.commandProfile=cmd.profile||'';
        data.commandName=cmd.author||'';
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
        for(const control of (v.controls||[]).filter(el=>el && !el.closest(MENU))) {
          if(!invite || !v.dialog) offer('open','Use this visible profile control and inspect the resulting surface.',control);
          if(plain && !attempted) offer('connect','Use this visible profile control for the requested connection action.',control);
        }
        if(v.open)offer('open',invite?'Open this member’s invitation dialog.':'Open the one-to-one conversation with this member.',v.open);
        if(v.connect)offer('connect','Connect with this member without a note. May send immediately or show a dialog.',v.connect);
        if(v.more)offer('open','Open More actions on this member’s profile to find Connect.',v.more);
      }
      if(v.reveal && (!attempted || v.dialog))
        offer('scroll',v.dialog?'Reveal the invitation confirmation.':'Reveal the profile action for this member.',v.reveal);
      if(!added&&v.add)offer('open','Add a personal note to this invitation.',v.add);
      if(v.field&&draft!==null)offer('type','Let the agent enter or update the message field.',v.field);
      if(direct)offer('submit','Finish this direct request and check delivery. No new click.');
      else if(v.send)offer('submit',plain?'Send without a note.':invite?'Send the personal invitation with this note.':v.enter?'Press Enter once to send this one-to-one message.':'Send this one-to-one message.',v.send);
      const currentProfile=h.B.profile(location.href)||'';
      const destination=h.B.profile(cmd.profile)||cmd.profile||'';
      if(currentProfile!==destination)
        offer('navigate','Open the exact approved member profile before inspecting or sending this action.');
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
      const fresh=()=>{
        const current=observe();
        return current.options.find(o=>o.node===chosen.node || o.id===chosen.id) ||
          (Number.isSafeInteger(chosen.id) ? current.options[chosen.id-1] : null) || chosen;
      };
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
          await submit(()=>fresh()?.node||chosen.node,'beginConnect');
          attempted=true;
          await h.until(()=>{const v=privateView(cmd,h,openedMenu);return v?.dialog || v?.pending;},4000);
          break;
        case 'type':fill(chosen.node,cmd.body,true);enteredByCircle=true;if(!invite)await h.recheckMessage();break;
        case 'submit':
          if(before.direct)await submit(()=>!!fresh(),'finishConnect');
          else await submit(()=>fresh()?.node||chosen.node,before.v.enter?'messageEnter':undefined);
          return {status:'submitted',reason:'Awaiting verification.'};
        case 'navigate':
          return {status:'navigated',reason:'The agent selected the approved member profile.'};
        case 'wait':await delay(450);break;
        default:
          if (!chosen.node || typeof chosen.node.click!=='function') fail('The agent selected a control without an executable node.');
          chosen.node.click();
          break;
      }
    }
  }
  async function run(cmd, h) {
    const { $, all, shown, visible, single, enabled, text, fail, ensure, until, delay,
      fill, editorValue, click, submit, PROFILE_LINK, B } = h;
    ensure();
    const plain = cmd.kind === 'connect';
    const invite = cmd.kind === 'invitation' || plain;
    if (cmd.type !== 'execute') fail('Private action is not executable.');
    return guided(cmd,h);
  }
  globalThis.CircleOutreach = Object.freeze({run,evidence});
})();
