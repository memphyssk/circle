(()=>{
 "use strict";
 const inFlight=new Map();
 function add(p,tag,txt,cls="fm-note"){
  const el=document.createElement(tag);el.className=cls;el.textContent=txt;p.append(el);return el;
 }
 function action(p,label,fn,primary=false){
  const b=add(p,"button",label,primary?"btn primary":"btn");b.type="button";
  b.onclick=async()=>{
   if(b.disabled)return;
   b.disabled=true;
   try{await fn(b)}catch(e){window.toast(e.message||"Unable to load sketch.")}finally{b.disabled=false}
  };
  return b;
 }
 window.napkinOffer=(p,r,c,s)=>{
  const Text=[c.Title,c.Setup,c.Turn,c.Payoff].join("\n");
  const args={Text,Kind:c.Query,Live:true};
  add(p,"div",Text,"fm-paper");
  add(p,"p",c.Query);
  add(p,"p",(r.Network==="x"?"X":"LinkedIn")+" · Higgsfield · GPT Image 2.6 · One square PNG");
  const saved=s.Formats.Items.find(it=>it.Napkin?.Round===r.ID);
  if(saved){action(p,"Open saved sketch",()=>window.openFormat(saved.ID));return}
  if(s.Paused)return;
  const bar=add(p,"div","","fm-row");
  action(bar,"Check image cost",async()=>{
   const price=await circle.call("napkinEstimate",args);
   bar.replaceChildren();
   action(bar,"Generate for "+price+" credits",async b=>{
    const params={...args,Allow:true,Data:String(price)};
    b.textContent="Reserving draft…";
    let ID,job;
    try{
     ID=await circle.call("formatNapkinBegin",{...params,ID:r.ID});
     b.textContent="Sending sketch…";
     job=await circle.call("napkinCreate",params);
     await circle.call("formatNapkinJob",{Live:true,ID,Rev:1,OtherID:r.ID,Text:job});
    }catch(e){
     if(job)window.toast("Recover this job in the saved package · "+job);
     else throw e;
    }finally{
     b.textContent="Generate for "+price+" credits";
     if(ID){await window.refresh(true);window.openFormat(ID)}
    }
   },true);
  });
 };
 async function receive(it,id){
  const args={ID:it.ID,Live:true,Rev:it.Rev,Text:id};
  const v=await circle.call("napkinStatus",{Live:true,Text:id});
  if(v.Status==="failed")throw Error("Higgsfield stopped this image. Check your creator history.");
  if(!it.Napkin.Job)await circle.call("formatNapkinJob",{...args,OtherID:it.Napkin.Round});
  if(v.Status==="working")return false;
  if(!v.Image||v.Status!=="ready")throw Error("Still image unavailable.");
  const params={...args,OtherID:await circle.call("formatNapkinStart",args)};
  try{
   let At=0;
   for(let i=0;i<v.Image.length;i+=524288)
    At=await circle.call("formatNapkinChunk",{...params,At,Data:v.Image.slice(i,i+524288)});
   await circle.call("formatNapkinFinish",{...params,At});
   return true;
  }catch(e){await circle.call("mediaCancel",params).catch(()=>{});throw e}
 }
 window.napkinDraft=(p,it,s)=>{
  const job=it.Napkin;
  if(job.Hash){
   const img=add(p,"img","","fm-art");img.alt=it.Alt;
   circle.call("formatCover",{Live:true,ID:it.ID,Rev:it.Rev}).then(uri=>{
    if(!p.isConnected)return;
    img.src=uri;
    action(p,"Save PNG",()=>circle.saveMedia("circle-napkin.png",uri.split(",")[1]));
   }).catch(()=>add(p,"p","Reopen the draft to load the image."));
   add(p,"p","Check the spelling and numbers before adding to review. Editing the post preserves the image.");
   return;
  }
  add(p,"div",job.Words,"fm-paper");
  if(s.Paused){add(p,"p","Resume Circle to check your image.");return}
  const status=add(p,"p","Checking your Higgsfield image…");
  const check=async id=>{
   if(!p.isConnected)return;
   try{
    if(!inFlight.has(it.ID))inFlight.set(it.ID,receive(it,id).finally(()=>inFlight.delete(it.ID)));
    const ready=await inFlight.get(it.ID);
    if(ready||!job.Job){await window.refresh(true);return}
    status.textContent="Drawing your napkin… You can reopen this package later.";
    setTimeout(()=>check(id),6000);
   }catch(e){
    status.textContent=e.message;
    action(p,"Check again",b=>{b.remove();return check(id)});
   }
  };
  if(job.Job)check(job.Job);
  else{
   status.textContent="Check Higgsfield history for an existing job before trying again.";
   const input=add(p,"input","");input.placeholder="Higgsfield image job ID";input.maxLength=36;
   action(p,"Recover image",()=>check(input.value.trim()));
  }
 };
})();
