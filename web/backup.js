/* Recovery material stays in this temporary setup dialog, never in the
   workspace view, localStorage, the clipboard or Chrome. */
(() => {
 "use strict";
 window.renderBackup = (parent, state, ui) => {
  const {section,node,note,button,field,actions} = ui;
  const cfg = state.Backup || {};
  const time = ms => new Date(ms).toLocaleString("en-US",{dateStyle:"medium",timeStyle:"short"});
  const bytes = n => n >= 1048576 ? (n/1048576).toFixed(1)+" MB" : Math.ceil(n/1024)+" KB";
  const label = !cfg.Enabled?(state.Config?.WorkspaceURL?"Off":"On this Mac"):cfg.Busy?"In progress":cfg.Conflict?"Changed elsewhere":cfg.Paused?"Paused":cfg.Message?"Needs attention":cfg.Last?"Backed up":"Waiting";
  const panel = section(parent,"lock","Workspace backup",label,label==="Backed up");
  const call = (method,p={}) => window.circle.call(method,{Live:true,...p});
  if (cfg.Enabled) {
   node(panel,"p","identity",cfg.URL);
   if (cfg.Last) note(panel,"Last saved copy · "+time(cfg.Last)+" · "+bytes(cfg.Size));
   if (cfg.Message||cfg.Conflict) node(panel,"p",cfg.Busy?"note":"warning",cfg.Message||"A different backup is current. This Mac has stopped uploading.");
   if (!cfg.Paused&&!cfg.Conflict) note(panel,"Circle checks for changes every 15 minutes while your personal workspace is open. The five latest versions stay on Railway.");
   if (cfg.Paused) note(panel,"Automatic backups are paused. Resuming makes this workspace the source for future copies.");
   const row = actions(panel);
   if (!cfg.Conflict) {
    button(row,"Back up now",()=>window.act("backupNow"),"primary").disabled=cfg.Busy;
    button(row,cfg.Paused?"Resume backups":"Pause backups",()=>window.act("backupPause",{Enabled:!cfg.Paused})).disabled=cfg.Busy;
   }
   button(row,"Disconnect",()=>{
    if (window.confirm("Remove this Mac’s cloud connection? Your saved copies stay on Railway. Keep the recovery file to restore on a fresh Mac.")) return window.act("backupDisconnect");
   },"danger").disabled=cfg.Busy;
   const reports=section(parent,"mac","Scan diagnostics",cfg.Diagnostics?"Connected":"Separate",cfg.Diagnostics);
   note(reports,cfg.Diagnostics?"LinkedIn and X scan counts, times and errors go to this service.":"Manage the destination in Feed settings.");
   button(actions(reports),"Open Feed",()=>window.go("feed"));
  } else {
   note(panel,"Keep a recoverable copy of your contacts, drafts, writing profile, calendar and feed history in your Railway project. Circle encrypts the backup before upload.");
   button(actions(panel),"Connect or restore",open,"primary");
  }
  const recovery=section(parent,"mac","Moving to another Mac");
  note(recovery,"Keep the recovery file in a password manager or another private location outside this Mac. On a fresh installation, open Settings → Cloud before connecting accounts and choose your saved version.");
  note(recovery,"Backups exclude Google, OpenAI and browser sessions. Reconnect them after recovery. Pending actions return to review.");
  function open(){
   const modal=document.getElementById("modal");
   if(modal.open) return;
   modal.replaceChildren();
   const form=document.createElement("section");
   form.className="cs-page";form.id="backup-setup";modal.append(form);
   node(form,"h2",null,"Connect Circle Cloud");
   note(form,"Choose your Circle setup or recovery file. You can also enter the service details from Railway.");
   const picker=node(form,"input","input");picker.type="file";picker.accept=".json,.txt";picker.setAttribute("aria-label","Circle setup or recovery file");
   const details=node(form,"details","details");
   node(details,"summary",null,"Enter service details");
   const origin=field(details,"Service address","https://circle-….up.railway.app","url");
   const token=field(details,"Backup token","CIRCLE_BACKUP_TOKEN","password");
   const diag=field(details,"Scan diagnostics token · optional","CIRCLE_DIAGNOSTICS_TOKEN","password");
   const key=field(details,"Existing recovery key · restore only","64 characters","password");
   const preview=node(form,"div");
   const status=node(form,"p","note");status.setAttribute("role","status");
   const row=actions(form);
   const submit=button(row,"Check connection",proceed,"primary");
   const close=button(row,"Cancel",()=>modal.close());
   let versions=null,select=null,resume=false;
   const reset=()=>{
    versions=null;resume=false;select=null;submit.textContent="Check connection";preview.replaceChildren();status.textContent="";
   };
   const showError=e=>{status.className="cs-warning";status.textContent=e?.message||"Circle Cloud is unavailable.";};
   for(const input of [origin,token,diag,key])input.oninput=reset;
   picker.onchange=async()=>{
    reset();
    const file=picker.files[0];if(!file)return;
    for(const input of [origin,token,diag,key])input.value="";
    try{
     if(file.size>4096)throw Error();
     const obj=JSON.parse(await file.text());
     for(const k of ["URL","Secret","Data","Key"]) if(typeof (obj[k]??"")!=="string")throw Error();
     if(!obj.URL||!obj.Secret)throw Error();
     origin.value=obj.URL;token.value=obj.Secret;diag.value=obj.Data||"";key.value=obj.Key||"";
     status.className="cs-note";status.textContent="Service · "+origin.value;
    }catch{showError(Error("Choose a Circle setup or recovery file."));}
   };
   modal.addEventListener("close",()=>{form.replaceChildren();form.remove();},{once:true});
   const lock=busy=>{
    for(const el of [picker,origin,token,diag,key,select,close]) if(el)el.disabled=busy;
    modal.oncancel=busy?(ev=>ev.preventDefault()):null;
   };
   async function proceed(){
    const p={URL:origin.value.trim(),Secret:token.value.trim(),Data:diag.value.trim(),Key:key.value.trim().toLowerCase()};
    if(!p.URL||!p.Secret){details.open=true;origin.focus();return;}
    status.className="cs-note";lock(true);
    try{
     if(versions===null){
      status.textContent="Checking the backup service…";
      const result=await call("backupList",p);
      if(!form.isConnected)return;
      resume=!!result.Resume;
      if(result.Versions.length&&!resume&&!result.Fresh) throw Error("This service already has backups. Restore on a fresh Circle installation to keep both copies intact.");
      versions=result.Versions;
      status.textContent="";
      node(preview,"p","identity",p.URL);
      if(resume){
       note(preview,"The saved recovery key and cloud copy match this Mac. Resume uploading changes to this project.");
       submit.textContent="Reconnect this Mac";
      }else if(versions.length){
       if(!p.Key){details.open=true;note(preview,"Enter your recovery key or select your saved recovery file.");}
       select=node(preview,"select","input");select.setAttribute("aria-label","Version to restore");
       versions.forEach((v,i)=>{node(select,"option",null,(i?"":"Latest · ")+time(v.created)+" · "+bytes(v.size)).value=v.id;});
       note(preview,"After recovery, reconnect your accounts in Settings. Older copies open with automatic backups paused.");
       submit.textContent="Restore selected version";
      }else{
       if(p.Key)throw Error("No saved versions found. Check the service address before starting a new backup.");
       note(preview,"Save the recovery file outside this Mac. It contains the private key and access tokens needed to restore your workspace.");
       if(p.Data)note(preview,"Scan diagnostics will also be connected.");
       submit.textContent="Save recovery file & back up";
      }
      return;
     }
     if(resume){
      await call("backupConnect",{...p,ID:versions[0].id});
     }else if(versions.length){
      if(!p.Key){details.open=true;throw Error("Enter the key from the recovery file.");}
      status.textContent="Checking and restoring your encrypted copy…";
      await call("backupRestore",{...p,ID:select.value});
     }else{
      if(p.Key)throw Error("No backups found. Check the service address.");
      p.Key=await call("backupKey");
      status.textContent="Saving your recovery file…";
      if(!await window.circle.saveFile("Circle-Recovery.json",JSON.stringify(p,null,2)+"\n")){status.textContent="Choose where to keep your recovery file to start.";return;}
      await call("backupConnect",p);
     }
     modal.close();form.replaceChildren();form.remove();await window.refresh(true);
     window.toast(resume?"Reconnected this Mac.":versions.length?"Workspace restored. Reconnect your accounts.":"Connected. Preparing your first backup.");
    }catch(e){reset();showError(e);}
    finally{lock(false);}
   }
   modal.showModal();
  }
 };
})();
