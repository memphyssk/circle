(() => {
  "use strict";
  let secret;
  function add(parent,tag,cls,value){
    const el=document.createElement(tag);
    if(cls)el.className=cls;
    if(value!==undefined)el.textContent=value;
    parent.append(el);
    return el;
  }
  window.renderPhone = (root,s) => {
    if(!s.Live || !s.Phone) return;
    const p=s.Phone;
    const panel=add(root,"section","cs-panel phone-panel");
    const header=add(panel,"div","cs-heading");
    add(header,"h3","cs-title","iPhone review");
    add(header,"span",p.Connected?"cs-ok":"cs-state",p.Connected?"Paired":p.Locked?"Locked":p.Pending?"Confirm on Mac":p.Active?"Pairing":"Off");
    const note=text=>add(panel,"p","cs-note",text);
    const button=(where,title,action,theme="")=>{
      const el=add(where,"button","cs-button "+theme,title);
      el.type="button";
      el.onclick=async()=>{
        el.disabled=true;
        try{await action()}catch(err){window.toast(err.message||"Check your network and try again.")}
        finally{el.disabled=false}
      };
      return el;
    };
    if(!p.Active){
      secret=null;
      note("Review illustrated posts, replies and messages in Safari on the same trusted Wi-Fi. A confirmed phone can send approved cards for 30 minutes. Keep Circle running on this Mac.");
      if(s.Config?.WorkspaceURL)note("This Mac forwards review requests to your online workspace. The pairing code stays on your local network.");
      if(s.Paused){note("Resume the agent to start a review session.");return}
      if(!p.Addresses?.length){
        note("No private IPv4 network found. Connect this Mac to Wi-Fi and refresh.");
        button(panel,"Refresh network",()=>window.refresh(true));return;
      }
      const row=add(panel,"div","cs-actions");
      const list=add(row,"select","cs-count phone-address");
      list.setAttribute("aria-label","Mac address on the same Wi-Fi as your iPhone");
      for(const ip of p.Addresses)add(list,"option","",ip).value=ip;
      button(row,"Connect iPhone",async()=>{
        secret=await window.circle.call("phoneStart",{Live:true,Text:list.value});
        await window.refresh(true);
      },"cs-primary");
      return;
    }
    const end=new Date(p.Expires).toLocaleTimeString([],{hour:"numeric",minute:"2-digit"});
    if(p.Locked || p.Pending || p.Connected)secret=null;
    if(p.Locked)note("Too many incorrect codes. Stop this session to start a new one.");
    else if(p.Connected)note("Review enabled for "+p.Peer+" until "+end+". Live approval can send immediately. Stopping review leaves already approved cards scheduled.");
    else if(p.Pending){
      note("Confirm only if your phone shows these same six digits. This grants "+p.Peer+" access to the current review queue and new cards for 30 minutes.");
      add(panel,"strong","phone-code",p.Compare);
    }else{
      note("Open this temporary address in Safari on your iPhone before "+end+".");
      add(panel,"div","phone-url",p.URL);
      note("Circle uses a temporary certificate. Verify the SHA-256 fingerprint in the certificate details before entering the code. If you can’t check it, stop pairing.");
      add(panel,"code","phone-fingerprint",p.Fingerprint?.match(/.{1,4}/g)?.join(" "));
      if(secret?.URL===p.URL) {
        note("One-time pairing code");
        add(panel,"strong","phone-code",secret.Code.slice(0,5)+" "+secret.Code.slice(5));
      } else note("The pairing code was hidden. Stop this session and start another for a new code.");
    }
    const row=add(panel,"div","cs-actions");
    if(p.Pending)button(row,"Confirm matching digits",()=>window.act("phoneConfirm",{Text:p.Compare}),"cs-primary");
    button(row,p.Connected?"Disconnect iPhone":"Stop pairing",async()=>{
      secret=null;await window.act("phoneStop");
    },"cs-danger");
  };
})();
