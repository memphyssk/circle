(() => {
  "use strict";
  let ui, focus="", offer="";
  const add=(root,tag,cls="",txt="")=>{
    const el=document.createElement(tag);
    el.className=cls;el.textContent=txt;
    root.append(el);return el;
  };
  const box=(p,c)=>add(p,"div",c);
  const note=(p,t)=>add(p,"p","fm-note",t);
  const row=p=>box(p,"fm-row");
  const line=p=>box(p,"fm-line");
  const button=(p,t,fn,cls="btn")=>{
    const el=add(p,"button",cls,t);el.type="button";
    el.onclick=async()=>{
      if(el.disabled)return;
      el.disabled=true;
      try{await fn()}catch(e){window.toast(e.message||"Could not update this format.")}
      finally{el.disabled=false}
    };
    return el;
  };
  const field=(p,label,value,set,max,rows=0)=>{
    const frame=add(p,"label","fm-field");
    add(frame,"span","",label);
    const el=add(frame,rows?"textarea":"input");
    if(rows)el.rows=rows;
    el.maxLength=max;el.value=value||"";
    el.oninput=()=>set(el.value);
    return el;
  };
  function select(p,text,choices,current,assign){
    const label=add(p,"label","fm-field");
    add(label,"span","",text);
    const s=add(label,"select");
    for(const [key,name] of choices)add(s,"option","",name).value=key;
    s.value=current;
    s.onchange=()=>assign(s.value);
    return s;
  }
  const net=key=>key==="x"?"X":"LinkedIn";
  window.openFormat=id=>{focus=id;window.go("formats")};
  window.openFormatOffer=id=>{offer=id;window.go("formats")};
  window.formatMedia=it=>({
    Format:it.Format,Title:it.Draft.Title,Caption:it.Draft.Caption,
    Slides:it.Draft.Slides||[],Chart:it.Chart||[],Unit:"authors",
    Source:it.Format==="chart"?"Observed public posts · 28 days":it.Evidence?.[0]?.Channel||""
  });

  window.renderFormats=(root,s)=>{
    const data=s.Formats;if(!data)return;
    const key=JSON.stringify([s.Live,s.Config?.Account,s.Config?.XAccount]);
    const picks=data.Picks||[],items=data.Items||[],kinds=data.Kinds||[];
    const spec=id=>kinds.find(x=>x.ID===id)||{Title:({napkin:"Saved napkin",video:"Saved video",chart:"Saved chart",carousel:"Saved carousel"})[id]||"Saved package"};
    if(ui?.key!==key)ui={key,kind:s.GiphyOnly?"meme":picks[0]?.Kind||"case",network:s.Config?.XAccount&&!s.Config?.Account?"x":"",id:"",source:"",guest:"",topic:picks[0]?.Topic||"",audience:picks[0]?.Audience||"",goal:"",quote:""};
    const u=ui;
    if(s.GiphyOnly&&!kinds.some(k=>k.ID===u.kind))u.kind="meme";
    const pick=p=>{if(p){u.kind=p.Kind;u.topic=p.Topic;u.audience=p.Audience;u.id="";u.source=""}};
    const adjusting=!!focus;
    if(focus){u.id=focus;focus=""}
    if(offer){pick(picks.find(x=>x.ID===offer));offer=""}
    const it=items.find(x=>x.ID===u.id);
    const rerender=()=>{if(root.isConnected&&u===ui)window.renderFormats(root,s)};
    const page=document.createElement("section");page.className="fm-page";
    root.replaceChildren(page);
    const top=line(page);
    add(top,"h2","",it?spec(it.Format).Title:"Choose a format");
    if(it)button(top,"New package",()=>{u.id="";rerender()},"btn primary");
    else add(top,"span","fm-badge",s.Astra?.Label||"Local drafts");
    const draftSelect=select(page,"Saved packages",[["","New package"],...items.map(x=>[x.ID,[spec(x.Format).Title,net(x.Network),x.Topic,x.Status||"draft"].join(" · ")])],it?.ID||"",id=>{u.id=id;rerender()});
    draftSelect.parentElement.hidden=!items.length;
    if(!it){
      const rec=box(page,"fm-picks");
      for(const p of picks.slice(0,3)){
        const b=button(rec,"",()=>{pick(p);rerender()},"fm-pick");
        b.setAttribute("aria-pressed",String(p.Kind===u.kind));
        add(b,"strong","",spec(p.Kind).Title);note(b,p.Why);
      }
      const plan=box(page,"fm-card");
      const pair=box(plan,"fm-pair");
      select(pair,"Format",kinds.map(f=>[f.ID,f.Title]),u.kind,k=>{u.kind=k;rerender()});
      select(pair,"Destination",[["","LinkedIn"],["x","X"]],u.network,x=>{u.network=x;rerender()});
      const k=spec(u.kind);
      note(plan,k.Description);
      if(u.kind==="chart")note(plan,(data.Topics||[]).map(v=>v.Label+" · "+v.Value).join("   /   ")||"Refresh public feeds to compare topics.");
      const inputs=box(plan,"fm-pair");
      const topic=field(inputs,"Public topic",u.topic,x=>u.topic=x,120);
      const audience=field(inputs,"Audience",u.audience,x=>u.audience=x,160);
      const sources=data.Sources||[];
      const ink=u.kind==="napkin";
      if(!ink)select(plan,"Public evidence",[["",u.kind==="roundup"?"Recent items from the past week":"Use the topic only"],...sources.map(v=>[v.ID,v.Channel+" · "+v.Title])],u.source,x=>{
        u.source=x;
        if(x)u.topic=sources.find(v=>v.ID===x).Title.slice(0,100);
        rerender();
      });
      if(k.Consent){
        select(plan,"Contributor",[["","Select a contact"],...(s.People||[]).filter(p=>!p.Muted).map(p=>[p.ID,p.Name])],u.guest,x=>{if(u.guest!==x)u.quote="";u.guest=x;rerender()});
        field(plan,u.kind==="interview"?"Exact answer from your guest":"Exact contribution",u.quote,x=>u.quote=x,700,3);
        note(plan,"Circle adds the contributor’s name and words to the preview.");
      }
      if(s.Config?.AI){
        const angle=field(plan,"Angle for the writer (optional)",u.goal,x=>u.goal=x,500,2);
        const context=()=>({Title:u.topic,Network:u.network,Summary:[k.Title,sources.find(v=>v.ID===u.source)?.Text].filter(Boolean).join("\n")});
        if(!u.topic)window.offerPerspective(topic,s,"headline",()=>({Network:u.network,Summary:u.goal}),{after:inputs});
        if(!u.audience)window.offerPerspective(audience,s,"audience",context,{watch:[topic],manual:!u.topic,after:inputs});
        window.offerPerspective(angle,s,"angle",context,{manual:!u.topic,watch:[topic]});
      }
      if(!ink&&s.Config?.AI&&s.Research?.Daily&&u.kind!=="chart")note(plan,"Circle researches the public topic before drafting.");
      note(plan,ink?(s.Config?.AI?"Include any exact numbers in the angle. The writer and critic use your brief and preferences. Only the chosen lines and drawing instructions go to Higgsfield.":"Connect your writer in Accounts to plan a sketch."):s.Config?.AI?"The writer receives the brief, public evidence, writing samples and style preferences.":"Local drafts start with a template.");
      const controls=line(plan);
      const makeDraft=async pitch=>{
        const id=await window.circle.call("formatMake",{Live:s.Live,PublicTopic:true,Kind:u.kind,Network:u.network,ID:u.source,Text:u.goal,Format:{Audience:u.audience,Topic:u.topic,PartnerID:u.guest,Contribution:u.quote,Pitch:pitch?.ID?undefined:pitch,Session:pitch?.ID||""}});
        if(ui===u){u.id=id;u.quote="";u.pitch=null;await window.refresh(true)}
      };
      const create=button(controls,data.Busy?"Preparing…":"Create draft",()=>makeDraft(),"btn primary");
      create.disabled=data.Busy||s.Paused;
      create.hidden=ink;
      if(s.Live&&s.Config?.AI&&["napkin","meme","video","case","roundup","experiment","prediction","debate"].includes(u.kind)){
        const briefKey=()=>JSON.stringify([u.kind,u.topic.trim(),u.goal.trim(),u.audience.trim(),u.network,u.source]);
        const preview=box(plan,"fm-pitch");
        const drawPitch=()=>{
          preview.replaceChildren();
          if(!u.pitch||u.pitch.key!==briefKey())return;
          if(u.pitch.Ideas){
            window.renderConcepts(preview,u.pitch,s);
            const c=window.conceptWinner(u.pitch);
            if(c&&c.Kind!=="text"&&c.Kind!=="napkin"&&(!s.GiphyOnly||c.Kind==="gif")){
              const take=button(preview,"Create draft with this idea",()=>makeDraft(u.pitch),"btn primary");
              take.disabled=data.Busy||s.Paused||!!u.pitchBusy;
            }
            return;
          }
          const match=data.Memes?.find(item=>item.ID===u.pitch.Meme);
          if(match)note(preview,match.Name);
          add(preview,"strong","",u.pitch.MemeWhy);
          note(preview,u.pitch.Scene);
          const take=button(preview,"Create draft with this joke",()=>{
            const {Meme,MemeWhy,Scene}=u.pitch;
            return makeDraft({Meme,MemeWhy,Scene});
          });
          take.disabled=data.Busy||s.Paused||!!u.pitchBusy;
        };
        drawPitch();
        plan.addEventListener("input",event=>{if(!preview.contains(event.target))drawPitch()});
        const pitch=button(controls,u.pitchBusy?"Writing and reviewing…":ink?"Compare five sketches":s.GiphyOnly?"Compare GIPHY ideas":data.Critic?"Compare five ideas":"Preview a joke",async()=>{
          const key=briefKey();
          if(!u.topic.trim())return window.toast("Enter a public topic first.");
          u.pitchBusy=true;rerender();
          try{
            const result=await window.circle.call(s.GiphyOnly||data.Critic?"formatConcepts":"formatMusePlan",{Live:true,Kind:ink?"napkin":"",PublicTopic:true,Network:u.network,Format:{Topic:u.topic.trim(),Audience:u.audience.trim()},Text:u.goal.trim(),Feedback:u.pitch?.key===key?u.pitch.MemeWhy:""});
            if(ui===u&&briefKey()===key){u.pitch={...result,key};if(result.ID)u.history=result.ID}
          }finally{u.pitchBusy=false;rerender()}
        });
        pitch.disabled=s.Paused||!!u.pitchBusy;
        note(controls,s.GiphyOnly?"Create a draft and Circle will find and attach a GIPHY meme automatically. Comparing ideas is optional.":data.Critic?"A separate critic can pass on all five. Your private reviews and ratings are saved. No creator credits.":"Preview uses the writer. No draft or video credits are needed.");
      }
      note(controls,s.GiphyOnly&&s.Live&&u.kind!=="poll"&&!k.Consent?"The post goes to Today for review. Publishing still requires approval.":"Drafts use no approval slots until queued.");
      if(!u.pitch?.Ideas||u.pitch?.key!==JSON.stringify([u.kind,u.topic.trim(),u.goal.trim(),u.audience.trim(),u.network,u.source]))window.creativeHistory?.(page,s,u);
      if(s.Live){
        const pref=add(page,"label","fm-pref");
        const toggle=add(pref,"input");toggle.type="checkbox";toggle.checked=data.Daily;
        toggle.onchange=async()=>{if(!await window.act("formatDaily",{Allow:toggle.checked}))toggle.checked=!toggle.checked};
        pref.append("Choose one format in my daily brief");
        note(page,"Uses one configured post slot. Circle considers audience interest, measured outcomes and recent formats. Contributor posts always start here.");
      }
      const report=add(page,"details","fm-report");
      add(report,"summary","","What’s working");
      for(const text of data.Learning||[])note(report,text);
      note(report,"After three measured posts of the same format on one network, Circle considers its median response rate. A denial lowers future priority. Missing measurements stay unknown.");
      if(items.length){
        add(page,"h3","","Recent packages");
        for(const x of items.slice(0,6))button(page,spec(x.Format).Title+" · "+x.Topic+" · "+(x.Status||"draft"),()=>{u.id=x.ID;rerender()},"fm-recent");
      }
      return;
    }

    const info=spec(it.Format);
    const editable=!it.CardID||it.Status==="review";
    const call=(method,params={})=>window.act(method,{ID:it.ID,Rev:it.Rev,...params});
    const media=window.formatMedia(it);
    const png=m=>!s.GiphyOnly&&["meme","chart"].includes(m.Format)?window.mediaPNG(m):"";
    const intro=row(page);
    add(intro,"span","fm-badge",net(it.Network)+" · "+(it.Status||"draft"));
    add(intro,"strong","",it.Topic);add(intro,"small","",it.Writer);
    note(page,it.Audience+" · "+it.Why);
    const wrap=box(page,"fm-work");
    const article=box(wrap,"fm-card");
    const preview=box(wrap,"fm-preview");
    const textOnly=it.Concepts&&!it.CardID&&(!it.Concepts.Pick||window.conceptWinner?.(it.Concepts)?.Kind==="text");
    add(article,"p","fm-copy",it.Body);
    if(it.Napkin&&(!s.GiphyOnly||it.Napkin.Hash)){
      window.napkinDraft(preview,it,s);
    }else if(it.Motion&&window.renderAttachedClip){
      window.renderAttachedClip(preview,it,s,u);
    }else if(s.GiphyOnly&&it.Format!=="poll"){
      note(preview,!kinds.some(k=>k.ID===it.Format)?"Saved package · Visual generation is paused.":info.Consent&&!it.Consent?"Circle will attach the meme automatically after contributor consent.":it.Status&&it.Status!=="review"&&it.Status!=="draft"?"Saved package":window.giphyStatus(s,it.CardID));
    }else if(textOnly){
      note(preview,"No media selected. Copy the text below for manual use, or compare new ideas.");
    }else if(it.Format==="poll"){
      add(preview,"h3","",it.Draft.Question);
      for(const opt of it.Draft.Options)add(preview,"div","fm-option",opt);
      note(preview,"Poll duration · 1 day");
    }else if(["chart","meme","carousel","video"].includes(it.Format)){
      window.renderMedia(preview,media);
    }else{
      const img=add(preview,"img","fm-art");
      img.alt=it.Alt;
      window.circle.call("formatCover",{Live:s.Live,ID:it.ID,Rev:it.Rev}).then(uri=>{if(img.isConnected)img.src=uri}).catch(()=>img.remove());
    }
    if(it.Comment){
      add(article,"strong","",it.Network==="x"?"Source reply":"First comment");
      add(article,"p","fm-url",it.Comment);
    }
    for(const v of it.Evidence||[]){
      const detail=add(article,"details","fm-report");add(detail,"summary","",v.Channel+" · "+v.Title);
      note(detail,v.Text);
      if(s.Live)button(detail,"Open source",()=>window.circle.openExternal(v.URL),"link");
    }
    if(it.Network==="x"&&it.Evidence?.length>1)note(article,"X uses one source URL in the reply.");
    if(info.Consent&&editable){
      const label=add(article,"label","fm-pref");
      const check=add(label,"input");check.type="checkbox";check.checked=it.Consent;
      label.append("Publication approval from "+it.Partner);
      check.onchange=async()=>{if(!await call("formatConsent",{Allow:check.checked}))check.checked=!check.checked};
    }
    if(s.GiphyOnly&&!kinds.some(k=>k.ID===it.Format)){
      note(article,"Saved for reference. Create a new GIPHY meme package to use this topic again.");
      if(!it.CardID)button(article,"Discard draft",async()=>{if(window.confirm("Discard this draft?"))await call("formatDiscard")});
      return;
    }
    const buttons=row(article);
    if(!it.CardID){
      const queue=button(buttons,"Add to review",async()=>{
        if(await call("formatQueue",{Data:await png(media)}))window.toast("Added to Today for review.");
      },"btn primary");
      queue.disabled=info.Consent&&!it.Consent||s.Paused||!!it.Napkin&&!it.Napkin.Hash;
      queue.dataset.originalVisual="true";
      if(textOnly||s.GiphyOnly&&it.Format!=="poll")queue.hidden=true;
      button(buttons,"Discard draft",async()=>{if(window.confirm("Discard this draft?"))await call("formatDiscard")});
    }else if(it.Status==="review"){
      if(it.Manual){
        const target=box(article,"fm-prepare");
        if(window.preparePublication)window.preparePublication(target,it,media);
        else note(target,"Prepare the native package before approval.");
        const manual=add(article,"details","fm-report");
        add(manual,"summary","","Publishing yourself?");
        note(manual,"Marking complete closes this card.");
        button(manual,"Mark complete",async()=>{
          if(window.confirm("Close this review card as completed manually?"))await call("formatDone",{Allow:true});
        });
      }else{
       const card=s.Cards.find(c=>c.ID===it.CardID);
       if(card){
        const when=row(article);
        const box=add(when,"label","fm-field","Time today");
        const clock=add(box,"input");clock.type="time";
        clock.value=card.At?new Date(card.At).toTimeString().slice(0,5):"";
        button(when,"Save time",async()=>{
         const at=clock.value?new Date(s.Day+"T"+clock.value+":00").getTime():0;
         if(await call("formatTiming",{Posts:card.Rev,At:at}))window.toast(at?"Saved this time for review.":"Set to publish on approval.");
        });
        note(article,"Clear the time and save to publish on approval.");
       }
       button(buttons,"Review in Today",()=>window.reviewCard(it.CardID),"btn primary");
      }
    }else note(article,it.Status==="manual"?"You marked this complete. No platform confirmation.":"This package is read-only.");
    if(!editable)return;
    window.renderCreative?.(page,it,s,u);
    const details=add(page,"details","fm-edit");
    add(details,"summary","","Edit wording and outline");
    const token=it.ID+"."+it.Rev;
    if(u.editKey!==token){u.edit=JSON.parse(JSON.stringify(it.Draft));u.editKey=token;u.feedback="";u.dirty=false}
    const d=u.edit;
    details.open=u.dirty||adjusting&&!it.Manual;
    const feedback=field(details,"What should change?",u.feedback,x=>{u.feedback=x;u.dirty=true},500,2);
    window.offerPerspective(feedback,s,"rewrite",()=>({Network:it.Network,Title:it.Topic,Summary:it.Draft.Body}));
    if(s.Live&&s.Config?.AI){
     const ask=button(details,data.Busy?"Revising…":"Revise saved package with Astra",async()=>{
      if(!u.feedback.trim())throw Error("Tell the writer what to change.");
      if(await call("formatRewrite",{Feedback:u.feedback.trim()})){
       window.toast(it.CardID?"Revised in the same review slot.":"Revised the saved draft.");
      }
     });
     ask.disabled=!!data.Busy;
     note(details,"Astra revises the last saved copy and outline using this note. Save any direct edits first.");
    }
    const edit=(el,k,obj,max,rows=0,label=k)=>field(el,label,obj[k],x=>{u.dirty=true;obj[k]=x},max,rows);
    edit(details,"Body",d,it.Network==="x"?280:3000,5,"Post");
    if(info.Consent)note(details,"Edits clear consent. Start a new draft to change the contributor or their exact words.");
    if(it.Format==="poll"){
      edit(details,"Question",d,130);
      d.Options.forEach((_,i)=>edit(details,i,d.Options,25,0,"Choice "+(i+1)));
      const options=row(details);
      if(d.Options.length<4)button(options,"Add choice",()=>{u.dirty=true;d.Options.push("");rerender()});
      if(d.Options.length>2)button(options,"Remove last",()=>{u.dirty=true;d.Options.pop();rerender()});
    }
    if(!s.GiphyOnly&&!it.Napkin&&(!info.Native||d.Slides?.length)){
      const lines=box(details,"fm-pair");
      edit(lines,"Title",d,30,0,"Visual title");
      edit(lines,"Caption",d,48,0,"Punchline");
    }
    if(d.Slides?.length){
      d.Slides.forEach((v,i)=>{
        const group=box(details,"fm-pair");
        edit(group,"Title",v,90,0,"Frame "+(i+1));
        edit(group,"Body",v,220,2,"Copy");
      });
      const frames=row(details);
      if(d.Slides.length<(it.Network==="x"&&it.Format==="carousel"?4:7))button(frames,"Add frame",()=>{u.dirty=true;d.Slides.push({Title:"",Body:""});rerender()});
      if(d.Slides.length>3)button(frames,"Remove last",()=>{u.dirty=true;d.Slides.pop();rerender()});
    }
    const save=row(details);
    button(save,"Save and preview",async()=>{
      const Data=it.CardID?await png(window.formatMedia({...it,Draft:d})):"";
      if(await call("formatSave",{Format:{Draft:d},Data,Feedback:u.feedback}))window.toast("Saved a new revision.");
    },"btn primary");
    button(save,"Revert edits",()=>{u.editKey="";rerender()});
  };
})();
