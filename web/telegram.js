(() => {
  "use strict";
  // The link is returned only to the initiating Mac window. Neither the
  // Telegram token nor its verification code is part of the state projection.
  let link, setup=false;
  function add(parent, tag, cls, value) {
    const el=document.createElement(tag);
    if(cls) el.className=cls;
    if(value!==undefined) el.textContent=value;
    parent.append(el);
    return el;
  }
  window.renderTelegram=(root,s)=>{
    const tg=s.Telegram;
    if(!s.Live || !tg) return;
    const paused=s.Paused || tg.Paused;
    const panel=add(root,"section","cs-panel");
    panel.id="telegram-review";
    const header=add(panel,"div","cs-heading");
    add(header,"h3","cs-title","Telegram review");
    const status=tg.Status?"Needs attention":tg.Connected?(paused?"Paused":"Paired"):tg.Pending?"Pairing":"Off";
    add(header,"span",status==="Paired"?"cs-ok":"cs-state",status);
    const note=text=>add(panel,"p","cs-note",text);
    const actions=()=>add(panel,"div","cs-actions");
    function button(row,title,action,theme=""){
      const el=add(row,"button","cs-button "+theme,title);
      el.type="button";
      el.onclick=async()=>{
        el.disabled=true;
        try{await action()}catch(err){window.toast(err.message||"Telegram is unavailable.")}
        finally{el.disabled=false}
      };
      return el;
    }
    function secret(label){
      const field=add(panel,"label","cs-field");
      add(field,"span","cs-label",label);
      const input=add(field,"input","cs-input");
      input.type="password";
      input.autocomplete="new-password";
      input.spellcheck=false;
      return input;
    }
    const disconnect=row=>button(row,tg.Connected?"Disconnect Telegram":"Cancel pairing",async()=>{
      link=null; setup=false;
      await window.act("telegramDisconnect");
    },"cs-danger");
    if(tg.Status) note(tg.Status);
    if(tg.Connected){
      link=null; setup=false;
      note("@"+tg.Username+" · Private chat "+tg.Owner+" · "+(tg.Quiet?"On demand":"Daily briefing at "+(tg.ReviewTime||"09:00")+" workspace time"));
      note((s.Config?.WorkspaceURL?"Your workspace can send briefings while the Mac is asleep. Browser delivery requires this Mac and Chrome. ":"Keep Circle running. ")+"Use /today for counts and /next to review. After each decision, the next card opens automatically.");
      note(tg.Voice?"Adjust takes text or a voice note up to 90 seconds. OpenAI transcribes audio through your API project.":"Adjust takes text or keyboard dictation. Telegram voice notes require an OpenAI API project selected for writing.");
      note("Approve can send immediately. Pausing Telegram leaves earlier approvals in place.");
      const row=actions();
      if(!s.Paused) button(row,tg.Paused?"Resume Telegram":"Pause Telegram",()=>window.act("telegramPause",{Enabled:!tg.Paused}));
      button(row,tg.Quiet?"Notify on new cards":"Mute new card alerts",()=>window.act("telegramQuiet",{Enabled:!tg.Quiet}));
      disconnect(row);
      return;
    }
    if(tg.Pending){
      setup=false;
      const until=new Date(tg.Expires).toLocaleTimeString([],{hour:"numeric",minute:"2-digit"});
      if(tg.Owner){
        link=null;
        note("Pair @"+tg.Username+" with private chat "+tg.Owner+" before "+until+". This chat will be able to approve live actions.");
        const code=secret("Six-digit code from Telegram");
        code.inputMode="numeric";
        code.maxLength=6;
        const row=actions();
        button(row,"Pair private chat",async()=>{
          const Secret=code.value.trim();
          if(!/^\d{6}$/.test(Secret)){window.toast("Enter six digits.");return}
          code.value="";
          await window.act("telegramConfirm",{Secret});
        },"cs-primary");
        disconnect(row);
      }else{
        const valid=link?.startsWith("https://t.me/"+tg.Username+"?start=");
        if(valid) note("Open @"+tg.Username+" and tap Start before "+until+". Return here to enter the code.");
        else note("The one-time link is hidden. Cancel and start pairing again.");
        const row=actions();
        if(valid) button(row,"Open Telegram",()=>window.circle.openExternal(link),"cs-primary");
        disconnect(row);
        if(valid){
          const help=add(panel,"details","");
          add(help,"summary","cs-note","Using Telegram on another device?");
          add(help,"p","cs-note","Send this private command to @"+tg.Username+".");
          add(help,"code","phone-url","/start "+link.split("?start=")[1]);
        }
      }
      return;
    }
    link=null;
    note("Review, adjust and approve cards in one private bot chat while your Circle workspace is running.");
    if(s.Config?.WorkspaceURL)note("Your online workspace stores the bot token encrypted and sends selected drafts and images to Telegram.");
    if(s.Paused){note("Resume the agent to pair Telegram.");return}
    if(!setup){button(actions(),"Set up Telegram",()=>{setup=true;return window.refresh(true)});return}
    note("Send /newbot to @BotFather. Create a dedicated bot and paste its token here. Circle stores the token in your encrypted workspace.");
    note("Your daily briefing automatically sends the first draft, recipient and any image to this private chat. Approve can send immediately.");
    const token=secret("BotFather token");
    const row=actions();
    button(row,"Get pairing link",async()=>{
      const Secret=token.value.trim();
      token.value="";
      link=await window.circle.call("telegramConnect",{Live:true,Secret});
      await window.refresh(true);
    },"cs-primary");
    button(row,"Open BotFather",()=>window.circle.openExternal("https://t.me/BotFather"));
    button(row,"Cancel",()=>{setup=false;return window.refresh(true)});
  };
})();
