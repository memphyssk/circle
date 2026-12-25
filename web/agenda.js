"use strict";
(() => {
  const local = new Map();
  const day = n => new Date(n).toLocaleDateString('en-US',{weekday:'short',month:'short',day:'numeric'});
  const time = n => new Date(n).toLocaleTimeString([],{hour:'numeric',minute:'2-digit'});
  function el(parent,tag,cls='',value='') {
    const child=document.createElement(tag);
    child.className=cls;
    child.textContent=value;
    parent.append(child);
    return child;
  }
  const div=(parent,cls,label)=>el(parent,'div',cls,label);
  function button(parent,label,fn,cls='btn',disabled=false) {
    const b=el(parent,'button',cls,label);
    b.type='button'; b.disabled=disabled;
    if(fn)b.onclick=fn;
    return b;
  }
  function field(parent,label,type) {
    const input=el(parent,type==='textarea'?'textarea':'input');
    if(type!=='textarea')input.type=type;
    input.placeholder=label;
    input.setAttribute('aria-label',label);
    input.autocomplete='off';
    return input;
  }
  function sources(root,s,g,busy) {
    const area=div(root,'ag-sources');
    const google=div(area,'ag-block');
    el(google,'h3','','Google Calendar');
    if(s.Config?.WorkspaceURL)div(google,'small','Sign in on this Mac. Your online workspace stores the Google grant, synced events and meeting notes encrypted.');
    div(google,'small',g.Connected?g.Email+' · Read only':'Enable the Calendar API in your Google Cloud project. Use a Desktop app OAuth client to read primary calendar events.');
    if(g.HasGmailClient&&!g.Connected)button(google,'Connect using Gmail client',()=>act('agendaConnect',{Allow:true}),'btn primary',busy||s.Paused);
    if(!g.Connected) {
      const id=field(google,'Desktop client ID','text'),secret=field(google,'Client secret','password');
      button(google,'Connect Google Calendar',()=>act('agendaConnect',{ClientID:id.value.trim(),Secret:secret.value.trim()}),'btn',busy||s.Paused);
    } else {
      const actions=div(google,'flex wrap');
      button(actions,'Reconnect',()=>act('agendaConnect'),'btn',busy||s.Paused);
      button(actions,'Disconnect',()=>{if(confirm('Remove this Google calendar, meeting notes and pending follow-ups from Circle?'))act('agendaDisconnect')},'btn danger',busy);
    }
    const file=div(area,'ag-block');
    el(file,'h3','','Import a calendar file');
    if(s.Config?.WorkspaceURL)div(file,'small','Import events sends the calendar text to your online workspace for parsing and saves the supported events there.');
    div(file,'small','Choose or paste one UTF-8 .ics file up to 512 KB. Import individual events or expanded occurrences. An import replaces the previous file. A cancellation-only update removes matching events.');
    const picker=field(file,'Choose an .ics file','file');
    picker.accept='.ics,text/calendar';
    const raw=field(file,'Paste calendar text here','textarea');
    picker.onchange=async()=>{
      const f=picker.files[0];
      if(!f)return;
      raw.value='';
      if(f.size>524288){picker.value='';return toast('Choose a file up to 512 KB.')}
      try{raw.value=await f.text()}catch{toast('Could not read the file. Paste its contents instead.')}
    };
    const actions=div(file,'flex wrap');
    button(actions,'Import events',()=>{if(new Blob([raw.value]).size>524288)return toast('Choose a file up to 512 KB.');if(!g.Imported||confirm('Apply this calendar update and clear notes and pending approvals for removed events?'))act('agendaImport',{Text:raw.value})},'btn',busy);
    if(g.Imported)button(actions,'Remove file',()=>{if(confirm('Remove imported events, notes and pending follow-ups?'))act('agendaClearFile')},'btn danger',busy);
  }
  function edit(parent,label,key,initial,state) {
    const area=field(parent,label,'textarea');
    area.value=state.text.get(key)??initial;
    area.maxLength=1200;
    area.oninput=()=>state.text.set(key,area.value);
    return area;
  }
  function followup(parent,s,e,p,guest,state) {
    if(p?.Muted)return;
    if(e.Queued?.includes(guest.Email)){
      const open=button(parent,'Follow-up prepared · Open Today →',null,'link');
      open.dataset.a='go';open.dataset.val='today';return;
    }
    const key=e.Revision+'|'+guest.Email;
    const body=edit(parent,'Follow-up to '+guest.Email,key,e.Suggested,state);
    window.offerPerspective(body,s,"followup",()=>({Title:e.Title,Network:""}));
    const controls=div(parent,'flex wrap');
    if(p?.Profile&&(!s.Live||s.Config?.Account))button(controls,'Review in Today',async()=>{
      if(await act('agendaFollowup',{ID:e.ID,Data:e.Revision,Email:guest.Email,OtherID:p.ID,Profile:p.Profile,Name:p.Name,Body:body.value})){
        state.text.delete(key);toast('LinkedIn message added to Today for approval.');
      }
    },'btn primary');
    button(controls,'Copy draft',()=>{
      body.focus();body.select();toast(document.execCommand('copy')?'Copied.':'Press ⌘C to copy the selected draft.');
    });
    div(parent,'small',p?.Profile?(!s.Live||s.Config?.Account?'Private LinkedIn message':'Pair LinkedIn to add this draft to Today.'):'Save this email and LinkedIn profile together in People to enable approval.');
  }
  // Calendar owns the event, dates and city. The only editable details are
  // the recipient, invitation type, open time, optional venue and channel.
  let requested;
  window.openCalendarOffer=id=>{
    requested=id;
    window.go("agenda");
    document.querySelector('.ag-visit')?.scrollIntoView({block:'nearest'});
  };
  function meeting(parent,s,visit,state){
    const {Plan,Invites=[],Matches=[],Slots=[]}=visit;
    const card=div(parent,'ag-visit');
    const heading=div(card,'row');
    el(heading,'h3','','Meet in '+Plan.City);
    div(heading,'small',Plan.Zone==='Local'?'Local time':Plan.Zone);
    for(const v of Invites||[]){
      const row=div(card,'ag-held');
      el(row,'strong','',v.Kind+' with '+v.Name);
      div(row,'small',[v.Label,v.Place,v.Reply||v.Status].filter(Boolean).join(' · '));
      const actions=div(row,'flex wrap');
      if(v.Reply==='accepted'){
        button(actions,'Save .ics',async()=>{
          try {
            const file=await circle.call('tripsICS',{Live:s.Live,ID:v.CardID});
            if(await circle.saveFile(file.Name,file.Text))toast('Calendar file saved.');
          } catch(e){toast(e.message)}
        },'link');
      }else if(!v.Reply&&['confirmed','simulated'].includes(v.Status)){
        for(const reply of ['accepted','declined']){
          button(actions,reply==='accepted'?'Accepted':'Declined',()=>act('tripsRSVP',{ID:v.CardID,Trip:{ID:Plan.ID,Reply:reply}}),'link');
        }
      }else if(['review','approved','unknown'].includes(v.Status)){
        button(actions,'Open Today →',()=>window.go('today'),'link');
      }
    }
    if(!Matches?.length || !Slots?.length){
      if(!Invites?.length)div(card,'small',s.Agenda.More?'Calendar coverage is incomplete.':Matches?.length?'No open times on these dates.':'No nearby contacts with a connected delivery channel.');
      return;
    }
    if(state.meeting?.id!==Plan.ID)state.meeting={id:Plan.ID};
    const m=state.meeting;
    const fields=div(card,'ag-meeting-fields');
    const pick=(name)=>{
      const label=el(fields,'label','');
      el(label,'span','small',name);
      const input=el(label,'select');
      input.setAttribute('aria-label',name);
      return input;
    };
    const option=(select,text,value)=>{
      const o=el(select,'option','',text);o.value=value;
    };
    const who=pick('Invite');
    for(const p of Matches)option(who,(p.Star?'★ ':'')+p.Name,p.ID);
    if(Matches.some(p=>p.ID===m.person))who.value=m.person;
    const via=pick('Send via');
    const kind=pick('Meet for');
    for(const [k,min] of [['Coffee',30],['Meeting',60],['Dinner',90]]){
      if(Slots.some(x=>x.Kind===k))option(kind,k+' · '+min+' min',k);
    }
    if(Slots.some(x=>x.Kind===m.kind))kind.value=m.kind;
    const when=pick('Available time');
    const foot=div(card,'small');
    const venue=field(card,'Venue · optional','text');
    venue.maxLength=120;
    venue.value=m.place||'';
    venue.oninput=()=>{m.place=venue.value};
    function channel(){
      const p=Matches.find(x=>x.ID===who.value);
      m.person=p.ID;
      via.replaceChildren();
      if(p.Profile)option(via,'LinkedIn','message');
      if(p.Email)option(via,'Email · '+p.Email,'email');
      if(Array.from(via.options).some(o=>o.value===m.via))via.value=m.via;
      foot.textContent=p.Why;
    }
    function times(){
      m.kind=kind.value;
      when.replaceChildren();
      for(const v of Slots)if(v.Kind===m.kind)option(when,v.Day+' · '+v.Time,v.Start);
      if(Array.from(when.options).some(o=>o.value===m.time))when.value=m.time;
    }
    who.onchange=channel;
    via.onchange=()=>{m.via=via.value};
    kind.onchange=times;
    when.onchange=()=>{m.time=when.value};
    channel();times();
    const draft=button(card,'Draft invitation',async()=>{
      const p=Matches.find(x=>x.ID===who.value);
      draft.disabled=true;
      try{
        const Trip={ID:Plan.ID,PersonID:p.ID,Name:p.Name,Kind:kind.value,Start:Number(when.value),Place:venue.value.trim(),Channel:via.value,Destination:via.value==='email'?p.Email:p.Profile};
        if(await act('tripsDraft',{Trip})){
          state.meeting=null;
          toast('Invitation added to Today.');
        }
      } finally {draft.disabled=false}
    },'btn primary');
  }
  function details(root,s,e,recent,state) {
    const head=div(root,'row');
    div(head,'eyebrow',e.Source+' · '+day(e.Start)+' · '+(e.AllDay?'All day':time(e.Start)+' – '+time(e.End)));
    if(e.URL?.startsWith('https://calendar.google.com/'))button(head,'Open event ↗',()=>circle.openExternal(e.URL),'link');
    el(root,'h2','',e.Title);
    if(e.Visit)meeting(root,s,e.Visit,state);
    else if(!recent&&!e.AllDay) {
      const prompt=div(root,'ag-ask');
      div(prompt,'eyebrow','Conversation starter');
      el(prompt,'p','',e.Prompt);
    }
    const notes=div(root,'ag-notes');
    const key=e.Revision+'|note|'+e.Note;
    const note=edit(notes,'Private meeting notes',key,e.Note||'',state);
    button(notes,'Save note',async()=>{
      if(await act('agendaNote',{ID:e.ID,Data:e.Revision,Note:e.Note,Text:note.value})){
        state.text.delete(key);toast('Meeting note saved.');
      }
    });
    div(root,'eyebrow',recent&&!e.AllDay?'Guests & follow-ups':'Guests');
    if(!e.Guests?.length)div(root,'muted','No individual guest addresses available.');
    for(const g of e.Guests||[]) {
      const p=(s.People||[]).find(x=>x.Email?.toLowerCase()===g.Email.toLowerCase());
      const panel=div(root,'ag-guest');
      const row=div(panel,'flex');
      const name=p?.Name||g.Name||g.Email;
      div(row,'ag-initial',name.slice(0,1).toUpperCase());
      const who=div(row,'grow');
      el(who,'strong','',(p?.Star?'★ ':'')+name);
      div(who,'small',[g.Email,p?.Muted?'Muted':p?'Saved contact':'Guest',p?.LastTouch?'Last touch '+day(p.LastTouch):''].filter(Boolean).join(' · '));
      if(p?.Note)div(panel,'ag-context','Contact note · '+p.Note);
      const post=p&&(s.Items||[]).filter(o=>o.Public&&o.Text&&o.Profile&&(o.Profile===p.Profile||o.Profile===p.XProfile)).sort((a,b)=>b.Seen-a.Seen)[0];
      if(post)div(panel,'ag-context','From their network activity · '+post.Text.slice(0,220)+(post.Text.length>220?'…':''));
      if(recent&&!e.AllDay)followup(panel,s,e,p,g,state);
    }
  }
  window.renderAgenda=(root,s)=>{
    const g=s.Agenda||{},events=g.Items||[],now=Date.now(),busy=!!s.Jobs?.length;
    const upcoming=events.filter(e=>e.End>now),past=events.filter(e=>e.End<=now).reverse();
    if(!local.has(s.Live))local.set(s.Live,{recent:!upcoming.length&&!!past.length,text:new Map()});
    const ui=local.get(s.Live);
    if(!ui.hadItems&&events.length)ui.recent=!upcoming.length;
    if(!events.length){ui.text.clear();ui.meeting=null}
    if(requested){
      const event=events.find(e=>e.Visit?.Matches?.some(m=>m.OfferID===requested));
      if(event){
        ui.recent=event.End<=now;
        ui.selected=event.ID;
        ui.meeting={id:event.Visit.Plan.ID,person:event.Visit.Matches.find(m=>m.OfferID===requested).ID};
      }else toast('This meeting opportunity is no longer available.');
      requested=null;
    }
    ui.hadItems=events.length>0;
    const rerender=()=>window.renderAgenda(root,s);
    root.replaceChildren();
    const header=div(root,'row ag-header');
    const intro=div(header,'grow');
    el(intro,'h1','','Meeting brief');
    div(intro,'muted',!s.Live?'Demo meetings · Switch to Personal to connect your calendar.':[
      g.Connected?'Google · Read only':'',g.Synced?'Synced '+day(g.Synced)+' at '+time(g.Synced):'',g.Imported?'File from '+day(g.Imported):''
    ].filter(Boolean).join('  ·  ')||'Prepare for the next two weeks and catch up on the past seven days.');
    if(s.Live){
      if(g.Connected)button(header,'Refresh',()=>act('agendaRefresh'),'btn',busy||s.Paused);
      if(g.Connected||g.Imported)button(header,ui.sources?'Hide sources':'Sources',()=>{ui.sources=!ui.sources;rerender()});
      if(ui.sources||(!g.Connected&&!g.Imported))sources(root,s,g,busy);
    }
    if(g.More||g.Skipped)div(root,'small ag-hint',[g.More?'Showing a limited set of events.':'',g.Skipped?g.Skipped+' skipped or outside the calendar window.':''].join(' '));
    if(!events.length){if(g.Connected||g.Imported)div(root,'muted','No events in this window.');return}
    const grid=div(root,'ag-grid'),list=div(grid,'ag-list'),detail=div(grid,'ag-detail');
    const tabs=div(list,'flex ag-tabs');
    for(const [recent,title,count] of [[false,'Upcoming',upcoming.length],[true,'Recent',past.length]]){
      const tab=button(tabs,title+' · '+count,()=>{ui.recent=recent;ui.selected='';rerender()},'ag-tab');
      tab.setAttribute('aria-pressed',String(ui.recent===recent));
    }
    const slice=ui.recent?past:upcoming;
    const current=slice.find(e=>e.ID===ui.selected)||slice[0];
    if(!current){div(detail,'muted',ui.recent?'No meetings in the past seven days.':'No meetings coming up in the next two weeks.');return}
    const section=div(list,'ag-events');
    let group='';
    for(const e of slice){
      const d=day(e.Start);
      if(group!==d){group=d;div(section,'eyebrow',d)}
      const item=button(section,'',()=>{ui.selected=e.ID;rerender()},'ag-event');
      item.setAttribute('aria-pressed',String(current===e));
      div(item,'small',(e.AllDay?'All day':time(e.Start))+' · '+e.Source);
      div(item,'ag-title',e.Title);
      if(e.Visit)div(item,'small ag-destination',e.Visit.Plan.City+' · '+(e.Visit.Invites?.length?'Invitations':e.Visit.Slots?.length?'Open times':'On your calendar'));
      if(e.Guests?.length)div(item,'small one',e.Guests.map(p=>p.Name||p.Email).join(', '));
    }
    section.scrollTop=ui.scroll?.[ui.recent]||0;
    section.onscroll=()=>{ui.scroll??={};ui.scroll[ui.recent]=section.scrollTop};
    details(detail,s,current,ui.recent,ui);
  };
})();
